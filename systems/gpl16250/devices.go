package gpl16250

const (
	nandDataBytes  = 2048
	nandSpareBytes = 64
	nandPageBytes  = nandDataBytes + nandSpareBytes
)

// NAND is the MobiGo 2's 2 KiB-page NAND flash (stored with its spare area).
type NAND struct {
	Bytes      []byte
	Command    uint16
	AddrLow    uint16
	AddrHigh   uint16
	Ctrl       uint16
	Type       uint16
	DMAIntCtrl uint16
	Cursor     uint32
	Effective  uint32
	ColumnOK   bool
	Status     uint8
	Dirty      bool
	// Small marks a small-page part (512 data + 16 spare bytes a page; the
	// TV games' 64 and 256 MB chips) instead of the MobiGo 2's 2 KB pages.
	Small uint64 // 1: small pages (8 bytes, the struct's alignment, so the saved layout is unchanged)
}

// smallID is a small-page part's ID by its size: Toshiba TC58DVM92 98 76
// (64 MB) or TC58NVM9 98 79 (128 MB, also for the larger dumps). The JAKKS
// games' own loaders know only some Toshiba, SanDisk, Macronix and Samsung
// parts and fall back to the boot ROM's USB mode on others; Samsung's 71
// makes them treat the chip as large-page. On the IDs they list, the newer
// loaders take a shortcut: the second stage is the 128 pages from page 32.
// Toy Story Mania keeps copies of its loader there (its first block is
// repeated three times) and the second stage at page 0x60, which only the
// general path finds, so a 64 MB image laid out that way gets SanDisk's
// 45 76, which those loaders do not list.
func (n *NAND) smallID() [5]uint16 {
	if mb := len(n.Bytes) / 528 * 512 >> 20; mb >= 128 {
		return [5]uint16{0x98, 0x79, 0xff, 0xff, 0xff}
	}
	if n.loaderRepeated() {
		return [5]uint16{0x45, 0x76, 0xff, 0xff, 0xff}
	}
	return [5]uint16{0x98, 0x76, 0xff, 0xff, 0xff}
}

// LoaderRepeated reports whether page 32 repeats the loader (Toy Story
// Mania's layout, as opposed to Star Wars').
func (n *NAND) LoaderRepeated() bool { return n.loaderRepeated() }

// loaderRepeated reports whether page 32 holds a copy of page 0's loader.
func (n *NAND) loaderRepeated() bool {
	const p = 528
	if len(n.Bytes) < 33*p {
		return false
	}
	a, b := n.Bytes[:512], n.Bytes[32*p:32*p+512]
	return string(a[:10]) == "PGandnandn" && string(a) == string(b)
}

func (n *NAND) dataBytes() uint32 {
	if n.Small != 0 {
		return 512
	}
	return nandDataBytes
}

func (n *NAND) pageBytes() uint32 {
	if n.Small != 0 {
		return 528
	}
	return nandPageBytes
}

func (n *NAND) init() {
	n.DMAIntCtrl = 0x1600
	n.ColumnOK = true
	n.Status = 0x40
}

func (n *NAND) packedLargePage() bool { return n.Type&0x0f == 0x07 }

func (n *NAND) selectedPage() uint32 {
	if n.Small != 0 && n.Type&0x0f != 0 { // the controller sends column 0 itself
		return uint32(n.AddrLow) | uint32(n.AddrHigh)<<16
	}
	if n.Small != 0 { // small pages: a byte of column, then the page
		return uint32(n.AddrLow)>>8 | uint32(n.AddrHigh)<<8
	}
	if n.packedLargePage() {
		return uint32(n.AddrLow) | uint32(n.AddrHigh)<<16
	}
	return uint32(n.AddrHigh)
}

func (n *NAND) pageProgrammed(p uint32) bool {
	first := uint64(p) * uint64(n.pageBytes())
	if first >= uint64(len(n.Bytes)) {
		return false
	}
	end := first + uint64(n.pageBytes())
	if end > uint64(len(n.Bytes)) {
		end = uint64(len(n.Bytes))
	}
	for _, v := range n.Bytes[first:end] {
		if v != 0xff {
			return true
		}
	}
	return false
}

func (n *NAND) recalc() {
	page := n.selectedPage()
	if n.Small == 0 && n.packedLargePage() && page >= 0x1000 {
		if sh := page >> 4; !n.pageProgrammed(page) && n.pageProgrammed(sh) {
			page = sh
		}
	}
	column := uint32(0)
	if n.Small != 0 {
		if n.Type&0x0f == 0 {
			column = uint32(n.AddrLow) & 0xff
		}
		switch n.Command {
		case 0x01: // the page's second half
			column += 256
		case 0x50: // its spare bytes
			column = 512 + column&0x0f
		}
	} else if !n.packedLargePage() {
		column = uint32(n.AddrLow)
	}
	if n.Ctrl&0x4000 != 0 && n.Small == 0 {
		column *= 2
	}
	base := page * n.pageBytes()
	switch {
	case column < n.dataBytes():
		n.Effective = base + column
		n.ColumnOK = true
	case column < n.pageBytes():
		n.Effective = base + n.dataBytes() + (column - n.dataBytes())
		n.ColumnOK = true
	default:
		n.Effective = base
		n.ColumnOK = false
	}
}

