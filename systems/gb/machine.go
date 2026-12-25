// Package gb is Nintendo's Game Boy Color, which also plays the original
// Game Boy's cartridges: the SM83 processor (cpu.go), the picture
// (ppu.go), the four sound channels (apu.go) and the cartridges' boards
// (cart.go). Written from the public hardware documentation (Pan Docs).
// The console's own start-up program isn't needed: a game begins as that
// leaves things.
package gb

// ClockHz is the console's clock; the picture and the sound go by it at
// either processor speed.
const (
	ClockHz   = 4194304
	AudioRate = 32000

	lineClocks  = 456
	frameLines  = 154
	frameClocks = lineClocks * frameLines

	// A game that has lost its way may switch the screen on and off for ever,
	// and then no picture ever ends. RunFrame returns after this time anyway.
	longestFrame = 4 * frameClocks

	Width, Height = 160, 144
)

// FrameRate is how many pictures the console shows a second.
const FrameRate = float64(ClockHz) / frameClocks

// Buttons.
const (
	BtnRight = 1 << iota
	BtnLeft
	BtnUp
	BtnDown
	BtnA
	BtnB
	BtnSelect
	BtnStart
)

// Interrupts, as in IF and IE.
const (
	irqVBlank = 1 << iota
	irqStat
	irqTimer
	irqSerial
	irqPad
)

const never = ^uint64(0)

// State is everything in the console that changes, but for the
// cartridge's RAM; it holds no pointers, so a copy is a snapshot.
type State struct {
	CPU
	WRAM [0x8000]byte
	VRAM [0x4000]byte
	OAM  [0xA0]byte
	HRAM [0x7F]byte

	Clock uint64 // in 4 MHz clocks, at either speed
	Next  uint64 // when something has to be done
	Color bool   // running as a Game Boy Color
	Fast  bool   // at double speed
	Key1  byte   // bit 0: a change of speed is wanted
	IF    byte
	IE    byte
	Pad   byte // buttons held
	JOYP  byte // which half of them the game looks at
	WBank byte
	VBank byte
	Odd   [4]byte // FF72 to FF75, which do nothing

	// the timer
	DivAt   uint64 // the clock at which DIV was 0
	TAC     byte
	TMA     byte
	TIMA    byte
	TimSeen uint64 // the divider up to which TIMA has been counted
	TimNext uint64

	SB, SC  byte
	SerNext uint64

	DMA          byte
	HSrc, HDst   uint16
	HLeft        byte // blocks still to copy, less one
	HOn          bool
	PPU          PPU
	APU          APU
	Frames       uint64
	VBlanked     bool // a picture has ended
	ROMBank      uint16
	RAMBank      byte
	RAMOn        bool
	BankMode     bool
	Rumbling     bool
	RAMDirty     bool
	RTC, RTCSeen [5]byte
	RTCLatch     byte
	RTCAt        uint64
	Broken       bool // the processor met an instruction that isn't one, and stopped
}

// More is what else changes. It goes after everything else in a save state,
// so that those from before it was there still load.
type More struct {
	Cam    [0x36]byte // the Game Boy Camera's registers
	CamEnd uint64     // when it has taken its picture
	LYSame bool       // whether LY was LYC as the screen went off
}

// Machine is a console with a cartridge in.
type Machine struct {
	State
	More
	Cart *Cart
	RAM  []byte // the cartridge's

	lo, hi int // where the two halves of the ROM area are

	Buttons byte // what the player holds (Btn* bits)

	draw    [Width * Height]uint16 // the picture being drawn
	Picture [Width * Height]uint16 // the last whole one: 5 bits each of red (low), green and blue
	samples []int16
	Green   bool // Screen gives an original Game Boy the green of its own screen
	quiet   bool // no picture or sound is wanted

	// Camera, if set, fills pix (w x h, 0xRRGGBB) with what the Game Boy
	// Camera sees; false if there is nothing.
	Camera func(w, h int, pix []uint32) bool
}

// New makes a console with the cartridge image in.
func New(rom []byte) (*Machine, error) {
	c, err := ParseROM(rom)
	if err != nil {
		return nil, err
	}
	return NewWithCart(c), nil
}

