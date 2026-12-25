package pixter

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"

	"leapemu/core/snap"
)

// Save states hold the whole console except the ROMs, the melodies and
// the save flash (which lives in its own file and is not wound back).

var stateCodec = &snap.Codec{
	Transient: map[string]bool{"CPU.cpuExtra": true},
	Skip: map[string]bool{
		"Color.ram": true, "Color.Insns": true,
		"CPU.Ram": true, "CPU.tlbR": true, "CPU.tlbW": true, "CPU.tlbX": true, "CPU.V5": true, "CPU.V6": true, "CPU.BE": true,
		"melodyChip.tunes": true, "sound.pcm": true, "xbus.flash": true, "xbus.Dirty": true,
	},
	SkipTypes: map[string]bool{"pixter.Color": true},
}

const stateMagic = "HOPPIX01"

// State is a captured Pixter.
type State struct {
	Meta   []byte
	ThumbW int
	ThumbH int
	Thumb  []byte // RGBA
	sig    uint64
	blob   []byte
}

// writable memory, saved after the machine
func (m *Color) rams() [][]byte {
	return [][]byte{m.ram[offERAM : offERAM+eramLen], m.ram[offISRAM : offISRAM+isramLen], m.ram[offTCM : offTCM+tcmLen]}
}

// CaptureState copies the console (which must not be running).
func (m *Color) CaptureState() *State {
	st := &State{sig: stateCodec.Signature(m), ThumbW: ScreenW, ThumbH: ScreenH, Thumb: make([]byte, ScreenW*ScreenH*4)}
	m.Frame(st.Thumb)
	st.blob = stateCodec.Encode(make([]byte, 0, 1<<20), m)
	for _, r := range m.rams() {
		st.blob = append(st.blob, r...)
	}
	return st
}

// RestoreState puts a captured state into the console.
func (m *Color) RestoreState(st *State) error {
	if st.sig != stateCodec.Signature(m) {
		return errors.New("this state was saved by a different version of Hopper")
	}
	rest, err := stateCodec.Decode(st.blob, m)
	if err != nil {
		return err
	}
	if len(rest) != eramLen+isramLen+tcmLen {
		return errors.New("this state is damaged")
	}
	for _, r := range m.rams() {
		copy(r, rest[:len(r)])
		rest = rest[len(r):]
	}
	m.CPU.FlushTLB()
	m.snd.pcm = m.snd.pcm[:0]
	m.pen = touch{}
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
		return nil, errors.New("not a Pixter state")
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
		return nil, errors.New("not a Pixter state")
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

// Flash is the save chip's contents (the console keeps it).
func (m *Color) Flash() []byte { return m.xbus.flash }

// SetFlash loads the save chip.
func (m *Color) SetFlash(b []byte) {
	copy(m.xbus.flash, b)
	m.xbus.Dirty = false
}

// FlashDirty reports writes since the last call.
func (m *Color) FlashDirty() bool {
	d := m.xbus.Dirty
	m.xbus.Dirty = false
	return d
}

// RunFrame runs a 60th of a second.
func (m *Color) RunFrame() { m.Run(InsnHz / 60) }

var classicCodec = &snap.Codec{
	Transient: map[string]bool{"CPU.cpuExtra": true},
	Skip: map[string]bool{
		// the NES's 6502 switches, and where Run stops, added after the layout was pinned
		"CPU.NoDecimal": true, "CPU.NMILate": true, "CPU.TwoWrites": true, "CPU.end": true,
		"Classic.rom": true, "Classic.cart": true, "Classic.cart1": true,
		"melodyChip.tunes": true, "clSound.pcm": true, "i2cEEPROM.Mem": true, "i2cEEPROM.Dirty": true, "clFlash.Mem": true, "clFlash.Dirty": true,
	},
}

// CaptureState copies the console (which must not be running).
func (m *Classic) CaptureState() *State {
	st := &State{sig: classicCodec.Signature(m) ^ 1, ThumbW: ClassicScreen, ThumbH: ClassicScreen,
		Thumb: make([]byte, ClassicScreen*ClassicScreen*4)}
	m.Frame(st.Thumb)
	st.blob = classicCodec.Encode(make([]byte, 0, 1<<16), m)
	return st
}

// RestoreState puts a captured state into the console.
func (m *Classic) RestoreState(st *State) error {
	if st.sig != classicCodec.Signature(m)^1 {
		return errors.New("this state was saved by a different version of Hopper, or for another Pixter")
	}
	if _, err := classicCodec.Decode(st.blob, m); err != nil {
		return err
	}
	m.CPU.SetBus(m)
	m.snd.pcm = m.snd.pcm[:0]
	m.pen = touch{}
	return nil
}

// SetEEPROM loads the save EEPROM.
func (m *Classic) SetEEPROM(b []byte) {
	copy(m.ee.Mem[:], b)
	m.ee.Dirty = false
}

// RunFrame runs a 60th of a second.
func (m *Classic) RunFrame() { m.Run(ClassicOsc / 60) }

var multiCodec = &snap.Codec{
	Transient: map[string]bool{"CPU.cpuExtra": true},
	Skip: map[string]bool{
		"Multi.ram": true, "Multi.cart": true, "Multi.Insns": true, "Multi.pcm": true,
		"xbus.flash": true, "xbus.Dirty": true,
		"CPU.Ram": true, "CPU.tlbR": true, "CPU.tlbW": true, "CPU.tlbX": true, "CPU.V5": true, "CPU.V6": true, "CPU.BE": true,
	},
	SkipTypes: map[string]bool{"pixter.Multi": true},
}

// CaptureState copies the console (which must not be running).
func (m *Multi) CaptureState() *State {
	st := &State{sig: multiCodec.Signature(m) ^ 2, ThumbW: MultiScreenW, ThumbH: MultiScreenH,
		Thumb: make([]byte, MultiScreenW*MultiScreenH*4)}
	m.Frame(st.Thumb)
	st.blob = multiCodec.Encode(make([]byte, 0, 1<<20), m)
	st.blob = append(st.blob, m.ram[mOffSDRAM:mOffEnd]...)
	return st
}

// RestoreState puts a captured state into the console.
func (m *Multi) RestoreState(st *State) error {
	if st.sig != multiCodec.Signature(m)^2 {
		return errors.New("this state was saved by a different version of Hopper, or for another Pixter")
	}
	rest, err := multiCodec.Decode(st.blob, m)
	if err != nil {
		return err
	}
	if len(rest) != mOffEnd-mOffSDRAM {
		return errors.New("this state is damaged")
	}
	copy(m.ram[mOffSDRAM:], rest)
	m.CPU.FlushTLB()
	m.pcm = m.pcm[:0]
	m.pen = touch{}
	return nil
}
