//go:build amd64 && (linux || windows)

package arm

import (
	"encoding/binary"
	"unsafe"
)

// Thumb-state code for the translator. Most Thumb and Thumb-2 instructions
// do exactly what an ARM instruction does; each is rewritten as that ARM
// instruction and translated the ARM way. What differs is said here: the
// PC reads as the instruction's address + 4 (word-aligned for literal
// loads and ADR), 16-bit instructions outside an IT block set the flags,
// instructions in one take their condition from it, branches go to
// Thumb code, and a load into the PC (POP {PC}, LDR PC) may go to ARM
// code. Blocks are keyed by their address | 1 (ARM blocks by their
// address), so the two kinds share the table. A block only starts outside
// an IT block, and never ends inside one but at an exit that sets ITSTATE
// (a way out to the interpreter).

var offIT = int32(unsafe.Offsetof(CPU{}.IT))

// armImm encodes v as an ARM rotated immediate (bits 11:0).
func armImm(v uint32) (uint32, bool) {
	for rot := uint32(0); rot < 16; rot++ {
		x := v<<(2*rot) | v>>(32-2*rot)
		if rot == 0 {
			x = v
		}
		if x < 256 {
			return rot<<8 | x, true
		}
	}
	return 0, false
}

// thumbIns is one Thumb instruction rewritten: the ARM instruction, the PC
// value it reads (as its address + 8), or a branch of Thumb's own.
type thumbIns struct {
	size   uint32 // 2 or 4 bytes
	arm    uint32 // the ARM instruction (when kind is tArm)
	arm2   uint32 // and a second one after it, when one isn't enough (0: none)
	pc     uint32 // the address to translate it as (its PC reads are this + 8)
	kind   int
	target uint32 // branches: where to
	reg    uint32 // CBZ/CBNZ, BX/BLX: the register
	it     uint32 // IT: the new ITSTATE
	flags  bool   // a 16-bit instruction that sets the flags outside IT
	adr    bool   // ADR: rd = target
	rd     uint32
}

const (
	tArm = iota // an ARM instruction
	tB          // B (cond in arm>>28 when conditional)
	tBL         // BL to Thumb
	tBLX        // BLX to ARM
	tBX         // BX/BLX register (arm: 1 for BLX)
	tCBZ        // CBZ (arm 0) / CBNZ (arm 1)
	tIT         // IT
	tNop        // a hint
	tSVC        // SVC (arm: the number)
	tADR        // rd = target
	tTB         // TBB (arm 0) / TBH (arm 1): rd the table, reg the index
)

