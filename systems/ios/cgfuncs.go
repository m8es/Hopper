package ios

import (
	"bytes"
	"compress/flate"
	"io"
	"math"
)

func flateReader(b []byte) io.Reader { return flate.NewReader(bytes.NewReader(b)) }

// CG objects are host objects too, so CFRetain/CFRelease and -retain work
// on them alike.

type cgColorState struct{ rgba [4]float32 }

type gstate struct {
	ctm       Affine
	clip      Rect // in device pixels; zero size = none
	fill      [4]float32
	stroke    [4]float32
	lineWidth float32
	alpha     float32
	fontSize  float32
}

type cgContext struct {
	bm      *bitmap
	gs      gstate
	stack   []gstate
	path    [][]Point // subpaths, in device space
	cur     Point
	flipped bool  // UIKit contexts have the origin at the top left
	textPos Point // where CTLineDraw and CTRunDraw put a line's origin
}

type cgPath struct{ subs [][]Point }

type cgGradient struct {
	stops []float32
	cols  [][4]float32
}

func (m *Machine) newCGColor(c [4]float32) uint32 {
	o := m.objc
	p := o.alloc(o.hosts["__CGColor"].cls)
	o.state[p] = &cgColorState{c}
	return p
}

func cgColor(o *objcRuntime, p uint32) ([4]float32, bool) {
	if c, ok := o.state[p].(*cgColorState); ok {
		return c.rgba, true
	}
	if c, ok := o.state[p].(*uiColor); ok {
		return c.rgba, true
	}
	return [4]float32{}, false
}

func (m *Machine) newCGImage(bm *bitmap) uint32 {
	o := m.objc
	p := o.alloc(o.hosts["__CGImage"].cls)
	o.state[p] = &cgImage{bm: bm}
	return p
}

func (o *objcRuntime) imageBitmap(p uint32) *bitmap {
	switch s := o.state[p].(type) {
	case *cgImage:
		return s.bm
	case *uiImage:
		return o.imageBitmap(s.cg)
	}
	return nil
}

// cgImageOf gives the CGImage behind a UIImage (or the CGImage itself).
func (o *objcRuntime) cgImageOf(p uint32) uint32 {
	if s, ok := o.state[p].(*uiImage); ok {
		return s.cg
	}
	return p
}

func (m *Machine) newContext(bm *bitmap, flipped bool) uint32 {
	o := m.objc
	p := o.alloc(o.hosts["__CGContext"].cls)
	c := &cgContext{bm: bm, flipped: flipped, gs: gstate{ctm: identity, fill: [4]float32{0, 0, 0, 1}, stroke: [4]float32{0, 0, 0, 1}, lineWidth: 1, alpha: 1}}
	if !flipped {
		// Quartz: origin at the bottom left
		c.gs.ctm = Affine{A: 1, D: -1, TY: float32(bm.h)}
	}
	o.state[p] = c
	return p
}

func (o *objcRuntime) ctx(p uint32) *cgContext {
	c, _ := o.state[p].(*cgContext)
	if c == nil {
		return &cgContext{bm: newBitmap(1, 1), gs: gstate{ctm: identity, alpha: 1}}
	}
	return c
}

// flush copies a context made over guest memory back to it.
func (m *Machine) flushContext(c *cgContext) {
	b := c.bm
	if b.guest == 0 {
		return
	}
	if b.one != 0 {
		for y := 0; y < b.h; y++ {
			row := m.bytes(b.guest+uint32(y*b.stride), uint32(b.w))
			if row == nil {
				return
			}
			src := b.pix[y*b.w*4 : (y+1)*b.w*4]
			for x := range row {
				if b.one == 1 {
					row[x] = src[x*4+3]
				} else {
					row[x] = byte((299*int(src[x*4]) + 587*int(src[x*4+1]) + 114*int(src[x*4+2])) / 1000)
				}
			}
		}
		return
	}
	for y := 0; y < b.h; y++ {
		row := m.bytes(b.guest+uint32(y*b.stride), uint32(b.w*4))
		if row == nil {
			return
		}
		src := b.pix[y*b.w*4 : (y+1)*b.w*4]
		if b.bgra {
			for x := 0; x < b.w; x++ {
				row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = src[x*4+2], src[x*4+1], src[x*4], src[x*4+3]
			}
		} else {
			copy(row, src)
		}
	}
}

func (m *Machine) loadContext(c *cgContext) {
	b := c.bm
	if b.guest == 0 {
		return
	}
	if b.one != 0 {
		for y := 0; y < b.h; y++ {
			row := m.bytes(b.guest+uint32(y*b.stride), uint32(b.w))
			if row == nil {
				return
			}
			dst := b.pix[y*b.w*4 : (y+1)*b.w*4]
			for x, v := range row {
				if b.one == 1 {
					dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = 0, 0, 0, v
				} else {
					dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = v, v, v, 255
				}
			}
		}
		return
	}
	for y := 0; y < b.h; y++ {
		row := m.bytes(b.guest+uint32(y*b.stride), uint32(b.w*4))
		if row == nil {
			return
		}
		dst := b.pix[y*b.w*4 : (y+1)*b.w*4]
		if b.bgra {
			for x := 0; x < b.w; x++ {
				dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = row[x*4+2], row[x*4+1], row[x*4], row[x*4+3]
			}
		} else {
			copy(dst, row)
		}
	}
}

