package ui

import (
	"os"
	"testing"
	"time"
)

func TestScale4K(t *testing.T) {
	a := NewApp(t.TempDir(), 1)
	a.Fullscreen = true
	src := make([]byte, 480*272*4)
	for y := 0; y < 272; y++ {
		for x := 0; x < 480; x++ {
			v := byte(0)
			if (x-240)*(x-240)+(y-136)*(y-136) < 100*100 {
				v = 255
			}
			src[(y*480+x)*4], src[(y*480+x)*4+1], src[(y*480+x)*4+2], src[(y*480+x)*4+3] = v, byte(x), 40, 255
		}
	}
	for _, f := range []int{0, 1, 2} {
		for _, rot := range []int{0, 1} {
			var s scaler
			t0 := time.Now()
			img := s.render(src, 480, 272, 1, rot, f, 3840-rot*2620, 2160)
			d := time.Since(t0)
			t.Logf("filter %d rot %d: %v passes=%d len=%d", f, rot, d, s.Passes, len(img))
			if f == 2 && rot == 0 {
				c := NewCanvas(3840, 2160)
				c.blit32(img, 3840, 2160, 0, 0)
				os.WriteFile("/tmp/scale4k.png", c.PNG(), 0o644)
			}
		}
	}
}
