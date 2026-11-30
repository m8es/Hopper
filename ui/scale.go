package ui

import (
	"runtime"
	"sync"
	"unsafe"
)

// Screen scaling: rotation, three filters and a cached result so a still
// picture costs nothing to redraw.

const (
	FilterSharp    = 0 // crisp pixels at any size
	FilterSmooth   = 1 // plain bilinear
	FilterEnhanced = 2 // edge-smoothing upscale (up to 8x = 4K), then fit
	FilterPixel    = 3 // pixel perfect: whole-number enlargement, every pixel an exact square
)

func (c *Canvas) u32() []uint32 {
	return unsafe.Slice((*uint32)(unsafe.Pointer(&c.Pix[0])), c.W*c.H)
}

func parallel(n int, fn func(y0, y1 int)) {
	workers := runtime.NumCPU()
	if workers > 16 {
		workers = 16
	}
	if workers < 2 || n < 64 {
		fn(0, n)
		return
	}
	var wg sync.WaitGroup
	step := (n + workers - 1) / workers
	for y := 0; y < n; y += step {
		y1 := y + step
		if y1 > n {
			y1 = n
		}
		wg.Add(1)
		go func(a, b int) { defer wg.Done(); fn(a, b) }(y, y1)
	}
	wg.Wait()
}

// rotateRGBA converts an RGBA frame to canvas pixels, rotated clockwise by
// rot quarter turns. Returns the new buffer and its size.
func rotateRGBA(src []byte, w, h, rot int, dst []uint32) ([]uint32, int, int) {
	nw, nh := w, h
	if rot&1 != 0 {
		nw, nh = h, w
	}
	if cap(dst) < nw*nh {
		dst = make([]uint32, nw*nh)
	}
	dst = dst[:nw*nh]
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			s := src[(y*w+x)*4:]
			v := 0xFF000000 | uint32(s[0])<<16 | uint32(s[1])<<8 | uint32(s[2])
			var dx, dy int
			switch rot & 3 {
			case 0:
				dx, dy = x, y
			case 1:
				dx, dy = h-1-y, x
			case 2:
				dx, dy = w-1-x, h-1-y
			default:
				dx, dy = y, w-1-x
			}
			dst[dy*nw+dx] = v
		}
	}
	return dst, nw, nh
}

// scale2x doubles an image with the Scale2x/EPX edge rule: diagonal edges
// stay clean instead of turning into stair-steps or blur.
func scale2x(src []uint32, w, h int, dst []uint32) []uint32 {
	if cap(dst) < w*h*4 {
		dst = make([]uint32, w*h*4)
	}
	dst = dst[:w*h*4]
	parallel(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			up, dn := y-1, y+1
			if up < 0 {
				up = 0
			}
			if dn >= h {
				dn = h - 1
			}
			o0, o1 := dst[(2*y)*2*w:], dst[(2*y+1)*2*w:]
			for x := 0; x < w; x++ {
				l, r := x-1, x+1
				if l < 0 {
					l = 0
				}
				if r >= w {
					r = w - 1
				}
				p := src[y*w+x]
				a, b, c, d := src[up*w+x], src[y*w+r], src[y*w+l], src[dn*w+x]
				e0, e1, e2, e3 := p, p, p, p
				if c != b && a != d {
					if c == a {
						e0 = a
					}
					if a == b {
						e1 = b
					}
					if d == c {
						e2 = c
					}
					if b == d {
						e3 = d
					}
				}
				o0[2*x], o0[2*x+1], o1[2*x], o1[2*x+1] = e0, e1, e2, e3
			}
		}
	})
	return dst
}

