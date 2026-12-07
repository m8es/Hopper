// Package beena emulates Sega Toys' Advanced Pico BEENA (2005): a big-endian
// ARM7TDMI in the Sega Toys 9H0-0008 chip (Applause Technologies' AP2010,
// codename "edinburgh"), a TV picture of tile layers, sprites and a direct
// bitmap, a PCM speech channel and a MIDI music block, a pen and the six
// page sensors of the Storyware book.
//
// The hardware facts (memory map, register meanings) were learnt from
// MAME's sega_beena driver (BSD-3-Clause, R. Belmont and QUFB); the code
// here is Hopper's own.
package beena

import (
	"encoding/binary"
	"time"

	"leapemu/core/arm"
)

const (
	ScreenW = 704
	ScreenH = 480

	cpuHz     = 81_000_000
	lines     = 480
	insnsLine = cpuHz / 60 / lines * 2 / 3 // about 1.5 cycles an instruction

	romMask  = 0x80000000
	romFlash = 0xa0000000
)

// Machine is one Beena.
type Machine struct {
	CPU *arm.CPU

	// ram holds, word-invariant (each aligned word a little-endian number,
	// as the processor's big-endian mode reads it), the internal RAM, the
	// BIOS, the cartridge and main memory, so the processor reaches them
	// directly.
	ram     []byte
	vregs   [0x40]uint32
	vram    [0x30000]byte // 0x40010000-0x4003ffff: sprites, palette, y scroll
	io0     [0x10]byte    // 0x5000xxxx, unknown
	sens    [0x20]uint32  // 0x5002xxxx sensors
	aux     [0x40]uint32  // 0x5003xxxx
	rtc     [0x80]uint16  // 0x6000xxxx
	ram6    [0x30000]byte // 0x60010000-0x6003ffff
	midi    [8]uint32     // 0x7000xxxx
	ram7    [0x30000]byte // 0x70010000-0x7003ffff
	cartLen uint32
	cartAt  uint32
	voices  []Voice

	// VoiceNow is the speech stream the game last read from (-1 none), at
	// frame VoiceFrame.
	VoiceNow   int
	VoiceFrame uint64
	// SpeechMute silences the speech channel (the game's line is being
	// spoken in English instead); Dub is that English, at OutRate, mixed
	// in from its start by PlayDub.
	SpeechMute bool
	Dub        []int16
	dubPos     int
	// OnVoice, if set, is called as spoken line i starts.
	OnVoice func(i int)

	PCM   PCM
	Music Midi
	SD    *SDCard // the SD card reader's card (nil: none)
	mc    memcache

	fiqWanted bool
	scale     int
	line      int
	palLine   [lines][256]uint32 // palette written during each line (0 = not)
	palCur    [256]uint32
	palDirty  [lines]bool         // palLine[l] has entries (not kept in states)
	linePal   [lines][256]uint32  // palCur with palLine[l] over it, for drawing
	palFor    [lines]*[256]uint32 // each line's palette while drawing

	// Inputs, set by the host.
	PenX, PenY float64 // 0..1 over the target
	PenDown    bool
	PenOnBook  bool   // the pen points at the book, not the screen
	Page       int    // 0 closed, 1-6 open at that page
	PadLeft    uint32 // bits: 0 up, 1 down, 2 left, 3 right, 4 red
	PadRight   uint32
	effPage    int

	Frames uint64
	Insns  uint64
	Now    func() time.Time

	idleAt  uint32 // address of the games' wait-for-interrupt loop, 0 unknown
	Frame   []uint32
	lineBuf []byte // layerLines' work picture
}

