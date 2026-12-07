package spg2xx

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"

	"leapemu/core/snap"
)

// Save states: everything in the machine except the ROMs, which the state's
// owner supplies again when loading.

var stateCodec = &snap.Codec{
	Skip: map[string]bool{
		"Machine.BIOS": true, "Machine.Cart": true, "Machine.seen": true,
		"CPU.Hist": true, "CPU.HistN": true,
	},
	SkipTypes: map[string]bool{"spg2xx.Machine": true},
	Transient: map[string]bool{"Machine.ExtRAM": true, "Machine.s110": true, "Machine.Board": true, "Machine.analogPad": true, "Machine.Joy": true},
}

const stateMagic = "HOPCLK01"

// State is a captured machine, or just its description when read with
// headerOnly.
type State struct {
	Meta   []byte // caller's description (not interpreted here)
	ThumbW int
	ThumbH int
	Thumb  []byte // RGBA picture of the screen
	sig    uint64
	blob   []byte
}

// CaptureState copies the machine's state. The machine must not be running.
func (m *Machine) CaptureState() *State {
	st := &State{sig: stateCodec.Signature(m), ThumbW: ScreenW, ThumbH: ScreenH}
	st.Thumb = append([]byte(nil), m.frame[:]...)
	st.blob = m.CaptureCore(make([]byte, 0, 1<<20))
	return st
}

// RestoreState puts a captured state into the machine, which keeps its ROMs
// and its wiring.
func (m *Machine) RestoreState(st *State) error {
	if st.sig != stateCodec.Signature(m) {
		return errors.New("this state was saved by a different version of the emulator")
	}
	if st.blob == nil {
		return errors.New("the state file holds no machine")
	}
	return m.RestoreCore(st.blob)
}

// CaptureCore appends the machine to dst (for rewinding).
func (m *Machine) CaptureCore(dst []byte) []byte {
	dst = stateCodec.Encode(dst, m)
	if m.ExtRAM != nil { // the board's RAM after the rest: "XRAM", then the words
		dst = append(dst, "XRAM"...)
		for _, w := range m.ExtRAM {
			dst = append(dst, byte(w), byte(w>>8))
		}
	}
	if m.s110 != nil {
		dst = m.s110.save(dst)
	}
	return dst
}

// RestoreCore puts back what CaptureCore captured; the machine keeps its
// ROMs and its wiring, and nothing is held afterwards.
func (m *Machine) RestoreCore(blob []byte) error {
	bios, cart, seen, dbg, trap := m.BIOS, m.Cart, m.seen, m.Debug, m.Trap
	out, vlog, plog, bus, unk := m.AudioOut, m.VoiceLog, m.PortLog, m.CPU.Bus, m.CPU.Unknown
	rest, err := stateCodec.Decode(blob, m)
	if err != nil {
		return err
	}
	words := 0x400000 - extRAMBase // JAKKS boards
	if m.Board == BoardTelestory {
		words = 0x400000 - teleRAMBase
	}
	m.ExtRAM = nil
	if m.Board == BoardTelestory {
		m.ExtRAM = make([]uint16, words) // always there
	}
	xramLen := 4 + 2*words
	if len(rest) >= xramLen && string(rest[:4]) == "XRAM" {
		m.ExtRAM = make([]uint16, words)
		for i := range m.ExtRAM {
			m.ExtRAM[i] = uint16(rest[4+2*i]) | uint16(rest[5+2*i])<<8
		}
		rest = rest[xramLen:]
	}
	if m.s110 != nil && len(rest) >= s110StateLen && string(rest[:4]) == "S110" {
		m.s110.load(rest)
	}
	m.BIOS, m.Cart, m.seen, m.Debug, m.Trap = bios, cart, seen, dbg, trap
	m.AudioOut, m.VoiceLog, m.PortLog, m.CPU.Bus, m.CPU.Unknown = out, vlog, plog, bus, unk
	m.Pad.Key1, m.Pad.Key2, m.Pad.Buttons, m.Pad.DX, m.Pad.DY = 0, 0, 0, 0, 0 // nothing held
	m.ee.Dirty = true
	return nil
}

func (st *State) WriteTo(dst io.Writer) (int64, error) {
	zw, _ := gzip.NewWriterLevel(dst, gzip.BestSpeed)
	w := bufio.NewWriter(zw)
	w.WriteString(stateMagic)
	put := func(b []byte) {
		var n [4]byte
		binary.LittleEndian.PutUint32(n[:], uint32(len(b)))
		w.Write(n[:])
		w.Write(b)
	}
	put(st.Meta)
	var hdr [16]byte
	binary.LittleEndian.PutUint32(hdr[0:], uint32(st.ThumbW))
	binary.LittleEndian.PutUint32(hdr[4:], uint32(st.ThumbH))
	binary.LittleEndian.PutUint64(hdr[8:], st.sig)
	w.Write(hdr[:])
	put(st.Thumb)
	put(st.blob)
	if err := w.Flush(); err != nil {
		return 0, err
	}
	return 0, zw.Close()
}

// ReadState reads a state file; with headerOnly it stops after the
// description and picture.
func ReadState(src io.Reader, headerOnly bool) (*State, error) {
	zr, err := gzip.NewReader(src)
	if err != nil {
		return nil, errors.New("not a save state file")
	}
	r := bufio.NewReader(zr)
	magic := make([]byte, len(stateMagic))
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != stateMagic {
		return nil, errors.New("not a ClickStart save state")
	}
	bad := errors.New("the save state file is damaged")
	get := func(max uint32) ([]byte, error) {
		var n [4]byte
		if _, err := io.ReadFull(r, n[:]); err != nil {
			return nil, bad
		}
		l := binary.LittleEndian.Uint32(n[:])
		if l > max {
			return nil, bad
		}
		b := make([]byte, l)
		if _, err := io.ReadFull(r, b); err != nil {
			return nil, bad
		}
		return b, nil
	}
	st := &State{}
	if st.Meta, err = get(1 << 16); err != nil {
		return nil, err
	}
	var hdr [16]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, bad
	}
	st.ThumbW, st.ThumbH = int(binary.LittleEndian.Uint32(hdr[0:])), int(binary.LittleEndian.Uint32(hdr[4:]))
	st.sig = binary.LittleEndian.Uint64(hdr[8:])
	if st.Thumb, err = get(8 << 20); err != nil {
		return nil, err
	}
	if len(st.Thumb) != st.ThumbW*st.ThumbH*4 {
		return nil, bad
	}
	if headerOnly {
		return st, nil
	}
	if st.blob, err = get(64 << 20); err != nil {
		return nil, err
	}
	return st, nil
}
