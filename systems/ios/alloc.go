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
	// each block's rounded size: a code a byte for each 16 bytes of the
	// heap (at the block's start; see sizeCode), the large ones' sizes in
	// a map (a map for every block cost a game's loading frames tens of
	// thousands of map changes)
	base      uint32
	codes     []uint8
	largeSize map[uint32]uint32
	// free blocks, by size code; the large ones by size
	free      [40][]uint32
	largeFree map[uint32][]uint32
	used      uint32
	quar      []freed // freed blocks not yet reusable, oldest first
	quarHead  int
	quarBytes uint32
	// drain, when set, empties the guest's own cache of freed small
	// blocks (guestalloc.go) back to Hopper, so they can be joined
	drain func() []freed
}

type freed struct{ p, size uint32 }

const quarantineBytes = 16 << 20

func (h *allocator) init(base, limit uint32) {
	h.next, h.limit = base, limit
	h.base = base
	h.codes = make([]uint8, (limit-base+15)/16)
	h.largeSize = map[uint32]uint32{}
	h.free = [40][]uint32{}
	h.largeFree = map[uint32][]uint32{}
}

// initInRAM is init with the size codes kept in the guest's own memory,
// at the top of the room given (which the heap then stops short of), so
// that the guest's malloc and free (guestAlloc) can read and mark them.
// It returns where the codes are.
func (h *allocator) initInRAM(base, limit uint32, ram []byte) uint32 {
	n := ((limit-base)/16 + 4095) &^ 4095
	top := limit - n
	h.init(base, top)
	h.codes = ram[top : top+(top-base+15)/16 : top+(top-base+15)/16]
	return top
}

// sizeCode is a size's code: 1-32 for 16-512 bytes in steps of 16, 33-39
// for 1-64 KB powers of two, 255 for any other (larger ones, and runs of
// freed blocks joined together, which can be of any size).
func sizeCode(r uint32) uint8 {
	switch {
	case r <= 512 && r%16 == 0 && r > 0:
		return uint8(r / 16)
	case r >= 1024 && r <= 64<<10 && r&(r-1) == 0:
		c := uint8(33)
		for v := uint32(1024); v < r; v <<= 1 {
			c++
		}
		return c
	}
	return 255
}

func codeSize(c uint8) uint32 {
	if c <= 32 {
		return uint32(c) * 16
	}
	return 1024 << (c - 33)
}

// size is block p's rounded size (false if p is not a block's start).
func (h *allocator) size(p uint32) (uint32, bool) {
	if p < h.base || p&15 != 0 || int((p-h.base)/16) >= len(h.codes) {
		return 0, false
	}
	switch c := h.codes[(p-h.base)/16]; {
	case c == 0 || c&cachedCode != 0 && c != 255:
		return 0, false // none, or freed into the guest's cache
	case c == 255:
		r, ok := h.largeSize[p]
		return r, ok
	default:
		return codeSize(c), true
	}
}

// cachedCode marks a small block's code while the block waits, freed, in
// the guest's own cache (guestAlloc): to Hopper it is no block then.
const cachedCode = 0x40

func (h *allocator) setSize(p, r uint32) {
	c := sizeCode(r)
	h.codes[(p-h.base)/16] = c
	if c == 255 {
		h.largeSize[p] = r
	}
}

func (h *allocator) codesIndex(p uint32) int { return int(p-h.base) / 16 }

func (h *allocator) dropSize(p uint32) {
	i := (p - h.base) / 16
	if h.codes[i] == 255 {
		delete(h.largeSize, p)
	}
	h.codes[i] = 0
}

// pushGap keeps unused room of any size (a multiple of 16) as freed
// blocks of sizes the lists take.
func (h *allocator) pushGap(p, n uint32) {
	for n > 0 {
		r := min(n, 512)
		h.pushFree(r, p)
		p, n = p+r, n-r
	}
}

func (h *allocator) pushFree(r, p uint32) {
	if c := sizeCode(r); c != 255 {
		h.free[c] = append(h.free[c], p)
		return
	}
	h.largeFree[r] = append(h.largeFree[r], p)
}

