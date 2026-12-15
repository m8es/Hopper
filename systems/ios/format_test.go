package ios

import (
	"math"
	"testing"

	"leapemu/core/arm"
)

// A double after one word: iOS reads it from the next two words (r3 and
// the stack), Android (AAPCS) from the next even-aligned pair.
func TestVarargsDouble(t *testing.T) {
	m := &Machine{RAM: make([]byte, 0x10000)}
	m.CPU = arm.New(m.RAM, 0, nil)
	sp := uint32(0x8000)
	m.CPU.R[13] = sp
	d := math.Float64bits(2.5)
	// iOS: r2 = format, r3 = low word, stack: high word, then 7
	m.CPU.R[3] = uint32(d)
	m.w32(sp, uint32(d>>32))
	m.w32(sp+4, 7)
	if got := m.cformat("%.2f %d", &varargs{m: m, idx: 3}, false); got != "2.50 7" {
		t.Errorf("iOS: %q", got)
	}
	// Android: r3 skipped, the pair on the stack
	m.Android = &AndroidApp{}
	m.w32(sp, uint32(d))
	m.w32(sp+4, uint32(d>>32))
	m.w32(sp+8, 7)
	if got := m.cformat("%.2f %d", &varargs{m: m, idx: 3}, false); got != "2.50 7" {
		t.Errorf("Android: %q", got)
	}
}
