package spg2xx

import "testing"

// Blending mixes by the strength in register 0x2a, only over something
// already drawn; the fade register darkens the finished line.
func TestBlendAndFade(t *testing.T) {
	m := New(make([]uint16, 0x400000))
	var line [ScreenW]uint16
	for i := range line {
		line[i] = noPixel
	}
	white, black := uint16(0x7fff), uint16(0)
	m.put(&line, 0, white, true) // nothing underneath: drawn as is
	if line[0] != white {
		t.Fatalf("blend over nothing: %#x", line[0])
	}
	line[1] = black
	m.PPU[0x2a] = 1 // half
	m.put(&line, 1, white, true)
	if c := line[1] & 31; c != 15 {
		t.Fatalf("half blend of white over black: blue %d, want 15", c)
	}
	line[2] = black
	m.PPU[0x2a] = 3 // all of the new colour
	m.put(&line, 2, white, true)
	if line[2] != white {
		t.Fatalf("full-strength blend: %#x", line[2])
	}

	// Fade: a white 16-bit bitmap line comes out darker by the fade amount.
	for i := uint32(0); i < 0x200; i++ {
		m.RAM[0x1000+i] = white
	}
	m.PPU[0x10+3] = 0x89  // page 1 on, bitmap, 16 bits per pixel
	m.PPU[0x10+4] = 0x800 // line address table
	for y := uint32(0); y < 256; y++ {
		m.RAM[0x800+y] = 0x1000
	}
	m.PPU[0x10+5] = 0x900 // high address bits: zero
	m.PPU[0x30] = 0x40
	m.renderLine(0)
	if m.frame[0] != 255-0x40 {
		t.Fatalf("faded white: %d, want %d", m.frame[0], 255-0x40)
	}
}

// Vertical compression hides lines above the start and steps through the
// page at the programmed rate.
func TestVerticalCompression(t *testing.T) {
	m := New(make([]uint16, 0x400000))
	m.PPU[0x1d] = 10   // start line
	m.PPU[0x1c] = 0x20 // 0x200 per screen line: one page line per screen line
	if _, ok := m.vcompLine(5); ok {
		t.Fatal("line above the start is shown")
	}
	if l, ok := m.vcompLine(30); !ok || l != 20 {
		t.Fatalf("line 30 shows page line %d, want 20", l)
	}
	m.PPU[0x1c] = 0x40 // two page lines per screen line: half height
	if l, _ := m.vcompLine(30); l != 40 {
		t.Fatalf("double step: page line %d, want 40", l)
	}
}
