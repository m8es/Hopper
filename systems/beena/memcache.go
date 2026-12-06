package beena

// memcache is a small store outside the memory map (2 KB) that games talk
// to bit by bit: events written to 0x500300C0, a status read from
// 0x500300BC. Games clear it at start-up and test it in their test modes.
// Sequences of events (from MAME's notes on it):
//
//	7 1      start a command (8 bits follow: 0xA0 read address, 0xA1 write)
//	0 1      a 0 bit; 6 7 a 1 bit (or an acknowledgement, or a query)
//	0 1 7    end, back to idle
type memcache struct {
	data   [0x800]byte
	seq    uint32
	addr   uint32
	val    byte
	n      int
	state  int
	after  []int
	events []byte
}

const (
	mcEmpty = 0
	mc0     = 0x0000ff00
	mc01    = 0x00ff0001
	mc017   = 0xff000107
	mc6     = 0x0000ff06
	mc67    = 0x00ff0607
	mc7     = 0x0000ff07
	mc71    = 0x00ff0701
	mcErr   = 0xffffffff
)

const (
	mcIdle = iota
	mcCommand
	mcAddress
	mcAck
	mcReadByte
	mcWriteByte
	mcSkip
)

func (c *memcache) push(e byte) {
	if len(c.events) >= 0x100 {
		c.events = c.events[1:]
	}
	c.events = append(c.events, e)
}

func (c *memcache) pushAfter(s int) {
	if len(c.after) >= 0x100 {
		c.after = c.after[1:]
	}
	c.after = append(c.after, s)
}

func (c *memcache) popAfter() int {
	if len(c.after) == 0 {
		return mcIdle
	}
	s := c.after[0]
	c.after = c.after[1:]
	return s
}

func (c *memcache) advance(status *uint32) {
	e := c.events[0]
	c.events = c.events[1:]
	*status = 0
	if e == 6 {
		*status = 1
	}
	switch c.seq {
	case mc0:
		c.seq = pick(e == 1, mc01, mcErr)
	case mc01:
		c.seq = pick(e == 7, mc017, pick(e == 6, mc6, mcErr))
	case mc6:
		c.seq = pick(e == 7, mc67, pick(e == 0, mc0, mcErr))
	case mc7:
		c.seq = pick(e == 1, mc71, mcErr)
	case mcEmpty:
		c.seq = pick(e == 7, mc7, pick(e == 6, mc6, pick(e == 0, mc0, mcErr)))
	default:
		c.seq = mcErr
	}
}

func pick(b bool, x, y uint32) uint32 {
	if b {
		return x
	}
	return y
}

func (c *memcache) dataBit(status *uint32) {
	switch c.seq {
	case mc01:
		if len(c.events) > 0 && c.events[0] == 7 {
			return // the longer "0 1 7" is coming
		}
		c.seq = mcEmpty
		c.val <<= 1
		c.n++
	case mc67:
		c.seq = mcEmpty
		c.val = c.val<<1 | 1
		c.n++
	case mc017:
		*status = 1
		c.seq = mcEmpty
		c.state = mcIdle
		c.after = c.after[:0]
	}
}

func (c *memcache) idle(status *uint32) {
	*status = 1
	c.addr, c.val, c.n = 0, 0, 0
	c.seq = mcEmpty
	c.state = mcIdle
	c.after = c.after[:0]
}

func (c *memcache) status() uint32 {
	var st uint32
	for len(c.events) > 0 {
		c.advance(&st)
		switch c.state {
		case mcIdle:
			if c.seq == mc6 {
				c.seq = mcEmpty
				c.state = mcSkip
			} else if c.seq == mc71 {
				c.seq = mcEmpty
				c.state = mcCommand
			}
		case mcCommand:
			c.dataBit(&st)
			if c.n == 8 {
				c.state = mcAck
				c.addr = uint32(c.val&0xe)>>1<<8 | c.addr&0xff
				switch c.val & 0xa1 {
				case 0xa0:
					c.pushAfter(mcAddress)
					c.pushAfter(mcAck)
					c.pushAfter(mcReadByte)
				case 0xa1:
					c.pushAfter(mcWriteByte)
				default:
					c.state = mcSkip
					c.after = c.after[:0]
				}
				c.val, c.n = 0, 0
			}
		case mcAck:
			if c.seq == mc67 {
				c.seq = mcEmpty
				c.state = c.popAfter()
			}
		case mcAddress:
			c.dataBit(&st)
			if c.n == 8 {
				c.addr |= uint32(c.val)
				c.val, c.n = 0, 0
				c.state = c.popAfter()
			}
		case mcReadByte:
			c.dataBit(&st)
			if c.seq == mc71 {
				c.seq = mcEmpty
				c.state = mcCommand
				c.val, c.n = 0, 0
			}
			if c.n == 8 {
				c.data[c.addr&0x7ff] = c.val
				c.val, c.n = 0, 0
				c.state = mcAck
				c.after = c.after[:0]
				c.pushAfter(mcReadByte)
				c.addr++
			}
		case mcWriteByte:
			if c.n == 8 && c.seq == mc67 {
				c.seq = mcEmpty
				c.n = 0
			}
			switch c.seq {
			case mc01:
				if len(c.events) > 0 && c.events[0] == 7 {
					continue
				}
				c.seq = mcEmpty
				c.addr++
				c.n = 0
			case mc67:
				st = uint32(c.data[c.addr&0x7ff]>>(7-uint(c.n))) & 1
				c.seq = mcEmpty
				c.n++
			case mc017:
				c.idle(&st)
			}
		case mcSkip:
			if c.seq == mc017 {
				c.idle(&st)
			}
		}
		if c.seq == mcErr {
			c.addr, c.val, c.n = 0, 0, 0
			c.seq = mcEmpty
			c.state = mcSkip
			c.after = c.after[:0]
		}
	}
	return st
}
