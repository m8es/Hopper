package lf1000

import (
	"fmt"
	"math"

	"leapemu/core/arm"
	"leapemu/core/gles"
	"leapemu/fatfs"
	"leapemu/guest"
	"leapemu/systems/lf2000"
)

// 3D: the Didj's games draw through LeapFrog's libopengles_lite.so, which
// drives the LF1000's 3D engine (GA3D). Instead of emulating that engine,
// the library is replaced by a stand-in whose entry points trap to the
// emulator ("UDF #0x4000+n" for the calls the shared renderer in core/gles
// knows, "UDF #0x6000+k" for the Didj's own extras); the frames it draws are
// copied into the display layer the system set aside for 3D.

// glLib is where the system keeps its OpenGL ES library on /Didj.
const glLib = "Base/Brio/lib/libopengles_lite.so"

// InstallGL puts the OpenGL stand-in into the flash's /Didj file system.
// It reports whether anything changed.
func InstallGL(n *lf2000.NAND) (bool, error) {
	v, err := OpenBrio(n)
	if err != nil {
		return false, err
	}
	fs, err := fatfs.Open(v.FS)
	if err != nil {
		return false, err
	}
	if cur, err := fs.ReadFile(glLib); err == nil && string(cur) == string(guest.DidjGL) {
		return false, nil
	}
	if err := fs.Overwrite(glLib, guest.DidjGL); err != nil {
		return false, err
	}
	return true, v.Commit()
}

type cpuMem struct{ c *arm.CPU }

func (m cpuMem) R8(a uint32) (uint32, bool)  { return m.c.Read8(a) }
func (m cpuMem) R16(a uint32) (uint32, bool) { return m.c.Read16(a) }
func (m cpuMem) R32(a uint32) (uint32, bool) { return m.c.Read32(a) }
func (m cpuMem) W32(a, v uint32) bool        { return m.c.Write32(a, v) }
func (m cpuMem) W8(a, v uint32) bool         { return m.c.Write8(a, v) }

func (m *Machine) initGL() {
	m.GL = gles.New(320, 240)
	m.GL.Log = func(s string) {
		if m.Console != nil {
			fmt.Fprintf(m.Console, "[emu] %s\n", s)
		}
	}
	m.CPU.OnUndef = func(c *arm.CPU, pc, insn uint32) bool {
		if c.T || insn&0xfff000f0 != 0xe7f000f0 || c.CPSR()&0x1f != 0x10 {
			return false
		}
		imm := (insn>>8&0xfff)<<4 | insn&15
		args := [4]uint32{c.R[0], c.R[1], c.R[2], c.R[3]}
		switch {
		case imm >= 0x6000 && int(imm-0x6000) < len(glExtra):
			name := glExtra[imm-0x6000]
			if m.GLTrace != nil {
				fmt.Fprintf(m.GLTrace, "%s(%#x, %#x, %#x, %#x)\n", name, args[0], args[1], args[2], args[3])
			}
			c.R[0] = m.glExtraCall(name, &args, c)
			return true
		case imm >= 0x4000 && int(imm-0x4000) < len(gles.Names):
		default:
			return false
		}
		name := gles.Names[imm-0x4000]
		if m.GLTrace != nil {
			fmt.Fprintf(m.GLTrace, "%s(%#x, %#x, %#x, %#x)\n", name, args[0], args[1], args[2], args[3])
		}
		if name == "eglCreateWindowSurface" {
			m.GL.SetSize(320, 240)
		}
		ret, ok := m.GL.Call(int(imm-0x4000), &args, c.R[13], cpuMem{c})
		if ok {
			c.R[0] = ret
			if m.GL.Frames != m.glShown {
				m.glShown = m.GL.Frames
				m.presentGL()
			}
		}
		return true
	}
}

