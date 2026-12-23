package i960

import "fmt"

var regNames = func() [32]string {
	var n [32]string
	for i := 0; i < 16; i++ {
		n[i] = fmt.Sprintf("r%d", i)
		n[16+i] = fmt.Sprintf("g%d", i)
	}
	n[0], n[1], n[2], n[31] = "pfp", "sp", "rip", "fp"
	return n
}()

var ctrlNames = map[uint32]string{0x08: "b", 0x09: "call", 0x0A: "ret", 0x0B: "bal",
	0x10: "bno", 0x11: "bg", 0x12: "be", 0x13: "bge", 0x14: "bl", 0x15: "bne", 0x16: "ble", 0x17: "bo"}

var cobrNames = map[uint32]string{0x20: "testno", 0x21: "testg", 0x22: "teste", 0x23: "testge",
	0x24: "testl", 0x25: "testne", 0x26: "testle", 0x27: "testo", 0x30: "bbc", 0x31: "cmpobg",
	0x32: "cmpobe", 0x33: "cmpobge", 0x34: "cmpobl", 0x35: "cmpobne", 0x36: "cmpoble", 0x37: "bbs",
	0x38: "cmpibno", 0x39: "cmpibg", 0x3A: "cmpibe", 0x3B: "cmpibge", 0x3C: "cmpibl", 0x3D: "cmpibne",
	0x3E: "cmpible", 0x3F: "cmpibo"}

var memNames = map[uint32]string{0x80: "ldob", 0x82: "stob", 0x84: "bx", 0x85: "balx", 0x86: "callx",
	0x88: "ldos", 0x8A: "stos", 0x8C: "lda", 0x90: "ld", 0x92: "st", 0x98: "ldl", 0x9A: "stl",
	0xA0: "ldt", 0xA2: "stt", 0xB0: "ldq", 0xB2: "stq", 0xC0: "ldib", 0xC2: "stib", 0xC8: "ldis", 0xCA: "stis"}

var regOpNames = map[uint32]string{0x580: "notbit", 0x581: "and", 0x582: "andnot", 0x583: "setbit",
	0x584: "notand", 0x586: "xor", 0x587: "or", 0x588: "nor", 0x589: "xnor", 0x58A: "not", 0x58B: "ornot",
	0x58C: "clrbit", 0x58D: "notor", 0x58E: "nand", 0x58F: "alterbit", 0x590: "addo", 0x591: "addi",
	0x592: "subo", 0x593: "subi", 0x598: "shro", 0x59A: "shrdi", 0x59B: "shri", 0x59C: "shlo",
	0x59D: "rotate", 0x59E: "shli", 0x5A0: "cmpo", 0x5A1: "cmpi", 0x5A2: "concmpo", 0x5A3: "concmpi",
	0x5A4: "cmpinco", 0x5A5: "cmpinci", 0x5A6: "cmpdeco", 0x5A7: "cmpdeci", 0x5AC: "scanbyte",
	0x5AE: "chkbit", 0x5B0: "addc", 0x5B2: "subc", 0x5CC: "mov", 0x5DC: "movl", 0x5EC: "movt",
	0x5FC: "movq", 0x600: "synmov", 0x601: "synmovl", 0x602: "synmovq", 0x610: "atmod", 0x612: "atadd",
	0x615: "synld", 0x640: "spanbit", 0x641: "scanbit", 0x645: "modac", 0x650: "modify", 0x651: "extract",
	0x654: "modtc", 0x655: "modpc", 0x660: "calls", 0x66B: "mark", 0x66C: "fmark", 0x66D: "flushreg",
	0x66F: "syncf", 0x670: "emul", 0x671: "ediv", 0x674: "cvtir", 0x675: "cvtilr", 0x676: "scalerl",
	0x677: "scaler", 0x680: "atanr", 0x681: "logepr", 0x682: "logr", 0x683: "remr", 0x684: "cmpor",
	0x685: "cmpr", 0x688: "sqrtr", 0x689: "expr", 0x68A: "logbnr", 0x68B: "roundr", 0x68C: "sinr",
	0x68D: "cosr", 0x68E: "tanr", 0x68F: "classr", 0x690: "atanrl", 0x694: "cmporl", 0x695: "cmprl",
	0x698: "sqrtrl", 0x69B: "roundrl", 0x69C: "sinrl", 0x69D: "cosrl", 0x6C0: "cvtri", 0x6C1: "cvtril",
	0x6C2: "cvtzri", 0x6C3: "cvtzril", 0x6C9: "movr", 0x6D9: "movrl", 0x6E1: "movre", 0x6E2: "cpysre",
	0x6E3: "cpyrsre", 0x701: "mulo", 0x708: "remo", 0x70B: "divo", 0x741: "muli", 0x748: "remi",
	0x749: "modi", 0x74B: "divi", 0x78B: "divr", 0x78C: "mulr", 0x78D: "subr", 0x78F: "addr",
	0x79B: "divrl", 0x79C: "mulrl", 0x79D: "subrl", 0x79F: "addrl"}

