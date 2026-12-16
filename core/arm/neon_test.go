package arm

import (
	"encoding/binary"
	"math"
	"testing"
)

// runNeon executes ARM instructions from RAM at 0x100 in user mode.
func runNeon(t *testing.T, setup func(c *CPU), insns ...uint32) *CPU {
	ram := make([]byte, 1<<16)
	c := New(ram, 0, nil)
	c.Reset()
	c.SetCPSR(ModeUSR, 0x1f)
	c.CPACR = 0xf << 20
	c.FPEXC = 1 << 30
	for i, w := range insns {
		binary.LittleEndian.PutUint32(ram[0x100+4*i:], w)
	}
	setup(c)
	c.Enter(0x100)
	c.OnUndef = func(c *CPU, pc, insn uint32) bool { t.Fatalf("undefined %08x at %#x", insn, pc); return true }
	c.Run(len(insns))
	return c
}

func fq(a, b, c2, d float32) (uint64, uint64) {
	return uint64(math.Float32bits(a)) | uint64(math.Float32bits(b))<<32, uint64(math.Float32bits(c2)) | uint64(math.Float32bits(d))<<32
}

func TestNeonBasics(t *testing.T) {
	c := runNeon(t, func(c *CPU) {
		c.D[2], c.D[3] = fq(1, 2, 3, 4)     // q1
		c.D[4], c.D[5] = fq(10, 20, 30, 40) // q2
		c.D[9] = uint64(math.Float32bits(3)) | uint64(math.Float32bits(5))<<32
		c.D[10] = uint64(math.Float32bits(0)) | uint64(math.Float32bits(2))<<32
		c.R[0], c.R[1], c.R[2] = 0x1000, 0x2000, 0xabcd1234
		for i := 0; i < 16; i++ {
			c.Ram[0x1000+i] = byte(i)
		}
	},
		0xf2020d44, // vadd.f32 q0, q1, q2
		0xf2806051, // vmov.i32 q3, #1
		0xf2a9896a, // vmul.f32 d8, d9, d10[1]
		0xf4016a8f, // vst1.32 {d6, d7}, [r1]
		0xee393b10, // vmov.32 r3, d9[1]
		0xf3bba742, // vcvt.s32.f32 q5, q1
		0xf222c152, // vorr q6, q1, q1
		0xf388ea14, // vmovl.u8 q7, d4  (d4 is 10.0f, 20.0f as bytes)
	)
	mul := c.D[8]
	want0, want1 := fq(11, 22, 33, 44)
	if c.D[0] != want0 || c.D[1] != want1 {
		t.Errorf("vadd: %x %x", c.D[0], c.D[1])
	}
	if c.D[6] != 0x0000000100000001 || c.D[7] != 0x0000000100000001 {
		t.Errorf("vmov imm: %x %x", c.D[6], c.D[7])
	}
	if f32(mul) != 6 || f32(mul>>32) != 10 {
		t.Errorf("vmul scalar: %v %v", f32(mul), f32(mul>>32))
	}
	if binary.LittleEndian.Uint32(c.Ram[0x2000:]) != 1 || binary.LittleEndian.Uint32(c.Ram[0x200c:]) != 1 {
		t.Errorf("vst1: % x", c.Ram[0x2000:0x2010])
	}
	if c.R[3] != math.Float32bits(5) {
		t.Errorf("vmov scalar: %x", c.R[3])
	}
	if c.D[10] != 1|2<<32 || c.D[11] != 3|4<<32 {
		t.Errorf("vcvt: %x %x", c.D[10], c.D[11])
	}
	if c.D[12] != c.D[2] || c.D[13] != c.D[3] {
		t.Errorf("vorr")
	}
	// 10.0f = 0x41200000: bytes 00 00 20 41
	if c.D[14] != 0x0020_0000_0000|0x0041_0000_0000_0000 {
		t.Errorf("vmovl: %x", c.D[14])
	}
}

func TestNeonDup(t *testing.T) {
	c := runNeon(t, func(c *CPU) { c.R[2] = 0xabcd1234 }, 0xeea82b10) // vdup.32 q4, r2
	if c.D[8] != 0xabcd1234abcd1234 || c.D[9] != 0xabcd1234abcd1234 {
		t.Errorf("vdup: %x %x", c.D[8], c.D[9])
	}
}

func TestNeonLoadStore(t *testing.T) {
	c := runNeon(t, func(c *CPU) {
		c.R[0] = 0x1000
		for i := 0; i < 16; i++ {
			c.Ram[0x1000+i] = byte(i)
		}
		c.D[3] = 0x80000000_00000040
	},
		0xf4200a8d, // vld1.32 {d0, d1}, [r0]!
		0xf3bc2013, // vshr.u32 d2, d3, #4
		0xf3b85006, // vrev64.32 d5, d6 (d6 zero)
	)
	if c.D[0] != 0x0706050403020100 || c.D[1] != 0x0f0e0d0c0b0a0908 || c.R[0] != 0x1010 {
		t.Errorf("vld1: %x %x r0=%x", c.D[0], c.D[1], c.R[0])
	}
	if c.D[2] != 0x08000000_00000004 {
		t.Errorf("vshr: %x", c.D[2])
	}
}

