package arcade

import (
	"encoding/binary"
	"sync"
)

// The chips SNK put in the later Neo Geo cartridges to keep them from being
// copied: they scramble the ROMs, and some answer the program or bank it in
// their own way. What each does was worked out by the people who dumped the
// games; the keys and orders below are the chips'.
//
//	CMC42, CMC50  sprite ROMs (and the text, at their end); the CMC50 the sound program too
//	SMA           the program, with some of it inside the chip; banks; random numbers
//	PCM2          the samples
//	PVC           the program; banks; a palette helper

// ngCart is a cartridge: how its ROMs are laid out and what is in it.
type ngCart struct {
	chip  string // the first game with this protection, or none
	swapP bool   // the program's 2 MB chip has its halves the other way round
	swapC bool   // the 2 MB sprite chips have their second halves 4 MB up
	fix   int    // the size of the text at the sprites' end, if it is there

	fixBanks int // how the text is banked: 1 by line, 2 by character
	sma      *ngSMA

	// the protection's state
	rnd     uint16
	overlay uint32 // KOF '98: what is at 100 instead of the ROM, if not 0
	value   uint32 // Fatal Fury 2's answer
	mode    uint16 // Metal Slug X's command
	count   uint32
	pvc     [0x2000]byte
}

// ngGfx is each CMC game's key, chip and way of banking the text.
var ngGfx = map[string]struct {
	key   uint32
	c50   bool
	banks int
}{
	"kof99": {0x00, false, 1}, "kof99k": {0x00, false, 1}, "garou": {0x06, false, 1}, "garouo": {0x06, false, 1},
	"mslug3": {0xAD, false, 1}, "mslug3h": {0xAD, false, 1}, "ganryu": {0x07, false, 1}, "s1945p": {0x05, false, 1},
	"preisle2": {0x9F, false, 1}, "bangbead": {0xF8, false, 1}, "nitd": {0xFF, false, 1}, "zupapa": {0xBD, false, 1},
	"sengoku3": {0xFE, false, 1},
	"kof2000":  {0x00, true, 2}, "kof2000n": {0x00, true, 2}, "kof2001": {0x1E, true, 1}, "mslug4": {0x31, true, 1},
	"ms4plus": {0x31, true, 0}, "rotd": {0x3F, true, 1}, "kof2002": {0xEC, true, 0}, "kf2k2pls": {0xEC, true, 0},
	"matrim": {0x6A, true, 2}, "pnyaa": {0x2E, true, 1}, "mslug5": {0x19, true, 1}, "svc": {0x57, true, 2},
	"samsho5": {0x0F, true, 1}, "samsh5sp": {0x0D, true, 1}, "kof2003": {0x9D, true, 2}, "kof2003h": {0x9D, true, 2},
}

// prepare puts the ROMs in order.
func (c *ngCart) prepare(rs Regions) {
	if c.swapP {
		p := rs["maincpu"]
		for i := 0; i < 0x100000; i++ {
			p[i], p[i+0x100000] = p[i+0x100000], p[i]
		}
	}
	if c.swapC {
		s := make([]byte, 0x800000)
		copy(s, rs["sprites"])
		for i := 0x200000; i < 0x400000; i++ {
			s[i], s[i+0x200000] = s[i+0x200000], s[i]
		}
		rs["sprites"] = s
	}

	// the program
	p := rs["maincpu"]
	switch c.chip {
	case "kof98":
		ngKOF98(p)
	case "kof2002", "kf2k2pls", "matrim":
		ngPages(p[0x100000:], []int{2, 5, 6, 3, 0, 7, 4, 1})
	case "samsho5":
		ngPages(p, []int{0, 1, 14, 13, 10, 3, 4, 9, 6, 15, 12, 5, 2, 11, 8, 7})
	case "samsh5sp":
		ngPages(p, []int{0, 1, 10, 9, 12, 11, 14, 5, 2, 13, 8, 15, 4, 7, 6, 3})
	}
	if s, ok := ngSMAs[c.chip]; ok {
		c.sma = s
		s.decrypt(p)
	}
	if k, ok := ngPVCs[c.chip]; ok {
		k.decrypt(p)
	}

	// the samples
	v := rs["adpcma"]
	switch c.chip {
	case "pnyaa":
		ngPCM2(v, 4)
	case "mslug4", "ms4plus":
		ngPCM2(v, 8)
	case "rotd":
		ngPCM2(v, 16)
	}
	if k, ok := ngPCM2Keys[c.chip]; ok {
		k.decrypt(v)
	}

	// the sound program, sprites and text
	if k, ok := ngGfx[c.chip]; ok {
		if k.c50 {
			rs["audiocpu"] = ngM1(rs["audiocrypt"], rs["audiocpu"])
			cmc50.decrypt(rs["sprites"], k.key)
		} else {
			cmc42.decrypt(rs["sprites"], k.key)
		}
		c.fixBanks = k.banks
	}
	if c.fix != 0 {
		rs["fixed"] = ngFixFromSprites(rs["sprites"], c.fix)
	}
	if f := rs["fixed"]; len(f) < 0x20000 {
		rs["fixed"] = append(f, make([]byte, 0x20000-len(f))...)
	}
}

