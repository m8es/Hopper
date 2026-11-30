// armtest runs a bare-metal test binary: loaded at 0x80000000, byte writes to
// 0xC0000000 are console output, any write to 0xC0000004 exits.
package main

import (
	"fmt"
	"os"

	"leapemu/core/arm"
)

type bus struct{ done bool }

func (b *bus) Read(addr uint32, size int) uint32 { return 0 }
func (b *bus) Write(addr uint32, size int, v uint32) {
	switch addr {
	case 0xC0000000:
		os.Stdout.Write([]byte{byte(v)})
	case 0xC0000004:
		b.done = true
	}
}

func main() {
	img, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	ram := make([]byte, 16<<20)
	copy(ram, img)
	b := &bus{}
	c := arm.New(ram, 0x80000000, b)
	c.R[15] = 0x80000000
	c.CPACR = 0x00f00000
	c.FPEXC = 1 << 30
	c.OnUndef = func(c *arm.CPU, pc, insn uint32) bool {
		fmt.Printf("\nUNDEF at %08x insn %08x thumb=%v\n%s", pc, insn, c.T, c)
		b.done = true
		return true
	}
	for !b.done && c.Insns < 4e9 {
		c.Run(100000)
		if c.Halted {
			break
		}
	}
	fmt.Fprintf(os.Stderr, "insns=%d\n", c.Insns)
}
