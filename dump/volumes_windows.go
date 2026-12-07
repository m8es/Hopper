package dump

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

// removableVolumes lists the drive letters Windows calls removable.
func removableVolumes() ([]Volume, error) {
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
		if t, _, _ := getType.Call(uintptr(unsafe.Pointer(root))); t == 2 { // DRIVE_REMOVABLE
			out = append(out, Volume{Path: `\\.\` + l + ":", Name: l + ":"})
		}
	}
	return out, nil
}

// volumeFS names the file system of the drive holding path ("FAT32",
// "exFAT", "NTFS"), or "" when Windows does not say.
func volumeFS(path string) string {
	root := filepath.VolumeName(path) + `\`
	if len(root) < 3 {
		return ""
	}
	p, err := syscall.UTF16PtrFromString(root)
	if err != nil {
		return ""
	}
	var fs [64]uint16
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetVolumeInformationW").Call(
		uintptr(unsafe.Pointer(p)), 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(&fs[0])), uintptr(len(fs)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(fs[:])
}
