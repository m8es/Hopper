package arcade

import (
	"encoding/binary"

	"leapemu/core/sharc"
)

// Model 2B: the board of Model 2C with Analog Devices' SHARC as the
// geometry processor in place of the TGPx4, and the protection chips a few
// of its games carry.

const m2SharcClock = 40000000

// m2SharcBus is what the SHARC sees outside itself, by 32-bit word.
type m2SharcBus struct{ g *model2 }

func (b *m2SharcBus) Read32(a uint32) uint32 {
	g := b.g
	switch {
	case a >= 0x400000 && a < 0xC00000:
		v := g.fifoIn[0]
		g.fifoIn = g.fifoIn[1:]
		return v
	case a >= 0x1400000 && a < 0x1C00000:
		return binary.LittleEndian.Uint32(g.buf[(a*4)&(m2BufSize-4):])
	case a >= 0x1C00000 && a < 0x1E00000:
		if o := int(a-0x1C00000) * 4; o+4 <= len(g.cdata) {
			return binary.LittleEndian.Uint32(g.cdata[o:])
		}
	}
	return 0
}

func (b *m2SharcBus) Write32(a, v uint32) {
	g := b.g
	switch {
	case a >= 0xC00000 && a < 0x1400000:
		g.fifoOut = append(g.fifoOut, v)
	case a >= 0x1400000 && a < 0x1C00000:
		binary.LittleEndian.PutUint32(g.buf[(a*4)&(m2BufSize-4):], v)
	}
}

func (b *m2SharcBus) Ready(a uint32, write bool) bool {
	switch {
	case !write && a >= 0x400000 && a < 0xC00000:
		return len(b.g.fifoIn) > 0
	case write && a >= 0xC00000 && a < 0x1400000:
		return len(b.g.fifoOut) < m2OutSize
	}
	return true
}

// Flag: FLAG0 is the input FIFO empty, FLAG1 the output FIFO full.
func (b *m2SharcBus) Flag(n int) bool {
	return n == 0 && len(b.g.fifoIn) == 0 || n == 1 && len(b.g.fifoOut) >= m2OutSize
}

const m2OutSize = 8

// useSharc makes the board a Model 2B. Most games write the SHARC's
// registers as two halves, low first; wide ones write them whole.
func (g *model2) useSharc(wide bool) {
	g.copro = nil
	g.sharc = sharc.New(&m2SharcBus{g})
	g.iopWide = wide
}

// writeIOP is the i960 writing SHARC register n.
func (g *model2) writeIOP(n, v uint32) {
	if g.iopWide || n == 4 { // register 4 takes the program, 16 bits at a time
		g.sharc.HostIOP(n, v)
		return
	}
	if g.iopHalf = !g.iopHalf; g.iopHalf {
		g.iopLow = v & 0xFFFF
		return
	}
	g.sharc.HostIOP(n, v<<16|g.iopLow)
}

// haltCopro and startCopro are the program upload's beginning and end.
func (g *model2) haltCopro() {
	switch {
	case g.tgp != nil:
		g.tgp.cpu.Halted = true
	case g.sharc == nil:
		g.copro.Halted = true
	case !g.sharc.Halted:
		g.sharc.Reset()
		g.sharc.Halted = true
	}
}

func (g *model2) startCopro() {
	switch {
	case g.tgp != nil:
		g.tgp.cpu.Reset()
		g.tgp.cpu.Halted = false
	case g.sharc != nil:
		g.sharc.Halted = false
	default:
		g.copro.Reset()
		g.copro.Halted = false
	}
}

// runCopro gives the geometry processor its share of a slice of n of the
// i960's instructions, and is how many instructions it ran.
func (g *model2) runCopro(n int) int {
	if g.sharc != nil {
		return g.sharc.Run(n * (m2SharcClock / 1000) / (m2Clock / 2 / 1000))
	}
	if g.tgp != nil {
		return g.tgp.cpu.Run(n * (m2TGPClock / 1000) / (m2Clock / 2 / 1000))
	}
	if g.copro.Halted {
		return 0
	}
	return g.copro.Run(n * (m2Copro / 57) / (m2Clock / 2 / 57))
}

// --- protection ---

// m2Prot is a protection chip with its RAM at 0x01D80000. With a key it is
// the 315-5881, which decrypts what the game puts in that RAM. Without one
// it is the 315-5838, whose decompressor Dead or Alive uses for one text
// that it then compares with its own.
type m2Prot struct {
	ram   []byte
	crypt *crypt5881
	pos   uint32
	busy  bool
}

const m2ProtText = "  TECMO LTD.  DEAD OR ALIVE  1996.10.22  VER. 1.00"

func newM2Prot(key uint32) *m2Prot {
	if key == 0 {
		return &m2Prot{ram: make([]byte, 0x8000)}
	}
	p := &m2Prot{ram: make([]byte, 0x10000)}
	p.crypt = &crypt5881{key: key, read: func(a uint32) uint16 {
		return binary.BigEndian.Uint16(p.ram[a&0x7FFF*2:])
	}}
	return p
}

// mem is the chip's RAM from offset o on, or nil at its registers.
func (p *m2Prot) mem(o uint32) []byte {
	if int(o) >= len(p.ram) || p.crypt == nil && (o >= 0x7FF0 || o&^3 == 0x400C) {
		return nil
	}
	return p.ram[o:]
}

// read16 reads a register, or is false.
func (p *m2Prot) read16(o uint32) (uint16, bool) {
	if p.crypt != nil {
		switch o {
		case 0x10000: // bit 0: busy
			return 0, true
		case 0x1000E:
			if p.crypt.firstRead {
				p.crypt.firstRead = false
				return 0, true
			}
			v := p.crypt.decrypt()
			return v>>8 | v<<8, true
		}
		return 0, false
	}
	switch o &^ 3 {
	case 0x7FF8:
		b := func() (v uint16) {
			if int(p.pos) < len(m2ProtText) {
				v = uint16(m2ProtText[p.pos])
			}
			p.pos++
			return
		}
		return b()<<8 | b(), true
	case 0x400C: // it seems to be a busy flag
		if p.busy = !p.busy; p.busy {
			return 0xFFFF, true
		}
		return 0xFFF0, true
	}
	return 0, false
}

func (p *m2Prot) write(o, v, mask uint32) bool {
	if p.crypt != nil {
		if o&^0xF != 0x10000 {
			return false
		}
		if o == 0x10008 && mask&0xFFFF != 0 {
			p.crypt.setAddrLow(uint16(v))
			p.crypt.firstRead = true
		}
		if o == 0x10008 && mask&0xFFFF0000 != 0 {
			p.crypt.setAddrHigh(0)
			p.crypt.firstRead = true
		}
		if o == 0x1000C && mask&0xFFFF != 0 {
			p.crypt.setSubkey(uint16(v))
		}
		return true
	}
	if o == 0x7FF0 {
		p.pos = (p.pos&^mask | v&mask) & 0x7FFFFF
		return true
	}
	return o&^0xF == 0x7FF0
}