func (c *ngCart) reset() {
	c.rnd = 0x2345
	c.overlay, c.value, c.mode, c.count = 0, 0, 0, 0
}

// read is the cartridge's answer at 200000-2FFFFF, if not the ROM.
func (c *ngCart) read(g *neogeo, a uint32) (uint16, bool) {
	switch c.chip {
	case "":
		return 0, false
	case "fatfury2":
		v := uint16(c.value >> 24)
		switch a & 0xFFFFF {
		case 0x55550, 0xFFFF0, 0, 0xFF000, 0x36000, 0x36008:
			return v, true
		case 0x36004, 0x3600C:
			return v>>4 | v&15<<4, true
		}
		return 0, true
	case "mslugx":
		if a < 0x2FFFE0 || a >= 0x2FFFF0 {
			return 0, false
		}
		// it reads bits of its own ROM, one after another or by number
		n := c.count
		switch c.mode {
		case 1:
			c.count++
		case 0xFFF:
			n = uint32(binary.BigEndian.Uint16(g.ram[0xF00A:])) - 1
		default:
			return 0, true
		}
		return uint16(g.prog[0xDEDD2+n>>3&0xFFF]>>(^n&7)) & 1, true
	}
	switch {
	case c.sma != nil:
		switch a {
		case 0x2FE446:
			return 0x9A37, true
		case c.sma.random[0], c.sma.random[1]:
			v := c.rnd
			c.rnd = v<<1 | (v>>2^v>>3^v>>5^v>>6^v>>7^v>>11^v>>12^v>>15)&1
			return v, true
		}
	case a >= 0x2FE000 && c.hasPVC():
		return binary.BigEndian.Uint16(c.pvc[a&0x1FFE:]), true
	}
	return 0, false
}

func (c *ngCart) hasPVC() bool { _, ok := ngPVCs[c.chip]; return ok }

// write takes what the program writes at 200000-2FFFFF. It reports whether
// the cartridge took it, so that it doesn't reach the usual banking.
func (c *ngCart) write(g *neogeo, a uint32, v, mask uint16) bool {
	switch c.chip {
	case "":
		return false
	case "fatfury2":
		switch a & 0xFFFFF {
		case 0x11112:
			c.value = 0xFF000000
		case 0x33332:
			c.value = 0x0000FFFF
		case 0x44442:
			c.value = 0x00FF0000
		case 0x55552:
			c.value = 0xFF00FF00
		case 0x56782:
			c.value = 0xF05A3601
		case 0x42812:
			c.value = 0x81422418
		case 0x55550, 0xFFFF0, 0xFF000, 0x36000, 0x36004, 0x36008, 0x3600C:
			c.value <<= 8
		}
		return true
	case "kof98":
		if a != 0x20AAAA {
			return false
		}
		switch v {
		case 0x0090:
			c.overlay = 0x00C200FD
		case 0x00F0:
			c.overlay = 0x4E454F2D
		}
		return true
	case "mslugx":
		switch a {
		case 0x2FFFE0:
			c.mode = 0
		case 0x2FFFE2, 0x2FFFE4:
			c.mode |= v & mask
		case 0x2FFFEA:
			c.mode, c.count = 0, 0
		}
		return a >= 0x2FFFE0 && a < 0x2FFFF0
	}
	if c.sma != nil {
		if a == c.sma.bankAt {
			n := 0
			for i, b := range c.sma.bankBits {
				n |= int(v>>b&1) << i
			}
			g.bank = 0x100000
			if n < len(c.sma.banks) {
				g.bank += c.sma.banks[n]
			}
			return true
		}
		return false
	}
	if a >= 0x2FE000 && c.hasPVC() {
		c.writePVC(g, a&0x1FFE, v, mask)
		return true
	}
	return false
}

