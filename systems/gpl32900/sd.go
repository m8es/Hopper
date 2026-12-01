package gpl32900

import "encoding/binary"

// The SD/MMC controllers (SD0 at 0x92B0B000 holds the built-in eMMC; SD1 is
// the card slot) and the APB DMA engine that moves their data. Register
// and bit names are from reg_sd.h, hal_sd.h and hal_apbdma0.c.

const (
	sdStCtrlBusy   = 0x0001
	sdStCardBusy   = 0x0002
	sdStCmdDone    = 0x0004
	sdStDataDone   = 0x0008
	sdStRespFull   = 0x0040
	sdStBufFull    = 0x0080
	sdStBufEmpty   = 0x0100
	sdStTimeOut    = 0x0200
	sdStCardInside = 0x1000
)

// EMMC is the built-in storage chip: its registers and its contents.
type EMMC struct {
	Disk   *Disk
	ExtCSD [512]byte
	CSD    [16]byte // big-endian, as sent (bit 127 first)
	CID    [16]byte
	state  int // 0 idle, 1 ready, 2 ident, 3 stby, 4 tran, 5 data, 6 rcv
	rca    uint32

	// a transfer under way
	rd, wr  bool
	addr    int64 // next byte on the disk
	left    int   // blocks still to go (-1: until stopped)
	buf     []byte
	special []byte // a one-off data block (EXT_CSD)
}

// NewEMMC makes the chip for disk; regs, when not nil, is the 544-byte
// register dump (EXT_CSD, then CID and CSD, each byte-reversed) taken
// from the console.
func NewEMMC(disk *Disk, regs []byte) *EMMC {
	e := &EMMC{Disk: disk}
	if len(regs) >= 544 {
		copy(e.ExtCSD[:], regs[:512])
		for i := 0; i < 16; i++ {
			e.CID[i] = regs[527-i]
			e.CSD[i] = regs[543-i]
		}
	} else {
		// what the InnoTab 2's own chip reports, with this disk's size
		copy(e.CSD[:], []byte{0xd0, 0x0e, 0x00, 0x32, 0x0f, 0x5a, 0x03, 0xa7, 0xff, 0xff, 0xff, 0xe1, 0x96, 0x40, 0x00, 0xdd})
		copy(e.CID[:], []byte{0x11, 0x01, 0x00, 0x00, 0x30, 0x32, 0x47, 0x34, 0x39, 0x00, 0x18, 0x61, 0x92, 0xe8, 0x5f, 0x53})
		e.ExtCSD[192] = 5 // EXT_CSD revision (4.41)
		e.ExtCSD[194] = 2
		e.ExtCSD[196] = 7 // 26/52 MHz
		e.ExtCSD[185] = 1
	}
	binary.LittleEndian.PutUint32(e.ExtCSD[212:], uint32(disk.Size/512))
	return e
}

func (e *EMMC) status() uint32 {
	s := e.state
	if s > 6 {
		s = 4
	}
	return uint32(s)<<9 | 1<<8 // state, READY_FOR_DATA
}

// command runs a command; it returns the response words (nil: no response).
func (e *EMMC) command(idx, arg uint32) []uint32 {
	r1 := func() []uint32 { return []uint32{e.status()} }
	r2 := func(b [16]byte) []uint32 {
		return []uint32{binary.BigEndian.Uint32(b[0:]), binary.BigEndian.Uint32(b[4:]), binary.BigEndian.Uint32(b[8:]), binary.BigEndian.Uint32(b[12:])}
	}
	switch idx {
	case 0:
		*e = EMMC{Disk: e.Disk, ExtCSD: e.ExtCSD, CSD: e.CSD, CID: e.CID}
		return nil
	case 1:
		if e.state == 0 {
			e.state = 1
		}
		return []uint32{0xC0FF8080} // powered up, sector addressing
	case 2:
		if e.state == 1 {
			e.state = 2
			return r2(e.CID)
		}
	case 3:
		if e.state == 2 {
			e.rca = arg >> 16
			e.state = 3
			return []uint32{0x500} // status in ident state, as sent
		}
	case 6: // SWITCH: write an EXT_CSD byte
		if arg>>24&3 == 3 {
			e.ExtCSD[arg>>16&0xff] = byte(arg >> 8)
		}
		return r1()
	case 7:
		if arg>>16 == e.rca && e.state >= 3 {
			e.state = 4
		} else if e.state == 4 {
			e.state = 3
		}
		return r1()
	case 8: // SEND_EXT_CSD
		if e.state == 4 {
			st := r1()
			e.special = append([]byte(nil), e.ExtCSD[:]...)
			e.rd, e.left = true, 1
			return st
		}
	case 9:
		if e.state == 3 && arg>>16 == e.rca {
			return r2(e.CSD)
		}
	case 10:
		if e.state == 3 && arg>>16 == e.rca {
			return r2(e.CID)
		}
	case 12:
		e.rd, e.wr, e.buf, e.special = false, false, nil, nil
		if e.state > 4 {
			e.state = 4
		}
		return r1()
	case 13:
		if arg>>16 == e.rca {
			return r1()
		}
	case 16, 23:
		return r1()
	case 17, 18, 24, 25:
		if e.state != 4 {
			return nil
		}
		st := r1()
		e.addr = int64(arg) * 512
		e.left = -1
		if idx == 17 || idx == 24 {
			e.left = 1
		}
		e.rd, e.wr = idx < 24, idx >= 24
		e.buf = e.buf[:0]
		if e.rd {
			e.state = 5
		} else {
			e.state = 6
		}
		return st
	}
	return nil // no response: the controller times out
}

