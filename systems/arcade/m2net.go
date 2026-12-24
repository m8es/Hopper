package arcade

// The Model 2 network board: a Z80 and a serial controller that pass a
// block of shared memory round a ring of cabinets. Here the ring is this
// cabinet alone, its output plugged into its own input: some seconds after
// the game turns the board on the link comes up with one member, and from
// then on each frame's block comes straight back.
//
// Shared memory: 0 the link's state (0 waiting, 1 up), 1 the cabinet's
// part, 2 its number, 3 how many there are, 12h the block's size, 14h how
// far after it the next cabinet's lies; the blocks begin at 2000h.

type m2net struct {
	ram   []byte
	on    bool
	fg    uint8 // the game's flag
	zfg   uint8 // the board's: it turns over with each block received
	wait  int   // frames until the link is up
	alive bool
}

// m2NetWait is how long the ring takes to form.
const m2NetWait = 60

func (n *m2net) enable(on bool) {
	if !on {
		n.on, n.alive, n.fg, n.zfg = false, false, 0, 0
		return
	}
	if n.on {
		return
	}
	n.on, n.alive, n.wait = true, false, m2NetWait
	clear(n.ram)
	n.ram[0x01] = 2
	n.ram[0x13] = 0x0E
	n.ram[0x14], n.ram[0x15] = 0xC0, 0x01
}

// status is the board's two registers: enabled (byte 0) and the flags
// (byte 2).
func (n *m2net) status() uint32 {
	cn := uint32(0xFE)
	if n.on {
		cn = 0xFF
	}
	return cn | uint32(n.fg|(n.zfg^1)<<7|0x7E)<<16
}

func (n *m2net) frame() {
	switch {
	case !n.on:
	case !n.alive:
		n.zfg ^= 1
		n.ram[0], n.ram[2], n.ram[3] = 0, 0xFF, 0xFF
		if n.wait--; n.wait <= 0 {
			n.alive = true
			n.ram[0], n.ram[2], n.ram[3] = 1, 1, 1
		}
	default:
		size := int(n.ram[0x12]) | int(n.ram[0x13])<<8
		off := 0x2000 + (int(n.ram[0x14]) | int(n.ram[0x15])<<8)
		if off+size <= len(n.ram) {
			copy(n.ram[off:off+size], n.ram[0x2000:0x2000+size])
		}
		n.zfg ^= 1
	}
}
