package arm

import (
	"encoding/binary"
	"sync"
	"testing"
	"time"
)

// Two CPUs on one RAM add to the same counters at once with LDREX/STREX
// (and LDREXD/STREXD): with SetSharedMemory no increment is lost, in
// translated code or interpreted.
func TestExclusiveTwoCores(t *testing.T) {
	prog := []uint32{
		0xe3a05801, // 1000 mov r5, #65536: the rounds
		0xe1940f9f, // 1004 ldrex r0, [r4]
		0xe2800001, // 1008 add r0, r0, #1
		0xe1841f90, // 100c strex r1, r0, [r4]
		0xe3510000, // 1010 cmp r1, #0
		0x1afffffa, // 1014 bne 1004
		0xe1b62f9f, // 1018 ldrexd r2, r3, [r6]
		0xe2922001, // 101c adds r2, r2, #1
		0xe2a33000, // 1020 adc r3, r3, #0
		0xe1a61f92, // 1024 strexd r1, r2, r3, [r6]
		0xe3510000, // 1028 cmp r1, #0
		0x1afffff9, // 102c bne 1018
		0xe2555001, // 1030 subs r5, r5, #1
		0x1afffff2, // 1034 bne 1004
		0xeafffffe, // 1038 b .
	}
	for _, jit := range []bool{false, true} {
		ram := make([]byte, 2<<20)
		for i, w := range prog {
			binary.LittleEndian.PutUint32(ram[0x1000+4*i:], w)
		}
		binary.LittleEndian.PutUint64(ram[0x4000:], 0xfffff000) // the doubleword carries into its upper half
		var wg sync.WaitGroup
		for k := 0; k < 2; k++ {
			c := New(ram, 0, nil)
			c.Reset()
			c.SetCPSR(ModeUSR, 0x1f)
			c.SetSharedMemory(true)
			if jit && !c.EnableJIT() {
				t.Skip("no translator here")
			}
			c.R[4], c.R[6] = 0x3000, 0x4000
			c.Enter(0x1000)
			wg.Add(1)
			go func() {
				defer wg.Done()
				for end := time.Now().Add(20 * time.Second); time.Now().Before(end) && c.R[15] != 0x1038; {
					c.Run(1000)
				}
				if c.R[15] != 0x1038 {
					t.Errorf("translated %v: a core did not finish (pc %#x, r5 %d)", jit, c.R[15], c.R[5])
				}
			}()
		}
		wg.Wait()
		if n := binary.LittleEndian.Uint32(ram[0x3000:]); n != 2*65536 {
			t.Errorf("translated %v: the word counter is %d, want %d", jit, n, 2*65536)
		}
		if n := binary.LittleEndian.Uint64(ram[0x4000:]); n != 0xfffff000+2*65536 {
			t.Errorf("translated %v: the doubleword counter is %#x, want %#x", jit, n, 0xfffff000+2*65536)
		}
	}
}
