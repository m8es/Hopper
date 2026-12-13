package ios

import (
	"encoding/binary"
	"testing"

	"leapemu/core/arm"
)

// The guest's malloc, calloc and free (guestalloc.go), with the call to
// Hopper's allocator standing for "went to Hopper" (r0 = 0xffffffff).
func TestGuestAlloc(t *testing.T) {
	const (
		base, limit = 0x40000, 0x80000
		codes       = 0x90000
		tc          = 0x8f000
		mallocAt    = 0x1000
		freeAt      = 0x1400
		callocAt    = 0x1800
		host        = 0xffffffff
	)
	k := uint32(codes - base/16)
	for _, jit := range []bool{false, true} {
		ram := make([]byte, 1<<20)
		c := arm.New(ram, 0, nil)
		c.Reset()
		c.SetCPSR(arm.ModeUSR, 0x1f)
		c.CPACR, c.FPEXC = 0xf00000, 1<<30
		put := func(at uint32, words []uint32) {
			for i, w := range guestAllocWords(words, tc, k, base, limit) {
				if w == guestHost {
					w = 0xe3e00000 // mvn r0, #0
				}
				binary.LittleEndian.PutUint32(ram[at+4*uint32(i):], w)
			}
		}
		put(mallocAt, guestMalloc)
		put(freeAt, guestFree)
		cw := append([]uint32(nil), guestCalloc...)
		cw[4] = 0xea000000 | (mallocAt-(callocAt+16+8))>>2&0xffffff
		put(callocAt, cw)
		binary.LittleEndian.PutUint32(ram[0x800:], 0xeafffffe)
		if jit && !c.EnableJIT() {
			t.Skip("no translator here")
		}
		call := func(at, r0, r1 uint32) uint32 {
			c.R[0], c.R[1], c.R[13], c.R[14] = r0, r1, 0x80000-0x100, 0x800
			c.Enter(at)
			for i := 0; i < 50 && c.R[15] != 0x800 && c.R[15] != 0x808; i++ {
				c.Run(2000)
			}
			if pc := c.R[15]; pc != 0x800 && pc != 0x808 {
				t.Fatalf("did not return (at %#x)", pc)
			}
			return c.R[0]
		}
		r32 := func(a uint32) uint32 { return binary.LittleEndian.Uint32(ram[a:]) }
		code := func(p uint32) *byte { return &ram[codes+(p-base)/16] }
		for round := 0; round < 60; round++ {
			p, q := uint32(base+0x100), uint32(base+0x200)
			*code(p), *code(q) = 4, 4 // two 64-byte blocks, given out
			if r := call(freeAt, p, 0); r != p || *code(p) != 0x44 || r32(tc+16) != p || r32(tc+0x84+16) != 1 {
				t.Fatalf("free: r0 %#x code %#x head %#x count %d", r, *code(p), r32(tc+16), r32(tc+0x84+16))
			}
			call(freeAt, q, 0)
			if r32(tc+16) != q || r32(q) != p || r32(tc+0x84+16) != 2 {
				t.Fatalf("second free: head %#x next %#x", r32(tc+16), r32(q))
			}
			if r := call(freeAt, q, 0); r != host {
				t.Fatalf("double free: %#x, want Hopper's", r)
			}
			for i := uint32(4); i < 64; i++ { // (the first word links the cache)
				ram[q+i] = 0xaa
			}
			if r := call(mallocAt, 60, 0); r != q || *code(q) != 4 || r32(tc+16) != p || r32(tc+0x84+16) != 1 {
				t.Fatalf("malloc: %#x code %#x head %#x", r, *code(q), r32(tc+16))
			}
			for i := uint32(0); i < 64; i++ {
				if ram[q+i] != 0 {
					t.Fatalf("malloc: byte %d not zeroed", i)
				}
			}
			if r := call(callocAt, 3, 20); r != p || r32(tc+16) != 0 || r32(tc+0x84+16) != 0 {
				t.Fatalf("calloc: %#x", r)
			}
			if r := call(mallocAt, 64, 0); r != host {
				t.Fatalf("malloc from an empty cache: %#x", r)
			}
			if r := call(mallocAt, 600, 0); r != host {
				t.Fatalf("malloc 600: %#x", r)
			}
			if r := call(callocAt, 0x10000, 0x10000); r != host {
				t.Fatalf("calloc overflowing: %#x", r)
			}
			if r := call(freeAt, 0, 0); r != 0 {
				t.Fatalf("free(NULL): %#x", r)
			}
			if r := call(freeAt, p+4, 0); r != host {
				t.Fatalf("free of an unaligned address: %#x", r)
			}
			if r := call(freeAt, base+0x300, 0); r != host {
				t.Fatalf("free of no block: %#x", r)
			}
			if r := call(freeAt, 0x1000, 0); r != host {
				t.Fatalf("free below the heap: %#x", r)
			}
			binary.LittleEndian.PutUint32(ram[tc:], 1) // another thread has it
			if r := call(freeAt, p, 0); r != host || *code(p) != 4 {
				t.Fatalf("free while held: %#x", r)
			}
			if r := call(mallocAt, 16, 0); r != host {
				t.Fatalf("malloc while held: %#x", r)
			}
			binary.LittleEndian.PutUint32(ram[tc:], 0)
			binary.LittleEndian.PutUint32(ram[tc+0x84+16:], 1024) // full
			if r := call(freeAt, p, 0); r != host || *code(p) != 4 {
				t.Fatalf("free into a full cache: %#x", r)
			}
			binary.LittleEndian.PutUint32(ram[tc+0x84+16:], 0)
			if r32(tc) != 0 {
				t.Fatal("the lock was left taken")
			}
		}
	}
}

