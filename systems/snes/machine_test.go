package snes

import (
	"bytes"
	"testing"
)

// testROM is a 32 KB LoROM image whose program uploads a few bytes to the
// sound processor through the boot loader's protocol, then loops.
func testROM(prog []byte) []byte {
	rom := make([]byte, 0x8000)
	copy(rom, prog)
	copy(rom[0x7FC0:], "HOPPER TEST          ")
	rom[0x7FD5] = 0x20
	rom[0x7FD7] = 0x08
	rom[0x7FFC], rom[0x7FFD] = 0x00, 0x80
	return rom
}

func TestIPLUpload(t *testing.T) {
	var a APU
	a.reset()
	clock := uint64(0)
	run := func() { clock += 40000; a.runTo(clock) }
	run()
	if a.port[0] != 0xAA || a.port[1] != 0xBB {
		t.Fatalf("ready signal %X %X", a.port[0], a.port[1])
	}
	a.in[2], a.in[3], a.in[1], a.in[0] = 0x00, 0x02, 1, 0xCC
	run()
	if a.port[0] != 0xCC {
		t.Fatalf("no echo of $CC: %X", a.port[0])
	}
	prog := []byte{0x8F, 0x5A, 0xF4, 0x2F, 0xFE} // MOV $F4,#$5A; BRA -2
	for i, b := range prog {
		a.in[1], a.in[0] = b, byte(i)
		run()
		if a.port[0] != byte(i) {
			t.Fatalf("byte %d not echoed: %X", i, a.port[0])
		}
	}
	a.in[2], a.in[3], a.in[1] = 0x00, 0x02, 0
	a.in[0] = byte(len(prog)) + 2
	run()
	run()
	if !bytes.Equal(a.ram[0x200:0x205], prog) {
		t.Fatalf("RAM % X", a.ram[0x200:0x205])
	}
	if a.port[0] != 0x5A {
		t.Fatalf("program did not run: port0 %X pc %04X", a.port[0], a.cpu.PC)
	}
}

func TestSPCArithmetic(t *testing.T) {
	var a APU
	a.reset()
	a.ctrl = 0 // boot area off
	// MOV A,#$70; MOV Y,#$02; MOV X,#$10; DIV YA,X; MOV $10,A; MOV $11,Y; ADC A,#$F0; STOP
	copy(a.ram[0x300:], []byte{0xE8, 0x70, 0x8D, 0x02, 0xCD, 0x10, 0x9E, 0xC4, 0x10, 0xCB, 0x11, 0x60, 0x88, 0xF0, 0xFF})
	a.cpu.PC = 0x300
	for i := 0; i < 20 && !a.cpu.Sleep; i++ {
		a.step()
	}
	if a.ram[0x10] != 0x27 || a.ram[0x11] != 0 {
		t.Fatalf("DIV: %X r %X", a.ram[0x10], a.ram[0x11])
	}
	if a.cpu.A != 0x17 || a.cpu.PSW&fC == 0 {
		t.Fatalf("ADC: A=%X PSW=%X", a.cpu.A, a.cpu.PSW)
	}
}

func TestStateRoundTrip(t *testing.T) {
	// LDA #$81; STA $4200 (NMI on); loop: INC $10; BRA loop
	m, err := New(testROM([]byte{0xA9, 0x81, 0x8D, 0x00, 0x42, 0xE6, 0x10, 0x80, 0xFC}))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		m.RunFrame()
	}
	var buf bytes.Buffer
	if err := m.WriteState(&buf); err != nil {
		t.Fatal(err)
	}
	saved := buf.Bytes()
	m.RunFrame()
	want := m.WRAM[0x10]
	if err := m.ReadState(bytes.NewReader(saved)); err != nil {
		t.Fatal(err)
	}
	m.RunFrame()
	if m.WRAM[0x10] != want {
		t.Fatalf("after restoring: %X, want %X", m.WRAM[0x10], want)
	}
}

// TestHDMALateStart: a channel enabled in the middle of a frame goes on
// from the table address and line counter the program has set itself.
func TestHDMALateStart(t *testing.T) {
	m, err := New(testROM([]byte{0x80, 0xFE})) // BRA -2
	if err != nil {
		t.Fatal(err)
	}
	copy(m.WRAM[0x100:], []byte{2, 0x11, 1, 0x22, 0})
	m.hdmaen = 0
	m.hdmaInit()
	d := &m.dma[3]
	d.Ctrl, d.BAddr, d.A1T, d.A1B = 0, 0x2C, 0x0100, 0x7E
	d.A2A, d.NLTR = d.A1T, 1
	m.hdmaen = 1 << 3
	var got []byte
	for range 5 {
		m.hdmaLine()
		got = append(got, m.PPU.tm)
	}
	if want := []byte{0, 0x11, 0x11, 0x22, 0x22}; !bytes.Equal(got, want) {
		t.Errorf("$212C by line % x, want % x", got, want)
	}
}

// A sprite list sent by DMA leaves the OAM address in the high table.
// Writing only $2102 then starts over at the first sprite, by the high bit
// written last (Contra III never writes $2103 again).
func TestOAMAddress(t *testing.T) {
	var p PPU
	p.write(2, 0)
	p.write(3, 0)
	for range 2 {
		p.write(2, 0)
		for i := range 544 {
			p.write(4, byte(i))
		}
	}
	for i := range 512 {
		if p.OAM[i] != byte(i) {
			t.Fatalf("OAM %d is %d", i, p.OAM[i])
		}
	}
	p.write(4, 99) // 0x220 is 0x200 again
	if p.OAM[512] != 99 || p.OAM[0] != 0 {
		t.Fatal("the high table doesn't repeat")
	}
}

