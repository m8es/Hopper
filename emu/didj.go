package emu

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"leapemu/systems/lf1000"
	"leapemu/systems/lf2000"
)

// The LeapFrog Didj runs behind the same Session as the other consoles: a
// Session with dj set runs the LF1000 machine (systems/lf1000).
//
// Its firmware is a dump of the Didj's 256 MB flash chip (pages with their
// spare bytes, as a NAND programmer reads them). Hopper boots LeapFrog's own
// kernel from it and keeps its own copy in Storage\Didj\flash.nand, so
// profiles and progress stay between sessions. Cartridges are the
// cartridge's FAT file system or a raw dump of its chip.

const didjDumpSize = 131072 * 2112

type didjCore struct {
	store   *storeStatus
	m       *lf1000.Machine
	live    string // Storage\Didj\flash.nand
	pix     []byte // last frame, RGBA 320 x 240
	frames  uint64
	picGen  uint64
	picHash uint64
	last    time.Time
	saveMu  sync.Mutex
	cart    string
	vol     float64
	fwDir   string
	base    *lf2000.NAND // the flash as first prepared from the dump (states are taken against it)
	baseSum string       // the Explorer's: a fingerprint of the packages it was built from
	// a Leapster Explorer (explorer.go) and its one-time setup
	explorer                            bool
	setupDir                            string
	setupPending, setupTyped, setupSeen bool
	setupScript                         string // the script typed when setupPending
	lightningPending                    bool   // the Lightning libraries are being installed
}

// DidjFirmware finds the flash dump in dir: a file of exactly the size of
// the Didj's chip with its spare bytes (276,824,064 bytes).
func DidjFirmware(dir string) (string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("the folder %s does not exist yet", dir)
	}
	var list []string
	for _, e := range ents {
		if fi, err := os.Stat(filepath.Join(dir, e.Name())); err == nil && !fi.IsDir() && fi.Size() == didjDumpSize {
			list = append(list, filepath.Join(dir, e.Name()))
		}
	}
	if len(list) == 0 {
		return "", errors.New("no Didj flash dump (a 276,824,064-byte .bin read from the Didj's flash chip) was found")
	}
	sort.Strings(list)
	return list[0], nil
}

func newDidjFlash() *lf2000.NAND {
	n := lf2000.NewNANDImage(didjFlashID, 2048, 64, 64, nil)
	n.Pages = 131072
	return n
}

var didjFlashID = []byte{0x2C, 0xDA, 0x80, 0x15, 0x50}

// didjFlash loads the console's own flash from storage, making it from the
// dump on first use (with Hopper's OpenGL stand-in put in).
func didjFlash(fwDir, storageDir string) (*lf2000.NAND, string, error) {
	live := filepath.Join(storageDir, "flash.nand")
	if f, err := os.Open(live); err == nil {
		n := newDidjFlash()
		err = n.Load(f)
		f.Close()
		if err == nil {
			_, err = lf1000.InstallGL(n) // brings older storage up to date
			return n, live, err
		}
	}
	src, err := DidjFirmware(fwDir)
	if err != nil {
		return nil, "", err
	}
	img, err := os.ReadFile(src)
	if err != nil {
		return nil, "", err
	}
	n := lf2000.NewNANDImage(didjFlashID, 2048, 64, 64, img)
	if _, err := lf1000.InstallGL(n); err != nil {
		return nil, "", fmt.Errorf("preparing the Didj's flash: %v", err)
	}
	n.Dirty = true
	return n, live, nil
}

// DidjCartOK reports whether a file can be a Didj cartridge: the
// cartridge's FAT file system, or a dump of its 64 MB chip.
func DidjCartOK(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return false
	}
	return fi.Size() == 4096*32*528 || fi.Size()%512 == 0 && fi.Size() >= 1<<20 && fi.Size() <= 4088*15360
}

// StartDidj turns on a Didj with the flash dump in fwDir and the cartridge
// at cart (or none); its own copy of the flash lives in storageDir.
func StartDidj(fwDir, storageDir, cart string) (*Session, error) {
	flash, live, err := didjFlash(fwDir, storageDir)
	if err != nil {
		return nil, err
	}
	m := lf1000.New()
	m.Flash = flash
	if cart != "" {
		img, err := os.ReadFile(cart)
		if err != nil {
			return nil, err
		}
		c, err := lf1000.NewCartNAND(img)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", filepath.Base(cart), err)
		}
		m.InsertCart(c)
	}
	if err := m.LoadKernel(m.FlashData(0x200000, 0x200000)); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(storageDir, 0o755); err != nil {
		return nil, err
	}
	c := &didjCore{m: m, live: live, last: time.Now(), pix: make([]byte, 320*240*4), cart: cart, fwDir: fwDir, vol: 0.75}
	m.SetVolume(c.vol)
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: 320, nativeH: 240}
	c.store = &s.store
	s.dj = c
	if cart != "" {
		s.cartName = filepath.Base(cart)
	}
	m.Console = conWriter{s}
	m.AudioOut = func(pcm []byte) {
		if !s.turbo {
			s.audioIn(append([]byte(nil), pcm...))
		}
	}
	m.Boot()
	go s.didjLoop()
	return s, nil
}

