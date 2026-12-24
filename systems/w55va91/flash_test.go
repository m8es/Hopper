package w55va91

import (
	"encoding/binary"
	"testing"
)

// A Flash variable is found by its name, wherever the player's own things
// were loaded, and its text read, also when it is kept elsewhere.
func TestFlashVars(t *testing.T) {
	m := &Machine{RAM: make([]byte, 0x40000)}
	p := &Process{Name: "saplayer", m: m, pgd: 0x4000}
	put := func(at uint32, w ...uint32) {
		for i, v := range w {
			binary.LittleEndian.PutUint32(m.RAM[at+uint32(4*i):], v)
		}
	}
	// the page at flashHeap is at 0x10000 in RAM
	put(0x4000+flashHeap>>20*4, 0x8000|1)
	put(0x8000, 0x10000|2)
	ram := func(va uint32) uint32 { return va - flashHeap + 0x10000 }

	const text, name, rec, vars, box, str, letters = flashHeap + 0x100, flashHeap + 0x200, flashHeap + 0x204,
		flashHeap + 0x300, flashHeap + 0x400, flashHeap + 0x500, flashHeap + 0x600
	copy(m.RAM[ram(text):], "storyState\x00")
	put(ram(name), 0x18, text, rec+16) // the name's record
	put(ram(vars), box|7, 0, 0, name, 0)
	put(ram(box), 0, str|4)
	put(ram(str), 0, letters)
	copy(m.RAM[ram(letters):], "i\x00n\x00\x00\x00")
	put(ram(flashHeap+0x700), text, 1) // something else that points to the text

	put(ram(flashHeap+0x720), 0x400dd0d4, 0x10, flashHeap+0x120, name) // the name before it

	check := func(at []uint32) {
		t.Helper()
		if len(at) != 1 || at[0] != vars {
			t.Fatalf("found at %x, want %x", at, vars)
		}
	}
	check(p.FlashVars("storyState"))
	put(ram(rec+4), 0) // the last name has none after it
	at := p.FlashVars("storyState")
	check(at)
	if s := p.FlashText(at[0]); s != "in" {
		t.Errorf("its text is %q", s)
	}
}
