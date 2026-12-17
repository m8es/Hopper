package lf2000

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// Display composition: the MLC (multi-layer controller) blends two RGB layers
// and one video layer over a background colour; the DPC drives the panel.

// ScreenSize returns the active panel resolution as programmed by the guest.
func (m *Machine) ScreenSize() (w, h int) {
	v := m.regs[0x8004]
	w, h = int(v&0xfff)+1, int((v>>16)&0xfff)+1
	if v == 0 || w < 16 || h < 16 {
		return 480, 272
	}
	return
}

// ramWritten tells the CPU that a device wrote n bytes of RAM at phys (its
// translated code from there, if any, is stale).
func (m *Machine) ramWritten(phys uint32, n int) {
	if n > 0 {
		m.CPU.RAMWritten(phys-RAMBase, uint32(n))
	}
}

func (m *Machine) ramAt(phys uint32, n int) []byte {
	o := phys - RAMBase
	if o >= uint32(len(m.RAM)) || int(o)+n > len(m.RAM) {
		return nil
	}
	return m.RAM[o : int(o)+n]
}

// DisplayState is a snapshot of the display controller's registers. Taking it
// needs the machine to be quiet for an instant; drawing from it does not, so
// the picture can be composed on another thread while emulation carries on.
// (Pixel memory is read live; at worst a frame is caught half-updated, as on
// a real panel.)
type DisplayState struct {
	r    [0x100 / 4]uint32 // MLC registers 0x8000-0x80FF
	ram  []byte
	base uint32 // physical address of ram[0]
	hide int
	hd   []byte // full-resolution 3D frame, when it is what the screen shows
	hdW  int
	hdH  int
	hdN  uint64
}

// DisplayState captures the registers that describe the current picture.
func (m *Machine) DisplayState() DisplayState {
	d := DisplayState{ram: m.RAM, base: RAMBase, hide: m.HideLayer}
	for i := range d.r {
		d.r[i] = m.regs[0x8000+uint32(i)*4]
	}
	// With HD rendering on, and the 3D layer the only thing on screen, the
	// renderer's own full-size frame is shown instead of the reduced copy
	// in the guest's frame buffer.
	if g := m.GL; g.Scale > 1 && g.Active && g.Frames > 0 && m.glShown == g.Frames {
		l0on := d.reg(0x8024)&0x20 != 0
		l1on := d.reg(0x8058)&0x20 != 0
		vidFront := d.reg(0x807c)&0x20 != 0 && d.reg(0x8000)>>8&3 < 2
		gw, gh := m.glWindow()
		sw, sh := d.Size()
		full := gw == sw && gh == sh && d.reg(0x8034)>>16 == 0 && d.reg(0x8038)>>16 == 0
		// (a video layer behind shows through the 3D layer's clear parts,
		// which only the composed picture has)
		vidBehind := m.videoBehindGL()
		if d.reg(0x8000)&2 != 0 && l1on && !l0on && !vidFront && !vidBehind && full && d.reg(0x806c) == m.glAddr {
			d.hd, d.hdW, d.hdH, d.hdN = g.Front, g.W, g.H, g.Frames
		}
	}
	return d
}

// NewDisplayState describes the picture of another chip with the same
// display controller (the LF1000): mlc holds its registers from offset 0
// (64 words), ram is its memory, at physical address base.
func NewDisplayState(mlc []uint32, ram []byte, base uint32) DisplayState {
	d := DisplayState{ram: ram, base: base}
	copy(d.r[:], mlc)
	return d
}

func (d *DisplayState) reg(off uint32) uint32 {
	if i := (off - 0x8000) / 4; i < uint32(len(d.r)) {
		return d.r[i]
	}
	return 0
}

func (d *DisplayState) ramAt(phys uint32, n int) []byte {
	o := phys - d.base
	if o >= uint32(len(d.ram)) || int(o)+n > len(d.ram) {
		return nil
	}
	return d.ram[o : int(o)+n]
}

// Size returns the panel resolution the guest programmed.
func (d *DisplayState) Size() (w, h int) {
	v := d.reg(0x8004)
	w, h = int(v&0xfff)+1, int((v>>16)&0xfff)+1
	if v == 0 || w < 16 || h < 16 {
		return 480, 272
	}
	return
}

// Render composes the current frame into dst (RGBA, w*h*4 bytes, stride w*4).
func (m *Machine) Render(dst []byte, w, h int) bool {
	d := m.DisplayState()
	return d.Render(dst, w, h)
}