// read takes the next n bytes of a read transfer (zeros past its end).
func (e *EMMC) read(p []byte) {
	for len(p) > 0 {
		if len(e.buf) == 0 {
			if !e.rd || e.left == 0 {
				clear(p)
				return
			}
			blk := make([]byte, 512)
			if e.special != nil {
				copy(blk, e.special)
				e.special = nil
			} else {
				e.Disk.ReadAt(blk, e.addr)
				e.addr += 512
			}
			if e.left > 0 {
				e.left--
			}
			e.buf = blk
		}
		n := copy(p, e.buf)
		e.buf = e.buf[n:]
		p = p[n:]
	}
}

// write takes bytes of a write transfer, storing each whole block.
func (e *EMMC) write(p []byte) {
	for len(p) > 0 && e.wr && e.left != 0 {
		k := min(len(p), 512-len(e.buf))
		e.buf = append(e.buf, p[:k]...)
		p = p[k:]
		if len(e.buf) == 512 {
			if e.addr+512 <= e.Disk.Size {
				e.Disk.WriteAt(e.buf, e.addr)
			}
			e.addr += 512
			e.buf = e.buf[:0]
			if e.left > 0 {
				e.left--
			}
		}
	}
}

func (e *EMMC) done() bool { return e.left == 0 && len(e.buf) == 0 }

// ---- the controller ----

type sdc struct {
	m      *Machine
	card   *EMMC // nil: slot empty
	ctrl   uint32
	inten  uint32
	arg    uint32
	cmd    uint32
	status uint32
	resp   []uint32
	irq    int
}

func (s *sdc) read(m *Machine, off uint32) uint32 {
	switch off {
	case 0x04: // DatRx
		var w [4]byte
		if s.card != nil {
			s.card.read(w[:])
			s.dataStatus()
		}
		return binary.LittleEndian.Uint32(w[:])
	case 0x08:
		return s.cmd
	case 0x0c:
		return s.arg
	case 0x10:
		if len(s.resp) == 0 {
			return 0
		}
		v := s.resp[0]
		s.resp = s.resp[1:]
		if len(s.resp) == 0 {
			s.status &^= sdStRespFull
		}
		return v
	case 0x14:
		// command flags latch until cleared; the data flags follow the
		// transfer as it goes
		v := s.status &^ (sdStBufFull | sdStBufEmpty | sdStDataDone | sdStRespFull)
		if len(s.resp) != 0 {
			v |= sdStRespFull
		}
		if s.card != nil {
			v |= sdStCardInside | s.dataFlags()
		}
		return v
	case 0x18:
		return s.ctrl
	case 0x1c:
		return s.inten
	}
	return 0
}

// dataFlags are the data flags for the transfer under way.
func (s *sdc) dataFlags() uint32 {
	c := s.card
	switch {
	case c.rd && !c.done():
		return sdStBufFull
	case c.wr && !c.done():
		return sdStBufEmpty
	case c.rd || c.wr:
		return sdStDataDone | sdStBufEmpty
	}
	return 0
}

func (s *sdc) dataStatus() {}

