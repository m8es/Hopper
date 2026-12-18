package gles

import (
	"math"
	"runtime"
	"sync"
)

// rastFast draws the common 2D case with integer per-pixel work: no
// perspective, no depth test, texture environment "modulate" or "replace"
// (or no texture), and one of the usual blend settings. It returns false
// without drawing when the current state needs the general rasteriser.
//
// a, b, c are in screen space; area is twice the signed triangle area; the
// rectangle is the clipped bounding box.
func (g *GL) rastFast(a, b, c *vert, area float32, x0, x1, y0, y1 int, tex *texture) bool {
	const (
		blendOff = iota
		blendAlpha
		blendPremul
		blendAdd
	)
	mode := blendOff
	if g.caps[0x0BE2] {
		switch {
		case g.blendS == 0x302 && g.blendD == 0x303:
			mode = blendAlpha
		case g.blendS == 1 && g.blendD == 0x303:
			mode = blendPremul
		case g.blendS == 0x302 && g.blendD == 1:
			mode = blendAdd
		case g.blendS == 1 && g.blendD == 0:
			mode = blendOff
		default:
			return false
		}
	}
	replace := false
	if tex != nil {
		switch g.texEnv {
		case 0x2100:
		case 0x1E01:
			replace = true
		default:
			return false
		}
	}
	alphaMin := -1 // alpha test as "alpha must exceed this"
	if g.caps[0x0BC0] {
		ref := int(g.alphaRef*255 + 0.5)
		switch g.alphaFn {
		case 0x204: // GREATER
			alphaMin = ref
		case 0x206: // GEQUAL
			alphaMin = ref - 1
		case 0x205: // NOTEQUAL (used as "not zero")
			if ref != 0 {
				return false
			}
			alphaMin = 0
		case 0x207: // ALWAYS
		default:
			return false
		}
	}

	// Depth: only flat triangles (one depth everywhere), as 2D drawing
	// with the depth test left on gives.
	dtest := g.caps[0x0B71]
	z := a.z
	if dtest && (b.z != z || c.z != z) {
		return false
	}
	dfn, dmask := g.depthFn, g.depthMask
	inv := 1 / float64(area)
	ax, ay, bx, by, cx, cy := float64(a.x), float64(a.y), float64(b.x), float64(b.y), float64(c.x), float64(c.y)
	dw0x, dw0y := (by-cy)*inv, (cx-bx)*inv
	dw1x, dw1y := (cy-ay)*inv, (ax-cx)*inv
	cv := newCover(a, b, c, area)

	// Attributes as 16.16 fixed point: colour 0..255, texture position in texels.
	const one = 65536.0
	type attr struct{ a, b, c, dx float64 }
	mk := func(va, vb, vc float32, scale float64) attr {
		A, B, C := float64(va)*scale, float64(vb)*scale, float64(vc)*scale
		return attr{A, B, C, dw0x*A + dw1x*B - (dw0x+dw1x)*C}
	}
	flat := a.r == b.r && a.r == c.r && a.g == b.g && a.g == c.g && a.b == b.b && a.b == c.b && a.a == b.a && a.a == c.a
	white := flat && a.r >= 1 && a.g >= 1 && a.b >= 1 && a.a >= 1
	cl := func(f float32) float32 {
		if f < 0 {
			return 0
		}
		if f > 1 {
			return 1
		}
		return f
	}
	cr, cg, cb, ca := mk(cl(a.r), cl(b.r), cl(c.r), 255*one), mk(cl(a.g), cl(b.g), cl(c.g), 255*one), mk(cl(a.b), cl(b.b), cl(c.b), 255*one), mk(cl(a.a), cl(b.a), cl(c.a), 255*one)
	var ts, tt attr
	var tw, th int
	var pix []byte
	linear := false
	if tex != nil {
		tw, th, pix, linear = tex.w, tex.h, tex.pix, tex.linear
		ts, tt = mk(a.s, b.s, c.s, float64(tw)*one), mk(a.t, b.t, c.t, float64(th)*one)
		// Drawn 1:1, bilinear filtering only blurs; nearest is exact and faster.
		if linear {
			sx, sy := ts.dx/one, (dw0y*tt.a+dw1y*tt.b-(dw0y+dw1y)*tt.c)/one
			tx := (dw0y*ts.a + dw1y*ts.b - (dw0y+dw1y)*ts.c) / one
			ty := tt.dx / one
			near1 := func(v float64) bool { return v > 0.999 && v < 1.001 || v < -0.999 && v > -1.001 }
			zero := func(v float64) bool { return v > -0.001 && v < 0.001 }
			if near1(sx) && near1(sy) && zero(tx) && zero(ty) {
				linear = false
			}
		}
	}
	at := func(t attr, w0, w1 float64) int { return int(w0*t.a + w1*t.b + (1-w0-w1)*t.c) }
	W := g.W
	for y := y0; y < y1; y++ {
		py := float64(y) + 0.5
		// Find the covered span on this row (a triangle's row is one span):
		// a quick estimate from running sums, then settled exactly at both
		// ends with the shared coverage test.
		in := func(x int) bool { ok, _, _ := cv.at(float64(x)+0.5, py); return ok }
		px := float64(x0) + 0.5
		a0 := ((bx-px)*(cy-py) - (by-py)*(cx-px)) * inv
		a1 := ((cx-px)*(ay-py) - (cy-py)*(ax-px)) * inv
		const slack = 1e-7
		var xs, xe int
		if x1-x0 >= spanSolveMin {
			// wide: where each edge's sum crosses -slack, worked out
			// rather than walked to (rounding is settled below)
			xs, xe = solveSpan(a0, a1, dw0x, dw1x, slack, x0, x1)
		} else {
			xs = x0
			for ; xs < x1; xs++ {
				if a0 >= -slack && a1 >= -slack && 1-a0-a1 >= -slack {
					break
				}
				a0 += dw0x
				a1 += dw1x
			}
			xe = xs
			for ; xe < x1; xe++ {
				if a0 < -slack || a1 < -slack || 1-a0-a1 < -slack {
					break
				}
				a0 += dw0x
				a1 += dw1x
			}
		}
		for xs < xe && !in(xs) {
			xs++
		}
		for xs > x0 && in(xs-1) {
			xs--
		}
		if xs == xe { // nothing by the estimate: check the row exactly
			for xs = x0; xs < x1 && !in(xs); xs++ {
			}
			if xs == x1 {
				continue
			}
			xe = xs + 1
		}
		for xe > xs && !in(xe-1) {
			xe--
		}
		for xe < x1 && in(xe) {
			xe++
		}
		if xe <= xs {
			continue
		}
		_, e0, e1 := cv.at(float64(xs)+0.5, py)
		w0, w1 := e0*inv, e1*inv
		r, gg, bb, aa := at(cr, w0, w1), at(cg, w0, w1), at(cb, w0, w1), at(ca, w0, w1)
		dr, dg, db, da := int(cr.dx), int(cg.dx), int(cb.dx), int(ca.dx)
		var s, t, ds, dt int
		if tex != nil {
			s, t, ds, dt = at(ts, w0, w1), at(tt, w0, w1), int(ts.dx), int(tt.dx)
			if linear {
				s -= 32768
				t -= 32768
			}
		}
		d := g.color[(y*W+xs)*4 : (y*W+xe)*4]
		if spanTexOn && !dtest && tex != nil && !linear && (white || replace) && (mode == blendAlpha || mode == blendOff) {
			// the usual 2D case (a picture drawn as it is, nearest texel):
			// when the whole span's texels are inside the texture, a loop
			// with nothing else to decide
			n := xe - xs - 1
			if u0, u1, v0, v1 := s>>16, (s+ds*n)>>16, t>>16, (t+dt*n)>>16; uint(u0) < uint(tw) && uint(u1) < uint(tw) && uint(v0) < uint(th) && uint(v1) < uint(th) {
				spanTex(d, pix, tw, s, t, ds, dt, alphaMin, mode == blendAlpha)
				continue
			}
		}
		var zb []float32
		if dtest {
			zb = g.depth[y*W+xs : y*W+xe]
		}
		for i := 0; i < len(d); i += 4 {
			if dtest && !depthPass(dfn, z, zb[i>>2]) {
				s += ds
				t += dt
				if !flat {
					r += dr
					gg += dg
					bb += db
					aa += da
				}
				continue
			}
			var sr, sg, sb, sa int
			if tex == nil {
				sr, sg, sb, sa = 255, 255, 255, 255
			} else if !linear {
				u, v := s>>16, t>>16
				if uint(u) >= uint(tw) {
					u = wrap(u, tw, tex.clampS)
				}
				if uint(v) >= uint(th) {
					v = wrap(v, th, tex.clampT)
				}
				p := pix[(v*tw+u)*4 : (v*tw+u)*4+4]
				sr, sg, sb, sa = int(p[0]), int(p[1]), int(p[2]), int(p[3])
			} else {
				u, v := s>>16, t>>16
				fu, fv := s>>8&255, t>>8&255
				u1, v1 := u+1, v+1
				if uint(u) >= uint(tw) || uint(u1) >= uint(tw) {
					u, u1 = wrap(u, tw, tex.clampS), wrap(u1, tw, tex.clampS)
				}
				if uint(v) >= uint(th) || uint(v1) >= uint(th) {
					v, v1 = wrap(v, th, tex.clampT), wrap(v1, th, tex.clampT)
				}
				p00, p10 := pix[(v*tw+u)*4:(v*tw+u)*4+4], pix[(v*tw+u1)*4:(v*tw+u1)*4+4]
				p01, p11 := pix[(v1*tw+u)*4:(v1*tw+u)*4+4], pix[(v1*tw+u1)*4:(v1*tw+u1)*4+4]
				w00, w10, w01, w11 := (256-fu)*(256-fv), fu*(256-fv), (256-fu)*fv, fu*fv
				sr = (int(p00[0])*w00 + int(p10[0])*w10 + int(p01[0])*w01 + int(p11[0])*w11) >> 16
				sg = (int(p00[1])*w00 + int(p10[1])*w10 + int(p01[1])*w01 + int(p11[1])*w11) >> 16
				sb = (int(p00[2])*w00 + int(p10[2])*w10 + int(p01[2])*w01 + int(p11[2])*w11) >> 16
				sa = (int(p00[3])*w00 + int(p10[3])*w10 + int(p01[3])*w01 + int(p11[3])*w11) >> 16
			}
			if !replace && !white {
				cR, cG, cB, cA := r>>16, gg>>16, bb>>16, aa>>16
				sr, sg, sb, sa = (sr*cR+127)*257>>16, (sg*cG+127)*257>>16, (sb*cB+127)*257>>16, (sa*cA+127)*257>>16
			}
			if sa > alphaMin {
				if dtest && dmask {
					zb[i>>2] = z
				}
				switch mode {
				case blendOff:
					d[i], d[i+1], d[i+2], d[i+3] = byte(sr), byte(sg), byte(sb), byte(sa)
				case blendAlpha:
					if sa >= 255 {
						d[i], d[i+1], d[i+2], d[i+3] = byte(sr), byte(sg), byte(sb), 255
					} else if sa > 0 {
						ia := 255 - sa
						d[i] = byte((sr*sa + int(d[i])*ia + 127) * 257 >> 16)
						d[i+1] = byte((sg*sa + int(d[i+1])*ia + 127) * 257 >> 16)
						d[i+2] = byte((sb*sa + int(d[i+2])*ia + 127) * 257 >> 16)
						d[i+3] = byte((sa*sa + int(d[i+3])*ia + 127) * 257 >> 16)
					}
				case blendPremul:
					// opaque: the source alone; clear: nothing changes
					// (the sums below give exactly these)
					if sa >= 255 && !noBlendShortcut {
						d[i], d[i+1], d[i+2], d[i+3] = byte(sr), byte(sg), byte(sb), 255
					} else if sa > 0 || sr|sg|sb != 0 || noBlendShortcut {
						ia := 255 - sa
						d[i] = sat8(sr + (int(d[i])*ia+127)*257>>16)
						d[i+1] = sat8(sg + (int(d[i+1])*ia+127)*257>>16)
						d[i+2] = sat8(sb + (int(d[i+2])*ia+127)*257>>16)
						d[i+3] = sat8(sa + (int(d[i+3])*ia+127)*257>>16)
					}
				case blendAdd:
					d[i] = sat8(int(d[i]) + (sr*sa+127)*257>>16)
					d[i+1] = sat8(int(d[i+1]) + (sg*sa+127)*257>>16)
					d[i+2] = sat8(int(d[i+2]) + (sb*sa+127)*257>>16)
					d[i+3] = sat8(int(d[i+3]) + (sa*sa+127)*257>>16)
				}
			}
			s += ds
			t += dt
			if !flat {
				r += dr
				gg += dg
				bb += db
				aa += da
			}
		}
	}
	return true
}

