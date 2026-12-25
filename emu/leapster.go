package emu

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"leapemu/systems/leapster"
	"leapemu/systems/lf2000"
)

// leapsterCore is a running Leapster (2003) on emu.FrameCore.
type leapsterCore struct {
	m *leapster.Machine

	mu   sync.Mutex
	keys map[string]bool
	pad  uint32 // buttons held on a PC controller (leapster.Btn* bits)
	pen  leapster.Pen

	save       string // where the cartridge's save EEPROM is kept
	savedBytes []byte // what was last written there

	leapsterSeat // who else may work the controls (only in some builds)
}

// LeapsterFirmware finds the Leapster's BaseROM in dir: a 2 MB (Leapster)
// or 8 MB (Leapster2) file with "Leapster BaseROM" in it. The original's
// 155-10072 is preferred when there are several.
func LeapsterFirmware(dir string) (string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", errors.New("the folder " + dir + " does not exist yet: put the Leapster's BaseROM (a 2 MB .bin file, such as 155-10072-a.bin) in it")
	}
	var found []string
	for _, e := range ents {
		fi, err := e.Info()
		if err != nil || e.IsDir() || (fi.Size() != 2<<20 && fi.Size() != 8<<20) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err == nil && bytes.Contains(b, []byte("Leapster BaseROM")) {
			found = append(found, e.Name())
		}
	}
	if len(found) == 0 {
		return "", errors.New("no Leapster BaseROM (a 2 MB .bin file with \"Leapster BaseROM\" in it) was found in " + dir)
	}
	sort.Slice(found, func(i, j int) bool {
		pi, pj := strings.HasPrefix(found[i], "155-"), strings.HasPrefix(found[j], "155-")
		if pi != pj {
			return pi
		}
		return found[i] < found[j]
	})
	return filepath.Join(dir, found[0]), nil
}

// LeapsterCartOK checks that a file looks like a Leapster cartridge dump:
// a .bin of 1 to 16 MB, or a .zip holding one.
func LeapsterCartOK(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".bin":
		fi, err := os.Stat(path)
		return err == nil && fi.Size() >= 1<<20 && fi.Size() <= 16<<20
	case ".zip":
		_, err := leapsterZipEntry(path)
		return err == nil
	}
	return false
}

// leapsterZipEntry finds the cartridge image in a .zip: its biggest .bin
// of 1 to 16 MB.
func leapsterZipEntry(path string) (*zip.File, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	var e *zip.File
	for _, f := range z.File {
		n := f.UncompressedSize64
		if strings.EqualFold(filepath.Ext(f.Name), ".bin") && n >= 1<<20 && n <= 16<<20 && (e == nil || n > e.UncompressedSize64) {
			e = f
		}
	}
	if e == nil {
		return nil, errors.New("no Leapster cartridge image (.bin) in the zip")
	}
	return e, nil
}