// Render composes the current frame into dst (RGBA, w*h*4 bytes, stride w*4).
// Returns false if the display is off.
func (d *DisplayState) Render(dst []byte, w, h int) bool {
	bg := d.reg(0x8008)
	if n := w * h * 4; n > 0 {
		dst[0], dst[1], dst[2], dst[3] = byte(bg>>16), byte(bg>>8), byte(bg), 0xff
		for done := 4; done < n; done *= 2 {
			copy(dst[done:n], dst[:done])
		}
	}
	if d.reg(0x8000)&2 == 0 {
		return false
	}
	any := false
	// Stacking: RGB layer 0 is in front of RGB layer 1; the MLC priority
	// field says where the video layer goes (0 = in front of both,
	// 1 = between them, 2 and 3 = behind both). Draw back to front.
	order := []int{2, 1, 0}
	switch d.reg(0x8000) >> 8 & 3 {
	case 0:
		order = []int{1, 0, 2}
	case 1:
		order = []int{1, 2, 0}
	}
	for _, which := range order {
		if which == 2 {
			if d.renderVideo(dst, w, h) {
				any = true
			}
			continue
		}
		layer := uint32(which)
		if d.hide == which+1 {
			continue
		}
		base := 0x8000 + layer*0x34
		ctl := d.reg(base + 0x24)
		if ctl&0x20 == 0 {
			continue
		}
		lr, tb := d.reg(base+0x0c), d.reg(base+0x10)
		left, right := int(int16(lr>>16<<4)>>4), int(int16(lr<<4)>>4)
		top, bottom := int(int16(tb>>16<<4)>>4), int(int16(tb<<4)>>4)
		hs, vs := int(int32(d.reg(base+0x28))), int(int32(d.reg(base+0x2c)))
		addr := d.reg(base + 0x38)
		format := ctl >> 16
		if hs <= 0 || hs > 4 || vs == 0 {
			continue
		}
		blend := ctl&4 != 0
		alpha := int(d.reg(base+0x30)>>28) * 17
		tpen := ctl&1 != 0
		tp := d.reg(base+0x30) & 0xffffff
		for y := top; y <= bottom && y < h; y++ {
			if y < 0 {
				continue
			}
			row := d.ramAt(addr+uint32((y-top)*vs), (right-left+1)*hs)
			if row == nil {
				break
			}
			any = true
			if !blend && !tpen && d.opaqueRow(dst[y*w*4:], row, left, right, w, hs, format) {
				continue
			}
			if !tpen && hs == 4 && format&0x4000 == 0 {
				m := 255
				if blend {
					m = alpha
				}
				alphaRow(dst[y*w*4:], row, left, right, w, m, format&0x8000 != 0)
				continue
			}
			for x := left; x <= right && x < w; x++ {
				if x < 0 {
					continue
				}
				p := row[(x-left)*hs:]
				var r, g, b, a int
				a = 255
				switch hs {
				case 4:
					b, g, r = int(p[0]), int(p[1]), int(p[2])
					if format&0x4000 == 0 {
						a = int(p[3])
					}
				case 3:
					b, g, r = int(p[0]), int(p[1]), int(p[2])
				case 2:
					v := int(binary.LittleEndian.Uint16(p))
					r, g, b = (v>>11)<<3|(v>>13), (v>>5&63)<<2|(v>>9&3), (v&31)<<3|(v>>2&7)
				case 1:
					r, g, b = int(p[0]), int(p[0]), int(p[0])
				}
				if format&0x8000 != 0 {
					r, b = b, r
				}
				if tpen && uint32(r<<16|g<<8|b) == tp {
					continue
				}
				d := dst[(y*w+x)*4:]
				if blend {
					a = a * alpha / 255
				}
				if a >= 255 {
					d[0], d[1], d[2] = byte(r), byte(g), byte(b)
				} else if a > 0 {
					d[0] = byte((r*a + int(d[0])*(255-a)) / 255)
					d[1] = byte((g*a + int(d[1])*(255-a)) / 255)
					d[2] = byte((b*a + int(d[2])*(255-a)) / 255)
				}
			}
		}
	}
	return any
}

