package m68k

import "testing"

type ram [1 << 16]byte

func (r *ram) Read8(a uint32) uint8 { return r[a&0xFFFF] }
func (r *ram) Read16(a uint32) uint16 {
	return uint16(r[a&0xFFFF])<<8 | uint16(r[(a+1)&0xFFFF])
}
func (r *ram) Write8(a uint32, v uint8) { r[a&0xFFFF] = v }
func (r *ram) Write16(a uint32, v uint16) {
	r[a&0xFFFF] = byte(v >> 8)
	r[(a+1)&0xFFFF] = byte(v)
}

// run loads words at 0x1000 and runs n instructions.
func run(t *testing.T, words []uint16, n int, setup func(c *CPU)) (*CPU, *ram) {
	t.Helper()
	m := &ram{}
	m.Write16(0, 0)
	m.Write16(2, 0x8000) // SSP
	m.Write16(4, 0)
	m.Write16(6, 0x1000) // PC
	for i, w := range words {
		m.Write16(0x1000+uint32(i)*2, w)
	}
	c := New(m)
	c.Reset()
	if setup != nil {
		setup(c)
	}
	for i := 0; i < n; i++ {
		c.Step()
	}
	return c, m
}

func TestMoveqAddSub(t *testing.T) {
	// moveq #-1,d0 ; moveq #1,d1 ; add.l d1,d0 -> 0, C X Z
	c, _ := run(t, []uint16{0x70FF, 0x7201, 0xD081}, 3, nil)
	if c.D[0] != 0 || c.SR&(FlagZ|FlagC|FlagX) != FlagZ|FlagC|FlagX || c.SR&FlagN != 0 {
		t.Fatalf("add: d0 %x sr %x", c.D[0], c.SR)
	}
	// moveq #5,d0 ; sub.b #7,d0 (subi.b #7,d0) -> 0xFE, N C X
	c, _ = run(t, []uint16{0x7005, 0x0400, 0x0007}, 2, nil)
	if c.D[0]&0xFF != 0xFE || c.SR&(FlagN|FlagC|FlagX) != FlagN|FlagC|FlagX {
		t.Fatalf("subi: d0 %x sr %x", c.D[0], c.SR)
	}
	// overflow: moveq #127,d0 ; addq.b #1,d0 -> V N
	c, _ = run(t, []uint16{0x707F, 0x5200}, 2, nil)
	if c.D[0]&0xFF != 0x80 || c.SR&(FlagV|FlagN) != FlagV|FlagN {
		t.Fatalf("addq: d0 %x sr %x", c.D[0], c.SR)
	}
}

func TestMemoryModes(t *testing.T) {
	// lea $2000,a0 ; move.w #$1234,(a0)+ ; move.w #$5678,(a0) ; move.l -(a0),d0? use move.l $2000,d0
	c, m := run(t, []uint16{
		0x41F8, 0x2000, // lea $2000.w,a0
		0x30FC, 0x1234, // move.w #$1234,(a0)+
		0x30BC, 0x5678, // move.w #$5678,(a0)
		0x2038, 0x2000, // move.l $2000.w,d0
	}, 4, nil)
	if c.A[0] != 0x2002 || m.Read16(0x2000) != 0x1234 || c.D[0] != 0x12345678 {
		t.Fatalf("a0 %x mem %x d0 %x", c.A[0], m.Read16(0x2000), c.D[0])
	}
	// movem.l d0-d1/a0,-(sp) then movem.l (sp)+,d2-d3/a1
	c, _ = run(t, []uint16{
		0x7011, 0x7222, 0x41F8, 0x3333, // d0=$11 d1=$22 a0=$3333
		0x48E7, 0xC080, // movem.l d0-d1/a0,-(sp)
		0x4CDF, 0x020C, // movem.l (sp)+,d2-d3/a1
	}, 5, nil)
	if c.D[2] != 0x11 || c.D[3] != 0x22 || c.A[1] != 0x3333 || c.A[7] != 0x8000 {
		t.Fatalf("movem: d2 %x d3 %x a1 %x sp %x", c.D[2], c.D[3], c.A[1], c.A[7])
	}
}