// writePVC writes the PVC's RAM, some of which works on what is written: at
// 1FE0 it takes a colour apart into five-bit parts and at 1FE8 puts one
// together; 1FF0 on sets the bank.
func (c *ngCart) writePVC(g *neogeo, o uint32, v, mask uint16) {
	r := func(o uint32) uint16 { return binary.BigEndian.Uint16(c.pvc[o:]) }
	w := func(o uint32, v uint16) { binary.BigEndian.PutUint16(c.pvc[o:], v) }
	w(o, r(o)&^mask|v&mask)
	switch {
	case o == 0x1FE0:
		p := r(0x1FE0)
		w(0x1FE2, p&15<<1|p>>12&1|(p>>4&15<<1|p>>13&1)<<8)
		w(0x1FE4, p>>8&15<<1|p>>14&1|p>>15<<8)
	case o == 0x1FE8 || o == 0x1FEA:
		rg, bd := r(0x1FE8), r(0x1FEA)
		w(0x1FEC, rg&0xFF>>1|rg>>9<<4&0xFF|(bd&0xFF>>1|rg&1<<4|rg>>8&1<<5|bd&1<<6|bd>>8&1<<7)<<8)
	case o >= 0x1FF0:
		b := int(r(0x1FF0)>>8) | int(r(0x1FF2))<<8
		w(0x1FF0, r(0x1FF0)&0xFE00|0x00A0)
		w(0x1FF2, r(0x1FF2)&0x7FFF)
		g.bank = 0x100000 + b
	}
}

// --- scrambled programs ---

// ngBits is v with its low bits in another order: order has the bit that
// each comes from, the highest first.
func ngBits(v uint32, order []int) uint32 {
	r := v >> len(order)
	for _, b := range order {
		r = r<<1 | v>>b&1
	}
	return r
}

// ngPages reorders a program's 512 KB pages.
func ngPages(p []byte, from []int) {
	old := append([]byte(nil), p[:len(from)<<19]...)
	for i, f := range from {
		copy(p[i<<19:(i+1)<<19], old[f<<19:])
	}
}

// ngKOF98 undoes KOF '98's first 2 MB: words of the two 1 MB halves
// change places by their address in 512-byte pages.
func ngKOF98(p []byte) {
	old := append([]byte(nil), p[:0x200000]...)
	word := func(to, from int) { copy(p[to:to+2], old[from:]) }
	from := [8]int{0, 0x100000, 4, 0x100004, 0x10000A, 0xA, 0x10000E, 0xE}
	for i := 0x800; i < 0x100000; i += 0x200 {
		for j := i; j < i+0x100; j += 0x10 {
			for k, f := range from {
				word(j+2*k, j+f+0x100)
				word(j+2*k+0x100, j+f)
			}
			for _, k := range [4]int{0, 4, 0xA, 0xE} {
				switch {
				case i >= 0xC0000:
					word(j+k, j+k+0x100)
					word(j+k+0x100, j+k)
				case i >= 0x80000:
					word(j+k, j+k)
					word(j+k+0x100, j+k+0x100)
				}
			}
		}
		word(i, i)
		word(i+2, i+0x100000)
		word(i+0x100, i+0x100)
		word(i+0x102, i+0x100100)
	}
	copy(p[0x100000:], p[0x200000:])
}

// ngSMA is what one game's SMA does.
type ngSMA struct {
	data       []int // the order of the data lines
	fixed      int   // where the first 768 KB are, scrambled
	fixedOrder []int // the order of their (word) address lines
	fixedFirst bool  // they are moved before the banks are put in order
	banked     int   // the size of the banked part
	bankOrder  []int // the order of its address lines, in blocks

	bankAt   uint32 // the bank register, its bits and banks
	bankBits [6]uint
	banks    []int
	random   [2]uint32 // where the random numbers are read
}

