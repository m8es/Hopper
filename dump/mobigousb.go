package dump

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"
)

// The MobiGo 2's USB file link. Plugged into a PC, the console is a USB
// drive (VTECH USB-MSDC DISK A) whose FAT16 volume is only a front: behind
// its first data sector is a "mailbox" through which VTech's PC software
// reads and writes the console's own files. Facts from MaxNiftyNine's
// MobiGo2HomebrewManager (device.py, MIT) and Hopper's own tests of the
// firmware:
//
//   - The mailbox sits at the volume's first data sector (reserved sectors +
//     FATs + root folder), here called base.
//   - To send, write a 512-byte setup sector (big-endian 0x00280000, bytes 06
//     00, big-endian count of 512-byte blocks) to base+0x3D2A, then the data
//     to base+0x3C00. To receive, write the setup to base+0x3D28 and read
//     base+0x3B00.
//   - A request is a 512-byte block: a 32-bit command, then arguments. Paths
//     are ASCII from byte 4 (at most 42 characters). The answer starts with a
//     16-bit status, negative for failure.
//   - Commands: 2 open (mode at byte 46: 1 read, 2 write; makes the file),
//     3 read (handle at 4, byte count at 8: the data then a status block),
//     4 write (the same, the data sent after the request), 5 close (handle at
//     4), 6 list a folder (18 entries of 28 bytes a block) and 7 go on listing
//     (after the token of the last entry), 8 delete, 9 size (at 4), 0x0C seek
//     (offset at 4, handle at 8), 0x0D truncate (handle at 4).
//   - Files must have an even length; names are 8.3.

// sectorIO is raw access to the console's drive.
type sectorIO interface {
	ReadAt(p []byte, off int64) (int, error)
	WriteAt(p []byte, off int64) (int, error)
}

// MobiGoLink talks to a connected MobiGo 2.
type MobiGoLink struct {
	dev  sectorIO
	base int64 // the mailbox's first sector
	wait time.Duration
}

const mgBlock = 512

func newMobiGoLink(dev sectorIO) (*MobiGoLink, error) {
	boot := make([]byte, mgBlock)
	if _, err := dev.ReadAt(boot, 0); err != nil {
		return nil, err
	}
	bps := int(binary.LittleEndian.Uint16(boot[11:]))
	res := int64(binary.LittleEndian.Uint16(boot[14:]))
	nfat := int64(boot[16])
	rootN := int64(binary.LittleEndian.Uint16(boot[17:]))
	spf := int64(binary.LittleEndian.Uint16(boot[22:]))
	if bps != mgBlock || res == 0 || nfat == 0 || spf == 0 || string(boot[54:62]) != "FAT16   " || boot[510] != 0x55 || boot[511] != 0xaa {
		return nil, errors.New("this drive is not a MobiGo 2 (its volume is not the one the MobiGo shows)")
	}
	return &MobiGoLink{dev: dev, base: res + nfat*spf + (rootN*32+mgBlock-1)/mgBlock, wait: 50 * time.Millisecond}, nil
}

func mgSetup(size int) []byte {
	s := make([]byte, mgBlock)
	binary.BigEndian.PutUint32(s, 0x00280000)
	s[4], s[5] = 6, 0
	binary.BigEndian.PutUint16(s[6:], uint16((size+mgBlock-1)/mgBlock))
	return s
}

func (l *MobiGoLink) at(lba int64) int64 { return (l.base + lba) * mgBlock }

func (l *MobiGoLink) send(data []byte) error {
	if _, err := l.dev.WriteAt(mgSetup(len(data)), l.at(0x3D2A)); err != nil {
		return err
	}
	_, err := l.dev.WriteAt(data, l.at(0x3C00))
	return err
}

func (l *MobiGoLink) recv(size int) ([]byte, error) {
	if _, err := l.dev.WriteAt(mgSetup(size), l.at(0x3D28)); err != nil {
		return nil, err
	}
	b := make([]byte, size)
	_, err := l.dev.ReadAt(b, l.at(0x3B00))
	return b, err
}

