package n64

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func testROM() []byte {
	rom := make([]byte, 0x101000)
	binary.BigEndian.PutUint32(rom, 0x80371240)
	copy(rom[0x20:], "HOPPER TEST")
	return rom
}

// TestNormalizeROM: the three byte orders of cartridge images come out the
// same.
func TestNormalizeROM(t *testing.T) {
	z := testROM()
	v := append([]byte(nil), z...)
	for i := 0; i+1 < len(v); i += 2 {
		v[i], v[i+1] = v[i+1], v[i]
	}
	n := append([]byte(nil), z...)
	for i := 0; i+3 < len(n); i += 4 {
		n[i], n[i+1], n[i+2], n[i+3] = n[i+3], n[i+2], n[i+1], n[i]
	}
	for _, b := range [][]byte{z, v, n} {
		out, err := NormalizeROM(b)
		if err != nil || string(out[0x20:0x2B]) != "HOPPER TEST" {
			t.Fatalf("not normalised: %v %q", err, out[0x20:0x2B])
		}
	}
	if _, err := NormalizeROM(make([]byte, 0x2000)); err == nil {
		t.Error("a file with no header was taken")
	}
}

// run puts program at 0x80001000 and runs n instructions.
func run(t *testing.T, prog []uint32, n int) *Machine {
	m, err := New(testROM())
	if err != nil {
		t.Fatal(err)
	}
	for i, w := range prog {
		binary.BigEndian.PutUint32(m.RDRAM[0x1000+i*4:], w)
	}
	m.CPU.PC = sext32(0x80001000)
	m.CPU.NPC = m.CPU.PC + 4
	m.CPU.CP0[cp0Status] = 0x241000E0 // interrupts off
	for i := 0; i < n; i++ {
		m.CPU.Step()
	}
	return m
}

// TestCPUBasics: arithmetic, a delay slot, a likely branch, 64-bit shifts,
// a load and store through kseg0 and an overflow exception.
func TestCPUBasics(t *testing.T) {
	m := run(t, []uint32{
		0x24080005, // addiu t0, zero, 5
		0x24090007, // addiu t1, zero, 7
		0x01095021, // addu t2, t0, t1        = 12
		0x11080002, // beq t0, t0, +2
		0x240B0001, // addiu t3, zero, 1  (delay slot: runs)
		0x240C0001, // addiu t4, zero, 1  (skipped)
		0x5100FFFF, // beql t0, zero, -1  (not taken: delay slot skipped)
		0x240D0001, // addiu t5, zero, 1  (nullified)
		0x000A703C, // dsll32 t6, t2, 0       = 12 << 32
		0x3C0F8000, // lui t7, 0x8000
		0xADEA0100, // sw t2, 0x100(t7)
		0x8DF80100, // lw t8, 0x100(t7)
	}, 11)
	r := m.CPU.R
	if r[10] != 12 || r[11] != 1 || r[12] != 0 || r[13] != 0 || r[14] != 12<<32 || r[24] != 12 {
		t.Errorf("t2 %d t3 %d t4 %d t5 %d t6 %#x t8 %d", r[10], r[11], r[12], r[13], r[14], r[24])
	}
	m = run(t, []uint32{
		0x3C087FFF, // lui t0, 0x7fff
		0x3508FFFF, // ori t0, t0, 0xffff
		0x21090001, // addi t1, t0, 1: overflow
	}, 3)
	if code := m.CPU.CP0[cp0Cause] >> 2 & 31; code != excOv || m.CPU.R[9] != 0 {
		t.Errorf("no overflow exception: cause %d t1 %#x", code, m.CPU.R[9])
	}
}

// TestRSPReciprocal: VRCP's table and rounding for a few inputs. Powers of
// two use the table's entry 0, 0xFFFF; with 0 there, Kirby 64 and Command &
// Conquer drew their sprites at half size.
func TestRSPReciprocal(t *testing.T) {
	for _, c := range []struct {
		in  int32
		out uint32
	}{{0, 0x7FFFFFFF}, {1, 0x7FFFC000}, {3, 0x2AAAA000}, {0x100, 0x007FFFC0}, {-1, 0x80003FFF}, {-32768, 0xFFFF0000}} {
		if got := rcp(c.in); got != c.out {
			t.Errorf("rcp(%d) = %#x, want %#x", c.in, got, c.out)
		}
	}
}

// TestStateRoundTrip: a state read back gives the same machine, which then
// runs on exactly as the original.
func TestStateRoundTrip(t *testing.T) {
	m := run(t, []uint32{0x24080005, 0x25080001, 0x1000FFFE, 0x00000000}, 50)
	var buf bytes.Buffer
	if err := m.WriteState(&buf); err != nil {
		t.Fatal(err)
	}
	m2, _ := New(testROM())
	if err := m2.ReadState(bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		m.CPU.Step()
		m2.CPU.Step()
	}
	if m.CPU.R != m2.CPU.R || m.CPU.PC != m2.CPU.PC || m.CPU.Cycles != m2.CPU.Cycles {
		t.Errorf("runs differ after restore: t0 %d vs %d", m.CPU.R[8], m2.CPU.R[8])
	}
	if m2.CPU.bus != m2 {
		t.Error("the restored processor points at the wrong machine")
	}
}

