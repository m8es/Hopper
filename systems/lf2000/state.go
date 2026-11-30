package lf2000

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"

	"leapemu/core/snap"
)

// Save states: the whole machine (processor, memory, every device model, the
// flash chip's contents and the 3D renderer) captured at one instant.

var stateCodec = &snap.Codec{
	Skip: map[string]bool{
		"Machine.RAM": true, "Machine.seen": true, "Machine.HideLayer": true, // memory is stored separately, page by page
		"CPU.Ram": true, "CPU.tlbR": true, "CPU.tlbW": true, "CPU.tlbX": true, // translation caches are rebuilt
		"NAND.data":     true, // flash pages are stored separately
		"i2c.devs":      true, // wiring; i2c.cur is carried as Machine.i2cCur
		"i2c.cur":       true,
		"GL.vs":         true,
		"GL.fronts":     true,
		"GL.NoFastPath": true,
		"CPU.V5":        true,
	},
	SkipTypes: map[string]bool{"lf2000.Machine": true},
}

// State is a captured machine. Capturing is quick; writing it out can be
// done later from another thread.
type State struct {
	Meta     []byte // caller's description (not interpreted here)
	ThumbW   int
	ThumbH   int
	Thumb    []byte // RGBA picture of the screen
	HasCart  bool
	sig      uint64
	blob     []byte
	ramIdx   []uint32
	ramData  []byte
	flash    *NAND
	pageFull int
}

const stateMagic = "LPSTATE2"

// CaptureState copies the machine's state. The machine must not be running.
func (m *Machine) CaptureState() *State {
	for i := range m.i2cs {
		m.i2cCur[i] = -1
		for addr, d := range m.i2cs[i].devs {
			if d == m.i2cs[i].cur {
				m.i2cCur[i] = int16(addr)
			}
		}
	}
	st := &State{sig: stateCodec.Signature(m), HasCart: m.Cart != nil}
	m.GL.BeforeSave()
	st.blob = stateCodec.Encode(make([]byte, 0, 4<<20), m)
	m.GL.AfterSave()
	// Memory: only pages that hold something.
	for p := 0; p < len(m.RAM)/4096; p++ {
		pg := m.RAM[p*4096 : p*4096+4096]
		zero := true
		for i := 0; i < 4096; i += 8 {
			if binary.LittleEndian.Uint64(pg[i:]) != 0 {
				zero = false
				break
			}
		}
		if !zero {
			st.ramIdx = append(st.ramIdx, uint32(p))
			st.ramData = append(st.ramData, pg...)
		}
	}
	st.flash = m.Flash.Snapshot()
	st.pageFull = m.Flash.full()
	st.ThumbW, st.ThumbH = m.ScreenSize()
	st.Thumb = make([]byte, st.ThumbW*st.ThumbH*4)
	m.Render(st.Thumb, st.ThumbW, st.ThumbH)
	return st
}

// RestoreState puts the machine into a captured state. If the state has a
// cartridge, the same cartridge must already be in the slot.
func (m *Machine) RestoreState(st *State) error {
	if st.sig != stateCodec.Signature(m) {
		return errors.New("this state was saved by a different version of the emulator")
	}
	if st.HasCart != (m.Cart != nil) {
		return errors.New("the cartridge slot does not match the state")
	}
	if st.pageFull != m.Flash.full() {
		return errors.New("the state is for a different storage chip")
	}
	if _, err := stateCodec.Decode(st.blob, m); err != nil {
		return err
	}
	for i := range m.RAM {
		m.RAM[i] = 0
	}
	for i, p := range st.ramIdx {
		if int(p)*4096+4096 <= len(m.RAM) {
			copy(m.RAM[int(p)*4096:], st.ramData[i*4096:i*4096+4096])
		}
	}
	m.Flash.data = st.flash.Snapshot().data
	m.Flash.Dirty = true
	for i := range m.i2cs {
		m.i2cs[i].cur = nil
		if a := m.i2cCur[i]; a >= 0 {
			m.i2cs[i].cur = m.i2cs[i].devs[byte(a)]
		}
	}
	m.CPU.FlushTLB()
	m.GL.AfterRestore()
	// Nothing is being pressed or touched at the moment a state is loaded.
	for b := Button(0); b < btnCount; b++ {
		m.SetButton(b, false)
	}
	m.touchDown = false
	m.shakeTo = 0
	return nil
}

