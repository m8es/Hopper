package gpl32900

import (
	"encoding/binary"

	"leapemu/core/arm"
)

// Some InnoTab games (TMNT's levels) wait with a delay loop: a function
// that counts r4 times over r2 rounds of 32 no-ops. In TMNT it takes about
// three quarters of everything the processor runs. Hopper finds it when the
// processor is caught inside it (checked every 64 runs of 2000 instructions), puts an undefined
// instruction on its first no-op, and when that runs, credits the
// emulated clock with the instructions the rest of the loop would have
// run and returns, so the game waits just as long but the PC does not.

// delayFn is the function, word by word; 0 words are the counts (any).
var delayFn = func() []uint32 {
	w := []uint32{0xe92d1fff, 0xe3a03000, 0, 0xe3a01000, 0}
	for i := 0; i < 32; i++ {
		w = append(w, 0xe1a00000)
	}
	return append(w, 0xe2811001, 0xe1510002, 0xbaffffdc, 0xe2833001, 0xe1530004, 0xbaffffd7, 0xe8bd1fff, 0xe12fff1e)
}()

const (
	delayBody  = 5          // the first no-op
	delayPop   = 5 + 32 + 6 // the pop that ends it
	delayTrap  = 0xe7f00ef0 // a permanently undefined instruction (UDF)
	delayRound = 32 + 3     // instructions per inner round
)

// delayMatch reports whether the delay function starts at RAM offset o
// (with its first no-op patched or not).
func (m *Machine) delayMatch(o uint32) bool {
	if o&3 != 0 || int(o)+len(delayFn)*4 > len(m.RAM) {
		return false
	}
	for i, w := range delayFn {
		v := binary.LittleEndian.Uint32(m.RAM[int(o)+i*4:])
		switch {
		case i == 2 || i == 4: // mov r4,#outer and mov r2,#inner
			if v&0xfffff000 != 0xe3a00000|uint32(6-i)<<12 {
				return false
			}
		case i == delayBody && v == delayTrap:
		case v != w:
			return false
		}
	}
	return true
}

// delayFind is called now and then between runs of instructions: if the
// processor is in a delay loop of a program (not the kernel) not yet
// patched, patch it.
func (m *Machine) delayFind() {
	c := m.CPU
	pc := c.R[15]
	if c.T || pc >= 0xc0000000 {
		return
	}
	for back := uint32(0); back <= uint32(len(delayFn))*4; back += 4 {
		va := pc - back
		o, ok := c.RamOffset(va)
		if !ok || !m.delayMatch(o) {
			continue
		}
		b := o + delayBody*4
		binary.LittleEndian.PutUint32(m.RAM[b:], delayTrap)
		return
	}
}

// delayTrapped handles the patched instruction: the rest of the loop is
// skipped and its time credited.
func (m *Machine) delayTrapped(c *arm.CPU, pc, insn uint32) bool {
	if insn != delayTrap {
		return false
	}
	start := pc - delayBody*4
	if o, ok := c.RamOffset(start); !ok || !m.delayMatch(o) {
		return false
	}
	r1, r2, r3, r4 := c.R[1], c.R[2], c.R[3], c.R[4]
	if r3 >= r4 || r1 > r2 {
		return false
	}
	ins := uint64(r2-r1)*delayRound + uint64(r4-r3-1)*(uint64(r2)*delayRound+4) + 3
	m.delaySkipped += ins
	c.R[1], c.R[3] = r2, r4
	c.Jump(start + delayPop*4)
	return true
}
