// Package fatfs edits FAT16 file system images in memory: enough to prepare
// a V.Reader update card (replace a file, add a folder and files). Existing
// files are found by their long or 8.3 names; new ones get 8.3 names only.
package fatfs

import (
	"encoding/binary"
	"errors"
	"strings"
)

// Image is a FAT16 volume inside a disk image (after an MBR, or from the
// first sector).
type Image struct {
	img                   []byte
	part                  int // byte offset of the volume
	bps, spc, res, nfat   int
	rootN, spf, clusters  int
	fat, root, data, clsz int
}

// Open finds the FAT16 volume in img (the first MBR partition, or the
// image itself when it starts with a boot sector). Changes are made to img.
func Open(img []byte) (*Image, error) {
	if len(img) < 512 || img[510] != 0x55 || img[511] != 0xaa {
		return nil, errors.New("not a disk image")
	}
	part := 0
	if !(img[0] == 0xeb || img[0] == 0xe9) || string(img[54:59]) != "FAT16" {
		part = int(binary.LittleEndian.Uint32(img[446+8:])) * 512
	}
	if part+512 > len(img) {
		return nil, errors.New("the partition is outside the image")
	}
	b := img[part:]
	f := &Image{img: img, part: part,
		bps: int(binary.LittleEndian.Uint16(b[11:])), spc: int(b[13]),
		res: int(binary.LittleEndian.Uint16(b[14:])), nfat: int(b[16]),
		rootN: int(binary.LittleEndian.Uint16(b[17:])), spf: int(binary.LittleEndian.Uint16(b[22:]))}
	total := int(binary.LittleEndian.Uint16(b[19:]))
	if total == 0 {
		total = int(binary.LittleEndian.Uint32(b[32:]))
	}
	if f.bps != 512 || f.spc == 0 || f.spf == 0 || f.nfat == 0 || string(b[54:59]) != "FAT16" {
		return nil, errors.New("not a FAT16 volume")
	}
	f.fat = part + f.res*f.bps
	f.root = f.fat + f.nfat*f.spf*f.bps
	f.data = f.root + f.rootN*32
	f.clsz = f.bps * f.spc
	f.clusters = (total*f.bps - (f.data - part)) / f.clsz
	if f.data+f.clusters*f.clsz > len(img) {
		f.clusters = (len(img) - f.data) / f.clsz
	}
	return f, nil
}

func (f *Image) next(c int) int { return int(binary.LittleEndian.Uint16(f.img[f.fat+2*c:])) }

func (f *Image) setNext(c, v int) {
	for i := 0; i < f.nfat; i++ {
		binary.LittleEndian.PutUint16(f.img[f.fat+i*f.spf*f.bps+2*c:], uint16(v))
	}
}

func (f *Image) clusterAt(c int) []byte {
	o := f.data + (c-2)*f.clsz
	return f.img[o : o+f.clsz]
}

func (f *Image) chain(c int) []int {
	var out []int
	for c >= 2 && c < 0xfff8 && len(out) <= f.clusters {
		out = append(out, c)
		c = f.next(c)
	}
	return out
}

// free returns n unused clusters, marking them as one chain.
func (f *Image) alloc(n int) ([]int, error) {
	var got []int
	for c := 2; c < f.clusters+2 && len(got) < n; c++ {
		if f.next(c) == 0 {
			got = append(got, c)
		}
	}
	if len(got) < n {
		return nil, errors.New("the card is full")
	}
	for i, c := range got {
		if i+1 < len(got) {
			f.setNext(c, got[i+1])
		} else {
			f.setNext(c, 0xffff)
		}
		clear(f.clusterAt(c))
	}
	return got, nil
}

func (f *Image) release(c int) {
	for _, k := range f.chain(c) {
		f.setNext(k, 0)
	}
}

func shortName(ent []byte) string {
	n := strings.TrimRight(string(ent[0:8]), " ")
	if x := strings.TrimRight(string(ent[8:11]), " "); x != "" {
		n += "." + x
	}
	return n
}

// lfnPart is the 13 characters a long-name entry holds.
func lfnPart(e []byte) string {
	var u []rune
	for _, r := range [][2]int{{1, 11}, {14, 26}, {28, 32}} {
		for i := r[0]; i < r[1]; i += 2 {
			c := rune(binary.LittleEndian.Uint16(e[i:]))
			if c == 0 || c == 0xffff {
				return string(u)
			}
			u = append(u, c)
		}
	}
	return string(u)
}

