package ios

import "strings"

// The parts of libstdc++ (GCC's C++ library, old copy-on-write std::string)
// that apps call out of line. A std::string is one pointer to its
// characters; a header sits just before them: length, capacity, refcount.

func init() {
	extraRegistrations = append(extraRegistrations, registerCxx)
}

func (m *Machine) newStdRep(s string) uint32 {
	n := uint32(len(s))
	p := m.malloc(12 + n + 1)
	m.w32(p, n)
	m.w32(p+4, n)
	m.w32(p+8, 0)
	copy(m.RAM[p+12:], s)
	m.RAM[p+12+n] = 0
	return p + 12
}

func (m *Machine) stdString(obj uint32) string {
	data := m.r32(obj)
	if data == 0 {
		return ""
	}
	n := m.r32(data - 12)
	return string(m.bytes(data, n))
}

func (m *Machine) setStdString(obj uint32, s string) {
	old := m.r32(obj)
	m.w32(obj, m.newStdRep(s))
	if old != 0 && old-12 != m.emptyRep {
		if rc := int32(m.r32(old - 4)); rc > 0 {
			m.w32(old-4, uint32(rc-1)) // still shared
		} else {
			m.free(old - 12)
		}
	}
}

func registerCxx(m *Machine) {
	reg := m.Register
	nop := func(m *Machine) { m.Ret(m.Arg(0)) }
	reg("__ZNSt8ios_base4InitC1Ev", nop)
	reg("__ZNSt8ios_base4InitD1Ev", nop)
	reg("__ZNSaIcEC1Ev", nop)
	reg("__ZNSaIcED1Ev", nop)
	reg("__ZNSaIcEC1ERKS_", nop)
	// constructors and destructor
	reg("__ZNSs4swapERSs", func(m *Machine) { // a string is one pointer to its rep
		a, b := m.Arg(0), m.Arg(1)
		va, vb := m.r32(a), m.r32(b)
		m.w32(a, vb)
		m.w32(b, va)
	})
	reg("__ZNSsC1Ev", func(m *Machine) { m.w32(m.Arg(0), m.newStdRep("")); m.Ret(m.Arg(0)) })
	reg("__ZNSsC1EPKcRKSaIcE", func(m *Machine) { m.w32(m.Arg(0), m.newStdRep(m.cstring(m.Arg(1)))); m.Ret(m.Arg(0)) })
	reg("__ZNSsC1EPKcmRKSaIcE", func(m *Machine) {
		m.w32(m.Arg(0), m.newStdRep(string(m.bytes(m.Arg(1), m.Arg(2)))))
		m.Ret(m.Arg(0))
	})
	reg("__ZNSsC1ERKSs", func(m *Machine) { m.w32(m.Arg(0), m.newStdRep(m.stdString(m.Arg(1)))); m.Ret(m.Arg(0)) })
	reg("__ZNSsC1EmcRKSaIcE", func(m *Machine) {
		m.w32(m.Arg(0), m.newStdRep(strings.Repeat(string([]byte{byte(m.Arg(2))}), int(m.Arg(1)))))
		m.Ret(m.Arg(0))
	})
	reg("__ZNSsD1Ev", func(m *Machine) {
		if d := m.r32(m.Arg(0)); d != 0 && d-12 != m.emptyRep {
			if rc := int32(m.r32(d - 4)); rc > 0 {
				m.w32(d-4, uint32(rc-1)) // another string shares it
			} else {
				m.free(d - 12)
			}
			m.w32(m.Arg(0), 0)
		}
		m.Ret(m.Arg(0))
	})
	reg("__ZNSsD2Ev", m.importFn("__ZNSsD1Ev"))
	// assignment and appending
	reg("__ZNSsaSEPKc", func(m *Machine) { m.setStdString(m.Arg(0), m.cstring(m.Arg(1))); m.Ret(m.Arg(0)) })
	reg("__ZNSsaSERKSs", func(m *Machine) { m.setStdString(m.Arg(0), m.stdString(m.Arg(1))); m.Ret(m.Arg(0)) })
	reg("__ZNSs6assignEPKc", m.importFn("__ZNSsaSEPKc"))
	reg("__ZNSs6assignERKSs", m.importFn("__ZNSsaSERKSs"))
	reg("__ZNSs6assignEPKcm", func(m *Machine) {
		m.setStdString(m.Arg(0), string(m.bytes(m.Arg(1), m.Arg(2))))
		m.Ret(m.Arg(0))
	})
	reg("__ZNSspLEc", func(m *Machine) {
		m.setStdString(m.Arg(0), m.stdString(m.Arg(0))+string([]byte{byte(m.Arg(1))}))
		m.Ret(m.Arg(0))
	})
	reg("__ZNSspLEPKc", func(m *Machine) {
		m.setStdString(m.Arg(0), m.stdString(m.Arg(0))+m.cstring(m.Arg(1)))
		m.Ret(m.Arg(0))
	})
	reg("__ZNSspLERKSs", func(m *Machine) {
		m.setStdString(m.Arg(0), m.stdString(m.Arg(0))+m.stdString(m.Arg(1)))
		m.Ret(m.Arg(0))
	})
	reg("__ZNSs6appendEPKc", m.importFn("__ZNSspLEPKc"))
	reg("__ZNSs6appendERKSs", m.importFn("__ZNSspLERKSs"))
	reg("__ZNSs6appendEPKcm", func(m *Machine) {
		m.setStdString(m.Arg(0), m.stdString(m.Arg(0))+string(m.bytes(m.Arg(1), m.Arg(2))))
		m.Ret(m.Arg(0))
	})
	reg("__ZNSs9push_backEc", func(m *Machine) {
		m.setStdString(m.Arg(0), m.stdString(m.Arg(0))+string([]byte{byte(m.Arg(1))}))
	})
	// access
	reg("__ZNSsixEm", func(m *Machine) { m.Ret(m.r32(m.Arg(0)) + m.Arg(1)) })
	reg("__ZNKSsixEm", m.importFn("__ZNSsixEm"))
	reg("__ZNSs2atEm", m.importFn("__ZNSsixEm"))
	reg("__ZNKSs5c_strEv", func(m *Machine) { m.Ret(m.r32(m.Arg(0))) })
	reg("__ZNKSs4dataEv", m.importFn("__ZNKSs5c_strEv"))
	reg("__ZNKSs6lengthEv", func(m *Machine) { m.Ret(uint32(len(m.stdString(m.Arg(0))))) })
	reg("__ZNKSs4sizeEv", m.importFn("__ZNKSs6lengthEv"))
	reg("__ZNSs5clearEv", func(m *Machine) { m.setStdString(m.Arg(0), "") })
	// reserve really makes room: inline code may write up to the
	// capacity it asked for without calling back in
	reg("__ZNSs7reserveEm", func(m *Machine) {
		obj, want := m.Arg(0), m.Arg(1)
		d := m.r32(obj)
		if d == 0 {
			return
		}
		n := m.r32(d - 12)
		want = max(want, n)
		if d-12 != m.emptyRep && m.r32(d-8) >= want && int32(m.r32(d-4)) <= 0 {
			return
		}
		str := m.stdString(obj)
		p := m.malloc(12 + want + 1)
		m.w32(p, n)
		m.w32(p+4, want)
		m.w32(p+8, 0)
		copy(m.RAM[p+12:], str)
		m.RAM[p+12+n] = 0
		m.w32(obj, p+12)
		if d-12 != m.emptyRep {
			if rc := int32(m.r32(d - 4)); rc > 0 {
				m.w32(d-4, uint32(rc-1))
			} else {
				m.free(d - 12)
			}
		}
	})
	// searching and comparing
	npos := uint32(0xffffffff)
	reg("__ZNKSs4findEcm", func(m *Machine) {
		s, from := m.stdString(m.Arg(0)), int(m.Arg(2))
		if from > len(s) {
			m.Ret(npos)
			return
		}
		if i := strings.IndexByte(s[from:], byte(m.Arg(1))); i >= 0 {
			m.Ret(uint32(from + i))
			return
		}
		m.Ret(npos)
	})
	reg("__ZNKSs4findEPKcm", func(m *Machine) {
		s, from := m.stdString(m.Arg(0)), int(m.Arg(2))
		if from > len(s) {
			m.Ret(npos)
			return
		}
		if i := strings.Index(s[from:], m.cstring(m.Arg(1))); i >= 0 {
			m.Ret(uint32(from + i))
			return
		}
		m.Ret(npos)
	})
	reg("__ZNKSs4findERKSsm", func(m *Machine) {
		s, from := m.stdString(m.Arg(0)), int(m.Arg(2))
		if from > len(s) {
			m.Ret(npos)
			return
		}
		if i := strings.Index(s[from:], m.stdString(m.Arg(1))); i >= 0 {
			m.Ret(uint32(from + i))
			return
		}
		m.Ret(npos)
	})
	reg("__ZNKSs5rfindEcm", func(m *Machine) {
		s := m.stdString(m.Arg(0))
		if to := int(m.Arg(2)); to < len(s) {
			s = s[:to+1]
		}
		if i := strings.LastIndexByte(s, byte(m.Arg(1))); i >= 0 {
			m.Ret(uint32(i))
			return
		}
		m.Ret(npos)
	})
	reg("__ZNKSs5rfindEPKcm", func(m *Machine) {
		s, sub := m.stdString(m.Arg(0)), m.cstring(m.Arg(1))
		// the last match starting at or before pos
		if to := int(m.Arg(2)); to >= 0 && to+len(sub) < len(s) {
			s = s[:to+len(sub)]
		}
		if i := strings.LastIndex(s, sub); i >= 0 {
			m.Ret(uint32(i))
			return
		}
		m.Ret(npos)
	})
	reg("__ZNKSs7compareEPKc", func(m *Machine) {
		m.Ret(uint32(int32(strings.Compare(m.stdString(m.Arg(0)), m.cstring(m.Arg(1))))))
	})
	reg("__ZNKSs7compareERKSs", func(m *Machine) {
		m.Ret(uint32(int32(strings.Compare(m.stdString(m.Arg(0)), m.stdString(m.Arg(1))))))
	})
	// substr returns a string by value: r0 is where it goes
	reg("__ZNKSs6substrEmm", func(m *Machine) {
		out, s, pos, n := m.Arg(0), m.stdString(m.Arg(1)), int(m.Arg(2)), int(m.Arg(3))
		if pos > len(s) {
			m.stop("std::string::substr out of range")
			return
		}
		if n < 0 || pos+n > len(s) || n == int(int32(-1)) {
			n = len(s) - pos
		}
		m.w32(out, m.newStdRep(s[pos:pos+n]))
		m.Ret(out)
	})
	// begin/end on a non-const string make it unique first, since the
	// caller may write through the iterator
	unshare := func(m *Machine, obj uint32) uint32 {
		if d := m.r32(obj); d != 0 && (d-12 == m.emptyRep || int32(m.r32(d-4)) > 0) {
			m.setStdString(obj, m.stdString(obj))
		}
		return m.r32(obj)
	}
	reg("__ZNSs5beginEv", func(m *Machine) { m.Ret(unshare(m, m.Arg(0))) })
	reg("__ZNSs3endEv", func(m *Machine) {
		d := unshare(m, m.Arg(0))
		m.Ret(d + m.r32(d-12))
	})
	replace := func(m *Machine) {
		s, pos, n1 := m.stdString(m.Arg(0)), int(m.Arg(1)), int(m.Arg(2))
		with := string(m.bytes(m.Arg(3), m.Arg(4)))
		if pos > len(s) {
			pos = len(s)
		}
		if n1 < 0 || pos+n1 > len(s) {
			n1 = len(s) - pos
		}
		m.setStdString(m.Arg(0), s[:pos]+with+s[pos+n1:])
		m.Ret(m.Arg(0))
	}
	reg("__ZNSs15_M_replace_safeEmmPKcm", replace)
	// replace(iterator i1, iterator i2, const char* k1, const char* k2)
	reg("__ZNSs7replaceEN9__gnu_cxx17__normal_iteratorIPcSsEES2_NS0_IPKcSsEES5_", func(m *Machine) {
		obj := m.Arg(0)
		s, d := m.stdString(obj), m.r32(obj)
		i1, i2, k1, k2 := m.Arg(1), m.Arg(2), m.Arg(3), m.Arg(4)
		pos, end := int(i1-d), int(i2-d)
		if pos < 0 || end < pos || end > len(s) || k2 < k1 {
			m.stop("std::string::replace out of range")
			return
		}
		m.setStdString(obj, s[:pos]+string(m.bytes(k1, k2-k1))+s[end:])
		m.Ret(obj)
	})
	reg("__ZNSs7replaceEmmPKcm", replace)
	reg("__ZNSs5eraseEmm", func(m *Machine) {
		s, pos, n := m.stdString(m.Arg(0)), int(m.Arg(1)), int(m.Arg(2))
		if pos > len(s) {
			pos = len(s)
		}
		if n < 0 || pos+n > len(s) || uint32(n) == npos {
			n = len(s) - pos
		}
		m.setStdString(m.Arg(0), s[:pos]+s[pos+n:])
		m.Ret(m.Arg(0))
	})
	reg("__ZNSs6resizeEmc", func(m *Machine) {
		s, n := m.stdString(m.Arg(0)), int(m.Arg(1))
		if len(s) < n {
			s += strings.Repeat(string([]byte{byte(m.Arg(2))}), n-len(s))
		}
		m.setStdString(m.Arg(0), s[:n])
	})
	reg("__ZNSs6resizeEm", func(m *Machine) {
		s, n := m.stdString(m.Arg(0)), int(m.Arg(1))
		if len(s) < n {
			s += string(make([]byte, n-len(s)))
		}
		m.setStdString(m.Arg(0), s[:n])
	})
	// type_info vtables: anything non-zero will do while nothing throws
	for _, sym := range []string{"__ZTVN10__cxxabiv117__class_type_infoE", "__ZTVN10__cxxabiv119__pointer_type_infoE",
		"__ZTVN10__cxxabiv120__si_class_type_infoE", "__ZTVN10__cxxabiv121__vmi_class_type_infoE"} {
		dataSymbols[sym] = func(m *Machine) uint32 { return m.malloc(64) + 8 }
	}
}
