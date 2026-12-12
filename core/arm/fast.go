package arm

import "encoding/binary"

//go:generate python3 gen_fast.py

// condLUT[cond] has bit (N<<3 | Z<<2 | C<<1 | V) set when the condition holds.
var condLUT [16]uint16

func init() {
	for cond := uint32(0); cond < 16; cond++ {
		for f := 0; f < 16; f++ {
			n, z, cf, v := f&8 != 0, f&4 != 0, f&2 != 0, f&1 != 0
			var ok bool
			switch cond >> 1 {
			case 0:
				ok = z
			case 1:
				ok = cf
			case 2:
				ok = n
			case 3:
				ok = v
			case 4:
				ok = cf && !z
			case 5:
				ok = n == v
			case 6:
				ok = n == v && !z
			case 7:
				ok = true
			}
			if cond&1 != 0 && cond != 15 {
				ok = !ok
			}
			if ok {
				condLUT[cond] |= 1 << uint(f)
			}
		}
	}
	for i := range armFast {
		if armFast[i] == nil {
			armFast[i] = (*CPU).execARM
		}
	}
}

// runARM executes ARM-state instructions until n are done or the CPU leaves
// the fast path (Thumb state, halt, pending interrupt line, tracing).
func (c *CPU) runARM(n int) int {
	i := 0
	for i < n && !c.T && !c.Halted {
		if c.jit != nil {
			// translated code first; what it can't run comes back here
			if k := c.jit.run(c, n-i); k > 0 {
				i += k
				c.jitTries = 6
				if c.IRQLine || c.FIQLine {
					break // back to Run, which takes the interrupt
				}
				continue
			}
		}
		pc := c.R[15]
		if pc>>12 != c.xTag {
			// crossing into another page: let the slow path map it
			if _, ok := c.fetch32(pc); !ok {
				i++
				continue // prefetch abort taken
			}
			if pc>>12 != c.xTag {
				c.step() // not plain RAM
				i++
				continue
			}
		}
		// Stay inside this page (and this batch) without rechecking the mapping.
		page := c.Ram[c.xOff : c.xOff+4096 : c.xOff+4096]
		tag := c.xTag
		for i < n {
			insn := binary.LittleEndian.Uint32(page[pc&0xffc:])
			c.R[15] = pc + 8
			i++
			if c.InterpHist != nil {
				if insn>>28 == 0xf {
					c.InterpHist[insn&0xffb00f50]++
				} else {
					c.InterpHist[insn&0x0ff00ff0]++
				}
			}
			if cond := insn >> 28; cond != 0xe {
				if cond == 0xf {
					c.execARMUncond(insn)
					goto next
				}
				f := b2u(c.N)<<3 | b2u(c.Z)<<2 | b2u(c.C)<<1 | b2u(c.V)
				if condLUT[cond]>>f&1 == 0 {
					pc += 4
					c.R[15] = pc
					if pc>>12 != tag {
						break
					}
					continue
				}
			}
			armFast[insn>>16&0xff0|insn>>4&0xf](c, insn)
		next:
			if c.branch {
				c.branch = false
				pc = c.R[15]
				if c.T || pc&3 != 0 || pc>>12 != tag || c.jit != nil {
					break // (with the translator: a branch's target may be translated)
				}
			} else {
				pc += 4
				c.R[15] = pc
				if pc>>12 != tag {
					break
				}
			}
			// Anything that needs the outer loop's attention: WFI, an
			// interrupt line raised by a device write, a changed mapping.
			if c.Halted || c.IRQLine || c.FIQLine || c.xTag != tag {
				break
			}
			// Just out of translated code, one instruction at a time for
			// a few: what follows the one it couldn't take may be
			// translated. (Not always: code that runs once, as when a
			// level loads, would pay for the look-up at every step.)
			if c.jitTries > 0 {
				c.jitTries--
				break
			}
		}
		if c.IRQLine || c.FIQLine {
			break
		}
	}
	return i
}

