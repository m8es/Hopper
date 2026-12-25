package leappad

import "testing"

// A book made for the first base units looks for the base's sounds where
// those had them; it has to find the entries of the ROM that is there.
func TestOldBaseTables(t *testing.T) {
	rom := make([]byte, 0x100000)
	for i := range rom {
		rom[i] = 0xD5 // as LeapFrog fills it
	}
	be32(rom[0x10110:], 0x48000)
	be32(rom[0x10118:], 0x58000)
	be32(rom[0x10120:], 0)
	be32(rom[0x10140:], 0)
	be32(rom[0x58000:], 0x10)
	be32(rom[0x58004:], 0x90)
	be32(rom[0x48000+4:], 0x7000)
	be32(rom[0x48000:], 0x8000)
	cart := make([]byte, 0x20000)
	be32(cart[0x10110:], 0x280000)
	be32(cart[0x10118:], 0x353000)
	be32(cart[0x10128:], 0x350000)

	m := New(cart)
	m.UseBaseROM(rom)
	entry := func(table, i uint32) uint32 {
		a := table + 4*i
		return table + (uint32(m.mem(a))<<24 | uint32(m.mem(a+1))<<16 | uint32(m.mem(a+2))<<8 | uint32(m.mem(a+3)))
	}
	for _, c := range []struct{ table, i, want uint32 }{
		{0x280000, 0, 0x50000}, {0x280000, 1, 0x4F000},
		{0x353000, 0, 0x58010}, {0x353000, 1, 0x58090},
	} {
		if got := entry(c.table, c.i); got != c.want {
			t.Errorf("entry %d of the table at %x: %x, want %x", c.i, c.table, got, c.want)
		}
	}
	if m.mem(0x58003) != 0x10 || m.mem(0x158003) != 0x10 {
		t.Error("the rest of the ROM isn't where it was")
	}

	// a later book names no such tables: its base stays as it is
	m = New(make([]byte, 0x20000))
	m.UseBaseROM(rom)
	if len(m.Base) != len(rom) {
		t.Errorf("the base grew to %x", len(m.Base))
	}
}
