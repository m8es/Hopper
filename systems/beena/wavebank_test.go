package beena

import (
	"math"
	"os"
	"testing"
)

// BEENA_WAVE=the wave ROM (9h0-0008.midipcm)
func TestWaveROM(t *testing.T) {
	if ParseWaveROM(make([]byte, 0x8000)) != nil || ParseWaveROM(nil) != nil {
		t.Fatal("an empty ROM decoded")
	}
	p := os.Getenv("BEENA_WAVE")
	if p == "" {
		t.Skip("BEENA_WAVE not set")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	wb := ParseWaveROM(b)
	if wb == nil {
		t.Fatal("not decoded")
	}
	// a single-cycle wave (32 samples, root key 77) plays at the root key's
	// pitch: 698.46 Hz
	r := wb.region(27, false, 70)
	if r == nil || r.root != 77 || r.loop != 32 {
		t.Fatalf("%+v", r)
	}
	if f := waveRate * r.tune / float64(r.loop); f < 690 || f > 706 {
		t.Errorf("pitch %.1f Hz", f)
	}
	// the violin's vibrato: about 10 cents either way, starting at once
	if r := wb.region(40, false, 60); r.vib == nil || r.vib.delay > OutRate/10 {
		t.Fatalf("violin vibrato %+v", r.vib)
	} else {
		var sv sVoice
		sv.start(r)
		lo, hi := 0.0, 0.0
		for i := 0; i < OutRate; i++ {
			sv.out(60, true, wb)
			lo, hi = math.Min(lo, sv.vib), math.Max(hi, sv.vib)
		}
		if c := 1200 * math.Log2(1+hi); c < 8 || c > 12 || lo > -0.004 {
			t.Errorf("vibrato %.1f cents (%.4f..%.4f)", c, lo, hi)
		}
	}
	// every program and drum plays something that sounds
	for p := 0; p < 128; p++ {
		for _, n := range []byte{36, 60, 84} {
			var sv sVoice
			sv.start(wb.region(byte(p), false, n))
			peak := 0.0
			for i := 0; i < 4800; i++ {
				x, ok := sv.out(float64(n), true, wb)
				if !ok {
					break
				}
				if x > peak {
					peak = x
				}
			}
			if peak < 0.02 {
				t.Errorf("program %d note %d: silent (%.3f)", p, n, peak)
			}
		}
	}
	for n := byte(35); n < 82; n++ {
		if wb.region(0, true, n) == nil {
			t.Errorf("drum %d", n)
		}
	}
}
