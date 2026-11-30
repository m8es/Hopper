package arm

import (
	"encoding/binary"
	"testing"
)

type nullBus struct{}

func (nullBus) Read(uint32, int) uint32   { return 0 }
func (nullBus) Write(uint32, int, uint32) {}

// ARMv5 page tables as Linux 2.6 builds them for an ARM926: sections with
// bit 4 set must still be executable, small pages with all four AP fields
// set to "read/write" must be writable (ARMv7 rules would read bit 9 as APX
// and make them read-only), and a misaligned word load rotates.
func TestARMv5PageTables(t *testing.T) {
	ram := make([]byte, 1<<20)
	c := New(ram, 0, nullBus{})
	c.V5 = true
	put := func(a, v uint32) { binary.LittleEndian.PutUint32(ram[a:], v) }
	const l1, l2 = 0x4000, 0x8000
	// VA 0x00000000: section, AP=3, domain 0, bit 4 set
	put(l1+0, 0x00000000|3<<10|1<<4|2)
	// VA 0x00100000: coarse table at l2, domain 0
	put(l1+4, l2|1)
	// its first small page -> PA 0x20000, all four AP fields = 3
	put(l2, 0x20000|0xff0|2)
	c.TTBR0, c.DACR = l1, 1 // domain 0: client
	c.SCTLR |= 1
	c.mmuOn = true
	c.priv = 0 // user mode: permissions matter
	c.FlushTLB()
	if _, ok := c.fetch32(0x100); !ok {
		t.Fatal("section with bit 4 set is not executable")
	}
	if !c.Write32(0x100000, 0x11223344) {
		t.Fatal("small page with AP=3 everywhere is not writable")
	}
	if v, _ := c.Read32(0x100001); v != 0x44112233 {
		t.Fatalf("misaligned load gave %08x, want rotated 44112233", v)
	}
}
