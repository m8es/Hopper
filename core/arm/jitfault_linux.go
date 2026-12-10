//go:build amd64

package arm

// (Faults in translated code are Go's to report here: see the Windows
// file.)
func jitWatchFaults(mem []byte) {}

func jitFaultNotes() (rip uintptr, code uint32, addr uintptr) { return }
