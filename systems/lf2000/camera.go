package lf2000

import "fmt"

// The camera sensor: a Hynix HI-253 on I2C bus 1 at 0x20. Register 0x03
// picks a page of 256 registers; page 0 register 0x04 is the chip's ID
// (0x92), which the driver (hynix_yac.ko) checks. Everything else it
// writes is kept and read back as written.

const hi253ID = 0x92

// Sensor 0 is the rear camera (bus 1), sensor 1 the front one (bus 0).
func (m *Machine) camSensorWrite(n int, reg, val byte) {
	if reg == 0x03 {
		return // the page: kept in Regs[3]
	}
	m.camPages[n][m.CamSensor[n].Regs[3]&31][reg] = val
}

func (m *Machine) camSensorRead(n int, reg byte) (byte, bool) {
	page := m.CamSensor[n].Regs[3] & 31
	switch {
	case reg == 0x03:
		return m.CamSensor[n].Regs[3], true
	case page == 0 && reg == 0x04:
		return hi253ID, true
	}
	return m.camPages[n][page][reg], true
}

// The video input port (VIP) at 0xC0005000, 16-bit registers, interrupt 2.
// lf2000_vip.ko sets the sensor's picture size, a clip rectangle, and two
// outputs: the clipper (the picture as cut out, for photos) and the
// decimator (the picture scaled down, for the viewfinder). Each writes YCbCr
// planes into the 2D block memory: an address is segment<<24 | row<<12 |
// byte. Hopper delivers 30 frames a second from Machine.Camera.
const (
	vipBase     = 0x5000
	vipConfig   = 0x000 // bit 0: on
	vipIntCtrl  = 0x002 // bit 8: frame start interrupt on; bit 0: pending (write 1 to clear)
	vipCDEnb    = 0x200 // bit 0: decimator, bit 1: clipper
	vipODInt    = 0x202 // bit 8: output done interrupt on; bit 0: pending
	vipImgW     = 0x204
	vipImgH     = 0x206
	vipClipL    = 0x208
	vipClipR    = 0x20a
	vipClipT    = 0x20c
	vipClipB    = 0x20e
	vipDeciW    = 0x210
	vipDeciH    = 0x212
	vipDeciSeg  = 0x21c // Y, Cr, Cb segments; format 0x222; rot/flip 0x224
	vipDeciPos  = 0x226 // left Y Cr Cb, right Y Cr Cb, top Y Cr Cb, bottom Y Cr Cb
	vipClipSeg  = 0x23e
	vipClipPos  = 0x248
	vipYUYVEnb  = 0x262
	vipBaseH    = 0x264
	vipBaseL    = 0x266
	vipStrideH  = 0x268
	vipStrideL  = 0x26a
	vipIRQ      = 2
	vipFrameIRQ = 1
)

func (m *Machine) vip16(o uint32) uint32 {
	a := vipBase + o
	return m.regs[a&^3] >> ((a & 2) * 8) & 0xffff
}

func (m *Machine) setVip16(o, v uint32) {
	a := vipBase + o
	sh := (a & 2) * 8
	m.regs[a&^3] = m.regs[a&^3]&^(0xffff<<sh) | (v&0xffff)<<sh
}

// vipWrite stores a VIP register; the two interrupt registers' pending bits
// clear when written with 1.
func (m *Machine) vipWrite(off uint32, size int, v uint32) {
	o := off - vipBase
	if m.Debug != nil {
		fmt.Fprintf(m.Debug, "[vip] W%d %03x <= %x\n", size, o, v)
	}
	if size == 4 && o&3 == 0 {
		m.vipWrite(off, 2, v&0xffff)
		m.vipWrite(off+2, 2, v>>16)
		return
	}
	switch o &^ 1 {
	case vipIntCtrl, vipODInt:
		pend := m.vip16(o&^1) & 1
		if v&1 != 0 {
			pend = 0
		}
		m.setVip16(o&^1, v&^1|pend)
	default:
		if size == 1 {
			sh := (o & 1) * 8
			m.setVip16(o&^1, m.vip16(o&^1)&^(0xff<<sh)|(v&0xff)<<sh)
		} else {
			m.setVip16(o, v)
		}
	}
	m.vipIRQ()
}

func (m *Machine) vipIRQ() {
	ic, od := m.vip16(vipIntCtrl), m.vip16(vipODInt)
	m.SetIRQ(vipIRQ, ic&0x101 == 0x101 || od&0x101 == 0x101)
}

