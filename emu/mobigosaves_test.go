package emu

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"leapemu/systems/gpl16250"
)

// mgTestRecord writes a settings record at page of nand, of generation gen,
// with the given slots (key and whether in use, one save byte each).
func mgTestRecord(nand []byte, page int, gen uint32, slots map[int][3]uint16) {
	o := page * mgPage
	clear(nand[o : o+2048])
	copy(nand[o:], "E2PM")
	binary.LittleEndian.PutUint32(nand[o+4:], gen)
	for i := 0; i < 16; i++ { // the words that find the record in memory
		nand[o+12+i] = byte(0x40 + i)
	}
	for k, s := range slots {
		b := nand[o+mgSlotAt+mgSlotSize*k:]
		b[0], b[1], b[2] = byte(k), byte(s[0]), byte(s[0]>>8)
		if s[1] != 0 {
			b[3] = 0x83
		}
		b[20] = byte(s[2])
	}
}

func mgTestNAND() []byte {
	nand := make([]byte, 600*mgPage)
	for i := range nand {
		nand[i] = 0xff
	}
	// an older block, then the newest (generation 0xaf) with two records
	mgTestRecord(nand, 448, 0xae, map[int][3]uint16{0: {0x1111, 1, 9}})
	mgTestRecord(nand, 384, 0xaf, map[int][3]uint16{0: {0x1111, 1, 1}})
	mgTestRecord(nand, 385, 0xaf, map[int][3]uint16{0: {0xddd8, 1, 2}, 1: {0x1278, 1, 3}, 2: {0xd7fc, 0, 4}})
	return nand
}

func TestMobiGoLatestRecord(t *testing.T) {
	nand := mgTestNAND()
	rec, _ := mgLatest(nand)
	if rec != 385*mgPage {
		t.Fatalf("newest record at page %d, want 385", rec/mgPage)
	}
	keys := mgSlotKeys(nand, rec)
	if len(keys) != 2 || keys[0] != 0xddd8 || keys[1] != 0x1278 {
		t.Fatalf("slots in use %x, want ddd8 1278 (the third is free)", keys)
	}
}

func TestMobiGoSaveKey(t *testing.T) {
	p := filepath.Join(t.TempDir(), "game.bin")
	os.WriteFile(p, []byte("bM_goNCr\x00\x00\xd8\xdd\x03\x00\xff\x03"), 0o644)
	if k, ok := MobiGoSaveKey(p); !ok || k != 0xddd8 {
		t.Fatalf("key %04x %v, want ddd8", k, ok)
	}
	os.WriteFile(p, make([]byte, 16), 0o644)
	if _, ok := MobiGoSaveKey(p); ok {
		t.Fatal("a file without a MobiGo header has a key")
	}
}

func TestMobiGoErasedList(t *testing.T) {
	dir := t.TempDir()
	cart := func(key uint16) string {
		p := filepath.Join(dir, "c.bin")
		h := []byte("bM_goNCr\x00\x00\x00\x00")
		binary.LittleEndian.PutUint16(h[10:], key)
		os.WriteFile(p, h, 0o644)
		return p
	}
	EraseMobiGoSave(dir, cart(0xddd8))
	EraseMobiGoSave(dir, cart(0x1278))
	EraseMobiGoSave(dir, cart(0xddd8))
	if es := mgReadErased(dir); len(es) != 2 || es[0].key != 0x1278 || es[1].key != 0xddd8 {
		t.Fatalf("list %+v", es)
	}
	EraseMobiGoSave(dir, "")
	EraseMobiGoSave(dir, cart(0x1278)) // already covered by "all"
	if es := mgReadErased(dir); len(es) != 1 || !es[0].all {
		t.Fatalf("list %+v, want all", es)
	}
}

