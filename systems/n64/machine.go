package n64

import (
	"encoding/binary"
	"errors"
)

// Clocks (NTSC).
const (
	CPUHz     = 93750000
	VIClockHz = 48681812
	FrameHz   = 60
	// cpi is the processor's average cycles per instruction, as tenths: the
	// VR4300 runs about 1.5 (cache misses and stalls), so a frame is about
	// a million instructions.
	cpi10 = 15
)

// MI interrupt bits.
const (
	miSP = 1 << 0
	miSI = 1 << 1
	miAI = 1 << 2
	miVI = 1 << 3
	miPI = 1 << 4
	miDP = 1 << 5
)

// Machine is a whole Nintendo 64.
type Machine struct {
	CPU   CPU
	RDRAM []byte // 8 MB (the Expansion Pak is in)
	ROM   []byte // the cartridge, big-endian
	DMEM  [0x1000]byte
	IMEM  [0x1000]byte
	PIF   [64]byte // PIF RAM

	miMode, miIntr, miMask uint32

	vi     [14]uint32
	viHalf uint32 // the current half-line

	aiDRAM, aiLen, aiCtrl, aiDac, aiBit uint32
	aiQ                                 [2]struct{ addr, len uint32 }
	aiN                                 int     // buffers queued (the first is playing)
	aiPos                               float64 // source samples played of the current buffer
	aiOut                               []byte  // sound made, at OutRate
	aiFrac                              float64

	piDRAM, piCart, piStatus uint32
	romLatch                 uint32 // the word last written to the ROM's addresses
	romLatched               bool   // and that the next ROM read returns it
	romLatchEnd              uint64 // until this cycle
	piDom                    [8]uint32

	siDRAM, siStatus uint32

	spMem, spDRAM, spStatus, spSema uint32
	spLen                           uint32 // RD_LEN/WR_LEN as read back
	pifAnswered                     bool   // PIF RAM holds a 6105 answer to read back
	boot6105                        bool   // the 6105 boot's RSP program is still to start
	dpStart, dpEnd, dpCur, dpStatus uint32

	ri [8]uint32

	RSP RSP
	RDP RDP

	Save SaveData
	Pads [4]Pad

	// RumblePak puts a Rumble Pak in controller 1 in place of its
	// Controller Pak; Motor is that pak's motor, on or off.
	RumblePak bool
	Motor     bool

	events []event

	lineCycles int // processor instructions a line
}

// Pad is a controller: Buttons as the console reads them (A 0x8000, B
// 0x4000, Z 0x2000, Start 0x1000, D-pad up/down/left/right 0x0800-0x0100,
// L 0x20, R 0x10, C up/down/left/right 0x08-0x01) and the stick (-80..80).
type Pad struct {
	Connected bool
	Buttons   uint16
	X, Y      int8
}

// OutRate is the rate of the sound Machine makes (16-bit stereo).
const OutRate = 32000

type event struct {
	at   uint64
	kind int
}

// event kinds
const (
	evPIDone = iota
	evSIDone
	evSPDone
)

// New makes a Nintendo 64 with the cartridge rom (in any of the three byte
// orders: .z64, .v64 or .n64).
func New(rom []byte) (*Machine, error) {
	r, err := NormalizeROM(rom)
	if err != nil {
		return nil, err
	}
	m := &Machine{RDRAM: make([]byte, 8<<20), ROM: r}
	m.CPU.bus = m
	m.RSP.m = m
	m.RDP.m = m
	m.Pads[0].Connected = true
	m.Save.init(m.Header())
	m.Reset()
	return m, nil
}

// NormalizeROM puts a cartridge image in big-endian (.z64) order.
func NormalizeROM(b []byte) ([]byte, error) {
	if len(b) < 0x1000 {
		return nil, errors.New("too small to be a Nintendo 64 cartridge")
	}
	out := make([]byte, len(b)+(4-len(b)%4)%4)
	copy(out, b)
	switch binary.BigEndian.Uint32(out) {
	case 0x80371240: // z64
	case 0x37804012: // v64: bytes swapped in pairs
		for i := 0; i+1 < len(out); i += 2 {
			out[i], out[i+1] = out[i+1], out[i]
		}
	case 0x40123780: // n64: words little-endian
		for i := 0; i+3 < len(out); i += 4 {
			out[i], out[i+1], out[i+2], out[i+3] = out[i+3], out[i+2], out[i+1], out[i]
		}
	default:
		return nil, errors.New("not a Nintendo 64 cartridge image (no known header)")
	}
	return out, nil
}

