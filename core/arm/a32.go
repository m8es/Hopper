package arm

import (
	"encoding/binary"
	"math/bits"
	"sync/atomic"
	"unsafe"
)

func (c *CPU) aluWritePC(v uint32) { c.bxWrite(v) }

func (c *CPU) execARM(insn uint32) {
	switch (insn >> 25) & 7 {
	case 0:
		if insn&0x90 == 0x90 {
			if insn&0x60 == 0 {
				if insn&(1<<24) == 0 {
					c.armMul(insn)
				} else {
					c.armSync(insn)
				}
			} else {
				c.armExtraLS(insn)
			}
			return
		}
		if insn&0x01900000 == 0x01000000 {
			c.armMisc(insn)
			return
		}
		c.armDP(insn)
	case 1:
		if insn&0x01900000 == 0x01000000 {
			switch (insn >> 20) & 7 {
			case 0: // MOVW
				c.R[(insn>>12)&15] = (insn>>4)&0xf000 | insn&0xfff
				if (insn>>12)&15 == 15 {
					c.branch = true
				}
			case 4: // MOVT
				rd := (insn >> 12) & 15
				c.R[rd] = c.R[rd]&0xffff | ((insn>>4)&0xf000|insn&0xfff)<<16
			default: // MSR imm / hints
				if insn&0x000f0000 == 0 && insn&(1<<22) == 0 {
					switch insn & 0xff {
					case 3:
						c.Halted = true // WFI
					}
					return
				}
				rot := (insn >> 8 & 15) * 2
				c.msr(insn&(1<<22) != 0, (insn>>16)&15, ror32(insn&0xff, rot))
			}
			return
		}
		c.armDP(insn)
	case 2:
		c.armLS(insn)
	case 3:
		if insn&0x10 != 0 {
			c.armMedia(insn)
			return
		}
		c.armLS(insn)
	case 4:
		c.armLDMSTM(insn)
	case 5:
		off := uint32(int32(insn<<8) >> 6)
		if insn&(1<<24) != 0 {
			c.R[14] = c.R[15] - 4
		}
		c.branchTo(c.R[15] + off)
	case 6:
		c.armCoproc(insn)
	case 7:
		if insn&(1<<24) != 0 {
			c.enterException(excSVC, c.R[15]-4)
			return
		}
		c.armCoproc(insn)
	}
}

func (c *CPU) msr(spsr bool, mask4, v uint32) {
	var mask uint32
	for i := uint(0); i < 4; i++ {
		if mask4>>i&1 != 0 {
			mask |= 0xff << (8 * i)
		}
	}
	if spsr {
		if c.Mode == ModeUSR || c.Mode == ModeSYS {
			return
		}
		c.setSPSR(c.SPSR()&^mask | v&mask)
		return
	}
	if c.priv == 0 {
		mask &= 0xf80f0200
	} else {
		mask &= 0xf90f03df
	}
	c.SetCPSR(v, mask)
}

func (c *CPU) armDP(insn uint32) {
	op := (insn >> 21) & 15
	s := insn&(1<<20) != 0
	rn := (insn >> 16) & 15
	rd := (insn >> 12) & 15
	var b uint32
	shc := c.C
	if insn&(1<<25) != 0 {
		rot := (insn >> 8 & 15) * 2
		b = ror32(insn&0xff, rot)
		if rot != 0 {
			shc = b>>31 != 0
		}
	} else if insn&0x10 == 0 {
		b, shc = c.shiftImm(c.R[insn&15], (insn>>5)&3, (insn>>7)&31)
	} else {
		rm := c.R[insn&15]
		if insn&15 == 15 {
			rm += 4
		}
		b, shc = c.shiftReg(rm, (insn>>5)&3, c.R[(insn>>8)&15])
	}
	if s && rd == 15 && (op < 8 || op >= 12) {
		// exception return
		cc := c.C
		r, _ := c.dp(op, c.R[rn], b, shc, false)
		_ = cc
		c.exceptionReturn(r)
		return
	}
	r, wr := c.dp(op, c.R[rn], b, shc, s)
	if wr {
		if rd == 15 {
			c.aluWritePC(r)
		} else {
			c.R[rd] = r
		}
	}
}

