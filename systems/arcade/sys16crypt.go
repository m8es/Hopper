package arcade

import "errors"

// Sega's protected processors of the System 16's time. Hitachi's FD1094 is a
// 68000 that decrypts its program as it fetches it, with 8 KB of key in
// battery-backed memory and 256 ways to use it, which the program switches
// between; NEC's MC-8123 is a Z80 with 8 KB of key that only has one. The
// keys are not here: a game's zip must have them.

var errNo16Key = errors.New("this set's processor is encrypted, and its key is missing")

// cryptRule is a step of either cipher: when all the key's bits in need are
// set, none of those in not, all the value's bits in has and none in hasnt,
// it inverts bits, puts them in another order, or both.
type cryptRule struct {
	need, not  uint32
	has, hasnt uint16
	xor        uint16
	order      *bitOrder
}

// bitOrder puts bits in another order, a byte at a time.
type bitOrder [2][256]uint16

// order makes one from the numbers of the bits, in hex, the highest first.
func order(from string) *bitOrder {
	o := &bitOrder{}
	for i, d := range from {
		n := int(d - '0')
		if d >= 'A' {
			n = int(d-'A') + 10
		}
		for v := range 256 {
			o[n>>3][v] |= uint16(v>>(n&7)&1) << (len(from) - 1 - i)
		}
	}
	return o
}

func (o *bitOrder) put(v uint16) uint16 { return o[0][v&0xFF] | o[1][v>>8] }

func crypt(rules []cryptRule, key uint32, v uint16) uint16 {
	for i := range rules {
		r := &rules[i]
		if key&r.need != r.need || key&r.not != 0 || v&r.has != r.has || v&r.hasnt != 0 {
			continue
		}
		v ^= r.xor
		if r.order != nil {
			v = r.order.put(v)
		}
	}
	return v
}

// --- FD1094 ---

// The FD1094 works with 24 signals: three bytes of the key, the same for the
// whole program (bits 0-7, 8-15 and 16-23), each bit of which may be mixed
// with a bit of the byte for the address, and be inverted by a bit of the
// state. A signal does something when it is low; here they are inverted, so
// that it does when it is set.
var fd1094Mixed = func() (t [256]uint32) { // what the address's byte inverts
	from := [24]int{ // the bit of it that each signal is mixed with, or -1
		-1, 0, -1, 1, 2, -1, 5, 0,
		3, 6, -1, 4, 7, -1, 6, 1,
		4, 0, -1, 3, -1, 5, -1, 2,
	}
	for b := range t {
		for i, m := range from {
			if m >= 0 && b>>m&1 == 0 {
				t[b] |= 1 << i
			}
		}
	}
	return t
}()

var fd1094States = [8]uint32{ // what each bit of the state inverts
	1<<2 | 1<<15 | 1<<23,
	1<<0 | 1<<12 | 1<<16,
	1<<7 | 1<<14 | 1<<18,
	1<<5 | 1<<9 | 1<<21,
	1<<1 | 1<<6 | 1<<11,
	1<<3 | 1<<19 | 1<<20,
	1<<4 | 1<<13 | 1<<10,
	1<<8 | 1<<17 | 1<<22,
}

