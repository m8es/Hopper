package gpl32900

import (
	"math"
	"testing"
)

// raw is the inverse of tslib's sum.
func TestTouchCalRoundTrip(t *testing.T) {
	c := defaultCal
	for _, p := range [][2]float64{{0, 0}, {240, 136}, {479, 271}, {10, 250}} {
		rx, ry, ok := c.raw(p[0], p[1])
		if !ok {
			t.Fatal("no inverse")
		}
		x := (c[2] + c[0]*float64(rx) + c[1]*float64(ry)) / c[6]
		y := (c[5] + c[3]*float64(rx) + c[4]*float64(ry)) / c[6]
		if math.Abs(x-p[0]) > 1 || math.Abs(y-p[1]) > 1 {
			t.Errorf("%v -> %d,%d -> %.1f,%.1f", p, rx, ry, x, y)
		}
	}
}

// A cpio archive survives writing and reading.
func TestCpioRoundTrip(t *testing.T) {
	in := []cpioFile{{"init.project.rc", 0o100755, []byte("echo hi\n")}, {"a/b", 0o100644, []byte{1, 2, 3}}}
	out, err := readCpio(writeCpio(in))
	if err != nil || len(out) != 2 || out[0].name != "init.project.rc" || string(out[1].data) != "\x01\x02\x03" || out[0].mode != 0o100755 {
		t.Fatalf("%v %+v", err, out)
	}
}
