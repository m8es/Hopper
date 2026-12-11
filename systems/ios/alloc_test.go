package ios

import "testing"

// A heap with no fresh room left gives large blocks out of freed ones of
// other sizes, joining neighbours and splitting what's too big.
func TestAllocFromFreed(t *testing.T) {
	var h allocator
	h.init(0x100000, 0x100000+64<<20)
	var ps []uint32
	for i := 0; i < 16; i++ { // 16 x 4 MB fills it
		p := h.alloc(4 << 20)
		if p == 0 {
			t.Fatalf("block %d: no room", i)
		}
		ps = append(ps, p)
	}
	if h.alloc(4096) != 0 {
		t.Fatal("a full heap gave a block")
	}
	for _, p := range ps[2:6] {
		h.release(p)
	}
	// 16 MB free in one run of four neighbours: 10 MB fits only joined
	a := h.alloc(10 << 20)
	if a != ps[2] {
		t.Fatalf("10 MB block at %#x, want %#x", a, ps[2])
	}
	b := h.alloc(6 << 20)
	if b != ps[2]+10<<20 {
		t.Fatalf("6 MB block at %#x, want %#x", b, ps[2]+10<<20)
	}
	if h.alloc(1<<20) != 0 {
		t.Fatal("a full heap gave a block")
	}
	if h.used != 64<<20 {
		t.Fatalf("used %d MB, want 64", h.used>>20)
	}
	h.release(a)
	if p := h.alloc(4 << 20); p != a {
		t.Fatalf("4 MB block at %#x, want %#x", p, a)
	}
	if p := h.alloc(6 << 20); p != a+4<<20 {
		t.Fatalf("the rest at %#x, want %#x", p, a+4<<20)
	}
}

// Every block knows its rounded size, and a freed one is reused at that
// size once the quarantine has passed it on.
func TestAllocSizes(t *testing.T) {
	var h allocator
	h.init(0x100000, 0x100000+256<<20)
	sizes := []uint32{1, 15, 16, 17, 500, 512, 513, 1024, 1025, 40000, 65536, 65537, 1 << 20}
	var ps []uint32
	for _, n := range sizes {
		p := h.alloc(n)
		if r, ok := h.size(p); !ok || r != round(n) || p&15 != 0 {
			t.Fatalf("block of %d at %#x: size %d %v, want %d", n, p, r, ok, round(n))
		}
		ps = append(ps, p)
	}
	if _, ok := h.size(ps[4] + 16); ok {
		t.Fatal("the middle of a block counts as a block")
	}
	for _, p := range ps {
		if !h.release(p) {
			t.Fatalf("release of %#x failed", p)
		}
		if h.release(p) {
			t.Fatalf("%#x released twice", p)
		}
	}
	// push them through the quarantine
	for i := 0; i < 20; i++ {
		h.release(h.alloc(1 << 20))
	}
	freed := map[uint32]uint32{}
	for i, p := range ps {
		freed[p] = round(sizes[i])
	}
	for _, n := range sizes[:len(sizes)-1] {
		p := h.alloc(n)
		if freed[p] != round(n) {
			t.Errorf("block of %d at %#x, want a freed one of its size again", n, p)
		}
		delete(freed, p)
	}
}

// A run of joined freed blocks that is no size class's own size stays
// that size (a 12 KB run must not be given out as a 16 KB block).
func TestAllocOddRun(t *testing.T) {
	for _, r := range []uint32{12288, 3 << 12, 20480, 1000, 48} {
		if c := sizeCode(r); c != 255 && codeSize(c) != r {
			t.Errorf("size %d has code %d, which stands for %d", r, c, codeSize(c))
		}
	}
	var h allocator
	h.init(0x100000, 0x100000+64<<10)
	h.pushFree(12288, 0x100000)
	if p, ok := h.popFree(16384); ok {
		t.Fatalf("a 12 KB run given out as 16 KB at %#x", p)
	}
	if p, ok := h.popFree(12288); !ok || p != 0x100000 {
		t.Fatalf("the 12 KB run is lost (%#x %v)", p, ok)
	}
}