// fd1094Rules has a block of rules for each of the value's three high bits,
// run when that bit is set, and one for when any is.
var fd1094Rules = [4][]cryptRule{
	{
		{order: order("F9AD3C0E652B8147")},
		{need: 1 << 2, hasnt: 0x0800, xor: 0x3002},
		{hasnt: 0x0020, xor: 0x0044},
		{need: 1 << 3, hasnt: 0x0400, xor: 0x0890},
		{need: 1<<0 | 1<<1, xor: 0x0308},
		{xor: 0x6561},
		{need: 1 << 4, order: order("FADCBE9876043215")},
	},
	{
		{order: order("DE7086421F3BCA59")},
		{need: 1 << 5, has: 0x0010, xor: 0x0468},
		{need: 1 << 8, has: 0x0100, xor: 0x0081},
		{need: 1 << 9, has: 0x0004, xor: 0x0100},
		{need: 1<<6 | 1<<7, xor: 0x3012},
		{xor: 0x3523},
		{need: 1 << 10, order: order("2EDC9AB876543F10")},
	},
	{
		{order: order("A2D7803E6F1B945C")},
		{need: 1 << 11, has: 0x0800, xor: 0x010C},
		{need: 1 << 15, has: 0x0080, xor: 0x1000},
		{need: 1 << 12, has: 0x0400, xor: 0x0A21},
		{need: 1<<16 | 1<<17, xor: 0x0080},
		{need: 1<<13 | 1<<14, xor: 0xC000},
		{xor: 0x99A5},
		{need: 1 << 6, order: order("FEDCB1987A563240")},
	},
	{
		{order: order("FDE5609A4B12C378")},
		{xor: 0x17FF},
		{need: 1 << 18, order: order("FED6BA957C843210")},
		{need: 1 << 22, order: order("DFECBA9876543210")},
		{need: 1 << 0, order: order("FEDCB298A6543017")},
		{need: 1 << 19, order: order("FEDCBA4876591230")},
		{need: 1 << 23, order: order("DEFCBA9876543210")},
		{need: 1 << 20, order: order("FEDC98BA76543210")},
		{need: 1 << 21, order: order("FEDCBA9845763210")},
		{need: 1 << 13, order: order("FEDCBA9876540321")},
	},
}

var fd1094Last = order("CFEDBA9876543210")

type fd1094 struct {
	key   []byte
	State uint8
	InIRQ bool // the first byte of the key is the state in interrupts

	ways  [256][]*[fd1094Page]uint16 // what is decrypted so far, by state
	pages int
}

const fd1094Page = 0x400 // words

// newFD1094 decrypts with key what lies in the first size bytes of memory.
func newFD1094(key []byte, size int) *fd1094 {
	return &fd1094{key: key, pages: size / 2 / fd1094Page}
}

func (c *fd1094) reset() { c.State, c.InIRQ = 0, false }

// change is a CMPI.L of D0 with FFFF in its low half; v is the high half.
func (c *fd1094) change(v uint16) {
	switch v >> 8 & 3 {
	case 0:
		c.State = uint8(v)
	case 1:
		c.State, c.InIRQ = uint8(v), false
	case 2:
		c.InIRQ = true
	case 3:
		c.InIRQ = false
	}
}

// word is the program's word at address a, where the ROM has it as raw
// gives it.
func (c *fd1094) word(a uint32, raw func(uint32) uint16) uint16 {
	st := c.State
	if c.InIRQ {
		st = c.key[0]
	}
	i := int(a >> 1)
	p := i / fd1094Page
	if p >= c.pages {
		return c.decrypt(a>>1, raw(a), st)
	}
	w := c.ways[st]
	if w == nil {
		w = make([]*[fd1094Page]uint16, c.pages)
		c.ways[st] = w
	}
	if w[p] == nil {
		w[p] = new([fd1094Page]uint16)
		base := uint32(p * fd1094Page)
		for j := range w[p] {
			w[p][j] = c.decrypt(base+uint32(j), raw(2*(base+uint32(j))), st)
		}
	}
	return w[p][i%fd1094Page]
}

// forget is for when the ROM moves.
func (c *fd1094) forget() { c.ways = [256][]*[fd1094Page]uint16{} }

