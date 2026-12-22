package n64

import (
	"encoding/binary"
	"math/bits"
)

// RSP is the Reality Signal Processor: a 32-bit MIPS core without
// multiply, divide or exceptions, running from its 4 KB instruction memory
// on its 4 KB data memory, with a vector unit (COP2) of 32 registers of
// eight 16-bit lanes and a 48-bit accumulator per lane. Its COP0 registers
// are the SP and DP registers the main processor sees.
type RSP struct {
	m   *Machine
	PC  uint32
	npc uint32
	R   [32]uint32

	V   [32][8]uint16
	acc [8]uint64 // 48 bits

	vcoC, vcoN, vccL, vccH, vce uint8 // flag registers, a bit a lane

	divIn, divOut uint32
	divDP         bool

	delay bool
	stall int // extra steps the last instruction took

	half, lastVec bool // the last instruction may pair with the next; it was a vector one
}

// semaReadSteps is how many steps a read of the semaphore costs the RSP.
const semaReadSteps = 10

func (r *RSP) reset() {
	m := r.m
	*r = RSP{m: m, npc: 4}
}

// SetPC is a write to SP_PC.
func (r *RSP) SetPC(v uint32) {
	r.PC = v & 0xFFC
	r.npc = (r.PC + 4) & 0xFFC
	r.delay = false
}

func (r *RSP) dmem() []byte { return r.m.DMEM[:] }

func (r *RSP) lb(a uint32) uint8 { return r.m.DMEM[a&0xFFF] }

func (r *RSP) lh(a uint32) uint16 {
	return uint16(r.lb(a))<<8 | uint16(r.lb(a+1))
}

func (r *RSP) lw(a uint32) uint32 {
	return uint32(r.lh(a))<<16 | uint32(r.lh(a+2))
}

func (r *RSP) sb(a uint32, v uint8) { r.m.DMEM[a&0xFFF] = v }

func (r *RSP) sh(a uint32, v uint16) {
	r.sb(a, uint8(v>>8))
	r.sb(a+1, uint8(v))
}

func (r *RSP) sw(a uint32, v uint32) {
	r.sh(a, uint16(v>>16))
	r.sh(a+2, uint16(v))
}

// Run runs up to n instructions while the RSP is not halted.
func (r *RSP) Run(n int) {
	m := r.m
	for i := 0; i < n && m.spStatus&1 == 0; i++ {
		pc := r.PC & 0xFFC
		insn := binary.BigEndian.Uint32(m.IMEM[pc:])
		// The RSP issues a scalar and a vector instruction together:
		// the second of such a pair takes no cycle of its own.
		vec := insn>>26 == 0x12 && insn&(1<<25) != 0
		if rspPair && r.half && vec != r.lastVec {
			i--
			r.half = false
		} else {
			r.half = true
		}
		r.lastVec = vec
		r.PC = r.npc
		r.npc = (r.npc + 4) & 0xFFC
		r.delay = false
		r.exec(insn, pc)
		r.R[0] = 0
		i += r.stall
		r.stall = 0
		if m.spStatus&(1<<5) != 0 { // single step
			m.spStatus |= 1
		}
	}
}

// rspPair: count dual-issued scalar and vector instructions as one cycle.
var rspPair = true

func (r *RSP) branch(taken bool, target uint32) {
	r.delay = true
	if taken {
		r.npc = target & 0xFFC
	}
}

