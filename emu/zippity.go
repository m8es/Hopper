package emu

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/systems/zippity"
)

// The Zippity's NAND dump and cartridge dump sizes.
const (
	zippityNANDSize = 131072 * 2112 // MT29F2G08: 2 KB pages with their spare bytes
	zippityCartSize = 131072 * 528  // 64 MB cartridge: 512-byte pages with their spare bytes
)

// zippityCore is a running Zippity.
type zippityCore struct {
	m        *zippity.Machine
	pix      []byte
	pw, ph   int
	picGen   uint64
	frames   uint64
	nand     string // where the console's NAND, as the console changed it, is kept
	saved    time.Time
	heldMask uint32 // the remote's buttons held
}

// ZippityFirmware finds the Zippity's NAND dump (276,824,064 bytes) in dir.
func ZippityFirmware(dir string) (string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", errors.New("the folder " + dir + " does not exist yet: put the Zippity's NAND dump (a 276,824,064-byte .bin file) in it")
	}
	for _, e := range ents {
		if fi, err := os.Stat(filepath.Join(dir, e.Name())); err == nil && !fi.IsDir() && fi.Size() == zippityNANDSize {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", errors.New("no Zippity NAND dump (a 276,824,064-byte .bin file) was found in " + dir)
}

// ZippityCartOK checks that a file looks like a Zippity cartridge dump: a
// .bin of 69,206,016 bytes.
func ZippityCartOK(path string) bool {
	if !strings.EqualFold(filepath.Ext(path), ".bin") {
		return false
	}
	fi, err := os.Stat(path)
	return err == nil && fi.Size() == zippityCartSize
}

// StartZippity turns on a Zippity with the NAND dump in fwDir, keeping the
// console's own changes to its NAND in storeDir, and the cartridge at cart
// (or none).
func StartZippity(fwDir, storeDir, cart string) (*Session, error) {
	p, err := ZippityFirmware(fwDir)
	if err != nil {
		return nil, err
	}
	c := &zippityCore{saved: time.Now()}
	if storeDir != "" {
		os.MkdirAll(storeDir, 0o755)
		c.nand = filepath.Join(storeDir, "NAND.bin")
	}
	var nand []byte
	if c.nand != "" {
		if b, err := os.ReadFile(c.nand); err == nil && len(b) == zippityNANDSize {
			nand = b
		}
	}
	if nand == nil {
		if nand, err = os.ReadFile(p); err != nil {
			return nil, err
		}
	}
	c.m = zippity.New(nand)
	c.m.UseTranslator() // about twice as fast; the interpreter where it can't be
	if cart != "" {
		b, err := os.ReadFile(cart)
		if err != nil {
			return nil, err
		}
		c.m.InsertCart(b)
	}
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: zippity.ScreenW, nativeH: zippity.ScreenH}
	s.zp = c
	if cart != "" {
		s.cartName = filepath.Base(cart)
	}
	go s.zippityLoop()
	return s, nil
}