func (s *ngSMA) decrypt(p []byte) {
	var swap [0x10000]uint16
	for i := range swap {
		swap[i] = uint16(ngBits(uint32(i), s.data))
	}
	for i := 0x100000; i < 0x900000; i += 2 {
		binary.BigEndian.PutUint16(p[i:], swap[binary.BigEndian.Uint16(p[i:])])
	}
	move := func() {
		for i := 0; i < 0xC0000; i += 2 {
			o := s.fixed + 2*int(ngBits(uint32(i/2), s.fixedOrder))
			copy(p[i:i+2], p[o:])
		}
	}
	if s.fixedFirst {
		move()
	}
	block := 2 << len(s.bankOrder)
	from := make([]int, block/2)
	for i := range from {
		from[i] = 2 * int(ngBits(uint32(i), s.bankOrder))
	}
	old := make([]byte, block)
	for b := 0x100000; b < 0x100000+s.banked; b += block {
		copy(old, p[b:])
		for i, f := range from {
			p[b+2*i], p[b+2*i+1] = old[f], old[f+1]
		}
	}
	if !s.fixedFirst {
		move()
	}
}

var ngSMAs = map[string]*ngSMA{
	"kof99": {
		data:  []int{13, 7, 3, 0, 9, 4, 5, 6, 1, 12, 8, 14, 10, 11, 2, 15},
		fixed: 0x700000, fixedOrder: []int{11, 6, 14, 17, 16, 5, 8, 10, 12, 0, 4, 3, 2, 7, 9, 15, 13, 1},
		banked: 0x600000, bankOrder: []int{6, 2, 4, 9, 8, 3, 1, 7, 0, 5},
		bankAt: 0x2FFFF0, bankBits: [6]uint{14, 6, 8, 10, 12, 5}, random: [2]uint32{0x2FFFF8, 0x2FFFFA},
		banks: []int{0x000000, 0x100000, 0x200000, 0x300000, 0x3CC000, 0x4CC000, 0x3F2000, 0x4F2000,
			0x407800, 0x507800, 0x40D000, 0x50D000, 0x417800, 0x517800, 0x420800, 0x520800,
			0x424800, 0x524800, 0x429000, 0x529000, 0x42E800, 0x52E800, 0x431800, 0x531800,
			0x54D000, 0x551000, 0x567000, 0x592800, 0x588800, 0x581800, 0x599800, 0x594800, 0x598000},
	},
	"garou": {
		data:  []int{13, 12, 14, 10, 8, 2, 3, 1, 5, 9, 11, 4, 15, 0, 6, 7},
		fixed: 0x710000, fixedOrder: []int{4, 5, 16, 14, 7, 9, 6, 13, 17, 15, 3, 1, 2, 12, 11, 8, 10, 0}, fixedFirst: true,
		banked: 0x800000, bankOrder: []int{9, 4, 8, 3, 13, 6, 2, 7, 0, 12, 1, 11, 10, 5},
		bankAt: 0x2FFFC0, bankBits: [6]uint{5, 9, 7, 6, 14, 12}, random: [2]uint32{0x2FFFCC, 0x2FFFF0},
		banks: []int{0x000000, 0x100000, 0x200000, 0x300000, 0x280000, 0x380000, 0x2D0000, 0x3D0000,
			0x2F0000, 0x3F0000, 0x400000, 0x500000, 0x420000, 0x520000, 0x440000, 0x540000,
			0x498000, 0x598000, 0x4A0000, 0x5A0000, 0x4A8000, 0x5A8000, 0x4B0000, 0x5B0000,
			0x4B8000, 0x5B8000, 0x4C0000, 0x5C0000, 0x4C8000, 0x5C8000, 0x4D0000, 0x5D0000,
			0x458000, 0x558000, 0x460000, 0x560000, 0x468000, 0x568000, 0x470000, 0x570000,
			0x478000, 0x578000, 0x480000, 0x580000, 0x488000, 0x588000, 0x490000, 0x590000,
			0x5D0000, 0x5D8000, 0x5E0000, 0x5E8000, 0x5F0000, 0x5F8000, 0x600000},
	},
	"garouo": {
		data:  []int{14, 5, 1, 11, 7, 4, 10, 15, 3, 12, 8, 13, 0, 2, 9, 6},
		fixed: 0x7F8000, fixedOrder: []int{5, 16, 11, 2, 6, 7, 17, 3, 12, 8, 14, 4, 0, 9, 1, 10, 15, 13}, fixedFirst: true,
		banked: 0x800000, bankOrder: []int{12, 8, 1, 7, 11, 3, 13, 10, 6, 9, 5, 4, 0, 2},
		bankAt: 0x2FFFC0, bankBits: [6]uint{4, 8, 14, 2, 11, 13}, random: [2]uint32{0x2FFFCC, 0x2FFFF0},
		banks: []int{0x000000, 0x100000, 0x200000, 0x300000, 0x280000, 0x380000, 0x2D0000, 0x3D0000,
			0x2C8000, 0x3C8000, 0x400000, 0x500000, 0x420000, 0x520000, 0x440000, 0x540000,
			0x598000, 0x698000, 0x5A0000, 0x6A0000, 0x5A8000, 0x6A8000, 0x5B0000, 0x6B0000,
			0x5B8000, 0x6B8000, 0x5C0000, 0x6C0000, 0x5C8000, 0x6C8000, 0x5D0000, 0x6D0000,
			0x458000, 0x558000, 0x460000, 0x560000, 0x468000, 0x568000, 0x470000, 0x570000,
			0x478000, 0x578000, 0x480000, 0x580000, 0x488000, 0x588000, 0x490000, 0x590000,
			0x5D8000, 0x6D8000, 0x5E0000, 0x6E0000, 0x5E8000, 0x6E8000, 0x6E8000},
	},
	"mslug3": {
		data:  []int{4, 11, 14, 3, 1, 13, 0, 7, 2, 8, 12, 15, 10, 9, 5, 6},
		fixed: 0x5D0000, fixedOrder: []int{15, 2, 1, 13, 3, 0, 9, 6, 16, 4, 11, 5, 7, 12, 17, 14, 10, 8}, fixedFirst: true,
		banked: 0x800000, bankOrder: []int{2, 11, 0, 14, 6, 4, 13, 8, 9, 3, 10, 7, 5, 12, 1},
		bankAt: 0x2FFFE4, bankBits: [6]uint{14, 12, 15, 6, 3, 9},
		banks: []int{0x000000, 0x020000, 0x040000, 0x060000, 0x070000, 0x090000, 0x0B0000, 0x0D0000,
			0x0E0000, 0x0F0000, 0x120000, 0x130000, 0x140000, 0x150000, 0x180000, 0x190000,
			0x1A0000, 0x1B0000, 0x1E0000, 0x1F0000, 0x200000, 0x210000, 0x240000, 0x250000,
			0x260000, 0x270000, 0x2A0000, 0x2B0000, 0x2C0000, 0x2D0000, 0x300000, 0x310000,
			0x320000, 0x330000, 0x360000, 0x370000, 0x380000, 0x390000, 0x3C0000, 0x3D0000,
			0x400000, 0x410000, 0x440000, 0x450000, 0x460000, 0x470000, 0x4A0000, 0x4B0000, 0x4C0000},
	},
	"kof2000": {
		data:  []int{12, 8, 11, 3, 15, 14, 7, 0, 10, 13, 6, 5, 9, 2, 1, 4},
		fixed: 0x73A000, fixedOrder: []int{8, 4, 15, 13, 3, 14, 16, 2, 6, 17, 7, 12, 10, 0, 5, 11, 1, 9},
		banked: 0x63A000, bankOrder: []int{4, 1, 3, 8, 6, 2, 7, 0, 9, 5},
		bankAt: 0x2FFFEC, bankBits: [6]uint{15, 14, 7, 3, 10, 5}, random: [2]uint32{0x2FFFD8, 0x2FFFDA},
		banks: []int{0x000000, 0x100000, 0x200000, 0x300000, 0x3F7800, 0x4F7800, 0x3FF800, 0x4FF800,
			0x407800, 0x507800, 0x40F800, 0x50F800, 0x416800, 0x516800, 0x41D800, 0x51D800,
			0x424000, 0x524000, 0x523800, 0x623800, 0x526000, 0x626000, 0x528000, 0x628000,
			0x52A000, 0x62A000, 0x52B800, 0x62B800, 0x52D000, 0x62D000, 0x52E800, 0x62E800,
			0x618000, 0x619000, 0x61A000, 0x61A800},
	},
}

