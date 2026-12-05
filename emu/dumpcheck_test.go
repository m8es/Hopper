package emu

import (
	"math/rand"
	"strings"
	"testing"
)

func TestDumpProblem(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	good := make([]byte, 1<<20)
	for i := range good {
		good[i] = byte(r.Intn(256) & r.Intn(256)) // about 25% of bits set, like code
	}
	if p := DumpProblem(good); p != "" {
		t.Fatalf("good dump flagged: %s", p)
	}
	bad := append([]byte(nil), good...)
	for i := 0; i < len(bad); i += 2 {
		if r.Intn(20) != 0 {
			bad[i] &^= 0x80 // D7 lost contact most of the time
		}
	}
	if p := DumpProblem(bad); !strings.Contains(p, "bit 7 is almost always 0") {
		t.Fatalf("bad dump: %q", p)
	}
	if DumpProblem(make([]byte, 1<<20)) != "" {
		t.Fatal("empty dump flagged")
	}
	glitched := make([]byte, 1<<21) // code-like words with padding runs
	for i := 0; i < len(glitched); i += 2 {
		if (i/2)%512 < 384 {
			glitched[i], glitched[i+1] = byte(r.Intn(256)&r.Intn(256)), byte(r.Intn(256)&r.Intn(256))
		}
	}
	if p := DumpProblem(glitched); p != "" {
		t.Fatalf("good padded dump flagged: %s", p)
	}
	for i := 32 * 2; i < len(glitched); i += 128 {
		if r.Intn(10) == 0 {
			glitched[i] |= 2
		}
	}
	if p := DumpProblem(glitched); !strings.Contains(p, "same spot") {
		t.Fatalf("glitched dump: %q", p)
	}
}