// Header is the cartridge's header: its name and game code.
type Header struct {
	Name    string
	Code    string // 4 characters: type, two-letter game, region
	Version byte
	CIC     int
}

// Header reads the cartridge's header.
func (m *Machine) Header() Header {
	name := []byte{}
	for _, b := range m.ROM[0x20:0x34] {
		if b >= 0x20 && b < 0x7F {
			name = append(name, b)
		}
	}
	for len(name) > 0 && name[len(name)-1] == ' ' {
		name = name[:len(name)-1]
	}
	return Header{Name: string(name), Code: string(m.ROM[0x3B:0x3F]), Version: m.ROM[0x3F], CIC: cicOf(m.ROM)}
}

// cicOf names the boot chip a cartridge was made for, from its boot code.
func cicOf(rom []byte) int {
	switch crc32IEEE(rom[0x40:0x1000]) {
	case 0x6170A4A1:
		return 6101
	case 0x90BB6CB5:
		return 6102
	case 0x0B050EE0:
		return 6103
	case 0x98BC2C86:
		return 6105
	case 0xACC8580A:
		return 6106
	case 0x009E9EA3:
		return 7102
	}
	return 6102
}

// Reset starts the console from power-on: the PIF's boot (done here) puts
// the cartridge's boot code in the RSP's data memory and runs it.
func (m *Machine) Reset() {
	m.CPU.reset()
	for i := range m.RDRAM {
		m.RDRAM[i] = 0
	}
	m.DMEM, m.IMEM, m.PIF = [0x1000]byte{}, [0x1000]byte{}, [64]byte{}
	m.miMode, m.miIntr, m.miMask = 0, 0, 0
	m.vi = [14]uint32{}
	m.viHalf = 0
	m.aiN, m.aiPos, m.aiCtrl, m.aiDac = 0, 0, 0, 0
	m.piStatus, m.siStatus = 0, 0
	m.romLatch, m.romLatched = 0, false
	m.spStatus, m.spSema = 1, 0 // halted
	m.dpStatus = 0x80           // ready
	m.RSP.reset()
	m.RDP.reset()
	m.events = nil
	// mode, config, current load, select: a non-zero select tells IPL3 the
	// RDRAM is already set up, so it keeps the memory size recorded below
	// rather than probing the RDRAM chips (which are not modelled).
	m.ri = [8]uint32{0x0E, 0x40, 0, 0x14, 0, 0, 0, 0}
	m.lineCycles = CPUHz * 10 / cpi10 / FrameHz / 263

	copy(m.DMEM[:], m.ROM[:0x1000])
	m.boot6105 = m.Header().CIC == 6105
	c := &m.CPU
	seed := map[int]uint64{6101: 0x3F, 6102: 0x3F, 6103: 0x78, 6105: 0x91, 6106: 0x85, 7102: 0x3F}[m.Header().CIC]
	c.R[19] = 0                  // s3: the cartridge boots from the cartridge
	c.R[20] = 1                  // s4: NTSC
	c.R[21] = 0                  // s5: a cold reset
	c.R[22] = seed               // s6: the boot chip's seed
	c.R[23] = 0                  // s7: console version
	c.R[11] = sext32(0xA4000040) // t3: where IPL3 starts (the 6105's code reads from it)
	c.R[29] = sext32(0xA4001FF0)
	c.R[31] = sext32(0xA4001550)
	c.PC = sext32(0xA4000040)
	c.NPC = c.PC + 4
	binary.BigEndian.PutUint32(m.RDRAM[0x318:], 8<<20) // memory size, as IPL3 records it
	binary.BigEndian.PutUint32(m.RDRAM[0x3F0:], 8<<20)
	m.vi[viVSync] = 0x20D // until the game sets it
	m.vi[viVIntr] = 0x3FF
}

func (m *Machine) schedule(after int, kind int) {
	m.events = append(m.events, event{m.CPU.Cycles + uint64(after), kind})
}

func (m *Machine) runEvents() {
	for i := 0; i < len(m.events); {
		if m.CPU.Cycles >= m.events[i].at {
			k := m.events[i].kind
			m.events = append(m.events[:i], m.events[i+1:]...)
			switch k {
			case evPIDone:
				m.piStatus &^= 3
				m.piStatus |= 8 // interrupt
				m.raise(miPI)
			case evSIDone:
				m.siStatus &^= 3
				m.siStatus |= 1 << 12
				m.raise(miSI)
			case evSPDone:
				m.raise(miSP)
			}
			continue
		}
		i++
	}
}

