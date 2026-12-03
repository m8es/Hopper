package gpl32900

import (
	"math/rand"
	"testing"
)

// The quarter-turn shortcut draws the same pixels as the general path.
func TestSpriteQuarterMatchesGeneral(t *testing.T) {
	m := New()
	rng := rand.New(rand.NewSource(1))
	const data = 0x100000
	for i := 0; i < 256*256*4; i++ {
		m.RAM[data+i] = byte(rng.Intn(256))
	}
	r := &m.ppu.r
	r[ppuEnable] = 1
	r[0x108/4] = 1 | 0x40 | 0x80 | 0x10 | 1<<8 | 1<<20 // on, rotate, zoom, direct, 4 sprites, large sizes
	r[0x1f8/4] = 8                                     // sprites are RGBA
	for k := 0; k < 256; k++ {
		r[0x1000/4+k] = uint32(rng.Intn(0x10000))
	}
	for _, rot := range []uint32{0, 16, 32, 48} {
		for flip := uint32(0); flip < 4; flip++ {
			for _, size := range []uint32{0x00, 0x30, 0x70, 0xb0, 0xe0, 0xd0} {
				for _, color := range []uint32{3, 1} {
					for _, large := range []bool{false, true} {
						clear(r[0x2000/4 : 0x2000/4+16])
						clear(r[0x6000/4 : 0x6000/4+4])
						x, y := uint32(rng.Intn(200)-100)&0x3ff, uint32(rng.Intn(160)-80)&0x3ff
						r[0x2000/4] = (data/16)&0xffff | (x|rot<<10)<<16
						r[0x2000/4+1] = y | 32<<10 | (3<<12|flip<<2|size|color)<<16
						r[0x2000/4+2] = data / 16 >> 16
						if large {
							r[0x6000/4] = 1 << 18
						}
						generalSprites = false
						m.renderPPU()
						fast := append([]uint32(nil), m.ppu.pix...)
						generalSprites = true
						m.renderPPU()
						generalSprites = false
						drawn := 0
						for _, c := range fast {
							if c != 0 {
								drawn++
							}
						}
						if drawn < 8 {
							t.Fatalf("rot %d size %x: only %d pixels drawn", rot, size, drawn)
						}
						for i := range fast {
							if fast[i] != m.ppu.pix[i] {
								t.Fatalf("rot %d flip %d size %x color %d large %v: pixel %d,%d differs", rot, flip, size, color, large, i%ScreenW, i/ScreenW)
							}
						}
					}
				}
			}
		}
	}
}
