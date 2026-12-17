//go:build amd64 && (linux || windows)

package arm

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
	"time"
)

// jitProgram runs ARM code with the translator checking itself against
// the interpreter, and returns the CPU.
func jitProgram(t *testing.T, check bool, steps int, setup func(c *CPU), insns ...uint32) *CPU {
	ram := make([]byte, 2<<20)
	c := New(ram, 0, nil)
	c.Reset()
	c.SetCPSR(ModeUSR, 0x1f)
	for i, w := range insns {
		binary.LittleEndian.PutUint32(ram[0x1000+4*i:], w)
	}
	if !c.EnableJIT() {
		t.Skip("no translator here")
	}
	if check {
		c.JITVerify(func(s string) { t.Error(s) })
	}
	if setup != nil {
		setup(c)
	}
	c.Enter(0x1000)
	c.OnUndef = func(c *CPU, pc, insn uint32) bool { t.Fatalf("undefined %08x at %#x", insn, pc); return true }
	c.Run(steps)
	return c
}

func TestJITLoop(t *testing.T) {
	for _, check := range []bool{true, false} { // checked block by block; and linked, as it runs
		testJITLoop(t, check)
	}
}

func testJITLoop(t *testing.T, check bool) {
	// sum the words of a table, with pushes, flags and a call
	c := jitProgram(t, check, 200000, func(c *CPU) {
		c.R[13] = 0x80000
		for i := 0; i < 100; i++ {
			binary.LittleEndian.PutUint32(c.Ram[0x4000+4*i:], uint32(i*i+7))
		}
	},
		0xe3a00000, // 1000 mov r0, #0
		0xe3a01901, // 1004 mov r1, #0x4000
		0xe3a02064, // 1008 mov r2, #100
		0xe92d4030, // 100c push {r4, r5, lr}
		0xe4913004, // 1010 ldr r3, [r1], #4
		0xe0800003, // 1014 add r0, r0, r3
		0xe0204423, // 1018 eor r4, r0, r3, lsr #8
		0xe1b05084, // 101c movs r5, r4, lsl #1
		0x22800001, // 1020 addcs r0, r0, #1
		0xeb000003, // 1024 bl 1038
		0xe2522001, // 1028 subs r2, r2, #1
		0x1afffff7, // 102c bne 1010
		0xe8bd4030, // 1030 pop {r4, r5, lr}
		0xeafffffe, // 1034 b .
		0xe0050095, // 1038 mul r5, r5, r0
		0xe7e74255, // 103c ubfx r4, r5, #4, #8
		0xe0800004, // 1040 add r0, r0, r4
		0xe12fff1e, // 1044 bx lr
	)
	if c.jit.stats.blocks == 0 {
		t.Fatal("nothing was translated")
	}
	// the same with the interpreter alone
	ram := make([]byte, 2<<20)
	copy(ram, c.Ram[:0x2000])
	ref := New(ram, 0, nil)
	ref.Reset()
	ref.SetCPSR(ModeUSR, 0x1f)
	ref.R[13] = 0x80000
	for i := 0; i < 100; i++ {
		binary.LittleEndian.PutUint32(ram[0x4000+4*i:], uint32(i*i+7))
	}
	ref.Enter(0x1000)
	ref.Run(200000)
	if c.R != ref.R && check {
		t.Errorf("registers %x, want %x", c.R, ref.R)
	}
	if r, w := c.R, ref.R; !check && (r[0] != w[0] || r[13] != w[13] || r[2] != 0) {
		// (linked blocks overrun the budget by a block: the spin at the
		// end may stop an instruction apart)
		t.Errorf("linked: registers %x, want %x", c.R, ref.R)
	}
	t.Log(c.JITStats())
}

