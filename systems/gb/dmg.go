package gb

// What the original Game Boy does otherwise than the Game Boy Color, where
// that takes more than a line.

// NewOriginal makes an original Game Boy with a cartridge in. A cartridge
// that knows of the Game Boy Color plays as it does there, in shades of
// grey; one that needs it says so itself, as on the console.
func NewOriginal(c *Cart) *Machine {
	old := *c
	old.Color = false
	return NewWithCart(&old)
}

// bootPicture is what the start-up program leaves behind: Nintendo's name
// from the cartridge's own header, twice the size, in the middle of the
// screen. Some games go on from there (Turrican's hero walks over it).
func (m *Machine) bootPicture() {
	at := 0x10
	for _, b := range m.Cart.ROM[0x104:0x134] {
		for _, n := range [2]byte{b >> 4, b & 15} {
			var wide byte
			for i := 0; i < 4; i++ {
				wide |= (n >> i & 1) * 3 << (2 * i)
			}
			m.VRAM[at], m.VRAM[at+2] = wide, wide
			at += 4
		}
	}
	// the ring with an R in it
	for i, b := range [8]byte{0x3C, 0x42, 0xB9, 0xA5, 0xB9, 0xA5, 0x42, 0x3C} {
		m.VRAM[at+i*2] = b
	}
	for i := 0; i < 12; i++ {
		m.VRAM[0x1904+i] = byte(1 + i)
		m.VRAM[0x1924+i] = byte(13 + i)
	}
	m.VRAM[0x1910] = 25
}

// statGlitch: on the original, a write to STAT is for a moment as if every
// one of its interrupts had been asked for (Road Rash waits for that).
func (m *Machine) statGlitch() {
	p := &m.PPU
	if p.LCDC&0x80 != 0 && (p.Mode < 2 || p.LY == p.LYC) && !p.StatWas {
		m.IF |= irqStat
		p.StatWas = true
	}
}

// waveOpen reports whether the processor gets at the wave's RAM while the
// channel plays: on the original only just as the channel reads it.
func (a *APU) waveOpen() bool {
	c := &a.Ch[2]
	return a.period(2)-c.Timer < 2
}

// waveClash: the original spoils the start of the wave when the channel is
// set off again just as it reads.
func (a *APU) waveClash() {
	c := &a.Ch[2]
	if !c.On || c.Timer != 2 {
		return
	}
	w := a.Reg[0x20:0x30]
	if at := int((c.Pos+1)&31) >> 1; at < 4 {
		w[0] = w[at]
	} else {
		at &^= 3
		copy(w[:4], w[at:at+4])
	}
}

// firstWave is what the wave's RAM holds when the original is switched on.
// It differs a little from one to the next; this was read from one. Several
// games (R-Type, Chase H.Q., Wheel of Fortune) never put a wave there and
// play this one.
var firstWave = [16]byte{0x84, 0x40, 0x43, 0xAA, 0x2D, 0x78, 0x92, 0x3C, 0x60, 0x59, 0x59, 0xB0, 0x34, 0xB8, 0x2E, 0xDA}

// nudge is a new envelope for a channel that is playing: it moves the volume
// at once, by an accident of the chip that some games make speech with
// (Prehistorik Man).
func (c *Channel) nudge(old, v byte) {
	if old&7 == 0 {
		c.Vol++
	} else if old&8 == 0 {
		c.Vol += 2
	}
	if (old^v)&8 != 0 {
		c.Vol = 16 - c.Vol
	}
	c.Vol &= 15
}