// New builds a Beena with the BIOS (9h0-0008.bios.ic1) and a cartridge
// dump as distributed (16-bit words byte-swapped); cart may be nil.
func New(bios, cart []byte) *Machine {
	m := &Machine{Now: time.Now, VoiceNow: -1}
	cl := len(cart) &^ 3
	if cl > cartMax {
		cl = cartMax
	}
	m.cartLen = uint32(cl)
	m.ram = make([]byte, offMain+mainLen)
	putBE(m.ram[offBIOS:offBIOS+biosLen], bios)
	if cart != nil {
		// dumps keep each 16-bit word byte-swapped
		be := make([]byte, cl)
		for i := 0; i+1 < cl; i += 2 {
			be[i], be[i+1] = cart[i+1], cart[i]
		}
		putBE(m.ram[offCart:offCart+cartMax], be)
		m.voices = findVoices(be)
		m.cartAt = romMask
		if cl >= 0xe0 && binary.BigEndian.Uint32(be[0xdc:]) == romFlash {
			m.cartAt = romFlash
		}
	}
	m.CPU = arm.New(m.ram, 0xc0000000-offMain, m)
	m.CPU.V5 = true // misaligned word loads rotate, as on the ARM7
	m.CPU.BE = true
	m.CPU.SetPageMap(m.pageMap)
	m.Frame = make([]uint32, ScreenW*ScreenH)
	m.Reset()
	return m
}

// Reset is the console's power-on.
func (m *Machine) Reset() {
	m.CPU.Reset()
	m.vregs = [0x40]uint32{}
	m.vregs[0x10/4] = 0x200
	m.scale = 1
	m.sens = [0x20]uint32{}
	m.sens[0] = 7
	m.sens[0x2c/4] = 0xffffffff
	m.sens[0x30/4] = 0x00ffffff
	m.effPage = 0
	m.midi = [8]uint32{}
	m.mc = memcache{}
	m.PCM.reset()
	m.Music.reset()
	m.updateRTC()
}

// Where each memory sits in ram.
const (
	offIRAM = 0
	iramLen = 0x4000
	offBIOS = offIRAM + iramLen
	biosLen = 0x20000
	offCart = offBIOS + biosLen
	cartMax = 0x800000
	offMain = offCart + cartMax
	mainLen = 0x200000
)

// putBE stores big-endian bytes word-invariant.
func putBE(dst, src []byte) {
	for i := 0; i+3 < len(src) && i+3 < len(dst); i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+3], src[i+2], src[i+1], src[i]
	}
}

// pageMap tells the processor where the BIOS, internal RAM and cartridge
// pages are in ram (main memory it finds itself).
func (m *Machine) pageMap(pp uint32, write bool) (uint32, bool) {
	switch pp >> 28 {
	case 0x0:
		if pp < biosLen && !write {
			return offBIOS + pp, true
		}
	case 0x2:
		return offIRAM + pp&(iramLen-1), true
	case 0x8, 0x9, 0xa, 0xb:
		if !write && pp&0xe0000000 == m.cartAt&0xe0000000 && pp&0x1f000000 == 0 {
			if o := pp & (cartMax - 1); o < m.cartLen && !m.voicePage(o) {
				return offCart + o, true
			}
		}
	}
	return 0, false
}

// mem reads size bytes at offset o of ram (big-endian order).
func (m *Machine) mem(o uint32, size int) uint32 {
	switch size {
	case 1:
		return uint32(m.ram[o^3])
	case 2:
		o &^= 1
		return uint32(binary.LittleEndian.Uint16(m.ram[o^2:]))
	}
	return binary.LittleEndian.Uint32(m.ram[o&^3:])
}

func (m *Machine) setMem(o uint32, size int, v uint32) {
	switch size {
	case 1:
		m.ram[o^3] = byte(v)
	case 2:
		o &^= 1
		binary.LittleEndian.PutUint16(m.ram[o^2:], uint16(v))
	default:
		binary.LittleEndian.PutUint32(m.ram[o&^3:], v)
	}
}

// B is the byte at main memory offset o; H the big-endian halfword.
func (m *Machine) B(o uint32) byte { return m.ram[(offMain+o)^3] }
func (m *Machine) H(o uint32) uint32 {
	return uint32(binary.LittleEndian.Uint16(m.ram[(offMain+o&^1)^2:]))
}

// CartTitle is the cartridge's product code from its header, or "".
func (m *Machine) CartTitle() string {
	if m.cartLen < 0x60 {
		return ""
	}
	b := make([]byte, 0x20)
	for i := range b {
		b[i] = byte(m.mem(offCart+0x40+uint32(i), 1))
	}
	return cstr(b)
}

