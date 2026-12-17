//go:build amd64 && (linux || windows)

package arm

import (
	"encoding/binary"
	"testing"
)

// mmuMachine is a CPU with its RAM at 0x80000000 and the MMU on: virtual
// 0x00000000-0x001FFFFF are the first two MB of RAM, and 0x40000000 shows
// the first MB again. It runs in user mode from 0x1000.
func mmuMachine(t *testing.T, jit, check bool, insns []uint32, fn []uint32) *CPU {
	ram := make([]byte, 4<<20)
	c := New(ram, 0x80000000, nil)
	c.Reset()
	const tt = 0x300000 // the page table's RAM offset
	sect := func(va, pa uint32) {
		binary.LittleEndian.PutUint32(ram[tt+(va>>20)*4:], pa&0xfff00000|3<<10|2)
	}
	sect(0x00000000, 0x80000000)
	sect(0x00100000, 0x80100000)
	sect(0x40000000, 0x80000000)
	for i, w := range insns {
		binary.LittleEndian.PutUint32(ram[0x1000+4*i:], w)
	}
	for i, w := range fn {
		binary.LittleEndian.PutUint32(ram[0x2000+4*i:], w)
	}
	for i := 0; i < 64; i++ {
		binary.LittleEndian.PutUint32(ram[0x104000+4*i:], uint32(i*i*3+11))
	}
	c.TTBR0 = 0x80000000 + tt
	c.DACR = 1
	c.SCTLR |= 1
	c.mmuOn = true
	c.FlushTLB()
	c.SetCPSR(ModeUSR, 0x1f)
	if jit {
		if !c.EnableJITMMU() {
			t.Skip("no translator here")
		}
		if check {
			c.JITVerify(func(s string) { t.Error(s) })
		}
	}
	c.R[13] = 0x00180000
	c.Enter(0x1000)
	c.OnUndef = func(c *CPU, pc, insn uint32) bool { t.Fatalf("undefined %08x at %#x", insn, pc); return true }
	return c
}

// TestJITMMU: loads, stores, LDM/STM, LDRD/STRD, calls to another page and
// code reached through a second mapping, translated with the MMU on, give
// what the interpreter gives.
func TestJITMMU(t *testing.T) {
	prog := []uint32{
		0xe3a00000, // 1000 mov r0, #0
		0xe3a01941, // 1004 mov r1, #0x104000
		0xe3a06951, // 1008 mov r6, #0x144000 (stores)
		0xe3a02040, // 100c mov r2, #64
		0xe92d4030, // 1010 push {r4, r5, lr}
		0xe4913004, // 1014 ldr r3, [r1], #4
		0xe0800003, // 1018 add r0, r0, r3
		0xe4860004, // 101c str r0, [r6], #4
		0xeb000375, // 1020 bl 1dfc -> a stub that goes to 0x2000
		0xe2522001, // 1024 subs r2, r2, #1
		0x1afffff9, // 1028 bne 1014
		0xe8bd4030, // 102c pop {r4, r5, lr}
		0xe1c640d0, // 1030 ldrd r4, r5, [r6]  (zeros: past the stores)
		0xe14600f8, // 1034 strd r0, r1, [r6, #-8]
		0xe3a0a101, // 1038 mov r10, #0x40000000
		0xe28aaa03, // 103c add r10, r10, #0x3000
		0xe12fff3a, // 1040 blx r10: the code at 0x3000 through the second mapping
		0xeafffffe, // 1044 b .
	}
	fn := []uint32{
		0xe0855000, // 2000 add r5, r5, r0
		0xe1a04225, // 2004 mov r4, r5, lsr #4
		0xe12fff1e, // 2008 bx lr
	}
	setup := func(c *CPU) {
		// 0x1dfc: b 0x2000 (a jump across the page); 0x3000: a function
		binary.LittleEndian.PutUint32(c.Ram[0x1dfc:], 0xea00007f)
		binary.LittleEndian.PutUint32(c.Ram[0x3000:], 0xe2800007) // add r0, r0, #7
		binary.LittleEndian.PutUint32(c.Ram[0x3004:], 0xe12fff1e) // bx lr
	}
	ref := mmuMachine(t, false, false, prog, fn)
	setup(ref)
	ref.Run(20000)
	if binary.LittleEndian.Uint32(ref.Ram[0x144000:]) == 0 || ref.R[15] != 0x1044 {
		t.Fatalf("the program did not run as meant: r %x", ref.R)
	}
	for _, check := range []bool{true, false} {
		c := mmuMachine(t, true, check, prog, fn)
		setup(c)
		c.Run(20000)
		if c.jit.stats.blocks == 0 {
			t.Fatal("nothing was translated")
		}
		if c.R != ref.R {
			t.Errorf("check %v: registers %x, want %x", check, c.R, ref.R)
		}
		if string(c.Ram[0x144000:0x144200]) != string(ref.Ram[0x144000:0x144200]) {
			t.Errorf("check %v: the stores differ", check)
		}
		t.Log(c.JITStats())
	}
}

