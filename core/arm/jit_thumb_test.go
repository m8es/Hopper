//go:build amd64 && (linux || windows)

package arm

import (
	"encoding/binary"
	"testing"
)

// thumbJIT is thumbLoopCPU's loop with RAM enough for the translator.
func thumbJIT(t testing.TB, iters uint32, check bool) *CPU {
	ram := make([]byte, 2<<20)
	copy(ram, thumbLoop)
	c := New(ram, 0, nullBus{})
	c.SetCPSR(0x1f|0x20, 0xffffffff)
	c.T = true
	c.R[15] = 0
	c.R[1] = 0x8000
	c.R[4] = iters
	if !c.EnableJIT() {
		t.Skip("no translator here")
	}
	c.JITThumb(true)
	if check {
		c.JITVerify(func(s string) { t.Error(s) })
	}
	return c
}

// The Thumb loop translated gives what the interpreter gives.
func TestJITThumbLoop(t *testing.T) {
	for _, check := range []bool{true, false} {
		// to its end (b .): the translator runs whole blocks, so a count
		// of instructions stops elsewhere
		c := thumbJIT(t, 2000, check)
		for i := 0; i < 1000 && c.R[15] != 0x20; i++ {
			c.Run(777)
		}
		ref := thumbLoopCPU(2000)
		for k := 0; ref.R[15] != 0x20 && k < 1e6; k++ {
			ref.step()
		}
		if c.R != ref.R || c.CPSR() != ref.CPSR() || c.IT != ref.IT {
			t.Fatalf("check %v: translated %x cpsr %x, stepped %x cpsr %x", check, c.R, c.CPSR(), ref.R, ref.CPSR())
		}
		if a, b := binary.LittleEndian.Uint32(c.Ram[0x8000:]), func() uint32 { v, _ := ref.Read32(0x8000); return v }(); a != b {
			t.Fatalf("memory %x, want %x", a, b)
		}
		if s := c.JITStats(); check {
			t.Log(s)
		}
	}
}

func BenchmarkJITThumbLoop(b *testing.B) {
	c := thumbJIT(b, 1<<30, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.Run(1 << 16)
	}
	b.ReportMetric(float64(b.N)*(1<<16)/b.Elapsed().Seconds()/1e6, "MIPS")
}

// Random Thumb instructions, each block checked against the interpreter.
func TestJITThumbRandom(t *testing.T) {
	rng := uint64(7)
	rnd := func() uint32 {
		rng ^= rng << 13
		rng ^= rng >> 7
		rng ^= rng << 17
		return uint32(rng)
	}
	fails, ran := 0, 0
	defer func() { t.Logf("%d instructions translated ran", ran) }()
	for prog := 0; prog < 800 && fails < 5; prog++ {
		ram := make([]byte, 2<<20)
		a := uint32(0x1000)
		for n := 0; n < 40; {
			hw1, hw2 := rnd()&0xffff, rnd()&0xffff
			switch rnd() & 7 {
			case 0, 1, 2:
				hw1 = 0xe800 | rnd()&0x17ff // more 32-bit ones
			case 3:
				if n < 36 {
					// an IT block (not AL)
					cond := rnd() % 14
					mask := rnd()&15 | 1
					hw1 = 0xbf00 | cond<<4 | mask
				}
			case 5:
				if rnd()&1 == 0 {
					// a data-processing modified immediate, often one ARM can't
					// encode (replicated patterns, odd rotations)
					op := [9]uint32{0, 1, 2, 3, 8, 10, 11, 13, 2}[rnd()%9]
					rn := rnd() & 15
					if op == 2 || op == 3 {
						rn = 15 // MOV, MVN
					}
					hw1 = 0xf000 | (rnd()&1)<<10 | op<<5 | (rnd()&1)<<4 | rn
					hw2 = (rnd()&7)<<12 | (rnd()&7)<<8 | rnd()&0xff
				} else {
					hw1 = 0x4340 | rnd()&0x3f // MULS
				}
			case 4:
				hw1 = [4]uint32{0xb400, 0xbc00, 0xe92d, 0xe8bd}[rnd()&3] | rnd()&0xff // PUSH, POP
				if hw1>>8 == 0xe9 || hw1>>8 == 0xe8 {
					hw1 &^= 0xff
					hw1 |= [2]uint32{0xe92d, 0xe8bd}[rnd()&1] & 0xff
					hw2 = rnd() & 0x1fff // no SP, LR or PC
				}
			}
			ti, ok := thumbDecode(a, hw1, hw2, false)
			if !ok || ti.kind != tArm && ti.kind != tADR && ti.kind != tIT && ti.kind != tNop {
				continue
			}
			if ti.kind == tArm {
				// nothing that writes the PC or SP (or loads/stores multiple)
				w := ti.arm
				multi := w>>25&7 == 4
				if multi && (w&(1<<15) != 0 || w&(1<<13) != 0 || w>>16&15 != 13 || w&0xffff == 0) {
					continue // only PUSH and POP, without the PC
				}
				if !multi && (w>>12&15 == 15 || w>>16&15 == 15 && w>>26&3 == 1 || w>>12&15 == 13 || w>>16&15 == 13 && w>>21&1 == 1) {
					continue
				}
				if w>>28 == 0xf {
					continue
				}
			}
			binary.LittleEndian.PutUint16(ram[a:], uint16(hw1))
			if hw1 >= 0xe800 {
				binary.LittleEndian.PutUint16(ram[a+2:], uint16(hw2))
			}
			a += ti.size
			n++
		}
		// b back to the start: blocks are translated once they have run a few times
		off := int32(0x1000) - int32(a+4)
		binary.LittleEndian.PutUint16(ram[a:], uint16(0xe000|uint32(off>>1)&0x7ff))
		for i := 0x100000; i < 0x100000+0x10000; i++ {
			ram[i] = byte(rnd())
		}
		c := New(ram, 0, nullBus{})
		c.SetCPSR(0x1f|0x20, rnd()&0xf0000000|0x1f|0x20)
		c.T = true
		c.R[15] = 0x1000
		for r := 0; r < 13; r++ {
			c.R[r] = 0x100000 + rnd()&0xfffc
		}
		c.R[13] = 0x180000
		if !c.EnableJIT() {
			t.Skip("no translator here")
		}
		c.JITThumb(true)
		var snap []byte
		var before [16]uint32
		var bflags uint32
		code := append([]byte(nil), ram[0x1000:a+2]...)
		c.JITVerify(func(s string) {
			if string(c.Ram[0x1000:a+2]) != string(code) {
				return // the program wrote over itself (no cache flush): not the translator's
			}
			fails++
			t.Error(s)
			if bisectHook != nil {
				bisectHook(t, snap, before, bflags)
			}
		})
		c.OnUndef = func(c *CPU, pc, insn uint32) bool { c.Halted = true; return true }
		for i := 0; i < 400 && !c.Halted && string(c.Ram[0x1000:a+2]) == string(code); i++ {
			if bisectHook != nil {
				snap = append(snap[:0], c.Ram...)
				before, bflags = c.R, c.CPSR()
			}
			c.Run(1)
			c.Run(99)
		}
		ran += c.jit.stats.ran
	}
}

var bisectHook func(t *testing.T, ram []byte, r [16]uint32, cpsr uint32)