// ngPVC is how one game's program is scrambled for the PVC. Its keys are of
// the ROM's bytes as dumped, low byte first.
type ngPVC struct {
	third      bool     // a third ROM, scrambled with the second
	xor1, xor2 [32]byte // of the first 1 MB and of the rest
	data       []int    // the order of the data lines of each middle word
	first      []int    // the order of the first 1 MB's 64 KB pages
	flip       int      // of the address in the rest, bits 8 to 11
	pages      []int    // the order of its bits 12 to 19
}

func (k *ngPVC) decrypt(p []byte) {
	swap := func() {
		for i := 0; i < len(p); i += 2 {
			p[i], p[i+1] = p[i+1], p[i]
		}
	}
	swap()
	if k.third {
		for i := range 0x100000 {
			p[0x800000+i] ^= p[0x100002|i]
		}
	}
	for i := range 0x100000 {
		p[i] ^= k.xor1[i&31]
	}
	for i := 0x100000; i < 0x800000; i++ {
		p[i] ^= k.xor2[i&31]
	}
	for i := 0x100000; i < 0x800000; i += 4 {
		w := ngBits(uint32(p[i+1])|uint32(p[i+2])<<8, k.data)
		p[i+1], p[i+2] = byte(w), byte(w>>8)
	}
	old := append([]byte(nil), p...)
	for i := range 16 {
		copy(p[i<<16:(i+1)<<16], old[ngBits(uint32(i), k.first)<<16:])
	}
	// the rest goes in order after its last 1 MB
	n := len(p)
	for i := 0x100000; i < n; i += 0x100 {
		o := i&0xF00000 | (i^k.flip<<8)&0xF00 | int(ngBits(uint32(i>>12&0xFF), k.pages))<<12
		to := i + 0x100000
		if to >= n {
			to -= n - 0x100000
		}
		copy(p[to:to+0x100], old[o:])
	}
	swap()
}

