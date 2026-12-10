package emu

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"leapemu/systems/gpl16250"
)

// The VTech MobiGo and MobiGo 2 run behind the same Session as the other
// consoles: a Session with mg set runs the GPL16250 core.

type mobigoCore struct {
	store       *storeStatus
	m           *gpl16250.Machine
	pix         []byte // last finished frame, RGBA
	frames      uint64
	picGen      uint64 // changes only when the picture does
	picHash     uint64
	model       gpl16250.Model
	fwNAND      string // the firmware's NAND file (the pristine image for states)
	liveNAND    string // the console's own NAND, kept in Storage
	saveMu      sync.Mutex
	nandChanged bool // the flash has changes not yet written to Storage
	lastSave    time.Time
	namer       mgNamer  // the child's name chosen in Hopper (MobiGo 2)
	eraser      mgEraser // games whose saves are being reset (MobiGo 2)
	erased      bool     // the flash holds those games' saves no more
	pnp         bool     // a GeneralPlus Plug & Play TV game, not a MobiGo
	swapAB      bool     // its A and B buttons are the other way round
	aimFire     bool     // the mouse button holds a light gun's trigger
	lost        int      // evidence the program runs through blank memory
	inCart      int      // evidence the cartridge's own program is running (not the console's menus)
	// 48 kHz to 32 kHz
	rsPos  float64
	rsPrev [2]int16
	pcm    []byte
}

// MobiGo firmware sizes.
const (
	mgInternalROM = 131072
	mgSPI         = 2097152
	mgNAND        = 138412032
)

// MobiGo2Firmware finds the three MobiGo 2 images in dir by their sizes:
// the 128 KiB internal ROM, the 2 MiB SPI flash and the 132 MiB NAND.
func MobiGo2Firmware(dir string) (rom, spi, nand string, err error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", "", "", fmt.Errorf("the folder %s does not exist yet", dir)
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		p := filepath.Join(dir, e.Name())
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		switch fi.Size() {
		case mgInternalROM:
			rom = p
		case mgSPI:
			spi = p
		case mgNAND:
			nand = p
		}
	}
	var miss []string
	if rom == "" {
		miss = append(miss, "the internal ROM (128 KB)")
	}
	if spi == "" {
		miss = append(miss, "the SPI flash (2 MB)")
	}
	if nand == "" {
		miss = append(miss, "the NAND flash (132 MB)")
	}
	if len(miss) != 0 {
		return "", "", "", errors.New("missing " + strings.Join(miss, ", "))
	}
	return rom, spi, nand, nil
}

// MobiGo1Firmware finds the MobiGo's 8 MiB (or 2 MiB) system ROM in dir.
func MobiGo1Firmware(dir string) (string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("the folder %s does not exist yet", dir)
	}
	var names []string
	for _, e := range ents {
		if fi, err := os.Stat(filepath.Join(dir, e.Name())); err == nil && !fi.IsDir() && (fi.Size() == 0x800000 || fi.Size() == 0x200000) {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return "", errors.New("no MobiGo system ROM (an 8 MB file) was found")
	}
	sort.Strings(names)
	return filepath.Join(dir, names[0]), nil
}

// MobiGoCartOK checks that a file can be a MobiGo cartridge (a NOR dump of
// 1 to 16 MiB).
func MobiGoCartOK(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Size() >= 1<<20 && fi.Size() <= 16<<20 && fi.Size()%2 == 0
}

