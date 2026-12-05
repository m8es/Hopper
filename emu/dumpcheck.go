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
