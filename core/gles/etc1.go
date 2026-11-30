package gles

// ETC1 (GL_ETC1_RGB8_OES) texture decoding: 4x4 pixel blocks of 8 bytes.

var etc1Mod = [8][2]int{{2, 8}, {5, 17}, {9, 29}, {13, 42}, {18, 60}, {24, 80}, {33, 106}, {47, 183}}

func decodeETC1(t *texture, data []byte) {
	bw, bh := (t.w+3)/4, (t.h+3)/4
	clamp := func(v int) byte {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return byte(v)
	}
	for by := 0; by < bh; by++ {
		for bx := 0; bx < bw; bx++ {
			o := (by*bw + bx) * 8
			if o+8 > len(data) {
				return
			}
			b := data[o : o+8]
			var base [2][3]int
			if b[3]&2 == 0 { // two independent 4-bit colours
				for c := 0; c < 3; c++ {
					base[0][c] = int(b[c]>>4) * 17
					base[1][c] = int(b[c]&15) * 17
				}
			} else { // 5-bit colour plus signed 3-bit difference
				for c := 0; c < 3; c++ {
					v := int(b[c] >> 3)
					d := int(b[c] & 7)
					if d >= 4 {
						d -= 8
					}
					w := (v + d) & 31
					base[0][c] = v<<3 | v>>2
					base[1][c] = w<<3 | w>>2
				}
			}
			tab := [2]int{int(b[3] >> 5), int(b[3] >> 2 & 7)}
			flip := b[3]&1 != 0
			bits := uint32(b[4])<<24 | uint32(b[5])<<16 | uint32(b[6])<<8 | uint32(b[7])
			for i := uint(0); i < 16; i++ {
				x, y := int(i/4), int(i%4)
				sub := 0
				if (flip && y >= 2) || (!flip && x >= 2) {
					sub = 1
				}
				m := etc1Mod[tab[sub]][bits>>i&1]
				if bits>>(16+i)&1 != 0 {
					m = -m
				}
				px, py := bx*4+x, by*4+y
				if px >= t.w || py >= t.h {
					continue
				}
				d := t.pix[(py*t.w+px)*4:]
				d[0], d[1], d[2], d[3] = clamp(base[sub][0]+m), clamp(base[sub][1]+m), clamp(base[sub][2]+m), 255
			}
		}
	}
}
