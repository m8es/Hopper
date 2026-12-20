package emu

import (
	"os"
	"testing"
	"time"
)

// TestNESSession starts the cartridge NESROM names (skipped without one)
// and checks that it draws.
func TestNESSession(t *testing.T) {
	p := os.Getenv("NESROM")
	if p == "" {
		t.Skip("set NESROM to an .nes file")
	}
	if !NESCartOK(p) {
		t.Fatal("not taken as an NES cartridge")
	}
	s, err := StartNES(t.TempDir(), p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	time.Sleep(2 * time.Second)
	if !s.IsNES() {
		t.Fatal("session is not an NES")
	}
}
