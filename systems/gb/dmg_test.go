package gb

import (
	"bytes"
	"testing"
)

func original(t *testing.T, kind byte, size int, code ...byte) *Machine {
	t.Helper()
	b := make([]byte, size)
	copy(b[0x104:], logo[:])
	b[0x143], b[0x147] = 0x80, kind // knows of the Color, which mustn't matter
	copy(b[0x100:], []byte{0xC3, 0x50, 0x01})
	copy(b[0x104:], logo[:])
	copy(b[0x150:], code)
	c, err := ParseROM(b)
	if err != nil {
		t.Fatal(err)
	}
	return NewOriginal(c)
}

func TestOriginal(t *testing.T) {
	m := original(t, 0, 0x8000, 0x18, 0xFE)
	if m.Color || m.A != 1 || !m.Cart.Only && m.Cart.Color {
		t.Error("not an original Game Boy")
	}
	if m.VRAM[0x1904] != 1 || m.VRAM[0x10] != 0xF0 {
		t.Error("the start-up program's picture isn't there")
	}
	// without a background the screen has colour 0's shade, not white
	m.PPU.LCDC, m.PPU.BGP = 0x80, 0xFF
	m.RunFrame()
	m.RunFrame()
	if m.Picture[80*Width+80] != 0 {
		t.Error("colour 0 isn't black where the palette says so")
	}
	m.Green = true
	if pix, _, _ := m.Screen(nil); pix[0] != 0x0F || pix[1] != 0x38 {
		t.Errorf("the green screen's darkest is %v", pix[:3])
	}
	// off, LY and LYC are no longer compared: the flag stays as it was
	for m.PPU.LY != 0x91 {
		m.tick()
	}
	m.poke(0xFF45, 0x91)
	m.poke(0xFF40, 0)
	if m.peek(0xFF44) != 0 || m.peek(0xFF41)&4 == 0 {
		t.Error("LY = LYC was forgotten as the screen went off")
	}
	// a state keeps that, and one from before it was kept still loads
	var s bytes.Buffer
	if err := m.WriteState(&s); err != nil {
		t.Fatal(err)
	}
	old := s.Bytes()[:s.Len()-(0x36+8+1)]
	m.LYSame = false
	if err := m.ReadState(bytes.NewReader(s.Bytes())); err != nil || !m.LYSame {
		t.Error("the state lost something", err)
	}
	if err := m.ReadState(bytes.NewReader(old)); err != nil {
		t.Error("an older state doesn't load:", err)
	}
}

// Two games in one cartridge: the upper bank bits sit one lower.
func TestMBC1M(t *testing.T) {
	b := make([]byte, 0x100000)
	copy(b[0x104:], logo[:])
	copy(b[0x40104:], logo[:])
	b[0x147] = 1
	for i := 0; i < len(b); i += 0x4000 {
		b[i] = byte(i / 0x4000)
	}
	m, err := New(b)
	if err != nil {
		t.Fatal(err)
	}
	m.poke(0x4000, 1)
	m.poke(0x2000, 0x12)
	m.poke(0x6000, 1)
	if lo, hi := m.peek(0), m.peek(0x4000); lo != 0x10 || hi != 0x12 {
		t.Errorf("banks %02X and %02X, want 10 and 12", lo, hi)
	}
}

func TestCamera(t *testing.T) {
	m := original(t, 0xFC, 0x8000, 0x18, 0xFE)
	m.Camera = func(w, h int, pix []uint32) bool {
		for i := range pix {
			if i%w >= w/2 {
				pix[i] = 0xFFFFFF
			}
		}
		return true
	}
	m.poke(0, 0xA)
	m.poke(0x4000, 0x10)
	m.poke(0xA002, 0x03)
	for i := 0; i < 48; i++ {
		m.poke(0xA006+uint16(i), [3]byte{0x78, 0x80, 0x88}[i%3])
	}
	m.poke(0xA000, 1)
	if m.peek(0xA000)&1 == 0 {
		t.Error("the picture is ready at once")
	}
	for i := 0; i < 20; i++ {
		m.RunFrame()
	}
	if m.peek(0xA000)&1 != 0 {
		t.Error("the picture is never ready")
	}
	m.poke(0x4000, 0)
	if l, r := m.peek(0xA100), m.peek(0xA100+15*16); l != 0xFF || m.peek(0xA101) != 0xFF || r != 0 {
		t.Errorf("the dark half is %02X and the light one %02X", l, r)
	}
}
