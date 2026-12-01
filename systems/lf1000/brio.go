package lf1000

import (
	"bytes"
	"encoding/binary"
	"errors"

	"leapemu/systems/lf2000"
)

// The Brio partition (flash 0x2200000 to the end) is UBI with a single
// volume, "ubi_Brio", whose contents are the FAT16 file system the system
// mounts on /Didj (LeapFrog's Brio libraries, the menu, downloaded games).
// BrioVolume reads that file system out of the flash and writes changed
// parts back in place, so files can be replaced before the system starts.

const (
	brioStart = 0x2200000
	pebSize   = 0x20000
	ubiHdr    = 2048 // data offset of every eraseblock (EC 0, VID 512)
)

type BrioVolume struct {
	n       *lf2000.NAND
	peb     []int // LEB -> PEB (-1 = unmapped)
	lebSize int
	FS      []byte // the volume's contents
	orig    []byte
}

// OpenBrio reads volume 0 of the Brio partition.
func OpenBrio(n *lf2000.NAND) (*BrioVolume, error) {
	ps := n.PageSize
	if ps != 2048 {
		return nil, errors.New("unexpected flash page size")
	}
	ppb := pebSize / ps
	v := &BrioVolume{n: n, lebSize: pebSize - ubiHdr}
	type hit struct {
		peb int
		sq  uint64
	}
	lebs := map[int]hit{}
	maxLEB := -1
	for peb := brioStart / pebSize; peb < n.Pages/ppb; peb++ {
		ec := n.PageData(uint32(peb * ppb))
		if ec == nil || string(ec[:4]) != "UBI#" {
			continue
		}
		vid := ec[512:]
		if string(vid[:4]) != "UBI!" || binary.BigEndian.Uint32(vid[8:]) != 0 {
			continue
		}
		lnum := int(binary.BigEndian.Uint32(vid[12:]))
		sq := binary.BigEndian.Uint64(vid[40:])
		if h, ok := lebs[lnum]; !ok || sq > h.sq {
			lebs[lnum] = hit{peb, sq}
		}
		maxLEB = max(maxLEB, lnum)
	}
	if maxLEB < 0 {
		return nil, errors.New("no Brio volume in the flash")
	}
	v.peb = make([]int, maxLEB+1)
	v.FS = make([]byte, (maxLEB+1)*v.lebSize)
	for i := range v.peb {
		v.peb[i] = -1
	}
	for l, h := range lebs {
		v.peb[l] = h.peb
		for p := 1; p < ppb; p++ {
			if d := n.PageData(uint32(h.peb*ppb + p)); d != nil {
				copy(v.FS[l*v.lebSize+(p-1)*ps:], d[:ps])
			} else {
				fill(v.FS[l*v.lebSize+(p-1)*ps:l*v.lebSize+p*ps], 0xff)
			}
		}
	}
	for l, p := range v.peb {
		if p < 0 {
			fill(v.FS[l*v.lebSize:(l+1)*v.lebSize], 0xff)
		}
	}
	v.orig = append([]byte(nil), v.FS...)
	return v, nil
}

func fill(b []byte, x byte) {
	for i := range b {
		b[i] = x
	}
}

// Commit writes the pages of FS that changed back to the flash. Every
// changed page must lie in a mapped eraseblock (true for edits made in
// place, see fatfs.Image.Overwrite). The volume is dynamic, so the UBI
// headers do not change.
func (v *BrioVolume) Commit() error {
	ps := v.n.PageSize
	ppb := pebSize / ps
	for off := 0; off < len(v.FS); off += ps {
		if bytes.Equal(v.FS[off:off+ps], v.orig[off:off+ps]) {
			continue
		}
		l := off / v.lebSize
		if v.peb[l] < 0 {
			return errors.New("a change falls in an unused part of the Brio volume")
		}
		page := uint32(v.peb[l]*ppb + 1 + (off%v.lebSize)/ps)
		d := make([]byte, ps+v.n.OOBSize)
		fill(d, 0xff)
		copy(d, v.FS[off:off+ps])
		for c := 0; c < ps/256; c++ {
			e := lf2000.SoftECC(d[c*256:])
			copy(d[ps+40+c*3:], e[:])
		}
		v.n.SetPage(page, d)
		copy(v.orig[off:off+ps], v.FS[off:off+ps])
	}
	return nil
}
