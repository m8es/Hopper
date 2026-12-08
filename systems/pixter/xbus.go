package pixter

// The console reaches a byte-wide save chip by bit-banging GPIO: data
// bits 7:5 on GPIO1 port A bits 7:5 and data bits 4:0 on GPIO1 port B
// bits 6:2, with two strobes on GPIO2 port A bits 0 and 1. A cycle is:
//
//	put address high; strobe 0 falls      (latch high byte)
//	put address low;  strobe 1 falls      (latch low byte)
//	write: put data;  both strobes rise   (write)
//	read:  strobe 0 rises alone, bus turned round to input, data read
//
// Behind it is a 64 KB space. Address 0 holds a bank register (bank-1 |
// 0x80); 0x4000-0x7fff is a window onto the bank; the firmware sends
// JEDEC flash commands (AA to 5555, 55 to AAAA, then the command) to
// program bytes and erase 1 KB sectors, and polls DQ7 for completion.

const (
	flashBank = 0x4000
	flashLen  = 64 * flashBank // 1 MB is more than any bank number seen
)

type xbus struct {
	ctl     uint8  // last strobe levels
	addr    uint16 // latched address
	data    uint8  // what the chip drives while reading
	driving bool

	bank  uint8
	regs  [0x100]uint8 // other registers, kept as written
	flash []byte
	cmd   int // JEDEC unlock progress
	erase bool
	prog  bool
	Dirty bool // flash written since the host last saved
}

func (x *xbus) reset() {
	x.ctl = 3
	x.driving = false
	x.cmd = 0
	x.erase, x.prog = false, false
	if x.flash == nil {
		x.flash = make([]byte, flashLen)
		for i := range x.flash {
			x.flash[i] = 0xff
		}
	}
}

func (x *xbus) strobe(ctl, bus uint8) {
	old := x.ctl
	x.ctl = ctl & 3
	fell := old &^ x.ctl
	rose := x.ctl &^ old
	if fell&1 != 0 && x.ctl&2 != 0 {
		x.addr = uint16(bus) << 8
		x.driving = false
	}
	if fell&2 != 0 {
		x.addr = x.addr&0xff00 | uint16(bus)
	}
	switch {
	case rose == 3 && old == 0:
		x.driving = false
		x.write(x.addr, bus)
	case rose&1 != 0 && x.ctl&2 == 0:
		x.data = x.read(x.addr)
		x.driving = true
	case rose&2 != 0:
		x.driving = false
	}
}

func (x *xbus) flashAt(a uint16) int {
	return (int(x.bank)*flashBank + int(a&0x3fff)) % flashLen
}

func (x *xbus) read(a uint16) uint8 {
	if a >= 0x4000 && a < 0x8000 {
		return x.flash[x.flashAt(a)]
	}
	if a == 0 {
		return x.bank
	}
	if a < 0x100 {
		return x.regs[a]
	}
	return 0xff
}

func (x *xbus) write(a uint16, v uint8) {
	switch {
	case x.prog:
		x.prog = false
		if a >= 0x4000 && a < 0x8000 {
			x.flash[x.flashAt(a)] &= v
			x.Dirty = true
		}
		return
	case x.cmd == 0 && v == 0xaa && a == 0x5555:
		x.cmd = 1
		return
	case x.cmd == 1 && v == 0x55 && a == 0xaaaa:
		x.cmd = 2
		return
	case x.cmd == 2 && a == 0x5555:
		x.cmd = 0
		switch v {
		case 0xa0:
			x.prog = true
		case 0x80:
			x.erase = true
		case 0xf0:
			x.erase = false
		}
		return
	case x.cmd == 2 && x.erase && v == 0x30:
		x.cmd, x.erase = 0, false
		if a >= 0x4000 && a < 0x8000 {
			s := x.flashAt(a) &^ 0x3ff
			for i := s; i < s+0x400; i++ {
				x.flash[i] = 0xff
			}
			x.Dirty = true
		}
		return
	}
	x.cmd = 0
	if v == 0xf0 {
		x.erase = false
	}
	if a == 0 {
		x.bank = v & 0x3f
		return
	}
	if a < 0x100 {
		x.regs[a] = v
	}
}