func (c *CPU) armMul(insn uint32) {
	rd := (insn >> 16) & 15
	ra := (insn >> 12) & 15
	rs := (insn >> 8) & 15
	rm := insn & 15
	s := insn&(1<<20) != 0
	switch (insn >> 21) & 7 {
	case 0:
		r := c.R[rm] * c.R[rs]
		c.R[rd] = r
		if s {
			c.setNZ(r)
		}
	case 1:
		r := c.R[rm]*c.R[rs] + c.R[ra]
		c.R[rd] = r
		if s {
			c.setNZ(r)
		}
	case 2: // UMAAL
		r := uint64(c.R[rm])*uint64(c.R[rs]) + uint64(c.R[rd]) + uint64(c.R[ra])
		c.R[rd], c.R[ra] = uint32(r>>32), uint32(r)
	case 3: // MLS
		c.R[rd] = c.R[ra] - c.R[rm]*c.R[rs]
	default:
		var r uint64
		if insn&(1<<22) != 0 {
			r = uint64(int64(int32(c.R[rm])) * int64(int32(c.R[rs])))
		} else {
			r = uint64(c.R[rm]) * uint64(c.R[rs])
		}
		if insn&(1<<21) != 0 {
			r += uint64(c.R[rd])<<32 | uint64(c.R[ra])
		}
		c.R[rd], c.R[ra] = uint32(r>>32), uint32(r)
		if s {
			c.N = int64(r) < 0
			c.Z = r == 0
		}
	}
}

func (c *CPU) armSync(insn uint32) {
	rn := (insn >> 16) & 15
	rd := (insn >> 12) & 15
	rm := insn & 15
	addr := c.R[rn]
	op := (insn >> 20) & 15
	switch op {
	case 0: // SWP
		v, ok := c.Read32(addr)
		if !ok || !c.Write32(addr, c.R[rm]) {
			return
		}
		c.R[rd] = v
	case 4:
		v, ok := c.Read8(addr)
		if !ok || !c.Write8(addr, c.R[rm]) {
			return
		}
		c.R[rd] = v
	default:
		if op < 8 {
			c.undef(insn)
			return
		}
		c.exclusive(op&1 != 0, (op>>1)&3, addr, int(rd), int(rm), int(rm+1), int(rd+1))
	}
}

// exclusive: size 0 word, 1 dword, 2 byte, 3 half.
// load: rt=rd(t), rt2. store: rd=status, rt, rt2
func (c *CPU) exclusive(load bool, size uint32, addr uint32, rd, rt, rt2, lrt2 int) {
	if load {
		var v uint32
		var ok bool
		switch size {
		case 0:
			v, ok = c.Read32(addr)
		case 1:
			v, ok = c.Read32(addr)
			if ok {
				var v2 uint32
				v2, ok = c.Read32(addr + 4)
				if ok {
					c.R[lrt2] = v2
					c.exclVal = uint64(v) | uint64(v2)<<32
				}
			}
		case 2:
			v, ok = c.Read8(addr)
		case 3:
			v, ok = c.Read16(addr)
		}
		if !ok {
			return
		}
		c.R[rd] = v
		switch size {
		case 0:
			c.exclVal = uint64(v)
		case 2, 3: // the whole word around it, for the store's compare
			if w, ok := c.Read32(addr &^ 3); ok {
				c.exclVal = uint64(w)
			}
		}
		c.exclValid, c.exclAddr = true, addr
		return
	}
	if !c.exclValid || c.exclAddr != addr {
		// still must check write permission? keep simple
		c.R[rd] = 1
		c.exclValid = false
		return
	}
	if c.sharedMem {
		// another core may have written there since the load: the store
		// happens only if memory still holds what was loaded
		c.exclValid = false
		c.R[rd] = 1
		if c.casExclusive(size, addr, rt, rt2) {
			c.R[rd] = 0
		}
		return
	}
	ok := false
	switch size {
	case 0:
		ok = c.Write32(addr, c.R[rt])
	case 1:
		ok = c.Write32(addr, c.R[rt]) && c.Write32(addr+4, c.R[rt2])
	case 2:
		ok = c.Write8(addr, c.R[rt])
	case 3:
		ok = c.Write16(addr, c.R[rt])
	}
	if !ok {
		return
	}
	c.R[rd] = 0
	c.exclValid = false
}

