package arcade

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"

	"leapemu/core/snap"
)

// Save states: a board's chips and memories by reflection (core/snap),
// without the ROMs, which must be the same to load one.

// Snapshotter is a Game whose whole state can be taken and put back.
type Snapshotter interface {
	// Snapshot appends the state to b. It is good for the same set and
	// the same build of Hopper.
	Snapshot(b []byte) []byte
	Restore(b []byte) error
}

var stateCodec = &snap.Codec{
	Skip: map[string]bool{
		// ROMs, and slices into them
		"model2.prog": true, "model2.data": true, "model2.cdata": true, "model2.poly": true, "model2.tex": true,
		"m2TGPBus.table": true, "m1Control.rom": true,
		"m2sound.prog": true, "m2sound.samples": true, "m1sound.prog": true, "m1pcm.rom": true,
		"model3.crom": true, "model3.bank": true, "model3.vrom": true,
		"m3sound.prog": true, "m3sound.samples": true, "m3dsb.prog": true, "m3dsb.mpeg": true,
		"pacman.rom": true, "pacman.tile": true, "pacman.sprt": true, "pacman.pal": true, "pacman.look": true, "pacman.wave": true,
		"neogeo.prog": true, "neogeo.bios": true, "neogeo.m1": true, "neogeo.sm1": true, "neogeo.sprites": true,
		"neogeo.fix": true, "neogeo.sfix": true, "neogeo.shrink": true, "neogeo.sramOld": true, "neogeo.pix": true,
		"ngCart.sma": true, "Chip.RomA": true, "Chip.RomB": true, "Chip.Rom": true,
		"cps.k": true, "cps.prog": true, "cps.code": true, "cps.zrom": true, "cps.zop": true, "cps.zraw": true,
		"cps.gfx": true, "cps.stars": true, "cps.sprites": true, "cps.pix": true,
		"galaga.rom": true, "galBus.rom": true, "MB88.rom": true, "galaga.pix": true,
		"polepos.rom": true, "polepos.prog": true, "polepos.pix": true, "polepos.nvWas": true, "ppSubBus.rom": true,
		"dkong.rom": true, "dkong.pix": true, "dk2A03.g": true,
		"williams.prog": true, "williams.bank": true, "williams.rgb": true, "wmSound.rom": true,
		"sys16.k": true, "sys16.prog": true, "sys16.zrom": true, "sys16.zop": true, "sys16.samples": true,
		"sys16.mcurom": true, "sys16.tiles": true, "sys16.sprites": true, "sys16.pages": true, "sys16.roms": true, "sys16.nvWas": true,
		"sys16.pix": true, "fd1094.key": true, "fd1094.ways": true, "fd1094.pages": true,
		// the sound chips' RAM is the sound board's; its counter too
		"scsp.ram": true, "scsp.sampleCounter": true,
		"model2.cab": true, "model2.kept": true, // the set's control panel, and what the disk holds
		// caches and finished work
		"model2.pix": true, "model2.unmapped": true, "model3.pix": true, "pacman.pix": true,
		"CPU.ifc": true, "CPU.ifMem": true, "CPU.dc": true, "CPU.gen": true,
		"real3d.fills": true, "real3d.filling": true, "real3d.nextBand": true, "real3d.depth": true,
		"real3d.polys": true, "real3d.tris": true, "real3d.was": true, "real3d.texNew": true, "real3d.layerEnd": true,
		"real3d.tex":  true, // written apart: it is large
		"m2Geo.polys": true,
	},
	// how a board is wired, set when it is made
	Transient: map[string]bool{"CPU.Code": true, "CPU.Opcode": true, "CPU.Cmpi": true, "CPU.Rte": true, "eeprom93c46.bytes": true},
	SkipTypes: map[string]bool{"arcade.model2": true, "arcade.model3": true},
}

var errState = errors.New("this state was saved by a different version of Hopper")

func encodeState(b []byte, g any) []byte {
	b = binary.LittleEndian.AppendUint64(b, stateCodec.Signature(g))
	return stateCodec.Encode(b, g)
}

func decodeState(b []byte, g any) ([]byte, error) {
	if len(b) < 8 || binary.LittleEndian.Uint64(b) != stateCodec.Signature(g) {
		return nil, errState
	}
	return stateCodec.Decode(b[8:], g)
}

