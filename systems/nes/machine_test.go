package nes

import (
	"bytes"
	"testing"
)

// tinyROM is an NROM cartridge whose program counts in RAM and turns the
// background on, for tests that need no real game.
func tinyROM() []byte {
	b := make([]byte, 16+0x8000+0x2000)
	copy(b, "NES\x1a\x02\x01\x01")
	prg := b[16:]
	code := []byte{
		0xA9, 0x08, 0x8D, 0x01, 0x20, // LDA #8; STA $2001 (background on)
		0xE6, 0x10, // loop: INC $10
		0x4C, 0x05, 0x80, // JMP loop
	}
	copy(prg, code)
	prg[0x7FFC], prg[0x7FFD] = 0x00, 0x80 // reset $8000
	prg[0x7FFA], prg[0x7FFB] = 0x40, 0x80 // NMI: RTI at $8040
	prg[0x40] = 0x40
	return b
}

func TestTinyROM(t *testing.T) {
	m, err := New(tinyROM())
	if err != nil {
		t.Fatal(err)
	}
	m.RunFrame()
	if m.RAM[0x10] == 0 {
		t.Fatal("the program did not run")
	}
	was := m.CPU.Cycles
	for i := 0; i < 100; i++ {
		m.RunFrame()
	}
	// every other frame is a dot shorter while the picture is on
	if n := m.CPU.Cycles - was; n < 2978040 || n > 2978060 {
		t.Fatalf("100 frames ran %d CPU cycles, want 2978050", n)
	}
}

func TestStateRoundTrip(t *testing.T) {
	m, _ := New(tinyROM())
	for i := 0; i < 3; i++ {
		m.RunFrame()
	}
	var buf bytes.Buffer
	if err := m.WriteState(&buf); err != nil {
		t.Fatal(err)
	}
	ram, cyc := m.RAM, m.CPU.Cycles
	m.RunFrame()
	if err := m.ReadState(bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatal(err)
	}
	if m.RAM != ram || m.CPU.Cycles != cyc {
		t.Fatal("state not restored")
	}
	m.RunFrame() // still runs
}

// MMC1 takes five writes, a bit at a time, and a write with bit 7 resets it.
func TestMMC1Serial(t *testing.T) {
	c := &Cart{PRG: make([]byte, 128<<10), CHR: make([]byte, 8192), CHRRAM: true, Mapper: 1}
	for i := range c.PRG {
		c.PRG[i] = byte(i >> 14) // the 16 KB bank number
	}
	b := newBoard(c)
	if b.readPRG(0xC000) != 7 || b.readPRG(0x8000) != 0 {
		t.Fatal("MMC1 should start with the last bank at $C000")
	}
	for _, bit := range []byte{1, 1, 0, 0, 0} { // PRG bank 3
		b.writePRG(0xE000, bit)
	}
	if b.readPRG(0x8000) != 3 {
		t.Fatalf("$8000 holds bank %d, want 3", b.readPRG(0x8000))
	}
}

type noBus struct{}

func (noBus) ReadSample(uint16) byte { return 0 }

// rises counts how often the APU's output goes up in a second.
func rises(a *APU) (n int) {
	last := 0.0
	for range CPUHz {
		a.Step(noBus{})
		if a.out > last {
			n++
		}
		last = a.out
	}
	return
}

// A sweep unit set to go down by nothing doesn't silence the first pulse
// channel ($08 in $4001, which many games write).
func TestPulse(t *testing.T) {
	for i := range uint16(2) {
		a := &APU{}
		a.Reset()
		for _, w := range [][2]uint16{{0x4015, 3}, {0x4000 + 4*i, 0xBF}, {0x4001 + 4*i, 8}, {0x4002 + 4*i, 0xFD}, {0x4003 + 4*i, 0}} {
			a.Write(w[0], byte(w[1]))
		}
		if n := rises(a); n < 439 || n > 441 { // CPUHz / 16 / 254
			t.Errorf("pulse %d sounds at %d Hz, want 440", i+1, n)
		}
	}
}

// The noise channel's register is clocked every so many CPU cycles.
func TestNoisePitch(t *testing.T) {
	a := &APU{}
	a.Reset()
	a.Write(0x4015, 8)
	a.Write(0x400C, 0x3F)
	a.Write(0x400E, 0x8F) // short noise: 93 steps of 4068 cycles
	a.Write(0x400F, 0)
	steps, last := 0, a.Noise.lfsr
	for range 4068 * 100 {
		if a.Step(noBus{}); a.Noise.lfsr != last {
			steps, last = steps+1, a.Noise.lfsr
		}
	}
	if steps < 99 || steps > 101 {
		t.Errorf("%d steps, want 100", steps)
	}
}

// A sample started again in its own interrupt ends on time every time, also
// when that is before anything else the console was waiting for.
func TestSampleInterrupts(t *testing.T) {
	b := tinyROM()
	prg := b[16:]
	copy(prg, []byte{0xA2, 0xFF, 0x9A, // LDX #$FF; TXS
		0xA9, 0x40, 0x8D, 0x17, 0x40, // no interrupt from the frame counter
		0xA9, 0x8F, 0x8D, 0x10, 0x40, 0xA9, 3, 0x8D, 0x13, 0x40, // 49 bytes, fastest
		0xA9, 0x10, 0x8D, 0x15, 0x40, 0x58, // on; CLI
		0x4C, 0x18, 0x80})
	copy(prg[0x60:], []byte{0xE6, 0x10, 0xA9, 0x10, 0x8D, 0x15, 0x40, 0x40}) // INC $10; on again; RTI
	prg[0x7FFE], prg[0x7FFF] = 0x60, 0x80
	m, err := New(b)
	if err != nil {
		t.Fatal(err)
	}
	for m.CPU.Cycles < 100*49*8*54 {
		m.RunFrame()
	}
	if n, want := int(m.RAM[0x10]), int(m.CPU.Cycles/(49*8*54)); n < want-1 || n > want+1 {
		t.Errorf("%d interrupts, want %d", n, want)
	}
}