func (m *Machine) raise(bit uint32) {
	if raiseHook != nil {
		raiseHook(bit)
	}
	m.miIntr |= bit
	m.CPU.setIP(2, m.miIntr&m.miMask != 0)
}

func (m *Machine) lower(bit uint32) {
	m.miIntr &^= bit
	m.CPU.setIP(2, m.miIntr&m.miMask != 0)
}

// piHook, when set, sees every cartridge-to-RDRAM DMA (debugging).
var piHook func(dram, cart, n uint32)

// dmaHook, when set, sees every RSP DMA (debugging).
var dmaHook func(m *Machine, v uint32, toRDRAM bool)

// raiseHook, when set, sees every RCP interrupt raised (debugging).
var raiseHook func(bit uint32)

// stepHook, when set, is called before every processor step (debugging).
var stepHook func(m *Machine)

// rspSpeed scales the RSP's steps a line (a testing knob).
var rspSpeed = 1

// RunFrame runs one video frame (a field of V_SYNC half-lines).
func (m *Machine) RunFrame() {
	lines := int(m.vi[viVSync]&0x3FF)/2 + 1
	if lines < 200 || lines > 400 {
		lines = 263
	}
	per := CPUHz * 10 / cpi10 / FrameHz / lines
	rspDue := 0
	for l := 0; l < lines; l++ {
		end := m.CPU.Cycles + uint64(per)
		for m.CPU.Cycles < end {
			chunk := end - m.CPU.Cycles
			if chunk > 64 {
				chunk = 64
			}
			if stepHook != nil {
				for i := uint64(0); i < chunk; i++ {
					stepHook(m)
					m.CPU.Step()
				}
			} else {
				for i := uint64(0); i < chunk; i++ {
					m.CPU.Step()
				}
			}
			rspDue += int(chunk) * rspSpeed
			if rspDue >= rspSlice || m.CPU.Cycles >= end {
				if m.spStatus&1 == 0 { // the RSP runs alongside, a slice at a time
					m.RSP.Run(rspDue)
				}
				rspDue = 0
			}
			if len(m.events) > 0 {
				m.runEvents()
			}
		}
		m.audioLine(lines)
		m.viHalf = uint32(l * 2)
		if m.viHalf == m.vi[viVIntr]&0x3FE {
			m.raise(miVI)
		}
	}
}

// rspSlice is how many steps the RSP runs at a time, between the CPU's
// (a line is about 3960, and the RSP always catches up at a line's end).
// Slices of 3000 steps or fewer stripe Donkey Kong 64's title picture
// (its TV frame copies a picture the RSP has not finished); 4000, in
// effect once a line, suits it, NBA Showtime and Ogre Battle 64.
var rspSlice = 4000

// --- the bus ---

func (m *Machine) fetch(p uint32) uint32 { return m.read32(p) }

func (m *Machine) read8(p uint32) uint8 {
	if p < uint32(len(m.RDRAM)) {
		return m.RDRAM[p]
	}
	return uint8(m.read32(p&^3) >> (24 - (p&3)*8))
}

func (m *Machine) read16(p uint32) uint16 {
	if p < uint32(len(m.RDRAM)) {
		return binary.BigEndian.Uint16(m.RDRAM[p:])
	}
	return uint16(m.read32(p&^3) >> (16 - (p&2)*8))
}

func (m *Machine) write8(p uint32, v uint8) {
	if p < uint32(len(m.RDRAM)) {
		m.RDRAM[p] = v
		return
	}
	sh := 24 - (p&3)*8
	m.write32(p&^3, uint32(v)<<sh, 0xFF<<sh)
}

func (m *Machine) write16(p uint32, v uint16) {
	if p < uint32(len(m.RDRAM)) {
		binary.BigEndian.PutUint16(m.RDRAM[p:], v)
		return
	}
	sh := 16 - (p&2)*8
	m.write32(p&^3, uint32(v)<<sh, 0xFFFF<<sh)
}

