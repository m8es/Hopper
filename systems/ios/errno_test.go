package ios

import (
	"archive/zip"
	"testing"
	"time"
)

// Each thread has its own errno: a call that fails on one processor leaves
// what a thread on another is about to read alone.
func TestErrnoPerThread(t *testing.T) {
	m, err := NewAndroidMachine(&AndroidApp{apk: &zip.Reader{}}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mine := m.errnoP
	var one, two coreState
	m.saveCore(&one)
	m.curThread = &gThread{id: 0x2100}
	m.androidThreadCells()
	other := m.errnoP
	m.saveCore(&two)
	if mine == 0 || other == 0 || mine == other {
		t.Fatalf("errno is at %#x for one thread and %#x for the other", mine, other)
	}
	m.loadCore(&one)
	m.w32(m.errnoP, 4) // the main thread's wait was interrupted
	m.loadCore(&two)
	m.w32(m.errnoP, 110) // the other's timed out
	m.loadCore(&one)
	if got := m.r32(m.errnoP); got != 4 {
		t.Errorf("the main thread's errno became %d, want 4", got)
	}
	m.CPU.R[0] = 0
	m.imports[m.importIdx["___errno"]].fn(m)
	if m.CPU.R[0] != mine {
		t.Errorf("__errno gives %#x, want %#x", m.CPU.R[0], mine)
	}
}

// With helper processors a turn of a wait may last microseconds, so the
// count of turns alone does not end it.
func TestGivesUp(t *testing.T) {
	var start time.Time
	one := &Machine{}
	if one.givesUp(2000, &start) || !one.givesUp(2001, &start) {
		t.Error("on one processor a wait ends after 2000 turns")
	}
	two := &Machine{helper: &helperCore{}}
	if two.givesUp(1<<20, &start) {
		t.Error("with helpers a wait ended at once")
	}
	start = start.Add(-11 * time.Second)
	if !two.givesUp(1<<20, &start) {
		t.Error("with helpers a wait never ends")
	}
	two.Halt = "stopped"
	start = time.Time{}
	if !two.givesUp(0, &start) {
		t.Error("a wait goes on in an app that has stopped")
	}
}
