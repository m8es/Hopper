#include "textflag.h"

// func jitCall(code uintptr, cpu unsafe.Pointer, ram unsafe.Pointer, lim uint32) uint32
//
// Calls a translated block: BX = the CPU, SI = the start of RAM, DI = the
// highest RAM offset a word may be read at. The block uses AX, CX, DX and
// the flags and nothing else, and returns in AX how many instructions it ran.
TEXT ·jitCall(SB), NOSPLIT, $0-36
	MOVQ code+0(FP), AX
	MOVQ cpu+8(FP), BX
	MOVQ ram+16(FP), SI
	MOVL lim+24(FP), DI
	CALL AX
	MOVL AX, ret+32(FP)
	RET
