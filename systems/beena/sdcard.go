package beena

import "encoding/binary"

// The SD card reader (a peripheral sold for saving games and drawings) is
// wired to two auxiliary registers and driven by the game in SPI mode, a bit
// at a time:
//
//	0x50030008 (write): bit 3 chip select (1: not selected), bit 5 clock,
//	                    bit 6 data to the card
//	0x5003000C (read):  bit 4 data from the card, bit 7 card detect
//	                    (0: a card is in)
//
// The card is a standard SD card (version 1, byte addresses) held in Img:
// the commands the games use to start it, read and write blocks.

// SDCard is the card in the reader (Img nil: no card).
type SDCard struct {
	Img   []byte       // the card's contents (not kept in states)
	Dirty map[int]bool // 512-byte blocks written since the host last saved them

	sel, sck bool
	bits     int  // clock edges into the current byte
	in, out  byte // byte being received, byte being sent
	next     byte // the byte to send after this one

	cmd    [6]byte
	cmdLen int
	app    bool   // the last command was CMD55
	queue  []byte // bytes to send
	idle   bool

	Cmds    int    // commands received (for tests)
	Unknown []byte // commands it did not know (for tests)

	readAt int // multiple-block read: the next block (-1 none)
	wr     int // writing: 0 no, 1 waiting for a data token, 2 receiving a block
	wrAt   int
	wrMany bool
	wrBuf  []byte
}

const sdBlock = 512

// NewSDCard puts a card with the contents img in the reader.
func NewSDCard(img []byte) *SDCard { return &SDCard{Img: img, readAt: -1, out: 0xff, next: 0xff} }

// present reports whether a card is in the reader.
func (s *SDCard) present() bool { return s != nil && len(s.Img) >= sdBlock }

// status is register 0x5003000C.
func (s *SDCard) status() uint32 {
	if !s.present() {
		return 0x90 // no card; the data line floats high
	}
	if s.sel && s.bits > 0 && s.out>>(8-s.bits)&1 == 0 {
		return 0
	}
	return 0x10
}

// control is a write to register 0x50030008.
func (s *SDCard) control(v uint32) {
	if !s.present() {
		return
	}
	sel, sck, mosi := v&8 == 0, v&0x20 != 0, v&0x40 != 0
	if sel != s.sel {
		s.sel, s.bits = sel, 0
		s.out = 0xff
	}
	if sck && !s.sck && s.sel { // rising edge: the card takes a bit
		if s.bits == 8 {
			s.bits = 0
			s.out = s.next
		}
		s.bits++
		s.in <<= 1
		if mosi {
			s.in |= 1
		}
		if s.bits == 8 {
			s.next = s.byteIn(s.in)
		}
	}
	s.sck = sck
}

// byteIn takes a whole byte from the host and gives the byte to send next.
func (s *SDCard) byteIn(b byte) byte {
	switch {
	case s.wr == 1:
		switch {
		case b == 0xfe || (s.wrMany && b == 0xfc):
			s.wr, s.wrBuf = 2, s.wrBuf[:0]
		case s.wrMany && b == 0xfd: // stop
			s.wr = 0
			s.queue = append(s.queue, 0x00, 0xff)
		}
		return s.pop()
	case s.wr == 2:
		s.wrBuf = append(s.wrBuf, b)
		if len(s.wrBuf) == sdBlock+2 { // the block and its CRC
			s.store(s.wrAt, s.wrBuf[:sdBlock])
			s.wrAt += sdBlock
			s.queue = append(s.queue, 0x05, 0x00, 0xff) // accepted, then busy
			s.wr = 0
			if s.wrMany {
				s.wr = 1
			}
		}
		return s.pop()
	}
	if s.cmdLen == 0 && b&0xc0 != 0x40 {
		return s.pop()
	}
	s.cmd[s.cmdLen] = b
	s.cmdLen++
	if s.cmdLen < 6 {
		return s.pop()
	}
	s.cmdLen = 0
	s.command(s.cmd[0]&0x3f, binary.BigEndian.Uint32(s.cmd[1:5]))
	return s.pop()
}