var (
	ngXorA = [32]byte{0xC2, 0x4B, 0x74, 0xFD, 0x0B, 0x34, 0xEB, 0xD7, 0x10, 0x6D, 0xF9, 0xCE, 0x5D, 0xD5, 0x61, 0x29,
		0xF5, 0xBE, 0x0D, 0x82, 0x72, 0x45, 0x0F, 0x24, 0xB3, 0x34, 0x1B, 0x99, 0xEA, 0x09, 0xF3, 0x03}
	ngXorB = [32]byte{0x3B, 0x6A, 0xF7, 0xB7, 0xE8, 0xA9, 0x20, 0x99, 0x9F, 0x39, 0x34, 0x0C, 0xC3, 0x9A, 0xA5, 0xC8,
		0xB8, 0x18, 0xCE, 0x56, 0x94, 0x44, 0xE3, 0x7A, 0xF7, 0xDD, 0x42, 0xF0, 0x18, 0x60, 0x92, 0x9F}
	ngDataA = []int{15, 14, 13, 12, 10, 11, 8, 9, 6, 7, 4, 5, 3, 2, 1, 0}
)

var ngPVCs = map[string]*ngPVC{
	"mslug5": {xor1: ngXorA, data: ngDataA, first: []int{1, 0, 3, 2}, flip: 7, pages: []int{5, 4, 7, 6, 1, 0, 3, 2},
		xor2: [32]byte{0x36, 0x09, 0xB0, 0x64, 0x95, 0x0F, 0x90, 0x42, 0x6E, 0x0F, 0x30, 0xF6, 0xE5, 0x08, 0x30, 0x64,
			0x08, 0x04, 0x00, 0x2F, 0x72, 0x09, 0xA0, 0x13, 0xC9, 0x0B, 0xA0, 0x3E, 0xC2, 0x00, 0x40, 0x2B}},
	"svc": {xor1: ngXorB, data: ngDataA, first: []int{2, 3, 0, 1}, flip: 10, pages: []int{4, 5, 6, 7, 1, 0, 3, 2},
		xor2: [32]byte{0x69, 0x0B, 0x60, 0xD6, 0x4F, 0x01, 0x40, 0x1A, 0x9F, 0x0B, 0xF0, 0x75, 0x58, 0x0E, 0x60, 0xB4,
			0x14, 0x04, 0x20, 0xE4, 0xB9, 0x0D, 0x10, 0x89, 0xEB, 0x07, 0x30, 0x90, 0x50, 0x0E, 0x20, 0x26}},
	"kof2003": {third: true, xor1: ngXorB, data: []int{15, 14, 13, 12, 5, 4, 7, 6, 9, 8, 11, 10, 3, 2, 1, 0},
		first: []int{0, 1, 2, 3}, flip: 8, pages: []int{4, 5, 6, 7, 1, 0, 3, 2},
		xor2: [32]byte{0x2F, 0x02, 0x60, 0xBB, 0x77, 0x01, 0x30, 0x08, 0xD8, 0x01, 0xA0, 0xDF, 0x37, 0x0A, 0xF0, 0x65,
			0x28, 0x03, 0xD0, 0x23, 0xD3, 0x03, 0x70, 0x42, 0xBB, 0x06, 0xF0, 0x28, 0xBA, 0x0F, 0xF0, 0x7A}},
	"kof2003h": {third: true, xor1: ngXorA, data: ngDataA, first: []int{1, 0, 3, 2}, flip: 4, pages: []int{6, 7, 4, 5, 0, 1, 2, 3},
		xor2: [32]byte{0x2B, 0x09, 0xD0, 0x7F, 0x51, 0x0B, 0x10, 0x4C, 0x5B, 0x07, 0x70, 0x9D, 0x3E, 0x0B, 0xB0, 0xB6,
			0x54, 0x09, 0xE0, 0xCC, 0x3D, 0x0D, 0x80, 0x99, 0x87, 0x03, 0x90, 0x82, 0xFE, 0x04, 0x20, 0x18}},
}

