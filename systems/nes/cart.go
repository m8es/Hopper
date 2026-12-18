package nes

import (
	"errors"
	"fmt"
)

// Mirroring of the PPU's two nametable pages over its four.
const (
	MirrorHorizontal = iota // $2000=$2400, $2800=$2C00 (vertical scrolling)
	MirrorVertical          // $2000=$2800, $2400=$2C00 (horizontal scrolling)
	MirrorSingleA           // all four use page A
	MirrorSingleB           // all four use page B
	MirrorFour              // four pages (the cartridge's own RAM)
)

// Cart is a cartridge from an iNES (.nes) file.
type Cart struct {
	PRG     []byte // program ROM, a multiple of 16 KB
	CHR     []byte // character ROM, or 8 KB of character RAM
	CHRRAM  bool
	Mapper  int
	Mirror  int
	Battery bool   // keeps its work RAM ($6000-$7FFF)
	Trainer []byte // 512 bytes loaded at $7000, if any
}

// ParseINES reads an iNES or NES 2.0 file.
func ParseINES(b []byte) (*Cart, error) {
	if len(b) < 16 || string(b[:4]) != "NES\x1a" {
		return nil, errors.New("not an iNES file (.nes)")
	}
	prg := int(b[4]) * 16384
	chr := int(b[5]) * 8192
	f6, f7 := b[6], b[7]
	c := &Cart{Mapper: int(f6>>4) | int(f7&0xF0), Battery: f6&2 != 0}
	nes2 := f7&0x0C == 0x08
	if nes2 {
		c.Mapper |= int(b[8]&0x0F) << 8
		prg += int(b[9]&0x0F) << 8 * 16384
		chr += int(b[9]>>4) << 8 * 8192
	} else if string(b[12:16]) != "\x00\x00\x00\x00" {
		// "DiskDude!" and similar junk in old dumps: only the low nibble
		// of the mapper number is meant
		c.Mapper &= 0x0F
	}
	switch {
	case f6&8 != 0:
		c.Mirror = MirrorFour
	case f6&1 != 0:
		c.Mirror = MirrorVertical
	default:
		c.Mirror = MirrorHorizontal
	}
	o := 16
	if f6&4 != 0 {
		if len(b) < o+512 {
			return nil, errors.New("the file ends inside its trainer")
		}
		c.Trainer = b[o : o+512]
		o += 512
	}
	if prg == 0 || len(b) < o+prg {
		return nil, fmt.Errorf("the file is shorter than its %d KB of program", prg/1024)
	}
	c.PRG = append([]byte(nil), b[o:o+prg]...)
	o += prg
	if chr == 0 {
		c.CHR, c.CHRRAM = make([]byte, 8192), true
	} else {
		if len(b) < o+chr {
			chr = (len(b) - o) / 8192 * 8192
			if chr == 0 {
				return nil, errors.New("the file ends before its character data")
			}
		}
		c.CHR = append([]byte(nil), b[o:o+chr]...)
	}
	return c, nil
}
