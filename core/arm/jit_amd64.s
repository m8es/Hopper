#include "textflag.h"

// func jitCall(code uintptr, cpu unsafe.Pointer, ram unsafe.Pointer, lim uint32, budget uint32) (n uint32, site uintptr)
//
// Calls a translated block: BX = the CPU, SI = the start of RAM, DI = the
// highest RAM offset a word may be read at, R9 = how many instructions may
// run before coming back. Blocks use AX, CX, DX, R8-R10, X0-X2 and the
// flags and nothing else. R8 counts the instructions run; R10 is left as
// the place of the jump the last block ended with when another block can
// be linked there (0 when not).
TEXT ·jitCall(SB), NOSPLIT, $0-48
	MOVQ code+0(FP), AX
	MOVQ cpu+8(FP), BX
	MOVQ ram+16(FP), SI
	MOVL lim+24(FP), DI
	MOVL budget+28(FP), R9
	XORL R8, R8
	XORL R10, R10
	CALL AX
	MOVL R8, n+32(FP)
	MOVQ R10, site+40(FP)
	RET