// TestFrameLength: a frame takes as long as the console's, whatever the
// program is doing, a DMA longer than many lines too, and so does its sound.
func TestFrameLength(t *testing.T) {
	for name, prog := range map[string][]byte{
		"loop": {0xE6, 0x10, 0x80, 0xFC}, // INC $10; BRA
		// LDA #$80; STA $4301; again: LDA #1; STA $420B; BRA again: 64 KB to WRAM each time
		"DMA": {0xA9, 0x80, 0x8D, 0x01, 0x43, 0xA9, 0x01, 0x8D, 0x0B, 0x42, 0x80, 0xF9},
	} {
		m, err := New(testROM(prog))
		if err != nil {
			t.Fatal(err)
		}
		const frames = 60
		sound := 0
		for range frames {
			m.RunFrame()
			sound += len(m.TakeAudio()) / 4
		}
		if want := frames * linesPerFrame * lineClocks * AudioRate / MasterHz; sound < want-20 || name == "loop" && sound > want+20 {
			t.Errorf("%s: %d sound samples in %d frames, want about %d", name, sound, frames, want)
		}
		if want := uint64(frames * linesPerFrame * lineClocks); m.lineStart != want {
			t.Errorf("%s: the frames took %d clocks, want %d", name, m.lineStart, want)
		}
	}
}

// TestRefresh: the program has all of a line but the refresh of work RAM.
func TestRefresh(t *testing.T) {
	// loop: INC $10; BNE loop; INC $11; BRA loop
	m, err := New(testROM([]byte{0xE6, 0x10, 0xD0, 0xFC, 0xE6, 0x11, 0x80, 0xF8}))
	if err != nil {
		t.Fatal(err)
	}
	const frames, round = 10, 60 // clocks of INC (38) and BNE (22)
	for range frames {
		m.RunFrame()
	}
	got := (int(m.WRAM[0x10]) | int(m.WRAM[0x11])<<8) * round
	all := frames * linesPerFrame * lineClocks
	if want := all - frames*linesPerFrame*refreshClocks; got > want || got < want*99/100 {
		t.Errorf("the program ran for %d of %d clocks, want about %d", got, all, want)
	}
}

// A cartridge of 1.5 MB is a chip of 1 MB and one of 512 KB: past the end
// the small one repeats, and after 2 MB all of it does.
func TestMirror(t *testing.T) {
	const kb = 1 << 10
	for _, c := range []struct{ at, size, want uint32 }{
		{100, 1536 * kb, 100},
		{1536*kb + 5, 1536 * kb, 1024*kb + 5},
		{2048*kb + 5, 1536 * kb, 5},
		{3584*kb + 5, 1536 * kb, 1024*kb + 5},
		{2048*kb + 7, 1024 * kb, 7},
		{3*1024*kb + 9, 3 * 1024 * kb, 2048*kb + 9},
		{1280*kb + 3, 1280 * kb, 1024*kb + 3},
		{70, 64, 6},
	} {
		if got := mirror(c.at, c.size); got != c.want {
			t.Errorf("mirror(%#x, %#x) = %#x, want %#x", c.at, c.size, got, c.want)
		}
	}
	rom := make([]byte, 1536*kb)
	for i := 0; i < len(rom); i += 0x8000 {
		rom[i] = byte(i >> 15)
	}
	m := &Machine{Cart: &Cart{ROM: rom}}
	if got := m.rom(0x40, 0x8000); got != 0 {
		t.Errorf("bank 40 shows bank %02x, want 00", got)
	}
}

// TestSA1Rests: an SA-1 that rests while it waits for the console wakes at
// the very clock, in the very state, that going round and round takes it to.
func TestSA1Rests(t *testing.T) {
	rom := testROM([]byte{0x80, 0xFE}) // the console does nothing
	rom[0x7FD5], rom[0x7FD6] = 0x23, 0x35
	// loop: LDA $10; CMP $11; BEQ loop; STA $11; INC $12; BRA loop
	copy(rom[0x100:], []byte{0xA5, 0x10, 0xC5, 0x11, 0xF0, 0xFA, 0x85, 0x11, 0xE6, 0x12, 0x80, 0xF4})
	start := func() *sa1 {
		m, err := New(rom)
		if err != nil {
			t.Fatal(err)
		}
		if m.sa1 == nil {
			t.Fatal("no SA-1")
		}
		for a, v := range map[uint16]byte{0x2203: 0x00, 0x2204: 0x81, 0x2229: 0xFF, 0x222A: 0xFF} {
			m.sa1.writeReg(a, v)
		}
		m.sa1.snesWrite(0, 0x2200, 0)
		return m.sa1
	}
	rests, turns := start(), start()
	rested := false
	now := uint64(0)
	for i, d := range []uint64{5000, 1, 7, 12345, 3, 100, 50001} {
		now += d
		rests.runTo(now)
		for turns.clock < now {
			turns.step()
		}
		rested = rested || rests.resting
		for _, s := range []*sa1{rests, turns} {
			s.snesWrite(0, 0x3010, byte(i+1))
		}
		if rests.clock != turns.clock || rests.cpu.PC != turns.cpu.PC || rests.iram != turns.iram {
			t.Fatalf("at %d: clock %d, PC %X; without rest %d, %X", now, rests.clock, rests.cpu.PC, turns.clock, turns.cpu.PC)
		}
	}
	if !rested {
		t.Error("it never rested")
	}
	if turns.iram[0x12] < 3 {
		t.Errorf("it saw %d changes", turns.iram[0x12])
	}
}