// Disasm gives the text of the instruction at ip (words: it and the
// next) and its length in bytes.
func Disasm(ip, insn, next uint32) (string, uint32) {
	op := insn >> 24
	switch {
	case op < 0x20:
		n := ctrlNames[op]
		if n == "" {
			n = fmt.Sprintf("ctrl.%02x", op)
		}
		if op == 0x0A {
			return n, 4
		}
		return fmt.Sprintf("%s %08x", n, ip+uint32(int32(insn<<8)>>8&^3)), 4
	case op < 0x40:
		n := cobrNames[op]
		s1 := regNames[insn>>19&31]
		if insn&(1<<13) != 0 {
			s1 = fmt.Sprint(insn >> 19 & 31)
		}
		if op < 0x28 {
			return fmt.Sprintf("%s %s", n, regNames[insn>>19&31]), 4
		}
		return fmt.Sprintf("%s %s, %s, %08x", n, s1, regNames[insn>>14&31], ip+uint32(int32(insn<<19)>>19&^3)), 4
	case op < 0x80:
		rop := op<<4 | insn>>7&15
		n := regOpNames[rop]
		if n == "" {
			n = fmt.Sprintf("reg.%03x", rop)
		}
		o := func(f uint32, lit bool) string {
			if lit {
				return fmt.Sprint(f)
			}
			return regNames[f]
		}
		return fmt.Sprintf("%s %s, %s, %s", n, o(insn&31, insn&(1<<11) != 0), o(insn>>14&31, insn&(1<<12) != 0), o(insn>>19&31, insn&(1<<13) != 0)), 4
	}
	n := memNames[op]
	if n == "" {
		n = fmt.Sprintf("mem.%02x", op)
	}
	r := regNames[insn>>19&31]
	ab := regNames[insn>>14&31]
	var ea string
	l := uint32(4)
	if insn&(1<<12) == 0 {
		if insn&(1<<13) != 0 {
			ea = fmt.Sprintf("0x%x(%s)", insn&0xFFF, ab)
		} else {
			ea = fmt.Sprintf("0x%x", insn&0xFFF)
		}
	} else {
		idx := fmt.Sprintf("[%s*%d]", regNames[insn&31], 1<<(insn>>7&7))
		switch insn >> 10 & 15 {
		case 4:
			ea = "(" + ab + ")"
		case 5:
			ea, l = fmt.Sprintf("0x%x(ip)", ip+8+next), 8
		case 7:
			ea = "(" + ab + ")" + idx
		case 12:
			ea, l = fmt.Sprintf("0x%x", next), 8
		case 13:
			ea, l = fmt.Sprintf("0x%x(%s)", next, ab), 8
		case 14:
			ea, l = fmt.Sprintf("0x%x%s", next, idx), 8
		case 15:
			ea, l = fmt.Sprintf("0x%x(%s)%s", next, ab, idx), 8
		default:
			ea = "?"
		}
	}
	if op == 0x84 || op == 0x86 {
		return n + " " + ea, l
	}
	if op&2 != 0 && op != 0x8C && op != 0x85 { // stores: the source first
		return fmt.Sprintf("%s %s, %s", n, r, ea), l
	}
	return fmt.Sprintf("%s %s, %s", n, ea, r), l
}
