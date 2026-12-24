package i960

import "testing"

type ram struct{ m [0x10000]byte }

func (r *ram) Read8(a uint32) uint8     { return r.m[a&0xFFFF] }
func (r *ram) Read16(a uint32) uint16   { return uint16(r.Read8(a)) | uint16(r.Read8(a+1))<<8 }
func (r *ram) Read32(a uint32) uint32   { return uint32(r.Read16(a)) | uint32(r.Read16(a+2))<<16 }
func (r *ram) Write8(a uint32, v uint8) { r.m[a&0xFFFF] = v }
func (r *ram) Write16(a uint32, v uint16) {
	r.Write8(a, uint8(v))
	r.Write8(a+1, uint8(v>>8))
}
func (r *ram) Write32(a uint32, v uint32) {
	r.Write16(a, uint16(v))
	r.Write16(a+2, uint16(v>>16))
}

// reg encodes a REG instruction: op (12 bits), src1, src2, dst, with
// src1 a literal when lit1.
func reg(op, s1, s2, d uint32, lit1 bool) uint32 {
	w := op>>4<<24 | d<<19 | s2<<14 | (op&15)<<7 | s1
	if lit1 {
		w |= 1 << 11
	}
	return w
}

func setup(prog []uint32) (*CPU, *ram) {
	r := &ram{}
	r.Write32(4, 0x100)         // PRCB
	r.Write32(12, 0x1000)       // first instruction
	r.Write32(0x100+24, 0x8000) // interrupt stack
	for i, w := range prog {
		r.Write32(0x1000+uint32(4*i), w)
	}
	c := New(r)
	c.Reset()
	return c, r
}

const g0, g1, g2, g3 = 16, 17, 18, 19

func TestArith(t *testing.T) {
	c, _ := setup([]uint32{
		reg(0x5CC, 7, 0, g0, true),    // mov 7, g0
		reg(0x5CC, 5, 0, g1, true),    // mov 5, g1
		reg(0x592, g1, g0, g2, false), // subo g1, g0, g2 = 2
		reg(0x59C, 3, g2, g3, true),   // shlo 3, g2, g3 = 16
		reg(0x5A1, g0, g1, 0, false),  // cmpi g0, g1: 7 > 5
	})
	for i := 0; i < 5; i++ {
		c.Step()
	}
	if c.R[g2] != 2 || c.R[g3] != 16 || c.cc() != 1 || c.Bad != 0 {
		t.Fatalf("g2 %d g3 %d cc %d bad %d", c.R[g2], c.R[g3], c.cc(), c.Bad)
	}
}

func TestCallRet(t *testing.T) {
	// 0x1000: mov 9, r4; call +0x10; addo 1, r4, g0; b .
	// 0x1014: mov 3, r4 (callee's own r4); ret
	c, r := setup([]uint32{
		reg(0x5CC, 9, 0, 4, true),
		0x09000010,                 // call 0x1014
		reg(0x590, 1, 4, g0, true), // addo 1, r4, g0
		0x08000000,                 // b .
		0,
		reg(0x5CC, 3, 0, 4, true),
		0x0A000000, // ret
	})
	c.R[rSP] = 0x2000
	c.R[rFP] = 0x1FC0
	for i := 0; i < 6; i++ {
		c.Step()
	}
	if c.R[g0] != 10 || c.IP != 0x100C {
		t.Fatalf("g0 %d ip %x (frame %x)", c.R[g0], c.IP, r.Read32(0x1FC0))
	}
}

func TestBranches(t *testing.T) {
	// cmpobne 3, g0, +8 (taken when g0 != 3); then mov 1, g1; mov 2, g2
	c, _ := setup([]uint32{
		0x35<<24 | 3<<19 | g0<<14 | 1<<13 | 8, // cmpobne 3, g0, +8
		reg(0x5CC, 1, 0, g1, true),
		reg(0x5CC, 2, 0, g2, true),
	})
	c.R[g0] = 4
	c.Step()
	c.Step()
	if c.R[g1] != 0 || c.R[g2] != 2 {
		t.Fatalf("g1 %d g2 %d", c.R[g1], c.R[g2])
	}
}

func TestMem(t *testing.T) {
	// lda 0x3000, g0 (MEMB mode 12); st g1, 4(g0) (MEMA abase+offset); ldib 4(g0), g2
	c, r := setup([]uint32{
		0x8C<<24 | g0<<19 | 1<<12 | 12<<10, 0x3000,
		0x92<<24 | g1<<19 | g0<<14 | 1<<13 | 4,
		0xC0<<24 | g2<<19 | g0<<14 | 1<<13 | 4,
	})
	c.R[g1] = 0x1234FF
	for i := 0; i < 3; i++ {
		c.Step()
	}
	if r.Read32(0x3004) != 0x1234FF || c.R[g2] != 0xFFFFFFFF {
		t.Fatalf("mem %x g2 %x", r.Read32(0x3004), c.R[g2])
	}
}

func TestFloat(t *testing.T) {
	// cvtir g0 -> fp0; mulr fp0, fp0 -> fp1; cvtri fp1 -> g1
	m1 := uint32(1 << 11)
	m3 := uint32(1 << 13)
	c, _ := setup([]uint32{
		reg(0x674, g0, 0, 0, false) | m3,
		reg(0x78C, 0, 0, 1, false) | m1 | 1<<12 | m3,
		reg(0x6C0, 1, 0, g1, false) | m1,
	})
	c.R[g0] = 12
	for i := 0; i < 3; i++ {
		c.Step()
	}
	if c.R[g1] != 144 || c.Bad != 0 {
		t.Fatalf("g1 %d fp %v bad %d", c.R[g1], c.FP, c.Bad)
	}
}

func TestInterrupt(t *testing.T) {
	// main: addo 1, g0, g0; b main. Handler (vector 0x0C): addo 1, g1, g1; ret.
	c, r := setup([]uint32{
		reg(0x590, 1, g0, g0, true),
		0x08FFFFFC, // b -4
	})
	tab := uint32(0x4000)
	r.Write32(0x100+20, tab)
	r.Write32(tab+36+4*(0x0C-8), 0x2000)
	r.Write32(0x2000, reg(0x590, 1, g1, g1, true))
	r.Write32(0x2004, 0x0A000000)
	c.PC = 0 // priority 0, not interrupted
	c.R[rFP], c.R[rSP] = 0x6000, 0x6040
	c.ICR = 0x0C
	for i := 0; i < 10; i++ {
		c.Step()
	}
	c.SetIRQ(0, true)
	c.Step() // taken
	c.SetIRQ(0, false)
	for i := 0; i < 10; i++ {
		c.Step()
	}
	if c.R[g1] != 1 || c.R[g0] < 9 || c.IP != 0x1000 && c.IP != 0x1004 || c.Priority() != 0 {
		t.Fatalf("g0 %d g1 %d ip %x pri %d", c.R[g0], c.R[g1], c.IP, c.Priority())
	}
}

// TestModpc: the mask is src2 and the new bits come from src/dst, which
// gets the old controls back.
func TestModpc(t *testing.T) {
	c, _ := setup([]uint32{reg(0x655, g0, g0, g1, false)})
	c.R[g0], c.R[g1] = 31<<16, 0
	old := c.PC
	c.Step()
	if c.Priority() != 0 || c.PC != old&^(31<<16) || c.R[g1] != old {
		t.Fatalf("PC %x g1 %x", c.PC, c.R[g1])
	}
}
