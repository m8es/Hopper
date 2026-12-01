package firmware

import (
	"archive/tar"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"time"
)

// Reading LeapFrog's system image (an UBI image holding one UBIFS volume, as
// LeapFrog Connect delivers it in the Firmware-Base package) into the
// rootfs.tar.gz that Hopper boots from. Read-only; written from the
// published UBI and UBIFS on-flash formats.

type ubiImage struct {
	data   []byte
	peb    int
	lebs   map[uint32]map[uint32]int // volume -> logical block -> offset of its data
	lebLen int
}

func readUBI(img []byte) (*ubiImage, error) {
	// The erase block size: the distance between erase-counter headers. A
	// flash partition read from a tablet can start with blank blocks, so the
	// headers are looked for anywhere on a 16 KiB grid.
	peb, first := 0, -1
	for off := 0; off+64 <= len(img) && off < 8<<20; off += 16 << 10 {
		if string(img[off:off+4]) != "UBI#" {
			continue
		}
		if first < 0 {
			first = off
			continue
		}
		peb = off - first
		break
	}
	if first < 0 {
		return nil, errors.New("not an UBI image")
	}
	if peb == 0 {
		return nil, errors.New("cannot tell the UBI block size")
	}
	u := &ubiImage{data: img, peb: peb, lebs: map[uint32]map[uint32]int{}}
	sq := map[[2]uint32]uint64{} // newest copy of each logical block wins
	for off := first % peb; off+peb <= len(img); off += peb {
		b := img[off : off+peb]
		if string(b[:4]) != "UBI#" {
			continue
		}
		vidOff := int(binary.BigEndian.Uint32(b[16:]))
		dataOff := int(binary.BigEndian.Uint32(b[20:]))
		if vidOff+64 > peb || dataOff >= peb || string(b[vidOff:vidOff+4]) != "UBI!" {
			continue // erased block
		}
		vid := binary.BigEndian.Uint32(b[vidOff+8:])
		lnum := binary.BigEndian.Uint32(b[vidOff+12:])
		seq := binary.BigEndian.Uint64(b[vidOff+40:])
		if u.lebs[vid] == nil {
			u.lebs[vid] = map[uint32]int{}
		}
		key := [2]uint32{vid, lnum}
		if old, ok := sq[key]; ok && old > seq {
			continue
		}
		sq[key] = seq
		u.lebs[vid][lnum] = off + dataOff
		u.lebLen = peb - dataOff
	}
	return u, nil
}

// volume returns the logical blocks of the first data volume, in order.
func (u *ubiImage) volume() ([][]byte, error) {
	var vid uint32 = 1 << 31
	for v := range u.lebs {
		if v < 0x7fffefff && v < vid {
			vid = v
		}
	}
	m := u.lebs[vid]
	if m == nil {
		return nil, errors.New("the UBI image has no data volume")
	}
	n := uint32(0)
	for l := range m {
		if l+1 > n {
			n = l + 1
		}
	}
	out := make([][]byte, n)
	for l, off := range m {
		out[l] = u.data[off : off+u.lebLen]
	}
	return out, nil
}

type ubifsNode struct {
	seq  uint64
	data []byte
}