func (r *RSP) exec(insn, pc uint32) {
	op := insn >> 26
	rs := insn >> 21 & 31
	rt := insn >> 16 & 31
	imm := uint32(int32(int16(insn)))
	g := &r.R
	bt := pc + 4 + imm<<2
	switch op {
	case 0x00:
		rd := insn >> 11 & 31
		sa := insn >> 6 & 31
		switch insn & 63 {
		case 0x00:
			g[rd] = g[rt] << sa
		case 0x02:
			g[rd] = g[rt] >> sa
		case 0x03:
			g[rd] = uint32(int32(g[rt]) >> sa)
		case 0x04:
			g[rd] = g[rt] << (g[rs] & 31)
		case 0x06:
			g[rd] = g[rt] >> (g[rs] & 31)
		case 0x07:
			g[rd] = uint32(int32(g[rt]) >> (g[rs] & 31))
		case 0x08:
			r.branch(true, g[rs])
		case 0x09:
			t := g[rs]
			g[rd] = (pc + 8) & 0xFFC
			r.branch(true, t)
		case 0x0D: // BREAK
			m := r.m
			m.spStatus |= 1 | 2
			if m.spStatus&(1<<6) != 0 {
				m.schedule(spDoneDelay, evSPDone)
			}
		case 0x20, 0x21:
			g[rd] = g[rs] + g[rt]
		case 0x22, 0x23:
			g[rd] = g[rs] - g[rt]
		case 0x24:
			g[rd] = g[rs] & g[rt]
		case 0x25:
			g[rd] = g[rs] | g[rt]
		case 0x26:
			g[rd] = g[rs] ^ g[rt]
		case 0x27:
			g[rd] = ^(g[rs] | g[rt])
		case 0x2A:
			g[rd] = uint32(b2u(int32(g[rs]) < int32(g[rt])))
		case 0x2B:
			g[rd] = uint32(b2u(g[rs] < g[rt]))
		}
	case 0x01:
		v := int32(g[rs])
		switch rt {
		case 0x00:
			r.branch(v < 0, bt)
		case 0x01:
			r.branch(v >= 0, bt)
		case 0x10:
			g[31] = (pc + 8) & 0xFFC
			r.branch(v < 0, bt)
		case 0x11:
			g[31] = (pc + 8) & 0xFFC
			r.branch(v >= 0, bt)
		}
	case 0x02:
		r.branch(true, insn<<2)
	case 0x03:
		g[31] = (pc + 8) & 0xFFC
		r.branch(true, insn<<2)
	case 0x04:
		r.branch(g[rs] == g[rt], bt)
	case 0x05:
		r.branch(g[rs] != g[rt], bt)
	case 0x06:
		r.branch(int32(g[rs]) <= 0, bt)
	case 0x07:
		r.branch(int32(g[rs]) > 0, bt)
	case 0x08, 0x09:
		g[rt] = g[rs] + imm
	case 0x0A:
		g[rt] = uint32(b2u(int32(g[rs]) < int32(imm)))
	case 0x0B:
		g[rt] = uint32(b2u(g[rs] < imm))
	case 0x0C:
		g[rt] = g[rs] & (imm & 0xFFFF)
	case 0x0D:
		g[rt] = g[rs] | (imm & 0xFFFF)
	case 0x0E:
		g[rt] = g[rs] ^ (imm & 0xFFFF)
	case 0x0F:
		g[rt] = imm << 16
	case 0x10:
		rd := insn >> 11 & 31
		switch rs {
		case 0x00: // MFC0
			g[rt] = r.cop0Read(rd)
		case 0x04: // MTC0
			r.cop0Write(rd, g[rt])
		}
	case 0x12:
		r.cop2(insn)
	case 0x20:
		g[rt] = uint32(int32(int8(r.lb(g[rs] + imm))))
	case 0x21:
		g[rt] = uint32(int32(int16(r.lh(g[rs] + imm))))
	case 0x23, 0x27:
		g[rt] = r.lw(g[rs] + imm)
	case 0x24:
		g[rt] = uint32(r.lb(g[rs] + imm))
	case 0x25:
		g[rt] = uint32(r.lh(g[rs] + imm))
	case 0x28:
		r.sb(g[rs]+imm, uint8(g[rt]))
	case 0x29:
		r.sh(g[rs]+imm, uint16(g[rt]))
	case 0x2B:
		r.sw(g[rs]+imm, g[rt])
	case 0x32:
		r.lwc2(insn)
	case 0x3A:
		r.swc2(insn)
	}
}

func (r *RSP) cop0Read(n uint32) uint32 {
	m := r.m
	if n == 7 {
		// A semaphore read goes out over the bus and takes the RSP many
		// cycles. The 6105 boot's RSP program waits for the semaphore with
		// a count that is only long enough because of this.
		r.stall += semaReadSteps
	}
	if n < 8 {
		return m.spRead(n)
	}
	switch n - 8 {
	case 0:
		return m.dpStart
	case 1:
		return m.dpEnd
	case 2:
		return m.dpCur
	case 3:
		return m.dpStatus
	}
	return 0
}