// StartMobiGo turns on a MobiGo 2 (model2) or MobiGo with the firmware in
// fwDir, the cartridge at cart (or none) and its own storage in storageDir.
func StartMobiGo(model2 bool, fwDir, cart, storageDir string) (*Session, error) {
	var fw gpl16250.Firmware
	c := &mobigoCore{pix: make([]byte, gpl16250.W*gpl16250.H*4)}
	if model2 {
		rom, spi, nand, err := MobiGo2Firmware(fwDir)
		if err != nil {
			return nil, err
		}
		if fw.InternalROM, err = os.ReadFile(rom); err != nil {
			return nil, err
		}
		if fw.SPI, err = os.ReadFile(spi); err != nil {
			return nil, err
		}
		c.fwNAND = nand
		if storageDir != "" { // none: nothing is kept (tests)
			c.liveNAND = filepath.Join(storageDir, "nand.bin")
		}
		if b, err := os.ReadFile(c.liveNAND); c.liveNAND != "" && err == nil && len(b) == mgNAND {
			fw.NAND = b
		} else if b, err := os.ReadFile(c.liveNAND + ".bak"); c.liveNAND != "" && err == nil && len(b) == mgNAND {
			fw.NAND = b
		} else if fw.NAND, err = os.ReadFile(nand); err != nil {
			return nil, err
		}
		if storageDir != "" {
			c.namer = newMGNamer(MobiGoName(storageDir), fw.NAND)
			c.eraser = newMGEraser(storageDir, fw.NAND)
			if c.eraser.on && c.eraser.done { // none of those saves is left
				mgWriteErased(storageDir, nil)
			}
		}
	} else {
		rom, err := MobiGo1Firmware(fwDir)
		if err != nil {
			return nil, err
		}
		if fw.BoardROM, err = os.ReadFile(rom); err != nil {
			return nil, err
		}
		c.model = gpl16250.MobiGo1
	}
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: gpl16250.W, nativeH: gpl16250.H}
	if cart != "" {
		b, err := os.ReadFile(cart)
		if err != nil {
			return nil, err
		}
		fw.Cart = b
		s.cartName = filepath.Base(cart)
	}
	m, err := gpl16250.New(fw)
	if err != nil {
		return nil, err
	}
	c.m = m
	c.lastSave = time.Now()
	c.store = &s.store
	s.mg = c
	s.rw.every = 60
	go s.mobigoLoop()
	return s, nil
}