func (s *sdc) write(m *Machine, off, v uint32) {
	switch off {
	case 0x00: // DatTx
		if s.card != nil {
			var w [4]byte
			binary.LittleEndian.PutUint32(w[:], v)
			s.card.write(w[:])
			s.dataStatus()
		}
	case 0x08:
		s.cmd = v
		switch {
		case v&0x40 != 0: // stop: the controller drops the transfer
			s.status = 0
			s.resp = nil
		case v&0x800 != 0: // 74 clocks
			s.status |= sdStCmdDone
		case v&0x80 != 0:
			s.run(v)
		}
	case 0x0c:
		s.arg = v
	case 0x14: // a 1 clears
		s.status &^= v
	case 0x18:
		s.ctrl = v
	case 0x1c:
		s.inten = v
	}
}

func (s *sdc) run(v uint32) {
	s.status &^= sdStCmdDone | sdStRespFull | sdStTimeOut | sdStDataDone | sdStBufFull | sdStBufEmpty
	s.resp = nil
	rtype := v >> 12 & 7
	var r []uint32
	if s.card != nil {
		r = s.card.command(v&0x3f, s.arg)
	}
	if s.m != nil && s.m.Debug != nil && s.card != nil {
		s.m.note("[sd] cmd %d arg %x -> %x\n", v&0x3f, s.arg, r)
	}
	if rtype != 0 {
		if r == nil {
			s.status |= sdStTimeOut | sdStCmdDone
			return
		}
		want := 1
		if rtype == 2 {
			want = 4
		}
		if len(r) > want {
			r = r[:want]
		}
		s.resp = r
		s.status |= sdStRespFull
	}
	s.status |= sdStCmdDone
	if v&0x100 != 0 && s.card != nil {
		s.dataStatus()
	}
}

// ---- APB DMA (0x92B00000): four channels between memory and a peripheral ----

type apbdma struct {
	r    [0x20]uint32 // registers by word
	intf uint32       // finished channels
	busy uint32
}

func (m *Machine) apbRead(off uint32) uint32 {
	a := &m.apb
	switch off {
	case 0x00:
		return a.busy
	case 0x04:
		return a.intf
	case 0x7c:
		return 0
	}
	if off < 0x80 {
		return a.r[off>>2]
	}
	return 0
}

func (m *Machine) apbWrite(off, v uint32) {
	a := &m.apb
	switch {
	case off == 0x04:
		a.intf &^= v
		for ch := 0; ch < 4; ch++ {
			m.SetIRQ(60+ch, a.intf>>ch&1 != 0)
		}
		return
	case off == 0x7c:
		a.busy &^= v
		return
	case off >= 0x6c && off < 0x7c:
		a.r[off>>2] = v
		if v&0x80 != 0 {
			m.apbStart(int(off-0x6c) >> 2)
		}
		return
	}
	if off < 0x80 {
		a.r[off>>2] = v
	}
}

// apbStart runs a channel's transfer at once: buffer A (then B) to or
// from the peripheral named by its address.
func (m *Machine) apbStart(ch int) {
	a := &m.apb
	ctrl := a.r[(0x6c>>2)+ch]
	periph := a.r[(0x28>>2)+ch] & 0xffffff // the low bits of its (virtual) address
	var s *sdc
	switch periph &^ 0xfff {
	case 0xb0b000:
		s = &m.sd[0]
	case 0xb0c000:
		s = &m.sd[1]
	}
	bufs := [][2]uint32{{a.r[(0x08>>2)+ch], a.r[(0x18>>2)+ch]}}
	if ctrl&8 != 0 {
		bufs = append(bufs, [2]uint32{a.r[(0x4c>>2)+ch], a.r[(0x5c>>2)+ch]})
	}
	width := uint32(1) << (ctrl >> 4 & 3)
	if width > 4 {
		width = 4
	}
	for _, b := range bufs {
		start, end := b[0], b[1]+width
		if end <= start || end > RAMSize || s == nil || s.card == nil {
			continue
		}
		mem := m.RAM[start:end]
		m.note("[dma] ch%d %s %x..%x (%d bytes) card addr %x\n", ch, map[bool]string{true: "read", false: "write"}[ctrl&1 != 0], start, end, end-start, s.card.addr)
		if ctrl&1 != 0 { // peripheral to memory
			s.card.read(mem)
		} else {
			s.card.write(mem)
		}
		s.dataStatus()
	}
	a.r[(0x6c>>2)+ch] &^= 0x80
	if ctrl&0x40 != 0 {
		a.intf |= 1 << ch
		m.SetIRQ(60+ch, true)
	}
}
