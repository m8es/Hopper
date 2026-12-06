package emu

import (
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"

	"leapemu/systems/leappad"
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
	// FirstView, for a book whose kernel names spreads by view number, is
	// the view of pages 0-1 (0: the lowest view found is pages 0-1).
	FirstView int
}

var LeapPadBooks = []LeapPadBook{
	{"Bounce, Tigger, Bounce!", "Leap 1 Reading", 0xf7d8c924, 13, true, 3},
	{"Finding Nemo", "Leap 1 Reading", 0xb299286b, 12, false, 0},
	{"Leap and the Lost Dinosaur", "1st Grade Science", 0xeb3b01c7, 13, false, 0},
	{"Monsters, Inc.", "Leap 2 Reading", 0x2ee10183, 14, true, 0},
	{"Mother Goose Songbook", "Leap 1 Music", 0xdcd2170b, 11, true, 0},
	{"Scooby-Doo and the Disappearing Donuts", "Leap 1 Reading", 0xcd887b33, 12, false, 0},
	{"The Amazing Spider-Man", "1st Grade Reading", 0xf319ec1c, 13, false, 0},
	{"The Lion King", "Pre-Reading", 0x66126bc1, 15, false, 0},
	{"Toy Story 2", "1st Grade Reading", 0xa5e841e2, 13, false, 0},
}

// LittleTouchBooks are the LittleTouch LeapPad books checked the same
// way. They all need the LittleTouch's own ROM, and have no alignment file
// (their touch switches sit in a fixed grid).
var LittleTouchBooks = []LeapPadBook{
	{"Pooh Loves You!", "6 to 36 months", 0xb91d260f, 10, true, 0},
	{"What If ...?", "6 to 36 months", 0x297cb62a, 10, true, 0},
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
	return checkBooks(LeapPadBooks, dir, rom != nil, false)
}

// CheckLittleTouchBooks is CheckLeapPadBooks for the LittleTouch LeapPad
// (dir is Cartridges\LittleTouch, fwDir Firmware\LittleTouch).
func CheckLittleTouchBooks(dir, fwDir string) []BookCheck {
	return checkBooks(LittleTouchBooks, dir, LittleTouchBaseThere(fwDir), true)
}

func checkBooks(books []LeapPadBook, dir string, rom, little bool) []BookCheck {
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
	out := make([]BookCheck, 0, len(books))
	for _, bk := range books {
		ck := BookCheck{Book: bk, Cart: found[bk.CRC], ROM: !bk.NeedROM || rom}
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
			ck.Aligned = err == nil || little
			ck.Complete = ck.Pages >= bk.Spreads && ck.Cover != "" && ck.Aligned && ck.ROM
		}
		out = append(out, ck)
	}
	return out
}

// bookOf is the known book whose cartridge is cart, if it is one.
func bookOf(cart []byte) (LeapPadBook, bool) {
	crc := crc32.ChecksumIEEE(cart)
	for _, b := range LeapPadBooks {
		if b.CRC == crc {
			return b, true
		}
	}
	return LeapPadBook{}, false
}

// renameViews names GO spots by page from their view numbers, counting
// from first (the view of pages 0-1); views before it are dropped.
func renameViews(z map[string]leappad.GoSpot, first int) map[string]leappad.GoSpot {
	out := map[string]leappad.GoSpot{}
	for k, sp := range z {
		if sp.View == 0 {
			out[k] = sp
			continue
		}
		if n := sp.View - first; n >= 0 {
			out[fmt.Sprintf("%02d%02d", 2*n, 2*n+1)] = sp
		}
	}
	return out
}
