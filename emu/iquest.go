package emu

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"leapemu/systems/iquest"
	"leapemu/systems/lf2000"
)

// iquestCore is a running iQuest: the first console on emu.FrameCore
// (console.go), which runs it, paces it, saves its states and shows its
// picture.
type iquestCore struct {
	m     *iquest.Machine
	flash string // where the storage flash is kept
}

// IQuestFirmware finds the iQuest's system ROM (a 4 MB file) in dir.
func IQuestFirmware(dir string) (string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", errors.New("the folder " + dir + " does not exist yet: put the iQuest's system ROM (a 4 MB .bin file) in it")
	}
	for _, e := range ents {
		if fi, err := e.Info(); err == nil && !e.IsDir() && fi.Size() == 4<<20 {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", errors.New("no iQuest system ROM (a 4 MB .bin file) was found in " + dir)
}

// IQuestCartOK checks that a file looks like an iQuest cartridge dump: a
// .bin of 1 to 8 MB.
func IQuestCartOK(path string) bool {
	if !strings.EqualFold(filepath.Ext(path), ".bin") {
		return false
	}
	fi, err := os.Stat(path)
	return err == nil && fi.Size() >= 1<<20 && fi.Size() <= 8<<20
}

// StartIQuest turns on an iQuest with the system ROM in fwDir, its storage
// flash kept in storeDir, and the cartridge at cart (or none).
func StartIQuest(fwDir, storeDir, cart string) (*Session, error) {
	p, err := IQuestFirmware(fwDir)
	if err != nil {
		return nil, err
	}
	rom, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	c := &iquestCore{m: iquest.New(rom)}
	c.m.StartAt(iquest.AppMenu) // its own choice is the store demo, which only plays once
	if cart != "" {
		if c.m.Cart, err = os.ReadFile(cart); err != nil {
			return nil, err
		}
		c.m.Reset()
	}
	if storeDir != "" {
		os.MkdirAll(storeDir, 0o755)
		c.flash = filepath.Join(storeDir, "Flash.bin")
		if b, err := os.ReadFile(c.flash); err == nil && len(b) == len(c.m.Flash) {
			copy(c.m.Flash, b)
		}
	}
	name := ""
	if cart != "" {
		name = filepath.Base(cart)
	}
	s := StartFrameCore(c, name)
	s.iq = c
	return s, nil
}

func (c *iquestCore) RunFrame()         { c.m.RunFrame() }
func (c *iquestCore) TakeAudio() []byte { return c.m.TakeAudio() }

func (c *iquestCore) Screen(dst []byte) ([]byte, int, int) {
	if len(dst) != iquest.ScreenW*iquest.ScreenH*4 {
		dst = make([]byte, iquest.ScreenW*iquest.ScreenH*4)
	}
	c.m.Screen(dst)
	return dst, iquest.ScreenW, iquest.ScreenH
}

// Button: the play bar's buttons on the iQuest's arrows, Menu and volume.
func (c *iquestCore) Button(b lf2000.Button, down bool) {
	if n := map[lf2000.Button]string{lf2000.BtnUp: "up", lf2000.BtnDown: "down", lf2000.BtnLeft: "left", lf2000.BtnRight: "right", lf2000.BtnHome: "menu", lf2000.BtnVolUp: "+", lf2000.BtnVolDown: "-"}[b]; n != "" {
		c.key(n, down)
	}
}

func (c *iquestCore) Touch(x, y int, down bool) {} // no touch screen

// Keep writes the storage flash out when it has changed.
func (c *iquestCore) Keep() {
	if c.flash == "" || !c.m.FlashDirty {
		return
	}
	c.m.FlashDirty = false
	writeStateFile(c.flash, func(f *os.File) error { _, err := f.Write(c.m.Flash); return err })
}

func (c *iquestCore) CaptureState(meta []byte) io.WriterTo {
	st := c.m.CaptureState()
	st.Meta = meta
	return st
}

func (c *iquestCore) ReadState(r io.Reader) ([]byte, func() error, error) {
	st, err := iquest.ReadState(r)
	if err != nil {
		return nil, nil, err
	}
	return st.Meta, func() error { return c.m.RestoreState(st) }, nil
}

// key presses or lets go of an iQuest key (see IQuestKey).
func (c *iquestCore) key(name string, down bool) {
	m := c.m
	if m.Off && down {
		m.Down = [6]byte{}
		m.Reset()
		return
	}
	if ch, ok := map[string]byte{"up": 'u', "down": 'd', "left": 'l', "right": 'r', "enter": '\n', "del": '\b', "a": 'a', "menu": 'm'}[name]; ok {
		m.SetKey(ch, down)
		return
	}
	if len(name) == 1 {
		m.SetKey(name[0], down)
	}
}

// IsIQuest reports whether this session is an iQuest.
func (s *Session) IsIQuest() bool { return s.iq != nil }

// IQuestKey presses or lets go of an iQuest key: a character of
// iquest.Keys ('A'-'Z' upper case, '0'-'9', '.', ' ', '-', '+'), or "up",
// "down", "left", "right", "enter", "del", "a" (the matrix key the console
// calls a) or "menu". After the console has switched itself off, any key
// turns it on again.
func (s *Session) IQuestKey(name string, down bool) {
	if s.iq == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.iq.key(name, down)
}

// readIQuestStateInfo reads an iQuest save state's description and picture.
func readIQuestStateInfo(f *os.File) (*StateInfo, bool) {
	st, err := iquest.ReadState(f)
	if err != nil {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(st.Meta, info)
	info.ThumbW, info.ThumbH, info.Thumb = st.ThumbW, st.ThumbH, st.Thumb
	return info, true
}

// IQuestDumpProblem says why an iQuest cartridge file looks badly dumped
// ("" when it looks fine): a short file, or no information block where
// the console reads it (0x10100: two bytes, FE FF, then pointers into the
// cartridge at 0x0140xxxx), which the iQuest reports as "This cartridge
// is unreadable! Please format the cartridge."
func IQuestDumpProblem(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return ""
	}
	if n := fi.Size(); n != 4<<20 && n != 8<<20 {
		return "the file is " + itoaSize(n) + ", not the 4 or 8 MB of a whole cartridge: the copy is incomplete"
	}
	b := make([]byte, 16)
	if _, err := f.ReadAt(b, 0x10100); err != nil {
		return ""
	}
	if b[2] != 0xFE || b[3] != 0xFF || b[12] != 0x01 || b[13] != 0x40 {
		return "the cartridge's information block is missing, so the iQuest says the cartridge is unreadable: the copy is incomplete or damaged (dump it again)"
	}
	return ""
}

func itoaSize(n int64) string {
	return strconv.FormatInt(n, 10) + " bytes"
}