func TestZCompress(t *testing.T) {
	if zDecompress(0xFFFC) != 0x3FFFF {
		t.Fatalf("clear value %x", zDecompress(0xFFFC))
	}
	prev := uint32(0)
	for z := uint32(0); z <= 0x3FFFF; z += 7 {
		d := zDecompress(zCompress(z))
		if d > z || d < prev {
			t.Fatalf("z %x -> %x (prev %x)", z, d, prev)
		}
		prev = d
	}
}

func TestPakCRC(t *testing.T) {
	// a page of zeros checks as zero; one of 0xFF as 0xFF... per the
	// published table, all-zero data gives 0x00
	if c := pakCRC(make([]byte, 32)); c != 0 {
		t.Fatalf("zeros %02x", c)
	}
	p := blankPak()
	var sum, inv uint16
	for i := 0; i < 28; i += 2 {
		w := uint16(p[0x20+i])<<8 | uint16(p[0x21+i])
		sum += w
		inv += ^w
	}
	if p[0x3C] != byte(sum>>8) || p[0x3D] != byte(sum) || p[0x3E] != byte(inv>>8) || p[0x3F] != byte(inv) {
		t.Fatal("id checksum")
	}
}

func TestTLBEvenOdd(t *testing.T) {
	var c CPU
	c.TLB[0].mask = 0
	c.TLB[0].hi = 0                 // vpn2 0, asid 0
	c.TLB[0].lo0 = 0x100<<6 | 2 | 1 // pfn 0x100, valid, global
	c.TLB[0].lo1 = 0x200<<6 | 2 | 1
	if p, ok := c.translate(4, false); !ok || p != 0x100004 {
		t.Fatalf("even page: %x %v", p, ok)
	}
	if p, ok := c.translate(0x1008, false); !ok || p != 0x200008 {
		t.Fatalf("odd page: %x %v", p, ok)
	}
}

// TestRumblePak: with a Rumble Pak in controller 1, its ID area reads
// 0x80, the Controller Pak is out of reach, and writes at 0xC000 run the
// motor.
func TestRumblePak(t *testing.T) {
	m, err := New(testROM())
	if err != nil {
		t.Fatal(err)
	}
	m.Pads[0].Connected = true
	m.RumblePak = true
	resp := make([]byte, 33)
	m.device(0, []byte{0x02, 0x80, 0x01}, resp)
	if resp[0] != 0x80 || resp[31] != 0x80 {
		t.Fatalf("ID area read %x", resp[:4])
	}
	m.device(0, []byte{0x02, 0x00, 0x00}, resp)
	if resp[0] != 0 {
		t.Fatalf("low area read %x", resp[:4])
	}
	on := append([]byte{0x03, 0xC0, 0x1B}, make([]byte, 32)...)
	for i := 3; i < 35; i++ {
		on[i] = 1
	}
	m.device(0, on, resp)
	if !m.Motor {
		t.Fatal("motor did not start")
	}
	off := append([]byte{0x03, 0xC0, 0x1B}, make([]byte, 32)...)
	m.device(0, off, resp)
	if m.Motor {
		t.Fatal("motor did not stop")
	}
}

// After an SP DMA the address registers point past the last byte moved (no
// skip after the last row) and the length registers read 0xFF8 with the
// count cleared and the skip kept.
func TestSPDMAReadBack(t *testing.T) {
	m, err := New(testROM())
	if err != nil {
		t.Fatal(err)
	}
	m.spWrite(0, 0x0010)
	m.spWrite(1, 0x20400)
	m.spWrite(2, 16<<20|1<<12|7) // 2 rows of 8 bytes, skip 16
	if got := m.spRead(0); got != 0x20 {
		t.Errorf("mem address %x, want 20", got)
	}
	if got := m.spRead(1); got != 0x20420 {
		t.Errorf("RDRAM address %x, want 20420", got)
	}
	if got, got2 := m.spRead(2), m.spRead(3); got != 0x01000FF8 || got2 != got {
		t.Errorf("lengths %x %x, want 1000ff8", got, got2)
	}
}

// TestFlashGuess: a game missing from saveTypes that sends FlashRAM
// commands gets FlashRAM, and its 128 KB save file loads back as FlashRAM.
func TestFlashGuess(t *testing.T) {
	var s SaveData
	s.init(Header{Code: "NZZE"})
	if s.flash || !s.guessed {
		t.Fatal("default save memory should be a guess, not FlashRAM")
	}
	s.write32(0x08010000, 0xE1000000) // read status
	if !s.flash || len(s.sram) != 128<<10 {
		t.Fatalf("FlashRAM command did not switch: flash %v size %d", s.flash, len(s.sram))
	}
	b := s.Bytes()
	var s2 SaveData
	s2.init(Header{Code: "NZZE"})
	s2.Load(b)
	if !s2.flash {
		t.Fatal("128 KB save file did not load as FlashRAM")
	}
	var s3 SaveData
	s3.init(Header{Code: "NSME"}) // listed as EEPROM: never switches
	s3.write32(0x08010000, 0xE1000000)
	if s3.flash {
		t.Fatal("a listed game switched to FlashRAM")
	}
}