// alphaRow draws one row of 32-bit pixels that carry their own alpha (BGRA
// in memory, or RGBA when swap is set), scaled by m (255 for none), over
// out. It does what the general loop does for them, with the choices made
// once for the row; wholly clear pixels, common in a 3D layer over video,
// cost only the test.
func alphaRow(out, row []byte, left, right, w, m int, swap bool) {
	x0 := max(left, 0)
	x1 := min(right, w-1)
	for x := x0; x <= x1; x++ {
		p := row[(x-left)*4 : (x-left)*4+4]
		a := int(p[3])
		if a == 0 {
			continue
		}
		if m != 255 {
			a = a * m / 255
			if a == 0 {
				continue
			}
		}
		r, g, b := int(p[2]), int(p[1]), int(p[0])
		if swap {
			r, b = b, r
		}
		d := out[x*4 : x*4+3]
		if a >= 255 {
			d[0], d[1], d[2] = byte(r), byte(g), byte(b)
		} else {
			d[0] = byte((r*a + int(d[0])*(255-a)) / 255)
			d[1] = byte((g*a + int(d[1])*(255-a)) / 255)
			d[2] = byte((b*a + int(d[2])*(255-a)) / 255)
		}
	}
}

// opaqueRow draws one row of a layer that has neither blending nor a
// transparent colour, for the formats whose pixels are always opaque (the
// common case, without the general loop's per-pixel choices). It reports
// whether it handled the row.
func (d *DisplayState) opaqueRow(out, row []byte, left, right, w, hs int, format uint32) bool {
	if hs != 2 && hs != 3 && !(hs == 4 && format&0x4000 != 0) {
		return false
	}
	xs, xe := max(left, 0), min(right, w-1)
	swap := format&0x8000 != 0
	for x := xs; x <= xe; x++ {
		p := row[(x-left)*hs:]
		var r, g, b byte
		if hs == 2 {
			v := uint16(p[0]) | uint16(p[1])<<8
			r, g, b = byte(v>>11<<3|v>>13), byte((v>>5&63)<<2|v>>9&3), byte((v&31)<<3|v>>2&7)
		} else {
			b, g, r = p[0], p[1], p[2]
		}
		if swap {
			r, b = b, r
		}
		o := out[x*4 : x*4+3]
		o[0], o[1], o[2] = r, g, b
	}
	return true
}

// DumpDisplayRegs prints MLC state for debugging.
func (m *Machine) DumpDisplayRegs(w io.Writer) {
	fmt.Fprintf(w, "MLC ctl=%08x size=%08x bg=%08x\n", m.regs[0x8000], m.regs[0x8004], m.regs[0x8008])
	for l := uint32(0); l < 2; l++ {
		b := 0x8000 + l*0x34
		fmt.Fprintf(w, " L%d lr=%08x tb=%08x ctl=%08x hs=%d vs=%d tp=%08x addr=%08x\n", l, m.regs[b+0x0c], m.regs[b+0x10], m.regs[b+0x24], m.regs[b+0x28], m.regs[b+0x2c], m.regs[b+0x30], m.regs[b+0x38])
	}
	fmt.Fprintf(w, " video: %08x %08x ctl=%08x vs=%08x tp=%08x addr=%08x\n", m.regs[0x8074], m.regs[0x8078], m.regs[0x807c], m.regs[0x8080], m.regs[0x8084], m.regs[0x808c])
	for o := uint32(0x8068); o <= 0x80b0; o += 4 {
		fmt.Fprintf(w, " %03x=%08x", o&0xfff, m.regs[o])
	}
	fmt.Fprintln(w)
	if os.Getenv("VIDSCAN") != "" {
		for row := uint32(0); row < 512; row += 34 {
			line := m.ramAt(0x83800000+row*4096, 4096)
			fmt.Fprintf(w, " row %3d:", row)
			for x := 0; x < 4096; x += 256 {
				n := 0
				for _, b := range line[x : x+256] {
					if b != 0 {
						n++
					}
				}
				fmt.Fprintf(w, " %3d", n)
			}
			fmt.Fprintln(w)
		}
	}
}

