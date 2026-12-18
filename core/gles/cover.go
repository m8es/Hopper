package gles

import "math"

// Pixel coverage shared by both rasterisers.
//
// Each edge function is computed on its own from the two vertices of that
// edge, in double precision. Two triangles that share an edge then get exactly
// opposite values for every pixel centre (the same two products are
// subtracted in the other order), so a pixel on a shared edge is drawn by
// exactly one of them: the top-left rule decides the ties. Deriving the third
// weight as 1 - w0 - w1 instead loses that, and leaves one-pixel gaps along
// the diagonals of quads (SpongeBob Fists of Foam showed them as dark lines).

type cover struct {
	ax, ay, bx, by, cx, cy float64
	sign                   float64 // +1 or -1: makes the inside positive
	tl                     [3]bool // edge (b,c), (c,a), (a,b) owns its zero line
}

func newCover(a, b, c *vert, area float32) cover {
	cv := cover{ax: float64(a.x), ay: float64(a.y), bx: float64(b.x), by: float64(b.y), cx: float64(c.x), cy: float64(c.y), sign: 1}
	if area < 0 {
		cv.sign = -1
	}
	tl := func(px, py, qx, qy float64) bool {
		dx, dy := (qx-px)*cv.sign, (qy-py)*cv.sign
		return dy > 0 || (dy == 0 && dx < 0)
	}
	cv.tl = [3]bool{tl(cv.bx, cv.by, cv.cx, cv.cy), tl(cv.cx, cv.cy, cv.ax, cv.ay), tl(cv.ax, cv.ay, cv.bx, cv.by)}
	return cv
}

func edge(px, py, qx, qy, x, y float64) float64 {
	return (px-x)*(qy-y) - (py-y)*(qx-x)
}

// at reports whether the pixel centre (x, y) is inside, and the raw edge
// values for edges (b,c) and (c,a) (divide by the area for weights).
func (cv *cover) at(x, y float64) (in bool, e0, e1 float64) {
	e0 = edge(cv.bx, cv.by, cv.cx, cv.cy, x, y)
	e1 = edge(cv.cx, cv.cy, cv.ax, cv.ay, x, y)
	e2 := edge(cv.ax, cv.ay, cv.bx, cv.by, x, y)
	ok := func(e float64, tl bool) bool {
		e *= cv.sign
		return e > 0 || (e == 0 && tl)
	}
	return ok(e0, cv.tl[0]) && ok(e1, cv.tl[1]) && ok(e2, cv.tl[2]), e0, e1
}

// span is a range [lo, hi] of x outside which no pixel centre on row y
// can be inside (it may be wider than the true one; at decides).
func (cv *cover) span(y float64) (lo, hi float64) {
	lo, hi = math.Inf(-1), math.Inf(1)
	for _, e := range [3][4]float64{{cv.bx, cv.by, cv.cx, cv.cy}, {cv.cx, cv.cy, cv.ax, cv.ay}, {cv.ax, cv.ay, cv.bx, cv.by}} {
		// edge(p, q, x, y) = c + k*x
		k := (e[1] - e[3]) * cv.sign
		if k == 0 {
			continue
		}
		c := edge(e[0], e[1], e[2], e[3], 0, y) * cv.sign
		x := -c / k
		if k > 0 {
			lo = math.Max(lo, x)
		} else {
			hi = math.Min(hi, x)
		}
	}
	return lo, hi
}
