package ios

import "fmt"

// allocator is the guest heap: size classes for small blocks (free lists),
// and first-fit over freed large blocks.
type allocator struct {
	next, limit uint32
	sizes       map[uint32]uint32   // block -> rounded size
	free        map[uint32][]uint32 // rounded size -> free blocks
	used        uint32
}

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
		return 0
	}
	h.next = p + r
	h.sizes[p] = r
	h.used += r
	return p
}

func (h *allocator) release(p uint32) bool {
	r, ok := h.sizes[p]
	if !ok {
		return false
	}
	delete(h.sizes, p)
	h.free[r] = append(h.free[r], p)
	h.used -= r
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