// Hopper's allocator sees no block where the guest's cache holds one.
func TestAllocatorCachedCode(t *testing.T) {
	var h allocator
	ram := make([]byte, 1<<24)
	at := h.initInRAM(0x100000, 0x800000, ram)
	if at >= 0x800000 || h.limit != at {
		t.Fatalf("codes at %#x, limit %#x", at, h.limit)
	}
	p := h.alloc(64)
	if r, ok := h.size(p); !ok || r != 64 {
		t.Fatal("size")
	}
	if ram[at+(p-h.base)/16] != 4 {
		t.Fatal("the code is not in RAM")
	}
	ram[at+(p-h.base)/16] |= cachedCode
	if _, ok := h.size(p); ok {
		t.Fatal("a cached block seen as a block")
	}
	if h.release(p) {
		t.Fatal("a cached block released")
	}
}

// When the heap runs out, small freed blocks (Hopper's and the guest
// cache's) are joined with the large ones around them.
func TestFromFreedJoinsSmallBlocks(t *testing.T) {
	var h allocator
	ram := make([]byte, 1<<24)
	h.initInRAM(0x100000, 0x100000+0x110000, ram)
	// the heap filled with 64 KB blocks, each followed by a 16-byte one
	var big, small []uint32
	for {
		b := h.alloc(64 << 10)
		if b == 0 {
			break
		}
		s := h.alloc(16)
		big, small = append(big, b), append(small, s)
		if s == 0 {
			break
		}
	}
	// everything freed: the guest's cache holds the small blocks
	for _, b := range big {
		h.release(b)
	}
	var cached []freed
	for _, s := range small {
		if s != 0 {
			h.codes[h.codesIndex(s)] |= cachedCode
			cached = append(cached, freed{s, 16})
		}
	}
	h.drain = func() []freed { c := cached; cached = nil; return c }
	h.quar, h.quarHead, h.quarBytes = nil, 0, 0
	for _, b := range big {
		h.pushFree(64<<10, b)
	}
	if p := h.alloc(512 << 10); p == 0 {
		t.Fatal("no 512 KB block from a heap of freed 64 KB and 16-byte blocks")
	}
}