// TestJITMMUCodeWritten: a store over translated code (in another page, as
// a loader would write it) makes the new code run.
func TestJITMMUCodeWritten(t *testing.T) {
	prog := []uint32{
		0xe3a02020, // 1000 mov r2, #32
		0xe3a07000, // 1004 mov r7, #0
		0xe3a05000, // 1008 mov r5, #0
		0xeb0003fb, // 100c bl 2000
		0xe0877000, // 1010 add r7, r7, r0
		0xe3520010, // 1014 cmp r2, #16
		0x03a03a02, // 1018 moveq r3, #0x2000
		0x059f4014, // 101c ldreq r4, [pc, #20] (the new instruction)
		0x05834000, // 1020 streq r4, [r3]
		0xe2522001, // 1024 subs r2, r2, #1
		0x1afffff7, // 1028 bne 1008... (back to the call)
		0xeafffffe, // 102c b .
		0xe1a00000, // 1030 nop
		0xe1a00000, // 1034 nop
		0xe3a00002, // 1038 mov r0, #2: the instruction written
	}
	prog[10] = 0x1afffff6 // bne 1008
	fn := []uint32{
		0xe3a00001, // 2000 mov r0, #1
		0xe12fff1e, // 2004 bx lr
	}
	ref := mmuMachine(t, false, false, prog, fn)
	ref.Run(5000)
	c := mmuMachine(t, true, false, prog, fn)
	c.Run(5000)
	if ref.R[7] != 17*1+15*2 {
		t.Fatalf("the interpreter's sum is %d", ref.R[7])
	}
	if c.jit.stats.blocks == 0 {
		t.Fatal("nothing was translated")
	}
	if c.R[7] != ref.R[7] {
		t.Errorf("translated: sum %d, want %d (%s)", c.R[7], ref.R[7], c.JITStats())
	}
}

// TestJITMMUExclusive: an atomic add loop (LDREX/STREX) with the MMU on.
func TestJITMMUExclusive(t *testing.T) {
	prog := []uint32{
		0xe3a06951, // 1000 mov r6, #0x144000
		0xe3a02064, // 1004 mov r2, #100
		0xe1963f9f, // 1008 ldrex r3, [r6]
		0xe2833003, // 100c add r3, r3, #3
		0xe1864f93, // 1010 strex r4, r3, [r6]
		0xe3540000, // 1014 cmp r4, #0
		0x1afffffa, // 1018 bne 1008
		0xe2522001, // 101c subs r2, r2, #1
		0x1afffff8, // 1020 bne 1008
		0xeafffffe, // 1024 b .
	}
	for _, check := range []bool{true, false} {
		ref := mmuMachine(t, false, false, prog, nil)
		ref.Run(5000)
		c := mmuMachine(t, true, check, prog, nil)
		c.Run(5000)
		got := binary.LittleEndian.Uint32(c.Ram[0x144000:])
		if want := binary.LittleEndian.Uint32(ref.Ram[0x144000:]); got != want || want != 300 {
			t.Errorf("check %v: %d, want %d (300)", check, got, want)
		}
		if c.jit.Bailed != nil && (c.jit.Bailed[0x01900f90] != 0 || c.jit.Bailed[0x01800f90] != 0) {
			t.Errorf("not translated: %v", c.jit.Bailed)
		}
	}
}

// TestJITMMUVFPMultiple: VLDM/VSTM with write-back and VPUSH/VPOP.
func TestJITMMUVFPMultiple(t *testing.T) {
	prog := []uint32{
		0xe3a06951, // 1000 mov r6, #0x144000
		0xe3a01941, // 1004 mov r1, #0x104000
		0xe3a02014, // 1008 mov r2, #20
		0xecb10b08, // 100c vldmia r1!, {d0-d3}
		0xed2d0b08, // 1010 vpush {d0-d3}
		0xecbd4b08, // 1014 vpop {d4-d7}
		0xeca64b08, // 1018 vstmia r6!, {d4-d7}
		0xe2522001, // 101c subs r2, r2, #1
		0x1afffff9, // 1020 bne 100c
		0xeafffffe, // 1024 b .
	}
	for _, check := range []bool{true, false} {
		ref := mmuMachine(t, false, false, prog, nil)
		ref.CPACR, ref.FPEXC = 0xf00000, 1<<30
		ref.Run(2000)
		c := mmuMachine(t, true, check, prog, nil)
		c.CPACR, c.FPEXC = 0xf00000, 1<<30
		c.Run(2000)
		if string(ref.Ram[0x144000:0x144000+640]) != string(ref.Ram[0x104000:0x104000+640]) || ref.R[15] != 0x1024 {
			t.Fatalf("the program did not run as meant: r %x", ref.R)
		}
		if string(c.Ram[0x144000:0x144000+640]) != string(ref.Ram[0x144000:0x144000+640]) || c.R != ref.R {
			t.Errorf("check %v: r %x, want %x", check, c.R, ref.R)
		}
		if check && len(c.jit.Bailed) != 0 {
			t.Errorf("not translated: %v", c.jit.Bailed)
		}
	}
}

