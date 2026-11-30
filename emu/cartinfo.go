package emu

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
	"unicode/utf16"
)

// CartInfo is what a cartridge file says about itself.
type CartInfo struct {
	Title     string
	Version   string
	Publisher string
	Device    string // platform named in the cartridge's metadata
	Icon      []byte // the game's own icon (PNG), if it has one
}

// ReadCartInfo reads the title, version and icon out of a cartridge file.
// Cartridge files hold a FAT file system with one folder per title; the
// folder's meta.inf names the title and its icon.
func ReadCartInfo(path string) (*CartInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fs, err := openFAT(f)
	if err != nil {
		return nil, err
	}
	root, err := fs.dir(fs.root)
	if err != nil {
		return nil, err
	}
	for _, e := range root {
		if !e.dir || strings.EqualFold(e.name, "lib") {
			continue
		}
		sub, err := fs.dir(fs.chainOf(e))
		if err != nil {
			continue
		}
		meta := find(sub, "meta.inf")
		if meta == nil {
			continue
		}
		data, err := fs.read(fs.chainOf(*meta), int(meta.size), 1<<16)
		if err != nil {
			continue
		}
		kv := parseMeta(string(data))
		info := &CartInfo{Title: kv["name"], Version: kv["version"], Publisher: kv["publisher"], Device: kv["device"]}
		if info.Title == "" {
			continue
		}
		// Prefer the icon made for the LeapPad family, then the one meta.inf names.
		for _, p := range []string{"PADS/BaseImage.png", kv["icon"]} {
			if p == "" {
				continue
			}
			cur := sub
			var ent *fatEnt
			parts := strings.Split(strings.ReplaceAll(p, "\\", "/"), "/")
			for i, part := range parts {
				ent = find(cur, part)
				if ent == nil {
					break
				}
				if i < len(parts)-1 {
					if cur, err = fs.dir(fs.chainOf(*ent)); err != nil {
						ent = nil
						break
					}
				}
			}
			if ent != nil && !ent.dir {
				if b, err := fs.read(fs.chainOf(*ent), int(ent.size), 4<<20); err == nil {
					info.Icon = b
					break
				}
			}
		}
		return info, nil
	}
	return nil, errors.New("no title found in the cartridge file")
}

func parseMeta(s string) map[string]string {
	kv := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		if i := strings.IndexByte(line, '='); i > 0 {
			kv[strings.ToLower(strings.TrimSpace(line[:i]))] = strings.Trim(strings.TrimSpace(line[i+1:]), "\"")
		}
	}
	return kv
}

// ---- a small read-only FAT16/FAT32 reader ----

type fatFS struct {
	r                io.ReaderAt
	bps, spc         int
	fatOff, dataOff  int64
	fat32            bool
	root             []uint32 // cluster chain of the root directory (FAT32)
	rootOff, rootLen int64    // fixed root directory (FAT16)
	clusters         uint32
}

type fatEnt struct {
	name  string
	dir   bool
	first uint32
	size  uint32
}

func openFAT(r io.ReaderAt) (*fatFS, error) {
	b := make([]byte, 512)
	if _, err := r.ReadAt(b, 0); err != nil || b[510] != 0x55 || b[511] != 0xAA {
		return nil, errors.New("not a cartridge file system")
	}
	fs := &fatFS{r: r, bps: int(binary.LittleEndian.Uint16(b[11:])), spc: int(b[13])}
	rsv, nfat := int(binary.LittleEndian.Uint16(b[14:])), int(b[16])
	rootEnts := int(binary.LittleEndian.Uint16(b[17:]))
	spf := int(binary.LittleEndian.Uint16(b[22:]))
	total := int64(binary.LittleEndian.Uint16(b[19:]))
	if total == 0 {
		total = int64(binary.LittleEndian.Uint32(b[32:]))
	}
	if fs.bps < 512 || fs.bps > 4096 || fs.spc == 0 || nfat == 0 {
		return nil, errors.New("not a cartridge file system")
	}
	if spf == 0 {
		fs.fat32 = true
		spf = int(binary.LittleEndian.Uint32(b[36:]))
	}
	fs.fatOff = int64(rsv * fs.bps)
	fs.rootOff = fs.fatOff + int64(nfat*spf*fs.bps)
	fs.rootLen = int64(rootEnts * 32)
	fs.dataOff = fs.rootOff + fs.rootLen
	fs.clusters = uint32((total*int64(fs.bps)-fs.dataOff)/int64(fs.spc*fs.bps)) + 2
	if fs.fat32 {
		fs.root = fs.chain(binary.LittleEndian.Uint32(b[44:]))
	}
	return fs, nil
}

