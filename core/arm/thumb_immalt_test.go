package arm

import (
	"encoding/binary"
	"testing"
)

// The ARM instructions thumbImmAlt writes for Thumb-2 immediates ARM can't
// encode give the same registers and flags as the Thumb instruction, run
// by the interpreter: every such immediate of MOV, MVN, AND, BIC, ADD,
// SUB, CMP, CMN, ADC and SBC, with and without flags, from random
// registers and flags.
func TestThumbImmAlt(t *testing.T) {
	rng := uint64(11)
	rnd := func() uint32 {
		rng ^= rng << 13
		rng ^= rng >> 7
		rng ^= rng << 17
		return uint32(rng)
	}
	run := func(code []byte, thumb bool, regs [16]uint32, flags uint32, steps int) ([16]uint32, uint32) {
		ram := make([]byte, 0x4000)
		copy(ram[0x1000:], code)
		c := New(ram, 0, nullBus{})
		mode := uint32(0x1f)
		if thumb {
			mode |= 0x20
		}
		c.SetCPSR(mode, flags|mode)
		c.T = thumb
		c.R = regs
		c.R[15] = 0x1000
		for i := 0; i < steps; i++ {
			c.Run(1)
		}
		return c.R, c.CPSR() & 0xf0000000
	}
	tried, pairs := 0, 0
	check := func(hw1, hw2 uint32, v uint32) {
		ti, ok := thumbDecode(0x1000, hw1, hw2, false)
		if !ok {
			return
		}
		tried++
		if ti.arm2 != 0 {
			pairs++
		}
		var tc [4]byte
		var ac [8]byte
		binary.LittleEndian.PutUint16(tc[:], uint16(hw1))
		binary.LittleEndian.PutUint16(tc[2:], uint16(hw2))
		binary.LittleEndian.PutUint32(ac[:], ti.arm)
		binary.LittleEndian.PutUint32(ac[4:], ti.arm2)
		steps := 1
		if ti.arm2 != 0 {
			steps = 2
		}
		for k := 0; k < 8; k++ {
			var regs [16]uint32
			for r := range regs[:13] {
				regs[r] = rnd()
			}
			regs[13] = 0x2000
			if k&1 == 0 {
				regs[1] = [6]uint32{0, 1, 0xffffffff, 0x7fffffff, 0x80000000, -v}[k/2%6]
			}
			flags := rnd() & 0xf0000000
			tr, tf := run(tc[:], true, regs, flags, 1)
			ar, af := run(ac[:], false, regs, flags, steps)
			tr[15], ar[15] = 0, 0
			if tr != ar || tf != af {
				t.Fatalf("%04x %04x (as %08x %08x) from r1=%#x flags %#x: thumb r2=%#x flags %#x, arm r2=%#x flags %#x", hw1, hw2, ti.arm, ti.arm2, regs[1], flags, tr[2], tf, ar[2], af)
			}
		}
	}
	// ADDW, SUBW of 12-bit values ARM can't encode
	for _, op := range []uint32{0, 10} {
		for imm := uint32(0); imm < 4096; imm++ {
			if _, ok := armImm(imm); ok {
				continue
			}
			for _, rn := range []uint32{1, 13} {
				hw1 := 0xf200 | imm>>11<<10 | op<<4 | rn
				hw2 := imm>>8&7<<12 | 2<<8 | imm&0xff
				check(hw1, hw2, imm)
			}
		}
	}
	for _, op := range []uint32{0, 1, 2, 3, 4, 8, 10, 11, 13} {
		for s := uint32(0); s < 2; s++ {
			for imm := uint32(0); imm < 4096; imm++ {
				v, _ := thumbExpandImm(imm, false)
				if _, ok := armImm(v); ok {
					continue
				}
				rns := []uint32{1}
				if op == 2 || op == 3 {
					rns = []uint32{15, 1}
				}
				for _, rn := range rns {
					for _, cmp := range []bool{false, true} {
						if cmp && !(s == 1 && (op == 8 || op == 13)) {
							continue
						}
						d := uint32(2)
						if cmp {
							d = 15
						}
						hw1 := 0xf000 | imm>>11<<10 | op<<5 | s<<4 | rn
						hw2 := imm>>8&7<<12 | d<<8 | imm&0xff
						check(hw1, hw2, v)
					}
				}
			}
		}
	}
	if tried < 100 {
		t.Fatalf("only %d instructions tried", tried)
	}
	t.Logf("%d instructions checked, %d as two ARM instructions", tried, pairs)
}
