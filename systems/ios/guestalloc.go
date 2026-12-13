package ios

import (
	"os"
	"sync/atomic"
	"unsafe"
)

// Android apps' malloc, calloc and free for small blocks (up to 512
// bytes) run as the app's own code: a freed block goes into a cache of
// freed blocks by size kept in the guest's memory, and malloc takes from
// it, so the most frequent calls never leave the translated code. (Mono,
// as a Smart Cycle game loads a level, makes some 700,000 of these calls
// in one frame; each trip out to Hopper costs more than the work.) What
// the cache can't do (larger blocks, an empty cache, a full one, another
// thread holding it, a block not Hopper's) goes to Hopper's allocator as
// before. A cached block's size code carries cachedCode, so Hopper sees
// no block there (a second free of it is ignored, as Hopper's free
// ignores one). Blocks are given out zeroed, as Hopper's are.
// HOPPER_GUESTALLOC=0 leaves all of it to Hopper.
//
// The cache at T: T+0 a lock word (ldrex/strex; a thread that finds it
// taken goes to Hopper rather than wait), T+4*c the first free block of
// size c*16 (each block's first word: the next), T+0x84+4*c how many.
// K is where the size codes are, less the heap's start / 16.

var guestMalloc = []uint32{
	0xe3500c02, 0x8a00002a, 0xe290100f, 0xe1a01221, 0x03a01001, 0xe3510000, 0x03a01001, 0xe59f2098,
	0xe1923f9f, 0xe3530000, 0x1a000020, 0xe3a03001, 0xe182cf93, 0xe35c0000, 0x1a00001d, 0xf57ff05b,
	0xe082c101, 0xe59c3000, 0xe3530000, 0x0a000013, 0xe5931000, 0xe58c1000, 0xe59c1084, 0xe2411001,
	0xe58c1084, 0xf57ff05b, 0xe3a01000, 0xe5821000, 0xe59f0048, 0xe0800223, 0xe5d01000, 0xe3c11040,
	0xe5c01000, 0xf2800050, 0xe1a0c003, 0xf40c0a0d, 0xe2511001, 0x1afffffc, 0xe1a00003, 0xe12fff1e,
	0xf57ff05b, 0xe3a01000, 0xe5821000, 0xea000000, 0xf57ff01f, guestHost, 0xe12fff1e,
	guestT, guestK,
}

var guestFree = []uint32{
	0xe3500000, 0x012fff1e, 0xe310000f, 0x1a00002a, 0xe59f10b4, 0xe1500001, 0x3a000027, 0xe59f10ac,
	0xe1500001, 0x2a000024, 0xe59f1098, 0xe0811220, 0xe5d12000, 0xe2423001, 0xe353001f, 0x8a00001e,
	0xe59f307c, 0xe193cf9f, 0xe35c0000, 0x1a000019, 0xe3a02001, 0xe183cf92, 0xe35c0000, 0x1a000016,
	0xf57ff05b, 0xe5d12000, 0xe083c102, 0xe59c2084, 0xe3520b01, 0x2a00000b, 0xe2822001, 0xe58c2084,
	0xe59c2000, 0xe5802000, 0xe58c0000, 0xe5d12000, 0xe3822040, 0xe5c12000, 0xf57ff05b, 0xe3a02000,
	0xe5832000, 0xe12fff1e, 0xf57ff05b, 0xe3a02000, 0xe5832000, 0xea000000, 0xf57ff01f, guestHost,
	0xe12fff1e, guestT, guestK, guestB, guestL,
}

// calloc(a, b): a*b if it fits in 32 bits, then on into malloc's routine
// (word 4 becomes the branch there)
var guestCalloc = []uint32{
	0xe0832190, // umull r2, r3, r0, r1
	0xe3530000, // cmp r3, #0
	0x1a000001, // bne host
	0xe1a00002, // mov r0, r2
	0xea000000, // b malloc's routine
	guestHost,
	0xe12fff1e, // bx lr
}

// stand-ins for the constants, filled in by guestAllocWords
const (
	guestT = 0xefff0001
	guestK = 0xefff0002
	guestB = 0xefff0003
	guestL = 0xefff0004
)

// guestAllocWords is a routine with its constants filled in.
func guestAllocWords(words []uint32, t, k, base, limit uint32) []uint32 {
	out := append([]uint32(nil), words...)
	for i, w := range out {
		switch w {
		case guestT:
			out[i] = t
		case guestK:
			out[i] = k
		case guestB:
			out[i] = base
		case guestL:
			out[i] = limit
		}
	}
	return out
}

// guestAlloc puts the routines in (Android apps, the heap's size codes in
// guest memory: m.codesAt).
func (m *Machine) guestAlloc() {
	if m.codesAt == 0 || os.Getenv("HOPPER_GUESTALLOC") == "0" {
		return
	}
	t := m.malloc(0x110)
	if t == 0 {
		return
	}
	h := &m.heap
	k := m.codesAt - h.base/16
	h.drain = func() []freed { return m.drainGuestCache(t) }
	ma := m.guestRoutine("_malloc", guestAllocWords(guestMalloc, t, k, h.base, h.limit)...)
	m.guestRoutine("_free", guestAllocWords(guestFree, t, k, h.base, h.limit)...)
	if ma != 0 {
		here := m.guestCode
		c := append([]uint32(nil), guestCalloc...)
		c[4] = 0xea000000 | (ma-(here+4*4+8))>>2&0xffffff
		m.guestRoutine("_calloc", c...)
	}
}

// drainGuestCache takes every block out of the guest's cache at t and
// gives them back to Hopper as freed blocks (when Hopper's heap runs out
// of room, so they can be joined into larger runs). Nothing is taken if a
// thread holds the cache at that moment.
func (m *Machine) drainGuestCache(t uint32) []freed {
	lock := (*uint32)(unsafe.Pointer(&m.RAM[t]))
	if !atomic.CompareAndSwapUint32(lock, 0, 1) {
		return nil
	}
	defer atomic.StoreUint32(lock, 0)
	h := &m.heap
	var out []freed
	for c := uint32(1); c <= 32; c++ {
		p := m.r32(t + 4*c)
		for n := 0; p != 0 && n < 2048; n++ {
			if p < h.base || p&15 != 0 || int((p-h.base)/16) >= len(h.codes) {
				break // not a block: the list ends here
			}
			i := (p - h.base) / 16
			if h.codes[i] != uint8(cachedCode|c) {
				break
			}
			h.codes[i] = 0
			out = append(out, freed{p, c * 16})
			p = m.r32(p)
		}
		m.w32(t+4*c, 0)
		m.w32(t+0x84+4*c, 0)
	}
	return out
}
