package dump

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

// CDDrives lists the drive letters Windows calls CD/DVD drives.
func CDDrives() ([]Volume, error) {
	k := syscall.NewLazyDLL("kernel32.dll")
	mask, _, _ := k.NewProc("GetLogicalDrives").Call()
	getType := k.NewProc("GetDriveTypeW")
	var out []Volume
	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		l := string(rune('A' + i))
		root, _ := syscall.UTF16PtrFromString(l + `:\`)
		if t, _, _ := getType.Call(uintptr(unsafe.Pointer(root))); t == 5 { // DRIVE_CDROM
			out = append(out, Volume{Path: `\\.\` + l + ":", Name: l + ":"})
		}
	}
	return out, nil
}

// Disc is a data CD opened for reading its 2048-byte sectors.
type Disc struct {
	h       syscall.Handle
	Sectors int64 // the first track's length
	Tracks  int   // tracks on the disc (only the first, the data track, is copied)
	buf     []byte
}

const (
	ioctlCdromReadTOC = 0x00024000
	ioctlStorageCheck = 0x002D4800 // IOCTL_STORAGE_CHECK_VERIFY2
)

// OpenDisc opens the disc in the drive at path (\\.\E:).
func OpenDisc(path string) (*Disc, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("opening the drive: %v", err)
	}
	var n uint32
	if err := syscall.DeviceIoControl(h, ioctlStorageCheck, nil, 0, nil, 0, &n, nil); err != nil {
		syscall.CloseHandle(h)
		return nil, errors.New("there is no disc in the drive (or it is still spinning up)")
	}
	// the table of contents: 4 bytes, then 8 per track (MSF addresses)
	toc := make([]byte, 804)
	if err := syscall.DeviceIoControl(h, ioctlCdromReadTOC, nil, 0, &toc[0], uint32(len(toc)), &n, nil); err != nil {
		syscall.CloseHandle(h)
		return nil, fmt.Errorf("reading the disc's table of contents: %v", err)
	}
	first, last := int(toc[2]), int(toc[3])
	if last < first || first < 1 {
		syscall.CloseHandle(h)
		return nil, errors.New("the disc's table of contents is empty")
	}
	d := &Disc{h: h, Tracks: last - first + 1, buf: alignedBuf(64 * dataSector)}
	msf := func(e []byte) int64 { return int64(e[5])*4500 + int64(e[6])*75 + int64(e[7]) - 150 }
	t1 := toc[4:12]
	if t1[1]&0x04 == 0 {
		d.Close()
		return nil, errors.New("the disc's first track is music, not data: it is not a V.Flash or V.Smile Pro disc")
	}
	next := toc[12:20] // the second track, or the lead-out
	d.Sectors = msf(next) - msf(t1)
	if d.Tracks > 1 {
		d.Sectors -= 150 // the next track's 2-second pregap is not data
	}
	if d.Sectors <= 16 {
		d.Close()
		return nil, errors.New("the disc's data track is too short")
	}
	return d, nil
}

func alignedBuf(n int) []byte {
	b := make([]byte, n+4096)
	off := int(uintptr(unsafe.Pointer(&b[0])) & 4095)
	if off != 0 {
		off = 4096 - off
	}
	return b[off : off+n]
}

// ReadAt reads whole sectors (off and len(p) are multiples of 2048).
func (d *Disc) ReadAt(p []byte, off int64) (int, error) {
	done := 0
	for done < len(p) {
		want := min(len(p)-done, len(d.buf))
		pos := off + int64(done)
		lo := int32(pos)
		hi := int32(pos >> 32)
		if _, err := syscall.SetFilePointer(d.h, lo, &hi, 0); err != nil {
			return done, err
		}
		var n uint32
		if err := syscall.ReadFile(d.h, d.buf[:want], &n, nil); err != nil {
			return done, err
		}
		if n == 0 {
			return done, errors.New("end of disc")
		}
		copy(p[done:], d.buf[:n])
		done += int(n)
	}
	return done, nil
}

// Close lets the drive go.
func (d *Disc) Close() error { return syscall.CloseHandle(d.h) }
