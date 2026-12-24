package ios

import (
	"fmt"
	"strings"
)

// noteStderr keeps the last things an app wrote to its error output: a
// library that gives up says why there, just before it calls abort.
func (m *Machine) noteStderr(s string) {
	if m.lastErr = append(m.lastErr, strings.TrimSpace(s)); len(m.lastErr) > 6 {
		m.lastErr = m.lastErr[1:]
	}
}

// aborted stops an app that called abort, and logs its last words and the
// functions of its libraries whose return addresses are on its stack.
func (m *Machine) aborted() {
	for _, s := range m.lastErr {
		m.Log("ios: before the abort: %s", s)
	}
	c, seen := m.CPU, 0
	if at := m.symbolAt(c.R[14]); at != "" {
		m.Log("ios: abort called in thread %#x from %s", m.curThreadID(), at)
	}
	mem := m.bytes(c.R[13], 4096)
	for i := 0; i+4 <= len(mem) && seen < 16; i += 4 {
		if at := m.symbolAt(uint32(mem[i]) | uint32(mem[i+1])<<8 | uint32(mem[i+2])<<16 | uint32(mem[i+3])<<24); at != "" {
			m.Log("ios:   on its stack at +%#x: %s", i, at)
			seen++
		}
	}
	m.stop("the app aborted")
}

// symbolAt names the library function an address lies in: the exported
// one before it. "" is an address in no library.
func (m *Machine) symbolAt(a uint32) string {
	for _, l := range m.libs {
		if a < l.Base || a >= l.Base+l.Size {
			continue
		}
		name, at := "", l.Base
		for n, v := range l.Exports {
			if v &^= 1; v <= a && v > at {
				name, at = n, v
			}
		}
		return fmt.Sprintf("%s %s+%#x (%#x)", l.Name, name, a-at, a-l.Base)
	}
	return ""
}
