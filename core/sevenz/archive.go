package sevenz

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"unicode/utf16"
)

// File is one file in an archive.
type File struct {
	Name string
	Size int64
	CRC  uint32
	Dir  bool

	folder int   // which folder holds it (-1: empty file)
	offset int64 // where it starts in the folder's output
	hasCRC bool
}

// Reader is an open archive.
type Reader struct {
	f       io.ReaderAt
	closer  io.Closer
	Files   []File
	folders []folder
	packPos []int64 // start of each folder's packed data
	packLen []int64
}

type coder struct {
	id    []byte
	props []byte
}

type folder struct {
	coders  []coder
	unpack  int64
	crc     uint32
	hasCRC  bool
	streams int
}

var sig = []byte{'7', 'z', 0xBC, 0xAF, 0x27, 0x1C}

// IsArchive reports whether the file starts like a 7z archive.
func IsArchive(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 6)
	_, err = io.ReadFull(f, b)
	return err == nil && bytes.Equal(b, sig)
}

// Complete reports whether a 7z archive's file is as long as its start
// header says (the directory comes last, so a download cut short loses it).
// Only the first 32 bytes are read.
func Complete(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	h := make([]byte, 32)
	if _, err := io.ReadFull(f, h); err != nil || !bytes.Equal(h[:6], sig) {
		return false
	}
	off := int64(binary.LittleEndian.Uint64(h[12:]))
	n := int64(binary.LittleEndian.Uint64(h[20:]))
	return off >= 0 && n > 0 && 32+off+n <= fi.Size()
}

// Open opens an archive file.
func Open(path string) (*Reader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	r, err := NewReader(f, fi.Size())
	if err != nil {
		f.Close()
		return nil, err
	}
	r.closer = f
	return r, nil
}

// Close closes the archive file.
func (r *Reader) Close() error {
	if r.closer != nil {
		return r.closer.Close()
	}
	return nil
}

// ErrIncomplete means the archive was cut short, as by an unfinished
// download.
var ErrIncomplete = errors.New("the archive is incomplete (cut short, as by an unfinished download)")

// NewReader reads an archive's directory.
func NewReader(f io.ReaderAt, size int64) (*Reader, error) {
	h := make([]byte, 32)
	if _, err := f.ReadAt(h, 0); err != nil || !bytes.Equal(h[:6], sig) {
		return nil, errors.New("not a 7z archive")
	}
	off := int64(binary.LittleEndian.Uint64(h[12:]))
	n := int64(binary.LittleEndian.Uint64(h[20:]))
	if off < 0 || n <= 0 || n > 64<<20 || 32+off+n > size {
		return nil, ErrIncomplete
	}
	hb := make([]byte, n)
	if _, err := f.ReadAt(hb, 32+off); err != nil {
		return nil, err
	}
	if crc32.ChecksumIEEE(hb) != binary.LittleEndian.Uint32(h[28:]) {
		return nil, errors.New("7z: the archive's directory is damaged")
	}
	r := &Reader{f: f}
	for hb[0] == 0x17 { // the directory itself is packed
		p := &parser{b: hb, i: 1}
		si, err := p.streams()
		if err != nil {
			return nil, err
		}
		var out bytes.Buffer
		if len(si.folders) != 1 {
			return nil, errors.New("7z: unexpected packed directory")
		}
		pos := 32 + si.packPos
		if err := r.unpackFolder(si.folders[0], pos, si.packLen[0], &out); err != nil {
			return nil, err
		}
		hb = out.Bytes()
	}
	if hb[0] != 0x01 {
		return nil, errors.New("7z: unknown directory format")
	}
	if err := r.parseHeader(hb[1:]); err != nil {
		return nil, err
	}
	return r, nil
}

type parser struct {
	b   []byte
	i   int
	err error
}

func (p *parser) byte_() byte {
	if p.i >= len(p.b) {
		p.err = errData
		return 0
	}
	c := p.b[p.i]
	p.i++
	return c
}

func (p *parser) num() int64 {
	first := p.byte_()
	mask := byte(0x80)
	var v uint64
	for n := 0; n < 8; n++ {
		if first&mask == 0 {
			hi := uint64(first & (mask - 1))
			return int64(v | hi<<(8*n))
		}
		v |= uint64(p.byte_()) << (8 * n)
		mask >>= 1
	}
	return int64(v)
}

