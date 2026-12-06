package lf1000

import (
	"encoding/binary"
	"io"
	"os"
	"strings"
	"unicode/utf16"
)

// A small read-only FAT12/16/32 reader for cartridge files, enough to find a
// game's meta.inf.

type fatReader struct {
	r               io.ReaderAt
	bps, spc        int
	fat, data, root int64
	rootN           int
	rootClus        uint32
	kind            int // 12, 16 or 32
}

func openFAT(r io.ReaderAt) (*fatReader, bool) {
	var b [512]byte
	if _, err := r.ReadAt(b[:], 0); err != nil || b[510] != 0x55 || b[511] != 0xaa {
		return nil, false
	}
	f := &fatReader{r: r, bps: int(binary.LittleEndian.Uint16(b[11:])), spc: int(b[13])}
	if f.bps != 512 && f.bps != 1024 && f.bps != 2048 && f.bps != 4096 || f.spc == 0 {
		return nil, false
	}
	rsv := int64(binary.LittleEndian.Uint16(b[14:]))
	nf := int64(b[16])
	f.rootN = int(binary.LittleEndian.Uint16(b[17:]))
	spf := int64(binary.LittleEndian.Uint16(b[22:]))
	tot := int64(binary.LittleEndian.Uint16(b[19:]))
	if tot == 0 {
		tot = int64(binary.LittleEndian.Uint32(b[32:]))
	}
	f.kind = 16
	if spf == 0 {
		spf = int64(binary.LittleEndian.Uint32(b[36:]))
		f.kind = 32
		f.rootClus = binary.LittleEndian.Uint32(b[44:])
	}
	bps := int64(f.bps)
	f.fat = rsv * bps
	f.root = (rsv + nf*spf) * bps
	f.data = f.root + int64(f.rootN*32+f.bps-1)/bps*bps
	if f.kind != 32 && (tot-f.data/bps)/int64(f.spc) < 4085 {
		f.kind = 12
	}
	return f, true
}

func (f *fatReader) next(c uint32) uint32 {
	var b [4]byte
	switch f.kind {
	case 32:
		f.r.ReadAt(b[:4], f.fat+int64(c)*4)
		return binary.LittleEndian.Uint32(b[:]) & 0x0fffffff
	case 16:
		f.r.ReadAt(b[:2], f.fat+int64(c)*2)
		return uint32(binary.LittleEndian.Uint16(b[:]))
	}
	f.r.ReadAt(b[:2], f.fat+int64(c)*3/2)
	v := uint32(binary.LittleEndian.Uint16(b[:]))
	if c&1 != 0 {
		return v >> 4
	}
	return v & 0xfff
}

func (f *fatReader) end(c uint32) bool {
	switch f.kind {
	case 32:
		return c < 2 || c >= 0x0ffffff8
	case 16:
		return c < 2 || c >= 0xfff8
	}
	return c < 2 || c >= 0xff8
}

func (f *fatReader) read(c uint32, limit int) []byte {
	cl := f.bps * f.spc
	var out []byte
	for n := 0; !f.end(c) && len(out) < limit && n < 1<<20; n++ {
		buf := make([]byte, cl)
		f.r.ReadAt(buf, f.data+int64(c-2)*int64(cl))
		out = append(out, buf...)
		c = f.next(c)
	}
	return out
}

type fatEntry struct {
	name string
	dir  bool
	clus uint32
	size int
}

func (f *fatReader) list(dir []byte) []fatEntry {
	var out []fatEntry
	var long []uint16
	for i := 0; i+32 <= len(dir); i += 32 {
		e := dir[i : i+32]
		if e[0] == 0 {
			break
		}
		if e[0] == 0xe5 {
			long = nil
			continue
		}
		if e[11] == 0x0f {
			var part []uint16
			for _, r := range [][2]int{{1, 11}, {14, 26}, {28, 32}} {
				for j := r[0]; j < r[1]; j += 2 {
					part = append(part, binary.LittleEndian.Uint16(e[j:]))
				}
			}
			long = append(part, long...)
			continue
		}
		name := ""
		if long != nil {
			for k, c := range long {
				if c == 0 {
					long = long[:k]
					break
				}
			}
			name = string(utf16.Decode(long))
		} else {
			name = strings.TrimRight(string(e[0:8]), " ")
			if x := strings.TrimRight(string(e[8:11]), " "); x != "" {
				name += "." + x
			}
		}
		long = nil
		if e[11]&8 != 0 {
			continue
		}
		c := uint32(binary.LittleEndian.Uint16(e[26:]))
		if f.kind == 32 {
			c |= uint32(binary.LittleEndian.Uint16(e[20:])) << 16
		}
		out = append(out, fatEntry{name, e[11]&0x10 != 0, c, int(binary.LittleEndian.Uint32(e[28:]))})
	}
	return out
}

func (f *fatReader) rootDir() []byte {
	if f.kind == 32 {
		return f.read(f.rootClus, 1<<20)
	}
	b := make([]byte, f.rootN*32)
	f.r.ReadAt(b, f.root)
	return b
}

// CartTitle reads the game's name from the meta.inf in a cartridge's FAT
// file system ("" when the file is not one, or has none).
func CartTitle(path string) string {
	fh, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer fh.Close()
	f, ok := openFAT(fh)
	if !ok {
		return ""
	}
	for _, d := range f.list(f.rootDir()) {
		if !d.dir || d.name == "." || d.name == ".." {
			continue
		}
		for _, e := range f.list(f.read(d.clus, 1<<20)) {
			if strings.EqualFold(e.name, "meta.inf") && !e.dir && e.size < 64<<10 {
				b := f.read(e.clus, e.size)
				if len(b) > e.size {
					b = b[:e.size]
				}
				if n := metaField(string(b), "Name"); n != "" {
					return n
				}
			}
		}
	}
	return ""
}

// CartMeta reads the game's meta.inf from a cartridge's FAT file system:
// its name, the consoles it is for (Device) and the packages it needs
// (Depends); ok is false when there is none.
func CartMeta(path string) (name, device, depends string, ok bool) {
	fh, err := os.Open(path)
	if err != nil {
		return
	}
	defer fh.Close()
	f, fat := openFAT(fh)
	if !fat {
		return
	}
	for _, d := range f.list(f.rootDir()) {
		if !d.dir || d.name == "." || d.name == ".." {
			continue
		}
		for _, e := range f.list(f.read(d.clus, 1<<20)) {
			if strings.EqualFold(e.name, "meta.inf") && !e.dir && e.size < 64<<10 {
				b := f.read(e.clus, e.size)
				if len(b) > e.size {
					b = b[:e.size]
				}
				t := string(b)
				if metaField(t, "Type") != "Application" && metaField(t, "AppSo") == "" {
					continue // a library folder's meta.inf
				}
				return metaField(t, "Name"), metaField(t, "Device"), metaField(t, "Depends"), true
			}
		}
	}
	return
}

// metaField reads Key="value" from a LeapFrog meta.inf.
func metaField(s, key string) string {
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if v, ok := strings.CutPrefix(l, key+"="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}