// TestJITForms runs single instructions in a loop, translated and checked
// against the interpreter, and makes sure the translator took each one.
func TestJITForms(t *testing.T) {
	forms := []uint32{
		0xe6ef0071, // uxtb r0, r1
		0xe6ef0c71, // uxtb r0, r1, ror #24
		0xe6cf0071, // uxtb16 r0, r1
		0xe6cf0471, // uxtb16 r0, r1, ror #8
		0xe6e20471, // uxtab r0, r2, r1, ror #8
		0xe6f20071, // uxtah r0, r2, r1
		0xe6a20871, // sxtab r0, r2, r1, ror #16
		0xe6b20071, // sxtah r0, r2, r1
		0xe6bf0f31, // rev r0, r1
		0xe6bf0fb1, // rev16 r0, r1
		0xe6e80011, // usat r0, #8, r1
		0xe6e80251, // usat r0, #8, r1, asr #4
		0xe6ef0113, // usat r0, #15, r3, lsl #2
		0xe6a70011, // ssat r0, #8, r1
		0xe6af0353, // ssat r0, #16, r3, asr #6
		0xe1002183, // smlabb r0, r3, r1, r2
		0xe10021e3, // smlatt r0, r3, r1, r2
		0xe10021c3, // smlabt
		0xe1600183, // smulbb r0, r3, r1
		0xe16001a3, // smultb
		0xe12001a3, // smulwb r0, r3, r1
		0xe12001e3, // smulwt
		0xe1202183, // smlawb r0, r3, r1, r2
		0xe1402183, // smlalbb r2, r0, r3, r1
		0xe0a02193, // umlal r2, r0, r3, r1
		0xe0e02193, // smlal r2, r0, r3, r1
		0xe1b84f9f, // ldrexd r4, r5, [r8]
		0xe1a80f94, // strexd r0, r4, r5, [r8]
		0xe320f000, // nop
		0xf57ff01f, // clrex
		0xe1110612, // tst r1, r2, lsl r6
		0xe1b00612, // movs r0, r2, lsl r6
		0xe0110612, // ands r0, r1, r2, lsl r6
		0xe1b00632, // movs r0, r2, lsr r6
		0xe1b00652, // movs r0, r2, asr r6
		0xe1b00672, // movs r0, r2, ror r6
		0xe0110672, // ands r0, r1, r2, ror r6
		0xe1b02632, // movs r2, r2, lsr r6
		0xee211b90, // vmov.32 d17[1], r1
		0xee310b90, // vmov.32 r0, d17[1]
		0xee011b10, // vmov.32 d1[0], r1
		0xee110b10, // vmov.32 r0, d1[0]
		0xeea01b90, // vdup.32 q8, r1
		0xee821b30, // vdup.16 d2, r1
		0xeee21b10, // vdup.8 q1, r1
		0xf4280a8f, // vld1.32 {d0, d1}, [r8]
		0xf4281a8d, // vld1.32 {d1, d2}, [r8]!
		0xf428378f, // vld1.32 {d3}, [r8]
		0xf4280689, // vld1.32 {d0-d2}, [r8], r9
		0xf428028f, // vld1.32 {d0-d3}, [r8]
		0xf428128f, // vld1.32 {d1-d4}, [r8]
		0xf4080a8f, // vst1.32 {d0, d1}, [r8]
		0xf4081a8d, // vst1.32 {d1, d2}, [r8]!
		0xf408378f, // vst1.32 {d3}, [r8]
		0xf408128f, // vst1.32 {d1-d4}, [r8]
		0xf4080689, // vst1.32 {d0-d2}, [r8], r9
		0xf2020154, // vand q0, q1, q2
		0xf2120154, // vbic q0, q1, q2
		0xf2220154, // vorr q0, q1, q2
		0xf2320154, // vorn q0, q1, q2
		0xf3020154, // veor q0, q1, q2
		0xf2010112, // vand d0, d1, d2
		0xf2310112, // vorn d0, d1, d2
		0xf2110112, // vbic d0, d1, d2
		0xf3010112, // veor d0, d1, d2
		0xf2220152, // vmov q0, q1
		0xf2211111, // vmov d1, d1
		0xf4a81caf, // vld1.32 {d1[], d2[]}, [r8]
		0xf2810011, // vmov.i32 d0, #1
		0xf2800131, // vbic.i32 d0, #1
		0xf4a80c8f, // vld1.32 {d0[]}, [r8]
		0xf4a82c6f, // vld1.16 {d2[], d3[]}, [r8]
		0xf4a84c0d, // vld1.8 {d4[]}, [r8]!
		0xf4a8088f, // vld1.32 {d0[1]}, [r8]
		0xf4a8048f, // vld1.16 {d0[2]}, [r8]
		0xf4a800af, // vld1.8 {d0[5]}, [r8]
		0xf4a80809, // vld1.32 {d0[0]}, [r8], r9
		0xf488188f, // vst1.32 {d1[1]}, [r8]
		0xf488248f, // vst1.16 {d2[2]}, [r8]
		0xf48830af, // vst1.8 {d3[5]}, [r8]
		0xf488180d, // vst1.32 {d1[0]}, [r8]!
		0xf2b20844, // vext.8 q0, q1, q2, #8
		0xf2b20c44, // #12
		0xf2b20444, // #4
		0xf2b20044, // #0
		0xf2b10402, // vext.8 d0, d1, d2, #4
		0xf2b10002, // #0
		0xf3b40c42, // vdup.32 q0, d2[0]
		0xf3bc0c42, // vdup.32 q0, d2[1]
		0xf3b60c02, // vdup.16 d0, d2[1]
		0xf3b70c42, // vdup.8 q0, d2[3]
		0xf2800050, // vmov.i32 q0, #0
		0xf2870f50, // vmov.f32 q0, #1.0
		0xf3870e5f, // vmov.i8 q0, #0xff
		0xf2800650, // vmov.i32 q0, #0 shifted
		0xf3800e30, // vmov.i64 d0, a mask
		0xf2800070, // vmvn.i32 q0, #0
		0xf2800151, // vorr.i32 q0, #1
		0xf2800171, // vbic.i32 q0, #1
		0xf3120154, // vbsl q0, q1, q2
		0xf3220154, // vbit
		0xf3320154, // vbif
		0xf3110112, // vbsl d0, d1, d2
		0xf2020e44, // vceq.f32 q0, q1, q2
		0xf3020e44, // vcge.f32
		0xf3220e44, // vcgt.f32
		0xf3010e02, // vcge.f32 d0, d1, d2
		0xf2020f44, // vmax.f32 q0, q1, q2
		0xf2220f44, // vmin.f32
		0xf2210f02, // vmin.f32 d0, d1, d2
		0xf2020f54, // vrecps.f32 q0, q1, q2
		0xf2220f54, // vrsqrts.f32
		0xe0603291, // mls r0, r1, r2, r3
		0xf428018f, // vld4.32 {d0, d2, d4, d6}, [r8]
		0xf428008f, // vld4.32 {d0-d3}, [r8]
		0xf408018d, // vst4.32 {d0, d2, d4, d6}, [r8]!
		0xf2220844, // vadd.i32 q0, q1, q2
		0xf2120844, // vadd.i16
		0xf2020844, // vadd.i8
		0xf2320844, // vadd.i64
		0xf3220844, // vsub.i32
		0xf3110802, // vsub.i16 d0, d1, d2
		0xf3220854, // vceq.i32
		0xf3020854, // vceq.i8
		0xf2220344, // vcgt.s32
		0xf2120344, // vcgt.s16
		0xf2220954, // vmul.i32
		0xf2120954, // vmul.i16
		0xf2210912, // vmul.i32 d0, d1, d2
		0xf3b80042, // vrev64.32 q0, q1
		0xf3b00042, // vrev64.8 q0, q1
		0xf3b80001, // vrev64.32 d0, d1
		0xf3b000c2, // vrev32.8 q0, q1
		0xf3b90742, // vabs.f32 q0, q1
		0xf3b907c2, // vneg.f32 q0, q1
		0xf3b90781, // vneg.f32 d0, d1
		0xf3b20001, // vswp d0, d1
		0xf3b20042, // vswp q0, q1
		0xf3ba00c2, // vtrn.32 q0, q1
		0xf3ba0142, // vuzp.32 q0, q1
		0xf3ba01c2, // vzip.32 q0, q1
		0xf3b60202, // vmovn.i32 d0, q1
		0xf3b20202, // vmovn.i16 d0, q1
		0xf3ba0202, // vmovn.i64 d0, q1
		0xf3b62204, // vmovn.i32 d2, q2
		0xf3920102, // vaddw.u16 q0, q1, d2
		0xf3820102, // vaddw.u8
		0xf3a20102, // vaddw.u32
		0xf3880a12, // vmovl.u8 q0, d2
		0xf3900a12, // vmovl.u16
		0xf3a00a12, // vmovl.u32
		0xf2880a12, // vmovl.s8
		0xf2900a12, // vmovl.s16
		0xe3a00005, // mov r0, #5
		0xe3b00000, // movs r0, #0
		0xe3f004ff, // mvns r0, #0xff000000
		0xe3e00000, // mvn r0, #0
		0xe1a00001, // mov r0, r1
		0xe1b00001, // movs r0, r1
		0xe2810001, // add r0, r1, #1
		0xe2910c01, // adds r0, r1, #0x100
		0xe0910002, // adds r0, r1, r2
		0xe0800001, // add r0, r0, r1
		0xe2510003, // subs r0, r1, #3
		0xe0510002, // subs r0, r1, r2
		0xe3510e7d, // cmp r1, #2000
		0xe1510002, // cmp r1, r2
		0xe3710001, // cmn r1, #1
		0xe1710002, // cmn r1, r2
		0xe3110001, // tst r1, #1
		0xe31104ff, // tst r1, #0xff000000
		0xe1110002, // tst r1, r2
		0xe3310001, // teq r1, #1
		0xe1310002, // teq r1, r2
		0xe2010cff, // and r0, r1, #0xff00
		0xe21104ff, // ands r0, r1, #0xff000000
		0xe0110002, // ands r0, r1, r2
		0xe2210001, // eor r0, r1, #1
		0xe0310002, // eors r0, r1, r2
		0xe3810001, // orr r0, r1, #1
		0xe1910002, // orrs r0, r1, r2
		0xe3c100ff, // bic r0, r1, #0xff
		0xe3d104ff, // bics r0, r1, #0xff000000
		0xe28f0008, // add r0, pc, #8
		0xe5980000, // ldr r0, [r8]
		0xe5980004, // ldr r0, [r8, #4]
		0xe5180004, // ldr r0, [r8, #-4]
		0xe5980200, // ldr r0, [r8, #0x200]
		0xe5d80003, // ldrb r0, [r8, #3]
		0xe1d800b2, // ldrh r0, [r8, #2]
		0xe1d800f2, // ldrsh r0, [r8, #2]
		0xe1d800d1, // ldrsb r0, [r8, #1]
		0xe5881008, // str r1, [r8, #8]
		0xe5c81005, // strb r1, [r8, #5]
		0xe1c810b6, // strh r1, [r8, #6]
		0xe7980009, // ldr r0, [r8, r9]
		0xe7980109, // ldr r0, [r8, r9, lsl #2]
		0xe49a0004, // ldr r0, [r10], #4
		0xe5ba0004, // ldr r0, [r10, #4]!
		0xe48a1004, // str r1, [r10], #4
		0xe0da00b2, // ldrh r0, [r10], #2
		0xee310a02, // vadd.f32 s0, s2, s4
		0xee310a42, // vsub.f32
		0xee210a02, // vmul.f32
		0xee810a02, // vdiv.f32
		0xee010a02, // vmla.f32
		0xee010a42, // vmls.f32
		0xee210a42, // vnmul.f32
		0xee310b02, // vadd.f64 d0, d1, d2
		0xee210b02, // vmul.f64
		0xee810b02, // vdiv.f64
		0xee310b42, // vsub.f64
		0xeeb10ac1, // vsqrt.f32 s0, s2
		0xeeb00ac1, // vabs.f32
		0xeeb10a41, // vneg.f32
		0xeeb40a41, // vcmp.f32 s0, s2
		0xeeb50a40, // vcmp.f32 s0, #0
		0xeef1fa10, // vmrs APSR_nzcv, fpscr
		0xeeb80a41, // vcvt.f32.s32 s0, s2
		0xeebd0ac1, // vcvt.s32.f32 s0, s2
		0xeeb70ac1, // vcvt.f64.f32 d0, s2
		0xee001a10, // vmov s0, r1
		0xee110a10, // vmov r0, s2
		0xed980a01, // vldr s0, [r8, #4]
		0xedc80a02, // vstr s1, [r8, #8]
		0xed980b00, // vldr d0, [r8]
		0xe1a00061, // mov r0, r1, rrx
		0xe1b00061, // movs r0, r1, rrx
		0xe0820061, // add r0, r2, r1, rrx
		0xf2210a12, // vpmin.s32 d0, d1, d2
		0xf2210a02, // vpmax.s32 d0, d1, d2
		0xf3210a12, // vpmin.u32
		0xf3210a02, // vpmax.u32
		0xf3bb0542, // vrecpe.f32 q0, q1
		0xf3bb0501, // vrecpe.f32 d0, d1
		0xf3bb05c2, // vrsqrte.f32 q0, q1
		0xf3bb0581, // vrsqrte.f32 d0, d1
		0xe1be2f9f, // ldrexd r2, r3, [lr]
		0xe1c820d8, // ldrd r2, r3, [r8, #8]
		0xe14820d4, // ldrd r2, r3, [r8, #-4]
		0xe18820d9, // ldrd r2, r3, [r8, r9]
		0xe1c820f8, // strd r2, r3, [r8, #8]
		0xe6810812, // pkhbt r0, r1, r2, lsl #16
		0xe6810452, // pkhtb r0, r1, r2, asr #8
		0xe6810052, // pkhtb r0, r1, r2, asr #32
		0xe750f211, // smmul r0, r1, r2
		0xe750f231, // smmulr r0, r1, r2
		0xe7503211, // smmla r0, r1, r2, r3
		0xf3020d04, // vpadd.f32 d0, d2, d4
		0xf3220d44, // vabd.f32 q0, q1, q2
		0xf3b005c2, // vmvn q0, q1
		0xf3b903c2, // vneg.s32 q0, q1
		0xf3b10381, // vneg.s8 d0, d1
		0xf3b90442, // vcgt.f32 q0, q1, #0
		0xf3b904c2, // vcge
		0xf3b90542, // vceq
		0xf3b905c2, // vcle
		0xf3b90642, // vclt
		0xf3b90501, // vceq.f32 d0, d1, #0
		0xf3bb0642, // vcvt.f32.s32 q0, q1
		0xf3bb06c2, // vcvt.f32.u32 q0, q1
		0xf3bb06a0, // vcvt.f32.u32 d0, d16
		0xf3bb07c2, // vcvt.u32.f32 q0, q1
		0xf3fb07a1, // vcvt.u32.f32 d16, d17
		0xf3fb0721, // vcvt.s32.f32 d16, d17
		0xf3bb0742, // vcvt.s32.f32 q0, q1
		0xf3bb0701, // vcvt.s32.f32 d0, d1
		0xf3ba0081, // vtrn.32 d0, d1
		0xf26326b2, // vmin.s32 d18, d19, d18
		0xf26316a1, // vmax.s32 d17, d19, d17
		0xf2220644, // vmax.s32 q0, q1, q2
		0xf2220654, // vmin.s32 q0, q1, q2
		0xf3f622a2, // vqmovn.s32 d18, q9
		0xf3b202a2, // vqmovn.s16 d0, q9
		0xf3b20262, // vqmovun.s16 d0, q9
		0xeefd0ac0, // vcvt.s32.f32 s1, s0
		0xeef80ae0, // vcvt.f32.s32 s1, s1
		0xee110a21, // vnmls.f32 s0, s2, s3
		0xee110a61, // vnmla.f32 s0, s2, s3
		0xee512ba3, // vnmls.f64 d18, d17, d19
		0xee512be3, // vnmla.f64 d18, d17, d19
		0xee1d1f70, // mrc p15, 0, r1, c13, c0, 3
		0xee900bb0, // vmov.u16 r0, d16[0]
		0xee110bf0, // vmov.s16 r0, d17[1]
		0xeed10bb0, // vmov.u8 r0, d17[1]
		0xee510b90, // vmov.s8 r0, d17[0]
		0xeebc0bc2, // vcvt.u32.f64 s0, d2
		0xeebc0ac0, // vcvt.u32.f32 s0, s0
		0xf3600fa0, // vpmin.f32 d16, d16, d16
		0xf3401fa0, // vpmax.f32 d17, d16, d16
		0xf26008f2, // vtst.32 q8, q8, q9
		0xf2100812, // vtst.16 d0, d0, d2
		0xf268c9ea, // vmla.i32 q14, q12, q13
		0xf3200944, // vmls.i32 q0, q0, q2
		0xf2100902, // vmla.i16 d0, d0, d2
		0xf3f86074, // vshr.u32 q11, q10, #8
		0xf2e80050, // vshr.s32 q8, q0, #24
		0xf2eb4576, // vshl.i32 q10, q11, #11
		0xf2900050, // vshr.s16 q0, q0, #16
		0xf3a00190, // vsra.u64 d0, d0, #32
		0xf2c10590, // vshl.i64 d16, d0, #1
		0xf3c10090, // vshr.u64 d16, d0, #63
		0xf2910550, // vshl.i16 q0, q0, #1
	}
	for _, f := range forms {
		seed := uint32(0x9e3779b9)
		c := jitProgram(t, true, 3000, func(c *CPU) {
			for i := 0; i < 8; i++ {
				seed = seed*1664525 + 1013904223
				c.R[i] = seed
			}
			c.R[8], c.R[9], c.R[10], c.R[14] = 0x8000, 4, 0x9000, 0x8100
			c.CPACR, c.FPEXC = 0xf00000, 1<<30
			vals := []float32{0, 1, -1, 2.5, 1e-40, -3e-39, 7e20, -1e30, 0.33, 123456, float32(math.Inf(1)), 42, -0.5, 1e-20, 3, -7}
			for i := range c.D {
				seed = seed*1664525 + 1013904223
				lo := math.Float32bits(vals[seed>>8&15])
				hi := math.Float32bits(vals[seed>>16&15])
				c.D[i] = uint64(hi)<<32 | uint64(lo)
				binary.LittleEndian.PutUint64(c.Ram[0x8000+8*i:], c.D[i]^1<<63)
			}
		},
			f,
			0xf2222d48, // vsub.f32 q1, q1, q4
			0xf3044d5a, // vmul.f32 q2, q2, q5
			0xe2855007, // add r5, r5, #7
			0xe205603f, // and r6, r5, #63
			0xe0811003, // add r1, r1, r3
			0xe0833160, // add r3, r3, r0, ror #2
			0xe2233a55, // eor r3, r3, #0x55000
			0xe0222001, // eor r2, r2, r1
			0xeafffff5, // b back
		)
		if n := c.jit.Bailed[f&0x0ff000f0]; n != 0 || len(c.jit.Bailed) != 0 {
			t.Errorf("%08x was not translated (%v)", f, c.jit.Bailed)
		}
	}
}

