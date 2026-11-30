	.syntax unified
	.arm
	.section .text.start
	.global _start
_start:
	ldr sp, =0x80f00000
	blx main
	ldr r0, =0xC0000004
	str r0, [r0]
1:	b 1b
	.global __aeabi_uidivmod
	.global __aeabi_idivmod