// thumbDecode rewrites the instruction at pc, given its halfwords; ok
// false for what isn't translated. inIT: in an IT block (16-bit
// instructions then leave the flags alone).
func thumbDecode(pc, hw1, hw2 uint32, inIT bool) (t thumbIns, ok bool) {
	s16 := uint32(1)
	if inIT {
		s16 = 0
	}
	al := uint32(0xe) << 28
	t.pc = pc - 4 // PC reads as the address + 4
	if hw1 < 0xe800 {
		t.size = 2
		hw := hw1
		dp := func(op, s, rn, rd, op2 uint32) uint32 {
			return al | op<<21 | s<<20 | rn<<16 | rd<<12 | op2
		}
		switch {
		case hw>>11 < 3: // LSL, LSR, ASR (immediate)
			typ, imm5, rm, rd := hw>>11&3, hw>>6&31, hw>>3&7, hw&7
			t.arm = dp(13, s16, 0, rd, imm5<<7|typ<<5|rm)
		case hw>>11 == 3: // ADD, SUB (register or 3-bit immediate)
			op := uint32(4)
			if hw&(1<<9) != 0 {
				op = 2
			}
			x, rn, rd := hw>>6&7, hw>>3&7, hw&7
			if hw&(1<<10) != 0 {
				t.arm = dp(op, s16, rn, rd, x) | 1<<25
			} else {
				t.arm = dp(op, s16, rn, rd, x)
			}
		case hw>>13 == 1: // MOV, CMP, ADD, SUB (8-bit immediate)
			rd, imm := hw>>8&7, hw&0xff
			switch hw >> 11 & 3 {
			case 0:
				t.arm = dp(13, s16, 0, rd, imm) | 1<<25
			case 1:
				t.arm = dp(10, 1, rd, 0, imm) | 1<<25
			case 2:
				t.arm = dp(4, s16, rd, rd, imm) | 1<<25
			case 3:
				t.arm = dp(2, s16, rd, rd, imm) | 1<<25
			}
		case hw>>10 == 0x10: // data processing
			op, rm, rdn := hw>>6&15, hw>>3&7, hw&7
			switch op {
			case 0, 1, 5, 6, 12, 14: // AND EOR ADC SBC ORR BIC
				arm := map[uint32]uint32{0: 0, 1: 1, 5: 5, 6: 6, 12: 12, 14: 14}[op]
				t.arm = dp(arm, s16, rdn, rdn, rm)
			case 2, 3, 4, 7: // LSL LSR ASR ROR by register
				typ := map[uint32]uint32{2: 0, 3: 1, 4: 2, 7: 3}[op]
				t.arm = dp(13, s16, 0, rdn, rm<<8|typ<<5|1<<4|rdn)
			case 8: // TST
				t.arm = dp(8, 1, rdn, 0, rm)
			case 9: // RSB rd, rn, #0
				t.arm = dp(3, s16, rm, rdn, 0) | 1<<25
			case 10: // CMP
				t.arm = dp(10, 1, rdn, 0, rm)
			case 11: // CMN
				t.arm = dp(11, 1, rdn, 0, rm)
			case 13: // MUL
				t.arm = al | s16<<20 | rdn<<16 | rdn<<8 | 0x90 | rm
			case 15: // MVN
				t.arm = dp(15, s16, 0, rdn, rm)
			}
		case hw>>10 == 0x11: // special data processing, BX, BLX
			rm := hw >> 3 & 15
			rdn := hw>>4&8 | hw&7
			switch hw >> 8 & 3 {
			case 0: // ADD (no flags)
				if rdn == 15 {
					return t, false
				}
				t.arm = dp(4, 0, rdn, rdn, rm)
			case 1: // CMP
				t.arm = dp(10, 1, rdn, 0, rm)
			case 2: // MOV (no flags)
				if rdn == 15 {
					return t, false
				}
				t.arm = dp(13, 0, 0, rdn, rm)
			case 3:
				if hw&7 != 0 || (hw&0x80 != 0 && rm == 15) {
					return t, false
				}
				t.kind, t.reg, t.arm = tBX, rm, hw>>7&1
			}
		case hw>>11 == 9: // LDR literal
			addr := (pc+4)&^3 + (hw&0xff)*4
			t.arm, t.pc = 0xe59f0000|(hw>>8&7)<<12, addr-8
		case hw>>12 == 5: // load and store, register offset
			rm, rn, rt := hw>>6&7, hw>>3&7, hw&7
			base := [8]uint32{0xe7800000, 0xe18000b0, 0xe7c00000, 0xe19000d0, 0xe7900000, 0xe19000b0, 0xe7d00000, 0xe19000f0}[hw>>9&7]
			t.arm = base | rn<<16 | rt<<12 | rm
		case hw>>13 == 3: // LDR, STR, LDRB, STRB (immediate)
			b, l, imm, rn, rt := hw>>12&1, hw>>11&1, hw>>6&31, hw>>3&7, hw&7
			if b == 0 {
				imm *= 4
			}
			t.arm = 0xe5800000 | b<<22 | l<<20 | rn<<16 | rt<<12 | imm
		case hw>>12 == 8: // LDRH, STRH (immediate)
			l, imm, rn, rt := hw>>11&1, (hw>>6&31)*2, hw>>3&7, hw&7
			t.arm = 0xe1c000b0 | l<<20 | rn<<16 | rt<<12 | imm>>4<<8 | imm&15
		case hw>>12 == 9: // LDR, STR SP-relative
			l, rt, imm := hw>>11&1, hw>>8&7, (hw&0xff)*4
			t.arm = 0xe5800000 | l<<20 | 13<<16 | rt<<12 | imm
		case hw>>12 == 10: // ADR, ADD rd, SP, #imm
			rd, imm := hw>>8&7, (hw&0xff)*4
			if hw&(1<<11) == 0 {
				t.kind, t.rd, t.target = tADR, rd, (pc+4)&^3+imm
				return t, true
			}
			enc, _ := armImm(imm)
			t.arm = dp(4, 0, 13, rd, enc) | 1<<25
		case hw>>12 == 11: // miscellaneous
			switch {
			case hw>>8 == 0xb0: // ADD/SUB SP, SP, #imm
				enc, _ := armImm((hw & 0x7f) * 4)
				op := uint32(4)
				if hw&0x80 != 0 {
					op = 2
				}
				t.arm = dp(op, 0, 13, 13, enc) | 1<<25
			case hw&0xf500 == 0xb100: // CBZ, CBNZ
				off := (hw>>9&1)<<6 | (hw>>3&31)<<1
				t.kind, t.reg, t.target, t.arm = tCBZ, hw&7, pc+4+off, hw>>11&1
			case hw>>8 == 0xb2: // SXTH SXTB UXTH UXTB
				base := [4]uint32{0xe6bf0070, 0xe6af0070, 0xe6ff0070, 0xe6ef0070}[hw>>6&3]
				t.arm = base | (hw&7)<<12 | hw>>3&7
			case hw>>9 == 0x5a: // PUSH
				t.arm = 0xe92d0000 | hw&0xff | (hw>>8&1)<<14
			case hw>>9 == 0x5e: // POP
				t.arm = 0xe8bd0000 | hw&0xff | (hw>>8&1)<<15
			case hw>>8 == 0xba && hw>>6&3 != 2: // REV REV16 REVSH
				base := [4]uint32{0xe6bf0f30, 0xe6bf0fb0, 0, 0xe6ff0fb0}[hw>>6&3]
				t.arm = base | (hw&7)<<12 | hw>>3&7
			case hw>>8 == 0xbf:
				if hw&15 == 0 {
					t.kind = tNop // NOP, YIELD, WFE, WFI, SEV
					if hw&0xf0 == 0x30 {
						return t, false // WFI
					}
					return t, true
				}
				first, mask := hw>>4&15, hw&15
				if inIT || first == 15 || first == 14 && mask&(mask-1) != 0 {
					return t, false // (IT AL with an else is UNPREDICTABLE)
				}
				t.kind, t.it = tIT, hw&0xff
				return t, true
			default:
				return t, false
			}
		case hw>>12 == 12: // LDM, STM
			l, rn, list := hw>>11&1, hw>>8&7, hw&0xff
			w := uint32(1)
			if l == 1 && list>>rn&1 != 0 {
				w = 0
			}
			if list == 0 {
				return t, false
			}
			t.arm = 0xe8800000 | w<<21 | l<<20 | rn<<16 | list
		case hw>>12 == 13: // B<cond>, SVC
			cond := hw >> 8 & 15
			switch cond {
			case 14:
				return t, false
			case 15:
				if inIT {
					return t, false
				}
				t.kind, t.arm = tSVC, hw&0xff
				return t, true
			}
			if inIT {
				return t, false
			}
			t.kind, t.target, t.arm = tB, pc+4+uint32(int32(hw<<24)>>23), cond<<28
		case hw>>11 == 0x1c: // B
			t.kind, t.target, t.arm = tB, pc+4+uint32(int32(hw<<21)>>20), al
		default:
			return t, false
		}
		if t.kind == tArm && t.arm == 0 {
			return t, false
		}
		return t, true
	}
	t.size = 4
	w := hw1<<16 | hw2
	switch {
	case hw1&0xfff0 == 0xe8d0 && hw2&0xffe0 == 0xf000: // TBB, TBH
		rm := hw2 & 15
		if rm >= 13 {
			return t, false
		}
		t.kind, t.rd, t.reg, t.arm, t.pc = tTB, hw1&15, rm, hw2>>4&1, pc+4-8
		return t, true
	case hw1&0xfe40 == 0xe800 && hw1&0x0180 != 0 && hw1&0x0180 != 0x180: // LDM, STM (IA, DB)
		w2, l, rn, list := hw1>>5&1, hw1>>4&1, hw1&15, hw2
		if list&(1<<13) != 0 || rn == 15 || (l == 0 && list&(1<<15) != 0) {
			return t, false
		}
		if hw1&0x180 == 0x080 {
			t.arm = 0xe8800000 // IA
		} else {
			t.arm = 0xe9000000 // DB
		}
		t.arm |= w2<<21 | l<<20 | rn<<16 | list
	case hw1&0xfe40 == 0xe840 && hw1&0x0120 != 0: // LDRD, STRD (immediate)
		p, u, wb, l, rn := hw1>>8&1, hw1>>7&1, hw1>>5&1, hw1>>4&1, hw1&15
		rt, rt2, imm := hw2>>12, hw2>>8&15, (hw2&0xff)*4
		if rt&1 != 0 || rt2 != rt+1 || rt == 14 || imm > 255 || rn == 15 {
			return t, false
		}
		op := uint32(0xd0)
		if l == 0 {
			op = 0xf0
		}
		t.arm = al | p<<24 | u<<23 | 1<<22 | wb<<21 | rn<<16 | rt<<12 | imm>>4<<8 | op | imm&15
	case hw1&0xfe00 == 0xea00: // data processing, shifted register
		op, s, rn := hw1>>5&15, hw1>>4&1, hw1&15
		imm5 := (hw2>>12&7)<<2 | hw2>>6&3
		rd, typ, rm := hw2>>8&15, hw2>>4&3, hw2&15
		sh := imm5<<7 | typ<<5 | rm
		var arm uint32
		switch op {
		case 0, 4, 8, 13: // AND/TST, EOR/TEQ, ADD/CMN, SUB/CMP
			arm = map[uint32]uint32{0: 0, 4: 1, 8: 4, 13: 2}[op]
			if rd == 15 && s == 1 {
				arm = map[uint32]uint32{0: 8, 4: 9, 8: 11, 13: 10}[op]
				rd = 0
			}
		case 1:
			arm = 14 // BIC
		case 2:
			arm = 12 // ORR, or MOV
			if rn == 15 {
				arm, rn = 13, 0
			}
		case 3: // ORN: MVN only
			if rn != 15 {
				return t, false
			}
			arm, rn = 15, 0
		case 10, 11, 14:
			arm = map[uint32]uint32{10: 5, 11: 6, 14: 3}[op]
		default:
			return t, false
		}
		if rd == 15 || rn == 15 {
			return t, false
		}
		t.arm = al | arm<<21 | s<<20 | rn<<16 | rd<<12 | sh
	case hw1&0xfa00 == 0xf000 && hw2&0x8000 == 0: // data processing, modified immediate
		op, s, rn, rd := hw1>>5&15, hw1>>4&1, hw1&15, hw2>>8&15
		imm12 := (hw1>>10&1)<<11 | (hw2>>12&7)<<8 | hw2&0xff
		v, _ := thumbExpandImm(imm12, false)
		enc, ok := armImm(v)
		if !ok {
			// ARM can't rotate this value into an instruction of its own
			// (0xffffffff, 0x1020…): the same result from the inverse
			// operation with the complemented or negated value, or MOVW
			if t2, ok := thumbImmAlt(t, pc, op, s, rn, rd, v); ok {
				return t2, true
			}
			return thumbImmPair(t, op, s, rn, rd, v)
		}
		var arm uint32
		switch op {
		case 0, 4, 8, 13:
			arm = map[uint32]uint32{0: 0, 4: 1, 8: 4, 13: 2}[op]
			if rd == 15 && s == 1 {
				arm = map[uint32]uint32{0: 8, 4: 9, 8: 11, 13: 10}[op]
				rd = 0
			}
		case 1:
			arm = 14
		case 2:
			arm = 12
			if rn == 15 {
				arm, rn = 13, 0
			}
		case 3:
			if rn != 15 {
				return t, false
			}
			arm, rn = 15, 0
		case 10, 11, 14:
			arm = map[uint32]uint32{10: 5, 11: 6, 14: 3}[op]
		default:
			return t, false
		}
		if rd == 15 || rn == 15 {
			return t, false
		}
		t.arm = al | 1<<25 | arm<<21 | s<<20 | rn<<16 | rd<<12 | enc
	case hw1&0xfa00 == 0xf200 && hw2&0x8000 == 0: // plain binary immediate
		op, rn, rd := hw1>>4&31, hw1&15, hw2>>8&15
		imm12 := (hw1>>10&1)<<11 | (hw2>>12&7)<<8 | hw2&0xff
		lsb := (hw2>>12&7)<<2 | hw2>>6&3
		if rd == 15 {
			return t, false
		}
		switch op {
		case 0, 10: // ADDW, SUBW (ADR when rn is the PC)
			if rn == 15 {
				a := (pc + 4) &^ 3
				if op == 0 {
					a += imm12
				} else {
					a -= imm12
				}
				t.kind, t.rd, t.target = tADR, rd, a
				return t, true
			}
			arm := uint32(4)
			if op == 10 {
				arm = 2
			}
			enc, ok := armImm(imm12)
			if !ok {
				// two ARM additions (or subtractions) of its parts
				lo, hi, ok := splitImm(imm12)
				if !ok {
					return t, false
				}
				e1, _ := armImm(hi)
				e2, _ := armImm(lo)
				t.arm = al | 1<<25 | arm<<21 | rn<<16 | rd<<12 | e1
				t.arm2 = al | 1<<25 | arm<<21 | rd<<16 | rd<<12 | e2
				return t, true
			}
			t.arm = al | 1<<25 | arm<<21 | rn<<16 | rd<<12 | enc
		case 4, 12: // MOVW, MOVT
			imm16 := (hw1&15)<<12 | imm12
			base := uint32(0xe3000000)
			if op == 12 {
				base = 0xe3400000
			}
			t.arm = base | imm16>>12<<16 | rd<<12 | imm16&0xfff
		case 20, 28: // SBFX, UBFX
			if rn == 15 {
				return t, false
			}
			base := uint32(0xe7a00050)
			if op == 28 {
				base = 0xe7e00050
			}
			t.arm = base | (hw2&31)<<16 | rd<<12 | lsb<<7 | rn
		case 22: // BFI, BFC
			t.arm = 0xe7c00010 | (hw2&31)<<16 | rd<<12 | lsb<<7 | rn
		default:
			return t, false
		}
	case hw1&0xf800 == 0xf000 && hw2&0x8000 != 0: // branches, miscellaneous control
		s := hw1 >> 10 & 1
		j1, j2 := hw2>>13&1, hw2>>11&1
		switch hw2 & 0xd000 {
		case 0x8000: // B<cond>, or control
			cond := hw1 >> 6 & 15
			if cond >= 14 {
				switch {
				case hw1 == 0xf3af && hw2&0xff00 == 0x8000 && hw2&0xff != 3: // hints (not WFI)
					t.kind = tNop
					return t, true
				case hw1 == 0xf3bf && hw2&0xffe0 == 0x8f40 && hw2&0xf0 != 0x40|0x30: // DSB, DMB, ISB
					t.arm = 0xf57ff000 | hw2&0xff
					return t, true
				}
				return t, false
			}
			if inIT {
				return t, false
			}
			off := s<<20 | j2<<19 | j1<<18 | (hw1&63)<<12 | (hw2&0x7ff)<<1
			off = uint32(int32(off<<11) >> 11)
			t.kind, t.target, t.arm = tB, pc+4+off, cond<<28
		default: // B, BL, BLX
			i1, i2 := 1^(j1^s), 1^(j2^s)
			off := s<<24 | i1<<23 | i2<<22 | (hw1&0x3ff)<<12 | (hw2&0x7ff)<<1
			off = uint32(int32(off<<7) >> 7)
			switch hw2 & 0xd000 {
			case 0x9000:
				t.kind, t.arm = tB, al
			case 0xd000:
				t.kind = tBL
			case 0xc000:
				if hw2&1 != 0 {
					return t, false
				}
				t.kind = tBLX
				t.target = (pc+4)&^3 + off
				return t, true
			}
			t.target = pc + 4 + off
		}
	case hw1&0xff10 == 0xf900: // Advanced SIMD loads and stores
		t.arm = 0xf4000000 | (hw1&0xff)<<16 | hw2
		return t, true
	case hw1&0xfe00 == 0xf800 && hw1&0x0170 != 0x0170: // loads and stores, single
		size, signed, l, rn, rt := hw1>>5&3, hw1>>8&1, hw1>>4&1, hw1&15, hw2>>12
		if size == 3 || (signed == 1 && (l == 0 || size == 2)) {
			return t, false
		}
		if l == 0 && (rt == 15 || rn == 15) {
			return t, false
		}
		if rt == 15 && size != 2 {
			t.kind = tNop // PLD, PLI
			return t, true
		}
		word := size != 1 && signed == 0 // LDR/STR/LDRB/STRB: ARM's 12-bit forms
		half := func(p, u, wb, imm uint32) uint32 {
			op := [4]uint32{0xb0, 0xb0, 0xd0, 0xf0}[signed<<1|size&1]
			if signed == 1 && size == 0 {
				op = 0xd0
			}
			if signed == 0 {
				op = 0xb0
			}
			return al | p<<24 | u<<23 | 1<<22 | wb<<21 | l<<20 | rn<<16 | rt<<12 | imm>>4<<8 | op | imm&15
		}
		b := uint32(0)
		if size == 0 {
			b = 1
		}
		switch {
		case rn == 15: // literal
			u, imm := hw1>>7&1, hw2&0xfff
			a := (pc + 4) &^ 3
			if u == 1 {
				a += imm
			} else {
				a -= imm
			}
			if word {
				t.arm = 0xe59f0000 | b<<22 | rt<<12
			} else {
				t.arm = half(1, 1, 0, 0)
			}
			t.pc = a - 8
		case hw1&0x80 != 0: // positive 12-bit offset
			imm := hw2 & 0xfff
			if word {
				t.arm = 0xe5800000 | b<<22 | l<<20 | rn<<16 | rt<<12 | imm
			} else {
				if imm > 255 {
					return t, false
				}
				t.arm = half(1, 1, 0, imm)
			}
		case hw2&0x800 != 0: // 8-bit offset, indexed
			p, u, wb, imm := hw2>>10&1, hw2>>9&1, hw2>>8&1, hw2&0xff
			if p == 1 && u == 1 && wb == 0 {
				return t, false // the unprivileged forms
			}
			if p == 0 && wb == 0 {
				return t, false
			}
			armW := wb
			if p == 0 {
				armW = 0 // ARM's post-indexing writes back by itself
			}
			if wb == 1 && rn == rt {
				return t, false
			}
			if word {
				t.arm = 0x04000000 | al | p<<24 | u<<23 | b<<22 | armW<<21 | l<<20 | rn<<16 | rt<<12 | imm
			} else {
				t.arm = half(p, u, armW, imm)
			}
		case hw2&0xfc0 == 0: // register offset
			rm, imm2 := hw2&15, hw2>>4&3
			if rm == 13 || rm == 15 {
				return t, false
			}
			if word {
				t.arm = 0xe7800000 | b<<22 | l<<20 | rn<<16 | rt<<12 | imm2<<7 | rm
			} else {
				// ARM shifts no halfword index: Thumb's shift goes in
				// bits 8-9, which ARM's form leaves 0 (see loadStore)
				t.arm = half(1, 1, 0, 0)&^(1<<22) | imm2<<8 | rm
			}
		default:
			return t, false
		}
	case hw1&0xff80 == 0xfa00 && hw2&0xf0f0 == 0xf000: // shifts by register
		typ, s, rn, rd, rm := hw1>>5&3, hw1>>4&1, hw1&15, hw2>>8&15, hw2&15
		t.arm = 0xe1a00010 | s<<20 | rd<<12 | rm<<8 | typ<<5 | rn
	case hw1&0xff80 == 0xfa00 && hw2&0xf0c0 == 0xf080: // extend (and add)
		op, rn, rd, rot, rm := hw1>>4&7, hw1&15, hw2>>8&15, hw2>>4&3, hw2&15
		base := map[uint32]uint32{0: 0xe6b00070, 1: 0xe6f00070, 4: 0xe6a00070, 5: 0xe6e00070}
		bv, ok := base[op]
		if !ok {
			return t, false
		}
		t.arm = bv | rn<<16 | rd<<12 | rot<<10 | rm
	case hw1&0xffc0 == 0xfa80 && hw2&0xf0c0 == 0xf080: // REV, REV16, RBIT, REVSH, CLZ
		rm, rd := hw2&15, hw2>>8&15 // (Rm is in both halves; the interpreter reads the second)
		switch hw1>>4&3<<2 | hw2>>4&3 {
		case 0x4: // REV (op1 01, op2 00)
			t.arm = 0xe6bf0f30 | rd<<12 | rm
		case 0x5:
			t.arm = 0xe6bf0fb0 | rd<<12 | rm
		case 0x6:
			t.arm = 0xe6ff0f30 | rd<<12 | rm
		case 0x7:
			t.arm = 0xe6ff0fb0 | rd<<12 | rm
		case 0xc:
			t.arm = 0xe16f0f10 | rd<<12 | rm
		default:
			return t, false
		}
	case hw1&0xff80 == 0xfb00: // multiply, multiply-accumulate
		op1, rn, ra, rd, op2, rm := hw1>>4&7, hw1&15, hw2>>12, hw2>>8&15, hw2>>4&15, hw2&15
		switch {
		case op1 == 0 && op2 == 0 && ra == 15:
			t.arm = 0xe0000090 | rd<<16 | rm<<8 | rn
		case op1 == 0 && op2 == 0:
			t.arm = 0xe0200090 | rd<<16 | ra<<12 | rm<<8 | rn
		case op1 == 0 && op2 == 1:
			t.arm = 0xe0600090 | rd<<16 | ra<<12 | rm<<8 | rn
		case op1 == 5 && op2 < 2: // SMMUL, SMMLA (and their rounded forms)
			t.arm = 0xe7500010 | rd<<16 | ra<<12 | rm<<8 | op2<<5 | rn
		default:
			return t, false
		}
	case hw1&0xff80 == 0xfb80: // long multiply, divide
		op1, rn, lo, hi, op2, rm := hw1>>4&7, hw1&15, hw2>>12, hw2>>8&15, hw2>>4&15, hw2&15
		switch {
		case op1 == 0 && op2 == 0:
			t.arm = 0xe0c00090 | hi<<16 | lo<<12 | rm<<8 | rn
		case op1 == 2 && op2 == 0:
			t.arm = 0xe0800090 | hi<<16 | lo<<12 | rm<<8 | rn
		case op1 == 4 && op2 == 0:
			t.arm = 0xe0e00090 | hi<<16 | lo<<12 | rm<<8 | rn
		case op1 == 6 && op2 == 0:
			t.arm = 0xe0a00090 | hi<<16 | lo<<12 | rm<<8 | rn
		case op1 == 1 && op2 == 15:
			t.arm = 0xe710f010 | hi<<16 | rm<<8 | rn
		case op1 == 3 && op2 == 15:
			t.arm = 0xe730f010 | hi<<16 | rm<<8 | rn
		default:
			return t, false
		}
	case hw1&0xef00 == 0xef00: // Advanced SIMD data processing
		t.arm = 0xf2000000 | (hw1>>12&1)<<24 | (hw1&0xff)<<16 | hw2
		return t, true // (in an IT block thumbInsn skips it by hand)
	case (hw1&0xfe00 == 0xec00 || hw1&0xfe00 == 0xee00) && hw2>>9&7 == 5: // VFP (coprocessors 10, 11)
		t.arm = al | (w & 0x0fffffff)
		if hw1&0xff30 == 0xed10 && hw1&15 == 15 { // VLDR, PC-relative
			imm := (hw2 & 0xff) * 4
			a := (pc + 4) &^ 3
			if hw1&0x80 != 0 {
				a += imm
			} else {
				a -= imm
			}
			t.arm = t.arm&^0xff | 1<<23
			t.pc = a - 8
		}
	default:
		return t, false
	}
	return t, true
}

