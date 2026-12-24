package mb86233

import (
	"math"
	"testing"
)

type bus struct{ in, out []uint32 }

func (b *bus) ReadIO(uint16) uint32   { return 0 }
func (b *bus) WriteIO(uint16, uint32) {}
func (b *bus) ReadRF(n uint32) (uint32, bool) {
	if n == 1 {
		if len(b.in) == 0 {
			return 0, false
		}
		v := b.in[0]
		b.in = b.in[1:]
		return v, true
	}
	return 0, true
}
func (b *bus) WriteRF(n uint32, v uint32) {
	if n == 2 {
		b.out = append(b.out, v)
	}
}
func (b *bus) Full() bool { return len(b.out) >= 8 }

// A program that adds pairs from the input FIFO: it waits when there is
// nothing to read and goes on when there is.
func TestFIFO(t *testing.T) {
	b := &bus{}
	c := New(b)
	mov := func(from, to, alu uint32) uint32 { return 7<<26 | alu<<21 | 7<<18 | (6<<6|to)<<9 | from }
	copy(c.Prog[:], []uint32{
		mov(0x21, 0x10, 0),       // A = FIFO
		mov(0x21, 0x19, 0),       // D = FIFO
		0x0F<<26 | 0x06<<20,      // D += A is a float result: only moves carry it
		mov(0x10, 0x13, 0x06),    // D += A (B = A)
		mov(0x19, 0x22, 0),       // FIFO = D
		0x2F<<26 | 0x16<<20 | 00, // again
	})
	c.Halted = false
	if n := c.Run(100); n != 0 || !c.Stalled {
		t.Fatalf("ran %d on an empty FIFO", n)
	}
	b.in = append(b.in, math.Float32bits(1.5), math.Float32bits(2.25), math.Float32bits(-4))
	c.Run(100)
	if len(b.out) != 1 || math.Float32frombits(b.out[0]) != 3.75 || !c.Stalled || c.PC != 1 {
		t.Fatalf("out %v pc %d", b.out, c.PC)
	}
	if c.Bad != 0 {
		t.Errorf("unknown instruction at %x", c.BadAt)
	}
}

// The repeat count and an index that steps by I.
func TestRepeat(t *testing.T) {
	c := New(&bus{})
	copy(c.Prog[:], []uint32{
		0x10000000 | 0x06<<24&0x0F000000 | 1 | 1<<30, // I1 = 1 (ldi 06)
		0x43000010,                             // X1 = 10h
		0x0F<<26 | 2<<17 | 5,                   // five times:
		7<<26 | 7<<18 | (0<<6|0x03)<<9 | 0x100, // RAM[X1++] = X1
	})
	c.Prog[0] = 0x46000001
	c.Halted = false
	c.Run(8)
	for i := uint32(0x10); i < 0x15; i++ {
		if c.RAM[i] != i {
			t.Errorf("RAM[%x] = %x", i, c.RAM[i])
		}
	}
	if c.RAM[0x15] != 0 || c.PC != 4 {
		t.Errorf("RAM[15] %x, PC %x", c.RAM[0x15], c.PC)
	}
}