// casExclusive does a store-exclusive of a CPU that shares its memory
// with another (see SetSharedMemory): a compare-and-swap of the RAM it
// addresses directly, against the value its load-exclusive saw.
func (c *CPU) casExclusive(size, addr uint32, rt, rt2 int) bool {
	at := addr &^ 3
	if size == 1 {
		at = addr
	}
	if addr&^3 != at || uint64(at)+8 > uint64(len(c.Ram)) {
		return false
	}
	p := unsafe.Pointer(&c.Ram[at])
	switch size {
	case 0:
		return atomic.CompareAndSwapUint32((*uint32)(p), uint32(c.exclVal), c.R[rt])
	case 1:
		if addr&7 != 0 {
			return false
		}
		return atomic.CompareAndSwapUint64((*uint64)(p), c.exclVal, uint64(c.R[rt])|uint64(c.R[rt2])<<32)
	}
	old := uint32(c.exclVal)
	sh := (addr & 3) * 8
	mask := uint32(0xff) << sh
	if size == 3 {
		mask = 0xffff << sh
	}
	nw := old&^mask | c.R[rt]<<sh&mask
	return atomic.CompareAndSwapUint32((*uint32)(p), old, nw)
}

// SetSharedMemory says whether another CPU runs on this one's RAM at the
// same time: then the exclusive stores are atomic against it.
func (c *CPU) SetSharedMemory(on bool) {
	if on != c.sharedMem {
		c.jitForget() // its barriers are translated anew
	}
	c.sharedMem = on
}

// fenceWord is what a barrier's atomic operation works on (a locked
// operation keeps a load after it from being done before the stores
// ahead of it, as DMB does).
var fenceWord atomic.Int32

func (c *CPU) armExtraLS(insn uint32) {
	p := insn&(1<<24) != 0
	u := insn&(1<<23) != 0
	imm := insn&(1<<22) != 0
	w := insn&(1<<21) != 0
	l := insn&(1<<20) != 0
	rn := (insn >> 16) & 15
	rt := (insn >> 12) & 15
	var off uint32
	if imm {
		off = (insn>>4)&0xf0 | insn&15
	} else {
		off = c.R[insn&15]
	}
	base := c.R[rn]
	var ea uint32
	if u {
		ea = base + off
	} else {
		ea = base - off
	}
	addr := ea
	if !p {
		addr = base
	}
	wb := !p || w
	switch (insn >> 5) & 3 {
	case 1:
		if l {
			v, ok := c.Read16(addr)
			if !ok {
				return
			}
			if wb {
				c.R[rn] = ea
			}
			c.R[rt] = v
		} else {
			if !c.Write16(addr, c.R[rt]) {
				return
			}
			if wb {
				c.R[rn] = ea
			}
		}
	case 2:
		if l { // LDRSB
			v, ok := c.Read8(addr)
			if !ok {
				return
			}
			if wb {
				c.R[rn] = ea
			}
			c.R[rt] = uint32(int32(int8(v)))
		} else { // LDRD
			v1, ok := c.Read32(addr)
			if !ok {
				return
			}
			v2, ok := c.Read32(addr + 4)
			if !ok {
				return
			}
			if wb {
				c.R[rn] = ea
			}
			c.R[rt], c.R[(rt+1)&15] = v1, v2
		}
	case 3:
		if l { // LDRSH
			v, ok := c.Read16(addr)
			if !ok {
				return
			}
			if wb {
				c.R[rn] = ea
			}
			c.R[rt] = uint32(int32(int16(v)))
		} else { // STRD
			if !c.Write32(addr, c.R[rt]) || !c.Write32(addr+4, c.R[(rt+1)&15]) {
				return
			}
			if wb {
				c.R[rn] = ea
			}
		}
	}
}

