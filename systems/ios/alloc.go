package ios

import (
	"fmt"
	"sort"
)

// allocator is the guest heap: size classes for small blocks (free lists),
// and first-fit over freed large blocks.
//
// A freed block is not handed out again at once: it waits in a quarantine
// until quarantineBytes of later frees have pushed it out. Games that use
// an object after freeing it (Spider-Man keeps deleted sound streams in a
// list it walks every frame) then still find what was there, as they mostly
// do on a real iPad, whose allocator rarely gives the same block straight
// back; reusing the newest freed block first made them crash.
type allocator struct {
	next, limit uint32
	sizes       map[uint32]uint32   // block -> rounded size
	free        map[uint32][]uint32 // rounded size -> free blocks
	used        uint32
	quar        []freed // freed blocks not yet reusable, oldest first
	quarHead    int
	quarBytes   uint32
}

type freed struct{ p, size uint32 }

const quarantineBytes = 16 << 20

func (h *allocator) init(base, limit uint32) {
	h.next, h.limit = base, limit
	h.sizes = map[uint32]uint32{}
	h.free = map[uint32][]uint32{}
}

// round gives the block size used for a request: 16-byte steps up to 512,
// then powers of two up to 64 KB, then 4 KB pages.
func round(n uint32) uint32 {
	if n == 0 {
		n = 1
	}
	switch {
	case n <= 512:
		return (n + 15) &^ 15
	case n <= 64<<10:
		r := uint32(1024)
		for r < n {
			r <<= 1
		}
		return r
	}
	return (n + 4095) &^ 4095
}

func (h *allocator) alloc(n uint32) uint32 {
	r := round(n)
	if l := h.free[r]; len(l) > 0 {
		p := l[len(l)-1]
		h.free[r] = l[:len(l)-1]
		h.sizes[p] = r
		h.used += r
		return p
	}
	align := uint32(16)
	if r >= 4096 {
		align = 4096
	}
	p := (h.next + align - 1) &^ (align - 1)
	if uint64(p)+uint64(r) > uint64(h.limit) {
		if h.quarHead < len(h.quar) { // out of room: the quarantine goes first
			for _, q := range h.quar[h.quarHead:] {
				h.free[q.size] = append(h.free[q.size], q.p)
			}
			h.quar, h.quarHead, h.quarBytes = h.quar[:0], 0, 0
			return h.alloc(n)
		}
		return h.fromFreed(r)
	}
	h.next = p + r
	h.sizes[p] = r
	h.used += r
	return p
}

// fromFreed finds r bytes among the freed large blocks once the heap has
// no fresh room left: blocks that lie side by side are joined, and the
// smallest run that fits is split. (Blocks are otherwise reused only at
// their exact size, so a game that frees and allocates large blocks of
// ever-changing sizes used the whole heap up with little of it in use.)
func (h *allocator) fromFreed(r uint32) uint32 {
	if r < 4096 {
		return 0
	}
	var runs []freed
	for size, l := range h.free {
		if size < 4096 {
			continue
		}
		for _, p := range l {
			runs = append(runs, freed{p, size})
		}
		delete(h.free, size)
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].p < runs[j].p })
	joined := runs[:0]
	for _, b := range runs {
		if n := len(joined); n > 0 && joined[n-1].p+joined[n-1].size == b.p {
			joined[n-1].size += b.size
		} else {
			joined = append(joined, b)
		}
	}
	best := -1
	for i, b := range joined {
		if b.size >= r && (best < 0 || b.size < joined[best].size) {
			best = i
		}
	}
	var p uint32
	if best >= 0 {
		p = joined[best].p
		joined[best].p += r
		joined[best].size -= r
		h.sizes[p] = r
		h.used += r
	}
	for _, b := range joined {
		if b.size > 0 {
			h.free[b.size] = append(h.free[b.size], b.p)
		}
	}
	return p
}

func (h *allocator) release(p uint32) bool {
	r, ok := h.sizes[p]
	if !ok {
		return false
	}
	delete(h.sizes, p)
	h.used -= r
	h.quar = append(h.quar, freed{p, r})
	h.quarBytes += r
	for h.quarBytes > quarantineBytes && h.quarHead < len(h.quar) {
		q := h.quar[h.quarHead]
		h.quarHead++
		h.quarBytes -= q.size
		h.free[q.size] = append(h.free[q.size], q.p)
	}
	if h.quarHead > 4096 && h.quarHead*2 > len(h.quar) { // drop the used front
		h.quar = append(h.quar[:0], h.quar[h.quarHead:]...)
		h.quarHead = 0
	}
	return true
}

// malloc allocates zeroed guest memory (zeroing keeps runs repeatable).
func (m *Machine) malloc(n uint32) uint32 {
	if allocDebug != nil {
		allocDebug(m, n)
	}
	p := m.heap.alloc(n)
	if p == 0 {
		m.stop(fmt.Sprintf("out of memory (asked for %d bytes, %d MB in use)", n, m.heap.used>>20))
		return 0
	}
	clear(m.RAM[p : p+round(n)])
	return p
}

func (m *Machine) free(p uint32) {
	if p != 0 {
		m.heap.release(p)
	}
}

func (m *Machine) realloc(p, n uint32) uint32 {
	if p == 0 {
		return m.malloc(n)
	}
	old, ok := m.heap.sizes[p]
	if !ok {
		m.stop(fmt.Sprintf("realloc of %#x, which isn't a heap block", p))
		return 0
	}
	if round(n) == old {
		return p
	}
	q := m.malloc(n)
	if q == 0 {
		return 0
	}
	copy(m.RAM[q:], m.RAM[p:p+min(old, round(n))])
	m.free(p)
	return q
}

func (m *Machine) blockSize(p uint32) uint32 { return m.heap.sizes[p] }

// allocDebug, when set (by tests), sees every allocation.
var allocDebug func(m *Machine, n uint32)
