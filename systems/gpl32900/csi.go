package gpl32900

// The camera port (CSI1), whose registers sit in the PPU's block at
// 0x93020240. VTech's driver (gp_csi1_module.ko) sets the picture size, the
// buffer to fill and the formats, turns the port on, and waits for the PPU
// interrupt with status bit 6 (frame end); on each it hands the buffer on
// and writes the next one's address. The sensor itself (a Samsung S5K6AA
// on MIPI, set up over I2C) needs nothing back from its writes.
//
// Hopper fills the buffer at 30 frames a second from Machine.Camera, or with
// a test picture when nothing is connected.

const (
	csiBase    = 0x240 / 4 // register 0 (CSI_CR0) in the PPU block
	csiCR0     = csiBase + 0x00/4
	csiCR1     = csiBase + 0x04/4
	csiBuf     = csiBase + 0x38/4
	csiWidth   = csiBase + 0x44/4
	csiHeight  = csiBase + 0x48/4
	csiFrameIR = 1 << 6 // PPU interrupt status: a camera frame is in

	csiEnable = 1 << 0
	csiYUVOut = 1 << 6 // CR0: YUV output (else RGB)
	csi1555   = 1 << 4 // CR1: YUYV order (YUV) or RGB1555 (RGB)
	csiYOnly  = 1 << 10
	csiCell   = 1 << 12 // CR1: write the picture in cells (blocks), each cell's rows together
	csiCell32 = 1 << 13 // 32 x 32 cells, else 16 x 16
)

// csiFrame captures one picture into the buffer the driver gave, if the
// port is on, and raises the frame-end interrupt.
func (m *Machine) csiFrame() {
	p := &m.ppu
	r := &p.r
	if r[csiCR0]&csiEnable == 0 {
		return
	}
	w, h := int(r[csiWidth]&0xfff), int(r[csiHeight]&0xfff)
	if w == 0 || h == 0 || w > 2048 || h > 2048 {
		return
	}
	if len(m.camPix) != w*h {
		m.camPix = make([]uint32, w*h)
	}
	if m.Camera == nil || !m.Camera(w, h, m.camPix) {
		testCard(w, h, m.camPix, m.Vsyncs)
	}
	m.csiWrite(r[csiBuf], w, h, r[csiCR0], r[csiCR1])
	r[ppuIrqState] |= csiFrameIR
	m.ppuIRQ()
}

// csiWrite stores the picture in the format asked for.
func (m *Machine) csiWrite(addr uint32, w, h int, cr0, cr1 uint32) {
	pix := m.camPix
	n := w * h
	if cr1&csiCell != 0 {
		// reorder into cells: each cell's pixels together, cells along
		// each band of rows
		c := 16
		if cr1&csiCell32 != 0 {
			c = 32
		}
		if len(m.camCell) != n {
			m.camCell = make([]uint32, n)
		}
		o := 0
		for cy := 0; cy < h; cy += c {
			for cx := 0; cx < w; cx += c {
				for y := cy; y < min(cy+c, h); y++ {
					for x := cx; x < min(cx+c, w); x++ {
						m.camCell[o] = pix[y*w+x]
						o++
					}
				}
			}
		}
		pix = m.camCell
	}
	switch {
	case cr1&csiYOnly != 0:
		if uint64(addr)+uint64(n) > uint64(len(m.RAM)) {
			return
		}
		for i, c := range pix {
			y, _, _ := toYUV(c)
			m.RAM[addr+uint32(i)] = y
		}
	case cr0&csiYUVOut != 0:
		if uint64(addr)+uint64(n)*2 > uint64(len(m.RAM)) {
			return
		}
		yuyv := cr1&csi1555 != 0
		for i := 0; i+1 < n; i += 2 {
			y0, u0, v0 := toYUV(pix[i])
			y1, u1, v1 := toYUV(pix[i+1])
			u, v := byte((int(u0)+int(u1))/2), byte((int(v0)+int(v1))/2)
			a := addr + uint32(i)*2
			if yuyv {
				m.RAM[a], m.RAM[a+1], m.RAM[a+2], m.RAM[a+3] = u, y0, v, y1
			} else {
				m.RAM[a], m.RAM[a+1], m.RAM[a+2], m.RAM[a+3] = y0, u, y1, v
			}
		}
	default:
		if uint64(addr)+uint64(n)*2 > uint64(len(m.RAM)) {
			return
		}
		for i, c := range pix {
			var v uint32
			if cr1&csi1555 != 0 {
				v = (c>>19&31)<<10 | (c>>11&31)<<5 | c>>3&31
			} else {
				v = to565(c)
			}
			a := addr + uint32(i)*2
			m.RAM[a], m.RAM[a+1] = byte(v), byte(v>>8)
		}
	}
}

// testCard draws colour bars with a band that moves, so a viewfinder shows
// that pictures arrive.
func testCard(w, h int, pix []uint32, t uint64) {
	bars := [8]uint32{0xffffff, 0xffff00, 0x00ffff, 0x00ff00, 0xff00ff, 0xff0000, 0x0000ff, 0x000000}
	band := int(t/2) % h
	for y := 0; y < h; y++ {
		row := pix[y*w : (y+1)*w]
		for x := range row {
			c := bars[x*8/w]
			if y*4 >= h*3 { // a grey ramp along the bottom
				g := uint32(x * 255 / max(1, w-1))
				c = g<<16 | g<<8 | g
			}
			if d := y - band; d >= 0 && d < 6 {
				c = 0x808080
			}
			row[x] = c
		}
	}
}