// TestJITCompare is VCMP with VMRS straight after it (the translator
// hands the flags over without going through FPSCR's bits), checked.
func TestJITCompare(t *testing.T) {
	for _, cmp := range []uint32{0xeeb40a41 /* vcmp.f32 s0, s2 */, 0xeeb40b41 /* vcmp.f64 d0, d1 */, 0xeeb50a40 /* vcmp.f32 s0, #0 */, 0xeeb40ac1 /* vcmpe.f32 s0, s2 */} {
		c := jitProgram(t, true, 6000, func(c *CPU) {
			c.CPACR, c.FPEXC = 0xf00000, 1<<30
			vals := []float32{0, 1, -1, 2.5, float32(math.Inf(1)), float32(math.NaN()), -0.5, 3}
			for i := range c.D {
				c.D[i] = uint64(math.Float32bits(vals[(i*5+1)&7]))<<32 | uint64(math.Float32bits(vals[i&7]))
			}
		},
			cmp,
			0xeef1fa10, // vmrs APSR_nzcv, fpscr
			0xc3a00001, // movgt r0, #1
			0x43a01002, // movmi r1, #2
			0x03a02003, // moveq r2, #3
			0x63a03004, // movvs r3, #4
			0x22844001, // addcs r4, r4, #1
			0xeeb00a61, // vmov.f32 s0, s3
			0xeef01a42, // vmov.f32 s3, s4
			0xeeb02a62, // vmov.f32 s4, s5
			0xeef02a43, // vmov.f32 s5, s6
			0xeeb03a63, // vmov.f32 s6, s7
			0xeef03a44, // vmov.f32 s7, s8
			0xeeb04a64, // vmov.f32 s8, s9
			0xeef04a45, // vmov.f32 s9, s10
			0xeeb05a65, // vmov.f32 s10, s11
			0xeef05a46, // vmov.f32 s11, s12
			0xeeb06a66, // vmov.f32 s12, s13
			0xeef06a47, // vmov.f32 s13, s14
			0xeeb07a67, // vmov.f32 s14, s15
			0xeaffffea, // b back
		)
		if len(c.jit.Bailed) != 0 {
			t.Errorf("%08x: not all translated (%v)", cmp, c.jit.Bailed)
		}
	}
}

