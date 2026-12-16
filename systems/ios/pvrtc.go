package ios

// PVRTC (PowerVR texture compression, version 1) decoding, 4 and 2 bits
// per pixel, into RGBA rows.

import (
	"runtime"
	"sync"
)

func pvrTwiddle(ySize, xSize, y, x int) int {
	minDim, maxVal := xSize, y
	if ySize < xSize {
		minDim, maxVal = ySize, x
	}
	tw, src, dst, shift := 0, 1, 1, 0
	for src < minDim {
		if y&src != 0 {
			tw |= dst
		}
		if x&src != 0 {
			tw |= dst << 1
		}
		src <<= 1
		dst <<= 2
		shift++
	}
	maxVal >>= shift
	return tw | maxVal<<(2*shift)
}

// pvrColors returns colour A and B of a block, RGB in 5 bits and alpha in
// 4 bits.
func pvrColors(c uint32) (a, b [4]int) {
	if c&0x8000 != 0 {
		a = [4]int{int(c>>10) & 31, int(c>>5) & 31, int(c&0x1e) | int(c&0x1e)>>4, 15}
	} else {
		a = [4]int{int(c&0xf00)>>7 | int(c&0xf00)>>11, int(c&0xf0)>>3 | int(c&0xf0)>>7, int(c&0xe)<<1 | int(c&0xe)>>2, int(c&0x7000) >> 11}
	}
	if c&0x80000000 != 0 {
		b = [4]int{int(c>>26) & 31, int(c>>21) & 31, int(c>>16) & 31, 15}
	} else {
		b = [4]int{int(c&0xf000000)>>23 | int(c&0xf000000)>>27, int(c&0xf00000)>>19 | int(c&0xf00000)>>23,
			int(c&0xf0000)>>15 | int(c&0xf0000)>>19, int(c&0x70000000) >> 27}
	}
	return
}

