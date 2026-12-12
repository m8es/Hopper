package gpl32900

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
// memory as its non-empty 4 KiB pages. What the console has written to its
// built-in memory goes with the eMMC (the disk's overlay); the dump under
// it and the cartridge are not stored: the same ones must be attached to
// load a snapshot (the cartridge with InsertCartridge afterwards).

var stateCodec = &snap.Codec{
	Skip: map[string]bool{
		"Machine.RAM": true, "Machine.seen": true, "Machine.Disk": true,
		"Machine.traceLast": true, "Machine.traceRep": true, "Machine.traceN": true, "Machine.tracePoll": true,
		"Machine.TraceLo": true, "Machine.TraceHi": true, "Machine.InitExtra": true,
		"CPU.Ram": true, "CPU.tlbR": true, "CPU.tlbW": true, "CPU.tlbX": true, "CPU.BE": true,
		"nandc.chips": true, "i2c.devs": true, "ovg.Log": true, "spu.out": true, "Machine.delaySkipped": true, "Machine.runs": true, "ppu.w": true, "ppu.h": true, "Machine.gsensor": true, "Machine.Camera": true, "Machine.camPix": true, "Machine.camCell": true,
	},
	SkipTypes: map[string]bool{"gpl32900.Machine": true},
	// the translator and other things of the CPU's that are not the
	// console's state: without this the layout changed with core/arm
	Transient: map[string]bool{"CPU.cpuExtra": true, "Machine.rend": true},
}

const stateMagic = "HOPIT2S1"

// LooseStates loads states whatever their layout signature, for developing:
// fine while fields are only added and skipped.
var LooseStates bool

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
	for p := 0; p*4096 < len(m.RAM); p++ {
		pg := m.RAM[p*4096 : p*4096+4096]
		if bytes.Equal(pg, zero[:]) {
			continue
		}
		binary.LittleEndian.PutUint32(u[:4], uint32(p))
		bw.Write(u[:4])
		bw.Write(pg)
	}
	binary.LittleEndian.PutUint32(u[:4], 0xffffffff)
	bw.Write(u[:4])
	if err := bw.Flush(); err != nil {
		return err
	}
	return zw.Close()
}

// LoadState puts the machine back as SaveState found it. The machine must
// be set up from the same dump (New and LoadFromDisk) and not running.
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
		return errors.New("not an InnoTab state")
	}
	if binary.LittleEndian.Uint64(hdr[8:]) != stateCodec.Signature(m) && !LooseStates {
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
	clear(m.RAM)
	for {
		var p [4]byte
		if _, err := io.ReadFull(br, p[:]); err != nil {
			return err
		}
		pg := binary.LittleEndian.Uint32(p[:])
		if pg == 0xffffffff {
			break
		}
		if int(pg+1)*4096 > len(m.RAM) {
			return errors.New("damaged state")
		}
		if _, err := io.ReadFull(br, m.RAM[pg*4096:pg*4096+4096]); err != nil {
			return err
		}
	}
	m.CPU.FlushTLB()
	m.audioAt = m.NowNS // the sound carries on from here, not from boot
	m.audio = m.audio[:0]
	m.spu.out = m.spu.out[:0]
	m.CPU.OnUndef = m.delayTrapped
	return nil
}
