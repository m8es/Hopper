package leappad

import (
	"bytes"
	"fmt"
	"strconv"
)

// Touch areas: the book engine tests the pen against shapes stored in the
// cartridge, lists of 4-byte points (x in the low 13 bits of the first
// word, y in the low 13 bits of the second, bit 13 of y set on the right
// page). Bits 6-5 of a shape's first byte give its kind: 1 is a rectangle
// (two corners), 2 a polygon whose last point has bit 7 of its first byte set.

// Shape is one touch area in page coordinates (1/150 inch).
type Shape struct {
	At    uint32   // where it is in the cartridge
	Right bool     // on the right page
	Poly  bool     // a polygon (else a rectangle given by two corners)
	Pts   [][2]int // x, y
}

// shapeHook is where the engine reads a shape's first byte: the start of
// its "is it a rectangle" test, MOV DPL,lo / MOV DPH,hi / MOVX A,@DPTR /
// SWAP A / RRC A / ANL A,#3 / XRL A,#1 / JZ.
type shapeHook struct {
	bank   uint16
	pc     uint16
	lo, hi byte // internal RAM holding the shape's address
	dptr   bool // the address is in DPTR (the hook is the MOVX itself)
}

func findShapeHook(cart []byte) *shapeHook {
	sig := []byte{0x85, 0, 0x82, 0x85, 0, 0x83, 0xE0, 0xC4, 0x13, 0x54, 0x03, 0x64, 0x01, 0x60, 0x03}
	for i := 0; i+len(sig) <= len(cart); i++ {
		i0 := bytes.IndexByte(cart[i:], 0x85)
		if i0 < 0 {
			break
		}
		i += i0
		if i+len(sig) > len(cart) {
			break
		}
		ok := true
		for j, b := range sig {
			if j != 1 && j != 4 && cart[i+j] != b {
				ok = false
				break
			}
		}
		if ok && i >= 0x20000 {
			return &shapeHook{bank: uint16(CartBank + i/0x8000), pc: uint16(0x8000 + i%0x8000), lo: cart[i+1], hi: cart[i+4]}
		}
	}
	// the 2001 kernel (Monsters, Inc.) loads DPTR some other way just
	// before: MOV DPH,... / MOVX A,@DPTR / SWAP A / RRC A / ANL A,#3 /
	// XRL A,#1 / JZ; hook the MOVX and read DPTR there
	// (the 2000 kernel, Mother Goose Songbook, masks with ANL A,#7 as well)
	for _, sig2 := range [][]byte{
		{0xE0, 0xC4, 0x13, 0x54, 0x03, 0x64, 0x01, 0x60, 0x03},
		{0xE0, 0xC4, 0x13, 0x54, 0x07, 0x54, 0x03, 0x64, 0x01, 0x60, 0x03},
	} {
		for i := 0x10000; i+len(sig2) <= len(cart); i++ {
			j := bytes.Index(cart[i:], sig2)
			if j < 0 {
				break
			}
			i += j
			if cart[i-1] == 0x83 && i%0x8000 != 0 {
				return &shapeHook{bank: uint16(CartBank + i/0x8000), pc: uint16(0x8000 + i%0x8000), dptr: true}
			}
		}
	}
	return nil
}

// decodeShape reads the shape at cartridge offset a.
func decodeShape(cart []byte, a uint32) (Shape, bool) {
	word := func(o uint32) int {
		if int(o)+1 >= len(cart) {
			return 0
		}
		return int(cart[o])<<8 | int(cart[o+1])
	}
	if int(a)+8 > len(cart) {
		return Shape{}, false
	}
	kind := cart[a] >> 5 & 3
	s := Shape{At: a, Right: word(a+2)&0x2000 != 0}
	switch kind {
	case 1:
		s.Pts = [][2]int{{word(a) & 0x1FFF, word(a+2) & 0x1FFF}, {word(a+4) & 0x1FFF, word(a+6) & 0x1FFF}}
	case 2:
		s.Poly = true
		for i := uint32(0); i < 256; i++ {
			o := a + 4*i
			if int(o)+4 > len(cart) {
				return Shape{}, false
			}
			s.Pts = append(s.Pts, [2]int{word(o) & 0x1FFF, word(o+2) & 0x1FFF})
			if cart[o]&0x80 != 0 {
				break
			}
		}
		if len(s.Pts) < 3 {
			return Shape{}, false
		}
	default:
		return Shape{}, false
	}
	return s, true
}

// TouchAreas finds the touch areas the book is using now. It runs a copy of
// the machine with the pen put down where nothing should be (the page
// corners), so the engine tests every shape of the open spread, and
// collects the shapes it reads. The machine itself is not changed.
func (m *Machine) TouchAreas() []Shape {
	return TouchAreasOf(m.Cart, m.Geom, m.CaptureState())
}

