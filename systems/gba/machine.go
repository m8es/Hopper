// Package gba is Nintendo's Game Boy Advance: the ARM7TDMI processor
// (cpu.go, thumb.go), its memory and how long that takes (bus.go), the
// picture (ppu.go), the sound (apu.go), timers, DMA and the registers
// (io.go), and the cartridges with their saves and extras (cart.go,
// gpio.go). Written from the public hardware documentation (GBATEK). The
// console's own program (BIOS) isn't needed: Hopper has a stand-in of its
// own (standin.asm).
package gba

const (
	ClockHz   = 1 << 24
	AudioRate = 32000

	lineClocks  = 1232
	hblankAt    = 1006
	frameLines  = 228
	frameClocks = lineClocks * frameLines

	Width, Height = 240, 160
)

// FrameRate is how many pictures the console shows a second.
const FrameRate = float64(ClockHz) / frameClocks

// Buttons, as in KEYINPUT.
const (
	BtnA = 1 << iota
	BtnB
	BtnSelect
	BtnStart
	BtnRight
	BtnLeft
	BtnUp
	BtnDown
	BtnR
	BtnL
)

// Interrupts, as in IF and IE.
const (
	irqVBlank  = 1 << 0
	irqHBlank  = 1 << 1
	irqVCount  = 1 << 2
	irqTimer0  = 1 << 3
	irqSerial  = 1 << 7
	irqDMA0    = 1 << 8
	irqKeypad  = 1 << 12
	irqGamePak = 1 << 13
)

const never = ^uint64(0)

// State is everything in the console that changes, but for what the
// cartridge keeps; it holds no pointers, so a copy is a snapshot.
type State struct {
	CPU
	EWRAM [0x40000]byte
	IWRAM [0x8000]byte
	PAL   [0x400]byte
	VRAM  [0x18000]byte
	OAM   [0x400]byte

	Clock uint64
	Next  uint64 // when something has to be done

	IO      [0x110]uint16 // the registers as written, by halfword
	IE, IF  uint16
	IME     bool
	IRQLine bool   // the processor sees an interrupt
	IRQAt   uint64 // when it will
	Halted  bool
	Stopped bool
	PostFlg byte
	WaitCnt uint16
	Latch   uint32 // the last instruction read from the BIOS

	Seq      bool // the next instruction follows on in the cartridge
	PfOn     bool // the cartridge is being read ahead
	PfAddr   uint32
	PfReady  uint64 // when the halfword at PfAddr is there
	BusValue uint32 // what DMA last had on the bus

	Keys   uint16 // held, active high
	KeyCnt uint16

	Timer  [4]Timer
	DMA    [4]DMAChannel
	DMARun byte // channels at work
	DMAAt  uint64
	InDMA  bool

	SIO    SIO
	PPU    PPU
	APU    APU
	Pak    Pak
	Frames uint64

	VBlanked bool
}

// Machine is a console with a cartridge in.
type Machine struct {
	State
	Cart *Cart
	Save []byte // what the cartridge keeps
	bios []byte

	Buttons  uint16  // what the player holds (Btn* bits)
	TiltX    float64 // how the console is held, -1 to 1: right,
	TiltY    float64 // and toward the player,
	Light    float64 // the light on it, 0 to 1,
	Now      func() [7]byte
	SaveUsed bool // the cartridge's memory was written since this was cleared

	cost16, cost32   [16]uint64 // of a first access, by region
	cost16s, cost32s [16]uint64 // of one that follows on

	draw    [Width * Height]uint16
	Picture [Width * Height]uint16 // the last whole one: 5 bits each of red (low), green and blue
	line    lineWork
	samples []int16
	quiet   bool
	stirs   uint32 // counts what makes a round of a program differ from the last: writes, and reads of what changes by itself
	round   round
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
	m := &Machine{Cart: c, bios: standIn, Light: 0.5, Now: clockNow}
	m.Save = make([]byte, saveSizes[c.Kind])
	for i := range m.Save {
		m.Save[i] = 0xFF
	}
	m.Reset()
	return m
}

// UseBIOS has the console run its own program rather than the stand-in, for
// comparing the two. Call Reset after it.
func (m *Machine) UseBIOS(b []byte) { m.bios = b }

