package dump

import (
	"encoding/binary"
	"testing"
)

// The copier is a complete G1 MBA: the slot's size and header, its CRC, and
// code at the entry. (Run on Hopper's emulated MobiGo 2 it copied a
// cartridge byte for byte; that test needs the firmware and is kept apart.)
func TestMobiGoCopierMBA(t *testing.T) {
	b, err := MobiGoCopierMBA()
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 0x214000 || string(b[:8]) != "bM_gbMQa" || !isCopier(b) {
		t.Fatal("header")
	}
	if binary.LittleEndian.Uint32(b[0x14:]) != 0x0E1A55 || binary.LittleEndian.Uint32(b[0x18:]) != 0x0C8800 {
		t.Fatal("entry or load address")
	}
	if crc16CCITT(b[:0x3C]) != binary.LittleEndian.Uint16(b[0x3C:]) {
		t.Fatal("CRC")
	}
	entry := (0x0E1A55 - 0x0C8000) * 2
	if binary.LittleEndian.Uint16(b[entry:]) != 0xDA88 { // push bp
		t.Fatalf("entry code %04x", binary.LittleEndian.Uint16(b[entry:]))
	}
	if blank(make([]byte, 1<<20)) != true {
		t.Fatal("blank")
	}
}
