package emu

import "os"

// mmuTranslator says whether the consoles with an MMU (the LeapPad2, the
// Didj and the Leapster Explorer) run their code through the ARM
// translator (core/arm, jit_mmu_amd64.go) instead of the interpreter:
// HOPPER_MMUJIT=1, while it is being tried out.
func mmuTranslator() bool { return os.Getenv("HOPPER_MMUJIT") == "1" }

// testJITVerify (tests) has the translator check every block against the
// interpreter and report differences here.
var testJITVerify func(string)