// NewWithCart makes a console with a cartridge.
func NewWithCart(c *Cart) *Machine {
	m := &Machine{Cart: c, RAM: make([]byte, c.RAMSize)}
	for i := range m.RAM {
		m.RAM[i] = 0xFF
	}
	m.Reset()
	return m
}

// Reset turns the console off and on.
func (m *Machine) Reset() {
	m.State = State{Color: m.Cart.Color, ROMBank: 1, WBank: 1, JOYP: 0x30, SerNext: never, TimNext: never}
	m.More = More{}
	c := &m.CPU
	c.PC, c.SP = 0x100, 0xFFFE
	if m.Color {
		c.A, c.D, c.E, c.L = 0x11, 0xFF, 0x56, 0x0D
		c.F = 0x80
	} else {
		c.A, c.F, c.C, c.E, c.H, c.L = 0x01, 0xB0, 0x13, 0xD8, 0x01, 0x4D
	}
	m.IF = 1
	m.Clock = 0xABCC // the start-up program ran for a while
	m.RTCAt = m.Clock
	m.TimSeen = m.sys()
	m.remap()
	m.ppuReset()
	m.apuReset()
	m.plan()
}

// plan works out when something has to be done next.
func (m *Machine) plan() {
	m.Next = min(m.PPU.Next, m.TimNext, m.SerNext)
}

// tick lets one machine cycle pass.
func (m *Machine) tick() {
	if m.Fast {
		m.Clock += 2
	} else {
		m.Clock += 4
	}
	if m.Clock >= m.Next {
		m.events()
	}
}

func (m *Machine) events() {
	for m.Clock >= m.Next {
		if m.Clock >= m.PPU.Next {
			m.ppuEvent()
		}
		if m.Clock >= m.TimNext {
			m.timerSync()
			m.timerPlan()
		}
		if m.Clock >= m.SerNext {
			m.SerNext = never
			m.SB, m.SC = 0xFF, m.SC&0x7F // nobody at the other end
			m.IF |= irqSerial
		}
		m.plan()
	}
}

// RunFrame runs to the end of the next picture, or for as long as one
// takes while the screen is off.
func (m *Machine) RunFrame() {
	m.press()
	m.VBlanked = false
	for end := m.Clock + longestFrame; !m.VBlanked && m.Clock < end; {
		m.step()
	}
	m.apuSync()
	m.Frames++
}

// Think is RunFrame without picture and sound.
func (m *Machine) Think() {
	m.quiet = true
	m.RunFrame()
	m.quiet = false
}

// press takes up what the player holds now.
func (m *Machine) press() {
	b := m.Buttons
	if b&(BtnLeft|BtnRight) == BtnLeft|BtnRight { // the pad can't be pressed both ways
		b &^= BtnLeft | BtnRight
	}
	if b&(BtnUp|BtnDown) == BtnUp|BtnDown {
		b &^= BtnUp | BtnDown
	}
	before := m.joyp()
	m.Pad = b
	if before&^m.joyp()&0xF != 0 {
		m.IF |= irqPad
	}
}

func (m *Machine) joyp() byte {
	v := m.JOYP | 0xCF
	if m.JOYP&0x10 == 0 {
		v &^= m.Pad & 0xF
	}
	if m.JOYP&0x20 == 0 {
		v &^= m.Pad >> 4
	}
	return v
}

// --- the timer ---

// sys is the divider: it counts at the processor's speed, and DIV is its
// upper half.
func (m *Machine) sys() uint64 {
	n := m.Clock - m.DivAt
	if m.Fast {
		n *= 2
	}
	return n
}

func (m *Machine) timShift() uint { return [4]uint{10, 4, 6, 8}[m.TAC&3] }

// timerSync counts TIMA up to now.
func (m *Machine) timerSync() {
	now := m.sys()
	if m.TAC&4 != 0 {
		s := m.timShift()
		m.timerCount(now>>s - m.TimSeen>>s)
	}
	m.TimSeen = now
}

func (m *Machine) timerCount(n uint64) {
	for ; n > 0; n-- {
		if m.TIMA++; m.TIMA == 0 {
			m.TIMA = m.TMA
			m.IF |= irqTimer
		}
	}
}

