package vflash

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"

	"leapemu/core/snap"
)

// Save states hold the whole console except the boot ROM and the disc.

var stateCodec = &snap.Codec{
	Transient: map[string]bool{"CPU.cpuExtra": true, "gpu.g3": true},
	Skip: map[string]bool{
		"Machine.ram": true, "Machine.rom": true, "Machine.disc": true,
		"CPU.Ram": true, "CPU.tlbR": true, "CPU.tlbW": true, "CPU.tlbX": true, "CPU.V5": true, "CPU.V6": true, "CPU.BE": true,
		"gpu.ram": true, "spu.out": true,
	},
	SkipTypes: map[string]bool{"vflash.Machine": true}, // the CPU's bus
}

const stateMagic = "HOPVFL01"

// State is a captured V.Flash.
type State struct {
	Meta   []byte
	ThumbW int
	ThumbH int
	Thumb  []byte // RGBA
	sig    uint64
	blob   []byte
}

// CaptureState copies the console (which must not be running).
func (m *Machine) CaptureState() *State {
	st := &State{sig: stateCodec.Signature(m), ThumbW: ScreenW, ThumbH: ScreenH, Thumb: make([]byte, ScreenW*ScreenH*4)}
	m.Screen(st.Thumb)
	st.blob = stateCodec.Encode(make([]byte, 0, 1<<20), m)
	st.blob = append(st.blob, m.ram...)
	return st
}

// RestoreState puts a captured state into the console.
func (m *Machine) RestoreState(st *State) error {
	if st.sig != stateCodec.Signature(m) {
		return errors.New("this state was saved by a different version of Hopper")
	}
	rest, err := stateCodec.Decode(st.blob, m)
	if err != nil {
		return err
	}
	if len(rest) != len(m.ram) {
		return errors.New("this state is damaged")
	}
	copy(m.ram, rest)
	m.CPU.FlushTLB()
	m.gpu.ram = m.ram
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
		return nil, errors.New("not a V.Flash state")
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
	z, _ := gzip.NewWriterLevel(bw, gzip.BestSpeed)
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
		return nil, errors.New("not a V.Flash state")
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
	if st.blob, err = getBytes(z, 96<<20); err != nil {
		return nil, err
	}
	return st, nil
}