// A call to a function that only loads a field is done in place; changing
// that function afterwards must reach the blocks that hold its copy.
func TestJITGetter(t *testing.T) {
	for _, check := range []bool{true, false} {
		c := jitProgram(t, check, 20000, func(c *CPU) {
			binary.LittleEndian.PutUint32(c.Ram[0x3000:], 0xe5900008) // ldr r0, [r0, #8]
			binary.LittleEndian.PutUint32(c.Ram[0x3004:], 0xe12fff1e) // bx lr
			binary.LittleEndian.PutUint32(c.Ram[0x4008:], 7)
			binary.LittleEndian.PutUint32(c.Ram[0x400c:], 11)
		},
			0xe3a04000, // 1000 mov r4, #0
			0xe3a05064, // 1004 mov r5, #100
			0xe3a00901, // 1008 mov r0, #0x4000
			0xeb0007fb, // 100c bl 3000
			0xe0844000, // 1010 add r4, r4, r0
			0xe2555001, // 1014 subs r5, r5, #1
			0x1afffffa, // 1018 bne 1008
			0xeafffffe, // 101c b .
		)
		if c.R[4] != 700 || c.R[14] != 0x1010 {
			t.Errorf("check %v: r4 %d lr %#x, want 700 and 0x1010", check, c.R[4], c.R[14])
		}
		binary.LittleEndian.PutUint32(c.Ram[0x3000:], 0xe590000c) // ldr r0, [r0, #12]
		c.JITInvalidate(0x3000, 0x3004)
		c.Enter(0x1000)
		c.Run(20000)
		if c.R[4] != 1100 {
			t.Errorf("check %v: after the function changed r4 is %d, want 1100", check, c.R[4])
		}
	}
}

