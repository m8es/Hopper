package ios

import (
	"encoding/binary"
	"testing"
	"time"

	"leapemu/core/arm"
)

// GiveUp, called from another goroutine, stops app code that loops for
// ever: Call returns and the app halts with the reason given.
func TestGiveUp(t *testing.T) {
	m := &Machine{RAM: make([]byte, 1<<20), missing: map[string]int{}, Log: func(string, ...any) {}}
	m.CPU = arm.New(m.RAM, 0, nil)
	m.CPU.Reset()
	m.CPU.SetCPSR(arm.ModeUSR, 0x1f)
	binary.LittleEndian.PutUint32(m.RAM[0x2000:], 0xeafffffe) // b .
	time.AfterFunc(50*time.Millisecond, func() { m.GiveUp("stuck") })
	done := make(chan bool)
	go func() {
		m.Call(0x2000)
		done <- true
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Call did not return after GiveUp")
	}
	if m.Halt != "stuck" {
		t.Errorf("halt %q, want the reason given", m.Halt)
	}
}