// TouchAreasOf is TouchAreas for a captured state (it can run on another
// goroutine while the machine goes on).
func TouchAreasOf(cart []byte, geom PenGeom, st *State) []Shape {
	h := findShapeHook(cart)
	if h == nil {
		return nil
	}
	g := geom
	pageAt := func(right bool, x, y int) [2]float64 {
		fx := g.AX*float64(x) + g.LeftX
		if right {
			fx = g.AX*float64(x) + g.RightX
		}
		return [2]float64{fx, g.PageY(right, float64(y))}
	}
	seen := map[uint32]bool{}
	var out []Shape
	// probe puts the pen down at p on a copy of the machine and returns the
	// shapes the engine tests, adding new ones to out.
	probe := func(p [2]float64) map[uint32]bool {
		tested := map[uint32]bool{}
		c := copyFrom(cart, geom, st)
		if c == nil {
			return tested
		}
		var last uint64
		c.shapeAt = func() {
			last = c.CPU.Cycles
			lo, hi := c.CPU.IRAM[h.lo], c.CPU.IRAM[h.hi]
			if h.dptr {
				lo, hi = c.CPU.SFR[0x82-0x80], c.CPU.SFR[0x83-0x80]
			}
			if hi >= 0x80 {
				return
			}
			a := uint32(c.Bank[2])*0x8000 + uint32(hi)<<8 | uint32(lo)
			if a < CartBank*0x8000 {
				return
			}
			a -= CartBank * 0x8000
			tested[a] = true
			if seen[a] {
				return
			}
			seen[a] = true
			if s, ok := decodeShape(cart, a); ok {
				out = append(out, s)
			}
		}
		c.shapeHook = h
		c.PenX, c.PenY = p[0], p[1]
		// pen up, then down for a while, then up until the engine has
		// finished testing shapes
		c.Run(CPUHz / 20)
		c.PenDown = true
		c.Run(CPUHz / 8)
		c.PenDown = false
		last = 0
		for t := 0; t < 40; t++ {
			c.Run(CPUHz / 50)
			if last != 0 && c.CPU.Cycles-last > c.hz()/4 {
				break
			}
		}
		return tested
	}
	// Page corners and gaps in the bottom row, where no area should be.
	for _, p := range [][2]float64{pageAt(true, 890, 20), pageAt(false, 700, 1345), pageAt(true, 400, 1345), pageAt(false, 250, 1345)} {
		probe(p)
	}
	// Areas nest (a paragraph holds its words, tested only when the pen is
	// inside it), so those probes miss some. Rectangles are stored in runs,
	// one run after another (other spreads' too): take the runs next to the
	// rectangles found, and keep a run if touching one of its rectangles
	// makes the engine test it.
	tried := map[uint32]bool{}
	for round := 0; round < 3; round++ {
		grew := false
		for _, sh := range append([]Shape(nil), out...) {
			if sh.Poly {
				continue
			}
			for _, step := range []int{8, -8} {
				var run []Shape
				for a := int(sh.At) + step; a >= 0 && len(run) < 64; a += step {
					r, ok := plainRect(cart, uint32(a), sh.Right)
					if !ok {
						break
					}
					if !seen[r.At] && !tried[r.At] {
						run = append(run, r)
					}
				}
				if len(run) == 0 {
					continue
				}
				for _, r := range run {
					tried[r.At] = true
				}
				mid := run[len(run)/2]
				x := (mid.Pts[0][0] + mid.Pts[1][0]) / 2
				y := (mid.Pts[0][1] + mid.Pts[1][1]) / 2
				// next to the rectangle it follows (a paragraph's speaker
				// icon, its first word), or tested when touched
				ok := near(sh, bbox(run), 60) || probe(pageAt(mid.Right, x, y))[mid.At]
				if ok {
					grew = true
					for _, r := range run {
						if !seen[r.At] {
							seen[r.At] = true
							out = append(out, r)
						}
					}
				}
			}
		}
		if !grew {
			break
		}
	}
	return out
}

// plainRect reads a rectangle at a that looks like a word's or a button's:
// the right kind, on the given page, with ordered corners of a sensible size.
func plainRect(cart []byte, a uint32, right bool) (Shape, bool) {
	if int(a)+8 > len(cart) || cart[a]&0xE0 != 0x20 || cart[a+4]&0xE0 != 0 || cart[a+2]&0xC0 != 0 || cart[a+6]&0xE0 != 0 {
		return Shape{}, false
	}
	s, ok := decodeShape(cart, a)
	if !ok || s.Poly || s.Right != right {
		return Shape{}, false
	}
	x0, y0, x1, y1 := s.Pts[0][0], s.Pts[0][1], s.Pts[1][0], s.Pts[1][1]
	if x0 >= x1 || y0 >= y1 || x1 > 1000 || y1 > 1400 || x1-x0 > 400 || y1-y0 > 200 {
		return Shape{}, false
	}
	return s, true
}

// near reports whether rectangles a and b come within d of each other.
func near(a, b Shape, d int) bool {
	return b.Pts[0][0] <= a.Pts[1][0]+d && a.Pts[0][0] <= b.Pts[1][0]+d &&
		b.Pts[0][1] <= a.Pts[1][1]+d && a.Pts[0][1] <= b.Pts[1][1]+d
}