// Code written anew on one page is translated anew, and the jumps linked
// into it from blocks on other pages are undone; those blocks and the jumps
// between them that go elsewhere keep running.
func TestJITInvalidatePage(t *testing.T) {
	setFn := func(ram []byte, at, add uint32) {
		binary.LittleEndian.PutUint32(ram[at:], 0xe52de004)       // push {lr}
		binary.LittleEndian.PutUint32(ram[at+4:], 0xe2800000|add) // add r0, r0, #add
		binary.LittleEndian.PutUint32(ram[at+8:], 0xe49df004)     // pop {pc}
	}
	for _, check := range []bool{true, false} {
		c := jitProgram(t, check, 40000, func(c *CPU) {
			setFn(c.Ram, 0x3000, 1)
			setFn(c.Ram, 0x5000, 0x10)
			c.R[13] = 0x80000
		},
			0xe3a00000, // 1000 mov r0, #0
			0xe3a05064, // 1004 mov r5, #100
			0xeb0007fc, // 1008 bl 3000
			0xeb000ffb, // 100c bl 5000
			0xe2555001, // 1010 subs r5, r5, #1
			0x1afffffb, // 1014 bne 1008
			0xeafffffe, // 1018 b .
		)
		if c.R[0] != 100*0x11 {
			t.Fatalf("check %v: r0 %#x, want %#x", check, c.R[0], 100*0x11)
		}
		setFn(c.Ram, 0x3000, 2)
		c.JITInvalidate(0x3000, 0x300c)
		c.R[13] = 0x80000
		c.Enter(0x1000)
		c.Run(40000)
		if c.R[0] != 100*0x12 {
			t.Errorf("check %v: after the function at 0x3000 changed r0 is %#x, want %#x", check, c.R[0], 100*0x12)
		}
		setFn(c.Ram, 0x5000, 0x20)
		c.JITInvalidate(0x5000, 0x500c)
		c.R[13] = 0x80000
		c.Enter(0x1000)
		c.Run(40000)
		if c.R[0] != 100*0x22 {
			t.Errorf("check %v: after the function at 0x5000 changed r0 is %#x, want %#x", check, c.R[0], 100*0x22)
		}
		c.JITInvalidate(0x9000, 0xa000) // nothing there
		c.R[13] = 0x80000
		c.Enter(0x1000)
		c.Run(40000)
		if c.R[0] != 100*0x22 {
			t.Errorf("check %v: after an empty page was invalidated r0 is %#x", check, c.R[0])
		}
	}
}

// The narrowing moves that saturate set FPSCR.QC when a lane did not fit
// (the flag is cleared at each turn, so the translated code must set it).
func TestJITSaturationFlag(t *testing.T) {
	for _, f := range []struct {
		insn       uint32
		fit0, fit1 uint64 // q9's lanes, all of which fit
	}{
		{0xf3f642a2, 0x0000007f00001234, 0xffffff80ffffedcb}, // vqmovn.s32 d20, q9
		{0xf3b202a2, 0x007f0001ff80fffe, 0x0010002000300040}, // vqmovn.s16 d0, q9
		{0xf3b20262, 0x00ff000100800002, 0x0010002000300040}, // vqmovun.s16 d0, q9
	} {
		for _, big := range []bool{false, true} {
			c := jitProgram(t, true, 4000, func(c *CPU) {
				c.CPACR, c.FPEXC = 0xf00000, 1<<30
				c.D[18], c.D[19] = f.fit0, f.fit1
				if big {
					c.D[19] = 0x00012345ffff0000
				}
			},
				0xeee17a10, // vmsr fpscr, r7 (0: the flag cleared)
				f.insn,
				0xe2855001, // add r5, r5, #1
				0xeafffffb, // b back
			)
			if qc := c.FPSCR>>27&1 != 0; qc != big {
				t.Errorf("%08x with lanes that fit %v: QC is %v", f.insn, !big, qc)
			}
		}
	}
}

// A translated SVC goes to the SVC hook, and an import's stub (SVC, BX
// LR) returns straight to its caller; a hook that sends the CPU elsewhere
// is obeyed.
func TestJITSystemCall(t *testing.T) {
	for _, redirect := range []bool{false, true} {
		calls := 0
		c := jitProgram(t, false, 20000, func(c *CPU) {
			binary.LittleEndian.PutUint32(c.Ram[0x3000:], 0xef000007) // svc #7
			binary.LittleEndian.PutUint32(c.Ram[0x3004:], 0xe12fff1e) // bx lr
			binary.LittleEndian.PutUint32(c.Ram[0x3100:], 0xe2800c01) // 3100: add r0, r0, #256
			binary.LittleEndian.PutUint32(c.Ram[0x3104:], 0xe12fff1e) // bx lr
			c.SetSVCHook(func(c *CPU, imm uint32) {
				calls++
				c.R[0] += imm
				if redirect {
					c.R[15] = 0x3100
				}
			})
		},
			0xe3a00000, // 1000 mov r0, #0
			0xe3a05064, // 1004 mov r5, #100
			0xeb0007fc, // 1008 bl 3000
			0xe2555001, // 100c subs r5, r5, #1
			0x1afffffc, // 1010 bne 1008
			0xeafffffe, // 1014 b .
		)
		want := uint32(100 * 7)
		if redirect {
			want = 100 * (7 + 256)
		}
		if c.R[0] != want || calls != 100 || c.R[5] != 0 {
			t.Errorf("redirect %v: r0 %d after %d calls (r5 %d), want %d after 100", redirect, c.R[0], calls, c.R[5], want)
		}
	}
}

// A float too small to be normal goes to a double and back whole, also
// in translated code run with such numbers flushed (Mono keeps floats as
// doubles; a float field may hold an integer's bits).
func TestJITTinyFloatConversions(t *testing.T) {
	for _, check := range []bool{true, false} {
		c := jitProgram(t, check, 20000, func(c *CPU) {
			c.CPACR = 0xf << 20
			c.FPEXC = 1 << 30
			c.D[0] = 0x00000123       // s0: an integer's bits
			c.D[6] = 0x00000100 << 32 // s13: a smaller one
		},
			0xe3a05064, // 1000 mov r5, #100
			0xeeb71ac0, // 1004 vcvt.f64.f32 d1, s0
			0xeeb72bc1, // 1008 vcvt.f32.f64 s4, d1
			0xeeb50a40, // 100c vcmp.f32 s0, #0
			0xeef1fa10, // 1010 vmrs APSR_nzcv, fpscr
			0xc3a06001, // 1014 movgt r6, #1
			0xeeb40a66, // 1018 vcmp.f32 s0, s13
			0xeef1fa10, // 101c vmrs APSR_nzcv, fpscr
			0xc3a07001, // 1020 movgt r7, #1
			0xeeb51b40, // 1024 vcmp.f64 d1, #0
			0xeef1fa10, // 1028 vmrs APSR_nzcv, fpscr
			0xc3a08001, // 102c movgt r8, #1
			0xe2555001, // 1030 subs r5, r5, #1
			0x1afffff2, // 1034 bne 1004
			0xeafffffe, // 1038 b .
		)
		if c.R[6] != 1 || c.R[7] != 1 || c.R[8] != 1 {
			t.Errorf("check %v: tiny > 0 gave %d, tiny > tinier %d, as a double %d: want 1 each", check, c.R[6], c.R[7], c.R[8])
		}
		if want := math.Float64bits(float64(math.Float32frombits(0x123))); c.D[1] != want {
			t.Errorf("check %v: the double is %016x, want %016x", check, c.D[1], want)
		}
		if got := uint32(c.D[2]); got != 0x123 {
			t.Errorf("check %v: back as a single %08x, want 00000123", check, got)
		}
	}
}

