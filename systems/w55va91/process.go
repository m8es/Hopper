package w55va91

import (
	"bytes"
	"encoding/binary"
	"strings"
)

// Looking into the console's Linux (2.6.17) from outside: which programs
// run, and their memory. Offsets are of this kernel's task_struct, from its
// name field, and of its mm_struct.
const (
	kernBase  = 0xc0000000
	taskNext  = -0x120 // the ring of all tasks
	taskMM    = -0x104
	mmPgd     = 0x24
	mmArg     = 0x94 // where the command line starts, and after it its end
	maxTasks  = 200
	swapperAt = 0x20f02c // init_task's name in the iXL's kernel
)

// Process is a program running on the console.
type Process struct {
	Name string
	m    *Machine
	mm   uint32 // offset in RAM
	pgd  uint32 // offset in RAM
}

func (m *Machine) ramWord(off uint32) uint32 {
	if uint64(off)+4 > uint64(len(m.RAM)) {
		return 0
	}
	return binary.LittleEndian.Uint32(m.RAM[off:])
}

// FindProcess finds the program called name (its first 15 letters) on the
// iXL, or nil. Threads share their program's memory, so any will do.
func (m *Machine) FindProcess(name string) *Process {
	const first = swapperAt + taskNext
	if !bytes.HasPrefix(m.RAM[swapperAt:], []byte("swapper\x00")) {
		return nil // another kernel, or not started yet
	}
	at := uint32(first)
	for i := 0; i < maxTasks; i++ {
		next := m.ramWord(at) - kernBase
		if next == first || next < 0x1000 || int(next)+0x200 > len(m.RAM) {
			return nil
		}
		at = next
		comm := m.RAM[at+(-taskNext):][:16]
		if n := bytes.IndexByte(comm, 0); n < 0 || string(comm[:n]) != name {
			continue
		}
		mm := m.ramWord(at+(taskMM-taskNext)) - kernBase
		if mm == 0 || int(mm)+0x100 > len(m.RAM) || int32(mm) < 0 {
			continue // ending, or only now starting
		}
		p := &Process{Name: name, m: m, mm: mm, pgd: m.ramWord(mm+mmPgd) - kernBase}
		if p.pgd&0x3fff == 0 && int(p.pgd)+0x4000 <= len(m.RAM) {
			return p
		}
	}
	return nil
}

// Addr gives the place in RAM of the program's address va.
func (p *Process) Addr(va uint32) (uint32, bool) {
	d := p.m.ramWord(p.pgd + va>>20*4)
	var pa uint32
	switch d & 3 {
	case 1:
		e := p.m.ramWord(d&0x7ffffc00 + va>>12&0xff*4)
		if e&3 == 0 {
			return 0, false
		}
		pa = e&0x7ffff000 | va&0xfff
	case 2:
		pa = d&0x7ff00000 | va&0xfffff
	default:
		return 0, false
	}
	return pa, int(pa) < len(p.m.RAM)
}

// Read copies the program's memory at va into b; what isn't there is 0.
func (p *Process) Read(va uint32, b []byte) {
	for len(b) > 0 {
		n := min(len(b), int(0x1000-va&0xfff))
		if a, ok := p.Addr(va); ok {
			copy(b[:n], p.m.RAM[a:])
		} else {
			clear(b[:n])
		}
		va += uint32(n)
		b = b[n:]
	}
}

// Word is the 32-bit word at va, 0 if it isn't there.
func (p *Process) Word(va uint32) uint32 {
	a, ok := p.Addr(va)
	if !ok {
		return 0
	}
	return p.m.ramWord(a)
}

// Args is the command line the program was started with.
func (p *Process) Args() []string {
	from, to := p.m.ramWord(p.mm+mmArg), p.m.ramWord(p.mm+mmArg+4)
	if to <= from || to-from > 4096 {
		return nil
	}
	b := make([]byte, to-from)
	p.Read(from, b)
	return strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
}

// CodeEnd is where the program's code ends, to tell versions apart.
func (p *Process) CodeEnd() uint32 { return p.m.ramWord(p.mm + 0x7c) }
