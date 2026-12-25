@ Hopper's stand-in for the Game Boy Advance's own program: the interrupt
@ handler and the services games call by SWI, written from their public
@ description (GBATEK). Built into standin.prg with
@
@	arm-none-eabi-as -mcpu=arm7tdmi -o standin.o standin.asm
@	arm-none-eabi-objcopy -O binary standin.o standin.prg
@
	.syntax unified
	.arm
	.text
start:
	b	reset
	b	stop		@ an instruction that isn't one
	b	swi
	b	stop
	b	stop
	b	stop
	b	irq
	b	stop

stop:	b	stop

@ The interrupt: the game's handler is named at 03007FFC. It may count on
@ these six being on the stack.
irq:
	stmfd	sp!, {r0-r3, r12, lr}
	mov	r12, #0x04000000
	ldr	r1, [r12, #-4]
	mov	r0, r12
	mov	lr, pc
	bx	r1
	ldmfd	sp!, {r0-r3, r12, lr}
	subs	pc, lr, #4
	.word	0, 0xE55EC002	@ what a game that reads here afterwards finds

table:
	.word	softReset, ramReset, halt, stopMode
	.word	intrWait, vblankWait, divide, divideArm
	.word	root, arcTan, arcTan2, copy
	.word	copyFast, checksum, bgAffine, objAffine
	.word	bitUnpack, lzByte, lzHalf, huffman
	.word	runByte, runHalf, diffByte, diffHalf
	.word	diffWide, soundBias, soundInit, soundMode
	.word	soundMain, soundVSync, soundClear, midiKey
	.word	nothing, nothing, nothing, nothing
	.word	nothing, multiBoot, reset, customHalt
	.word	soundOff, soundOn, nothing

@ A service is run in system mode, with interrupts as the caller had them. It
@ goes back to 170 as on the console, with 1F or 9F in R11: both end up on
@ the caller's stack, and some games go by what was left there.
	.org	0x138
swi:
	stmfd	sp!, {r11, r12, lr}
	ldrb	r12, [lr, #-2]		@ which
	mrs	lr, spsr
	stmfd	sp!, {lr}
	and	r11, lr, #0x80
	orr	r11, r11, #0x1F
	msr	cpsr_c, r11
	stmfd	sp!, {r2, lr}
	cmp	r12, #42
	movhi	r12, #32		@ there is no such
	add	r12, pc, r12, lsl #2
	ldr	r12, [r12, #table - (. + 4)]
	mov	lr, pc
	bx	r12
	ldmfd	sp!, {r2, lr}
	mov	r12, #0x93
	msr	cpsr_c, r12
	ldmfd	sp!, {r12}
	msr	spsr_fc, r12
	ldmfd	sp!, {r11, r12, pc}^
	.word	0, 0xE3A02004

	.ltorg

nothing:
	bx	lr

@ --- starting ---

reset:
	mov	r0, #0xFF
	bl	clearAll
softReset:
	mov	r0, #0x04000000
	str	r0, [r0, #0x208]	@ no interrupts
	ldrb	r4, [r0, #-6]		@ 03007FFA: where to begin again
	mov	r1, #0x200		@ the last of IWRAM is cleared
	mov	r2, #0
1:	subs	r1, r1, #4
	str	r2, [r0, #-4]!
	bne	1b
	mov	r3, #0x03000000
	orr	r3, r3, #0x7F00		@ below the stacks
	mov	r1, #0xD2
	msr	cpsr_fc, r1
	mov	lr, #0
	msr	spsr_fc, lr
	add	sp, r3, #0xA0
	mov	r1, #0xD3
	msr	cpsr_fc, r1
	mov	lr, #0
	msr	spsr_fc, lr
	add	sp, r3, #0xE0
	mov	r1, #0x5F
	msr	cpsr_fc, r1
	mov	sp, r3
	teq	r4, #0
	moveq	lr, #0x08000000
	movne	lr, #0x02000000
	ldmia	r0, {r0-r12}
	bx	lr

@ ramReset(which)
ramReset:
clearAll:
	stmfd	sp!, {r4-r6, lr}
	mov	r4, r0
	mov	r5, #0x04000000
	mov	r1, #0x80
	strh	r1, [r5]
	tst	r4, #0x80
	beq	1f
	add	r0, r5, #0x200
	mov	r1, #8
	bl	clear
	str	r0, [r5, #0x202]!
	mov	r5, #0x04000000
	add	r0, r5, #4
	mov	r1, #8
	bl	clear
	sub	r0, r5, #0
	add	r0, r0, #0x10
	mov	r1, #0x50
	bl	clear
	add	r0, r5, #0xb0
	mov	r1, #0x60
	bl	clear
	mov	r1, #0x100
	strh	r1, [r5, #0x20]
	strh	r1, [r5, #0x26]
	strh	r1, [r5, #0x30]
	strh	r1, [r5, #0x36]
1:	tst	r4, #0x20
	beq	1f
	add	r0, r5, #0x110
	mov	r1, #0x18
	bl	clear
	mov	r1, #0x8000
	add	r0, r5, #0x130
	strh	r1, [r0, #4]
	mov	r1, #7
	strh	r1, [r0, #0x10]
	add	r0, r0, #0x14
	mov	r1, #0x18
	bl	clear
1:	tst	r4, #0x40
	beq	1f
	strb	r5, [r5, #0x84]
	mov	r1, #0x80
	strb	r1, [r5, #0x84]
	mov	r1, #0
	str	r1, [r5, #0x80]
	strh	r1, [r5, #0x70]
	add	r0, r5, #0x90
	mov	r1, #0x10
	bl	clear
	mov	r1, #0x40
	strh	r1, [r5, #0x70]
	add	r0, r5, #0x90
	mov	r1, #0x10
	bl	clear
	mov	r1, #0
	strh	r1, [r5, #0x70]
	strb	r1, [r5, #0x84]
	mov	r1, #0x200
	strh	r1, [r5, #0x88]
	mov	r1, #0x880
	add	r1, r1, #0x8000
	strh	r1, [r5, #0x82]
1:	tst	r4, #0x01
	movne	r0, #0x02000000
	movne	r1, #0x40000
	blne	clear
	tst	r4, #0x08
	movne	r0, #0x06000000
	movne	r1, #0x18000
	blne	clear
	tst	r4, #0x10
	movne	r0, #0x07000000
	movne	r1, #0x400
	blne	clear
	tst	r4, #0x04
	movne	r0, #0x05000000
	movne	r1, #0x400
	blne	clear
	tst	r4, #0x02
	movne	r0, #0x03000000
	movne	r1, #0x7e00
	blne	clear
	ldmfd	sp!, {r4-r6, lr}
	bx	lr

@ clear(at, bytes)
clear:
	mov	r2, #0
	mov	r3, #0
	mov	r6, #0
	mov	r12, #0
1:	subs	r1, r1, #16
	stmiahs	r0!, {r2, r3, r6, r12}
	bhi	1b
	bxeq	lr
	add	r1, r1, #16
2:	str	r2, [r0], #4
	subs	r1, r1, #4
	bhi	2b
	bx	lr

@ --- waiting ---

halt:
	mov	r2, #0
customHalt:
	mov	r12, #0x04000000
	strb	r2, [r12, #0x301]
	bx	lr
stopMode:
	mov	r2, #0x80
	b	customHalt

vblankWait:
	mov	r1, #1
	mov	r0, r1
@ intrWait(forget those there were, which): the game's handler notes at
@ 03007FF8 which there were.
intrWait:
	mov	r12, #0x04000000
	mov	r2, #0
	teq	r0, #0
	beq	2f
	strb	r2, [r12, #0x208]	@ those noted before don't count
	ldrh	r0, [r12, #-8]
	bic	r0, r0, r1
	strh	r0, [r12, #-8]
	mov	r0, #1
	strb	r0, [r12, #0x208]
1:	strb	r2, [r12, #0x301]	@ sleep until the next
2:	strb	r2, [r12, #0x208]
	ldrh	r0, [r12, #-8]
	bic	r3, r0, r1
	strh	r3, [r12, #-8]
	mov	r3, #1
	strb	r3, [r12, #0x208]
	ands	r0, r0, r1
	beq	1b
	mov	r3, #0
	bx	lr

@ --- what Hopper does itself (services.go) ---

	.equ	BEGIN, 0xEE000010
	.equ	MORE, 0xEE000110

@ one that is done at once; what is saved is as on the console
	.macro	atOnce n, saved:vararg
	.ifnb	\saved
	stmfd	sp!, {\saved}
	.word	BEGIN | (\n & 15) | (\n & 16) << 13
	ldmfd	sp!, {\saved}
	bx	lr
	.exitm
	.endif
	.word	BEGIN | (\n & 15) | (\n & 16) << 13
	bx	lr
	.endm

@ one that goes on until it is done. What is saved is as on the console:
@ games clear memory right up to it, or read what it left there.
	.macro	inSteps n, saved:vararg
	stmfd	sp!, {\saved}
	.word	BEGIN | (\n & 15) | (\n & 16) << 13
	beq	2f
1:	.word	MORE | (\n & 15) | (\n & 16) << 13
	bne	1b
2:	ldmfd	sp!, {\saved}
	bx	lr
	.endm

divide:		atOnce	6
divideArm:	atOnce	7
root:		atOnce	8, r4
arcTan:		atOnce	9
arcTan2:	atOnce	10, r4-r7, lr
midiKey:	atOnce	31, r4-r7, lr
copy:		inSteps	11, r4, r5, lr
copyFast:	inSteps	12, r4-r10, lr
bgAffine:	inSteps	14, r4-r11
objAffine:	inSteps	15, r8-r11
bitUnpack:	inSteps	16, r4-r11, lr
lzByte:		inSteps	17, r4-r6, lr
lzHalf:		inSteps	18, r4-r10, lr
huffman:	inSteps	19, r4-r11, lr
runByte:	inSteps	20, r4-r7, lr
runHalf:	inSteps	21, r4-r7, lr
diffByte:	inSteps	22, r4, lr
diffHalf:	inSteps	23, r4-r7, lr
diffWide:	inSteps	24, r4, lr

@ checksum adds up the console's own program, and always comes to this.
checksum:
	mov	r3, #0x5000
1:	subs	r3, r3, #2
	bne	1b
	ldr	r0, =0xBAAE187F
	mov	r1, #1
	mov	r3, #0x4000
	bx	lr
	.ltorg

@ --- sound ---

@ soundBias(0 or not, how slowly): the middle level moves to 0 or 200
soundBias:
	mov	r12, #0x04000000
	ldrh	r3, [r12, #0x88]
	cmp	r0, #0
	movne	r0, #0x200
1:	lsl	r2, r3, #22
	cmp	r0, r2, lsr #22
	bxeq	lr
	addhi	r3, r3, #2
	sublo	r3, r3, #2
	strh	r3, [r12, #0x88]
	mov	r2, #13
2:	subs	r2, r2, #1
	bgt	2b
	b	1b

@ --- the sound driver ---

@ It mixes sampled voices into two buffers that DMA plays, a picture's worth
@ at a time. Its work area belongs to the game, which sets the voices in it.
	.equ	READY, 0x68736D53	@ in ident: set up, and nobody in it
	.equ	aIdent, 0
	.equ	aCount, 4		@ pictures until the buffers begin again
	.equ	aReverb, 5
	.equ	aVoices, 6
	.equ	aVolume, 7
	.equ	aRate, 8
	.equ	aPeriod, 11		@ pictures the buffers hold
	.equ	aSamples, 0x10		@ samples in a picture
	.equ	aHertz, 0x14
	.equ	aStep, 0x18		@ 1 / aHertz, 23 bits below the point
	.equ	aFunc, 0x20
	.equ	aFuncArg, 0x24
	.equ	aFunc2, 0x28
	.equ	aOff, 0x2C
	.equ	aKey, 0x30
	.equ	aVoice, 0x50		@ twelve of 40
	.equ	aBuffer, 0x350		@ right, then left
	.equ	HALF, 1584
	.equ	AREA, 0xFB0
	.equ	vState, 0		@ 80 begin, 40 let go, 10 goes round, 4 echoing; 3 rising, 2 falling, 1 staying, 0 dying
	.equ	vKind, 1
	.equ	vRight, 2
	.equ	vLeft, 3
	.equ	vAttack, 4
	.equ	vDecay, 5
	.equ	vSustain, 6
	.equ	vRelease, 7
	.equ	vLevel, 9
	.equ	vOutRight, 10
	.equ	vOutLeft, 11
	.equ	vEcho, 12
	.equ	vEchoLeft, 13
	.equ	vLeftOver, 0x18		@ samples to come
	.equ	vPart, 0x1C		@ between two samples
	.equ	vRate, 0x20
	.equ	vSample, 0x24
	.equ	vAt, 0x28

@ soundInit(work area)
soundInit:
	stmfd	sp!, {r4-r6, lr}
	mov	r4, r0
	mov	r5, #0x04000000
	mov	r6, #0
	str	r6, [r4]
	bl	quiet
	mov	r0, #0x8F
	strh	r0, [r5, #0x84]
	ldr	r0, =0xA90E
	strh	r0, [r5, #0x82]
	ldrb	r0, [r5, #0x89]
	and	r0, r0, #0x3F
	orr	r0, r0, #0x40
	strb	r0, [r5, #0x89]
	add	r0, r4, #aBuffer
	str	r0, [r5, #0xBC]
	add	r1, r5, #0xA0
	str	r1, [r5, #0xC0]
	add	r0, r0, #HALF
	str	r0, [r5, #0xC8]
	add	r1, r5, #0xA4
	str	r1, [r5, #0xCC]
	str	r4, [r5, #-16]		@ 03007FF0
	mov	r0, r4
	mov	r1, #AREA
1:	str	r6, [r0], #4
	subs	r1, r1, #4
	bgt	1b
	mov	r0, #8
	strb	r0, [r4, #aVoices]
	mov	r0, #15
	strb	r0, [r4, #aVolume]
	ldr	r0, =nothing
	str	r0, [r4, #aFunc2]
	str	r0, [r4, #aOff]
	str	r0, [r4, #aKey]
	mov	r0, #4
	bl	setRate
	ldr	r0, =READY
	str	r0, [r4]
	ldmfd	sp!, {r4-r6, lr}
	bx	lr

@ quiet stops the DMA of both buffers.
quiet:
	mov	r3, #0x04000000
	ldr	r1, =0x84400004
	ldrh	r0, [r3, #0xC6]
	tst	r0, #0x200
	strne	r1, [r3, #0xC4]
	ldrh	r0, [r3, #0xD2]
	tst	r0, #0x200
	strne	r1, [r3, #0xD0]
	mov	r0, #0
	strh	r0, [r3, #0xC6]
	strh	r0, [r3, #0xD2]
	bx	lr

@ setRate(1 to 12) of the area at r4
setRate:
	stmfd	sp!, {r6, lr}
	strb	r0, [r4, #aRate]
	adr	r1, samples - 2
	add	r1, r1, r0, lsl #1
	ldrh	r6, [r1]
	str	r6, [r4, #aSamples]
	mov	r0, #HALF
	mov	r1, r6
	.word	BEGIN | 6
	strb	r0, [r4, #aPeriod]
	ldr	r0, =597275
	mul	r0, r6, r0
	ldr	r1, =5000
	add	r0, r0, r1
	ldr	r1, =10000
	.word	BEGIN | 6
	str	r0, [r4, #aHertz]
	mov	r1, r0
	mov	r0, #0x01000000
	.word	BEGIN | 6
	add	r0, r0, #1
	asr	r0, r0, #1
	str	r0, [r4, #aStep]
	mov	r0, #0
	add	r12, r5, #0x100
	strh	r0, [r12, #2]
	ldr	r0, =280896
	mov	r1, r6
	.word	BEGIN | 6
	rsb	r0, r0, #0
	strh	r0, [r12]
	mov	r3, r4
	bl	startCopies
1:	ldrb	r0, [r5, #6]		@ in step with the picture
	cmp	r0, #159
	beq	1b
2:	ldrb	r0, [r5, #6]
	cmp	r0, #159
	bne	2b
	mov	r0, #0x80
	strh	r0, [r12, #2]
	ldmfd	sp!, {r6, lr}
	bx	lr
samples:
	.hword	96, 132, 176, 224, 264, 304, 352, 448, 528, 608, 672, 704

@ startCopies of the area at r3
startCopies:
	mov	r1, #0x04000000
	mov	r0, #0xB600
	strh	r0, [r1, #0xC6]
	strh	r0, [r1, #0xD2]
	mov	r0, #0
	strb	r0, [r3, #aCount]
	bx	lr

@ soundMode(what to change): reverb in bits 0 to 7, voices, volume, rate, bits
soundMode:
	stmfd	sp!, {r4-r8, lr}
	mov	r5, #0x04000000
	ldr	r4, [r5, #-16]
	ldr	r1, [r4]
	ldr	r2, =READY
	cmp	r1, r2
	bne	9f
	add	r1, r1, #1
	str	r1, [r4]
	mov	r8, r0
	ands	r1, r8, #0xFF
	andne	r1, r1, #0x7F
	strbne	r1, [r4, #aReverb]
	ands	r1, r8, #0xF00
	beq	1f
	lsr	r1, r1, #8
	strb	r1, [r4, #aVoices]
	add	r1, r4, #aVoice
	mov	r2, #12
	mov	r3, #0
2:	strb	r3, [r1], #0x40
	subs	r2, r2, #1
	bgt	2b
1:	ands	r1, r8, #0xF000
	lsrne	r1, r1, #12
	strbne	r1, [r4, #aVolume]
	ands	r1, r8, #0xB00000
	beq	1f
	and	r1, r1, #0x300000
	ldrb	r2, [r5, #0x89]
	and	r2, r2, #0x3F
	orr	r2, r2, r1, lsr #14
	strb	r2, [r5, #0x89]
1:	ands	r6, r8, #0xF0000
	beq	1f
	bl	stopCopies
	lsr	r0, r6, #16
	bl	setRate
1:	ldr	r0, =READY
	str	r0, [r4]
9:	ldmfd	sp!, {r4-r8, lr}
	bx	lr

@ stopCopies also empties the buffers.
stopCopies:
	stmfd	sp!, {lr}
	bl	quiet
	add	r1, r4, #aBuffer
	mov	r2, #HALF * 2
	mov	r3, #0
	strb	r3, [r4, #aCount]
1:	str	r3, [r1], #4
	subs	r2, r2, #4
	bgt	1b
	ldmfd	sp!, {lr}
	bx	lr

soundOff:
	stmfd	sp!, {r4, r5, lr}
	mov	r5, #0x04000000
	ldr	r4, [r5, #-16]
	ldr	r1, [r4]
	ldr	r2, =READY
	sub	r3, r1, r2
	cmp	r3, #1
	bhi	9f
	bl	stopCopies
9:	ldmfd	sp!, {r4, r5, lr}
	bx	lr

soundOn:
	mov	r3, #0x04000000
	ldr	r3, [r3, #-16]
	b	startCopies

@ soundClear silences every voice.
soundClear:
	stmfd	sp!, {r4, r5, lr}
	mov	r5, #0x04000000
	ldr	r4, [r5, #-16]
	ldr	r1, [r4]
	ldr	r2, =READY
	cmp	r1, r2
	bne	9f
	add	r1, r1, #1
	str	r1, [r4]
	add	r1, r4, #aVoice
	mov	r2, #12
	mov	r3, #0
2:	strb	r3, [r1], #0x40
	subs	r2, r2, #1
	bgt	2b
	ldr	r5, [r4, #0x1C]		@ and the other four, if there are any
	cmp	r5, #0
	beq	8f
	mov	r12, #1
3:	stmfd	sp!, {r4, r5, r12, lr}
	and	r0, r12, #0xFF
	ldr	r1, [r4, #aOff]
	mov	lr, pc
	bx	r1
	ldmfd	sp!, {r4, r5, r12, lr}
	mov	r0, #0
	strb	r0, [r5], #0x40
	add	r12, r12, #1
	cmp	r12, #4
	ble	3b
8:	ldr	r1, =READY
	str	r1, [r4]
9:	ldmfd	sp!, {r4, r5, lr}
	bx	lr

@ soundVSync, at each picture, begins the buffers again when they have run out.
soundVSync:
	mov	r3, #0x04000000
	ldr	r0, [r3, #-16]
	ldr	r1, [r0]
	ldr	r2, =READY
	sub	r1, r1, r2
	cmp	r1, #1
	bxhi	lr
	ldrb	r1, [r0, #aCount]
	sub	r1, r1, #1
	strb	r1, [r0, #aCount]
	lsls	r1, r1, #24
	bxgt	lr
	ldrb	r1, [r0, #aPeriod]
	strb	r1, [r0, #aCount]
	mov	r12, lr
	bl	quiet
	mov	r0, #0xB600
	strh	r0, [r3, #0xC6]
	strh	r0, [r3, #0xD2]
	bx	r12
	.ltorg

@ soundMain mixes the next picture's worth.
soundMain:
	mov	r3, #0x04000000
	ldr	r0, [r3, #-16]
	ldr	r1, [r0]
	ldr	r2, =READY
	cmp	r1, r2
	bxne	lr
	add	r1, r1, #1
	str	r1, [r0]
	stmfd	sp!, {r4-r11, lr}
	mov	r4, r0
	ldr	r1, [r4, #aFunc]
	cmp	r1, #0
	ldrne	r0, [r4, #aFuncArg]
	movne	lr, pc
	bxne	r1
	ldr	r1, [r4, #aFunc2]
	mov	lr, pc
	bx	r1
	ldr	r8, [r4, #aSamples]
	add	r5, r4, #aBuffer
	ldrb	r1, [r4, #aCount]
	subs	r1, r1, #1
	ldrbgt	r2, [r4, #aPeriod]
	subgt	r2, r2, r1
	mulgt	r2, r8, r2
	addgt	r5, r5, r2		@ where it goes
	ldr	r6, =HALF
	ldrb	r3, [r4, #aReverb]
	cmp	r3, #0
	beq	2f
	ldrb	r1, [r4, #aCount]	@ an echo of what is there and in the next
	cmp	r1, #2
	addne	r7, r5, r8
	addeq	r7, r4, #aBuffer
	mov	r9, r5
	mov	r10, r8
1:	ldrsb	r0, [r7, r6]
	ldrsb	r1, [r7], #1
	ldrsb	r2, [r9, r6]
	add	r1, r1, r0
	ldrsb	r0, [r9]
	add	r1, r1, r2
	add	r1, r1, r0
	mul	r0, r1, r3
	movs	r0, r0, asr #9
	addmi	r0, r0, #1
	strb	r0, [r9, r6]
	strb	r0, [r9], #1
	subs	r10, r10, #1
	bne	1b
	b	3f
2:	mov	r0, #0
	mov	r9, r5
	mov	r10, r8
1:	str	r0, [r9, r6]
	str	r0, [r9], #4
	subs	r10, r10, #4
	bgt	1b
3:
	ldrb	r12, [r4, #aVoices]
	add	r11, r4, #aVoice
voice:
	ldrb	r6, [r11, #vState]
	tst	r6, #0xC7
	beq	nextVoice
	ldr	r3, [r11, #vSample]
	ldrb	r0, [r11, #vLevel]
	tst	r6, #0x80
	beq	2f
	tst	r6, #0x40
	bne	silent
	mov	r6, #3			@ it begins
	add	r1, r3, #16
	str	r1, [r11, #vAt]
	ldr	r1, [r3, #12]
	str	r1, [r11, #vLeftOver]
	mov	r0, #0
	str	r0, [r11, #vPart]
	ldrb	r1, [r3, #3]
	tst	r1, #0xC0
	orrne	r6, r6, #0x10
	b	rising
2:	tst	r6, #4
	beq	3f
	ldrb	r1, [r11, #vEchoLeft]
	subs	r1, r1, #1
	strb	r1, [r11, #vEchoLeft]
	bhi	shaped
silent:
	mov	r0, #0
	strb	r0, [r11, #vState]
	b	nextVoice
3:	tst	r6, #0x40
	beq	4f
	ldrb	r1, [r11, #vRelease]
	mul	r0, r1, r0
	lsr	r0, r0, #8
	ldrb	r1, [r11, #vEcho]
	cmp	r0, r1
	bhi	shaped
echo:
	ldrb	r0, [r11, #vEcho]
	cmp	r0, #0
	beq	silent
	orr	r6, r6, #4
	b	shaped
4:	and	r1, r6, #3
	cmp	r1, #2
	bne	5f
	ldrb	r1, [r11, #vDecay]
	mul	r0, r1, r0
	lsr	r0, r0, #8
	ldrb	r1, [r11, #vSustain]
	cmp	r0, r1
	bhi	shaped
	movs	r0, r1
	beq	echo
	sub	r6, r6, #1
	b	shaped
5:	cmp	r1, #3
	bne	shaped
rising:
	ldrb	r1, [r11, #vAttack]
	add	r0, r0, r1
	cmp	r0, #255
	movhs	r0, #255
	subhs	r6, r6, #1
shaped:
	strb	r6, [r11, #vState]
	strb	r0, [r11, #vLevel]
	ldrb	r1, [r4, #aVolume]
	add	r1, r1, #1
	mul	r2, r1, r0
	lsr	r0, r2, #4
	ldrb	r1, [r11, #vRight]
	mul	r2, r1, r0
	lsr	r9, r2, #8
	strb	r9, [r11, #vOutRight]
	ldrb	r1, [r11, #vLeft]
	mul	r2, r1, r0
	lsr	r10, r2, #8
	strb	r10, [r11, #vOutLeft]

	@ mixing: r5 the buffer, r8 how many, r9 and r10 the volumes, r7 the
	@ sample's place, r2 what is left of it, r1 the part between, r6 the step
	mov	r0, #0
	ands	r6, r6, #0x10
	ldrne	r0, [r3, #12]
	ldrne	r1, [r3, #8]
	subne	r0, r0, r1		@ how long the part is that goes round
	addne	r6, r3, #16
	addne	r6, r6, r1		@ and where it begins
	stmfd	sp!, {r0, r4, r5, r6, r11, r12}
	ldr	r2, [r11, #vLeftOver]
	ldr	r7, [r11, #vAt]
	ldrb	r0, [r11, #vKind]
	tst	r0, #8
	bne	fixed
	ldr	r1, [r11, #vPart]	@ in steps of 1 / aHertz
	ldr	r6, [r11, #vRate]
	ldr	lr, [r4, #aHertz]
	ldr	r4, [r4, #aStep]
	str	r4, [sp, #4]
	ldrsb	r3, [r7]		@ this sample, and how far to the next
	ldrsb	r12, [r7, #1]
	sub	r12, r12, r3
	mul	r4, r12, r4
1:	cmp	r1, lr
	bhs	2f
	mul	r0, r1, r4
	add	r0, r3, r0, asr #23
	mul	r11, r0, r9
	ldrsb	r12, [r5]
	add	r12, r12, r11, asr #8
	mul	r11, r0, r10
	ldr	r0, =HALF
	strb	r12, [r5]
	ldrsb	r12, [r5, r0]
	add	r12, r12, r11, asr #8
	strb	r12, [r5, r0]
	add	r5, r5, #1
	add	r1, r1, r6
	subs	r8, r8, #1
	bgt	1b
	ldmfd	sp!, {r0, r3, r5, r6, r11, r12}
	str	r1, [r11, #vPart]
	b	8f
2:	sub	r1, r1, lr
	add	r7, r7, #1
	subs	r2, r2, #1
	bne	3f
	ldr	r2, [sp]		@ past its end: round, or over
	cmp	r2, #0
	beq	7f
	ldr	r7, [sp, #12]
3:	cmp	r1, lr
	bhs	2b
	ldrsb	r3, [r7]
	ldrsb	r12, [r7, #1]
	sub	r12, r12, r3
	ldr	r0, [sp, #4]
	mul	r4, r12, r0
	b	1b
7:	ldmfd	sp!, {r0, r3, r5, r6, r11, r12}
	mov	r1, #0
	strb	r1, [r11, #vState]
	b	nextVoice

fixed:	@ a sample for a sample
	ldr	r3, =HALF
1:	ldrsb	r0, [r7], #1
	mul	r11, r0, r9
	ldrsb	r12, [r5]
	add	r12, r12, r11, asr #8
	strb	r12, [r5]
	mul	r11, r0, r10
	ldrsb	r12, [r5, r3]
	add	r12, r12, r11, asr #8
	strb	r12, [r5, r3]
	add	r5, r5, #1
	subs	r2, r2, #1
	bgt	2f
	ldr	r2, [sp]
	cmp	r2, #0
	beq	7b
	ldr	r7, [sp, #12]
2:	subs	r8, r8, #1
	bgt	1b
	ldmfd	sp!, {r0, r3, r5, r6, r11, r12}
8:	str	r2, [r11, #vLeftOver]
	str	r7, [r11, #vAt]
nextVoice:
	mov	r4, #0x04000000
	ldr	r4, [r4, #-16]
	ldr	r8, [r4, #aSamples]
	add	r11, r11, #0x40
	subs	r12, r12, #1
	bgt	voice
	ldr	r0, =READY
	str	r0, [r4]
	ldmfd	sp!, {r4-r11, lr}
	bx	lr
	.ltorg

@ there is nobody at the other end of the cable
multiBoot:
	mov	r0, #1
	bx	lr
	.ltorg
