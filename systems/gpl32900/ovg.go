package gpl32900

import (
	"fmt"
	"math"
)

// The OpenVG engine (0x9300E000): GeneralPlus's hardware behind VTech's
// libOpenVG, which Flash Lite (the cartridge games, some apps) draws with.
// Register names are from the library's own table (OVG_REG); what each
// does is worked out from how the library drives it.
//
// Starting work: P_OVG_Con (0x004) = 1 runs a drawing command set up in
// the other registers; the status (0x140) bit 0 says it is finished, bit 4
// answers a flush (0x144 = 0x100). The DMA engine (0x340-0x37C) fills or
// copies rectangles: 0x37C = 1 starts it, bit 1 there says it is done
// (cleared by writing 2).

const (
	ovgBase = 0x9300E000
	ovgSize = 0x1000
)

// OVG register offsets (P_OVG_*).
const (
	ovgCon        = 0x000
	ovgGo         = 0x004
	ovgXMin       = 0x00c
	ovgXMax       = 0x010
	ovgYMin       = 0x014
	ovgYMax       = 0x018
	ovgScissorEn  = 0x028
	ovgSciEdgeNum = 0x02c
	ovgScissorPtr = 0x030
	ovgFillRule   = 0x034
	ovgMaskPtr    = 0x04c
	ovgSurfacePtr = 0x050
	ovgImagePtr   = 0x054
	ovgDestPtr    = 0x058
	ovgPatternAdr = 0x05c
	ovgPaintCon   = 0x080
	ovgPaintColor = 0x084
	ovgClearColor = 0x0f4
	ovgTileColor  = 0x0f8
	ovgPaintMode  = 0x100
	ovgStroke     = 0x104
	ovgStrokeW    = 0x108
	ovgMiter      = 0x10c
	ovgStatus     = 0x140
	ovgFlush      = 0x144
	ovgPathCount  = 0x180
	ovgPathSegs   = 0x184
	ovgPathCoords = 0x188
	ovgMtxOp      = 0x280 // operand matrix, row-major, 9 floats
	ovgMtxCtl     = 0x2a4 // bits 8-10 pick the matrix, bit 0 multiplies
	ovgDMASrc     = 0x340
	ovgDMADst     = 0x344
	ovgDMAX       = 0x350
	ovgDMAY       = 0x354
	ovgDMAW       = 0x358
	ovgDMAH       = 0x35c
	ovgDMACmd     = 0x364
	ovgDMAFormat  = 0x36c
	ovgDMAColor   = 0x370
	ovgDMAPitch   = 0x374
	ovgDMAGo      = 0x37c
)

type ovg struct {
	r     [ovgSize / 4]uint32
	Draws uint64 // drawing commands run
	DMAs  uint64
	// Log, if set, is told about each command (for working out the engine).
	Log func(what string, r *[ovgSize / 4]uint32)
}

func (m *Machine) ovgRead(off uint32) uint32 {
	o := &m.ovg
	switch off {
	case ovgStatus:
		return o.r[off/4] | 1 // finished
	}
	return o.r[off/4]
}

func (m *Machine) ovgWrite(off, v uint32) {
	o := &m.ovg
	switch off {
	case ovgGo:
		o.r[off/4] = v
		if v&1 != 0 {
			o.Draws++
			if o.Log != nil {
				o.Log("draw", &o.r)
			}
			m.ovgDraw()
			o.r[ovgStatus/4] |= 1
		}
		return
	case ovgFlush:
		o.r[off/4] = v
		if v&0x100 != 0 {
			o.r[ovgStatus/4] |= 0x10
		}
		return
	case ovgMtxCtl:
		o.r[off/4] = v &^ 1
		if v&1 != 0 {
			m.ovgMultMatrix(v >> 8 & 7)
		}
		return
	case ovgStatus: // write 1 to clear
		o.r[off/4] &^= v
		return
	case ovgDMAGo:
		if v&2 != 0 {
			o.r[off/4] &^= 2
		}
		if v&1 != 0 {
			o.DMAs++
			if o.Log != nil {
				o.Log("dma", &o.r)
			}
			m.ovgDMA()
			o.r[off/4] |= 2
		}
		return
	}
	o.r[off/4] = v
}

