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

// Blocks whose first bytes repeat the block 4 MB lower are reported; one
// by chance is not.
func TestStaleBlockStarts(t *testing.T) {
	data := make([]byte, 16<<20)
	x := uint32(1)
	for i := range data {
		x = x*1103515245 + 12345
		data[i] = byte(x >> 16)
	}
	if why := DumpProblem(data); why != "" {
		t.Fatalf("random data reported: %s", why)
	}
	copy(data[0x400000+0x2000:], data[0x2000:0x2000+0x100])
	if why := staleBlockStarts(data); why != "" {
		t.Fatalf("one block reported: %s", why)
	}
	for k := 0; k < 40; k++ {
		p := 0x400000 + k*0x6000
		copy(data[p:p+0x200], data[p-0x400000:])
	}
	if why := DumpProblem(data); why == "" {
		t.Fatal("40 stale block starts not reported")
	}
}