func (p *parser) bytes(n int64) []byte {
	if n < 0 || int64(p.i)+n > int64(len(p.b)) {
		p.err = errData
		return nil
	}
	b := p.b[p.i : p.i+int(n)]
	p.i += int(n)
	return b
}

func (p *parser) bits(n int) []bool {
	out := make([]bool, n)
	var cur, mask byte
	for k := range out {
		if mask == 0 {
			cur, mask = p.byte_(), 0x80
		}
		out[k] = cur&mask != 0
		mask >>= 1
	}
	return out
}

// defined reads an "all defined" byte followed (if 0) by a bit vector.
func (p *parser) defined(n int) []bool {
	if p.byte_() != 0 {
		d := make([]bool, n)
		for k := range d {
			d[k] = true
		}
		return d
	}
	return p.bits(n)
}

type streamsInfo struct {
	packPos  int64
	packLen  []int64
	folders  []folder
	subNums  []int
	subSizes []int64
	subCRC   []uint32
	subHas   []bool
}

func (p *parser) streams() (*streamsInfo, error) {
	s := &streamsInfo{}
	for p.err == nil {
		switch t := p.byte_(); t {
		case 0x00:
			return s, p.err
		case 0x06: // pack info
			s.packPos = p.num()
			n := int(p.num())
			for p.err == nil {
				tt := p.byte_()
				if tt == 0 {
					break
				}
				switch tt {
				case 0x09:
					for k := 0; k < n; k++ {
						s.packLen = append(s.packLen, p.num())
					}
				case 0x0A:
					d := p.defined(n)
					for _, ok := range d {
						if ok {
							p.bytes(4)
						}
					}
				default:
					return nil, fmt.Errorf("7z: pack info %x", tt)
				}
			}
		case 0x07: // folders
			if p.byte_() != 0x0B {
				return nil, errData
			}
			nf := int(p.num())
			if p.byte_() != 0 {
				return nil, errors.New("7z: external folders are not supported")
			}
			for k := 0; k < nf && p.err == nil; k++ {
				var f folder
				nc := int(p.num())
				nout, nin := 0, 0
				for c := 0; c < nc; c++ {
					fl := p.byte_()
					id := p.bytes(int64(fl & 15))
					ni, no := 1, 1
					if fl&0x10 != 0 {
						ni, no = int(p.num()), int(p.num())
					}
					var props []byte
					if fl&0x20 != 0 {
						props = p.bytes(p.num())
					}
					f.coders = append(f.coders, coder{id, props})
					nin += ni
					nout += no
				}
				for b := 0; b < nout-1; b++ {
					p.num()
					p.num()
				}
				if packed := nin - (nout - 1); packed > 1 {
					for b := 0; b < packed; b++ {
						p.num()
					}
				}
				f.streams = nout
				s.folders = append(s.folders, f)
			}
			if p.byte_() != 0x0C {
				return nil, errData
			}
			for k := range s.folders {
				for o := 0; o < s.folders[k].streams; o++ {
					s.folders[k].unpack = p.num() // the last is the folder's output
				}
			}
			for p.err == nil {
				tt := p.byte_()
				if tt == 0 {
					break
				}
				if tt != 0x0A {
					return nil, fmt.Errorf("7z: folder info %x", tt)
				}
				d := p.defined(len(s.folders))
				for k, ok := range d {
					if ok {
						s.folders[k].crc = binary.LittleEndian.Uint32(p.bytes(4))
						s.folders[k].hasCRC = true
					}
				}
			}
		case 0x08: // files within folders
			s.subNums = make([]int, len(s.folders))
			for k := range s.subNums {
				s.subNums[k] = 1
			}
			sawSizes := false
			for p.err == nil {
				tt := p.byte_()
				if tt == 0 {
					break
				}
				switch tt {
				case 0x0D:
					for k := range s.subNums {
						s.subNums[k] = int(p.num())
					}
				case 0x09:
					sawSizes = true
					for k, f := range s.folders {
						if s.subNums[k] == 0 {
							continue
						}
						var tot int64
						for j := 0; j < s.subNums[k]-1; j++ {
							v := p.num()
							s.subSizes = append(s.subSizes, v)
							tot += v
						}
						s.subSizes = append(s.subSizes, f.unpack-tot)
					}
				case 0x0A:
					n := 0
					for k, c := range s.subNums {
						if c == 1 && s.folders[k].hasCRC {
							continue
						}
						n += c
					}
					d := p.defined(n)
					crcs := make([]uint32, n)
					for j, ok := range d {
						if ok {
							crcs[j] = binary.LittleEndian.Uint32(p.bytes(4))
						}
					}
					// spread over every file, folder CRCs filling in single-file folders
					j := 0
					for k, c := range s.subNums {
						if c == 1 && s.folders[k].hasCRC {
							s.subCRC = append(s.subCRC, s.folders[k].crc)
							s.subHas = append(s.subHas, true)
							continue
						}
						for x := 0; x < c; x++ {
							s.subCRC = append(s.subCRC, crcs[j])
							s.subHas = append(s.subHas, d[j])
							j++
						}
					}
				default:
					return nil, fmt.Errorf("7z: substream info %x", tt)
				}
			}
			if !sawSizes {
				for k, f := range s.folders {
					if s.subNums[k] == 1 {
						s.subSizes = append(s.subSizes, f.unpack)
					}
				}
			}
		default:
			return nil, fmt.Errorf("7z: streams info %x", t)
		}
	}
	return s, p.err
}