// ovgDMA runs a DMA command: 14 fills a rectangle with the clear colour.
func (m *Machine) ovgDMA() {
	r := &m.ovg.r
	if r[ovgDMAW/4] > 4096 || r[ovgDMAH/4] > 4096 {
		return // not a picture: a program's mistake, which the chip would ignore or garble
	}
	switch r[ovgDMACmd/4] {
	case 0: // copy a rectangle (same format: byte for byte)
		src, dst := r[ovgDMASrc/4], r[ovgDMADst/4]
		sp, dp := r[ovgDMAColor/4], r[ovgDMAPitch/4] // 0x370 is the source's pitch here
		x, y, w, h := r[ovgDMAX/4], r[ovgDMAY/4], r[ovgDMAW/4], r[ovgDMAH/4]
		sf, df := r[ovgDMAFormat/4]&0x3f, r[ovgDMAFormat/4]>>8&0x3f
		sb, db := ovgBytesPer(sf), ovgBytesPer(df)
		if sp == 0 {
			sp = w * sb
		}
		for j := uint32(0); j < h; j++ {
			s := m.dmaSpan(src+(y+j)*sp+x*sb, w*sb)
			d := m.dmaSpan(dst+(y+j)*dp+x*db, w*db)
			if uint32(len(s)) < w*sb || uint32(len(d)) < w*db {
				continue
			}
			if sb == db {
				copy(d, s)
				continue
			}
			for i := uint32(0); i < w; i++ {
				var c uint32
				if sb == 2 {
					c = rgb565(uint32(s[i*2]) | uint32(s[i*2+1])<<8)
				} else {
					c = uint32(s[i*4]) | uint32(s[i*4+1])<<8 | uint32(s[i*4+2])<<16
				}
				px := ovgPack(c<<8|0xff, df)
				for k := uint32(0); k < db; k++ {
					d[i*db+k] = byte(px >> (8 * k))
				}
			}
		}
	case 8: // clear a mask (A8) to the fill value
		dst, pitch := r[ovgDMADst/4], r[ovgDMAPitch/4]
		w, h := min(r[ovgXMax/4], 4096), min(r[ovgYMax/4], 4096)
		if pitch == 0 {
			pitch = w
		}
		v := byte(r[0x360/4])
		for j := uint32(0); j < h; j++ {
			buf := m.dmaSpan(dst+j*pitch, w)
			for i := range buf {
				buf[i] = v
			}
		}
	case 14:
		dst, pitch := r[ovgDMADst/4], r[ovgDMAPitch/4]
		x, y, w, h := r[ovgDMAX/4], r[ovgDMAY/4], r[ovgDMAW/4], r[ovgDMAH/4]
		fmt := r[ovgDMAFormat/4] >> 8 & 0x3f
		c := r[ovgClearColor/4]
		bpp := ovgBytesPer(fmt)
		px := ovgPack(c, fmt)
		for j := y; j < y+h; j++ {
			row := dst + j*pitch + x*bpp
			buf := m.dmaSpan(row, w*bpp)
			for i := uint32(0); i+bpp <= uint32(len(buf)); i += bpp {
				for k := uint32(0); k < bpp; k++ {
					buf[i+k] = byte(px >> (8 * k))
				}
			}
		}
	}
}

// ovgBytesPer is the size of a pixel of surface format f.
func ovgBytesPer(f uint32) uint32 {
	switch f {
	case 3, 4, 5: // 16-bit formats
		return 2
	case 11: // A8 (masks)
		return 1
	}
	return 4
}

// ovgPack turns a colour (0xRRGGBBAA, as the engine's registers hold
// them) into a pixel of format f.
func ovgPack(c, f uint32) uint32 {
	switch f {
	case 3: // RGB565
		return to565(c >> 8)
	}
	return c
}

// The matrices, each a register bank row by row (sx shx tx, shy sy ty, and
// for the image matrix w0 w1 w2): 0 path to surface, 1 image to surface,
// 2 fill paint, 3 stroke paint.
var ovgMtxBank = [4]uint32{0x110, 0xd0, 0x88, 0xac}

// ovgMatrix reads matrix k (affine ones get the row 0 0 1).
func (m *Machine) ovgMatrix(k uint32) (t [9]float32) {
	b := ovgMtxBank[k&3] / 4
	n := 6
	if k&3 == 1 {
		n = 9
	}
	for i := 0; i < n; i++ {
		t[i] = math.Float32frombits(m.ovg.r[b+uint32(i)])
	}
	if n == 6 {
		t[6], t[7], t[8] = 0, 0, 1
	}
	return
}

// ovgMultMatrix sets matrix k to itself times the operand (0x280).
func (m *Machine) ovgMultMatrix(k uint32) {
	if k > 3 {
		return
	}
	a := m.ovgMatrix(k)
	var b, c [9]float32
	for i := range b {
		b[i] = math.Float32frombits(m.ovg.r[ovgMtxOp/4+uint32(i)])
	}
	for r := 0; r < 3; r++ {
		for col := 0; col < 3; col++ {
			c[r*3+col] = a[r*3]*b[col] + a[r*3+1]*b[3+col] + a[r*3+2]*b[6+col]
		}
	}
	base := ovgMtxBank[k] / 4
	n := 6
	if k == 1 {
		n = 9
	}
	for i := 0; i < n; i++ {
		m.ovg.r[base+uint32(i)] = math.Float32bits(c[i])
	}
}

// OVGLog has each OpenVG command and the registers set for it told to f.
func (m *Machine) OVGLog(f func(string)) {
	m.ovg.Log = func(what string, r *[ovgSize / 4]uint32) {
		s := fmt.Sprintf("[ovg] t=%.4f %s:", float64(m.NowNS)/1e9, what)
		for i, v := range r {
			if v != 0 {
				s += fmt.Sprintf(" %03x=%x", i*4, v)
			}
		}
		if what == "draw" {
			s += fmt.Sprintf("\n   segs % x\n   coords % x", m.dmaSpan(r[ovgPathSegs/4], 24), m.dmaSpan(r[ovgPathCoords/4], 64))
		}
		f(s + "\n")
	}
}
