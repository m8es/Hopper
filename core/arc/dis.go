package arc

import "fmt"

var regNames = func() [64]string {
	var n [64]string
	for i := range n {
		n[i] = fmt.Sprintf("r%d", i)
	}
	n[26], n[27], n[28], n[29], n[30], n[31] = "gp", "fp", "sp", "ilink1", "ilink2", "blink"
	n[60], n[62], n[63] = "lp_count", "limm", "pcl"
	return n
}()

var condNames = [32]string{"", ".eq", ".ne", ".pl", ".mi", ".cs", ".cc", ".vs", ".vc", ".gt", ".ge", ".lt", ".le", ".hi", ".ls", ".pnz"}

var aluNames = map[uint32]string{0: "add", 1: "adc", 2: "sub", 3: "sbc", 4: "and", 5: "or", 6: "bic", 7: "xor",
	8: "max", 9: "min", 0xA: "mov", 0xB: "tst", 0xC: "cmp", 0xD: "rcmp", 0xE: "rsub", 0xF: "bset", 0x10: "bclr",
	0x11: "btst", 0x12: "bxor", 0x13: "bmsk", 0x14: "add1", 0x15: "add2", 0x16: "add3", 0x17: "sub1", 0x18: "sub2",
	0x19: "sub3", 0x1A: "mpy", 0x1B: "mpyh", 0x1C: "mpyhu", 0x1D: "mpyu", 0x20: "j", 0x21: "j.d", 0x22: "jl", 0x23: "jl.d",
	0x28: "lp", 0x29: "flag", 0x2A: "lr", 0x2B: "sr"}

// Disasm describes the instruction at a, and its size (with any long
// immediate).
func (c *CPU) Disasm(a uint32) (string, uint32) {
	h := c.fetch16(a)
	var insn, size uint32
	if h>>11 >= 0x0C {
		insn, size = h, 2
	} else {
		insn, size = h<<16|c.fetch16(a+2), 4
	}
	limm := ""
	if c.usesLimm(insn, size) {
		limm = fmt.Sprintf("0x%x", c.fetch32(a+size))
		size += 4
	}
	rn := func(r uint32) string {
		if r == RLimm && limm != "" {
			return limm
		}
		return regNames[r&63]
	}
	if size == 2 || (size == 6 && h>>11 >= 0x0C) {
		return dis16(insn, a, rn), size
	}
	op := insn >> 27
	b := insn>>24&7 | (insn>>12&7)<<3
	switch op {
	case 0:
		disp := (insn>>17&0x3FF)<<1 | (insn>>6&0x3FF)<<11
		d := ""
		if insn>>5&1 != 0 {
			d = ".d"
		}
		if insn>>16&1 == 0 {
			return fmt.Sprintf("b%s%s 0x%x", condNames[insn&15], d, a&^3+sext(disp, 21)), size
		}
		disp |= (insn & 15) << 21
		return fmt.Sprintf("b%s 0x%x", d, a&^3+sext(disp, 25)), size
	case 1:
		if insn>>16&1 == 0 {
			disp := (insn>>18&0x1FF)<<2 | (insn>>6&0x3FF)<<11
			d := ""
			if insn>>5&1 != 0 {
				d = ".d"
			}
			if insn>>17&1 == 0 {
				return fmt.Sprintf("bl%s%s 0x%x", condNames[insn&15], d, a&^3+sext(disp, 21)), size
			}
			disp |= (insn & 15) << 21
			return fmt.Sprintf("bl%s 0x%x", d, a&^3+sext(disp, 25)), size
		}
		names := map[uint32]string{0: "breq", 1: "brne", 2: "brlt", 3: "brge", 4: "brlo", 5: "brhs", 0xE: "bbit0", 0xF: "bbit1"}
		disp := sext((insn>>17&0x7F)<<1|(insn>>15&1)<<8, 9)
		cs := rn(insn >> 6 & 63)
		if insn>>4&1 != 0 {
			cs = fmt.Sprintf("%d", insn>>6&63)
		}
		return fmt.Sprintf("%s %s,%s,0x%x", names[insn&15], rn(b), cs, a&^3+disp), size
	case 2:
		off := sext(insn>>16&0xFF|(insn>>15&1)<<8, 9)
		zz := [4]string{"", "b", "w", "?"}[insn>>7&3]
		x := ""
		if insn>>6&1 != 0 {
			x = ".x"
		}
		aa := [4]string{"", ".a", ".ab", ".as"}[insn>>9&3]
		return fmt.Sprintf("ld%s%s%s %s,[%s,%d]", zz, x, aa, rn(insn&63), rn(b), int32(off)), size
	case 3:
		off := sext(insn>>16&0xFF|(insn>>15&1)<<8, 9)
		zz := [4]string{"", "b", "w", "?"}[insn>>1&3]
		aa := [4]string{"", ".a", ".ab", ".as"}[insn>>3&3]
		return fmt.Sprintf("st%s%s %s,[%s,%d]", zz, aa, rn(insn>>6&63), rn(b), int32(off)), size
	case 4, 5:
		sub := insn >> 16 & 63
		if op == 4 && sub >= 0x30 && sub <= 0x37 {
			zz := [4]string{"", "b", "w", "?"}[insn>>17&3]
			return fmt.Sprintf("ld%s %s,[%s,%s]", zz, rn(insn&63), rn(b), rn(insn>>6&63)), size
		}
		if sub == 0x2F {
			names := map[uint32]string{0: "asl", 1: "asr", 2: "lsr", 3: "ror", 4: "rrc", 5: "sexb", 6: "sexw", 7: "extb", 8: "extw", 9: "abs", 0xA: "not", 0xB: "rlc", 0xC: "ex"}
			if op == 5 {
				names = map[uint32]string{0: "swap", 1: "norm", 5: "abss", 7: "negs", 8: "normw"}
			}
			if insn&63 == 0x3F {
				return fmt.Sprintf("zop %d", b), size
			}
			src := rn(insn >> 6 & 63)
			if insn>>22&3 == 1 {
				src = fmt.Sprintf("%d", insn>>6&63)
			}
			return fmt.Sprintf("%s %s,%s", names[insn&63], rn(b), src), size
		}
		name := aluNames[sub]
		if op == 5 {
			name = map[uint32]string{0: "asl", 1: "lsr", 2: "asr", 3: "ror", 4: "mul64", 5: "mulu64", 6: "adds", 7: "subs"}[sub]
		}
		if name == "" {
			name = fmt.Sprintf("op%d.%02x", op, sub)
		}
		if insn>>15&1 != 0 {
			name += ".f"
		}
		switch insn >> 22 & 3 {
		case 0:
			return fmt.Sprintf("%s %s,%s,%s", name, rn(insn&63), rn(b), rn(insn>>6&63)), size
		case 1:
			return fmt.Sprintf("%s %s,%s,%d", name, rn(insn&63), rn(b), insn>>6&63), size
		case 2:
			return fmt.Sprintf("%s %s,%s,%d", name, rn(b), rn(b), int32(sext(insn>>6&63|(insn&63)<<6, 12))), size
		}
		src := rn(insn >> 6 & 63)
		if insn>>5&1 != 0 {
			src = fmt.Sprintf("%d", insn>>6&63)
		}
		return fmt.Sprintf("%s%s %s,%s,%s", name, condNames[insn&15], rn(b), rn(b), src), size
	}
	return fmt.Sprintf(".word 0x%08x", insn), size
}