func (m *Machine) read32(p uint32) uint32 {
	switch {
	case p < uint32(len(m.RDRAM)):
		return binary.BigEndian.Uint32(m.RDRAM[p:])
	case p < 0x04000000:
		return 0
	case p < 0x04040000:
		if p&0x1000 == 0 {
			return binary.BigEndian.Uint32(m.DMEM[p&0xFFC:])
		}
		return binary.BigEndian.Uint32(m.IMEM[p&0xFFC:])
	case p < 0x04080000:
		return m.spRead(p >> 2 & 7)
	case p < 0x04100000:
		return m.RSP.PC & 0xFFC
	case p < 0x04200000:
		return m.dpRead(p >> 2 & 7)
	case p < 0x04300000:
		return 0
	case p < 0x04400000:
		switch p & 0xF {
		case 0:
			return m.miMode
		case 4:
			return 0x02020102
		case 8:
			return m.miIntr
		}
		return m.miMask
	case p < 0x04500000:
		n := p >> 2 & 15
		if n == 4 {
			return m.viHalf
		}
		if n < 14 {
			return m.vi[n]
		}
		return 0
	case p < 0x04600000:
		return m.aiRead(p >> 2 & 7)
	case p < 0x04700000:
		return m.piRead(p >> 2 & 15)
	case p < 0x04800000:
		return m.ri[p>>2&7]
	case p < 0x04900000:
		if p&0x1F == 0x18 {
			return m.siStatus
		}
		return 0
	case p >= 0x05000000 && p < 0x08000000:
		// nothing on the cartridge bus here (the 64DD's registers, when
		// there is none): the bus reads back the address's low half, so
		// games such as F-Zero X see that no disk drive is there
		return p&0xFFFF | p<<16
	case p >= 0x08000000 && p < 0x10000000:
		return m.Save.read32(p)
	case p >= 0x10000000 && p < 0x1FC00000:
		if m.romLatched && m.CPU.Cycles < m.romLatchEnd { // a write still going out
			m.romLatched = false
			return m.romLatch
		}
		o := p - 0x10000000
		if int(o)+4 <= len(m.ROM) {
			return binary.BigEndian.Uint32(m.ROM[o:])
		}
		return p&0xFFFF | p<<16
	case p >= 0x1FC007C0 && p < 0x1FC00800:
		return binary.BigEndian.Uint32(m.PIF[p&0x3C:])
	}
	return 0
}

// write32 writes the bits of v in mask (a register takes the whole word).
func (m *Machine) write32(p uint32, v, mask uint32) {
	switch {
	case p < uint32(len(m.RDRAM)):
		o := binary.BigEndian.Uint32(m.RDRAM[p:])
		binary.BigEndian.PutUint32(m.RDRAM[p:], o&^mask|v&mask)
	case p < 0x04000000:
	case p < 0x04040000:
		mem := m.DMEM[:]
		if p&0x1000 != 0 {
			mem = m.IMEM[:]
		}
		o := binary.BigEndian.Uint32(mem[p&0xFFC:])
		binary.BigEndian.PutUint32(mem[p&0xFFC:], o&^mask|v&mask)
	case p < 0x04080000:
		m.spWrite(p>>2&7, v)
	case p < 0x04100000:
		m.RSP.SetPC(v)
	case p < 0x04200000:
		m.dpWrite(p>>2&7, v)
	case p < 0x04300000:
	case p < 0x04400000:
		m.miWrite(p&0xF, v)
	case p < 0x04500000:
		m.viWrite(p>>2&15, v)
	case p < 0x04600000:
		m.aiWrite(p>>2&7, v)
	case p < 0x04700000:
		m.piWrite(p>>2&15, v)
	case p < 0x04800000:
		m.ri[p>>2&7] = v
	case p < 0x04900000:
		m.siWrite(p&0x1F, v)
	case p >= 0x08000000 && p < 0x10000000:
		m.Save.write32(p, v)
	case p >= 0x10000000 && p < 0x1FC00000:
		// The ROM ignores the write, but while the PI is busy sending it
		// (some 150 processor cycles) a read there returns the word
		// written rather than the ROM's data. A Bug's Life counts on this
		// when it sets up its sound.
		m.romLatch, m.romLatched = v, true
		m.romLatchEnd = m.CPU.Cycles + romWriteCycles
	case p >= 0x1FC007C0 && p < 0x1FC00800:
		o := binary.BigEndian.Uint32(m.PIF[p&0x3C:])
		binary.BigEndian.PutUint32(m.PIF[p&0x3C:], o&^mask|v&mask)
		if p&0x3C == 0x3C {
			m.pifControl()
		}
	}
}

// romWriteCycles is about how long the PI is busy with a word written to
// the cartridge's ROM addresses.
const romWriteCycles = 150

// --- MI ---