func (r *Reader) parseHeader(b []byte) error {
	p := &parser{b: b}
	var si *streamsInfo
	var names []string
	var empty, emptyFile []bool
	nf := 0
	for p.err == nil {
		t := p.byte_()
		if t == 0 {
			break
		}
		switch t {
		case 0x04:
			var err error
			if si, err = p.streams(); err != nil {
				return err
			}
		case 0x05:
			nf = int(p.num())
			for p.err == nil {
				pt := p.byte_()
				if pt == 0 {
					break
				}
				body := p.bytes(p.num())
				q := &parser{b: body}
				switch pt {
				case 0x0E:
					empty = q.bits(nf)
				case 0x0F:
					ne := 0
					for _, e := range empty {
						if e {
							ne++
						}
					}
					emptyFile = q.bits(ne)
				case 0x11:
					if q.byte_() != 0 {
						return errors.New("7z: external names are not supported")
					}
					u := make([]uint16, 0, len(body)/2)
					for q.i+1 < len(body) {
						c := uint16(body[q.i]) | uint16(body[q.i+1])<<8
						q.i += 2
						if c == 0 {
							names = append(names, string(utf16.Decode(u)))
							u = u[:0]
							continue
						}
						u = append(u, c)
					}
				}
			}
		default:
			return fmt.Errorf("7z: header %x", t)
		}
	}
	if p.err != nil {
		return p.err
	}
	if si == nil {
		si = &streamsInfo{}
	}
	if si.subNums == nil {
		si.subNums = make([]int, len(si.folders))
		for k := range si.folders {
			si.subNums[k] = 1
			si.subSizes = append(si.subSizes, si.folders[k].unpack)
		}
	}
	pos := 32 + si.packPos
	for k := range si.folders {
		r.packPos = append(r.packPos, pos)
		if k >= len(si.packLen) {
			return errData
		}
		r.packLen = append(r.packLen, si.packLen[k])
		pos += si.packLen[k]
	}
	r.folders = si.folders
	fold, inFold, sub := 0, 0, 0
	var off int64
	ei := 0
	for k := 0; k < nf; k++ {
		f := File{folder: -1}
		if k < len(names) {
			f.Name = names[k]
		}
		if k < len(empty) && empty[k] {
			f.Dir = ei >= len(emptyFile) || !emptyFile[ei]
			ei++
			r.Files = append(r.Files, f)
			continue
		}
		for fold < len(si.subNums) && inFold >= si.subNums[fold] {
			fold, inFold, off = fold+1, 0, 0
		}
		if fold >= len(si.folders) || sub >= len(si.subSizes) {
			return errData
		}
		f.folder, f.offset, f.Size = fold, off, si.subSizes[sub]
		if sub < len(si.subHas) && si.subHas[sub] {
			f.CRC, f.hasCRC = si.subCRC[sub], true
		}
		off += f.Size
		inFold++
		sub++
		r.Files = append(r.Files, f)
	}
	return nil
}

