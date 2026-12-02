package gpl32900

import (
	"math/rand"
	"testing"
)

// Wild register values (a game's garbage, or a state from another
// version) must not crash the drawing: the PPU, the OpenVG engine and the
// sound unit read memory where their registers point.
func TestWildRegistersDoNotCrash(t *testing.T) {
	m := New()
	rnd := rand.New(rand.NewSource(1))
	wild := func() uint32 {
		switch rnd.Intn(4) {
		case 0:
			return rnd.Uint32()
		case 1:
			return 0xffffffff - uint32(rnd.Intn(64))
		case 2:
			return uint32(len(m.RAM)) - uint32(rnd.Intn(64))
		}
		return uint32(rnd.Intn(512))
	}
	for round := 0; round < 40; round++ {
		for i := range m.ppu.r {
			m.ppu.r[i] = wild()
		}
		m.ppu.r[ppuEnable] |= 1
		m.renderPPU()
		for i := range m.ovg.r {
			m.ovg.r[i] = wild()
		}
		m.ovg.r[ovgPathCount/4] = uint32(rnd.Intn(64))
		m.ovgDraw()
		m.ovgDMA()
		for i := range m.spu.Reg {
			m.spu.Reg[i] = uint16(wild())
		}
		m.spuWrite(spuCtrlBase, 0xffff)
		m.spuMix(64)
	}
}
