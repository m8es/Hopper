package arcade

import (
	"encoding/binary"

	"leapemu/core/mb86234"
)

// Model 2A: Fujitsu's MB86234 "TGP" as the geometry processor, with tables
// of sines, arc tangents, reciprocals and reciprocal square roots in ROM
// that logic beside it looks up.

const m2TGPClock = 16000000

var m2TGPTables = []ROM{
	{Name: "opr-14742a.45", Size: 0x20000, Region: "tables", Stride: 4, Chunk: 2},
	{Name: "opr-14743a.46", Size: 0x20000, Region: "tables", Offset: 2, Stride: 4, Chunk: 2},
}

// m2TGP is the MB86234 and that logic.
type m2TGP struct {
	cpu    *mb86234.CPU
	tables []byte

	bank         uint32 // the top bits of the external address
	angle        uint32
	atan         [4]uint32
	inv, invSqrt uint32
}

func (g *model2) useTGP(tables []byte) {
	g.copro = nil
	g.tgp = &m2TGP{tables: tables}
	g.tgp.cpu = mb86234.New(&m2TGPBus{g, g.tgp})
}

// table is word i of table n: 0 sine, 1 arc tangent, 2 1/x, 3 1/sqrt(x).
func (t *m2TGP) table(n, i uint32) uint32 {
	return binary.LittleEndian.Uint32(t.tables[(n<<14|i&0x3FFF)*4:])
}

type m2TGPBus struct {
	g *model2
	t *m2TGP
}

func (b *m2TGPBus) memory() bool { return b.t.bank&0xC00000 != 0 }

func (b *m2TGPBus) ReadIO(a uint16) uint32 {
	g, t := b.g, b.t
	if b.memory() {
		w := t.bank&0xFF0000 | uint32(a)
		if w&0x800000 != 0 {
			if len(g.cdata) == 0 {
				return 0
			}
			return binary.LittleEndian.Uint32(g.cdata[int(w&0x7FFFFF)*4%len(g.cdata):])
		}
		return binary.LittleEndian.Uint32(g.buf[w*4&(m2BufSize-4):])
	}
	switch a {
	case 0x20, 0x21, 0x22, 0x23:
		return t.sine(t.angle + uint32(a&3)<<14)
	case 0x24, 0x25, 0x26, 0x27:
		return t.arcTan()
	case 0x28, 0x29:
		return t.reciprocal(uint32(a & 1))
	case 0x2A, 0x2B:
		return t.reciprocalSqrt(uint32(a & 1))
	}
	return 0
}

func (b *m2TGPBus) WriteIO(a uint16, v uint32) {
	g, t := b.g, b.t
	if b.memory() {
		if w := t.bank&0xFF0000 | uint32(a); w&0x400000 != 0 {
			binary.LittleEndian.PutUint32(g.buf[w*4&(m2BufSize-4):], v)
		}
		return
	}
	switch a {
	case 0x20, 0x21, 0x22, 0x23:
		t.angle = v
	case 0x24, 0x25, 0x26, 0x27:
		t.atan[a&3] = v
	case 0x28, 0x29:
		t.inv = v
	case 0x2A, 0x2B:
		t.invSqrt = v
	}
}

// The external registers: 1 the input FIFO, 2 the output FIFO, 3 the bank.
func (b *m2TGPBus) ReadRF(n uint32) uint32 {
	if g := b.g; n == 1 && len(g.fifoIn) > 0 {
		v := g.fifoIn[0]
		g.fifoIn = g.fifoIn[1:]
		return v
	}
	return 0
}

func (b *m2TGPBus) WriteRF(n, v uint32) {
	switch n {
	case 2:
		b.g.fifoOut = append(b.g.fifoOut, v)
	case 3:
		b.t.bank = v
	}
}

func (b *m2TGPBus) Ready(n uint32, write bool) bool {
	return !(n == 1 && !write && len(b.g.fifoIn) == 0 || n == 2 && write && len(b.g.fifoOut) >= m2OutSize)
}

// Pin 0 compares the arc tangent's two arguments.
func (b *m2TGPBus) Pin(n int) bool { return n == 0 && b.t.steep() }

func (t *m2TGP) steep() bool { return t.atan[0]&0x7FFFFFFF <= t.atan[1]&0x7FFFFFFF }

// sine of a 16-bit angle: the table is a quarter turn.
func (t *m2TGP) sine(a uint32) uint32 {
	i := a & 0x3FFF
	if a&0x4000 != 0 {
		i ^= 0x3FFF
	}
	return t.table(0, i) ^ a<<16&0x80000000
}

// arcTan is the 16-bit angle of the point whose coordinates are the first
// two arguments, the fourth being the smaller over the larger. The table
// holds angles up to an eighth of a turn, and in its top halves their
// negatives.
func (t *m2TGP) arcTan() uint32 {
	i := uint32(0)
	if by := 0x88 - t.atan[3]>>23&0xFF; by <= 0x17 { // to a fraction of 14 bits
		i = min((t.atan[3]&0x7FFFFF|0x800000)>>by, 0x3FFF)
	}
	r := t.table(1, i)
	left, down, steep := t.atan[0]>>31 != 0, t.atan[1]>>31 != 0, t.steep()
	if left != down != steep {
		r >>= 16
	}
	if steep {
		r += 0x4000
	}
	if left && !steep || down && steep {
		r += 0x8000
	}
	return r & 0xFFFF
}

// reciprocal is one of the two words, for interpolating, that the table
// has for 1/inv: it holds the mantissas, and the exponent is worked out.
func (t *m2TGP) reciprocal(second uint32) uint32 {
	r := t.table(2, t.inv>>9&0x3FFE|second)
	return (r&0x807FFFFF | (r>>23+0x7F-t.inv>>23&0xFF)&0xFF<<23) ^ t.inv&0x80000000
}

func (t *m2TGP) reciprocalSqrt(second uint32) uint32 {
	r := t.table(3, t.invSqrt>>10&0x3FFE|second^0x2000)
	r = r&0x807FFFFF | (r>>23+0x3F-t.invSqrt>>24&0x7F)&0xFF<<23
	if second == 0 {
		r &= 0x7FFFFFFF
	}
	return r
}
