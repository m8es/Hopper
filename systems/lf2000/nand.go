package lf2000

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"
)

// NAND flash chip (large-page, 5 address cycles) on the static bus at
// 0x2C000000: data +0x00, command +0x10, address +0x18. The onboard chip is
// bank 0; the cartridge slot is bank 1.

type NAND struct {
	ID       []byte
	PageSize int
	OOBSize  int
	BlockPgs int
	Pages    int
	data     map[uint32][]byte // page -> PageSize+OOBSize bytes; missing = erased
	Dirty    bool
	ReadOnly bool // program and erase commands are ignored (write-protected)
	cmd      byte
	addr     []byte
	out      []byte
	outPos   int
	progPage uint32
	progCol  int
	progBuf  []byte
	status   byte
}

// NewNAND1G returns a blank Samsung K9K8G08-class chip: 1 GB, 2K pages, 128K blocks.
func NewNAND1G() *NAND {
	return &NAND{ID: []byte{0xEC, 0xD3, 0x51, 0x95, 0x58}, PageSize: 2048, OOBSize: 64, BlockPgs: 64,
		Pages: 1 << 19, data: map[uint32][]byte{}, status: 0xE0}
}

func (n *NAND) full() int { return n.PageSize + n.OOBSize }

func (n *NAND) page(p uint32) []byte {
	if d, ok := n.data[p]; ok {
		return d
	}
	return nil
}

func (n *NAND) rowCol() (uint32, int) {
	col := int(n.addr[0]) | int(n.addr[1])<<8
	var row uint32
	for i := 2; i < len(n.addr) && i < 5; i++ {
		row |= uint32(n.addr[i]) << (8 * uint(i-2))
	}
	return row % uint32(n.Pages), col
}

func (n *NAND) loadOut(row uint32, col int) {
	if cap(n.out) < n.full() {
		n.out = make([]byte, n.full())
	}
	n.out = n.out[:n.full()]
	if d := n.page(row); d != nil {
		copy(n.out, d)
	} else {
		for i := range n.out {
			n.out[i] = 0xff
		}
	}
	n.outPos = col
}

func (n *NAND) Command(c byte) {
	switch c {
	case 0xFF:
		n.out, n.outPos = nil, 0
	case 0x90, 0x00, 0x60, 0x05:
		n.addr = n.addr[:0]
	case 0x70:
		n.out, n.outPos = []byte{n.status}, 0
		n.cmd = c
		return
	case 0x80:
		n.addr = n.addr[:0]
		n.progBuf = nil
	case 0x85:
		n.addr = n.addr[:0]
	case 0x30:
		if len(n.addr) >= 4 {
			row, col := n.rowCol()
			n.loadOut(row, col)
		}
	case 0xE0:
		if len(n.addr) >= 2 && n.out != nil {
			n.outPos = int(n.addr[0]) | int(n.addr[1])<<8
		}
	case 0x10:
		if n.ReadOnly {
			n.progBuf = nil
		}
		if n.progBuf != nil {
			// Pages are replaced, never changed in place, so a Snapshot
			// taken earlier can be written out while the chip stays in use.
			d := bytes.Repeat([]byte{0xff}, n.full())
			if old := n.page(n.progPage); old != nil {
				copy(d, old)
			}
			for i, b := range n.progBuf {
				d[i] &= b
			}
			n.data[n.progPage] = d
			n.progBuf = nil
			n.Dirty = true
		}
	case 0xD0:
		if len(n.addr) >= 2 && !n.ReadOnly {
			var row uint32
			for i := 0; i < len(n.addr) && i < 3; i++ {
				row |= uint32(n.addr[i]) << (8 * uint(i))
			}
			row -= row % uint32(n.BlockPgs)
			for p := row; p < row+uint32(n.BlockPgs); p++ {
				delete(n.data, p)
			}
			n.Dirty = true
		}
	}
	n.cmd = c
}

func (n *NAND) Address(a byte) {
	n.addr = append(n.addr, a)
	switch n.cmd {
	case 0x90:
		if a == 0 {
			n.out = append([]byte{}, n.ID...)
		} else {
			n.out = []byte{0, 0, 0, 0, 0}
		}
		n.outPos = 0
	case 0x80:
		if len(n.addr) == 5 {
			n.progPage, n.progCol = n.rowCol()
			n.progBuf = bytes.Repeat([]byte{0xff}, n.full())
		}
	case 0x85:
		if len(n.addr) == 2 {
			n.progCol = int(n.addr[0]) | int(n.addr[1])<<8
		}
	}
}

func (n *NAND) GetByte() byte {
	if n.cmd == 0x70 {
		return n.status
	}
	if n.outPos < len(n.out) {
		b := n.out[n.outPos]
		n.outPos++
		return b
	}
	return 0xff
}

func (n *NAND) PutByte(b byte) {
	if n.progBuf != nil && n.progCol < len(n.progBuf) {
		n.progBuf[n.progCol] = b
		n.progCol++
	}
}

