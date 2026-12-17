package lf1000

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"

	"leapemu/core/snap"
	"leapemu/systems/lf2000"
)

// Save states: the machine by reflection (core/snap), memory as its non-empty
// 4 KiB pages, and the flash as the pages that differ from a base (the
// console's flash as Hopper first prepared it from the dump). The cartridge
// is not stored: the same one must be in the slot to load a state.

var stateCodec = &snap.Codec{
	Skip: map[string]bool{
		"Machine.RAM": true, "Machine.seen": true, "Machine.Flash": true, "Machine.Cart": true,
		"CPU.Ram": true, "CPU.tlbR": true, "CPU.tlbW": true, "CPU.tlbX": true, "CPU.V5": true, "CPU.V6": true, "CPU.BE": true,
		"GL.vs": true, "GL.fronts": true, "GL.NoFastPath": true,
	},
	SkipTypes: map[string]bool{"lf1000.Machine": true},
	Transient: map[string]bool{"CPU.cpuExtra": true, "GL.scratch": true, "GL.nrm": true, "GL.aq": true, "Machine.MachID": true, "Machine.ECart": true, "Machine.i2c": true, "Machine.rtcOff": true},
}

const stateMagic = "HOPDIDJ1"

// State is a captured Didj.
type State struct {
	Meta    []byte
	ThumbW  int
	ThumbH  int
	Thumb   []byte // RGBA
	HasCart bool
	sig     uint64
	blob    []byte
	ramIdx  []uint32
	ramData []byte
	flash   []byte // page numbers (uint32) and contents of changed pages
}

// CaptureState copies the machine; base is the flash the differences are
// taken against. The machine must not be running.
func (m *Machine) CaptureState(base *lf2000.NAND) *State {
	st := &State{sig: stateCodec.Signature(m), ThumbW: 320, ThumbH: 240, HasCart: m.Cart != nil}
	st.Thumb = make([]byte, 320*240*4)
	m.Render(st.Thumb, 320, 240)
	if m.GL != nil {
		m.GL.Flush() // a draw on the second core must be finished
	}
	st.blob = stateCodec.Encode(make([]byte, 0, 1<<20), m)
	var zero [4096]byte
	for p := 0; p*4096 < len(m.RAM); p++ {
		pg := m.RAM[p*4096 : p*4096+4096]
		if !bytes.Equal(pg, zero[:]) {
			st.ramIdx = append(st.ramIdx, uint32(p))
			st.ramData = append(st.ramData, pg...)
		}
	}
	full := m.Flash.PageSize + m.Flash.OOBSize
	blank := bytes.Repeat([]byte{0xff}, full)
	for p := 0; p < m.Flash.Pages; p++ {
		cur, was := m.Flash.PageData(uint32(p)), base.PageData(uint32(p))
		if len(cur) > 0 && len(was) > 0 && &cur[0] == &was[0] || bytes.Equal(cur, was) {
			continue
		}
		if cur == nil {
			cur = blank
		}
		st.flash = binary.LittleEndian.AppendUint32(st.flash, uint32(p))
		st.flash = append(st.flash, cur...)
	}
	return st
}

// RestoreState puts a captured state into the machine; its flash becomes
// base plus the state's pages.
func (m *Machine) RestoreState(st *State, base *lf2000.NAND) error {
	if st.sig != stateCodec.Signature(m) {
		return errors.New("this state was saved by a different version of Hopper")
	}
	if st.HasCart != (m.Cart != nil) {
		if st.HasCart {
			return errors.New("this state was saved with a cartridge in; put it in first")
		}
		return errors.New("this state was saved with no cartridge in; take it out first")
	}
	full := m.Flash.PageSize + m.Flash.OOBSize
	want := map[uint32][]byte{}
	for r := st.flash; len(r) >= 4+full; r = r[4+full:] {
		want[binary.LittleEndian.Uint32(r)] = r[4 : 4+full]
	}
	if m.GL != nil {
		m.GL.Flush()
	}
	if _, err := stateCodec.Decode(st.blob, m); err != nil {
		return err
	}
	clear(m.RAM)
	for i, p := range st.ramIdx {
		if int(p)*4096+4096 <= len(m.RAM) {
			copy(m.RAM[int(p)*4096:], st.ramData[i*4096:i*4096+4096])
		}
	}
	for p := 0; p < m.Flash.Pages; p++ {
		d, ok := want[uint32(p)]
		if !ok {
			d = base.PageData(uint32(p))
		} else if allFF(d) {
			d = nil
		}
		if cur := m.Flash.PageData(uint32(p)); !bytes.Equal(cur, d) {
			m.Flash.SetPage(uint32(p), d)
		}
	}
	m.CPU.FlushTLB()
	m.CPU.JITForget() // (translated code came from the memory as it was)
	for i := range m.GPIOIn {
		if i == buttonPort {
			m.GPIOIn[i] |= 0x3fff // nothing is held at the moment a state is loaded
		}
	}
	return nil
}

// WriteTo writes the state, compressed.
func (st *State) WriteTo(dst io.Writer) (int64, error) {
	zw, _ := gzip.NewWriterLevel(dst, gzip.BestSpeed)
	w := bufio.NewWriterSize(zw, 1<<20)
	w.WriteString(stateMagic)
	put := func(b []byte) {
		var n [4]byte
		binary.LittleEndian.PutUint32(n[:], uint32(len(b)))
		w.Write(n[:])
		w.Write(b)
	}
	put(st.Meta)
	var hdr [17]byte
	binary.LittleEndian.PutUint32(hdr[0:], uint32(st.ThumbW))
	binary.LittleEndian.PutUint32(hdr[4:], uint32(st.ThumbH))
	binary.LittleEndian.PutUint64(hdr[8:], st.sig)
	if st.HasCart {
		hdr[16] = 1
	}
	w.Write(hdr[:])
	put(st.Thumb)
	put(st.blob)
	idx := make([]byte, 4*len(st.ramIdx))
	for i, p := range st.ramIdx {
		binary.LittleEndian.PutUint32(idx[4*i:], p)
	}
	put(idx)
	put(st.ramData)
	put(st.flash)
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
	r := bufio.NewReaderSize(zr, 1<<20)
	magic := make([]byte, len(stateMagic))
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != stateMagic {
		return nil, errors.New("not a Didj save state")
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
	if st.Meta, err = get(1 << 20); err != nil {
		return nil, err
	}
	var hdr [17]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, bad
	}
	st.ThumbW = int(binary.LittleEndian.Uint32(hdr[0:]))
	st.ThumbH = int(binary.LittleEndian.Uint32(hdr[4:]))
	st.sig = binary.LittleEndian.Uint64(hdr[8:])
	st.HasCart = hdr[16] != 0
	if st.Thumb, err = get(4 << 20); err != nil {
		return nil, err
	}
	if headerOnly {
		return st, nil
	}
	if st.blob, err = get(256 << 20); err != nil {
		return nil, err
	}
	idx, err := get(1 << 20)
	if err != nil {
		return nil, err
	}
	for i := 0; i+4 <= len(idx); i += 4 {
		st.ramIdx = append(st.ramIdx, binary.LittleEndian.Uint32(idx[i:]))
	}
	if st.ramData, err = get(ExplorerRAMSize); err != nil {
		return nil, err
	}
	if st.flash, err = get(1 << 30); err != nil {
		return nil, err
	}
	if len(st.ramData) != 4096*len(st.ramIdx) {
		return nil, bad
	}
	return st, nil
}