func (r *RSP) cop0Write(n, v uint32) {
	m := r.m
	if n < 8 {
		if n == 4 {
			m.spStatusWrite(v)
			return
		}
		m.spWrite(n, v)
		return
	}
	m.dpWrite(n-8, v)
}

// --- vector unit ---

// lane gives the lane of vt read for lane i under element e.
func elem(e, i uint32) uint32 {
	switch {
	case e < 2:
		return i
	case e < 4:
		return i&^1 | (e & 1)
	case e < 8:
		return i&^3 | (e & 3)
	}
	return e & 7
}

func (r *RSP) vt(vt, e uint32) (out [8]uint16) {
	for i := uint32(0); i < 8; i++ {
		out[i] = r.V[vt][elem(e, i)]
	}
	return
}

func sext48(v uint64) int64 { return int64(v<<16) >> 16 }

func (r *RSP) accHi(i int) uint16  { return uint16(r.acc[i] >> 32) }
func (r *RSP) accMid(i int) uint16 { return uint16(r.acc[i] >> 16) }
func (r *RSP) accLo(i int) uint16  { return uint16(r.acc[i]) }
func (r *RSP) setLo(i int, v uint16) {
	r.acc[i] = r.acc[i]&^0xFFFF | uint64(v)
}

// sclamp clamps the accumulator's high 32 bits to a signed 16-bit value.
func (r *RSP) sclamp(i int) uint16 {
	v := int32(uint32(r.acc[i] >> 16))
	if v < -32768 {
		return 0x8000
	}
	if v > 32767 {
		return 0x7FFF
	}
	return uint16(v)
}

// uclampLo is VMADL/VMADN's result: the low part, unless the accumulator
// is out of range.
func (r *RSP) uclampLo(i int) uint16 {
	v := int32(uint32(r.acc[i] >> 16))
	if v < -32768 {
		return 0
	}
	if v > 32767 {
		return 0xFFFF
	}
	return r.accLo(i)
}

