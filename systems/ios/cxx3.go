package ios

// More of libstdc++: a few std::string members and a minimal
// std::ostringstream. The stream keeps its text on the host, keyed by the
// object's address; only what apps have been seen to use is here.

import (
	"strconv"
	"strings"
)

func init() { extraRegistrations = append(extraRegistrations, registerCxx3) }

func registerCxx3(m *Machine) {
	reg := m.Register
	reg("__ZNSsC1ERKSaIcE", func(m *Machine) { m.w32(m.Arg(0), m.newStdRep("")); m.Ret(m.Arg(0)) })
	reg("__ZNSsC2ERKSaIcE", m.importFn("__ZNSsC1ERKSaIcE"))
	// _S_copy_chars(dest, begin, end)
	reg("__ZNSs13_S_copy_charsEPcPKcS1_", func(m *Machine) {
		if e, b := m.Arg(2), m.Arg(1); e > b {
			copy(m.RAM[m.Arg(0):], m.bytes(b, e-b))
		}
	})
	reg("__ZNSs13_S_copy_charsEPcS_S_", m.importFn("__ZNSs13_S_copy_charsEPcPKcS1_"))
	reg("__ZNKSs4findEPKcmm", func(m *Machine) {
		s, from := m.stdString(m.Arg(0)), int(m.Arg(2))
		pat := string(m.bytes(m.Arg(1), m.Arg(3)))
		if from <= len(s) {
			if i := strings.Index(s[from:], pat); i >= 0 {
				m.Ret(uint32(from + i))
				return
			}
		}
		m.Ret(0xffffffff)
	})

	streams := map[uint32]*strings.Builder{}
	stream := func(p uint32) *strings.Builder {
		b := streams[p]
		if b == nil {
			b = &strings.Builder{}
			streams[p] = b
		}
		return b
	}
	ctor := func(m *Machine) { streams[m.Arg(0)] = &strings.Builder{}; m.Ret(m.Arg(0)) }
	reg("__ZNSt19basic_ostringstreamIcSt11char_traitsIcESaIcEEC1ESt13_Ios_Openmode", ctor)
	reg("__ZNSt19basic_ostringstreamIcSt11char_traitsIcESaIcEEC2ESt13_Ios_Openmode", ctor)
	dtor := func(m *Machine) { delete(streams, m.Arg(0)); m.Ret(m.Arg(0)) }
	reg("__ZNSt19basic_ostringstreamIcSt11char_traitsIcESaIcEED1Ev", dtor)
	reg("__ZNSt19basic_ostringstreamIcSt11char_traitsIcESaIcEED2Ev", dtor)
	reg("__ZNSt19basic_ostringstreamIcSt11char_traitsIcESaIcEED0Ev", dtor)
	// str() returns the std::string through the hidden result pointer
	reg("__ZNKSt19basic_ostringstreamIcSt11char_traitsIcESaIcEE3strEv", func(m *Machine) {
		m.w32(m.Arg(0), m.newStdRep(stream(m.Arg(1)).String()))
		m.Ret(m.Arg(0))
	})
	// the stream's string buffer sits one word into the stream
	reg("__ZNKSt15basic_stringbufIcSt11char_traitsIcESaIcEE3strEv", func(m *Machine) {
		p := m.Arg(1)
		if _, ok := streams[p]; !ok {
			if _, ok := streams[p-4]; ok {
				p -= 4
			}
		}
		m.w32(m.Arg(0), m.newStdRep(stream(p).String()))
		m.Ret(m.Arg(0))
	})
	put := func(f func(m *Machine) string) HostFunc {
		return func(m *Machine) { stream(m.Arg(0)).WriteString(f(m)); m.Ret(m.Arg(0)) }
	}
	reg("__ZStlsISt11char_traitsIcEERSt13basic_ostreamIcT_ES5_PKc", put(func(m *Machine) string { return m.cstring(m.Arg(1)) }))
	reg("__ZStlsIcSt11char_traitsIcESaIcEERSt13basic_ostreamIT_T0_ES7_RKSbIS4_S5_T1_E", put(func(m *Machine) string { return m.stdString(m.Arg(1)) }))
	reg("__ZStlsISt11char_traitsIcEERSt13basic_ostreamIcT_ES5_c", put(func(m *Machine) string { return string([]byte{byte(m.Arg(1))}) }))
	reg("__ZSt16__ostream_insertIcSt11char_traitsIcEERSt13basic_ostreamIT_T0_ES6_PKS3_i", put(func(m *Machine) string { return string(m.bytes(m.Arg(1), m.Arg(2))) }))
	reg("__ZNSolsEi", put(func(m *Machine) string { return strconv.Itoa(int(int32(m.Arg(1)))) }))
	reg("__ZNSolsEj", put(func(m *Machine) string { return strconv.FormatUint(uint64(m.Arg(1)), 10) }))
	reg("__ZNSolsEl", m.importFn("__ZNSolsEi"))
	reg("__ZNSolsEm", m.importFn("__ZNSolsEj"))
}
