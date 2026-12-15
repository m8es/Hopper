package ios

import "bytes"

// libc++'s std::string (std::__1::basic_string<char>), which apps built
// with iOS 7's SDK import (Finding Nemo) where older ones used libstdc++
// (cxx3.go). Apps inline much of it, so the layout is libc++'s own for
// 32-bit ARM (its usual layout: the alternate one is for 64-bit Apple
// targets), 12 bytes:
//
//	short: byte 0 = size << 1 (bit 0 clear), the characters from byte 1
//	       (up to 10 and a NUL)
//	long:  word 0 = allocated bytes | 1, word 1 = size, word 2 = the
//	       characters (from operator new, freed with operator delete)
//
// Constructors and destructors return this (the ARM C++ ABI).

const (
	lcxxShortCap = 10
	lcxxNpos     = 0xffffffff
	lcxxPrefix   = "__ZNSt3__112basic_stringIcNS_11char_traitsIcEENS_9allocatorIcEEE"
	lcxxPrefixK  = "__ZNKSt3__112basic_stringIcNS_11char_traitsIcEENS_9allocatorIcEEE"
)

func init() { extraRegistrations = append(extraRegistrations, registerLibcxx) }

func (m *Machine) lcxxLong(s uint32) bool { return m.RAM[s]&1 != 0 }

func (m *Machine) lcxxSize(s uint32) uint32 {
	if m.lcxxLong(s) {
		return m.r32(s + 4)
	}
	return uint32(m.RAM[s]) >> 1
}

func (m *Machine) lcxxData(s uint32) uint32 {
	if m.lcxxLong(s) {
		return m.r32(s + 8)
	}
	return s + 1
}

func (m *Machine) lcxxCap(s uint32) uint32 {
	if m.lcxxLong(s) {
		return m.r32(s)&^1 - 1
	}
	return lcxxShortCap
}

// lcxxBytes is a copy of the string's characters.
func (m *Machine) lcxxBytes(s uint32) []byte {
	return append([]byte(nil), m.bytes(m.lcxxData(s), m.lcxxSize(s))...)
}

// lcxxRecommend is the capacity libc++ gives a string of n characters.
func lcxxRecommend(n uint32) uint32 {
	if n <= lcxxShortCap {
		return lcxxShortCap
	}
	return (n+1+15)&^15 - 1
}

// lcxxSet makes s hold b with room for at least minCap characters. fresh:
// s holds nothing yet (a constructor); otherwise its own buffer is kept
// when big enough, or freed once b is in its new one.
func (m *Machine) lcxxSet(s uint32, b []byte, minCap uint32, fresh bool) {
	n := uint32(len(b))
	want := lcxxRecommend(max(n, minCap))
	var old uint32
	if !fresh && m.lcxxLong(s) {
		if m.lcxxCap(s) >= max(n, minCap) {
			d := m.r32(s + 8)
			copy(m.RAM[d:], b)
			m.RAM[d+n] = 0
			m.w32(s+4, n)
			return
		}
		old = m.r32(s + 8)
	}
	if want == lcxxShortCap {
		m.RAM[s] = byte(n << 1)
		copy(m.RAM[s+1:], b)
		m.RAM[s+1+n] = 0
	} else {
		d := m.malloc(want + 1)
		if d == 0 {
			return // malloc has stopped the app
		}
		copy(m.RAM[d:], b)
		m.RAM[d+n] = 0
		m.w32(s, (want+1)|1)
		m.w32(s+4, n)
		m.w32(s+8, d)
	}
	if old != 0 {
		m.free(old)
	}
}

// lcxxNextPrime is std::__next_prime: the smallest prime at least n (0
// for 0).
func lcxxNextPrime(n uint32) uint32 {
	if n == 0 {
		return 0
	}
	if n <= 2 {
		return 2
	}
	for p := uint64(n | 1); p <= 0xffffffff; p += 2 {
		prime := true
		for d := uint64(3); d*d <= p; d += 2 {
			if p%d == 0 {
				prime = false
				break
			}
		}
		if prime {
			return uint32(p)
		}
	}
	return 0xfffffffb
}

