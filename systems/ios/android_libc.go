package ios

import (
	"bufio"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"math"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
)

// registerAndroid adds Android's own functions (bionic, liblog, zlib...)
// that iOS does not have, and Android's spellings of shared ones.
func registerAndroid(m *Machine) {
	reg := m.Register
	ret0 := func(m *Machine) { m.Ret(0) }
	retM1 := func(m *Machine) { m.w32(m.errnoP, 38); m.Ret(^uint32(0)) } // ENOSYS
	alias := func(android, ios string) { reg("_"+android, m.importFn("_"+ios)) }

	// ---- bionic's variables ----
	// stdin, stdout and stderr: three 84-byte FILEs in a row (__sF)
	sF := m.malloc(3 * 84)
	for i, std := range []int{0, 1, 2} {
		m.w32(sF+uint32(i)*84, m.fileID(&cFile{std: std}))
	}
	androidData["__sF"] = func(m *Machine) uint32 { return sF }
	guard := m.malloc(4)
	m.w32(guard, 0x5a3c9e17)
	androidData["__stack_chk_guard"] = func(m *Machine) uint32 { return guard }
	page := m.malloc(4)
	m.w32(page, 4096)
	androidData["__page_size"] = func(m *Machine) uint32 { return page }
	env := m.malloc(4) // an empty environment
	envp := m.malloc(4)
	m.w32(envp, env)
	androidData["environ"] = func(m *Machine) uint32 { return envp }
	// bionic's ctype tables: _ctype_ is 1+256 class bytes (OpenBSD's
	// layout, indexed from -1); the case tables are 1+256 shorts
	ctype := m.malloc(257)
	for c := 0; c < 256; c++ {
		var v byte
		r := rune(c)
		if c < 128 {
			if unicode.IsUpper(r) {
				v |= 0x01
			}
			if unicode.IsLower(r) {
				v |= 0x02
			}
			if unicode.IsDigit(r) {
				v |= 0x04
			}
			if unicode.IsSpace(r) {
				v |= 0x08
			}
			if unicode.IsPunct(r) || unicode.IsSymbol(r) {
				v |= 0x10
			}
			if c < 32 || c == 127 {
				v |= 0x20
			}
			if strings.ContainsRune("0123456789abcdefABCDEF", r) {
				v |= 0x40
			}
			if c == ' ' {
				v |= 0x80
			}
		}
		m.w8(ctype+1+uint32(c), v)
	}
	// (_ctype_ and the two case tables are pointers to their tables, not
	// the tables: code loads the symbol's word and indexes from that.
	// Given the table itself, its first bytes were taken for the pointer
	// and whatever memory lay there for the classes: harmless while that
	// memory was empty, and a loop skipping "spaces" for ever once it
	// wasn't: Hot Wheels hung now and then while loading.)
	ptrTo := func(v uint32) uint32 {
		p := m.malloc(4)
		m.w32(p, v)
		return p
	}
	ctypeP := ptrTo(ctype)
	androidData["_ctype_"] = func(m *Machine) uint32 { return ctypeP }
	caseTab := func(f func(rune) rune) uint32 {
		t := m.malloc(257 * 2)
		m.w16(t, 0xffff)
		for c := 0; c < 256; c++ {
			v := rune(c)
			if c < 128 {
				v = f(v)
			}
			m.w16(t+2+uint32(c)*2, uint16(v))
		}
		return t + 2
	}
	lower, upper := caseTab(unicode.ToLower), caseTab(unicode.ToUpper)
	lowerP, upperP := ptrTo(lower-2), ptrTo(upper-2)
	androidData["_tolower_tab_"] = func(m *Machine) uint32 { return lowerP }
	androidData["_toupper_tab_"] = func(m *Machine) uint32 { return upperP }

	// ---- bionic's spellings ----
	// pthread_once_t is one int, 0 until done (Darwin's is a larger struct)
	reg("_pthread_once", func(m *Machine) {
		if ctl := m.Arg(0); m.r32(ctl) == 0 {
			m.w32(ctl, 1)
			m.Call(m.Arg(1))
		}
		m.Ret(0)
	})
	reg("___errno", func(m *Machine) { m.Ret(m.errnoP) })
	reg("___stack_chk_fail", func(m *Machine) { m.stop("the app's stack was overwritten") })
	reg("___aeabi_memcpy", m.importFn("_memcpy"))
	reg("___aeabi_memcpy4", m.importFn("_memcpy"))
	reg("___aeabi_memcpy8", m.importFn("_memcpy"))
	reg("___aeabi_memmove", m.importFn("_memmove"))
	reg("___aeabi_memmove4", m.importFn("_memmove"))
	reg("___aeabi_memmove8", m.importFn("_memmove"))
	// __aeabi_memset(dest, n, c): the count before the value
	memset := func(m *Machine) {
		d, n, c := m.Arg(0), m.Arg(1), byte(m.Arg(2))
		if m.ok(d, n) {
			fillBytes(m.RAM[d:d+n], c)
		}
	}
	reg("___aeabi_memset", memset)
	reg("___aeabi_memset4", memset)
	reg("___aeabi_memset8", memset)
	reg("___aeabi_memclr", func(m *Machine) {
		if d, n := m.Arg(0), m.Arg(1); m.ok(d, n) {
			clear(m.RAM[d : d+n])
		}
	})
	reg("___aeabi_memclr4", m.importFn("___aeabi_memclr"))
	reg("___aeabi_memclr8", m.importFn("___aeabi_memclr"))
	reg("___aeabi_atexit", ret0)
	reg("___cxa_finalize", ret0)
	reg("___google_potentially_blocking_region_begin", ret0)
	reg("___google_potentially_blocking_region_end", ret0)
	reg("___pthread_cleanup_push", ret0)
	reg("___pthread_cleanup_pop", ret0)
	reg("___isfinitef", func(m *Machine) {
		f := m.ArgF(0)
		m.Ret(b2u(f == f && f-f == 0))
	})
	reg("___assert2", func(m *Machine) {
		m.stop("assertion failed: " + m.cstring(m.Arg(3)) + " (" + m.cstring(m.Arg(0)) + ")")
	})
	reg("_bsd_signal", ret0)
	reg("_memalign", func(m *Machine) { m.Ret(m.memalign(m.Arg(0), m.Arg(1))) })
	alias("dlmalloc", "malloc")
	reg("_gettid", func(m *Machine) { m.Ret(tidBase + m.curThreadID()) })
	reg("_getpriority", ret0)
	reg("_setpriority", ret0)
	reg("_prctl", ret0)
	reg("_sched_get_priority_max", func(m *Machine) { m.Ret(99) })
	reg("_sched_get_priority_min", func(m *Machine) { m.Ret(1) })
	reg("_sched_getparam", func(m *Machine) { // priority 0 (SCHED_OTHER)
		if p := m.Arg(1); p != 0 {
			m.w32(p, 0)
		}
		m.Ret(0)
	})
	// syslog goes where the app's other log lines go; sync has nothing to do
	reg("_openlog", func(m *Machine) { m.Ret(0) })
	reg("_closelog", func(m *Machine) { m.Ret(0) })
	reg("_syslog", func(m *Machine) {
		if m.Trace {
			m.Log("android: syslog: %s", m.cformat(m.cstring(m.Arg(1)), &varargs{m: m, idx: 2}, false))
		}
		m.Ret(0)
	})
	reg("_sync", func(m *Machine) { m.Ret(0) })
	reg("_pthread_setschedparam", ret0)
	reg("_pthread_kill", ret0)
	reg("_tkill", ret0)
	reg("_kill", ret0)
	reg("_raise", func(m *Machine) { m.stop("the app raised signal " + itoa32(m.Arg(0))) })
	reg("_ptrace", retM1)
	reg("_fork", retM1)
	reg("_execl", retM1)
	reg("_execv", retM1)
	reg("_execve", retM1)
	reg("_waitpid", retM1)
	reg("_syscall", func(m *Machine) {
		switch m.Arg(0) {
		case 224: // gettid
			m.Ret(tidBase + m.curThreadID())
		case 0xf0002: // cacheflush: new code was written
			m.codeWritten(m.Arg(1), m.Arg(2))
			m.Ret(0)
		default:
			retM1(m)
		}
	})
	flush := func(m *Machine) { m.codeWritten(m.Arg(0), m.Arg(1)); m.Ret(0) }
	reg("_cacheflush", flush)
	reg("___clear_cache", flush)
	reg("_madvise", ret0)
	// sysconf with bionic's numbering
	reg("_sysconf", func(m *Machine) {
		v, ok := map[uint32]uint32{0x06: 100, 0x07: 1024, 0x27: 4096, 0x28: 4096, 0x0b: 1024, 0x60: uint32(m.cpus()), 0x61: uint32(m.cpus()),
			0x62: 1856000 / 4, 0x63: 600000 / 4, 0x00: 0x20000, 0x01: 256, 0x02: 100, 0x03: 0x40000}[m.Arg(0)]
		if !ok {
			m.w32(m.errnoP, 22)
			m.Ret(^uint32(0))
			return
		}
		m.Ret(v)
	})
	reg("_getpagesize", func(m *Machine) { m.Ret(4096) })
	// clock_gettime(clock, timespec): the real-time clock follows the
	// emulated clock from the wall time at start; the others count from 0
	reg("_clock_gettime", func(m *Machine) {
		t := m.clock()
		if m.Arg(0) == 0 { // CLOCK_REALTIME
			t += float64(m.start.UnixNano()) / 1e9
		}
		sec := math.Floor(t)
		m.w32(m.Arg(1), uint32(sec))
		m.w32(m.Arg(1)+4, uint32((t-sec)*1e9))
		m.Ret(0)
	})
	reg("_clock_getres", func(m *Machine) {
		if p := m.Arg(1); p != 0 {
			m.w32(p, 0)
			m.w32(p+4, 1)
		}
		m.Ret(0)
	})
	reg("_mremap", func(m *Machine) {
		old, oldN, newN := m.Arg(0), m.Arg(1), m.Arg(2)
		p := m.malloc(newN)
		if p != 0 && m.ok(old, min(oldN, newN)) {
			copy(m.RAM[p:p+min(oldN, newN)], m.RAM[old:old+min(oldN, newN)])
		}
		m.Ret(p)
	})
	// pthread_attr_t is bionic's 24 bytes: flags, stack_base, stack_size,
	// guard_size, sched_policy, sched_priority
	reg("_pthread_attr_init", func(m *Machine) {
		a := m.Arg(0)
		clear(m.bytes(a, 24))
		m.w32(a+8, 1<<20)
		m.w32(a+12, 4096)
		m.Ret(0)
	})
	reg("_pthread_attr_destroy", ret0)
	// thread-specific values, each thread its own (Mono keeps the running
	// thread's MonoThread there)
	// They live in the app's own memory, a table for each thread (its id
	// in the word before it), and the processor's thread register
	// (TPIDRURO, as on Android) holds the running thread's table
	// (androidThreadCells): Unity and Mono ask thousands of times a frame,
	// so reading one is a few instructions of the app's own kind (which
	// the translator does in place) rather than a call out to Hopper, and
	// each processor has its own.
	m.tlsOn = true
	m.androidThreadCells()
	inRange := func(k uint32) bool { return k < androidKeys }
	reg("_pthread_getspecific", func(m *Machine) {
		if k := m.Arg(0); inRange(k) {
			m.Ret(m.r32(m.tlsTable(m.curThreadID()) + 4*k))
			return
		}
		m.Ret(0)
	})
	reg("_pthread_setspecific", func(m *Machine) {
		if k := m.Arg(0); inRange(k) {
			m.w32(m.tlsTable(m.curThreadID())+4*k, m.Arg(1))
			m.Ret(0)
			return
		}
		m.Ret(22) // EINVAL
	})
	// pthread_getspecific(key): the table's entry
	m.guestRoutine("_pthread_getspecific",
		0xee1d1f70, // mrc p15, 0, r1, c13, c0, 3: the running thread's table
		0xe7910100, // ldr r0, [r1, r0, lsl #2]
		0xe12fff1e, // bx lr
	)
	// pthread_self()
	m.guestRoutine("_pthread_self",
		0xee1d0f70, // mrc p15, 0, r0, c13, c0, 3
		0xe5100004, // ldr r0, [r0, #-4]: its id
		0xe12fff1e, // bx lr
	)
	m.guestMem()
	m.guestAlloc()
	// mutexes: free ones taken and ones taken once let go of here (see
	// mxCount in threads.go); the rest in Hopper
	m.guestRoutine("_pthread_mutex_lock", guestMutexLock...)
	m.guestRoutine("_pthread_mutex_unlock", guestMutexUnlock...)
	reg("_pthread_attr_setstacksize", func(m *Machine) { m.w32(m.Arg(0)+8, m.Arg(1)); m.Ret(0) })
	reg("_pthread_attr_getstacksize", func(m *Machine) { m.w32(m.Arg(1), m.r32(m.Arg(0)+8)); m.Ret(0) })
	reg("_pthread_attr_setstack", func(m *Machine) { m.w32(m.Arg(0)+4, m.Arg(1)); m.w32(m.Arg(0)+8, m.Arg(2)); m.Ret(0) })
	reg("_pthread_attr_setdetachstate", func(m *Machine) { m.w32(m.Arg(0), m.Arg(1)); m.Ret(0) })
	reg("_pthread_attr_getdetachstate", func(m *Machine) { m.w32(m.Arg(1), m.r32(m.Arg(0))&1); m.Ret(0) })
	reg("_pthread_attr_setschedpolicy", func(m *Machine) { m.w32(m.Arg(0)+16, m.Arg(1)); m.Ret(0) })
	reg("_pthread_attr_getschedpolicy", func(m *Machine) { m.w32(m.Arg(1), m.r32(m.Arg(0)+16)); m.Ret(0) })
	reg("_pthread_attr_setschedparam", func(m *Machine) { m.w32(m.Arg(0)+20, m.r32(m.Arg(1))); m.Ret(0) })
	reg("_pthread_attr_getschedparam", func(m *Machine) { m.w32(m.Arg(1), m.r32(m.Arg(0)+20)); m.Ret(0) })
	reg("_pthread_attr_setguardsize", ret0)
	reg("_pthread_attr_setscope", ret0)
	reg("_pthread_getattr_np", func(m *Machine) {
		a := m.Arg(1)
		base, size := uint32(stackTop), uint32(stackSize)
		for _, t := range m.threads {
			if t.id == m.Arg(0) {
				base, size = t.stack+t.stackN, t.stackN
			}
		}
		clear(m.bytes(a, 24))
		m.w32(a+4, base-size) // bionic: flags, stack_base, stack_size, guard_size...
		m.w32(a+8, size)
		m.Ret(0)
	})
	reg("_pthread_attr_getstack", func(m *Machine) {
		a := m.Arg(0)
		m.w32(m.Arg(1), m.r32(a+4))
		m.w32(m.Arg(2), m.r32(a+8))
		m.Ret(0)
	})
	reg("_getrusage", func(m *Machine) { clear(m.bytes(m.Arg(1), 72)); m.Ret(0) })
	reg("_getresuid", func(m *Machine) {
		for i := 0; i < 3; i++ {
			m.w32(m.Arg(i), 10123)
		}
		m.Ret(0)
	})
	reg("_setresuid", ret0)
	reg("_getpwuid", ret0)
	reg("_getpwnam", ret0)
	reg("_getgrgid", ret0)
	reg("_getgrnam", ret0)
	reg("_umask", func(m *Machine) { m.Ret(0o22) })
	reg("_chmod", ret0)
	reg("_flock", ret0)
	reg("_isatty", ret0)
	reg("_setitimer", ret0)
	reg("_sigsuspend", retM1)
	reg("_lrand48", m.importFn("_rand"))
	reg("_srand48", ret0)
	reg("_div", func(m *Machine) { // returns a struct in r0, r1
		a, b := int32(m.Arg(0)), int32(m.Arg(1))
		if b == 0 {
			m.Ret64(0)
			return
		}
		m.Ret64(uint64(uint32(a/b)) | uint64(uint32(a%b))<<32)
	})
	reg("_memmem", func(m *Machine) {
		h, hn, n, nn := m.Arg(0), m.Arg(1), m.Arg(2), m.Arg(3)
		if nn == 0 {
			m.Ret(h)
			return
		}
		if !m.ok(h, hn) || !m.ok(n, nn) {
			m.Ret(0)
			return
		}
		if i := bytes.Index(m.RAM[h:h+hn], m.RAM[n:n+nn]); i >= 0 {
			m.Ret(h + uint32(i))
			return
		}
		m.Ret(0)
	})
	reg("_strsep", func(m *Machine) {
		pp := m.Arg(0)
		s := m.r32(pp)
		if s == 0 {
			m.Ret(0)
			return
		}
		delim := m.cstring(m.Arg(1))
		for p := s; ; p++ {
			c := m.r8(p)
			if c == 0 {
				m.w32(pp, 0)
				break
			}
			if strings.IndexByte(delim, c) >= 0 {
				m.w8(p, 0)
				m.w32(pp, p+1)
				break
			}
		}
		m.Ret(s)
	})
	reg("_strtok_r", func(m *Machine) {
		s, delim, save := m.Arg(0), m.cstring(m.Arg(1)), m.Arg(2)
		if s == 0 {
			s = m.r32(save)
		}
		for s != 0 && m.r8(s) != 0 && strings.IndexByte(delim, m.r8(s)) >= 0 {
			s++
		}
		if s == 0 || m.r8(s) == 0 {
			m.w32(save, s)
			m.Ret(0)
			return
		}
		e := s
		for m.r8(e) != 0 && strings.IndexByte(delim, m.r8(e)) < 0 {
			e++
		}
		if m.r8(e) != 0 {
			m.w8(e, 0)
			e++
		}
		m.w32(save, e)
		m.Ret(s)
	})
	reg("_strxfrm", func(m *Machine) {
		s := m.cstring(m.Arg(1))
		if n := m.Arg(2); uint32(len(s)) < n {
			copy(m.bytes(m.Arg(0), uint32(len(s))+1), s+"\x00")
		}
		m.Ret(uint32(len(s)))
	})
	for _, f := range []struct {
		n string
		f func(rune) bool
	}{{"isalnum", func(r rune) bool { return r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)) }},
		{"isalpha", func(r rune) bool { return r < 128 && unicode.IsLetter(r) }},
		{"isspace", func(r rune) bool { return r < 128 && unicode.IsSpace(r) }},
		{"isxdigit", func(r rune) bool { return strings.ContainsRune("0123456789abcdefABCDEF", r) }},
		{"iscntrl", func(r rune) bool { return r < 32 || r == 127 }},
		{"isprint", func(r rune) bool { return r >= 32 && r < 127 }},
		{"isgraph", func(r rune) bool { return r > 32 && r < 127 }},
		{"ispunct", func(r rune) bool { return r > 32 && r < 127 && !unicode.IsLetter(r) && !unicode.IsDigit(r) }},
		{"isupper", func(r rune) bool { return r >= 'A' && r <= 'Z' }},
		{"islower", func(r rune) bool { return r >= 'a' && r <= 'z' }}} {
		f := f
		reg("_"+f.n, func(m *Machine) { m.Ret(b2u(f.f(rune(m.Arg(0))))) })
	}

	// ---- wide characters (wchar_t is 32 bits on Android) ----
	reg("_btowc", func(m *Machine) {
		if c := int32(m.Arg(0)); c < 0 || c > 127 {
			m.Ret(^uint32(0))
		} else {
			m.Ret(uint32(c))
		}
	})
	reg("_wctob", func(m *Machine) {
		if c := m.Arg(0); c > 127 {
			m.Ret(^uint32(0))
		} else {
			m.Ret(c)
		}
	})
	reg("_mbrtowc", func(m *Machine) {
		pwc, s, n := m.Arg(0), m.Arg(1), m.Arg(2)
		if s == 0 {
			m.Ret(0)
			return
		}
		b := m.bytes(s, min(n, 4))
		r, size := decodeRune(b)
		if size == 0 {
			m.Ret(^uint32(1)) // incomplete
			return
		}
		if pwc != 0 {
			m.w32(pwc, uint32(r))
		}
		if r == 0 {
			m.Ret(0)
			return
		}
		m.Ret(uint32(size))
	})
	reg("_wcrtomb", func(m *Machine) {
		s := string(rune(m.Arg(1)))
		if d := m.Arg(0); d != 0 {
			copy(m.bytes(d, uint32(len(s))), s)
		}
		m.Ret(uint32(len(s)))
	})
	reg("_wcslen", func(m *Machine) {
		n := uint32(0)
		for p := m.Arg(0); m.r32(p) != 0; p += 4 {
			n++
		}
		m.Ret(n)
	})
	reg("_wcscoll", func(m *Machine) {
		a, b := m.Arg(0), m.Arg(1)
		for {
			x, y := m.r32(a), m.r32(b)
			if x != y || x == 0 {
				m.Ret(uint32(int32(x) - int32(y)))
				return
			}
			a, b = a+4, b+4
		}
	})
	reg("_wcsxfrm", func(m *Machine) {
		d, s, n := m.Arg(0), m.Arg(1), m.Arg(2)
		l := uint32(0)
		for m.r32(s+l*4) != 0 {
			l++
		}
		if l < n {
			copy(m.bytes(d, (l+1)*4), m.bytes(s, (l+1)*4))
		}
		m.Ret(l)
	})
	reg("_wcstombs", func(m *Machine) {
		d, s, n := m.Arg(0), m.Arg(1), m.Arg(2)
		var b strings.Builder
		for p := s; m.r32(p) != 0; p += 4 {
			b.WriteRune(rune(m.r32(p)))
		}
		out := b.String()
		if d != 0 {
			k := min(uint32(len(out)), n)
			copy(m.bytes(d, k), out)
			if k < n {
				m.w8(d+k, 0)
			}
			m.Ret(k)
			return
		}
		m.Ret(uint32(len(out)))
	})
	reg("_wcsftime", ret0)
	reg("_wmemchr", func(m *Machine) {
		s, c, n := m.Arg(0), m.Arg(1), m.Arg(2)
		for i := uint32(0); i < n; i++ {
			if m.r32(s+i*4) == c {
				m.Ret(s + i*4)
				return
			}
		}
		m.Ret(0)
	})
	reg("_wmemcpy", func(m *Machine) {
		d, s, n := m.Arg(0), m.Arg(1), m.Arg(2)*4
		if m.ok(d, n) && m.ok(s, n) {
			copy(m.RAM[d:d+n], m.RAM[s:s+n])
		}
		m.Ret(d)
	})
	reg("_wmemmove", m.importFn("_wmemcpy"))
	reg("_wmemcmp", func(m *Machine) {
		a, b, n := m.Arg(0), m.Arg(1), m.Arg(2)
		for i := uint32(0); i < n; i++ {
			x, y := int32(m.r32(a+i*4)), int32(m.r32(b+i*4))
			if x != y {
				if x < y {
					m.Ret(0xffffffff)
				} else {
					m.Ret(1)
				}
				return
			}
		}
		m.Ret(0)
	})
	reg("_wmemset", func(m *Machine) {
		d, c, n := m.Arg(0), m.Arg(1), m.Arg(2)
		for i := uint32(0); i < n; i++ {
			m.w32(d+i*4, c)
		}
		m.Ret(d)
	})
	reg("_towlower", func(m *Machine) { m.Ret(uint32(unicode.ToLower(rune(m.Arg(0))))) })
	reg("_towupper", func(m *Machine) { m.Ret(uint32(unicode.ToUpper(rune(m.Arg(0))))) })
	// the wide-character classes, one call each
	for name, f := range map[string]func(rune) bool{
		"alnum":  func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) },
		"alpha":  unicode.IsLetter,
		"blank":  func(r rune) bool { return r == ' ' || r == '\t' },
		"cntrl":  unicode.IsControl,
		"digit":  func(r rune) bool { return r >= '0' && r <= '9' },
		"graph":  func(r rune) bool { return unicode.IsGraphic(r) && !unicode.IsSpace(r) },
		"lower":  unicode.IsLower,
		"print":  unicode.IsPrint,
		"punct":  unicode.IsPunct,
		"space":  unicode.IsSpace,
		"upper":  unicode.IsUpper,
		"xdigit": func(r rune) bool { return r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F' },
	} {
		f := f
		reg("_isw"+name, func(m *Machine) { m.Ret(b2u(f(rune(m.Arg(0))))) })
	}
	wctypes := []string{"", "alnum", "alpha", "blank", "cntrl", "digit", "graph", "lower", "print", "punct", "space", "upper", "xdigit"}
	reg("_wctype", func(m *Machine) {
		n := m.cstring(m.Arg(0))
		for i, w := range wctypes {
			if w == n && i > 0 {
				m.Ret(uint32(i))
				return
			}
		}
		m.Ret(0)
	})
	reg("_iswctype", func(m *Machine) {
		r, t := rune(m.Arg(0)), m.Arg(1)
		var ok bool
		switch int(t) {
		case 1:
			ok = unicode.IsLetter(r) || unicode.IsDigit(r)
		case 2:
			ok = unicode.IsLetter(r)
		case 3:
			ok = r == ' ' || r == '\t'
		case 4:
			ok = unicode.IsControl(r)
		case 5:
			ok = r >= '0' && r <= '9'
		case 6:
			ok = unicode.IsGraphic(r) && !unicode.IsSpace(r)
		case 7:
			ok = unicode.IsLower(r)
		case 8:
			ok = unicode.IsPrint(r)
		case 9:
			ok = unicode.IsPunct(r) || unicode.IsSymbol(r)
		case 10:
			ok = unicode.IsSpace(r)
		case 11:
			ok = unicode.IsUpper(r)
		case 12:
			ok = strings.ContainsRune("0123456789abcdefABCDEF", r)
		}
		m.Ret(b2u(ok))
	})
	reg("_getwc", func(m *Machine) { m.Ret(^uint32(0)) })
	reg("_ungetwc", func(m *Machine) { m.Ret(^uint32(0)) })
	reg("_putwc", func(m *Machine) { m.Ret(m.Arg(0)) })

	// ---- semaphores (sem_t: one word, the count) ----
	// sem_wait that gives up says EINTR, so the caller (Unity retries on it)
	// waits again; sem_timedwait says ETIMEDOUT; sem_trywait EAGAIN.
	// (EAGAIN from sem_wait made Unity log "Failed to wait on a semaphore"
	// and go on as if it had been posted.)
	semWait := func(m *Machine, try bool, errno uint32) {
		p := m.Arg(0)
		var start time.Time
		for tries := 0; ; tries++ {
			if v := m.r32(p); v > 0 {
				m.w32(p, v-1)
				m.Ret(0)
				return
			}
			if try || m.givesUp(tries, &start) {
				break
			}
			if m.curThread != nil {
				if m.waitOn(p, 0.25) {
					return
				}
				break
			}
			m.mainWaits()
			m.runThreads(100000)
		}
		m.w32(m.errnoP, errno)
		m.Ret(^uint32(0))
	}
	reg("_sem_init", func(m *Machine) { m.w32(m.Arg(0), m.Arg(2)); m.Ret(0) })
	reg("_sem_destroy", ret0)
	reg("_sem_post", func(m *Machine) { m.w32(m.Arg(0), m.r32(m.Arg(0))+1); m.wakeWaiters(m.Arg(0)); m.Ret(0) })
	reg("_sem_getvalue", func(m *Machine) { m.w32(m.Arg(1), m.r32(m.Arg(0))); m.Ret(0) })
	reg("_sem_wait", func(m *Machine) { semWait(m, false, 4) })        // EINTR
	reg("_sem_timedwait", func(m *Machine) { semWait(m, false, 110) }) // ETIMEDOUT
	reg("_sem_trywait", func(m *Machine) { semWait(m, true, 11) })     // EAGAIN

	// ---- event polling: nothing ever arrives ----
	reg("_epoll_create", func(m *Machine) { m.Ret(900) })
	reg("_epoll_ctl", ret0)
	reg("_epoll_wait", func(m *Machine) { m.Ret(0); m.block(float64(int32(m.Arg(3))) / 1000) })
	reg("_pipe", func(m *Machine) {
		// descriptors are file ids + 2; both ends share the bytes in
		// between (native_app_glue's commands go through one)
		pb := &pipeBuf{}
		m.w32(m.Arg(0), m.fileID(&cFile{pipe: pb})+2)
		m.w32(m.Arg(0)+4, m.fileID(&cFile{pipe: pb})+2)
		m.Ret(0)
	})
	// poll(fds, n, timeout ms): a pipe with bytes in it is readable, and
	// files are always ready; with nothing ready the thread waits out the
	// timeout (a thread polling with a timeout spun here, 25 million times
	// in ten seconds)
	reg("_poll", func(m *Machine) {
		fds, n, timeout := m.Arg(0), m.Arg(1), int32(m.Arg(2))
		ready := uint32(0)
		if n > 1024 || !m.ok(fds, n*8) {
			n = 0 // a sleep (poll(NULL, 0, ms)), or nothing to look at
		}
		for i := uint32(0); i < n; i++ {
			p := fds + i*8
			fd, ev := m.r32(p), uint16(m.r32(p+4))
			rev := uint16(0)
			if f := m.files[fd-2]; fd >= 3 && f != nil {
				if f.pipe != nil {
					if len(f.pipe.b) > 0 {
						rev = ev & 1 // POLLIN
					}
					rev |= ev & 4 // POLLOUT
				} else {
					rev = ev & 5
				}
			}
			m.w16(p+6, rev)
			if rev != 0 {
				ready++
			}
		}
		m.Ret(ready)
		if ready == 0 && timeout != 0 {
			if timeout < 0 {
				m.block(1.0 / 120)
			} else {
				m.block(float64(timeout) / 1000)
			}
		}
	})
	reg("_select", func(m *Machine) { m.Ret(0) })

	// ---- no network ---- (bind succeeds, as on iOS: a socket that is
	// bound reaches nobody all the same, and Boost.Asio throws on the error)
	for _, n := range []string{"getaddrinfo", "getnameinfo", "gethostbyname", "getpeername", "recvmsg", "sendmsg", "sendfile"} {
		reg("_"+n, retM1)
	}
	// getsockname: Linux's sockaddr_in (a 16-bit family, no length byte
	// as on iOS); a bound socket is on 127.0.0.1
	reg("_getsockname", func(m *Machine) {
		if a, l := m.Arg(1), m.Arg(2); a != 0 && l != 0 {
			clear(m.bytes(a, min(m.r32(l), 16)))
			m.w16(a, 2)            // AF_INET
			m.w32(a+4, 0x0100007f) // 127.0.0.1
			m.w32(l, 16)
		}
		m.Ret(0)
	})
	reg("_freeaddrinfo", ret0)
	reg("_gai_strerror", func(m *Machine) { m.Ret(m.newCString("no network")) })
	parseIP := func(str string) (uint32, bool) {
		var a [4]int
		if n, _ := fmt.Sscanf(str, "%d.%d.%d.%d", &a[0], &a[1], &a[2], &a[3]); n != 4 {
			return 0, false
		}
		return uint32(a[0]&255 | (a[1]&255)<<8 | (a[2]&255)<<16 | (a[3]&255)<<24), true
	}
	reg("_inet_addr", func(m *Machine) {
		if v, ok := parseIP(m.cstring(m.Arg(0))); ok {
			m.Ret(v)
			return
		}
		m.Ret(^uint32(0))
	})
	// inet_ntop(af, src, dst, size) and inet_pton(af, src, dst), IPv4
	reg("_inet_ntop", func(m *Machine) {
		af, src, dst, n := m.Arg(0), m.Arg(1), m.Arg(2), m.Arg(3)
		var str string
		switch af {
		case 2:
			a := m.r32(src)
			str = fmt.Sprintf("%d.%d.%d.%d", a&255, a>>8&255, a>>16&255, a>>24)
		case 10:
			str = "::1"
		default:
			m.w32(m.errnoP, 97) // EAFNOSUPPORT
			m.Ret(0)
			return
		}
		if uint32(len(str))+1 > n {
			m.w32(m.errnoP, 28) // ENOSPC
			m.Ret(0)
			return
		}
		copy(m.bytes(dst, uint32(len(str))+1), str+"\x00")
		m.Ret(dst)
	})
	reg("_inet_pton", func(m *Machine) {
		if m.Arg(0) != 2 {
			m.Ret(0)
			return
		}
		v, ok := parseIP(m.cstring(m.Arg(1)))
		if !ok {
			m.Ret(0)
			return
		}
		m.w32(m.Arg(2), v)
		m.Ret(1)
	})
	reg("_gethostname", func(m *Machine) { copy(m.bytes(m.Arg(0), 10), "localhost\x00"); m.Ret(0) })

	// ---- files ----
	reg("_mkstemp", retM1)
	reg("_rmdir", m.importFn("_unlink"))
	reg("_truncate", ret0)
	reg("_dup2", func(m *Machine) { m.Ret(m.Arg(1)) })

	// ---- Android ----
	props := map[string]string{"ro.build.version.sdk": "19", "ro.build.version.release": "4.4.4", "ro.product.model": "Nexus 7",
		"ro.product.manufacturer": "asus", "ro.product.brand": "google", "ro.product.device": "flo", "ro.hardware": "flo",
		"ro.product.cpu.abi": "armeabi-v7a", "ro.product.cpu.abi2": "armeabi", "ro.board.platform": "msm8960"}
	reg("___system_property_get", func(m *Machine) {
		v := props[m.cstring(m.Arg(0))]
		copy(m.bytes(m.Arg(1), uint32(len(v))+1), v+"\x00")
		m.Ret(uint32(len(v)))
	})
	// popen: no shell; "getprop" answers from the properties above and
	// anything else reads as nothing
	reg("_popen", func(m *Machine) {
		out := ""
		if f := strings.Fields(m.cstring(m.Arg(0))); len(f) == 2 && f[0] == "getprop" {
			out = props[f[1]] + "\n"
		}
		p := m.malloc(88)     // sizeof(FILE)
		clear(m.bytes(p, 88)) // its flags word read by feof, among others
		m.w32(p, m.fileID(&cFile{data: []byte(out)}))
		m.Ret(p)
	})
	reg("_pclose", func(m *Machine) {
		if p := m.Arg(0); p != 0 {
			delete(m.files, m.r32(p))
		}
		m.Ret(0)
	})
	logcat := func(m *Machine, prio uint32, tag, msg string) {
		m.Log("android: %s/%s: %s", string("??VDIWEF"[min(prio, 7)]), tag, strings.TrimRight(msg, "\n"))
	}
	reg("___android_log_write", func(m *Machine) {
		logcat(m, m.Arg(0), m.cstring(m.Arg(1)), m.cstring(m.Arg(2)))
		m.Ret(1)
	})
	reg("___android_log_print", func(m *Machine) {
		logcat(m, m.Arg(0), m.cstring(m.Arg(1)), m.cformat(m.cstring(m.Arg(2)), &varargs{m: m, idx: 3}, false))
		m.Ret(1)
	})
	reg("___android_log_vprint", func(m *Machine) {
		logcat(m, m.Arg(0), m.cstring(m.Arg(1)), m.cformat(m.cstring(m.Arg(2)), &varargs{m: m, va: m.Arg(3)}, false))
		m.Ret(1)
	})
	reg("___android_log_assert", func(m *Machine) { m.stop("assertion: " + m.cstring(m.Arg(0))) })
	// the ARM unwinder asks which library's unwind table covers pc
	reg("___gnu_Unwind_Find_exidx", func(m *Machine) {
		pc := m.Arg(0)
		for _, l := range m.libs {
			if pc >= l.Base && pc < l.Base+l.Size && l.exidx[0] != 0 {
				m.w32(m.Arg(1), l.exidx[1]/8)
				m.Ret(l.exidx[0])
				return
			}
		}
		m.w32(m.Arg(1), 0)
		m.Ret(0)
	})

	// ---- SHA-1 (libcrypto's spelling) ----
	shas := map[uint32]hash.Hash{}
	reg("_SHA1Init", func(m *Machine) { shas[m.Arg(0)] = sha1.New(); m.Ret(1) })
	reg("_SHA1Update", func(m *Machine) {
		if h := shas[m.Arg(0)]; h != nil {
			h.Write(m.bytes(m.Arg(1), m.Arg(2)))
		}
		m.Ret(1)
	})
	reg("_SHA1Final", func(m *Machine) { // SHA1Final(digest, ctx)
		if h := shas[m.Arg(1)]; h != nil {
			copy(m.bytes(m.Arg(0), 20), h.Sum(nil))
			delete(shas, m.Arg(1))
		}
		m.Ret(1)
	})

	// the dynamic linker: the app's libraries are all loaded already; a
	// handle is 1 + the library's index (0x100 for Android's own)
	reg("_dlopen", func(m *Machine) {
		name := m.cstring(m.Arg(0))
		base := name[strings.LastIndexByte(name, '/')+1:]
		for i, l := range m.libs {
			if l.Name == base {
				// a plugin opened by Mono: Unity calls its JNI_OnLoad, as
				// System.loadLibrary would
				if f := l.Exports["JNI_OnLoad"]; f != 0 && !l.jniLoaded && l.Name != "libmain.so" && l.Name != "libunity.so" && m.jni != nil {
					l.jniLoaded = true
					m.Call(f, m.jni.vm, 0)
				}
				m.Ret(uint32(i + 1))
				return
			}
		}
		if name == "" || strings.HasPrefix(base, "lib") {
			m.Ret(0x100) // Android's own libraries (and the program itself)
			return
		}
		m.Ret(0)
	})
	reg("_dlsym", func(m *Machine) {
		h, name := m.Arg(0), m.cstring(m.Arg(1))
		if h >= 1 && int(h) <= len(m.libs) {
			m.Ret(m.libs[h-1].Exports[name])
			return
		}
		if v := m.LibSymbol(name); v != 0 {
			m.Ret(v)
			return
		}
		if i, ok := m.importIdx["_"+name]; ok && m.imports[i].fn != nil {
			m.Ret(m.imports[i].stub)
			return
		}
		m.Ret(0)
	})
	reg("_dlclose", ret0)
	reg("_dlerror", ret0)
	reg("_dladdr", func(m *Machine) {
		pc, info := m.Arg(0), m.Arg(1)
		for _, l := range m.libs {
			if pc >= l.Base && pc < l.Base+l.Size {
				clear(m.bytes(info, 16))
				m.w32(info, m.newCString(m.Android.libDir()+"/"+l.Name))
				m.w32(info+4, l.Base)
				m.Ret(1)
				return
			}
		}
		m.Ret(0)
	})

	// struct stat with bionic's (ARM) layout: st_dev 0, st_mode 16,
	// st_nlink 20, st_size 48, st_blksize 56, st_blocks 64, times from 72,
	// st_ino 96; 104 bytes
	putStat := func(m *Machine, st uint32, mode uint32, size int64, mod int64) {
		clear(m.bytes(st, 104))
		m.w32(st, 0xb319)
		m.w32(st+12, 1)
		m.w32(st+16, mode)
		m.w32(st+20, 1)
		m.w32(st+24, 10123)
		m.w32(st+28, 10123)
		m.w64(st+48, uint64(size))
		m.w32(st+56, 4096)
		m.w64(st+64, uint64((size+511)/512))
		for i := uint32(0); i < 3; i++ {
			m.w32(st+72+i*8, uint32(mod))
		}
		m.w64(st+96, 1)
	}
	statPath := func(m *Machine) {
		ok, dir, size, mod := m.stat(m.cstring(m.Arg(0)))
		if !ok {
			m.w32(m.errnoP, 2) // ENOENT
			m.Ret(^uint32(0))
			return
		}
		mode := uint32(0o100644)
		if dir {
			mode = 0o40755
		}
		putStat(m, m.Arg(1), mode, size, mod.Unix())
		m.Ret(0)
	}
	reg("_stat", statPath)
	reg("_lstat", statPath)
	reg("_stat64", statPath)
	reg("_lstat64", statPath)
	fstat := func(m *Machine) {
		fd := m.Arg(0)
		mode, size := uint32(0o100644), int64(0)
		if fd <= 2 {
			mode = 0o20620
		} else if f := m.files[fd-2]; f != nil {
			size = int64(len(f.data))
		}
		putStat(m, m.Arg(1), mode, size, m.start.Unix())
		m.Ret(0)
	}
	reg("_fstat", fstat)
	reg("_fstat64", fstat)
	// file systems: a 16 GB card with 8 GB free
	statfs := func(m *Machine) {
		p := m.Arg(1)
		clear(m.bytes(p, 84))
		m.w32(p, 0xef53)
		m.w32(p+4, 4096)
		m.w64(p+8, 4<<20)  // blocks
		m.w64(p+16, 2<<20) // free
		m.w64(p+24, 2<<20) // available
		m.Ret(0)
	}
	reg("_statfs", statfs)
	reg("_fstatfs", statfs)
	reg("_statvfs", func(m *Machine) {
		p := m.Arg(1)
		clear(m.bytes(p, 72))
		m.w32(p, 4096)
		m.w32(p+4, 4096)
		m.w64(p+8, 4<<20)
		m.w64(p+16, 2<<20)
		m.w64(p+24, 2<<20)
		m.w32(p+64, 255)
		m.Ret(0)
	})

	// open's flags are Linux's: give the shared open Darwin's
	if i, ok := m.importIdx["_open"]; ok && m.imports[i].fn != nil {
		darwinOpen := m.imports[i].fn
		reg("_open", func(m *Machine) {
			lf := m.Arg(1)
			f := lf & 3
			for _, t := range [][2]uint32{{0x40, 0x200}, {0x80, 0x800}, {0x200, 0x400}, {0x400, 0x8}, {0x800, 0x4}} {
				if lf&t[0] != 0 {
					f |= t[1]
				}
			}
			m.CPU.R[1] = f
			darwinOpen(m)
		})
	}

	// bionic's off_t is 32 bits; the *64 forms take a 64-bit offset in an
	// even register pair or on the stack
	{
		fn := func(name string) HostFunc { return m.imports[m.importIdx[name]].fn }
		lseek64 := fn("_lseek") // Apple's: offset in r1:r2, whence r3
		pread := fn("_pread")   // Apple's: offset in r3 and the stack
		pwrite := fn("_pwrite")
		reg("_lseek", func(m *Machine) {
			off := int64(int32(m.Arg(1)))
			c := m.CPU
			fd, wh := c.R[0], c.R[2]
			c.R[1], c.R[2], c.R[3] = uint32(off), uint32(uint64(off)>>32), wh
			c.R[0] = fd
			lseek64(m)
		})
		reg("_lseek64", func(m *Machine) {
			// fd r0, offset r2:r3, whence on the stack
			c := m.CPU
			lo, hi, wh := c.R[2], c.R[3], m.Arg(4)
			c.R[1], c.R[2], c.R[3] = lo, hi, wh
			lseek64(m)
		})
		off32 := func(f HostFunc) HostFunc {
			return func(m *Machine) {
				// r3 is a 32-bit offset: make it the 64-bit one Apple's takes
				off := int64(int32(m.Arg(3)))
				save := m.r32(m.CPU.R[13])
				m.w32(m.CPU.R[13], uint32(uint64(off)>>32))
				f(m)
				m.w32(m.CPU.R[13], save)
			}
		}
		off64 := func(f HostFunc) HostFunc {
			return func(m *Machine) {
				// a 64-bit offset on the stack (8-aligned): r3 unused
				sp := m.CPU.R[13]
				lo, hi := m.r32(sp), m.r32(sp+4)
				m.CPU.R[3] = lo
				m.w32(sp, hi)
				f(m)
				m.w32(sp, lo)
			}
		}
		reg("_pread", off32(pread))
		reg("_pwrite", off32(pwrite))
		reg("_pread64", off64(pread))
		reg("_pwrite64", off64(pwrite))
	}
	// the 64-bit-offset forms: ftruncate64(fd, off64) has it in r2:r3;
	// mmap64's comes after fd on the stack, 8-aligned (the 32-bit forms
	// read the low word where mmap's offset is)
	if ft := m.importFn("_ftruncate"); ft != nil {
		reg("_ftruncate64", func(m *Machine) {
			m.CPU.R[1] = m.Arg(2)
			ft(m)
		})
	}
	if mm := m.importFn("_mmap"); mm != nil {
		reg("_mmap64", func(m *Machine) {
			m.w32(m.CPU.R[13]+4, m.Arg(6))
			mm(m)
		})
	}

	// bionic's number classes (a double in r0:r1, a float in r0)
	for name, f := range map[string]func(float64) bool{"isnan": math.IsNaN,
		"isinf":  func(v float64) bool { return math.IsInf(v, 0) },
		"finite": func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }} {
		reg("_"+name, func(m *Machine) { m.Ret(b2u(f(m.ArgD(0)))) })
		reg("___"+name, func(m *Machine) { m.Ret(b2u(f(m.ArgD(0)))) })
		reg("_"+name+"f", func(m *Machine) { m.Ret(b2u(f(float64(m.ArgF(0))))) })
		reg("___"+name+"f", func(m *Machine) { m.Ret(b2u(f(float64(m.ArgF(0))))) })
	}

	stdioFlags(m)
	registerZlib(m)
	registerSignals(m)
	registerOpenSL(m)
	registerOpenMAXAL(m)
	registerAssets(m)
	androidGLExtensions(m)
}

