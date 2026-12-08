package vflash

import (
	"errors"
	"io"
	"strings"
)

// A disc image: raw 2352-byte Mode 1 sectors (BIN of a BIN/CUE), LBA 0 at
// the first sector of the file (00:02:00).

const rawSector = 2352

// Disc is a raw disc image.
type Disc struct {
	r       io.ReaderAt
	Sectors int
	cache   [8]discSector
	next    int
}

type discSector struct {
	lba int
	ok  bool
	b   [rawSector]byte
}

// NewDisc reads a raw image of size bytes.
func NewDisc(r io.ReaderAt, size int64) (*Disc, error) {
	if size%rawSector != 0 || size < 32*rawSector {
		return nil, errors.New("not a raw (2352-byte sector) CD image")
	}
	return &Disc{r: r, Sectors: int(size / rawSector)}, nil
}

// Sector gives raw sector lba (wrapped into the disc).
func (d *Disc) Sector(lba int) []byte {
	if d.Sectors == 0 {
		return make([]byte, rawSector)
	}
	lba %= d.Sectors
	if lba < 0 {
		lba += d.Sectors
	}
	for i := range d.cache {
		if c := &d.cache[i]; c.ok && c.lba == lba {
			return c.b[:]
		}
	}
	c := &d.cache[d.next]
	d.next = (d.next + 1) % len(d.cache)
	c.lba, c.ok = lba, true
	if _, err := d.r.ReadAt(c.b[:], int64(lba)*rawSector); err != nil && err != io.EOF {
		clear(c.b[:])
	}
	return c.b[:]
}

// data gives the 2048 user bytes of sector lba.
func (d *Disc) data(lba int) []byte { return d.Sector(lba)[16 : 16+2048] }

// File finds a file by its path ("0SYSTEM/BOOT.BIN") in the disc's ISO 9660
// file system and reads it.
func (d *Disc) File(path string) ([]byte, error) {
	lba, size, err := d.Lookup(path)
	if err != nil {
		return nil, err
	}
	if size > 64<<20 {
		return nil, errors.New(path + " is too big")
	}
	out := make([]byte, 0, size)
	for left, l := size, lba; left > 0; l++ {
		n := min(left, 2048)
		out = append(out, d.data(int(l))[:n]...)
		left -= n
	}
	return out, nil
}

// Lookup finds a file in the disc's ISO 9660 file system: its first sector
// and size.
func (d *Disc) Lookup(path string) (uint32, uint32, error) {
	pvd := d.data(16)
	if pvd[0] != 1 || string(pvd[1:6]) != "CD001" {
		return 0, 0, errors.New("the disc has no ISO 9660 file system")
	}
	lba, size := le32(pvd[156+2:]), le32(pvd[156+10:])
	parts := strings.Split(strings.ToUpper(path), "/")
	for i, name := range parts {
		found := false
		for off := uint32(0); off < size && !found; off += 2048 {
			sec := d.data(int(lba + off/2048))
			for p := 0; p < 2048; {
				n := int(sec[p])
				if n == 0 {
					break
				}
				if p+n > 2048 || n < 34 {
					break
				}
				rec := sec[p : p+n]
				id := string(rec[33 : 33+int(rec[32])])
				if j := strings.IndexByte(id, ';'); j >= 0 {
					id = id[:j]
				}
				isDir := rec[25]&2 != 0
				if strings.EqualFold(id, name) && isDir == (i < len(parts)-1) {
					lba, size, found = le32(rec[2:]), le32(rec[10:]), true
					break
				}
				p += n
			}
		}
		if !found {
			return 0, 0, errors.New(path + " is not on the disc")
		}
	}
	return lba, size, nil
}

func le32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}