func (g *model2) Snapshot(b []byte) []byte { return encodeState(b, g) }

func (g *model2) Restore(b []byte) error {
	_, err := decodeState(b, g)
	if g.snd != nil {
		g.snd.chip.ram = g.snd.ram
	}
	return err
}

func (g *pacman) Snapshot(b []byte) []byte { return encodeState(b, g) }

func (g *pacman) Restore(b []byte) error {
	_, err := decodeState(b, g)
	return err
}

func (g *galaga) Snapshot(b []byte) []byte { return encodeState(b, g) }

func (g *galaga) Restore(b []byte) error {
	_, err := decodeState(b, g)
	return err
}

func (g *polepos) Snapshot(b []byte) []byte { return encodeState(b, g) }

func (g *polepos) Restore(b []byte) error {
	_, err := decodeState(b, g)
	return err
}

func (g *dkong) Snapshot(b []byte) []byte { return encodeState(b, g) }

func (g *dkong) Restore(b []byte) error {
	_, err := decodeState(b, g)
	return err
}

func (g *williams) Snapshot(b []byte) []byte { return encodeState(b, g) }

func (g *williams) Restore(b []byte) error {
	_, err := decodeState(b, g)
	g.nvOK = false // what is kept may differ now
	return err
}

func (g *sys16) Snapshot(b []byte) []byte { return encodeState(b, g) }

func (g *sys16) Restore(b []byte) error {
	_, err := decodeState(b, g)
	g.wire()
	return err
}

func (g *neogeo) Snapshot(b []byte) []byte { return encodeState(b, g) }

func (g *neogeo) Restore(b []byte) error {
	_, err := decodeState(b, g)
	return err
}

func (g *cps) Snapshot(b []byte) []byte { return encodeState(b, g) }

func (g *cps) Restore(b []byte) error {
	_, err := decodeState(b, g)
	return err
}

func (g *model3) Snapshot(b []byte) []byte {
	g.r3d.wait()
	b = encodeState(b, g)
	if d, ok := g.snd.music.(*m3dsb1); ok { // behind an interface
		b = encodeState(b, d)
	}
	for _, v := range g.r3d.tex {
		b = append(b, byte(v), byte(v>>8))
	}
	return b
}

func (g *model3) Restore(b []byte) error {
	r := g.r3d
	r.wait()
	b, err := decodeState(b, g)
	if d, ok := g.snd.music.(*m3dsb1); ok && err == nil {
		b, err = decodeState(b, d)
	}
	g.snd.chip[0].ram, g.snd.chip[1].ram = g.snd.ram1, g.snd.ram2
	g.setBank(g.bankR) // and the processor's page cache is emptied
	r.polys, r.tris, r.layerEnd, r.texNew = r.polys[:0], r.tris[:0], [4]int{}, true
	if err != nil {
		return err
	}
	if len(b) != 2*len(r.tex) {
		return errors.New("this state is damaged")
	}
	for i := range r.tex {
		r.tex[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return nil
}

const stateMagic = "HOPARC01"

// WriteState writes the game's state for the set called name.
func WriteState(w io.Writer, name string, snapshot []byte) error {
	var h bytes.Buffer
	h.WriteString(stateMagic)
	h.WriteByte(byte(len(name)))
	h.WriteString(name)
	if _, err := w.Write(h.Bytes()); err != nil {
		return err
	}
	z, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	if _, err := z.Write(snapshot); err != nil {
		return err
	}
	return z.Close()
}

// StateSet reads the name of the set a state belongs to ("" if it is not
// an arcade state).
func StateSet(r io.Reader) string {
	h := make([]byte, len(stateMagic)+1)
	if _, err := io.ReadFull(r, h); err != nil || string(h[:len(stateMagic)]) != stateMagic {
		return ""
	}
	n := make([]byte, h[len(stateMagic)])
	if _, err := io.ReadFull(r, n); err != nil {
		return ""
	}
	return string(n)
}

// ReadState reads what WriteState wrote.
func ReadState(r io.Reader, name string) ([]byte, error) {
	switch n := StateSet(r); n {
	case name:
	case "":
		return nil, errors.New("not an arcade save state")
	default:
		return nil, errors.New("this state belongs to another game (" + n + ")")
	}
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z)
}