func decodePVRTC(data []byte, w, h int, two bool) []byte {
	out := make([]byte, w*h*4)
	if w <= 0 || h <= 0 {
		return out
	}
	bw, bh := 4, 4
	if two {
		bw = 8
	}
	nbx, nby := max((w+bw-1)/bw, 2), max((h+bh-1)/bh, 2)
	if len(data) < nbx*nby*8 {
		return out
	}
	pw, ph := nbx*bw, nby*bh
	type blk struct {
		a, b [4]int
		mod  uint32
		pt   bool // punch-through / alternate mode
	}
	blocks := make([]blk, nbx*nby)
	for by := 0; by < nby; by++ {
		for bx := 0; bx < nbx; bx++ {
			o := pvrTwiddle(nby, nbx, by, bx) * 8
			mod := uint32(data[o]) | uint32(data[o+1])<<8 | uint32(data[o+2])<<16 | uint32(data[o+3])<<24
			col := uint32(data[o+4]) | uint32(data[o+5])<<8 | uint32(data[o+6])<<16 | uint32(data[o+7])<<24
			a, b := pvrColors(col)
			blocks[by*nbx+bx] = blk{a: a, b: b, mod: mod, pt: col&1 != 0}
		}
	}
	// modulation weights (out of 8) per pixel; -1 = to interpolate;
	// 10 = punch-through (weight 4, alpha 0)
	modv := make([]int8, pw*ph)
	mode := make([]int8, pw*ph) // 2bpp: 1 = H+V, 2 = H, 3 = V
	for by := 0; by < nby; by++ {
		for bx := 0; bx < nbx; bx++ {
			bk := &blocks[by*nbx+bx]
			bits := bk.mod
			if !two {
				for i := 0; i < 16; i++ {
					v := bits >> (2 * i) & 3
					var wv int8
					if bk.pt {
						wv = [4]int8{0, 4, 10, 8}[v]
					} else {
						wv = [4]int8{0, 3, 5, 8}[v]
					}
					modv[(by*4+i/4)*pw+bx*4+i%4] = wv
				}
				continue
			}
			if !bk.pt {
				for i := 0; i < 32; i++ {
					modv[(by*4+i/8)*pw+bx*8+i%8] = int8(bits>>i&1) * 8
				}
				continue
			}
			md := int8(1)
			if bits&1 != 0 {
				if bits&(1<<20) != 0 {
					md = 3
				} else {
					md = 2
				}
				if bits&(1<<21) != 0 {
					bits |= 1 << 20
				} else {
					bits &^= 1 << 20
				}
			}
			if bits&2 != 0 {
				bits |= 1
			} else {
				bits &^= 1
			}
			for y := 0; y < 4; y++ {
				for x := 0; x < 8; x++ {
					p := (by*4+y)*pw + bx*8 + x
					mode[p] = md
					if (x^y)&1 == 0 {
						modv[p] = [4]int8{0, 3, 5, 8}[bits&3]
						bits >>= 2
					} else {
						modv[p] = -1
					}
				}
			}
		}
	}
	if two {
		get := func(x, y int) int {
			x = (x%pw + pw) % pw
			y = (y%ph + ph) % ph
			return int(modv[y*pw+x])
		}
		for y := 0; y < ph; y++ {
			for x := 0; x < pw; x++ {
				p := y*pw + x
				if modv[p] != -1 {
					continue
				}
				var v int
				switch mode[p] {
				case 2:
					v = (get(x-1, y) + get(x+1, y) + 1) / 2
				case 3:
					v = (get(x, y-1) + get(x, y+1) + 1) / 2
				default:
					v = (get(x-1, y) + get(x+1, y) + get(x, y-1) + get(x, y+1) + 2) / 4
				}
				modv[p] = int8(v)
			}
		}
	}
	// the interpolated colours are recomputed for every pixel; a block's
	// colour sits at its centre
	// x*255/(31*tot) and x*255/(15*tot) as multiplications (pvrDiv)
	tot := bw * bh * 8
	mc, ma := pvrMagic(31*tot), pvrMagic(15*tot)
	rows := func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			py := y - bh/2
			by0 := floorDiv(py, bh)
			fy := py - by0*bh
			by0 = (by0%nby + nby) % nby
			by1 := (by0 + 1) % nby
			for x := 0; x < w; x++ {
				px := x - bw/2
				bx0 := floorDiv(px, bw)
				fx := px - bx0*bw
				bx0 = (bx0%nbx + nbx) % nbx
				bx1 := (bx0 + 1) % nbx
				p, q := &blocks[by0*nbx+bx0], &blocks[by0*nbx+bx1]
				r, s := &blocks[by1*nbx+bx0], &blocks[by1*nbx+bx1]
				wp, wq := (bw-fx)*(bh-fy), fx*(bh-fy)
				wr, ws := (bw-fx)*fy, fx*fy
				var ca, cb [4]int
				for k := 0; k < 4; k++ {
					ca[k] = p.a[k]*wp + q.a[k]*wq + r.a[k]*wr + s.a[k]*ws
					cb[k] = p.b[k]*wp + q.b[k]*wq + r.b[k]*wr + s.b[k]*ws
				}
				mv := int(modv[y*pw+x])
				punch := mv == 10
				if punch {
					mv = 4
				}
				o := (y*w + x) * 4
				for k := 0; k < 3; k++ {
					v := pvrDiv(ca[k]*(8-mv)+cb[k]*mv, mc)
					out[o+k] = byte(min(v, 255))
				}
				a := pvrDiv(ca[3]*(8-mv)+cb[3]*mv, ma)
				if punch {
					a = 0
				}
				out[o+3] = byte(min(a, 255))
			}
		}
	}
	// big textures (level loads) in bands, side by side
	if n := min(runtime.NumCPU(), 8, h/32); w*h >= 1<<16 && n > 1 {
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(y0, y1 int) {
				defer wg.Done()
				rows(y0, y1)
			}(h*i/n, h*(i+1)/n)
		}
		wg.Wait()
	} else {
		rows(0, h)
	}
	return out
}

// pvrMagic and pvrDiv work x*255/den out with a multiplication: exact for
// every x a block's colours can make (checked in TestPVRDiv).
func pvrMagic(den int) uint64 { return (1<<40 + uint64(den) - 1) / uint64(den) }

func pvrDiv(x int, magic uint64) int { return int(uint64(x) * 255 * magic >> 40) }

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}
