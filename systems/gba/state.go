package gba

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
)

// A save state is everything that changes (State), what the cartridge keeps
// and the picture. It is for the build that wrote it and the same cartridge.

const stateMagic = "HOPPER-GBA-1"

// WriteState writes the console's state.
func (m *Machine) WriteState(w io.Writer) error {
	bw := bufio.NewWriter(w)
	bw.WriteString(stateMagic)
	if err := binary.Write(bw, binary.LittleEndian, uint32(binary.Size(&m.State))); err != nil {
		return err
	}
	if err := binary.Write(bw, binary.LittleEndian, &m.State); err != nil {
		return err
	}
	bw.Write(m.Save)
	if err := binary.Write(bw, binary.LittleEndian, &m.Picture); err != nil {
		return err
	}
	return bw.Flush()
}

// ReadState puts the console into a state WriteState wrote; on an error it
// is left as it was.
func (m *Machine) ReadState(r io.Reader) error {
	br := bufio.NewReader(r)
	magic := make([]byte, len(stateMagic))
	if _, err := io.ReadFull(br, magic); err != nil || string(magic) != stateMagic {
		return errors.New("not a Game Boy Advance save state")
	}
	var (
		s    State
		size uint32
	)
	if err := binary.Read(br, binary.LittleEndian, &size); err != nil {
		return err
	}
	if size != uint32(binary.Size(&s)) {
		return errors.New("this state was saved by another version of Hopper")
	}
	if err := binary.Read(br, binary.LittleEndian, &s); err != nil {
		return err
	}
	save := make([]byte, len(m.Save))
	if _, err := io.ReadFull(br, save); err != nil {
		return err
	}
	var pic [Width * Height]uint16
	if err := binary.Read(br, binary.LittleEndian, &pic); err != nil {
		return err
	}
	m.State, m.Picture = s, pic
	copy(m.Save, save)
	m.SaveUsed = true
	m.samples = m.samples[:0]
	m.setWaits()
	return nil
}

// saveSize is how much of the memory there really is.
func (m *Machine) saveSize() int {
	if m.Pak.Kind == SaveAny {
		return 0
	}
	return saveSizes[m.Pak.Kind]
}

// Kept is what the cartridge keeps while the console is off: its memory and,
// for one with a clock, how that was set.
func (m *Machine) Kept() []byte {
	b := append([]byte(nil), m.Save[:m.saveSize()]...)
	if m.Cart.Extras&HasClock != 0 {
		b = append(b, m.Pak.RTC.Ctl)
		b = le.AppendUint64(b, uint64(m.Pak.RTC.Off))
	}
	return b
}

// Restore is the other way.
func (m *Machine) Restore(b []byte) {
	if m.Pak.Kind == SaveAny { // its size tells
		for k, n := range saveSizes[:SaveAny] {
			if len(b) >= n && n >= m.saveSize() {
				m.Pak.Kind = byte(k)
			}
		}
	}
	b = b[copy(m.Save[:m.saveSize()], b):]
	if m.Cart.Extras&HasClock != 0 && len(b) == 9 {
		m.Pak.RTC.Ctl, m.Pak.RTC.Off = b[0], int64(le.Uint64(b[1:]))
	}
}