func dis16(insn, a uint32, rn func(uint32) string) string {
	b := regNames[r16(insn>>8)]
	c := regNames[r16(insn>>5)]
	switch insn >> 11 {
	case 0x0C:
		return fmt.Sprintf("%s %s,%s,%s", [4]string{"ld_s", "ldb_s", "ldw_s", "add_s"}[insn>>3&3], regNames[r16(insn)], b, c)
	case 0x0D:
		return fmt.Sprintf("%s %s,%s,%d", [4]string{"add_s", "sub_s", "asl_s", "asr_s"}[insn>>3&3], c, b, insn&7)
	case 0x0E:
		h := rn((insn&7)<<3 | insn>>5&7)
		switch insn >> 3 & 3 {
		case 0:
			return fmt.Sprintf("add_s %s,%s,%s", b, b, h)
		case 1:
			return fmt.Sprintf("mov_s %s,%s", b, h)
		case 2:
			return fmt.Sprintf("cmp_s %s,%s", b, h)
		}
		return fmt.Sprintf("mov_s %s,%s", h, b)
	case 0x0F:
		if insn&31 == 0 {
			switch insn >> 5 & 7 {
			case 0:
				return "j_s [" + b + "]"
			case 1:
				return "j_s.d [" + b + "]"
			case 2:
				return "jl_s [" + b + "]"
			case 3:
				return "jl_s.d [" + b + "]"
			case 7:
				return [8]string{"nop_s", "unimp_s", "?", "?", "jeq_s [blink]", "jne_s [blink]", "j_s [blink]", "j_s.d [blink]"}[insn>>8&7]
			}
		}
		names := map[uint32]string{2: "sub_s", 4: "and_s", 5: "or_s", 6: "bic_s", 7: "xor_s", 0xB: "tst_s", 0xC: "mul64_s", 0xD: "sexb_s", 0xE: "sexw_s",
			0xF: "extb_s", 0x10: "extw_s", 0x11: "abs_s", 0x12: "not_s", 0x13: "neg_s", 0x14: "add1_s", 0x15: "add2_s", 0x16: "add3_s",
			0x18: "asl_s", 0x19: "lsr_s", 0x1A: "asr_s", 0x1B: "asl_s(1)", 0x1C: "asr_s(1)", 0x1D: "lsr_s(1)", 0x1E: "trap_s", 0x1F: "brk_s"}
		return fmt.Sprintf("%s %s,%s", names[insn&31], b, c)
	case 0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16:
		sc := [7]uint32{2, 0, 1, 1, 2, 0, 1}[insn>>11-0x10]
		n := [7]string{"ld_s", "ldb_s", "ldw_s", "ldw_s.x", "st_s", "stb_s", "stw_s"}[insn>>11-0x10]
		return fmt.Sprintf("%s %s,[%s,%d]", n, c, b, (insn&31)<<sc)
	case 0x17:
		return fmt.Sprintf("%s %s,%s,%d", [8]string{"asl_s", "lsr_s", "asr_s", "sub_s", "bset_s", "bclr_s", "bmsk_s", "btst_s"}[insn>>5&7], b, b, insn&31)
	case 0x18:
		u := (insn & 31) << 2
		switch insn >> 5 & 7 {
		case 0:
			return fmt.Sprintf("ld_s %s,[sp,%d]", b, u)
		case 1:
			return fmt.Sprintf("ldb_s %s,[sp,%d]", b, u)
		case 2:
			return fmt.Sprintf("st_s %s,[sp,%d]", b, u)
		case 3:
			return fmt.Sprintf("stb_s %s,[sp,%d]", b, u)
		case 4:
			return fmt.Sprintf("add_s %s,sp,%d", b, u)
		case 5:
			if insn>>8&7 == 0 {
				return fmt.Sprintf("add_s sp,sp,%d", u)
			}
			return fmt.Sprintf("sub_s sp,sp,%d", u)
		case 6:
			if insn&31 == 0x11 {
				return "pop_s blink"
			}
			return "pop_s " + b
		}
		if insn&31 == 0x11 {
			return "push_s blink"
		}
		return "push_s " + b
	case 0x19:
		s := int32(sext(insn&0x1FF, 9))
		return fmt.Sprintf("%s r0,[gp,%d]", [4]string{"ld_s", "ldb_s", "ldw_s", "add_s"}[insn>>9&3], s*[4]int32{4, 1, 2, 4}[insn>>9&3])
	case 0x1A:
		return fmt.Sprintf("ld_s %s,[pcl,%d] ; 0x%x", b, (insn&0xFF)<<2, a&^3+(insn&0xFF)<<2)
	case 0x1B:
		return fmt.Sprintf("mov_s %s,%d", b, insn&0xFF)
	case 0x1C:
		if insn>>7&1 == 0 {
			return fmt.Sprintf("add_s %s,%s,%d", b, b, insn&0x7F)
		}
		return fmt.Sprintf("cmp_s %s,%d", b, insn&0x7F)
	case 0x1D:
		return fmt.Sprintf("%s %s,0,0x%x", [2]string{"breq_s", "brne_s"}[insn>>7&1], b, a&^3+sext((insn&0x7F)<<1, 8))
	case 0x1E:
		switch insn >> 9 & 3 {
		case 0:
			return fmt.Sprintf("b_s 0x%x", a&^3+sext((insn&0x1FF)<<1, 10))
		case 1:
			return fmt.Sprintf("beq_s 0x%x", a&^3+sext((insn&0x1FF)<<1, 10))
		case 2:
			return fmt.Sprintf("bne_s 0x%x", a&^3+sext((insn&0x1FF)<<1, 10))
		}
		n := [8]string{"bgt_s", "bge_s", "blt_s", "ble_s", "bhi_s", "bhs_s", "blo_s", "bls_s"}[insn>>6&7]
		return fmt.Sprintf("%s 0x%x", n, a&^3+sext((insn&0x3F)<<1, 7))
	case 0x1F:
		return fmt.Sprintf("bl_s 0x%x", a&^3+sext((insn&0x7FF)<<2, 13))
	}
	return fmt.Sprintf(".hword 0x%04x", insn)
}
