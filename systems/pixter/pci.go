// Package pixter emulates Fisher-Price's Pixter handhelds. Dumps come in
// the "PIXTER" (.pci) format defined by Dmitry Grinberg's preservation
// work (dmitry.gr, "Pixter"): the program ROM plus recordings of the
// melody chip's tunes, which are not emulated but played back.
package pixter

import (
	"encoding/binary"
	"errors"
	"io"
)

// Kinds of Pixter a dump is for.
const (
	KindClassic = iota + 1 // Pixter, Pixter Plus, Pixter 2.0 (6502)
	KindColor              // Pixter Color (Sharp LH75411, ARM7)
	KindMulti              // Pixter Multimedia (Sharp LH79524, ARM9)
)

// Dump is a parsed .pci file.
type Dump struct {
	Kind     int
	Melodies [][]byte // 8-bit (signed) mono at 22050 Hz; nil where absent
	Code     []byte   // "code 0": the whole ROM (console or cartridge)
	Code1    []byte   // Classic only: what the 0x2000-0x3fff window shows
}

// MelodyRate is the sample rate of the recorded melodies.
const MelodyRate = 22050

// Parse reads a .pci file:
//
//	15-byte magic ("PIXTER CLASSIC!", "PIXTER COLOR!!!", "PIXTER MULTI!!!")
//	version byte (1)
//	u32 melody count n, n u32 melody offsets (0 = none)
//	u32 code 0 offset, u32 code 1 offset (0 = none), u32 end (= file size)
//
// all little-endian, offsets from the start of the file. A melody runs to
// the next thing in the file.
func Parse(b []byte) (*Dump, error) {
	if len(b) < 24 || b[15] != 1 {
		return nil, errors.New("not a Pixter dump")
	}
	d := &Dump{}
	switch string(b[:15]) {
	case "PIXTER CLASSIC!":
		d.Kind = KindClassic
	case "PIXTER COLOR!!!":
		d.Kind = KindColor
	case "PIXTER MULTI!!!":
		d.Kind = KindMulti
	default:
		return nil, errors.New("not a Pixter dump")
	}
	n := int(binary.LittleEndian.Uint32(b[16:]))
	if n > 4096 || 20+4*n+12 > len(b) {
		return nil, errors.New("damaged Pixter dump (melody table)")
	}
	mel := make([]uint32, n)
	for i := range mel {
		mel[i] = binary.LittleEndian.Uint32(b[20+4*i:])
	}
	p := 20 + 4*n
	c0 := binary.LittleEndian.Uint32(b[p:])
	c1 := binary.LittleEndian.Uint32(b[p+4:])
	end := binary.LittleEndian.Uint32(b[p+8:])
	if end != uint32(len(b)) || c0 == 0 || c0 > end || c1 > end {
		return nil, errors.New("damaged Pixter dump (offsets)")
	}
	// every starting offset, so each piece ends at the next one
	starts := append(append([]uint32{}, mel...), c0, c1, end)
	next := func(o uint32) uint32 {
		e := end
		for _, s := range starts {
			if s > o && s < e {
				e = s
			}
		}
		return e
	}
	d.Melodies = make([][]byte, n)
	for i, o := range mel {
		if o != 0 && o < end {
			d.Melodies[i] = b[o:next(o)]
		}
	}
	d.Code = b[c0:next(c0)]
	if c1 != 0 {
		d.Code1 = b[c1:next(c1)]
	}
	return d, nil
}

// IsCart reports a cartridge dump (rather than a console's ROM): a
// Pixter Color cartridge starts with the header word 0xaa5566cc.
func (d *Dump) IsCart() bool {
	return len(d.Code) >= 4 && binary.LittleEndian.Uint32(d.Code) == 0xaa5566cc
}

// Probe reads just enough of a .pci file to tell its kind and whether it
// is a cartridge, without loading its (possibly very long) melodies.
func Probe(r io.ReaderAt) (kind int, cart bool, err error) {
	var h [20]byte
	if _, err := r.ReadAt(h[:], 0); err != nil || h[15] != 1 {
		return 0, false, errors.New("not a Pixter dump")
	}
	switch string(h[:15]) {
	case "PIXTER CLASSIC!":
		kind = KindClassic
	case "PIXTER COLOR!!!":
		kind = KindColor
	case "PIXTER MULTI!!!":
		kind = KindMulti
	default:
		return 0, false, errors.New("not a Pixter dump")
	}
	n := int64(binary.LittleEndian.Uint32(h[16:]))
	if n > 4096 {
		return 0, false, errors.New("damaged Pixter dump (melody table)")
	}
	var o [4]byte
	if _, err := r.ReadAt(o[:], 20+4*n); err != nil {
		return 0, false, err
	}
	var w [4]byte
	if _, err := r.ReadAt(w[:], int64(binary.LittleEndian.Uint32(o[:]))); err != nil {
		return 0, false, err
	}
	return kind, binary.LittleEndian.Uint32(w[:]) == 0xaa5566cc, nil
}