func registerLibcxx(m *Machine) {
	reg := m.Register
	p, k := lcxxPrefix, lcxxPrefixK
	// __init(const char *s, size_t n) and __init(s, n, reserve)
	reg(p+"6__initEPKcm", func(m *Machine) {
		m.lcxxSet(m.Arg(0), append([]byte(nil), m.bytes(m.Arg(1), m.Arg(2))...), 0, true)
	})
	reg(p+"6__initEPKcmm", func(m *Machine) {
		m.lcxxSet(m.Arg(0), append([]byte(nil), m.bytes(m.Arg(1), m.Arg(2))...), m.Arg(3), true)
	})
	// __init(size_t n, char c)
	reg(p+"6__initEmc", func(m *Machine) {
		b := make([]byte, m.Arg(1))
		for i := range b {
			b[i] = byte(m.Arg(2))
		}
		m.lcxxSet(m.Arg(0), b, 0, true)
	})
	// basic_string(const basic_string&), and (str, pos, n, alloc)
	reg(p+"C1ERKS5_", func(m *Machine) {
		s := m.Arg(0)
		m.lcxxSet(s, m.lcxxBytes(m.Arg(1)), 0, true)
		m.Ret(s)
	})
	reg(p+"C2ERKS5_", m.importFn(p+"C1ERKS5_"))
	reg(p+"C1ERKS5_mmRKS4_", func(m *Machine) {
		s, str, pos, n := m.Arg(0), m.Arg(1), m.Arg(2), m.Arg(3)
		b := m.lcxxBytes(str)
		if pos > uint32(len(b)) {
			m.stop("std::out_of_range: basic_string")
			return
		}
		b = b[pos:]
		if n < uint32(len(b)) {
			b = b[:n]
		}
		m.lcxxSet(s, b, 0, true)
		m.Ret(s)
	})
	reg(p+"C2ERKS5_mmRKS4_", m.importFn(p+"C1ERKS5_mmRKS4_"))
	reg(p+"D1Ev", func(m *Machine) {
		s := m.Arg(0)
		if m.lcxxLong(s) {
			m.free(m.r32(s + 8))
		}
		m.Ret(s)
	})
	reg(p+"D2Ev", m.importFn(p+"D1Ev"))
	// operator=(const basic_string&), assign(s), assign(s, n), assign(str)
	reg(p+"aSERKS5_", func(m *Machine) {
		s, o := m.Arg(0), m.Arg(1)
		if s != o {
			m.lcxxSet(s, m.lcxxBytes(o), 0, false)
		}
		m.Ret(s)
	})
	reg(p+"6assignERKS5_", m.importFn(p+"aSERKS5_"))
	reg(p+"6assignEPKc", func(m *Machine) {
		s := m.Arg(0)
		m.lcxxSet(s, []byte(m.cstring(m.Arg(1))), 0, false)
		m.Ret(s)
	})
	reg(p+"6assignEPKcm", func(m *Machine) {
		s := m.Arg(0)
		m.lcxxSet(s, append([]byte(nil), m.bytes(m.Arg(1), m.Arg(2))...), 0, false)
		m.Ret(s)
	})
	// append(s, n), append(s), append(str), push_back(c): room doubles
	appendBytes := func(m *Machine, s uint32, more []byte) {
		b := append(m.lcxxBytes(s), more...)
		need := uint32(len(b))
		minCap := uint32(0)
		if c := m.lcxxCap(s); need > c {
			minCap = max(need, 2*c)
		}
		m.lcxxSet(s, b, minCap, false)
	}
	reg(p+"6appendEPKcm", func(m *Machine) {
		s := m.Arg(0)
		appendBytes(m, s, append([]byte(nil), m.bytes(m.Arg(1), m.Arg(2))...))
		m.Ret(s)
	})
	reg(p+"6appendEPKc", func(m *Machine) {
		s := m.Arg(0)
		appendBytes(m, s, []byte(m.cstring(m.Arg(1))))
		m.Ret(s)
	})
	reg(p+"6appendERKS5_", func(m *Machine) {
		s := m.Arg(0)
		appendBytes(m, s, m.lcxxBytes(m.Arg(1)))
		m.Ret(s)
	})
	reg(p+"9push_backEc", func(m *Machine) { appendBytes(m, m.Arg(0), []byte{byte(m.Arg(1))}) })
	// reserve(n): exactly libc++'s capacity for max(n, size), which may
	// also shrink it
	reg(p+"7reserveEm", func(m *Machine) {
		s := m.Arg(0)
		b := m.lcxxBytes(s)
		want := lcxxRecommend(max(m.Arg(1), uint32(len(b))))
		if want == m.lcxxCap(s) {
			return
		}
		var old uint32
		if m.lcxxLong(s) {
			old = m.r32(s + 8)
		}
		m.RAM[s] = 0 // as if empty and short: lcxxSet then allocates afresh
		m.lcxxSet(s, b, want, true)
		if old != 0 {
			m.free(old)
		}
	})
	// rfind(c, pos) const
	reg(k+"5rfindEcm", func(m *Machine) {
		s, c, pos := m.Arg(0), byte(m.Arg(1)), m.Arg(2)
		b := m.bytes(m.lcxxData(s), m.lcxxSize(s))
		n := uint32(len(b))
		if n == 0 {
			m.Ret(lcxxNpos)
			return
		}
		if pos < n {
			pos++
		} else {
			pos = n
		}
		for i := int(pos) - 1; i >= 0; i-- {
			if b[i] == c {
				m.Ret(uint32(i))
				return
			}
		}
		m.Ret(lcxxNpos)
	})
	// setBytes makes s hold b, its room growing as appending does
	setBytes := func(m *Machine, s uint32, b []byte) {
		need := uint32(len(b))
		minCap := uint32(0)
		if c := m.lcxxCap(s); need > c {
			minCap = max(need, 2*c)
		}
		m.lcxxSet(s, b, minCap, false)
	}
	clampPos := func(m *Machine, s, pos uint32) (uint32, bool) {
		if n := m.lcxxSize(s); pos > n {
			m.stop("std::string position out of range (libc++ would throw out_of_range)")
			return 0, false
		}
		return pos, true
	}
	// find(c, pos) const, find(s, pos, n) const, rfind(s, pos, n) const
	reg(k+"4findEcm", func(m *Machine) {
		b := m.bytes(m.lcxxData(m.Arg(0)), m.lcxxSize(m.Arg(0)))
		for i := int(m.Arg(2)); i >= 0 && i < len(b); i++ {
			if b[i] == byte(m.Arg(1)) {
				m.Ret(uint32(i))
				return
			}
		}
		m.Ret(lcxxNpos)
	})
	reg(k+"4findEPKcmm", func(m *Machine) {
		b := m.bytes(m.lcxxData(m.Arg(0)), m.lcxxSize(m.Arg(0)))
		pat, pos := m.bytes(m.Arg(1), m.Arg(3)), m.Arg(2)
		if pos > uint32(len(b)) {
			m.Ret(lcxxNpos)
			return
		}
		if i := bytes.Index(b[pos:], pat); i >= 0 {
			m.Ret(pos + uint32(i))
			return
		}
		m.Ret(lcxxNpos)
	})
	reg(k+"5rfindEPKcmm", func(m *Machine) {
		b := m.bytes(m.lcxxData(m.Arg(0)), m.lcxxSize(m.Arg(0)))
		pat, pos := m.bytes(m.Arg(1), m.Arg(3)), m.Arg(2)
		end := min(uint64(pos)+uint64(len(pat)), uint64(len(b)))
		if i := bytes.LastIndex(b[:end], pat); i >= 0 {
			m.Ret(uint32(i))
			return
		}
		m.Ret(lcxxNpos)
	})
	// compare(s) const, compare(pos, n, s) const: <0, 0 or >0
	cmpTo := func(a, b []byte) uint32 { return uint32(int32(bytes.Compare(a, b))) }
	reg(k+"7compareEPKc", func(m *Machine) {
		m.Ret(cmpTo(m.bytes(m.lcxxData(m.Arg(0)), m.lcxxSize(m.Arg(0))), []byte(m.cstring(m.Arg(1)))))
	})
	reg(k+"7compareEmmPKc", func(m *Machine) {
		s := m.Arg(0)
		pos, ok := clampPos(m, s, m.Arg(1))
		if !ok {
			return
		}
		b := m.bytes(m.lcxxData(s), m.lcxxSize(s))[pos:]
		b = b[:min(uint32(len(b)), m.Arg(2))]
		m.Ret(cmpTo(b, []byte(m.cstring(m.Arg(3)))))
	})
	reg("__ZNKSt3__121__basic_string_commonILb1EE20__throw_length_errorEv", func(m *Machine) {
		m.stop("std::string too long (libc++ threw length_error)")
	})
	reg("__ZNKSt3__121__basic_string_commonILb1EE20__throw_out_of_rangeEv", func(m *Machine) {
		m.stop("std::string position out of range (libc++ threw out_of_range)")
	})
	// erase(pos, n), append(n, c), insert(pos, s[, n]), resize(n, c),
	// replace(pos, n, s): all return this (resize returns nothing)
	reg(p+"5eraseEmm", func(m *Machine) {
		s := m.Arg(0)
		pos, ok := clampPos(m, s, m.Arg(1))
		if !ok {
			return
		}
		b := m.lcxxBytes(s)
		end := pos + min(m.Arg(2), uint32(len(b))-pos)
		m.lcxxSet(s, append(b[:pos], b[end:]...), 0, false)
		m.Ret(s)
	})
	reg(p+"6appendEmc", func(m *Machine) {
		s := m.Arg(0)
		appendBytes(m, s, bytes.Repeat([]byte{byte(m.Arg(2))}, int(m.Arg(1))))
		m.Ret(s)
	})
	insert := func(m *Machine, s, pos uint32, ins []byte) {
		if _, ok := clampPos(m, s, pos); !ok {
			return
		}
		b := m.lcxxBytes(s)
		setBytes(m, s, append(append(append([]byte(nil), b[:pos]...), ins...), b[pos:]...))
		m.Ret(s)
	}
	reg(p+"6insertEmPKc", func(m *Machine) {
		insert(m, m.Arg(0), m.Arg(1), []byte(m.cstring(m.Arg(2))))
	})
	reg(p+"6insertEmPKcm", func(m *Machine) {
		insert(m, m.Arg(0), m.Arg(1), append([]byte(nil), m.bytes(m.Arg(2), m.Arg(3))...))
	})
	reg(p+"6resizeEmc", func(m *Machine) {
		s, n := m.Arg(0), m.Arg(1)
		b := m.lcxxBytes(s)
		if n <= uint32(len(b)) {
			m.lcxxSet(s, b[:n], 0, false)
			return
		}
		setBytes(m, s, append(b, bytes.Repeat([]byte{byte(m.Arg(2))}, int(n)-len(b))...))
	})
	reg(p+"7replaceEmmPKc", func(m *Machine) {
		s := m.Arg(0)
		pos, ok := clampPos(m, s, m.Arg(1))
		if !ok {
			return
		}
		b := m.lcxxBytes(s)
		end := pos + min(m.Arg(2), uint32(len(b))-pos)
		setBytes(m, s, append(append(append([]byte(nil), b[:pos]...), m.cstring(m.Arg(3))...), b[end:]...))
		m.Ret(s)
	})
	// __grow_by(old_cap, delta_cap, old_sz, n_copy, n_del, n_add): a new
	// long buffer keeping the first n_copy characters, then a gap of n_add,
	// then what followed the n_del removed; the caller fills the gap and
	// sets the size
	reg(p+"9__grow_byEmmmmmm", func(m *Machine) {
		s, oldCap, delta, oldSz := m.Arg(0), m.Arg(1), m.Arg(2), m.Arg(3)
		nCopy, nDel, nAdd := m.Arg(4), m.Arg(5), m.Arg(6)
		old := m.bytes(m.lcxxData(s), oldSz)
		nb := make([]byte, 0, oldSz-nDel+nAdd)
		nb = append(nb, old[:nCopy]...)
		nb = append(nb, make([]byte, nAdd)...)
		nb = append(nb, old[nCopy+nDel:]...)
		want := lcxxRecommend(max(oldCap+delta, 2*oldCap))
		var freeOld uint32
		if m.lcxxLong(s) {
			freeOld = m.r32(s + 8)
		}
		d := m.malloc(want + 1)
		if d == 0 {
			return
		}
		copy(m.RAM[d:], nb)
		m.RAM[d+uint32(len(nb))] = 0
		m.w32(s, (want+1)|1)
		m.w32(s+4, uint32(len(nb)))
		m.w32(s+8, d)
		if freeOld != 0 {
			m.free(freeOld)
		}
	})
	reg("__ZNSt3__112__next_primeEm", func(m *Machine) { m.Ret(lcxxNextPrime(m.Arg(0))) })
	reg("_pthread_setcancelstate", func(m *Machine) {
		if old := m.Arg(1); old != 0 {
			m.w32(old, 0) // PTHREAD_CANCEL_ENABLE
		}
		m.Ret(0)
	})
}