// Snapshot returns a frozen copy of the chip's contents that can be saved
// from another thread. It is cheap: page data is shared, not copied.
func (n *NAND) Snapshot() *NAND {
	c := &NAND{ID: n.ID, PageSize: n.PageSize, OOBSize: n.OOBSize, BlockPgs: n.BlockPgs, Pages: n.Pages, data: make(map[uint32][]byte, len(n.data))}
	for p, d := range n.data {
		c.data[p] = d
	}
	return c
}

// Save writes the chip contents (only pages that hold data) as a gzip stream.
func (n *NAND) Save(w io.Writer) error {
	zw, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	hdr := make([]byte, 16)
	copy(hdr, "LFNAND1\x00")
	binary.LittleEndian.PutUint32(hdr[8:], uint32(n.full()))
	binary.LittleEndian.PutUint32(hdr[12:], uint32(len(n.data)))
	zw.Write(hdr)
	var pn [4]byte
	for p, d := range n.data {
		binary.LittleEndian.PutUint32(pn[:], p)
		zw.Write(pn[:])
		zw.Write(d)
	}
	return zw.Close()
}

// Load replaces the chip contents from a stream written by Save.
func (n *NAND) Load(r io.Reader) error { return n.load(r, false) }

// load reads an image; strict also reads to the end of the stream, which
// makes the decompressor verify its checksum.
func (n *NAND) load(r io.Reader, strict bool) error {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	hdr := make([]byte, 16)
	if _, err := io.ReadFull(zr, hdr); err != nil || string(hdr[:7]) != "LFNAND1" {
		return errors.New("not a storage image")
	}
	if int(binary.LittleEndian.Uint32(hdr[8:])) != n.full() {
		return errors.New("storage image is for a different chip")
	}
	cnt := binary.LittleEndian.Uint32(hdr[12:])
	data := make(map[uint32][]byte, cnt)
	var pn [4]byte
	for i := uint32(0); i < cnt; i++ {
		if _, err := io.ReadFull(zr, pn[:]); err != nil {
			return err
		}
		d := make([]byte, n.full())
		if _, err := io.ReadFull(zr, d); err != nil {
			return err
		}
		data[binary.LittleEndian.Uint32(pn[:])] = d
	}
	if strict {
		var one [1]byte
		if _, err := io.ReadFull(zr, one[:]); err != io.EOF {
			return errors.New("the storage image is damaged")
		}
	}
	n.data = data
	n.Dirty = false
	return nil
}

// ---- bus glue ----

func (m *Machine) nandSel() *NAND {
	if m.regs[0x2b07c]&3 == 0 {
		return m.Flash
	}
	return m.Cart
}

func (m *Machine) nandRead(off uint32, size int) uint32 {
	n := m.nandSel()
	if off != 0 {
		return 0
	}
	var v uint32
	for i := 0; i < size; i++ {
		b := byte(0xff)
		if n != nil {
			b = n.GetByte()
		} else {
			b = 0
		}
		v |= uint32(b) << (8 * uint(i))
	}
	return v
}

func (m *Machine) nandWrite(off uint32, size int, v uint32) {
	n := m.nandSel()
	if n == nil {
		return
	}
	switch off {
	case 0x00:
		for i := 0; i < size; i++ {
			n.PutByte(byte(v >> (8 * uint(i))))
		}
	case 0x10:
		n.Command(byte(v))
		m.nandReady = true
	case 0x18:
		n.Address(byte(v))
	}
}

// NewNANDImage makes a chip from a raw dump: every page followed by its
// spare area, as a flash programmer reads it. Blank pages are not stored.
func NewNANDImage(id []byte, pageSize, oobSize, blockPgs int, img []byte) *NAND {
	n := &NAND{ID: id, PageSize: pageSize, OOBSize: oobSize, BlockPgs: blockPgs,
		data: map[uint32][]byte{}, status: 0xE0}
	full := n.full()
	n.Pages = len(img) / full
	for p := 0; p < n.Pages; p++ {
		src := img[p*full : (p+1)*full]
		blank := true
		for _, b := range src {
			if b != 0xff {
				blank = false
				break
			}
		}
		if !blank {
			n.data[uint32(p)] = append([]byte(nil), src...)
		}
	}
	return n
}

// PageData returns a page with its spare area (nil when erased). The slice
// must not be changed.
func (n *NAND) PageData(p uint32) []byte { return n.page(p) }

// SetPage replaces a page with its spare area (nil erases it).
func (n *NAND) SetPage(p uint32, d []byte) {
	if d == nil {
		delete(n.data, p)
	} else {
		n.data[p] = d
	}
	n.Dirty = true
}

// SetStatus sets the status byte the chip reports (0xE0 ready, not protected).
func (n *NAND) SetStatus(s byte) { n.status = s }
