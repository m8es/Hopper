package ios

import "testing"

// pvrDiv gives what the division gives, for every value a block's
// colours can make (four corners' 5-bit colours, weighted, then the
// modulation weights out of 8).
func TestPVRDiv(t *testing.T) {
	for _, tot := range []int{4 * 4 * 8, 8 * 4 * 8} {
		for _, top := range []int{31, 15} {
			den := top * tot
			m := pvrMagic(den)
			for x := 0; x <= top*tot*8; x++ {
				if got, want := pvrDiv(x, m), x*255/den; got != want {
					t.Fatalf("%d*255/%d: %d, want %d", x, den, got, want)
				}
			}
		}
	}
}
