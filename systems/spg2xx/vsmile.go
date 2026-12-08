package spg2xx

// VTech's V.Smile (and V.Smile Motion): an SPG2xx with a system ROM and a
// cartridge behind the chip's select lines, and joysticks that talk over
// the UART. Facts from MAME's vsmile driver (vtech/vsmile.cpp, bus/vsmile:
// BSD-3-Clause, Ryan Holtz and contributors):
//
//   - Memory: register 0x3d23 bits 6-7 select the decode. Without a
//     cartridge the system ROM fills the whole space. With one, select 0 and
//     1 show the cartridge (4M words); select 2 and 3 show its first 3M words
//     with the system ROM in the last quarter (0x300000-0x3fffff). Port B
//     bit 1 driven low picks a 16 MB cartridge's second half.
//   - Port B reads the system switches: bit 6 ON and bit 7 OFF (low when
//     pressed), bit 3 restart (low when on). Port C reads the language
//     switches (bits 0-3, 0x0f US English), bit 4 the VTech intro, bit 5 a
//     test point (high), bit 10 controller 1's RTS (low when it wants to
//     send), bit 12 controller 2's, bit 13 low only when both do. Port C bits
//     8 and 9 written are the controllers' select lines.
//   - Each controller's RTS is also an external interrupt (status bits 0x0200
//     and 0x1000, as levels). Bytes the console sends go to both controllers;
//     a controller sends only while selected, one byte a millisecond (9600
//     baud).
//   - The joystick: after a 0x7x/0xBx probe pair it answers 0xB0 | ((p0 + p1
//     + 0x0f) & 0x0f) ^ 5; with nothing to say it sends 0x55 every second.
//     Up 0x87, down 0x8f, centre 0x80; left 0xcf, right 0xc7, centre 0xc0;
//     colour buttons 0x90 | bits (green 1, blue 2, yellow 4, red 8); OK 0xa1,
//     Quit 0xa2, Help 0xa3, ABC 0xa4, all released 0xa0. If it is not selected
//     within 500 ms of raising RTS, it gives up and says 0x55.
//   - The V.Smile Motion reads 0xc000 on port A.

const (
	BoardVSmile = iota + 2
	BoardVSmileMotion
	BoardVSmileBaby
)

const (
	vsLinesPerByte = 16   // about a millisecond
	vsRTSTimeout   = 7860 // half a second
	vsIdle         = 15720
)

// VJoy is a V.Smile joystick: what is held now, and its link state.
type VJoy struct {
	Joy     byte // bit 0 up, 1 down, 2 left, 3 right
	Colors  byte // bit 0 green, 1 blue, 2 yellow, 3 red
	Buttons byte // bit 0 OK, 1 Quit, 2 Help, 3 ABC

	// the chip's UART as the V.Smile uses it: status bits (1 receive
	// ready, 2 transmit ready, 0x40 sending, 0x80 buffer full), the
	// interrupt causes, and the byte being sent with the lines left
	uStat          uint16
	uRxIRQ, uTxIRQ bool
	uTx            byte
	uTxWait        int
	babyMode       uint16 // the V.Smile Baby's switch
	teleTick       uint32 // unused (kept so save states keep their layout)
	trim           uint16 // the speech chip's last clock trim (0x78nn)
	teleNoise      bool   // unused (kept so save states keep their layout)
	voiceLast      int32  // the speech chip's last output sample
	voiceTail      int32  // a step in its output (a sound cut or started) still fading out

	fifo                          []byte
	sel, rts, txActive, active    bool
	txWait, rtsWait, idleWait     int
	probe                         [2]byte
	stale                         byte
	sentJoy, sentCol, sentButtons byte
}

const (
	staleUD = 1 << iota
	staleLR
	staleCol
	staleBut
	staleAll = staleUD | staleLR | staleCol | staleBut
)

// IsVSmile reports whether this is a V.Smile.
func (m *Machine) IsVSmile() bool { return m.Board >= BoardVSmile && m.Board <= BoardVSmileBaby }

