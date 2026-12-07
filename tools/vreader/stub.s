@ Hopper's V.Reader boot stub. The console's boot ROM loads SDBoot\SDBoot.bin
@ at 0 and jumps to 0. Header words (filled in by Hopper):
@   0x20 key offset, 0x24 key length, 0x28 kernel offset, 0x2c kernel length,
@   0x30 initrd offset, 0x34 initrd length
	.syntax unified
	.arm
	.text
	.org 0
_start:
	b	start
	.org 0x20
hdr:
	.word 0, 0, 0, 0, 0, 0
	.org 0x40
	.ascii "Hopper V.Reader dumper boot\0"
	.balign 4
start:
	msr	cpsr_c, #0xd3		@ SVC mode, IRQ and FIQ off
	@ copy this first KB (stub and header) to 0x1F00000: the kernel goes to 0
	mov	r0, #0
	ldr	r1, =0x01f00000
	mov	r2, #0x400
1:	ldr	r3, [r0], #4
	str	r3, [r1], #4
	subs	r2, r2, #4
	bne	1b
	mov	r0, #0
	mcr	p15, 0, r0, c7, c10, 4	@ drain write buffer
	mcr	p15, 0, r0, c7, c5, 0	@ invalidate I cache
	ldr	r1, =0x01f00000 + high
	bx	r1
high:
	ldr	sp, =0x01f00000
	@ the unique-key block where the boot loader keeps it
	ldr	r0, hdr
	ldr	r2, hdr+4
	ldr	r1, =0xffe76000
	bl	copy
	ldr	r1, =0xffe79fe0
	mov	r3, #0
	str	r3, [r1]
	@ the extra initramfs at 0x1800000
	ldr	r0, hdr+16
	ldr	r2, hdr+20
	ldr	r1, =0x01800000
	bl	copy
	@ the kernel at 0 (downwards over this image: source above destination)
	ldr	r0, hdr+8
	ldr	r2, hdr+12
	mov	r1, #0
	bl	copy
	@ boot tags at 0x100
	mov	r1, #0x100
	adr	r0, tags
	mov	r2, #60
	bl	copy
	ldr	r3, hdr+20
	str	r3, [r1, #-12]		@ ATAG_INITRD2 size (the word before ATAG_NONE's)
	@ clean and invalidate the caches, then MMU and caches off
2:	mrc	p15, 0, apsr_nzcv, c7, c14, 3
	bne	2b
	mov	r0, #0
	mcr	p15, 0, r0, c7, c5, 0
	mcr	p15, 0, r0, c7, c10, 4
	mrc	p15, 0, r0, c1, c0, 0
	bic	r0, r0, #0x1000
	bic	r0, r0, #5
	mcr	p15, 0, r0, c1, c0, 0
	nop
	nop
	mov	r0, #0
	ldr	r1, =1860
	mov	r2, #0x100
	mov	r3, #0
	bx	r3
@ copy r2 bytes (a multiple of 4) from r0 to r1, ascending
copy:
	cmp	r2, #0
	bxle	lr
3:	ldr	r3, [r0], #4
	str	r3, [r1], #4
	subs	r2, r2, #4
	bgt	3b
	bx	lr
	.balign 4
tags:
	.word 5, 0x54410001, 0, 4096, 0		@ ATAG_CORE
	.word 4, 0x54410002, 0x02000000, 0	@ ATAG_MEM 32 MB at 0
	.word 4, 0x54420005, 0x01800000, 0	@ ATAG_INITRD2 (size filled in)
	.word 0, 0				@ ATAG_NONE
tags_end:
	.ltorg
