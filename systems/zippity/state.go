package zippity

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"

	"leapemu/core/snap"
)

// Snapshots of the whole machine: its devices by reflection (core/snap),
// memory (RAM and SRAM) as its non-empty 4 KiB pages, and the console NAND's
// blocks that were written since the machine started. The NAND dump under
// them and the cartridge are not stored: the same ones must be in place to
// load a snapshot.

var stateCodec = &snap.Codec{
	Skip: map[string]bool{
		"Machine.RAM": true, "Machine.SRAM": true, "Machine.mem": true, "Machine.NAND": true, "Machine.Cart": true,
		"Machine.render": true, "Machine.pix": true, "Machine.pw": true, "Machine.ph": true, "Machine.Log": true,
		"Machine.nandBlocks": true, "spu.out": true,
		"CPU.Ram": true, "CPU.tlbR": true, "CPU.tlbW": true, "CPU.tlbX": true, "CPU.BE": true,
	},
	// the translator and other things of the CPU's that are not the
	// console's state (as for the other ARM consoles)
	Transient: map[string]bool{"CPU.cpuExtra": true},
}

const (
	stateMagic = "HOPZIP01"
	nandBlock  = 64 * pageSize // the console chip's erase block
)

// SaveState writes the machine to w. It must not be running.
func (m *Machine) SaveState(w io.Writer) error {
	zw := gzip.NewWriter(w)
	bw := bufio.NewWriterSize(zw, 1<<20)
	bw.WriteString(stateMagic)
	var u [8]byte
	binary.LittleEndian.PutUint64(u[:], stateCodec.Signature(m))
	bw.Write(u[:])
	blob := stateCodec.Encode(nil, m)
	binary.LittleEndian.PutUint64(u[:], uint64(len(blob)))
	bw.Write(u[:])
	bw.Write(blob)
	var zero [4096]byte
	for p := 0; p*4096 < len(m.mem); p++ {
		pg := m.mem[p*4096 : p*4096+4096]
		if bytes.Equal(pg, zero[:]) {
			continue
		}
		binary.LittleEndian.PutUint32(u[:4], uint32(p))
		bw.Write(u[:4])
		bw.Write(pg)
	}
	binary.LittleEndian.PutUint32(u[:4], 0xffffffff)
	bw.Write(u[:4])
	for b := range m.nandBlocks {
		if o := b * nandBlock; o+nandBlock <= len(m.NAND) {
			binary.LittleEndian.PutUint32(u[:4], uint32(b))
			bw.Write(u[:4])
			bw.Write(m.NAND[o : o+nandBlock])
		}
	}
	binary.LittleEndian.PutUint32(u[:4], 0xffffffff)
	bw.Write(u[:4])
	if err := bw.Flush(); err != nil {
		return err
	}
	return zw.Close()
}

// LoadState puts the machine back as SaveState found it. The machine must
// be made from the same NAND dump (and cartridge) and not running.
func (m *Machine) LoadState(r io.Reader) error {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	br := bufio.NewReaderSize(zr, 1<<20)
	var hdr [24]byte
	if _, err := io.ReadFull(br, hdr[:]); err != nil {
		return err
	}
	if string(hdr[:8]) != stateMagic {
		return errors.New("not a Zippity state")
	}
	if binary.LittleEndian.Uint64(hdr[8:]) != stateCodec.Signature(m) {
		return errors.New("the state was saved by a different version of Hopper")
	}
	n := binary.LittleEndian.Uint64(hdr[16:])
	if n > 1<<30 {
		return errors.New("damaged state")
	}
	blob := make([]byte, n)
	if _, err := io.ReadFull(br, blob); err != nil {
		return err
	}
	if _, err := stateCodec.Decode(blob, m); err != nil {
		return err
	}
	clear(m.mem)
	next := func() (uint32, error) {
		var p [4]byte
		if _, err := io.ReadFull(br, p[:]); err != nil {
			return 0, err
		}
		return binary.LittleEndian.Uint32(p[:]), nil
	}
	for {
		pg, err := next()
		if err != nil {
			return err
		}
		if pg == 0xffffffff {
			break
		}
		if int(pg+1)*4096 > len(m.mem) {
			return errors.New("damaged state")
		}
		if _, err := io.ReadFull(br, m.mem[pg*4096:pg*4096+4096]); err != nil {
			return err
		}
	}
	for {
		b, err := next()
		if err != nil {
			return err
		}
		if b == 0xffffffff {
			break
		}
		o := int(b) * nandBlock
		if o+nandBlock > len(m.NAND) {
			return errors.New("damaged state")
		}
		if _, err := io.ReadFull(br, m.NAND[o:o+nandBlock]); err != nil {
			return err
		}
		m.nandBlocks[int(b)] = true
		m.NANDDirty = true
	}
	m.CPU.FlushTLB()
	m.CPU.JITInvalidate(0, RAMSize)
	m.snd.out = nil
	return nil
}