func registerCG(m *Machine) {
	o := m.objc
	for _, n := range []string{"__CGColor", "__CGColorSpace", "__CGContext", "__CGImage", "__CGPath", "__CGGradient", "__CGDataProvider"} {
		o.defineHost(n, "NSObject", 4)
	}
	reg := m.Register
	retain := func(m *Machine) { m.Ret(o.retain(m.Arg(0))) }
	release := func(m *Machine) { o.release(m.Arg(0)) }
	reg("_CFRetain", retain)
	reg("_CFRelease", release)
	for _, n := range []string{"_CGColorRelease", "_CGColorSpaceRelease", "_CGContextRelease", "_CGImageRelease",
		"_CGPathRelease", "_CGGradientRelease", "_CGDataProviderRelease"} {
		reg(n, release)
	}
	for _, n := range []string{"_CGColorRetain", "_CGImageRetain", "_CGContextRetain", "_CGPathRetain"} {
		reg(n, retain)
	}
	space := func(m *Machine) {
		p := o.alloc(o.hosts["__CGColorSpace"].cls)
		m.Ret(p)
	}
	reg("_CGColorSpaceCreateDeviceRGB", space)
	reg("_CGColorSpaceCreateDeviceGray", space)
	reg("_CGColorSpaceGetModel", func(m *Machine) { m.Ret(1) })
	reg("_CGColorCreate", func(m *Machine) {
		comp := m.Arg(1)
		m.Ret(m.newCGColor([4]float32{m.f32at(comp), m.f32at(comp + 4), m.f32at(comp + 8), m.f32at(comp + 12)}))
	})
	reg("_CGColorGetComponents", func(m *Machine) {
		c, _ := cgColor(o, m.Arg(0))
		p := m.malloc(16)
		for i := 0; i < 4; i++ {
			m.setF32(p+uint32(i)*4, c[i])
		}
		o.autorelease(o.newData(nil, false)) // keep the pool busy; the block leaks by design (small)
		m.Ret(p)
	})
	reg("_CGColorGetNumberOfComponents", func(m *Machine) { m.Ret(4) })
	reg("_CGColorGetColorSpace", space)
	// geometry
	reg("_CGRectContainsPoint", func(m *Machine) { m.Ret(b2w(m.argRect(0).std().contains(m.argPoint(4)))) })
	reg("_CGRectIntersectsRect", func(m *Machine) {
		r := m.argRect(0).intersect(m.argRect(4))
		m.Ret(b2w(!math.IsInf(float64(r.X), 1)))
	})
	reg("_CGRectContainsRect", func(m *Machine) {
		a, b := m.argRect(0).std(), m.argRect(4).std()
		m.Ret(b2w(b.X >= a.X && b.Y >= a.Y && b.X+b.W <= a.X+a.W && b.Y+b.H <= a.Y+a.H))
	})
	reg("_CGRectEqualToRect", func(m *Machine) { m.Ret(b2w(m.argRect(0) == m.argRect(4))) })
	reg("_CGRectIsEmpty", func(m *Machine) { r := m.argRect(0); m.Ret(b2w(r.W == 0 || r.H == 0)) })
	reg("_CGRectIsNull", func(m *Machine) { m.Ret(b2w(math.IsInf(float64(m.ArgF(0)), 1))) })
	get := func(f func(r Rect) float32) HostFunc { return func(m *Machine) { m.RetF(f(m.argRect(0).std())) } }
	reg("_CGRectGetMinX", get(func(r Rect) float32 { return r.X }))
	reg("_CGRectGetMinY", get(func(r Rect) float32 { return r.Y }))
	reg("_CGRectGetMaxX", get(func(r Rect) float32 { return r.X + r.W }))
	reg("_CGRectGetMaxY", get(func(r Rect) float32 { return r.Y + r.H }))
	reg("_CGRectGetMidX", get(func(r Rect) float32 { return r.X + r.W/2 }))
	reg("_CGRectGetMidY", get(func(r Rect) float32 { return r.Y + r.H/2 }))
	reg("_CGRectGetWidth", get(func(r Rect) float32 { return r.W }))
	reg("_CGRectGetHeight", get(func(r Rect) float32 { return r.H }))
	// struct results: r0 is the buffer, arguments follow
	sret := func(f func(m *Machine) []float32) HostFunc {
		return func(m *Machine) {
			buf := m.Arg(0)
			c := m.CPU
			saved := c.R
			// shift arguments down by one word
			c.R[0], c.R[1], c.R[2] = c.R[1], c.R[2], c.R[3]
			c.R[3] = m.r32(c.R[13])
			c.R[13] += 4
			vals := f(m)
			c.R = saved
			for i, v := range vals {
				m.setF32(buf+uint32(i)*4, v)
			}
		}
	}
	rectF := func(r Rect) []float32 { return []float32{r.X, r.Y, r.W, r.H} }
	affF := func(t Affine) []float32 { return []float32{t.A, t.B, t.C, t.D, t.TX, t.TY} }
	reg("_CGRectInset", sret(func(m *Machine) []float32 {
		r := m.argRect(0).std()
		dx, dy := m.ArgF(4), m.ArgF(5)
		return rectF(Rect{r.X + dx, r.Y + dy, r.W - 2*dx, r.H - 2*dy})
	}))
	reg("_CGRectOffset", sret(func(m *Machine) []float32 {
		r := m.argRect(0)
		return rectF(Rect{r.X + m.ArgF(4), r.Y + m.ArgF(5), r.W, r.H})
	}))
	reg("_CGRectUnion", sret(func(m *Machine) []float32 { return rectF(m.argRect(0).union(m.argRect(4))) }))
	reg("_CGRectIntersection", sret(func(m *Machine) []float32 { return rectF(m.argRect(0).intersect(m.argRect(4))) }))
	reg("_CGRectStandardize", sret(func(m *Machine) []float32 { return rectF(m.argRect(0).std()) }))
	reg("_CGRectIntegral", sret(func(m *Machine) []float32 {
		r := m.argRect(0).std()
		x0, y0 := float32(math.Floor(float64(r.X))), float32(math.Floor(float64(r.Y)))
		x1, y1 := float32(math.Ceil(float64(r.X+r.W))), float32(math.Ceil(float64(r.Y+r.H)))
		return rectF(Rect{x0, y0, x1 - x0, y1 - y0})
	}))
	reg("_CGRectApplyAffineTransform", sret(func(m *Machine) []float32 {
		r, t := m.argRect(0), m.argAffine(4)
		ps := []Point{t.apply(Point{r.X, r.Y}), t.apply(Point{r.X + r.W, r.Y}), t.apply(Point{r.X, r.Y + r.H}), t.apply(Point{r.X + r.W, r.Y + r.H})}
		x0, y0, x1, y1 := ps[0].X, ps[0].Y, ps[0].X, ps[0].Y
		for _, p := range ps[1:] {
			x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
		}
		return rectF(Rect{x0, y0, x1 - x0, y1 - y0})
	}))
	reg("_CGRectDivide", func(m *Machine) {
		r := m.argRect(0).std()
		slice, rem := m.Arg(4), m.Arg(5)
		amt := m.ArgF(6)
		edge := m.Arg(7)
		var a, b Rect
		switch edge {
		case 0: // min x
			a, b = Rect{r.X, r.Y, amt, r.H}, Rect{r.X + amt, r.Y, r.W - amt, r.H}
		case 1: // min y
			a, b = Rect{r.X, r.Y, r.W, amt}, Rect{r.X, r.Y + amt, r.W, r.H - amt}
		case 2: // max x
			a, b = Rect{r.X + r.W - amt, r.Y, amt, r.H}, Rect{r.X, r.Y, r.W - amt, r.H}
		default:
			a, b = Rect{r.X, r.Y + r.H - amt, r.W, amt}, Rect{r.X, r.Y, r.W, r.H - amt}
		}
		for i, v := range rectF(a) {
			m.setF32(slice+uint32(i)*4, v)
		}
		for i, v := range rectF(b) {
			m.setF32(rem+uint32(i)*4, v)
		}
	})
	reg("_CGAffineTransformMakeRotation", sret(func(m *Machine) []float32 {
		a := float64(m.ArgF(0))
		c, s := float32(math.Cos(a)), float32(math.Sin(a))
		return affF(Affine{A: c, B: s, C: -s, D: c})
	}))
	reg("_CGAffineTransformMakeScale", sret(func(m *Machine) []float32 { return affF(Affine{A: m.ArgF(0), D: m.ArgF(1)}) }))
	reg("_CGAffineTransformMakeTranslation", sret(func(m *Machine) []float32 {
		return affF(Affine{A: 1, D: 1, TX: m.ArgF(0), TY: m.ArgF(1)})
	}))
	reg("_CGAffineTransformConcat", sret(func(m *Machine) []float32 { return affF(m.argAffine(0).concat(m.argAffine(6))) }))
	reg("_CGAffineTransformInvert", sret(func(m *Machine) []float32 { return affF(m.argAffine(0).invert()) }))
	reg("_CGAffineTransformRotate", sret(func(m *Machine) []float32 {
		a := float64(m.ArgF(6))
		c, s := float32(math.Cos(a)), float32(math.Sin(a))
		return affF(Affine{A: c, B: s, C: -s, D: c}.concat(m.argAffine(0)))
	}))
	reg("_CGAffineTransformScale", sret(func(m *Machine) []float32 {
		return affF(Affine{A: m.ArgF(6), D: m.ArgF(7)}.concat(m.argAffine(0)))
	}))
	reg("_CGAffineTransformTranslate", sret(func(m *Machine) []float32 {
		return affF(Affine{A: 1, D: 1, TX: m.ArgF(6), TY: m.ArgF(7)}.concat(m.argAffine(0)))
	}))
	reg("_CGAffineTransformIsIdentity", func(m *Machine) { m.Ret(b2w(m.argAffine(0) == identity)) })
	reg("_CGPointApplyAffineTransform", func(m *Machine) {
		// an 8-byte struct: returned through r0's buffer
		buf := m.Arg(0)
		p := Point{m.ArgF(1), m.ArgF(2)}
		t := Affine{m.ArgF(3), m.ArgF(4), m.ArgF(5), m.ArgF(6), m.ArgF(7), m.ArgF(8)}
		q := t.apply(p)
		m.setF32(buf, q.X)
		m.setF32(buf+4, q.Y)
	})
	floats := func(fs ...float32) func(m *Machine) uint32 {
		return func(m *Machine) uint32 {
			p := m.malloc(uint32(len(fs)) * 4)
			for i, f := range fs {
				m.setF32(p+uint32(i)*4, f)
			}
			return p
		}
	}
	dataSymbols["_CGAffineTransformIdentity"] = floats(1, 0, 0, 1, 0, 0)
	dataSymbols["_CATransform3DIdentity"] = floats(1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1)
	dataSymbols["_CGRectZero"] = floats(0, 0, 0, 0)
	dataSymbols["_CGPointZero"] = floats(0, 0)
	dataSymbols["_CGSizeZero"] = floats(0, 0)
	dataSymbols["_UIEdgeInsetsZero"] = floats(0, 0, 0, 0)
	dataSymbols["_CGRectNull"] = floats(float32(math.Inf(1)), float32(math.Inf(1)), 0, 0)

	// ---- images ----
	reg("_CGImageGetWidth", func(m *Machine) {
		if b := o.imageBitmap(m.Arg(0)); b != nil {
			m.Ret(uint32(b.w))
			return
		}
		m.Ret(0)
	})
	reg("_CGImageGetHeight", func(m *Machine) {
		if b := o.imageBitmap(m.Arg(0)); b != nil {
			m.Ret(uint32(b.h))
			return
		}
		m.Ret(0)
	})
	reg("_CGImageGetBitsPerComponent", func(m *Machine) { m.Ret(8) })
	reg("_CGImageGetBitsPerPixel", func(m *Machine) { m.Ret(32) })
	reg("_CGImageGetBytesPerRow", func(m *Machine) {
		if b := o.imageBitmap(m.Arg(0)); b != nil {
			m.Ret(uint32(b.w * 4))
			return
		}
		m.Ret(0)
	})
	reg("_CGImageGetAlphaInfo", func(m *Machine) { m.Ret(1) }) // premultiplied last
	reg("_CGImageGetBitmapInfo", func(m *Machine) { m.Ret(1) })
	reg("_CGImageGetColorSpace", space)
	reg("_CGImageCreateWithImageInRect", func(m *Machine) {
		src := o.imageBitmap(m.Arg(0))
		r := m.argRect(1).std()
		if src == nil {
			m.Ret(0)
			return
		}
		x0, y0 := max(0, int(r.X)), max(0, int(r.Y))
		x1, y1 := min(src.w, int(r.X+r.W)), min(src.h, int(r.Y+r.H))
		if x1 <= x0 || y1 <= y0 {
			m.Ret(0)
			return
		}
		bm := newBitmap(x1-x0, y1-y0)
		for y := y0; y < y1; y++ {
			copy(bm.pix[(y-y0)*bm.w*4:], src.pix[(y*src.w+x0)*4:(y*src.w+x1)*4])
		}
		m.Ret(m.newCGImage(bm))
	})
	reg("_CGDataProviderCreateWithURL", func(m *Machine) {
		p := o.alloc(o.hosts["__CGDataProvider"].cls)
		b, err := m.readGuestFile(o.urlPath(m.Arg(0)))
		if err != nil {
			m.Ret(0)
			return
		}
		o.state[p] = b
		m.Ret(p)
	})
	reg("_CGDataProviderCreateWithCFData", func(m *Machine) {
		p := o.alloc(o.hosts["__CGDataProvider"].cls)
		o.state[p] = append([]byte(nil), o.dataBytes(m.Arg(0))...)
		m.Ret(p)
	})
	reg("_CGDataProviderCreateWithData", func(m *Machine) {
		info, data, n, done := m.Arg(0), m.Arg(1), m.Arg(2), m.Arg(3)
		p := o.alloc(o.hosts["__CGDataProvider"].cls)
		o.state[p] = append([]byte(nil), m.bytes(data, n)...)
		if done != 0 {
			m.Call(done, info, data, n) // copied: the app may free it now
		}
		m.Ret(p)
	})
	reg("_CGDataProviderCopyData", func(m *Machine) {
		b, _ := o.state[m.Arg(0)].([]byte)
		m.Ret(o.newData(append([]byte(nil), b...), false))
	})
	// CGImageCreate(width, height, bitsPerComponent, bitsPerPixel, bytesPerRow,
	// space, bitmapInfo, provider, decode, interpolate, intent): raw pixels
	reg("_CGImageCreate", func(m *Machine) {
		w, h, bpc, bpp, row, info := int(m.Arg(0)), int(m.Arg(1)), int(m.Arg(2)), int(m.Arg(3)), int(m.Arg(4)), m.Arg(6)
		src, _ := o.state[m.Arg(7)].([]byte)
		if w <= 0 || h <= 0 || bpc != 8 || w > 8192 || h > 8192 {
			m.Ret(0)
			return
		}
		bm := newBitmap(w, h)
		alpha := info & 0x1f
		little := info&0x7000 == 0x2000
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				o0 := y*row + x*bpp/8
				var r, g, b, a byte = 0, 0, 0, 255
				switch bpp {
				case 32:
					if o0+4 > len(src) {
						continue
					}
					px := [4]byte{src[o0], src[o0+1], src[o0+2], src[o0+3]}
					if little {
						px = [4]byte{px[3], px[2], px[1], px[0]}
					}
					switch alpha {
					case 1, 3: // alpha last
						r, g, b, a = px[0], px[1], px[2], px[3]
					case 2, 4: // alpha first
						a, r, g, b = px[0], px[1], px[2], px[3]
					case 5: // skip last
						r, g, b = px[0], px[1], px[2]
					case 6: // skip first
						r, g, b = px[1], px[2], px[3]
					default:
						r, g, b = px[0], px[1], px[2]
					}
					if alpha == 3 || alpha == 4 { // not premultiplied
						r, g, b = byte(int(r)*int(a)/255), byte(int(g)*int(a)/255), byte(int(b)*int(a)/255)
					}
				case 24:
					if o0+3 > len(src) {
						continue
					}
					r, g, b = src[o0], src[o0+1], src[o0+2]
				case 8:
					if o0 >= len(src) {
						continue
					}
					if alpha == 7 {
						a = src[o0]
					} else {
						r, g, b = src[o0], src[o0], src[o0]
					}
				case 16:
					if o0+2 > len(src) {
						continue
					}
					if alpha == 0 { // grey + alpha? take 5-6-5 RGB
						v := uint16(src[o0]) | uint16(src[o0+1])<<8
						r, g, b = byte(v>>11<<3), byte(v>>5&63<<2), byte(v&31<<3)
					} else {
						r, g, b, a = src[o0], src[o0], src[o0], src[o0+1]
					}
				}
				i := (y*w + x) * 4
				bm.pix[i], bm.pix[i+1], bm.pix[i+2], bm.pix[i+3] = r, g, b, a
			}
		}
		m.Ret(m.newCGImage(bm))
	})
	fromProvider := func(m *Machine) {
		b, _ := o.state[m.Arg(0)].([]byte)
		bm, err := decodeImage(b)
		if err != nil {
			m.Ret(0)
			return
		}
		m.Ret(m.newCGImage(bm))
	}
	reg("_CGImageCreateWithPNGDataProvider", fromProvider)
	reg("_CGImageCreateWithJPEGDataProvider", fromProvider)

	// ---- contexts ----
	reg("_CGBitmapContextCreate", func(m *Machine) {
		data, w, h, bpc, row, info := m.Arg(0), int(m.Arg(1)), int(m.Arg(2)), m.Arg(3), int(m.Arg(4)), m.Arg(6)
		if bpc != 8 || w <= 0 || h <= 0 {
			if bpc != 8 {
				m.Log("ios: CGBitmapContextCreate with %d bits per component isn't supported", bpc)
			}
			m.Ret(0)
			return
		}
		// one byte per pixel: alpha-only (kCGImageAlphaOnly, or no colour
		// space) or grey
		one := 0
		if info&0x1f == 7 || m.Arg(5) == 0 && data != 0 {
			one = 1
		} else if row >= w && row < w*2 && data != 0 {
			one = 2
		}
		if one == 0 && row < w*4 {
			row = w * 4
		}
		if one != 0 && row < w {
			row = w
		}
		bm := newBitmap(w, h)
		if data != 0 {
			bm.guest, bm.stride = data, row
			bm.bgra = info&0x7000 == 0x2000 // kCGBitmapByteOrder32Little
			bm.one = one
		}
		p := m.newContext(bm, false)
		if data != 0 {
			m.loadContext(o.ctx(p))
		}
		m.Ret(p)
	})
	reg("_CGBitmapContextCreateImage", func(m *Machine) {
		c := o.ctx(m.Arg(0))
		bm := newBitmap(c.bm.w, c.bm.h)
		copy(bm.pix, c.bm.pix)
		m.Ret(m.newCGImage(bm))
	})
	reg("_CGBitmapContextGetData", func(m *Machine) {
		c := o.ctx(m.Arg(0))
		m.flushContext(c)
		m.Ret(c.bm.guest)
	})
	reg("_CGBitmapContextGetWidth", func(m *Machine) { m.Ret(uint32(o.ctx(m.Arg(0)).bm.w)) })
	reg("_CGBitmapContextGetHeight", func(m *Machine) { m.Ret(uint32(o.ctx(m.Arg(0)).bm.h)) })
	reg("_CGBitmapContextGetColorSpace", space)
	cx := func(f func(m *Machine, c *cgContext)) HostFunc {
		return func(m *Machine) {
			c := o.ctx(m.Arg(0))
			f(m, c)
			m.flushContext(c)
		}
	}
	reg("_CGContextSaveGState", cx(func(m *Machine, c *cgContext) { c.stack = append(c.stack, c.gs) }))
	reg("_CGContextRestoreGState", cx(func(m *Machine, c *cgContext) {
		if n := len(c.stack); n > 0 {
			c.gs = c.stack[n-1]
			c.stack = c.stack[:n-1]
		}
	}))
	pre := func(c *cgContext, t Affine) { c.gs.ctm = t.concat(c.gs.ctm) }
	reg("_CGContextTranslateCTM", cx(func(m *Machine, c *cgContext) { pre(c, Affine{A: 1, D: 1, TX: m.ArgF(1), TY: m.ArgF(2)}) }))
	reg("_CGContextScaleCTM", cx(func(m *Machine, c *cgContext) { pre(c, Affine{A: m.ArgF(1), D: m.ArgF(2)}) }))
	reg("_CGContextRotateCTM", cx(func(m *Machine, c *cgContext) {
		a := float64(m.ArgF(1))
		cs, sn := float32(math.Cos(a)), float32(math.Sin(a))
		pre(c, Affine{A: cs, B: sn, C: -sn, D: cs})
	}))
	reg("_CGContextConcatCTM", cx(func(m *Machine, c *cgContext) { pre(c, m.argAffine(1)) }))
	reg("_CGContextGetCTM", func(m *Machine) {
		buf := m.Arg(0)
		t := o.ctx(m.Arg(1)).gs.ctm
		for i, v := range []float32{t.A, t.B, t.C, t.D, t.TX, t.TY} {
			m.setF32(buf+uint32(i)*4, v)
		}
	})
	setRGB := func(stroke bool) HostFunc {
		return cx(func(m *Machine, c *cgContext) {
			col := [4]float32{m.ArgF(1), m.ArgF(2), m.ArgF(3), m.ArgF(4)}
			if stroke {
				c.gs.stroke = col
			} else {
				c.gs.fill = col
			}
		})
	}
	reg("_CGContextSetRGBFillColor", setRGB(false))
	reg("_CGContextSetRGBStrokeColor", setRGB(true))
	reg("_CGContextSetGrayFillColor", cx(func(m *Machine, c *cgContext) {
		g := m.ArgF(1)
		c.gs.fill = [4]float32{g, g, g, m.ArgF(2)}
	}))
	reg("_CGContextSetGrayStrokeColor", cx(func(m *Machine, c *cgContext) {
		g := m.ArgF(1)
		c.gs.stroke = [4]float32{g, g, g, m.ArgF(2)}
	}))
	compArr := func(p uint32) [4]float32 {
		return [4]float32{m.f32at(p), m.f32at(p + 4), m.f32at(p + 8), m.f32at(p + 12)}
	}
	reg("_CGContextSetFillColor", cx(func(m *Machine, c *cgContext) { c.gs.fill = compArr(m.Arg(1)) }))
	reg("_CGContextSetStrokeColor", cx(func(m *Machine, c *cgContext) { c.gs.stroke = compArr(m.Arg(1)) }))
	reg("_CGContextSetFillColorWithColor", cx(func(m *Machine, c *cgContext) { c.gs.fill, _ = cgColor(o, m.Arg(1)) }))
	reg("_CGContextSetStrokeColorWithColor", cx(func(m *Machine, c *cgContext) { c.gs.stroke, _ = cgColor(o, m.Arg(1)) }))
	reg("_CGContextSetAlpha", cx(func(m *Machine, c *cgContext) { c.gs.alpha = m.ArgF(1) }))
	reg("_CGContextSetLineWidth", cx(func(m *Machine, c *cgContext) { c.gs.lineWidth = m.ArgF(1) }))
	for _, n := range []string{"_CGContextSetBlendMode", "_CGContextSetFlatness", "_CGContextSetInterpolationQuality",
		"_CGContextSetLineCap", "_CGContextSetLineDash", "_CGContextSetLineJoin", "_CGContextSetShadowWithColor",
		"_CGContextSetShadow", "_CGContextSetShouldAntialias", "_CGContextSetStrokeColorSpace", "_CGContextSetFillColorSpace",
		"_CGContextSetTextDrawingMode", "_CGContextSetTextMatrix", "_CGContextSetAllowsAntialiasing",
		"_CGContextBeginTransparencyLayer", "_CGContextEndTransparencyLayer", "_CGContextSetMiterLimit", "_CGContextFlush",
		"_CGContextSetCharacterSpacing", "_CGContextSetFont", "_CGContextSetFontSize"} {
		reg(n, func(m *Machine) {})
	}
	reg("_CGContextSelectFont", cx(func(m *Machine, c *cgContext) { c.gs.fontSize = m.ArgF(2) }))
	reg("_CGContextSetTextPosition", cx(func(m *Machine, c *cgContext) { c.textPos = Point{m.ArgF(1), m.ArgF(2)} }))
	reg("_CGContextGetTextPosition", func(m *Machine) { // CGPoint through the buffer in r0
		buf := m.Arg(0)
		var p Point
		if c := o.ctx(m.Arg(1)); c != nil {
			p = c.textPos
		}
		m.setF32(buf, p.X)
		m.setF32(buf+4, p.Y)
	})
	deviceClip := func(c *cgContext, r Rect) Rect {
		t := c.gs.ctm
		a, b := t.apply(Point{r.X, r.Y}), t.apply(Point{r.X + r.W, r.Y + r.H})
		return Rect{min(a.X, b.X), min(a.Y, b.Y), float32(math.Abs(float64(b.X - a.X))), float32(math.Abs(float64(b.Y - a.Y)))}
	}
	reg("_CGContextClipToRect", cx(func(m *Machine, c *cgContext) {
		r := deviceClip(c, m.argRect(1).std())
		if c.gs.clip.W > 0 || c.gs.clip.H > 0 {
			r = r.intersect(c.gs.clip)
			if math.IsInf(float64(r.X), 1) {
				r = Rect{0, 0, 0.0001, 0.0001}
			}
		}
		c.gs.clip = r
	}))
	reg("_CGContextGetClipBoundingBox", func(m *Machine) {
		buf := m.Arg(0)
		c := o.ctx(m.Arg(1))
		r := c.gs.clip
		if r.W == 0 && r.H == 0 {
			r = Rect{0, 0, float32(c.bm.w), float32(c.bm.h)}
		}
		inv := c.gs.ctm.invert()
		a, b := inv.apply(Point{r.X, r.Y}), inv.apply(Point{r.X + r.W, r.Y + r.H})
		out := Rect{a.X, a.Y, b.X - a.X, b.Y - a.Y}.std()
		for i, v := range rectF(out) {
			m.setF32(buf+uint32(i)*4, v)
		}
	})
	reg("_CGContextClip", cx(func(m *Machine, c *cgContext) {
		// clip to the path's bounds (a fair stand-in for rectangles)
		if r, ok := pathBounds(c.path); ok {
			c.gs.clip = r
		}
		c.path = nil
	}))
	reg("_CGContextEOClip", m.importFn("_CGContextClip"))
	reg("_CGContextClipToMask", func(m *Machine) {})
	reg("_CGContextFillRect", cx(func(m *Machine, c *cgContext) {
		col := c.gs.fill
		col[3] *= c.gs.alpha
		fillRect(c.bm, m.argRect(1).std(), c.gs.ctm, col, c.gs.clip)
	}))
	reg("_CGContextFillRects", cx(func(m *Machine, c *cgContext) {
		col := c.gs.fill
		col[3] *= c.gs.alpha
		for i := uint32(0); i < m.Arg(2); i++ {
			fillRect(c.bm, m.readRect(m.Arg(1)+i*16).std(), c.gs.ctm, col, c.gs.clip)
		}
	}))
	reg("_CGContextClearRect", cx(func(m *Machine, c *cgContext) {
		r := deviceClip(c, m.argRect(1).std())
		for y := max(0, int(r.Y)); y < min(c.bm.h, int(math.Ceil(float64(r.Y+r.H)))); y++ {
			for x := max(0, int(r.X)); x < min(c.bm.w, int(math.Ceil(float64(r.X+r.W)))); x++ {
				copy(c.bm.pix[(y*c.bm.w+x)*4:], []byte{0, 0, 0, 0})
			}
		}
	}))
	reg("_CGContextStrokeRect", cx(func(m *Machine, c *cgContext) {
		r := m.argRect(1).std()
		c.path = [][]Point{rectPath(c, r)}
		strokePath(c)
	}))
	reg("_CGContextDrawImage", cx(func(m *Machine, c *cgContext) {
		r := m.argRect(1).std()
		src := o.imageBitmap(m.Arg(5))
		if src == nil {
			return
		}
		// the image fills r; Quartz draws images upright in its own space
		t := Affine{A: r.W / float32(src.w), D: -r.H / float32(src.h), TX: r.X, TY: r.Y + r.H}.concat(c.gs.ctm)
		drawBitmap(c.bm, src, t, c.gs.alpha, c.gs.clip)
	}))
	// paths
	add := func(c *cgContext, p Point) {
		d := c.gs.ctm.apply(p)
		if len(c.path) == 0 {
			c.path = append(c.path, []Point{d})
		} else {
			c.path[len(c.path)-1] = append(c.path[len(c.path)-1], d)
		}
		c.cur = p
	}
	reg("_CGContextBeginPath", cx(func(m *Machine, c *cgContext) { c.path = nil }))
	reg("_CGContextMoveToPoint", cx(func(m *Machine, c *cgContext) {
		c.path = append(c.path, []Point{c.gs.ctm.apply(m.argPoint(1))})
		c.cur = m.argPoint(1)
	}))
	reg("_CGContextAddLineToPoint", cx(func(m *Machine, c *cgContext) { add(c, m.argPoint(1)) }))
	reg("_CGContextAddLines", cx(func(m *Machine, c *cgContext) {
		for i := uint32(0); i < m.Arg(2); i++ {
			p := Point{m.f32at(m.Arg(1) + i*8), m.f32at(m.Arg(1) + i*8 + 4)}
			if i == 0 {
				c.path = append(c.path, []Point{c.gs.ctm.apply(p)})
				c.cur = p
			} else {
				add(c, p)
			}
		}
	}))
	reg("_CGContextAddRect", cx(func(m *Machine, c *cgContext) { c.path = append(c.path, rectPath(c, m.argRect(1).std())) }))
	reg("_CGContextAddArc", cx(func(m *Machine, c *cgContext) {
		cxp, cyp, r := m.ArgF(1), m.ArgF(2), m.ArgF(3)
		a0, a1 := float64(m.Arg(4)), float64(0)
		a0, a1 = float64(m.ArgF(4)), float64(m.ArgF(5))
		cw := m.Arg(6) != 0
		if cw && a1 > a0 {
			a1 -= 2 * math.Pi
		} else if !cw && a1 < a0 {
			a1 += 2 * math.Pi
		}
		n := 32
		for i := 0; i <= n; i++ {
			a := a0 + (a1-a0)*float64(i)/float64(n)
			p := Point{cxp + r*float32(math.Cos(a)), cyp + r*float32(math.Sin(a))}
			if i == 0 && (len(c.path) == 0) {
				c.path = append(c.path, []Point{c.gs.ctm.apply(p)})
				c.cur = p
			} else {
				add(c, p)
			}
		}
	}))
	reg("_CGContextAddArcToPoint", cx(func(m *Machine, c *cgContext) {
		for _, p := range arcToPoints(c.cur, m.argPoint(1), m.argPoint(3), m.ArgF(5)) {
			add(c, p)
		}
	}))
	reg("_CGContextAddCurveToPoint", cx(func(m *Machine, c *cgContext) {
		p0, p1, p2, p3 := c.cur, m.argPoint(1), m.argPoint(3), m.argPoint(5)
		for i := 1; i <= 16; i++ {
			t := float32(i) / 16
			u := 1 - t
			add(c, Point{u*u*u*p0.X + 3*u*u*t*p1.X + 3*u*t*t*p2.X + t*t*t*p3.X, u*u*u*p0.Y + 3*u*u*t*p1.Y + 3*u*t*t*p2.Y + t*t*t*p3.Y})
		}
	}))
	reg("_CGContextAddQuadCurveToPoint", cx(func(m *Machine, c *cgContext) {
		p0, p1, p2 := c.cur, m.argPoint(1), m.argPoint(3)
		for i := 1; i <= 12; i++ {
			t := float32(i) / 12
			u := 1 - t
			add(c, Point{u*u*p0.X + 2*u*t*p1.X + t*t*p2.X, u*u*p0.Y + 2*u*t*p1.Y + t*t*p2.Y})
		}
	}))
	reg("_CGContextClosePath", cx(func(m *Machine, c *cgContext) {
		if n := len(c.path); n > 0 && len(c.path[n-1]) > 0 {
			c.path[n-1] = append(c.path[n-1], c.path[n-1][0])
		}
	}))
	reg("_CGContextAddPath", cx(func(m *Machine, c *cgContext) {
		if p, ok := o.state[m.Arg(1)].(*cgPath); ok {
			for _, s := range p.subs {
				var d []Point
				for _, q := range s {
					d = append(d, c.gs.ctm.apply(q))
				}
				c.path = append(c.path, d)
			}
		}
	}))
	reg("_CGContextAddEllipseInRect", cx(func(m *Machine, c *cgContext) { c.path = append(c.path, ellipsePath(c, m.argRect(1).std())) }))
	reg("_CGContextFillPath", cx(func(m *Machine, c *cgContext) { fillPath(c, false); c.path = nil }))
	reg("_CGContextEOFillPath", cx(func(m *Machine, c *cgContext) { fillPath(c, true); c.path = nil }))
	reg("_CGContextStrokePath", cx(func(m *Machine, c *cgContext) { strokePath(c); c.path = nil }))
	reg("_CGContextDrawPath", cx(func(m *Machine, c *cgContext) {
		mode := m.Arg(1) // fill, eofill, stroke, fillstroke, eofillstroke
		if mode != 2 {
			fillPath(c, mode == 1 || mode == 4)
		}
		if mode >= 2 {
			strokePath(c)
		}
		c.path = nil
	}))
	reg("_CGContextReplacePathWithStrokedPath", func(m *Machine) {})
	reg("_CGContextFillEllipseInRect", cx(func(m *Machine, c *cgContext) {
		c.path = [][]Point{ellipsePath(c, m.argRect(1).std())}
		fillPath(c, false)
		c.path = nil
	}))
	reg("_CGContextStrokeEllipseInRect", cx(func(m *Machine, c *cgContext) {
		c.path = [][]Point{ellipsePath(c, m.argRect(1).std())}
		strokePath(c)
		c.path = nil
	}))
	reg("_CGContextStrokeLineSegments", cx(func(m *Machine, c *cgContext) {
		pts, n := m.Arg(1), m.Arg(2)
		c.path = nil
		for i := uint32(0); i+1 < n; i += 2 {
			a := Point{m.f32at(pts + i*8), m.f32at(pts + i*8 + 4)}
			b := Point{m.f32at(pts + i*8 + 8), m.f32at(pts + i*8 + 12)}
			c.path = append(c.path, []Point{c.gs.ctm.apply(a), c.gs.ctm.apply(b)})
		}
		strokePath(c)
		c.path = nil
	}))
	reg("_CGContextShowTextAtPoint", func(m *Machine) {})
	// gradients: drawn as a blend between the first and last colour
	reg("_CGGradientCreateWithColorComponents", func(m *Machine) {
		comps, locs, n := m.Arg(1), m.Arg(2), m.Arg(3)
		g := &cgGradient{}
		for i := uint32(0); i < n; i++ {
			g.cols = append(g.cols, [4]float32{m.f32at(comps + i*16), m.f32at(comps + i*16 + 4), m.f32at(comps + i*16 + 8), m.f32at(comps + i*16 + 12)})
			if locs != 0 {
				g.stops = append(g.stops, m.f32at(locs+i*4))
			} else {
				g.stops = append(g.stops, float32(i)/float32(max(1, n-1)))
			}
		}
		p := o.alloc(o.hosts["__CGGradient"].cls)
		o.state[p] = g
		m.Ret(p)
	})
	reg("_CGGradientCreateWithColors", func(m *Machine) {
		g := &cgGradient{}
		items := o.array(m.Arg(1)).items
		for i, it := range items {
			c, _ := cgColor(o, it)
			g.cols = append(g.cols, c)
			if m.Arg(2) != 0 {
				g.stops = append(g.stops, m.f32at(m.Arg(2)+uint32(i)*4))
			} else {
				g.stops = append(g.stops, float32(i)/float32(max(1, len(items)-1)))
			}
		}
		p := o.alloc(o.hosts["__CGGradient"].cls)
		o.state[p] = g
		m.Ret(p)
	})
	reg("_CGContextDrawLinearGradient", cx(func(m *Machine, c *cgContext) {
		g, _ := o.state[m.Arg(1)].(*cgGradient)
		if g == nil || len(g.cols) == 0 {
			return
		}
		p0, p1 := c.gs.ctm.apply(m.argPoint(2)), c.gs.ctm.apply(m.argPoint(4))
		drawGradient(c, g, func(x, y float32) float32 {
			dx, dy := p1.X-p0.X, p1.Y-p0.Y
			l := dx*dx + dy*dy
			if l == 0 {
				return 0
			}
			return ((x-p0.X)*dx + (y-p0.Y)*dy) / l
		})
	}))
	reg("_CGContextDrawRadialGradient", cx(func(m *Machine, c *cgContext) {
		g, _ := o.state[m.Arg(1)].(*cgGradient)
		if g == nil || len(g.cols) == 0 {
			return
		}
		ctr := c.gs.ctm.apply(m.argPoint(5))
		r := m.ArgF(7) * float32(math.Hypot(float64(c.gs.ctm.A), float64(c.gs.ctm.B)))
		drawGradient(c, g, func(x, y float32) float32 {
			if r == 0 {
				return 1
			}
			return float32(math.Hypot(float64(x-ctr.X), float64(y-ctr.Y))) / r
		})
	}))
	// CGPath
	reg("_CGPathCreateMutable", func(m *Machine) {
		p := o.alloc(o.hosts["__CGPath"].cls)
		o.state[p] = &cgPath{}
		m.Ret(p)
	})
	pth := func(p uint32) *cgPath {
		if s, ok := o.state[p].(*cgPath); ok {
			return s
		}
		return &cgPath{}
	}
	xf := func(tp uint32, p Point) Point {
		if tp == 0 {
			return p
		}
		t := Affine{m.f32at(tp), m.f32at(tp + 4), m.f32at(tp + 8), m.f32at(tp + 12), m.f32at(tp + 16), m.f32at(tp + 20)}
		return t.apply(p)
	}
	reg("_CGPathMoveToPoint", func(m *Machine) {
		s := pth(m.Arg(0))
		s.subs = append(s.subs, []Point{xf(m.Arg(1), m.argPoint(2))})
	})
	lineTo := func(s *cgPath, p Point) {
		if len(s.subs) == 0 {
			s.subs = append(s.subs, nil)
		}
		s.subs[len(s.subs)-1] = append(s.subs[len(s.subs)-1], p)
	}
	reg("_CGPathAddLineToPoint", func(m *Machine) { lineTo(pth(m.Arg(0)), xf(m.Arg(1), m.argPoint(2))) })
	// CGPathAddArcToPoint(path, m, x1, y1, x2, y2, radius): a line to the
	// arc's start, then the arc, ending where it touches the second line
	reg("_CGPathAddArcToPoint", func(m *Machine) {
		s := pth(m.Arg(0))
		var p0 Point
		if n := len(s.subs); n > 0 && len(s.subs[n-1]) > 0 {
			p0 = s.subs[n-1][len(s.subs[n-1])-1]
		}
		for _, p := range arcToPoints(p0, xf(m.Arg(1), m.argPoint(2)), xf(m.Arg(1), m.argPoint(4)), m.ArgF(6)) {
			lineTo(s, p)
		}
	})
	reg("_CGPathAddCurveToPoint", func(m *Machine) {
		s := pth(m.Arg(0))
		var p0 Point
		if n := len(s.subs); n > 0 && len(s.subs[n-1]) > 0 {
			p0 = s.subs[n-1][len(s.subs[n-1])-1]
		}
		p1, p2, p3 := xf(m.Arg(1), m.argPoint(2)), xf(m.Arg(1), m.argPoint(4)), xf(m.Arg(1), m.argPoint(6))
		for i := 1; i <= 16; i++ {
			t := float32(i) / 16
			u := 1 - t
			lineTo(s, Point{u*u*u*p0.X + 3*u*u*t*p1.X + 3*u*t*t*p2.X + t*t*t*p3.X, u*u*u*p0.Y + 3*u*u*t*p1.Y + 3*u*t*t*p2.Y + t*t*t*p3.Y})
		}
	})
	reg("_CGPathAddRect", func(m *Machine) {
		s := pth(m.Arg(0))
		r := m.argRect(2)
		s.subs = append(s.subs, []Point{xf(m.Arg(1), Point{r.X, r.Y}), xf(m.Arg(1), Point{r.X + r.W, r.Y}),
			xf(m.Arg(1), Point{r.X + r.W, r.Y + r.H}), xf(m.Arg(1), Point{r.X, r.Y + r.H}), xf(m.Arg(1), Point{r.X, r.Y})})
	})
	reg("_CGPathAddPath", func(m *Machine) {
		s, src := pth(m.Arg(0)), pth(m.Arg(2))
		for _, sub := range src.subs {
			var d []Point
			for _, p := range sub {
				d = append(d, xf(m.Arg(1), p))
			}
			s.subs = append(s.subs, d)
		}
	})
	reg("_CGPathCloseSubpath", func(m *Machine) {
		s := pth(m.Arg(0))
		if n := len(s.subs); n > 0 && len(s.subs[n-1]) > 0 {
			s.subs[n-1] = append(s.subs[n-1], s.subs[n-1][0])
		}
	})
	reg("_CGPathGetPathBoundingBox", func(m *Machine) {
		r, _ := pathBounds(pth(m.Arg(1)).subs)
		for i, v := range rectF(r) {
			m.setF32(m.Arg(0)+uint32(i)*4, v)
		}
	})
	reg("_CGPathGetBoundingBox", m.importFn("_CGPathGetPathBoundingBox"))
}

