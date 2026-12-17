package lf2000

import (
	"math/rand"
	"testing"
)

// refVideo is the plain per-pixel video layer (the way it was first
// written), for TestRenderVideo to compare against.
func refVideo(d *DisplayState, dst []byte, w, h int) {
	lr, tb := d.reg(0x8074), d.reg(0x8078)
	left, right := int(int16(lr>>16<<4)>>4), int(int16(lr<<4)>>4)
	top, bottom := int(int16(tb>>16<<4)>>4), int(int16(tb<<4)>>4)
	ya, ua, va := d.reg(0x808c)&^0x20000000, d.reg(0x8090)&^0x20000000, d.reg(0x8094)&^0x20000000
	ys, us, vs := int(d.reg(0x8080)), int(d.reg(0x8098)), int(d.reg(0x809c))
	hsc, vsc := int(d.reg(0x80a0)&0xffffff), int(d.reg(0x80a4)&0xffffff)
	dw, dh := right-left+1, bottom-top+1
	sw, sh := (dw*hsc+2047)/2048, (dh*vsc+2047)/2048
	yp := d.ramAt(ya, (sh-1)*ys+sw)
	up := d.ramAt(ua, ((sh+1)/2-1)*us+(sw+1)/2)
	vp := d.ramAt(va, ((sh+1)/2-1)*vs+(sw+1)/2)
	alpha := 255
	if d.reg(0x807c)&4 != 0 {
		alpha = int(d.reg(0x8084)>>28) * 17
	}
	clamp := func(v int) int { return min(max(v, 0), 255) }
	for y := top; y <= bottom && y < h; y++ {
		if y < 0 {
			continue
		}
		sy := (y - top) * vsc / 2048
		for x := left; x <= right && x < w; x++ {
			if x < 0 {
				continue
			}
			sx := (x - left) * hsc / 2048
			c := (int(yp[sy*ys+sx]) - 16) * 298
			u, v := int(up[sy/2*us+sx/2])-128, int(vp[sy/2*vs+sx/2])-128
			r, g, b := clamp((c+409*v+128)>>8), clamp((c-100*u-208*v+128)>>8), clamp((c+516*u+128)>>8)
			d := dst[(y*w+x)*4:]
			if alpha >= 255 {
				d[0], d[1], d[2] = byte(r), byte(g), byte(b)
			} else {
				d[0] = byte((r*alpha + int(d[0])*(255-alpha)) / 255)
				d[1] = byte((g*alpha + int(d[1])*(255-alpha)) / 255)
				d[2] = byte((b*alpha + int(d[2])*(255-alpha)) / 255)
			}
		}
	}
}

func TestRenderVideo(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	ram := make([]byte, 1<<20)
	rng.Read(ram)
	const w, h = 480, 272
	pos := func(a, b int) uint32 { return uint32(a&0xfff)<<16 | uint32(b&0xfff) }
	for _, c := range []struct {
		l, r, t, b, hsc, vsc int
		blend bool
	}{
		{0, 479, 0, 271, 2048, 2048, false},
		{-20, 500, -3, 280, 1024, 1500, false},
		{40, 300, 10, 200, 4096, 2048, true},
		{100, 90, 0, 10, 2048, 2048, false},
	} {
		d := DisplayState{ram: ram, base: RAMBase}
		set := func(a, v uint32) { d.r[(a-0x8000)/4] = v }
		ctl := uint32(0x20)
		if c.blend {
			ctl |= 4
		}
		set(0x807c, ctl)
		set(0x8084, 9<<28)
		set(0x8074, pos(c.l, c.r))
		set(0x8078, pos(c.t, c.b))
		set(0x808c, RAMBase+0x1000)
		set(0x8090, RAMBase+0x60000)
		set(0x8094, RAMBase+0x90000)
		set(0x8080, 1024)
		set(0x8098, 512)
		set(0x809c, 512)
		set(0x80a0, uint32(c.hsc))
		set(0x80a4, uint32(c.vsc))
		got := make([]byte, w*h*4)
		rng.Read(got)
		want := append([]byte(nil), got...)
		ok := d.renderVideo(got, w, h)
		if c.r >= c.l {
			if !ok {
				t.Fatalf("%+v: not drawn", c)
			}
			refVideo(&d, want, w, h)
		}
		if string(got) != string(want) {
			t.Fatalf("%+v: differs", c)
		}
	}
}
