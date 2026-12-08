package vflash

import (
	"encoding/binary"
	"testing"

	"leapemu/core/arm"
)

// A loop that only loads a word and branches back while it is non-zero is a
// poll loop; one that stores, or calls, is not.
func TestPollLoop(t *testing.T) {
	m := &Machine{CPU: &arm.CPU{}, ram: make([]byte, ramSize)}
	put := func(a uint32, ws ...uint32) {
		for i, w := range ws {
			binary.LittleEndian.PutUint32(m.ram[a-ramBase+uint32(4*i):], w)
		}
	}
	const at = ramBase + 0x1000
	// Spider-Man's graphics-queue wait:
	// ldr r3,[pc,#12]; ldr r3,[r3,#0x18]; cmp r3,#0; bne at; mov pc,lr
	put(at, 0xe59f300c, 0xe5933018, 0xe3530000, 0x1afffffb, 0xe1a0f00e)
	for pc := uint32(at); pc <= at+12; pc += 4 {
		if got := m.pollLoop(pc); got != at {
			t.Errorf("pc %08x: loop at %08x, want %08x", pc, got, at)
		}
	}
	if got := m.pollLoop(at + 16); got != 0 {
		t.Errorf("after the loop: %08x", got)
	}
	put(at+4, 0xe5833018) // str r3,[r3,#0x18]
	if got := m.pollLoop(at); got != 0 {
		t.Errorf("a loop that stores counts as a poll loop")
	}
	put(at+4, 0xeb000000) // bl
	if got := m.pollLoop(at); got != 0 {
		t.Errorf("a loop that calls counts as a poll loop")
	}
}