// decrypt gives the word v at word address a, in a state. The four words
// the processor reads at reset are decrypted with less and less missing.
func (c *fd1094) decrypt(a uint32, v uint16, state uint8) uint16 {
	k := uint32(c.key[1]) | uint32(c.key[2])<<8 | uint32(c.key[3])<<16
	for i, m := range fd1094States {
		if state>>i&1 != 0 {
			k ^= m
		}
	}
	at := a & 0x1FFF
	if a&0xFFC == 0 && a >= 4 {
		at |= 0x1000
	}
	b := c.key[at]
	careful := b>>6&1 != 0
	if a&0x1000 != 0 {
		careful = b>>7&1 != 0
	}
	if a < 4 {
		k &= [4]uint32{0, 0, 0xFF, 0xFFFF}[a]
		if a < 2 {
			careful = false
		}
	}
	k ^= fd1094Mixed[b]
	for i, r := range fd1094Rules {
		on := uint16(0x8000) >> i
		if i == 3 {
			on = 0xE000
		}
		if v&on != 0 {
			v = crypt(r, k, v)
		}
	}
	v = fd1094Last.put(v)
	if v&0xB080 == 0x8000 {
		v ^= 0x4000
	}
	if v&0xF000 == 0xC000 {
		v ^= 0x0080
	}
	if v&0xB100 == 0 {
		v ^= 0x4000
	}
	if fd1094Hides(v, careful) {
		return 0xFFFF
	}
	return v
}

// fd1094Hides is whether the chip puts FFFF in the place of an instruction,
// to keep a program from reading its own code: those that read relative to
// the program counter and, where the key says so, branches too.
func fd1094Hides(v uint16, careful bool) bool {
	v &^= 1
	if careful && (v&0xFF80 == 0x4E80 || v&0xF0F8 == 0x50C8 || v&0xF000 == 0x6000) {
		return true
	}
	if v&0x3F != 0x3A {
		return false
	}
	reg, mode := v>>9&7, v>>6&7
	switch v >> 12 {
	case 0:
		return mode == 4 || v == 0x083A
	case 1, 2, 3:
		return !(mode == 1 && v>>12 == 1) && (mode < 7 || reg < 2)
	case 4:
		return mode == 6 || v == 0x44FA || v == 0x46FA || v == 0x4CBA || v == 0x4CFA
	case 8, 9, 0xB, 0xC, 0xD:
		return mode < 4 || mode == 7
	}
	return false
}

// --- MC-8123 ---

// mc8123Rules are its eight ciphers. The order of the bits, which comes
// first, is one of four.
var mc8123Orders = [8][4]*bitOrder{
	0: {order("75312064"), order("53721046"), order("03467152"), order("07326415")},
	2: {order("42653710"), order("60543217"), order("23614075"), order("65132704")},
	3: {order("10325647"), order("20517463"), order("64720513"), order("71360254")},
	4: {order("01435627"), order("63057412"), order("16450372"), order("46752310")},
	5: {order("13465702"), order("01547326"), order("35416207"), order("52304761")},
	6: {order("53170264"), order("31254706"), order("56127043"), order("56704213")},
	7: {order("37540621"), order("75461203"), order("74305162"), order("26413705")},
}