// spanTexOn: spanTex is used where it can be (tests compare without it).
var spanTexOn = true

// spanTex draws one row's span of an unlit picture with nearest texels,
// all inside the texture (16.16 coordinates s, t stepping ds, dt), drawn
// over (alpha) or in place of (off) what is there; texels with alpha not
// above alphaMin are skipped (the alpha test).
func spanTex(d, pix []byte, tw, s, t, ds, dt, alphaMin int, alpha bool) {
	for i := 0; i+3 < len(d); i += 4 {
		o := ((t>>16)*tw + s>>16) * 4
		p := pix[o : o+4 : o+4]
		sa := int(p[3])
		s += ds
		t += dt
		if sa <= alphaMin {
			continue
		}
		q := d[i : i+4 : i+4]
		switch {
		case !alpha:
			q[0], q[1], q[2], q[3] = p[0], p[1], p[2], p[3]
		case sa >= 255:
			q[0], q[1], q[2], q[3] = p[0], p[1], p[2], 255
		case sa > 0:
			ia := 255 - sa
			q[0] = byte((int(p[0])*sa + int(q[0])*ia + 127) * 257 >> 16)
			q[1] = byte((int(p[1])*sa + int(q[1])*ia + 127) * 257 >> 16)
			q[2] = byte((int(p[2])*sa + int(q[2])*ia + 127) * 257 >> 16)
			q[3] = byte((sa*sa + int(q[3])*ia + 127) * 257 >> 16)
		}
	}
}