func cstr(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

func rd(b []byte, o uint32, size int) uint32 {
	switch size {
	case 1:
		return uint32(b[o])
	case 2:
		o &^= 1
		return uint32(b[o])<<8 | uint32(b[o+1])
	}
	o &^= 3
	return binary.BigEndian.Uint32(b[o:])
}

func wr(b []byte, o uint32, size int, v uint32) {
	switch size {
	case 1:
		b[o] = byte(v)
	case 2:
		o &^= 1
		b[o], b[o+1] = byte(v>>8), byte(v)
	default:
		binary.BigEndian.PutUint32(b[o&^3:], v)
	}
}

// word registers reached with byte or halfword accesses: the part asked for.
func part(w uint32, a uint32, size int) uint32 {
	switch size {
	case 1:
		return w >> (24 - 8*(a&3)) & 0xff
	case 2:
		return w >> (16 - 8*(a&2)) & 0xffff
	}
	return w
}

func merge(w uint32, a uint32, size int, v uint32) uint32 {
	switch size {
	case 1:
		s := 24 - 8*(a&3)
		return w&^(0xff<<s) | (v&0xff)<<s
	case 2:
		s := 16 - 8*(a&2)
		return w&^(0xffff<<s) | (v&0xffff)<<s
	}
	return v
}

func (m *Machine) Read(a uint32, size int) uint32 {
	switch a >> 28 {
	case 0x0:
		if a < biosLen {
			return m.mem(offBIOS+a, size)
		}
	case 0x2:
		return m.mem(offIRAM+a&(iramLen-1), size)
	case 0x4:
		if a&0xffff < 0x100 && a < 0x40010000 {
			return part(m.vregs[a&0xff>>2], a, size)
		}
		if o := a - 0x40010000; o < uint32(len(m.vram)) {
			return rd(m.vram[:], o, size)
		}
	case 0x5:
		switch a >> 16 & 0xfff {
		case 0x000:
			return rd(m.io0[:], a&0xf, size)
		case 0x001:
			return part(m.PCM.read(a&0x3f>>2), a, size)
		case 0x002:
			r := a & 0x7f >> 2
			m.updateSensor(r)
			return part(m.sens[r], a, size)
		case 0x003:
			r := a & 0xff >> 2
			var v uint32
			switch r {
			case 0x0c / 4:
				v = m.SD.status()
			case 0xbc / 4:
				v = m.mc.status()
			default:
				v = m.aux[r]
			}
			return part(v, a, size)
		}
	case 0x6:
		if a < 0x60010000 {
			return part(uint32(m.rtc[a&0xff>>2]), a, size)
		}
		if o := a - 0x60010000; o < uint32(len(m.ram6)) {
			return rd(m.ram6[:], o, size)
		}
	case 0x7:
		if a < 0x70010000 {
			r := a & 0x1f >> 2
			if r == 0 {
				v := m.midi[0] &^ 2
				if m.Music.busy() {
					v |= 2
				}
				return part(v, a, size)
			}
			return part(m.midi[r], a, size)
		}
		if o := a - 0x70010000; o < uint32(len(m.ram7)) {
			return rd(m.ram7[:], o, size)
		}
	case 0x8, 0x9, 0xa, 0xb:
		if a&0xe0000000 == m.cartAt&0xe0000000 && a&0x1f000000 == 0 {
			if o := a & (cartMax - 1); o < m.cartLen {
				m.noteVoice(o)
				return m.mem(offCart+o, size)
			}
		}
		return ones(size)
	case 0xc:
		if o := a - 0xc0000000; o < mainLen {
			return m.mem(offMain+o, size)
		}
	}
	return 0
}

func ones(size int) uint32 {
	switch size {
	case 1:
		return 0xff
	case 2:
		return 0xffff
	}
	return 0xffffffff
}

func (m *Machine) Write(a uint32, size int, v uint32) {
	switch a >> 28 {
	case 0x2:
		m.setMem(offIRAM+a&(iramLen-1), size, v)
	case 0x4:
		if a&0xffff < 0x100 && a < 0x40010000 {
			r := a & 0xff >> 2
			m.vregs[r] = merge(m.vregs[r], a, size, v)
			if r == 0x10/4 {
				m.scale = 1
				if m.vregs[r]&0x200 == 0 {
					m.scale = 2
				}
			}
			return
		}
		if o := a - 0x40010000; o < uint32(len(m.vram)) {
			wr(m.vram[:], o, size, v)
			if o >= 0x10000 && o < 0x10200 { // palette
				switch size {
				case 4:
					m.palWrite(o&^3 - 0x10000)
					m.palWrite(o&^3 - 0x10000 + 2)
				default:
					m.palWrite(o - 0x10000)
				}
			}
		}
	case 0x5:
		switch a >> 16 & 0xfff {
		case 0x000:
			wr(m.io0[:], a&0xf, size, v)
		case 0x001:
			r := a & 0x3f >> 2
			if r == 0x10/4 && v != 0 {
				m.fiqWanted = true
			}
			m.PCM.write(r, merge(m.PCM.regs[r], a, size, v), a, size)
		case 0x003:
			r := a & 0xff >> 2
			m.aux[r] = merge(m.aux[r], a, size, v)
			if r == 0xc0/4 {
				m.mc.push(byte(v))
			}
			if r == 0x08/4 {
				m.SD.control(m.aux[r])
			}
		}
	case 0x6:
		if a < 0x60010000 {
			r := a & 0xff >> 2
			m.rtc[r] = uint16(merge(uint32(m.rtc[r]), a, size, v))
			return
		}
		if o := a - 0x60010000; o < uint32(len(m.ram6)) {
			wr(m.ram6[:], o, size, v)
		}
	case 0x7:
		if a < 0x70010000 {
			r := a & 0x1f >> 2
			if MidiLog != nil {
				MidiLog(r, v, size)
			}
			m.midi[r] = merge(m.midi[r], a, size, v)
			m.Music.write(r, m.midi[r])
			return
		}
		if o := a - 0x70010000; o < uint32(len(m.ram7)) {
			wr(m.ram7[:], o, size, v)
		}
	case 0xc:
		if o := a - 0xc0000000; o < mainLen {
			m.setMem(offMain+o, size, v)
		}
	}
}

func (m *Machine) palWrite(o uint32) {
	i := o >> 1 & 0xff
	e := uint32(m.vram[0x10000+i*2])<<8 | uint32(m.vram[0x10000+i*2+1])
	c := rgb555(e)
	m.palCur[i] = c
	m.palLine[m.line][i] = c | 0xff000000
	m.palDirty[m.line] = true
	m.fiqWanted = true
}

// rgb555 turns a colour (red in the low bits) into 0xRRGGBB.
func rgb555(e uint32) uint32 {
	p := func(v uint32) uint32 { return v<<3 | v>>2 }
	return p(e&0x1f)<<16 | p(e>>5&0x1f)<<8 | p(e>>10&0x1f)
}

func (m *Machine) updateRTC() {
	t := m.Now()
	m.rtc[0] = uint16(t.Second())
	m.rtc[1] = uint16(t.Minute())
	m.rtc[2] = uint16(t.Hour())
	m.rtc[3] = uint16(t.Day() - 1) // counted from 0, as the month is (the games add 1)
	m.rtc[4] = uint16(t.Weekday())
	m.rtc[5] = uint16(t.Month() - 1)
	m.rtc[6] = uint16(t.Year() - 2000)
}

func rescale(x, minX, maxX, a, b int) int {
	return a + (x-minX)*(b-a)/(maxX-minX)
}

func (m *Machine) updateSensor(r uint32) {
	switch r {
	case 0x38 / 4: // power: bit 1 battery good, bit 2 power button
		m.sens[r] = 3
	case 0x8 / 4, 0xc / 4, 0x10 / 4:
		px := clamp(int(m.PenX*255+0.5), 0, 255)
		py := clamp(int(m.PenY*255+0.5), 0, 255)
		var x, y int
		if !m.PenOnBook {
			x = rescale(px, 0, 255, 0x1b8, 0x58)
			y = rescale(py, 0, 255, 0x338, 0x248)
		} else {
			x = rescale(clamp(px, 8, 247), 8, 247, 0x1b6, 0x109)
			y = rescale(clamp(py, 8, 255), 8, 255, 0x3b8, 0x342)
		}
		v := uint32(y)<<9 | uint32(x)
		if m.PenDown {
			v |= 0x80000
		}
		m.sens[r] = v
	case 0x2c / 4:
		if m.effPage != m.Page {
			m.effPage = m.Page
		}
		if m.effPage >= 4 {
			m.sens[r] = 0
		} else {
			m.sens[r] = 0xffffffff >> (8 * uint(m.effPage))
		}
	case 0x30 / 4:
		switch m.effPage {
		case 5:
			m.sens[r] = 0x0000ff00
		case 6:
			m.sens[r] = 0
		default:
			m.sens[r] = 0x00ffff00
		}
	case 0x34 / 4: // pads, active low
		m.sens[r] = (^(m.PadLeft<<5 | m.PadRight)) & 0x3ff
	}
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

var idleSig = [5]uint32{0xe3a03001, 0xe5c03000, 0xe5d03000, 0xe3530000, 0x1afffffc}

// findIdle notices the games' wait for the next interrupt (a loop copied
// into work RAM) so the time spent spinning in it can be skipped.
func (m *Machine) findIdle(pc uint32) {
	if m.idleAt != 0 || pc <= 0xc00cc000 || pc >= 0xc00fff80 {
		return
	}
	for s := pc - 16; s <= pc; s += 4 {
		ok := true
		for i, w := range idleSig {
			if m.Read(s+uint32(i)*4, 4) != w {
				ok = false
				break
			}
		}
		if ok {
			m.idleAt = s
			return
		}
	}
}

func (m *Machine) idle() bool {
	pc := m.CPU.R[15]
	return m.idleAt != 0 && pc >= m.idleAt+8 && pc <= m.idleAt+16 && !m.CPU.T
}

// pulse raises an interrupt line for a moment: taken now if the processor
// lets it in, otherwise lost (as the hardware's interrupt callbacks expect).
func (m *Machine) pulse(fiq bool) {
	c := m.CPU
	if fiq {
		if c.F {
			return
		}
		c.FIQLine = true
	} else {
		if c.I {
			return
		}
		c.IRQLine = true
	}
	c.Run(1)
	c.FIQLine, c.IRQLine = false, false
}

// RunFrame runs one sixtieth of a second and draws the picture.
func (m *Machine) RunFrame() {
	for i := range m.palLine {
		if m.palDirty[i] {
			m.palLine[i] = [256]uint32{}
			m.palDirty[i] = false
		}
	}
	for l := 0; l < lines; l++ {
		m.line = l / m.scale
		m.vregs[1] = 0x10000 * uint32(20+m.line)
		if l == 0 {
			m.vregs[0] ^= 0x10
			m.updateRTC()
			m.pulse(false)
			m.fiqWanted = true
		}
		if m.fiqWanted {
			m.fiqWanted = false
			m.pulse(true)
		}
		// a line the game spends waiting is skipped, but its sound plays
		for n := insnsLine; n > 0 && !m.idle(); {
			k := 256
			if k > n {
				k = n
			}
			m.Insns += uint64(m.CPU.Run(k))
			n -= k
			m.findIdle(m.CPU.R[15])
		}
		m.audioTick(1.0 / 60 / lines)
	}
	m.Frames++
	m.render()
}

// VReg reads a video register, for tests.
func (m *Machine) VReg(off uint32) uint32 { return m.vregs[off/4] }

// MidiLog, when set, sees every write to the MIDI block (for tests).
var MidiLog func(r, v uint32, size int)

// PlayDub starts playing samples (at OutRate) over the machine's sound.
func (m *Machine) PlayDub(samples []int16) { m.Dub, m.dubPos = samples, 0 }

// DubPlaying reports whether PlayDub's samples are still playing.
func (m *Machine) DubPlaying() bool { return m.dubPos < len(m.Dub) }