// TestJITMMUUserAccess: STRT from a privileged mode checks the page as user
// mode would: allowed where users may write, a data abort where they may
// not (section 1 made privileged-only).
func TestJITMMUUserAccess(t *testing.T) {
	prog := []uint32{
		0xe3a06951, // 1000 mov r6, #0x144000 (privileged only)
		0xe3a02014, // 1004 mov r2, #20
		0xe3a01805, // 1008 mov r1, #0x50000 (users may write)
		0xe4a12004, // 100c strt r2, [r1], #4
		0xe2522001, // 1010 subs r2, r2, #1
		0x1afffffc, // 1014 bne 100c
		0xe4a62000, // 1018 strt r2, [r6]: a data abort
		0xeafffffe, // 101c b .
	}
	run := func(jit, check bool) *CPU {
		c := mmuMachine(t, jit, check, prog, nil)
		binary.LittleEndian.PutUint32(c.Ram[0x300000+4:], 0x80100000|1<<10|2)
		binary.LittleEndian.PutUint32(c.Ram[0x10:], 0xeafffffe) // the data abort vector: b .
		c.FlushTLB()
		c.SetCPSR(ModeSVC, 0x1f)
		c.Run(3000)
		return c
	}
	ref := run(false, false)
	if ref.R[15] != 0x10 || ref.Mode != ModeABT || binary.LittleEndian.Uint32(ref.Ram[0x50000:]) != 20 {
		t.Fatalf("the program did not run as meant: r %x mode %x", ref.R, ref.Mode)
	}
	for _, check := range []bool{true, false} {
		c := run(true, check)
		if c.R != ref.R || c.Mode != ref.Mode || string(c.Ram[0x50000:0x50050]) != string(ref.Ram[0x50000:0x50050]) {
			t.Errorf("check %v: r %x mode %x, want %x %x", check, c.R, c.Mode, ref.R, ref.Mode)
		}
		if check && (c.jit.stats.blocks == 0 || c.jit.Bailed[0x04a00000] != 0) {
			t.Errorf("STRT not translated: %v", c.jit.Bailed)
		}
	}
}

// TestJITMMUKernelForms: in a privileged mode, CPSID, CPSIE, MRS and MSR
// of SVC's SPSR, and SCTLR writes that change only the alignment check are
// translated, and give what the
// interpreter gives; in user mode they do nothing.
func TestJITMMUKernelForms(t *testing.T) {
	prog := []uint32{
		0xee114f10, // 1000 mrc p15, 0, r4, c1, c0, 0
		0xe3845002, // 1004 orr r5, r4, #2 (the alignment check on)
		0xf10c0080, // 1008 cpsid i
		0xee015f10, // 100c mcr p15, 0, r5, c1, c0, 0
		0xe2800001, // 1010 add r0, r0, #1
		0xee014f10, // 1014 mcr p15, 0, r4, c1, c0, 0 (and off)
		0xf1080080, // 1018 cpsie i
		0xe14f6000, // 101c mrs r6, spsr
		0xe2866001, // 1020 add r6, r6, #1
		0xe16ff006, // 1024 msr spsr_fsxc, r6
		0xe3500064, // 1028 cmp r0, #100
		0xbafffff5, // 102c blt 1008
		0xeafffffe, // 1030 b .
	}
	for _, mode := range []uint32{ModeSVC, ModeUSR} {
		run := func(jit, check bool) *CPU {
			c := mmuMachine(t, jit, check, prog, nil)
			c.SetCPSR(mode, 0x1f)
			c.I = mode == ModeUSR // (user mode: CPSIE must leave it set)
			if mode == ModeUSR {
				// no MRC/MCR or SPSR in user mode: only CPSID, CPSIE and the count
				for _, a := range []uint32{0x1000, 0x1004, 0x100c, 0x1014, 0x101c, 0x1024} {
					binary.LittleEndian.PutUint32(c.Ram[a:], 0xe1a00000) // nop
				}
			}
			c.Run(5000)
			return c
		}
		ref := run(false, false)
		if mode == ModeSVC && ref.SPSR() != 100 {
			t.Fatalf("SPSR %x at the end", ref.SPSR())
		}
		if ref.I != (mode == ModeUSR) {
			t.Fatalf("mode %x: I %v at the end", mode, ref.I)
		}
		if ref.R[0] != 100 || ref.R[15] != 0x1030 {
			t.Fatalf("mode %x: the program did not run as meant: r %x", mode, ref.R)
		}
		for _, check := range []bool{true, false} {
			c := run(true, check)
			if c.R != ref.R || c.I != ref.I || c.SCTLR != ref.SCTLR || c.SPSR() != ref.SPSR() {
				t.Errorf("mode %x check %v: r %x I %v sctlr %x spsr %x, want r %x I %v sctlr %x spsr %x", mode, check, c.R, c.I, c.SCTLR, c.SPSR(), ref.R, ref.I, ref.SCTLR, ref.SPSR())
			}
			if mode == ModeSVC && c.jit.stats.none > 3 {
				t.Errorf("mode %x check %v: %d instructions left to the interpreter (%s)", mode, check, c.jit.stats.none, c.JITStats())
			}
		}
	}
}

