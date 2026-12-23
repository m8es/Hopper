package arcade

import "math/bits"

// The Step 1.x Model 3 boards have an NCR 53C810 SCSI controller on the
// PCI bus with nothing on its SCSI side: the games use its SCRIPTS
// processor as a DMA engine, running memory-move scripts that copy display
// lists and data to the Real3D. Written from the 53C810's published
// programming description: its register file and the SCRIPTS instruction
// formats. Only what a script without a SCSI bus can do is here: memory
// moves, jumps, calls, returns, interrupts and register loads and stores.

// 53C810 registers (byte offsets).
const (
	scsiDSTAT  = 0x0C
	scsiISTAT  = 0x14
	scsiDSA    = 0x10
	scsiTEMP   = 0x1C
	scsiDBC    = 0x24 // three bytes, DCMD the fourth
	scsiDNAD   = 0x28
	scsiDSP    = 0x2C
	scsiDSPS   = 0x30
	scsiSCRA   = 0x34
	scsiDMODE  = 0x38
	scsiDIEN   = 0x39
	scsiDCNTL  = 0x3B
	scsiSCRB   = 0x5C
	scsiDSTATs = 0x04 // SIR: a SCRIPTS interrupt instruction ran
)

type ncr810 struct {
	g    *model3
	regs [0x80]byte

	cmd          uint32 // PCI command register
	ioBAR        uint32
	memBAR       uint32
	irq          bool
	Instructions int // debugging: instructions run
}

func (s *ncr810) word(r int) uint32 {
	return uint32(s.regs[r]) | uint32(s.regs[r+1])<<8 | uint32(s.regs[r+2])<<16 | uint32(s.regs[r+3])<<24
}

func (s *ncr810) setWord(r int, v uint32) {
	s.regs[r], s.regs[r+1], s.regs[r+2], s.regs[r+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
}

// window is the register offset of bus address a, or -1.
func (s *ncr810) window(a uint32) int {
	if s.cmd&2 != 0 && s.memBAR != 0 && a&^0xFF == s.memBAR {
		return int(a & 0x7F)
	}
	if s.cmd&1 != 0 && s.ioBAR != 0 && a >= 0xFE000000 && a < 0xFE010000 && (a-0xFE000000)&^0xFF == s.ioBAR&^0xFF {
		return int(a & 0x7F)
	}
	return -1
}

func (s *ncr810) read(r int) byte {
	v := s.regs[r]
	switch r {
	case scsiDSTAT:
		s.regs[scsiDSTAT] = 0x80 // DFE: the DMA FIFO is empty
		s.regs[scsiISTAT] &^= 1
		s.update()
		return v | 0x80
	case scsiISTAT:
		return v
	}
	return v
}

func (s *ncr810) write(r int, v byte) {
	s.regs[r] = v
	switch r {
	case scsiISTAT:
		if v&0x40 != 0 { // software reset
			s.regs = [0x80]byte{}
			s.update()
		}
	case scsiDSP + 3:
		if s.regs[scsiDMODE]&1 == 0 {
			s.run()
		}
	case scsiDCNTL:
		if v&4 != 0 { // start DMA (single step or manual start)
			s.run()
		}
	}
}

// update sets the interrupt line: a DMA interrupt pending whose cause
// DIEN enables (the others are only seen in ISTAT and DSTAT).
func (s *ncr810) update() {
	s.irq = s.regs[scsiISTAT]&1 != 0 && s.regs[scsiDSTAT]&s.regs[scsiDIEN]&0x7F != 0
	s.g.updateIRQ()
}

// mem reads a script word from memory: the controller sees memory as
// little-endian.
func (s *ncr810) mem(a uint32) uint32 { return bits.ReverseBytes32(s.g.Read32(a)) }

func (s *ncr810) interrupt(cause byte) {
	s.regs[scsiDSTAT] |= cause
	s.regs[scsiISTAT] |= 1 // DIP
	s.update()
}

// run runs the script at DSP until it interrupts or stops; in
// single-step mode (DCNTL bit 4) it runs one instruction and interrupts.
func (s *ncr810) run() {
	for n := 0; n < 100000; n++ {
		if n > 0 && s.regs[scsiDCNTL]&0x10 != 0 {
			s.interrupt(0x08) // SSI
			return
		}
		s.Instructions++
		pc := s.word(scsiDSP)
		w0 := s.mem(pc)
		w1 := s.mem(pc + 4)
		s.setWord(scsiDBC, w0)
		s.setWord(scsiDSPS, w1)
		s.setWord(scsiDSP, pc+8)
		dcmd := w0 >> 24
		switch {
		case dcmd&0xE0 == 0xC0: // memory move: w1 the source, the third word the destination
			dst := s.mem(pc + 8)
			s.setWord(scsiDSP, pc+12)
			s.move(w1, dst, w0&0xFFFFFF)
			s.setWord(scsiDNAD, dst)
		case dcmd&0xC0 == 0x80: // transfer control
			typ := dcmd >> 3 & 7
			cond := w0>>19&1 != 0 // jump if true
			if w0&0x00060000 != 0 {
				cond = !cond // no SCSI phase or data to compare: the compare fails
			}
			target := w1
			if w0>>23&1 != 0 { // relative
				target = pc + 8 + uint32(int32(w1<<8)>>8)
			}
			switch typ {
			case 0: // jump
				if cond {
					s.setWord(scsiDSP, target)
				}
			case 1: // call
				if cond {
					s.setWord(scsiTEMP, s.word(scsiDSP))
					s.setWord(scsiDSP, target)
				}
			case 2: // return
				if cond {
					s.setWord(scsiDSP, s.word(scsiTEMP))
				}
			case 3: // interrupt
				if cond {
					s.interrupt(scsiDSTATs)
					return
				}
			default:
				s.interrupt(0x01) // illegal instruction
				return
			}
		case dcmd&0xE0 == 0xE0: // load and store
			n := int(w0 & 7)
			r := int(w0>>16) & 0x7F
			a := w1
			if dcmd&0x10 != 0 { // DSA-relative: a signed 24-bit offset
				a = s.word(scsiDSA) + uint32(int32(w1<<8)>>8)
			}
			s.setWord(scsiDSP, pc+8)
			for i := 0; i < n && r+i < len(s.regs); i++ {
				if dcmd&1 != 0 { // load
					s.regs[r+i] = s.g.Read8(a + uint32(i))
				} else {
					s.g.Write8(a+uint32(i), s.regs[r+i])
				}
			}
		case dcmd&0xC0 == 0x40: // read, write or read-modify-write a register
			r := int(w0>>16) & 0x7F
			data := byte(w0 >> 8)
			op := w0 >> 24 & 7
			v := s.regs[r]
			switch op {
			case 0:
				v = data
			case 2:
				v |= data
			case 4:
				v &= data
			case 6:
				v += data
			}
			s.regs[r] = v
		default: // block moves and I/O: there is no SCSI bus
			s.interrupt(0x01)
			return
		}
	}
}

// move copies n bytes from src to dst over the bus: a word at a time
// when both are aligned, as the controller bursts.
func (s *ncr810) move(src, dst, n uint32) {
	g := s.g
	if m3SCSILog != nil {
		m3SCSILog(src, dst, n)
	}
	if src&3 == 0 && dst&3 == 0 && n&3 == 0 {
		for ; n != 0; n -= 4 {
			g.Write32(dst, g.Read32(src))
			src += 4
			dst += 4
		}
		return
	}
	for ; n != 0; n-- {
		g.Write8(dst, g.Read8(src))
		src++
		dst++
	}
}

var m3SCSILog func(src, dst, n uint32) // debugging
