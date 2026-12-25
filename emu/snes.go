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
	"strings"
	"sync"

	"leapemu/systems/lf2000"
	"leapemu/systems/snes"
)

// snesCore is a running Super Nintendo on emu.FrameCore.
type snesCore struct {
	m    *snes.Machine
	save string // where a battery-backed cartridge's RAM is kept

	mu    sync.Mutex
	keys  map[string]bool // keyboard
	pad   uint16          // the PC controller's buttons
	padOn bool
	pad2  uint16 // a second PC controller: player 2

	snesSeat // who else may work the controller (only in some builds)
}

// snesButtons are the controller's buttons by name.
var snesButtons = map[string]uint16{
	"a": snes.BtnA, "b": snes.BtnB, "x": snes.BtnX, "y": snes.BtnY, "l": snes.BtnL, "r": snes.BtnR,
	"select": snes.BtnSelect, "start": snes.BtnStart,
	"up": snes.BtnUp, "down": snes.BtnDown, "left": snes.BtnLeft, "right": snes.BtnRight,
}

// SNESCartOK checks that a file looks like a Super Nintendo cartridge
// image (.sfc or .smc, with or without a copier header, or a .zip holding one).
func SNESCartOK(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".sfc", ".smc", ".zip":
	default:
		return false
	}
	b, err := readSNESFile(path)
	if err != nil {
		return false
	}
	_, err = snes.ParseROM(b)
	return err == nil
}

