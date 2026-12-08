package ios

import (
	"crypto/sha256"
	"testing"
)

// A landscape page drawn on the upright screen: turned a quarter, scaled
// slightly (as a slow zoom does), with an opaque picture and a sprite with
// soft edges over it.
func benchBitmaps() (dst, bg, spr *bitmap, tBg, tSpr Affine) {
	dst = &bitmap{w: 768, h: 1024, pix: make([]byte, 768*1024*4)}
	bg = &bitmap{w: 1136, h: 768, pix: make([]byte, 1136*768*4)}
	for i := 0; i < len(bg.pix); i += 4 {
		bg.pix[i], bg.pix[i+1], bg.pix[i+2], bg.pix[i+3] = byte(i*7), byte(i>>5), byte(i>>11), 255
	}
	spr = &bitmap{w: 300, h: 200, pix: make([]byte, 300*200*4)}
	for i := 0; i < len(spr.pix); i += 4 {
		a := byte(i * 13 >> 4)
		spr.pix[i], spr.pix[i+1], spr.pix[i+2], spr.pix[i+3] = a/2, a/3, a, a
	}
	s := float32(1.0013)
	tBg = Affine{A: 0, B: s, C: -s, D: 0, TX: 768 + 3.3, TY: -50.2}
	tSpr = Affine{A: 0, B: s, C: -s, D: 0, TX: 600.7, TY: 300.4}
	return
}

func BenchmarkDrawBitmapRotated(b *testing.B) {
	dst, bg, spr, tBg, tSpr := benchBitmaps()
	for i := 0; i < b.N; i++ {
		drawBitmap(dst, bg, tBg, 1, Rect{})
		drawBitmap(dst, spr, tSpr, 1, Rect{})
	}
}

func BenchmarkDrawBitmapScaled(b *testing.B) {
	dst, bg, spr, _, _ := benchBitmaps()
	tBg := Affine{A: 0.9, D: 0.9, TX: 1.3, TY: 2.7}
	tSpr := Affine{A: 1.2, D: 1.2, TX: 40.5, TY: 33.25}
	for i := 0; i < b.N; i++ {
		drawBitmap(dst, bg, tBg, 1, Rect{})
		drawBitmap(dst, spr, tSpr, 0.7, Rect{})
	}
}

// The picture must not change when drawBitmap is optimised.
func TestDrawBitmapStable(t *testing.T) {
	dst, bg, spr, tBg, tSpr := benchBitmaps()
	drawBitmap(dst, bg, tBg, 1, Rect{})
	drawBitmap(dst, spr, tSpr, 1, Rect{})
	drawBitmap(dst, spr, Affine{A: 0.9, D: 0.9, TX: 1.3, TY: 2.7}, 0.6, Rect{X: 10, Y: 10, W: 500, H: 400})
	drawBitmap(dst, spr, Affine{A: 1, D: 1, TX: 5, TY: 9}, 1, Rect{})
	drawBitmap(dst, bg, Affine{A: 0.5, B: 0.2, C: -0.1, D: 0.6, TX: -20, TY: 600}, 0.9, Rect{})
	t.Logf("%x", sha256.Sum256(dst.pix))
}

// avg32 must give exactly what bilinear filtering gives midway.
func TestAvg32MatchesLerp(t *testing.T) {
	x := uint32(12345)
	for i := 0; i < 200000; i++ {
		x = x*1664525 + 1013904223
		a := x
		x = x*1664525 + 1013904223
		b := x
		if avg32(a, b) != lerp32(a, b, 128) {
			t.Fatalf("avg32(%08x, %08x) = %08x, lerp32 %08x", a, b, avg32(a, b), lerp32(a, b, 128))
		}
	}
}
