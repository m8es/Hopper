package iquest

import (
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"encoding/gob"
	"errors"
	"io"

	"leapemu/core/mcs51"
	"leapemu/systems/leappad"
)

// stateMagic starts an iQuest save state; bump the number when the layout
// changes.
const stateMagic = "HOPPER-IQUEST-1"

// State is a whole iQuest: processor, memory, registers, storage flash and
// sound unit.
type State struct {
	Meta           []byte // the caller's description (JSON)
	ThumbW, ThumbH int
	Thumb          []byte // RGBA picture of the screen
	CartSum        [20]byte
	CPU            mcs51.State
	XRAM           []byte
	RAM            []byte
	Flash          []byte
	Fl             flashState
	Reg            [0x100]byte
	Bank           [3]uint16
	Off            bool

	DelayAt, AckAt, T0acc, T1acc, SndAcc, ClockStart uint64

	Sound *leappad.State
}

// CaptureState takes the machine's state.
func (m *Machine) CaptureState() *State {
	m.soundCatchUp()
	s := &State{ThumbW: ScreenW, ThumbH: ScreenH, Thumb: make([]byte, ScreenW*ScreenH*4),
		CartSum: sha1.Sum(m.Cart), CPU: m.CPU.Capture(), XRAM: append([]byte(nil), m.XRAM[:]...),
		RAM: append([]byte(nil), m.RAM...), Flash: append([]byte(nil), m.Flash...), Fl: m.fl,
		Reg: m.Reg, Bank: m.Bank, Off: m.Off,
		DelayAt: m.delayAt, AckAt: m.ackAt, T0acc: m.t0acc, T1acc: m.t1acc, SndAcc: m.sndAcc, ClockStart: m.clockStart,
		Sound: m.snd.CaptureState()}
	m.Screen(s.Thumb)
	return s
}

// RestoreState puts a captured state back. The cartridge must be the same.
func (m *Machine) RestoreState(s *State) error {
	if s.CartSum != sha1.Sum(m.Cart) {
		return errors.New("this state was saved with a different cartridge")
	}
	if len(s.XRAM) != len(m.XRAM) || len(s.RAM) != len(m.RAM) || len(s.Flash) != len(m.Flash) || s.Sound == nil {
		return errors.New("the save state is damaged")
	}
	if err := m.snd.RestoreState(s.Sound); err != nil {
		return err
	}
	m.CPU.Restore(s.CPU)
	copy(m.XRAM[:], s.XRAM)
	copy(m.RAM, s.RAM)
	copy(m.Flash, s.Flash)
	m.fl, m.Reg, m.Bank, m.Off = s.Fl, s.Reg, s.Bank, s.Off
	m.delayAt, m.ackAt, m.t0acc, m.t1acc, m.sndAcc, m.clockStart = s.DelayAt, s.AckAt, s.T0acc, s.T1acc, s.SndAcc, s.ClockStart
	m.Down, m.Switch = [6]byte{}, 0
	m.FlashDirty = true
	return nil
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
		return nil, errors.New("not an iQuest save state")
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