func rectPath(c *cgContext, r Rect) []Point {
	t := c.gs.ctm
	return []Point{t.apply(Point{r.X, r.Y}), t.apply(Point{r.X + r.W, r.Y}), t.apply(Point{r.X + r.W, r.Y + r.H}),
		t.apply(Point{r.X, r.Y + r.H}), t.apply(Point{r.X, r.Y})}
}

func ellipsePath(c *cgContext, r Rect) []Point {
	var out []Point
	for i := 0; i <= 48; i++ {
		a := 2 * math.Pi * float64(i) / 48
		out = append(out, c.gs.ctm.apply(Point{r.X + r.W/2 + r.W/2*float32(math.Cos(a)), r.Y + r.H/2 + r.H/2*float32(math.Sin(a))}))
	}
	return out
}

func pathBounds(subs [][]Point) (Rect, bool) {
	first := true
	var x0, y0, x1, y1 float32
	for _, s := range subs {
		for _, p := range s {
			if first {
				x0, y0, x1, y1 = p.X, p.Y, p.X, p.Y
				first = false
			}
			x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
		}
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}, !first
}

// fillPath scan-converts the current path (device space), with 4x vertical
// supersampling for smooth edges.
func fillPath(c *cgContext, evenOdd bool) {
	col := c.gs.fill
	col[3] *= c.gs.alpha
	scanFill(c.bm, c.path, evenOdd, col, c.gs.clip)
}

