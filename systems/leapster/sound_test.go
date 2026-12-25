package leapster

import (
	"bytes"
	"testing"
)

// A music voice plays at 8 kHz times the note's pitch ratio. A looping
// note goes on, its playing bit set, until it is let go (it fades, then
// ends) or stopped (it ends at once); held, it is silent and not playing
// until it goes on.
func TestMusicVoice(t *testing.T) {
	m, err := New(make([]byte, 0x200000), nil)
	if err != nil {
		t.Fatal(err)
	}
	set := func(a, v uint32) { *m.reg(a) = v }
	bit := func(want uint32, when string) {
		t.Helper()
		if got := *m.reg(sndStatus) & 0xFF; got != want {
			t.Fatalf("%s: playing bits %02x, want %02x", when, got, want)
		}
	}
	later := func(ms uint64) {
		m.CPU.Cycles += ms * CPUHz / 1000
		m.updateSound()
	}
	// voice 0: sample 0x40100000..0x40100800, looping from 0x40100700
	set(0x018040C4, 0x4010)
	set(0x018040C8, 0x0000)
	set(0x01804104, 0x0800)
	set(0x01804108, 0x0700)
	set(0x01804184, 0x360)  // fades within 38 ms once let go
	set(0x0180415C, 0xA145) // four semitones up
	m.soundCommand(0x80)
	v := m.snd.v[0]
	want := uint64(0xA145) * 8000 << 16 / 0x8000 / SampleRate
	if v.step != want || !v.looping {
		t.Fatalf("step %x looping %v, want %x and true", v.step, v.looping, want)
	}
	bit(0x80, "voice 0 started")
	later(5000)
	bit(0x80, "voice 0 after five seconds")
	m.soundCommand(0x20)
	bit(0, "voice 0 held")
	later(1000)
	m.soundCommand(0x08)
	bit(0x80, "voice 0 going on")
	m.soundCommand(0x10)
	bit(0x80, "voice 0 just let go")
	later(20)
	if f := m.snd.v[0].level; f == 0 || f >= fullLevel {
		t.Fatalf("level %d while fading, want between 0 and %d", f, fullLevel)
	}
	later(25)
	bit(0, "voice 0 faded")
	m.soundCommand(0x80)
	m.soundCommand(0x40)
	bit(0, "voice 0 stopped")
}

// Voices 1 to 7 are bits 0 to 6 of the status, voice 0 bit 7: the
// BaseROM's table. In another order the music waits for the end of a
// voice it didn't stop, and the game with it.
func TestPlayingBits(t *testing.T) {
	for n, want := range []uint32{0x80, 1, 2, 4, 8, 0x10, 0x20, 0x40} {
		if playing(n) != want {
			t.Errorf("voice %d: bit %02x, want %02x", n, playing(n), want)
		}
	}
}

// A held sound has as much left to play when it goes on.
func TestHeldEffect(t *testing.T) {
	m, err := New(bytes.Repeat([]byte{0xD5}, 0x200000), nil)
	if err != nil {
		t.Fatal(err)
	}
	*m.reg(0x018040C4 + 8*5) = 0x4010
	*m.reg(0x01804104 + 8*5) = 0x4010
	*m.reg(0x01804108 + 8*5) = 8000 // a second
	m.soundCommand(0x85)
	m.CPU.Cycles += CPUHz / 4
	m.updateSound()
	m.soundCommand(0x25)
	m.CPU.Cycles += 10 * CPUHz
	m.updateSound()
	m.soundCommand(0x0D)
	if at := m.snd.v[5].endAt - m.CPU.Cycles; at != CPUHz*3/4 {
		t.Fatalf("%d cycles left, want three quarters of a second", at)
	}
}
