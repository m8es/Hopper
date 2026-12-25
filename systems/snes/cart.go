package snes

import (
	"errors"
	"strings"
)

// Cart is a cartridge image with its layout worked out from its header.
type Cart struct {
	ROM     []byte
	HiROM   bool
	ExHiROM bool
	SRAM    []byte // battery-backed RAM (nil if none)
	Title   string
	Chip    byte // the header's chipset byte ($xFD6)
	Region  byte
	sub     byte // which custom chip it is ($xFBF)
}

// ParseROM reads a cartridge image (with or without a 512-byte copier
// header) and finds its header.
func ParseROM(b []byte) (*Cart, error) {
	if len(b)%1024 == 512 {
		b = b[512:]
	}
	if len(b) < 0x8000 {
		return nil, errors.New("too small for a cartridge image")
	}
	b = deinterleave(b)
	c := &Cart{ROM: b}
	best, at := -1, 0
	for _, h := range []int{0x7FC0, 0xFFC0, 0x40FFC0} {
		if h+0x40 > len(b) {
			continue
		}
		if s := headerScore(b, h); s > best {
			best, at = s, h
		}
	}
	if best < 0 {
		return nil, errors.New("no cartridge header found")
	}
	c.HiROM = at != 0x7FC0
	c.ExHiROM = at == 0x40FFC0
	hdr := b[at:]
	c.Title = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r >= 0x7F {
			return -1
		}
		return r
	}, string(hdr[:21])))
	c.Chip = hdr[0x16]
	c.Region = hdr[0x19]
	c.sub = b[at-1]
	if n := hdr[0x18]; n > 0 && n <= 8 {
		c.SRAM = make([]byte, 1024<<n)
	}
	return c, nil
}

// Battery reports whether the cartridge keeps its RAM.
func (c *Cart) Battery() bool {
	return c.SRAM != nil && (c.Chip&0x0F == 2 || c.Chip&0x0F == 5 || c.Chip&0x0F == 6)
}

// Coprocessor names the special chip a cartridge needs ("" for none).
func (c *Cart) Coprocessor() string {
	if c.Chip < 3 {
		return ""
	}
	switch c.Chip >> 4 {
	case 0:
		return "DSP"
	case 1:
		return "Super FX"
	case 2:
		return "OBC1"
	case 3:
		return "SA-1"
	case 4:
		return "S-DD1"
	case 5:
		return "S-RTC"
	case 0xE:
		return "Super Game Boy or Satellaview"
	case 0xF:
		if c.sub == 0x10 {
			return "Cx4"
		}
		return "a custom chip (SPC7110, ST010 or similar)"
	}
	return ""
}

// deinterleave undoes the "interleaved" layout some old copiers saved
// HiROM games in: the upper halves of the 64 KB banks first, then the
// lower halves, which puts the header at 0x7FC0 with HiROM's map mode
// in it. Other images come back as they are.
func deinterleave(b []byte) []byte {
	if len(b) < 0x20000 || len(b)%0x10000 != 0 {
		return b
	}
	lo, hi := headerScore(b, 0x7FC0), headerScore(b, 0xFFC0)
	if mode := b[0x7FC0+0x15]; mode&0x0F != 0x01 || lo < 6 || hi >= lo {
		return b
	}
	n := len(b) / 0x8000
	out := make([]byte, len(b))
	for i := 0; i < n/2; i++ {
		copy(out[i*0x10000+0x8000:], b[i*0x8000:(i+1)*0x8000])
		copy(out[i*0x10000:], b[(n/2+i)*0x8000:(n/2+i+1)*0x8000])
	}
	return out
}

// headerScore rates how much the bytes at h look like a header.
func headerScore(b []byte, h int) int {
	s := 0
	mode := b[h+0x15]
	switch {
	case h == 0x7FC0 && mode&0x0F == 0x00, h == 0x7FC0 && mode&0x0F == 0x02:
		s += 2
	case h != 0x7FC0 && (mode&0x0F == 0x01 || mode&0x0F == 0x05):
		s += 2
	}
	sum := uint16(b[h+0x1E]) | uint16(b[h+0x1F])<<8
	comp := uint16(b[h+0x1C]) | uint16(b[h+0x1D])<<8
	if sum^comp == 0xFFFF {
		s += 4
	}
	if reset := uint16(b[h+0x3C]) | uint16(b[h+0x3D])<<8; reset >= 0x8000 {
		s++
	}
	printable := 0
	for _, c := range b[h : h+21] {
		if c >= 0x20 && c < 0x7F {
			printable++
		}
	}
	if printable >= 18 {
		s++
	}
	return s
}