func (m *Machine) miWrite(reg, v uint32) {
	switch reg {
	case 0:
		m.miMode = m.miMode&^0x7F | v&0x7F
		if v&(1<<7) != 0 {
			m.miMode &^= 1 << 7
		}
		if v&(1<<8) != 0 {
			m.miMode |= 1 << 7
		}
		if v&(1<<11) != 0 {
			m.lower(miDP)
		}
		if v&(1<<12) != 0 {
			m.miMode &^= 1 << 9
		}
		if v&(1<<13) != 0 {
			m.miMode |= 1 << 9
		}
	case 0xC:
		for i := uint32(0); i < 6; i++ {
			if v&(1<<(2*i)) != 0 {
				m.miMask &^= 1 << i
			}
			if v&(2<<(2*i)) != 0 {
				m.miMask |= 1 << i
			}
		}
		m.CPU.setIP(2, m.miIntr&m.miMask != 0)
	}
}

// --- VI ---

// VI register numbers.
const (
	viCtrl   = 0
	viOrigin = 1
	viWidth  = 2
	viVIntr  = 3
	viVCur   = 4
	viVSync  = 6
	viHVideo = 9
	viVVideo = 10
	viXScale = 12
	viYScale = 13
)

func (m *Machine) viWrite(n, v uint32) {
	switch n {
	case 4: // V_CURRENT: a write clears the interrupt
		m.lower(miVI)
	default:
		if n < 14 {
			m.vi[n] = v
		}
	}
}

// --- PI ---

func (m *Machine) piRead(n uint32) uint32 {
	switch n {
	case 0:
		return m.piDRAM
	case 1:
		return m.piCart
	case 4:
		return m.piStatus
	}
	if n >= 5 && n < 13 {
		return m.piDom[n-5]
	}
	return 0
}

func (m *Machine) piWrite(n, v uint32) {
	switch n {
	case 0:
		m.piDRAM = v & 0xFFFFFE
	case 1:
		m.piCart = v &^ 1
	case 2: // RD_LEN: RDRAM to the cartridge (saves)
		ln := v&0xFFFFFF + 1
		for i := uint32(0); i < ln; i++ {
			if a := m.piDRAM + i; a < uint32(len(m.RDRAM)) {
				m.Save.writeByte(m.piCart+i, m.RDRAM[a])
			}
		}
		m.piDone(ln)
	case 3: // WR_LEN: the cartridge to RDRAM
		ln := v&0xFFFFFF + 1
		if piHook != nil {
			piHook(m.piDRAM, m.piCart, ln)
		}
		for i := uint32(0); i < ln; i++ {
			a := m.piDRAM + i
			if a >= uint32(len(m.RDRAM)) {
				break
			}
			src := m.piCart + i
			switch {
			case src >= 0x10000000 && src < 0x1FC00000:
				if o := src - 0x10000000; int(o) < len(m.ROM) {
					m.RDRAM[a] = m.ROM[o]
				} else {
					m.RDRAM[a] = 0
				}
			case src >= 0x08000000 && src < 0x10000000:
				m.RDRAM[a] = m.Save.dmaByte(m.piCart, i)
			}
		}
		m.piDone(ln)
	case 4:
		if v&2 != 0 { // clear the interrupt, and its bit here too
			m.lower(miPI)
			m.piStatus &^= 8
		}
		if v&1 != 0 {
			m.piStatus = 0
		}
	default:
		if n >= 5 && n < 13 {
			m.piDom[n-5] = v & 0xFF
		}
	}
}

func (m *Machine) piDone(ln uint32) {
	m.piStatus |= 1 // busy
	// about 5.4 MB/s with the usual cartridge timings: some 11.6 bus
	// clocks a byte, 12 instructions' worth
	m.schedule(int(ln)*12+100, evPIDone)
}

// --- SI and the PIF ---

func (m *Machine) siWrite(reg, v uint32) {
	switch reg {
	case 0x00:
		m.siDRAM = v & 0xFFFFF8
	case 0x04: // PIF_ADDR_RD64B: PIF RAM to RDRAM
		if !m.pifAnswered {
			m.joybus()
		}
		for i := 0; i < 64; i++ {
			if a := int(m.siDRAM) + i; a < len(m.RDRAM) {
				m.RDRAM[a] = m.PIF[i]
			}
		}
		m.siDone()
	case 0x10: // PIF_ADDR_WR64B: RDRAM to PIF RAM
		m.pifAnswered = false
		for i := 0; i < 64; i++ {
			if a := int(m.siDRAM) + i; a < len(m.RDRAM) {
				m.PIF[i] = m.RDRAM[a]
			}
		}
		m.pifControl()
		m.siDone()
	case 0x18:
		m.lower(miSI)
		m.siStatus &^= 1 << 12
	}
}

func (m *Machine) siDone() {
	m.siStatus |= 1 // busy
	m.schedule(6000, evSIDone)
}