// genThumb translates the Thumb block at pc (its key is pc | 1).
func (j *jit) genThumb(ram []byte, pc uint32, shared bool) *jitResult {
	if pc&1 != 0 || pc+4 > j.lim {
		return nil
	}
	j.shared = shared
	j.thumb = true
	defer func() { j.thumb = false }()
	j.buf, j.fix, j.cbuf, j.cfix, j.cabs = j.buf[:0], j.fix[:0], j.cbuf[:0], j.cfix[:0], j.cabs[:0]
	j.vcmpAt = -2
	j.inlined, j.ram, j.xbails = j.inlined[:0], ram, j.xbails[:0]
	j.icOffs, j.icCold, j.ccabs = j.icOffs[:0], j.icCold[:0], j.ccabs[:0]
	j.xq = [8]jitCopy{}
	j.lastSt = jitLastStore{}
	var starts [jitMaxLen + 1]int
	var addrs [jitMaxLen + 1]uint32 // each instruction's address, and the end's
	var its [jitMaxLen + 1]uint32   // ITSTATE as each begins
	var bails []int
	n := 0
	ended := false
	it := uint32(0)
	// where the IT block in hand began, to go back to when it can't all be
	// translated (a block never ends inside one, but by a bail)
	type mark struct {
		n                                          int
		buf, fix, cbuf, cfix, cabs, ic, icc, ccabs int
		bails                                      int
	}
	var itMark *mark
	a := pc
	for n < jitMaxLen && (j.tMax == 0 || n < j.tMax) {
		if a+4 > j.lim || a+j.rdelta+4 > uint32(len(ram)) || j.mmu && a>>12 != pc>>12 {
			break
		}
		hw1 := uint32(binary.LittleEndian.Uint16(ram[a+j.rdelta:]))
		var hw2 uint32
		if hw1 >= 0xe800 {
			if (a+2)&0xfff == 0 {
				break // across two pages
			}
			hw2 = uint32(binary.LittleEndian.Uint16(ram[a+j.rdelta+2:]))
		}
		starts[n], addrs[n], its[n] = len(j.buf), a, it
		cond := uint32(0xe)
		inIT := it&0xf != 0
		if inIT {
			cond = it >> 4
		}
		t, ok := thumbDecode(a, hw1, hw2, inIT)
		nfix, ncbuf, ncfix, ncabs := len(j.fix), len(j.cbuf), len(j.cfix), len(j.cabs)
		nic, nicc, nccabs := len(j.icOffs), len(j.icCold), len(j.ccabs)
		for _, f := range j.fix {
			if f.label == n {
				j.lastSt = jitLastStore{}
				break
			}
		}
		end := false
		if ok && inIT && (t.kind == tB || t.kind == tBL || t.kind == tBLX || t.kind == tBX || t.kind == tTB) && it&7 != 0 {
			ok = false // a branch in an IT block must be its last instruction
		}
		if ok {
			if t.kind == tIT {
				itMark = &mark{n, len(j.buf), nfix, ncbuf, ncfix, ncabs, nic, nicc, nccabs, len(bails)}
			}
			j.unsup = false
			ok, end = j.thumbInsn(t, a, cond, n)
			if j.unsup {
				ok, end = false, false
			}
		}
		if !ok {
			j.lastSt = jitLastStore{}
			j.buf, j.fix, j.cbuf, j.cfix, j.cabs = j.buf[:starts[n]], j.fix[:nfix], j.cbuf[:ncbuf], j.cfix[:ncfix], j.cabs[:ncabs]
			j.icOffs, j.icCold, j.ccabs = j.icOffs[:nic], j.icCold[:nicc], j.ccabs[:nccabs]
			if j.Bailed != nil {
				j.Bailed[hw1<<16|hw2]++
			}
			break
		}
		for _, f := range j.fix[nfix:] {
			if f.label == -1-n && (len(bails) == 0 || bails[len(bails)-1] != n) {
				bails = append(bails, n)
			}
		}
		n++
		a += t.size
		// ITSTATE after this instruction
		if t.kind == tIT {
			it = t.it
		} else if inIT {
			if it&7 == 0 {
				it = 0
			} else {
				it = it&0xe0 | (it<<1)&0x1f
			}
		}
		if it == 0 {
			itMark = nil
		}
		if end {
			ended = true
			break
		}
		if a&0xfff == 0 {
			break
		}
	}
	if !ended && it != 0 && itMark != nil {
		// stopped inside an IT block: end before its IT instead
		m := itMark
		n = m.n
		j.buf, j.fix, j.cbuf, j.cfix, j.cabs = j.buf[:m.buf], j.fix[:m.fix], j.cbuf[:m.cbuf], j.cfix[:m.cfix], j.cabs[:m.cabs]
		j.icOffs, j.icCold, j.ccabs = j.icOffs[:m.ic], j.icCold[:m.icc], j.ccabs[:m.ccabs]
		bails = bails[:m.bails]
		a = addrs[n]
		it = 0
		j.lastSt = jitLastStore{}
		// jumps to labels past the end now go to the end
		keep := j.fix[:0]
		for _, f := range j.fix {
			if f.label > n {
				f.label = n
			}
			keep = append(keep, f)
		}
		j.fix = keep
	}
	if n == 0 {
		j.stats.bails++
		return nil
	}
	starts[n], addrs[n], its[n] = len(j.buf), a, it
	if !ended {
		j.exit(addrs[n], n)
	}
	bailAt := map[int]int{}
	for _, k := range bails {
		bailAt[k] = len(j.cbuf)
		j.cold(func() {
			if its[k] != 0 {
				j.b(0xC7, 0x83) // mov dword [ITSTATE], its[k]
				j.m(uint32(offIT))
				j.d32(its[k])
			}
			j.exitBack(addrs[k], k)
		})
	}
	return &jitResult{
		pc: pc | 1, n: n,
		buf: append([]byte(nil), j.buf...), cbuf: append([]byte(nil), j.cbuf...),
		fix: append([]jitFix(nil), j.fix...), cfix: append([]jitCFix(nil), j.cfix...),
		cabs: append([][2]int(nil), j.cabs...), ccabs: append([][2]int(nil), j.ccabs...),
		icOffs: append([]int(nil), j.icOffs...), icCold: append([]int(nil), j.icCold...),
		inlined: append([]uint32(nil), j.inlined...),
		starts:  append([]int(nil), starts[:n+1]...),
		bailAt:  bailAt,
		addrs:   append([]uint32(nil), addrs[:n+1]...),
	}
}

