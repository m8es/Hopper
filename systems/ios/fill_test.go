package ios

import "testing"

// fillBytes sets exactly the bytes it is given, for every length and
// value (zero takes another road).
func TestFillBytes(t *testing.T) {
	for _, n := range []int{0, 1, 63, 64, 65, 100, 4096, 70000} {
		for _, c := range []byte{0, 7, 0xff} {
			buf := make([]byte, n+2)
			for i := range buf {
				buf[i] = 0x5a
			}
			fillBytes(buf[1:n+1], c)
			if buf[0] != 0x5a || buf[n+1] != 0x5a {
				t.Fatalf("n %d c %d: wrote outside", n, c)
			}
			for i := 1; i <= n; i++ {
				if buf[i] != c {
					t.Fatalf("n %d c %d: byte %d is %d", n, c, i-1, buf[i])
				}
			}
		}
	}
}