// timerPlan works out when TIMA runs over.
func (m *Machine) timerPlan() {
	m.TimNext = never
	if m.TAC&4 != 0 {
		s := m.timShift()
		at := (m.TimSeen>>s + 256 - uint64(m.TIMA)) << s
		if m.Fast {
			at = (at + 1) / 2
		}
		m.TimNext = m.DivAt + at
	}
	m.plan()
}

// divReset is any write to DIV; falling back to 0 it may count TIMA once.
func (m *Machine) divReset() {
	m.timerSync()
	if m.TAC&4 != 0 && m.sys()>>(m.timShift()-1)&1 != 0 {
		m.timerCount(1)
	}
	m.DivAt, m.TimSeen = m.Clock, 0
	m.timerPlan()
}

// switchSpeed is STOP after the game asked for the other speed.
func (m *Machine) switchSpeed() {
	m.divReset()
	m.Fast = !m.Fast
	m.Key1 = 0
	m.TimSeen = 0
	m.timerPlan()
	for i := 0; i < 2050; i++ { // it takes a moment
		m.tick()
	}
}

// --- the processor's bus ---

func (m *Machine) read(a uint16) byte {
	m.tick()
	return m.peek(a)
}

func (m *Machine) write(a uint16, v byte) {
	m.tick()
	m.poke(a, v)
}

// Peek reads a byte as the processor would, taking no time.
func (m *Machine) Peek(a uint16) byte { return m.peek(a) }

func (m *Machine) wram(a uint16) int {
	if a&0x1000 == 0 {
		return int(a & 0xFFF)
	}
	b := int(m.WBank & 7)
	if b == 0 || !m.Color {
		b = 1
	}
	return b<<12 | int(a&0xFFF)
}

func (m *Machine) peek(a uint16) byte {
	switch {
	case a < 0x4000:
		return m.Cart.ROM[m.lo|int(a)]
	case a < 0x8000:
		return m.Cart.ROM[m.hi|int(a&0x3FFF)]
	case a < 0xA000:
		return m.VRAM[int(m.VBank)<<13|int(a&0x1FFF)]
	case a < 0xC000:
		return m.cartRead(a)
	case a < 0xFE00:
		return m.WRAM[m.wram(a)]
	case a < 0xFEA0:
		return m.OAM[a-0xFE00]
	case a < 0xFF00:
		return 0
	case a < 0xFF80:
		return m.readIO(a)
	case a < 0xFFFF:
		return m.HRAM[a-0xFF80]
	}
	return m.IE
}

func (m *Machine) poke(a uint16, v byte) {
	switch {
	case a < 0x8000:
		m.mapperWrite(a, v)
	case a < 0xA000:
		m.ppuSync()
		m.VRAM[int(m.VBank)<<13|int(a&0x1FFF)] = v
	case a < 0xC000:
		m.cartWrite(a, v)
	case a < 0xFE00:
		m.WRAM[m.wram(a)] = v
	case a < 0xFEA0:
		m.OAM[a-0xFE00] = v
	case a < 0xFF00:
	case a < 0xFF80:
		m.writeIO(a, v)
	case a < 0xFFFF:
		m.HRAM[a-0xFF80] = v
	default:
		m.IE = v
	}
}

func (m *Machine) readIO(a uint16) byte {
	switch {
	case a >= 0xFF10 && a < 0xFF40:
		return m.apuRead(a)
	case a >= 0xFF40 && a < 0xFF4C && a != 0xFF46:
		return m.ppuRead(a)
	}
	switch a {
	case 0xFF00:
		return m.joyp()
	case 0xFF01:
		return m.SB
	case 0xFF02:
		if m.Color {
			return m.SC | 0x7C
		}
		return m.SC | 0x7E
	case 0xFF04:
		return byte(m.sys() >> 8)
	case 0xFF05:
		m.timerSync()
		m.timerPlan()
		return m.TIMA
	case 0xFF06:
		return m.TMA
	case 0xFF07:
		return m.TAC | 0xF8
	case 0xFF0F:
		return m.IF | 0xE0
	case 0xFF46:
		return m.DMA
	}
	if !m.Color {
		return 0xFF
	}
	switch a {
	case 0xFF4D:
		v := m.Key1 | 0x7E
		if m.Fast {
			v |= 0x80
		}
		return v
	case 0xFF4F:
		return m.VBank | 0xFE
	case 0xFF55:
		if m.HOn {
			return m.HLeft
		}
		return m.HLeft | 0x80
	case 0xFF68, 0xFF69, 0xFF6A, 0xFF6B:
		return m.ppuRead(a)
	case 0xFF70:
		return m.WBank | 0xF8
	case 0xFF72, 0xFF73, 0xFF74:
		return m.Odd[a-0xFF72]
	case 0xFF75:
		return m.Odd[3] | 0x8F
	case 0xFF76, 0xFF77:
		return m.apuRead(a)
	}
	return 0xFF
}

