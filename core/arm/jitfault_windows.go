//go:build amd64

package arm

import (
	"encoding/binary"
	"sync"
	"syscall"
	"unsafe"
)

// A fault inside translated code (an address outside memory, say, that a
// check missed) would end Hopper without a word: Windows can't unwind
// from code it knows nothing about on a stack that isn't the thread's
// own, so Go's own handler never gets to report it. A handler of ours,
// first in line, catches any exception whose address is in the code
// arena, notes it, and has the thread go on at a few instructions that
// take it back to jitCall with R10 = 2; run then stops the CPU and says
// what happened.

var (
	faultOnce sync.Once
	faultPage []byte // the handler, the way back, and its notes
)

const (
	faultStub = 0x80  // the way back to jitCall
	faultData = 0x100 // arena's start, its end, the stub; then what was caught: where, what, the address touched, how often
)

// jitWatchFaults has exceptions in mem caught (those of the arena made
// last, when there are several).
func jitWatchFaults(mem []byte) {
	faultOnce.Do(func() {
		p := jitAlloc(4096)
		if p == nil {
			return
		}
		data := uint64(uintptr(unsafe.Pointer(&p[faultData])))
		var c []byte
		b := func(bs ...byte) { c = append(c, bs...) }
		b(0x48, 0x8B, 0x01)                         // mov rax, [rcx]: the exception record
		b(0x48, 0x8B, 0x51, 0x08)                   // mov rdx, [rcx+8]: the thread's registers
		b(0x4C, 0x8B, 0x82, 0xF8, 0x00, 0x00, 0x00) // mov r8, [rdx+0xF8]: its RIP
		b(0x49, 0xB9)                               // mov r9, the notes
		c = binary.LittleEndian.AppendUint64(c, data)
		b(0x4D, 0x3B, 0x01) // cmp r8, [r9]
		b(0x72, 0)          // jb pass
		j1 := len(c)
		b(0x4D, 0x3B, 0x41, 0x08) // cmp r8, [r9+8]
		b(0x73, 0)                // jae pass
		j2 := len(c)
		b(0x4D, 0x89, 0x41, 0x18)                   // mov [r9+0x18], r8
		b(0x44, 0x8B, 0x10)                         // mov r10d, [rax]: the exception's code
		b(0x4D, 0x89, 0x51, 0x20)                   // mov [r9+0x20], r10
		b(0x4C, 0x8B, 0x50, 0x28)                   // mov r10, [rax+0x28]: the address touched
		b(0x4D, 0x89, 0x51, 0x28)                   // mov [r9+0x28], r10
		b(0x49, 0xFF, 0x41, 0x30)                   // inc qword [r9+0x30]
		b(0x4D, 0x8B, 0x51, 0x10)                   // mov r10, [r9+0x10]: the way back
		b(0x4C, 0x89, 0x92, 0xF8, 0x00, 0x00, 0x00) // mov [rdx+0xF8], r10
		b(0xB8, 0xFF, 0xFF, 0xFF, 0xFF)             // mov eax, -1: go on (there)
		b(0xC3)
		c[j1-1], c[j2-1] = byte(len(c)-j1), byte(len(c)-j2)
		b(0x31, 0xC0) // pass: xor eax, eax: not ours
		b(0xC3)
		copy(p, c)
		copy(p[faultStub:], []byte{0x41, 0xBA, 2, 0, 0, 0, 0x4C, 0x89, 0xFC, 0xC3}) // mov r10d, 2; mov rsp, r15; ret
		binary.LittleEndian.PutUint64(p[faultData+0x10:], uint64(uintptr(unsafe.Pointer(&p[faultStub]))))
		faultPage = p
		syscall.NewLazyDLL("kernel32.dll").NewProc("AddVectoredExceptionHandler").Call(1, uintptr(unsafe.Pointer(&p[0])))
	})
	if faultPage == nil {
		return
	}
	lo := uint64(uintptr(unsafe.Pointer(&mem[0])))
	binary.LittleEndian.PutUint64(faultPage[faultData:], lo)
	binary.LittleEndian.PutUint64(faultPage[faultData+8:], lo+uint64(len(mem)))
}

// jitFaultNotes gives what the handler caught last: where the code was,
// the exception's code, and the address it touched.
func jitFaultNotes() (rip uintptr, code uint32, addr uintptr) {
	if faultPage == nil {
		return
	}
	d := faultPage[faultData:]
	return uintptr(binary.LittleEndian.Uint64(d[0x18:])), binary.LittleEndian.Uint32(d[0x20:]), uintptr(binary.LittleEndian.Uint64(d[0x28:]))
}
