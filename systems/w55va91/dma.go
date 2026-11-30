package w55va91

import "fmt"

// The copy engine at 0xFFF03000, as the frame buffer driver uses it to move
// a finished picture into the one on show: +0x04 source, +0x08 destination,
// +0x0C length in 32-byte units; writing bit 0 of +0x00 starts it, and it
// reads 1 until done. Hopper copies at once.
const (
	dmaReg = 0xfff03000
)

func (m *Machine) dmaWrite(r, v uint32) bool {
	if r != 0 {
		return false
	}
	m.regs[dmaReg] = v &^ 1
	if v&1 == 0 {
		return true
	}
	m.Copies++
	src, dst := m.regs[dmaReg+4], m.regs[dmaReg+8]
	n := int(m.regs[dmaReg+0xc]) * 32
	if m.Debug != nil {
		fmt.Fprintf(m.Debug, "[dma] %08x -> %08x %d bytes (ctl %x)\n", src, dst, n, v)
	}
	if int(src)+n <= len(m.RAM) && int(dst)+n <= len(m.RAM) {
		copy(m.RAM[dst:int(dst)+n], m.RAM[src:int(src)+n])
	}
	return true
}