func (r *RSP) cop2(insn uint32) {
	rt := insn >> 16 & 31
	rd := insn >> 11 & 31
	if insn&(1<<25) == 0 {
		e := insn >> 7 & 15
		switch insn >> 21 & 31 {
		case 0x00: // MFC2
			b0 := r.vbyte(rd, e)
			b1 := r.vbyte(rd, (e+1)&15)
			r.R[rt] = uint32(int32(int16(uint16(b0)<<8 | uint16(b1))))
		case 0x02: // CFC2
			var v uint16
			switch rd & 3 {
			case 0:
				v = uint16(r.vcoN)<<8 | uint16(r.vcoC)
			case 1:
				v = uint16(r.vccH)<<8 | uint16(r.vccL)
			default:
				v = uint16(r.vce)
			}
			r.R[rt] = uint32(int32(int16(v)))
		case 0x04: // MTC2
			v := uint16(r.R[rt])
			r.setVbyte(rd, e, uint8(v>>8))
			if e < 15 {
				r.setVbyte(rd, e+1, uint8(v))
			}
		case 0x06: // CTC2
			v := r.R[rt]
			switch rd & 3 {
			case 0:
				r.vcoC, r.vcoN = uint8(v), uint8(v>>8)
			case 1:
				r.vccL, r.vccH = uint8(v), uint8(v>>8)
			default:
				r.vce = uint8(v)
			}
		}
		return
	}
	e := insn >> 21 & 15
	vs := insn >> 11 & 31
	vd := insn >> 6 & 31
	s := r.V[vs]
	t := r.vt(rt, e)
	var d [8]uint16
	switch insn & 63 {
	case 0x00, 0x01: // VMULF, VMULU
		for i := 0; i < 8; i++ {
			p := int64(int16(s[i]))*int64(int16(t[i]))*2 + 0x8000
			r.acc[i] = uint64(p) & 0xFFFFFFFFFFFF
			if insn&1 == 0 {
				d[i] = r.sclamp(i)
			} else {
				d[i] = r.uclampHi(i)
			}
		}
	case 0x02, 0x0A: // VRNDP, VRNDN
		for i := 0; i < 8; i++ {
			var add int64
			if vs&1 != 0 {
				add = int64(int16(t[i])) << 16
			} else {
				add = int64(int16(t[i]))
			}
			a := sext48(r.acc[i])
			if (insn&63 == 0x02 && a >= 0) || (insn&63 == 0x0A && a < 0) {
				a += add
			}
			r.acc[i] = uint64(a) & 0xFFFFFFFFFFFF
			d[i] = r.sclamp(i)
		}
	case 0x03: // VMULQ
		for i := 0; i < 8; i++ {
			p := int64(int16(s[i])) * int64(int16(t[i]))
			if p < 0 {
				p += 31
			}
			r.acc[i] = uint64(p<<16) & 0xFFFFFFFFFFFF
			v := int32(uint32(r.acc[i]>>16)) >> 1
			if v > 32767 {
				v = 32767
			} else if v < -32768 {
				v = -32768
			}
			d[i] = uint16(v) &^ 15
		}
	case 0x04: // VMUDL
		for i := 0; i < 8; i++ {
			r.acc[i] = uint64(uint32(s[i])*uint32(t[i])) >> 16
			d[i] = r.accLo(i)
		}
	case 0x05: // VMUDM
		for i := 0; i < 8; i++ {
			r.acc[i] = uint64(int64(int16(s[i]))*int64(t[i])) & 0xFFFFFFFFFFFF
			d[i] = r.sclamp(i)
		}
	case 0x06: // VMUDN
		for i := 0; i < 8; i++ {
			r.acc[i] = uint64(int64(s[i])*int64(int16(t[i]))) & 0xFFFFFFFFFFFF
			d[i] = r.uclampLo(i)
		}
	case 0x07: // VMUDH
		for i := 0; i < 8; i++ {
			r.acc[i] = uint64(int64(int16(s[i]))*int64(int16(t[i]))<<16) & 0xFFFFFFFFFFFF
			d[i] = r.sclamp(i)
		}
	case 0x08, 0x09: // VMACF, VMACU
		for i := 0; i < 8; i++ {
			p := int64(int16(s[i])) * int64(int16(t[i])) * 2
			r.acc[i] = uint64(sext48(r.acc[i])+p) & 0xFFFFFFFFFFFF
			if insn&1 == 0 {
				d[i] = r.sclamp(i)
			} else {
				d[i] = r.uclampHi(i)
			}
		}
	case 0x0B: // VMACQ
		for i := 0; i < 8; i++ {
			a := sext48(r.acc[i])
			if a>>16&(1<<5) != 0 {
				// the accumulator's bit 21 decides the rounding direction
			}
			v := int32(a>>17) & ^15
			if v > 32767 {
				v = 32767
			} else if v < -32768 {
				v = -32768
			}
			d[i] = uint16(v)
		}
	case 0x0C: // VMADL
		for i := 0; i < 8; i++ {
			p := int64(uint32(s[i])*uint32(t[i])) >> 16
			r.acc[i] = uint64(sext48(r.acc[i])+p) & 0xFFFFFFFFFFFF
			d[i] = r.uclampLo(i)
		}
	case 0x0D: // VMADM
		for i := 0; i < 8; i++ {
			p := int64(int16(s[i])) * int64(t[i])
			r.acc[i] = uint64(sext48(r.acc[i])+p) & 0xFFFFFFFFFFFF
			d[i] = r.sclamp(i)
		}
	case 0x0E: // VMADN
		for i := 0; i < 8; i++ {
			p := int64(s[i]) * int64(int16(t[i]))
			r.acc[i] = uint64(sext48(r.acc[i])+p) & 0xFFFFFFFFFFFF
			d[i] = r.uclampLo(i)
		}
	case 0x0F: // VMADH
		for i := 0; i < 8; i++ {
			p := int64(int16(s[i])) * int64(int16(t[i])) << 16
			r.acc[i] = uint64(sext48(r.acc[i])+p) & 0xFFFFFFFFFFFF
			d[i] = r.sclamp(i)
		}
	case 0x10: // VADD
		for i := 0; i < 8; i++ {
			v := int32(int16(s[i])) + int32(int16(t[i])) + int32(r.vcoC>>i&1)
			r.setLo(i, uint16(v))
			d[i] = clamp16(v)
		}
		r.vcoC, r.vcoN = 0, 0
	case 0x11: // VSUB
		for i := 0; i < 8; i++ {
			v := int32(int16(s[i])) - int32(int16(t[i])) - int32(r.vcoC>>i&1)
			r.setLo(i, uint16(v))
			d[i] = clamp16(v)
		}
		r.vcoC, r.vcoN = 0, 0
	case 0x13: // VABS
		for i := 0; i < 8; i++ {
			a, b := int16(s[i]), int16(t[i])
			var v int16
			switch {
			case a < 0:
				if b == -32768 {
					r.setLo(i, 0x8000)
					d[i] = 0x7FFF
					continue
				}
				v = -b
			case a > 0:
				v = b
			}
			r.setLo(i, uint16(v))
			d[i] = uint16(v)
		}
	case 0x14: // VADDC
		r.vcoC, r.vcoN = 0, 0
		for i := 0; i < 8; i++ {
			v := uint32(s[i]) + uint32(t[i])
			r.setLo(i, uint16(v))
			d[i] = uint16(v)
			if v > 0xFFFF {
				r.vcoC |= 1 << i
			}
		}
	case 0x15: // VSUBC
		r.vcoC, r.vcoN = 0, 0
		for i := 0; i < 8; i++ {
			v := int32(s[i]) - int32(t[i])
			r.setLo(i, uint16(v))
			d[i] = uint16(v)
			if v < 0 {
				r.vcoC |= 1 << i
			}
			if v != 0 {
				r.vcoN |= 1 << i
			}
		}
	case 0x1D: // VSAR
		for i := 0; i < 8; i++ {
			switch e {
			case 8:
				d[i] = r.accHi(i)
			case 9:
				d[i] = r.accMid(i)
			case 10:
				d[i] = r.accLo(i)
			}
		}
	case 0x20, 0x21, 0x22, 0x23: // VLT VEQ VNE VGE
		var cc uint8
		for i := 0; i < 8; i++ {
			a, b := int16(s[i]), int16(t[i])
			c, n := r.vcoC>>i&1 != 0, r.vcoN>>i&1 != 0
			var on bool
			switch insn & 63 {
			case 0x20:
				on = a < b || (a == b && c && n)
			case 0x21:
				on = a == b && !n
			case 0x22:
				on = a != b || n
			case 0x23:
				on = a > b || (a == b && !(c && n))
			}
			v := t[i]
			if on {
				cc |= 1 << i
				v = s[i]
			}
			r.setLo(i, v)
			d[i] = v
		}
		r.vccL, r.vccH = cc, 0
		r.vcoC, r.vcoN = 0, 0
	case 0x24: // VCL
		for i := 0; i < 8; i++ {
			a, b := uint32(s[i]), uint32(t[i])
			bit := uint8(1) << i
			le, ge := r.vccL&bit != 0, r.vccH&bit != 0
			var v uint16
			if r.vcoC&bit != 0 { // signs differed
				if r.vcoN&bit == 0 {
					// unsigned 16-bit compares against -vt
					neg := (0x10000 - b) & 0xFFFF
					if r.vce&bit != 0 { // high halves summed to -1: vs <= -vt
						le = a <= neg
					} else { // high halves summed to 0: vs == -vt
						le = a == neg
					}
				}
				if le {
					v = uint16(-int32(b))
				} else {
					v = uint16(a)
				}
			} else {
				if r.vcoN&bit == 0 {
					ge = a >= b
				}
				if ge {
					v = uint16(b)
				} else {
					v = uint16(a)
				}
			}
			r.vccL = r.vccL&^bit | uint8(b2u(le))<<i
			r.vccH = r.vccH&^bit | uint8(b2u(ge))<<i
			r.setLo(i, v)
			d[i] = v
		}
		r.vcoC, r.vcoN, r.vce = 0, 0, 0
	case 0x25: // VCH
		r.vcoC, r.vcoN, r.vccL, r.vccH, r.vce = 0, 0, 0, 0, 0
		for i := 0; i < 8; i++ {
			a, b := int32(int16(s[i])), int32(int16(t[i]))
			var le, ge, ce, ne bool
			var v int32
			if (a ^ b) < 0 {
				r.vcoC |= 1 << i
				ge = b < 0
				le = a+b <= 0
				ce = a+b == -1
				ne = a+b != 0 && !ce
				if le {
					v = -b
				} else {
					v = a
				}
			} else {
				le = b < 0
				ge = a-b >= 0
				ne = a-b != 0
				if ge {
					v = b
				} else {
					v = a
				}
			}
			if le {
				r.vccL |= 1 << i
			}
			if ge {
				r.vccH |= 1 << i
			}
			if ce {
				r.vce |= 1 << i
			}
			if ne {
				r.vcoN |= 1 << i
			}
			r.setLo(i, uint16(v))
			d[i] = uint16(v)
		}
	case 0x26: // VCR
		r.vcoC, r.vcoN, r.vccL, r.vccH, r.vce = 0, 0, 0, 0, 0
		for i := 0; i < 8; i++ {
			a, b := int32(int16(s[i])), int32(int16(t[i]))
			var le, ge bool
			var v int32
			if (a ^ b) < 0 {
				ge = b < 0
				le = a+b+1 <= 0
				if le {
					v = ^b
				} else {
					v = a
				}
			} else {
				le = b < 0
				ge = a-b >= 0
				if ge {
					v = b
				} else {
					v = a
				}
			}
			if le {
				r.vccL |= 1 << i
			}
			if ge {
				r.vccH |= 1 << i
			}
			r.setLo(i, uint16(v))
			d[i] = uint16(v)
		}
	case 0x27: // VMRG
		for i := 0; i < 8; i++ {
			v := t[i]
			if r.vccL>>i&1 != 0 {
				v = s[i]
			}
			r.setLo(i, v)
			d[i] = v
		}
		r.vcoC, r.vcoN = 0, 0
	case 0x28, 0x29, 0x2A, 0x2B, 0x2C, 0x2D:
		for i := 0; i < 8; i++ {
			var v uint16
			switch insn & 63 {
			case 0x28:
				v = s[i] & t[i]
			case 0x29:
				v = ^(s[i] & t[i])
			case 0x2A:
				v = s[i] | t[i]
			case 0x2B:
				v = ^(s[i] | t[i])
			case 0x2C:
				v = s[i] ^ t[i]
			case 0x2D:
				v = ^(s[i] ^ t[i])
			}
			r.setLo(i, v)
			d[i] = v
		}
	case 0x30, 0x31, 0x32, 0x34, 0x35, 0x36, 0x33: // VRCP VRCPL VRCPH VRSQ VRSQL VRSQH VMOV
		de := vs & 7
		ve := e & 7
		in := r.V[rt][ve]
		d = r.V[vd]
		switch insn & 63 {
		case 0x33: // VMOV: the lane of vt that e picks for lane de
			d[de] = r.V[rt][elem(e, de)]
		case 0x32, 0x36: // VRCPH, VRSQH
			r.divIn = uint32(in) << 16
			r.divDP = true
			d[de] = uint16(r.divOut >> 16)
		default:
			var x int32
			if r.divDP && (insn&63 == 0x31 || insn&63 == 0x35) {
				x = int32(r.divIn | uint32(in))
			} else {
				x = int32(int16(in))
			}
			r.divDP = false
			if insn&63 <= 0x31 {
				r.divOut = rcp(x)
			} else {
				r.divOut = rsq(x)
			}
			d[de] = uint16(r.divOut)
		}
		for i := 0; i < 8; i++ {
			r.setLo(i, t[i])
		}
	case 0x37, 0x3F: // VNOP, VNULL
		return
	default:
		// The unused opcodes put vs+vt in the accumulator's low lanes and
		// clear vd.
		for i := 0; i < 8; i++ {
			r.setLo(i, s[i]+t[i])
		}
	}
	r.V[vd] = d
}

