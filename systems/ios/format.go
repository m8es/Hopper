package ios

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// varargs reads variadic arguments the way armv7 passes them: words in
// order from a starting argument index (r0-r3, then the stack). Doubles
// and 64-bit integers take two words: on Android (AAPCS) an even-aligned
// pair, on iOS the next two words, aligned or not (Apple's armv7 ABI; Brave
// formats "%.2f - %.2f %@" with the first double in r3 and the stack).
type varargs struct {
	m   *Machine
	idx int
	va  uint32 // non-zero: reading a va_list in memory instead
}

func (v *varargs) word() uint32 {
	if v.va != 0 {
		w := v.m.r32(v.va)
		v.va += 4
		return w
	}
	w := v.m.Arg(v.idx)
	v.idx++
	return w
}

func (v *varargs) dword() uint64 {
	if v.m.Android != nil {
		if v.va != 0 {
			v.va = (v.va + 7) &^ 7
		} else if v.idx%2 != 0 {
			v.idx++
		}
	}
	lo := uint64(v.word())
	return lo | uint64(v.word())<<32
}

// cformat implements printf-style formatting, with %@ for objects when objc
// is set.
func (m *Machine) cformat(f string, v *varargs, objc bool) string {
	var sb strings.Builder
	for i := 0; i < len(f); i++ {
		c := f[i]
		if c != '%' {
			sb.WriteByte(c)
			continue
		}
		j := i + 1
		// flags, width, precision
		for j < len(f) && strings.IndexByte("-+ #0'", f[j]) >= 0 {
			j++
		}
		width := ""
		if j < len(f) && f[j] == '*' {
			width = strconv.Itoa(int(int32(v.word())))
			j++
		} else {
			for j < len(f) && f[j] >= '0' && f[j] <= '9' {
				j++
			}
		}
		flags := f[i+1 : j]
		if width != "" {
			flags = strings.TrimSuffix(flags, "*") + width
		}
		prec := ""
		if j < len(f) && f[j] == '.' {
			j++
			if j < len(f) && f[j] == '*' {
				prec = "." + strconv.Itoa(int(int32(v.word())))
				j++
			} else {
				k := j
				for j < len(f) && f[j] >= '0' && f[j] <= '9' {
					j++
				}
				prec = "." + f[k:j]
			}
		}
		// length
		long := 0
		for j < len(f) && strings.IndexByte("hlLqjzt", f[j]) >= 0 {
			if f[j] == 'l' || f[j] == 'q' || f[j] == 'L' || f[j] == 'j' {
				long++
			}
			if f[j] == 'q' {
				long = 2
			}
			j++
		}
		if j >= len(f) {
			sb.WriteString(f[i:])
			break
		}
		conv := f[j]
		spec := "%" + flags + prec
		switch conv {
		case '%':
			sb.WriteByte('%')
		case 'd', 'i':
			if long >= 2 {
				sb.WriteString(fmt.Sprintf(spec+"d", int64(v.dword())))
			} else {
				sb.WriteString(fmt.Sprintf(spec+"d", int32(v.word())))
			}
		case 'u', 'x', 'X', 'o':
			gc := map[byte]string{'u': "d", 'x': "x", 'X': "X", 'o': "o"}[conv]
			if long >= 2 {
				sb.WriteString(fmt.Sprintf(spec+gc, v.dword()))
			} else {
				sb.WriteString(fmt.Sprintf(spec+gc, v.word()))
			}
		case 'c':
			sb.WriteString(fmt.Sprintf(spec+"c", rune(v.word()&0xff)))
		case 'C':
			sb.WriteString(fmt.Sprintf(spec+"c", rune(v.word()&0xffff)))
		case 's':
			sb.WriteString(fmt.Sprintf(spec+"s", m.cstring(v.word())))
		case 'S':
			p := v.word()
			var u []rune
			for k := uint32(0); k < 1<<16; k++ {
				ch := m.r16(p + 2*k)
				if ch == 0 {
					break
				}
				u = append(u, rune(ch))
			}
			sb.WriteString(fmt.Sprintf(spec+"s", string(u)))
		case 'p':
			sb.WriteString(fmt.Sprintf("%#x", v.word()))
		case 'f', 'F', 'e', 'E', 'g', 'G', 'a', 'A':
			d := math.Float64frombits(v.dword())
			gc := string(conv)
			if conv == 'F' {
				gc = "f"
			}
			if conv == 'a' || conv == 'A' {
				gc = "x"
			}
			sb.WriteString(fmt.Sprintf(spec+gc, d))
		case '@':
			if objc {
				sb.WriteString(fmt.Sprintf(spec+"s", m.objc.describe(v.word())))
			}
		case 'n':
			v.word()
		default:
			sb.WriteString(f[i : j+1])
		}
		i = j
	}
	return sb.String()
}