func (fs *fatFS) next(c uint32) uint32 {
	var b [4]byte
	if fs.fat32 {
		fs.r.ReadAt(b[:], fs.fatOff+int64(c)*4)
		return binary.LittleEndian.Uint32(b[:]) & 0x0fffffff
	}
	fs.r.ReadAt(b[:2], fs.fatOff+int64(c)*2)
	v := uint32(binary.LittleEndian.Uint16(b[:]))
	if v >= 0xfff8 {
		return 0x0fffffff
	}
	return v
}

func (fs *fatFS) chain(c uint32) []uint32 {
	var out []uint32
	for c >= 2 && c < fs.clusters && len(out) < 1<<20 {
		out = append(out, c)
		c = fs.next(c)
	}
	return out
}

func (fs *fatFS) chainOf(e fatEnt) []uint32 { return fs.chain(e.first) }

func (fs *fatFS) read(chain []uint32, size, limit int) ([]byte, error) {
	cl := fs.spc * fs.bps
	if size < 0 {
		size = len(chain) * cl
	}
	if size > limit {
		return nil, errors.New("file too large")
	}
	out := make([]byte, 0, size)
	buf := make([]byte, cl)
	for _, c := range chain {
		if len(out) >= size {
			break
		}
		if _, err := fs.r.ReadAt(buf, fs.dataOff+int64(c-2)*int64(cl)); err != nil {
			return nil, err
		}
		out = append(out, buf...)
	}
	if len(out) < size {
		return nil, io.ErrUnexpectedEOF
	}
	return out[:size], nil
}

func (fs *fatFS) dir(chain []uint32) ([]fatEnt, error) {
	var data []byte
	var err error
	if chain == nil && !fs.fat32 {
		data = make([]byte, fs.rootLen)
		_, err = fs.r.ReadAt(data, fs.rootOff)
	} else {
		data, err = fs.read(chain, -1, 8<<20)
	}
	if err != nil {
		return nil, err
	}
	var out []fatEnt
	var long []uint16
	for i := 0; i+32 <= len(data); i += 32 {
		e := data[i : i+32]
		if e[0] == 0 {
			break
		}
		if e[0] == 0xE5 {
			long = nil
			continue
		}
		if e[11] == 0x0f { // long-name piece; pieces come last-first
			var part []uint16
			for _, o := range []int{1, 3, 5, 7, 9, 14, 16, 18, 20, 22, 24, 28, 30} {
				part = append(part, binary.LittleEndian.Uint16(e[o:]))
			}
			long = append(part, long...)
			continue
		}
		if e[11]&8 != 0 { // volume label
			long = nil
			continue
		}
		name := strings.TrimRight(string(e[0:8]), " ")
		if ext := strings.TrimRight(string(e[8:11]), " "); ext != "" {
			name += "." + ext
		}
		if long != nil {
			for k, u := range long {
				if u == 0 {
					long = long[:k]
					break
				}
			}
			name = string(utf16.Decode(long))
			long = nil
		}
		if name == "." || name == ".." {
			continue
		}
		out = append(out, fatEnt{name: name, dir: e[11]&0x10 != 0,
			first: uint32(binary.LittleEndian.Uint16(e[26:])) | uint32(binary.LittleEndian.Uint16(e[20:]))<<16,
			size:  binary.LittleEndian.Uint32(e[28:])})
	}
	return out, nil
}

func find(ents []fatEnt, name string) *fatEnt {
	for i := range ents {
		if strings.EqualFold(ents[i].name, name) {
			return &ents[i]
		}
	}
	return nil
}
