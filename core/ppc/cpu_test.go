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