// uclampHi is VMULU/VMACU's result.
func (r *RSP) uclampHi(i int) uint16 {
	v := int32(uint32(r.acc[i] >> 16))
	if v < 0 {
		return 0
	}
	if v > 32767 {
		return 0xFFFF
	}
	return uint16(v)
}

func clamp16(v int32) uint16 {
	if v > 32767 {
		return 0x7FFF
	}
	if v < -32768 {
		return 0x8000
	}
	return uint16(v)
}

var rcpTab, rsqTab [512]uint16

func init() {
	for i := range rcpTab {
		rcpTab[i] = uint16((uint64(1)<<34/uint64(i+512) + 1) >> 8)
	}
	// Entry 0 (inputs that are powers of two) is 0xFFFF on the chip: the
	// formula gives 0x20000, which does not fit with the implied top bit and
	// would halve those results.
	rcpTab[0] = 0xFFFF
	for i := range rsqTab {
		// bit 0 of the index is the input's exponent parity
		a := uint64(i+512) >> uint(i&1)
		b := uint64(1) << 17
		for a*(b+1)*(b+1) < 1<<44 {
			b++
		}
		rsqTab[i] = uint16(b >> 1)
	}
}

func rcp(x int32) uint32 {
	if x == 0 {
		return 0x7FFFFFFF
	}
	if uint32(x) == 0xFFFF8000 {
		return 0xFFFF0000
	}
	neg := x < 0
	ax := uint32(x)
	if neg {
		if x < -32768 {
			ax = ^uint32(x)
		} else {
			ax = uint32(-x)
		}
	}
	shift := uint32(bits.LeadingZeros32(ax))
	idx := (ax << shift) >> 22 & 0x1FF
	res := ((0x10000 | uint32(rcpTab[idx])) << 14) >> (31 - shift)
	if neg {
		res = ^res
	}
	return res
}

