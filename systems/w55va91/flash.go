package w55va91

import (
	"bytes"
	"encoding/binary"
)

// Reading the variables of the iXL's Flash player (saplayer) from outside.
// All its games and stories are Flash.
//
// A variable is five words: value, the variable made before it in the same
// object, another link, name, flags. A value's low three bits say what it
// is: 4 is a text, whose letters are at the address in its second word, two
// bytes each; 7 a value kept elsewhere, in the second word there.

const (
	flashHeap    = 0x300000  // names, objects and variables are from here
	flashHeapEnd = 0x1400000 // to here
)

// FlashVars gives where the Flash player p keeps its variables called name,
// whatever they belong to. It searches all the player's memory, so it is
// slow.
func (p *Process) FlashVars(name string) []uint32 {
	var out []uint32
	for _, s := range p.find(append([]byte(name), 0)) {
		for _, r := range p.find(leWord(s)) {
			// a name's record is a small number, the address of its text and
			// the next record or nothing
			if n := p.Word(r + 4); p.Word(r-4) >= 0x10000 || n != 0 && (n < flashHeap || n >= flashHeapEnd || n%4 != 0) {
				continue
			}
			for _, k := range p.find(leWord(r - 4)) {
				// the record before it points to it too: that has its small
				// number where a variable has the one before it, or nothing;
				// and the list of all names has an address for the flags
				if w := p.Word(k - 8); (w == 0 || w >= flashHeap) && p.Word(k+4) < flashHeap {
					out = append(out, k-12)
				}
			}
		}
	}
	return out
}

func leWord(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }

// find gives every whole word in the Flash player's memory where b begins.
func (p *Process) find(b []byte) []uint32 {
	var out []uint32
	buf := make([]byte, 0x1000+len(b))
	for va := uint32(flashHeap); va < flashHeapEnd; va += 0x1000 {
		if _, ok := p.Addr(va); !ok {
			continue
		}
		p.Read(va, buf)
		for at := 0; ; at++ {
			n := bytes.Index(buf[at:], b)
			if n < 0 || at+n >= 0x1000 {
				break
			}
			at += n
			if at%4 == 0 {
				out = append(out, va+uint32(at))
			}
		}
	}
	return out
}

// FlashText is the text in the variable at va, "" if it holds no text.
func (p *Process) FlashText(va uint32) string {
	v := p.Word(va)
	if v&7 == 7 {
		v = p.Word(v&^7 + 4)
	}
	if v&7 != 4 {
		return ""
	}
	b := make([]byte, 512)
	p.Read(p.Word(v&^7+4), b)
	var out []rune
	for i := 0; i < len(b); i += 2 {
		c := rune(b[i]) | rune(b[i+1])<<8
		if c == 0 {
			break
		}
		out = append(out, c)
	}
	return string(out)
}

// Same says whether q is the same run of the same program.
func (p *Process) Same(q *Process) bool {
	return p != nil && q != nil && p.mm == q.mm && p.pgd == q.pgd
}
