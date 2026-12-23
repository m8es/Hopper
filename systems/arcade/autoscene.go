package arcade

import (
	"encoding/binary"
	"math"
)

// What the AI Player sees: the objects of Model 2's display list, read
// again from the geometry buffer after the board has drawn from it, and
// the characters they make up. It only reads the board; it changes
// nothing the game can notice.

// m2Object is one object of the display list, placed on the screen.
type m2Object struct {
	addr   uint32     // where its polygons are (a body part keeps its address)
	pos    [3]float32 // its middle, from the camera: x right, y up, z away
	r      float32    // the radius of a ball around it
	sx, sy float32    // its middle on the screen, in pixels
	sr     float32    // the radius on the screen
}

func (o *m2Object) onScreen() bool {
	return o.sx >= 0 && o.sx < m2W && o.sy >= 0 && o.sy < m2H
}

// m2Figure is a character: objects next to each other, drawn one after
// another.
type m2Figure struct {
	parts []m2Object
	head  int // which part is taken for the head
}

// middle is the average of its parts' places.
func (f *m2Figure) middle() (m [3]float32) {
	for i := range f.parts {
		for k := range m {
			m[k] += f.parts[i].pos[k] / float32(len(f.parts))
		}
	}
	return
}

// m2Ball is an object's extent in its own coordinates.
type m2Ball struct {
	c  [3]float32
	r  float32
	ok bool
}

// m2View is the geometrizer's state that places objects.
type m2View struct {
	matrix [12]float32
	focusX float32
	focusY float32
	center [4][2]int32
}

func viewOf(ge *m2Geo) m2View {
	return m2View{matrix: ge.matrix, focusX: ge.focusX, focusY: ge.focusY, center: ge.center}
}

type m2Watcher struct {
	balls map[uint32]m2Ball // extents of objects in ROM, which never change
	objs  []m2Object
}

// look reads the display list at the buffer's read address, starting from
// the state v the geometrizer had before it drew that list. The commands'
// lengths are geoCommand's.
func (w *m2Watcher) look(g *model2, v m2View) []m2Object {
	w.objs = w.objs[:0]
	words := len(g.buf) / 4
	rd := func(i int) uint32 { return binary.LittleEndian.Uint32(g.buf[(i%words)*4:]) }
	p := int(g.geoRead&0x1FFFF) / 4
	next := func() uint32 { x := rd(p); p++; return x }
	for n := 0; n < 0x8000 && p < words; n++ {
		op := next()
		if op&0x80000000 != 0 {
			p = int(op&0x1FFFF) / 4
			continue
		}
		switch op >> 23 & 0x1F {
		case 0x01, 0x11:
			p += 2
			addr, count := next(), next()
			if count == 0 {
				count = 0xFFFFF
			}
			if o, ok := w.place(g, &v, addr, count, v.center[op>>29&3]); ok {
				w.objs = append(w.objs, o)
			}
		case 0x02, 0x12:
			p += 8
			for p < words {
				attr := next()
				if attr&3 == 0 {
					break
				}
				p += 5
				if attr&1 != 0 {
					p += 3
				}
			}
		case 0x03, 0x13:
			p += 2
			for i := range v.center {
				y := next()
				v.center[i] = [2]int32{sext12(y >> 16), sext12(y)}
			}
		case 0x04, 0x05, 0x15, 0x14:
			p++
			p += int(next() & 0xFFFFF)
		case 0x06:
			p++
			p += 2 * int(next()&0xFFFFF)
		case 0x07, 0x17, 0x08, 0x18, 0x10, 0x16, 0x1E:
			p++
		case 0x09, 0x19:
			v.focusX, v.focusY = m2f(next()), m2f(next())
		case 0x0A, 0x1A:
			p += 3
		case 0x0B, 0x1B:
			for i := range v.matrix {
				v.matrix[i] = m2f(next())
			}
		case 0x0C, 0x1C:
			for i := 0; i < 3; i++ {
				v.matrix[9+i] = m2f(next())
			}
		case 0x0D:
			p += 2
		case 0x0E:
			p += 32
			p += int(next()&0xFFFFF) * 3
		case 0x0F, 0x1F:
			return w.objs
		case 0x1D:
			p++
			p += int(next()&0xFFFFF) * 3
		}
	}
	return w.objs
}

