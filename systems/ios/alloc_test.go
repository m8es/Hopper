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