// A short function with stores and floats, called in a loop: done in
// place in linked code, it must leave what the interpreter leaves.
func TestJITLeaf(t *testing.T) {
	prog := []uint32{
		0xe3a05064, // 1000 mov r5, #100
		0xe3a00a05, // 1004 mov r0, #0x5000
		0xe3a0da06, // 1008 mov sp, #0x6000
		0xe2851007, // 100c add r1, r5, #7
		0xe0812005, // 1010 add r2, r1, r5
		0xe0823001, // 1014 add r3, r2, r1
		0xeb0007f9, // 1018 bl 3000
		0xe0800105, // 101c add r0, r0, r5, lsl #2
		0xe5904000, // 1020 ldr r4, [r0]
		0xe0866004, // 1024 add r6, r6, r4
		0xe2555001, // 1028 subs r5, r5, #1
		0x1afffff4, // 102c bne 1004
		0xeafffffe, // 1030 b .
	}
	leaf := []uint32{
		0xed9d0a00, // 3000 vldr s0, [sp]
		0xed800a03, // 3004 vstr s0, [r0, #12]
		0xe880000e, // 3008 stm r0, {r1, r2, r3}
		0xe2800004, // 300c add r0, r0, #4
		0xe12fff1e, // 3010 bx lr
	}
	run := func(jit bool) *CPU {
		ram := make([]byte, 2<<20)
		c := New(ram, 0, nil)
		c.Reset()
		c.SetCPSR(ModeUSR, 0x1f)
		c.CPACR = 0xf << 20
		c.FPEXC = 1 << 30
		for i, w := range prog {
			binary.LittleEndian.PutUint32(ram[0x1000+4*i:], w)
		}
		for i, w := range leaf {
			binary.LittleEndian.PutUint32(ram[0x3000+4*i:], w)
		}
		binary.LittleEndian.PutUint32(ram[0x6000:], 0x40490fdb)
		if jit && !c.EnableJIT() {
			t.Skip("no translator here")
		}
		c.Enter(0x1000)
		c.Run(20000)
		return c
	}
	a, b := run(true), run(false)
	if a.R[6] != b.R[6] || a.R[0] != b.R[0] || a.R[14] != b.R[14] || string(a.Ram[0x5000:0x5400]) != string(b.Ram[0x5000:0x5400]) {
		t.Errorf("translated r6 %#x r0 %#x lr %#x, interpreted r6 %#x r0 %#x lr %#x (or the stores differ)", a.R[6], a.R[0], a.R[14], b.R[6], b.R[0], b.R[14])
	}
	if b.R[6] == 0 {
		t.Error("the program summed nothing")
	}
}

// A NEON copy and sum done in place: VLD1/VST1 that move their base and
// NEON arithmetic, as the interpreter leaves them.
func TestJITLeafNEON(t *testing.T) {
	prog := []uint32{
		0xe3a05040, // 1000 mov r5, #64
		0xe3a00a05, // 1004 mov r0, #0x5000
		0xe3a01a07, // 1008 mov r1, #0x7000
		0xe0800205, // 100c add r0, r0, r5, lsl #4
		0xe0811205, // 1010 add r1, r1, r5, lsl #4
		0xeb0007fa, // 1014 bl 3004
		0xe5914000, // 1018 ldr r4, [r1]
		0xe0866004, // 101c add r6, r6, r4
		0xe2555001, // 1020 subs r5, r5, #1
		0x1afffff6, // 1024 bne 1004
		0xeafffffe, // 1028 b .
	}
	leaf := []uint32{
		0,
		0xf420028d, // 3004 vld1.32 {d0-d3}, [r0]!
		0xf2200840, // 3008 vadd.i32 q0, q0, q0
		0xf2222842, // 300c vadd.i32 q1, q1, q1
		0xf401028d, // 3010 vst1.32 {d0-d3}, [r1]!
		0xe12fff1e, // 3014 bx lr
	}
	run := func(jit bool) *CPU {
		ram := make([]byte, 2<<20)
		c := New(ram, 0, nil)
		c.Reset()
		c.SetCPSR(ModeUSR, 0x1f)
		c.CPACR = 0xf << 20
		c.FPEXC = 1 << 30
		for i, w := range prog {
			binary.LittleEndian.PutUint32(ram[0x1000+4*i:], w)
		}
		for i, w := range leaf {
			binary.LittleEndian.PutUint32(ram[0x3000+4*i:], w)
		}
		for i := 0x5000; i < 0x5800; i++ {
			ram[i] = byte(i * 7)
		}
		if jit && !c.EnableJIT() {
			t.Skip("no translator here")
		}
		c.Enter(0x1000)
		c.Run(20000)
		return c
	}
	a, b := run(true), run(false)
	if a.R[6] != b.R[6] || a.R[0] != b.R[0] || a.R[1] != b.R[1] || a.R[14] != b.R[14] || string(a.Ram[0x7000:0x7800]) != string(b.Ram[0x7000:0x7800]) {
		t.Errorf("translated r6 %#x r0 %#x r1 %#x lr %#x, interpreted r6 %#x r0 %#x r1 %#x lr %#x (or the stores differ)", a.R[6], a.R[0], a.R[1], a.R[14], b.R[6], b.R[0], b.R[1], b.R[14])
	}
	if b.R[6] == 0 || b.R[1] != 0x7000+16+32 {
		t.Errorf("the program did not run as meant: r6 %#x r1 %#x", b.R[6], b.R[1])
	}
}

