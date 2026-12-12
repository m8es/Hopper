package ios

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
)

// Core Graphics: bitmaps, images, colors and drawing contexts. Pixels are
// RGBA, premultiplied, 8 bits per channel, rows top to bottom.

type bitmap struct {
	w, h int
	pix  []byte // RGBA premultiplied
	// guest memory backing, for bitmap contexts made over the app's buffer
	guest  uint32
	stride int
	bgra   bool // byte order of the guest buffer (kCGBitmapByteOrder32Little + premultiplied first)
	opaque bool // every pixel's alpha is 255 (an OpenGL picture presented opaque)
	one    int  // guest buffer with one byte per pixel: 1 alpha only, 2 grey
}

func newBitmap(w, h int) *bitmap {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	return &bitmap{w: w, h: h, pix: make([]byte, w*h*4), stride: w * 4}
}

// over blends a premultiplied colour onto pixel i with coverage a (0..1).
func (b *bitmap) over(i int, r, g, bl, al float32) {
	p := b.pix[i : i+4 : i+4]
	inv := 1 - al
	p[0] = clamp8(r*255 + float32(p[0])*inv)
	p[1] = clamp8(g*255 + float32(p[1])*inv)
	p[2] = clamp8(bl*255 + float32(p[2])*inv)
	p[3] = clamp8(al*255 + float32(p[3])*inv)
}

func clamp8(v float32) byte {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return byte(v + 0.5)
}

// cgImage is a CGImageRef's state.
type cgImage struct {
	bm *bitmap
}