// runThumb is step's Thumb half in a loop: while the code stays in one RAM
// page and nothing needs the slow path (an interrupt line, a trace, a
// mode change), instructions are fetched straight from the page. Each
// instruction does exactly what step does with it.
func (c *CPU) runThumb(n int) int {
	i := 0
	for i < n && c.T && !c.Halted && !c.IRQLine && !c.FIQLine {
		if c.jit != nil && c.IT == 0 {
			// translated code first, as runARM does
			if k := c.jit.run(c, n-i); k > 0 {
				i += k
				c.jitTries = 6
				continue
			}
		}
		pc := c.R[15]
		if pc>>12 != c.xTag || pc&0xffe == 0xffe {
			c.step() // maps the page, or an instruction across two pages
			i++
			continue
		}
		page := c.Ram[c.xOff : c.xOff+4096 : c.xOff+4096]
		tag := c.xTag
		hx := c.hx()
		for i < n {
			hw1 := uint32(binary.LittleEndian.Uint16(page[(pc^hx)&0xfff:]))
			leave := false
			c.R[15] = pc + 4
			c.itAdv = true
			if hw1 >= 0xe800 {
				hw2 := uint32(binary.LittleEndian.Uint16(page[((pc+2)^hx)&0xfff:]))
				if c.IT == 0 || c.condPass(c.IT>>4) {
					c.execThumb32(hw1, hw2)
				}
				if !c.branch {
					pc += 4
					c.R[15] = pc
				} else {
					c.branch = false
					pc = c.R[15]
					leave = !c.T || c.jit != nil
				}
			} else {
				if c.IT == 0 || c.condPass(c.IT>>4) {
					c.execThumb16(hw1)
				}
				if !c.branch {
					pc += 2
					c.R[15] = pc
				} else {
					c.branch = false
					pc = c.R[15]
					leave = !c.T || c.jit != nil
				}
			}
			if c.itAdv && c.IT != 0 {
				if c.IT&7 == 0 {
					c.IT = 0
				} else {
					c.IT = c.IT&0xe0 | (c.IT<<1)&0x1f
				}
			}
			i++
			// (T only changes with a branch, checked above)
			if leave || pc>>12 != tag || pc&0xffe == 0xffe || c.Halted || c.IRQLine || c.FIQLine || c.xTag != tag {
				break
			}
			if c.jitTries > 0 && c.IT == 0 {
				c.jitTries--
				break
			}
		}
	}
	return i
}

// oneARM runs the one ARM instruction at R15 the interpreter's way, for
// the translator when a block stops at an instruction it couldn't take;
// false when it must be left to runARM (the page isn't the mapped one,
// or something is waiting for the outer loop).
func (c *CPU) oneARM() bool {
	pc := c.R[15]
	if c.T || pc&3 != 0 || pc>>12 != c.xTag || c.Halted || c.IRQLine || c.FIQLine {
		return false
	}
	insn := binary.LittleEndian.Uint32(c.Ram[c.xOff+pc&0xffc:])
	c.R[15] = pc + 8
	if c.InterpHist != nil {
		if insn>>28 == 0xf {
			c.InterpHist[insn&0xffb00f50]++
		} else {
			c.InterpHist[insn&0x0ff00ff0]++
		}
	}
	if c.NoneHist != nil {
		c.NoneHist[insn]++
	}
	if cond := insn >> 28; cond != 0xe {
		if cond == 0xf {
			c.execARMUncond(insn)
			goto done
		}
		f := b2u(c.N)<<3 | b2u(c.Z)<<2 | b2u(c.C)<<1 | b2u(c.V)
		if condLUT[cond]>>f&1 == 0 {
			c.R[15] = pc + 4
			return true
		}
	}
	armFast[insn>>16&0xff0|insn>>4&0xf](c, insn)
done:
	if c.branch {
		c.branch = false
	} else {
		c.R[15] = pc + 4
	}
	return true
}
