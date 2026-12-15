package emu

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"leapemu/systems/lf2000"
	"leapemu/systems/pixter"
)

// pixterCore is a running Pixter: a Pixter Color (m) or an original
// Pixter (cl).
type pixterCore struct {
	m       *pixter.Color
	cl      *pixter.Classic
	mm      *pixter.Multi
	pix     []byte // RGBA of the last picture
	picGen  uint64
	resamp  float64
	flash   string            // where the save chip is kept
	flash2  string            // the Pixter Plus's flash
	files   *pixter.FileTunes // the cartridge's melodies, read from its file
	savedAt uint64            // frame of the last flash write-out
}

// PixterDump reads a .pci file.
func PixterDump(path string) (*pixter.Dump, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return pixter.Parse(b)
}

// PixterFirmware finds the Pixter Color's console ROM (a .pci dump that is
// not a cartridge) in dir. The STN-screen ROM is preferred over the TFT one.
func PixterFirmware(dir string) (*pixter.Dump, string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, "", errors.New("the folder " + dir + " does not exist yet: put the Pixter Color's console ROM (.pci) in it")
	}
	var names []string
	for _, e := range ents {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".pci") {
			names = append(names, e.Name())
		}
	}
	sort.Slice(names, func(i, j int) bool { // stn first, tft last
		ti := strings.Contains(strings.ToLower(names[i]), "tft")
		tj := strings.Contains(strings.ToLower(names[j]), "tft")
		if ti != tj {
			return tj
		}
		return names[i] < names[j]
	})
	for _, n := range names {
		if f, err := os.Open(filepath.Join(dir, n)); err == nil {
			kind, cart, err := pixter.Probe(f)
			f.Close()
			if err != nil || kind != pixter.KindColor || cart {
				continue
			}
		}
		d, err := PixterDump(filepath.Join(dir, n))
		if err == nil && d.Kind == pixter.KindColor && !d.IsCart() {
			return d, n, nil
		}
	}
	return nil, "", errors.New("no Pixter Color console ROM (.pci) was found in " + dir)
}

