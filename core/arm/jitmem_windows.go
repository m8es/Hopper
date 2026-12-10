//go:build amd64

package arm

import (
	"syscall"
	"unsafe"
)

var procVirtualAlloc = syscall.NewLazyDLL("kernel32.dll").NewProc("VirtualAlloc")

// jitAlloc gives n bytes of memory code can be written to and run from.
func jitAlloc(n int) []byte {
	const memCommitReserve, pageExecuteReadWrite = 0x3000, 0x40
	p, _, _ := procVirtualAlloc.Call(0, uintptr(n), memCommitReserve, pageExecuteReadWrite)
	if p == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(p)), n)
}
