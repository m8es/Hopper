package arcade

import "testing"

// TestCryptStream checks that the stream decrypts deterministically and
// that an address reset replays it (no game data needed).
func TestCryptStream(t *testing.T) {
	src := func(a uint32) uint16 { return uint16(a*0x9E37 + 0x1234) }
	c := &crypt5881{key: 0x31272A01, read: src}
	c.setAddrLow(0)
	c.setAddrHigh(0)
	c.setSubkey(0x1234)
	var first [16]uint16
	for i := range first {
		first[i] = c.decrypt()
	}
	c.setAddrLow(0)
	c.setAddrHigh(0)
	for i := range first {
		if v := c.decrypt(); v != first[i] {
			t.Fatalf("word %d: %04x then %04x", i, first[i], v)
		}
	}
	if blockDecrypt(0x31272A01, 0x1234, 0, 0x5555) == blockDecrypt(0x31272A01, 0x1235, 0, 0x5555) {
		t.Fatal("the sub-key changes nothing")
	}
}