// thumbInsn translates one rewritten Thumb instruction (cond: from its IT
// block, or always), the k'th of its block.
func (j *jit) thumbInsn(t thumbIns, a, cond uint32, k int) (ok, end bool) {
	switch t.kind {
	case tNop, tIT:
		return true, false
	case tArm:
		for i, insn := range [2]uint32{t.arm, t.arm2} {
			if i == 1 && insn == 0 {
				break
			}
			if insn>>28 == 0xf {
				if cond != 0xe {
					// (Advanced SIMD in an IT block: skipped by hand)
					if insn>>25 != 0x79 && insn>>24 != 0xf4 || t.arm2 != 0 {
						return false, false
					}
					j.condSkip(cond, k+1)
				}
			} else {
				insn = insn&0x0fffffff | cond<<28
			}
			j.xcond = cond != 0xe
			if ok, end = j.insn(insn, t.pc, k); !ok || end {
				return ok, end
			}
		}
		return ok, end
	case tADR:
		if cond != 0xe {
			j.condSkip(cond, k+1)
		}
		j.movImm(0, t.target)
		j.store(0, t.rd)
		return true, false
	case tB:
		c := t.arm >> 28
		if cond != 0xe {
			c = cond
		}
		if c != 0xe {
			j.condSkip(c, k+1)
		}
		j.exit(t.target, k+1)
		return true, c == 0xe
	case tBL, tBLX:
		if cond != 0xe {
			j.condSkip(cond, k+1)
		}
		j.b(0xC7, 0x83) // mov dword [LR], the return address | 1
		j.m(rOff(14))
		j.d32((a + 4) | 1)
		if t.kind == tBLX {
			j.flagImm(offT, 0)
		}
		j.exit(t.target, k+1)
		return true, cond == 0xe
	case tBX:
		if cond != 0xe {
			j.condSkip(cond, k+1)
		}
		j.load(2, t.reg, t.pc) // edx: the target
		if t.arm == 1 {        // BLX: LR is the return address | 1
			j.b(0xC7, 0x83)
			j.m(rOff(14))
			j.d32((a + 2) | 1)
		}
		j.exitInterwork(k+1, false)
		return true, cond == 0xe
	case tTB:
		// to the instruction after it plus twice the byte (TBB) or
		// halfword (TBH) at Rn + Rm (Rm twice for TBH)
		if cond != 0xe {
			j.condSkip(cond, k+1)
		}
		j.load(0, t.rd, t.pc)
		j.load(1, t.reg, t.pc)
		if t.arm == 1 {
			j.b(0x01, 0xC9) // add ecx, ecx
		}
		j.b(0x01, 0xC8) // add eax, ecx
		j.boundsCheck(k)
		if t.arm == 1 {
			j.b(0x0F, 0xB7, 0x14, 0x06) // movzx edx, word [rsi+rax]
		} else {
			j.b(0x0F, 0xB6, 0x14, 0x06) // movzx edx, byte [rsi+rax]
		}
		j.b(0x8D, 0x14, 0x55) // lea edx, [rdx*2 + (a+4)|1]: still Thumb
		j.d32((a + 4) | 1)
		j.exitInterwork(k+1, false)
		return true, cond == 0xe
	case tCBZ:
		j.b(0x83, 0xBB) // cmp dword [rn], 0
		j.m(rOff(t.reg))
		j.b(0)
		if t.arm == 0 {
			j.jcc(0x85, k+1) // CBZ: on unless zero
		} else {
			j.jcc(0x84, k+1)
		}
		j.exit(t.target, k+1)
		return true, false
	case tSVC:
		if cond != 0xe || j.verify != nil || j.mmu {
			return false, false
		}
		j.setPC(a + 2)
		j.b(0xC7, 0x83)
		j.m(uint32(offSV))
		j.d32(t.arm)
		j.spend(k + 1)
		j.b(0x41, 0xBA, 3, 0, 0, 0) // mov r10d, 3: a system call
		j.leave()
		return true, true
	}
	return false, false
}