// VRECPE and VRSQRTE differ in bit 7; the float forms set bit 8.
func TestNeonRecipEstimates(t *testing.T) {
	c := runNeon(t, func(c *CPU) {
		c.D[1] = uint64(math.Float32bits(4)) | uint64(math.Float32bits(-8))<<32
		c.D[3] = uint64(math.Float32bits(4)) | uint64(math.Float32bits(16))<<32
		c.D[5] = 0x80000000 | 0x40000000<<32
	},
		0xf3bb0501, // vrecpe.f32 d0, d1
		0xf3bb2583, // vrsqrte.f32 d2, d3
		0xf3bb4405, // vrecpe.u32 d4, d5
	)
	if f32(c.D[0]) != 0.25 || f32(c.D[0]>>32) != -0.125 {
		t.Errorf("vrecpe.f32: %v %v", f32(c.D[0]), f32(c.D[0]>>32))
	}
	if f32(c.D[2]) != 0.5 || f32(c.D[2]>>32) != 0.25 {
		t.Errorf("vrsqrte.f32: %v %v", f32(c.D[2]), f32(c.D[2]>>32))
	}
	if uint32(c.D[4]) != 0xffffffff || uint32(c.D[4]>>32) != 0xffffffff {
		// 1/0.5 = 2 saturates the 1.31 result; under 0.5 gives all ones
		t.Errorf("vrecpe.u32: %#x", c.D[4])
	}
}

// VLD1 and VST1 of whole registers take a short way once the page is in
// the TLB (the second of each here); both ways give the same.
func TestNeonWholeRegisterLoadStore(t *testing.T) {
	c := runNeon(t, func(c *CPU) {
		c.R[0], c.R[1], c.R[2] = 0x1000, 0x2000, 0x2100
		for i := 0; i < 16; i++ {
			c.Ram[0x1000+i] = byte(0x11*i + 3)
		}
	},
		0xf4200a0f, // vld1.8 {d0,d1}, [r0]
		0xf4202a0f, // vld1.8 {d2,d3}, [r0]
		0xf4010a0f, // vst1.8 {d0,d1}, [r1]
		0xf4022a0f, // vst1.8 {d2,d3}, [r2]
	)
	want0 := binary.LittleEndian.Uint64(c.Ram[0x1000:])
	want1 := binary.LittleEndian.Uint64(c.Ram[0x1008:])
	if c.D[0] != want0 || c.D[1] != want1 || c.D[2] != want0 || c.D[3] != want1 {
		t.Errorf("loaded %#x %#x and %#x %#x, want %#x %#x", c.D[0], c.D[1], c.D[2], c.D[3], want0, want1)
	}
	for _, a := range []int{0x2000, 0x2100} {
		if string(c.Ram[a:a+16]) != string(c.Ram[0x1000:0x1010]) {
			t.Errorf("stored at %#x: % x", a, c.Ram[a:a+16])
		}
	}
}

// The directly worked float forms and VSHL give what the general forms give.
func TestNeonFastFloatForms(t *testing.T) {
	insns := []uint32{
		0xf2020d44, // vadd.f32 q0, q1, q2
		0xf2220d44, // vsub.f32 q0, q1, q2
		0xf2020d54, // vmla.f32 q0, q1, q2
		0xf2220d54, // vmls.f32 q0, q1, q2
		0xf3020d54, // vmul.f32 q0, q1, q2
		0xf2031d05, // vadd.f32 d1, d3, d5
		0xf2000d50, // vmla.f32 q0, q0, q0
		0xf3a209c4, // vmul.f32 q0, q1, d4[0]
		0xf3a201e4, // vmla.f32 q0, q1, d4[1]
		0xf3a205c4, // vmls.f32 q0, q1, d4[0]
		0xf2a31945, // vmul.f32 d1, d3, d5[0]
		0xf2002482, // vshl.s8 d2, d2, d16
		0xf3062444, // vshl.u8 q1, q2, q3
		0xf2140442, // vshl.s16 q0, q1, q2
		0xf3131402, // vshl.u16 d1, d2, d3
		0xf2240442, // vshl.s32 q0, q1, q2
		0xf3231402, // vshl.u32 d1, d2, d3
	}
	seed := uint64(0x9e3779b97f4a7c15)
	rnd := func() uint64 {
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		return seed
	}
	for round := 0; round < 200; round++ {
		var regs [32]uint64
		for i := range regs {
			regs[i] = rnd()
			if round%3 == 0 { // ordinary numbers too
				regs[i] = uint64(math.Float32bits(float32(int32(rnd()))/65536)) | uint64(math.Float32bits(float32(int32(rnd()))/3))<<32
			}
			if round%3 == 1 { // shift counts near the lane widths
				for b := 0; b < 64; b += 8 {
					regs[i] = regs[i]&^(255<<b) | uint64(uint8(int8(rnd()%67)-33))<<b
				}
			}
		}
		for _, insn := range insns {
			run := func(slow bool) [32]uint64 {
				noNeonFast = slow
				defer func() { noNeonFast = false }()
				return runNeon(t, func(c *CPU) { c.D = regs }, insn).D
			}
			if a, b := run(false), run(true); a != b {
				t.Fatalf("%08x: fast %x, general %x", insn, a[:6], b[:6])
			}
		}
	}
}