func scanFill(bm *bitmap, subs [][]Point, evenOdd bool, col [4]float32, clip Rect) {
	b, ok := pathBounds(subs)
	if !ok || col[3] <= 0 {
		return
	}
	y0, y1 := max(0, int(b.Y)), min(bm.h, int(math.Ceil(float64(b.Y+b.H))))
	x0, x1 := max(0, int(b.X)), min(bm.w, int(math.Ceil(float64(b.X+b.W))))
	if clip.W > 0 || clip.H > 0 {
		y0, y1 = max(y0, int(clip.Y)), min(y1, int(math.Ceil(float64(clip.Y+clip.H))))
		x0, x1 = max(x0, int(clip.X)), min(x1, int(math.Ceil(float64(clip.X+clip.W))))
	}
	if x1 <= x0 || y1 <= y0 {
		return
	}
	cov := make([]float32, x1-x0)
	const ss = 4
	type cross struct {
		x   float32
		dir int
	}
	for y := y0; y < y1; y++ {
		clear(cov)
		for s := 0; s < ss; s++ {
			sy := float32(y) + (float32(s)+0.5)/ss
			var xs []cross
			for _, sub := range subs {
				n := len(sub)
				for i := 0; i < n; i++ {
					a, bb := sub[i], sub[(i+1)%n]
					if (a.Y <= sy) == (bb.Y <= sy) {
						continue
					}
					t := (sy - a.Y) / (bb.Y - a.Y)
					d := 1
					if bb.Y < a.Y {
						d = -1
					}
					xs = append(xs, cross{a.X + t*(bb.X-a.X), d})
				}
			}
			// sort crossings
			for i := 1; i < len(xs); i++ {
				for j := i; j > 0 && xs[j].x < xs[j-1].x; j-- {
					xs[j], xs[j-1] = xs[j-1], xs[j]
				}
			}
			wind := 0
			for i := 0; i+1 < len(xs); i++ {
				wind += xs[i].dir
				inside := wind != 0
				if evenOdd {
					inside = (i+1)%2 == 1
				}
				if !inside {
					continue
				}
				l, r := xs[i].x, xs[i+1].x
				for x := max(x0, int(l)); x < min(x1, int(math.Ceil(float64(r)))); x++ {
					lo, hi := max(l, float32(x)), min(r, float32(x+1))
					if hi > lo {
						cov[x-x0] += (hi - lo) / ss
					}
				}
			}
		}
		for x := x0; x < x1; x++ {
			a := min(cov[x-x0], 1) * col[3]
			if a > 0 {
				bm.over((y*bm.w+x)*4, col[0]*a, col[1]*a, col[2]*a, a)
			}
		}
	}
}

