package gpl32900

import (
	"encoding/binary"
	"errors"
	"io"
)

// Disk is the console's built-in storage (an eMMC chip on the InnoTab 2):
// the dump read from a file, with what the console writes kept on top of
// it in 64 KB chunks.
type Disk struct {
	base io.ReaderAt
	Size int64
	over map[int64][]byte // chunk index -> contents
	// Dirty is set when something was written since it was last cleared.
	Dirty   bool
	changed map[int64]bool // chunks written since TakeChanges
}

// DiskChunk is the size of the pieces the disk's changes are kept in.
const DiskChunk = diskChunk

const diskChunk = 64 << 10

func NewDisk(r io.ReaderAt, size int64) *Disk {
	return &Disk{base: r, Size: size, over: map[int64][]byte{}, changed: map[int64]bool{}}
}

// ReadAt reads from the disk as the console sees it.
func (d *Disk) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= d.Size {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && off < d.Size {
		ci, co := off/diskChunk, off%diskChunk
		k := min(int64(len(p)-n), diskChunk-co, d.Size-off)
		if c, ok := d.over[ci]; ok {
			copy(p[n:n+int(k)], c[co:co+k])
		} else if _, err := d.base.ReadAt(p[n:n+int(k)], off); err != nil && err != io.EOF {
			return n, err
		}
		n += int(k)
		off += k
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

// WriteAt writes to the disk (into the overlay).
func (d *Disk) WriteAt(p []byte, off int64) (int, error) {
	if off < 0 || off+int64(len(p)) > d.Size {
		return 0, errors.New("write past the end of the disk")
	}
	n := 0
	for n < len(p) {
		ci, co := off/diskChunk, off%diskChunk
		k := min(int64(len(p)-n), diskChunk-co)
		c, ok := d.over[ci]
		if !ok {
			c = make([]byte, diskChunk)
			d.base.ReadAt(c[:min(diskChunk, d.Size-ci*diskChunk)], ci*diskChunk)
			d.over[ci] = c
		}
		copy(c[co:co+k], p[n:n+int(k)])
		d.changed[ci] = true
		n += int(k)
		off += k
	}
	d.Dirty = true
	return n, nil
}

// TakeChanges lists the chunks written since the last call, with a copy
// of each, and starts a new list.
func (d *Disk) TakeChanges() map[int64][]byte {
	out := make(map[int64][]byte, len(d.changed))
	for ci := range d.changed {
		out[ci] = append([]byte(nil), d.over[ci]...)
	}
	clear(d.changed)
	return out
}

// PutChunk puts saved contents in place of chunk ci (data is DiskChunk
// bytes), as the console last left it.
func (d *Disk) PutChunk(ci int64, data []byte) {
	if ci < 0 || ci*diskChunk >= d.Size || len(data) != diskChunk {
		return
	}
	d.over[ci] = append([]byte(nil), data...)
}

// Partition is an entry of the disk's MBR partition table (start and
// length in 512-byte sectors).
type Partition struct {
	Type          byte
	Start, Length uint32
}

// Partitions lists the disk's primary and logical partitions in table order.
func (d *Disk) Partitions() ([]Partition, error) {
	var out []Partition
	read := func(sec uint32) ([]Partition, error) {
		b := make([]byte, 512)
		if _, err := d.ReadAt(b, int64(sec)*512); err != nil {
			return nil, err
		}
		if b[510] != 0x55 || b[511] != 0xaa {
			return nil, errors.New("no partition table")
		}
		var ps []Partition
		for i := 0; i < 4; i++ {
			e := b[446+16*i:]
			if e[4] != 0 {
				ps = append(ps, Partition{e[4], binary.LittleEndian.Uint32(e[8:]), binary.LittleEndian.Uint32(e[12:])})
			}
		}
		return ps, nil
	}
	top, err := read(0)
	if err != nil {
		return nil, err
	}
	for _, p := range top {
		if p.Type != 5 && p.Type != 0xf {
			out = append(out, p)
			continue
		}
		ext, cur := p.Start, p.Start
		for guard := 0; guard < 64; guard++ {
			l, err := read(cur)
			if err != nil || len(l) == 0 {
				break
			}
			out = append(out, Partition{l[0].Type, cur + l[0].Start, l[0].Length})
			if len(l) < 2 {
				break
			}
			cur = ext + l[1].Start
		}
	}
	return out, nil
}

// Overlay is every chunk that differs from the dump, copied.
func (d *Disk) Overlay() map[int64][]byte {
	out := make(map[int64][]byte, len(d.over))
	for ci, c := range d.over {
		out[ci] = append([]byte(nil), c...)
	}
	return out
}

// SetOverlay makes the disk the dump with ov laid over it (as Overlay gave
// it), and marks every chunk that changed by it for TakeChanges, so the
// saved changes follow. Chunks not in ov go back to the dump's.
func (d *Disk) SetOverlay(ov map[int64][]byte) {
	for ci := range d.over {
		if _, ok := ov[ci]; !ok {
			c := make([]byte, diskChunk)
			d.base.ReadAt(c[:min(diskChunk, d.Size-ci*diskChunk)], ci*diskChunk)
			d.over[ci] = c // the dump's own contents, so the store gets them too
			d.changed[ci] = true
		}
	}
	for ci, c := range ov {
		if ci < 0 || ci*diskChunk >= d.Size || len(c) != diskChunk {
			continue
		}
		d.over[ci] = append([]byte(nil), c...)
		d.changed[ci] = true
	}
	d.Dirty = true
}
