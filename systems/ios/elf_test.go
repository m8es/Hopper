package ios

import (
	"debug/elf"
	"encoding/binary"
	"testing"
)

// a hand-made library: one load segment, a dynamic table, two symbols
// (one defined, one imported) and a RELATIVE, an ABS32 and a JUMP_SLOT
// relocation
func TestELFRelocate(t *testing.T) {
	b := make([]byte, 0x400)
	le := binary.LittleEndian
	copy(b, "\x7fELF")
	b[4], b[5], b[6] = 1, 1, 1 // 32-bit, little-endian, version
	le.PutUint16(b[16:], uint16(elf.ET_DYN))
	le.PutUint16(b[18:], uint16(elf.EM_ARM))
	le.PutUint32(b[20:], 1)
	le.PutUint32(b[28:], 52) // phoff
	le.PutUint16(b[40:], 52)
	le.PutUint16(b[42:], 32) // phentsize
	le.PutUint16(b[44:], 2)  // phnum
	ph := func(i int, typ elf.ProgType, off, size uint32) {
		p := b[52+32*i:]
		le.PutUint32(p[0:], uint32(typ))
		le.PutUint32(p[4:], off)
		le.PutUint32(p[8:], off)
		le.PutUint32(p[12:], off)
		le.PutUint32(p[16:], size)
		le.PutUint32(p[20:], size)
	}
	ph(0, elf.PT_LOAD, 0, 0x400)
	ph(1, elf.PT_DYNAMIC, 0x200, 0x48)
	// strings at 0x100: "\0here\0there\0"
	copy(b[0x100:], "\x00here\x00there\x00")
	// symbols at 0x120: null, "here" defined at 0x300, "there" undefined
	le.PutUint32(b[0x130:], 1)
	le.PutUint32(b[0x134:], 0x300)
	b[0x13c] = 0x12
	le.PutUint16(b[0x13e:], 1)
	le.PutUint32(b[0x140:], 6)
	b[0x14c] = 0x12
	// hash at 0x160: nbucket 1, nchain 3
	le.PutUint32(b[0x160:], 1)
	le.PutUint32(b[0x164:], 3)
	// relocations at 0x180
	rel := func(i int, off, info uint32) { le.PutUint32(b[0x180+8*i:], off); le.PutUint32(b[0x184+8*i:], info) }
	rel(0, 0x310, rArmRelative)
	rel(1, 0x314, 1<<8|rArmAbs32)
	rel(2, 0x318, 2<<8|rArmJumpSlot)
	le.PutUint32(b[0x310:], 0x300)
	le.PutUint32(b[0x314:], 4)
	dyn := []uint32{uint32(elf.DT_STRTAB), 0x100, uint32(elf.DT_SYMTAB), 0x120, uint32(elf.DT_HASH), 0x160,
		uint32(elf.DT_REL), 0x180, uint32(elf.DT_RELSZ), 24, uint32(elf.DT_NEEDED), 6, 0, 0}
	for i, v := range dyn {
		le.PutUint32(b[0x200+4*i:], v)
	}
	l, err := ParseELF("t.so", b, 0x10000)
	if err != nil {
		t.Fatal(err)
	}
	if l.Exports["here"] != 0x10300 || len(l.Needed) != 1 || l.Needed[0] != "there" {
		t.Fatalf("exports %v needed %v", l.Exports, l.Needed)
	}
	mem := make([]byte, 0x20000)
	if err := l.Load(mem); err != nil {
		t.Fatal(err)
	}
	un := l.Relocate(mem, func(n string) uint32 {
		return map[string]uint32{"here": 0x10300}[n]
	})
	if len(un) != 1 || un[0] != "there" {
		t.Fatalf("unresolved %v", un)
	}
	for at, want := range map[uint32]uint32{0x10310: 0x10300, 0x10314: 0x10304, 0x10318: 0} {
		if v := le.Uint32(mem[at:]); v != want {
			t.Errorf("%#x: %#x, want %#x", at, v, want)
		}
	}
}