// androidExtraGL is what androidGLExtensions adds: ETC1, and (Unity's test
// for ETC2 and EAC on a card that isn't OpenGL ES 3) GL_ARB_ES3_compatibility.
var androidExtraGL = " GL_OES_compressed_ETC1_RGB8_texture GL_ARB_ES3_compatibility"

// androidGLExtensions adds to the graphics card's extensions what an
// Android phone's card says it takes: ETC1 textures. Without it Unity
// unpacks every ETC texture in its own ARM code (about half of Barbie's
// loading time); with it the textures go to the card as they are
// (glCompressedTexImage2D).
func androidGLExtensions(m *Machine) {
	if os.Getenv("HOPPER_NOETC2") != "" {
		androidExtraGL = " GL_OES_compressed_ETC1_RGB8_texture"
	}
	i, ok := m.importIdx["_glGetString"]
	if !ok || m.imports[i].fn == nil {
		return
	}
	orig := m.imports[i].fn
	var ext uint32
	m.Register("_glGetString", func(m *Machine) {
		name := m.Arg(0)
		orig(m)
		if name != 0x1F03 || m.CPU.R[0] == 0 {
			return
		}
		if ext == 0 {
			extra := androidExtraGL
			if m.gpu != nil {
				// half-float textures, which the card takes (see
				// registerGPU); Blaze's truck shadows are drawn into one
				extra += " GL_OES_texture_half_float GL_EXT_color_buffer_half_float"
			}
			ext = m.newCString(m.cstring(m.CPU.R[0]) + extra)
		}
		m.Ret(ext)
	})
}

