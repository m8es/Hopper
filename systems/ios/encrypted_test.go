package ios

import (
	"encoding/binary"
	"testing"
)

// machoEncrypted finds LC_ENCRYPTION_INFO's cryptid in the slice Hopper
// runs, thin or inside a fat file, from the header alone.
func TestMachoEncrypted(t *testing.T) {
	le, be := binary.LittleEndian, binary.BigEndian
	thin := func(cryptid uint32) []byte {
		h := make([]byte, 28+12+20)
		le.PutUint32(h, machoMagic32)
		le.PutUint32(h[4:], cpuTypeARM)
		le.PutUint32(h[16:], 2)    // ncmds
		le.PutUint32(h[20:], 32)   // sizeofcmds
		le.PutUint32(h[28:], 0x1b) // LC_UUID-ish filler, 12 bytes
		le.PutUint32(h[32:], 12)
		le.PutUint32(h[40:], lcEncryption)
		le.PutUint32(h[44:], 20)
		le.PutUint32(h[56:], cryptid)
		return h
	}
	if machoEncrypted(thin(0)) || !machoEncrypted(thin(1)) {
		t.Fatal("thin file read wrong")
	}
	if n, done := machoHeaderNeed(thin(1)); done || n != 60 {
		t.Fatalf("thin need %d %v", n, done)
	}
	// fat: an encrypted armv7s slice first, then a decrypted armv7 slice
	// (the one Hopper runs) at 0x1000
	fat := make([]byte, 0x1000)
	be.PutUint32(fat, fatMagic)
	be.PutUint32(fat[4:], 2)
	be.PutUint32(fat[8:], cpuTypeARM)
	be.PutUint32(fat[12:], cpuSubtypeV7S)
	be.PutUint32(fat[16:], 0x100)
	be.PutUint32(fat[20:], 60)
	be.PutUint32(fat[28:], cpuTypeARM)
	be.PutUint32(fat[32:], cpuSubtypeV7)
	be.PutUint32(fat[36:], 0x1000)
	be.PutUint32(fat[40:], 60)
	copy(fat[0x100:], thin(1))
	if n, done := machoHeaderNeed(fat); done || n != 0x1000+4096 {
		t.Fatalf("fat need before the slice %#x %v", n, done)
	}
	full := append(append([]byte(nil), fat...), thin(0)...)
	if machoEncrypted(full) {
		t.Error("the armv7 slice is not encrypted")
	}
	full = append(append([]byte(nil), fat...), thin(7)...)
	if !machoEncrypted(full) {
		t.Error("the armv7 slice is encrypted")
	}
	if machoEncrypted([]byte("not a mach-o file at all, really")) {
		t.Error("junk read as encrypted")
	}
}
