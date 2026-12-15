package emu

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/systems/lf2000"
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
	name := ""
	if cart != "" {
		name = filepath.Base(cart)
	}
	s := StartFrameCore(c, name)
	s.zp = c // for ZippityButton and IsZippity
	return s, nil
}

// The FrameCore methods (console.go).

func (c *zippityCore) RunFrame()         { c.m.RunFrame() }
func (c *zippityCore) TakeAudio() []byte { return c.m.TakeAudio() }

// Screen draws the picture (into the core's own buffer).
func (c *zippityCore) Screen([]byte) ([]byte, int, int) {
	c.draw()
	return c.pix, c.pw, c.ph
}

// Button is the play bar's pad and Home on the first remote.
func (c *zippityCore) Button(b lf2000.Button, down bool) {
	n := map[lf2000.Button]string{lf2000.BtnUp: "up", lf2000.BtnDown: "down", lf2000.BtnLeft: "left", lf2000.BtnRight: "right", lf2000.BtnHome: "home"}[b]
	if bit, ok := zippityButtons[n]; ok && c.held(bit, down) {
		c.m.SetRemote(c.heldMask)
	}
}

// Touch: the Zippity has no touch screen.
func (c *zippityCore) Touch(int, int, bool) {}

// Keep does nothing while it runs: the NAND is 264 MB, so it is written
// out only when the Zippity is turned off (Close).
func (c *zippityCore) Keep() {}

// Close writes the console's NAND out if the console changed it.
func (c *zippityCore) Close() error {
	if c.nand != "" && c.m.NANDDirty {
		c.m.NANDDirty = false
		return writeStateFile(c.nand, func(f *os.File) error { _, err := f.Write(c.m.NAND); return err })
	}
	return nil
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
}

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

// CaptureState takes the machine's state and a thumbnail now; the file is
// written later.
func (c *zippityCore) CaptureState(meta []byte) io.WriterTo {
	var mach bytes.Buffer
	err := c.m.SaveState(&mach)
	tw, th, thumb := halfThumb(c.pix, c.pw, c.ph)
	return writerFunc(func(f io.Writer) (int64, error) {
		if err != nil {
			return 0, err
		}
		w := bufio.NewWriterSize(f, 1<<20)
		le := func(v any) { binary.Write(w, binary.LittleEndian, v) }
		w.WriteString(zpStateMagic)
		le(uint32(len(meta)))
		w.Write(meta)
		le(uint16(tw))
		le(uint16(th))
		w.Write(thumb)
		w.Write(mach.Bytes())
		return int64(w.Buffered()), w.Flush()
	})
}

// writerFunc is a function as an io.WriterTo.
type writerFunc func(w io.Writer) (int64, error)

func (f writerFunc) WriteTo(w io.Writer) (int64, error) { return f(w) }

// ReadState reads a Zippity state's head; restore reads the machine.
func (c *zippityCore) ReadState(r io.Reader) ([]byte, func() error, error) {
	br := bufio.NewReaderSize(r, 1<<20)
	info, ok, err := readZippityStateHead(br)
	if !ok {
		return nil, nil, errors.New("this is not a Zippity save state")
	}
	if err != nil {
		return nil, nil, err
	}
	meta, _ := json.Marshal(info)
	return meta, func() error { return c.m.LoadState(br) }, nil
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
