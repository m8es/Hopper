package emu

import (
	"fmt"
	"os"
	"sort"
)

// DumpProblem looks for the mark of a cartridge read with a bad contact on
// one data line: in a good 16-bit dump each bit is set in a similar share
// of the words, but a line that lost contact reads (almost) always 0 or
// always 1. It returns a sentence for the player, or "" when the dump looks
// fine or is too small or empty to tell.
func DumpProblem(data []byte) string {
	var ones [16]int
	n := 0
	for i := 0; i+1 < len(data); i += 2 {
		w := uint16(data[i]) | uint16(data[i+1])<<8
		if w == 0xffff || w == 0 { // erased flash and padding say nothing
			continue
		}
		n++
		for b := 0; b < 16; b++ {
			ones[b] += int(w >> b & 1)
		}
	}
	if n < 1<<16 {
		return ""
	}
	var rate [16]float64
	for b := range rate {
		rate[b] = float64(ones[b]) / float64(n)
	}
	sorted := rate
	sort.Float64s(sorted[:])
	med := (sorted[7] + sorted[8]) / 2
	for b, r := range rate {
		switch {
		case r < med/4:
			return fmt.Sprintf("This cartridge file looks badly dumped: data bit %d is almost always 0, so the game will likely freeze or glitch. Clean the cartridge's contacts and dump it again.", b)
		case 1-r < (1-med)/4:
			return fmt.Sprintf("This cartridge file looks badly dumped: data bit %d is almost always 1, so the game will likely freeze or glitch. Clean the cartridge's contacts and dump it again.", b)
		}
	}
	return blockGlitches(data)
}

// blockGlitches looks for words misread at a regular spacing, which is what
// a dumper whose reads start too early on each block produces (Madagascar 3
// had about one in ten words at offsets 32 modulo 64 replaced). In long runs
// of one repeated word (padding, empty tables) a lone different word is
// rare and falls on every position modulo 64 alike in a good dump; a dump
// whose glitched position stands out several times above the rest is
// reported.
func blockGlitches(data []byte) string {
	n := len(data) / 2
	if n < 1<<16 {
		return ""
	}
	w := func(i int) uint16 { return uint16(data[2*i]) | uint16(data[2*i+1])<<8 }
	var runs, odd [64]int
	for i := 3; i+3 < n; i++ {
		v := w(i - 1)
		if w(i-3) != v || w(i-2) != v || w(i+1) != v || w(i+2) != v {
			continue
		}
		runs[i&63]++
		if w(i) != v {
			odd[i&63]++
		}
	}
	var rate [64]float64
	for k := range rate {
		if runs[k] > 0 {
			rate[k] = float64(odd[k]) / float64(runs[k])
		}
	}
	sorted := rate
	sort.Float64s(sorted[:])
	med := (sorted[31] + sorted[32]) / 2
	for k, r := range rate {
		if k%16 == 0 && odd[k] >= 200 && r > 4*med && r > 0.02 { // reads go wrong at block starts
			return fmt.Sprintf("This cartridge file looks badly dumped: many words at the same spot of each %d-byte block were misread, so the game will likely restart or freeze. Clean the cartridge's contacts and dump it again (if your dumper has a slower read setting, use it).", 128)
		}
	}
	return ""
}

// FileDumpProblem is DumpProblem for a file; it is "" when the file cannot
// be read (starting the game reports that).
func FileDumpProblem(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return DumpProblem(b)
}
