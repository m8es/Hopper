package leapster

// The LCD is fed by a DMA channel at 0x01808800 that copies rows of the
// frame buffer in RAM to the panel:
//
//	+0x00 control (bit 0 starts; the BaseROM writes 0x1B)
//	+0x04 source address
//	+0x08 words per row (the BaseROM writes bytes/4: 240/4 for 160 pixels)
//	+0x0C rows
//	+0x10 byte offset of the first row on the panel
//	+0x18 status (bit 0 done, bit 1 error; writing acknowledges)
//
// When a transfer ends the channel raises interrupt 18 and sets bit 14 of
// the pending register at 0x01800080.
const (
	lcdDMA    = 0x01808800
	lcdIRQ    = 18
	LCDWidth  = 160
	LCDHeight = 160
	// lcdDMACycles is how long a full-screen transfer takes (about 1 ms).
	lcdDMACycles = 96000
)

// Pixels are 4:4:4, two to three bytes: the left one is byte 0 (red in the
// low nibble, green in the high) with blue in the high nibble of byte 1;
// the right one is byte 2 with blue in the low nibble of byte 1.
func (m *Machine) startLCDDMA() {
	src := (*m.reg(lcdDMA + 4)) // already at the first row
	words := (*m.reg(lcdDMA + 8)) & 0xFFFF
	rows := (*m.reg(lcdDMA + 0xC)) & 0xFFFF
	first := int((*m.reg(lcdDMA + 0x10))&0xFFFF) / int(max(words*4, 1))
	m.lcdBusy = true
	m.lcdAt = m.CPU.Cycles + lcdDMACycles
	if m.Frame == nil {
		m.Frame = make([]uint32, LCDWidth*LCDHeight)
	}
	stride := words * 4
	for y := uint32(0); y < rows && int(y)+first < LCDHeight; y++ {
		row := src + y*stride
		out := m.Frame[(int(y)+first)*LCDWidth:]
		for x := 0; x+1 < LCDWidth && uint32(x/2*3+2) < stride; x += 2 {
			a := row + uint32(x/2*3)
			b0, b1, b2 := uint32(m.Read8(a)), uint32(m.Read8(a+1)), uint32(m.Read8(a+2))
			out[x] = rgb12(b0 | b1>>4<<8)
			out[x+1] = rgb12(b2 | (b1&0xF)<<8)
		}
	}
	m.FrameCount++
}

// rgb12 turns a 4:4:4 pixel (red in the low nibble) into 0xRRGGBB.
func rgb12(p uint32) uint32 {
	r, g, b := p&0xF, p>>4&0xF, p>>8&0xF
	return r*0x11<<16 | g*0x11<<8 | b*0x11
}

func (m *Machine) updateLCD() {
	if m.lcdBusy && m.CPU.Cycles >= m.lcdAt {
		m.lcdBusy = false
		(*m.reg(lcdDMA + 0x18)) = 1
		(*m.reg(blk80)) |= 1 << 14
		m.CPU.Raise(lcdIRQ, true)
	}
}
