package lf2000

import (
	"bufio"
	"bytes"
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
		"CPU.V5":        true, "CPU.V6": true, "CPU.BE": true,
	},
	SkipTypes: map[string]bool{"lf2000.Machine": true},
	// The camera (added after states were in use) is not kept: its sensor
	// settings are made again whenever a program turns it on.
	Transient: map[string]bool{"CPU.cpuExtra": true, "GL.scratch": true, "GL.nrm": true, "GL.aq": true, "Machine.CamSensor": true, "Machine.camPages": true, "Machine.Camera": true, "Machine.camPix": true, "Machine.AudioIn": true, "Machine.rtcOff": true, "Machine.pll": true},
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
	// A state written against a base holds only the flash pages that differ
	// from it; SetBase puts the two together after reading.
	needBase bool
	baseSum  uint64
	erased   []uint32
}

const (
	stateMagic      = "LPSTATE2" // the whole flash chip inside
	stateMagicDelta = "LPSTATE3" // flash as its difference from a base image
)

// pageSum is a page's part of a flash image's fingerprint. The parts are
// added up, so the order the pages come in does not matter.
func pageSum(p uint32, d []byte) uint64 {
	h := uint64(14695981039346656037) ^ uint64(p)
	h *= 1099511628211
	for len(d) >= 8 {
		h = (h ^ binary.LittleEndian.Uint64(d)) * 1099511628211
		d = d[8:]
	}
	for _, b := range d {
		h = (h ^ uint64(b)) * 1099511628211
	}
	return h ^ h>>29
}

// WriteFlash writes the state's flash contents as a storage image, to serve
// as the base of later states.
func (st *State) WriteFlash(w io.Writer) error { return st.flash.Save(w) }

// NeedsBase reports whether the state was read from a file that holds only
// the difference from a base image; SetBase must then be called before the
// state can be restored.
func (st *State) NeedsBase() bool { return st.needBase }

// SetBase completes a state read from a difference file. base is the image
// it was written against, as read by ReadFlashBase.
func (st *State) SetBase(base *NAND) error {
	if !st.needBase {
		return nil
	}
	if base.full() != st.pageFull {
		return errors.New("the base image is for a different storage chip")
	}
	var sum uint64
	for p, d := range base.data {
		sum += pageSum(p, d)
	}
	if sum != st.baseSum {
		return errors.New("the base image is not the one this state was saved against")
	}
	for _, p := range st.erased {
		delete(base.data, p)
	}
	for p, d := range st.flash.data {
		base.data[p] = d
	}
	st.flash.data, st.needBase, st.erased = base.data, false, nil
	return nil
}

// ReadFlashBase reads a base image written by WriteFlash.
func ReadFlashBase(r io.Reader) (*NAND, error) {
	n := NewNAND1G()
	if err := n.load(bufio.NewReaderSize(r, 1<<20), true); err != nil {
		return nil, err
	}
	return n, nil
}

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
	if st.needBase {
		return errors.New("the state's base image has not been read")
	}
	if st.pageFull != m.Flash.full() {
		return errors.New("the state is for a different storage chip")
	}
	m.GL.Flush()
	if _, err := stateCodec.Decode(st.blob, m); err != nil {
		return err
	}
	m.pll = nil // the registers came from the state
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
	m.CPU.JITForget() // (translated code came from the memory as it was)
	m.GL.AfterRestore()
	// Nothing is being pressed or touched at the moment a state is loaded.
	for b := Button(0); b < btnCount; b++ {
		m.SetButton(b, false)
	}
	m.touchDown = false
	m.shakeTo = 0
	return nil
}

// WriteTo writes the state as a compressed stream, the whole flash chip
// included.
func (st *State) WriteTo(dst io.Writer) (int64, error) {
	_, err := st.write(dst, nil)
	return 0, err
}

// WriteDelta writes the state with only the flash pages that differ from
// the base image read from base (as written by WriteFlash). It returns how
// many pages that was.
func (st *State) WriteDelta(dst io.Writer, base io.Reader) (int, error) {
	return st.write(dst, base)
}

func (st *State) write(dst io.Writer, base io.Reader) (int, error) {
	// Work out the difference first: it decides nothing about the header,
	// but a base that cannot be read must not leave half a file behind.
	var changed map[uint32][]byte
	var erased []uint32
	var baseSum uint64
	if base != nil {
		zr, err := gzip.NewReader(base)
		if err != nil {
			return 0, errors.New("the base image cannot be read")
		}
		br := bufio.NewReaderSize(zr, 1<<20)
		hdr := make([]byte, 16)
		if _, err := io.ReadFull(br, hdr); err != nil || string(hdr[:7]) != "LFNAND1" || int(binary.LittleEndian.Uint32(hdr[8:])) != st.pageFull {
			return 0, errors.New("the base image cannot be read")
		}
		cnt := binary.LittleEndian.Uint32(hdr[12:])
		seen := make(map[uint32]struct{}, cnt)
		changed = map[uint32][]byte{}
		buf := make([]byte, 4+st.pageFull)
		for i := uint32(0); i < cnt; i++ {
			if _, err := io.ReadFull(br, buf); err != nil {
				return 0, errors.New("the base image is damaged")
			}
			p := binary.LittleEndian.Uint32(buf)
			baseSum += pageSum(p, buf[4:])
			seen[p] = struct{}{}
			cur, ok := st.flash.data[p]
			if !ok {
				erased = append(erased, p)
			} else if !bytes.Equal(cur, buf[4:]) {
				changed[p] = cur
			}
		}
		if _, err := br.ReadByte(); err != io.EOF {
			return 0, errors.New("the base image is damaged")
		}
		for p, d := range st.flash.data {
			if _, ok := seen[p]; !ok {
				changed[p] = d
			}
		}
	}
	zw, _ := gzip.NewWriterLevel(dst, gzip.BestSpeed)
	w := bufio.NewWriterSize(zw, 1<<20)
	u32 := func(v uint32) { binary.Write(w, binary.LittleEndian, v) }
	u64 := func(v uint64) { binary.Write(w, binary.LittleEndian, v) }
	if base != nil {
		w.WriteString(stateMagicDelta)
	} else {
		w.WriteString(stateMagic)
	}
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
	pages := st.flash.data
	if base != nil {
		u64(baseSum)
		u32(uint32(len(erased)))
		for _, p := range erased {
			u32(p)
		}
		pages = changed
	}
	u32(uint32(len(pages)))
	for p, d := range pages {
		u32(p)
		w.Write(d)
	}
	if err := w.Flush(); err != nil {
		return 0, err
	}
	return len(pages), zw.Close()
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
	if err != nil || (string(magic) != stateMagic && string(magic) != stateMagicDelta) {
		return nil, errors.New("not a save state file, or one from another version of the emulator")
	}
	st := &State{needBase: string(magic) == stateMagicDelta}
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
	if st.needBase {
		st.baseSum = u64()
		ne := u32()
		if err != nil || ne > 1<<20 {
			return nil, bad
		}
		st.erased = make([]uint32, ne)
		for i := range st.erased {
			st.erased[i] = u32()
		}
	}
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
