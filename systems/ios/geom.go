package ios

import "math"

// Core Graphics geometry as passed by armv7 iOS code: floats in core
// registers (soft-float), structs over 4 bytes returned through a buffer.

type Rect struct{ X, Y, W, H float32 }
type Point struct{ X, Y float32 }
type Affine struct{ A, B, C, D, TX, TY float32 }

var identity = Affine{A: 1, D: 1}

func (t Affine) apply(p Point) Point {
	return Point{t.A*p.X + t.C*p.Y + t.TX, t.B*p.X + t.D*p.Y + t.TY}
}

func (t Affine) concat(u Affine) Affine { // t then u
	return Affine{
		A: t.A*u.A + t.B*u.C, B: t.A*u.B + t.B*u.D,
		C: t.C*u.A + t.D*u.C, D: t.C*u.B + t.D*u.D,
		TX: t.TX*u.A + t.TY*u.C + u.TX, TY: t.TX*u.B + t.TY*u.D + u.TY,
	}
}

func (t Affine) invert() Affine {
	det := t.A*t.D - t.B*t.C
	if det == 0 {
		return t
	}
	return Affine{A: t.D / det, B: -t.B / det, C: -t.C / det, D: t.A / det,
		TX: (t.C*t.TY - t.D*t.TX) / det, TY: (t.B*t.TX - t.A*t.TY) / det}
}

func (r Rect) contains(p Point) bool {
	return p.X >= r.X && p.Y >= r.Y && p.X < r.X+r.W && p.Y < r.Y+r.H
}

func (r Rect) std() Rect {
	if r.W < 0 {
		r.X, r.W = r.X+r.W, -r.W
	}
	if r.H < 0 {
		r.Y, r.H = r.Y+r.H, -r.H
	}
	return r
}

func (r Rect) intersect(o Rect) Rect {
	r, o = r.std(), o.std()
	x0, y0 := float32(math.Max(float64(r.X), float64(o.X))), float32(math.Max(float64(r.Y), float64(o.Y)))
	x1 := float32(math.Min(float64(r.X+r.W), float64(o.X+o.W)))
	y1 := float32(math.Min(float64(r.Y+r.H), float64(o.Y+o.H)))
	if x1 <= x0 || y1 <= y0 {
		return Rect{X: float32(math.Inf(1)), Y: float32(math.Inf(1))}
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

func (r Rect) union(o Rect) Rect {
	if r.W == 0 && r.H == 0 {
		return o
	}
	if o.W == 0 && o.H == 0 {
		return r
	}
	r, o = r.std(), o.std()
	x0, y0 := min(r.X, o.X), min(r.Y, o.Y)
	x1, y1 := max(r.X+r.W, o.X+o.W), max(r.Y+r.H, o.Y+o.H)
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

// argRect reads a CGRect passed by value from argument word i.
func (m *Machine) argRect(i int) Rect {
	return Rect{m.ArgF(i), m.ArgF(i + 1), m.ArgF(i + 2), m.ArgF(i + 3)}
}

func (m *Machine) argPoint(i int) Point { return Point{m.ArgF(i), m.ArgF(i + 1)} }

func (m *Machine) argAffine(i int) Affine {
	return Affine{m.ArgF(i), m.ArgF(i + 1), m.ArgF(i + 2), m.ArgF(i + 3), m.ArgF(i + 4), m.ArgF(i + 5)}
}

func (m *Machine) readRect(p uint32) Rect {
	return Rect{m.f32at(p), m.f32at(p + 4), m.f32at(p + 8), m.f32at(p + 12)}
}

func (m *Machine) f32at(p uint32) float32     { return math.Float32frombits(m.r32(p)) }
func (m *Machine) setF32(p uint32, f float32) { m.w32(p, math.Float32bits(f)) }

// retStruct returns float fields through the struct buffer (host methods
// called via objc_msgSend_stret) or, for C functions, the buffer in r0.
func (m *Machine) retFloats(fs ...float32) {
	buf := m.stretBuf
	if buf == 0 {
		// structs of up to 4 bytes come back in r0
		if len(fs) == 1 {
			m.RetF(fs[0])
			return
		}
		m.stop("a struct result with no buffer")
		return
	}
	for i, f := range fs {
		m.setF32(buf+uint32(i)*4, f)
	}
}

func (m *Machine) retRect(r Rect)       { m.retFloats(r.X, r.Y, r.W, r.H) }
func (m *Machine) retPoint(p Point)     { m.retFloats(p.X, p.Y) }
func (m *Machine) retSize(w, h float32) { m.retFloats(w, h) }
func (m *Machine) retAffine(t Affine)   { m.retFloats(t.A, t.B, t.C, t.D, t.TX, t.TY) }
