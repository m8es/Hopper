package lf2000

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"testing"
)

// renderRef is Render as it was before its fast paths: the reference.
func (d *DisplayState) renderRef(dst []byte, w, h int) {
	bg := d.reg(0x8008)
	for i := 0; i < w*h; i++ {
		dst[i*4], dst[i*4+1], dst[i*4+2], dst[i*4+3] = byte(bg>>16), byte(bg>>8), byte(bg), 0xff
	}
	if d.reg(0x8000)&2 == 0 {
		return
	}
	for _, which := range []int{1, 0} {
		base := 0x8000 + uint32(which)*0x34
		ctl := d.reg(base + 0x24)
		if ctl&0x20 == 0 {
			continue
		}
		lr, tb := d.reg(base+0x0c), d.reg(base+0x10)
		left, right := int(int16(lr>>16<<4)>>4), int(int16(lr<<4)>>4)
		top, bottom := int(int16(tb>>16<<4)>>4), int(int16(tb<<4)>>4)
		hs, vs := int(int32(d.reg(base+0x28))), int(int32(d.reg(base+0x2c)))
		addr := d.reg(base + 0x38)
		format := ctl >> 16
		if hs <= 0 || hs > 4 || vs == 0 {
			continue
		}
		blend := ctl&4 != 0
		alpha := int(d.reg(base+0x30)>>28) * 17
		tpen := ctl&1 != 0
		tp := d.reg(base+0x30) & 0xffffff
		for y := top; y <= bottom && y < h; y++ {
			if y < 0 {
				continue
			}
			row := d.ramAt(addr+uint32((y-top)*vs), (right-left+1)*hs)
			if row == nil {
				break
			}
			for x := left; x <= right && x < w; x++ {
				if x < 0 {
					continue
				}
				p := row[(x-left)*hs:]
				var r, g, b, a int
				a = 255
				switch hs {
				case 4:
					b, g, r = int(p[0]), int(p[1]), int(p[2])
					if format&0x4000 == 0 {
						a = int(p[3])
					}
				case 3:
					b, g, r = int(p[0]), int(p[1]), int(p[2])
				case 2:
					v := int(binary.LittleEndian.Uint16(p))
					r, g, b = (v>>11)<<3|(v>>13), (v>>5&63)<<2|(v>>9&3), (v&31)<<3|(v>>2&7)
				case 1:
					r, g, b = int(p[0]), int(p[0]), int(p[0])
				}
				if format&0x8000 != 0 {
					r, b = b, r
				}
				if tpen && uint32(r<<16|g<<8|b) == tp {
					continue
				}
				o := dst[(y*w+x)*4:]
				if blend {
					a = a * alpha / 255
				}
				if a >= 255 {
					o[0], o[1], o[2] = byte(r), byte(g), byte(b)
				} else if a > 0 {
					o[0] = byte((r*a + int(o[0])*(255-a)) / 255)
					o[1] = byte((g*a + int(o[1])*(255-a)) / 255)
					o[2] = byte((b*a + int(o[2])*(255-a)) / 255)
				}
			}
		}
	}
}

// The fast paths draw exactly what the general loop draws.
func TestRenderFastPaths(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	ram := make([]byte, 1<<20)
	rng.Read(ram)
	const w, h = 480, 272
	for trial := 0; trial < 300; trial++ {
		var d DisplayState
		d.ram, d.base = ram, 0x1000
		d.r[0] = 2 | uint32(rng.Intn(2))<<8 | 2<<8 // on; video behind both (no video layer here)
		d.r[2] = rng.Uint32()
		for l := 0; l < 2; l++ {
			b := l * 13
			left, top := rng.Intn(600)-60, rng.Intn(340)-40
			right, bottom := left+rng.Intn(500), top+rng.Intn(300)
			d.r[b+3] = uint32(left&0xfff)<<16 | uint32(right&0xfff)
			d.r[b+4] = uint32(top&0xfff)<<16 | uint32(bottom&0xfff)
			hs := []int{1, 2, 3, 4}[rng.Intn(4)]
			d.r[b+10] = uint32(hs)
			d.r[b+11] = uint32(hs * 512)
			d.r[b+12] = rng.Uint32()
			d.r[b+14] = 0x1000 + uint32(rng.Intn(1000))
			ctl := uint32(0x20) | uint32(rng.Intn(0x10000))<<16
			if rng.Intn(2) == 0 {
				ctl |= 4
			}
			if rng.Intn(3) == 0 {
				ctl |= 1
			}
			if rng.Intn(5) == 0 {
				ctl &^= 0x20
			}
			d.r[b+9] = ctl
		}
		a, b := make([]byte, w*h*4), make([]byte, w*h*4)
		d.renderRef(a, w, h)
		d.Render(b, w, h)
		if !bytes.Equal(a, b) {
			t.Fatalf("trial %d differs", trial)
		}
	}
}

func BenchmarkRender(b *testing.B) {
	ram := make([]byte, 1<<20)
	var d DisplayState
	d.ram, d.base = ram, 0
	d.r[0] = 2 | 2<<8
	for l := 0; l < 2; l++ {
		o := l * 13
		d.r[o+3] = 479
		d.r[o+4] = 271
		d.r[o+10] = uint32(2 + 2*l)
		d.r[o+11] = uint32(480 * (2 + 2*l))
		d.r[o+9] = 0x20 | 0x4000<<16
	}
	dst := make([]byte, 480*272*4)
	b.Run("fast", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			d.Render(dst, 480, 272)
		}
	})
	b.Run("reference", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			d.renderRef(dst, 480, 272)
		}
	})
}