func (r *Reader) unpackFolder(f folder, pos, n int64, out io.Writer) error {
	if len(f.coders) != 1 {
		return errors.New("7z: this archive uses a filter Hopper can't unpack (more than one coder)")
	}
	in := make([]byte, n)
	if _, err := r.f.ReadAt(in, pos); err != nil {
		if errors.Is(err, io.EOF) {
			return ErrIncomplete
		}
		return err
	}
	c := f.coders[0]
	switch {
	case bytes.Equal(c.id, []byte{0x21}):
		return DecodeLZMA2(c.props, in, f.unpack, out)
	case bytes.Equal(c.id, []byte{3, 1, 1}):
		return DecodeLZMA(c.props, in, f.unpack, out)
	case bytes.Equal(c.id, []byte{0}):
		_, err := out.Write(in[:min(int64(len(in)), f.unpack)])
		return err
	}
	return fmt.Errorf("7z: the archive uses a method Hopper can't unpack (coder %x); re-pack it with LZMA or LZMA2", c.id)
}

// Extract writes every file of one folder through the files' writers:
// open is asked for a writer for each file (nil to skip it). Files are
// checked against their CRC.
func (r *Reader) extractFolder(k int, open func(f *File) (io.Writer, error)) error {
	var files []*File
	for i := range r.Files {
		if r.Files[i].folder == k {
			files = append(files, &r.Files[i])
		}
	}
	sp := &splitter{files: files, open: open}
	if err := r.unpackFolder(r.folders[k], r.packPos[k], r.packLen[k], sp); err != nil {
		return err
	}
	return sp.finish()
}

// Extract unpacks every file; open gives a writer for each (nil skips it).
func (r *Reader) Extract(open func(f *File) (io.Writer, error)) error {
	for k := range r.folders {
		if err := r.extractFolder(k, open); err != nil {
			return err
		}
	}
	return nil
}

type splitter struct {
	files []*File
	open  func(*File) (io.Writer, error)
	cur   int
	done  int64
	w     io.Writer
	crc   uint32
	err   error
}

func (s *splitter) start() {
	for s.cur < len(s.files) && s.files[s.cur].Size == 0 {
		if w, err := s.open(s.files[s.cur]); err != nil {
			s.err = err
		} else if c, ok := w.(io.Closer); ok && w != nil {
			c.Close()
		}
		s.cur++
	}
	if s.cur < len(s.files) {
		s.w, s.err = s.open(s.files[s.cur])
		s.done, s.crc = 0, 0
	}
}

func (s *splitter) Write(p []byte) (int, error) {
	n := len(p)
	if s.w == nil && s.cur == 0 && s.done == 0 {
		s.start()
	}
	for len(p) > 0 && s.err == nil {
		if s.cur >= len(s.files) {
			return n, nil
		}
		f := s.files[s.cur]
		k := int(min(int64(len(p)), f.Size-s.done))
		s.crc = crc32.Update(s.crc, crc32.IEEETable, p[:k])
		if s.w != nil {
			if _, err := s.w.Write(p[:k]); err != nil {
				s.err = err
				break
			}
		}
		s.done += int64(k)
		p = p[k:]
		if s.done == f.Size {
			if f.hasCRC && s.crc != f.CRC {
				s.err = fmt.Errorf("7z: %s is damaged (CRC check failed)", f.Name)
				break
			}
			if c, ok := s.w.(io.Closer); ok && s.w != nil {
				c.Close()
			}
			s.w = nil
			s.cur++
			s.start()
		}
	}
	return n, s.err
}

func (s *splitter) finish() error {
	if s.err != nil {
		return s.err
	}
	if s.w == nil && s.cur == 0 && len(s.files) > 0 {
		s.start()
	}
	if s.cur < len(s.files) {
		return ErrIncomplete
	}
	return nil
}