// decodeImage reads PNG (including Apple's "CgBI" iPhone PNGs), JPEG or
// GIF data into a premultiplied bitmap.
func decodeImage(data []byte) (*bitmap, error) {
	if fixed, ok := uncrushPNG(data); ok {
		data = fixed
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	r := img.Bounds()
	bm := newBitmap(r.Dx(), r.Dy())
	rgba := &image.RGBA{Pix: bm.pix, Stride: bm.w * 4, Rect: image.Rect(0, 0, bm.w, bm.h)}
	draw.Draw(rgba, rgba.Rect, img, r.Min, draw.Src)
	return bm, nil
}

// uncrushPNG turns an Xcode-optimised PNG (CgBI chunk, raw deflate,
// BGRA premultiplied) back into a standard one.
func uncrushPNG(data []byte) ([]byte, bool) {
	if len(data) < 16 || string(data[12:16]) != "CgBI" {
		return nil, false
	}
	var out bytes.Buffer
	out.Write(data[:8])
	var idat []byte
	var w, h int
	var colorType byte
	p := 8
	chunks := [][2][]byte{}
	for p+12 <= len(data) {
		n := int(binary.BigEndian.Uint32(data[p:]))
		typ := string(data[p+4 : p+8])
		if p+12+n > len(data) {
			break
		}
		body := data[p+8 : p+8+n]
		switch typ {
		case "CgBI":
		case "IHDR":
			w, h = int(binary.BigEndian.Uint32(body)), int(binary.BigEndian.Uint32(body[4:]))
			colorType = body[9]
			chunks = append(chunks, [2][]byte{[]byte(typ), body})
		case "IDAT":
			idat = append(idat, body...)
		case "IEND":
		default:
			chunks = append(chunks, [2][]byte{[]byte(typ), body})
		}
		p += 12 + n
	}
	// raw deflate -> bytes
	raw, err := io.ReadAll(flateReader(idat))
	if err != nil || w == 0 {
		return nil, false
	}
	bpp := 4
	if colorType == 2 {
		bpp = 3
	}
	// undo filters, swap BGR(A) to RGB(A), un-premultiply, refilter as none
	stride := w * bpp
	if len(raw) < h*(stride+1) {
		return nil, false
	}
	prev := make([]byte, stride)
	fixed := make([]byte, 0, h*(stride+1))
	for y := 0; y < h; y++ {
		row := raw[y*(stride+1) : (y+1)*(stride+1)]
		f, cur := row[0], append([]byte(nil), row[1:]...)
		unfilter(f, cur, prev, bpp)
		prev = append(prev[:0], cur...)
		out := make([]byte, stride)
		for x := 0; x < w; x++ {
			i := x * bpp
			b, g, r := cur[i], cur[i+1], cur[i+2]
			if bpp == 4 {
				a := cur[i+3]
				if a != 0 && a != 255 {
					r = byte(min(255, int(r)*255/int(a)))
					g = byte(min(255, int(g)*255/int(a)))
					b = byte(min(255, int(b)*255/int(a)))
				}
				out[i+3] = a
			}
			out[i], out[i+1], out[i+2] = r, g, b
		}
		fixed = append(fixed, 0)
		fixed = append(fixed, out...)
	}
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	zw.Write(fixed)
	zw.Close()
	writeChunk := func(typ string, body []byte) {
		var hdr [8]byte
		binary.BigEndian.PutUint32(hdr[:], uint32(len(body)))
		copy(hdr[4:], typ)
		out.Write(hdr[:])
		out.Write(body)
		crc := crc32.NewIEEE()
		crc.Write([]byte(typ))
		crc.Write(body)
		var c [4]byte
		binary.BigEndian.PutUint32(c[:], crc.Sum32())
		out.Write(c[:])
	}
	for _, ch := range chunks {
		writeChunk(string(ch[0]), ch[1])
	}
	writeChunk("IDAT", z.Bytes())
	writeChunk("IEND", nil)
	return out.Bytes(), true
}

func unfilter(f byte, cur, prev []byte, bpp int) {
	for i := range cur {
		var a, b, c byte
		if i >= bpp {
			a = cur[i-bpp]
			c = prev[i-bpp]
		}
		b = prev[i]
		switch f {
		case 1:
			cur[i] += a
		case 2:
			cur[i] += b
		case 3:
			cur[i] += byte((int(a) + int(b)) / 2)
		case 4:
			pa := abs(int(b) - int(c))
			pb := abs(int(a) - int(c))
			pc := abs(int(a) + int(b) - 2*int(c))
			switch {
			case pa <= pb && pa <= pc:
				cur[i] += a
			case pb <= pc:
				cur[i] += b
			default:
				cur[i] += c
			}
		}
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// premultiply converts straight RGBA from image.RGBA... (draw.Draw into an
// RGBA image already gives premultiplied values, so nothing to do here.)

func encodePNG(bm *bitmap) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, bm.w, bm.h))
	for i := 0; i < bm.w*bm.h; i++ {
		p := bm.pix[i*4 : i*4+4]
		a := p[3]
		if a == 0 {
			continue
		}
		img.Pix[i*4] = byte(min(255, int(p[0])*255/int(a)))
		img.Pix[i*4+1] = byte(min(255, int(p[1])*255/int(a)))
		img.Pix[i*4+2] = byte(min(255, int(p[2])*255/int(a)))
		img.Pix[i*4+3] = a
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

// drawBitmap draws src into dst through an affine transform mapping src
// pixel space (unit = one source pixel) to dst pixels, with opacity and an
// optional clip rectangle in dst pixels. Bilinear sampling.
// snapped is t with what float rounding left of a quarter turn and a
// whole-pixel place taken off (a rotation by 90 degrees leaves cos as
// -4.4e-8, and a place 3e-5 of a pixel out), so such a picture is copied
// pixel for pixel instead of filtered.
func (t Affine) snapped() Affine {
	unit := func(v float32) float32 {
		for _, u := range [...]float32{0, 1, -1} {
			if d := v - u; d > -1e-5 && d < 1e-5 {
				return u
			}
		}
		return v
	}
	whole := func(v float32) float32 {
		if r := float32(math.Round(float64(v))); v-r > -1.0/1024 && v-r < 1.0/1024 {
			return r
		}
		return v
	}
	t.A, t.B, t.C, t.D = unit(t.A), unit(t.B), unit(t.C), unit(t.D)
	t.TX, t.TY = whole(t.TX), whole(t.TY)
	return t
}

func drawBitmap(dst, src *bitmap, t Affine, alpha float32, clip Rect) {
	if src == nil || src.w == 0 || src.h == 0 || alpha <= 0 || len(src.pix) < src.w*src.h*4 {
		return
	}
	t = t.snapped()
	// bounding box of the destination
	corners := []Point{t.apply(Point{0, 0}), t.apply(Point{float32(src.w), 0}), t.apply(Point{0, float32(src.h)}), t.apply(Point{float32(src.w), float32(src.h)})}
	x0, y0, x1, y1 := corners[0].X, corners[0].Y, corners[0].X, corners[0].Y
	for _, c := range corners[1:] {
		x0, y0, x1, y1 = min(x0, c.X), min(y0, c.Y), max(x1, c.X), max(y1, c.Y)
	}
	if clip.W > 0 || clip.H > 0 {
		x0, y0 = max(x0, clip.X), max(y0, clip.Y)
		x1, y1 = min(x1, clip.X+clip.W), min(y1, clip.Y+clip.H)
	}
	ix0, iy0 := max(0, int(math.Floor(float64(x0)))), max(0, int(math.Floor(float64(y0))))
	ix1, iy1 := min(dst.w, int(math.Ceil(float64(x1)))), min(dst.h, int(math.Ceil(float64(y1))))
	if ix1 <= ix0 || iy1 <= iy0 {
		return
	}
	inv := t.invert()
	sw, sh := int32(src.w), int32(src.h)
	al := uint32(min(alpha, 1)*256 + 0.5)
	// source position of a pixel centre, in 16.16 fixed point (texel
	// centres at .5): linear across the row
	dsx, dsy := int32(inv.A*65536), int32(inv.B*65536)
	exact := t.B == 0 && t.C == 0 && t.A == 1 && t.D == 1 && t.TX == float32(math.Floor(float64(t.TX))) && t.TY == float32(math.Floor(float64(t.TY)))
	spix, dpix := src.pix, dst.pix
	unit := func(v int32) bool { return v == 0 || v == 65536 || v == -65536 }
	steps := unit(dsx) && unit(dsy) && (dsx == 0) != (dsy == 0)
	// a quarter turn walks the source down its columns, a cache miss a
	// pixel: do the rows in bands 64 pixels wide, so a source cache line
	// read for one row is still there for the next rows
	if dsx == 0 && !exact {
		parallelRows(iy0, iy1, (ix1-ix0)*(iy1-iy0), func(ya, yb int) {
			for xb := ix0; xb < ix1; xb += 64 {
				xe := min(xb+64, ix1)
				for y := ya; y < yb; y++ {
					p := inv.apply(Point{float32(xb) + 0.5, float32(y) + 0.5})
					sx := int32((p.X-0.5)*65536 + 0.5)
					sy := int32((p.Y-0.5)*65536 + 0.5)
					if !(steps && sx&0xffff == 0 && sy&0xffff == 0) {
						quarterRow(dpix[y*dst.w*4:], spix, sw, sh, sx, sy, dsy, xb, xe, al)
						continue
					}
					ix := (sx + 32768) >> 16
					if ix < 0 || ix >= sw {
						continue
					}
					drow := dpix[y*dst.w*4:]
					for x := xb; x < xe; x, sy = x+1, sy+dsy {
						iy := (sy + 32768) >> 16
						if iy < 0 || iy >= sh {
							continue
						}
						px := binary.LittleEndian.Uint32(spix[(iy*sw+ix)*4:])
						if px == 0 {
							continue
						}
						if al < 256 {
							px = scale32(px, al)
						}
						o := x * 4
						a := px >> 24
						if a == 255 {
							binary.LittleEndian.PutUint32(drow[o:], px)
							continue
						}
						d := binary.LittleEndian.Uint32(drow[o:])
						binary.LittleEndian.PutUint32(drow[o:], addSatPM(px, scale32(d, 256-(a+a>>7))))
					}
				}
			}
		})
		return
	}
	if exact && al == 256 && src.opaque {
		// a whole-pixel place: rows copied as they are
		tx, ty := int(t.TX), int(t.TY)
		xa, xb := max(ix0, tx), min(ix1, tx+src.w)
		if xa >= xb {
			return
		}
		parallelRows(max(iy0, ty), min(iy1, ty+src.h), (xb-xa)*(iy1-iy0), func(ya, yb int) {
			for y := ya; y < yb; y++ {
				so := ((y-ty)*src.w + xa - tx) * 4
				copy(dpix[(y*dst.w+xa)*4:(y*dst.w+xb)*4], spix[so:so+(xb-xa)*4])
			}
		})
		return
	}
	rows := func(ya, yb int) {
		for y := ya; y < yb; y++ {
			p := inv.apply(Point{float32(ix0) + 0.5, float32(y) + 0.5})
			sx := int32((p.X-0.5)*65536 + 0.5)
			sy := int32((p.Y-0.5)*65536 + 0.5)
			// whole-texel steps from a texel centre: no filtering needed
			near := exact || steps && sx&0xffff == 0 && sy&0xffff == 0
			if !near && dsx == 0 {
				// a quarter turn: the source column is fixed along the row,
				// so each pixel's top pair is usually the last one's bottom
				quarterRow(dpix[y*dst.w*4:], spix, sw, sh, sx, sy, dsy, ix0, ix1, al)
				continue
			}
			for x := ix0; x < ix1; x, sx, sy = x+1, sx+dsx, sy+dsy {
				var px uint32
				if near {
					ix, iy := (sx+32768)>>16, (sy+32768)>>16
					if ix < 0 || iy < 0 || ix >= sw || iy >= sh {
						continue
					}
					px = binary.LittleEndian.Uint32(spix[(iy*sw+ix)*4:])
				} else {
					if sx < -32768 || sy < -32768 || sx > (sw<<16)-32768 || sy > (sh<<16)-32768 {
						continue
					}
					ix, iy := sx>>16, sy>>16
					fx, fy := uint32(sx>>8)&255, uint32(sy>>8)&255
					ix0c, ix1c := clampI(ix, sw), clampI(ix+1, sw)
					r0, r1 := clampI(iy, sh)*sw*4, clampI(iy+1, sh)*sw*4
					c00 := binary.LittleEndian.Uint32(spix[r0+ix0c*4:])
					c10 := binary.LittleEndian.Uint32(spix[r0+ix1c*4:])
					c01 := binary.LittleEndian.Uint32(spix[r1+ix0c*4:])
					c11 := binary.LittleEndian.Uint32(spix[r1+ix1c*4:])
					px = lerp32(lerp32(c00, c10, fx), lerp32(c01, c11, fx), fy)
				}
				if px>>24 == 0 && px == 0 {
					continue
				}
				if al < 256 {
					px = scale32(px, al)
				}
				o := (y*dst.w + x) * 4
				a := px >> 24
				if a == 255 {
					binary.LittleEndian.PutUint32(dpix[o:], px)
					continue
				}
				d := binary.LittleEndian.Uint32(dpix[o:])
				binary.LittleEndian.PutUint32(dpix[o:], addSatPM(px, scale32(d, 256-(a+a>>7))))
			}
		}
	}
	parallelRows(iy0, iy1, (ix1-ix0)*(iy1-iy0), rows)
}

// quarterRow is drawBitmap's row for a source walked down one column
// (x step 0): the same samples and arithmetic, with the horizontal mixes
// of a source row reused from the pixel before.
func quarterRow(drow, spix []byte, sw, sh, sx, sy, dsy int32, ix0, ix1 int, al uint32) {
	if sx < -32768 || sx > (sw<<16)-32768 {
		return
	}
	ix := sx >> 16
	fx := uint32(sx>>8) & 255
	c0, c1 := clampI(ix, sw)*4, clampI(ix+1, sw)*4
	rowMix := func(r int32) uint32 {
		return lerp32(binary.LittleEndian.Uint32(spix[r+c0:]), binary.LittleEndian.Uint32(spix[r+c1:]), fx)
	}
	lastR0, lastR1 := int32(-1), int32(-1)
	var h0, h1 uint32
	for x := ix0; x < ix1; x, sy = x+1, sy+dsy {
		if sy < -32768 || sy > (sh<<16)-32768 {
			continue
		}
		iy := sy >> 16
		fy := uint32(sy>>8) & 255
		r0, r1 := clampI(iy, sh)*sw*4, clampI(iy+1, sh)*sw*4
		switch {
		case r0 == lastR0 && r1 == lastR1:
		case r0 == lastR1:
			h0, h1 = h1, rowMix(r1)
		case r1 == lastR0:
			h0, h1 = rowMix(r0), h0
		default:
			h0, h1 = rowMix(r0), rowMix(r1)
		}
		lastR0, lastR1 = r0, r1
		px := lerp32(h0, h1, fy)
		if px>>24 == 0 && px == 0 {
			continue
		}
		if al < 256 {
			px = scale32(px, al)
		}
		o := x * 4
		a := px >> 24
		if a == 255 {
			binary.LittleEndian.PutUint32(drow[o:], px)
			continue
		}
		d := binary.LittleEndian.Uint32(drow[o:])
		binary.LittleEndian.PutUint32(drow[o:], addSatPM(px, scale32(d, 256-(a+a>>7))))
	}
}

func clampI(v, n int32) int32 {
	if v < 0 {
		return 0
	}
	if v >= n {
		return n - 1
	}
	return v
}

// addSatPM adds two premultiplied pixels lane by lane, saturating at 255.
func addSatPM(a, b uint32) uint32 {
	rb := a&0x00ff00ff + b&0x00ff00ff
	ga := a>>8&0x00ff00ff + b>>8&0x00ff00ff
	rb |= (rb & 0x01000100) >> 8 * 0xff
	ga |= (ga & 0x01000100) >> 8 * 0xff
	return rb&0x00ff00ff | (ga&0x00ff00ff)<<8
}

func (b *bitmap) sample(fx, fy float32) (float32, float32, float32, float32) {
	x0, y0 := int(math.Floor(float64(fx))), int(math.Floor(float64(fy)))
	ax, ay := fx-float32(x0), fy-float32(y0)
	var c [4]float32
	for dy := 0; dy < 2; dy++ {
		for dx := 0; dx < 2; dx++ {
			x, y := min(max(x0+dx, 0), b.w-1), min(max(y0+dy, 0), b.h-1)
			wgt := (1 - ax)
			if dx == 1 {
				wgt = ax
			}
			if dy == 1 {
				wgt *= ay
			} else {
				wgt *= 1 - ay
			}
			p := b.pix[(y*b.w+x)*4:]
			for k := 0; k < 4; k++ {
				c[k] += float32(p[k]) * wgt
			}
		}
	}
	return c[0] / 255, c[1] / 255, c[2] / 255, c[3] / 255
}

// fillRect fills a transformed rectangle with a colour (straight RGBA).
func fillRect(dst *bitmap, r Rect, t Affine, col [4]float32, clip Rect) {
	if col[3] <= 0 {
		return
	}
	one := &bitmap{w: 1, h: 1, pix: []byte{clamp8(col[0] * col[3] * 255), clamp8(col[1] * col[3] * 255), clamp8(col[2] * col[3] * 255), clamp8(col[3] * 255)}}
	// scale a 1x1 bitmap over the rectangle (nearest is fine for a flat colour)
	st := Affine{A: r.W, D: r.H, TX: r.X, TY: r.Y}.concat(t)
	drawFlat(dst, one, st, clip)
}

// drawFlat is drawBitmap for a 1x1 source, without filtering.
func drawFlat(dst, src *bitmap, t Affine, clip Rect) {
	corners := []Point{t.apply(Point{0, 0}), t.apply(Point{1, 0}), t.apply(Point{0, 1}), t.apply(Point{1, 1})}
	x0, y0, x1, y1 := corners[0].X, corners[0].Y, corners[0].X, corners[0].Y
	for _, c := range corners[1:] {
		x0, y0, x1, y1 = min(x0, c.X), min(y0, c.Y), max(x1, c.X), max(y1, c.Y)
	}
	if clip.W > 0 || clip.H > 0 {
		x0, y0 = max(x0, clip.X), max(y0, clip.Y)
		x1, y1 = min(x1, clip.X+clip.W), min(y1, clip.Y+clip.H)
	}
	ix0, iy0 := max(0, int(math.Round(float64(x0)))), max(0, int(math.Round(float64(y0))))
	ix1, iy1 := min(dst.w, int(math.Round(float64(x1)))), min(dst.h, int(math.Round(float64(y1))))
	inv := t.invert()
	p := src.pix
	px := binary.LittleEndian.Uint32(p)
	tiny := func(v float32) bool { return v > -1e-4 && v < 1e-4 }
	axis := tiny(t.B) && tiny(t.C) || tiny(t.A) && tiny(t.D)
	a := px >> 24
	if a == 0 && px == 0 {
		return
	}
	keep := 256 - (a + a>>7)
	for y := iy0; y < iy1; y++ {
		if axis && a == 255 && ix1 > ix0 {
			// opaque: fill the row by doubling copies
			row := dst.pix[(y*dst.w+ix0)*4 : (y*dst.w+ix1)*4]
			binary.LittleEndian.PutUint32(row, px)
			for k := 4; k < len(row); k *= 2 {
				copy(row[k:], row[:k])
			}
			continue
		}
		for x := ix0; x < ix1; x++ {
			if !axis {
				s := inv.apply(Point{float32(x) + 0.5, float32(y) + 0.5})
				if s.X < 0 || s.Y < 0 || s.X >= 1 || s.Y >= 1 {
					continue
				}
			}
			o := (y*dst.w + x) * 4
			if a == 255 {
				binary.LittleEndian.PutUint32(dst.pix[o:], px)
				continue
			}
			d := binary.LittleEndian.Uint32(dst.pix[o:])
			binary.LittleEndian.PutUint32(dst.pix[o:], addSatPM(px, scale32(d, keep)))
		}
	}
}