func (c *CPU) armMisc(insn uint32) {
	op := (insn >> 21) & 3
	rd := (insn >> 12) & 15
	rm := insn & 15
	switch (insn >> 4) & 15 {
	case 0:
		if op&1 == 0 { // MRS
			if op&2 != 0 {
				c.R[rd] = c.SPSR()
			} else {
				c.R[rd] = c.CPSR() & 0xf8ff03df
			}
		} else {
			c.msr(op&2 != 0, (insn>>16)&15, c.R[rm])
		}
	case 1:
		if op == 1 {
			c.bxWrite(c.R[rm])
		} else if op == 3 {
			c.R[rd] = uint32(bits.LeadingZeros32(c.R[rm]))
		} else {
			c.undef(insn)
		}
	case 2:
		if op == 1 {
			c.bxWrite(c.R[rm])
		} else {
			c.undef(insn)
		}
	case 3:
		if op == 1 {
			t := c.R[rm]
			c.R[14] = c.R[15] - 4
			c.bxWrite(t)
		} else {
			c.undef(insn)
		}
	case 5:
		rn := (insn >> 16) & 15
		c.R[rd] = c.qadd(int32(c.R[rm]), int32(c.R[rn]), op&1 != 0, op&2 != 0)
	case 7:
		if op == 1 { // BKPT
			c.IFSR = 2
			c.IFAR = c.R[15] - 8
			c.enterException(excPrefetch, c.R[15]-4)
		} else {
			c.undef(insn)
		}
	case 8, 10, 12, 14:
		rdh := (insn >> 16) & 15
		ra := (insn >> 12) & 15
		rs := (insn >> 8) & 15
		x := insn&0x20 != 0
		y := insn&0x40 != 0
		a, b := c.R[rm], c.R[rs]
		var sa, sb int64
		if x {
			sa = int64(int16(a >> 16))
		} else {
			sa = int64(int16(a))
		}
		if y {
			sb = int64(int16(b >> 16))
		} else {
			sb = int64(int16(b))
		}
		switch op {
		case 0: // SMLAxy
			r := sa*sb + int64(int32(c.R[ra]))
			if r != int64(int32(r)) {
				c.Q = true
			}
			c.R[rdh] = uint32(r)
		case 1:
			p := (int64(int32(a)) * sb) >> 16
			if x { // SMULWy
				c.R[rdh] = uint32(p)
			} else { // SMLAWy
				r := p + int64(int32(c.R[ra]))
				if r != int64(int32(r)) {
					c.Q = true
				}
				c.R[rdh] = uint32(r)
			}
		case 2: // SMLALxy
			r := sa*sb + int64(uint64(c.R[rdh])<<32|uint64(c.R[ra]))
			c.R[rdh], c.R[ra] = uint32(uint64(r)>>32), uint32(r)
		case 3:
			c.R[rdh] = uint32(sa * sb)
		}
	default:
		c.undef(insn)
	}
}