func rsq(x int32) uint32 {
	if x == 0 {
		return 0x7FFFFFFF
	}
	if uint32(x) == 0xFFFF8000 {
		return 0xFFFF0000
	}
	neg := x < 0
	ax := uint32(x)
	if neg {
		if x < -32768 {
			ax = ^uint32(x)
		} else {
			ax = uint32(-x)
		}
	}
	shift := uint32(bits.LeadingZeros32(ax))
	idx := (ax<<shift)>>22&0x1FE | shift&1
	res := ((0x10000 | uint32(rsqTab[idx])) << 14) >> ((31 - shift) >> 1)
	if neg {
		res = ^res
	}
	return res
}

// vbyte reads byte b of vector register v (byte 0 is lane 0's high byte).
func (r *RSP) vbyte(v, b uint32) uint8 {
	h := r.V[v][b>>1&7]
	if b&1 == 0 {
		return uint8(h >> 8)
	}
	return uint8(h)
}

func (r *RSP) setVbyte(v, b uint32, x uint8) {
	p := &r.V[v][b>>1&7]
	if b&1 == 0 {
		*p = *p&0xFF | uint16(x)<<8
	} else {
		*p = *p&0xFF00 | uint16(x)
	}
}

// vector loads (LWC2)
func (r *RSP) lwc2(insn uint32) {
	base := insn >> 21 & 31
	vt := insn >> 16 & 31
	op := insn >> 11 & 31
	e := insn >> 7 & 15
	off := uint32(int32(insn<<25) >> 25)
	switch op {
	case 0, 1, 2, 3: // LBV LSV LLV LDV
		n := uint32(1) << op
		a := r.R[base] + off*n
		for i := uint32(0); i < n && e+i < 16; i++ {
			r.setVbyte(vt, e+i, r.lb(a+i))
		}
	case 4: // LQV
		a := r.R[base] + off*16
		end := (a &^ 15) + 16
		for i := uint32(0); a+i < end && e+i < 16; i++ {
			r.setVbyte(vt, e+i, r.lb(a+i))
		}
	case 5: // LRV
		a := r.R[base] + off*16
		start := 16 - a&15 + e
		for i := uint32(0); i < a&15; i++ {
			if start+i < 16 {
				r.setVbyte(vt, start+i, r.lb(a&^15+i))
			}
		}
	case 6, 7: // LPV, LUV
		a := r.R[base] + off*8
		sh := uint32(8)
		if op == 7 {
			sh = 7
		}
		for i := uint32(0); i < 8; i++ {
			b := r.lb(a&^7 + (a&7-e+i)&15)
			r.V[vt][i] = uint16(b) << sh
		}
	case 8: // LHV
		a := r.R[base] + off*16
		for i := uint32(0); i < 8; i++ {
			b := r.lb(a&^7 + (a&7-e+i*2)&15)
			r.V[vt][i] = uint16(b) << 7
		}
	case 9: // LFV
		a := r.R[base] + off*16
		var tmp [8]uint16
		for i := uint32(0); i < 4; i++ {
			b := r.lb(a&^7 + (a&7-e+i*4)&15)
			tmp[i] = uint16(b) << 7
			b = r.lb(a&^7 + (a&7-e+i*4+8)&15)
			tmp[i+4] = uint16(b) << 7
		}
		for i := e; i < 16 && i < e+8; i++ {
			h := tmp[i>>1&7]
			if i&1 == 0 {
				r.setVbyte(vt, i, uint8(h>>8))
			} else {
				r.setVbyte(vt, i, uint8(h))
			}
		}
	case 11: // LTV
		a := r.R[base] + off*16
		v0 := vt &^ 7
		for i := uint32(0); i < 8; i++ {
			reg := v0 + (i+e>>1)&7
			b := (a&^7 + i*2 + (e + (a & 8))) & 0xFFF
			_ = b
			r.V[reg][i] = uint16(r.lb(a&^15+(i*2+e+(a&8))&15))<<8 | uint16(r.lb(a&^15+(i*2+e+(a&8)+1)&15))
		}
	}
}

