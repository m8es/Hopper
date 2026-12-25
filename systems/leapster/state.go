package leapster

import (
	"bytes"
	"compress/flate"
	"encoding/gob"
	"errors"
	"io"

	"leapemu/core/arc"
)

// stateMagic starts a Leapster save state.
const stateMagic = "HOPPER-LEAPSTER-1"

type cmpTimerState struct {
	Zero, Next  uint64
	Ctrl, Limit uint32
}

type voiceState struct {
	On, CELP  bool
	Pos       uint64
	End, Loop uint32
	Looping   bool
	Step      uint64
	EndAt     uint64
	Clip      uint32 // speech: the stream, decoded again on loading

	Held        bool
	Left        uint64
	Level, Fade uint32
}

type machineState struct {
	CPU           arc.State
	DRAM          []byte
	RAMUsed       map[uint32][]byte // the 64 KB blocks of RAM that are not all zero
	IO            map[uint32]uint32
	Timers        [2]cmpTimerState
	TimerAt       uint64
	TickLoad      uint32
	TickAt        uint64
	TickFired     bool
	TickCtl       uint32
	Frame         []uint32
	FrameCount    int
	LCDBusy       bool
	LCDAt         uint64
	SndCmdAt      uint64
	SndVoices     [8]voiceState
	EEPROM        []byte
	Buttons       uint32
	ConsoleEEPROM []byte
}

const ramBlock = 0x10000

// WriteState writes the machine's state (cartridge and BaseROM are not
// included: they must be the same when it is read back).
func (m *Machine) WriteState(w io.Writer) error {
	s := machineState{CPU: m.CPU.SaveState(), DRAM: m.DRAM, RAMUsed: map[uint32][]byte{}, IO: m.regMap(),
		TimerAt: m.timerAt, TickLoad: m.tickLoad, TickAt: m.tickAt, TickFired: m.tickFired, TickCtl: m.tickCtl,
		Frame: m.Frame, FrameCount: m.FrameCount, LCDBusy: m.lcdBusy, LCDAt: m.lcdAt,
		SndCmdAt: m.snd.cmdAt, EEPROM: m.EEPROM, Buttons: m.Buttons, ConsoleEEPROM: m.ConsoleEEPROM}
	for i, v := range m.snd.v {
		s.SndVoices[i] = voiceState{v.on, v.celp, v.pos, v.end, v.loop, v.looping, v.step, v.endAt, v.clip, v.held, v.left, v.level, v.fade}
	}
	for i, t := range m.timers {
		s.Timers[i] = cmpTimerState{t.zero, t.next, t.ctrl, t.limit}
	}
	for o := 0; o < len(m.RAM); o += ramBlock {
		b := m.RAM[o : o+ramBlock]
		if !allZero(b) {
			s.RAMUsed[uint32(o)] = b
		}
	}
	if _, err := io.WriteString(w, stateMagic); err != nil {
		return err
	}
	z, err := flate.NewWriter(w, flate.BestSpeed)
	if err != nil {
		return err
	}
	if err := gob.NewEncoder(z).Encode(&s); err != nil {
		return err
	}
	return z.Close()
}

// ReadState puts back a state WriteState wrote.
func (m *Machine) ReadState(r io.Reader) error {
	magic := make([]byte, len(stateMagic))
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != stateMagic {
		return errors.New("not a Leapster save state")
	}
	var s machineState
	if err := gob.NewDecoder(flate.NewReader(r)).Decode(&s); err != nil {
		return err
	}
	if len(s.DRAM) != len(m.DRAM) {
		return errors.New("the save state's memory does not fit")
	}
	m.CPU.LoadState(s.CPU)
	copy(m.DRAM, s.DRAM)
	clear(m.RAM)
	for o, b := range s.RAMUsed {
		if int(o)+len(b) <= len(m.RAM) {
			copy(m.RAM[o:], b)
		}
	}
	m.regs = [0x10000]uint32{}
	m.other = map[uint32]*uint32{}
	for a, v := range s.IO {
		*m.reg(a) = v
	}
	for i, t := range s.Timers {
		m.timers[i].zero, m.timers[i].next, m.timers[i].ctrl, m.timers[i].limit = t.Zero, t.Next, t.Ctrl, t.Limit
	}
	m.timerAt, m.tickLoad, m.tickAt, m.tickFired, m.tickCtl = s.TimerAt, s.TickLoad, s.TickAt, s.TickFired, s.TickCtl
	m.Frame, m.FrameCount, m.lcdBusy, m.lcdAt = s.Frame, s.FrameCount, s.LCDBusy, s.LCDAt
	m.snd.cmdAt = s.SndCmdAt
	for i, v := range s.SndVoices {
		m.snd.v[i] = voice{on: v.On, celp: v.CELP, pos: v.Pos, end: v.End, loop: v.Loop, looping: v.Looping, step: v.Step, n: i, endAt: v.EndAt, clip: v.Clip,
			held: v.Held, left: v.Left, level: v.Level, fade: v.Fade}
		if v.CELP && v.On {
			m.snd.v[i].pcm = m.decodeSpeech(v.Clip)
		}
	}
	m.snd.mixedAt, m.snd.out = 0, nil
	// states from before the voices' playing bits were put right have them
	// in another order: tell the game to look again if they change
	bits := uint32(0)
	for i, v := range m.snd.v {
		if v.on && !v.held {
			bits |= playing(i)
		}
	}
	if st := m.reg(sndStatus); *st&0xFF != bits {
		*st = *st&^0xFF | bits
		*m.reg(blk80) |= 1 << 16
		m.CPU.Raise(sndDoneIRQ, true)
	}
	m.EEPROM, m.Buttons, m.ConsoleEEPROM = s.EEPROM, s.Buttons, s.ConsoleEEPROM
	m.adc = adc{}
	for ch := 0; ch < 4; ch++ {
		if v := *m.reg(adcBase + uint32(ch)*4); v&0x8000 != 0 {
			m.adc.next[ch] = m.CPU.Cycles + adcPeriod(v&7)
		}
	}
	m.planADC()
	m.planSound()
	m.plan()
	return nil
}

// Snapshot and Restore copy the state in memory (for rewinding, tests).
func (m *Machine) Snapshot() []byte {
	var b bytes.Buffer
	m.WriteState(&b)
	return b.Bytes()
}

func (m *Machine) Restore(b []byte) error { return m.ReadState(bytes.NewReader(b)) }

func allZero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}