// glExtraCall carries out the Didj-only entry points: buffer objects under
// other names, power switching, and the GLU helpers, built from the
// renderer's own matrix calls.
func (m *Machine) glExtraCall(name string, a *[4]uint32, c *arm.CPU) uint32 {
	call := func(fn string, args ...uint32) uint32 {
		var x [4]uint32
		copy(x[:], args)
		for i, n := range gles.Names {
			if n == fn {
				r, _ := m.GL.Call(i, &x, c.R[13], cpuMem{c})
				return r
			}
		}
		return 0
	}
	// GLU takes doubles: the first two in r0-r3, the rest on the stack.
	dbl := func(i int) float64 {
		var lo, hi uint32
		if i < 2 {
			lo, hi = a[2*i], a[2*i+1]
		} else {
			lo, _ = c.Read32(c.R[13] + uint32(8*(i-2)))
			hi, _ = c.Read32(c.R[13] + uint32(8*(i-2)+4))
		}
		return math.Float64frombits(uint64(hi)<<32 | uint64(lo))
	}
	switch name {
	case "glGenHWBuffersOES":
		return call("glGenBuffers", a[0], a[1])
	case "glDeleteHWBuffersOES":
		return call("glDeleteBuffers", a[0], a[1])
	case "glBindHWBufferOES":
		return call("glBindBuffer", a[0], a[1])
	case "glHWBufferDataOES":
		return call("glBufferData", a[0], a[1], a[2], a[3])
	case "glHWBufferSubDataOES":
		return call("glBufferSubData", a[0], a[1], a[2], a[3])
	case "glIsHWBufferOES":
		return call("glIsBuffer", a[0])
	case "gluOrtho2D":
		m.glOrtho(dbl(0), dbl(1), dbl(2), dbl(3), -1, 1, call)
	case "gluPerspective":
		fovy, aspect, near, far := dbl(0), dbl(1), dbl(2), dbl(3)
		ymax := near * math.Tan(fovy*math.Pi/360)
		xmax := ymax * aspect
		m.glFrustum(-xmax, xmax, -ymax, ymax, near, far, call)
	case "gluLookAt":
		e := [3]float64{dbl(0), dbl(1), dbl(2)}
		t := [3]float64{dbl(3), dbl(4), dbl(5)}
		u := [3]float64{dbl(6), dbl(7), dbl(8)}
		fw := norm([3]float64{t[0] - e[0], t[1] - e[1], t[2] - e[2]})
		sd := norm(cross(fw, u))
		up := cross(sd, fw)
		m.glMult([16]float64{sd[0], up[0], -fw[0], 0, sd[1], up[1], -fw[1], 0, sd[2], up[2], -fw[2], 0, 0, 0, 0, 1}, call)
		m.glMult([16]float64{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, -e[0], -e[1], -e[2], 1}, call)
	}
	return 0
}

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func norm(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l == 0 {
		return v
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func fx(v float64) uint32 { return uint32(int32(math.Round(v * 65536))) }

func (m *Machine) glOrtho(l, r, b, t, n, f float64, call func(string, ...uint32) uint32) {
	m.glMult([16]float64{2 / (r - l), 0, 0, 0, 0, 2 / (t - b), 0, 0, 0, 0, -2 / (f - n), 0,
		-(r + l) / (r - l), -(t + b) / (t - b), -(f + n) / (f - n), 1}, call)
}

func (m *Machine) glFrustum(l, r, b, t, n, f float64, call func(string, ...uint32) uint32) {
	m.glMult([16]float64{2 * n / (r - l), 0, 0, 0, 0, 2 * n / (t - b), 0, 0,
		(r + l) / (r - l), (t + b) / (t - b), -(f + n) / (f - n), -1, 0, 0, -2 * f * n / (f - n), 0}, call)
}

// glMult multiplies the current matrix by mat (column-major), passing it
// through scratch memory below the guest's stack.
func (m *Machine) glMult(mat [16]float64, call func(string, ...uint32) uint32) {
	sp := m.CPU.R[13] - 256
	for i, v := range mat {
		m.CPU.Write32(sp+uint32(4*i), fx(v))
	}
	call("glMultMatrixx", sp)
}

// presentGL copies a finished 3D frame into the display layer the system
// gave to 3D: the first RGB layer that is on and 16 bits per pixel (the
// Didj's 3D layer is RGB565), else the first one that is on.
func (m *Machine) presentGL() {
	pick := -1
	for l := uint32(0); l < 2 && pick < 0; l++ {
		b := offMLC + l*0x34
		if m.regs[b+0x24]&0x20 != 0 && m.regs[b+0x28] == 2 {
			pick = int(l)
		}
	}
	for l := uint32(0); l < 2 && pick < 0; l++ {
		if m.regs[offMLC+l*0x34+0x24]&0x20 != 0 {
			pick = int(l)
		}
	}
	if pick < 0 {
		return
	}
	b := offMLC + uint32(pick)*0x34
	hs, vs := int(m.regs[b+0x28]), int(int32(m.regs[b+0x2c]))
	w, h := m.GL.LW, m.GL.LH
	if hs != 2 && hs != 4 || vs < w*hs {
		return
	}
	dst := m.ramAt(m.regs[b+0x38], (h-1)*vs+w*hs)
	if dst == nil {
		return
	}
	m.glAddr = m.regs[b+0x38]
	src := m.GL.Front
	n, sw := max(m.GL.Scale, 1), m.GL.W
	for y := 0; y < h; y++ {
		row := dst[y*vs:]
		for x := 0; x < w; x++ {
			p := src[((y*n)*sw+x*n)*4:]
			r, g, bl := p[0], p[1], p[2]
			if hs == 2 {
				v := uint16(r>>3)<<11 | uint16(g>>2)<<5 | uint16(bl>>3)
				row[x*2], row[x*2+1] = byte(v), byte(v>>8)
			} else {
				row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = bl, g, r, 0xff
			}
		}
	}
}
