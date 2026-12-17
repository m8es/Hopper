package emu

import "os"

// MMUTranslator says whether the consoles with an MMU (the LeapPad2, the
// Didj and the Leapster Explorer) run their code through the ARM
// translator (core/arm, jit_mmu_amd64.go) instead of the interpreter, from
// the next game started: Settings' "Fast mode", on by default since
// 0.38.0 (the owner's decision, 17 Dec 2026).
var MMUTranslator = true

// mmuTranslator is MMUTranslator, unless the environment says otherwise:
// HOPPER_MMUJIT=0 turns the translator off, =1 on.
func mmuTranslator() bool {
	switch os.Getenv("HOPPER_MMUJIT") {
	case "0":
		return false
	case "1":
		return true
	}
	return MMUTranslator
}

// testJITVerify (tests) has the translator check every block against the
// interpreter and report differences here.
var testJITVerify func(string)