// saveTo writes the flash to storage when it changed. The pages are
// captured at once (cheaply: pages are shared, not copied); compressing and
// writing happen on another thread unless wait is set.
func (c *didjCore) saveTo(wait bool) {
	c.last = time.Now()
	if !c.m.Flash.Dirty {
		return
	}
	snap := c.m.Flash.Snapshot()
	c.m.Flash.Dirty = false
	write := func() {
		c.saveMu.Lock()
		defer c.saveMu.Unlock()
		err := func() error {
			f, err := os.Create(c.live + ".tmp")
			if err != nil {
				return err
			}
			err = snap.Save(f)
			if err == nil {
				err = f.Sync() // on the disk before it replaces the old copy
			}
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				os.Remove(c.live + ".tmp")
				return err
			}
			return os.Rename(c.live+".tmp", c.live)
		}()
		if c.store != nil {
			c.store.note(err)
		}
	}
	if wait {
		write()
	} else {
		go write()
	}
}

// didjFastStart is how much of start-up runs unpaced: the system reaches
// LeapFrog's splash screen about 7 s after power-on.
const didjFastStart = 6e9

func (s *Session) didjLoop() {
	defer close(s.done)
	const frame = time.Second / 60
	next := time.Now()
	winStart, winFrames := time.Now(), 0
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		iterAt := time.Now()
		s.mu.Lock()
		paused, turbo := s.paused, s.turbo
		c := s.dj
		if c.m.NowNS < didjFastStart {
			turbo = true
		}
		if !paused && !s.off {
			m := c.m
			i0 := m.CPU.Insns
			t0 := time.Now()
			for k := 0; k < 4; k++ {
				if k > 0 {
					s.mu.Unlock()
					s.mu.Lock()
				}
				if !s.guard(func() { m.Run(uint64(frame / 4)) }) {
					break
				}
			}
			if s.crash != "" {
				s.mu.Unlock()
				continue
			}
			if d := time.Since(t0); d > 0 && m.CPU.Insns > i0 {
				s.hostMIPS = s.hostMIPS*0.95 + float64(m.CPU.Insns-i0)/d.Seconds()/1e6*0.05
			}
			if m.PowerOffRequested {
				s.setOff(true)
				c.saveTo(false)
			}
			s.fmu.Lock()
			m.Render(c.pix, 320, 240)
			c.frames++
			if picChange(c.pix, &c.picHash) {
				c.picGen++
			}
			s.fmu.Unlock()
			if time.Since(c.last) > 30*time.Second {
				c.saveTo(false)
			}
			if c.explorer {
				c.explorerStep()
			}
			s.frameDone()
			select {
			case s.frameCh <- struct{}{}:
			default:
			}
		}
		s.mu.Unlock()
		s.pace.busy(time.Since(iterAt))
		if paused || s.off {
			time.Sleep(20 * time.Millisecond)
			next = time.Now()
			winStart, winFrames = time.Now(), 0
			continue
		}
		winFrames++
		next = next.Add(frame * s.slowBy())
		now := time.Now()
		if turbo {
			next = now
		} else if d := next.Sub(now); d > 0 {
			s.sleepUntil(next)
		} else if d < -200*time.Millisecond {
			next = now
		}
		if el := time.Since(winStart); el >= time.Second {
			s.mu.Lock()
			s.setSpeed(float64(winFrames) * float64(frame) / float64(el))
			s.mu.Unlock()
			winStart, winFrames = time.Now(), 0
		}
	}
}

func (s *Session) didjFrame() (pix []byte, w, h int, on bool, gen uint64) {
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.dj
	if len(s.frame) != len(c.pix) {
		s.frame = make([]byte, len(c.pix))
	}
	if s.fseq != c.picGen || s.fgen == 0 {
		copy(s.frame, c.pix)
		s.fseq = c.picGen
		s.fgen = c.picGen<<1 | 1
	}
	return s.frame, 320, 240, true, s.fgen
}

// IsDidj reports whether this session is a Didj.
func (s *Session) IsDidj() bool { return s.dj != nil }

// DidjButton presses or releases a Didj button by name (lf1000.Buttons).
func (s *Session) DidjButton(name string, down bool) {
	if s.dj == nil {
		return
	}
	s.mu.Lock()
	s.dj.m.SetButton(name, down)
	s.mu.Unlock()
}

