// Package ui is the emulator's interface, drawn in software so it looks the
// same everywhere and can be rendered headlessly for testing.
package ui

import (
	"bytes"
	"image"
	"image/png"
)

// Canvas is a top-down BGRA pixel buffer (the native Windows DIB layout).
type Canvas struct {
	Pix  []byte
	W, H int
}

func NewCanvas(w, h int) *Canvas { return &Canvas{Pix: make([]byte, w*h*4), W: w, H: h} }

type Color uint32 // 0xRRGGBB

func (c *Canvas) Fill(x, y, w, h int, col Color) {
	if x < 0 {
		w += x
		x = 0
	}
	if y < 0 {
		h += y
		y = 0
	}
	if x+w > c.W {
		w = c.W - x
	}
	if y+h > c.H {
		h = c.H - y
	}
	if w <= 0 || h <= 0 {
		return
	}
	// one row pixel by pixel, the others copied from it
	v := uint32(col)&0xFFFFFF | 0xFF000000
	px := c.u32()
	first := px[y*c.W+x : y*c.W+x+w]
	if len(first) > 0 {
		first[0] = v
		for n := 1; n < len(first); n *= 2 {
			copy(first[n:], first[:n])
		}
	}
	for j := y + 1; j < y+h; j++ {
		copy(px[j*c.W+x:j*c.W+x+w], first)
	}
}

func (c *Canvas) blend(x, y int, col Color, a int) {
	if x < 0 || y < 0 || x >= c.W || y >= c.H || a <= 0 {
		return
	}
	p := c.Pix[(y*c.W+x)*4:]
	if a >= 255 {
		p[0], p[1], p[2], p[3] = byte(col), byte(col>>8), byte(col>>16), 255
		return
	}
	p[0] = byte((int(byte(col))*a + int(p[0])*(255-a)) / 255)
	p[1] = byte((int(byte(col>>8))*a + int(p[1])*(255-a)) / 255)
	p[2] = byte((int(byte(col>>16))*a + int(p[2])*(255-a)) / 255)
	p[3] = 255
}

// RoundRect fills a rectangle with anti-aliased rounded corners.
func (c *Canvas) RoundRect(x, y, w, h, r int, col Color) {
	if w <= 0 || h <= 0 {
		return
	}
	if r*2 > w {
		r = w / 2
	}
	if r*2 > h {
		r = h / 2
	}
	if r <= 0 {
		c.Fill(x, y, w, h, col)
		return
	}
	c.Fill(x, y+r, w, h-2*r, col)
	c.Fill(x+r, y, w-2*r, r, col)
	c.Fill(x+r, y+h-r, w-2*r, r, col)
	rr := float64(r)
	for j := 0; j < r; j++ {
		for i := 0; i < r; i++ {
			// 4x4 supersample coverage of the quarter circle
			cov := 0
			for sy := 0; sy < 4; sy++ {
				for sx := 0; sx < 4; sx++ {
					dx := rr - (float64(i) + (float64(sx)+0.5)/4)
					dy := rr - (float64(j) + (float64(sy)+0.5)/4)
					if dx*dx+dy*dy <= rr*rr {
						cov++
					}
				}
			}
			a := cov * 255 / 16
			c.blend(x+i, y+j, col, a)
			c.blend(x+w-1-i, y+j, col, a)
			c.blend(x+i, y+h-1-j, col, a)
			c.blend(x+w-1-i, y+h-1-j, col, a)
		}
	}
}

// Outline draws a rounded outline of thickness t by stacking two fills.
func (c *Canvas) Outline(x, y, w, h, r, t int, line, inside Color) {
	c.RoundRect(x, y, w, h, r, line)
	c.RoundRect(x+t, y+t, w-2*t, h-2*t, r-t, inside)
}

// BlitRGBA scales an RGBA source image into the destination rectangle.
func (c *Canvas) BlitRGBA(src []byte, sw, sh, dx, dy, dw, dh int, smooth bool) {
	if dw <= 0 || dh <= 0 || sw <= 0 || sh <= 0 {
		return
	}
	for j := 0; j < dh; j++ {
		y := dy + j
		if y < 0 || y >= c.H {
			continue
		}
		fy := (float64(j)+0.5)*float64(sh)/float64(dh) - 0.5
		y0 := int(fy)
		if fy < 0 {
			y0, fy = 0, 0
		}
		wy := int((fy - float64(y0)) * 256)
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		if !smooth {
			y0 = j * sh / dh
		}
		for i := 0; i < dw; i++ {
			x := dx + i
			if x < 0 || x >= c.W {
				continue
			}
			d := c.Pix[(y*c.W+x)*4:]
			if !smooth {
				s := src[(y0*sw+i*sw/dw)*4:]
				d[0], d[1], d[2], d[3] = s[2], s[1], s[0], 255
				continue
			}
			fx := (float64(i)+0.5)*float64(sw)/float64(dw) - 0.5
			x0 := int(fx)
			if fx < 0 {
				x0, fx = 0, 0
			}
			wx := int((fx - float64(x0)) * 256)
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			p00, p01 := src[(y0*sw+x0)*4:], src[(y0*sw+x1)*4:]
			p10, p11 := src[(y1*sw+x0)*4:], src[(y1*sw+x1)*4:]
			for k := 0; k < 3; k++ {
				top := int(p00[k])*(256-wx) + int(p01[k])*wx
				bot := int(p10[k])*(256-wx) + int(p11[k])*wx
				d[2-k] = byte((top*(256-wy) + bot*wy) >> 16)
			}
			d[3] = 255
		}
	}
}

// PNG encodes the canvas (for screenshots and headless previews).
func (c *Canvas) PNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, c.W, c.H))
	for i := 0; i < c.W*c.H; i++ {
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = c.Pix[i*4+2], c.Pix[i*4+1], c.Pix[i*4], 255
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}