// exitInterworkThumb is exitInterwork from Thumb code: an address in EDX
// with bit 0 clear goes to ARM code.
func (j *jit) exitInterworkThumb(count int) {
	j.b(0xF6, 0xC2, 0x01) // test dl, 1
	arm, _ := j.toCold(0x0F, 0x84)
	j.b(0x83, 0xE2, 0xFE) // and edx, ^1
	j.b(0x89, 0x93)       // mov [R15], edx
	j.m(rOff(15))
	j.spend(count)
	out, _ := j.toCold(0x0F, 0x8E) // jle: the budget is spent
	if j.mmu {                     // looked up each time (see exitInterwork)
		j.b(0x45, 0x31, 0xD2) // xor r10d, r10d
		j.leave()
	} else {
		j.b(0x81, 0xFA) // cmp edx, the place it went (none yet)
		j.d32(0xffffffff)
		miss, _ := j.toCold(0x0F, 0x85)
		unl, site := j.toCold(0xE9)
		j.icOffs = append(j.icOffs, site)
		j.cold(func() {
			j.b(0x49, 0xBA)
			j.cabs = append(j.cabs, [2]int{len(j.buf), site})
			j.buf = append(j.buf, 0, 0, 0, 0, 0, 0, 0, 0)
			j.leave()
			j.remember()
			j.b(0x45, 0x31, 0xD2)
			j.leave()
		}, miss, unl)
	}
	j.cold(func() {
		j.b(0x45, 0x31, 0xD2)
		j.leave()
	}, out)
	j.cold(func() {
		j.flagImm(offT, 0)
		j.b(0x83, 0xE2, 0xFC) // and edx, ^3
		j.b(0x89, 0x93)
		j.m(rOff(15))
		j.spend(count)
		j.b(0x45, 0x31, 0xD2)
		j.leave()
	}, arm)
}