// NewVSmileBaby makes a V.Smile Baby: the V.Smile's chip selects with an
// 8 MB system ROM, and a keypad that sends two bytes over the UART for each
// press instead of the joystick's link.
func NewVSmileBaby(sysrom, cart []uint16) *Machine {
	m := &Machine{BIOS: sysrom, Cart: cart, seen: map[uint32]bool{}}
	m.Board = BoardVSmileBaby
	m.initCore()
	m.Joy.babyMode = 0x0400
	return m
}

// The V.Smile Baby keypad's codes (MAME's vsmileb), and its three-way
// switch: Play Time, Watch & Learn, Learn & Explore.
var babyKeys = map[string]uint16{"yellow": 0x01fe, "blue": 0x03ee, "orange": 0x03de, "green": 0x03be,
	"red": 0x02fe, "cloud": 0x03f6, "ball": 0x03fa, "exit": 0x03fc}
var babyModes = map[string]uint16{"mode1": 0x0400, "mode2": 0x0800, "mode3": 0x0c00}

// BabyKey presses or releases a V.Smile Baby key, or moves its switch
// ("mode1" to "mode3", on press).
func (m *Machine) BabyKey(name string, down bool) {
	j := &m.Joy
	if v, ok := babyModes[name]; ok {
		if down && j.babyMode != v {
			j.babyMode = v
			m.UartRx(byte((v|0x80)>>8), byte(v|0x80))
		}
		return
	}
	k, ok := babyKeys[name]
	if !ok {
		return
	}
	v := j.babyMode | 0x80
	if down {
		v = j.babyMode | k
	}
	m.UartRx(byte(v>>8), byte(v))
}

// NewVSmile makes a V.Smile around its system ROM and a cartridge (nil for
// none).
func NewVSmile(sysrom, cart []uint16, motion bool) *Machine {
	m := &Machine{BIOS: sysrom, Cart: cart, seen: map[uint32]bool{}}
	m.Board = BoardVSmile
	if motion {
		m.Board = BoardVSmileMotion
	}
	m.initCore()
	m.Joy.stale = staleAll
	m.Joy.idleWait = vsIdle
	return m
}

func (m *Machine) vsROM(addr uint32) uint16 {
	if m.Cart == nil {
		return m.BIOS[int(addr)%len(m.BIOS)]
	}
	cs := m.IO[0x23] >> 6 & 3
	if cs >= 2 && addr >= 0x300000 {
		return m.BIOS[int(addr-0x300000)%len(m.BIOS)]
	}
	off := uint32(0)
	if m.IO[0x08]&2 != 0 && m.IO[0x07]&2 == 0 { // port B bit 1 driven low: the second 8 MB
		off = 0x400000
	}
	a := int(addr + off)
	if n := len(m.Cart); n&(n-1) != 0 {
		// A 6 MB dump: the board decodes the next power of two, and the
		// space past the end of the ROM reads open bus rather than a copy
		// of the start (the game probes it, and boots only if it differs).
		size := 1
		for size < n {
			size <<= 1
		}
		if a %= size; a >= n {
			return 0xffff
		}
		return m.Cart[a]
	}
	return m.Cart[a%len(m.Cart)] // a smaller ROM repeats
}

// vsPortIn gives what the V.Smile's pins read on port p.
func (m *Machine) vsPortIn(p uint32) uint16 {
	switch p {
	case 0:
		if m.Board == BoardVSmileMotion {
			return 0xc000
		}
		if m.Board == BoardVSmileBaby {
			return 0x0382 // VTech intro on
		}
		return 0
	case 1:
		if m.Board == BoardVSmileBaby {
			return 0x0080
		}
		// OFF released, restart off. ON (bit 6, low when pressed) is held
		// for the first half second, as the button that switched the
		// console on: some cartridges (Toy Story 2) read it at start and
		// put the console back to sleep when it is not down.
		if m.Frames < 30 {
			return 0x0088
		}
		return 0x00c8
	}
	if m.Board == BoardVSmileBaby {
		return 0
	}
	v := uint16(0x0f | 0x10 | 0x20)
	if !m.Joy.rts {
		v |= 0x0400
	}
	v |= 0x1000 // no second controller
	v |= 0x2000
	return v
}

