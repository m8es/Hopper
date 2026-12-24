package arcade

import (
	"encoding/binary"

	"leapemu/core/mb86233"
)

// The Model 2A's (and first Model 2's) coprocessor: Fujitsu's TGP, with
// its FIFOs, a banked window on the board's memories, and Sega's lookup
// tables for sine, arc tangent, 1/x and 1/sqrt(x) in ROM.

const m2TGPClock = 50000000 / 3 // instructions a second

type m2TGPBus struct {
	g     *model2
	table []byte // the lookup ROMs: 64K words

	bank  uint32
	angle uint32
	inv   uint32
	isqrt uint32
	atan  [4]uint32
}

func (b *m2TGPBus) lookup(i uint32) uint32 {
	return binary.LittleEndian.Uint32(b.table[(i&0xFFFF)*4:])
}

func (b *m2TGPBus) ReadIO(a uint16) uint32 {
	if b.bank&0xC00000 != 0 {
		at := b.bank&0xFF0000 | uint32(a)
		if at&0x800000 != 0 {
			if n := uint32(len(b.g.cdata) / 4); n > 0 {
				return binary.LittleEndian.Uint32(b.g.cdata[(at&(n-1))*4:])
			}
			return 0
		}
		return binary.LittleEndian.Uint32(b.g.buf[(at&0x7FFF)*4:])
	}
	n := uint32(a)
	switch {
	case n >= 0x20 && n < 0x24: // sine, and a quarter turn on for each address
		ang := b.angle + (n-0x20)*0x4000
		i := ang & 0x3FFF
		if ang&0x4000 != 0 {
			i = min(0x4000-i, 0x3FFF)
		}
		return b.lookup(i) ^ ang&0x8000<<16
	case n >= 0x24 && n < 0x28:
		return b.arctan()
	case n == 0x28 || n == 0x29: // 1/x: a first guess and its slope
		v := b.lookup(0x8000 | b.inv>>9&0x3FFE | n&1)
		e := v>>23 + 0x7F - b.inv>>23&0xFF
		v = v&0x7FFFFF | e&0xFF<<23
		if n&1 != 0 && b.inv>>31 != 0 {
			v |= 1 << 31
		}
		return v
	case n == 0x2A || n == 0x2B: // 1/sqrt(x)
		v := b.lookup(0xC000 | 0x2000 ^ (b.isqrt>>10&0x3FFE | n&1))
		e := v>>23 + 0x3F - b.isqrt>>24&0x7F
		v = v&0x807FFFFF | e&0xFF<<23
		if n&1 == 0 {
			v &= 0x7FFFFFFF
		}
		return v
	}
	return 0
}

// arctan looks up the angle of the quotient in atan[3], and turns it into
// the octant that the two sides' signs and sizes give.
func (b *m2TGPBus) arctan() uint32 {
	x, y := b.atan[0], b.atan[1]
	shift := uint8(0x88 - b.atan[3]>>23)
	i := uint32(0)
	if shift <= 0x17 {
		i = min((b.atan[3]&0x7FFFFF|0x800000)>>shift, 0x3FFF)
	}
	xn, yn, steep := x>>31 != 0, y>>31 != 0, x&0x7FFFFFFF <= y&0x7FFFFFFF
	v := b.lookup(0x4000 | i)
	if xn != yn != steep {
		v >>= 16
	}
	if steep {
		v += 0x4000
	}
	if xn && !steep || yn && steep {
		v += 0x8000
	}
	return v & 0xFFFF
}

func (b *m2TGPBus) WriteIO(a uint16, v uint32) {
	if b.bank&0xC00000 != 0 {
		if b.bank&0x400000 != 0 {
			binary.LittleEndian.PutUint32(b.g.buf[uint32(a)&0x7FFF*4:], v)
		}
		return
	}
	switch {
	case a >= 0x20 && a < 0x24:
		b.angle = v
	case a >= 0x24 && a < 0x28:
		b.atan[a&3] = v
		b.g.tgp.GPIO[0] = b.atan[0]&0x7FFFFFFF <= b.atan[1]&0x7FFFFFFF
	case a == 0x28 || a == 0x29:
		b.inv = v
	case a == 0x2A || a == 0x2B:
		b.isqrt = v
	}
}

func (b *m2TGPBus) ReadRF(n uint32) (uint32, bool) {
	g := b.g
	if n != 1 {
		return 0, true
	}
	if len(g.fifoIn) == 0 {
		return 0, false
	}
	v := g.fifoIn[0]
	g.fifoIn = g.fifoIn[1:]
	return v, true
}

func (b *m2TGPBus) WriteRF(n uint32, v uint32) {
	switch n {
	case 2:
		b.g.fifoOut = append(b.g.fifoOut, v)
	case 3:
		b.bank = v
	}
}

func (b *m2TGPBus) Full() bool { return len(b.g.fifoOut) >= 8 }

// --- the board's coprocessor, whichever it is ---

func (g *model2) coproHalt(on bool) {
	switch {
	case g.tgp != nil:
		if !on {
			g.tgp.Reset()
		}
		g.tgp.Halted = on
	default:
		if !on {
			g.copro.Reset()
		}
		g.copro.Halted = on
	}
}

// coproLoad stores a word of its program.
func (g *model2) coproLoad(v uint32) {
	n := g.coproCnt
	g.coproCnt++
	if g.tgp != nil {
		g.tgp.Prog[n&0xFFF] = v
		return
	}
	p := &g.copro.Prog[n/2&0xFFF] // two words an instruction
	if n&1 != 0 {
		*p = *p&0xFFFFFFFF | uint64(v)<<32
	} else {
		*p = *p&^0xFFFFFFFF | uint64(v)
	}
}

func (g *model2) coproRun(n int) int {
	if g.tgp != nil {
		return g.tgp.Run(n)
	}
	if g.copro.Halted {
		return 0
	}
	return g.copro.Run(n)
}

func newM2TGP(g *model2, table []byte) {
	g.tgpBus = &m2TGPBus{g: g, table: table}
	g.tgp = mb86233.New(g.tgpBus)
}