func TestBranchesAndCalls(t *testing.T) {
	// moveq #3,d0 ; loop: dbf d0,loop -> d0 = $FFFF ; bsr sub ; bra end ; sub: moveq #9,d1 ; rts
	c, _ := run(t, []uint16{
		0x7003,         // 1000 moveq #3,d0
		0x51C8, 0xFFFE, // 1002 dbf d0,1002
		0x6104,         // 1006 bsr.s 100c
		0x6000, 0x0006, // 1008 bra.w 1010
		0x7209, // 100c moveq #9,d1
		0x4E75, // 100e rts
		0x4E71, // 1010 nop
	}, 1+4+1+2+1+1, nil)
	if c.D[0]&0xFFFF != 0xFFFF || c.D[1] != 9 || c.PC != 0x1012 {
		t.Fatalf("d0 %x d1 %x pc %x", c.D[0], c.D[1], c.PC)
	}
}

func TestMulDivShift(t *testing.T) {
	// moveq #-3,d0 ; moveq #7,d1 ; muls d1,d0 -> -21
	c, _ := run(t, []uint16{0x70FD, 0x7207, 0xC1C1}, 3, nil)
	if int32(c.D[0]) != -21 {
		t.Fatalf("muls %d", int32(c.D[0]))
	}
	// move.l #100003,d0 ; divu #10,d0 -> q 10000 r 3
	c, _ = run(t, []uint16{0x203C, 0x0001, 0x86A3, 0x80FC, 0x000A}, 2, nil)
	if c.D[0] != 3<<16|10000 {
		t.Fatalf("divu %x", c.D[0])
	}
	// moveq #-128,d0 ; asr.b #2,d0 -> $E0 ; lsl.w #4 of $0F0F -> $F0F0
	c, _ = run(t, []uint16{0x7080, 0xE400}, 2, nil)
	if c.D[0]&0xFF != 0xE0 {
		t.Fatalf("asr %x", c.D[0])
	}
	c, _ = run(t, []uint16{0x303C, 0x0F0F, 0xE948}, 2, nil)
	if c.D[0]&0xFFFF != 0xF0F0 {
		t.Fatalf("lsl %x", c.D[0])
	}
	// rol.w #4 of $1234 -> $2341
	c, _ = run(t, []uint16{0x303C, 0x1234, 0xE958}, 2, nil)
	if c.D[0]&0xFFFF != 0x2341 {
		t.Fatalf("rol %x", c.D[0])
	}
}

func TestBCDAndBits(t *testing.T) {
	// moveq #$19,d0 ; moveq #$28,d1 ; abcd d1,d0 -> $47
	c, _ := run(t, []uint16{0x7019, 0x7228, 0xC101}, 3, nil)
	if c.D[0]&0xFF != 0x47 {
		t.Fatalf("abcd %x", c.D[0])
	}
	// moveq #0,d0 ; bset #5,d0 ; btst #5,d0 -> Z clear
	c, _ = run(t, []uint16{0x7000, 0x08C0, 0x0005, 0x0800, 0x0005}, 3, nil)
	if c.D[0] != 0x20 || c.SR&FlagZ != 0 {
		t.Fatalf("bset %x sr %x", c.D[0], c.SR)
	}
}

func TestInterrupt(t *testing.T) {
	// vector 28 (level 4 autovector) -> $1100 ; main: move #$2000,sr ; bra self
	c, m := run(t, []uint16{0x46FC, 0x2000, 0x60FE}, 0, nil)
	m.Write16(28*4, 0)
	m.Write16(28*4+2, 0x1100)
	c.Step()
	c.Step()
	c.IPL = 4
	c.Step()
	if c.PC != 0x1100 || c.SR>>8&7 != 4 {
		t.Fatalf("pc %x sr %x", c.PC, c.SR)
	}
}

// TestKeyHooks checks what an FD1094 listens for: a CMPI.L with a data
// register, and RTE.
func TestKeyHooks(t *testing.T) {
	var got []uint32
	rte := 0
	c, _ := run(t, []uint16{
		0x0C80, 0x0012, 0xFFFF, // CMPI.L #12FFFF,D0
		0x0C83, 0x0034, 0xFFFF, // CMPI.L #34FFFF,D3
		0x0C40, 0x0056, // CMPI.W #56,D0
		0x0C90, 0x0078, 0xFFFF, // CMPI.L #78FFFF,(A0)
		0x4E73, // RTE
	}, 5, func(c *CPU) {
		c.Cmpi = func(reg, v uint32) { got = append(got, reg, v) }
		c.Rte = func() { rte++ }
	})
	if len(got) != 4 || got[0] != 0 || got[1] != 0x12FFFF || got[2] != 3 || got[3] != 0x34FFFF {
		t.Errorf("CMPI: %X", got)
	}
	if rte != 1 {
		t.Errorf("%d RTEs, at %X", rte, c.PC)
	}
}