// pifControl acts on the PIF RAM's last byte.
func (m *Machine) pifControl() {
	c := m.PIF[63]
	if c&0x20 != 0 { // the boot code's checksum check: answer it done
		m.PIF[63] |= 0x80
	}
	if c&0x02 != 0 { // a CIC-NUS-6105 challenge in bytes 48-62
		var chl, rsp [30]byte
		for i := 0; i < 15; i++ {
			chl[i*2], chl[i*2+1] = m.PIF[48+i]>>4, m.PIF[48+i]&15
		}
		cic6105(chl[:], rsp[:])
		m.PIF[46], m.PIF[47] = 0, 0
		for i := 0; i < 15; i++ {
			m.PIF[48+i] = rsp[i*2]<<4 | rsp[i*2+1]
		}
		m.PIF[63] &^= 0x02
		// The answer is read back as it is: PIF RAM holds no joybus
		// commands now, and walking it as if it did marks "no device"
		// bits in the answer (Banjo-Tooie then decrypts its files with a
		// wrong key and hangs on a black screen).
		m.pifAnswered = true
	}
	if c&0x08 != 0 { // end of boot
		m.PIF[63] &^= 0x08
	}
	if c&0x30 == 0x30 {
		m.PIF[63] = 0x80
	}
}

// cic6105 answers the challenge games with the CIC-NUS-6105 boot chip
// send through the PIF, a nibble at a time: each answer nibble mixes the
// challenge nibble with a key that one of two tables gives from the
// previous answer. This is X-Scale's algorithm (BSD-2-Clause; see the
// README's credits).
func cic6105(chl, rsp []byte) {
	lut0 := [16]byte{0x4, 0x7, 0xA, 0x7, 0xE, 0x5, 0xE, 0x1, 0xC, 0xF, 0x8, 0xF, 0x6, 0x3, 0x6, 0x9}
	lut1 := [16]byte{0x4, 0x1, 0xA, 0x7, 0xE, 0x5, 0xE, 0x1, 0xC, 0x9, 0x8, 0x5, 0x6, 0x3, 0xC, 0x9}
	key := byte(0xB)
	second := false
	for i := range chl {
		r := (key + 5*chl[i]) & 15
		rsp[i] = r
		if second {
			key = lut1[r]
		} else {
			key = lut0[r]
		}
		sgn := r >> 3 & 1
		mag := r
		if sgn == 1 {
			mag = ^r
		}
		mag &= 7
		mod := 1 - sgn
		if mag%3 == 1 {
			mod = sgn
		}
		if second && (r == 1 || r == 9) {
			mod = 1
		}
		if second && (r == 0xB || r == 0xE) {
			mod = 0
		}
		second = mod == 1
	}
}

// joybus runs the controller and EEPROM commands in PIF RAM.
func (m *Machine) joybus() {
	if m.PIF[63]&1 == 0 && m.PIF[63] != 0 {
		return
	}
	ch := 0
	for i := 0; i < 63; {
		t := m.PIF[i]
		if t == 0xFE {
			break
		}
		if t == 0xFF || t == 0xFD {
			i++
			continue
		}
		if t == 0 {
			ch++
			i++
			continue
		}
		if i+1 >= 63 {
			break
		}
		tx, rx := int(t&0x3F), int(m.PIF[i+1]&0x3F)
		cmd := m.PIF[i+2 : min(i+2+tx, 63)]
		resp := m.PIF[min(i+2+tx, 63):min(i+2+tx+rx, 63)]
		if !m.device(ch, cmd, resp) {
			m.PIF[i+1] |= 0x80 // no device
		}
		i += 2 + tx + rx
		ch++
	}
	m.PIF[63] &^= 1
}

