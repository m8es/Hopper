package leapster

// ButtonBits are the GPIO input bits (0x0180004C) the buttons pull low.
// The BaseROM's table (at 0x4008E9D8) turns each input into a logical
// key, and the logical keys are the Flash buttons its test movie names:
// LF_BUTTON_UP 0x100, DOWN 0x200, LEFT 0x400, RIGHT 0x800, A 0x1000,
// B 0x2000, HOME 0x4000, HINT 0x8000 and BRIGHT 0x80. Pet Pals bears it
// out (left and right change the pet, Hint speaks). Pause (26) and the
// volume (15, 16) were seen working; bit1..bit3 reach the inputs left
// (17, BRIGHT, and 24 and 25, whose keys no game was seen to use).
var ButtonBits = map[string]uint32{
	"up":      1 << 31,
	"down":    1 << 8,
	"left":    1 << 9,
	"right":   1 << 7,
	"a":       1 << 14,
	"b":       1 << 13,
	"hint":    1 << 28,
	"home":    1 << 29,
	"pause":   1 << 26,
	"volup":   1 << 16,
	"voldown": 1 << 15,

	"bit1": 1 << 17,
	"bit2": 1 << 24,
	"bit3": 1 << 25,
}