// JITThumbDefault is whether EnableJIT turns the translation of Thumb code
// on.
var JITThumbDefault = true

// JITThumb turns the translation of Thumb code on or off (EnableJIT turns
// it on).
func (c *CPU) JITThumb(on bool) {
	if c.jit != nil {
		c.jit.thumbOn = on
	}
}

// JITThumbOn says whether JITThumb is on.
func (c *CPU) JITThumbOn() bool { return c.jit != nil && c.jit.thumbOn }

// thumbImmAlt rewrites a Thumb-2 modified-immediate instruction whose value
// ARM cannot encode as an equivalent ARM instruction, where there is one:
//   - MOV #v as MVN #~v, or MOVW #v; MVN #v as MOV #~v
//   - AND #v as BIC #~v and BIC as AND (no flags: their carry differs)
//   - ADD #v as SUB #-v and SUB as ADD, CMP #v as CMN #-v and CMN as CMP
//     (the same result and flags for any v but 0 and 0x80000000)
//   - ADC #v as SBC #~v and SBC as ADC (identical, flags included)
func thumbImmAlt(t thumbIns, pc, op, s, rn, rd, v uint32) (thumbIns, bool) {
	al := uint32(0xe) << 28
	if rd == 15 && !(s == 1 && (op == 8 || op == 13 || op == 0 || op == 4)) {
		return t, false
	}
	dp := func(arm, rn, rd, w uint32) (thumbIns, bool) {
		enc, ok := armImm(w)
		if !ok || rn == 15 || rd == 15 {
			return t, false
		}
		t.arm = al | 1<<25 | arm<<21 | s<<20 | rn<<16 | rd<<12 | enc
		return t, true
	}
	switch op {
	case 2: // ORR; MOV when rn is the PC
		if rn != 15 || s != 0 {
			return t, false
		}
		if v < 0x10000 {
			t.arm = 0xe3000000 | v>>12<<16 | rd<<12 | v&0xfff // MOVW
			return t, true
		}
		return dp(15, 0, rd, ^v) // MVN
	case 3: // ORN; MVN when rn is the PC
		if rn != 15 || s != 0 {
			return t, false
		}
		return dp(13, 0, rd, ^v)
	case 0: // AND (TST when rd is the PC: its carry differs)
		if s != 0 {
			return t, false
		}
		return dp(14, rn, rd, ^v)
	case 1: // BIC
		if s != 0 {
			return t, false
		}
		return dp(0, rn, rd, ^v)
	case 8, 13: // ADD, SUB; CMN, CMP when rd is the PC
		if v == 0 || v == 0x80000000 {
			return t, false
		}
		if rd == 15 { // CMN #v = CMP #-v, CMP #v = CMN #-v
			arm := uint32(10)
			if op == 13 {
				arm = 11
			}
			enc, ok := armImm(-v)
			if !ok || rn == 15 {
				return t, false
			}
			t.arm = al | 1<<25 | arm<<21 | 1<<20 | rn<<16 | enc
			return t, true
		}
		arm := uint32(2) // ADD #v = SUB #-v
		if op == 13 {
			arm = 4
		}
		return dp(arm, rn, rd, -v)
	case 10: // ADC #v = SBC #~v
		return dp(6, rn, rd, ^v)
	case 11: // SBC #v = ADC #~v
		return dp(5, rn, rd, ^v)
	}
	return t, false
}