var mc8123Rules = [8][]cryptRule{
	0: {
		{need: 8, has: 0x80, xor: 0x29}, {need: 4, has: 0x40, xor: 0x86}, {has: 0x40, xor: 0x80},
		{need: 2, has: 0x80, xor: 0x40}, {has: 0x04, xor: 0x21}, {xor: 0x1A},
		{need: 4, xor: 0x25}, {need: 2, xor: 0xC0}, {need: 1, xor: 0x21},
		{need: 1, order: order("76514320")},
	},
	2: {
		{need: 4, order: order("76153240")},
		{has: 0x02, xor: 0x01}, {has: 0x40, xor: 0x08}, {has: 0x80, xor: 0x48}, {has: 0x04, xor: 0x4A},
		{has: 0x10, xor: 0xC4}, {has: 0x80, xor: 0x10}, {has: 0x04, xor: 0x10}, {xor: 0x4B},
		{need: 8, xor: 0x84}, {need: 2, xor: 0x48}, {need: 1, order: order("76143250")},
	},
	3: {
		{has: 0x05, xor: 0x90}, {has: 0x80, xor: 0x04}, {has: 0x20, xor: 0x84}, {has: 0x02, xor: 0x20},
		{has: 0x40, xor: 0x02}, {has: 0x10, xor: 0x60}, {has: 0x01, xor: 0x46}, {has: 0x08, xor: 0xC7}, {xor: 0x51},
		{need: 8, xor: 0x12}, {need: 4, xor: 0xC9}, {need: 2, xor: 0x18}, {need: 1, xor: 0x47},
	},
	4: {
		// one of the first two; neither touches the bits they look at
		{has: 0x08, order: order("60743215")}, {need: 2, has: 0x04, hasnt: 0x08, order: order("60743215")},
		{has: 0x20, xor: 0x80}, {has: 0x40, xor: 0x20}, {has: 0x01, xor: 0x40}, {has: 0x10, xor: 0x09},
		{has: 0x02, xor: 0x04}, {xor: 0xF2}, {need: 4, xor: 0x1F},
		{need: 9, order: order("76534120")}, {need: 8, not: 1, order: order("76512430")}, {need: 1, not: 8, order: order("76521340")},
	},
	5: {
		{has: 0x88, xor: 0x51}, {has: 0x80, xor: 0x04}, {has: 0x20, xor: 0x88}, {has: 0x02, xor: 0x20},
		{has: 0x10, xor: 0xAA}, {has: 0xA0, xor: 0x11}, {has: 0x22, xor: 0x11}, {has: 0x40, xor: 0xA0},
		{has: 0x08, xor: 0xE2}, {has: 0x04, xor: 0x0A}, {xor: 0x8E},
		{need: 8, xor: 0x4A}, {need: 4, xor: 0xEE}, {need: 2, xor: 0x80}, {need: 1, xor: 0x24},
	},
	6: {
		{has: 0x04, xor: 0xB0}, {has: 0x08, xor: 0x01}, {need: 1, order: order("72543106")},
		{has: 0x02, xor: 0x41}, {has: 0x08, xor: 0x16}, {need: 8, xor: 0x18}, {has: 0x08, order: order("56743210")},
		{has: 0x20, xor: 0x06}, {xor: 0x78}, {need: 4, xor: 0x80}, {need: 2, xor: 0x10}, {need: 1, xor: 0x01},
	},
	7: {
		{has: 0x04, xor: 0x80}, {has: 0x80, order: order("76345210")}, {need: 8, xor: 0x80},
		{has: 0x10, xor: 0x40}, {has: 0x02, xor: 0x54}, {has: 0xC0, xor: 0x02}, {has: 0x80, xor: 0x02},
		{need: 8, xor: 0x80}, {need: 4, xor: 0x01}, {need: 8, order: order("46325017")},
		{has: 0x10, xor: 0x02}, {has: 0x20, xor: 0x10}, {has: 0x80, xor: 0x04}, {xor: 0x2C},
		{need: 2, xor: 0x80}, {need: 1, xor: 0x08},
	},
}

// mc8123Byte decrypts a byte with a byte of the key, as an instruction or
// as data.
func mc8123Byte(v, key byte, opcode bool) byte {
	key = ^key
	if key == 0 {
		return v
	}
	b := func(bits ...int) (x int) { // the sum of some of the key's bits
		for _, i := range bits {
			x ^= int(key >> i & 1)
		}
		return x
	}
	kind := b(0, 2) | b(0, 1, 2, 4)<<1 | b(4, 5)<<2
	swap := b(0, 1) | b(2, 3)<<1
	param := b(0) | b(0, 2, 3)<<1 | b(0, 1, 6)<<2 | b(1, 6, 7)<<3
	if !opcode {
		kind ^= 1
		param ^= 1
	}
	if kind == 1 {
		kind = 0
	}
	return byte(crypt(mc8123Rules[kind], uint32(param), mc8123Orders[kind][swap].put(uint16(v))))
}

// mc8123 decrypts a program that starts at address 0.
func mc8123(prog, key []byte) (ops, data []byte) {
	ops, data = make([]byte, len(prog)), make([]byte, len(prog))
	for a, v := range prog {
		i := 0
		for _, bit := range [12]int{15, 14, 13, 12, 11, 10, 8, 6, 4, 2, 1, 0} {
			i = i<<1 | a>>bit&1
		}
		ops[a], data[a] = mc8123Byte(v, key[i], true), mc8123Byte(v, key[0x1000|i], false)
	}
	return ops, data
}
