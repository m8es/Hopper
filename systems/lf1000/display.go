package lf1000

import (
	"fmt"
	"io"

	"leapemu/systems/lf2000"
)

// The display: the MLC (multi-layer controller) at 0xC0004000 is the
// LF2000's design with the same register layout, so the LF2000's renderer
// draws it. The DPC at 0xC0003000 drives the 320 x 240 panel.

// DisplayState captures the registers that describe the current picture.
func (m *Machine) DisplayState() lf2000.DisplayState {
	var r [64]uint32
	for i := range r {
		r[i] = m.regs[offMLC+uint32(i)*4]
	}
	if m.MachID == ExplorerMachID {
		// the Explorer's software gives addresses in the memory's mirror
		// with bit 31 set (0x82E00000 for 0x02E00000)
		for _, o := range []uint32{0x38, 0x34 + 0x38, 0x8c, 0x90, 0x94} {
			r[o/4] &^= 0x80000000
		}
	}
	return lf2000.NewDisplayState(r[:], m.RAM, 0)
}

// Render composes the current frame into dst (RGBA, w*h*4 bytes).
func (m *Machine) Render(dst []byte, w, h int) bool {
	d := m.DisplayState()
	return d.Render(dst, w, h)
}

// ScreenSize is the panel size the system programmed (320 x 240).
func (m *Machine) ScreenSize() (w, h int) {
	d := m.DisplayState()
	w, h = d.Size()
	if m.regs[offMLC+4] == 0 {
		return 320, 240
	}
	return
}

// DumpDisplayRegs prints the MLC state for debugging.
func (m *Machine) DumpDisplayRegs(w io.Writer) {
	r := func(o uint32) uint32 { return m.regs[offMLC+o] }
	fmt.Fprintf(w, "MLC ctl=%08x size=%08x bg=%08x\n", r(0), r(4), r(8))
	for l := uint32(0); l < 2; l++ {
		b := l * 0x34
		fmt.Fprintf(w, " L%d lr=%08x tb=%08x ctl=%08x hs=%d vs=%d tp=%08x addr=%08x\n", l, r(b+0x0c), r(b+0x10), r(b+0x24), r(b+0x28), r(b+0x2c), r(b+0x30), r(b+0x38))
	}
	fmt.Fprintf(w, " video: %08x %08x ctl=%08x vs=%08x addr=%08x %08x %08x\n", r(0x74), r(0x78), r(0x7c), r(0x80), r(0x8c), r(0x90), r(0x94))
}