func b2u(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

func itoa32(v uint32) string {
	if v == 0 {
		return "0"
	}
	var b []byte
	for v > 0 {
		b = append([]byte{byte('0' + v%10)}, b...)
		v /= 10
	}
	return string(b)
}

// decodeRune decodes UTF-8, 0 bytes when it is cut short.
func decodeRune(b []byte) (rune, int) {
	if len(b) == 0 {
		return 0, 0
	}
	if b[0] < 0x80 {
		return rune(b[0]), 1
	}
	n := 2
	switch {
	case b[0] >= 0xf0:
		n = 4
	case b[0] >= 0xe0:
		n = 3
	}
	if len(b) < n {
		return 0, 0
	}
	r := []rune(string(b[:n]))
	return r[0], n
}

// ---- zlib ----

// zstream is the state of one z_stream: input gathered until it can all be
// decoded (Unity and Mono hand over whole buffers), output handed out as
// room allows.
type zstream struct {
	deflate bool
	wbits   int32
	in      bytes.Buffer
	out     []byte
	done    bool
	held    uint32 // input bytes copied into in but not reported as consumed
	inf     *inflater
}

// inflater decodes one inflate stream on a goroutine as its input
// arrives. feed hands it input and waits until it has used all of it (or
// finished), so what comes out for a given input is always the same.
type inflater struct {
	mu      sync.Mutex
	cond    *sync.Cond
	pending []byte
	closed  bool
	waiting bool // the decoder has used every byte it was given
	out     []byte
	fin     bool
	err     error
	idle    chan struct{}
}

func newInflater(wbits int32) *inflater {
	f := &inflater{idle: make(chan struct{}, 1)}
	f.cond = sync.NewCond(&f.mu)
	go f.run(wbits)
	return f
}

// Read gives the decoder input, waiting for more when there is none.
func (f *inflater) Read(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for len(f.pending) == 0 && !f.closed {
		if !f.waiting {
			f.waiting = true
			select {
			case f.idle <- struct{}{}:
			default:
			}
		}
		f.cond.Wait()
	}
	if len(f.pending) == 0 {
		return 0, io.ErrUnexpectedEOF
	}
	n := copy(p, f.pending)
	f.pending = f.pending[n:]
	return n, nil
}

func (f *inflater) run(wbits int32) {
	br := bufio.NewReader(f)
	var r io.Reader
	var err error
	switch {
	case wbits < 0:
		r = flate.NewReader(br)
	case wbits > 15+16: // automatic: zlib or gzip
		if h, _ := br.Peek(2); len(h) == 2 && h[0] == 0x1f && h[1] == 0x8b {
			r, err = gzip.NewReader(br)
		} else {
			r, err = zlib.NewReader(br)
		}
	case wbits > 15:
		r, err = gzip.NewReader(br)
	default:
		r, err = zlib.NewReader(br)
	}
	buf := make([]byte, 64<<10)
	for err == nil {
		var n int
		n, err = r.Read(buf)
		f.mu.Lock()
		f.out = append(f.out, buf[:n]...)
		f.mu.Unlock()
	}
	f.mu.Lock()
	f.fin, f.err, f.waiting = true, err, true
	f.mu.Unlock()
	select {
	case f.idle <- struct{}{}:
	default:
	}
}

// feed hands the decoder more input and waits until it has used it all.
func (f *inflater) feed(b []byte) {
	f.mu.Lock()
	if f.fin {
		f.mu.Unlock()
		return
	}
	select { // (a signal from before this input)
	case <-f.idle:
	default:
	}
	f.pending = append(f.pending, b...)
	f.waiting = false
	f.cond.Broadcast()
	f.mu.Unlock()
	<-f.idle
}

// take returns the output so far, and whether the stream has ended.
func (f *inflater) take() ([]byte, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := f.out
	f.out = nil
	return o, f.fin, f.err
}

// close ends the decoder of a stream given up before its end.
func (f *inflater) close() {
	f.mu.Lock()
	f.closed = true
	f.cond.Broadcast()
	f.mu.Unlock()
}

func registerZlib(m *Machine) {
	reg := m.Register
	streams := map[uint32]*zstream{}
	const (
		zOK        = 0
		zStreamEnd = 1
		zBufError  = 0xfffffffb // -5
		zDataError = 0xfffffffd // -3
		zFinish    = 4
	)
	// z_stream (32-bit): next_in 0, avail_in 4, total_in 8, next_out 12,
	// avail_out 16, total_out 20, msg 24, state 28, ..., adler 48
	pump := func(m *Machine, z uint32, s *zstream, flush uint32) uint32 {
		// Input is taken whole, but real zlib takes no more than the
		// output it has room for needs: once the stream is complete with
		// output still to give, a byte stays unconsumed, so a reader
		// (libpng) that fetches more input whenever none is left asks for
		// the rest of the output instead
		if n := m.r32(z + 4); n > s.held {
			s.in.Write(m.bytes(m.r32(z)+s.held, n-s.held))
			s.held = n
		}
		defer func() {
			keep := uint32(0)
			if s.done && len(s.out) > 0 && s.held > 0 {
				keep = 1
			}
			used := s.held - keep
			m.w32(z, m.r32(z)+used)
			m.w32(z+4, m.r32(z+4)-used)
			m.w32(z+8, m.r32(z+8)+used)
			s.held = keep
		}()
		if !s.done && (!s.deflate || flush == zFinish) {
			var out []byte
			if s.deflate {
				var b bytes.Buffer
				var w io.WriteCloser
				switch {
				case s.wbits < 0:
					w, _ = flate.NewWriter(&b, 6)
				case s.wbits > 15:
					w = gzip.NewWriter(&b)
				default:
					w = zlib.NewWriter(&b)
				}
				w.Write(s.in.Bytes())
				w.Close()
				out = b.Bytes()
			} else {
				// inflate as the input comes, on a goroutine of its own
				// (decoding all the input gathered so far again at every
				// call took Adobe AIR's 61 MB SWF, fed in small pieces,
				// hours)
				if s.inf == nil {
					s.inf = newInflater(s.wbits)
				}
				s.inf.feed(s.in.Bytes())
				s.in.Reset()
				o, fin, ferr := s.inf.take()
				s.out = append(s.out, o...)
				if fin {
					if ferr != nil && ferr != io.EOF {
						return zDataError
					}
					s.done = true
				}
			}
			if s.deflate {
				s.out, s.done = out, true
			}
		}
		room := m.r32(z + 16)
		n := min(room, uint32(len(s.out)))
		if n > 0 {
			copy(m.bytes(m.r32(z+12), n), s.out[:n])
			s.out = s.out[n:]
			m.w32(z+12, m.r32(z+12)+n)
			m.w32(z+16, room-n)
			m.w32(z+20, m.r32(z+20)+n)
		}
		if s.done && len(s.out) == 0 {
			return zStreamEnd
		}
		if n == 0 && room == 0 {
			return zBufError
		}
		return zOK
	}
	initS := func(deflate bool, wbits int32) func(m *Machine) {
		return func(m *Machine) {
			z := m.Arg(0)
			streams[z] = &zstream{deflate: deflate, wbits: wbits}
			m.w32(z+8, 0)
			m.w32(z+20, 0)
			m.w32(z+24, 0)
			m.Ret(zOK)
		}
	}
	reg("_inflateInit_", initS(false, 15))
	reg("_inflateInit2_", func(m *Machine) { initS(false, int32(m.Arg(1)))(m) })
	reg("_deflateInit_", initS(true, 15))
	reg("_deflateInit2_", func(m *Machine) { initS(true, int32(m.Arg(3)))(m) })
	step := func(m *Machine) {
		z := m.Arg(0)
		s := streams[z]
		if s == nil {
			m.Ret(0xfffffffe) // Z_STREAM_ERROR
			return
		}
		m.Ret(pump(m, z, s, m.Arg(1)))
	}
	// uncompress(dest, &destLen, src, srcLen) and compress2: one go
	reg("_uncompress", func(m *Machine) {
		dst, lenP, src, n := m.Arg(0), m.Arg(1), m.Arg(2), m.Arg(3)
		r, err := zlib.NewReader(bytes.NewReader(m.bytes(src, n)))
		if err != nil {
			m.Ret(zDataError)
			return
		}
		out, err := io.ReadAll(r)
		if err != nil && err != io.ErrUnexpectedEOF {
			m.Ret(zDataError)
			return
		}
		room := m.r32(lenP)
		if uint32(len(out)) > room {
			copy(m.bytes(dst, room), out)
			m.w32(lenP, room)
			m.Ret(zBufError)
			return
		}
		copy(m.bytes(dst, uint32(len(out))), out)
		m.w32(lenP, uint32(len(out)))
		m.Ret(zOK)
	})
	compress := func(m *Machine) {
		dst, lenP, src, n := m.Arg(0), m.Arg(1), m.Arg(2), m.Arg(3)
		var b bytes.Buffer
		w := zlib.NewWriter(&b)
		w.Write(m.bytes(src, n))
		w.Close()
		if uint32(b.Len()) > m.r32(lenP) {
			m.Ret(zBufError)
			return
		}
		copy(m.bytes(dst, uint32(b.Len())), b.Bytes())
		m.w32(lenP, uint32(b.Len()))
		m.Ret(zOK)
	}
	reg("_compress", compress)
	reg("_compress2", compress)
	reg("_compressBound", func(m *Machine) { n := m.Arg(0); m.Ret(n + n>>12 + n>>14 + n>>25 + 13) })
	reg("_inflate", step)
	reg("_deflate", step)
	end := func(m *Machine) {
		if s := streams[m.Arg(0)]; s != nil && s.inf != nil {
			s.inf.close()
		}
		delete(streams, m.Arg(0))
		m.Ret(zOK)
	}
	reg("_inflateEnd", end)
	reg("_deflateEnd", end)
	reg("_inflateReset", func(m *Machine) {
		if s := streams[m.Arg(0)]; s != nil {
			if s.inf != nil {
				s.inf.close()
			}
			*s = zstream{wbits: s.wbits}
		}
		m.Ret(zOK)
	})
	reg("_crc32", func(m *Machine) {
		c, p, n := m.Arg(0), m.Arg(1), m.Arg(2)
		if p == 0 {
			m.Ret(0)
			return
		}
		m.Ret(crc32.Update(c, crc32.IEEETable, m.bytes(p, n)))
	})
	reg("_adler32", func(m *Machine) {
		a, p, n := m.Arg(0), m.Arg(1), m.Arg(2)
		if p == 0 {
			m.Ret(1)
			return
		}
		s1, s2 := a&0xffff, a>>16
		for _, c := range m.bytes(p, n) {
			s1 = (s1 + uint32(c)) % 65521
			s2 = (s2 + s1) % 65521
		}
		m.Ret(s2<<16 | s1)
	})
	_ = binary.LittleEndian
}

// androidKeys is how many thread-specific keys a thread's table holds.
const androidKeys = 1024

// tlsTable returns thread id's table of thread-specific values, in the
// app's memory.
func (m *Machine) tlsTable(id uint32) uint32 {
	if t, ok := m.tlsTables[id]; ok {
		return t
	}
	if m.tlsTables == nil {
		m.tlsTables = map[uint32]uint32{}
	}
	// (before it the thread's id, and before that its errno)
	t := m.malloc(4*androidKeys+8) + 8
	clear(m.bytes(t, 4*androidKeys))
	m.w32(t-4, id)
	m.w32(t-8, 0)
	m.tlsTables[id] = t
	return t
}

// androidThreadCells points the running processor's thread register at
// the running thread's table of thread-specific values (its id before it),
// and errno at the thread's own. (One errno for them all, and a call that
// failed on one processor changed what a thread on another was about to
// read: Mono's collector, told of an interrupted wait, saw some other
// error and aborted.)
func (m *Machine) androidThreadCells() {
	if !m.tlsOn {
		return
	}
	t := m.tlsTable(m.curThreadID())
	m.CPU.TPIDRURO = t
	m.errnoP = t - 8
}

// guestRoutine makes an import a short routine of the app's own kind
// (the words given; they must not call anything): its stub jumps there.
func (m *Machine) guestRoutine(name string, words ...uint32) uint32 {
	i, ok := m.importIdx[name]
	if !ok {
		return 0
	}
	// (near the stubs, within a jump's reach: at the far end of their room)
	if m.guestCode == 0 {
		m.guestCode = m.stubLimit() - 0x1000
	}
	at := m.guestCode
	m.guestCode += uint32(4 * len(words))
	stub := m.imports[i].stub
	for k, w := range words {
		if w == guestHost {
			w = m.r32(stub)
		}
		m.w32(at+4*uint32(k), w)
	}
	m.w32(stub, 0xea000000|(at-(stub+8))>>2&0xffffff) // b at
	return at
}

// guestHost, among a guest routine's words, stands for the call of the
// import's function here (what its stub was), for the cases the routine
// leaves to it.
const guestHost = 0xef000000

// guestSame gives import name the routine at (another import's, that does
// the same).
func (m *Machine) guestSame(name string, at uint32) {
	if i, ok := m.importIdx[name]; ok && at != 0 {
		stub := m.imports[i].stub
		m.w32(stub, 0xea000000|(at-(stub+8))>>2&0xffffff)
	}
}

// guestMem makes the copies and fills that compiled code asks for by
// the thousand each frame (most of them of a few bytes, or none)
// routines of the app's own kind: a call that leaves the translated
// code costs more than these do. The largest are still done here. (By
// the rules for these functions they use R0-R3, R12 and the flags only:
// D0 and D1 are put back.)
func (m *Machine) guestMem() {
	at := m.guestRoutine("___aeabi_memcpy", guestMemcpy...)
	m.guestSame("___aeabi_memcpy4", at)
	m.guestSame("___aeabi_memcpy8", at)
	if at != 0 && m.guestCode != 0 {
		// C's memcpy(dest, src, n) is the same but for returning dest
		here := m.guestCode
		m.guestRoutine("_memcpy",
			0xe92d4001,                             // push {r0, lr}
			0xeb000000|(at-(here+4+8))>>2&0xffffff, // bl __aeabi_memcpy's
			0xe8bd8001,                             // pop {r0, pc}
		)
	}
	at = m.guestRoutine("___aeabi_memset", guestMemset...)
	m.guestSame("___aeabi_memset4", at)
	m.guestSame("___aeabi_memset8", at)
	m.guestRoutine("_memset", guestCMemset...)
	m.guestRoutine("_strcmp", guestStrcmp...)
	m.guestRoutine("_strncmp", guestStrncmp...)
	m.guestRoutine("_strlen", guestStrlen...)
	m.guestRoutine("_memcmp", guestMemcmp...)
	m.guestRoutine("_modff", guestModff...)
	m.guestRoutine("_floor", guestFloor...)
}

// The routines: __aeabi_memcpy(dest, src, n), __aeabi_memset(dest, n, c),
// strcmp, memcmp, and modff(x, whole), which takes the whole part by a
// conversion when x is small enough to have a fraction at all (both
// parts get x's sign).

var guestMemcpy = []uint32{
	0xe3520c02, // 00 cmp r2, #512
	0x2a000015, // 04 bhs 60: the function here
	0xe2522010, // 08 subs r2, r2, #16
	0xba000005, // 0c blt 28
	0xed2d0b04, // 10 vpush {d0-d1}
	0xf4210a0d, // 14 vld1.8 {d0-d1}, [r1]!
	0xf4000a0d, // 18 vst1.8 {d0-d1}, [r0]!
	0xe2522010, // 1c subs r2, r2, #16
	0xaafffffb, // 20 bge 14
	0xecbd0b04, // 24 vpop {d0-d1}
	0xe292200c, // 28 adds r2, r2, #12: a word at a time
	0xba000003, // 2c blt 40
	0xe4913004, // 30 ldr r3, [r1], #4
	0xe4803004, // 34 str r3, [r0], #4
	0xe2522004, // 38 subs r2, r2, #4
	0xaafffffb, // 3c bge 30
	0xe2922004, // 40 adds r2, r2, #4: a byte at a time
	0x0a000003, // 44 beq 58
	0xe4d13001, // 48 ldrb r3, [r1], #1
	0xe4c03001, // 4c strb r3, [r0], #1
	0xe2522001, // 50 subs r2, r2, #1
	0x1afffffb, // 54 bne 48
	0xe12fff1e, // 58 bx lr
	0xe1a00000, // 5c
	guestHost,  // 60
	0xe12fff1e, // 64 bx lr
}

var guestMemset = []uint32{
	0xe3510b01, // 00 cmp r1, #1024
	0x2a000019, // 04 bhs 70
	0xe20220ff, // 08 and r2, r2, #255
	0xe1822402, // 0c orr r2, r2, r2, lsl #8
	0xe1822802, // 10 orr r2, r2, r2, lsl #16
	0xe2511010, // 14 subs r1, r1, #16
	0xba000006, // 18 blt 38
	0xed2d0b04, // 1c vpush {d0-d1}
	0xec422b10, // 20 vmov d0, r2, r2
	0xec422b11, // 24 vmov d1, r2, r2
	0xf4000a0d, // 28 vst1.8 {d0-d1}, [r0]!
	0xe2511010, // 2c subs r1, r1, #16
	0xaafffffc, // 30 bge 28
	0xecbd0b04, // 34 vpop {d0-d1}
	0xe291100c, // 38 adds r1, r1, #12
	0xba000002, // 3c blt 4c
	0xe4802004, // 40 str r2, [r0], #4
	0xe2511004, // 44 subs r1, r1, #4
	0xaafffffc, // 48 bge 40
	0xe2911004, // 4c adds r1, r1, #4
	0x0a000002, // 50 beq 60
	0xe4c02001, // 54 strb r2, [r0], #1
	0xe2511001, // 58 subs r1, r1, #1
	0x1afffffc, // 5c bne 54
	0xe12fff1e, // 60 bx lr
	0xe1a00000, // 64
	0xe1a00000, // 68
	0xe1a00000, // 6c
	guestHost,  // 70
	0xe12fff1e, // 74 bx lr
}

// pthread_mutex_lock(mu): a free mutex is taken here (its word becomes
// the thread's id >> 8 << 16 | 1, the bits 12-15 kept), and one the
// thread holds already is counted once more (to 0xfff); another's, and a
// change another processor beat, go to Hopper.
var guestMutexLock = []uint32{ // (source: guestMutexLockSrc)
	0xe3500a01, 0x3a00001b, 0xee1d3f70, 0xe5133004, 0xe1a03423, 0xe1a03803, 0xe1901f9f, 0xe1b02821,
	0x1a000007, 0xe1812003, 0xe3822001, 0xe180cf92, 0xe35c0000, 0x1afffff7, 0xf57ff05b, 0xe3a00000,
	0xe12fff1e, 0xe0212003, 0xe1b02822, 0x1a000009, 0xe1a02a01, 0xe3720601, 0x0a000006, 0xe2812001,
	0xe180cf92, 0xe35c0000, 0x1affffea, 0xf57ff05b, 0xe3a00000, 0xe12fff1e, 0xf57ff01f, guestHost,
	0xe12fff1e,
}

// pthread_mutex_unlock(mu): one this thread took once, with nobody
// waiting, is let go of here, and one it took several times is counted
// down; the rest go to Hopper.
var guestMutexUnlock = []uint32{ // (source: guestMutexUnlockSrc)
	0xe3500a01, 0x3a00001a, 0xee1d3f70, 0xe5133004, 0xe1a03423, 0xe1a03803, 0xf57ff05b, 0xe1901f9f,
	0xe0212003, 0xe3c22a0e, 0xe3520001, 0x1a000005, 0xe2012a0e, 0xe180cf92, 0xe35c0000, 0x1afffff6,
	0xe3a00000, 0xe12fff1e, 0xe1b0c822, 0x1a000008, 0xe1a0ca01, 0xe35c0602, 0x3a000005, 0xe2412001,
	0xe180cf92, 0xe35c0000, 0x1affffeb, 0xe3a00000, 0xe12fff1e, 0xf57ff01f, guestHost, 0xe12fff1e,
}

// memset(s, c, n), C's (it returns s; the largest are done here)
var guestCMemset = []uint32{
	0xe3520b01, // 00 cmp r2, #1024
	0x2a00000e, // 04 bhs 44
	0xe1a03000, // 08 mov r3, r0
	0xe20110ff, // 0c and r1, r1, #255
	0xe1811401, // 10 orr r1, r1, r1, lsl #8
	0xe1811801, // 14 orr r1, r1, r1, lsl #16
	0xe2522004, // 18 subs r2, r2, #4
	0xba000002, // 1c blt 2c
	0xe4831004, // 20 str r1, [r3], #4
	0xe2522004, // 24 subs r2, r2, #4
	0xaafffffc, // 28 bge 20
	0xe2922004, // 2c adds r2, r2, #4
	0x012fff1e, // 30 bxeq lr
	0xe4c31001, // 34 strb r1, [r3], #1
	0xe2522001, // 38 subs r2, r2, #1
	0x1afffffc, // 3c bne 34
	0xe12fff1e, // 40 bx lr
	guestHost,  // 44
	0xe12fff1e, // 48 bx lr
}

var guestStrlen = []uint32{
	0xe1a01000, // 00 mov r1, r0
	0xe4d12001, // 04 ldrb r2, [r1], #1
	0xe3520000, // 08 cmp r2, #0
	0x1afffffc, // 0c bne 04
	0xe0410000, // 10 sub r0, r1, r0
	0xe2400001, // 14 sub r0, r0, #1
	0xe12fff1e, // 18 bx lr
}

var guestStrncmp = []uint32{
	0xe3520000, // 00 cmp r2, #0
	0x03a00000, // 04 moveq r0, #0
	0x012fff1e, // 08 bxeq lr
	0xe4d03001, // 0c ldrb r3, [r0], #1
	0xe4d1c001, // 10 ldrb r12, [r1], #1
	0xe153000c, // 14 cmp r3, r12
	0x1a000005, // 18 bne 34
	0xe3530000, // 1c cmp r3, #0
	0x0a000003, // 20 beq 34
	0xe2522001, // 24 subs r2, r2, #1
	0x1afffff7, // 28 bne 0c
	0xe3a00000, // 2c mov r0, #0
	0xe12fff1e, // 30 bx lr
	0xe043000c, // 34 sub r0, r3, r12
	0xe12fff1e, // 38 bx lr
}

var guestStrcmp = []uint32{
	0xe4d02001, // 00 ldrb r2, [r0], #1
	0xe4d13001, // 04 ldrb r3, [r1], #1
	0xe3520001, // 08 cmp r2, #1
	0x21520003, // 0c cmpcs r2, r3
	0x0afffffa, // 10 beq 00
	0xe0420003, // 14 sub r0, r2, r3
	0xe12fff1e, // 18 bx lr
}

var guestMemcmp = []uint32{
	0xe2522001, // 00 subs r2, r2, #1
	0xba000005, // 04 blt 20
	0xe4d03001, // 08 ldrb r3, [r0], #1
	0xe4d1c001, // 0c ldrb r12, [r1], #1
	0xe153000c, // 10 cmp r3, r12
	0x0afffff9, // 14 beq 00
	0xe043000c, // 18 sub r0, r3, r12
	0xe12fff1e, // 1c bx lr
	0xe3a00000, // 20 mov r0, #0
	0xe12fff1e, // 24 bx lr
}

var guestModff = []uint32{
	0xe1a02080, // 00 mov r2, r0, lsl #1
	0xe1b02c22, // 04 movs r2, r2, lsr #24: the exponent
	0x0a00000d, // 08 beq 44: nothing, or too small to be a normal number
	0xe3520096, // 0c cmp r2, #150
	0x2a00000e, // 10 bhs 50: the function here
	0xee000a10, // 14 vmov s0, r0
	0xeefd0ac0, // 18 vcvt.s32.f32 s1, s0
	0xeef80ae0, // 1c vcvt.f32.s32 s1, s1
	0xee300a60, // 20 vsub.f32 s0, s0, s1
	0xe2003102, // 24 and r3, r0, #0x80000000
	0xee102a90, // 28 vmov r2, s1
	0xe1822003, // 2c orr r2, r2, r3
	0xe5812000, // 30 str r2, [r1]
	0xee100a10, // 34 vmov r0, s0
	0xe1800003, // 38 orr r0, r0, r3
	0xe12fff1e, // 3c bx lr
	0xe1a00000, // 40
	0xe2003102, // 44 and r3, r0, #0x80000000: all of it is the fraction
	0xe5813000, // 48 str r3, [r1]
	0xe12fff1e, // 4c bx lr
	guestHost,  // 50
	0xe12fff1e, // 54 bx lr
}

// guestFloor is floor(x) (a double, in r0:r1) by conversions when |x| is
// under 2^30: the whole part toward zero, less one when that came out
// above x. Larger numbers, infinities and NaNs go to the function here.
// (VTech's InnoTab layer calls floor millions of times a second.)
var guestFloor = []uint32{
	0xe1a02081, // 00 mov r2, r1, lsl #1
	0xe1a02aa2, // 04 mov r2, r2, lsr #21: the exponent
	0xe2422b01, // 08 sub r2, r2, #1024
	0xe352001e, // 0c cmp r2, #30
	0xaa000008, // 10 bge 38: the function here
	0xec410b10, // 14 vmov d0, r0, r1
	0xeebd1bc0, // 18 vcvt.s32.f64 s2, d0 (toward zero)
	0xeeb81bc1, // 1c vcvt.f64.s32 d1, s2
	0xeeb41bc0, // 20 vcmpe.f64 d1, d0
	0xeef1fa10, // 24 vmrs APSR_nzcv, fpscr
	0xeeb72b00, // 28 vmov.f64 d2, #1.0
	0xce311b42, // 2c vsubgt.f64 d1, d1, d2
	0xec510b11, // 30 vmov r0, r1, d1
	0xe12fff1e, // 34 bx lr
	guestHost,  // 38
	0xe12fff1e, // 3c bx lr
}

// stdioFlags keeps bionic's FILE flags word (_flags, at 12) telling end
// of file and error, as the reading calls leave them: bionic's feof and
// ferror are macros that read it, so code built against them never asks
// Hopper (a loop "while (!feof(f)) fgets(...)" never ended).
func stdioFlags(m *Machine) {
	const sEOF, sERR = 0x20, 0x40
	for name, arg := range map[string]int{"_fgets": 2, "_fread": 3, "_fgetc": 0, "_getc": 0, "___srget": 0, "_fseek": 0,
		"_fseeko": 0, "_rewind": 0, "_clearerr": 0, "_ungetc": 1, "_fscanf": 0, "_getline": 2, "_getdelim": 3, "_fgetpos": 0,
		"_fsetpos": 0, "_fflush": 0} {
		i, ok := m.importIdx[name]
		if !ok || m.imports[i].fn == nil {
			continue
		}
		fn, a := m.imports[i].fn, arg
		m.Register(name, func(m *Machine) {
			p := m.Arg(a)
			fn(m)
			if f := m.fileOf(p); f != nil && m.ok(p, 16) {
				fl := m.r16(p+12) &^ (sEOF | sERR)
				if f.eof {
					fl |= sEOF
				}
				if f.err {
					fl |= sERR
				}
				m.w16(p+12, fl)
			}
		})
	}
}

// The mutex routines' source (assembled with llvm-mc -triple=armv7a):
// a mutex below 0x1000 (a null pointer's field: the app would have
// faulted) goes to Hopper, which stops the app with that address instead
// of spinning on zeroed low memory; a free mutex, or one the thread holds
// already (a count below 0xfff), is taken there; one the thread holds is
// let go of (once with nobody waiting, or one count of several); the rest
// go to Hopper.
const guestMutexLockSrc = `	.syntax unified
	.arm
lock:
	cmp	r0, #0x1000
	blo	3f
	mrc	p15, 0, r3, c13, c0, 3
	ldr	r3, [r3, #-4]
	lsr	r3, r3, #8
	lsl	r3, r3, #16
1:	ldrex	r1, [r0]
	movs	r2, r1, lsr #16
	bne	2f
	orr	r2, r1, r3
	orr	r2, r2, #1
	strex	r12, r2, [r0]
	cmp	r12, #0
	bne	1b
	dmb	ish
	mov	r0, #0
	bx	lr
2:	eor	r2, r1, r3
	lsrs	r2, r2, #16
	bne	3f
	lsl	r2, r1, #20
	cmn	r2, #0x100000
	beq	3f
	add	r2, r1, #1
	strex	r12, r2, [r0]
	cmp	r12, #0
	bne	1b
	dmb	ish
	mov	r0, #0
	bx	lr
3:	clrex
	.word	0xef000000
	bx	lr
`

const guestMutexUnlockSrc = `	.syntax unified
	.arm
unlock:
	cmp	r0, #0x1000
	blo	3f
	mrc	p15, 0, r3, c13, c0, 3
	ldr	r3, [r3, #-4]
	lsr	r3, r3, #8
	lsl	r3, r3, #16
	dmb	ish
1:	ldrex	r1, [r0]
	eor	r2, r1, r3
	bic	r2, r2, #0xe000
	cmp	r2, #1
	bne	2f
	and	r2, r1, #0xe000
	strex	r12, r2, [r0]
	cmp	r12, #0
	bne	1b
	mov	r0, #0
	bx	lr
2:	lsrs	r12, r2, #16
	bne	3f
	lsl	r12, r1, #20
	cmp	r12, #0x200000
	blo	3f
	sub	r2, r1, #1
	strex	r12, r2, [r0]
	cmp	r12, #0
	bne	1b
	mov	r0, #0
	bx	lr
3:	clrex
	.word	0xef000000
	bx	lr
`
