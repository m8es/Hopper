package firmware

import (
	"encoding/binary"
	"errors"
)

// lzo1xDecompress expands LZO1X data (as UBIFS stores it) into a buffer of
// at most max bytes. Written from the published description of the format:
// a stream of literal runs and back-references, ending with a distance of
// 0x4000 in a long-distance match.
func lzo1xDecompress(in []byte, max int) (out []byte, err error) {
	defer func() {
		if recover() != nil {
			out, err = nil, errors.New("damaged LZO data")
		}
	}()
	out = make([]byte, 0, max)
	ip := 0
	next := func() int { b := int(in[ip]); ip++; return b }
	// long lengths: zero bytes add 255 each, then a final byte
	long := func(t, base int) int {
		for in[ip] == 0 {
			t += 255
			ip++
		}
		return t + base + next()
	}
	lit := func(n int) {
		if len(out)+n > max {
			panic("overrun")
		}
		out = append(out, in[ip:ip+n]...)
		ip += n
	}
	copyBack := func(dist, n int) {
		from := len(out) - dist
		if from < 0 || len(out)+n > max {
			panic("bad distance")
		}
		for i := 0; i < n; i++ {
			out = append(out, out[from+i])
		}
	}

	t := 0
	state := 0 // 0: expect an instruction after a match; 1: after a literal run
	if in[0] > 17 {
		t = next() - 17
		lit(t)
		if t < 4 {
			state = 0
		} else {
			state = 1
		}
	} else {
		state = 2 // the first instruction may be a literal run
	}
	for {
		t = next()
		if t < 16 {
			switch state {
			case 2: // literal run
				if t == 0 {
					t = long(0, 15)
				}
				lit(t + 3)
				state = 1
				continue
			case 1: // two-byte instruction right after a literal run: 3-byte match, far
				dist := 1 + 0x0800 + (t >> 2) + next()<<2
				copyBack(dist, 3)
			default: // after a match: 2-byte match, near
				dist := 1 + (t >> 2) + next()<<2
				copyBack(dist, 2)
			}
		} else {
			switch {
			case t >= 64:
				dist := 1 + (t>>2)&7 + next()<<3
				copyBack(dist, (t>>5)-1+2)
			case t >= 32:
				n := t & 31
				if n == 0 {
					n = long(0, 31)
				}
				d := int(binary.LittleEndian.Uint16(in[ip:]))
				ip += 2
				copyBack(1+d>>2, n+2)
			default: // 16..31
				n := t & 7
				if n == 0 {
					n = long(0, 7)
				}
				d := int(binary.LittleEndian.Uint16(in[ip:]))
				ip += 2
				dist := (t&8)<<11 + d>>2
				if dist == 0 {
					return out, nil // end of stream
				}
				copyBack(dist+0x4000, n+2)
			}
		}
		// the low two bits of the last instruction byte give 0-3 literals
		if s := int(in[ip-2]) & 3; s != 0 {
			lit(s)
			state = 0
		} else {
			state = 2
		}
	}
}
