package ios

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// The C library (libSystem): memory, strings, math, time, stdio on the
// app's files, and do-nothing stand-ins for threads and locks (apps run
// on one thread here).

type cFile struct {
	data  []byte
	pos   int
	write string // host path to write back on close ("" = read-only)
	eof   bool
	err   bool
	ungot int
	std   int  // 1 stdout, 2 stderr
	udp   bool // a datagram socket
	null  bool // /dev/null: writes vanish
	rand  bool // /dev/urandom or /dev/random: reads give random bytes
	pipe  *pipeBuf
}

// pipeBuf is what one end of a pipe writes and the other reads.
type pipeBuf struct{ b []byte }

func registerLibc(m *Machine) {
	o := m.objc
	reg := m.Register
	// memory
	reg("_malloc", func(m *Machine) { m.Ret(m.malloc(m.Arg(0))) })
	reg("_calloc", func(m *Machine) { m.Ret(m.malloc(m.Arg(0) * m.Arg(1))) })
	reg("_valloc", func(m *Machine) { m.Ret(m.malloc(max(m.Arg(0), 4096))) })
	reg("_realloc", func(m *Machine) { m.Ret(m.realloc(m.Arg(0), m.Arg(1))) })
	reg("_reallocf", func(m *Machine) { m.Ret(m.realloc(m.Arg(0), m.Arg(1))) })
	reg("_free", func(m *Machine) { m.free(m.Arg(0)) })
	reg("_malloc_size", func(m *Machine) { m.Ret(m.blockSize(m.Arg(0))) })
	reg("_posix_memalign", func(m *Machine) {
		m.w32(m.Arg(0), m.memalign(m.Arg(1), m.Arg(2)))
		m.Ret(0)
	})
	mmove := func(m *Machine) {
		d, s, n := m.Arg(0), m.Arg(1), m.Arg(2)
		if n > 0 {
			src := m.bytes(s, n)
			dst := m.bytes(d, n)
			if src != nil && dst != nil {
				copy(dst, src)
			}
		}
		m.Ret(d)
	}
	reg("_memcpy", mmove)
	reg("_memmove", mmove)
	reg("___memcpy_chk", mmove)
	reg("___memmove_chk", mmove)
	reg("_bcopy", func(m *Machine) {
		s, d, n := m.Arg(0), m.Arg(1), m.Arg(2)
		if n > 0 {
			copy(m.bytes(d, n), m.bytes(s, n))
		}
	})
	mset := func(m *Machine) {
		d, c, n := m.Arg(0), byte(m.Arg(1)), m.Arg(2)
		if b := m.bytes(d, n); b != nil {
			fillBytes(b, c)
		}
		m.Ret(d)
	}
	reg("_memset", mset)
	reg("___memset_chk", mset)
	reg("_memset_pattern16", func(m *Machine) {
		d, p, n := m.Arg(0), m.Arg(1), m.Arg(2)
		pat := append([]byte(nil), m.bytes(p, 16)...)
		b := m.bytes(d, n)
		if len(b) <= 16 {
			copy(b, pat)
			return
		}
		copy(b, pat)
		for k := 16; k < len(b); k *= 2 {
			copy(b[k:], b[:k])
		}
	})
	reg("_bzero", func(m *Machine) { clear(m.bytes(m.Arg(0), m.Arg(1))) })
	reg("___bzero", func(m *Machine) { clear(m.bytes(m.Arg(0), m.Arg(1))) })
	reg("_memcmp", func(m *Machine) {
		m.Ret(uint32(int32(bytes.Compare(m.bytes(m.Arg(0), m.Arg(2)), m.bytes(m.Arg(1), m.Arg(2))))))
	})
	reg("_memchr", func(m *Machine) {
		b := m.bytes(m.Arg(0), m.Arg(2))
		if i := bytes.IndexByte(b, byte(m.Arg(1))); i >= 0 {
			m.Ret(m.Arg(0) + uint32(i))
			return
		}
		m.Ret(0)
	})
	// strings
	reg("_strlen", func(m *Machine) { m.Ret(uint32(len(m.cstring(m.Arg(0))))) })
	reg("_strnlen", func(m *Machine) { m.Ret(min(uint32(len(m.cstring(m.Arg(0)))), m.Arg(1))) })
	reg("_strcmp", func(m *Machine) { m.Ret(uint32(int32(strings.Compare(m.cstring(m.Arg(0)), m.cstring(m.Arg(1)))))) })
	reg("_strncmp", func(m *Machine) {
		a, b, n := m.cstring(m.Arg(0)), m.cstring(m.Arg(1)), int(m.Arg(2))
		if len(a) > n {
			a = a[:n]
		}
		if len(b) > n {
			b = b[:n]
		}
		m.Ret(uint32(int32(strings.Compare(a, b))))
	})
	reg("_strcasecmp", func(m *Machine) {
		m.Ret(uint32(int32(strings.Compare(strings.ToLower(m.cstring(m.Arg(0))), strings.ToLower(m.cstring(m.Arg(1)))))))
	})
	reg("_strncasecmp", func(m *Machine) {
		a, b, n := strings.ToLower(m.cstring(m.Arg(0))), strings.ToLower(m.cstring(m.Arg(1))), int(m.Arg(2))
		if len(a) > n {
			a = a[:n]
		}
		if len(b) > n {
			b = b[:n]
		}
		m.Ret(uint32(int32(strings.Compare(a, b))))
	})
	reg("_strcoll", m.importFn("_strcmp"))
	putStr := func(d uint32, s string) {
		if b := m.bytes(d, uint32(len(s))+1); b != nil {
			copy(b, s)
			b[len(s)] = 0
		}
	}
	reg("_strcpy", func(m *Machine) { putStr(m.Arg(0), m.cstring(m.Arg(1))); m.Ret(m.Arg(0)) })
	reg("___strcpy_chk", m.importFn("_strcpy"))
	reg("_stpcpy", func(m *Machine) {
		s := m.cstring(m.Arg(1))
		putStr(m.Arg(0), s)
		m.Ret(m.Arg(0) + uint32(len(s)))
	})
	reg("_strncpy", func(m *Machine) {
		d, s, n := m.Arg(0), m.cstring(m.Arg(1)), m.Arg(2)
		b := m.bytes(d, n)
		for i := range b {
			if i < len(s) {
				b[i] = s[i]
			} else {
				b[i] = 0
			}
		}
		m.Ret(d)
	})
	reg("___strncpy_chk", m.importFn("_strncpy"))
	reg("_strlcpy", func(m *Machine) {
		s := m.cstring(m.Arg(1))
		if n := m.Arg(2); n > 0 {
			t := s
			if uint32(len(t)) >= n {
				t = t[:n-1]
			}
			putStr(m.Arg(0), t)
		}
		m.Ret(uint32(len(s)))
	})
	reg("_strcat", func(m *Machine) {
		d := m.cstring(m.Arg(0))
		putStr(m.Arg(0)+uint32(len(d)), m.cstring(m.Arg(1)))
		m.Ret(m.Arg(0))
	})
	reg("___strcat_chk", m.importFn("_strcat"))
	reg("_strncat", func(m *Machine) {
		d, s := m.cstring(m.Arg(0)), m.cstring(m.Arg(1))
		if uint32(len(s)) > m.Arg(2) {
			s = s[:m.Arg(2)]
		}
		putStr(m.Arg(0)+uint32(len(d)), s)
		m.Ret(m.Arg(0))
	})
	// the _FORTIFY_SOURCE forms: the same with the destination's size last
	// (not checked here)
	reg("___strncat_chk", m.importFn("_strncat"))
	reg("___stpcpy_chk", m.importFn("_stpcpy"))
	reg("_strlcat", func(m *Machine) {
		d, s, n := m.cstring(m.Arg(0)), m.cstring(m.Arg(1)), m.Arg(2)
		total := uint32(len(d) + len(s))
		if uint32(len(d)) < n {
			room := n - uint32(len(d)) - 1
			if uint32(len(s)) > room {
				s = s[:room]
			}
			putStr(m.Arg(0)+uint32(len(d)), s)
		}
		m.Ret(total)
	})
	reg("___strlcat_chk", m.importFn("_strlcat"))
	reg("___strlcpy_chk", m.importFn("_strlcpy"))
	idx := func(find func(string) int) HostFunc {
		return func(m *Machine) {
			if i := find(m.cstring(m.Arg(0))); i >= 0 {
				m.Ret(m.Arg(0) + uint32(i))
				return
			}
			m.Ret(0)
		}
	}
	reg("_strchr", func(m *Machine) {
		c := byte(m.Arg(1))
		s := m.cstring(m.Arg(0))
		if c == 0 {
			m.Ret(m.Arg(0) + uint32(len(s)))
			return
		}
		idx(func(s string) int { return strings.IndexByte(s, c) })(m)
	})
	reg("_strrchr", func(m *Machine) {
		c := byte(m.Arg(1))
		idx(func(s string) int { return strings.LastIndexByte(s, c) })(m)
	})
	reg("_strstr", func(m *Machine) {
		n := m.cstring(m.Arg(1))
		idx(func(s string) int { return strings.Index(s, n) })(m)
	})
	reg("_strcasestr", func(m *Machine) {
		n := strings.ToLower(m.cstring(m.Arg(1)))
		idx(func(s string) int { return strings.Index(strings.ToLower(s), n) })(m)
	})
	reg("_strnstr", func(m *Machine) {
		n := m.cstring(m.Arg(1))
		lim := int(m.Arg(2))
		idx(func(s string) int {
			if len(s) > lim {
				s = s[:lim]
			}
			return strings.Index(s, n)
		})(m)
	})
	reg("_strpbrk", func(m *Machine) {
		set := m.cstring(m.Arg(1))
		idx(func(s string) int { return strings.IndexAny(s, set) })(m)
	})
	reg("_strspn", func(m *Machine) {
		s, set := m.cstring(m.Arg(0)), m.cstring(m.Arg(1))
		n := 0
		for n < len(s) && strings.IndexByte(set, s[n]) >= 0 {
			n++
		}
		m.Ret(uint32(n))
	})
	reg("_strcspn", func(m *Machine) {
		s, set := m.cstring(m.Arg(0)), m.cstring(m.Arg(1))
		n := 0
		for n < len(s) && strings.IndexByte(set, s[n]) < 0 {
			n++
		}
		m.Ret(uint32(n))
	})
	reg("_strdup", func(m *Machine) { m.Ret(m.newCString(m.cstring(m.Arg(0)))) })
	reg("_strndup", func(m *Machine) {
		s := m.cstring(m.Arg(0))
		if uint32(len(s)) > m.Arg(1) {
			s = s[:m.Arg(1)]
		}
		m.Ret(m.newCString(s))
	})
	var strtokSave uint32
	reg("_strtok", func(m *Machine) {
		p, delim := m.Arg(0), m.cstring(m.Arg(1))
		if p == 0 {
			p = strtokSave
		}
		if p == 0 {
			m.Ret(0)
			return
		}
		for m.r8(p) != 0 && strings.IndexByte(delim, m.r8(p)) >= 0 {
			p++
		}
		if m.r8(p) == 0 {
			strtokSave = 0
			m.Ret(0)
			return
		}
		start := p
		for m.r8(p) != 0 && strings.IndexByte(delim, m.r8(p)) < 0 {
			p++
		}
		if m.r8(p) != 0 {
			m.w8(p, 0)
			strtokSave = p + 1
		} else {
			strtokSave = 0
		}
		m.Ret(start)
	})
	reg("_strerror", func(m *Machine) { m.Ret(o.constCString(fmt.Sprintf("error %d", m.Arg(0)))) })
	// characters (the C locale)
	reg("___tolower", func(m *Machine) { m.Ret(uint32(unicode.ToLower(rune(m.Arg(0))))) })
	reg("___toupper", func(m *Machine) { m.Ret(uint32(unicode.ToUpper(rune(m.Arg(0))))) })
	reg("_tolower", m.importFn("___tolower"))
	reg("_toupper", m.importFn("___toupper"))
	reg("___maskrune", func(m *Machine) { m.Ret(runeType(rune(m.Arg(0))) & m.Arg(1)) })
	reg("___istype", func(m *Machine) { m.Ret(b2w(runeType(rune(m.Arg(0)))&m.Arg(1) != 0)) })
	dataSymbols["__DefaultRuneLocale"] = func(m *Machine) uint32 {
		// _RuneLocale: magic[8], encoding[32], 3 function pointers, invalid
		// rune, then runetype[256] at offset 52, maplower, mapupper
		p := m.malloc(52 + 256*4*3 + 64)
		copy(m.RAM[p:], "RuneMagA")
		copy(m.RAM[p+8:], "NONE")
		for c := 0; c < 256; c++ {
			m.w32(p+52+uint32(c)*4, runeType(rune(c)))
			m.w32(p+52+1024+uint32(c)*4, uint32(unicode.ToLower(rune(c))))
			m.w32(p+52+2048+uint32(c)*4, uint32(unicode.ToUpper(rune(c))))
		}
		return p
	}
	// numbers from text
	reg("_atoi", func(m *Machine) { n, _ := parseCInt(m.cnum(m.Arg(0)), 10); m.Ret(uint32(int32(n))) })
	reg("_atol", m.importFn("_atoi"))
	reg("_atof", func(m *Machine) { f, _ := parseCFloat(m.cnum(m.Arg(0))); m.RetD(f) })
	reg("_strtod", func(m *Machine) {
		s := m.cnum(m.Arg(0))
		f, n := parseCFloat(s)
		if m.Arg(1) != 0 {
			m.w32(m.Arg(1), m.Arg(0)+uint32(n))
		}
		m.RetD(f)
	})
	reg("_strtof", func(m *Machine) {
		s := m.cnum(m.Arg(0))
		f, n := parseCFloat(s)
		if m.Arg(1) != 0 {
			m.w32(m.Arg(1), m.Arg(0)+uint32(n))
		}
		m.RetF(float32(f))
	})
	strtol := func(m *Machine) {
		s := m.cnum(m.Arg(0))
		v, n := parseCInt(s, int(m.Arg(2)))
		if m.Arg(1) != 0 {
			m.w32(m.Arg(1), m.Arg(0)+uint32(n))
		}
		m.Ret(uint32(v))
	}
	reg("_strtol", strtol)
	reg("_strtoul", strtol)
	reg("_strtoll", func(m *Machine) {
		v, n := parseCInt(m.cnum(m.Arg(0)), int(m.Arg(2)))
		if m.Arg(1) != 0 {
			m.w32(m.Arg(1), m.Arg(0)+uint32(n))
		}
		m.Ret64(uint64(v))
	})
	reg("_strtoull", m.importFn("_strtoll"))
	// math (soft-float ABI: doubles in r0:r1, floats in r0)
	d1 := func(f func(float64) float64) HostFunc { return func(m *Machine) { m.RetD(f(m.ArgD(0))) } }
	d2 := func(f func(a, b float64) float64) HostFunc {
		return func(m *Machine) { m.RetD(f(m.ArgD(0), m.ArgD(2))) }
	}
	f1 := func(f func(float64) float64) HostFunc {
		return func(m *Machine) { m.RetF(float32(f(float64(m.ArgF(0))))) }
	}
	f2 := func(f func(a, b float64) float64) HostFunc {
		return func(m *Machine) { m.RetF(float32(f(float64(m.ArgF(0)), float64(m.ArgF(1))))) }
	}
	for name, f := range map[string]func(float64) float64{"sin": math.Sin, "cos": math.Cos, "tan": math.Tan,
		"asin": math.Asin, "acos": math.Acos, "atan": math.Atan, "sinh": math.Sinh, "cosh": math.Cosh, "tanh": math.Tanh,
		"exp": math.Exp, "log": math.Log, "log10": math.Log10, "log2": math.Log2, "sqrt": math.Sqrt, "floor": math.Floor,
		"ceil": math.Ceil, "fabs": math.Abs, "round": math.Round, "trunc": math.Trunc, "exp2": math.Exp2, "cbrt": math.Cbrt,
		"rint": math.RoundToEven, "nearbyint": math.RoundToEven, "log1p": math.Log1p, "expm1": math.Expm1} {
		reg("_"+name, d1(f))
		reg("_"+name+"f", f1(f))
	}
	for name, f := range map[string]func(a, b float64) float64{"pow": math.Pow, "atan2": math.Atan2, "fmod": math.Mod,
		"fmax": math.Max, "fmin": math.Min, "hypot": math.Hypot, "copysign": math.Copysign, "remainder": math.Remainder} {
		reg("_"+name, d2(f))
		reg("_"+name+"f", f2(f))
	}
	reg("_lround", func(m *Machine) { m.Ret(uint32(int32(math.Round(m.ArgD(0))))) })
	reg("_lroundf", func(m *Machine) { m.Ret(uint32(int32(math.Round(float64(m.ArgF(0)))))) })
	// <fenv.h>: on ARM the environment is FPSCR, whose exception flags
	// (bits 0-4, 7) and rounding mode (bits 22-23) are the FE_ values
	// themselves; fenv_t is FPSCR and four reserved words.
	const feExcept, feRound = 0x9f, 0x00c00000
	reg("_fegetenv", func(m *Machine) {
		if p := m.Arg(0); p != 0 {
			m.w32(p, m.CPU.FPSCR)
			for i := uint32(4); i < 20; i += 4 {
				m.w32(p+i, 0)
			}
		}
		m.Ret(0)
	})
	reg("_fesetenv", func(m *Machine) {
		if p := m.Arg(0); p != 0 {
			m.CPU.FPSCR = m.r32(p)
		}
		m.Ret(0)
	})
	reg("_feholdexcept", func(m *Machine) { // save the environment, clear the flags
		if p := m.Arg(0); p != 0 {
			m.w32(p, m.CPU.FPSCR)
		}
		m.CPU.FPSCR &^= feExcept
		m.Ret(0)
	})
	reg("_feupdateenv", func(m *Machine) { // restore, keeping the flags raised since
		raised := m.CPU.FPSCR & feExcept
		if p := m.Arg(0); p != 0 {
			m.CPU.FPSCR = m.r32(p)
		}
		m.CPU.FPSCR |= raised
		m.Ret(0)
	})
	reg("_fegetround", func(m *Machine) { m.Ret(m.CPU.FPSCR & feRound) })
	reg("_fesetround", func(m *Machine) {
		r := m.Arg(0)
		if r&^feRound != 0 {
			m.Ret(1)
			return
		}
		m.CPU.FPSCR = m.CPU.FPSCR&^feRound | r
		m.Ret(0)
	})
	reg("_fetestexcept", func(m *Machine) { m.Ret(m.CPU.FPSCR & m.Arg(0) & feExcept) })
	reg("_feclearexcept", func(m *Machine) { m.CPU.FPSCR &^= m.Arg(0) & feExcept; m.Ret(0) })
	reg("_feraiseexcept", func(m *Machine) { m.CPU.FPSCR |= m.Arg(0) & feExcept; m.Ret(0) })
	dataSymbols["__FE_DFL_ENV"] = func(m *Machine) uint32 { return m.malloc(20) }
	reg("_lrint", func(m *Machine) { m.Ret(uint32(int32(math.RoundToEven(m.ArgD(0))))) })
	reg("_lrintf", func(m *Machine) { m.Ret(uint32(int32(math.RoundToEven(float64(m.ArgF(0)))))) })
	reg("_modf", func(m *Machine) {
		i, f := math.Modf(m.ArgD(0))
		m.w64(m.Arg(2), math.Float64bits(i))
		m.RetD(f)
	})
	reg("_modff", func(m *Machine) {
		i, f := math.Modf(float64(m.ArgF(0)))
		m.w32(m.Arg(1), math.Float32bits(float32(i)))
		m.RetF(float32(f))
	})
	reg("_frexp", func(m *Machine) {
		f, e := math.Frexp(m.ArgD(0))
		m.w32(m.Arg(2), uint32(int32(e)))
		m.RetD(f)
	})
	reg("_ldexp", func(m *Machine) { m.RetD(math.Ldexp(m.ArgD(0), int(int32(m.Arg(2))))) })
	reg("_ldexpf", func(m *Machine) { m.RetF(float32(math.Ldexp(float64(m.ArgF(0)), int(int32(m.Arg(1)))))) })
	reg("_abs", func(m *Machine) {
		v := int32(m.Arg(0))
		if v < 0 {
			v = -v
		}
		m.Ret(uint32(v))
	})
	reg("_labs", m.importFn("_abs"))
	// random numbers (seeded the same way every run unless the app seeds it)
	rng := rand.New(rand.NewSource(1))
	reg("_rand", func(m *Machine) { m.Ret(uint32(rng.Int31())) })
	reg("_random", m.importFn("_rand"))
	reg("_srand", func(m *Machine) { rng.Seed(int64(m.Arg(0))) })
	reg("_srandom", m.importFn("_srand"))
	reg("_arc4random", func(m *Machine) { m.Ret(rng.Uint32()) })
	reg("_arc4random_uniform", func(m *Machine) {
		if m.Arg(0) == 0 {
			m.Ret(0)
			return
		}
		m.Ret(uint32(rng.Int63n(int64(m.Arg(0)))))
	})
	reg("_drand48", func(m *Machine) { m.RetD(rng.Float64()) })
	// time
	reg("_time", func(m *Machine) {
		t := uint32(m.Now().Unix())
		if m.Arg(0) != 0 {
			m.w32(m.Arg(0), t)
		}
		m.Ret(t)
	})
	reg("_gettimeofday", func(m *Machine) {
		now := m.Now()
		if p := m.Arg(0); p != 0 {
			m.w32(p, uint32(now.Unix()))
			m.w32(p+4, uint32(now.Nanosecond()/1000))
		}
		m.Ret(0)
	})
	reg("_clock", func(m *Machine) { m.Ret(uint32(m.clock() * 1e6)) })
	reg("_mach_absolute_time", func(m *Machine) { m.Ret64(uint64(m.clock() * 1e9)) })
	reg("_mach_timebase_info", func(m *Machine) {
		m.w32(m.Arg(0), 1)
		m.w32(m.Arg(0)+4, 1)
		m.Ret(0)
	})
	reg("_CFAbsoluteTimeGetCurrent", func(m *Machine) { m.RetD(m.Now().Sub(appleEpoch).Seconds()) })
	reg("_CACurrentMediaTime", func(m *Machine) { m.RetD(m.clock()) })
	reg("_difftime", func(m *Machine) { m.RetD(float64(int32(m.Arg(0))) - float64(int32(m.Arg(1)))) })
	tmStruct := func(t time.Time) uint32 {
		p := o.consts["tm"]
		if p == 0 {
			p = m.malloc(44)
			o.consts["tm"] = p
		}
		vals := []int{t.Second(), t.Minute(), t.Hour(), t.Day(), int(t.Month()) - 1, t.Year() - 1900, int(t.Weekday()), t.YearDay() - 1, 0}
		for i, v := range vals {
			m.w32(p+uint32(i)*4, uint32(int32(v)))
		}
		_, off := t.Zone()
		m.w32(p+36, uint32(int32(off)))
		m.w32(p+40, o.constCString("UTC"))
		return p
	}
	readTm := func(p uint32) time.Time {
		g := func(i uint32) int { return int(int32(m.r32(p + i*4))) }
		return time.Date(g(5)+1900, time.Month(g(4)+1), g(3), g(2), g(1), g(0), 0, time.UTC)
	}
	reg("_gmtime", func(m *Machine) { m.Ret(tmStruct(time.Unix(int64(int32(m.r32(m.Arg(0)))), 0).UTC())) })
	reg("_localtime", m.importFn("_gmtime"))
	reg("_gmtime_r", func(m *Machine) {
		p := tmStruct(time.Unix(int64(int32(m.r32(m.Arg(0)))), 0).UTC())
		copy(m.bytes(m.Arg(1), 44), m.bytes(p, 44))
		m.Ret(m.Arg(1))
	})
	reg("_localtime_r", m.importFn("_gmtime_r"))
	reg("_mktime", func(m *Machine) { m.Ret(uint32(readTm(m.Arg(0)).Unix())) })
	reg("_timegm", m.importFn("_mktime"))
	reg("_strftime", func(m *Machine) {
		s := strftime(m.cstring(m.Arg(2)), readTm(m.Arg(3)))
		if uint32(len(s))+1 > m.Arg(1) {
			m.Ret(0)
			return
		}
		putStr(m.Arg(0), s)
		m.Ret(uint32(len(s)))
	})
	reg("_sleep", func(m *Machine) { m.Ret(0) })
	reg("_usleep", func(m *Machine) { m.Ret(0) })
	reg("_nanosleep", func(m *Machine) { m.Ret(0) })
	// process
	reg("_exit", func(m *Machine) { m.stop(fmt.Sprintf("the app exited (%d)", int32(m.Arg(0)))) })
	reg("__exit", m.importFn("_exit"))
	reg("_abort", func(m *Machine) { m.stop("the app aborted") })
	reg("___assert_rtn", func(m *Machine) {
		m.stop(fmt.Sprintf("assertion failed in the app: %s (%s:%d)", m.cstring(m.Arg(3)), m.cstring(m.Arg(1)), m.Arg(2)))
	})
	reg("_atexit", func(m *Machine) { m.Ret(0) })
	reg("___cxa_atexit", func(m *Machine) { m.Ret(0) })
	reg("_getenv", func(m *Machine) {
		if m.cstring(m.Arg(0)) == "HOME" {
			m.Ret(o.constCString(appHome))
			return
		}
		m.Ret(0)
	})
	reg("_setenv", func(m *Machine) { m.Ret(0) })
	reg("_unsetenv", func(m *Machine) { m.Ret(0) })
	// sorting and searching through the app's compare function
	reg("_qsort", func(m *Machine) {
		base, n, size, cmp := m.Arg(0), int(m.Arg(1)), m.Arg(2), m.Arg(3)
		if n < 2 || size == 0 || n > 1<<22 {
			return
		}
		items := make([][]byte, n)
		for i := range items {
			items[i] = append([]byte(nil), m.bytes(base+uint32(i)*size, size)...)
		}
		a, b := m.malloc(size), m.malloc(size)
		sort.SliceStable(items, func(i, j int) bool {
			copy(m.bytes(a, size), items[i])
			copy(m.bytes(b, size), items[j])
			r, _ := m.Call(cmp, a, b)
			return int32(r) < 0
		})
		m.free(a)
		m.free(b)
		for i, it := range items {
			copy(m.bytes(base+uint32(i)*size, size), it)
		}
	})
	reg("_mergesort", func(m *Machine) { m.importFn("_qsort")(m); m.Ret(0) })
	reg("_bsearch", func(m *Machine) {
		key, base, n, size, cmp := m.Arg(0), m.Arg(1), int(m.Arg(2)), m.Arg(3), m.Arg(4)
		lo, hi := 0, n-1
		for lo <= hi {
			mid := (lo + hi) / 2
			p := base + uint32(mid)*size
			r, _ := m.Call(cmp, key, p)
			switch c := int32(r); {
			case c == 0:
				m.Ret(p)
				return
			case c < 0:
				hi = mid - 1
			default:
				lo = mid + 1
			}
		}
		m.Ret(0)
	})
	reg("_getpid", func(m *Machine) { m.Ret(100) })
	reg("_getuid", func(m *Machine) { m.Ret(501) })
	reg("_geteuid", func(m *Machine) { m.Ret(501) })
	reg("_getpagesize", func(m *Machine) { m.Ret(4096) })
	reg("_signal", func(m *Machine) { m.Ret(0) })
	reg("_sigaction", func(m *Machine) { m.Ret(0) })
	reg("_setlocale", func(m *Machine) { m.Ret(o.constCString("C")) })
	reg("_localeconv", func(m *Machine) {
		p := o.consts["lconv"]
		if p == 0 {
			p = m.malloc(64)
			m.w32(p, o.constCString("."))
			for i := uint32(4); i < 40; i += 4 {
				m.w32(p+i, o.constCString(""))
			}
			o.consts["lconv"] = p
		}
		m.Ret(p)
	})
	reg("_system", func(m *Machine) { m.Ret(0xffffffff) })
	// dlopen hands out one handle for the app itself; dlsym finds the
	// app's own exported symbols (Unity's Mono resolves P/Invoke plugin
	// functions this way) and then the functions Hopper implements.
	reg("_dlsym", func(m *Machine) {
		name := "_" + m.cstring(m.Arg(1))
		if v, ok := m.Exe.Symbols[name]; ok && v != 0 {
			m.Ret(v)
			return
		}
		if i, ok := m.importIdx[name]; ok && m.imports[i].fn != nil {
			m.Ret(m.imports[i].stub)
			return
		}
		if m.Trace {
			m.Log("ios: dlsym: no %s", name)
		}
		m.Ret(0)
	})
	reg("_dlopen", func(m *Machine) {
		if m.Arg(0) == 0 {
			// the app itself: old dyld answers RTLD_DEFAULT, and Mono
			// relies on that to fall back to its registered symbols
			m.Ret(0xfffffffe)
			return
		}
		m.Ret(0x7f000001)
	})
	reg("_dlclose", func(m *Machine) { m.Ret(0) })
	reg("_dlerror", func(m *Machine) { m.Ret(0) })
	reg("_backtrace", func(m *Machine) { m.Ret(0) })
	reg("_backtrace_symbols", func(m *Machine) { m.Ret(m.malloc(4)) })
	reg("_uname", func(m *Machine) {
		p := m.Arg(0)
		if m.Android != nil {
			// Linux's struct utsname: 6 fields of 65 bytes (Darwin's
			// 256-byte fields ran 890 bytes past an Android app's buffer:
			// Adobe AIR's stack check stopped it)
			clear(m.bytes(p, 6*65))
			for i, s := range []string{"Linux", "localhost", "3.4.0", "#1 SMP PREEMPT", "armv7l", "localdomain"} {
				putStr(p+uint32(i)*65, s)
			}
			m.Ret(0)
			return
		}
		// 5 fields of 256 bytes
		for i, s := range []string{"Darwin", "iPad", "13.0.0", "Darwin Kernel Version 13.0.0", "iPad2,1"} {
			putStr(p+uint32(i)*256, s)
		}
		m.Ret(0)
	})
	reg("_sysctlbyname", func(m *Machine) {
		name := m.cstring(m.Arg(0))
		out, lenp := m.Arg(1), m.Arg(2)
		val := ""
		var num uint32
		isNum := false
		switch name {
		case "hw.machine":
			val = "iPad2,1"
		case "hw.model":
			val = "K93AP"
		case "hw.ncpu", "hw.activecpu":
			num, isNum = 1, true
		case "hw.memsize", "hw.physmem", "hw.usermem":
			num, isNum = 512<<20, true
		case "hw.cpufrequency":
			num, isNum = 1000000000, true
		default:
			val = ""
		}
		if isNum {
			if out != 0 {
				m.w32(out, num)
			}
			if lenp != 0 {
				m.w32(lenp, 4)
			}
			m.Ret(0)
			return
		}
		if out != 0 {
			putStr(out, val)
		}
		if lenp != 0 {
			m.w32(lenp, uint32(len(val)+1))
		}
		m.Ret(0)
	})
	reg("_sysctl", func(m *Machine) {
		mib, n, oldp, oldlen := m.Arg(0), m.Arg(1), m.Arg(2), m.Arg(3)
		var name []uint32
		for i := uint32(0); i < n && i < 8; i++ {
			name = append(name, m.r32(mib+4*i))
		}
		put := func(b []byte) {
			if oldlen != 0 {
				have := m.r32(oldlen)
				if oldp != 0 && have > 0 {
					copy(m.bytes(oldp, min(have, uint32(len(b)))), b)
				}
				m.w32(oldlen, uint32(len(b)))
			}
			m.Ret(0)
		}
		u32 := func(v uint32) []byte { b := make([]byte, 4); putLE(b, v); return b }
		if len(name) >= 2 && name[0] == 6 { // CTL_HW
			switch name[1] {
			case 3, 25: // HW_NCPU, HW_AVAILCPU
				put(u32(1))
				return
			case 7: // HW_PAGESIZE
				put(u32(4096))
				return
			case 5, 6: // HW_PHYSMEM, HW_USERMEM
				put(u32(256 << 20))
				return
			case 24: // HW_MEMSIZE
				b := make([]byte, 8)
				putLE(b, 256<<20)
				put(b)
				return
			case 1, 2: // HW_MACHINE, HW_MODEL
				put([]byte("iPad2,1\x00"))
				return
			}
		}
		if oldp != 0 && oldlen != 0 {
			clear(m.bytes(oldp, min(m.r32(oldlen), 4)))
		}
		m.Ret(0)
	})
	errnoP := m.malloc(4)
	m.errnoP = errnoP
	reg("___error", func(m *Machine) { m.Ret(errnoP) })
	reg("_mach_host_self", func(m *Machine) { m.Ret(0x103) })
	reg("_mach_task_self", func(m *Machine) { m.Ret(0x103) })
	reg("_host_page_size", func(m *Machine) { m.w32(m.Arg(1), 4096); m.Ret(0) })
	reg("_host_statistics", func(m *Machine) {
		// vm_statistics: free, active, inactive, wire counts (pages)
		p := m.Arg(2)
		m.w32(p, 40000)
		m.w32(p+4, 20000)
		m.w32(p+8, 10000)
		m.w32(p+12, 10000)
		m.Ret(0)
	})
	reg("_mmap", func(m *Machine) {
		n, flags, fd := m.Arg(1), m.Arg(3), m.Arg(4)
		if n == 0 {
			m.Ret(0xffffffff) // MAP_FAILED
			return
		}
		var p uint32
		if a := m.Arg(0); flags&0x10 != 0 && a != 0 && uint64(a)+uint64(n) <= uint64(len(m.RAM)) {
			// MAP_FIXED over memory the app already has (Boehm's GC unmaps
			// and remaps heap pages so): fresh zero pages at that address
			p = a
			clear(m.bytes(p, n))
		} else {
			p = m.malloc(n)
		}
		if flags&0x1000 == 0 && fd > 2 { // a file: copy it in
			if f := m.files[fd-2]; f != nil {
				off := int(m.Arg(5))
				if off < len(f.data) {
					copy(m.bytes(p, n), f.data[off:])
				}
			}
		}
		m.Ret(p)
	})
	reg("_munmap", func(m *Machine) { m.free(m.Arg(0)); m.Ret(0) })
	// threads and locks: one thread, so these only keep the books
	ok0 := func(m *Machine) { m.Ret(0) }
	for _, n := range []string{"_pthread_mutex_init", "_pthread_mutex_lock", "_pthread_mutex_unlock", "_pthread_mutex_destroy",
		"_pthread_mutex_trylock", "_pthread_mutexattr_init", "_pthread_mutexattr_settype", "_pthread_mutexattr_destroy",
		"_pthread_cond_init", "_pthread_cond_signal", "_pthread_cond_broadcast", "_pthread_cond_destroy",
		"_pthread_attr_init", "_pthread_attr_destroy", "_pthread_attr_setdetachstate", "_pthread_attr_setstacksize",
		"_pthread_rwlock_init", "_pthread_rwlock_rdlock", "_pthread_rwlock_wrlock", "_pthread_rwlock_unlock",
		"_pthread_setname_np", "_pthread_detach", "_OSSpinLockLock", "_OSSpinLockUnlock",
		"_pthread_setspecific_noop"} {
		reg(n, ok0)
	}
	reg("_OSSpinLockTry", func(m *Machine) { m.Ret(1) })
	reg("_pthread_self", func(m *Machine) { m.Ret(0x1000) })
	reg("_pthread_main_np", func(m *Machine) { m.Ret(1) })
	// the main thread's stack: its top (highest address) and size, for
	// garbage collectors that scan it
	reg("_pthread_get_stackaddr_np", func(m *Machine) { m.Ret(stackTop) })
	reg("_pthread_get_stacksize_np", func(m *Machine) { m.Ret(stackSize) })
	reg("_pthread_attr_getstacksize", func(m *Machine) {
		if m.Arg(1) != 0 {
			m.w32(m.Arg(1), stackSize)
		}
		m.Ret(0)
	})
	reg("_mach_thread_self", func(m *Machine) { m.Ret(0x203) })
	// the task's threads: just the one
	reg("_task_threads", func(m *Machine) {
		list := m.malloc(4)
		m.w32(list, 0x203)
		if m.Arg(1) != 0 {
			m.w32(m.Arg(1), list)
		}
		if m.Arg(2) != 0 {
			m.w32(m.Arg(2), 1)
		}
		m.Ret(0)
	})
	reg("_thread_suspend", func(m *Machine) { m.Ret(0) })
	reg("_thread_resume", func(m *Machine) { m.Ret(0) })
	// thread_info: only the flavor's own words are written (the count is
	// the room the caller has, often THREAD_INFO_MAX = 1024, not the
	// size of its buffer: Boehm's collector passes a 10-word struct so).
	reg("_thread_info", func(m *Machine) {
		out, cnt := m.Arg(2), m.Arg(3)
		var n uint32
		switch m.Arg(1) {
		case 3: // THREAD_BASIC_INFO
			n = 10
		case 4: // THREAD_IDENTIFIER_INFO
			n = 6
		default:
			m.Ret(4) // KERN_INVALID_ARGUMENT
			return
		}
		if out == 0 || cnt == 0 || m.r32(cnt) < n {
			m.Ret(4)
			return
		}
		clear(m.bytes(out, n*4))
		if n == 10 {
			m.w32(out+24, 1) // run_state: TH_STATE_RUNNING
		} else {
			m.w32(out, m.Arg(0)) // thread_id
		}
		m.w32(cnt, n)
		m.Ret(0)
	})
	reg("_mach_port_deallocate", func(m *Machine) { m.Ret(0) })
	reg("_vm_deallocate", func(m *Machine) { m.free(m.Arg(1)); m.Ret(0) })
	reg("_mprotect", func(m *Machine) { m.Ret(0) })
	reg("_write", func(m *Machine) {
		fd, p, n := m.Arg(0), m.Arg(1), m.Arg(2)
		if (fd == 1 || fd == 2) && m.Trace {
			m.Log("ios: app wrote: %q", string(m.bytes(p, min(n, 512))))
		}
		m.Ret(n)
	})
	reg("_pthread_equal", func(m *Machine) { m.Ret(b2w(m.Arg(0) == m.Arg(1))) })
	reg("_pthread_once", func(m *Machine) {
		ctl, fn := m.Arg(0), m.Arg(1)
		if m.r32(ctl+4) == 0 && m.r32(ctl) != 0x0f0f0f0f {
			m.w32(ctl+4, 1)
			m.w32(ctl, 0x0f0f0f0f)
			m.Call(fn)
		}
		m.Ret(0)
	})
	// thread-specific data: a value per thread and key (it was one per key
	// for every thread, so IL2CPP took Unity's preload thread for the main
	// one, never registered it with its collector, and Boehm's GC aborted
	// with "Collecting from unknown thread": Finding Nemo)
	type tlsKey struct{ thread, key uint32 }
	keys := map[tlsKey]uint32{}
	var nextKey uint32 = 100
	reg("_pthread_key_delete", func(m *Machine) {
		for k := range keys {
			if k.key == m.Arg(0) {
				delete(keys, k)
			}
		}
		m.Ret(0)
	})
	reg("_pthread_key_create", func(m *Machine) { m.w32(m.Arg(0), nextKey); nextKey++; m.Ret(0) })
	reg("_pthread_getspecific", func(m *Machine) { m.Ret(keys[tlsKey{m.curThreadID(), m.Arg(0)}]) })
	reg("_pthread_setspecific", func(m *Machine) {
		k := tlsKey{m.curThreadID(), m.Arg(0)}
		if v := m.Arg(1); v != 0 {
			keys[k] = v
		} else {
			delete(keys, k)
		}
		m.Ret(0)
	})
	reg("_pthread_cond_wait", func(m *Machine) { m.stop("the app waited on a condition (threads aren't supported yet)") })
	reg("_pthread_create", func(m *Machine) {
		m.Log("ios: pthread_create: running the thread's function now")
		if m.Arg(0) != 0 {
			m.w32(m.Arg(0), 0x2000)
		}
		m.Call(m.Arg(2), m.Arg(3))
		m.Ret(0)
	})
	reg("_pthread_join", ok0)
	reg("_sched_yield", ok0)
	// C++ runtime bits
	guard := func(m *Machine) {
		g := m.Arg(0)
		if m.r8(g) != 0 {
			m.Ret(0)
			return
		}
		m.Ret(1)
	}
	reg("___cxa_guard_acquire", guard)
	reg("___cxa_guard_release", func(m *Machine) { m.w8(m.Arg(0), 1) })
	reg("___cxa_guard_abort", func(m *Machine) {})
	reg("___cxa_pure_virtual", func(m *Machine) { m.stop("a pure virtual C++ function was called") })
	reg("___cxa_allocate_exception", func(m *Machine) { m.Ret(m.malloc(m.Arg(0) + 64)) })
	reg("___cxa_throw", func(m *Machine) { m.stop("the app threw a C++ exception") })
	reg("___cxa_rethrow", func(m *Machine) { m.stop("the app rethrew a C++ exception") })
	reg("___cxa_begin_catch", func(m *Machine) { m.Ret(m.Arg(0)) })
	reg("___cxa_end_catch", func(m *Machine) {})
	reg("___cxa_get_exception_ptr", func(m *Machine) { m.Ret(m.Arg(0)) })
	reg("__ZSt9terminatev", func(m *Machine) { m.stop("std::terminate") })
	reg("__ZSt17__throw_bad_allocv", func(m *Machine) { m.stop("out of memory (std::bad_alloc)") })
	reg("__ZSt20__throw_length_errorPKc", func(m *Machine) { m.stop("std::length_error: " + m.cstring(m.Arg(0))) })
	reg("__ZSt20__throw_out_of_rangePKc", func(m *Machine) { m.stop("std::out_of_range: " + m.cstring(m.Arg(0))) })
	newOp := func(m *Machine) { m.Ret(m.malloc(m.Arg(0))) }
	reg("__Znwm", newOp)
	reg("__Znam", newOp)
	reg("__Znwj", newOp)
	reg("__Znaj", newOp)
	delOp := func(m *Machine) { m.free(m.Arg(0)) }
	reg("__ZdlPv", delOp)
	reg("__ZdaPv", delOp)
	// exceptions are set up with setjmp/longjmp-style frames; registering
	// them is harmless as long as nothing throws
	reg("__Unwind_SjLj_Register", func(m *Machine) {})
	reg("__Unwind_SjLj_Unregister", func(m *Machine) {})
	reg("__Unwind_SjLj_Resume", func(m *Machine) { m.stop("an exception unwound through the app") })
	reg("___gxx_personality_sj0", func(m *Machine) { m.Ret(0) })
	reg("___objc_personality_v0", func(m *Machine) { m.Ret(0) })
	reg("_setjmp", func(m *Machine) {
		buf := m.Arg(0)
		c := m.CPU
		for i := 4; i <= 14; i++ {
			m.w32(buf+uint32(i-4)*4, c.R[i])
		}
		m.Ret(0)
	})
	reg("__setjmp", m.importFn("_setjmp"))
	reg("_longjmp", func(m *Machine) {
		buf, v := m.Arg(0), m.Arg(1)
		c := m.CPU
		for i := 4; i <= 14; i++ {
			c.R[i] = m.r32(buf + uint32(i-4)*4)
		}
		if v == 0 {
			v = 1
		}
		c.R[0] = v
		c.Jump(c.R[14])
	})
	reg("__longjmp", m.importFn("_longjmp"))
	reg("_sigsetjmp", m.importFn("_setjmp"))
	reg("_siglongjmp", m.importFn("_longjmp"))
	// blocks
	dataSymbols["__NSConcreteStackBlock"] = func(m *Machine) uint32 { return o.blockClass("__NSStackBlock__") }
	dataSymbols["__NSConcreteGlobalBlock"] = func(m *Machine) uint32 { return o.blockClass("__NSGlobalBlock__") }
	dataSymbols["__NSConcreteMallocBlock"] = func(m *Machine) uint32 { return o.blockClass("__NSMallocBlock__") }
	reg("__Block_object_assign", func(m *Machine) {
		dst, src, flags := m.Arg(0), m.Arg(1), m.Arg(2)
		if flags&3 == 3 || flags&3 == 1 { // object or block
			if flags&7 == 7 {
				m.w32(dst, src)
				return
			}
			if flags&8 != 0 { // __block variable
				m.w32(dst, src)
				return
			}
			m.w32(dst, o.retain(src))
			return
		}
		m.w32(dst, src)
	})
	reg("__Block_object_dispose", func(m *Machine) {
		if m.Arg(1)&3 == 3 && m.Arg(1)&8 == 0 {
			o.release(m.Arg(0))
		}
	})
	reg("__Block_copy", func(m *Machine) { m.Ret(o.copyBlock(m.Arg(0))) })
	reg("__Block_release", func(m *Machine) { o.release(m.Arg(0)) })
	// stdio
	registerStdio(m)
	_ = filepath.Join
	_ = io.EOF
	_ = os.Stderr
}

