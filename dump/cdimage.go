package dump

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Copying a CD (V.Flash and V.Smile Pro discs are plain Mode 1 data CDs).
// Windows hands out only each sector's 2048 bytes of data; the other 304
// bytes of the 2352-byte raw sector (sync, header, EDC and the Reed-Solomon
// P and Q parity) follow from the data and the sector's address, so Hopper
// writes them itself. For a disc read without errors the result is the same
// BIN/CUE a raw-reading tool makes, byte for byte.

const (
	rawSector  = 2352
	dataSector = 2048
)

var (
	eccF   [256]byte
	eccB   [256]byte
	edcLUT [256]uint32
)

func init() {
	for i := 0; i < 256; i++ {
		j := byte(i << 1)
		if i&0x80 != 0 {
			j ^= 0x1D
		}
		eccF[i] = j
		eccB[byte(i)^j] = byte(i)
		e := uint32(i)
		for k := 0; k < 8; k++ {
			if e&1 != 0 {
				e = e>>1 ^ 0xD8018001
			} else {
				e >>= 1
			}
		}
		edcLUT[i] = e
	}
}

func edc(b []byte) uint32 {
	var e uint32
	for _, c := range b {
		e = e>>8 ^ edcLUT[byte(e)^c]
	}
	return e
}

func eccCompute(src []byte, majorCount, minorCount, majorMult, minorInc int, dest []byte) {
	size := majorCount * minorCount
	for major := 0; major < majorCount; major++ {
		index := (major>>1)*majorMult + major&1
		var a, b byte
		for minor := 0; minor < minorCount; minor++ {
			t := src[index]
			index += minorInc
			if index >= size {
				index -= size
			}
			a ^= t
			b ^= t
			a = eccF[a]
		}
		a = eccB[eccF[a]^b]
		dest[major] = a
		dest[major+majorCount] = a ^ b
	}
}

func bcd(n int) byte { return byte(n/10<<4 | n%10) }

// Mode1Sector builds the raw 2352-byte sector at lba (0 = the first sector
// of the disc's data, 00:02:00) around 2048 bytes of user data.
func Mode1Sector(lba int, data []byte) []byte {
	s := make([]byte, rawSector)
	copy(s, []byte{0, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0})
	a := lba + 150
	s[12], s[13], s[14], s[15] = bcd(a/4500), bcd(a/75%60), bcd(a%75), 1
	copy(s[16:16+dataSector], data)
	e := edc(s[:0x810])
	s[0x810], s[0x811], s[0x812], s[0x813] = byte(e), byte(e>>8), byte(e>>16), byte(e>>24)
	eccCompute(s[0xC:], 86, 24, 2, 86, s[0x81C:])
	eccCompute(s[0xC:], 52, 43, 86, 88, s[0x8C8:])
	return s
}

// DiscInfo is what the first sectors of a data CD say about it.
type DiscInfo struct {
	Volume  string // the ISO 9660 volume name
	VFlash  bool   // it has the V.Flash's 0SYSTEM\BOOT.BIN
	Sectors int64
}

// ReadDiscInfo reads the ISO 9660 volume descriptor (sector 16) and the root
// directory from r (2048-byte sectors).
func ReadDiscInfo(r io.ReaderAt, sectors int64) (DiscInfo, error) {
	pvd := make([]byte, dataSector)
	if _, err := r.ReadAt(pvd, 16*dataSector); err != nil {
		return DiscInfo{}, fmt.Errorf("reading the disc's first sectors: %v", err)
	}
	if pvd[0] != 1 || string(pvd[1:6]) != "CD001" {
		return DiscInfo{}, errors.New("this is not a data disc (no ISO 9660 volume)")
	}
	info := DiscInfo{Volume: strings.TrimSpace(string(pvd[40:72])), Sectors: sectors}
	if info.Sectors <= 0 {
		info.Sectors = int64(le32(pvd[80:]))
	}
	root := le32(pvd[156+2:])
	rootLen := le32(pvd[156+10:])
	if rootLen > 0 && rootLen <= 1<<16 {
		dir := make([]byte, rootLen)
		if _, err := r.ReadAt(dir, int64(root)*dataSector); err == nil {
			info.VFlash = bytes.Contains(dir, []byte("0SYSTEM"))
		}
	}
	return info, nil
}

func le32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

// WriteDiscImage copies sectors 2048-byte sectors from r into name.bin and
// name.cue in dir, building each raw sector. progress is told the sectors
// done so far. Unreadable sectors stop the copy (a damaged image would not
// be worth keeping).
func WriteDiscImage(r io.ReaderAt, sectors int64, dir, name string, progress func(done, total int64)) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	bin := filepath.Join(dir, name+".bin")
	tmp := bin + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	w := bufio.NewWriterSize(f, 1<<20)
	const chunk = 32 // sectors per read
	buf := make([]byte, chunk*dataSector)
	fail := func(err error) (string, error) {
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	for lba := int64(0); lba < sectors; lba += chunk {
		n := min(int64(chunk), sectors-lba)
		got, err := r.ReadAt(buf[:n*dataSector], lba*dataSector)
		if int64(got) < n*dataSector {
			if err == nil {
				err = io.ErrUnexpectedEOF
			}
			return fail(fmt.Errorf("the drive could not read sector %d (%v). Clean the disc and try again", lba+int64(got)/dataSector, err))
		}
		for i := int64(0); i < n; i++ {
			if _, err := w.Write(Mode1Sector(int(lba+i), buf[i*dataSector:(i+1)*dataSector])); err != nil {
				return fail(err)
			}
		}
		if progress != nil {
			progress(lba+n, sectors)
		}
	}
	if err := w.Flush(); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, bin); err != nil {
		os.Remove(tmp)
		return "", err
	}
	cue := fmt.Sprintf("FILE \"%s\" BINARY\r\n  TRACK 01 MODE1/2352\r\n    INDEX 01 00:00:00\r\n", filepath.Base(bin))
	if err := os.WriteFile(filepath.Join(dir, name+".cue"), []byte(cue), 0o644); err != nil {
		return "", err
	}
	return bin, nil
}
