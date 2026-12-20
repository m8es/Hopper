package arc

import (
	"encoding/binary"
	"testing"
)

type ramBus struct{ m [4096]byte }

func (b *ramBus) Read8(a uint32) uint8 { return b.m[a&4095] }
func (b *ramBus) Read16(a uint32) uint16 {
	return binary.LittleEndian.Uint16(b.m[a&4095:])
}
func (b *ramBus) Read32(a uint32) uint32 {
	return binary.LittleEndian.Uint32(b.m[a&4095:])
}
func (b *ramBus) Write8(a uint32, v uint8) { b.m[a&4095] = v }
func (b *ramBus) Write16(a uint32, v uint16) {
	binary.LittleEndian.PutUint16(b.m[a&4095:], v)
}
func (b *ramBus) Write32(a uint32, v uint32) {
	binary.LittleEndian.PutUint32(b.m[a&4095:], v)
}

// put32 stores a 32-bit instruction the way ARCompact keeps it in memory:
// the high halfword first.
func (b *ramBus) put32(a, insn uint32) {
	binary.LittleEndian.PutUint16(b.m[a:], uint16(insn>>16))
	binary.LittleEndian.PutUint16(b.m[a+2:], uint16(insn))
}

// "mov.f 0,r0" has b = 62 as its destination: no long immediate follows,
// so the next word is the next instruction ("mov r5,32").
func TestMovNullDestHasNoLimm(t *testing.T) {
	bus := &ramBus{}
	bus.put32(0, 0x260af000)
	bus.put32(4, 0x254a0800)
	c := New(bus)
	c.PC = 0
	c.Step()
	if c.PC != 4 {
		t.Fatalf("after mov.f 0,r0: pc %x, want 4", c.PC)
	}
	c.Step()
	if c.R[5] != 32 {
		t.Fatalf("r5 = %d, want 32", c.R[5])
	}
}

// The A5 compiler reads a product's low word from r58.
func TestMul64LowInR58(t *testing.T) {
	bus := &ramBus{}
	// mul64 0,r1,r2: major 5, sub-op 4
	bus.put32(0, 5<<27|1<<24|4<<16|2<<6|62)
	c := New(bus)
	c.PC = 0
	c.R[1], c.R[2] = 0x12345, 0x10001
	c.Step()
	p := uint64(0x12345) * 0x10001
	if c.R[58] != uint32(p) || c.R[59] != uint32(p>>32) {
		t.Fatalf("r58 %x r59 %x, want %x %x", c.R[58], c.R[59], uint32(p), uint32(p>>32))
	}
}

// A context restore puts the multiplier's high word back through MULHI.
func TestMulHiAux(t *testing.T) {
	c := &CPU{}
	c.setMul(0x12345678_9ABCDEF0)
	if c.lr(AuxMulHi) != 0x12345678 {
		t.Fatalf("MULHI reads %x", c.lr(AuxMulHi))
	}
	c.setMul(0x9ABCDEF0) // "mulu64 lo,1"
	c.sr(AuxMulHi, 0x12345678)
	if c.R[58] != 0x9ABCDEF0 || c.R[59] != 0x12345678 {
		t.Fatalf("r58 %x r59 %x", c.R[58], c.R[59])
	}
}