func (c *CPU) armLS(insn uint32) {
	p := insn&(1<<24) != 0
	u := insn&(1<<23) != 0
	byt := insn&(1<<22) != 0
	w := insn&(1<<21) != 0
	l := insn&(1<<20) != 0
	rn := (insn >> 16) & 15
	rt := (insn >> 12) & 15
	var off uint32
	if insn&(1<<25) != 0 {
		off, _ = c.shiftImm(c.R[insn&15], (insn>>5)&3, (insn>>7)&31)
	} else {
		off = insn & 0xfff
	}
	base := c.R[rn]
	var ea uint32
	if u {
		ea = base + off
	} else {
		ea = base - off
	}
	addr := ea
	if !p {
		addr = base
	}
	wb := !p || w
	user := !p && w
	oldpriv := c.priv
	if user {
		c.priv = 0
	}
	var v uint32
	ok := false
	if l {
		if byt {
			v, ok = c.Read8(addr)
		} else {
			v, ok = c.Read32(addr)
		}
	} else {
		sv := c.R[rt]
		if byt {
			ok = c.Write8(addr, sv)
		} else {
			ok = c.Write32(addr, sv)
		}
	}
	if !ok {
		return // exception entry set priv
	}
	c.priv = oldpriv
	if wb {
		c.R[rn] = ea
	}
	if l {
		if rt == 15 {
			c.bxWrite(v)
		} else {
			c.R[rt] = v
		}
	}
}

func (c *CPU) armLDMSTM(insn uint32) {
	c.ldmstm(insn&(1<<24) != 0, insn&(1<<23) != 0, insn&(1<<22) != 0, insn&(1<<21) != 0, insn&(1<<20) != 0, int((insn>>16)&15), insn&0xffff)
}

func (c *CPU) ldmstm(p, u, s, w, l bool, rn int, list uint32) {
	n := uint32(bits.OnesCount32(list))
	base := c.R[rn]
	var addr, wbv uint32
	if u {
		addr = base
		wbv = base + 4*n
	} else {
		addr = base - 4*n
		wbv = addr
	}
	if p == u {
		addr += 4
	}
	if l {
		span := c.ramSpan(&c.tlbR, addr, n)
		if span != nil && !s {
			// the common case: plain RAM, ordinary registers
			k := 0
			for m := list &^ 0x8000; m != 0; m &= m - 1 {
				c.R[bits.TrailingZeros32(m)] = binary.LittleEndian.Uint32(span[k:])
				k += 4
			}
			if w && list>>uint(rn)&1 == 0 {
				c.R[rn] = wbv
			}
			if list&0x8000 != 0 {
				c.bxWrite(binary.LittleEndian.Uint32(span[k:]))
			}
			return
		}
		var vals [16]uint32
		if span != nil {
			// all in one page of plain RAM: no per-word lookups
			k := 0
			for i := 0; i < 16; i++ {
				if list>>uint(i)&1 != 0 {
					vals[i] = binary.LittleEndian.Uint32(span[k:])
					k += 4
				}
			}
		} else {
			a := addr
			for i := 0; i < 16; i++ {
				if list>>uint(i)&1 != 0 {
					v, ok := c.Read32(a)
					if !ok {
						return
					}
					vals[i] = v
					a += 4
				}
			}
		}
		pcIn := list&0x8000 != 0
		if w && list>>uint(rn)&1 == 0 {
			c.R[rn] = wbv
		}
		for i := 0; i < 15; i++ {
			if list>>uint(i)&1 != 0 {
				if s && !pcIn {
					c.setUserReg(i, vals[i])
				} else {
					c.R[i] = vals[i]
				}
			}
		}
		if pcIn {
			if s {
				c.exceptionReturn(vals[15])
			} else {
				c.bxWrite(vals[15])
			}
		}
		return
	}
	span := c.ramSpan(&c.tlbW, addr, n)
	if c.journalOn {
		span = nil // through Write32, which notes its stores
	}
	if span != nil && !s {
		k := 0
		for m := list; m != 0; m &= m - 1 {
			binary.LittleEndian.PutUint32(span[k:], c.R[bits.TrailingZeros32(m)])
			k += 4
		}
		if w {
			c.R[rn] = wbv
		}
		return
	}
	a, k := addr, 0
	for i := 0; i < 16; i++ {
		if list>>uint(i)&1 != 0 {
			var v uint32
			if s {
				v = c.userReg(i)
			} else {
				v = c.R[i]
			}
			if i == 15 && c.T {
				v = c.R[15]
			}
			if span != nil {
				binary.LittleEndian.PutUint32(span[k:], v)
				k += 4
				continue
			}
			if !c.Write32(a, v) {
				return
			}
			a += 4
		}
	}
	if w {
		c.R[rn] = wbv
	}
}

