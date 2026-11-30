#!/usr/bin/env python3
"""Disassembler for SunPlus u'nSP 1.0/1.1 code (little-endian 16-bit words).
usage: unspdis.py rom.bin <start word address, hex> [count]"""
import sys, struct
R = ['sp', 'r1', 'r2', 'r3', 'r4', 'bp', 'sr', 'pc']
ALU = {0: '+=', 1: '+= C +', 2: '-=', 3: '-= ~C -', 4: 'cmp', 6: '= -', 8: '^=', 9: '=', 10: '|=', 11: '&=', 12: 'test', 13: 'store'}
JMP = ['jb', 'jae', 'jge', 'jl', 'jne', 'je', 'jpl', 'jmi', 'jbe', 'ja', 'jle', 'jg', 'jvc', 'jvs', 'jmp']

def dis(w, a):
    op = w[a]; n = 1
    op0, opA, op1, opN, opB, imm = op >> 12, op >> 9 & 7, op >> 6 & 7, op >> 3 & 7, op & 7, op & 0x3f
    if op0 < 15 and opA == 7 and op1 < 2:
        t = a + 1 + imm if op1 == 0 else a + 1 - imm
        return n, '%s %06x' % (JMP[op0], t)
    if op1 == 2 and op0 == 13:
        regs = [R[(opA - i) & 7] for i in range(opN)]
        return n, 'push %s to [%s]' % (','.join(regs), R[opB])
    if op1 == 2 and op0 == 9:
        if op == 0x9a98: return n, 'reti'
        if op == 0x9a90: return n, 'retf'
        regs = [R[(opA + 1 + i) & 7] for i in range(opN)]
        return n, 'pop %s from [%s]' % (','.join(regs), R[opB])
    if op0 == 15:
        if op1 in (0, 4) and opN == 1 and opA != 7: return n, 'mr = %s * %s (%s)' % (R[opA], R[opB], 'us' if op1 == 0 else 'ss')
        if op1 == 1 and not opA & 1: return 2, 'call %06x' % (imm << 16 | w[a + 1])
        if op1 == 2 and opA == 7: return 2, 'goto %06x' % (imm << 16 | w[a + 1])
        if op1 == 5: return n, {0: 'int off', 1: 'int irq', 2: 'int fiq', 3: 'int fiq,irq', 8: 'irq off', 9: 'irq on', 12: 'fiq off', 14: 'fiq on', 0x25: 'nop'}.get(imm, 'int? %02x' % imm)
        return n, '??? %04x' % op
    a_, alu = R[opA], ALU.get(op0)
    if alu is None: return n, '??? %04x' % op
    def fmt(dst, lhs, src):
        if op0 == 13: return '%s = %s' % (src, lhs)
        if op0 == 4: return 'cmp %s, %s' % (lhs, src)
        if op0 == 12: return 'test %s, %s' % (lhs, src)
        if op0 == 9: return '%s = %s' % (dst, src)
        if op0 == 6: return '%s = -%s' % (dst, src)
        if lhs == dst: return '%s %s %s' % (dst, alu, src)
        return '%s = %s %s %s' % (dst, lhs, alu[:-1].strip() or alu, src)
    if op1 == 0: return n, fmt(a_, a_, '[bp+%d]' % imm)
    if op1 == 1: return n, fmt(a_, a_, '#%d' % imm)
    if op1 == 3:
        d = 'D:' if opN & 4 else ''
        s = ['[%s%s]', '[%s%s--]', '[%s%s++]', '[++%s%s]'][opN & 3] % (d, R[opB])
        return n, fmt(a_, a_, s)
    if op1 == 4:
        if opN == 0: return n, fmt(a_, a_, R[opB])
        if opN == 1: return 2, fmt(a_, R[opB], '#%04x' % w[a + 1])
        if opN == 2: return 2, fmt(a_, R[opB], '[%04x]' % w[a + 1])
        if opN == 3: return 2, '[%04x] = %s %s %s' % (w[a + 1], a_, alu, R[opB]) if op0 != 13 else '[%04x] = %s' % (w[a + 1], a_)
        return n, fmt(a_, a_, '%s asr %d' % (R[opB], opN - 3))
    if op1 == 5: return n, fmt(a_, a_, '%s %s %d' % (R[opB], 'lsl' if opN < 4 else 'lsr', opN + 1 if opN < 4 else opN - 3))
    if op1 == 6: return n, fmt(a_, a_, '%s %s %d' % (R[opB], 'rol' if opN < 4 else 'ror', opN + 1 if opN < 4 else opN - 3))
    if op1 == 7: return n, fmt(a_, a_, '[%02x]' % imm)
    return n, '??? %04x' % op

if __name__ == '__main__':
    d = open(sys.argv[1], 'rb').read()
    w = struct.unpack('<%dH' % (len(d) // 2), d)
    a = int(sys.argv[2], 16); cnt = int(sys.argv[3]) if len(sys.argv) > 3 else 40
    for _ in range(cnt):
        n, s = dis(w, a)
        print('%06x: %-10s %s' % (a, ' '.join('%04x' % w[a + i] for i in range(n)), s))
        a += n
