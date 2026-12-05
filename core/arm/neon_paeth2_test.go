package arm

import (
	"encoding/binary"
	"math/rand"
	"testing"
)

// paeth2 is clang's auto-vectorised libpng Paeth filter (Thumb-2 NEON), as
// seen in Planes: Fire & Rescue. It exercises VSHL by register, whose value
// operand is Vm and shift operand Vn.
var paeth2 = []uint16{0xefc0, 0x281f, 0xffc7, 0x005f, 0xfff5, 0x23a2, 0xf9eb, 0x483f, 0xffc8, 0x4a34, 0xf9e9, 0x683f, 0xffd0, 0xaa34, 0xf9e8, 0x883f, 0xffc8, 0x6a36, 0xef4a, 0xa1f0, 0xffc8, 0x8a38, 0xffd0, 0xca36, 0xffd0, 0xea38, 0xef4c, 0xc1f0, 0xef4e, 0xe1f0, 0xff6c, 0xc8ea, 0xff6e, 0xa8ea, 0xfff9, 0xe36c, 0xffb9, 0x036a, 0xef6a, 0xa8ec, 0xef60, 0xc36e, 0xfff9, 0xa36a, 0xffb6, 0x222c, 0xff5e, 0xc1d0, 0xf9ea, 0xe83f, 0xef6c, 0xa3ea, 0xefdf, 0xc512, 0xfff6, 0xa22a, 0xef52, 0xc4ac, 0xefdf, 0xa53a, 0xff58, 0xc1b6, 0xef52, 0xa4aa, 0xff54, 0xa1bc, 0xffc8, 0x4a3e, 0xef5a, 0x48a4, 0xfff2, 0x4126, 0xf9c0, 0x480f}

func TestNeonPaethClangThumb(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	for it := 0; it < 500; it++ {
		var in [16]byte
		rng.Read(in[:])
		ram := make([]byte, 1<<16)
		c := New(ram, 0, nil)
		c.Reset()
		c.SetCPSR(ModeUSR, 0x1f)
		c.CPACR = 0xf << 20
		c.FPEXC = 1 << 30
		for i, w := range paeth2 {
			binary.LittleEndian.PutUint16(ram[0x100+2*i:], w)
		}
		copy(ram[0x1000:], in[:])
		c.R[11], c.R[9], c.R[8], c.R[10], c.R[0] = 0x1000, 0x1004, 0x1008, 0x100c, 0x1010
		c.Enter(0x101)
		c.OnUndef = func(c *CPU, pc, insn uint32) bool { t.Fatalf("undefined %08x at %#x", insn, pc); return true }
		c.Run(len(paeth2) / 2)
		for k := 0; k < 4; k++ {
			cc, a, b, raw := in[k], in[4+k], in[8+k], in[12+k]
			want := raw + paethRef(a, b, cc)
			if ram[0x1010+k] != want {
				t.Fatalf("it %d lane %d: a %d b %d c %d raw %d got %d want %d", it, k, a, b, cc, raw, ram[0x1010+k], want)
			}
		}
	}
}
