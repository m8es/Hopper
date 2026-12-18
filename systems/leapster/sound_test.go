package leapster

import "testing"

// A music voice plays at the instrument's rate times the note's pitch
// ratio, and a looping note reports its end after one pass but goes on
// sounding until it is stopped.
func TestMusicVoice(t *testing.T) {
	m, err := New(make([]byte, 0x200000), nil)
	if err != nil {
		t.Fatal(err)
	}
	set := func(a, v uint32) { *m.reg(a) = v }
	// voice 0: sample 0x40100000..0x40100800, looping from 0x40100700
	set(0x018040C4, 0x4010)
	set(0x018040C8, 0x0000)
	set(0x01804104, 0x0800)
	set(0x01804108, 0x0700)
	set(0x01804184, 0x400)  // 8 kHz
	set(0x0180415C, 0xA145) // four semitones up
	m.soundCommand(0x80)
	v := m.snd.v[0]
	want := uint64(0x400) * 0xA145 * 8000 << 16 / 0x400 / 0x8000 / SampleRate
	if v.step != want || !v.looping {
		t.Fatalf("step %x looping %v, want %x and true", v.step, v.looping, want)
	}
	if *m.reg(sndStatus)&1 == 0 {
		t.Fatal("voice 0 not reported playing")
	}
	m.CPU.Cycles = v.endAt
	m.updateSound()
	if *m.reg(sndStatus)&1 != 0 || !m.snd.v[0].on {
		t.Fatalf("after one pass: status %x, on %v; want the bit clear and the note still on", *m.reg(sndStatus), m.snd.v[0].on)
	}
	m.soundCommand(0x40)
	if m.snd.v[0].on {
		t.Fatal("stop left the note on")
	}
}