// thumbImmPair rewrites, as two ARM instructions, a Thumb-2
// modified-immediate instruction without flags that neither ARM encoding
// nor thumbImmAlt can take: MOV and MVN as MOVW and MOVT; ORR, EOR, ADD
// and SUB as the same operation on two parts of the value; AND and BIC
// as two BICs.
func thumbImmPair(t thumbIns, op, s, rn, rd, v uint32) (thumbIns, bool) {
	al := uint32(0xe) << 28
	if s != 0 || rd == 15 || rd == 13 && op != 8 && op != 13 {
		return t, false
	}
	movw := func(x uint32) (thumbIns, bool) {
		t.arm = 0xe3000000 | x&0xffff>>12<<16 | rd<<12 | x&0xfff
		t.arm2 = 0xe3400000 | x>>28<<16 | rd<<12 | x>>16&0xfff
		return t, true
	}
	two := func(arm, w uint32) (thumbIns, bool) {
		lo, hi, ok := splitImm(w)
		if !ok || rn == 15 {
			return t, false
		}
		e1, _ := armImm(hi)
		e2, _ := armImm(lo)
		t.arm = al | 1<<25 | arm<<21 | rn<<16 | rd<<12 | e1
		t.arm2 = al | 1<<25 | arm<<21 | rd<<16 | rd<<12 | e2
		return t, true
	}
	switch op {
	case 2: // ORR; MOV
		if rn == 15 {
			return movw(v)
		}
		return two(12, v)
	case 3: // MVN (ORN with another register: none in ARM)
		if rn == 15 {
			return movw(^v)
		}
	case 4: // EOR
		return two(1, v)
	case 0: // AND = BIC of the other bits
		return two(14, ^v)
	case 1: // BIC
		return two(14, v)
	case 8: // ADD
		return two(4, v)
	case 13: // SUB
		return two(2, v)
	}
	return t, false
}

// splitImm parts v into two values of no common bits, each one ARM can
// encode, the higher first; ok false when there are none.
func splitImm(v uint32) (lo, hi uint32, ok bool) {
	for rot := uint32(0); rot < 32; rot += 2 {
		w := uint32(0xff) << rot // an 8-bit window
		if rot > 24 {
			w = uint32(0xff)>>(32-rot) | uint32(0xff)<<rot
		}
		h, l := v&w, v&^w
		if h == 0 || l == 0 {
			continue
		}
		if _, ok1 := armImm(h); ok1 {
			if _, ok2 := armImm(l); ok2 {
				return l, h, true
			}
		}
	}
	return 0, 0, false
}
