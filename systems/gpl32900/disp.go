package gpl32900

import "fmt"

// The display controller (0x93000000): a primary layer, two OSD layers, a
// frame-end interrupt (line 23). Register names are from reg_disp.h.
const (
	dispBase   = 0x93000000
	dispIrqEn  = 0x80
	dispIrqSrc = 0x84
	dispCtrl   = 0xfc
	irqLCD     = 23
)

type disp struct {
	r [0x400]uint32 // the first 4 KB of registers, by word
}

func (d *disp) read(off uint32) uint32 {
	if off < 0x1000 {
		return d.r[off>>2]
	}
	return 0
}

func (m *Machine) dispWrite(off, v uint32) {
	d := &m.disp
	if off >= 0x1000 {
		return
	}
	if off == dispIrqSrc {
		// bits 0, 2-4: status, a 1 clears; bit 1: "take the new settings at
		// the next frame", set by a 1 and cleared by the hardware; the rest
		// is settings (gamma bank...).
		old := d.r[off>>2]
		v = v&^0x1f | (old|v)&2 | old&0x1d&^v
	}
	d.r[off>>2] = v
	m.dispIRQ()
}

func (m *Machine) dispIRQ() {
	d := &m.disp
	m.SetIRQ(irqLCD, d.r[dispIrqEn>>2]&d.r[dispIrqSrc>>2]&0x1d != 0)
}

// dispFrame ends a frame: new settings take effect and the frame-end flag
// rises.
func (m *Machine) dispFrame() {
	if m.ppu.pending { // the PPU's frame is shown: say it is done
		m.ppu.pending = false
		m.ppu.r[ppuIrqState] |= 1
		m.ppuIRQ()
	}
	d := &m.disp
	if d.r[dispCtrl>>2]>>30 == 0 {
		return // no output
	}
	d.r[dispIrqSrc>>2] = d.r[dispIrqSrc>>2]&^2 | 4
	m.dispIRQ()
}

// DispState lists the display registers that are set, for debugging.
func (m *Machine) DispState() string {
	s := "disp:"
	for i, v := range m.disp.r[:0x40] {
		if v != 0 {
			s += fmt.Sprintf(" %02x=%x", i*4, v)
		}
	}
	return s + "\n"
}

// Layers gives the frame buffer address of each display layer (physical).
func (m *Machine) Layers() []uint32 {
	return []uint32{m.disp.r[0x10/4], m.disp.r[0x30/4], m.disp.r[0x50/4]}
}
