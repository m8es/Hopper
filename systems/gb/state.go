package gb

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
)

// A save state is everything that changes (State) and the cartridge's RAM.
// It is for the build that wrote it and the same cartridge.

const stateMagic = "HOPPER-GBC-1"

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
	bw.Write(m.RAM)
	for _, c := range m.Picture {
		bw.Write([]byte{byte(c), byte(c >> 8)})
	}
	if err := binary.Write(bw, binary.LittleEndian, &m.More); err != nil {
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
		return errors.New("not a Game Boy Color save state")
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
	rest := make([]byte, len(m.RAM)+2*len(m.Picture))
	if _, err := io.ReadFull(br, rest); err != nil {
		return err
	}
	var more More
	if err := binary.Read(br, binary.LittleEndian, &more); err != nil && err != io.EOF {
		return err // none at all: a state from before there was more
	}
	m.State, m.More = s, more
	rest = rest[copy(m.RAM, rest):]
	for i := range m.Picture {
		m.Picture[i] = uint16(rest[i*2]) | uint16(rest[i*2+1])<<8
	}
	m.samples = m.samples[:0]
	m.remap()
	return nil
}