func (c *CPU) armMedia(insn uint32) {
	op1 := (insn >> 20) & 31
	op2 := (insn >> 5) & 7
	rn := (insn >> 16) & 15
	rd := (insn >> 12) & 15
	rm := insn & 15
	switch {
	case op1 < 8:
		kind := op1 & 3
		if kind == 0 {
			c.undef(insn)
			return
		}
		r, ok := c.parallel(op1&4 != 0, kind, op2, c.R[rn], c.R[rm])
		if !ok {
			c.undef(insn)
			return
		}
		c.R[rd] = r
	case op1 < 16:
		if insn&0x20 == 0 {
			if op1 == 8 { // PKH
				sh, _ := c.shiftImm(c.R[rm], (insn>>5)&2, (insn>>7)&31)
				if insn&0x40 != 0 {
					c.R[rd] = c.R[rn]&0xffff0000 | sh&0xffff
				} else {
					c.R[rd] = c.R[rn]&0xffff | sh&0xffff0000
				}
				return
			}
			if op1&2 != 0 { // SSAT / USAT
				sh, _ := c.shiftImm(c.R[rm], (insn>>5)&2, (insn>>7)&31)
				n := uint((insn >> 16) & 31)
				if op1&4 != 0 {
					v, q := usat(int64(int32(sh)), n)
					c.R[rd] = v
					c.Q = c.Q || q
				} else {
					v, q := sat(int64(int32(sh)), n+1)
					c.R[rd] = uint32(v)
					c.Q = c.Q || q
				}
				return
			}
			c.undef(insn)
			return
		}
		rot := ((insn >> 10) & 3) * 8
		v := ror32(c.R[rm], rot)
		add := uint32(0)
		if rn != 15 {
			add = c.R[rn]
		}
		switch op1<<3 | op2 {
		case 8<<3 | 3: // SXTAB16
			lo := uint32(int32(int8(v))) + add
			hi := uint32(int32(int8(v>>16))) + add>>16
			c.R[rd] = lo&0xffff | hi<<16
		case 8<<3 | 5:
			c.R[rd] = c.sel(c.R[rn], c.R[rm])
		case 10<<3 | 1: // SSAT16
			n := uint((insn>>16)&15) + 1
			a, q1 := sat(int64(int16(c.R[rm])), n)
			b, q2 := sat(int64(int16(c.R[rm]>>16)), n)
			c.R[rd] = uint32(a)&0xffff | uint32(b)<<16
			c.Q = c.Q || q1 || q2
		case 10<<3 | 3:
			c.R[rd] = uint32(int32(int8(v))) + add
		case 11<<3 | 1:
			c.R[rd] = bits.ReverseBytes32(c.R[rm])
		case 11<<3 | 3:
			c.R[rd] = uint32(int32(int16(v))) + add
		case 11<<3 | 5:
			c.R[rd] = rev16(c.R[rm])
		case 12<<3 | 3:
			lo := v&0xff + add
			hi := (v>>16)&0xff + add>>16
			c.R[rd] = lo&0xffff | hi<<16
		case 14<<3 | 1:
			n := uint((insn >> 16) & 15)
			a, q1 := usat(int64(int16(c.R[rm])), n)
			b, q2 := usat(int64(int16(c.R[rm]>>16)), n)
			c.R[rd] = a&0xffff | b<<16
			c.Q = c.Q || q1 || q2
		case 14<<3 | 3:
			c.R[rd] = v&0xff + add
		case 15<<3 | 1:
			c.R[rd] = bits.Reverse32(c.R[rm])
		case 15<<3 | 3:
			c.R[rd] = v&0xffff + add
		case 15<<3 | 5:
			c.R[rd] = revsh(c.R[rm])
		default:
			c.undef(insn)
		}
	case op1 < 24:
		// signed multiplies: rd=19:16, ra=15:12, rm=11:8, rn=3:0
		d := (insn >> 16) & 15
		ra := (insn >> 12) & 15
		m := (insn >> 8) & 15
		nn := insn & 15
		switch op1 {
		case 16:
			if op2 > 3 {
				c.undef(insn)
				return
			}
			acc := uint32(0)
			if ra != 15 {
				acc = c.R[ra]
			}
			c.R[d] = c.smlad(c.R[nn], c.R[m], acc, op2&2 != 0, op2&1 != 0)
		case 20:
			if op2 > 3 {
				c.undef(insn)
				return
			}
			r := c.smlald(c.R[nn], c.R[m], uint64(c.R[d])<<32|uint64(c.R[ra]), op2&2 != 0, op2&1 != 0)
			c.R[d], c.R[ra] = uint32(r>>32), uint32(r)
		case 21:
			p := int64(int32(c.R[nn])) * int64(int32(c.R[m]))
			var r int64
			if op2>>1 == 0 {
				acc := int64(0)
				if ra != 15 {
					acc = int64(c.R[ra]) << 32
				}
				r = acc + p
			} else if op2>>1 == 3 {
				r = int64(c.R[ra])<<32 - p
			} else {
				c.undef(insn)
				return
			}
			if op2&1 != 0 {
				r += 0x80000000
			}
			c.R[d] = uint32(uint64(r) >> 32)
		default:
			c.undef(insn)
		}
	default:
		lsb := (insn >> 7) & 31
		switch {
		case op1 == 24 && op2 == 0:
			d := (insn >> 16) & 15
			ra := (insn >> 12) & 15
			r := usad8(c.R[insn&15], c.R[(insn>>8)&15])
			if ra != 15 {
				r += c.R[ra]
			}
			c.R[d] = r
		case op1>>1 == 13 && op2&3 == 2: // SBFX
			wm1 := (insn >> 16) & 31
			c.R[rd] = uint32(int32(c.R[rm]<<(31-lsb-wm1)) >> (31 - wm1))
		case op1>>1 == 15 && op2&3 == 2: // UBFX
			wm1 := (insn >> 16) & 31
			c.R[rd] = c.R[rm] << (31 - lsb - wm1) >> (31 - wm1)
		case op1>>1 == 14 && op2&3 == 0: // BFC/BFI
			msb := (insn >> 16) & 31
			if msb < lsb {
				c.undef(insn)
				return
			}
			mask := (uint32(0xffffffff) >> (31 - msb + lsb)) << lsb
			if rm == 15 {
				c.R[rd] &^= mask
			} else {
				c.R[rd] = c.R[rd]&^mask | (c.R[rm]<<lsb)&mask
			}
		default:
			c.undef(insn)
		}
	}
}