func mgRequest(cmd uint32) []byte {
	r := make([]byte, mgBlock)
	binary.LittleEndian.PutUint32(r, cmd)
	return r
}

func mgPath(r []byte, path string, limit int) error {
	p := strings.ReplaceAll(path, "/", `\`)
	if p == "" || len(p) > limit {
		return fmt.Errorf("path too long for the MobiGo: %s", path)
	}
	for _, c := range []byte(p) {
		if c < 0x20 || c > 0x7e {
			return fmt.Errorf("the MobiGo takes only plain ASCII names: %s", path)
		}
	}
	copy(r[4:], p)
	return nil
}

func status(b []byte) int { return int(int16(binary.LittleEndian.Uint16(b))) }

func (l *MobiGoLink) exchange(r []byte) ([]byte, error) {
	if err := l.send(r); err != nil {
		return nil, err
	}
	time.Sleep(l.wait)
	return l.recv(mgBlock)
}

func (l *MobiGoLink) simple(r []byte, what string) (int, error) {
	a, err := l.exchange(r)
	if err != nil {
		return 0, err
	}
	if s := status(a); s < 0 {
		return s, fmt.Errorf("the MobiGo could not do it: %s (status %d)", what, s)
	}
	return status(a), nil
}

// MobiGoEntry is a file or folder on the console.
type MobiGoEntry struct {
	Name string
	Size uint32
	Dir  bool
}

// List lists a folder ("A:\BUNDLE\G1").
func (l *MobiGoLink) List(path string) ([]MobiGoEntry, error) {
	r := mgRequest(6)
	if err := mgPath(r, path, 30); err != nil {
		return nil, err
	}
	var out []MobiGoEntry
	for pages := 0; pages < 100; pages++ {
		page, err := l.exchange(r)
		if err != nil {
			return nil, err
		}
		n, last := 0, int32(-1)
		for off := 0; off+28 <= mgBlock; off += 28 {
			tok := int32(int16(binary.LittleEndian.Uint16(page[off:])))
			if tok < 0 {
				break
			}
			name := string(bytes.TrimRight(page[off+4:off+18], "\x00"))
			if i := bytes.IndexByte([]byte(name), 0); i >= 0 {
				name = name[:i]
			}
			out = append(out, MobiGoEntry{Name: name, Size: binary.LittleEndian.Uint32(page[off+24:]),
				Dir: binary.LittleEndian.Uint16(page[off+18:]) != 1})
			n++
			last = tok
		}
		if n < 18 {
			return out, nil
		}
		r = mgRequest(7)
		binary.LittleEndian.PutUint32(r[4:], uint32(last))
	}
	return out, nil
}

func (l *MobiGoLink) open(path string, mode uint16) (int, error) {
	r := mgRequest(2)
	if err := mgPath(r, path, 42); err != nil {
		return 0, err
	}
	binary.LittleEndian.PutUint16(r[46:], mode)
	return l.simple(r, "open "+path)
}

func (l *MobiGoLink) handleCmd(cmd uint32, h int, what string) error {
	r := mgRequest(cmd)
	binary.LittleEndian.PutUint16(r[4:], uint16(h))
	_, err := l.simple(r, what)
	return err
}

func (l *MobiGoLink) seek(h int, off uint32) error {
	r := mgRequest(0x0C)
	binary.LittleEndian.PutUint32(r[4:], off)
	binary.LittleEndian.PutUint16(r[8:], uint16(h))
	_, err := l.simple(r, "seek")
	return err
}

// Size gives a file's size, or ok false when there is none.
func (l *MobiGoLink) Size(path string) (uint32, bool, error) {
	dir, name := path, ""
	if i := strings.LastIndex(path, `\`); i >= 0 {
		dir, name = path[:i], path[i+1:]
	}
	if strings.HasSuffix(dir, ":") {
		dir += `\`
	}
	ents, err := l.List(dir)
	if err != nil {
		return 0, false, err
	}
	for _, e := range ents {
		if strings.EqualFold(e.Name, name) && !e.Dir {
			return e.Size, true, nil
		}
	}
	return 0, false, nil
}

// ReadFile reads a whole file, reporting progress.
func (l *MobiGoLink) ReadFile(path string, progress func(done, total int)) ([]byte, error) {
	size, ok, err := l.Size(path)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s is not on the MobiGo", path)
	}
	h, err := l.open(path, 1)
	if err != nil {
		return nil, err
	}
	defer l.handleCmd(5, h, "close")
	if err := l.seek(h, 0); err != nil {
		return nil, err
	}
	out := make([]byte, 0, size)
	const piece = 0x10000
	for len(out) < int(size) {
		want := min(piece, (int(size)-len(out)+mgBlock-1)&^(mgBlock-1))
		r := mgRequest(3)
		binary.LittleEndian.PutUint16(r[4:], uint16(h))
		binary.LittleEndian.PutUint32(r[8:], uint32(want))
		if err := l.send(r); err != nil {
			return nil, err
		}
		data, err := l.recv(want)
		if err != nil {
			return nil, err
		}
		st, err := l.recv(mgBlock)
		if err != nil {
			return nil, err
		}
		if status(st) < 0 {
			return nil, fmt.Errorf("reading %s failed (status %d)", path, status(st))
		}
		out = append(out, data...)
		if progress != nil {
			progress(min(len(out), int(size)), int(size))
		}
	}
	return out[:size], nil
}

// WriteFile writes a whole file (made if missing), then reads it back.
func (l *MobiGoLink) WriteFile(path string, data []byte, progress func(done, total int)) error {
	if len(data)%2 != 0 {
		return fmt.Errorf("MobiGo files must have an even length (%s)", path)
	}
	h, err := l.open(path, 2)
	if err != nil {
		return err
	}
	closed := false
	defer func() {
		if !closed {
			l.handleCmd(5, h, "close")
		}
	}()
	if err := l.seek(h, 0); err != nil {
		return err
	}
	if err := l.handleCmd(0x0D, h, "truncate"); err != nil {
		return err
	}
	const piece = 0x10000
	for done := 0; done < len(data); {
		n := min(piece, len(data)-done)
		chunk := make([]byte, (n+mgBlock-1)&^(mgBlock-1))
		copy(chunk, data[done:done+n])
		r := mgRequest(4)
		binary.LittleEndian.PutUint16(r[4:], uint16(h))
		binary.LittleEndian.PutUint32(r[8:], uint32(len(chunk)))
		if err := l.send(r); err != nil {
			return err
		}
		if err := l.send(chunk); err != nil {
			return err
		}
		time.Sleep(l.wait)
		st, err := l.recv(mgBlock)
		if err != nil {
			return err
		}
		if status(st) < 0 {
			return fmt.Errorf("writing %s failed (status %d)", path, status(st))
		}
		done += n
		if progress != nil {
			progress(done, len(data))
		}
	}
	if err := l.seek(h, uint32(len(data))); err != nil {
		return err
	}
	if err := l.handleCmd(0x0D, h, "truncate"); err != nil {
		return err
	}
	closed = true
	if err := l.handleCmd(5, h, "close"); err != nil {
		return err
	}
	back, err := l.ReadFile(path, nil)
	if err != nil {
		return err
	}
	if !bytes.Equal(back, data) {
		return fmt.Errorf("%s did not read back the same from the MobiGo", path)
	}
	return nil
}

// Delete removes a file.
func (l *MobiGoLink) Delete(path string) error {
	r := mgRequest(8)
	if err := mgPath(r, path, 42); err != nil {
		return err
	}
	_, err := l.simple(r, "delete "+path)
	return err
}
