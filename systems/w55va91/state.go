package w55va91

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"

	"leapemu/core/snap"
)

// Save states hold the processor, every device, the memory (its non-empty
// 4 KiB pages) and the SD card as the 64 KiB pieces that differ from the
// update card the console was started from. The cartridge is not stored:
// the same cartridge must be in the slot to load a state.

var stateCodec = &snap.Codec{
	Skip: map[string]bool{
		"Machine.RAM": true, "Machine.seen": true, "Machine.uniqueKey": true,
		"CPU.Ram": true, "CPU.tlbR": true, "CPU.tlbW": true, "CPU.tlbX": true, "CPU.V5": true, "CPU.V6": true, "CPU.BE": true,
		"sdCard.Image": true, "sdCard.dirty": true,
		"nandPort.cart": true,
		"apu.Out":       true,
	},
	SkipTypes: map[string]bool{"w55va91.Machine": true},
	Transient: map[string]bool{"CPU.cpuExtra": true, "apu.spare": true},
}

const (
	stateMagic = "HOPVRD01"
	chunk      = 1 << SDChunkBits
)

// State is a captured V.Reader.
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
	card    []byte // chunk numbers (uint32) and contents of changed chunks
}

// CaptureState copies the machine. pristine is the update card image the
// console started from. The machine must not be running.
func (m *Machine) CaptureState(pristine []byte) *State {
	st := &State{sig: stateCodec.Signature(m), ThumbW: Panel.W, ThumbH: Panel.H, HasCart: m.CartridgeIn()}
	px := make([]uint32, Panel.W*Panel.H)
	st.Thumb = make([]byte, Panel.W*Panel.H*4)
	m.Screen(px)
	for i, v := range px {
		st.Thumb[4*i], st.Thumb[4*i+1], st.Thumb[4*i+2], st.Thumb[4*i+3] = byte(v>>16), byte(v>>8), byte(v), 255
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
	img := m.fmi.card.Image
	for c := 0; c*chunk < len(img); c++ {
		a, e := c*chunk, min((c+1)*chunk, len(img))
		if e <= len(pristine) && bytes.Equal(img[a:e], pristine[a:e]) {
			continue
		}
		st.card = binary.LittleEndian.AppendUint32(st.card, uint32(c))
		st.card = append(st.card, img[a:e]...)
	}
	return st
}

// RestoreState puts a captured state into the machine. The SD card is
// rebuilt from pristine plus the state's pieces, in place; the pieces that
// change are reported by TakeSDChanges, so the console's copy can follow.
func (m *Machine) RestoreState(st *State, pristine []byte) error {
	if st.sig != stateCodec.Signature(m) {
		return errors.New("this state was saved by a different version of Hopper")
	}
	if st.HasCart != m.CartridgeIn() {
		if st.HasCart {
			return errors.New("this state was saved with a cartridge in; put it in first")
		}
		return errors.New("this state was saved with no cartridge in; take it out first")
	}
	img := m.fmi.card.Image
	if len(img) != len(pristine) {
		return errors.New("this state belongs to a different update card")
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
	want := map[int][]byte{}
	for r := st.card; len(r) >= 4; {
		c := int(binary.LittleEndian.Uint32(r))
		n := min(chunk, len(r)-4)
		if a := c * chunk; a+n <= len(img) {
			want[c] = r[4 : 4+n]
		}
		r = r[4+n:]
	}
	card := &m.fmi.card
	if card.dirty == nil {
		card.dirty = map[int]bool{}
	}
	for c := 0; c*chunk < len(img); c++ {
		a, e := c*chunk, min((c+1)*chunk, len(img))
		src := pristine[a:e]
		if w, ok := want[c]; ok {
			src = w
		}
		if !bytes.Equal(img[a:e], src) {
			copy(img[a:e], src)
			card.dirty[c] = true
		}
	}
	m.CPU.FlushTLB()
	// nothing is held or touched at the moment a state is loaded
	m.gpio.keys = [KeyRows]uint32{}
	m.gpio.power = false
	m.adc.pen = false
	m.apu.Out = nil
	m.apu.last = m.NowNS
	// states saved before 0.19.0 hold periods worked out at the old,
	// wrong timer clock
	for i := range m.tim.t {
		m.tim.t[i].rate()
	}
	m.aic.update()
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
	put(st.card)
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
		return nil, errors.New("not a V.Reader save state")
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
	if st.ramData, err = get(RAMSize); err != nil {
		return nil, err
	}
	if st.card, err = get(1 << 30); err != nil {
		return nil, err
	}
	if len(st.ramData) != 4096*len(st.ramIdx) {
		return nil, bad
	}
	return st, nil
}