// bbox is the rectangle around rectangles rs.
func bbox(rs []Shape) Shape {
	b := Shape{Pts: [][2]int{rs[0].Pts[0], rs[0].Pts[1]}}
	for _, r := range rs[1:] {
		b.Pts[0][0], b.Pts[0][1] = min(b.Pts[0][0], r.Pts[0][0]), min(b.Pts[0][1], r.Pts[0][1])
		b.Pts[1][0], b.Pts[1][1] = max(b.Pts[1][0], r.Pts[1][0]), max(b.Pts[1][1], r.Pts[1][1])
	}
	return b
}

// GoTargets finds where to touch GO for each spread: it takes the GO-like
// rectangles down the outer margins (from the touch areas found so far,
// continued down each column at its spacing), touches each one on a copy
// of the machine, and notes which spread the book turns to. The result
// maps a spread name ("1011") to page coordinates (right page if right).
func GoTargets(cart []byte, geom PenGeom, st *State, areas []Shape) map[string]GoSpot {
	type cand struct {
		right bool
		x, y  int
	}
	cols := map[bool][]int{}
	for _, sh := range areas {
		if sh.Poly || len(sh.Pts) < 2 {
			continue
		}
		x0, y0, x1, y1 := sh.Pts[0][0], sh.Pts[0][1], sh.Pts[1][0], sh.Pts[1][1]
		if y1-y0 < 50 || y1-y0 > 130 || x1-x0 < 50 || x1-x0 > 110 || y1 > 1260 {
			continue
		}
		if (!sh.Right && x0 <= 25) || (sh.Right && x1 >= 900) {
			cols[sh.Right] = append(cols[sh.Right], (y0+y1)/2)
		}
	}
	xs := map[bool]int{false: 52, true: 0}
	for _, sh := range areas {
		if sh.Right && !sh.Poly && len(sh.Pts) >= 2 && sh.Pts[1][0] >= 900 && sh.Pts[1][1]-sh.Pts[0][1] >= 50 &&
			sh.Pts[1][1]-sh.Pts[0][1] <= 130 && sh.Pts[1][0]-sh.Pts[0][0] <= 110 { // a GO tab, not a whole-page area
			xs[true] = (sh.Pts[0][0] + sh.Pts[1][0]) / 2
		}
	}
	var cands []cand
	for _, right := range []bool{false, true} {
		ys := append([]int(nil), cols[right]...)
		if len(ys) == 0 || (right && xs[true] == 0) {
			continue
		}
		sortInts(ys)
		step := 110
		if len(ys) >= 2 {
			step = (ys[len(ys)-1] - ys[0]) / (len(ys) - 1)
		}
		for y := ys[len(ys)-1] + step; y < 1250 && len(ys) < 16; y += step {
			ys = append(ys, y)
		}
		for _, y := range ys {
			cands = append(cands, cand{right, xs[right], y})
		}
	}
	out := map[string]GoSpot{}
	for _, cd := range cands {
		c := copyFrom(cart, geom, st)
		if c == nil {
			return out
		}
		fx := geom.AX*float64(cd.x) + geom.LeftX
		if cd.right {
			fx = geom.AX*float64(cd.x) + geom.RightX
		}
		seq := c.SpreadSeq
		c.PenX, c.PenY = fx, geom.PageY(cd.right, float64(cd.y))
		c.Run(CPUHz / 20)
		c.PenDown = true
		c.Run(CPUHz / 3)
		c.PenDown = false
		c.Run(CPUHz / 2)
		if c.SpreadSeq != seq && c.Spread != "" {
			if _, ok := out[c.Spread]; !ok {
				out[c.Spread] = GoSpot{Right: cd.right, X: float64(cd.x), Y: float64(cd.y)}
			}
		}
	}
	return nameViews(out)
}

// nameViews gives spreads known only by their view number ("v15", the 2001
// kernel) page numbers: the views run in page order, so the lowest is pages
// 0-1, the next 2-3 and so on. The view stays in GoSpot.View.
func nameViews(out map[string]GoSpot) map[string]GoSpot {
	var views []int
	for k, sp := range out {
		if v, ok := ViewOf(k); ok {
			sp.View = v
			out[k] = sp
			views = append(views, v)
		}
	}
	if len(views) == 0 {
		return out
	}
	sortInts(views)
	for i, v := range views {
		k := fmt.Sprintf("v%d", v)
		sp := out[k]
		delete(out, k)
		out[fmt.Sprintf("%02d%02d", 2*i, 2*i+1)] = sp
	}
	return out
}

// ViewOf reads a view spread name, "v15".
func ViewOf(s string) (int, bool) {
	if len(s) < 2 || s[0] != 'v' {
		return 0, false
	}
	v, err := strconv.Atoi(s[1:])
	return v, err == nil
}

// GoSpot is where GO is for a spread, in page coordinates.
type GoSpot struct {
	Right bool
	X, Y  float64
	View  int // the 2001 kernel's view number for the spread (0 if named by pages)
}

func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}
