package pico

import "testing"

// The speech chip reads a uPD7759 stream from its FIFO: a 256-nibble block
// at the block's own rate, each nibble stepping the sample from the table.
func TestADPCMStream(t *testing.T) {
	var a ADPCM
	a.reset()
	a.control(0x4800) // out of reset, interrupt on
	if a.fill() != adpcmFIFO || !a.irq() {
		t.Fatalf("empty FIFO: fill %d irq %v", a.fill(), a.irq())
	}
	a.data(0x005C) // (ignored) end, then 256 nibbles with divider 28
	for i := 0; i < 20; i++ {
		a.data(0x7777) // the biggest positive step, again and again
	}
	if a.fill() != adpcmFIFO-42 {
		t.Fatalf("fill %d after 42 bytes", a.fill())
	}
	a.run(CPUHz / 100) // 10 ms
	if a.div != 28 || a.rate() != 640000/(4*29) {
		t.Fatalf("divider %d rate %d", a.div, a.rate())
	}
	if a.value <= 0 || a.state == 0 {
		t.Fatalf("value %d state %d after rising steps", a.value, a.state)
	}
	if a.status()&0x8000 == 0 {
		t.Fatal("not busy while playing")
	}
	if n := len(a.take()); n < AudioRate/100-1 || n > AudioRate/100 {
		t.Fatal("wrong number of output samples")
	}
}