// The eraser clears a reset game's old save from the record's copy in SDRAM
// each time the console reads it back from its flash, leaves other games'
// saves and a new save alone, and reports once the flash is clear.
func TestMobiGoEraser(t *testing.T) {
	dir := t.TempDir()
	nand := mgTestNAND()
	mgWriteErased(dir, []mgErase{{key: 0xddd8}})
	r := newMGEraser(dir, nand)
	if !r.on || r.done || len(r.old) != 1 {
		t.Fatalf("eraser on %v done %v old %d", r.on, r.done, len(r.old))
	}
	rec := 385 * mgPage
	load := func(b *gpl16250.Bus, at int) { // the console reads its record into SDRAM
		for i := 0; i < 0x400; i += 2 {
			b.SDRAM[at+i/2] = binary.LittleEndian.Uint16(nand[rec+12+i:])
		}
	}
	slot := func(b *gpl16250.Bus, at, k int) []uint16 {
		f := at + (mgSlotAt-12)/2 + k*mgSlotSize/2
		return b.SDRAM[f : f+mgSlotSize/2]
	}
	b := &gpl16250.Bus{SDRAM: make([]uint16, 0x8000)}
	b.NAND.Bytes = nand
	load(b, 0x1000)
	if r.apply(b) {
		t.Fatal("flash reported clear while it still holds the save")
	}
	if s := slot(b, 0x1000, 0); s[0] != 0 || s[1] != 0 || s[10] != 0 {
		t.Fatalf("old save not cleared: %04x", s[:12])
	}
	if s := slot(b, 0x1000, 1); s[1]&0xff00 != 0x8300 {
		t.Fatal("another game's save was cleared")
	}
	load(b, 0x1000) // read back from flash: cleared again on the next frame
	r.apply(b)
	if slot(b, 0x1000, 0)[1] != 0 {
		t.Fatal("old save not cleared after the console read its record again")
	}
	// the game saves anew (different data, the counter moved on)
	s := slot(b, 0x1000, 0)
	s[0], s[1], s[10] = 0xd8_07, 0x83dd, 0x0505
	r.apply(b)
	if s[1] != 0x83dd {
		t.Fatal("a new save was cleared")
	}
	// the console writes a record without the old save
	mgTestRecord(nand, 386, 0xaf, map[int][3]uint16{1: {0x1278, 1, 3}})
	done := false
	for i := 0; i < 40 && !done; i++ {
		done = r.apply(b)
	}
	if !done {
		t.Fatal("eraser never saw the flash clear")
	}
	if r2 := newMGEraser(dir, nand); !r2.done {
		t.Fatal("a flash without the old save still has saves to clear")
	}
}

// What the library asks before a reset: whether a game (or any game) has a
// save in the console's memory, and none once its reset is pending.
func TestMobiGoGameSaved(t *testing.T) {
	st, fw := t.TempDir(), t.TempDir()
	img := filepath.Join(st, "nand.bin")
	f, _ := os.Create(img)
	f.Truncate(mgNAND) // sparse: only the records are written
	head := mgTestNAND()
	f.WriteAt(head, 0)
	f.Close()
	cart := filepath.Join(st, "game.bin")
	os.WriteFile(cart, []byte("bM_goNCr\x00\x00\xd8\xdd\x03\x00"), 0o644)
	other := filepath.Join(st, "other.bin")
	os.WriteFile(other, []byte("bM_goNCr\x00\x00\x3c\xde\x03\x00"), 0o644)
	if !MobiGoGameSaved(st, fw, cart) || MobiGoGameSaved(st, fw, other) {
		t.Fatal("saved: want the first game only")
	}
	if !MobiGoHasSaves(st, fw) {
		t.Fatal("the console has saves")
	}
	if err := EraseMobiGoSave(st, cart); err != nil {
		t.Fatal(err)
	}
	if MobiGoGameSaved(st, fw, cart) {
		t.Fatal("a game whose reset is pending still counts as saved")
	}
	EraseMobiGoSave(st, "")
	if MobiGoHasSaves(st, fw) {
		t.Fatal("a console whose reset is pending still counts as saved")
	}
}
