package emu

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"leapemu/systems/gpl16250"
)

// Resetting one MobiGo 2 game's progress. The MobiGo 2 keeps its games'
// saves in its settings record ("E2PM", see mobigoname.go): eight slots of
// 96 bytes, each holding a save of one cartridge, which the cartridge's
// header names (the word at its byte 10). The flash pages carry error-
// correction codes that the console's own program writes, so Hopper does not
// edit the flash image. The console keeps a copy of the record in SDRAM,
// and each time it saves it first reads the record from its flash into that
// copy, changes it and writes it to the next free page. So Hopper clears the
// old saves in the copy whenever they are there (after each read), until the
// console has written a record without them; a save made since, which is not
// the old one, is left alone.
//
// The games to reset are kept in Storage\MobiGo2\Erased saves.txt (a line per
// cartridge key, or "all"), until the flash with the cleared record has been
// written to storage.

const (
	mgErasedFile = "Erased saves.txt"
	mgPage       = 2112 // a flash page with its spare bytes
	mgSlotAt     = 0xec // the first slot, in the record's page
	mgSlotSize   = 0x60
	mgSlots      = 8
	mgScan       = 16 << 20 // the settings record lies near the start of the flash
)

// MobiGoSaveKey is the key the MobiGo 2 keeps a cartridge's saves under.
func MobiGoSaveKey(cart string) (uint16, bool) {
	f, err := os.Open(cart)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	var h [12]byte
	if _, err := io.ReadFull(f, h[:]); err != nil || string(h[:8]) != "bM_goNCr" {
		return 0, false
	}
	return binary.LittleEndian.Uint16(h[10:]), true
}

// mgLatest finds the newest settings record in nand: its offset (-1: none)
// and version. The console writes its record to the next free page of a
// block, and when the block is full to a fresh one, whose records carry a
// generation number one higher (their second word): the newest record is the
// last one of the highest generation.
func mgLatest(nand []byte) (int, uint64) {
	best, ver := -1, uint64(0)
	for o := 0; o+mgPage <= len(nand); o += mgPage {
		if nand[o] != 'E' || string(nand[o:o+4]) != "E2PM" || nand[o+4] == 0xff {
			continue
		}
		if v := uint64(binary.LittleEndian.Uint32(nand[o+4:]))<<32 | uint64(o/mgPage); best < 0 || v > ver {
			best, ver = o, v
		}
	}
	return best, ver
}

// mgSlotKeys lists the keys of the slots in use in the record at rec.
func mgSlotKeys(nand []byte, rec int) []uint16 {
	var keys []uint16
	for k := 0; k < mgSlots; k++ {
		s := nand[rec+mgSlotAt+mgSlotSize*k:]
		if s[3]&0x80 != 0 {
			keys = append(keys, uint16(s[1])|uint16(s[2])<<8)
		}
	}
	return keys
}

// mgNANDSource is the flash image the MobiGo 2 starts from, as StartMobiGo
// chooses it.
func mgNANDSource(storageDir, fwNAND string) string {
	p := filepath.Join(storageDir, "nand.bin")
	for _, q := range []string{p, p + ".bak"} {
		if fi, err := os.Stat(q); err == nil && fi.Size() == mgNAND {
			return q
		}
	}
	return fwNAND
}

// mgHead reads the start of a flash image, where the settings record is.
func mgHead(path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	b := make([]byte, mgScan)
	n, _ := io.ReadFull(f, b)
	return b[:n-n%mgPage]
}

type mgErase struct {
	all bool
	key uint16
}

