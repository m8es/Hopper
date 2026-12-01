package dump

import (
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
