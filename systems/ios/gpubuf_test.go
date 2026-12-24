package ios

import (
	"encoding/binary"
	"fmt"
	"testing"

	"leapemu/core/arm"
)

// noteGL is a graphics card that writes down what it is asked.
type noteGL struct {
	names []string
	calls []string
}

func (g *noteGL) Proc(n string) uintptr { g.names = append(g.names, n); return uintptr(len(g.names)) }
func (g *noteGL) Call(p uintptr, sig string, a ...uintptr) uintptr {
	g.calls = append(g.calls, fmt.Sprint(g.names[p-1], a))
	return 0
}
func (g *noteGL) ES() bool     { return true }
func (g *noteGL) Info() string { return "" }
func (g *noteGL) Close()       {}

// An array that read from a deleted buffer reads from the new one of the
// same number, without the app saying so again (Unity doesn't).
func TestBufferNumberUsedAgain(t *testing.T) {
	g := &noteGL{}
	m := &Machine{RAM: make([]byte, 1<<20), stubAt: 0x10000, importIdx: map[string]int{}, Android: &AndroidApp{}}
	m.CPU = arm.New(m.RAM, 0, nil)
	m.gpu = &gpuState{h: g, procs: map[string]uintptr{}, missing: map[string]bool{}, errs: map[string]int{},
		src: map[uint32]string{}, elems: map[uint32][]byte{}, log: t.Logf}
	m.registerGPU()
	gl := func(name string, a ...uint32) {
		for i, v := range a {
			if i < 4 {
				m.CPU.R[i] = v
			} else {
				binary.LittleEndian.PutUint32(m.RAM[0x8000+4*(i-4):], v)
			}
		}
		m.CPU.R[13] = 0x8000
		m.imports[m.importIdx["_"+name]].fn(m)
	}
	const array = 0x8892
	want := "glVertexAttribPointer" + fmt.Sprint([]uintptr{2, 3, 0x1406, 0, 60, 12})
	count := func() (n int) {
		for _, c := range g.calls {
			if c == want {
				n++
			}
		}
		return n
	}
	binary.LittleEndian.PutUint32(m.RAM[0x4000:], 43)
	gl("glBindBuffer", array, 43)
	gl("glBufferData", array, 600, 0, 0x88E8)
	gl("glVertexAttribPointer", 2, 3, 0x1406, 0, 60, 12)
	gl("glBufferData", array, 600, 0, 0x88E8)
	if n := count(); n != 1 {
		t.Fatalf("pointed %d times before the buffer went, not once", n)
	}
	gl("glDeleteBuffers", 1, 0x4000)
	gl("glBindBuffer", array, 43)
	gl("glBufferData", array, 6960, 0, 0x88E8)
	if n := count(); n != 2 {
		t.Fatalf("pointed %d times once the new buffer was there, not twice", n)
	}
	gl("glBufferData", array, 6960, 0, 0x88E8)
	if n := count(); n != 2 {
		t.Errorf("pointed again without need")
	}
}
