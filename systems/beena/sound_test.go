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

// The two FIFOs play together, mixed: one doesn't wait for the other to
// empty (Cooking Beena streams speech into the first while sounds play
// from the second).
func TestPCMFIFOsMix(t *testing.T) {
	run := func(second bool) (energy float64, left, leftFast int) {
		var p PCM
		p.reset()
		p.write(1, 0x79, 0x50010004, 4) // 8 kHz
		for i := 0; i < 50; i++ {
			w := uint32(0x10001000) // 4096, 4096: a square wave, 8 high, 8 low
			if i/4%2 == 1 {
				w = 0xf000f000
			}
			p.write(3, w, 0x5001000C, 4)
			if second {
				p.write(4, w, 0x50010010, 4)
			}
		}
		for i := 0; i < 380; i++ { // 95 samples at 8 kHz
			v := p.next()
			energy += v * v
		}
		return energy, len(p.fifo), len(p.fast)
	}
	one, _, _ := run(false)
	two, left, leftFast := run(true)
	if left > 6 || leftFast > 6 {
		t.Errorf("after 95 samples' time the FIFOs hold %d and %d: one waited for the other", left, leftFast)
	}
	if r := two / one; r < 3.5 || r > 4.5 {
		t.Errorf("the same wave in both: %.2f times the energy of one, want 4 (added)", r)
	}
}
