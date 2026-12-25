package leapster

import "testing"

// Blue is in a pixel's low nibble, red in its high one: the flags the games
// ask for the country with come out right (and SpongeBob yellow).
func TestPixelColours(t *testing.T) {
	for p, want := range map[uint32]uint32{0x00F: 0x0000FF, 0x0F0: 0x00FF00, 0xF00: 0xFF0000, 0xFF0: 0xFFFF00} {
		if got := rgb12(p); got != want {
			t.Errorf("pixel %03x is %06x, not %06x", p, got, want)
		}
	}
}
