package beena

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"

	"leapemu/core/snap"
)

// Save states hold the whole machine except the BIOS and the cartridge,
// which must be the same to load one.

var stateCodec = &snap.Codec{
	Skip: map[string]bool{
		"Machine.ram": true, "Machine.lineBuf": true, "Machine.voices": true, "Machine.Frame": true,
		"CPU.Ram": true, "CPU.tlbR": true, "CPU.tlbW": true, "CPU.tlbX": true, "CPU.V5": true, "CPU.V6": true, "CPU.BE": true,
		"PCM.Out": true, "Midi.bank": true, "Midi.sv": true, "Machine.SD": true,
	},
	SkipTypes: map[string]bool{"beena.Machine": true},
	// filter state: not kept, so states from before it load
	Transient: map[string]bool{"CPU.cpuExtra": true, "Machine.SpeechMute": true, "Machine.OnVoice": true, "Machine.Dub": true, "Machine.dubPos": true, "Machine.palDirty": true, "Machine.linePal": true, "Machine.palFor": true, "PCM.prev": true, "PCM.dcX": true, "PCM.dcOn": true, "PCM.dcY": true, "PCM.lp": true, "PCM.lpRate": true, "PCM.musLP": true, "PCM.fx": true},
}

const stateMagic = "HOPBEE01"

// State is a captured Beena.
type State struct {
	Meta   []byte
	ThumbW int
	ThumbH int
	Thumb  []byte // RGBA
	sig    uint64
	blob   []byte // the machine, then its internal RAM and main memory
}

// CaptureState copies the machine (which must not be running).
func (m *Machine) CaptureState() *State {
	const tw, th = 176, 120
	st := &State{sig: stateCodec.Signature(m), ThumbW: tw, ThumbH: th, Thumb: make([]byte, tw*th*4)}
	for y := 0; y < th; y++ {
		for x := 0; x < tw; x++ {
			p := m.Frame[(y*ScreenH/th)*ScreenW+x*ScreenW/tw]
			i := (y*tw + x) * 4
			st.Thumb[i], st.Thumb[i+1], st.Thumb[i+2], st.Thumb[i+3] = byte(p>>16), byte(p>>8), byte(p), 255
		}
	}
	st.blob = stateCodec.Encode(make([]byte, 0, 4<<20), m)
	st.blob = append(st.blob, m.ram[offIRAM:offIRAM+iramLen]...)
	st.blob = append(st.blob, m.ram[offMain:offMain+mainLen]...)
	return st
}

// RestoreState puts a captured state into the machine.
func (m *Machine) RestoreState(st *State) error {
	if st.sig != stateCodec.Signature(m) {
		return errors.New("this state was saved by a different version of Hopper")
	}
	rest, err := stateCodec.Decode(st.blob, m)
	if err != nil {
		return err
	}
	if len(rest) != iramLen+mainLen {
		return errors.New("this state is damaged")
	}
	copy(m.ram[offIRAM:], rest[:iramLen])
	copy(m.ram[offMain:], rest[iramLen:])
	m.CPU.FlushTLB()
	m.PCM.Out = m.PCM.Out[:0]
	for i := range m.palDirty { // which lines' palettes were written is not kept
		m.palDirty[i] = true
	}
	if m.Music.bank != nil { // the notes playing from the wave ROM are not kept
		m.Music.SetWaveROM(m.Music.bank)
		m.Music.allOff()
	}
	m.PenDown, m.PadLeft, m.PadRight = false, 0, 0
	m.render()
	return nil
}

func putBytes(w io.Writer, b []byte) error {
	var n [4]byte
	binary.LittleEndian.PutUint32(n[:], uint32(len(b)))
	if _, err := w.Write(n[:]); err != nil {
		return err
	}
	_, err := w.Write(b)
	return err
}

func getBytes(r io.Reader, max int) ([]byte, error) {
	var n [4]byte
	if _, err := io.ReadFull(r, n[:]); err != nil {
		return nil, err
	}
	l := int(binary.LittleEndian.Uint32(n[:]))
	if l > max {
		return nil, errors.New("not a Beena state")
	}
	b := make([]byte, l)
	_, err := io.ReadFull(r, b)
	return b, err
}

// WriteTo writes the state.
func (st *State) WriteTo(w io.Writer) (int64, error) {
	bw := bufio.NewWriter(w)
	bw.WriteString(stateMagic)
	putBytes(bw, st.Meta)
	var hdr [16]byte
	binary.LittleEndian.PutUint32(hdr[0:], uint32(st.ThumbW))
	binary.LittleEndian.PutUint32(hdr[4:], uint32(st.ThumbH))
	binary.LittleEndian.PutUint64(hdr[8:], st.sig)
	bw.Write(hdr[:])
	putBytes(bw, st.Thumb)
	z := gzip.NewWriter(bw)
	if err := putBytes(z, st.blob); err != nil {
		return 0, err
	}
	if err := z.Close(); err != nil {
		return 0, err
	}
	return 0, bw.Flush()
}

// ReadState reads a state; with headOnly, only its description and picture.
func ReadState(r io.Reader, headOnly bool) (*State, error) {
	br := bufio.NewReader(r)
	var mg [8]byte
	if _, err := io.ReadFull(br, mg[:]); err != nil || string(mg[:]) != stateMagic {
		return nil, errors.New("not a Beena state")
	}
	st := &State{}
	var err error
	if st.Meta, err = getBytes(br, 1<<20); err != nil {
		return nil, err
	}
	var hdr [16]byte
	if _, err := io.ReadFull(br, hdr[:]); err != nil {
		return nil, err
	}
	st.ThumbW, st.ThumbH = int(binary.LittleEndian.Uint32(hdr[0:])), int(binary.LittleEndian.Uint32(hdr[4:]))
	st.sig = binary.LittleEndian.Uint64(hdr[8:])
	if st.Thumb, err = getBytes(br, 1<<22); err != nil {
		return nil, err
	}
	if headOnly {
		return st, nil
	}
	z, err := gzip.NewReader(br)
	if err != nil {
		return nil, err
	}
	if st.blob, err = getBytes(z, 64<<20); err != nil {
		return nil, err
	}
	return st, nil
}