// DidjVolume turns the volume wheel up (+1) or down (-1) a step.
func (s *Session) DidjVolume(step int) {
	if s.dj == nil {
		return
	}
	s.mu.Lock()
	s.dj.vol = max(0, min(1, s.dj.vol+float64(step)*0.1))
	s.dj.m.SetVolume(s.dj.vol)
	s.mu.Unlock()
}

func (s *Session) didjStop() {
	select {
	case <-s.stop:
		return // already stopped
	default:
	}
	close(s.stop)
	<-s.done
	s.dj.saveTo(true)
	s.dj.m.CPU.Release()
}

func (s *Session) didjUptime() time.Duration { return time.Duration(s.dj.m.NowNS) }

// didjInsert changes the cartridge. The Didj's flash driver looks for a
// cartridge only at power-on, so the console starts again with it.
func (s *Session) didjInsert(path string) error {
	if path != "" {
		if _, err := os.Stat(path); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.dj
	d.saveTo(true)
	m, err := d.newMachine(d.m.Flash, path)
	if err != nil {
		return err
	}
	m.Console, m.AudioOut = d.m.Console, d.m.AudioOut
	m.SetVolume(d.vol)
	m.Boot()
	d.m.CPU.Release()
	d.m = m
	d.cart = path
	s.cartName = ""
	if path != "" {
		s.cartName = filepath.Base(path)
	}
	s.setOff(false)
	return nil
}

// DidjCartTitle names a cartridge file: its game's name from the meta.inf
// inside, or a name from the file name.
func DidjCartTitle(path string) string {
	if t := lf1000.CartTitle(path); t != "" {
		return t
	}
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// stateBase is the flash save states are taken against: the dump with the
// OpenGL stand-in put in, made when first needed.
func (c *didjCore) stateBase() (*lf2000.NAND, error) {
	if c.base != nil {
		return c.base, nil
	}
	if c.explorer {
		// the flash Hopper builds from the packages, the same every time
		p, err := ExplorerFirmware(c.fwDir)
		if err != nil {
			return nil, err
		}
		n, err := BuildExplorerFlash(p)
		if err != nil {
			return nil, err
		}
		explorerMfgData(n)
		h := sha256.New()
		var pg [4]byte
		for i := 0; i < n.Pages; i++ {
			if d := n.PageData(uint32(i)); d != nil {
				binary.LittleEndian.PutUint32(pg[:], uint32(i))
				h.Write(pg[:])
				h.Write(d)
			}
		}
		c.base, c.baseSum = n, "explorer:"+hex.EncodeToString(h.Sum(nil)[:12])
		return n, nil
	}
	src, err := DidjFirmware(c.fwDir)
	if err != nil {
		return nil, err
	}
	img, err := os.ReadFile(src)
	if err != nil {
		return nil, err
	}
	n := lf2000.NewNANDImage(didjFlashID, 2048, 64, 64, img)
	if _, err := lf1000.InstallGL(n); err != nil {
		return nil, err
	}
	c.base = n
	return n, nil
}

func (s *Session) didjSave(path, version string, done func(error)) bool {
	base, err := s.dj.stateBase()
	if err != nil {
		if done != nil {
			done(err)
		}
		return false
	}
	s.mu.Lock()
	if s.off {
		s.mu.Unlock()
		return false
	}
	st := s.dj.m.CaptureState(base)
	info := StateInfo{Version: version, Cart: s.cartName, Saved: time.Now(), Uptime: float64(s.dj.m.NowNS) / 1e9,
		Base: s.dj.baseSum, I2C: s.dj.m.I2CSnapshot()}
	s.mu.Unlock()
	st.Meta, _ = json.Marshal(info)
	go func() {
		err := func() error {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			f, err := os.Create(path + ".tmp")
			if err != nil {
				return err
			}
			if _, err := st.WriteTo(f); err != nil {
				f.Close()
				os.Remove(path + ".tmp")
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
			return os.Rename(path+".tmp", path)
		}()
		if done != nil {
			done(err)
		}
	}()
	return true
}

func (s *Session) didjLoad(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := lf1000.ReadState(f, false)
	if err != nil {
		return "", err
	}
	var info StateInfo
	json.Unmarshal(st.Meta, &info)
	base, err := s.dj.stateBase()
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if info.Cart != s.cartName {
		what := "the console with no cartridge"
		if info.Cart != "" {
			what = info.Cart
		}
		return "", fmt.Errorf("this state belongs to %s; put that in first", what)
	}
	if info.Base != s.dj.baseSum {
		return "", errors.New("this state was saved with other Leapster Explorer packages in the Firmware folder")
	}
	if err := s.dj.m.RestoreState(st, base); err != nil {
		return "", err
	}
	s.dj.m.RestoreI2C(info.I2C)
	s.dj.m.Flash.Dirty = true
	s.setOff(false)
	s.amu.Lock()
	s.abuf = s.abuf[:0]
	s.amu.Unlock()
	return info.Cart, nil
}