// importFn returns an already-registered import's function (for aliases).
func (m *Machine) importFn(name string) HostFunc {
	return func(m *Machine) {
		i, ok := m.importIdx[name]
		if !ok || m.imports[i].fn == nil {
			m.stop(name + " is not implemented")
			return
		}
		m.imports[i].fn(m)
	}
}

// runeType gives the ctype class bits Darwin uses (_CTYPE_A etc.).
func runeType(r rune) uint32 {
	const (
		ctA = 0x100
		ctC = 0x200
		ctD = 0x400
		ctG = 0x800
		ctL = 0x1000
		ctP = 0x2000
		ctS = 0x4000
		ctU = 0x8000
		ctX = 0x10000
		ctB = 0x20000
		ctR = 0x40000
	)
	var t uint32
	if r < 0 || r > 0x10ffff {
		return 0
	}
	if unicode.IsLetter(r) {
		t |= ctA
	}
	if unicode.IsControl(r) {
		t |= ctC
	}
	if r >= '0' && r <= '9' {
		t |= ctD | ctX
	}
	if r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F' {
		t |= ctX
	}
	if unicode.IsLower(r) {
		t |= ctL
	}
	if unicode.IsUpper(r) {
		t |= ctU
	}
	if unicode.IsPunct(r) || unicode.IsSymbol(r) {
		t |= ctP
	}
	if unicode.IsSpace(r) {
		t |= ctS
	}
	if r == ' ' || r == '\t' {
		t |= ctB
	}
	if unicode.IsPrint(r) {
		t |= ctR
		if r != ' ' {
			t |= ctG
		}
	}
	return t
}

