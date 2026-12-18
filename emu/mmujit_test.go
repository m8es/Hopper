package emu

import "testing"

// Fast mode (the translator for the LeapPad2, Didj and Explorer) is on by
// default; Settings can turn it off, and HOPPER_MMUJIT overrides both.
func TestMMUTranslatorDefault(t *testing.T) {
	defer func(was bool) { MMUTranslator = was }(MMUTranslator)
	t.Setenv("HOPPER_MMUJIT", "")
	MMUTranslator = true
	if !mmuTranslator() {
		t.Error("on by default: off")
	}
	MMUTranslator = false
	if mmuTranslator() {
		t.Error("turned off in Settings: on")
	}
	t.Setenv("HOPPER_MMUJIT", "1")
	if !mmuTranslator() {
		t.Error("HOPPER_MMUJIT=1: off")
	}
	MMUTranslator = true
	t.Setenv("HOPPER_MMUJIT", "0")
	if mmuTranslator() {
		t.Error("HOPPER_MMUJIT=0: on")
	}
}
