// Package discfs reads files from CD images: ISO 9660 with Joliet long
// names, as .iso files (2048-byte sectors) or raw .bin tracks (2352-byte
// sectors, mode 1 or mode 2 form 1).
package discfs

import (
	"errors"
	"io"
	"os"
	"strings"
	"unicode/utf16"
)

// Disc is an open CD image.
type Disc struct {
	f    *os.File
	raw  bool
	root []byte // the root directory record
	jol  bool
}

// File is a file on the disc.
type File struct {
	Path   string // "/program files/Fisher-Price/iXL/Titles/title.xml"
	Size   int
	extent int
}

// Open opens a CD image.
func Open(path string) (*Disc, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	d := &Disc{f: f, raw: fi.Size()%2352 == 0 && fi.Size()%2048 != 0}
	pvd, err := d.sectors(16, 1)
	if err != nil || string(pvd[1:6]) != "CD001" {
		f.Close()
		return nil, errors.New("not a CD image (no ISO 9660 volume)")
	}
	d.root = append([]byte(nil), pvd[156:190]...)
	for n := 17; n < 32; n++ {
		s, err := d.sectors(n, 1)
		if err != nil || s[0] == 255 {
			break
		}
		if s[0] == 2 && s[88] == '%' && s[89] == '/' && (s[90] == '@' || s[90] == 'C' || s[90] == 'E') {
			d.root = append([]byte(nil), s[156:190]...)
			d.jol = true
		}
	}
	return d, nil
}

// Close closes the image.
func (d *Disc) Close() error { return d.f.Close() }

func (d *Disc) sectors(n, count int) ([]byte, error) {
	if !d.raw {
		b := make([]byte, 2048*count)
		_, err := d.f.ReadAt(b, int64(n)*2048)
		if err == io.EOF {
			err = nil
		}
		return b, err
	}
	out := make([]byte, 0, 2048*count)
	s := make([]byte, 2352)
	for i := 0; i < count; i++ {
		if _, err := d.f.ReadAt(s, int64(n+i)*2352); err != nil && err != io.EOF {
			return nil, err
		}
		if s[15] == 1 {
			out = append(out, s[16:16+2048]...)
		} else {
			out = append(out, s[24:24+2048]...)
		}
	}
	return out, nil
}

func le32(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 | int(b[3])<<24 }

// Files lists every file on the disc.
func (d *Disc) Files() ([]File, error) {
	var out []File
	var walk func(rec []byte, path string, depth int) error
	walk = func(rec []byte, path string, depth int) error {
		if depth > 16 {
			return nil
		}
		ext, ln := le32(rec[2:]), le32(rec[10:])
		data, err := d.sectors(ext, (ln+2047)/2048)
		if err != nil {
			return err
		}
		data = data[:min(ln, len(data))]
		for p := 0; p < len(data); {
			l := int(data[p])
			if l == 0 {
				p = (p/2048 + 1) * 2048
				continue
			}
			if p+l > len(data) || l < 34 {
				break
			}
			r := data[p : p+l]
			p += l
			nl := int(r[32])
			if 33+nl > len(r) {
				continue
			}
			raw := r[33 : 33+nl]
			if nl == 1 && (raw[0] == 0 || raw[0] == 1) {
				continue
			}
			var name string
			if d.jol {
				u := make([]uint16, nl/2)
				for i := range u {
					u[i] = uint16(raw[2*i])<<8 | uint16(raw[2*i+1])
				}
				name = string(utf16.Decode(u))
			} else {
				name = string(raw)
			}
			if i := strings.IndexByte(name, ';'); i >= 0 {
				name = name[:i]
			}
			full := path + "/" + name
			if r[25]&2 != 0 {
				if err := walk(r, full, depth+1); err != nil {
					return err
				}
				continue
			}
			out = append(out, File{Path: full, Size: le32(r[10:]), extent: le32(r[2:])})
		}
		return nil
	}
	return out, walk(d.root, "", 0)
}

// Read returns a file's contents.
func (d *Disc) Read(f File) ([]byte, error) {
	b, err := d.sectors(f.extent, (f.Size+2047)/2048)
	if err != nil {
		return nil, err
	}
	return b[:f.Size], nil
}