// device answers one joybus command; false if nothing is on channel ch.
func (m *Machine) device(ch int, cmd, resp []byte) bool {
	if len(cmd) == 0 {
		return true
	}
	if ch < 4 {
		p := &m.Pads[ch]
		if !p.Connected {
			return false
		}
		rumble := ch == 0 && m.RumblePak
		pak := ch == 0 && m.Save.pak != nil && !rumble
		switch cmd[0] {
		case 0x00, 0xFF:
			if pak || rumble {
				copy(resp, []byte{0x05, 0x00, 0x01}) // a controller with a pak
			} else {
				copy(resp, []byte{0x05, 0x00, 0x02}) // a controller, no pak
			}
		case 0x01:
			copy(resp, []byte{byte(p.Buttons >> 8), byte(p.Buttons), byte(p.X), byte(p.Y)})
		case 0x02: // read 32 bytes of the pak
			if rumble && len(cmd) >= 3 && len(resp) >= 33 {
				// the Rumble Pak answers 0x80 in its ID area (0x8000-0x8FFF)
				a := int(cmd[1])<<8 | int(cmd[2])&^31
				var d [32]byte
				if a >= 0x8000 && a < 0x9000 {
					for i := range d {
						d[i] = 0x80
					}
				}
				copy(resp, d[:])
				resp[32] = pakCRC(d[:])
				return true
			}
			if !pak || len(cmd) < 3 || len(resp) < 33 {
				return false
			}
			a := (int(cmd[1])<<8 | int(cmd[2])) &^ 31
			var d [32]byte
			if a < len(m.Save.pak) {
				copy(d[:], m.Save.pak[a:a+32])
			}
			copy(resp, d[:])
			resp[32] = pakCRC(d[:])
		case 0x03: // write 32 bytes
			if rumble && len(cmd) >= 35 && len(resp) >= 1 {
				// writes at 0xC000 and up drive the motor
				if a := int(cmd[1])<<8 | int(cmd[2])&^31; a >= 0xC000 {
					m.Motor = cmd[34]&1 != 0
				}
				resp[0] = pakCRC(cmd[3:35])
				return true
			}
			if !pak || len(cmd) < 35 || len(resp) < 1 {
				return false
			}
			a := (int(cmd[1])<<8 | int(cmd[2])) &^ 31
			if a < len(m.Save.pak) {
				copy(m.Save.pak[a:a+32], cmd[3:35])
				m.Save.Dirty = true
			}
			resp[0] = pakCRC(cmd[3:35])
		}
		return true
	}
	if ch == 4 && m.Save.eeprom != nil {
		switch cmd[0] {
		case 0x00, 0xFF:
			if len(m.Save.eeprom) > 512 {
				copy(resp, []byte{0x00, 0xC0, 0x00})
			} else {
				copy(resp, []byte{0x00, 0x80, 0x00})
			}
		case 0x04:
			if len(cmd) >= 2 {
				o := int(cmd[1]) * 8
				if o+8 <= len(m.Save.eeprom) {
					copy(resp, m.Save.eeprom[o:o+8])
				}
			}
		case 0x05:
			if len(cmd) >= 10 {
				o := int(cmd[1]) * 8
				if o+8 <= len(m.Save.eeprom) {
					copy(m.Save.eeprom[o:o+8], cmd[2:10])
					m.Save.Dirty = true
				}
			}
			if len(resp) > 0 {
				resp[0] = 0
			}
		}
		return true
	}
	return false
}

// --- SP and DP registers ---

func (m *Machine) spRead(n uint32) uint32 {
	switch n {
	case 0:
		return m.spMem
	case 1:
		return m.spDRAM
	case 4:
		return m.spStatus
	case 2, 3:
		return m.spLen
	case 5, 6:
		return 0 // DMA full, busy
	case 7:
		s := m.spSema
		m.spSema = 1
		return s
	}
	return 0
}

func (m *Machine) spWrite(n, v uint32) {
	switch n {
	case 0:
		m.spMem = v & 0x1FF8
	case 1:
		m.spDRAM = v & 0xFFFFF8
	case 2: // RD_LEN: RDRAM to DMEM/IMEM
		m.spDMA(v, false)
	case 3: // WR_LEN: DMEM/IMEM to RDRAM
		m.spDMA(v, true)
	case 4:
		m.spStatusWrite(v)
	case 7:
		m.spSema = 0
	}
}

// spDMA copies between the RSP's memories and RDRAM: length, count and
// skip in v (rows of length+1 bytes, count+1 rows, skip bytes between them
// in RDRAM).
func (m *Machine) spDMA(v uint32, toRDRAM bool) {
	if dmaHook != nil {
		dmaHook(m, v, toRDRAM)
	}
	ln := (v&0xFFF | 7) + 1
	count := v>>12&0xFF + 1
	skip := v >> 20 & 0xFF8
	mem := m.DMEM[:]
	if m.spMem&0x1000 != 0 {
		mem = m.IMEM[:]
	}
	off := m.spMem & 0xFF8
	dram := m.spDRAM
	for r := uint32(0); r < count; r++ {
		// a row, in pieces that wrap neither the RSP memory nor RDRAM
		for i := uint32(0); i < ln; {
			a := (dram + i) & 0xFFFFFF
			o := (off + i) & 0xFFF
			n := min(ln-i, 0x1000-o)
			if a >= uint32(len(m.RDRAM)) {
				i += n
				continue
			}
			n = min(n, uint32(len(m.RDRAM))-a)
			if toRDRAM {
				copy(m.RDRAM[a:a+n], mem[o:o+n])
			} else {
				copy(mem[o:o+n], m.RDRAM[a:a+n])
			}
			i += n
		}
		off = (off + ln) & 0xFFF
		dram += ln
		if r+1 < count {
			dram += skip // the address read back is the one after the last written
		}
	}
	m.spMem = m.spMem&0x1000 | off
	m.spDRAM = dram
	// The length counts down by 8 a word and ends at -8 (0xFF8); the count
	// ends at 0 and the skip is kept. Both registers read the same.
	m.spLen = v&0xFF800000 | 0xFF8
}

