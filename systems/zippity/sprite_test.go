package zippity

import "testing"

// A colour-code-3 sprite of 16 bits a pixel and one of 6 bits a pixel, with
// their pictures counted from the segment at PPU 0x080.
func TestSpritePictures(t *testing.T) {
	m := testMachine()
	const seg = 0x100000
	m.ppu[0x080/4] = seg
	m.ppu[0x108/4] = 1 | 1<<8 // on, 4 entries
	// palette bank 2 (entries 512-767): 5 is red, 6 is green, 7 see-through
	m.ppu[0x1000/4+(512+5)/2] |= 0x7C00 << 16
	m.ppu[0x1000/4+(512+6)/2] = 0x03E0
	m.ppu[0x1000/4+(512+7)/2] |= 0x8000 << 16
	entry := func(i int, off, a0, x, y uint32) {
		e := m.ppu[0x2000/4+8*i:]
		e[0] = off&0xFFFF | x<<16
		e[1] = y | a0<<16
		e[2] = off>>16&0x7F | 63<<8 | (x+7)<<16 // bank bit 0 clear, solid
		e[3] = y + 7
	}
	// a0: colour code 3, 8x8, depth 2, bank bit 1 (b15): bank 2
	entry(0, 0x1000, 0x8003|2<<12, 10, 10)
	// 16 bits a pixel: every other line; red, solid, then index 7 (clear)
	for i := 0; i < 8*4; i++ {
		v := uint16(0x7F05)
		if i%8 == 7 {
			v = 0x7F07
		}
		m.RAM[seg+0x1000+2*i], m.RAM[seg+0x1000+2*i+1] = byte(v), byte(v>>8)
	}
	// 6 bits a pixel (b12): every line, first pixel in the top bits,
	// green (6) but for the last pixel of the first row, colour 0 (clear),
	// at depth 3 (b12-13); palette field 0 of bank 2
	entry(1, 0x2000, 0x8003|3<<12, 30, 10)
	for i := 0; i < 16; i++ { // 4 pixels in each 3 bytes: 000110 x4
		copy(m.RAM[seg+0x2000+3*i:], []byte{0x18, 0x61, 0x86})
	}
	m.RAM[seg+0x2000+5] = 0x80 // pixel 7 of row 0: 000000
	pix := make([]uint32, ScreenW*ScreenH)
	for d := uint32(0); d < 4; d++ {
		m.drawSprites(pix, ScreenW, d)
	}
	if c := pix[12*ScreenW+12]; c != 0xFF0000 {
		t.Errorf("16-bit sprite pixel = %06x, want red", c)
	}
	if c := pix[12*ScreenW+17]; c != 0 {
		t.Errorf("see-through palette entry drawn as %06x", c)
	}
	if c := pix[17*ScreenW+32]; c != 0x00FF00 {
		t.Errorf("6-bit sprite pixel = %06x, want green", c)
	}
	if c := pix[10*ScreenW+36]; c != 0x00FF00 {
		t.Errorf("6-bit sprite pixel 6 = %06x, want green", c)
	}
	if c := pix[10*ScreenW+37]; c != 0 {
		t.Errorf("6-bit colour 0 drawn as %06x", c)
	}
}