// readSNESFile reads a cartridge image, looking inside a .zip if that is
// what path is.
func readSNESFile(path string) ([]byte, error) {
	if strings.ToLower(filepath.Ext(path)) != ".zip" {
		st, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if st.Size() > 16<<20 {
			return nil, errors.New("the file is too big for a cartridge")
		}
		return os.ReadFile(path)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	for _, f := range z.File {
		switch strings.ToLower(filepath.Ext(f.Name)) {
		case ".sfc", ".smc":
		default:
			continue
		}
		if f.UncompressedSize64 > 16<<20 {
			return nil, errors.New("the cartridge in the zip is too big")
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(r)
	}
	return nil, errors.New("no .sfc or .smc file in the zip")
}

// StartSNES turns on a Super Nintendo with the cartridge at cart; a
// battery-backed cartridge's RAM is kept in storeDir.
func StartSNES(storeDir, cart string) (*Session, error) {
	if cart == "" {
		return nil, errors.New("choose a cartridge: the Super Nintendo does nothing without one")
	}
	rom, err := readSNESFile(cart)
	if err != nil {
		return nil, err
	}
	c, err := snes.ParseROM(rom)
	if err != nil {
		return nil, err
	}
	if cp := c.Coprocessor(); cp != "" && cp != "OBC1" && cp != "DSP" && cp != "SA-1" && cp != "Super FX" && cp != "Cx4" {
		return nil, errors.New("this cartridge has a " + cp + " chip, which Hopper does not have yet")
	}
	m := snes.NewWithCart(c)
	core := &snesCore{m: m, keys: map[string]bool{}}
	if storeDir != "" && c.Battery() && len(m.SRAM) > 0 {
		os.MkdirAll(storeDir, 0o755)
		core.save = filepath.Join(storeDir, strings.TrimSuffix(filepath.Base(cart), filepath.Ext(cart))+".srm")
		if b, err := os.ReadFile(core.save); err == nil {
			copy(m.SRAM, b)
		}
	}
	core.openSeat(storeDir)
	s := StartFrameCore(core, filepath.Base(cart))
	s.snes = core
	return s, nil
}

func (c *snesCore) RunFrame() {
	c.mu.Lock()
	var b uint16
	if c.padOn {
		b = c.pad
	}
	for k, on := range c.keys {
		if on {
			b |= snesButtons[k]
		}
	}
	b2 := c.pad2
	b = c.seated(b)
	c.mu.Unlock()
	// a real pad cannot press opposite directions at once; some games
	// misbehave if both arrive
	c.m.Pads[0] = snesNoOpposites(b)
	c.m.Pads[1] = snesNoOpposites(b2)
	c.m.RunFrame()
}

func (c *snesCore) TakeAudio() []byte { return c.m.TakeAudio() }

func (c *snesCore) Screen(dst []byte) ([]byte, int, int) { return c.m.Screen(dst) }

// Button: the play bar's arrows are the d-pad and Home is Start.
func (c *snesCore) Button(b lf2000.Button, down bool) {
	if n := map[lf2000.Button]string{lf2000.BtnUp: "up", lf2000.BtnDown: "down", lf2000.BtnLeft: "left", lf2000.BtnRight: "right", lf2000.BtnHome: "start"}[b]; n != "" {
		c.mu.Lock()
		c.keys[n] = down
		c.mu.Unlock()
	}
}

func (c *snesCore) Touch(x, y int, down bool) {}

func (c *snesCore) Keep() {
	c.keepSeat()
	if c.save == "" || !c.m.SRAMDirty {
		return
	}
	c.m.SRAMDirty = false
	b := append([]byte(nil), c.m.SRAM...)
	writeStateFile(c.save, func(f *os.File) error { _, err := f.Write(b); return err })
}

// IsSNES reports whether this session is a Super Nintendo.
func (s *Session) IsSNES() bool { return s.snes != nil }

// SNESKey presses or lets go of a controller button by name ("a", "b",
// "x", "y", "l", "r", "select", "start", "up", "down", "left", "right")
// from the keyboard.
func (s *Session) SNESKey(name string, down bool) {
	if s.snes == nil {
		return
	}
	s.snes.mu.Lock()
	s.snes.keys[name] = down
	s.snes.mu.Unlock()
}

// snesNoOpposites lets go of both of a pair of opposite directions.
func snesNoOpposites(b uint16) uint16 {
	if b&(snes.BtnLeft|snes.BtnRight) == snes.BtnLeft|snes.BtnRight {
		b &^= snes.BtnLeft | snes.BtnRight
	}
	if b&(snes.BtnUp|snes.BtnDown) == snes.BtnUp|snes.BtnDown {
		b &^= snes.BtnUp | snes.BtnDown
	}
	return b
}

// SNESPad2 sets the second controller from another of the PC's controllers.
func (s *Session) SNESPad2(buttons uint16) {
	if s.snes == nil {
		return
	}
	s.snes.mu.Lock()
	s.snes.pad2 = buttons
	s.snes.mu.Unlock()
}

// SNESPad sets the first controller from the PC's controller (snes.Btn*
// bits); on false, the keyboard alone plays.
func (s *Session) SNESPad(on bool, buttons uint16) {
	if s.snes == nil {
		return
	}
	s.snes.mu.Lock()
	s.snes.padOn, s.snes.pad = on, buttons
	s.snes.mu.Unlock()
}

// CaptureState takes the machine's state now (as bytes, written out later).
func (c *snesCore) CaptureState(meta []byte) io.WriterTo {
	var buf bytes.Buffer
	var n [4]byte
	binary.LittleEndian.PutUint32(n[:], uint32(len(meta)))
	buf.Write(n[:])
	buf.Write(meta)
	c.m.WriteState(&buf)
	return &buf
}

// ReadState reads what CaptureState wrote.
func (c *snesCore) ReadState(r io.Reader) ([]byte, func() error, error) {
	var n [4]byte
	if _, err := io.ReadFull(r, n[:]); err != nil {
		return nil, nil, err
	}
	ln := binary.LittleEndian.Uint32(n[:])
	if ln > 1<<20 {
		return nil, nil, errors.New("not a Super Nintendo save state")
	}
	meta := make([]byte, ln)
	if _, err := io.ReadFull(r, meta); err != nil {
		return nil, nil, err
	}
	rest, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}
	return meta, func() error {
		err := c.m.ReadState(bytes.NewReader(rest))
		if err == nil {
			c.mu.Lock()
			c.reseat()
			c.mu.Unlock()
		}
		return err
	}, nil
}

// readSNESStateInfo reads a Super Nintendo save state's description.
func readSNESStateInfo(f *os.File) (*StateInfo, bool) {
	var n [4]byte
	if _, err := io.ReadFull(f, n[:]); err != nil {
		return nil, false
	}
	ln := binary.LittleEndian.Uint32(n[:])
	if ln > 1<<20 {
		return nil, false
	}
	meta := make([]byte, ln)
	if _, err := io.ReadFull(f, meta); err != nil {
		return nil, false
	}
	magic := make([]byte, len("HOPPER-SNES-1"))
	if _, err := io.ReadFull(f, magic); err != nil || string(magic) != "HOPPER-SNES-1" {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(meta, info)
	return info, true
}