// saveNAND writes the console's flash to storage when it changed, keeping
// the previous copy as .bak. Called with the session lock held (it copies
// the flash and writes in the background) or after the loop has stopped.
func (c *mobigoCore) saveNAND(wait bool) {
	if c.liveNAND == "" || !(c.m.Bus.NAND.Dirty || c.nandChanged) {
		return
	}
	data := append([]byte(nil), c.m.Bus.NAND.Bytes...)
	erased := c.erased // the games being reset have no saves in data
	c.m.Bus.NAND.Dirty, c.nandChanged = false, false
	c.lastSave = time.Now()
	write := func() {
		c.saveMu.Lock()
		defer c.saveMu.Unlock()
		os.MkdirAll(filepath.Dir(c.liveNAND), 0o755)
		if _, err := os.Stat(c.liveNAND); err == nil {
			os.Remove(c.liveNAND + ".bak")
			os.Rename(c.liveNAND, c.liveNAND+".bak")
		}
		err := writeSynced(c.liveNAND+".tmp", data)
		if err == nil {
			err = os.Rename(c.liveNAND+".tmp", c.liveNAND)
		}
		if err == nil && erased {
			err = mgWriteErased(filepath.Dir(c.liveNAND), nil)
		}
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

// resample turns the machine's 48 kHz stereo into AudioRate (32 kHz) bytes.
func (c *mobigoCore) resample(in []int16) []byte {
	out := c.pcm[:0]
	step := float64(gpl16250.AudioRate) / float64(AudioRate)
	for i := 0; i+1 < len(in); i += 2 {
		cur := [2]int16{in[i], in[i+1]}
		for c.rsPos < 1 {
			f := c.rsPos
			for ch := 0; ch < 2; ch++ {
				v := int16(float64(c.rsPrev[ch])*(1-f) + float64(cur[ch])*f)
				out = append(out, byte(v), byte(v>>8))
			}
			c.rsPos += step
		}
		c.rsPos--
		c.rsPrev = cur
	}
	c.pcm = out
	return out
}

func (s *Session) mobigoLoop() {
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
		s.mu.Lock()
		paused, turbo := s.paused || s.crash != "", s.turbo
		if !paused && s.mg.m.Asleep() {
			// Switched itself off: a dark screen until the next touch or key.
			s.fmu.Lock()
			for i := range s.mg.pix {
				if i&3 == 3 {
					s.mg.pix[i] = 255
				} else {
					s.mg.pix[i] = 0
				}
			}
			s.mg.frames++
			if picChange(s.mg.pix, &s.mg.picHash) {
				s.mg.picGen++
			}
			s.fmu.Unlock()
			s.mg.saveNAND(false)
			s.mu.Unlock()
			time.Sleep(50 * time.Millisecond)
			next = time.Now()
			continue
		}
		if !paused && s.rewinding {
			if s.rwPhase%s.rw.step() == 0 {
				if raw := s.rw.back(); raw != nil && s.mg.m.RestoreCore(raw) == nil {
					s.fmu.Lock()
					for i, v := range s.mg.m.Video.Pixels {
						s.mg.pix[4*i], s.mg.pix[4*i+1], s.mg.pix[4*i+2], s.mg.pix[4*i+3] = byte(v>>16), byte(v>>8), byte(v), 255
					}
					s.mg.frames++
					if picChange(s.mg.pix, &s.mg.picHash) {
						s.mg.picGen++
					}
					s.fmu.Unlock()
					s.mg.m.Audio.Out = s.mg.m.Audio.Out[:0]
					s.frameDone()
					select {
					case s.frameCh <- struct{}{}:
					default:
					}
				}
			}
			s.rwPhase++
		} else if !paused {
			c := s.mg
			m := c.m
			i0 := m.CPU.Insns
			t0 := time.Now()
			if !s.guard(func() { m.RunCycles(m.Bus.SystemClockHz() / 60) }) {
				s.mu.Unlock()
				continue
			}
			if d := time.Since(t0); d > 0 {
				s.hostMIPS = s.hostMIPS*0.95 + float64(m.CPU.Insns-i0)/d.Seconds()/1e6*0.05
			}
			if m.CPU.LPC() >= 0x200000 { // cartridge memory (and the MobiGo 1's game)
				c.inCart = min(c.inCart+2, 120)
			} else {
				c.inCart = max(c.inCart-1, 0)
			}
			if blankAt(m.Bus, m.CPU.LPC()) {
				c.lost++
			} else {
				c.lost = max(c.lost-3, 0)
			}
			if (m.CPU.Fault != nil || c.lost >= 120) && !s.off {
				s.setOff(true)
				what := "The MobiGo"
				if c.pnp {
					what = "The game"
				}
				if m.CPU.Fault != nil {
					s.offWhy = what + " stopped: its program reached an instruction it does not have."
				} else {
					s.offWhy = what + " stopped: its program ran off into blank memory and cannot recover."
				}
				s.offWhy += " If this happens with one cartridge only, that cartridge's file may be a damaged dump: try another copy of it."
			}
			c.namer.apply(m.Bus)
			if c.eraser.apply(m.Bus) {
				c.erased, c.nandChanged = true, true
			}
			if len(m.Audio.Out) != 0 {
				s.audioIn(c.resample(m.Audio.Out))
				m.Audio.Out = m.Audio.Out[:0]
			}
			s.fmu.Lock()
			if m.Video.Compose(m.Bus, m.CPU, true) {
				for i, v := range m.Video.Pixels {
					c.pix[4*i], c.pix[4*i+1], c.pix[4*i+2], c.pix[4*i+3] = byte(v>>16), byte(v>>8), byte(v), 255
				}
			}
			c.frames++
			if picChange(c.pix, &c.picHash) {
				c.picGen++
			}
			s.fmu.Unlock()
			if m.Bus.NAND.Dirty {
				// The flash was written (a game saved): going back before
				// this would leave the machine and its flash disagreeing.
				m.Bus.NAND.Dirty, c.nandChanged = false, true
				s.rw.reset()
			}
			if s.rwOn {
				s.rw.tick(m.CaptureCore)
			}
			if time.Since(c.lastSave) > 2*time.Minute {
				c.saveNAND(false)
			}
			s.frameDone()
			select {
			case s.frameCh <- struct{}{}:
			default:
			}
		}
		s.mu.Unlock()
		if paused {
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

func (s *Session) mobigoFrame() (pix []byte, w, h int, on bool, gen uint64) {
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.mg
	if len(s.frame) != len(c.pix) {
		s.frame = make([]byte, len(c.pix))
	}
	if s.fseq != c.picGen || s.fgen == 0 {
		copy(s.frame, c.pix)
		s.fseq = c.picGen
		s.fgen = c.picGen<<1 | 1
	}
	return s.frame, gpl16250.W, gpl16250.H, true, s.fgen
}

// IsMobiGo reports whether this session is a MobiGo or MobiGo 2.
func (s *Session) IsMobiGo() bool { return s.mg != nil && !s.mg.pnp }

// Upright reports a console whose picture is never turned and which has no
// tablet controls (ClickStart, MobiGo, V.Reader).
func (s *Session) Upright() bool { return s.small() }

// MobiGoKeys are the console's keys, by name, with their place in its
// key matrix (row, column).
var MobiGoKeys = map[string][2]int{
	"t": {0, 0}, "y": {0, 1}, "u": {0, 2}, "i": {0, 3}, "o": {0, 4}, "p": {0, 5}, "w": {0, 6}, "e": {0, 7}, "r": {0, 8},
	"f": {1, 0}, "g": {1, 1}, "h": {1, 2}, "j": {1, 3}, "k": {1, 4}, "l": {1, 5}, "a": {1, 6}, "s": {1, 7}, "d": {1, 8},
	"c": {2, 0}, "v": {2, 1}, "b": {2, 2}, "n": {2, 3}, "m": {2, 4}, "delete": {2, 5}, "caps": {2, 6}, "z": {2, 7}, "x": {2, 8},
	"keyleft": {3, 0}, "space": {3, 1}, "power": {3, 2}, "left": {3, 3}, "up": {3, 4}, "ok": {3, 5}, "q": {3, 6}, "num": {3, 7},
	"keyright": {4, 0}, "enter": {4, 1}, "exit": {4, 2}, "right": {4, 3}, "down": {4, 4}, "help": {4, 5},
	"brightness": {4, 6}, "voldown": {4, 7}, "volup": {4, 8}, "question": {5, 5},
}

// MobiGoKey presses or releases a key named as in MobiGoKeys.
func (s *Session) MobiGoKey(name string, down bool) {
	k, ok := MobiGoKeys[name]
	if s.mg == nil || !ok {
		return
	}
	s.mu.Lock()
	if s.mg.m.Asleep() {
		if down {
			s.mg.m.Wake()
		}
	} else {
		s.mg.m.Bus.SetMatrixKey(k[0], k[1], down)
	}
	s.mu.Unlock()
}

// MobiGoTilt tilts the console (0 left, 1 right, 2 up, 3 down).
func (s *Session) MobiGoTilt(dir int, down bool) {
	if s.mg == nil {
		return
	}
	s.mu.Lock()
	s.mg.m.Bus.Accel.SetDirection(dir, down)
	s.mu.Unlock()
}

// mobigoTouch presses the touch screen at screen pixel x, y.
func (s *Session) mobigoTouch(x, y int, down bool) {
	x = min(max(x, 0), gpl16250.W-1)
	y = min(max(y, 0), gpl16250.H-1)
	if s.mg.pnp {
		s.pnpAim(x, y, down)
		return
	}
	// The panel's electrodes run opposite to the screen (the retail
	// calibration recovered from the firmware).
	const xMin, xMax, yMin, yMax = 0x0186, 0x0e80, 0x02b6, 0x0d5c
	ax := uint16(xMax - x*(xMax-xMin)/(gpl16250.W-1))
	ay := uint16(yMax - y*(yMax-yMin)/(gpl16250.H-1))
	s.mu.Lock()
	if s.mg.m.Model == gpl16250.MobiGo1 { // its panel is wired and calibrated differently
		ax, ay = gpl16250.MobiGo1Touch(x, y)
	}
	if s.mg.m.Asleep() {
		if down {
			s.mg.m.Wake()
		}
		s.mu.Unlock()
		return
	}
	b := s.mg.m.Bus
	if down {
		b.SetTouch(true, ax, ay)
	} else {
		b.SetTouch(false, b.TouchADCX, b.TouchADCY)
	}
	s.mu.Unlock()
}

func (s *Session) mobigoStop() {
	close(s.stop)
	<-s.done
	s.mg.saveNAND(true)
	s.mg.saveMu.Lock() // let a background save finish
	s.mg.saveMu.Unlock()
}

func (s *Session) mobigoSave(path, version string, done func(error)) bool {
	var pristine []byte
	if s.mg.fwNAND != "" {
		var err error
		if pristine, err = os.ReadFile(s.mg.fwNAND); err != nil {
			if done != nil {
				done(err)
			}
			return false
		}
	}
	s.mu.Lock()
	st := s.mg.m.CaptureState(pristine)
	info := StateInfo{Version: version, Cart: s.cartName, Saved: time.Now(), Uptime: float64(s.mg.frames) / 60}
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

func (s *Session) mobigoLoad(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := gpl16250.ReadState(f, false)
	if err != nil {
		return "", err
	}
	var info StateInfo
	json.Unmarshal(st.Meta, &info)
	var pristine []byte
	if s.mg.fwNAND != "" {
		if pristine, err = os.ReadFile(s.mg.fwNAND); err != nil {
			return "", err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if info.Cart != s.cartName {
		what := "the console with no cartridge"
		if info.Cart != "" {
			what = info.Cart
		}
		return "", fmt.Errorf("this state belongs to %s; start that first", what)
	}
	if err := s.mg.m.RestoreState(st, pristine); err != nil {
		return "", err
	}
	s.mg.frames = uint64(info.Uptime * 60)
	s.rw.reset()
	s.amu.Lock()
	s.abuf = s.abuf[:0]
	s.amu.Unlock()
	return info.Cart, nil
}

// pnpAim points a Plug & Play light gun with the mouse: the pointer places
// the blaster's lights in the game's camera picture and a press fires. One
// camera pixel is about 4.2 screen pixels; the camera's centre (64, 48)
// puts the crosshair at 170, 127 in Toy Story Mania (trigger A) and at
// 143, 95 in Star Wars (trigger B), told apart by their NAND layout.
func (s *Session) pnpAim(x, y int, down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.mg.m.Bus
	if !b.CameraOn() {
		return
	}
	cx, cy, fire := 170, 127, "a"
	if !b.NAND.LoaderRepeated() {
		cx, cy, fire = 143, 95, "b"
	}
	b.SetAim(64+(x-cx)*10/42, 48+(y-cy)*10/42)
	if down != s.mg.aimFire {
		s.mg.aimFire = down
		gpPlugNPlayButton(b, fire, down, false)
	}
}

// WantsPointer reports whether the game follows the mouse without a press
// (a Plug & Play light gun).
func (s *Session) WantsPointer() bool {
	if s.mg == nil || !s.mg.pnp {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mg.m.Bus.CameraOn()
}

// blankAt reports a program counter in blank memory: a run of words that are
// all 0x0000 or all 0xFFFF (erased flash), which no program executes.
func blankAt(b *gpl16250.Bus, pc uint32) bool {
	if pc >= 0x6ff0 && pc < 0x8010 { // near the registers: reading may act
		return false
	}
	w := b.ReadCode(pc)
	if w != 0 && w != 0xffff {
		return false
	}
	run := func(step int32) bool {
		for i := int32(1); i <= 4; i++ {
			if b.ReadCode(uint32(int32(pc)+i*step)&0x3fffff) != w {
				return false
			}
		}
		return true
	}
	return run(1) || run(-1)
}
