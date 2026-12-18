package lf2000

import (
	"fmt"
	"os"

	"leapemu/core/arm"
	"leapemu/core/gles"
)

// The stock firmware draws 3D through a Nexell VR5 accelerator. Instead of
// emulating that chip, the guest's libEGL/libGLESv1_CM are replaced by stubs
// whose entry points are "UDF #0x4000+n"; the trap lands here and the call is
// carried out by the software renderer in core/gles.

type cpuMem struct{ c *arm.CPU }

func (m cpuMem) R8(a uint32) (uint32, bool)  { return m.c.Read8(a) }
func (m cpuMem) R16(a uint32) (uint32, bool) { return m.c.Read16(a) }
func (m cpuMem) R32(a uint32) (uint32, bool) { return m.c.Read32(a) }
func (m cpuMem) W32(a, v uint32) bool        { return m.c.Write32(a, v) }
func (m cpuMem) W8(a, v uint32) bool         { return m.c.Write8(a, v) }

func (m *Machine) initGL() {
	m.GL = gles.New(480, 272)
	m.GL.SetAsync(GLThread)
	m.GL.Log = func(s string) {
		if m.Console != nil {
			fmt.Fprintf(m.Console, "[emu] %s\n", s)
		}
	}
	var args [4]uint32 // one for all calls: the processor makes them one at a time
	m.CPU.OnUndef = func(c *arm.CPU, pc, insn uint32) bool {
		if c.T || insn&0xfff000f0 != 0xe7f000f0 {
			return false
		}
		imm := (insn>>8&0xfff)<<4 | insn&15
		if imm < 0x4000 || int(imm-0x4000) >= len(gles.Names) || c.CPSR()&0x1f != 0x10 {
			return false
		}
		args = [4]uint32{c.R[0], c.R[1], c.R[2], c.R[3]}
		if m.GLTrace != nil {
			fmt.Fprintf(m.GLTrace, "%s(%#x, %#x, %#x, %#x)\n", gles.Names[imm-0x4000], args[0], args[1], args[2], args[3])
		}
		if gles.Names[imm-0x4000] == "eglCreateWindowSurface" {
			// The real driver sizes the surface from the display layer.
			if w, h := m.glWindow(); w > 0 {
				m.GL.SetSize(w, h)
			}
		}
		ret, ok := m.GL.Call(int(imm-0x4000), &args, c.R[13], cpuMem{c})
		if ok {
			c.R[0] = ret
			if m.GL.Frames != m.glShown {
				m.glShown = m.GL.Frames
				m.presentGL()
			}
		}
		// On a guest page fault the abort exception is already pending and
		// the trapping instruction runs again once the page is present.
		return true
	}
}

// glWindow is the size of RGB layer 1, the window OpenGL draws into.
// Leapster Explorer games use a 320 x 240 window in the middle of the screen.
func (m *Machine) glWindow() (int, int) {
	base := uint32(0x8000 + 0x34)
	lr, tb := m.regs[base+0x0c], m.regs[base+0x10]
	left, right := int(int16(lr>>16<<4)>>4), int(int16(lr<<4)>>4)
	top, bottom := int(int16(tb>>16<<4)>>4), int(int16(tb<<4)>>4)
	if m.regs[base+0x28] != 4 || right <= left || bottom <= top {
		return 0, 0
	}
	return right - left + 1, bottom - top + 1
}

// presentGL copies a finished 3D frame into the frame buffer that RGB layer 1
// shows, which is the layer the firmware's display module hands to OpenGL.
// The real driver renders straight into that memory.
func (m *Machine) presentGL() {
	base := uint32(0x8000 + 0x34)
	if m.regs[base+0x28] != 4 {
		return // not a 32-bit layer
	}
	stride := int(int32(m.regs[base+0x2c]))
	w, h := m.GL.LW, m.GL.LH
	if stride < w*4 {
		return
	}
	dst := m.ramAt(m.regs[base+0x38], (h-1)*stride+w*4)
	if dst == nil {
		return
	}
	src, n, sw := m.GL.Front, m.GL.Scale, m.GL.W
	m.glAddr = m.regs[base+0x38]
	// The picture keeps its alpha when the video layer is on behind it:
	// Frozen's sled ride clears the 3D layer to transparent and shows its
	// scrolling scenery on the video layer underneath. Otherwise it is
	// made opaque, as before.
	keepAlpha := m.videoBehindGL()
	if n <= 1 {
		for y := 0; y < h; y++ {
			d := dst[y*stride : y*stride+w*4]
			s := src[y*w*4 : (y+1)*w*4]
			for x := 0; x < w*4; x += 4 {
				a := byte(0xff)
				if keepAlpha {
					a = s[x+3]
				}
				d[x], d[x+1], d[x+2], d[x+3] = s[x+2], s[x+1], s[x], a
			}
		}
		return
	}
	// HD: the guest's own frame buffer gets the picture averaged down to its
	// real size; the full-size frame goes to the screen directly.
	nn := n * n
	for y := 0; y < h; y++ {
		d := dst[y*stride : y*stride+w*4]
		for x := 0; x < w; x++ {
			var r, g, b int
			for j := 0; j < n; j++ {
				p := src[((y*n+j)*sw+x*n)*4:]
				for i := 0; i < n; i++ {
					r += int(p[i*4])
					g += int(p[i*4+1])
					b += int(p[i*4+2])
				}
			}
			a := byte(0xff)
			if keepAlpha {
				var al int
				for j := 0; j < n; j++ {
					p := src[((y*n+j)*sw+x*n)*4:]
					for i := 0; i < n; i++ {
						al += int(p[i*4+3])
					}
				}
				a = byte(al / nn)
			}
			d[x*4], d[x*4+1], d[x*4+2], d[x*4+3] = byte(b/nn), byte(g/nn), byte(r/nn), a
		}
	}
}

// videoBehindGL reports whether the video layer is on and stacked behind
// RGB layer 1, the 3D layer (MLC priority 2 or 3).
func (m *Machine) videoBehindGL() bool {
	return m.regs[0x807c]&0x20 != 0 && m.regs[0x8000]>>8&3 >= 2
}

// GLThread, when set before a machine is made, fills its 3D graphics on a
// second core (gles.SetAsync; emu.SetGLThread sets it).
var GLThread = os.Getenv("HOPPER_GLTHREAD") == "1"
