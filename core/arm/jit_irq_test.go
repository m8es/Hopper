//go:build amd64 && (linux || windows)

package arm

import (
	"encoding/binary"
	"testing"
)

// irqBus raises the CPU's IRQ line on a write to 0x80000000 and lowers it
// on a write to 0x80000004.
type irqBus struct{ c *CPU }

func (b *irqBus) Read(addr uint32, size int) uint32 { return 0 }
func (b *irqBus) Write(addr uint32, size int, val uint32) {
	switch addr {
	case 0x80000000:
		b.c.IRQLine = true
	case 0x80000004:
		b.c.IRQLine = false
	}
}

// An interrupt raised while interrupts are off is taken as soon as
// translated code turns them on, not at the end of the run: after each of
// 50 rounds the loop spins only until the handler sets r4.
func TestJITTakesIRQ(t *testing.T) {
	ram := make([]byte, 1<<20)
	bus := &irqBus{}
	c := New(ram, 0, bus)
	bus.c = c
	put := func(at uint32, ws ...uint32) {
		for i, w := range ws {
			binary.LittleEndian.PutUint32(ram[at+4*uint32(i):], w)
		}
	}
	put(0x18, 0xea0007f8) // IRQ vector: b 0x2000
	put(0x1000,
		0xe3a00102, // mov r0, #0x80000000
		0xe3a05032, // mov r5, #50
		0xe3a04000, // 1008: mov r4, #0
		0xe3a02001, // mov r2, #1
		0xe321f09f, // msr cpsr_c, #0x9f: interrupts off
		0xe5802000, // str r2, [r0]: raise
		0xe321f01f, // msr cpsr_c, #0x1f: interrupts on
		0xe2833001, // 101c: add r3, r3, #1
		0xe3540000, // cmp r4, #0
		0x0afffffc, // beq 101c
		0xe2555001, // subs r5, r5, #1
		0x1afffff5, // bne 1008
		0xeafffffe, // b .
	)
	put(0x2000,
		0xe3a04001, // mov r4, #1
		0xe5804004, // str r4, [r0, #4]: lower
		0xe25ef004, // subs pc, lr, #4
	)
	if !c.EnableJIT() {
		t.Skip("no translator here")
	}
	c.SetCPSR(ModeSYS, 0x1f)
	c.I = false
	c.Enter(0x1000)
	c.Run(200000)
	if c.R[5] != 0 {
		t.Fatalf("%d interrupts were not taken", c.R[5])
	}
	if c.R[3] > 50*8 {
		t.Errorf("the loops ran %d times in all before the interrupts were taken", c.R[3])
	}
}