// PixterCartOK checks that a file is a Pixter Color cartridge dump.
func PixterCartOK(path string) bool {
	if !strings.EqualFold(filepath.Ext(path), ".pci") {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	kind, cart, err := pixter.Probe(f)
	return err == nil && kind == pixter.KindColor && cart
}

// PixterCartTitle is a cartridge's name from its file name
// ("PixterColor_Cars_withcode.pci" -> "Cars").
func PixterCartTitle(name string) string {
	t := strings.TrimSuffix(name, filepath.Ext(name))
	t = strings.TrimPrefix(t, "PixterColor_")
	t = strings.TrimSuffix(t, "_withcode")
	return strings.ReplaceAll(t, "_", " ")
}

// StartPixter turns on a Pixter Color with the console ROM in fwDir, its
// save chip kept in storeDir, and the cartridge at cart (or none).
func StartPixter(fwDir, storeDir, cart string) (*Session, error) {
	fw, _, err := PixterFirmware(fwDir)
	if err != nil {
		return nil, err
	}
	var code []byte
	var tunes pixter.Tunes
	if cart != "" {
		cd, ft, err := pixter.OpenDump(cart) // the melodies stay in the file
		if err != nil || !cd.IsCart() {
			return nil, errors.New(filepath.Base(cart) + " is not a Pixter Color cartridge dump")
		}
		code, tunes = cd.Code, ft
	}
	pc := &pixterCore{m: pixter.NewColor(fw.Code, code)}
	if ft, ok := tunes.(*pixter.FileTunes); ok {
		pc.files = ft
	}
	pc.m.SetMelodies(fw.Tunes(), tunes)
	if storeDir != "" {
		os.MkdirAll(storeDir, 0o755)
		pc.flash = filepath.Join(storeDir, "Save chip.bin")
		if b, err := os.ReadFile(pc.flash); err == nil {
			pc.m.SetFlash(b)
		}
	}
	return startPixterCore(pc, cart), nil
}

// startPixterCore runs a Pixter of any model as a FrameCore.
func startPixterCore(pc *pixterCore, cart string) *Session {
	name := ""
	if cart != "" {
		name = filepath.Base(cart)
	}
	s := StartFrameCore(pc, name)
	s.px = pc // for the Pixter's own calls (reset, its buttons, IsPixter)
	return s
}

// The FrameCore methods (console.go).

// RunFrame runs one frame of whichever model this is.
func (c *pixterCore) RunFrame() {
	if c.mm != nil {
		c.mm.RunFrame()
		return
	}
	if c.cl != nil {
		c.cl.RunFrame()
		return
	}
	c.m.RunFrame()
}

// size is the picture: the screen and the touch panel's strip under it.
func (c *pixterCore) size() (w, h int) {
	if c.mm != nil {
		return pixter.MultiScreenW, pixter.MultiScreenH
	}
	if c.cl != nil {
		return pixter.ClassicScreen, pixter.ClassicTouchH
	}
	return pixter.ScreenW, pixter.TouchH
}

// Keep writes the save chip (or EEPROM) out when the game has changed it.
func (c *pixterCore) Keep() {
	if c.flash == "" {
		return
	}
	var b []byte
	if c.mm != nil {
		if !c.mm.FlashDirty() {
			return
		}
		b = c.mm.Flash()
	} else if c.cl != nil {
		if c.flash2 != "" && c.cl.FlashDirty() {
			writeFileAtomic(c.flash2, c.cl.Flash())
		}
		if !c.cl.EEPROMDirty() {
			return
		}
		b = c.cl.EEPROM()
	} else {
		if !c.m.FlashDirty() {
			return
		}
		b = c.m.Flash()
	}
	writeFileAtomic(c.flash, b)
}

func writeFileAtomic(path string, b []byte) {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err == nil {
		os.Rename(tmp, path)
	}
}

// TakeAudio turns the new mono samples into 16-bit stereo at AudioRate.
func (c *pixterCore) TakeAudio() []byte {
	var in []int16
	if c.mm != nil {
		in = c.mm.PCM()
	} else if c.cl != nil {
		in = c.cl.PCM()
	} else {
		in = c.m.PCM()
	}
	if len(in) == 0 {
		return nil
	}
	step := float64(pixter.OutRate) / float64(lf2000.AudioRate)
	out := make([]byte, 0, int(float64(len(in))/step+2)*4)
	for ; c.resamp < float64(len(in)); c.resamp += step {
		i := int(c.resamp)
		v := int32(in[i])
		if i+1 < len(in) { // linear between neighbours
			f := c.resamp - float64(i)
			v = int32(float64(in[i])*(1-f) + float64(in[i+1])*f)
		}
		out = append(out, byte(v), byte(v>>8), byte(v), byte(v>>8))
	}
	c.resamp -= float64(len(in))
	return out
}

// The picture is the screen with the strip of printed buttons under it
// (the touch panel runs on over them), drawn as a dim band.
func (c *pixterCore) draw() {
	w, h := c.size()
	if c.mm != nil {
		if len(c.pix) != w*h*4 {
			c.pix = make([]byte, w*h*4)
		}
		c.mm.Frame(c.pix)
		c.picGen++
		return
	}
	sh := pixter.ScreenH
	if c.cl != nil {
		sh = pixter.ClassicScreen
	}
	if len(c.pix) != w*h*4 {
		c.pix = make([]byte, w*h*4)
		for i := w * sh * 4; i < len(c.pix); i += 4 {
			c.pix[i], c.pix[i+1], c.pix[i+2], c.pix[i+3] = 40, 44, 52, 255
		}
		if c.cl == nil {
			// marks between the button places: the firmware takes the
			// strip as 18-pixel buttons from the left
			for y := sh + 4; y < h-4; y++ {
				for b := 1; b*18 < w; b++ {
					i := (y*w + b*18) * 4
					c.pix[i], c.pix[i+1], c.pix[i+2] = 90, 96, 108
				}
			}
		}
	}
	if c.cl != nil {
		c.cl.Frame(c.pix[:w*sh*4])
	} else {
		c.m.Frame(c.pix[:w*sh*4])
	}
	c.picGen++
}

// Screen draws the picture (into the core's own buffer).
func (c *pixterCore) Screen([]byte) ([]byte, int, int) {
	c.draw()
	w, h := c.size()
	return c.pix, w, h
}

// Touch is the stylus at (x, y) of the picture (the button strip
// included).
func (c *pixterCore) Touch(x, y int, down bool) {
	switch {
	case c.mm != nil:
		c.mm.Touch(x, y, down)
	case c.cl != nil:
		c.cl.Touch(x, y, down)
	default:
		c.m.Touch(x, y, down)
	}
}

// Button is the Multimedia's pad (the other models have only the stylus).
func (c *pixterCore) Button(b lf2000.Button, down bool) {
	if c.mm == nil {
		return
	}
	if n, ok := map[lf2000.Button]int{lf2000.BtnRight: 0, lf2000.BtnDown: 1, lf2000.BtnLeft: 2, lf2000.BtnUp: 3}[b]; ok {
		c.mm.Button(n, down)
	}
}

// Close lets go of the cartridge file the melodies are read from.
func (c *pixterCore) Close() error {
	if c.files != nil {
		c.files.Close()
	}
	return nil
}

// CaptureState and ReadState give the Pixters save states (the same
// files as before the Pixter became a FrameCore).
func (c *pixterCore) CaptureState(meta []byte) io.WriterTo {
	var st *pixter.State
	switch {
	case c.mm != nil:
		st = c.mm.CaptureState()
	case c.cl != nil:
		st = c.cl.CaptureState()
	default:
		st = c.m.CaptureState()
	}
	st.Meta = meta
	return st
}

func (c *pixterCore) ReadState(r io.Reader) ([]byte, func() error, error) {
	st, err := pixter.ReadState(r, false)
	if err != nil {
		return nil, nil, err
	}
	return st.Meta, func() error {
		switch {
		case c.mm != nil:
			return c.mm.RestoreState(st)
		case c.cl != nil:
			return c.cl.RestoreState(st)
		}
		return c.m.RestoreState(st)
	}, nil
}

// IsPixter reports whether this session is a Pixter.
func (s *Session) IsPixter() bool { return s.px != nil }

// readPixterStateInfo reads a Pixter save state's description and picture.
func readPixterStateInfo(f *os.File) (*StateInfo, bool) {
	st, err := pixter.ReadState(f, true)
	if err != nil {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(st.Meta, info)
	info.ThumbW, info.ThumbH, info.Thumb = st.ThumbW, st.ThumbH, st.Thumb
	return info, true
}

// PixterReset presses the reset (turns the console off and on).
func (s *Session) PixterReset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.px.Keep()
	if s.px.mm != nil {
		s.px.mm.Reset()
		return
	}
	if s.px.cl != nil {
		s.px.cl.Reset()
		return
	}
	s.px.m.Reset()
}