func (h *allocator) popFree(r uint32) (uint32, bool) {
	if c := sizeCode(r); c != 255 {
		if l := h.free[c]; len(l) > 0 {
			h.free[c] = l[:len(l)-1]
			return l[len(l)-1], true
		}
		return 0, false
	}
	if l := h.largeFree[r]; len(l) > 0 {
		h.largeFree[r] = l[:len(l)-1]
		return l[len(l)-1], true
	}
	return 0, false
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
	if p, ok := h.popFree(r); ok {
		h.setSize(p, r)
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
				h.pushFree(q.size, q.p)
			}
			h.quar, h.quarHead, h.quarBytes = h.quar[:0], 0, 0
			return h.alloc(n)
		}
		return h.fromFreed(n)
	}
	if p > h.next {
		// the gap the alignment leaves is free room: kept, so that runs
		// around it can be joined later
		h.pushGap(h.next, p-h.next)
	}
	h.next = p + r
	h.setSize(p, r)
	h.used += r
	return p
}

// fromFreed makes room once the heap has none fresh left: freed blocks
// that lie side by side are joined, and the largest run becomes
// the room new blocks are cut from. (Blocks are otherwise reused only at
// their exact size, so a game that frees and allocates large blocks of
// ever-changing sizes used the whole heap up with little of it in use.)
func (h *allocator) fromFreed(n uint32) uint32 {
	var runs []freed
	if h.drain != nil {
		for _, b := range h.drain() {
			h.used -= b.size
			runs = append(runs, b)
		}
	}
	// small freed blocks too: lying between large ones, they kept runs
	// apart (Blaze stopped asking for 4 MB with 104 MB in use)
	for c := uint8(1); c < uint8(len(h.free)); c++ {
		for _, p := range h.free[c] {
			runs = append(runs, freed{p, codeSize(c)})
		}
		h.free[c] = nil
	}
	for size, l := range h.largeFree {
		for _, p := range l {
			runs = append(runs, freed{p, size})
		}
		delete(h.largeFree, size)
	}
	// what's left of the present room is a run too
	if p := (h.next + 4095) &^ 4095; p < h.limit && h.limit-p >= 4096 {
		runs = append(runs, freed{p, (h.limit - p) &^ 4095})
		h.next = h.limit
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].p < runs[j].p })
	joined := runs[:0]
	for _, b := range runs {
		if k := len(joined); k > 0 && joined[k-1].p+joined[k-1].size == b.p {
			joined[k-1].size += b.size
		} else {
			joined = append(joined, b)
		}
	}
	best := -1
	for i, b := range joined {
		if best < 0 || b.size > joined[best].size {
			best = i
		}
	}
	fits := best >= 0 && joined[best].size >= round(n)
	for i, b := range joined {
		if i == best && fits {
			h.next, h.limit = b.p, b.p+b.size
		} else {
			h.pushFree(b.size, b.p)
		}
	}
	if !fits {
		return 0
	}
	return h.alloc(n)
}

func (h *allocator) release(p uint32) bool {
	r, ok := h.size(p)
	if !ok {
		return false
	}
	h.dropSize(p)
	h.used -= r
	h.quar = append(h.quar, freed{p, r})
	h.quarBytes += r
	for h.quarBytes > quarantineBytes && h.quarHead < len(h.quar) {
		q := h.quar[h.quarHead]
		h.quarHead++
		h.quarBytes -= q.size
		h.pushFree(q.size, q.p)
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
	if p != 0 && !m.heap.release(p) {
		if raw, ok := m.aligned[p]; ok {
			delete(m.aligned, p)
			m.heap.release(raw)
		}
	}
}

// memalign allocates n bytes at a multiple of al (a power of two). Every
// block starts at a multiple of 16; a wider alignment takes a block al
// bytes larger, and free finds the block from the address given out.
func (m *Machine) memalign(al, n uint32) uint32 {
	if al <= 16 || al&(al-1) != 0 {
		return m.malloc(n)
	}
	p := m.malloc(n + al)
	if p == 0 {
		return 0
	}
	q := (p + al - 1) &^ (al - 1)
	if q != p {
		if m.aligned == nil {
			m.aligned = map[uint32]uint32{}
		}
		m.aligned[q] = p
	}
	return q
}

func (m *Machine) realloc(p, n uint32) uint32 {
	if p == 0 {
		return m.malloc(n)
	}
	old, ok := m.heap.size(p)
	if raw, al := m.aligned[p]; !ok && al {
		old, ok = m.heap.size(raw)
		old -= p - raw
	}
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

func (m *Machine) blockSize(p uint32) uint32 { r, _ := m.heap.size(p); return r }

// allocDebug, when set (by tests), sees every allocation.
var allocDebug func(m *Machine, n uint32)