// Every condition straight after each kind of flag-setting instruction
// (the translator reads the PC's own flags there) against the interpreter.
func TestJITConditionsAfterFlags(t *testing.T) {
	var prog []uint32
	for _, op := range []uint32{
		0xe1510002, // cmp r1, r2
		0xe1710002, // cmn r1, r2
		0xe1110002, // tst r1, r2
		0xe0913002, // adds r3, r1, r2
		0xe0513002, // subs r3, r1, r2
		0xe0713002, // rsbs r3, r1, r2
		0xe2513001, // subs r3, r1, #1
		0xe3510005, // cmp r1, #5
		0xe1b03001, // movs r3, r1
		0xe0313002, // eors r3, r1, r2
		0xe1510082, // cmp r1, r2, lsl #1
	} {
		for cond := uint32(0); cond < 14; cond++ {
			prog = append(prog, op,
				cond<<28|0x02877001, // add<cond> r7, r7, #1
				0xe1a07fe7)          // mov r7, r7, ror #31
		}
	}
	prog = append(prog, 0xeafffffe) // b .
	vals := [][2]uint32{{0, 0}, {1, 2}, {2, 1}, {5, 5}, {0x7fffffff, 1}, {0x80000000, 1}, {0xffffffff, 1}, {0x80000000, 0x80000000}, {0x7fffffff, 0x80000000}, {3, 0xfffffffd}}
	for _, v := range vals {
		var got [2]uint32
		for i, jit := range []bool{true, false} {
			ram := make([]byte, 2<<20)
			c := New(ram, 0, nil)
			c.Reset()
			c.SetCPSR(ModeUSR, 0x1f)
			for k, w := range prog {
				binary.LittleEndian.PutUint32(ram[0x1000+4*k:], w)
			}
			if jit && !c.EnableJIT() {
				t.Skip("no translator here")
			}
			c.R[1], c.R[2] = v[0], v[1]
			c.Enter(0x1000)
			for n := 0; n < 40; n++ { // (again and again, so that the blocks are translated and linked)
				c.Run(2000)
				if n < 39 {
					c.R[7] = 0
					c.Enter(0x1000)
				}
			}
			got[i] = c.R[7]
		}
		if got[0] != got[1] {
			t.Errorf("r1 %#x r2 %#x: translated %#x, interpreted %#x", v[0], v[1], got[0], got[1])
		}
	}
}

// Jumps through a pointer that go to one place, and to two by turns:
// each remembers the first, and must still reach the other.
func TestJITPointerJumps(t *testing.T) {
	prog := []uint32{
		0xe3a05f7d, // 1000 mov r5, #500
		0xe3a04a02, // 1004 mov r4, #0x2000: the table
		0xe2051001, // 1008 and r1, r5, #1
		0xe7943101, // 100c ldr r3, [r4, r1, lsl #2]
		0xe1a0e00f, // 1010 mov lr, pc
		0xe12fff13, // 1014 bx r3
		0xe5943008, // 1018 ldr r3, [r4, #8]
		0xe1a0e00f, // 101c mov lr, pc
		0xe12fff13, // 1020 bx r3
		0xe2051001, // 1024 and r1, r5, #1
		0xe7943101, // 1028 ldr r3, [r4, r1, lsl #2]
		0xe12fff33, // 102c blx r3
		0xe5943008, // 1030 ldr r3, [r4, #8]
		0xe12fff33, // 1034 blx r3
		0xe2055003, // 1038 (and r5, r5, #3 would end it early: not run) -> replaced below
		0xe2555001, // 103c subs r5, r5, #1
		0x1afffff0, // 1040 bne 1008
		0xeafffffe, // 1044 b .
	}
	prog[14] = 0xe1a00000 // 1038 nop
	run := func(jit bool) *CPU {
		ram := make([]byte, 2<<20)
		c := New(ram, 0, nil)
		c.Reset()
		c.SetCPSR(ModeUSR, 0x1f)
		for i, w := range prog {
			binary.LittleEndian.PutUint32(ram[0x1000+4*i:], w)
		}
		for i, w := range []uint32{0xe2800001, 0xe12fff1e} { // 3000: add r0, r0, #1; bx lr
			binary.LittleEndian.PutUint32(ram[0x3000+4*i:], w)
		}
		for i, w := range []uint32{0xe2800801, 0xe1a0f00e} { // 3100: add r0, r0, #0x10000; mov pc, lr
			binary.LittleEndian.PutUint32(ram[0x3100+4*i:], w)
		}
		for i, w := range []uint32{0xe0800080, 0xe12fff1e} { // 3200: add r0, r0, r0, lsl #1; bx lr
			binary.LittleEndian.PutUint32(ram[0x3200+4*i:], w)
		}
		for i, w := range []uint32{0x3000, 0x3100, 0x3200} {
			binary.LittleEndian.PutUint32(ram[0x2000+4*i:], w)
		}
		if jit && !c.EnableJIT() {
			t.Skip("no translator here")
		}
		c.Enter(0x1000)
		c.Run(40000)
		return c
	}
	a, b := run(true), run(false)
	if a.R[0] != b.R[0] || a.R[5] != 0 || b.R[5] != 0 {
		t.Errorf("translated r0 %#x r5 %d, interpreted r0 %#x r5 %d", a.R[0], a.R[5], b.R[0], b.R[5])
	}
	t.Log(a.JITStats())
}

// Blocks translated on the helper goroutine: the program gives what the
// interpreter gives, the blocks do get translated there, and a block whose
// code is written while it is being translated is not placed.
func TestJITBackground(t *testing.T) {
	prog := []uint32{
		0xe3a00000, // 1000 mov r0, #0
		0xe3a01901, // 1004 mov r1, #0x4000
		0xe3a02c02, // 1008 mov r2, #512
		0xe4913004, // 100c ldr r3, [r1], #4
		0xe0800003, // 1010 add r0, r0, r3
		0xe0200363, // 1014 eor r0, r0, r3, ror #6
		0xe2522001, // 1018 subs r2, r2, #1
		0x1afffffa, // 101c bne 100c
		0xeafffffe, // 1020 b .
	}
	setup := func(ram []byte) {
		for i := 0; i < 512; i++ {
			binary.LittleEndian.PutUint32(ram[0x4000+4*i:], uint32(i*2654435761))
		}
	}
	ram := make([]byte, 2<<20)
	c := New(ram, 0, nil)
	c.Reset()
	c.SetCPSR(ModeUSR, 0x1f)
	for i, w := range prog {
		binary.LittleEndian.PutUint32(ram[0x1000+4*i:], w)
	}
	setup(ram)
	if !c.EnableJIT() {
		t.Skip("no translator here")
	}
	c.JITBackground(true)
	c.Enter(0x1000)
	for k := 0; k < 200 && c.R[15] != 0x1020; k++ {
		c.Run(40) // small steps, with time for the helper between them
		time.Sleep(200 * time.Microsecond)
	}
	ref := New(append([]byte(nil), ram...), 0, nil)
	ref.Reset()
	ref.SetCPSR(ModeUSR, 0x1f)
	ref.Enter(0x1000)
	ref.Run(100000)
	if c.R[0] != ref.R[0] || c.R[2] != 0 {
		t.Fatalf("r0 %#x r2 %d, want r0 %#x r2 0", c.R[0], c.R[2], ref.R[0])
	}
	if n, _ := c.JITBackgroundWork(); n == 0 {
		t.Error("nothing was translated on the helper")
	}
	if !strings.Contains(c.JITStats(), "blocks") || c.jit.stats.blocks == 0 {
		t.Error("nothing was placed")
	}
	// a result for code written since it was asked for is dropped
	j := c.jit
	j.bg.asked = map[uint32]bool{}
	r := &jitResult{pc: 0x8000, n: 1, submit: j.writes}
	c.JITInvalidate(0x8000, 0x8004)
	if !j.stale(r) {
		t.Error("a result for code written since is not taken as stale")
	}
}

