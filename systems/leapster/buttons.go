package leapster

// ButtonBits are the GPIO input bits (0x0180004C) the buttons pull low.
// The BaseROM's own table (at 0x4008E9D8) lists the 14 inputs it polls
// and gives four of them (bits 17, 28, 29 and 31) key repeat, so those
// are the d-pad. Pause (26) and the volume (15, 16) were seen working;
// which of the others are A, B, Hint and Home is not settled yet: the
// names on them are a first guess, and bit1..bit7 reach every remaining
// input by number.
var ButtonBits = map[string]uint32{
	"up":      1 << 28,
	"down":    1 << 31,
	"left":    1 << 17,
	"right":   1 << 29,
	"a":       1 << 7,
	"b":       1 << 8,
	"hint":    1 << 9,
	"home":    1 << 13,
	"pause":   1 << 26,
	"volup":   1 << 16,
	"voldown": 1 << 15,

	"bit1": 1 << 7,
	"bit2": 1 << 8,
	"bit3": 1 << 9,
	"bit4": 1 << 13,
	"bit5": 1 << 14,
	"bit6": 1 << 24,
	"bit7": 1 << 25,
}
