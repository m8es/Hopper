package arm

func (c *CPU) cp15Read(crn, op1, crm, op2 uint32) (uint32, bool) {
	// ARM926 "test and clean" / "test, clean and invalidate" the data cache:
	// read into PC, they set Z when the whole cache is clean. Caches are not
	// modelled, so it is always clean.
	if c.V5 && crn == 7 && op1 == 0 && op2 == 3 && (crm == 10 || crm == 14) {
		return 1 << 30, true
	}
	switch crn {
	case 0:
		if op1 == 0 {
			switch crm {
			case 0:
				switch op2 {
				case 0:
					return c.MIDR, true
				case 1:
					return 0x82048004, true // CTR
				case 2:
					return 0, true
				case 3:
					return 0x00202001, true // TLBTR
				case 5:
					return 0, true
				}
				return c.MIDR, true
			case 1:
				switch op2 {
				case 0:
					return 0x00001131, true // ID_PFR0
				case 1:
					return 0x00000011, true // ID_PFR1
				case 2:
					return 0x00000400, true // ID_DFR0
				case 4:
					return 0x31100003, true // ID_MMFR0
				case 5:
					return 0x20000000, true
				case 6:
					return 0x01202000, true
				case 7:
					return 0x00000011, true
				}
				return 0, true
			case 2:
				switch op2 {
				case 0:
					return 0x00101111, true // ID_ISAR0
				case 1:
					return 0x12112111, true
				case 2:
					return 0x21232031, true
				case 3:
					return 0x11112131, true
				case 4:
					return 0x00111142, true
				}
				return 0, true
			}
			return 0, true
		}
		if op1 == 1 {
			switch op2 {
			case 0: // CCSIDR
				if c.CSSELR&1 != 0 {
					return 0x200fe01a, true
				}
				return 0xe007e01a, true
			case 1:
				return 0x0a000023, true // CLIDR: L1 separate I/D + L2 unified
			}
			return 0, true
		}
		if op1 == 2 {
			return c.CSSELR, true
		}
	case 1:
		switch op2 {
		case 0:
			return c.SCTLR, true
		case 1:
			return c.ACTLR, true
		case 2:
			return c.CPACR, true
		}
		return 0, true
	case 2:
		switch op2 {
		case 0:
			return c.TTBR0, true
		case 1:
			return c.TTBR1, true
		case 2:
			return c.TTBCR, true
		}
	case 3:
		return c.DACR, true
	case 5:
		if op2 == 0 {
			return c.DFSR, true
		}
		return c.IFSR, true
	case 6:
		if op2 == 0 {
			return c.DFAR, true
		}
		return c.IFAR, true
	case 7:
		return 0, true
	case 9, 10, 11, 15:
		return 0, true
	case 12:
		return c.VBAR, true
	case 13:
		switch op2 {
		case 0:
			return c.FCSE, true
		case 1:
			return c.CONTEXTIDR, true
		case 2:
			return c.TPIDRURW, true
		case 3:
			return c.TPIDRURO, true
		case 4:
			return c.TPIDRPRW, true
		}
	}
	return 0, true
}

func (c *CPU) cp15Write(crn, op1, crm, op2, v uint32) bool {
	switch crn {
	case 0:
		if op1 == 2 {
			c.CSSELR = v
		}
	case 1:
		switch op2 {
		case 0:
			// Only the bits that change translations or permissions need the
			// cached translations forgotten: M (MMU on), S and R (bits 8, 9),
			// XP (23), TRE (28) and AFE (29). The InnoTab 2's kernel rewrites
			// SCTLR over a hundred thousand times a second (alignment
			// checking on and off), which made flushing a tenth of the work.
			changed := c.SCTLR ^ v
			c.SCTLR = v
			c.mmuOn = v&1 != 0
			if changed&(1|1<<8|1<<9|1<<23|1<<28|1<<29) != 0 {
				c.FlushTLB()
			}
		case 1:
			c.ACTLR = v
		case 2:
			c.CPACR = v & 0x00f00000
		}
	case 2:
		old := [3]uint32{c.TTBR0, c.TTBR1, c.TTBCR}
		switch op2 {
		case 0:
			c.TTBR0 = v
		case 1:
			c.TTBR1 = v
		case 2:
			c.TTBCR = v
		}
		if old != [3]uint32{c.TTBR0, c.TTBR1, c.TTBCR} {
			c.FlushTLB()
		}
	case 3:
		// (Linux writes the same value again often: set_fs on every
		// system call; the cached translations stay right then)
		if v != c.DACR {
			c.DACR = v
			c.FlushTLB()
		}
	case 5:
		if op2 == 0 {
			c.DFSR = v
		} else {
			c.IFSR = v
		}
	case 6:
		if op2 == 0 {
			c.DFAR = v
		} else {
			c.IFAR = v
		}
	case 7:
		if crm == 0 && op2 == 4 {
			c.Halted = true // legacy WFI
		}
	case 8:
		if op2 == 1 || op2 == 3 {
			// one page, by address (any address space): only its entries
			c.FlushTLBPage(v)
		} else {
			c.FlushTLB()
		}
	case 12:
		c.VBAR = v
	case 13:
		switch op2 {
		case 0:
			c.FCSE = v
		case 1:
			if v != c.CONTEXTIDR {
				c.CONTEXTIDR = v
				c.FlushTLB()
			}
		case 2:
			c.TPIDRURW = v
		case 3:
			c.TPIDRURO = v
		case 4:
			c.TPIDRPRW = v
		}
	}
	return true
}

// coproc handles MRC/MCR. Returns false if undefined.
func (c *CPU) coproc(load bool, cp, op1, crn, crm, op2 uint32, rt int) bool {
	switch cp {
	case 15:
		if c.priv == 0 {
			// user-accessible: TPIDRURW rw, TPIDRURO ro
			if crn == 13 && crm == 0 && (op2 == 2 || op2 == 3) {
				if load {
					v, _ := c.cp15Read(crn, op1, crm, op2)
					c.setRegMRC(rt, v)
					return true
				} else if op2 == 2 {
					c.TPIDRURW = c.R[rt]
					return true
				}
			}
			// the performance monitor's cycle counter (PMCCNTR) and its
			// user enable (PMUSERENR): what a kernel that lets user code
			// read the counter shows (Adobe AIR's runtime reads it)
			if load && crn == 9 && op1 == 0 && op2 == 0 && (crm == 13 || crm == 14) {
				v := uint32(1)
				if crm == 13 {
					v = uint32(c.Insns)
				}
				c.setRegMRC(rt, v)
				return true
			}
			if !load && crn == 7 { // ISB/DSB/DMB legacy encodings allowed in user
				return true
			}
			return false
		}
		if load {
			v, ok := c.cp15Read(crn, op1, crm, op2)
			if !ok {
				return false
			}
			c.setRegMRC(rt, v)
			return true
		}
		return c.cp15Write(crn, op1, crm, op2, c.R[rt])
	case 14:
		if c.priv == 0 {
			return false
		}
		if load {
			// debug / ThumbEE / Jazelle: return zeros (DBGDIDR=0 → no debug arch)
			c.setRegMRC(rt, 0)
		}
		return true
	}
	return false
}

func (c *CPU) setRegMRC(rt int, v uint32) {
	if rt == 15 {
		c.N = v>>31&1 != 0
		c.Z = v>>30&1 != 0
		c.C = v>>29&1 != 0
		c.V = v>>28&1 != 0
		return
	}
	c.R[rt] = v
}