// readLeapsterCart reads a cartridge image, from inside a .zip too.
func readLeapsterCart(path string) ([]byte, error) {
	if !strings.EqualFold(filepath.Ext(path), ".zip") {
		return os.ReadFile(path)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	e, err := leapsterZipEntry(path)
	if err != nil {
		return nil, err
	}
	for _, f := range z.File {
		if f.Name == e.Name {
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer r.Close()
			return io.ReadAll(r)
		}
	}
	return nil, errors.New("the zip changed while it was read")
}

// StartLeapster turns on a Leapster with the BaseROM in fwDir, saves kept
// in storeDir, and the cartridge at cart (or none: the BaseROM's own
// screens).
func StartLeapster(fwDir, storeDir, cart string) (*Session, error) {
	p, err := LeapsterFirmware(fwDir)
	if err != nil {
		return nil, err
	}
	bios, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var rom []byte
	if cart != "" {
		if rom, err = readLeapsterCart(cart); err != nil {
			return nil, err
		}
	}
	m, err := leapster.New(bios, rom)
	if err != nil {
		return nil, err
	}
	c := &leapsterCore{m: m, keys: map[string]bool{}}
	name := ""
	if cart != "" {
		name = filepath.Base(cart)
		if storeDir != "" {
			os.MkdirAll(storeDir, 0o755)
			c.save = filepath.Join(storeDir, strings.TrimSuffix(name, filepath.Ext(name))+".eeprom")
			if b, err := os.ReadFile(c.save); err == nil && len(b) > 0 {
				m.EEPROM, m.ConsoleEEPROM = splitLeapsterSave(b)
				c.savedBytes = append([]byte(nil), b...)
			}
		}
	}
	c.openSeat()
	s := StartFrameCore(c, name)
	s.lst = c
	return s, nil
}

func (c *leapsterCore) RunFrame() {
	c.mu.Lock()
	var b uint32
	for name, on := range c.keys {
		if on {
			b |= leapster.ButtonBits[name]
		}
	}
	c.m.Buttons, c.m.Pen = c.seated(b|c.pad, c.pen)
	c.mu.Unlock()
	c.m.RunFrame()
}

// TakeAudio: the music and sound effects (speech is not decoded yet).
func (c *leapsterCore) TakeAudio() []byte { return c.m.TakeAudio() }

func (c *leapsterCore) Screen(dst []byte) ([]byte, int, int) {
	w, h := leapster.LCDWidth, leapster.LCDHeight
	if len(dst) != w*h*4 {
		dst = make([]byte, w*h*4)
	}
	if c.m.Frame == nil {
		for i := 0; i < len(dst); i += 4 {
			dst[i], dst[i+1], dst[i+2], dst[i+3] = 0, 0, 0, 255
		}
		return dst, w, h
	}
	for i, p := range c.m.Frame {
		dst[i*4], dst[i*4+1], dst[i*4+2], dst[i*4+3] = byte(p>>16), byte(p>>8), byte(p), 255
	}
	return dst, w, h
}

// Button: the play bar's arrows are the d-pad and Home the Home button.
func (c *leapsterCore) Button(b lf2000.Button, down bool) {
	if n := map[lf2000.Button]string{lf2000.BtnUp: "up", lf2000.BtnDown: "down", lf2000.BtnLeft: "left", lf2000.BtnRight: "right",
		lf2000.BtnHome: "home", lf2000.BtnVolUp: "volup", lf2000.BtnVolDown: "voldown"}[b]; n != "" {
		c.mu.Lock()
		c.keys[n] = down
		c.mu.Unlock()
	}
}

// Touch: the mouse is the stylus.
func (c *leapsterCore) Touch(x, y int, down bool) {
	c.mu.Lock()
	c.pen = leapster.Pen{X: x, Y: y, Down: down}
	c.mu.Unlock()
}

// Keep writes the save file out when the cartridge's or the console's
// save EEPROM has changed: the cartridge's 64 KB, then the console's.
func (c *leapsterCore) Keep() {
	if c.save == "" || c.m.EEPROM == nil && c.m.ConsoleEEPROM == nil {
		return
	}
	cart, cons := c.m.EEPROM, c.m.ConsoleEEPROM
	if cart == nil {
		cart = leapster.BlankEEPROM()
	}
	if cons == nil {
		cons = leapster.DefaultEEPROM()
	}
	b := append(append([]byte(nil), cart...), cons...)
	if bytes.Equal(b, c.savedBytes) {
		return
	}
	if writeStateFile(c.save, func(f *os.File) error { _, err := f.Write(b); return err }) == nil {
		c.savedBytes = b
	}
}

// splitLeapsterSave reads a save file: the cartridge's EEPROM and then
// the console's. Files from before the two were kept apart hold one
// memory with both mixed: it becomes the console's (with a calibration
// put back if it has none) and, with the calibration areas erased, the
// cartridge's.
func splitLeapsterSave(b []byte) (cart, cons []byte) {
	n := leapster.EEPROMSize
	if len(b) == 2*n {
		cart = append([]byte(nil), b[:n]...)
		cons = append([]byte(nil), b[n:]...)
		leapster.FixCalibration(cons)
		return
	}
	cons = leapster.DefaultEEPROM()
	copy(cons, b)
	leapster.FixCalibration(cons)
	cart = leapster.BlankEEPROM()
	if len(b) > 96 {
		copy(cart[96:], b[96:])
	}
	return
}

// IsLeapster reports whether this session is a Leapster.
func (s *Session) IsLeapster() bool { return s.lst != nil }

// LeapsterKey presses a Leapster button by name (see
// leapster.ButtonBits).
func (s *Session) LeapsterKey(name string, down bool) {
	if s.lst == nil {
		return
	}
	s.lst.mu.Lock()
	s.lst.keys[name] = down
	s.lst.mu.Unlock()
}

// LeapsterPad sets the buttons held on the PC controller (as
// leapster.ButtonBits values).
func (s *Session) LeapsterPad(bits uint32) {
	if s.lst == nil {
		return
	}
	s.lst.mu.Lock()
	s.lst.pad = bits
	s.lst.mu.Unlock()
}

// LeapsterConsole is what the cartridge has written to its debug serial
// port.
func (s *Session) LeapsterConsole() string {
	if s.lst == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return string(s.lst.m.Console)
}

const leapsterStateMagic = "HOPPER-LST-STATE"

// CaptureState takes the machine's state now.
func (c *leapsterCore) CaptureState(meta []byte) io.WriterTo {
	var buf bytes.Buffer
	buf.WriteString(leapsterStateMagic)
	var n [4]byte
	binary.LittleEndian.PutUint32(n[:], uint32(len(meta)))
	buf.Write(n[:])
	buf.Write(meta)
	c.m.WriteState(&buf)
	return &buf
}

// ReadState reads what CaptureState wrote.
func (c *leapsterCore) ReadState(r io.Reader) ([]byte, func() error, error) {
	meta, err := readLeapsterStateHead(r)
	if err != nil {
		return nil, nil, err
	}
	rest, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}
	return meta, func() error {
		if err := c.m.ReadState(bytes.NewReader(rest)); err != nil {
			return err
		}
		c.mu.Lock()
		c.reseat()
		c.mu.Unlock()
		return nil
	}, nil
}

func readLeapsterStateHead(r io.Reader) ([]byte, error) {
	magic := make([]byte, len(leapsterStateMagic))
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != leapsterStateMagic {
		return nil, errors.New("not a Leapster save state")
	}
	var n [4]byte
	if _, err := io.ReadFull(r, n[:]); err != nil {
		return nil, err
	}
	ln := binary.LittleEndian.Uint32(n[:])
	if ln > 1<<20 {
		return nil, errors.New("not a Leapster save state")
	}
	meta := make([]byte, ln)
	if _, err := io.ReadFull(r, meta); err != nil {
		return nil, err
	}
	return meta, nil
}

// readLeapsterStateInfo reads a Leapster save state's description.
func readLeapsterStateInfo(f *os.File) (*StateInfo, bool) {
	meta, err := readLeapsterStateHead(f)
	if err != nil {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(meta, info)
	return info, true
}