// Reset turns the console off and on; the start-up picture is left out.
func (m *Machine) Reset() {
	m.State = State{IRQAt: never, DMAAt: never, PostFlg: 1, Latch: 0xE129F000}
	m.Mode = modeSYS
	m.R[13] = 0x03007F00
	m.BankSP[bankOf(modeIRQ)] = 0x03007FA0
	m.BankSP[bankOf(modeSVC)] = 0x03007FE0
	for i := range m.Timer {
		m.Timer[i].Next = never
	}
	m.SIO.Next = never
	m.setWaits()
	m.ppuReset()
	m.apuReset()
	m.Pak.reset(m.Cart.Kind)
	m.jump(0x08000000)
	m.plan()
}

// plan works out when something has to be done next.
func (m *Machine) plan() {
	n := min(m.PPU.Next, m.IRQAt, m.DMAAt, m.SIO.Next)
	m.Next = min(n, m.Timer[0].Next, m.Timer[1].Next, m.Timer[2].Next, m.Timer[3].Next)
}

func (m *Machine) events() {
	for m.Clock >= m.Next {
		now := m.Next
		for i := range m.Timer {
			if m.Timer[i].Next <= now {
				m.timerEnd(i, m.Timer[i].Next)
			}
		}
		if m.PPU.Next <= now {
			m.ppuEvent()
		}
		if m.SIO.Next <= now {
			m.sioDone()
		}
		if m.DMAAt <= now {
			m.dmaStart()
		}
		if m.IRQAt <= now {
			m.IRQAt = never
			m.IRQLine = m.IME && m.IE&m.IF != 0
		}
		m.plan()
	}
}

const irqDelay = 3

// raise is a device's interrupt, at a given clock.
func (m *Machine) raise(bit uint16, at uint64) {
	m.IF |= bit
	if m.IE&bit != 0 && m.IRQAt == never && !m.IRQLine {
		m.IRQAt = at + irqDelay
		m.Next = min(m.Next, m.IRQAt)
	}
}

// irqCheck looks at the interrupts again after a register changed.
func (m *Machine) irqCheck() {
	want := m.IME && m.IE&m.IF != 0
	if !want {
		m.IRQLine = false
		m.IRQAt = never
		m.plan()
	} else if !m.IRQLine && m.IRQAt == never {
		m.IRQAt = m.Clock + irqDelay
		m.Next = min(m.Next, m.IRQAt)
	}
}

// RunFrame runs to the start of the next vertical blank.
func (m *Machine) RunFrame() {
	m.press()
	m.VBlanked = false
	for !m.VBlanked {
		if m.Clock >= m.Next {
			m.events()
		}
		switch {
		case m.DMARun != 0:
			m.runDMA()
		case m.Halted:
			wake := m.IE & m.IF
			if m.Stopped {
				wake &= irqKeypad | irqGamePak | irqSerial
			}
			if wake != 0 && m.IRQAt == never {
				m.Halted, m.Stopped = false, false
			} else {
				m.Clock = max(m.Clock, m.Next)
			}
		case m.IRQLine && !m.I:
			m.interrupt()
		default:
			m.step()
		}
	}
	m.apuSync(m.Clock)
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
	b := m.Buttons & 0x3FF
	if b&(BtnLeft|BtnRight) == BtnLeft|BtnRight { // the pad can't be pressed both ways
		b &^= BtnLeft | BtnRight
	}
	if b&(BtnUp|BtnDown) == BtnUp|BtnDown {
		b &^= BtnUp | BtnDown
	}
	if b != m.Keys {
		m.Keys = b
		m.keyCheck()
	}
}

// keyCheck raises the keypad's interrupt if its condition holds.
func (m *Machine) keyCheck() {
	if m.KeyCnt&0x4000 == 0 && !m.Stopped {
		return
	}
	want := m.KeyCnt & 0x3FF
	hit := m.Keys&want != 0
	if m.KeyCnt&0x8000 != 0 {
		hit = m.Keys&want == want
	}
	if !hit {
		return
	}
	// out of the deepest sleep they bring it even without the interrupt:
	// the Cabbage Patch Kids forget to ask for that
	if m.Stopped && m.IE&irqKeypad != 0 {
		m.Halted, m.Stopped = false, false
	}
	if m.KeyCnt&0x4000 != 0 {
		m.raise(irqKeypad, m.Clock)
	}
}
