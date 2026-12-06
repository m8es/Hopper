package emu

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"

	"leapemu/systems/beena"
)

// The Beena's SD card is an image file in its storage folder, made the
// first time; the blocks the games write go back to it every couple of
// seconds and when the game is closed. Pictures the games save on it (as
// JPEG under DCIM) are copied into a Drawings folder beside it, to open.

const beenaSDMB = 64

func beenaStorageDir(fwDir string) string {
	return filepath.Join(filepath.Dir(filepath.Dir(filepath.Clean(fwDir))), "Storage", "Beena")
}

// openBeenaSD gives the card in the storage folder, making it if need be.
func openBeenaSD(dir string) (*beena.SDCard, string) {
	if dir == "" {
		return nil, ""
	}
	p := filepath.Join(dir, "SD card.img")
	img, err := os.ReadFile(p)
	if err != nil || len(img) < 1<<20 || len(img)%512 != 0 {
		if err == nil {
			return nil, "" // something else is there: leave it alone
		}
		if os.MkdirAll(dir, 0o755) != nil {
			return nil, ""
		}
		img = beena.NewSDImage(beenaSDMB)
		if os.WriteFile(p, img, 0o644) != nil {
			return nil, ""
		}
	}
	return beena.NewSDCard(img), p
}

// saveSD writes the blocks written since the last save, and copies out
// the pictures (s.mu held).
func (c *beenaCore) saveSD() {
	sd := c.m.SD
	if sd == nil || len(sd.Dirty) == 0 || c.sdPath == "" {
		return
	}
	f, err := os.OpenFile(c.sdPath, os.O_WRONLY, 0)
	if err != nil {
		return
	}
	for b := range sd.Dirty {
		if _, err := f.WriteAt(sd.Img[b*512:b*512+512], int64(b)*512); err == nil {
			delete(sd.Dirty, b)
		}
	}
	f.Close()
	exportSDPictures(sd.Img, filepath.Join(filepath.Dir(c.sdPath), "Drawings"))
}

// exportSDPictures copies the JPEG files under DCIM on a FAT16 card image
// into dir, leaving files already there alone.
func exportSDPictures(img []byte, dir string) {
	fs := fatOpen(img)
	if fs == nil {
		return
	}
	var walk func(cl int, root bool, depth int)
	walk = func(cl int, root bool, depth int) {
		if depth > 4 {
			return
		}
		for _, e := range fs.dir(cl, root) {
			switch {
			case e.dir && e.name != "." && e.name != "..":
				walk(e.cluster, false, depth+1)
			case !e.dir && strings.HasSuffix(e.name, ".JPG"):
				out := filepath.Join(dir, e.name)
				if fi, err := os.Stat(out); err == nil && fi.Size() == int64(e.size) {
					continue
				}
				if d := fs.file(e.cluster, e.size); d != nil {
					os.MkdirAll(dir, 0o755)
					os.WriteFile(out, d, 0o644)
				}
			}
		}
	}
	for _, e := range fs.dir(0, true) {
		if e.dir && e.name == "DCIM" {
			walk(e.cluster, false, 1)
		}
	}
}

// fat16 reads the first FAT16 partition of a card image.
type fat16 struct {
	img                    []byte
	fat, root, data, csize int
	nroot                  int
}

type fatEntry struct {
	name    string
	dir     bool
	cluster int
	size    int
}

func fatOpen(img []byte) *fat16 {
	if len(img) < 1024 || img[510] != 0x55 || img[511] != 0xaa {
		return nil
	}
	start := int(binary.LittleEndian.Uint32(img[446+8:])) * 512
	if start+512 > len(img) {
		return nil
	}
	bs := img[start:]
	if binary.LittleEndian.Uint16(bs[11:]) != 512 || bs[13] == 0 {
		return nil
	}
	f := &fat16{img: img, csize: int(bs[13]) * 512}
	f.fat = start + int(binary.LittleEndian.Uint16(bs[14:]))*512
	f.root = f.fat + int(bs[16])*int(binary.LittleEndian.Uint16(bs[22:]))*512
	f.nroot = int(binary.LittleEndian.Uint16(bs[17:]))
	f.data = f.root + f.nroot*32
	if f.data > len(img) {
		return nil
	}
	return f
}

func (f *fat16) chain(cl int) []int {
	var out []int
	for cl >= 2 && cl < 0xfff8 && len(out) < 1<<16 {
		out = append(out, cl)
		o := f.fat + cl*2
		if o+2 > len(f.img) {
			break
		}
		cl = int(binary.LittleEndian.Uint16(f.img[o:]))
	}
	return out
}

func (f *fat16) file(cl, size int) []byte {
	var b []byte
	for _, c := range f.chain(cl) {
		o := f.data + (c-2)*f.csize
		if o+f.csize > len(f.img) {
			return nil
		}
		b = append(b, f.img[o:o+f.csize]...)
	}
	if len(b) < size {
		return nil
	}
	return b[:size]
}

func (f *fat16) dir(cl int, root bool) []fatEntry {
	var buf []byte
	if root {
		buf = f.img[f.root : f.root+f.nroot*32]
	} else {
		for _, c := range f.chain(cl) {
			o := f.data + (c-2)*f.csize
			if o+f.csize > len(f.img) {
				break
			}
			buf = append(buf, f.img[o:o+f.csize]...)
		}
	}
	var out []fatEntry
	for i := 0; i+32 <= len(buf); i += 32 {
		e := buf[i : i+32]
		if e[0] == 0 {
			break
		}
		if e[0] == 0xe5 || e[11] == 0x0f || e[11]&0x08 != 0 {
			continue
		}
		name := strings.TrimRight(string(e[0:8]), " ")
		if ext := strings.TrimRight(string(e[8:11]), " "); ext != "" {
			name += "." + ext
		}
		out = append(out, fatEntry{name: name, dir: e[11]&0x10 != 0,
			cluster: int(binary.LittleEndian.Uint16(e[26:])), size: int(binary.LittleEndian.Uint32(e[28:]))})
	}
	return out
}