func (m *Machine) writeIO(a uint16, v byte) {
	switch {
	case a >= 0xFF10 && a < 0xFF40:
		m.apuWrite(a, v)
		return
	case a >= 0xFF40 && a < 0xFF4C && a != 0xFF46:
		m.ppuWrite(a, v)
		return
	}
	switch a {
	case 0xFF00:
		m.JOYP = v & 0x30
	case 0xFF01:
		m.SB = v
	case 0xFF02:
		m.SC = v
		m.SerNext = never
		if v&0x81 == 0x81 { // it sends, by its own clock
			n := uint64(8 * 512)
			if m.Color && v&2 != 0 {
				n = 8 * 16
			}
			if m.Fast {
				n /= 2
			}
			m.SerNext = m.Clock + n
		}
		m.plan()
	case 0xFF04:
		m.divReset()
	case 0xFF05:
		m.timerSync()
		m.TIMA = v
		m.timerPlan()
	case 0xFF06:
		m.timerSync()
		m.TMA = v
	case 0xFF07:
		m.timerSync()
		m.TAC = v & 7
		m.timerPlan()
	case 0xFF0F:
		m.IF = v & 0x1F
	case 0xFF46:
		m.DMA = v
		from := uint16(v) << 8
		if from >= 0xFE00 {
			from -= 0x2000
		}
		for i := range m.OAM {
			m.OAM[i] = m.peek(from + uint16(i))
		}
	}
	if !m.Color {
		return
	}
	switch a {
	case 0xFF4D:
		m.Key1 = v & 1
	case 0xFF4F:
		m.VBank = v & 1
	case 0xFF51:
		m.HSrc = m.HSrc&0x00FF | uint16(v)<<8
	case 0xFF52:
		m.HSrc = m.HSrc&0xFF00 | uint16(v&0xF0)
	case 0xFF53:
		m.HDst = m.HDst&0x00FF | uint16(v&0x1F)<<8
	case 0xFF54:
		m.HDst = m.HDst&0xFF00 | uint16(v&0xF0)
	case 0xFF55:
		switch {
		case m.HOn && v&0x80 == 0: // called off
			m.HOn = false
			m.HLeft = v & 0x7F
		case v&0x80 != 0:
			m.HOn, m.HLeft = true, v&0x7F
			if m.PPU.LCDC&0x80 == 0 || m.PPU.Mode == 0 {
				m.copyBlock()
			}
		default:
			for n := int(v) + 1; n > 0; n-- {
				m.HOn, m.HLeft = true, 0
				m.copyBlock()
			}
			m.HOn, m.HLeft = false, 0x7F
		}
	case 0xFF68, 0xFF69, 0xFF6A, 0xFF6B:
		m.ppuWrite(a, v)
	case 0xFF70:
		m.WBank = v & 7
	case 0xFF72, 0xFF73, 0xFF74, 0xFF75:
		m.Odd[a-0xFF72] = v
	}
}

// copyBlock copies 16 bytes into the video memory; the processor waits.
func (m *Machine) copyBlock() {
	if !m.HOn {
		return
	}
	m.ppuSync()
	for i := 0; i < 16; i++ {
		m.VRAM[int(m.VBank)<<13|int(m.HDst&0x1FFF)] = m.peek(m.HSrc)
		m.HSrc++
		m.HDst++
	}
	if m.HLeft == 0 {
		m.HOn, m.HLeft = false, 0x7F
	} else {
		m.HLeft--
	}
	m.Stall += 32
}
