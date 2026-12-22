package ppc

import (
	"encoding/binary"
	"testing"
)

type flatBus [0x10000]byte

func (b *flatBus) Read8(a uint32) uint8     { return b[a&0xFFFF] }
func (b *flatBus) Read16(a uint32) uint16   { return binary.BigEndian.Uint16(b[a&0xFFFF:]) }
func (b *flatBus) Read32(a uint32) uint32   { return binary.BigEndian.Uint32(b[a&0xFFFF:]) }
func (b *flatBus) Read64(a uint32) uint64   { return binary.BigEndian.Uint64(b[a&0xFFFF:]) }
func (b *flatBus) Write8(a uint32, v uint8) { b[a&0xFFFF] = v }
func (b *flatBus) Write16(a uint32, v uint16) {
	binary.BigEndian.PutUint16(b[a&0xFFFF:], v)
}
func (b *flatBus) Write32(a uint32, v uint32) {
	binary.BigEndian.PutUint32(b[a&0xFFFF:], v)
}
func (b *flatBus) Write64(a uint32, v uint64) {
	binary.BigEndian.PutUint64(b[a&0xFFFF:], v)
}

// TestLoop sums 10..1 with add/addic./bne, shifts with rlwinm and goes
// through memory with stw/lwz.
func TestLoop(t *testing.T) {
	bus := &flatBus{}
	prog := []uint32{
		0x38600000, // li r3,0
		0x3880000A, // li r4,10
		0x7C632214, // loop: add r3,r3,r4
		0x3484FFFF, // addic. r4,r4,-1
		0x4082FFF8, // bne loop
		0x54652036, // rlwinm r5,r3,4,0,27
		0x90A00800, // stw r5,0x800(0)
		0x80C00800, // lwz r6,0x800(0)
		0x48000000, // b .
	}
	for i, w := range prog {
		bus.Write32(0x100+uint32(i)*4, w)
	}
	c := New(bus, 0x00081203)
	for i := 0; i < 60; i++ {
		c.Step()
	}
	if c.R[3] != 55 || c.R[5] != 880 || c.R[6] != 880 || c.R[4] != 0 {
		t.Fatalf("r3=%d r4=%d r5=%d r6=%d", c.R[3], c.R[4], c.R[5], c.R[6])
	}
	if c.PC != 0xFFF00120 {
		t.Fatalf("pc %08x", c.PC)
	}
}

// TestIdle checks that skipping time matches running it tick by tick.
func TestIdle(t *testing.T) {
	for _, dec := range []uint32{5, 1000, 0x80000005, 0} {
		for _, n := range []int{1, 3, 17, 5000, 40000} {
			a := New(&flatBus{}, 0)
			b := New(&flatBus{}, 0)
			a.DEC, b.DEC = dec, dec
			a.tbAcc, b.tbAcc = 2, 2
			got := a.Idle(n)
			want := 0
			for want < n {
				want++
				b.Cycles++
				b.tbAcc++
				if b.tbAcc >= b.TBDiv {
					b.tbAcc = 0
					b.TB++
					old := b.DEC
					b.DEC--
					if old&0x80000000 == 0 && b.DEC&0x80000000 != 0 {
						b.decPending = true
						break
					}
				}
			}
			if got != want || a.DEC != b.DEC || a.TB != b.TB || a.tbAcc != b.tbAcc || a.decPending != b.decPending || a.Cycles != b.Cycles {
				t.Fatalf("dec %x n %d: got %d %x %d %d %v, want %d %x %d %d %v", dec, n, got, a.DEC, a.TB, a.tbAcc, a.decPending, want, b.DEC, b.TB, b.tbAcc, b.decPending)
			}
		}
	}
}
