package ios

import (
	"math/rand"
	"testing"
)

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
	for _, n := range sizes[:len(sizes)-2] { // (larger ones join what lies beside them)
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

// memalign: a wide alignment is honoured, free and realloc of the address
// it gave work, and 16 (every block's own) costs nothing extra.
func TestMemalign(t *testing.T) {
	m := &Machine{RAM: make([]byte, 0x100000+8<<20)}
	m.heap.init(0x100000, 0x100000+8<<20)
	p := m.memalign(16, 100)
	if p&15 != 0 || m.blockSize(p) != 112 {
		t.Fatalf("memalign(16, 100) gave %#x of %d bytes", p, m.blockSize(p))
	}
	m.free(p)
	for k := 0; k < 8; k++ {
		used := m.heap.used
		q := m.memalign(256, 1000)
		if q&255 != 0 {
			t.Fatalf("memalign(256) gave %#x", q)
		}
		m.RAM[q] = 7
		r := m.realloc(q, 3000)
		if r == 0 || m.RAM[r] != 7 {
			t.Fatalf("realloc of %#x gave %#x holding %d", q, r, m.RAM[r])
		}
		m.free(r)
		q = m.memalign(64, 50)
		m.free(q)
		if m.heap.used != used || len(m.aligned) != 0 {
			t.Fatalf("round %d: %d bytes still used (%d before), %d aligned left", k, m.heap.used, used, len(m.aligned))
		}
	}
}

// A heap a third full, whose blocks come and go for a long time, always
// has room for a large one, and no two blocks ever overlap.
func TestAllocLongRun(t *testing.T) {
	var h allocator
	const base, size = 0x100000, 128 << 20
	h.init(base, base+size)
	rnd := rand.New(rand.NewSource(1))
	type block struct{ p, n uint32 }
	var held []block
	owner := make([]uint8, size/16)
	mark := func(b block, v uint8) {
		for i := (b.p - base) / 16; i < (b.p-base+round(b.n))/16; i++ {
			if owner[i] == v {
				t.Fatalf("%#x is given out twice", base+i*16)
			}
			owner[i] = v
		}
	}
	for i := 0; i < 300000; i++ {
		if h.used > size/3 || len(held) > 0 && rnd.Intn(5) < 2 {
			k := rnd.Intn(len(held))
			b := held[k]
			held[k] = held[len(held)-1]
			held = held[:len(held)-1]
			mark(b, 0)
			if !h.release(b.p) {
				t.Fatalf("release of %#x failed", b.p)
			}
			continue
		}
		n := uint32(16 + rnd.Intn(600))
		switch rnd.Intn(40) {
		case 0, 1, 2:
			n = uint32(rnd.Intn(64 << 10))
		case 3:
			n = uint32(64<<10 + rnd.Intn(1500<<10))
		}
		b := block{h.alloc(n), n}
		if b.p == 0 {
			t.Fatalf("step %d: no room for %d bytes with %d of %d MB in use", i, n, h.used>>20, size>>20)
		}
		mark(b, 1)
		held = append(held, b)
	}
}
