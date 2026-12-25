package gb

import (
	"bytes"
	"testing"
	"time"
)

// cart makes a cartridge that runs a program at 0150; at places bytes
// elsewhere (interrupts' beginnings).
func cart(t *testing.T, color bool, kind byte, program []byte, at map[int][]byte) *Machine {
	t.Helper()
	b := make([]byte, 0x20000)
	copy(b[0x100:], []byte{0x00, 0xC3, 0x50, 0x01})
	copy(b[0x104:], logo[:])
	copy(b[0x134:], "TEST")
	if color {
		b[0x143] = 0x80
	}
	b[0x147], b[0x149] = kind, 3
	copy(b[0x150:], program)
	for a, p := range at {
		copy(b[a:], p)
	}
	for i := 0; i < 8; i++ {
		b[i*0x4000+0x3FFF] = byte(i)
	}
	m, err := New(b)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func run(m *Machine, steps int) {
	for i := 0; i < steps && !m.Halted; i++ {
		m.step()
	}
}

func TestDecimal(t *testing.T) {
	bcd := func(n int) byte { return byte(n/10<<4 | n%10) }
	var c CPU
	for a := 0; a < 100; a++ {
		for b := 0; b < 100; b++ {
			c.A = bcd(a)
			c.add(bcd(b), 0)
			c.daa()
			if c.A != bcd((a+b)%100) || c.F&fC != 0 != (a+b > 99) || c.F&fZ != 0 != ((a+b)%100 == 0) {
				t.Fatalf("%d + %d = %02X, flags %02X", a, b, c.A, c.F)
			}
			c.A = bcd(a)
			c.A = c.sub(bcd(b), 0)
			c.daa()
			if c.A != bcd((a-b+100)%100) || c.F&fC != 0 != (a < b) {
				t.Fatalf("%d - %d = %02X, flags %02X", a, b, c.A, c.F)
			}
		}
	}
}

func TestFlags(t *testing.T) {
	// LD SP,FFF8; ADD SP,8; PUSH AF; LD HL,0FFF; LD BC,1; ADD HL,BC; HALT
	m := cart(t, true, 0, []byte{0x31, 0xF8, 0xFF, 0xE8, 0x08, 0xF5, 0x31, 0x00, 0xD0, 0x21, 0xFF, 0x0F, 0x01, 0x01, 0x00, 0x09, 0x76}, nil)
	run(m, 4)
	if m.SP != 0 || m.F != fH|fC {
		t.Errorf("ADD SP: %04X %02X", m.SP, m.F)
	}
	run(m, 20)
	if m.hl() != 0x1000 || m.F&(fH|fC|fN) != fH {
		t.Errorf("ADD HL: %04X %02X", m.hl(), m.F)
	}
}

// Every instruction takes as long as the hardware's.
func TestTiming(t *testing.T) {
	const x = 0 // none such, or one that waits
	cycles := [256]int{
		1, 3, 2, 2, 1, 1, 2, 1, 5, 2, 2, 2, 1, 1, 2, 1,
		x, 3, 2, 2, 1, 1, 2, 1, 3, 2, 2, 2, 1, 1, 2, 1,
		3, 3, 2, 2, 1, 1, 2, 1, 2, 2, 2, 2, 1, 1, 2, 1,
		3, 3, 2, 2, 3, 3, 3, 1, 2, 2, 2, 2, 1, 1, 2, 1}
	for i := 0x40; i < 0xC0; i++ {
		cycles[i] = 1
		if i&7 == 6 || i >= 0x70 && i < 0x78 {
			cycles[i] = 2
		}
	}
	cycles[0x76] = x
	copy(cycles[0xC0:], []int{
		5, 3, 4, 4, 6, 4, 2, 4, 2, 4, 3, x, 3, 6, 2, 4,
		5, 3, 4, x, 6, 4, 2, 4, 2, 4, 3, x, 3, x, 2, 4,
		3, 3, 2, x, x, 4, 2, 4, 4, 1, 4, x, x, x, 2, 4,
		3, 3, 2, 1, x, 4, 2, 4, 3, 2, 4, 1, x, x, 2, 4})
	for op, n := range cycles {
		if n == x {
			continue
		}
		m := cart(t, true, 0, []byte{byte(op), 0, 0xC0}, nil)
		m.PC, m.SP, m.F, m.IF = 0x150, 0xD000, 0, 0
		m.setHL(0xC100)
		m.setBC(0xC100)
		m.setDE(0xC100)
		was := m.Clock
		m.step()
		if got := int(m.Clock-was) / 4; got != n {
			t.Errorf("%02X took %d cycles, not %d", op, got, n)
		}
	}
}

func TestTimerAndHalt(t *testing.T) {
	// the timer's interrupt counts at C000; the program waits in HALT
	m := cart(t, true, 0, []byte{
		0xAF, 0xEA, 0x00, 0xC0, 0xE0, 0x0F, // XOR A; LD (C000),A; LDH (IF),A
		0x3E, 0x04, 0xE0, 0xFF, // IE = timer
		0x3E, 0x00, 0xE0, 0x06, 0x3E, 0x05, 0xE0, 0x07, // TMA 0, TAC 5: 262144 Hz
		0xFB, 0x76, 0x00, 0x18, 0xFC, // EI; HALT; NOP; JR back
	}, map[int][]byte{0x50: {0xF5, 0xFA, 0x00, 0xC0, 0x3C, 0xEA, 0x00, 0xC0, 0xF1, 0xD9}})
	for i := 0; i < 60; i++ {
		m.RunFrame()
	}
	// 1024 a second, for almost a second
	if n := int(m.WRAM[0]); n > 1029%256+8 {
		t.Errorf("%d timer interrupts, modulo 256", n)
	}
	if d := m.Clock - 0xABCC; d < 59*frameClocks || d > 60*frameClocks+100 {
		t.Errorf("60 pictures took %d clocks", d)
	}
}

func TestBanks(t *testing.T) {
	m := cart(t, true, 0x1B, nil, nil)
	for _, n := range []int{1, 5, 0, 7} {
		m.poke(0x2000, byte(n))
		if m.peek(0x7FFF) != byte(n) || m.peek(0x3FFF) != 0 {
			t.Errorf("MBC5 bank %d gives %d", n, m.peek(0x7FFF))
		}
	}
	m.poke(0xA000, 1)
	if m.peek(0xA000) != 0xFF {
		t.Error("the RAM is open at first")
	}
	m.poke(0, 0xA)
	m.poke(0x4000, 2)
	m.poke(0xA123, 0x55)
	m.poke(0x4000, 0)
	if m.peek(0xA123) == 0x55 {
		t.Error("RAM banks are the same")
	}
	m.poke(0x4000, 2)
	if m.peek(0xA123) != 0x55 || !m.RAMDirty {
		t.Error("RAM bank 2 forgot")
	}
	m = cart(t, true, 0x01, nil, nil)
	if m.poke(0x2000, 0); m.peek(0x7FFF) != 1 {
		t.Error("MBC1 bank 0 should be 1")
	}
}

func TestVideoCopyAndSpeed(t *testing.T) {
	m := cart(t, true, 0, nil, nil)
	m.poke(0xFF40, 0)
	for i := uint16(0); i < 32; i++ {
		m.poke(0xC000+i, byte(i+1))
	}
	for i, v := range []byte{0xC0, 0x00, 0x81, 0x00, 0x01} {
		m.poke(0xFF51+uint16(i), v)
	}
	if m.VRAM[0x100] != 1 || m.VRAM[0x11F] != 32 || m.peek(0xFF55) != 0xFF {
		t.Error("the copy to video memory failed")
	}
	m.poke(0xFF4D, 1)
	m.stop()
	if !m.Fast || m.peek(0xFF4D)&0x81 != 0x80 {
		t.Error("the speed didn't change")
	}
}

func TestSpriteOverBackground(t *testing.T) {
	m := cart(t, true, 0, []byte{0x18, 0xFE}, nil)
	m.poke(0xFF40, 0)
	for i := 0; i < 16; i++ {
		m.VRAM[16+i] = 0xFF // tile 1: colour 3 all over
	}
	set := func(reg uint16, n int, c uint16) {
		m.poke(reg, byte(n*2))
		m.poke(reg+1, byte(c))
		m.poke(reg, byte(n*2+1))
		m.poke(reg+1, byte(c>>8))
	}
	set(0xFF68, 0, 0x1234)
	set(0xFF6A, 7, 0x4321) // palette 1, colour 3
	copy(m.OAM[:], []byte{16 + 10, 8 + 20, 1, 1})
	m.poke(0xFF40, 0x93)
	m.RunFrame()
	m.RunFrame()
	at := func(x, y int) uint16 { return m.Picture[y*Width+x] }
	if at(19, 10) != 0x1234 || at(20, 10) != 0x4321 || at(27, 17) != 0x4321 || at(28, 17) != 0x1234 || at(20, 18) != 0x1234 {
		t.Errorf("%04X %04X %04X %04X %04X", at(19, 10), at(20, 10), at(27, 17), at(28, 17), at(20, 18))
	}
}

func TestSoundIsHeard(t *testing.T) {
	m := cart(t, true, 0, []byte{0x18, 0xFE}, nil)
	for a, v := range map[uint16]byte{0xFF11: 0x80, 0xFF12: 0xF0, 0xFF13: 0x00} {
		m.poke(a, v)
	}
	m.poke(0xFF14, 0x86) // 2048-1536: 256 Hz
	n, turns, last := 0, 0, int16(0)
	for i := 0; i < 60; i++ {
		m.RunFrame()
		b := m.TakeAudio()
		n += len(b) / 4
		for j := 0; j < len(b); j += 4 {
			v := int16(uint16(b[j]) | uint16(b[j+1])<<8)
			if last <= 0 && v > 0 {
				turns++
			}
			last = v
		}
	}
	if want := 60 * AudioRate * frameClocks / ClockHz; n < want-600 || n > want+600 {
		t.Errorf("%d samples in 60 pictures, not %d", n, want)
	}
	if turns < 250 || turns > 262 {
		t.Errorf("256 Hz came out as %d", turns)
	}
}

// A channel that is switched on but silent is a steady level, which nobody
// hears: every sample has to be measured by its own length.
func TestSilenceIsSilent(t *testing.T) {
	m := cart(t, true, 0, []byte{
		0x3E, 0xF0, 0xE0, 0x12, // LD A,F0; LDH (12),A: the first channel's converter on
		0x18, 0xFE, // JR -2
	}, nil)
	for range 60 {
		m.RunFrame()
	}
	m.TakeAudio()
	m.RunFrame()
	s := m.TakeAudio()
	for i := 4; i+1 < len(s); i += 2 {
		a, b := int16(uint16(s[i-4])|uint16(s[i-3])<<8), int16(uint16(s[i])|uint16(s[i+1])<<8)
		if d := int(a) - int(b); d > 2 || d < -2 {
			t.Fatalf("sample %d jumps from %d to %d", i/4, a, b)
		}
	}
}

func TestState(t *testing.T) {
	m := cart(t, true, 0x1B, []byte{0x21, 0x00, 0xC0, 0x34, 0x23, 0x18, 0xFC}, nil) // INC (HL) all over
	m.RunFrame()
	var b bytes.Buffer
	if err := m.WriteState(&b); err != nil {
		t.Fatal(err)
	}
	saved := append([]byte(nil), b.Bytes()...)
	m.RunFrame()
	m.RunFrame()
	want := m.State
	if err := m.ReadState(bytes.NewReader(saved)); err != nil {
		t.Fatal(err)
	}
	m.RunFrame()
	m.RunFrame()
	if m.State != want {
		t.Error("it went on differently from a state")
	}
	if m.ReadState(bytes.NewReader(saved[:100])) == nil {
		t.Error("half a state was read")
	}
}

// A program that keeps switching the screen off never ends a picture, but
// RunFrame has to come back.
func TestNoPictureEverEnds(t *testing.T) {
	m := cart(t, true, 0, []byte{
		0xAF,       // XOR A
		0xE0, 0x40, // LDH (LCDC),A
		0x3E, 0x91, // LD A,91
		0xE0, 0x40, // LDH (LCDC),A
		0x18, 0xF7, // JR to the beginning
	}, nil)
	done := make(chan bool)
	go func() {
		m.RunFrame()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("RunFrame never returned")
	}
}
