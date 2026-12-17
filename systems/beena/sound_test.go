package beena

import "testing"

// A sample of 0 written to the PCM FIFO is played like any other: speech
// passes through 0 (ramps, quiet dither, the middle of words).
func TestPCMZeroSamples(t *testing.T) {
	var p PCM
	p.reset()
	p.write(1, 0x79, 0x50010004, 4) // 8 kHz
	for _, s := range []uint32{0x00100000, 0x00000010, 0x00000000} { // 16, 0, 0, 16, 0, 0
		p.write(3, s, 0x5001000C, 4)
	}
	want := []int16{16, 0, 0, 16, 0, 0}
	if len(p.fifo) != len(want) {
		t.Fatalf("FIFO holds %v, want %v", p.fifo, want)
	}
	for i := range want {
		if p.fifo[i] != want[i] {
			t.Fatalf("FIFO holds %v, want %v", p.fifo, want)
		}
	}
}