func (m *Machine) spStatusWrite(v uint32) {
	s := m.spStatus
	if v&1 != 0 {
		s &^= 1
	}
	if v&2 != 0 {
		s |= 1
	}
	if v&4 != 0 {
		s &^= 2 // broke
	}
	if v&8 != 0 {
		m.lower(miSP)
	}
	if v&16 != 0 {
		m.raise(miSP)
	}
	if v&32 != 0 {
		s &^= 1 << 5
	}
	if v&64 != 0 {
		s |= 1 << 5
	}
	if v&128 != 0 {
		s &^= 1 << 6
	}
	if v&256 != 0 {
		s |= 1 << 6
	}
	for i := uint32(0); i < 8; i++ { // signals 0-7: bits 7-14
		if v&(1<<(9+2*i)) != 0 {
			s &^= 1 << (7 + i)
		}
		if v&(1<<(10+2*i)) != 0 {
			s |= 1 << (7 + i)
		}
	}
	if m.boot6105 && s&1 == 0 && m.spStatus&1 != 0 {
		m.boot6105 = false
		m.start6105RSP()
	}
	m.spStatus = s
}

// start6105RSP does the work of the short RSP program that a CIC-NUS-6105
// cartridge's boot code starts. That program is kept scrambled in the boot
// code and is unscrambled with the console's own boot ROM, which Hopper
// does not have, so its effect is done here: it copies 0x1F0 bytes from
// RDRAM 0x1E8 (part of the boot code, which IPL3 has just put in RDRAM)
// into IMEM at 0x120 and carries on there at 0x1B8. That code leaves
// values in RDRAM that some games (Donkey Kong 64) check before they start.
func (m *Machine) start6105RSP() {
	m.spMem, m.spDRAM = 0x1120, 0x1E8
	m.spDMA(0x1E8, false)
	m.RSP.SetPC(0x1B8)
}

func (m *Machine) dpRead(n uint32) uint32 {
	switch n {
	case 0:
		return m.dpStart
	case 1:
		return m.dpEnd
	case 2:
		return m.dpCur
	case 3:
		return m.dpStatus
	}
	return 0
}

func (m *Machine) dpWrite(n, v uint32) {
	switch n {
	case 0:
		// The start waits (START_VALID) until the next write to the end:
		// only then does the RDP take it as its current address. A game
		// that freezes the RDP, sets a new start and unfreezes it before
		// writing the end (Donkey Kong 64) must not have the old end run
		// from the new start.
		if m.dpStatus&0x400 == 0 { // start not already pending
			m.dpStart = v & 0xFFFFF8
			m.dpStatus |= 0x400
		}
	case 1:
		m.dpEnd = v & 0xFFFFF8
		if m.dpStatus&0x400 != 0 {
			m.dpCur = m.dpStart
			m.dpStatus &^= 0x400
		}
		m.RDP.Run()
	case 3:
		s := m.dpStatus
		if v&1 != 0 {
			s &^= 1 // XBUS (DMEM) source off
		}
		if v&2 != 0 {
			s |= 1
		}
		if v&4 != 0 && s&2 != 0 {
			s &^= 2 // freeze off: the RDP takes up what was waiting
			defer m.RDP.Run()
		}
		if v&8 != 0 {
			s |= 2
		}
		if v&16 != 0 {
			s &^= 4 // flush
		}
		if v&32 != 0 {
			s |= 4
		}
		m.dpStatus = s
	}
}

// spDoneDelay is how long (in processor cycles) the RSP's interrupt comes
// after its BREAK. Raised at once, from inside the RSP's run, it reaches
// some schedulers before they have taken in the task's start (Hydro
// Thunder then asks a finished task to yield and waits forever, and
// Banjo-Kazooie stalls after its first frames).
const spDoneDelay = 100
