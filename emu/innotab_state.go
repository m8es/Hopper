package emu

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// InnoTab 2 save states. The file holds, in order:
//
//	"HopperIT2State\x00\x01"
//	details (StateInfo as JSON), with a 32-bit length
//	a thumbnail: width and height (16 bits each) and RGBA pixels
//	the machine (gpl32900's SaveState), with a 64-bit length
//	the built-in storage as far as it differs from the dump: 64 KB pieces,
//	  each a 64-bit piece number and its bytes, compressed
//
// Loading puts the storage back exactly as it was, so the tablet and its
// files agree; the change is saved to Storage like any other.

const itStateMagic = "HopperIT2State\x00\x01"

func (s *Session) innotabSave(path, version string, done func(error)) bool {
	s.mu.Lock()
	if s.off {
		s.mu.Unlock()
		return false
	}
	c := s.it
	var mach bytes.Buffer
	if err := c.m.SaveState(&mach); err != nil {
		s.mu.Unlock()
		if done != nil {
			done(err)
		}
		return false
	}
	ov := c.disk.Overlay()
	info := StateInfo{Version: version, Cart: s.cartName, Saved: time.Now(), Uptime: float64(c.m.NowNS) / 1e9}
	s.fmu.Lock()
	tw, th, thumb := halfThumb(c.pix, 480, 272)
	s.fmu.Unlock()
	s.mu.Unlock()
	meta, _ := json.Marshal(info)
	go func() {
		err := func() error {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			f, err := os.Create(path + ".tmp")
			if err != nil {
				return err
			}
			w := bufio.NewWriterSize(f, 1<<20)
			le := func(v any) { binary.Write(w, binary.LittleEndian, v) }
			w.WriteString(itStateMagic)
			le(uint32(len(meta)))
			w.Write(meta)
			le(uint16(tw))
			le(uint16(th))
			w.Write(thumb)
			le(uint64(mach.Len()))
			w.Write(mach.Bytes())
			var disk bytes.Buffer
			zw := gzip.NewWriter(&disk)
			keys := make([]int64, 0, len(ov))
			for ci := range ov {
				keys = append(keys, ci)
			}
			sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
			for _, ci := range keys {
				binary.Write(zw, binary.LittleEndian, ci)
				zw.Write(ov[ci])
			}
			zw.Close()
			le(uint64(disk.Len()))
			w.Write(disk.Bytes())
			if err := w.Flush(); err != nil {
				f.Close()
				os.Remove(path + ".tmp")
				return err
			}
			if err := f.Close(); err != nil {
				os.Remove(path + ".tmp")
				return err
			}
			return os.Rename(path+".tmp", path)
		}()
		if done != nil {
			done(err)
		}
	}()
	return true
}

// halfThumb shrinks an RGBA picture to half its size.
func halfThumb(pix []byte, w, h int) (int, int, []byte) {
	tw, th := w/2, h/2
	out := make([]byte, tw*th*4)
	if len(pix) < w*h*4 {
		return tw, th, out
	}
	for y := 0; y < th; y++ {
		for x := 0; x < tw; x++ {
			copy(out[(y*tw+x)*4:(y*tw+x)*4+4], pix[((2*y)*w+2*x)*4:])
		}
	}
	return tw, th, out
}

// readITStateHead reads a state's details and thumbnail, leaving r at the
// machine; ok is false when the file is not an InnoTab 2 state.
func readITStateHead(r io.Reader) (info *StateInfo, ok bool, err error) {
	magic := make([]byte, len(itStateMagic))
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != itStateMagic {
		return nil, false, nil
	}
	var n uint32
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil || n > 1<<20 {
		return nil, true, errors.New("the save state file is damaged")
	}
	meta := make([]byte, n)
	if _, err := io.ReadFull(r, meta); err != nil {
		return nil, true, errors.New("the save state file is damaged")
	}
	info = &StateInfo{}
	json.Unmarshal(meta, info)
	var wh [2]uint16
	if err := binary.Read(r, binary.LittleEndian, &wh); err != nil || int(wh[0])*int(wh[1]) > 1<<20 {
		return nil, true, errors.New("the save state file is damaged")
	}
	info.ThumbW, info.ThumbH = int(wh[0]), int(wh[1])
	info.Thumb = make([]byte, info.ThumbW*info.ThumbH*4)
	if _, err := io.ReadFull(r, info.Thumb); err != nil {
		return nil, true, errors.New("the save state file is damaged")
	}
	return info, true, nil
}

func (s *Session) innotabLoad(path, cartDir string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	info, ok, err := readITStateHead(r)
	if !ok {
		return "", errors.New("this is not an InnoTab 2 save state")
	}
	if err != nil {
		return "", err
	}
	section := func() ([]byte, error) {
		var n uint64
		if err := binary.Read(r, binary.LittleEndian, &n); err != nil || n > 4<<30 {
			return nil, errors.New("the save state file is damaged")
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(r, b); err != nil {
			return nil, errors.New("the save state file is damaged")
		}
		return b, nil
	}
	mach, err := section()
	if err != nil {
		return "", err
	}
	diskZ, err := section()
	if err != nil {
		return "", err
	}
	ov := map[int64][]byte{}
	zr, err := gzip.NewReader(bytes.NewReader(diskZ))
	if err != nil {
		return "", errors.New("the save state file is damaged")
	}
	for {
		var ci int64
		if err := binary.Read(zr, binary.LittleEndian, &ci); err == io.EOF {
			break
		} else if err != nil {
			return "", errors.New("the save state file is damaged")
		}
		c := make([]byte, 64<<10)
		if _, err := io.ReadFull(zr, c); err != nil {
			return "", errors.New("the save state file is damaged")
		}
		ov[ci] = c
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.it
	if info.Cart != s.cartName {
		if info.Cart == "" {
			return "", errors.New("this state was saved with no cartridge in; take the cartridge out first")
		}
		p := filepath.Join(cartDir, info.Cart)
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("this state needs the cartridge file %q in the Cartridges folder", info.Cart)
		}
		if err := c.insert(p); err != nil {
			return "", err
		}
		s.cartName = info.Cart
	}
	if err := c.m.LoadState(bytes.NewReader(mach)); err != nil {
		return "", err
	}
	c.disk.SetOverlay(ov)
	c.save(false)
	c.touched = true
	s.setOff(false)
	s.amu.Lock()
	s.abuf = s.abuf[:0]
	s.amu.Unlock()
	return info.Cart, nil
}