// --- scrambled samples ---

// ngPCM2 undoes the first PCM2 games' samples: the halves of every so many
// bytes change places.
func ngPCM2(v []byte, size int) {
	for i := range v {
		if j := i ^ size/2; i < j && j < len(v) {
			v[i], v[j] = v[j], v[i]
		}
	}
}

// ngPCM2Key is how a later game's 16 MB of samples are scrambled.
type ngPCM2Key struct {
	add, flip int
	xor       [8]byte
}

func (k ngPCM2Key) decrypt(v []byte) {
	old := make([]byte, 0x1000000)
	copy(old, v)
	for i := range old {
		// address lines 0 and 16 change places
		j := i&^0x10001 | i>>16&1 | i&1<<16
		if j ^= k.flip; j < len(v) {
			v[j] = old[(i+k.add)&0xFFFFFF] ^ k.xor[j&7]
		}
	}
}

var ngPCM2Keys = map[string]ngPCM2Key{
	"kof2002":  {0x000000, 0xA5000, [8]byte{0xF9, 0xE0, 0x5D, 0xF3, 0xEA, 0x92, 0xBE, 0xEF}},
	"kf2k2pls": {0x000000, 0xA5000, [8]byte{0xF9, 0xE0, 0x5D, 0xF3, 0xEA, 0x92, 0xBE, 0xEF}},
	"matrim":   {0xFFCE20, 0x01000, [8]byte{0xC4, 0x83, 0xA8, 0x5F, 0x21, 0x27, 0x64, 0xAF}},
	"mslug5":   {0xFE2CF6, 0x4E001, [8]byte{0xC3, 0xFD, 0x81, 0xAC, 0x6D, 0xE7, 0xBF, 0x9E}},
	"svc":      {0xFFAC28, 0xC2000, [8]byte{0xC3, 0xFD, 0x81, 0xAC, 0x6D, 0xE7, 0xBF, 0x9E}},
	"samsho5":  {0xFEB2C0, 0x0A000, [8]byte{0xCB, 0x29, 0x7D, 0x43, 0xD2, 0x3A, 0xC2, 0xB4}},
	"kof2003":  {0xFF14EA, 0xA7001, [8]byte{0x4B, 0xA4, 0x63, 0x46, 0xF0, 0x91, 0xEA, 0x62}},
	"kof2003h": {0xFF14EA, 0xA7001, [8]byte{0x4B, 0xA4, 0x63, 0x46, 0xF0, 0x91, 0xEA, 0x62}},
	"samsh5sp": {0xFFB440, 0x02000, [8]byte{0x4B, 0xA4, 0x63, 0x46, 0xF0, 0x91, 0xEA, 0x62}},
}

// --- scrambled sprites, text and sound program ---

// cmcTables are a CMC chip's: four for the data and five for the address,
// each indexed by eight address lines.
type cmcTables struct {
	data0hi, data0lo, data1out, data1in [256]byte
	mid1, mid2, top1, top2, low         [256]byte
}

