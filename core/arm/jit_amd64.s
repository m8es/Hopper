#include "textflag.h"

// func jitCall(code uintptr, cpu, ram unsafe.Pointer, lim, budget uint32, pc15 *uint32, thumb *bool, tab unsafe.Pointer) (n uint32, site uintptr)
//
// Runs translated blocks from code on: BX = the CPU, SI = the start of RAM,
// DI = the highest RAM offset a word may be read at, R9 = how many
// instructions may still run. Blocks use AX, CX, DX, R8-R10, X0-X2 and the
// flags and nothing else, but for R15: the stack pointer as a block finds
// it when called from here (blocks call one another, and come back here
// from any depth by putting R15 back in SP). R9 counts down the instructions run. A block leaves
// R10 as: the place of its last jump when another block can be linked
// there; 1 when the interpreter must take the next instruction; 0
// otherwise, and then the next block is looked up here (tab is the block
// table, four entries of 16 bytes to a set: nil to run one block only),
// without going back to Go, while the budget lasts and the CPU stays in
// ARM state.
TEXT ·jitCall(SB), NOSPLIT, $16-72
	MOVQ code+0(FP), AX
	MOVQ cpu+8(FP), BX
	MOVQ ram+16(FP), SI
	MOVL lim+24(FP), DI
	MOVL budget+28(FP), R9
	MOVQ pc15+32(FP), R11
	MOVQ thumb+40(FP), R12
	MOVQ tab+48(FP), R13
	// (see jitFlush; not when blocks run singly, for the checker, whose
	// interpreter works such numbers out)
	STMXCSR 0(SP)
	CMPB ·jitFlush(SB), $0
	JEQ  nodaz
	TESTQ R13, R13
	JEQ  nodaz
	MOVL 0(SP), CX
	ORL  $0x8040, CX
	MOVL CX, 4(SP)
	LDMXCSR 4(SP)
nodaz:
	LEAQ -8(SP), R15
again:
	XORL R10, R10
	CALL AX
	TESTQ R10, R10
	JNE  out
	TESTQ R13, R13
	JEQ  out
	TESTL R9, R9
	JLE  out
	CMPB (R12), $0
	JNE  out
	MOVL (R11), CX
	MOVL CX, DX
	MOVL CX, AX
	SHRL $18, AX
	XORL AX, DX
	ANDL $0xFFFFC, DX
	SHLQ $4, DX
	ADDQ R13, DX
	INCL CX
	CMPL (DX), CX
	JEQ  hit
	ADDQ $16, DX
	CMPL (DX), CX
	JEQ  hit
	ADDQ $16, DX
	CMPL (DX), CX
	JEQ  hit
	ADDQ $16, DX
	CMPL (DX), CX
	JNE  out
hit:
	MOVQ 8(DX), AX
	CMPQ AX, $1
	JHI  again
out:
	LDMXCSR 0(SP)
	MOVL budget+28(FP), AX
	SUBL R9, AX
	MOVL AX, n+56(FP)
	MOVQ R10, site+64(FP)
	RET

// func jitCallMMU(code uintptr, cpu, ram unsafe.Pointer, lim, budget uint32, pc15 *uint32, thumb *bool, tab, meta, tlbx unsafe.Pointer, priv uint32) (n uint32, site uintptr)
//
// jitCall for the translator on an MMU console (jit_mmu_amd64.go): a block
// found in the table runs only when the instruction TLB (tlbx, the
// privilege's) maps its address to the RAM page it was translated from
// and it was translated for this privilege (meta, 8 bytes an entry).
TEXT ·jitCallMMU(SB), NOSPLIT, $40-96
	MOVQ code+0(FP), AX
	MOVQ cpu+8(FP), BX
	MOVQ ram+16(FP), SI
	MOVL lim+24(FP), DI
	MOVL budget+28(FP), R9
	MOVQ pc15+32(FP), R11
	MOVQ thumb+40(FP), R12
	MOVQ tab+48(FP), R13
	MOVQ meta+56(FP), CX
	MOVQ CX, 8(SP)
	MOVQ tlbx+64(FP), CX
	MOVQ CX, 16(SP)
	MOVL priv+72(FP), CX
	MOVL CX, 24(SP)
	STMXCSR 0(SP)
	CMPB ·jitFlush(SB), $0
	JEQ  mnodaz
	MOVL 0(SP), CX
	ORL  $0x8040, CX
	MOVL CX, 4(SP)
	LDMXCSR 4(SP)
mnodaz:
	LEAQ -8(SP), R15
magain:
	XORL R10, R10
	CALL AX
	TESTQ R10, R10
	JNE  mout
	TESTL R9, R9
	JLE  mout
	CMPB (R12), $0
	JNE  mout
	MOVL (R11), CX
	// the page in the instruction TLB, plain RAM: its offset in R14
	MOVL CX, R8
	SHRL $12, R8
	MOVBLZX R8, DX
	INCL R8
	LEAQ (DX)(DX*2), DX
	SHLQ $2, DX
	ADDQ 16(SP), DX
	CMPL (DX), R8
	JNE  mout
	CMPB 8(DX), $0
	JEQ  mout
	MOVL 4(DX), R14
	// the block
	MOVL CX, DX
	MOVL CX, AX
	SHRL $18, AX
	XORL AX, DX
	ANDL $0xFFFFC, DX
	SHLQ $4, DX
	ADDQ R13, DX
	INCL CX
	CMPL (DX), CX
	JEQ  mhit
	ADDQ $16, DX
	CMPL (DX), CX
	JEQ  mhit
	ADDQ $16, DX
	CMPL (DX), CX
	JEQ  mhit
	ADDQ $16, DX
	CMPL (DX), CX
	JNE  mout
mhit:
	// translated from that page, for this privilege
	MOVQ DX, R8
	SUBQ R13, R8
	SHRQ $1, R8
	ADDQ 8(SP), R8
	CMPL (R8), R14
	JNE  mout
	MOVBLZX 4(R8), CX
	CMPL CX, 24(SP)
	JNE  mout
	MOVQ 8(DX), AX
	CMPQ AX, $1
	JHI  magain
mout:
	LDMXCSR 0(SP)
	MOVL budget+28(FP), AX
	SUBL R9, AX
	MOVL AX, n+80(FP)
	MOVQ R10, site+88(FP)
	RET
