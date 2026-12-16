package gpl16250

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"

	"leapemu/core/snap"
)

// Save states hold everything in the machine except the ROMs. The NAND is
// stored as the pages that differ from the pristine firmware image the
// caller supplies (the owner's flash usually differs in a handful of pages).

var stateCodec = &snap.Codec{
	Transient: map[string]bool{"Bus.irq": true, "Bus.TV": true, "NAND.Small": true, "Bus.spiRx": true, "Bus.writes": true, "Bus.mmioReads": true, "Bus.aim": true, "Machine.wait": true, "Audio.mix": true, "Audio.fade": true},
	Skip: map[string]bool{
		"Bus.CartMem": true, "Bus.BoardROM": true, "Bus.InternalROM": true,
		"NAND.Bytes": true, "NAND.Dirty": true, "SPINor.Bytes": true,
		"CPU.bus": true, "CPU.Fault": true, "CPU.LenientALU": true, "Audio.Out": true,
	},
}

const stateMagic = "HOPMGO01"

// State is a captured machine, or just its description when read with
// headerOnly.
type State struct {
	Meta   []byte
	ThumbW int
	ThumbH int
	Thumb  []byte // RGBA
	sig    uint64
	blob   []byte
	nand   []byte // page numbers (uint32) and contents of changed pages
}

// Signature identifies the machine layout; states only load into the same.
func Signature(m *Machine) uint64 { return stateCodec.Signature(m) }

// CaptureState copies the machine. pristine is the firmware's NAND image
// (nil for the MobiGo 1). The machine must not be running.
func (m *Machine) CaptureState(pristine []byte) *State {
	st := &State{sig: stateCodec.Signature(m), ThumbW: W, ThumbH: H}
	st.Thumb = make([]byte, W*H*4)
	for i, v := range m.Video.Pixels {
		st.Thumb[4*i], st.Thumb[4*i+1], st.Thumb[4*i+2], st.Thumb[4*i+3] = byte(v>>16), byte(v>>8), byte(v), 255
	}
	st.blob = stateCodec.Encode(make([]byte, 0, 16<<20), m)
	cur := m.Bus.NAND.Bytes
	for p := 0; p*nandPageBytes < len(cur); p++ {
		a, e := p*nandPageBytes, (p+1)*nandPageBytes
		if e > len(cur) {
			e = len(cur)
		}
		if a < len(pristine) && e <= len(pristine) && bytes.Equal(cur[a:e], pristine[a:e]) {
			continue
		}
		st.nand = binary.LittleEndian.AppendUint32(st.nand, uint32(p))
		st.nand = append(st.nand, cur[a:e]...)
	}
	return st
}

// RestoreState puts a captured state into the machine. The NAND is rebuilt
// from pristine plus the state's changed pages.
func (m *Machine) RestoreState(st *State, pristine []byte) error {
	if st.sig != stateCodec.Signature(m) {
		return errors.New("this state was saved by a different version of the emulator")
	}
	if st.blob == nil {
		return errors.New("the state file holds no machine")
	}
	if err := m.RestoreCore(st.blob); err != nil {
		return err
	}
	b := m.Bus
	nand := b.NAND.Bytes
	if len(nand) != 0 {
		copy(nand, pristine)
		for r := st.nand; len(r) >= 4+nandPageBytes; r = r[4+nandPageBytes:] {
			p := int(binary.LittleEndian.Uint32(r))
			if a := p * nandPageBytes; a+nandPageBytes <= len(nand) {
				copy(nand[a:], r[4:4+nandPageBytes])
			}
		}
		b.NAND.Dirty = true
	}
	return nil
}

// CaptureCore appends the machine without its flash contents to dst: enough
// to return to this moment as long as the flash has not been written since.
func (m *Machine) CaptureCore(dst []byte) []byte { return stateCodec.Encode(dst, m) }

// RestoreCore puts back what CaptureCore captured. The flash, the ROMs and
// the cartridge stay as they are; nothing is held or touched afterwards.
func (m *Machine) RestoreCore(blob []byte) error {
	b := m.Bus
	cart, board, rom, nand, spi := b.CartMem, b.BoardROM, b.InternalROM, b.NAND.Bytes, b.SPI.Bytes
	if _, err := stateCodec.Decode(blob, m); err != nil {
		return err
	}
	b = m.Bus
	b.CartMem, b.BoardROM, b.InternalROM, b.NAND.Bytes, b.SPI.Bytes = cart, board, rom, nand, spi
	m.CPU.bus = b
	b.irq.ok, b.irq.csOK, b.irq.codeOK = false, false, false
	b.MatrixPressed = [6]uint16{}
	b.TouchPressed = false
	b.Accel.SetDirection(-1, false)
	b.cartDirty = true
	return nil
}

// WriteTo writes the state, compressed.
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
	put(st.nand)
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
		return nil, errors.New("not a MobiGo save state")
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
	if headerOnly {
		return st, nil
	}
	if st.blob, err = get(256 << 20); err != nil {
		return nil, err
	}
	if st.nand, err = get(256 << 20); err != nil {
		return nil, err
	}
	return st, nil
}