// vipFrame is one frame from the sensor.
func (m *Machine) vipFrame() {
	if m.vip16(vipConfig)&1 == 0 {
		return
	}
	m.setVip16(vipIntCtrl, m.vip16(vipIntCtrl)|1)
	if cd := m.vip16(vipCDEnb); cd&3 != 0 {
		l, r, t, b := m.vip16(vipClipL), m.vip16(vipClipR), m.vip16(vipClipT), m.vip16(vipClipB)
		w, h := int(r)-int(l), int(b)-int(t)
		if w > 0 && h > 0 && w <= 2048 && h <= 2048 {
			if len(m.camPix) != w*h {
				m.camPix = make([]uint32, w*h)
			}
			if m.Camera == nil || !m.Camera(w, h, m.camPix) {
				camTestCard(w, h, m.camPix, m.Vsyncs)
			}
			if cd&2 != 0 {
				m.vipStore(m.camPix, w, h, w, h, vipClipSeg, vipClipPos, 0x244, true)
			}
			if cd&1 != 0 {
				m.vipStore(m.camPix, w, h, int(m.vip16(vipDeciW)), int(m.vip16(vipDeciH)), vipDeciSeg, vipDeciPos, 0x222, false)
			}
			m.setVip16(vipODInt, m.vip16(vipODInt)|1)
		}
	}
	m.vipIRQ()
}

// vipStore scales the picture to ow x oh and writes it as YCbCr planes (or
// packed YUYV, for the clipper when asked) where the registers say.
func (m *Machine) vipStore(pix []uint32, w, h, ow, oh int, segReg, posReg, fmtReg uint32, clip bool) {
	if ow <= 0 || oh <= 0 || ow > 2048 || oh > 2048 {
		return
	}
	format := m.vip16(fmtReg)
	flip := m.vip16(fmtReg + 2)
	src := func(x, y int) uint32 {
		if flip&1 != 0 {
			x = ow - 1 - x
		}
		if flip&2 != 0 {
			y = oh - 1 - y
		}
		return pix[(y*h/oh)*w+x*w/ow]
	}
	put := func(phys uint32, b byte) {
		if a := phys & 0x1fffffff; a < uint32(len(m.RAM)) && phys>>29 >= 4 {
			m.RAM[a] = b
		}
	}
	if clip && m.vip16(vipYUYVEnb)&1 != 0 {
		base := m.vip16(vipBaseH)<<16 | m.vip16(vipBaseL)
		stride := m.vip16(vipStrideH)<<16 | m.vip16(vipStrideL)
		for y := 0; y < oh; y++ {
			for x := 0; x+1 < ow; x += 2 {
				y0, u0, v0 := camYUV(src(x, y))
				y1, u1, v1 := camYUV(src(x+1, y))
				a := base + uint32(y)*stride + uint32(x)*2
				put(a, y0)
				put(a+1, byte((int(u0)+int(u1))/2))
				put(a+2, y1)
				put(a+3, byte((int(v0)+int(v1))/2))
			}
		}
		return
	}
	seg := func(i uint32) uint32 { return m.vip16(segReg+2*i) << 24 }
	pos := func(i uint32) (uint32, uint32) { return m.vip16(posReg + 2*i), m.vip16(posReg + 12 + 2*i) } // left, top
	// planes: 0 Y, 1 Cr, 2 Cb; format 0 is 4:2:0, 1 4:2:2, otherwise 4:4:4
	cw, ch := 2, 2
	switch format {
	case 1:
		ch = 1
	case 0:
	default:
		cw, ch = 1, 1
	}
	yl, yt := pos(0)
	for y := 0; y < oh; y++ {
		row := seg(0) + (yt+uint32(y))<<12 + yl
		for x := 0; x < ow; x++ {
			yy, _, _ := camYUV(src(x, y))
			put(row+uint32(x), yy)
		}
	}
	crl, crt := pos(1)
	cbl, cbt := pos(2)
	for y := 0; y < oh/ch; y++ {
		for x := 0; x < ow/cw; x++ {
			_, u, v := camYUV(src(x*cw, y*ch))
			put(seg(1)+(crt+uint32(y))<<12+crl+uint32(x), v)
			put(seg(2)+(cbt+uint32(y))<<12+cbl+uint32(x), u)
		}
	}
}

func camYUV(c uint32) (y, u, v byte) {
	r, g, b := int32(c>>16&0xff), int32(c>>8&0xff), int32(c&0xff)
	yy := (77*r + 150*g + 29*b) >> 8
	uu := ((-43*r - 85*g + 128*b) >> 8) + 128
	vv := ((128*r - 107*g - 21*b) >> 8) + 128
	cl := func(x int32) byte { return byte(min(255, max(0, x))) }
	return cl(yy), cl(uu), cl(vv)
}

// camTestCard draws colour bars with a moving band.
func camTestCard(w, h int, pix []uint32, t uint64) {
	bars := [8]uint32{0xffffff, 0xffff00, 0x00ffff, 0x00ff00, 0xff00ff, 0xff0000, 0x0000ff, 0x000000}
	band := int(t/2) % h
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := bars[x*8/w]
			if d := y - band; d >= 0 && d < 8 {
				c = 0x808080
			}
			pix[y*w+x] = c
		}
	}
}