// WriteTo writes the state as a compressed stream.
func (st *State) WriteTo(dst io.Writer) (int64, error) {
	zw, _ := gzip.NewWriterLevel(dst, gzip.BestSpeed)
	w := bufio.NewWriterSize(zw, 1<<20)
	u32 := func(v uint32) { binary.Write(w, binary.LittleEndian, v) }
	u64 := func(v uint64) { binary.Write(w, binary.LittleEndian, v) }
	w.WriteString(stateMagic)
	u32(uint32(len(st.Meta)))
	w.Write(st.Meta)
	u32(uint32(st.ThumbW))
	u32(uint32(st.ThumbH))
	w.Write(st.Thumb)
	if st.HasCart {
		u32(1)
	} else {
		u32(0)
	}
	u64(st.sig)
	u64(uint64(len(st.blob)))
	w.Write(st.blob)
	u32(uint32(len(st.ramIdx)))
	for i, p := range st.ramIdx {
		u32(p)
		w.Write(st.ramData[i*4096 : i*4096+4096])
	}
	u32(uint32(st.pageFull))
	u32(uint32(len(st.flash.data)))
	for p, d := range st.flash.data {
		u32(p)
		w.Write(d)
	}
	if err := w.Flush(); err != nil {
		return 0, err
	}
	return 0, zw.Close()
}

// ReadState reads a state. With headerOnly it stops after the description
// and picture, which is quick.
func ReadState(src io.Reader, headerOnly bool) (*State, error) {
	zr, err := gzip.NewReader(src)
	if err != nil {
		return nil, errors.New("not a save state file")
	}
	r := bufio.NewReaderSize(zr, 1<<20)
	bad := errors.New("the save state file is damaged")
	u32 := func() uint32 {
		var b [4]byte
		if _, e := io.ReadFull(r, b[:]); e != nil && err == nil {
			err = bad
		}
		return binary.LittleEndian.Uint32(b[:])
	}
	u64 := func() uint64 {
		var b [8]byte
		if _, e := io.ReadFull(r, b[:]); e != nil && err == nil {
			err = bad
		}
		return binary.LittleEndian.Uint64(b[:])
	}
	bytesN := func(n uint64, limit uint64) []byte {
		if err != nil || n > limit {
			err = bad
			return nil
		}
		b := make([]byte, n)
		if _, e := io.ReadFull(r, b); e != nil {
			err = bad
		}
		return b
	}
	magic := bytesN(uint64(len(stateMagic)), 16)
	if err != nil || string(magic) != stateMagic {
		return nil, errors.New("not a save state file, or one from another version of the emulator")
	}
	st := &State{}
	st.Meta = bytesN(uint64(u32()), 1<<20)
	st.ThumbW, st.ThumbH = int(u32()), int(u32())
	st.Thumb = bytesN(uint64(st.ThumbW)*uint64(st.ThumbH)*4, 64<<20)
	st.HasCart = u32() != 0
	if err != nil || headerOnly {
		return st, err
	}
	st.sig = u64()
	st.blob = bytesN(u64(), 256<<20)
	n := u32()
	if err != nil || n > RAMSize/4096 {
		return nil, bad
	}
	st.ramIdx = make([]uint32, n)
	st.ramData = make([]byte, int(n)*4096)
	for i := range st.ramIdx {
		st.ramIdx[i] = u32()
		if _, e := io.ReadFull(r, st.ramData[i*4096:i*4096+4096]); e != nil {
			return nil, bad
		}
	}
	st.pageFull = int(u32())
	n = u32()
	if err != nil || st.pageFull <= 0 || st.pageFull > 1<<16 || n > 1<<20 {
		return nil, bad
	}
	st.flash = &NAND{data: make(map[uint32][]byte, n)}
	for i := uint32(0); i < n; i++ {
		p := u32()
		d := make([]byte, st.pageFull)
		if _, e := io.ReadFull(r, d); e != nil {
			return nil, bad
		}
		st.flash.data[p] = d
	}
	// Reading to the end makes the decompressor verify its checksum.
	if _, e := r.ReadByte(); e != io.EOF || err != nil {
		return nil, bad
	}
	return st, nil
}