// vsPortCWritten follows the controller select line (port C bit 8).
func (m *Machine) vsPortCWritten() {
	out, dir := m.IO[0x0c], m.IO[0x0d]
	m.joySelect(dir&0x100 != 0 && out&0x100 != 0)
}

func (m *Machine) joySetRTS(v bool) {
	if m.Joy.rts == v {
		return
	}
	m.Joy.rts = v
	m.vsExtInt()
}

// vsExtInt follows the RTS line into the interrupt status when it changes
// (a write that clears the bit leaves it clear, as on the chip).
func (m *Machine) vsExtInt() {
	if m.Joy.rts {
		m.IO[0x22] |= 0x0200
	} else {
		m.IO[0x22] &^= 0x0200
	}
	m.updateIRQ()
}

func (m *Machine) joyQueue(b byte) {
	j := &m.Joy
	if len(j.fifo) >= 32 {
		return
	}
	was := len(j.fifo) == 0
	j.fifo = append(j.fifo, b)
	if was {
		m.joySetRTS(true)
		if j.sel {
			j.txActive, j.txWait = true, vsLinesPerByte
		} else {
			j.rtsWait = vsRTSTimeout
		}
	}
}

func (m *Machine) joyPush(b byte) {
	m.Joy.idleWait = 0
	m.joyQueue(b)
}

func (m *Machine) joySelect(s bool) {
	j := &m.Joy
	if s == j.sel {
		return
	}
	if s && len(j.fifo) > 0 && !j.txActive {
		j.rtsWait = 0
		j.txActive, j.txWait = true, vsLinesPerByte
	}
	j.sel = s
}

// joyData is a byte the console sent.
func (m *Machine) joyData(b byte) {
	if m.Board == BoardVSmileBaby {
		return
	}
	j := &m.Joy
	if !j.sel || (b&0xf0 != 0x70 && b&0xf0 != 0xb0) {
		return
	}
	if b&0xf0 == 0x70 {
		j.probe[0] = 0
	} else {
		j.probe[0] = j.probe[1]
	}
	j.probe[1] = b
	m.joyPush(0xb0 | ((j.probe[0] + j.probe[1] + 0x0f) & 0x0f) ^ 0x05)
}

func joyUD(v byte) byte {
	switch {
	case v&1 != 0:
		return 0x87
	case v&2 != 0:
		return 0x8f
	}
	return 0x80
}

func joyLR(v byte) byte {
	switch {
	case v&4 != 0:
		return 0xcf
	case v&8 != 0:
		return 0xc7
	}
	return 0xc0
}

func (m *Machine) joyButtons(prev, now byte) {
	for i, code := range []byte{0xa1, 0xa2, 0xa3, 0xa4} {
		if (prev^now)&now&(1<<i) != 0 {
			m.joyPush(code)
		}
	}
	if now == 0 && prev != 0 {
		m.joyPush(0xa0)
	}
}

func (m *Machine) joyTxComplete() {
	j := &m.Joy
	if j.stale&(staleUD|staleLR) != 0 {
		j.sentJoy = j.Joy
		if j.stale&staleUD != 0 {
			m.joyPush(joyUD(j.sentJoy))
		}
		if j.stale&staleLR != 0 {
			m.joyPush(joyLR(j.sentJoy))
		}
	}
	if j.stale&staleCol != 0 {
		j.sentCol = j.Colors
		m.joyPush(0x90 | j.sentCol)
	}
	if j.stale&staleBut != 0 {
		j.sentButtons = j.Buttons
		for i, code := range []byte{0xa1, 0xa2, 0xa3, 0xa4} {
			if j.sentButtons&(1<<i) != 0 {
				m.joyPush(code)
			}
		}
		if j.sentButtons == 0 {
			m.joyPush(0xa0)
		}
	}
	if !j.active {
		j.idleWait = vsIdle
	}
	j.active = true
	j.stale = 0
}