func (s *Session) zippityLoop() {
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
		c := s.zp
		if !paused && !s.off {
			if s.guard(c.m.RunFrame) {
				c.frames++
				if pcm := c.m.TakeAudio(); len(pcm) > 0 && !turbo {
					s.audioIn(pcm)
				}
				s.fmu.Lock()
				c.draw()
				s.fmu.Unlock()
				s.frameDone()
				select {
				case s.frameCh <- struct{}{}:
				default:
				}
			}
		}
		idle := paused || s.off || s.crash != ""
		s.mu.Unlock()
		s.pace.busy(time.Since(iterAt))
		if idle {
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

func (c *zippityCore) draw() {
	pic, w, h := c.m.Picture()
	if pic == nil {
		w, h = zippity.ScreenW, zippity.ScreenH
	}
	if len(c.pix) != w*h*4 {
		c.pix = make([]byte, w*h*4)
	}
	c.pw, c.ph = w, h
	for i := 0; i < w*h; i++ {
		var v uint32
		if pic != nil {
			v = pic[i]
		}
		c.pix[4*i], c.pix[4*i+1], c.pix[4*i+2], c.pix[4*i+3] = byte(v>>16), byte(v>>8), byte(v), 0xFF
	}
	c.picGen++
}

func (s *Session) zippityFrame() (pix []byte, w, h int, on bool, gen uint64) {
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.zp
	w, h = zippity.ScreenW, zippity.ScreenH
	if c.pix == nil {
		return nil, w, h, false, 0
	}
	w, h = c.pw, c.ph
	if len(s.frame) != len(c.pix) {
		s.frame = make([]byte, len(c.pix))
	}
	if s.fseq != c.picGen || s.fgen == 0 {
		copy(s.frame, c.pix)
		s.fseq = c.picGen
		s.fgen = c.picGen<<1 | 1
	}
	return s.frame, w, h, true, s.fgen
}

func (s *Session) zippityStop() {
	close(s.stop)
	<-s.done
	s.mu.Lock()
	if c := s.zp; c.nand != "" && c.m.NANDDirty {
		c.m.NANDDirty = false
		writeStateFile(c.nand, func(f *os.File) error { _, err := f.Write(c.m.NAND); return err })
	}
	s.mu.Unlock()
}

func (s *Session) zippityUptime() time.Duration { return time.Duration(s.zp.frames) * time.Second / 60 }

// IsZippity reports whether this session is a Zippity.
func (s *Session) IsZippity() bool { return s.zp != nil }

// zippityButtons are the remote's buttons by name, as bits of the packet.
// Which button each bit is on the real remote is not known yet.
var zippityButtons = map[string]uint32{
	"up": 1 << 0, "down": 1 << 1, "left": 1 << 2, "right": 1 << 3, "a": 1 << 4,
	"b": 1 << 5, "c": 1 << 6, "d": 1 << 7, "e": 1 << 8, "home": 1 << 9,
}

// ZippityButton presses or lets go of a button of the first remote: "up",
// "down", "left", "right", "a"-"e" or "home".
func (s *Session) ZippityButton(name string, down bool) {
	if s.zp == nil {
		return
	}
	bit, ok := zippityButtons[name]
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.zp.held(bit, down) {
		return
	}
	s.zp.m.SetRemote(s.zp.heldMask)
}

// held records a button and reports whether anything changed.
func (c *zippityCore) held(bit uint32, down bool) bool {
	old := c.heldMask
	if down {
		c.heldMask |= bit
	} else {
		c.heldMask &^= bit
	}
	return old != c.heldMask
}

// Zippity save states: "HopperZipState\x00\x01", the details (StateInfo as
// JSON) with a 32-bit length, a half-size thumbnail (width and height, 16
// bits each, then RGBA), then the machine (zippity's SaveState) to the end.
const zpStateMagic = "HopperZipState\x00\x01"

func (s *Session) zippitySave(path, version string, done func(error)) bool {
	s.mu.Lock()
	c := s.zp
	var mach bytes.Buffer
	if err := c.m.SaveState(&mach); err != nil {
		s.mu.Unlock()
		if done != nil {
			done(err)
		}
		return false
	}
	info := StateInfo{Version: version, Cart: s.cartName, Saved: time.Now(), Uptime: float64(c.frames) / 60}
	s.fmu.Lock()
	tw, th, thumb := halfThumb(c.pix, c.pw, c.ph)
	s.fmu.Unlock()
	s.mu.Unlock()
	meta, _ := json.Marshal(info)
	go func() {
		err := writeStateFile(path, func(f *os.File) error {
			w := bufio.NewWriterSize(f, 1<<20)
			le := func(v any) { binary.Write(w, binary.LittleEndian, v) }
			w.WriteString(zpStateMagic)
			le(uint32(len(meta)))
			w.Write(meta)
			le(uint16(tw))
			le(uint16(th))
			w.Write(thumb)
			w.Write(mach.Bytes())
			return w.Flush()
		})
		if done != nil {
			done(err)
		}
	}()
	return true
}

// readZippityStateHead reads a state's details and thumbnail, leaving r at
// the machine; ok is false when the file is not a Zippity state.
func readZippityStateHead(r io.Reader) (info *StateInfo, ok bool, err error) {
	magic := make([]byte, len(zpStateMagic))
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != zpStateMagic {
		return nil, false, nil
	}
	bad := errors.New("the save state file is damaged")
	var n uint32
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil || n > 1<<20 {
		return nil, true, bad
	}
	meta := make([]byte, n)
	if _, err := io.ReadFull(r, meta); err != nil {
		return nil, true, bad
	}
	info = &StateInfo{}
	json.Unmarshal(meta, info)
	var wh [2]uint16
	if err := binary.Read(r, binary.LittleEndian, &wh); err != nil || int(wh[0])*int(wh[1]) > 1<<20 {
		return nil, true, bad
	}
	info.ThumbW, info.ThumbH = int(wh[0]), int(wh[1])
	info.Thumb = make([]byte, info.ThumbW*info.ThumbH*4)
	if _, err := io.ReadFull(r, info.Thumb); err != nil {
		return nil, true, bad
	}
	return info, true, nil
}

func (s *Session) zippityLoad(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	info, ok, err := readZippityStateHead(r)
	if !ok {
		return "", errors.New("this is not a Zippity save state")
	}
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if info.Cart != s.cartName {
		if info.Cart == "" {
			return "", errors.New("this state was saved without a cartridge; start the Zippity on its own first")
		}
		return "", fmt.Errorf("this state belongs to %s; start that cartridge first", info.Cart)
	}
	if err := s.zp.m.LoadState(r); err != nil {
		return "", err
	}
	s.zp.frames = s.zp.m.Frames()
	s.fmu.Lock()
	s.zp.draw()
	s.fmu.Unlock()
	s.setOff(false)
	return info.Cart, nil
}