func (s *SDCard) pop() byte {
	if len(s.queue) == 0 && s.readAt >= 0 && s.readAt+sdBlock <= len(s.Img) {
		s.queueBlock(s.readAt) // the next block of a multiple-block read
		s.readAt += sdBlock
	}
	if len(s.queue) == 0 {
		return 0xff
	}
	b := s.queue[0]
	s.queue = s.queue[1:]
	return b
}

func (s *SDCard) queueBlock(at int) {
	s.queueData(s.Img[at : at+sdBlock])
}

// queueData sends a data block: start token, the data and its CRC.
func (s *SDCard) queueData(d []byte) {
	s.queue = append(s.queue, 0xff, 0xfe)
	s.queue = append(s.queue, d...)
	c := crc16(d)
	s.queue = append(s.queue, byte(c>>8), byte(c))
}

// crc16 is the CRC-16-CCITT of SD data blocks.
func crc16(d []byte) uint16 {
	var c uint16
	for _, b := range d {
		c ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if c&0x8000 != 0 {
				c = c<<1 ^ 0x1021
			} else {
				c <<= 1
			}
		}
	}
	return c
}

// crc7 is the CRC of SD commands and registers.
func crc7(d []byte) byte {
	var c byte
	for _, b := range d {
		for i := 7; i >= 0; i-- {
			bit := b>>uint(i)&1 ^ c>>6&1
			c = c << 1 & 0x7f
			if bit != 0 {
				c ^= 0x09
			}
		}
	}
	return c
}

func (s *SDCard) store(at int, b []byte) {
	if at < 0 || at+sdBlock > len(s.Img) {
		return
	}
	copy(s.Img[at:], b)
	if s.Dirty == nil {
		s.Dirty = map[int]bool{}
	}
	s.Dirty[at/sdBlock] = true
}

func (s *SDCard) command(c byte, arg uint32) {
	s.Cmds++
	app := s.app
	s.app = false
	r1 := byte(0)
	if s.idle {
		r1 = 1
	}
	resp := func(b ...byte) { s.queue = append(append(s.queue[:0], 0xff), b...) }
	at := int(arg)
	switch {
	case c == 0: // GO_IDLE_STATE
		s.idle, s.readAt, s.wr = true, -1, 0
		resp(0x01)
	case c == 8: // SEND_IF_COND: a version 1 card does not know it
		resp(r1 | 0x04)
	case c == 1, app && c == 41: // start
		s.idle = false
		resp(0x00)
	case c == 55: // an application command follows
		s.app = true
		resp(r1)
	case c == 58: // READ_OCR: powered up, 3.2-3.4 V, byte addresses
		resp(r1, 0x80, 0xff, 0x80, 0x00)
	case c == 59: // CRC_ON_OFF: accepted (CRCs are not checked)
		resp(r1)
	case c == 16: // SET_BLOCKLEN
		if arg == sdBlock {
			resp(r1)
		} else {
			resp(r1 | 0x40)
		}
	case c == 9: // SEND_CSD
		resp(r1)
		s.queueData(s.csd())
	case c == 10: // SEND_CID
		resp(r1)
		cid := []byte{0x03, 'H', 'P', 'H', 'O', 'P', 'P', 'R', 0x10, 0, 0, 0, 1, 0x01, 0x6c, 0}
		cid[15] = crc7(cid[:15])<<1 | 1
		s.queueData(cid)
	case c == 13: // SEND_STATUS
		resp(r1, 0x00)
	case c == 12: // STOP_TRANSMISSION
		s.readAt = -1
		resp(0xff, r1, 0x00, 0xff) // a stuff byte, then busy
	case c == 17: // READ_SINGLE_BLOCK
		if at < 0 || at+sdBlock > len(s.Img) {
			resp(r1 | 0x40)
			return
		}
		resp(r1)
		s.queueBlock(at)
	case c == 18: // READ_MULTIPLE_BLOCK
		if at < 0 || at+sdBlock > len(s.Img) {
			resp(r1 | 0x40)
			return
		}
		resp(r1)
		s.queueBlock(at)
		s.readAt = at + sdBlock
	case c == 24, c == 25: // WRITE_BLOCK, WRITE_MULTIPLE_BLOCK
		if at < 0 || at+sdBlock > len(s.Img) {
			resp(r1 | 0x40)
			return
		}
		resp(r1)
		s.wr, s.wrAt, s.wrMany = 1, at, c == 25
	case app && (c == 13 || c == 22 || c == 23 || c == 51):
		resp(r1, 0x00) // statuses the games do not look into
	default:
		if len(s.Unknown) < 16 {
			s.Unknown = append(s.Unknown, c)
		}
		resp(r1 | 0x04) // illegal command
	}
}

