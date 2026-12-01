package gpl16250

import (
	"os"
	"testing"
	"time"
)

// TestSpeed runs a MobiGo 1 (MG1_ROM, with MG1_CART) for a while and
// reports instructions per second of the build machine's time. Not run
// without the files.
func TestSpeed(t *testing.T) {
	rom, cart := os.Getenv("MG1_ROM"), os.Getenv("MG1_CART")
	if rom == "" {
		t.Skip("MG1_ROM not set")
	}
	r, err := os.ReadFile(rom)
	if err != nil {
		t.Fatal(err)
	}
	var c []byte
	if cart != "" {
		if c, err = os.ReadFile(cart); err != nil {
			t.Fatal(err)
		}
	}
	m, err := New(Firmware{BoardROM: r, Cart: c})
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	n0 := m.CPU.Insns
	m.RunCycles(3_000_000_000)
	d := time.Since(t0)
	emu := float64(m.Bus.Cycles) / float64(m.Bus.SystemClockHz())
	t.Logf("%d instructions, %.1f s, %.1f million a second; %.1f emulated s (%.0f%% of real time)", m.CPU.Insns-n0, d.Seconds(), float64(m.CPU.Insns-n0)/d.Seconds()/1e6, emu, emu/d.Seconds()*100)
}