func sat8(v int) byte {
	if v > 255 {
		return 255
	}
	return byte(v)
}

// fastBands runs rastFast, splitting big triangles into horizontal bands
// drawn on several processor cores (rows never overlap between bands).
func (g *GL) fastBands(a, b, c *vert, area float32, x0, x1, y0, y1 int, tex *texture) bool {
	n := runtime.NumCPU() - 1
	if n > 6 {
		n = 6
	}
	rows := y1 - y0
	if n < 2 || rows < 32 || (x1-x0)*rows < 60000 {
		return g.rastFast(a, b, c, area, x0, x1, y0, y1, tex)
	}
	if !g.rastFast(a, b, c, area, x0, x1, y0, y0, tex) { // no rows: only asks whether the state is supported
		return false
	}
	// the helpers get copies, so the caller's vertices can stay on its stack
	cp := &[3]vert{*a, *b, *c}
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		ya, yb := y0+rows*i/n, y0+rows*(i+1)/n
		if i == n-1 {
			g.rastFast(&cp[0], &cp[1], &cp[2], area, x0, x1, ya, yb, tex)
			break
		}
		wg.Add(1)
		go func() {
			g.rastFast(&cp[0], &cp[1], &cp[2], area, x0, x1, ya, yb, tex)
			wg.Done()
		}()
	}
	wg.Wait()
	return true
}

// spanSolveMin: from this bounding-box width on, a row's span is worked out
// from the edges rather than walked to (a few divisions a row, which only
// pay on wide triangles).
var spanSolveMin = 32

// solveSpan estimates the pixels [xs, xe) of the row from x0 to x1 that
// are inside the triangle, from the two weights a0, a1 at x0's centre and
// their steps along the row: each of a0, a1 and 1-a0-a1 must stay at least
// -slack. The caller settles the ends exactly.
func solveSpan(a0, a1, d0, d1, slack float64, x0, x1 int) (int, int) {
	n := float64(x1 - x0)
	lo, hi := 0.0, n
	for _, e := range [3][2]float64{{a0, d0}, {a1, d1}, {1 - a0 - a1, -d0 - d1}} {
		v, d := e[0], e[1]
		if d == 0 {
			if v < -slack {
				return x1, x1
			}
			continue
		}
		k := (-slack - v) / d // where v + d*k = -slack
		if d > 0 {
			lo = max(lo, math.Ceil(min(k, n)))
		} else {
			hi = min(hi, math.Floor(max(k, -1))+1)
		}
	}
	if hi <= lo {
		return x1, x1
	}
	return x0 + int(lo), x0 + int(hi)
}