func parseCInt(s string, base int) (int64, int) {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n') {
		i++
	}
	start := i
	neg := false
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		neg = s[i] == '-'
		i++
	}
	if (base == 0 || base == 16) && i+1 < len(s) && s[i] == '0' && (s[i+1] == 'x' || s[i+1] == 'X') {
		base = 16
		i += 2
	} else if base == 0 && i < len(s) && s[i] == '0' {
		base = 8
	} else if base == 0 {
		base = 10
	}
	var v int64
	digits := 0
	for i < len(s) {
		c := s[i]
		var d int
		switch {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case c >= 'a' && c <= 'z':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'Z':
			d = int(c-'A') + 10
		default:
			d = 99
		}
		if d >= base {
			break
		}
		v = v*int64(base) + int64(d)
		i++
		digits++
	}
	if digits == 0 {
		return 0, 0
	}
	_ = start
	if neg {
		v = -v
	}
	return v, i
}

func parseCFloat(s string) (float64, int) {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n') {
		i++
	}
	best, bestN := 0.0, 0
	for e := len(s); e > i; e-- {
		if v, err := strconv.ParseFloat(s[i:e], 64); err == nil {
			best, bestN = v, e
			break
		}
	}
	return best, bestN
}

func strftime(f string, t time.Time) string {
	var sb strings.Builder
	for i := 0; i < len(f); i++ {
		if f[i] != '%' || i+1 >= len(f) {
			sb.WriteByte(f[i])
			continue
		}
		i++
		switch f[i] {
		case 'Y':
			sb.WriteString(t.Format("2006"))
		case 'y':
			sb.WriteString(t.Format("06"))
		case 'm':
			sb.WriteString(t.Format("01"))
		case 'd':
			sb.WriteString(t.Format("02"))
		case 'e':
			sb.WriteString(t.Format("_2"))
		case 'H':
			sb.WriteString(t.Format("15"))
		case 'I':
			sb.WriteString(t.Format("03"))
		case 'M':
			sb.WriteString(t.Format("04"))
		case 'S':
			sb.WriteString(t.Format("05"))
		case 'p':
			sb.WriteString(t.Format("PM"))
		case 'b', 'h':
			sb.WriteString(t.Format("Jan"))
		case 'B':
			sb.WriteString(t.Format("January"))
		case 'a':
			sb.WriteString(t.Format("Mon"))
		case 'A':
			sb.WriteString(t.Format("Monday"))
		case 'Z':
			sb.WriteString("UTC")
		case 'z':
			sb.WriteString("+0000")
		case 'j':
			sb.WriteString(fmt.Sprintf("%03d", t.YearDay()))
		case '%':
			sb.WriteByte('%')
		default:
			sb.WriteByte('%')
			sb.WriteByte(f[i])
		}
	}
	return sb.String()
}

// fillBytes sets every byte of b to c. Apps clear megabytes a frame this
// way (Hot Wheels' Array.Clear calls: some 85 MB a frame), and a plain
// loop does about 3.5 GB/s where clear and doubling copies do 35-50.
func fillBytes(b []byte, c byte) {
	if len(b) < 64 {
		for i := range b {
			b[i] = c
		}
		return
	}
	if c == 0 {
		clear(b)
		return
	}
	b[0] = c
	for k := 1; k < len(b); k *= 2 {
		copy(b[k:], b[:k])
	}
}
