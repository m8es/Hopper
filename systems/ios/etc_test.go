package ios

import (
	"encoding/binary"
	"testing"
)

func TestETC1Individual(t *testing.T) {
	// individual mode, no flip: left half colour (0x1,0x2,0x3)*17, right
	// (0x4,0x5,0x6)*17, tables 0 and 1, every pixel index 0 (+2 / +5)
	var b uint64 = 0x1<<60 | 0x4<<56 | 0x2<<52 | 0x5<<48 | 0x3<<44 | 0x6<<40 | 0<<37 | 1<<34
	data := make([]byte, 8)
	binary.BigEndian.PutUint64(data, b)
	pix, ok := decodeETC(data, 4, 4, 0x8D64)
	if !ok {
		t.Fatal("not decoded")
	}
	if got := pix[0:4]; got[0] != 17+2 || got[1] != 34+2 || got[2] != 51+2 || got[3] != 255 {
		t.Errorf("left texel %v", got)
	}
	if got := pix[3*4 : 3*4+4]; got[0] != 68+5 || got[1] != 85+5 || got[2] != 102+5 {
		t.Errorf("right texel %v", got)
	}
}

func TestETC2PlanarAndEAC(t *testing.T) {
	// planar: diff bit set, R and G in range, B overflowing (B=31, dB=+1);
	// all of O, H and V the same colour gives a flat block
	ro, gv := uint64(40), uint64(100)
	var b uint64 = 1 << 33
	b |= ro << 57                // RO
	b |= (gv >> 6) << 56         // GO bit 6
	b |= (gv & 63) << 49         // GO bits 5..0
	b |= 31<<43 | 1<<40          // B = 31, dB = +1: overflow (bits 47..43, 42..40)
	b |= (ro >> 1) << 34         // RH bits 5..1
	b |= (ro & 1) << 32          // RH bit 0
	b |= gv << 25                // GH
	b |= ro << 13                // RV
	b |= gv << 6                 // GV
	var alpha uint64 = 200 << 56 // base 200, multiplier 0
	data := make([]byte, 16)
	binary.BigEndian.PutUint64(data, alpha)
	binary.BigEndian.PutUint64(data[8:], b)
	pix, ok := decodeETC(data, 4, 4, 0x9278)
	if !ok {
		t.Fatal("not decoded")
	}
	wantR, wantG := byte(ext6(ro)), byte(ext7(gv))
	for i := 0; i < 16; i++ {
		p := pix[i*4 : i*4+4]
		if p[0] != wantR || p[1] != wantG || p[3] != 200 {
			t.Fatalf("texel %d: %v, want R %d G %d A 200", i, p, wantR, wantG)
		}
	}
}

// Each axis direction samples the middle of its own face.
func TestSampleCube(t *testing.T) {
	cube := &glTex{faces: new([6]*glTex)}
	for f := 0; f < 6; f++ {
		face := &glTex{glSurface: glSurface{w: 2, h: 2, pix: make([]byte, 16)}, wrapS: 0x812F, wrapT: 0x812F}
		for k := 0; k < 4; k++ {
			face.pix[k*4] = byte(f * 40)
			face.pix[k*4+3] = 255
		}
		cube.faces[f] = face
	}
	for f, d := range [][3]float32{{1, 0.1, 0.2}, {-1, 0.1, 0.2}, {0.1, 1, 0.2}, {0.1, -1, 0.2}, {0.1, 0.2, 1}, {0.1, 0.2, -1}} {
		c := sampleCube(cube, d[0], d[1], d[2])
		if got := int(c[0]*255 + 0.5); got != f*40 {
			t.Errorf("direction %v: face value %d, want %d", d, got, f*40)
		}
	}
}

func TestETCSize(t *testing.T) {
	for _, c := range []struct {
		w, h int
		f    uint32
		want int
	}{{256, 256, 0x8D64, 32768}, {1, 1, 0x9274, 8}, {6, 6, 0x9278, 64}, {4, 4, 0x8C00, 0}} {
		if got := etcSize(c.w, c.h, c.f); got != c.want {
			t.Errorf("etcSize(%d, %d, %#x) = %d, want %d", c.w, c.h, c.f, got, c.want)
		}
	}
}
