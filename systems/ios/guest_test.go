package ios

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"leapemu/core/arm"
)

// guestRun runs a guest routine (see guestMem) with r0-r2 given, with and
// without the translator, and returns the CPU and its memory after.
func guestRun(t *testing.T, jit bool, code []uint32, fill func(ram []byte), r0, r1, r2 uint32) (*arm.CPU, []byte) {
	t.Helper()
	ram := make([]byte, 1<<20)
	c := arm.New(ram, 0, nil)
	c.Reset()
	c.SetCPSR(arm.ModeUSR, 0x1f)
	c.CPACR, c.FPEXC = 0xf00000, 1<<30
	for i, w := range code {
		if w == guestHost {
			w = 0xeafffffe // (not reached in these tests)
		}
		binary.LittleEndian.PutUint32(ram[0x1000+4*i:], w)
	}
	binary.LittleEndian.PutUint32(ram[0x800:], 0xeafffffe) // b .: where it returns to
	fill(ram)
	if jit && !c.EnableJIT() {
		t.Skip("no translator here")
	}
	// (many times over, the same each time, so that the translator takes it)
	rounds := 1
	if jit {
		rounds = 40
	}
	for ; rounds > 0; rounds-- {
		c.D[0], c.D[1] = 0x1122334455667788, 0x99aabbccddeeff00
		c.R[0], c.R[1], c.R[2], c.R[13], c.R[14] = r0, r1, r2, 0x80000, 0x800
		c.Enter(0x1000)
		for i := 0; i < 50 && c.R[15] != 0x800 && c.R[15] != 0x808; i++ {
			c.Run(2000)
		}
		if pc := c.R[15]; pc != 0x800 && pc != 0x808 {
			t.Fatalf("the routine did not return (at %#x)", pc)
		}
	}
	if jit && c.JITStats() == "" {
		t.Fatal("no translator")
	}
	return c, ram
}

func TestGuestMemcpyMemset(t *testing.T) {
	for _, jit := range []bool{false, true} {
		for n := uint32(0); n < 512; n += 1 + n/37 {
			for _, off := range []uint32{0, 1, 3} {
				src, dst := 0x2000+off, 0x4000+(off^1)
				fill := func(ram []byte) {
					for i := range ram[0x2000:0x6000] {
						ram[0x2000+i] = byte(i*7 + i>>8)
					}
				}
				c, ram := guestRun(t, jit, guestMemcpy, fill, dst, src, n)
				want := make([]byte, 0x4000)
				for i := range want {
					want[i] = byte(i*7 + i>>8)
				}
				copy(want[dst-0x2000:], want[src-0x2000:src-0x2000+n])
				if !bytes.Equal(ram[0x2000:0x6000], want) {
					t.Fatalf("memcpy of %d bytes (translated %v, offset %d) went wrong", n, jit, off)
				}
				if c.D[0] != 0x1122334455667788 || c.D[1] != 0x99aabbccddeeff00 || c.R[13] != 0x80000 {
					t.Fatalf("memcpy of %d bytes left d0 %x d1 %x sp %x", n, c.D[0], c.D[1], c.R[13])
				}
			}
		}
		for n := uint32(0); n < 1024; n += 1 + n/29 {
			fill := func(ram []byte) {}
			c, ram := guestRun(t, jit, guestMemset, fill, 0x4001, n, 0x1a5)
			for i := uint32(0x3ff0); i < 0x4500; i++ {
				want := byte(0)
				if i >= 0x4001 && i < 0x4001+n {
					want = 0xa5
				}
				if ram[i] != want {
					t.Fatalf("memset of %d bytes (translated %v): byte %#x is %#x", n, jit, i, ram[i])
				}
			}
			if c.D[0] != 0x1122334455667788 || c.D[1] != 0x99aabbccddeeff00 || c.R[13] != 0x80000 {
				t.Fatalf("memset of %d bytes left d0 %x d1 %x sp %x", n, c.D[0], c.D[1], c.R[13])
			}
		}
	}
}