// decrypt undoes the sprites. The data of each four bytes is unscrambled
// by where it is in the ROM, then the four move together.
func (t *cmcTables) decrypt(rom []byte, key uint32) {
	n := len(rom) / 4
	old := make([]byte, len(rom))
	parallel := func(f func(from, to int)) {
		var wg sync.WaitGroup
		const parts = 8
		for i := range parts {
			wg.Add(1)
			go func() {
				defer wg.Done()
				f(n*i/parts, n*(i+1)/parts)
			}()
		}
		wg.Wait()
	}
	parallel(func(from, to int) {
		for i := from; i < to; i++ {
			lo, hi := uint8(i), uint8(i>>8)
			s, d := rom[4*i:][:4], old[4*i:][:4]
			pair := func(a, b int, h, l, one *[256]byte, swap bool) {
				k := one[lo^t.low[hi]]
				x, y := s[a], s[b]
				if swap {
					x, y = y, x
				}
				d[a] = x ^ (h[hi]&0xFE | k&1)
				d[b] = y ^ (k&0xFE | l[hi]&1)
			}
			pair(0, 3, &t.data0hi, &t.data0lo, &t.data1out, hi&1 != 0)
			pair(1, 2, &t.data0lo, &t.data0hi, &t.data1in, (uint8(i>>16)^t.top2[hi])&1 != 0)
		}
	})
	// ROMs of an odd size are two, each scrambled in itself
	big := uint32(1)
	for int(big)*2 <= n {
		big *= 2
	}
	parallel(func(from, to int) {
		for i := from; i < to; i++ {
			a := uint32(i) ^ key
			a ^= uint32(t.mid1[a>>16&0xFF]) << 8
			a ^= uint32(t.mid2[a&0xFF]) << 8
			a ^= uint32(t.top1[a&0xFF]) << 16
			a ^= uint32(t.top2[a>>8&0xFF]) << 16
			a ^= uint32(t.low[a>>8&0xFF])
			if uint32(i) < big {
				a &= big - 1
			} else {
				a = big + a&(uint32(n)-big-1)
			}
			copy(rom[4*i:4*i+4], old[4*a:])
		}
	})
}

// ngFixFromSprites is the text that lies at the end of the sprites.
func ngFixFromSprites(s []byte, size int) []byte {
	f, src := make([]byte, size), s[len(s)-size:]
	for i := range f {
		f[i] = src[i&^31|i&7<<2|^i&8>>2|i>>4&1]
	}
	return f
}

// m1Orders are the orders of the sound program's address lines in each of
// its 64 KB, the lowest first.
var m1Orders = [8][16]uint{
	{15, 14, 10, 7, 1, 2, 3, 8, 0, 12, 11, 13, 6, 9, 5, 4},
	{7, 1, 8, 11, 15, 9, 2, 3, 5, 13, 4, 14, 10, 0, 6, 12},
	{8, 6, 14, 3, 10, 7, 15, 1, 4, 0, 2, 5, 13, 11, 12, 9},
	{2, 8, 15, 9, 3, 4, 11, 7, 13, 6, 0, 10, 1, 12, 14, 5},
	{1, 13, 6, 15, 14, 3, 8, 10, 9, 4, 7, 12, 5, 2, 0, 11},
	{11, 15, 3, 4, 7, 0, 9, 2, 6, 14, 12, 1, 8, 5, 10, 13},
	{10, 5, 13, 8, 6, 15, 1, 14, 11, 9, 3, 0, 12, 7, 4, 2},
	{9, 3, 7, 0, 2, 12, 4, 11, 14, 10, 5, 8, 15, 13, 1, 6},
}

// ngM1 undoes a CMC50 game's sound program. The key is the sum of its
// first 64 KB.
func ngM1(crypt, plain []byte) []byte {
	if crypt == nil {
		crypt = plain
	}
	rom := make([]byte, 0x80000)
	copy(rom, crypt)
	var key uint16
	for _, b := range rom[:0x10000] {
		key += uint16(b)
	}
	key = uint16(ngBits(uint32(key), []int{12, 0, 2, 4, 8, 15, 7, 13, 10, 1, 3, 6, 11, 9, 14, 5}))
	out := make([]byte, len(rom))
	for i := range out {
		v := uint32(uint16(i) ^ key)
		var a uint32
		for to, from := range m1Orders[i>>16] {
			a |= v >> from & 1 << to
		}
		a ^= uint32(m1Low[a>>8])
		a ^= uint32(m1High[a&0xFF]) << 8
		a = ngBits(a, []int{7, 15, 14, 6, 5, 13, 12, 4, 11, 3, 10, 2, 9, 1, 8, 0})
		out[i] = rom[i&^0xFFFF|int(a)]
	}
	return out
}