// resample scales src into dst (dw x dh). sharp > 1 narrows the blend zone
// between source pixels so edges stay crisp at non-integer sizes.
func resample(src []uint32, sw, sh int, dst []uint32, dw, dh int, sharp float64) {
	if dw == sw && dh == sh {
		copy(dst, src)
		return
	}
	if sharp > 1 && dw%sw == 0 && dh%sh == 0 && dw/sw == dh/sh {
		k := dw / sw
		parallel(sh, func(y0, y1 int) {
			for y := y0; y < y1; y++ {
				row := dst[y*k*dw : y*k*dw+dw]
				for x := 0; x < sw; x++ {
					v := src[y*sw+x]
					for i := 0; i < k; i++ {
						row[x*k+i] = v
					}
				}
				for j := 1; j < k; j++ {
					copy(dst[(y*k+j)*dw:(y*k+j)*dw+dw], row)
				}
			}
		})
		return
	}
	// per-column source index and weight
	xi := make([]int32, dw)
	xw := make([]int32, dw)
	weight := func(f, scale float64) int32 {
		if sharp > 1 {
			f = (f-0.5)*scale + 0.5
			if f < 0 {
				f = 0
			} else if f > 1 {
				f = 1
			}
		}
		return int32(f * 256)
	}
	sx := float64(dw) / float64(sw)
	sy := float64(dh) / float64(sh)
	for i := 0; i < dw; i++ {
		fx := (float64(i)+0.5)/sx - 0.5
		if fx < 0 {
			fx = 0
		}
		x0 := int(fx)
		if x0 >= sw-1 {
			x0, fx = sw-1, float64(sw-1)
		}
		xi[i], xw[i] = int32(x0), weight(fx-float64(x0), sx)
	}
	parallel(dh, func(y0, y1 int) {
		for j := y0; j < y1; j++ {
			fy := (float64(j)+0.5)/sy - 0.5
			if fy < 0 {
				fy = 0
			}
			r0 := int(fy)
			if r0 >= sh-1 {
				r0, fy = sh-1, float64(sh-1)
			}
			wy := uint32(weight(fy-float64(r0), sy))
			r1 := r0 + 1
			if r1 >= sh {
				r1 = sh - 1
			}
			a, b := src[r0*sw:r0*sw+sw], src[r1*sw:r1*sw+sw]
			out := dst[j*dw : j*dw+dw]
			for i := range out {
				x0 := xi[i]
				x1 := x0 + 1
				if int(x1) >= sw {
					x1 = x0
				}
				wx := uint32(xw[i])
				p00, p01, p10, p11 := a[x0], a[x1], b[x0], b[x1]
				if p00 == p01 && p00 == p10 && p00 == p11 {
					out[i] = p00
					continue
				}
				// blend red/blue and green in two lanes
				rb0 := (p00&0xff00ff*(256-wx) + p01&0xff00ff*wx) >> 8 & 0xff00ff
				g0 := (p00&0x00ff00*(256-wx) + p01&0x00ff00*wx) >> 8 & 0x00ff00
				rb1 := (p10&0xff00ff*(256-wx) + p11&0xff00ff*wx) >> 8 & 0xff00ff
				g1 := (p10&0x00ff00*(256-wx) + p11&0x00ff00*wx) >> 8 & 0x00ff00
				rb := (rb0*(256-wy) + rb1*wy) >> 8 & 0xff00ff
				g := (g0*(256-wy) + g1*wy) >> 8 & 0x00ff00
				out[i] = 0xFF000000 | rb | g
			}
		}
	})
}

// scaler caches the last scaled screen.
type scaler struct {
	gen          uint64
	rot, filter  int
	dw, dh       int
	valid        bool
	rotBuf, a, b []uint32
	out          []uint32
	Passes       int // edge-smoothing doublings used for the last frame
}

// render returns the screen scaled to dw x dh, reusing the cached result when
// neither the picture nor the settings changed.
func (s *scaler) render(src []byte, w, h int, gen uint64, rot, filter, dw, dh int) []uint32 {
	if s.valid && s.gen == gen && s.rot == rot && s.filter == filter && s.dw == dw && s.dh == dh {
		return s.out
	}
	var rw, rh int
	s.rotBuf, rw, rh = rotateRGBA(src, w, h, rot, s.rotBuf)
	if cap(s.out) < dw*dh {
		s.out = make([]uint32, dw*dh)
	}
	s.out = s.out[:dw*dh]
	cur, cw, ch := s.rotBuf, rw, rh
	s.Passes = 0
	sharp := 0.0
	switch filter {
	case FilterPixel:
		if dw%cw == 0 && dh%ch == 0 {
			replicate(cur, cw, ch, s.out, dw/cw, dh/ch)
			s.gen, s.rot, s.filter, s.dw, s.dh, s.valid = gen, rot, filter, dw, dh, true
			return s.out
		}
		sharp = 2
	case FilterSharp:
		sharp = 2
	case FilterEnhanced:
		for s.Passes < 3 && cw < dw {
			if s.Passes%2 == 0 {
				s.a = scale2x(cur, cw, ch, s.a)
				cur = s.a
			} else {
				s.b = scale2x(cur, cw, ch, s.b)
				cur = s.b
			}
			cw, ch = cw*2, ch*2
			s.Passes++
		}
	}
	resample(cur, cw, ch, s.out, dw, dh, sharp)
	s.gen, s.rot, s.filter, s.dw, s.dh, s.valid = gen, rot, filter, dw, dh, true
	return s.out
}

// blit32 copies a prepared image onto the canvas.
func (c *Canvas) blit32(img []uint32, w, h, dx, dy int) {
	dst := c.u32()
	for y := 0; y < h; y++ {
		ty := dy + y
		if ty < 0 || ty >= c.H {
			continue
		}
		x0, x1 := 0, w
		if dx < 0 {
			x0 = -dx
		}
		if dx+x1 > c.W {
			x1 = c.W - dx
		}
		if x0 < x1 {
			copy(dst[ty*c.W+dx+x0:ty*c.W+dx+x1], img[y*w+x0:y*w+x1])
		}
	}
}

// replicate enlarges src by whole numbers kx, ky: each source pixel becomes an
// exact kx by ky block.
func replicate(src []uint32, w, h int, dst []uint32, kx, ky int) {
	dw := w * kx
	parallel(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			row := dst[y*ky*dw : (y*ky+1)*dw]
			s := src[y*w : (y+1)*w]
			for x, v := range s {
				for i := 0; i < kx; i++ {
					row[x*kx+i] = v
				}
			}
			for r := 1; r < ky; r++ {
				copy(dst[(y*ky+r)*dw:(y*ky+r+1)*dw], row)
			}
		}
	})
}
