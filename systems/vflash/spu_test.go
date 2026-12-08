package vflash

import (
	"encoding/binary"
	"leapemu/core/arm"
	"testing"
)

// A voice plays its 16-bit samples, stops at its end unless it loops,
// and reports itself busy while it plays.
func TestSPUVoice(t *testing.T) {
	m := &Machine{CPU: &arm.CPU{}, ram: make([]byte, ramSize), regs: map[uint32]uint32{}}
	for i := 0; i < 64; i++ {
		binary.LittleEndian.PutUint16(m.ram[0x1000+2*i:], 1000)
	}
	set := func(n int, off, v uint32) { m.regs[spuBase+uint32(n)<<6+off] = v }
	for n, mode := range []uint32{0, 0x10} {
		set(n, 0, ramBase+0x1000)
		set(n, 4, ramBase+0x1080)
		set(n, 8, ramBase+0x1000)
		set(n, 0xc, mode)
		set(n, 0x10, 0x1000*OutRate/spuRefRate) // one sample per output sample
		set(n, 0x20, 0x00ff)                    // left only
	}
	m.spuWrite(spuBase+0x1010, 3)
	if m.spuStatus(0) == 0 || m.spuStatus(1) == 0 {
		t.Fatal("voices not playing")
	}
	m.CPU.Insns = 60 * FrameInsns / 100 // 10 ms: 320 samples
	snd := m.TakeSound()
	if len(snd) != 640 {
		t.Fatalf("got %d samples", len(snd))
	}
	if snd[0] != 2000 || snd[1] != 0 {
		t.Errorf("first frame %d %d, want 2000 0", snd[0], snd[1])
	}
	if snd[2*100] != 1000 {
		t.Errorf("after the one-shot ends got %d, want 1000", snd[2*100])
	}
	if m.spuStatus(0) != 0 || m.spuStatus(1) == 0 {
		t.Errorf("status %x %x: the one-shot should stop, the loop go on", m.spuStatus(0), m.spuStatus(1))
	}
	m.spuWrite(spuBase+0x1018, 2)
	if m.spuStatus(1) != 0 {
		t.Error("stop did not stop the voice")
	}
}