// dirSlots is a directory's 32-byte entries (the root region, or a chain).
func (f *Image) dirSlots(c int) [][]byte {
	var area [][]byte
	if c == 0 {
		area = append(area, f.img[f.root:f.root+f.rootN*32])
	} else {
		for _, k := range f.chain(c) {
			area = append(area, f.clusterAt(k))
		}
	}
	var out [][]byte
	for _, a := range area {
		for e := 0; e+32 <= len(a); e += 32 {
			out = append(out, a[e:e+32])
		}
	}
	return out
}

// lookup finds an entry by path; dir is the cluster of the folder holding it
// (0 = root).
func (f *Image) lookup(path string) (ent []byte, dir int, err error) {
	parts := strings.Split(strings.ToUpper(strings.Trim(path, "/")), "/")
	for i, want := range parts {
		var hit []byte
		long := ""
		for _, e := range f.dirSlots(dir) {
			if e[0] == 0 {
				break
			}
			if e[0] == 0xe5 {
				long = ""
				continue
			}
			if e[11] == 0x0f { // a piece of a long name, last piece first
				long = lfnPart(e) + long
				continue
			}
			ln := long
			long = ""
			if e[11]&8 != 0 {
				continue
			}
			if shortName(e) == want || ln != "" && strings.ToUpper(ln) == want {
				hit = e
				break
			}
		}
		if hit == nil {
			return nil, dir, errors.New(path + " is not on the card")
		}
		if i == len(parts)-1 {
			return hit, dir, nil
		}
		if hit[11]&0x10 == 0 {
			return nil, dir, errors.New(path + ": not a folder")
		}
		dir = int(binary.LittleEndian.Uint16(hit[26:]))
	}
	return nil, 0, errors.New("empty path")
}

// ReadFile returns a file's contents.
func (f *Image) ReadFile(path string) ([]byte, error) {
	e, _, err := f.lookup(path)
	if err != nil {
		return nil, err
	}
	size := int(binary.LittleEndian.Uint32(e[28:]))
	var out []byte
	for _, c := range f.chain(int(binary.LittleEndian.Uint16(e[26:]))) {
		out = append(out, f.clusterAt(c)...)
	}
	if len(out) < size {
		return nil, errors.New(path + " is damaged")
	}
	return out[:size], nil
}

// put writes data into fresh clusters and returns the first (0 when empty).
func (f *Image) put(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	cs, err := f.alloc((len(data) + f.clsz - 1) / f.clsz)
	if err != nil {
		return 0, err
	}
	for i, c := range cs {
		copy(f.clusterAt(c), data[i*f.clsz:])
	}
	return cs[0], nil
}

// WriteFile replaces an existing file's contents, keeping its name, date
// and attributes.
func (f *Image) WriteFile(path string, data []byte) error {
	e, _, err := f.lookup(path)
	if err != nil {
		return err
	}
	if e[11]&0x10 != 0 {
		return errors.New(path + " is a folder")
	}
	old := int(binary.LittleEndian.Uint16(e[26:]))
	first, err := f.put(data)
	if err != nil {
		return err
	}
	f.release(old)
	binary.LittleEndian.PutUint16(e[26:], uint16(first))
	binary.LittleEndian.PutUint32(e[28:], uint32(len(data)))
	return nil
}

// Overwrite replaces a file's contents in the clusters it already has,
// releasing the ones it no longer needs. Unlike WriteFile it never takes new
// clusters, so only the file's own clusters, the FAT and its folder change.
// The new contents must fit in the old file's clusters.
func (f *Image) Overwrite(path string, data []byte) error {
	e, _, err := f.lookup(path)
	if err != nil {
		return err
	}
	if e[11]&0x10 != 0 {
		return errors.New(path + " is a folder")
	}
	chain := f.chain(int(binary.LittleEndian.Uint16(e[26:])))
	need := (len(data) + f.clsz - 1) / f.clsz
	if need > len(chain) || need == 0 {
		return errors.New(path + ": the new contents do not fit in place")
	}
	for i, c := range chain[:need] {
		cl := f.clusterAt(c)
		n := copy(cl, data[i*f.clsz:])
		for j := n; j < len(cl); j++ {
			cl[j] = 0
		}
	}
	if need < len(chain) {
		f.setNext(chain[need-1], 0xffff)
		for _, c := range chain[need:] {
			f.setNext(c, 0)
		}
	}
	binary.LittleEndian.PutUint32(e[28:], uint32(len(data)))
	return nil
}

// name83 turns "LOOP.SH" into the 11 bytes of a directory entry.
func name83(name string) ([]byte, error) {
	name = strings.ToUpper(name)
	base, ext, _ := strings.Cut(name, ".")
	if base == "" || len(base) > 8 || len(ext) > 3 || strings.ContainsAny(name, " /\\*?\"<>|+,;=[]~") {
		return nil, errors.New(name + " is not an 8.3 name")
	}
	out := []byte(strings.Repeat(" ", 11))
	copy(out, base)
	copy(out[8:], ext)
	return out, nil
}