func TestGuestCompares(t *testing.T) {
	sign := func(v int32) int {
		switch {
		case v < 0:
			return -1
		case v > 0:
			return 1
		}
		return 0
	}
	pairs := [][2]string{{"", ""}, {"a", ""}, {"", "a"}, {"abc", "abc"}, {"abc", "abd"}, {"abd", "abc"}, {"abc", "abcd"}, {"Mesh\xff", "Mesh\x01"}, {"a long name of some object", "a long name of some objecu"}}
	for _, jit := range []bool{false, true} {
		for _, p := range pairs {
			fill := func(ram []byte) {
				copy(ram[0x2000:], p[0]+"\x00")
				copy(ram[0x3000:], p[1]+"\x00")
			}
			c, _ := guestRun(t, jit, guestStrcmp, fill, 0x2000, 0x3000, 0)
			if got, want := sign(int32(c.R[0])), bytes.Compare([]byte(p[0]), []byte(p[1])); got != want {
				t.Errorf("strcmp(%q, %q) = %d (translated %v), want the sign of %d", p[0], p[1], int32(c.R[0]), jit, want)
			}
			n := min(len(p[0]), len(p[1]))
			c, _ = guestRun(t, jit, guestMemcmp, fill, 0x2000, 0x3000, uint32(n))
			if got, want := sign(int32(c.R[0])), bytes.Compare([]byte(p[0][:n]), []byte(p[1][:n])); got != want {
				t.Errorf("memcmp(%q, %q, %d) = %d (translated %v), want the sign of %d", p[0], p[1], n, int32(c.R[0]), jit, want)
			}
		}
	}
}

func TestGuestCMemsetStrings(t *testing.T) {
	for _, jit := range []bool{false, true} {
		for n := uint32(0); n < 1024; n += 1 + n/29 {
			for _, off := range []uint32{0, 1, 2, 3} {
				c, ram := guestRun(t, jit, guestCMemset, func([]byte) {}, 0x4000+off, 0x1a5, n)
				for i := uint32(0x3ff0); i < 0x4500; i++ {
					want := byte(0)
					if i >= 0x4000+off && i < 0x4000+off+n {
						want = 0xa5
					}
					if ram[i] != want {
						t.Fatalf("memset of %d bytes at +%d (translated %v): byte %#x is %#x", n, off, jit, i, ram[i])
					}
				}
				if c.R[0] != 0x4000+off {
					t.Fatalf("memset returned %#x", c.R[0])
				}
			}
		}
		for _, s := range []string{"", "a", "Mesh", "a rather longer name\xff"} {
			c, _ := guestRun(t, jit, guestStrlen, func(ram []byte) { copy(ram[0x2001:], s+"\x00") }, 0x2001, 0, 0)
			if c.R[0] != uint32(len(s)) {
				t.Errorf("strlen(%q) = %d (translated %v)", s, c.R[0], jit)
			}
		}
		sign := func(v int32) int { return min(max(int(v), -1), 1) }
		for _, p := range [][2]string{{"", ""}, {"a", ""}, {"", "a"}, {"abc", "abc"}, {"abc", "abd"}, {"abd", "abc"}, {"abc", "abcd"}, {"Mesh\xff", "Mesh\x01"}, {"_Main", "_MainTex"}} {
			for _, n := range []uint32{0, 1, 3, 4, 5, 100} {
				fill := func(ram []byte) {
					copy(ram[0x2000:], p[0]+"\x00")
					copy(ram[0x3000:], p[1]+"\x00")
				}
				c, _ := guestRun(t, jit, guestStrncmp, fill, 0x2000, 0x3000, n)
				a, b := []byte(p[0]+"\x00"), []byte(p[1]+"\x00")
				want := 0
				for i := 0; i < int(n) && i < len(a) && i < len(b); i++ {
					if a[i] != b[i] {
						want = sign(int32(a[i]) - int32(b[i]))
						break
					}
					if a[i] == 0 {
						break
					}
				}
				if got := sign(int32(c.R[0])); got != want {
					t.Errorf("strncmp(%q, %q, %d) = %d (translated %v), want %d", p[0], p[1], n, int32(c.R[0]), jit, want)
				}
			}
		}
	}
}

func TestGuestModff(t *testing.T) {
	for _, jit := range []bool{false, true} {
		for _, x := range []float32{0, float32(math.Copysign(0, -1)), 0.5, -0.5, 1, -1, 2.75, -2.75, 123456.78, -8388607.5, 1e-40, -1e-40, 0.999999} {
			c, ram := guestRun(t, jit, guestModff, func([]byte) {}, math.Float32bits(x), 0x2000, 0)
			wi, wf := math.Modf(float64(x))
			gi, gf := binary.LittleEndian.Uint32(ram[0x2000:]), c.R[0]
			if gi != math.Float32bits(float32(wi)) || gf != math.Float32bits(float32(wf)) {
				t.Errorf("modff(%v) (translated %v) = %v and %v (%08x %08x), want %v and %v", x, jit, math.Float32frombits(gi), math.Float32frombits(gf), gi, gf, wi, wf)
			}
		}
	}
}