// An SCTLR write that changes more than the alignment check (here the
// high vectors, bit 13) leaves for the interpreter, with the same result.
func TestJITMMUSCTLROtherBits(t *testing.T) {
	prog := []uint32{
		0xee114f10, // 1000 mrc p15, 0, r4, c1, c0, 0
		0xe3845a02, // 1004 orr r5, r4, #0x2000
		0xee015f10, // 1008 mcr p15, 0, r5, c1, c0, 0
		0xe2800001, // 100c add r0, r0, #1
		0xee014f10, // 1010 mcr p15, 0, r4, c1, c0, 0
		0xe3500032, // 1014 cmp r0, #50
		0xbafffffa, // 1018 blt 1008
		0xeafffffe, // 101c b .
	}
	run := func(jit, check bool) *CPU {
		c := mmuMachine(t, jit, check, prog, nil)
		c.SetCPSR(ModeSVC, 0x1f)
		c.Run(3000)
		return c
	}
	ref := run(false, false)
	if ref.R[0] != 50 || ref.R[15] != 0x101c {
		t.Fatalf("the program did not run as meant: r %x", ref.R)
	}
	for _, check := range []bool{true, false} {
		c := run(true, check)
		if c.R != ref.R || c.SCTLR != ref.SCTLR {
			t.Errorf("check %v: r %x sctlr %x, want r %x sctlr %x", check, c.R, c.SCTLR, ref.R, ref.SCTLR)
		}
	}
}

// TestJITMMUUserBank: STM and LDM with ^ in SVC mode move the user's SP
// and LR (banked) and its R8-R12 (its own), as the Linux kernel does on
// each system call; translated, they give what the interpreter gives,
// with and without the checker.
func TestJITMMUUserBank(t *testing.T) {
	prog := []uint32{
		0xe9486000, // 1000 stmdb r8, {sp, lr}^
		0xe918000c, // 1004 ldmdb r8, {r2, r3}
		0xe2822001, // 1008 add r2, r2, #1
		0xe2833002, // 100c add r3, r3, #2
		0xe908000c, // 1010 stmdb r8, {r2, r3}
		0xe9586000, // 1014 ldmdb r8, {sp, lr}^
		0xe2800001, // 1018 add r0, r0, #1
		0xe3500032, // 101c cmp r0, #50
		0xbafffff6, // 1020 blt 1000
		0xeafffffe, // 1024 b .
	}
	run := func(jit, check bool) *CPU {
		c := mmuMachine(t, jit, check, prog, nil)
		c.SetCPSR(ModeSVC, 0x1f)
		c.R[13], c.R[14] = 0x00180000, 0x2000 // SVC's own
		c.bankSP[0], c.bankLR[0] = 0x1234, 0x5678
		c.R[8] = 0x00170000
		c.Run(5000)
		return c
	}
	ref := run(false, false)
	if ref.R[0] != 50 || ref.R[15] != 0x1024 || ref.bankSP[0] != 0x1234+50 || ref.bankLR[0] != 0x5678+100 || ref.R[13] != 0x00180000 || ref.R[14] != 0x2000 {
		t.Fatalf("the program did not run as meant: r %x user sp %x lr %x", ref.R, ref.bankSP[0], ref.bankLR[0])
	}
	for _, check := range []bool{true, false} {
		c := run(true, check)
		if c.R != ref.R || c.bankSP != ref.bankSP || c.bankLR != ref.bankLR {
			t.Errorf("check %v: r %x user sp %x lr %x, want r %x user sp %x lr %x", check, c.R, c.bankSP[0], c.bankLR[0], ref.R, ref.bankSP[0], ref.bankLR[0])
		}
		if c.jit.stats.none > 0 {
			t.Errorf("check %v: %d instructions left to the interpreter (%s)", check, c.jit.stats.none, c.JITStats())
		}
	}
}