func (c *CPU) armCoproc(insn uint32) {
	cp := (insn >> 8) & 15
	if cp == 10 || cp == 11 {
		c.vfp(insn)
		return
	}
	if insn&0x0f000010 == 0x0e000010 {
		if !c.coproc(insn&(1<<20) != 0, cp, (insn>>21)&7, (insn>>16)&15, insn&15, (insn>>5)&7, int((insn>>12)&15)) {
			c.undef(insn)
		}
		return
	}
	// MCRR p15 with CRm 5, 6, 12 or 14: ARMv6 cache operations over an
	// address range (ARM1176). Caches are not modelled: nothing to do.
	if insn&0x0ff00f00 == 0x0c400f00 && !c.T {
		switch insn & 15 {
		case 5, 6, 12, 14:
			return
		}
	}
	c.undef(insn)
}

func (c *CPU) cps(imod uint32, a, i, f bool, chmode bool, mode uint32) {
	if c.priv == 0 {
		return
	}
	if imod == 2 || imod == 3 {
		set := imod == 3
		if a {
			c.A = set
		}
		if i {
			c.I = set
		}
		if f {
			c.F = set
		}
	}
	if chmode {
		c.switchMode(mode)
	}
}

func (c *CPU) rfe(p, u, w bool, rn int) {
	base := c.R[rn]
	var addr, wbv uint32
	if u {
		addr, wbv = base, base+8
	} else {
		addr, wbv = base-8, base-8
	}
	if p == u {
		addr += 4
	}
	pc, ok := c.Read32(addr)
	if !ok {
		return
	}
	ps, ok := c.Read32(addr + 4)
	if !ok {
		return
	}
	if w {
		c.R[rn] = wbv
	}
	c.SetCPSR(ps, 0xffffffff)
	if c.T {
		c.R[15] = pc &^ 1
	} else {
		c.R[15] = pc &^ 3
	}
	c.branch = true
	c.itAdv = false
}