// csd is the card-specific data of a version 1 card the size of Img.
func (s *SDCard) csd() []byte {
	var b [16]byte
	set := func(hi, lo int, v uint32) { // CSD bits hi..lo (127..0)
		for i := lo; i <= hi; i++ {
			if v>>(i-lo)&1 != 0 {
				b[15-i/8] |= 1 << (i % 8)
			}
		}
	}
	set(119, 112, 0x0e) // TAAC
	set(103, 96, 0x32)  // TRAN_SPEED 25 MHz
	set(95, 84, 0x5b5)  // CCC
	set(83, 80, 9)      // READ_BL_LEN 512
	set(73, 62, uint32(len(s.Img)/(sdBlock*512))-1)
	set(49, 47, 7) // C_SIZE_MULT: 512
	set(46, 46, 1) // ERASE_BLK_EN
	set(45, 39, 0x7f)
	set(28, 26, 2)     // R2W_FACTOR
	set(25, 22, 9)     // WRITE_BL_LEN 512
	set(79, 79, 1)     // READ_BL_PARTIAL
	set(61, 50, 0xfff) // supply currents
	b[15] = crc7(b[:15])<<1 | 1
	return b[:]
}

// NewSDImage makes an empty card of mb megabytes, partitioned and
// formatted FAT16 as cards come from the shop.
func NewSDImage(mb int) []byte {
	img := make([]byte, mb<<20)
	total := uint32(len(img) / sdBlock)
	const start = 63 // the partition's first sector
	n := total - start
	// partition table
	p := img[446:]
	p[4] = 0x06 // FAT16
	binary.LittleEndian.PutUint32(p[8:], start)
	binary.LittleEndian.PutUint32(p[12:], n)
	img[510], img[511] = 0x55, 0xaa
	// boot sector
	bs := img[start*sdBlock:]
	copy(bs, []byte{0xeb, 0x3c, 0x90})
	copy(bs[3:], "HOPPER  ")
	const spc = 4 // sectors a cluster
	binary.LittleEndian.PutUint16(bs[11:], sdBlock)
	bs[13] = spc
	binary.LittleEndian.PutUint16(bs[14:], 1) // reserved sectors
	bs[16] = 2                                // FATs
	binary.LittleEndian.PutUint16(bs[17:], 512)
	if n < 0x10000 {
		binary.LittleEndian.PutUint16(bs[19:], uint16(n))
	} else {
		binary.LittleEndian.PutUint32(bs[32:], n)
	}
	bs[21] = 0xf8
	clusters := n / spc
	fatSecs := uint16((clusters*2 + sdBlock - 1) / sdBlock)
	binary.LittleEndian.PutUint16(bs[22:], fatSecs)
	binary.LittleEndian.PutUint16(bs[24:], 63)
	binary.LittleEndian.PutUint16(bs[26:], 255)
	binary.LittleEndian.PutUint32(bs[28:], start)
	bs[36] = 0x80
	bs[38] = 0x29
	binary.LittleEndian.PutUint32(bs[39:], 0x20051206)
	copy(bs[43:], "BEENA      ")
	copy(bs[54:], "FAT16   ")
	bs[510], bs[511] = 0x55, 0xaa
	for f := 0; f < 2; f++ {
		fat := img[(start+1+uint32(f)*uint32(fatSecs))*sdBlock:]
		fat[0], fat[1], fat[2], fat[3] = 0xf8, 0xff, 0xff, 0xff
	}
	return img
}