// The mutex routines take a free mutex and let go of one taken once, and
// leave everything else to Hopper (here: a return of 0x77).
func TestGuestMutex(t *testing.T) {
	runAt := func(jit bool, code []uint32, at, word, id uint32) (r0, after uint32) {
		ram := make([]byte, 1<<20)
		c := arm.New(ram, 0, nil)
		c.Reset()
		c.SetCPSR(arm.ModeUSR, 0x1f)
		for i, w := range code {
			if w == guestHost {
				w = 0xe3a00077 // mov r0, #0x77: "Hopper's"
			}
			binary.LittleEndian.PutUint32(ram[0x1000+4*i:], w)
		}
		binary.LittleEndian.PutUint32(ram[0x800:], 0xeafffffe)
		binary.LittleEndian.PutUint32(ram[0x3000-4:], id)
		c.TPIDRURO = 0x3000
		if jit && !c.EnableJIT() {
			t.Skip("no translator here")
		}
		rounds := 1
		if jit {
			rounds = 40
		}
		for ; rounds > 0; rounds-- {
			binary.LittleEndian.PutUint32(ram[at:], word)
			c.R[0], c.R[13], c.R[14] = at, 0x80000, 0x800
			c.Enter(0x1000)
			for i := 0; i < 50 && c.R[15] != 0x800; i++ {
				c.Run(2000)
			}
		}
		return c.R[0], binary.LittleEndian.Uint32(ram[at:])
	}
	run := func(jit bool, code []uint32, word, id uint32) (r0, after uint32) {
		return runAt(jit, code, 0x2000, word, id)
	}
	for _, jit := range []bool{false, true} {
		for _, k := range []struct {
			lock         bool
			word, id     uint32
			r0, wordThen uint32
		}{
			{true, 0, 0x2300, 0, 0x230001},
			{true, 0x4000, 0x1000, 0, 0x104001},       // a recursive one's initial word
			{true, 0x1000, 0x2300, 0, 0x231001},       // free, others waiting: they still are
			{true, 0x230001, 0x2300, 0, 0x230002},     // its own: counted here
			{true, 0x235fff, 0x2300, 0x77, 0x235fff},  // its own, the count full: Hopper
			{true, 0x240001, 0x2300, 0x77, 0x240001},  // another's
			{false, 0x230001, 0x2300, 0, 0},           // its own, once
			{false, 0x234001, 0x2300, 0, 0x4000},      // keeps the type
			{false, 0x230002, 0x2300, 0, 0x230001},    // twice: once less
			{false, 0x235003, 0x2300, 0, 0x235002},    // thrice, waiters: once less
			{false, 0x231001, 0x2300, 0x77, 0x231001}, // waiters: Hopper wakes them
			{false, 0x240001, 0x2300, 0x77, 0x240001}, // another's
		} {
			code := guestMutexUnlock
			if k.lock {
				code = guestMutexLock
			}
			r0, w := run(jit, code, k.word, k.id)
			if r0 != k.r0 || w != k.wordThen {
				t.Errorf("lock %v word %#x by %#x (translated %v): r0 %#x word %#x, want %#x %#x", k.lock, k.word, k.id, jit, r0, w, k.r0, k.wordThen)
			}
		}
		// a null pointer's mutex goes to Hopper (which stops the app), not
		// spun on in zeroed low memory
		for _, code := range [][]uint32{guestMutexLock, guestMutexUnlock} {
			if r0, _ := runAt(jit, code, 4, 0, 0x2300); r0 != 0x77 {
				t.Errorf("mutex at 4 (translated %v): r0 %#x, want Hopper's", jit, r0)
			}
		}
	}
}

// guestFloor gives floor's answer for numbers under 2^30 (large ones go
// to Hopper).
func TestGuestFloor(t *testing.T) {
	for _, jit := range []bool{false, true} {
		for _, x := range []float64{0, 0.5, -0.5, 1, -1, 2.75, -2.75, 123456.78, -8388607.5, 1e-300, -1e-300, 0.999999, -0.999999, 1073741823.5, -1073741823.5, 3, -3} {
			b := math.Float64bits(x)
			c, _ := guestRun(t, jit, guestFloor, func([]byte) {}, uint32(b), uint32(b>>32), 0)
			got := math.Float64frombits(uint64(c.R[0]) | uint64(c.R[1])<<32)
			if got != math.Floor(x) {
				t.Errorf("floor(%v) (translated %v) = %v, want %v", x, jit, got, math.Floor(x))
			}
		}
	}
}
