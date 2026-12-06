package emu

import (
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
)

// The LeapPad books checked from cover to cover in Hopper: every spread's
// touch areas lined up with the page pictures, GO found on each spread, the
// book's speech and activities answering. A book is known by its
// cartridge's CRC-32, whatever its file is called.

type LeapPadBook struct {
	Title   string
	Grade   string // as printed on the cover
	CRC     uint32
	Spreads int  // page pictures: the "How to play" spread and the story's
	NeedROM bool // its kernel (2000-2001) plays sounds from the base unit's ROM
}

var LeapPadBooks = []LeapPadBook{
	{"Finding Nemo", "Leap 1 Reading", 0xb299286b, 12, false},
	{"Leap and the Lost Dinosaur", "1st Grade Science", 0xeb3b01c7, 13, false},
	{"Monsters, Inc.", "Leap 2 Reading", 0x2ee10183, 14, true},
	{"Mother Goose Songbook", "Leap 1 Music", 0xdcd2170b, 11, true},
	{"Scooby-Doo and the Disappearing Donuts", "Leap 1 Reading", 0xcd887b33, 12, false},
	{"The Amazing Spider-Man", "1st Grade Reading", 0xf319ec1c, 13, false},
	{"The Lion King", "Pre-Reading", 0x66126bc1, 15, false},
	{"Toy Story 2", "1st Grade Reading", 0xa5e841e2, 13, false},
}

// BookCheck is how one of the known books stands in the owner's folder.
type BookCheck struct {
	Book     LeapPadBook
	Cart     string // its cartridge file ("" if not there)
	Pages    int    // page pictures found
	Cover    string // its front cover picture ("" if none)
	Aligned  bool   // align.txt is there
	ROM      bool   // the base unit's ROM is there, if the book needs it
	Complete bool   // cartridge, every page and the cover (and the ROM): ready to play
}

// CheckLeapPadBooks looks through dir (Cartridges\LeapPad) for the known
// books and says, for each, what is there; fwDir is the LeapPad's firmware
// folder (for the base unit's ROM).
func CheckLeapPadBooks(dir, fwDir string) []BookCheck {
	rom, _, _ := FindLeapPadBase(fwDir)
	found := map[uint32]string{}
	if ents, err := os.ReadDir(dir); err == nil {
		for _, e := range ents {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".bin") {
				continue
			}
			p := filepath.Join(dir, e.Name())
			if fi, err := e.Info(); err != nil || fi.Size() > 16<<20 {
				continue
			}
			if b, err := os.ReadFile(p); err == nil {
				found[crc32.ChecksumIEEE(b)] = p
			}
		}
	}
	out := make([]BookCheck, 0, len(LeapPadBooks))
	for _, bk := range LeapPadBooks {
		ck := BookCheck{Book: bk, Cart: found[bk.CRC], ROM: !bk.NeedROM || rom != nil}
		if ck.Cart != "" {
			pd := LeapPadPagesDir(ck.Cart)
			if ents, err := os.ReadDir(pd); err == nil {
				for _, e := range ents {
					switch strings.ToLower(filepath.Ext(e.Name())) {
					case ".png", ".jpg", ".jpeg":
						if coverKind(e.Name()) == 0 && firstNumber(e.Name()) >= 0 {
							ck.Pages++
						}
					}
				}
			}
			ck.Cover = LeapPadCover(ck.Cart)
			_, err := os.Stat(filepath.Join(pd, "align.txt"))
			ck.Aligned = err == nil
			ck.Complete = ck.Pages >= bk.Spreads && ck.Cover != "" && ck.Aligned && ck.ROM
		}
		out = append(out, ck)
	}
	return out
}