// UBIFSToTar converts an UBI image containing a UBIFS file system into a
// gzip-compressed tar archive of its files.
func UBIFSToTar(img []byte) ([]byte, error) {
	u, err := readUBI(img)
	if err != nil {
		return nil, err
	}
	lebs, err := u.volume()
	if err != nil {
		return nil, err
	}
	inodes := map[uint64]ubifsNode{}
	type dkey struct {
		parent uint64
		name   string
	}
	dents := map[dkey]ubifsNode{}
	type bkey struct {
		ino uint64
		blk uint32
	}
	blocks := map[bkey]ubifsNode{}
	trunc := map[uint64]ubifsNode{}
	// Every node in every block; the newest (highest sequence number) wins.
	for _, b := range lebs {
		for o := 0; o+24 <= len(b); {
			if binary.LittleEndian.Uint32(b[o:]) != 0x06101831 {
				o += 8
				continue
			}
			seq := binary.LittleEndian.Uint64(b[o+8:])
			ln := int(binary.LittleEndian.Uint32(b[o+16:]))
			typ := b[o+20]
			if ln < 24 || o+ln > len(b) {
				o += 8
				continue
			}
			n := b[o : o+ln]
			switch typ {
			case 0: // inode
				if ln >= 160 {
					ino := uint64(binary.LittleEndian.Uint32(n[24:]))
					if old, ok := inodes[ino]; !ok || old.seq < seq {
						inodes[ino] = ubifsNode{seq, n}
					}
				}
			case 1: // data
				if ln >= 48 {
					ino := uint64(binary.LittleEndian.Uint32(n[24:]))
					k := bkey{ino, binary.LittleEndian.Uint32(n[28:]) & 0x1fffffff}
					if old, ok := blocks[k]; !ok || old.seq < seq {
						blocks[k] = ubifsNode{seq, n}
					}
				}
			case 2: // directory entry
				if ln >= 56 {
					nl := int(binary.LittleEndian.Uint16(n[50:]))
					if 56+nl <= ln {
						k := dkey{uint64(binary.LittleEndian.Uint32(n[24:])), string(n[56 : 56+nl])}
						if old, ok := dents[k]; !ok || old.seq < seq {
							dents[k] = ubifsNode{seq, n}
						}
					}
				}
			case 4: // truncation
				if ln >= 56 {
					ino := uint64(binary.LittleEndian.Uint32(n[24:]))
					if old, ok := trunc[ino]; !ok || old.seq < seq {
						trunc[ino] = ubifsNode{seq, n}
					}
				}
			}
			o += (ln + 7) &^ 7
		}
	}
	if _, ok := inodes[1]; !ok {
		return nil, errors.New("the file system has no root directory")
	}
	children := map[uint64][]dkey{}
	for k, d := range dents {
		if binary.LittleEndian.Uint64(d.data[40:]) == 0 {
			continue // a deletion
		}
		children[k.parent] = append(children[k.parent], k)
	}

	var raw bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&raw, gzip.BestSpeed)
	tw := tar.NewWriter(gz)
	when := time.Unix(1375000000, 0)
	var walk func(dir uint64, prefix string, depth int) error
	walk = func(dir uint64, prefix string, depth int) error {
		if depth > 64 {
			return errors.New("directories nested too deeply")
		}
		kids := children[dir]
		sort.Slice(kids, func(i, j int) bool { return kids[i].name < kids[j].name })
		for _, k := range kids {
			d := dents[k].data
			ino := binary.LittleEndian.Uint64(d[40:])
			in, ok := inodes[ino]
			if !ok {
				continue
			}
			n := in.data
			size := int64(binary.LittleEndian.Uint64(n[48:]))
			mode := binary.LittleEndian.Uint32(n[104:])
			uid := int(binary.LittleEndian.Uint32(n[96:]))
			gid := int(binary.LittleEndian.Uint32(n[100:]))
			dlen := int(binary.LittleEndian.Uint32(n[112:]))
			name := path.Join(prefix, k.name)
			h := &tar.Header{Name: "./" + name, Mode: int64(mode & 0o7777), Uid: uid, Gid: gid, ModTime: when, Format: tar.FormatGNU}
			switch mode & 0o170000 {
			case 0o040000:
				h.Typeflag, h.Name = tar.TypeDir, h.Name+"/"
				if err := tw.WriteHeader(h); err != nil {
					return err
				}
				if err := walk(ino, name, depth+1); err != nil {
					return err
				}
			case 0o120000:
				if 160+dlen > len(n) {
					continue
				}
				h.Typeflag, h.Linkname = tar.TypeSymlink, string(n[160:160+dlen])
				if err := tw.WriteHeader(h); err != nil {
					return err
				}
			case 0o100000:
				if size < 0 || size > 256<<20 {
					return fmt.Errorf("%s: unlikely size %d", name, size)
				}
				buf := make([]byte, size)
				for blk := int64(0); blk*4096 < size; blk++ {
					dn, ok := blocks[bkey{ino, uint32(blk)}]
					if !ok {
						continue // a hole
					}
					usz := int(binary.LittleEndian.Uint32(dn.data[40:]))
					ct := binary.LittleEndian.Uint16(dn.data[44:])
					plain, err := ubifsDecompress(dn.data[48:], ct, usz)
					if err != nil {
						return fmt.Errorf("%s: %v", name, err)
					}
					copy(buf[blk*4096:], plain)
				}
				h.Typeflag, h.Size = tar.TypeReg, size
				if err := tw.WriteHeader(h); err != nil {
					return err
				}
				if _, err := tw.Write(buf); err != nil {
					return err
				}
			case 0o020000, 0o060000:
				var dev uint32
				if dlen >= 4 && 164 <= len(n) {
					dev = binary.LittleEndian.Uint32(n[160:])
				}
				h.Devmajor, h.Devminor = int64(dev>>8&0xfff), int64(dev&0xff|dev>>12&0xfff00)
				h.Typeflag = tar.TypeChar
				if mode&0o170000 == 0o060000 {
					h.Typeflag = tar.TypeBlock
				}
				if err := tw.WriteHeader(h); err != nil {
					return err
				}
			case 0o010000:
				h.Typeflag = tar.TypeFifo
				if err := tw.WriteHeader(h); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(1, "", 0); err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	gz.Close()
	return raw.Bytes(), nil
}

func ubifsDecompress(src []byte, kind uint16, size int) ([]byte, error) {
	switch kind {
	case 0:
		if len(src) < size {
			return nil, errors.New("short block")
		}
		return src[:size], nil
	case 1:
		out, err := lzo1xDecompress(src, size)
		if err == nil && len(out) != size {
			err = fmt.Errorf("block expands to %d bytes, not %d", len(out), size)
		}
		return out, err
	case 2:
		r := flate.NewReader(bytes.NewReader(src))
		out := make([]byte, size)
		_, err := io.ReadFull(r, out)
		return out, err
	}
	return nil, fmt.Errorf("unknown compression %d", kind)
}