// place puts an object on the screen, as preparePoly does its points; ok
// is false when it has no extent or is behind the camera.
func (w *m2Watcher) place(g *model2, v *m2View, addr, count uint32, center [2]int32) (m2Object, bool) {
	b := w.ball(g, addr, count)
	if !b.ok {
		return m2Object{}, false
	}
	m := &v.matrix
	o := m2Object{addr: addr}
	for i := range o.pos {
		o.pos[i] = b.c[0]*m[i] + b.c[1]*m[3+i] + b.c[2]*m[6+i] + m[9+i]
	}
	scale := float32(math.Sqrt(float64(max(m[0]*m[0]+m[1]*m[1]+m[2]*m[2],
		m[3]*m[3]+m[4]*m[4]+m[5]*m[5], m[6]*m[6]+m[7]*m[7]+m[8]*m[8]))))
	o.r = b.r * scale
	z := o.pos[2]
	if !(z > 0) || !(o.r > 0) || math.IsInf(float64(z), 0) || math.IsInf(float64(o.r), 0) {
		return o, false
	}
	o.sx = float32(g.crtcX) + float32(center[0]) + o.pos[0]*v.focusX/z
	o.sy = float32(384-center[1]) + float32(g.crtcY) - o.pos[1]*v.focusY/z
	o.sr = o.r * float32(math.Abs(float64(v.focusX))) / z
	return o, true
}

// ball measures an object from its points (its polygons are laid out as
// geoObject reads them).
func (w *m2Watcher) ball(g *model2, addr, count uint32) m2Ball {
	inROM := addr&0x01800000 == 0x00800000
	if b, ok := w.balls[addr]; ok && inROM {
		return b
	}
	lo := [3]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}
	hi := [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	a, ok := addr, true
	point := func() {
		for i := range lo {
			f := m2f(g.geoWord(a))
			a++
			if f != f || f > 1e9 || f < -1e9 {
				ok = false
				return
			}
			lo[i], hi[i] = min(lo[i], f), max(hi[i], f)
		}
	}
	point()
	point()
	n := uint32(0)
	for ; ok && n < count && n < 0x4000; n++ {
		attr := g.geoWord(a)
		if attr&3 == 0 {
			break
		}
		a += 4 // the attributes and the normal
		point()
		if attr&1 != 0 && ok {
			point()
		} else {
			a += 3
		}
	}
	b := m2Ball{ok: ok && n > 0}
	if b.ok {
		var d float64
		for i := range lo {
			b.c[i] = (lo[i] + hi[i]) / 2
			d += float64(hi[i]-lo[i]) * float64(hi[i]-lo[i])
		}
		b.r = float32(math.Sqrt(d) / 2)
	}
	if inROM {
		if w.balls == nil {
			w.balls = map[uint32]m2Ball{}
		}
		w.balls[addr] = b
	}
	return b
}

// A character has about 20 parts; fewer are seen when some are shot off.
const (
	figureMin = 8
	figureMax = 40
)

// figures finds the characters: runs of objects drawn one after another
// where each touches one before it and none is far larger than the rest
// (a wall or a floor is).
func figures(objs []m2Object) []m2Figure {
	var out []m2Figure
	for i := 0; i < len(objs); {
		j := i + 1
		small, large := objs[i].r, objs[i].r
		for j < len(objs) && j-i < figureMax {
			o := &objs[j]
			s, l := min(small, o.r), max(large, o.r)
			if l > 12*s || !touches(o, objs[i:j]) {
				break
			}
			small, large = s, l
			j++
		}
		if j-i >= figureMin {
			f := m2Figure{parts: append([]m2Object(nil), objs[i:j]...)}
			f.findHead()
			out = append(out, f)
			i = j
		} else {
			i++
		}
	}
	return out
}

func touches(o *m2Object, parts []m2Object) bool {
	for i := range parts {
		if dist(o.pos, parts[i].pos) <= 1.2*(o.r+parts[i].r) {
			return true
		}
	}
	return false
}

func dist(a, b [3]float32) float32 {
	x, y, z := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return float32(math.Sqrt(float64(x*x + y*y + z*z)))
}

// findHead takes the highest part near the line up the character's
// middle: raised hands are higher than the head, but off to a side.
func (f *m2Figure) findHead() {
	mid := f.middle()
	best := float32(math.Inf(-1))
	for i := range f.parts {
		p := &f.parts[i].pos
		side := math.Hypot(float64(p[0]-mid[0]), float64(p[2]-mid[2]))
		if s := p[1] - mid[1] - 1.5*float32(side); s > best {
			best, f.head = s, i
		}
	}
}
