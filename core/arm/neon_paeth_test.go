package arm

import (
	"encoding/binary"
	"math/rand"
	"testing"
)

// paethInsns is the loop body of libpng's png_read_filter_row_paeth4_neon
// (arm/filter_neon.S), assembled with llvm-mc.
var paethInsns = []uint32{0xf4a14fdd, 0xf4e20fdd, 0xf3c38020, 0xf3c4e0a4, 0xf3c0a7a4, 0xf3c3c724, 0xf358e7ee, 0xf35c83fa, 0xf35e63fa, 0xf35ec3fc, 0xf24881f6, 0xf3f2c22c, 0xf3b20228, 0xf350c1b4, 0xf313013c, 0xf2000804, 0xf3c08021, 0xf3c0e0a0, 0xf3c1a7a0, 0xf3c0c720, 0xf358e7ee, 0xf35c83fa, 0xf35e63fa, 0xf35ec3fc, 0xf24881f6, 0xf3f2c22c, 0xf3b21228, 0xf351c1b0, 0xf310113c, 0xf2011805, 0xf3c18022, 0xf3c1e0a1, 0xf3c2a7a1, 0xf3c1c721, 0xf358e7ee, 0xf35c83fa, 0xf35e63fa, 0xf35ec3fc, 0xf24881f6, 0xf3f2c22c, 0xf3b22228, 0xf352c1b1, 0xf311213c, 0xf2022806, 0xf3c28023, 0xf3c2e0a2, 0xf3c3a7a2, 0xf3c2c722, 0xf358e7ee, 0xf35c83fa, 0xf35e63fa, 0xf35ec3fc, 0xf24881f6, 0xf3f2c22c, 0xf3b23228, 0xf353c1b2, 0xf312313c, 0xf26341b3, 0xf2033807, 0xf4810b2d}

func paethRef(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := iabsP(p-int(a)), iabsP(p-int(b)), iabsP(p-int(c))
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}
func iabsP(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func TestNeonPaethLibpng(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for it := 0; it < 500; it++ {
		row := make([]byte, 16)
		prev := make([]byte, 16)
		rng.Read(row)
		rng.Read(prev)
		// left pixel a (d3) and upper-left c (d20) start as random state
		var a0, c0 [4]byte
		rng.Read(a0[:])
		rng.Read(c0[:])
		c := runNeon(t, func(c *CPU) {
			copy(c.Ram[0x1000:], row)
			copy(c.Ram[0x2000:], prev)
			c.R[1], c.R[2] = 0x1000, 0x2000
			c.D[3] = uint64(a0[0]) | uint64(a0[1])<<8 | uint64(a0[2])<<16 | uint64(a0[3])<<24
			c.D[20] = uint64(c0[0]) | uint64(c0[1])<<8 | uint64(c0[2])<<16 | uint64(c0[3])<<24
		}, paethInsns...)
		want := make([]byte, 16)
		a, cc := a0, c0
		for px := 0; px < 4; px++ {
			for k := 0; k < 4; k++ {
				b := prev[px*4+k]
				want[px*4+k] = row[px*4+k] + paethRef(a[k], b, cc[k])
				a[k] = want[px*4+k]
				cc[k] = b
			}
		}
		got := c.Ram[0x1010:0x1020]
		if string(got) != string(want) {
			t.Fatalf("it %d: got %x want %x (row %x prev %x a %x c %x)", it, got, want, row, prev, a0, c0)
		}
	}
}

// VST2 and VLD2 over two register pairs: the first member of each pair is
// in d and d+1, the second in d+2 and d+3 (a mixer's left and right).
func TestVLD2TwoPairs(t *testing.T) {
	ram := make([]byte, 1<<16)
	c := New(ram, 0, nil)
	c.Reset()
	c.SetCPSR(ModeUSR, 0x1f)
	c.CPACR = 0xf << 20
	c.FPEXC = 1 << 30
	binary.LittleEndian.PutUint32(ram[0x1000:], 0xf400034f)       // vst2.16 {d0-d3}, [r0]
	binary.LittleEndian.PutUint32(ram[0x1004:], 0xf421834f)       // vld2.16 {d8-d11}, [r1]
	c.D[0], c.D[1] = 0x0003_0002_0001_0000, 0x0007_0006_0005_0004 // left
	c.D[2], c.D[3] = 0x0103_0102_0101_0100, 0x0107_0106_0105_0104 // right
	c.R[0], c.R[1] = 0x2000, 0x2000
	c.Enter(0x1000)
	c.Run(2)
	for i := 0; i < 8; i++ {
		l := binary.LittleEndian.Uint16(ram[0x2000+4*i:])
		r := binary.LittleEndian.Uint16(ram[0x2002+4*i:])
		if l != uint16(i) || r != uint16(0x100+i) {
			t.Fatalf("frame %d: stored %#x %#x", i, l, r)
		}
	}
	if c.D[8] != c.D[0] || c.D[9] != c.D[1] || c.D[10] != c.D[2] || c.D[11] != c.D[3] {
		t.Errorf("loaded back %x %x %x %x", c.D[8], c.D[9], c.D[10], c.D[11])
	}
}