// joyLine runs the joystick for one line of the picture.
func (m *Machine) joyLine() {
	m.vsUartLine()
	if m.Board == BoardVSmileBaby {
		return
	}
	j := &m.Joy
	// changed inputs
	if j.active {
		if len(j.fifo) > 0 {
			if (j.Joy^j.sentJoy)&3 != 0 {
				j.stale |= staleUD
			}
			if (j.Joy^j.sentJoy)&12 != 0 {
				j.stale |= staleLR
			}
			if j.Colors != j.sentCol {
				j.stale |= staleCol
			}
			if j.Buttons != j.sentButtons {
				j.stale |= staleBut
			}
		} else {
			if (j.Joy^j.sentJoy)&3 != 0 {
				m.joyPush(joyUD(j.Joy))
			}
			if (j.Joy^j.sentJoy)&12 != 0 {
				m.joyPush(joyLR(j.Joy))
			}
			j.sentJoy = j.Joy
			if j.Colors != j.sentCol {
				j.sentCol = j.Colors
				m.joyPush(0x90 | j.sentCol)
			}
			if j.Buttons != j.sentButtons {
				m.joyButtons(j.sentButtons, j.Buttons)
				j.sentButtons = j.Buttons
			}
		}
	}
	if j.txActive {
		if j.txWait--; j.txWait <= 0 {
			b := j.fifo[0]
			j.fifo = j.fifo[1:]
			m.UartRx(b)
			if len(j.fifo) == 0 {
				m.joyTxComplete()
			}
			switch {
			case len(j.fifo) == 0:
				j.txActive = false
				m.joySetRTS(false)
			case j.sel:
				j.txWait = vsLinesPerByte
			default:
				j.txActive = false
			}
		}
	}
	if j.rtsWait > 0 {
		if j.rtsWait--; j.rtsWait == 0 && len(j.fifo) > 0 && !j.txActive {
			j.fifo = j.fifo[:0]
			if j.active {
				j.idleWait = 0
				j.active = false
				j.stale = staleAll
				j.probe = [2]byte{}
			}
			m.joyQueue(0x55)
			if len(j.fifo) == 0 {
				m.joySetRTS(false)
			}
		}
	}
	if j.idleWait > 0 {
		if j.idleWait--; j.idleWait == 0 {
			m.joyQueue(0x55)
		}
	}
}

func (m *Machine) vsUartStatus() uint16 {
	v := m.Joy.uStat
	if m.rxFull {
		v |= 1
	}
	return v
}

func (m *Machine) vsUartStatusWrite(v uint16) {
	j := &m.Joy
	if v&1 != 0 {
		j.uStat &^= 1
		m.rxFull, j.uRxIRQ = false, false
	}
	if v&2 != 0 {
		j.uStat &^= 2
		j.uTxIRQ = false
	}
	if !j.uRxIRQ && !j.uTxIRQ {
		m.IO[0x22] &^= irqUART
		m.updateIRQ()
	}
}

func (m *Machine) vsUartCtrl(old, v uint16) {
	if (old^v)&0x80 == 0 {
		return
	}
	if v&0x80 != 0 {
		m.Joy.uStat |= 2
	} else {
		m.Joy.uStat &^= 0x42
		m.Joy.uTxWait = 0
	}
}

// vsUartSend starts sending a byte to the controllers: at 9600 baud it
// takes about a millisecond (16 lines).
func (m *Machine) vsUartSend(b byte) {
	j := &m.Joy
	if m.IO[0x30]&0x80 == 0 {
		return
	}
	j.uTx, j.uTxWait = b, vsLinesPerByte
	j.uStat = j.uStat&^2 | 0x40
}

func (m *Machine) vsUartLine() {
	j := &m.Joy
	if j.uTxWait == 0 {
		return
	}
	if j.uTxWait--; j.uTxWait > 0 {
		return
	}
	m.joyData(j.uTx)
	j.uStat = j.uStat&^0x40 | 2
	if m.IO[0x30]&2 != 0 {
		j.uTxIRQ = true
		m.IO[0x22] |= irqUART
		m.updateIRQ()
	}
}

func (m *Machine) vsUartReceived() {
	j := &m.Joy
	j.uStat |= 0x81
	if m.IO[0x30]&1 != 0 {
		j.uRxIRQ = true
		m.IO[0x22] |= irqUART
		m.updateIRQ()
	}
}
