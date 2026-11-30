package lf2000

import (
	"os"
	"testing"
)

// The ECC routine must agree with what the firmware's kernel wrote into a
// real storage image (set LEAPEMU_NAND to one to run this check).
func TestSoftECCAgainstKernel(t *testing.T) {
	path := os.Getenv("LEAPEMU_NAND")
	if path == "" {
		t.Skip("LEAPEMU_NAND not set")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n := NewNAND1G()
	if err := n.Load(f); err != nil {
		t.Fatal(err)
	}
	checked, bad := 0, 0
	for _, pg := range n.data {
		oob := pg[n.PageSize:]
		if oob[40] == 0xff && oob[41] == 0xff && oob[42] == 0xff {
			continue
		}
		for c := 0; c < 8; c++ {
			e := softECC(pg[c*256:])
			checked++
			if e[0] != oob[40+c*3] || e[1] != oob[41+c*3] || e[2] != oob[42+c*3] {
				if bad < 3 {
					t.Logf("chunk %d: got % x want % x", c, e, oob[40+c*3:43+c*3])
				}
				bad++
			}
		}
		if checked > 40000 {
			break
		}
	}
	if checked == 0 || bad != 0 {
		t.Fatalf("%d of %d ECC chunks differ", bad, checked)
	}
	t.Logf("%d chunks agree", checked)
}

func TestTiltAndShake(t *testing.T) {
	m := New()
	if x, y, z := m.accel(); x != 0 || y != 0 || z != 64 {
		t.Fatalf("at rest: %d %d %d", x, y, z)
	}
	m.SetTilt(0.5, 0) // right edge down
	if x, y, z := m.accel(); x != -32 || y != 0 || z < 54 || z > 56 {
		t.Errorf("tilted right: %d %d %d", x, y, z)
	}
	m.SetTilt(0, -0.5) // top edge down
	if x, y, _ := m.accel(); x != 0 || y != -32 {
		t.Errorf("tilted away: %d %d", x, y)
	}
	m.SetTilt(2, 2) // over-asked: stays a unit vector
	g := m.Gravity
	if n := g[0]*g[0] + g[1]*g[1] + g[2]*g[2]; n < 0.99 || n > 1.01 {
		t.Errorf("gravity is not 1 g: %v", g)
	}
	m.SetTilt(0, 0)
	m.Shake(1e9)
	m.accelSample()
	x1, _, _ := m.accel()
	m.accelSample()
	x2, _, _ := m.accel()
	if x1 == x2 || x1 == 0 {
		t.Errorf("shake does not swing: %d then %d", x1, x2)
	}
}