// vector stores (SWC2)
func (r *RSP) swc2(insn uint32) {
	base := insn >> 21 & 31
	vt := insn >> 16 & 31
	op := insn >> 11 & 31
	e := insn >> 7 & 15
	off := uint32(int32(insn<<25) >> 25)
	switch op {
	case 0, 1, 2, 3: // SBV SSV SLV SDV
		n := uint32(1) << op
		a := r.R[base] + off*n
		for i := uint32(0); i < n; i++ {
			r.sb(a+i, r.vbyte(vt, (e+i)&15))
		}
	case 4: // SQV
		a := r.R[base] + off*16
		end := (a &^ 15) + 16
		for i := uint32(0); a+i < end; i++ {
			r.sb(a+i, r.vbyte(vt, (e+i)&15))
		}
	case 5: // SRV
		a := r.R[base] + off*16
		n := a & 15
		start := 16 - n + e
		for i := uint32(0); i < n; i++ {
			r.sb(a&^15+i, r.vbyte(vt, (start+i)&15))
		}
	case 6, 7: // SPV, SUV
		a := r.R[base] + off*8
		for i := uint32(0); i < 8; i++ {
			j := (e + i) & 15
			h := r.V[vt][j&7]
			var b uint8
			if (j < 8) == (op == 6) {
				b = uint8(h >> 8)
			} else {
				b = uint8(h >> 7)
			}
			r.sb(a+i, b)
		}
	case 8: // SHV
		a := r.R[base] + off*16
		for i := uint32(0); i < 8; i++ {
			lo := r.vbyte(vt, (e+i*2)&15)
			hi := r.vbyte(vt, (e+i*2+1)&15)
			r.sb(a&^7+(a&7+i*2)&15, lo<<1|hi>>7)
		}
	case 9: // SFV
		a := r.R[base] + off*16
		for i := uint32(0); i < 4; i++ {
			h := r.V[vt][(e>>1+i)&7]
			r.sb(a&^7+(a&7+i*4)&15, uint8(h>>7))
		}
	case 10: // SWV: sixteen bytes from element e, wrapping in the 16-byte block
		a := r.R[base] + off*16
		for i := uint32(0); i < 16; i++ {
			r.sb(a&^7+(a&7+i)&15, r.vbyte(vt, (e+i)&15))
		}
	case 11: // STV
		a := r.R[base] + off*16
		v0 := vt &^ 7
		for i := uint32(0); i < 8; i++ {
			reg := v0 + (i+e>>1)&7
			h := r.V[reg][i]
			o := (a&15 + i*2 + 16 - e) & 15
			_ = o
			r.sb(a&^15+(a+i*2)&15, uint8(h>>8))
			r.sb(a&^15+(a+i*2+1)&15, uint8(h))
		}
	}
}
