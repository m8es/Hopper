package arcade

import "encoding/binary"

// The Model 2 link board (837-10537 and its successors), as one cabinet
// whose link goes round to itself: 16 KB of memory shared with the game,
// and two flags. What the memory holds follows the published
// descriptions of the board's program.
//
//	00  1 once the link is up, 0 while it is being made
//	01  the role: 1 master, 2 slave, 0 relay
//	02  this cabinet's number, 03 how many there are
//	12  the size of a cabinet's data, 14 the distance between two
//	2000  the data sent, then the data of the cabinets before
type m2link struct {
	mem  [0x4000]byte
	on   byte // CN: the board runs
	flag byte // FG: from the game (its role, on the first boards)
	zfg  byte // ZFG: from the board, changes with each frame passed on
	wait int  // frames until the link is up
}

func (l *m2link) read(a uint32) uint32 {
	if a < 0x4000 {
		return binary.LittleEndian.Uint32(l.mem[a:])
	}
	return uint32(l.on|0xFE) | uint32(l.flag|^l.zfg<<7|0x7E)<<16
}

func (l *m2link) write(a, v, mask uint32) {
	if a < 0x4000 {
		for i := uint32(0); i < 4; i++ {
			if mask>>(8*i)&0xFF != 0 {
				l.mem[a+i] = byte(v >> (8 * i))
			}
		}
		return
	}
	if mask&0xFF != 0 {
		l.on = byte(v) & 1
		l.zfg, l.mem[0] = 0, 0
		if l.on == 0 {
			l.flag = 0
		} else {
			l.mem = [0x4000]byte{0: 0, 1: 2, 2: 0xFF, 3: 0xFF, 0x13: 0x0E, 0x14: 0xC0, 0x15: 0x01}
			l.wait = 60
		}
	}
	if mask&0xFF0000 != 0 {
		l.flag = byte(v>>16) & 1
	}
}

// frame passes the data round once.
func (l *m2link) frame() {
	if l.on == 0 {
		return
	}
	if l.wait > 0 {
		if l.wait--; l.wait == 0 {
			l.mem[0], l.mem[2], l.mem[3] = 1, 1, 1
		}
		return
	}
	size := int(binary.LittleEndian.Uint16(l.mem[0x12:]))
	to := 0x2000 + int(binary.LittleEndian.Uint16(l.mem[0x14:]))
	if to < 0x4000 {
		copy(l.mem[to:min(to+size, 0x4000)], l.mem[0x2000:])
	}
	l.zfg ^= 1
}
