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
func drawBitmap(dst, src *bitmap, t Affine, alpha float32, clip Rect) {
	if src == nil || src.w == 0 || src.h == 0 || alpha <= 0 {
		return
	}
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
	// axis-aligned and unscaled: copy rows directly (the common case)
	exact := t.B == 0 && t.C == 0 && t.A == 1 && t.D == 1 && t.TX == float32(math.Floor(float64(t.TX))) && t.TY == float32(math.Floor(float64(t.TY)))
	sw, sh := src.w, src.h
	for y := iy0; y < iy1; y++ {
		for x := ix0; x < ix1; x++ {
			var r, g, b, a float32
			if exact {
				sx, sy := x-int(t.TX), y-int(t.TY)
				if sx < 0 || sy < 0 || sx >= sw || sy >= sh {
					continue
				}
				p := src.pix[(sy*sw+sx)*4:]
				r, g, b, a = float32(p[0])/255, float32(p[1])/255, float32(p[2])/255, float32(p[3])/255
			} else {
				s := inv.apply(Point{float32(x) + 0.5, float32(y) + 0.5})
				fx, fy := s.X-0.5, s.Y-0.5
				if fx < -0.5 || fy < -0.5 || fx > float32(sw)-0.5 || fy > float32(sh)-0.5 {
					continue
				}
				r, g, b, a = src.sample(fx, fy)
			}
			if a <= 0 {
				continue
			}
			dst.over((y*dst.w+x)*4, r*alpha, g*alpha, b*alpha, a*alpha)
		}
	}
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
	r, g, b, a := float32(p[0])/255, float32(p[1])/255, float32(p[2])/255, float32(p[3])/255
	axis := t.B == 0 && t.C == 0
	for y := iy0; y < iy1; y++ {
		for x := ix0; x < ix1; x++ {
			if !axis {
				s := inv.apply(Point{float32(x) + 0.5, float32(y) + 0.5})
				if s.X < 0 || s.Y < 0 || s.X >= 1 || s.Y >= 1 {
					continue
				}
			}
			dst.over((y*dst.w+x)*4, r, g, b, a)
		}
	}
}