func mgReadErased(storageDir string) []mgErase {
	b, err := os.ReadFile(filepath.Join(storageDir, mgErasedFile))
	if err != nil {
		return nil
	}
	var out []mgErase
	for _, l := range strings.Fields(string(b)) {
		var e mgErase
		if l == "all" {
			e.all = true
		} else if _, err := fmt.Sscanf(l, "%04x", &e.key); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out
}

func mgWriteErased(storageDir string, es []mgErase) error {
	p := filepath.Join(storageDir, mgErasedFile)
	if len(es) == 0 {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	var b strings.Builder
	for _, e := range es {
		if e.all {
			b.WriteString("all\r\n")
		} else {
			fmt.Fprintf(&b, "%04x\r\n", e.key)
		}
	}
	if err := os.MkdirAll(storageDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(b.String()), 0o644)
}

// MobiGoHasSaves reports whether the MobiGo 2's memory holds any game's save
// that is not already being reset: the memory it would start with now, or
// the firmware's, which it starts with once its own memory is reset.
func MobiGoHasSaves(storageDir, fwDir string) bool {
	for _, e := range mgReadErased(storageDir) {
		if e.all {
			return false
		}
	}
	_, _, nand, _ := MobiGo2Firmware(fwDir)
	for _, p := range []string{mgNANDSource(storageDir, nand), nand} {
		head := mgHead(p)
		if rec, _ := mgLatest(head); rec >= 0 && len(mgSlotKeys(head, rec)) > 0 {
			return true
		}
	}
	return false
}

// MobiGoGameSaved reports whether the MobiGo 2's memory holds a save of the
// cartridge at cart that is not already being reset.
func MobiGoGameSaved(storageDir, fwDir, cart string) bool {
	key, ok := MobiGoSaveKey(cart)
	if !ok {
		return false
	}
	for _, e := range mgReadErased(storageDir) {
		if e.all || e.key == key {
			return false
		}
	}
	_, _, nand, _ := MobiGo2Firmware(fwDir)
	head := mgHead(mgNANDSource(storageDir, nand))
	rec, _ := mgLatest(head)
	if rec < 0 {
		return false
	}
	for _, k := range mgSlotKeys(head, rec) {
		if k == key {
			return true
		}
	}
	return false
}

// EraseMobiGoSave resets the saves the MobiGo 2's memory holds of the
// cartridge at cart, or of every game when cart is "". It takes effect when
// the console is next turned on.
func EraseMobiGoSave(storageDir, cart string) error {
	e := mgErase{all: cart == ""}
	if !e.all {
		k, ok := MobiGoSaveKey(cart)
		if !ok {
			return nil
		}
		e.key = k
	}
	var es []mgErase
	for _, o := range mgReadErased(storageDir) {
		if !e.all && !o.all && o.key != e.key {
			es = append(es, o)
		} else if o.all && !e.all {
			return nil // every game is being reset already
		}
	}
	return mgWriteErased(storageDir, append(es, e))
}

// mgEraser clears the old saves of the games being reset from the console's
// copy of its settings record.
type mgEraser struct {
	sig   [mgSigWords]uint16
	old   [][mgSlotSize / 2]uint16 // the saves to clear, as the record held them (first byte left out)
	on    bool
	done  bool // the console's flash holds a record without them
	sdram int  // where the record's copy is (0: not found yet)
	wait  int  // frames until the flash or SDRAM is looked at again
}

// newMGEraser reads which games to reset and the saves of theirs that the
// flash image nand, the one the console starts from, holds.
func newMGEraser(storageDir string, nand []byte) mgEraser {
	var r mgEraser
	es := mgReadErased(storageDir)
	if len(es) == 0 {
		return r
	}
	head := nand
	if len(head) > mgScan {
		head = head[:mgScan]
	}
	rec, _ := mgLatest(head)
	if rec < 0 {
		return r
	}
	for i := range r.sig {
		r.sig[i] = binary.LittleEndian.Uint16(nand[rec+12+2*i:])
	}
	for k := 0; k < mgSlots; k++ {
		s := nand[rec+mgSlotAt+mgSlotSize*k:]
		if s[3]&0x80 == 0 {
			continue
		}
		key := uint16(s[1]) | uint16(s[2])<<8
		for _, e := range es {
			if e.all || e.key == key {
				var w [mgSlotSize / 2]uint16
				for i := range w {
					w[i] = binary.LittleEndian.Uint16(s[2*i:])
				}
				r.old = append(r.old, w)
				break
			}
		}
	}
	r.on = true
	r.done = len(r.old) == 0
	return r
}

func (r *mgEraser) record(mem []uint16, i int) bool {
	if i+mgSigWords > len(mem) || mem[i] != r.sig[0] {
		return false
	}
	for k := 1; k < mgSigWords; k++ {
		if mem[i+k] != r.sig[k] {
			return false
		}
	}
	return true
}

// isOld reports whether slot s holds one of the saves to clear.
func (r *mgEraser) isOld(s []uint16) bool {
	for _, o := range r.old {
		if s[0]>>8 == o[0]>>8 && slices.Equal(s[1:], o[1:]) {
			return true
		}
	}
	return false
}

// clear empties the old saves in the record copy at mem[rec:].
func (r *mgEraser) clear(mem []uint16, rec int) {
	first := rec + (mgSlotAt-12)/2
	for k := 0; k < mgSlots; k++ {
		if s := mem[first+k*mgSlotSize/2 : first+(k+1)*mgSlotSize/2]; r.isOld(s) {
			clear(s)
		}
	}
}

// flashClear reports whether the newest record in nand holds none of the
// old saves.
func (r *mgEraser) flashClear(nand []byte) bool {
	if len(nand) > mgScan {
		nand = nand[:mgScan]
	}
	rec, _ := mgLatest(nand)
	if rec < 0 {
		return false
	}
	var w [mgSlotSize / 2]uint16
	for k := 0; k < mgSlots; k++ {
		s := nand[rec+mgSlotAt+mgSlotSize*k:]
		for i := range w {
			w[i] = binary.LittleEndian.Uint16(s[2*i:])
		}
		if r.isOld(w[:]) {
			return false
		}
	}
	return true
}

// apply runs after each frame; it reports when the console's flash first
// holds a record without the old saves.
func (r *mgEraser) apply(b *gpl16250.Bus) bool {
	if !r.on || r.done {
		return false
	}
	const span = (mgSlotAt-12)/2 + mgSlots*mgSlotSize/2
	if r.sdram > 0 && r.record(b.SDRAM, r.sdram) {
		r.clear(b.SDRAM, r.sdram)
	} else {
		r.sdram = 0
	}
	if r.wait > 0 {
		r.wait--
		return false
	}
	r.wait = 30
	if r.sdram == 0 {
		for i := 1; i+span <= len(b.SDRAM); i++ {
			if r.record(b.SDRAM, i) {
				r.sdram = i
				r.clear(b.SDRAM, i)
				break
			}
		}
	}
	if r.flashClear(b.NAND.Bytes) {
		r.done = true
		return true
	}
	return false
}