// strokePath draws each segment as a filled quadrilateral.
func strokePath(c *cgContext) {
	col := c.gs.stroke
	col[3] *= c.gs.alpha
	w := c.gs.lineWidth * float32(math.Hypot(float64(c.gs.ctm.A), float64(c.gs.ctm.B)))
	if w < 1 {
		w = 1
	}
	var quads [][]Point
	for _, s := range c.path {
		for i := 0; i+1 < len(s); i++ {
			a, b := s[i], s[i+1]
			dx, dy := b.X-a.X, b.Y-a.Y
			l := float32(math.Hypot(float64(dx), float64(dy)))
			if l == 0 {
				continue
			}
			nx, ny := -dy/l*w/2, dx/l*w/2
			quads = append(quads, []Point{{a.X + nx, a.Y + ny}, {b.X + nx, b.Y + ny}, {b.X - nx, b.Y - ny}, {a.X - nx, a.Y - ny}})
		}
	}
	for _, q := range quads {
		scanFill(c.bm, [][]Point{q}, false, col, c.gs.clip)
	}
}

func drawGradient(c *cgContext, g *cgGradient, at func(x, y float32) float32) {
	clip := c.gs.clip
	x0, y0, x1, y1 := 0, 0, c.bm.w, c.bm.h
	if clip.W > 0 || clip.H > 0 {
		x0, y0 = max(0, int(clip.X)), max(0, int(clip.Y))
		x1, y1 = min(c.bm.w, int(math.Ceil(float64(clip.X+clip.W)))), min(c.bm.h, int(math.Ceil(float64(clip.Y+clip.H))))
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			t := at(float32(x)+0.5, float32(y)+0.5)
			t = min(max(t, 0), 1)
			col := g.cols[len(g.cols)-1]
			for i := 0; i+1 < len(g.cols); i++ {
				if t <= g.stops[i+1] {
					span := g.stops[i+1] - g.stops[i]
					f := float32(0)
					if span > 0 {
						f = (t - g.stops[i]) / span
					}
					for k := 0; k < 4; k++ {
						col[k] = g.cols[i][k]*(1-f) + g.cols[i+1][k]*f
					}
					break
				}
			}
			a := col[3] * c.gs.alpha
			c.bm.over((y*c.bm.w+x)*4, col[0]*a, col[1]*a, col[2]*a, a)
		}
	}
}