// renderVideo draws the YUV 4:2:0 video layer. Its planes live in a 4096-byte
// wide block memory; bit 29 of the plane addresses selects that addressing
// mode on the real chip and is not part of the physical address.
func (d *DisplayState) renderVideo(dst []byte, w, h int) bool {
	ctl := d.reg(0x807c)
	if ctl&0x20 == 0 {
		return false
	}
	lr, tb := d.reg(0x8074), d.reg(0x8078)
	left, right := int(int16(lr>>16<<4)>>4), int(int16(lr<<4)>>4)
	top, bottom := int(int16(tb>>16<<4)>>4), int(int16(tb<<4)>>4)
	ya, ua, va := d.reg(0x808c)&^0x20000000, d.reg(0x8090)&^0x20000000, d.reg(0x8094)&^0x20000000
	ys, us, vs := int(d.reg(0x8080)), int(d.reg(0x8098)), int(d.reg(0x809c))
	// Scale factors are in the low bits (source step x 2048); the top bits
	// switch the chip's smoothing filters on and do not change the size.
	hsc, vsc := int(d.reg(0x80a0)&0xffffff), int(d.reg(0x80a4)&0xffffff)
	if hsc <= 0 || hsc > 16*2048 {
		hsc = 2048
	}
	if vsc <= 0 || vsc > 16*2048 {
		vsc = 2048
	}
	if ys <= 0 || us <= 0 || vs <= 0 || right < left || bottom < top {
		return false
	}
	dw, dh := right-left+1, bottom-top+1
	sw, sh := (dw*hsc+2047)/2048, (dh*vsc+2047)/2048
	yp := d.ramAt(ya, (sh-1)*ys+sw)
	up := d.ramAt(ua, ((sh+1)/2-1)*us+(sw+1)/2)
	vp := d.ramAt(va, ((sh+1)/2-1)*vs+(sw+1)/2)
	if yp == nil || up == nil || vp == nil {
		return false
	}
	alpha := 255
	if ctl&4 != 0 {
		alpha = int(d.reg(0x8084)>>28) * 17
	}
	x0, x1 := max(left, 0), min(right, w-1)
	if x1 < x0 {
		return true
	}
	// where each screen column reads from, worked out once a frame
	sxs := make([]int32, x1-x0+1)
	for i := range sxs {
		sxs[i] = int32((x0 + i - left) * hsc / 2048)
	}
	for y := max(top, 0); y <= bottom && y < h; y++ {
		sy := (y - top) * vsc / 2048
		yr, ur, vr := yp[sy*ys:], up[sy/2*us:], vp[sy/2*vs:]
		out := dst[(y*w+x0)*4 : (y*w+x1+1)*4]
		for i, sx32 := range sxs {
			sx := int(sx32)
			c := (int(yr[sx]) - 16) * 298
			u, v := int(ur[sx>>1])-128, int(vr[sx>>1])-128
			r, g, b := clamp8((c+409*v+128)>>8), clamp8((c-100*u-208*v+128)>>8), clamp8((c+516*u+128)>>8)
			d := out[i*4 : i*4+3]
			if alpha >= 255 {
				d[0], d[1], d[2] = r, g, b
			} else {
				d[0] = byte((int(r)*alpha + int(d[0])*(255-alpha)) / 255)
				d[1] = byte((int(g)*alpha + int(d[1])*(255-alpha)) / 255)
				d[2] = byte((int(b)*alpha + int(d[2])*(255-alpha)) / 255)
			}
		}
	}
	return true
}

// clamp8 limits v to a byte.
func clamp8(v int) byte {
	if uint(v) <= 255 {
		return byte(v)
	}
	if v < 0 {
		return 0
	}
	return 255
}

// HD returns the full-resolution 3D frame (RGBA) if that is what the screen
// is showing, with a number that changes whenever the frame does.
func (d *DisplayState) HD() (pix []byte, w, h int, frame uint64, ok bool) {
	return d.hd, d.hdW, d.hdH, d.hdN, d.hd != nil
}

// ExplorerWindow is where a Leapster Explorer game shows on the LeapPad2:
// the firmware gives it RGB layer 1 as a 320 x 240 window and draws the
// Explorer's buttons (A, B, L, R, pause, hint) around it on layer 0, to be
// touched. ok is false when no such window is on screen.
func (d *DisplayState) ExplorerWindow() (x, y, w, h int, ok bool) {
	if d.reg(0x8058)&0x20 == 0 || d.reg(0x805c) != 4 {
		return 0, 0, 0, 0, false
	}
	lr, tb := d.reg(0x8040), d.reg(0x8044)
	left, right := int(int16(lr>>16<<4)>>4), int(int16(lr<<4)>>4)
	top, bottom := int(int16(tb>>16<<4)>>4), int(int16(tb<<4)>>4)
	w, h = right-left+1, bottom-top+1
	sw, sh := d.Size()
	if w != 320 || h != 240 || sw != 480 || sh != 272 || left < 0 || top < 0 || left+w > sw || top+h > sh {
		return 0, 0, 0, 0, false
	}
	return left, top, w, h, true
}
