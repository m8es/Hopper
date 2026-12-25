package leappad

import (
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"encoding/gob"
	"errors"
	"io"

	"leapemu/core/mcs51"
)

// stateMagic starts a LeapPad save state; bump the number when the layout changes.
const stateMagic = "HOPPER-LEAPPAD-1"

type voiceState struct {
	On           bool
	Addr         uint32
	Pos          uint64
	LoopS, LoopE uint32
	Cur          int32
	SpeechTo     uint64
	Rel          bool
}

type eeState struct {
	Data                   []byte
	SCL, SDA, Out          bool
	St, Bits               int
	SR                     byte
	Addr                   int
	Read, Ack, SendB, MAck bool
}

// State is a whole LeapPad: processor, memory, registers, sound and pen.
type State struct {
	Meta                                []byte // the caller's description (JSON)
	ThumbW, ThumbH                      int
	Thumb                               []byte // RGBA picture of the open book
	Page                                int    // page picture shown
	CartSum                             [20]byte
	CPU                                 mcs51.State
	XRAM                                []byte
	Bank                                [3]uint16
	Reg                                 [0x100]byte
	DelayAt, T0acc, T1acc, AckAt, AdcAt uint64
	AdcCmd                              []byte
	AdcOut                              []uint16
	Voices                              [8]voiceState
	Samples                             uint64
	Last                                int32
	Acc                                 uint64
	EE                                  eeState
	PenSeen                             bool
	Spread                              string // spread the book is on, as its log said

	base   []byte // the base unit's ROM the machine runs with (not saved)
	realBs bool
	boot   bool
}

// copyFrom makes a machine in the state st, for probing on the side: with
// the same base unit ROM, which some kernels need to run at all.
func copyFrom(cart []byte, geom PenGeom, st *State) *Machine {
	c := New(cart)
	c.Geom = geom
	if st.realBs {
		c.Base, c.realBase = st.base, true
	}
	c.BootBase = st.boot
	if c.RestoreState(st) != nil {
		return nil
	}
	c.snd.unheard = true
	return c
}

// CaptureState takes the machine's state.
func (m *Machine) CaptureState() *State {
	s := &State{CartSum: sha1.Sum(m.Cart), CPU: m.CPU.Capture(), XRAM: append([]byte(nil), m.XRAM[:]...),
		Bank: m.Bank, Reg: m.Reg, DelayAt: m.delayAt, T0acc: m.t0acc, T1acc: m.t1acc, AckAt: m.ackAt, AdcAt: m.adcAt,
		AdcCmd: append([]byte(nil), m.adcCmd...), AdcOut: append([]uint16(nil), m.adcOut...),
		Samples: m.snd.samples, Last: m.snd.last, Acc: m.snd.acc, PenSeen: m.penSeen, Spread: m.Spread, base: m.Base, realBs: m.realBase, boot: m.BootBase}
	for i, v := range m.snd.v {
		s.Voices[i] = voiceState{v.on, v.addr, v.pos, v.loopS, v.loopE, v.cur, v.speechTo, v.rel}
	}
	e := m.EE
	s.EE = eeState{append([]byte(nil), e.Data...), e.scl, e.sda, e.out, e.state, e.bits, e.sr, e.addr, e.read, e.ack, e.sendb, e.mack}
	return s
}

// RestoreState puts a captured state back. The cartridge must be the same.
func (m *Machine) RestoreState(s *State) error {
	if s.CartSum != sha1.Sum(m.Cart) {
		return errors.New("this state was saved with a different book cartridge")
	}
	if len(s.XRAM) != len(m.XRAM) || len(s.EE.Data) != len(m.EE.Data) {
		return errors.New("the save state is damaged")
	}
	m.put(s)
	return nil
}

// put puts back a state known to be this cartridge's.
func (m *Machine) put(s *State) {
	m.CPU.Restore(s.CPU)
	copy(m.XRAM[:], s.XRAM)
	m.Bank, m.Reg = s.Bank, s.Reg
	m.delayAt, m.t0acc, m.t1acc, m.ackAt, m.adcAt = s.DelayAt, s.T0acc, s.T1acc, s.AckAt, s.AdcAt
	m.adcCmd, m.adcOut = append([]byte(nil), s.AdcCmd...), append([]uint16(nil), s.AdcOut...)
	for i, v := range s.Voices {
		m.snd.v[i] = voice{on: v.On, addr: v.Addr, pos: v.Pos, loopS: v.LoopS, loopE: v.LoopE, cur: v.Cur, speechTo: v.SpeechTo, rel: v.Rel}
	}
	m.snd.samples, m.snd.last, m.snd.acc, m.snd.out = s.Samples, s.Last, s.Acc, nil
	e := m.EE
	copy(e.Data, s.EE.Data)
	e.scl, e.sda, e.out, e.state, e.bits, e.sr, e.addr = s.EE.SCL, s.EE.SDA, s.EE.Out, s.EE.St, s.EE.Bits, s.EE.SR, s.EE.Addr
	e.read, e.ack, e.sendb, e.mack = s.EE.Read, s.EE.Ack, s.EE.SendB, s.EE.MAck
	e.Dirty = true
	m.penSeen = s.PenSeen
	m.Spread, m.sinceX = s.Spread, 1<<20
	m.PenDown = false
}

// WriteTo writes the state, compressed.
func (s *State) WriteTo(w io.Writer) (int64, error) {
	var b bytes.Buffer
	b.WriteString(stateMagic)
	z := gzip.NewWriter(&b)
	if err := gob.NewEncoder(z).Encode(s); err != nil {
		return 0, err
	}
	if err := z.Close(); err != nil {
		return 0, err
	}
	return b.WriteTo(w)
}

// ReadState reads a state written by WriteTo.
func ReadState(r io.Reader) (*State, error) {
	head := make([]byte, len(stateMagic))
	if _, err := io.ReadFull(r, head); err != nil || string(head) != stateMagic {
		return nil, errors.New("not a LeapPad save state")
	}
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	s := new(State)
	if err := gob.NewDecoder(z).Decode(s); err != nil {
		return nil, err
	}
	return s, nil
}
