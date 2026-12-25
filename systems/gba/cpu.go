package gba

import "math/bits"

// CPU is the ARM7TDMI: the ARM and Thumb instructions of ARMv4T, with the
// two instructions it fetches ahead, which games can see.
type CPU struct {
	R          [16]uint32 // R[15] is the running instruction's address + 1 instruction between steps, + 2 in one
	N, Z, C, V bool
	T          bool // Thumb
	I, F       bool // interrupts off
	Mode       uint32
	BankR8     [2][5]uint32 // R8 to R12: everyone's, FIQ's
	BankSP     [6]uint32
	BankLR     [6]uint32
	Spsr       [6]uint32
	Pipe       [2]uint32 // fetched, not yet run
}

const (
	modeUSR = 0x10
	modeFIQ = 0x11
	modeIRQ = 0x12
	modeSVC = 0x13
	modeABT = 0x17
	modeUND = 0x1B
	modeSYS = 0x1F
)

func bankOf(mode uint32) int {
	switch mode {
	case modeFIQ:
		return 1
	case modeIRQ:
		return 2
	case modeSVC:
		return 3
	case modeABT:
		return 4
	case modeUND:
		return 5
	}
	return 0
}

func b2u(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

func (c *CPU) cpsr() uint32 {
	return b2u(c.N)<<31 | b2u(c.Z)<<30 | b2u(c.C)<<29 | b2u(c.V)<<28 | b2u(c.I)<<7 | b2u(c.F)<<6 | b2u(c.T)<<5 | c.Mode
}

func (c *CPU) setFlags(v uint32) {
	c.N, c.Z, c.C, c.V = v>>31 != 0, v>>30&1 != 0, v>>29&1 != 0, v>>28&1 != 0
}

func (c *CPU) setCPSR(v uint32) {
	c.setFlags(v)
	c.I, c.F, c.T = v&0x80 != 0, v&0x40 != 0, v&0x20 != 0
	c.switchMode(v&0x1F | 0x10)
}

func (c *CPU) switchMode(to uint32) {
	from, next := bankOf(c.Mode), bankOf(to)
	c.Mode = to
	if from == next {
		return
	}
	c.BankSP[from], c.BankLR[from] = c.R[13], c.R[14]
	c.R[13], c.R[14] = c.BankSP[next], c.BankLR[next]
	if (from == 1) != (next == 1) {
		a, b := 0, 1
		if from == 1 {
			a, b = 1, 0
		}
		copy(c.BankR8[a][:], c.R[8:13])
		copy(c.R[8:13], c.BankR8[b][:])
	}
}

func (c *CPU) getSPSR() uint32 {
	if b := bankOf(c.Mode); b != 0 {
		return c.Spsr[b]
	}
	return c.cpsr()
}

// jump goes to an address: two instructions are fetched.
func (m *Machine) jump(a uint32) {
	if m.Clock >= m.Next && !m.InDMA { // a copy may be due that brings what is jumped to
		m.events()
		if m.DMARun != 0 {
			m.runDMA()
		}
	}
	m.Seq = false
	if m.T {
		a &^= 1
		m.Pipe[0] = m.fetch16(a)
		m.R[15] = a + 2
		m.Pipe[1] = m.fetch16(a + 2)
	} else {
		a &^= 3
		m.Pipe[0] = m.fetch32(a)
		m.R[15] = a + 4
		m.Pipe[1] = m.fetch32(a + 4)
	}
}

// exception enters one of the processor's own handlers.
func (m *Machine) exception(mode, vector, ret uint32) {
	was := m.cpsr()
	m.switchMode(mode)
	m.Spsr[bankOf(mode)] = was
	m.R[14] = ret
	m.T, m.I = false, true
	m.jump(vector)
}

func (m *Machine) interrupt() {
	ret := m.R[15]
	if m.T {
		ret += 2
	}
	m.exception(modeIRQ, 0x18, ret)
}

// step runs one instruction.
func (m *Machine) step() {
	op := m.Pipe[0]
	m.Pipe[0] = m.Pipe[1]
	if m.T {
		m.R[15] += 2
		m.Pipe[1] = m.fetch16(m.R[15])
		m.thumb(op)
		return
	}
	m.R[15] += 4
	m.Pipe[1] = m.fetch32(m.R[15])
	if op>>28 == 14 || m.cond(op>>28) {
		m.arm(op)
	}
}

func (c *CPU) cond(n uint32) bool {
	var v bool
	switch n >> 1 {
	case 0:
		v = c.Z
	case 1:
		v = c.C
	case 2:
		v = c.N
	case 3:
		v = c.V
	case 4:
		v = c.C && !c.Z
	case 5:
		v = c.N == c.V
	case 6:
		v = !c.Z && c.N == c.V
	case 7:
		v = true
	}
	return v != (n&1 != 0)
}

func (c *CPU) nz(v uint32) { c.N, c.Z = v>>31 != 0, v == 0 }

func (c *CPU) add(a, b uint32) uint32 {
	r := a + b
	c.nz(r)
	c.C = r < a
	c.V = (a^r)&(b^r)>>31 != 0
	return r
}

func (c *CPU) sub(a, b uint32) uint32 {
	r := a - b
	c.nz(r)
	c.C = a >= b
	c.V = (a^b)&(a^r)>>31 != 0
	return r
}

func (c *CPU) adc(a, b, carry uint32) uint32 {
	n := uint64(a) + uint64(b) + uint64(carry)
	r := uint32(n)
	c.nz(r)
	c.C = n>>32 != 0
	c.V = (a^r)&(b^r)>>31 != 0
	return r
}

// shiftImm is a shift by a number in the instruction, 0 meaning 32 or RRX.
func (c *CPU) shiftImm(v, kind, n uint32) (uint32, bool) {
	switch kind {
	case 0:
		if n == 0 {
			return v, c.C
		}
		return v << n, v>>(32-n)&1 != 0
	case 1:
		if n == 0 {
			return 0, v>>31 != 0
		}
		return v >> n, v>>(n-1)&1 != 0
	case 2:
		if n == 0 {
			return uint32(int32(v) >> 31), v>>31 != 0
		}
		return uint32(int32(v) >> n), v>>(n-1)&1 != 0
	}
	if n == 0 {
		return v>>1 | b2u(c.C)<<31, v&1 != 0
	}
	return bits.RotateLeft32(v, -int(n)), v>>(n-1)&1 != 0
}

// shiftReg is a shift by a register's lowest byte.
func (c *CPU) shiftReg(v, kind, n uint32) (uint32, bool) {
	if n == 0 {
		return v, c.C
	}
	switch kind {
	case 0:
		if n > 32 {
			return 0, false
		}
		return v << n, v>>(32-n)&1 != 0
	case 1:
		if n > 32 {
			return 0, false
		}
		return v >> n, v>>(n-1)&1 != 0
	case 2:
		if n > 31 {
			return uint32(int32(v) >> 31), v>>31 != 0
		}
		return uint32(int32(v) >> n), v>>(n-1)&1 != 0
	}
	n &= 31
	if n == 0 {
		return v, v>>31 != 0
	}
	return bits.RotateLeft32(v, -int(n)), v>>(n-1)&1 != 0
}

// mulTime is how long the multiplier takes over a number.
func mulTime(v uint32, signed bool) int {
	if signed && v>>31 != 0 {
		v = ^v
	}
	switch {
	case v < 1<<8:
		return 1
	case v < 1<<16:
		return 2
	case v < 1<<24:
		return 3
	}
	return 4
}

func (m *Machine) arm(op uint32) {
	switch op >> 25 & 7 {
	case 0:
		if op&0x90 == 0x90 {
			m.armExtra(op)
			return
		}
		if op&0x01900000 == 0x01000000 {
			m.armStatus(op)
			return
		}
		v := m.R[op&15]
		var carry bool
		if op&0x10 != 0 { // by a register: one more cycle, and R15 has moved on
			m.idle(1)
			if op&15 == 15 {
				v += 4
			}
			v, carry = m.shiftReg(v, op>>5&3, m.R[op>>8&15]&0xFF)
			a := m.R[op>>16&15]
			if op>>16&15 == 15 {
				a += 4
			}
			m.armALU(op, a, v, carry)
			return
		}
		v, carry = m.shiftImm(v, op>>5&3, op>>7&31)
		m.armALU(op, m.R[op>>16&15], v, carry)
	case 1:
		if op&0x01900000 == 0x01000000 {
			m.armStatus(op)
			return
		}
		v, carry := op&0xFF, m.C
		if n := op >> 7 & 30; n != 0 {
			v = bits.RotateLeft32(v, -int(n))
			carry = v>>31 != 0
		}
		m.armALU(op, m.R[op>>16&15], v, carry)
	case 2:
		m.armLoadStore(op, op&0xFFF)
	case 3:
		if op&0x10 != 0 {
			m.undefined()
			return
		}
		v, _ := m.shiftImm(m.R[op&15], op>>5&3, op>>7&31)
		m.armLoadStore(op, v)
	case 4:
		m.armBlock(op)
	case 5:
		to := m.R[15] + uint32(int32(op<<8)>>6)
		if op&(1<<24) != 0 {
			m.R[14] = m.R[15] - 4
		}
		m.jump(to)
	case 7:
		if op&(1<<24) != 0 {
			m.exception(modeSVC, 8, m.R[15]-4)
			return
		}
		if m.R[15] >= 0x4008 || &m.bios[0] != &standIn[0] || !m.serve(op) {
			m.undefined()
		}
	default:
		m.undefined()
	}
}

func (m *Machine) undefined() {
	m.idle(1)
	n := uint32(4)
	if m.T {
		n = 2
	}
	m.exception(modeUND, 4, m.R[15]-n)
}

func (m *Machine) armALU(op, a, b uint32, carry bool) {
	set := op&(1<<20) != 0
	rd := op >> 12 & 15
	if set && rd == 15 { // back from an exception
		var r uint32
		wrote := true
		c := b2u(m.C)
		switch op >> 21 & 15 {
		case 0:
			r = a & b
		case 1:
			r = a ^ b
		case 2:
			r = a - b
		case 3:
			r = b - a
		case 4:
			r = a + b
		case 5:
			r = a + b + c
		case 6:
			r = a - b - 1 + c
		case 7:
			r = b - a - 1 + c
		case 12:
			r = a | b
		case 13:
			r = b
		case 14:
			r = a &^ b
		case 15:
			r = ^b
		default:
			wrote = false
		}
		if b := bankOf(m.Mode); b != 0 {
			m.setCPSR(m.Spsr[b])
			m.irqCheck()
		}
		if wrote {
			m.jump(r)
		}
		return
	}
	var r uint32
	logic := false
	switch op >> 21 & 15 {
	case 0:
		r, logic = a&b, true
	case 1:
		r, logic = a^b, true
	case 2:
		if set {
			r = m.sub(a, b)
		} else {
			r = a - b
		}
	case 3:
		if set {
			r = m.sub(b, a)
		} else {
			r = b - a
		}
	case 4:
		if set {
			r = m.add(a, b)
		} else {
			r = a + b
		}
	case 5:
		if set {
			r = m.adc(a, b, b2u(m.C))
		} else {
			r = a + b + b2u(m.C)
		}
	case 6:
		if set {
			r = m.adc(a, ^b, b2u(m.C))
		} else {
			r = a + ^b + b2u(m.C)
		}
	case 7:
		if set {
			r = m.adc(b, ^a, b2u(m.C))
		} else {
			r = b + ^a + b2u(m.C)
		}
	case 8:
		m.nz(a & b)
		m.C = carry
		return
	case 9:
		m.nz(a ^ b)
		m.C = carry
		return
	case 10:
		m.sub(a, b)
		return
	case 11:
		m.add(a, b)
		return
	case 12:
		r, logic = a|b, true
	case 13:
		r, logic = b, true
	case 14:
		r, logic = a&^b, true
	case 15:
		r, logic = ^b, true
	}
	if logic && set {
		m.nz(r)
		m.C = carry
	}
	if rd == 15 {
		m.jump(r)
		return
	}
	m.R[rd] = r
}

// armStatus is BX, MRS and MSR.
func (m *Machine) armStatus(op uint32) {
	spsr := op&(1<<22) != 0
	if op&(1<<21) == 0 { // MRS
		v := m.cpsr()
		if spsr {
			v = m.getSPSR()
		}
		if rd := op >> 12 & 15; rd != 15 {
			m.R[rd] = v
		}
		return
	}
	if op&0x0FF000F0 == 0x01200010 {
		to := m.R[op&15]
		m.T = to&1 != 0
		m.jump(to)
		return
	}
	v := m.R[op&15]
	if op&(1<<25) != 0 {
		v = bits.RotateLeft32(op&0xFF, -int(op>>7&30))
	}
	var mask uint32
	if op&(1<<19) != 0 {
		mask |= 0xF0000000
	}
	if op&(1<<16) != 0 && (m.Mode != modeUSR || spsr) {
		mask |= 0xFF
	}
	if spsr {
		if b := bankOf(m.Mode); b != 0 {
			m.Spsr[b] = m.Spsr[b]&^mask | v&mask
		}
		return
	}
	mask &^= 0x20 // the state isn't changed this way
	m.setCPSR(m.cpsr()&^mask | v&mask)
	m.irqCheck()
}

// armExtra is the multiplications, SWP and the halfword and signed loads
// and stores.
func (m *Machine) armExtra(op uint32) {
	kind := op >> 5 & 3
	if kind == 0 {
		switch {
		case op&(1<<24) != 0:
			if op&0x00B00000 != 0 {
				m.undefined()
				return
			}
			a, from := m.R[op>>16&15], m.R[op&15]
			if op&(1<<22) != 0 {
				v := uint32(m.read8(a))
				m.write8(a, byte(from))
				m.R[op>>12&15] = v
			} else {
				v := bits.RotateLeft32(m.read32(a), -int(a&3)*8)
				m.write32(a, from)
				m.R[op>>12&15] = v
			}
			m.idle(1)
		case op&(1<<23) != 0:
			rs, rm := m.R[op>>8&15], m.R[op&15]
			lo, hi := op>>12&15, op>>16&15
			signed := op&(1<<22) != 0
			var r uint64
			if signed {
				r = uint64(int64(int32(rs)) * int64(int32(rm)))
			} else {
				r = uint64(rs) * uint64(rm)
			}
			t := mulTime(rs, signed) + 1
			if op&(1<<21) != 0 {
				r += uint64(m.R[hi])<<32 | uint64(m.R[lo])
				t++
			}
			m.idle(t)
			m.R[lo], m.R[hi] = uint32(r), uint32(r>>32)
			if op&(1<<20) != 0 {
				m.N, m.Z = r>>63 != 0, r == 0
			}
		default:
			rs := m.R[op>>8&15]
			r := m.R[op&15] * rs
			t := mulTime(rs, true)
			if op&(1<<21) != 0 {
				r += m.R[op>>12&15]
				t++
			}
			m.idle(t)
			m.R[op>>16&15] = r
			if op&(1<<20) != 0 {
				m.nz(r)
			}
		}
		return
	}
	off := m.R[op&15]
	if op&(1<<22) != 0 {
		off = op>>4&0xF0 | op&15
	}
	rn, rd := op>>16&15, op>>12&15
	base := m.R[rn]
	a := base - off
	if op&(1<<23) != 0 {
		a = base + off
	}
	at := base
	pre := op&(1<<24) != 0
	if pre {
		at = a
	}
	back := !pre || op&(1<<21) != 0
	if op&(1<<20) == 0 {
		if kind == 1 {
			v := m.R[rd]
			if rd == 15 {
				v += 4
			}
			m.write16(at, uint16(v))
		}
		if back {
			m.R[rn] = a
		}
		return
	}
	var v uint32
	switch kind {
	case 1:
		v = m.loadHalf(at)
	case 2:
		v = uint32(int32(int8(m.read8(at))))
	case 3:
		v = m.loadSigned(at)
	}
	m.idle(1)
	if back {
		m.R[rn] = a
	}
	if rd == 15 {
		m.jump(v)
		return
	}
	m.R[rd] = v
	if rn == 15 && back {
		m.jump(a)
	}
}

// loadHalf is LDRH, which turns the word round at an odd address.
func (m *Machine) loadHalf(a uint32) uint32 {
	return bits.RotateLeft32(uint32(m.read16(a)), -int(a&1)*8)
}

// loadSigned is LDRSH, which is LDRSB at an odd address.
func (m *Machine) loadSigned(a uint32) uint32 {
	v := int16(m.read16(a))
	if a&1 != 0 {
		v >>= 8
	}
	return uint32(int32(v))
}

func (m *Machine) armLoadStore(op, off uint32) {
	rn, rd := op>>16&15, op>>12&15
	base := m.R[rn]
	a := base - off
	if op&(1<<23) != 0 {
		a = base + off
	}
	at := base
	pre := op&(1<<24) != 0
	if pre {
		at = a
	}
	back := !pre || op&(1<<21) != 0
	if op&(1<<20) == 0 {
		v := m.R[rd]
		if rd == 15 {
			v += 4
		}
		if op&(1<<22) != 0 {
			m.write8(at, byte(v))
		} else {
			m.write32(at, v)
		}
		if back {
			m.R[rn] = a
		}
		return
	}
	var v uint32
	if op&(1<<22) != 0 {
		v = uint32(m.read8(at))
	} else {
		v = bits.RotateLeft32(m.read32(at), -int(at&3)*8)
	}
	m.idle(1)
	if back {
		m.R[rn] = a
	}
	if rd == 15 {
		m.jump(v)
		return
	}
	m.R[rd] = v
}

// userReg is a register as the user mode has it.
func (c *CPU) userReg(n uint32) *uint32 {
	b := bankOf(c.Mode)
	switch {
	case n >= 8 && n < 13 && b == 1:
		return &c.BankR8[0][n-8]
	case n == 13 && b != 0:
		return &c.BankSP[0]
	case n == 14 && b != 0:
		return &c.BankLR[0]
	}
	return &c.R[n]
}

func (m *Machine) armBlock(op uint32) {
	rn := op >> 16 & 15
	list := op & 0xFFFF
	up, pre, load := op&(1<<23) != 0, op&(1<<24) != 0, op&(1<<20) != 0
	base := m.R[rn]
	n := uint32(bits.OnesCount32(list)) * 4
	empty := list == 0
	if empty { // the processor's own slip: R15 alone, and room for all
		list, n = 1<<15, 0x40
	}
	a, end := base, base+n
	if !up {
		a, end = base-n, base-n
	}
	if up == pre {
		a += 4
	}
	user := op&(1<<22) != 0 && (!load || list&(1<<15) == 0)
	back := op&(1<<21) != 0
	first := true
	if load {
		if back {
			m.R[rn] = end
		}
		for l := list; l != 0; l &= l - 1 {
			r := uint32(bits.TrailingZeros32(l))
			v := m.readBlock(a, first)
			first = false
			a += 4
			if r == 15 {
				m.idle(1)
				if op&(1<<22) != 0 {
					if b := bankOf(m.Mode); b != 0 {
						m.setCPSR(m.Spsr[b])
						m.irqCheck()
					}
				}
				m.jump(v)
				return
			}
			if user {
				*m.userReg(r) = v
			} else {
				m.R[r] = v
			}
		}
		m.idle(1)
		return
	}
	for l := list; l != 0; l &= l - 1 {
		r := uint32(bits.TrailingZeros32(l))
		v := m.R[r]
		if user {
			v = *m.userReg(r)
		}
		if r == 15 {
			v += 4
		}
		m.writeBlock(a, v, first)
		if first && back {
			m.R[rn] = end
		}
		first = false
		a += 4
	}
}