func rectF(r Rect) []float32 { return []float32{r.X, r.Y, r.W, r.H} }

// arcToPoints is the path of an arc-to-point from p0: the corner at p1
// between the lines p0-p1 and p1-p2, rounded with radius r. It ends where
// the arc touches the second line (not at p2). Degenerate corners give a
// line to p1.
func arcToPoints(p0, p1, p2 Point, r float32) []Point {
	ax, ay := float64(p0.X-p1.X), float64(p0.Y-p1.Y)
	bx, by := float64(p2.X-p1.X), float64(p2.Y-p1.Y)
	la, lb := math.Hypot(ax, ay), math.Hypot(bx, by)
	if r <= 0 || la < 1e-6 || lb < 1e-6 {
		return []Point{p1}
	}
	ax, ay, bx, by = ax/la, ay/la, bx/lb, by/lb
	cos := ax*bx + ay*by
	if cos > 0.999999 || cos < -0.999999 {
		return []Point{p1} // the lines are in line: no corner to round
	}
	th := math.Acos(cos)             // the angle between the two lines
	d := float64(r) / math.Tan(th/2) // from the corner to each tangent point
	h := float64(r) / math.Sin(th/2) // from the corner to the centre
	mx, my := ax+bx, ay+by
	ml := math.Hypot(mx, my)
	cx, cy := float64(p1.X)+mx/ml*h, float64(p1.Y)+my/ml*h
	t1x, t1y := float64(p1.X)+ax*d, float64(p1.Y)+ay*d
	t2x, t2y := float64(p1.X)+bx*d, float64(p1.Y)+by*d
	a0 := math.Atan2(t1y-cy, t1x-cx)
	a1 := math.Atan2(t2y-cy, t2x-cx)
	// the short way round
	for a1-a0 > math.Pi {
		a1 -= 2 * math.Pi
	}
	for a0-a1 > math.Pi {
		a1 += 2 * math.Pi
	}
	n := max(2, int(math.Abs(a1-a0)*float64(r)/2)) // about 2 units a step
	n = min(n, 64)
	out := []Point{{float32(t1x), float32(t1y)}}
	for i := 1; i <= n; i++ {
		a := a0 + (a1-a0)*float64(i)/float64(n)
		out = append(out, Point{float32(cx + float64(r)*math.Cos(a)), float32(cy + float64(r)*math.Sin(a))})
	}
	return out
}