// VCVT between floats and unsigned integers, translated with SSE (which
// has no unsigned conversions), checked against the interpreter on values
// around 2^31 and 2^32, negatives, NaN and infinities.
func TestJITUnsignedVcvt(t *testing.T) {
	vals := []uint32{
		0x4f000000, 0x4f000001, 0x4f7fffff, 0x4f800000, 0x4effffff, 0x3f800000, 0xbf800000, 0x7fc00000,
		0x7f800000, 0xff800000, 0x00000001, 0x80000000, 0xffffffff, 0x7fffffff, 0x80000001, 0x4f400000,
	}
	for _, f := range []uint32{0xf3bb06c2, 0xf3bb07c2, 0xf3fb07a1, 0xf3bb06a0} {
		seed := uint32(1)
		c := jitProgram(t, true, 3000, func(c *CPU) {
			c.CPACR, c.FPEXC = 0xf00000, 1<<30
			for i := range c.D {
				seed = seed*1664525 + 1013904223
				c.D[i] = uint64(vals[seed>>8&15])<<32 | uint64(vals[seed>>16&15])
			}
		},
			f,
			0xf2222d48, // vsub.f32 q1, q1, q4 (new values for the next round)
			0xf3a00190, // vsra.u64 d0, d0, #32
			0xeafffffb, // b back
		)
		if len(c.jit.Bailed) != 0 {
			t.Errorf("%08x: not all translated (%v)", f, c.jit.Bailed)
		}
	}
}

// The unsigned NEON integer forms of PNG decoders' filters (libpng's
// Paeth and average rows): VHADD, VABD, VABDL, VCGT, VCGE of bytes and
// halfwords, translated with SSE, checked against the interpreter.
func TestJITNeonPNGForms(t *testing.T) {
	for _, f := range []uint32{
		0xf34300a4, // vhadd.u8 d16, d19, d20
		0xf3142046, // vhadd.u16 q1, q2, q3
		0xf3042046, // vhadd.u8 q1, q2, q3
		0xf3021703, // vabd.u8 d1, d2, d3
		0xf3120740, // vabd.u16 q0, q1, q0
		0xf38607ae, // vabdl.u8 q0, d22, d30
		0xf3942705, // vabdl.u16 q1, d4, d5
		0xf3042346, // vcgt.u8 q1, q2, q3
		0xf3121303, // vcgt.u16 d1, d2, d3
		0xf35aa3d0, // vcge.u16 q13, q13, q0
		0xf340e33e, // vcge.u8 d30, d0, d30
		0xf30a835c, // vcge.u8 q4, q5, q6
		0xf28f2512, // vshl.i8 d2, d2, #7
		0xf28b2554, // vshl.i8 q1, q2, #3
		0xf38f1012, // vshr.u8 d1, d2, #1
		0xf3892054, // vshr.u8 q1, q2, #7
		0xf38c1112, // vsra.u8 d1, d2, #4
		0xf3b93782, // vneg.f32 d3, d2
		0xf3fb2622, // vcvt.f32.s32 d18, d18
		0xf3820003, // vaddl.u8 q0, d2, d3
		0xf2842005, // vaddl.s8 q1, d4, d5
		0xf2964007, // vaddl.s16 q2, d6, d7
		0xf2a86009, // vaddl.s32 q3, d8, d9
		0xf3a86009, // vaddl.u32 q3, d8, d9
		0xf2820104, // vaddw.s8 q0, q1, d4
		0xf3920104, // vaddw.u16 q0, q1, d4
		0xf3820203, // vsubl.u8 q0, d2, d3
		0xf2d202a3, // vsubl.s16 q8, d18, d19
		0xf2a20304, // vsubw.s32 q0, q1, d4
		0xf3844300, // vsubw.u8 q2, q2, d0
		0xf2a10200, // vsubl.s32 q0, d1, d0
	} {
		seed := uint32(0x2545f491)
		c := jitProgram(t, true, 3000, func(c *CPU) {
			c.CPACR, c.FPEXC = 0xf00000, 1<<30
			for i := range c.D {
				seed = seed*1664525 + 1013904223
				x := uint64(seed)
				seed = seed*1664525 + 1013904223
				x = x<<32 | uint64(seed)
				if i&3 == 0 {
					x |= 0x00ff00ff00ff00ff // edge values
				}
				c.D[i] = x
			}
		},
			f,
			0xf2222d48, // vsub.f32 q1, q1, q4: something new each round
			0xf3a00190, // vsra.u64 d0, d0, #32
			0xf2c10590, // vshl.i64 d16, d0, #1
			0xeafffffa, // b back
		)
		if n := c.jit.Bailed[f&0x0ff000f0]; n != 0 || len(c.jit.Bailed) != 0 {
			t.Errorf("%08x was not translated (%v)", f, c.jit.Bailed)
		}
	}
}

// A store multiple with its base in the list (push {sp, lr}) stores the
// base as it was before the write-back, translated as interpreted.
func TestJITStoreMultipleWithBase(t *testing.T) {
	c := jitProgram(t, true, 3000, func(c *CPU) { c.R[10], c.R[14] = 0x9000, 0x8100 },
		0xe1a0d00a, // mov sp, r10
		0xe92d6000, // push {sp, lr}
		0xe59d0000, // ldr r0, [sp]
		0xe59d2004, // ldr r2, [sp, #4]
		0xe2811001, // add r1, r1, #1
		0xeafffff9, // b back
	)
	if len(c.jit.Bailed) != 0 {
		t.Errorf("not translated: %v", c.jit.Bailed)
	}
	if c.R[0] != 0x9000 || c.R[2] != 0x8100 || c.R[13] != 0x9000-8 || c.R[1] == 0 {
		t.Errorf("r0 %x (want the old sp 9000), r2 %x (lr 8100), sp %x, r1 %d", c.R[0], c.R[2], c.R[13], c.R[1])
	}
}
