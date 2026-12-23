package arcade

// The Model 3 network board, as one cabinet linked to itself. Le Mans 24
// will not start without it. What the board does here follows the
// published behaviour of Supermodel's simulated board (facts only):
//
//   - 0xC0000000-C000FFFF: the shared memory the PowerPC sees (each byte
//     at its address XOR 2 in the board's little-endian buffer); the
//     board works on one bank and the PowerPC on the other, swapped each
//     frame.
//   - 0xC0010000-C001FFFF: registers, numbered by (address & 0x1FF) / 2:
//     0x00 the interrupt acknowledge, 0x88 and 0x8A two status words,
//     and 0xC0 run (non-zero) or reset (zero).
//   - 0xC0020000-C003FFFF: the board's own RAM, a byte for each two
//     addresses; the games put their role and segment sizes there.
//
// Started, the board clears its memory, finds itself alone on the ring
// (the only machine, numbered 0) and reports the link up; then each frame
// it counts, passes its segment round the ring to itself, and swaps the
// banks.

import "encoding/binary"

type netState int

const (
	netStart netState = iota
	netInit
	netTesting
	netReady
)

type m3net struct {
	buf      [0x20000]byte // two banks of shared memory
	ram      [0x10000]byte // the board's RAM
	cpuBank  int           // the bank the PowerPC sees: 0 or 0x10000
	running  bool
	state    netState
	irqAck   uint16
	status0  uint16
	status1  uint16
	counter  uint16
	segSize  int
	typeTwo  bool // Le Mans 24, Virtual On 2, Dirt Devils
	dirtDvls bool
}

func (n *m3net) boardBank() []byte { return n.buf[0x10000-n.cpuBank:][:0x10000] }
func (n *m3net) cpuMem() []byte    { return n.buf[n.cpuBank:][:0x10000] }

// ram16 reads the board's RAM as the board does (little-endian).
func (n *m3net) ram16(o int) uint16 { return binary.LittleEndian.Uint16(n.ram[o:]) }

// put16 writes a word of the board's bank as the board does; flip
// byte-swaps it first.
func (n *m3net) put16(o int, v uint16, flip bool) {
	if flip {
		v = v>>8 | v<<8
	}
	binary.LittleEndian.PutUint16(n.boardBank()[o:], v)
}

func (n *m3net) reg(r uint32) uint16 {
	if !n.running {
		return 0
	}
	switch r {
	case 0x00:
		return n.irqAck
	case 0x88:
		return n.status0
	case 0x8A:
		return n.status1
	}
	return 0
}

func (n *m3net) setReg(r uint32, v uint16) {
	switch r {
	case 0x00:
		n.irqAck = v
	case 0x88:
		n.status0 = v
	case 0x8A:
		n.status1 = v
	case 0xC0:
		if v == 0 {
			n.state = netStart
		}
		n.running = v != 0
	}
}

var m3NetLog func(w bool, a, v uint32) // debugging

func (n *m3net) read8(a uint32) uint8 {
	if m3NetLog != nil {
		m3NetLog(false, a, 0)
	}
	switch (a & 0x3FFFF) >> 16 {
	case 0:
		return n.cpuMem()[(a&0xFFFF)^2]
	case 1:
		return uint8(n.reg((a & 0x1FF) / 2))
	}
	return n.ram[(a&0x1FFFF)/2]
}

func (n *m3net) read32(a uint32) uint32 {
	if m3NetLog != nil {
		m3NetLog(false, a, 0)
	}
	switch (a & 0x3FFFF) >> 16 {
	case 0:
		m := n.cpuMem()
		o := a & 0xFFFC
		return uint32(m[o+2])<<24 | uint32(m[o+3])<<16 | uint32(m[o])<<8 | uint32(m[o+1])
	case 1:
		v := n.reg((a & 0x1FF) / 2)
		return uint32(v>>8|v<<8) << 16
	}
	o := (a & 0x1FFFF) / 2
	v := binary.LittleEndian.Uint16(n.ram[o:])
	return uint32(v>>8|v<<8) << 16
}

func (n *m3net) write8(a uint32, v uint8) {
	if m3NetLog != nil {
		m3NetLog(true, a, uint32(v)|0x100)
	}
	switch (a & 0x3FFFF) >> 16 {
	case 0:
		n.cpuMem()[(a&0xFFFF)^2] = v
	case 1:
		n.setReg((a&0x1FF)/2, uint16(v))
	default:
		n.ram[(a&0x1FFFF)/2] = v
	}
}

func (n *m3net) write32(a uint32, v uint32) {
	if m3NetLog != nil {
		m3NetLog(true, a, v)
	}
	switch (a & 0x3FFFF) >> 16 {
	case 0:
		m := n.cpuMem()
		o := a & 0xFFFC
		m[o+2], m[o+3], m[o], m[o+1] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
	case 1:
		h := uint16(v >> 16)
		n.setReg((a&0x1FF)/2, h>>8|h<<8)
	default:
		h := uint16(v >> 16)
		binary.LittleEndian.PutUint16(n.ram[(a&0x1FFFF)/2:], h>>8|h<<8)
	}
}

// frame runs the board for a frame.
func (n *m3net) frame() {
	if !n.running {
		return
	}
	switch n.state {
	case netStart:
		n.status0 = 0
		n.status1 = 0xE000
		if n.dirtDvls {
			n.status1 = 0x4004
		}
		n.state = netInit
	case netInit:
		n.buf = [0x20000]byte{}
		if n.typeTwo {
			n.status1, n.counter = 0, 0
			n.state = netTesting
			break
		}
		if n.status0&0x8000 != 0 {
			n.irqAck |= 1
		}
		if n.status0 == 0xF000 {
			n.status1 = 0
			n.put16(0x72, 1, true)
			n.state = netTesting
		}
		n.status0 = 0
	case netTesting:
		// alone on the ring: machine 0 of 1
		n.counter = 0
		if n.typeTwo {
			// status 1: the playable machines (this one) and this one's
			// number among them
			n.status0 = 5
			n.status1 = 1 << 8
			if n.dirtDvls {
				n.status1 = 1<<4 | 0x7400
			}
			n.put16(0, n.ram16(0x200), false)
			n.put16(2, 0, false)
			n.put16(4, 0, false)
			n.put16(6, 0, false)
			n.segSize = int(n.ram16(0x204))
			n.put16(8, uint16(0x100+n.segSize), true)
			n.put16(0xA, n.ram16(0x206), true)
			n.put16(0xC, 0x100, true)
			n.put16(0xE, n.ram16(0x206)+0x80, true)
		} else {
			n.status0 = 0
			n.status1 = 0x2021
			n.put16(0, n.ram16(0x400), false)
			n.put16(2, 0, false)
			n.put16(4, 0, false)
			n.put16(6, 0, false)
			n.segSize = int(n.ram16(0x404))
			n.put16(8, uint16(0x100+n.segSize), true)
			n.put16(0xA, n.ram16(0x402)-uint16(n.segSize)-1, true)
			n.put16(0xC, 0x100, true)
			n.put16(0xE, n.ram16(0x402)-uint16(n.segSize)+0x200, true)
		}
		n.state = netReady
	case netReady:
		n.counter++
		n.put16(6, n.counter, true)
		b := n.boardBank()
		if s := n.segSize; s > 0 && 0x100+2*s <= len(b) {
			copy(b[0x100+s:0x100+2*s], b[0x100:0x100+s])
		}
		n.cpuBank = 0x10000 - n.cpuBank
	}
}