// add makes a new entry in the folder at dirPath ("" = root).
func (f *Image) add(dirPath, name string, attr byte, first, size int) ([]byte, error) {
	n, err := name83(name)
	if err != nil {
		return nil, err
	}
	dir := 0
	if dirPath != "" {
		e, _, err := f.lookup(dirPath)
		if err != nil {
			return nil, err
		}
		if e[11]&0x10 == 0 {
			return nil, errors.New(dirPath + ": not a folder")
		}
		dir = int(binary.LittleEndian.Uint16(e[26:]))
	}
	if _, _, err := f.lookup(strings.Trim(dirPath+"/"+name, "/")); err == nil {
		return nil, errors.New(name + " is already there")
	}
	slots := f.dirSlots(dir)
	var slot []byte
	for _, s := range slots {
		if s[0] == 0 || s[0] == 0xe5 {
			slot = s
			break
		}
	}
	if slot == nil {
		if dir == 0 {
			return nil, errors.New("the card's top folder is full")
		}
		cs, err := f.alloc(1)
		if err != nil {
			return nil, err
		}
		ch := f.chain(dir)
		f.setNext(ch[len(ch)-1], cs[0])
		slot = f.clusterAt(cs[0])[:32]
	}
	clear(slot)
	copy(slot, n)
	slot[11] = attr
	// 1 December 2026, noon
	binary.LittleEndian.PutUint16(slot[22:], 12<<11)
	binary.LittleEndian.PutUint16(slot[24:], uint16((2026-1980)<<9|12<<5|1))
	slot[14], slot[15], slot[16], slot[17] = slot[22], slot[23], slot[24], slot[25]
	binary.LittleEndian.PutUint16(slot[26:], uint16(first))
	binary.LittleEndian.PutUint32(slot[28:], uint32(size))
	return slot, nil
}

// AddFile creates a file in the folder at dirPath ("" = root).
func (f *Image) AddFile(dirPath, name string, data []byte) error {
	first, err := f.put(data)
	if err != nil {
		return err
	}
	if _, err := f.add(dirPath, name, 0x20, first, len(data)); err != nil {
		f.release(first)
		return err
	}
	return nil
}

// MkDir creates a folder in the folder at dirPath ("" = root).
func (f *Image) MkDir(dirPath, name string) error {
	cs, err := f.alloc(1)
	if err != nil {
		return err
	}
	if _, err := f.add(dirPath, name, 0x10, cs[0], 0); err != nil {
		f.release(cs[0])
		return err
	}
	parent := 0
	if dirPath != "" {
		e, _, _ := f.lookup(dirPath)
		parent = int(binary.LittleEndian.Uint16(e[26:]))
	}
	c := f.clusterAt(cs[0])
	copy(c[0:11], ".          ")
	c[11] = 0x10
	binary.LittleEndian.PutUint16(c[26:], uint16(cs[0]))
	copy(c[32:43], "..         ")
	c[43] = 0x10
	binary.LittleEndian.PutUint16(c[58:], uint16(parent))
	return nil
}

// Files returns every file on the volume by path ("NAND1-2/XML/Index.xml"),
// with long names where the card has them. Folders are implied by paths;
// empty folders are left out.
func (f *Image) Files() map[string][]byte {
	out := map[string][]byte{}
	var walk func(dir int, prefix string, depth int)
	walk = func(dir int, prefix string, depth int) {
		if depth > 32 {
			return
		}
		long := ""
		for _, e := range f.dirSlots(dir) {
			if e[0] == 0 {
				break
			}
			if e[0] == 0xe5 {
				long = ""
				continue
			}
			if e[11] == 0x0f {
				long = lfnPart(e) + long
				continue
			}
			name := long
			long = ""
			if e[11]&8 != 0 {
				continue
			}
			if name == "" {
				name = shortName(e)
			}
			if name == "." || name == ".." {
				continue
			}
			first := int(binary.LittleEndian.Uint16(e[26:]))
			if e[11]&0x10 != 0 {
				if first != 0 {
					walk(first, prefix+name+"/", depth+1)
				}
				continue
			}
			size := int(binary.LittleEndian.Uint32(e[28:]))
			data := make([]byte, 0, size)
			if first != 0 {
				for _, c := range f.chain(first) {
					data = append(data, f.clusterAt(c)...)
					if len(data) >= size {
						break
					}
				}
			}
			if len(data) > size {
				data = data[:size]
			}
			out[prefix+name] = data
		}
	}
	walk(0, "", 0)
	return out
}