func (n *NAND) eraseSelectedBlock() {
	firstPage := n.selectedPage() &^ 63
	first := uint64(firstPage) * uint64(n.pageBytes())
	if first >= uint64(len(n.Bytes)) {
		n.Status = 0x41
		return
	}
	end := first + 64*uint64(n.pageBytes())
	if end > uint64(len(n.Bytes)) {
		end = uint64(len(n.Bytes))
	}
	for i := first; i < end; i++ {
		if n.Bytes[i] != 0xff {
			n.Dirty = true
			n.Bytes[i] = 0xff
		}
	}
	n.Status = 0x40
}

func (n *NAND) writeData(v uint16) {
	if n.Command != 0x80 && n.Command != 0x85 {
		return
	}
	p := n.Effective + n.Cursor
	n.Cursor++
	if n.ColumnOK && p < uint32(len(n.Bytes)) {
		prog := n.Bytes[p] & uint8(v)
		if prog != n.Bytes[p] {
			n.Dirty = true
		}
		n.Bytes[p] = prog
		n.Status = 0x40
	} else {
		n.Status = 0x41
	}
}

func (n *NAND) readData() uint16 {
	switch n.Command {
	case 0x90:
		id := [5]uint16{0x98, 0xf1, 0x80, 0x15, 0x40}
		if n.Small != 0 {
			id = n.smallID()
		}
		i := n.Cursor
		n.Cursor++
		if i > 4 {
			i = 4
		}
		return id[i]
	case 0x70:
		return uint16(n.Status)
	case 0x00, 0x01, 0x30, 0x50:
		p := n.Effective + n.Cursor
		n.Cursor++
		inPage := n.ColumnOK && n.Cursor <= n.pageBytes()-n.Effective%n.pageBytes()
		if inPage && p < uint32(len(n.Bytes)) {
			return uint16(n.Bytes[p])
		}
		return 0xff
	}
	return 0xffff
}

// SPINor is the 2 MiB SPI NOR flash the MobiGo 2 boots from.
type SPINor struct {
	Bytes        []byte
	RX           []uint8
	Command      uint8
	Address      uint32
	AddrLeft     uint8
	DummyLeft    uint8
	IDIndex      uint8
	ChipSelected bool
}

func (s *SPINor) init() {}

func (s *SPINor) resetTransaction() {
	s.Command, s.Address, s.AddrLeft, s.DummyLeft, s.IDIndex = 0, 0, 0, 0, 0
	s.RX = s.RX[:0]
}

func (s *SPINor) setChipSelect(sel bool) {
	if sel == s.ChipSelected {
		return
	}
	s.ChipSelected = sel
	s.resetTransaction()
}

func (s *SPINor) readFlash() uint8 {
	if len(s.Bytes) == 0 {
		return 0xff
	}
	v := s.Bytes[s.Address%uint32(len(s.Bytes))]
	s.Address = (s.Address + 1) & 0xffffff
	return v
}

func (s *SPINor) writeTX(v uint16) {
	d := uint8(v)
	if s.Command == 0 {
		s.Command = d
		s.Address, s.AddrLeft, s.DummyLeft, s.IDIndex = 0, 0, 0, 0
		if d == 0x05 {
			s.RX = append(s.RX, 0)
		} else {
			s.RX = append(s.RX, 0xff)
		}
		switch d {
		case 0x03, 0x0b:
			s.AddrLeft = 3
		case 0xff, 0x00:
			s.Command = 0
		}
		return
	}
	switch s.Command {
	case 0x9f:
		id := [3]uint8{0xc2, 0x20, 0x15}
		i := s.IDIndex
		s.IDIndex++
		if i > 2 {
			i = 2
		}
		s.RX = append(s.RX, id[i])
	case 0x05:
		s.RX = append(s.RX, 0)
	case 0xab:
		s.RX = append(s.RX, 0x15)
	case 0x03, 0x0b:
		switch {
		case s.AddrLeft != 0:
			s.Address = (s.Address<<8 | uint32(d)) & 0xffffff
			s.AddrLeft--
			if s.AddrLeft == 0 && s.Command == 0x0b {
				s.DummyLeft = 1
			}
			s.RX = append(s.RX, 0xff)
		case s.DummyLeft != 0:
			s.DummyLeft--
			s.RX = append(s.RX, 0xff)
		default:
			s.RX = append(s.RX, s.readFlash())
		}
	default:
		s.RX = append(s.RX, 0xff)
	}
}

func (s *SPINor) readRX() uint16 {
	if len(s.RX) != 0 {
		v := s.RX[0]
		s.RX = s.RX[1:]
		return uint16(v)
	}
	if (s.Command == 0x03 || s.Command == 0x0b) && s.AddrLeft == 0 && s.DummyLeft == 0 {
		return uint16(s.readFlash())
	}
	return 0xff
}
