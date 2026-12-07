package dump

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

// Raw access to the MobiGo 2's drive on Windows: the volume (\\.\E:) opened
// for reading and writing, locked and dismounted so Windows does not cache
// the mailbox sectors. Windows allows this only to an administrator.

var (
	k32                 = syscall.NewLazyDLL("kernel32.dll")
	pDeviceIoControl    = k32.NewProc("DeviceIoControl")
	pSetFilePointerEx   = k32.NewProc("SetFilePointerEx")
	pWaitForSingleObj   = k32.NewProc("WaitForSingleObject")
	pGetExitCodeProcess = k32.NewProc("GetExitCodeProcess")
	shell32             = syscall.NewLazyDLL("shell32.dll")
	pShellExecuteExW    = shell32.NewProc("ShellExecuteExW")
)

const (
	fsctlLockVolume        = 0x00090018
	fsctlDismountVolume    = 0x00090020
	fsctlAllowExtendedDASD = 0x00090083
	ioctlStorageQueryProp  = 0x002D1400
)

type winVolume struct{ h syscall.Handle }

func (v *winVolume) seek(off int64) error {
	r, _, err := pSetFilePointerEx.Call(uintptr(v.h), uintptr(off), 0, 0)
	if r == 0 {
		return err
	}
	return nil
}

// The volume reads and writes whole sectors only; transfers here are always
// multiples of 512 at sector offsets.
func (v *winVolume) ReadAt(p []byte, off int64) (int, error) {
	if err := v.seek(off); err != nil {
		return 0, err
	}
	var n uint32
	err := syscall.ReadFile(v.h, p, &n, nil)
	if err == nil && int(n) != len(p) {
		err = fmt.Errorf("short read at sector %d", off/512)
	}
	return int(n), err
}

func (v *winVolume) WriteAt(p []byte, off int64) (int, error) {
	if err := v.seek(off); err != nil {
		return 0, err
	}
	var n uint32
	err := syscall.WriteFile(v.h, p, &n, nil)
	if err == nil && int(n) != len(p) {
		err = fmt.Errorf("short write at sector %d", off/512)
	}
	return int(n), err
}

func (v *winVolume) Close() error { return syscall.CloseHandle(v.h) }

// ErrNeedAdmin says Windows refused the drive to a normal user.
var ErrNeedAdmin = errors.New("Windows lets only an administrator use the MobiGo's drive this way")

// productOf asks a drive for its vendor and product names.
func productOf(path string) string {
	p, _ := syscall.UTF16PtrFromString(path)
	h, err := syscall.CreateFile(p, 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return ""
	}
	defer syscall.CloseHandle(h)
	query := make([]byte, 12) // StorageDeviceProperty, PropertyStandardQuery
	out := make([]byte, 1024)
	var n uint32
	r, _, _ := pDeviceIoControl.Call(uintptr(h), ioctlStorageQueryProp, uintptr(unsafe.Pointer(&query[0])), uintptr(len(query)),
		uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)), uintptr(unsafe.Pointer(&n)), 0)
	if r == 0 || n < 0x24 {
		return ""
	}
	str := func(off uint32) string {
		if off == 0 || off >= n {
			return ""
		}
		e := off
		for e < n && out[e] != 0 {
			e++
		}
		return strings.TrimSpace(string(out[off:e]))
	}
	le := func(i int) uint32 {
		return uint32(out[i]) | uint32(out[i+1])<<8 | uint32(out[i+2])<<16 | uint32(out[i+3])<<24
	}
	return str(le(0x0C)) + " " + str(le(0x10)) // vendor, product
}

// openMobiGo finds the connected MobiGo 2 and opens its drive.
func openMobiGo() (*MobiGoLink, func(), error) {
	vols, err := removableVolumes()
	if err != nil {
		return nil, nil, err
	}
	// a MobiGo shows as a fixed or removable disk depending on Windows; look
	// at every drive letter's product name
	seen := map[string]bool{}
	for _, v := range vols {
		seen[v.Path] = true
	}
	for c := 'C'; c <= 'Z'; c++ {
		p := `\\.\` + string(c) + ":"
		if !seen[p] {
			vols = append(vols, Volume{Path: p, Name: string(c) + ":"})
		}
	}
	for _, v := range vols {
		if !strings.Contains(strings.ToUpper(productOf(v.Path)), "USB-MSDC DISK A") {
			continue
		}
		p, _ := syscall.UTF16PtrFromString(v.Path)
		h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE,
			syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
		if err != nil {
			if err == syscall.ERROR_ACCESS_DENIED {
				return nil, nil, ErrNeedAdmin
			}
			return nil, nil, fmt.Errorf("opening the MobiGo's drive %s: %v", v.Name, err)
		}
		var n uint32
		for _, code := range []uintptr{fsctlLockVolume, fsctlDismountVolume, fsctlAllowExtendedDASD} {
			pDeviceIoControl.Call(uintptr(h), code, 0, 0, 0, 0, uintptr(unsafe.Pointer(&n)), 0)
		}
		vol := &winVolume{h: h}
		link, err := newMobiGoLink(vol)
		if err != nil {
			vol.Close()
			return nil, nil, err
		}
		return link, func() { vol.Close() }, nil
	}
	return nil, nil, errors.New("no MobiGo 2 found: switch it on, connect it to the PC with its USB cable and wait until it shows its USB screen")
}

type shellExecuteInfo struct {
	cbSize       uint32
	fMask        uint32
	hwnd         uintptr
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     uintptr
	lpIDList     uintptr
	lpClass      *uint16
	hkeyClass    uintptr
	dwHotKey     uint32
	hIcon        uintptr
	hProcess     syscall.Handle
}

// runElevated runs Hopper again as administrator with args and waits for
// it (Windows asks the owner first). It returns the exit code.
func runElevated(args []string) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	var params []string
	for _, a := range args {
		params = append(params, syscall.EscapeArg(a))
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	par, _ := syscall.UTF16PtrFromString(strings.Join(params, " "))
	info := shellExecuteInfo{fMask: 0x40 /* SEE_MASK_NOCLOSEPROCESS */, lpVerb: verb, lpFile: file, lpParameters: par, nShow: 0}
	info.cbSize = uint32(unsafe.Sizeof(info))
	if r, _, err := pShellExecuteExW.Call(uintptr(unsafe.Pointer(&info))); r == 0 {
		return 0, fmt.Errorf("Windows did not start Hopper as administrator (%v)", err)
	}
	defer syscall.CloseHandle(info.hProcess)
	pWaitForSingleObj.Call(uintptr(info.hProcess), 0xFFFFFFFF)
	var code uint32
	pGetExitCodeProcess.Call(uintptr(info.hProcess), uintptr(unsafe.Pointer(&code)))
	return int(code), nil
}