func (c *CPU) srs(p, u, w bool, mode uint32) {
	mi := modeIdx(mode)
	var base uint32
	if mi == modeIdx(c.Mode) {
		base = c.R[13]
	} else {
		base = c.bankSP[mi]
	}
	var addr, wbv uint32
	if u {
		addr, wbv = base, base+8
	} else {
		addr, wbv = base-8, base-8
	}
	if p == u {
		addr += 4
	}
	if !c.Write32(addr, c.R[14]) || !c.Write32(addr+4, c.SPSR()) {
		return
	}
	if w {
		if mi == modeIdx(c.Mode) {
			c.R[13] = wbv
		} else {
			c.bankSP[mi] = wbv
		}
	}
}

func (c *CPU) execARMUncond(insn uint32) {
	if c.UncondHist != nil {
		c.UncondHist[insn&0xffb00f50]++
	}
	switch {
	case insn&0xfe000000 == 0xf2000000: // Advanced SIMD data processing
		if !c.neonData(insn) {
			c.undef(insn)
		}
	case insn&0xff100000 == 0xf4000000: // Advanced SIMD loads and stores
		if !c.neonMem(insn) {
			c.undef(insn)
		}
	case insn&0x0ff10020 == 0x01000000: // CPS
		c.cps((insn>>18)&3, insn&0x100 != 0, insn&0x80 != 0, insn&0x40 != 0, insn&(1<<17) != 0, insn&31)
	case insn&0x0fff00ff == 0x01010000: // SETEND
		c.E = insn&0x200 != 0
	case insn&0x0e500000 == 0x08100000:
		c.rfe(insn&(1<<24) != 0, insn&(1<<23) != 0, insn&(1<<21) != 0, int((insn>>16)&15))
	case insn&0x0e500000 == 0x08400000:
		c.srs(insn&(1<<24) != 0, insn&(1<<23) != 0, insn&(1<<21) != 0, insn&31)
	case insn&0x0e000000 == 0x0a000000: // BLX imm
		off := uint32(int32(insn<<8)>>6) | (insn>>23)&2
		c.R[14] = c.R[15] - 4
		c.T = true
		c.R[15] = c.R[15] + off
		c.branch = true
	case insn&0x0c000000 == 0x04000000:
		if insn == 0xf57ff01f {
			c.exclValid = false
		}
		if c.sharedMem && insn&0xffffffe0 == 0xf57ff040 {
			fenceWord.Add(1) // DMB, DSB with another processor on: a fence
		}
		// PLD/PLI/other barriers: nop
	default:
		c.undef(insn)
	}
}
