package leapster

// ButtonBits are the GPIO input bits (0x0180004C) the buttons pull low.
// The BaseROM's table (at 0x4008E9D8) turns each input into a logical
// key, and the logical keys are the Flash buttons the games' ActionScript
// names: LF_BUTTON_UP 0x100, DOWN 0x200, LEFT 0x400, RIGHT 0x800, A
// 0x1000, B 0x2000, HOME 0x4000, HINT 0x8000, BRIGHT 0x80, VOLUME_UP
// 0x10000 and VOLUME_DOWN 0x20000. Inputs 24-26 give 0x1000000-0x4000000
// in the table, which the games know as CONTRAST_DOWN 0x100000,
// CONTRAST_UP 0x200000 and PAUSE 0x400000 (Cars 2's constants). Pet Pals
// bears the d-pad and Hint out; Pause and the volume were seen working.
var ButtonBits = map[string]uint32{
	"up":           1 << 31,
	"down":         1 << 8,
	"left":         1 << 9,
	"right":        1 << 7,
	"a":            1 << 14,
	"b":            1 << 13,
	"hint":         1 << 28,
	"home":         1 << 29,
	"pause":        1 << 26,
	"volup":        1 << 16,
	"voldown":      1 << 15,
	"bright":       1 << 17,
	"contrastdown": 1 << 24,
	"contrastup":   1 << 25,
}
