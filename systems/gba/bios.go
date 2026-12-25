package gba

import _ "embed"

// biosFile is Hopper's own small program in place of the console's: the
// interrupt handler and the services games call (standin.asm, which says how it
// is built).
//
//go:embed standin.prg
var biosFile []byte

var standIn = append(biosFile, make([]byte, 0x4000-len(biosFile))...)
