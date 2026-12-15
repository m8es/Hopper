package ios

// libc++'s iostreams, as far as apps built with iOS 7's SDK use them
// (Finding Nemo's Unity 5: string streams). The templates (basic_stringbuf,
// basic_stringstream, most of basic_ios) are compiled into the app; what
// it imports from libc++.dylib is ios_base, the basic_streambuf<char>
// base, a few basic_istream/basic_ostream members, the locale and two
// facets (ctype<char>, codecvt<char,char,mbstate_t>), shared_ptr counts
// and two std::__sort instantiations. They work on libc++'s own 32-bit
// ARM layouts:
//
//	ios_base (72 bytes): vptr, fmtflags +4, precision +8, width +12,
//	  rdstate +16, exceptions +20, rdbuf +24, locale +28, then callback
//	  and storage arrays to +72; basic_ios<char> adds tie +72, fill +76
//	basic_streambuf<char>: vptr, locale +4, eback/gptr/egptr +8..+16,
//	  pbase/pptr/epptr +20..+28; its vtable: 0-1 destructors, 2 imbue,
//	  3 setbuf, 4 seekoff, 5 seekpos, 6 sync, 7 showmanyc, 8 xsgetn,
//	  9 underflow, 10 uflow, 11 pbackfail, 12 xsputn, 13 overflow
//	basic_istream: vptr, gcount +4; basic_ostream: vptr; the basic_ios is
//	  a virtual base, found at this + vptr[-3]
//	fpos<mbstate_t>: a 128-byte mbstate_t, then the 64-bit offset at +128
//
// One locale (the classic "C" one) is shared by everything; it is a
// pointer that is never freed.

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	iosFlags, iosPrec, iosWidth, iosState, iosExc, iosRdbuf, iosLoc = 4, 8, 12, 16, 20, 24, 28
	iosFill                                                         = 76

	iosBad, iosEOF, iosFail = 1, 2, 4

	fmtDec, fmtHex, fmtInternal, fmtLeft, fmtOct = 0x2, 0x8, 0x10, 0x20, 0x40
	fmtShowbase, fmtShowpos, fmtSkipws, fmtUpper = 0x200, 0x800, 0x1000, 0x4000

	sbLoc, sbEback, sbGptr, sbEgptr, sbPbase, sbPptr, sbEpptr                  = 4, 8, 12, 16, 20, 24, 28
	sbSeekoff, sbSeekpos, sbXsgetn, sbUnderflow, sbUflow, sbXsputn, sbOverflow = 4, 5, 8, 9, 10, 12, 13

	lcxxEOF   = 0xffffffff
	fposBytes = 136 // fpos<mbstate_t>: 128-byte state, 64-bit offset
)

// lcxxIO is a machine's locale and facets.
type lcxxIO struct {
	imp                uint32 // the locale's __imp: what a locale object points at
	ctypeID, codecvtID uint32 // the facets' locale::id objects (data imports)
	ctype, codecvt     uint32 // the facets, made when first asked for
	ctypeTab           uint32
	sync.Mutex
}

var lcxxIOs sync.Map // *Machine -> *lcxxIO

func (m *Machine) lio() *lcxxIO {
	if v, ok := lcxxIOs.Load(m); ok {
		return v.(*lcxxIO)
	}
	v, _ := lcxxIOs.LoadOrStore(m, &lcxxIO{})
	return v.(*lcxxIO)
}

// locale is the one locale's value (made on first use).
func (m *Machine) lcxxLocale() uint32 {
	l := m.lio()
	if l.imp == 0 {
		l.imp = m.malloc(16)
		m.w32(l.imp+4, 1<<30) // shared owners: never released
	}
	return l.imp
}

// iosOf is the basic_ios (ios_base) of a stream object, its virtual base.
func (m *Machine) iosOf(stream uint32) uint32 {
	return stream + uint32(int32(m.r32(m.r32(stream)-12)))
}

func (m *Machine) iosSetState(ios, bits uint32) {
	st := m.r32(ios+iosState) | bits
	if m.r32(ios+iosRdbuf) == 0 {
		st |= iosBad
	}
	m.w32(ios+iosState, st)
}

// vcall calls virtual function slot of obj with the given arguments
// (obj first, after a struct-return pointer when sret is not 0).
func (m *Machine) vcall(obj uint32, slot int, sret uint32, args ...uint32) uint32 {
	fn := m.r32(m.r32(obj) + uint32(slot*4))
	all := []uint32{obj}
	if sret != 0 {
		all = []uint32{sret, obj}
	}
	all = append(all, args...)
	// one of Hopper's own functions (the base class's, or a facet's): call
	// it here, keeping the caller's argument registers
	if base := m.stubBase(); fn >= base && fn < base+uint32(len(m.imports))*8 && fn&7 == 0 && len(all) <= 4 {
		if f := m.imports[(fn-base)/8].fn; f != nil {
			saved := [4]uint32{m.CPU.R[0], m.CPU.R[1], m.CPU.R[2], m.CPU.R[3]}
			for i := range 4 {
				m.CPU.R[i] = 0
				if i < len(all) {
					m.CPU.R[i] = all[i]
				}
			}
			f(m)
			r := m.CPU.R[0]
			copy(m.CPU.R[:4], saved[:])
			return r
		}
	}
	r, _ := m.Call(fn, all...)
	return r
}

// sputn writes b through a stream buffer (its xsputn).
func (m *Machine) sputn(sb uint32, b []byte) uint32 {
	if len(b) == 0 {
		return 0
	}
	p := m.malloc(uint32(len(b)))
	copy(m.bytes(p, uint32(len(b))), b)
	n := m.vcall(sb, sbXsputn, 0, p, uint32(len(b)))
	m.free(p)
	return n
}

// darwinCtype is the mask table of the "C" locale, as Darwin's
// _DefaultRuneLocale has it (libc++'s ctype_base masks are these bits).
func darwinCtype(c byte) uint32 {
	const (
		alpha, cntrl, digit, graph, lower = 0x100, 0x200, 0x400, 0x800, 0x1000
		punct, space, upper, xdigit       = 0x2000, 0x4000, 0x8000, 0x10000
		blank, print                      = 0x20000, 0x40000
	)
	var m uint32
	switch {
	case c >= 0x80:
		return 0
	case c < 0x20 || c == 0x7f:
		m |= cntrl
	default:
		m |= print
	}
	switch {
	case c == ' ':
		m |= space | blank
	case c == '\t':
		m |= space | blank
	case c >= '\n' && c <= '\r':
		m |= space
	case c >= '0' && c <= '9':
		m |= digit | graph | xdigit
	case c >= 'a' && c <= 'z':
		m |= alpha | lower | graph
		if c <= 'f' {
			m |= xdigit
		}
	case c >= 'A' && c <= 'Z':
		m |= alpha | upper | graph
		if c <= 'F' {
			m |= xdigit
		}
	case c > ' ' && c < 0x7f:
		m |= punct | graph
	}
	return m
}

// lcxxFacet makes a facet object: its vtable of host functions (two
// destructors and __on_zero_shared first), then the given fields.
func (m *Machine) lcxxFacet(prefix string, slots []HostFunc, fields ...uint32) uint32 {
	dtor := func(m *Machine) {}
	all := append([]HostFunc{dtor, dtor, func(m *Machine) {}}, slots...)
	vt := m.malloc(uint32(4 * len(all)))
	for i, f := range all {
		name := fmt.Sprintf("___hopper_%s_%d", prefix, i)
		m.Register(name, f)
		m.w32(vt+uint32(4*i), m.stubFor(name))
	}
	obj := m.malloc(uint32(8 + 4*len(fields)))
	m.w32(obj, vt)
	m.w32(obj+4, 1<<30) // shared owners: never released
	for i, v := range fields {
		m.w32(obj+8+uint32(4*i), v)
	}
	return obj
}

func (m *Machine) lcxxFacetFor(id uint32) uint32 {
	l := m.lio()
	switch id {
	case l.ctypeID:
		if l.ctype == 0 {
			tab := m.malloc(256 * 4)
			for c := 0; c < 256; c++ {
				m.w32(tab+uint32(4*c), darwinCtype(byte(c)))
			}
			l.ctypeTab = tab
			mapRange := func(f func(byte) byte) HostFunc { // (lo, hi): in place, returns hi
				return func(m *Machine) {
					lo, hi := m.Arg(1), m.Arg(2)
					for p := lo; p < hi; p++ {
						m.RAM[p] = f(m.RAM[p])
					}
					m.Ret(hi)
				}
			}
			up := func(c byte) byte { return byte(strings.ToUpper(string(rune(c)))[0]) }
			down := func(c byte) byte { return byte(strings.ToLower(string(rune(c)))[0]) }
			ascii := func(f func(byte) byte) func(byte) byte {
				return func(c byte) byte {
					if c >= 0x80 {
						return c
					}
					return f(c)
				}
			}
			up, down = ascii(up), ascii(down)
			copyRange := func(m *Machine, lo, hi, to uint32) { // (lo, hi, to): copies, returns hi
				copy(m.RAM[to:to+hi-lo], m.RAM[lo:hi])
				m.Ret(hi)
			}
			l.ctype = m.lcxxFacet("ctype", []HostFunc{
				func(m *Machine) { m.Ret(uint32(up(byte(m.Arg(1))))) }, // do_toupper(c)
				mapRange(up), // do_toupper(lo, hi)
				func(m *Machine) { m.Ret(uint32(down(byte(m.Arg(1))))) }, // do_tolower(c)
				mapRange(down), // do_tolower(lo, hi)
				func(m *Machine) { m.Ret(m.Arg(1) & 0xff) }, // do_widen(c)
				func(m *Machine) { copyRange(m, m.Arg(1), m.Arg(2), m.Arg(3)) },
				func(m *Machine) { m.Ret(m.Arg(1) & 0xff) }, // do_narrow(c, dfault)
				func(m *Machine) { copyRange(m, m.Arg(1), m.Arg(2), m.Arg(4)) },
			}, tab, 0)
		}
		return l.ctype
	case l.codecvtID:
		if l.codecvt == 0 {
			l.codecvt = m.lcxxFacet("codecvt", []HostFunc{
				func(m *Machine) { m.Ret(3) },                                // do_out: noconv
				func(m *Machine) { m.Ret(3) },                                // do_in
				func(m *Machine) { m.Ret(3) },                                // do_unshift
				func(m *Machine) { m.Ret(1) },                                // do_encoding
				func(m *Machine) { m.Ret(1) },                                // do_always_noconv
				func(m *Machine) { m.Ret(min(m.Arg(3)-m.Arg(2), m.Arg(4))) }, // do_length(st, frm, end, max)
				func(m *Machine) { m.Ret(1) },                                // do_max_length
			})
		}
		return l.codecvt
	}
	return 0
}

// formatInt is what operator<< writes for an integer, by the stream's
// flags, width and fill (the width is used up).
func (m *Machine) formatInt(ios uint32, v int64, signed bool) string {
	fl := m.r32(ios + iosFlags)
	var s, prefix string
	switch {
	case fl&fmtHex != 0:
		s = strconv.FormatUint(uint64(uint32(v)), 16)
		if fl&fmtShowbase != 0 && v != 0 {
			prefix = "0x"
		}
	case fl&fmtOct != 0:
		s = strconv.FormatUint(uint64(uint32(v)), 8)
		if fl&fmtShowbase != 0 && v != 0 {
			prefix = "0"
		}
	default:
		if signed && v < 0 {
			prefix, s = "-", strconv.FormatInt(-v, 10)
		} else {
			s = strconv.FormatInt(v, 10)
			if signed && fl&fmtShowpos != 0 {
				prefix = "+"
			}
		}
	}
	if fl&fmtUpper != 0 {
		s, prefix = strings.ToUpper(s), strings.ToUpper(prefix)
	}
	w := int(int32(m.r32(ios + iosWidth)))
	m.w32(ios+iosWidth, 0)
	fill := m.r32(ios + iosFill)
	if fill == lcxxEOF {
		fill = ' '
	}
	pad := strings.Repeat(string(rune(byte(fill))), max(0, w-len(prefix)-len(s)))
	switch {
	case fl&fmtLeft != 0:
		return prefix + s + pad
	case fl&fmtInternal != 0:
		return prefix + pad + s
	}
	return pad + prefix + s
}

func init() {
	extraRegistrations = append(extraRegistrations, registerLibcxxIO)
	// the facets' ids live in libc++: the app takes their addresses
	dataSymbols["__ZNSt3__15ctypeIcE2idE"] = func(m *Machine) uint32 {
		p := m.malloc(8)
		m.lio().ctypeID = p
		return p
	}
	dataSymbols["__ZNSt3__17codecvtIcc11__mbstate_tE2idE"] = func(m *Machine) uint32 {
		p := m.malloc(8)
		m.lio().codecvtID = p
		return p
	}
	for _, t := range []string{"13basic_istream", "13basic_ostream", "14basic_iostream", "15basic_streambuf"} {
		name := "NSt3__1" + t + "IcNS_11char_traitsIcEEEE"
		dataSymbols["__ZTI"+name] = func(m *Machine) uint32 { // type_info: vptr, name
			p := m.malloc(16)
			n := m.malloc(uint32(len(name) + 1))
			copy(m.bytes(n, uint32(len(name))), name)
			m.w32(p+4, n)
			return p
		}
	}
}

func registerLibcxxIO(m *Machine) {
	reg := m.Register
	const (
		ios_  = "__ZNSt3__18ios_base"
		sb_   = "__ZNSt3__115basic_streambufIcNS_11char_traitsIcEEE"
		is_   = "__ZNSt3__113basic_istreamIcNS_11char_traitsIcEEE"
		os_   = "__ZNSt3__113basic_ostreamIcNS_11char_traitsIcEEE"
		ios2_ = "__ZNSt3__114basic_iostreamIcNS_11char_traitsIcEEE"
	)
	retThis := func(m *Machine) { m.Ret(m.Arg(0)) }

	// ---- ios_base ----
	reg(ios_+"4initEPv", func(m *Machine) {
		ios, sb := m.Arg(0), m.Arg(1)
		clear(m.bytes(ios+4, 68))
		m.w32(ios+iosRdbuf, sb)
		if sb == 0 {
			m.w32(ios+iosState, iosBad)
		}
		m.w32(ios+iosFlags, fmtSkipws|fmtDec)
		m.w32(ios+iosPrec, 6)
		m.w32(ios+iosLoc, m.lcxxLocale())
	})
	reg(ios_+"5clearEj", func(m *Machine) {
		ios := m.Arg(0)
		m.w32(ios+iosState, 0)
		m.iosSetState(ios, m.Arg(1)) // exceptions are never thrown here
	})
	reg(ios_+"33__set_badbit_and_consider_rethrowEv", func(m *Machine) {
		m.w32(m.Arg(0)+iosState, m.r32(m.Arg(0)+iosState)|iosBad)
	})
	reg("__ZNKSt3__18ios_base6getlocEv", func(m *Machine) { // (sret, this)
		m.w32(m.Arg(0), m.r32(m.Arg(1)+iosLoc))
	})
	reg("__ZNSt3__19basic_iosIcNS_11char_traitsIcEEED2Ev", retThis)

	// ---- locale ----
	reg("__ZNSt3__16localeC1ERKS0_", func(m *Machine) { m.w32(m.Arg(0), m.r32(m.Arg(1))); m.Ret(m.Arg(0)) })
	reg("__ZNSt3__16localeD1Ev", retThis)
	reg("__ZNKSt3__16locale9use_facetERNS0_2idE", func(m *Machine) {
		f := m.lcxxFacetFor(m.Arg(1))
		if f == 0 {
			m.stop("std::locale: a facet Hopper doesn't have was asked for (libc++ would throw bad_cast)")
			return
		}
		m.Ret(f)
	})
	reg("__ZNKSt3__16locale9has_facetERNS0_2idE", func(m *Machine) { m.Ret(b2w(m.lcxxFacetFor(m.Arg(1)) != 0)) })

	// ---- basic_streambuf<char>: the base class's members ----
	reg(sb_+"C2Ev", func(m *Machine) {
		sb := m.Arg(0)
		m.w32(sb+sbLoc, m.lcxxLocale())
		clear(m.bytes(sb+sbEback, 24))
		m.Ret(sb)
	})
	reg(sb_+"D2Ev", retThis)
	reg(sb_+"5imbueERKNS_6localeE", func(m *Machine) {})
	reg(sb_+"6setbufEPci", retThis)
	reg(sb_+"4syncEv", func(m *Machine) { m.Ret(0) })
	reg(sb_+"9showmanycEv", func(m *Machine) { m.Ret(0) })
	reg(sb_+"5uflowEv", func(m *Machine) {
		sb := m.Arg(0)
		if m.vcall(sb, sbUnderflow, 0) == lcxxEOF {
			m.Ret(lcxxEOF)
			return
		}
		g := m.r32(sb + sbGptr)
		m.w32(sb+sbGptr, g+1)
		m.Ret(uint32(m.RAM[g]))
	})
	reg(sb_+"6xsgetnEPci", func(m *Machine) {
		sb, s, n := m.Arg(0), m.Arg(1), int32(m.Arg(2))
		var i int32
		for i < n {
			if g, e := m.r32(sb+sbGptr), m.r32(sb+sbEgptr); g < e {
				k := min(int32(e-g), n-i)
				copy(m.RAM[s+uint32(i):], m.RAM[g:g+uint32(k)])
				m.w32(sb+sbGptr, g+uint32(k))
				i += k
				continue
			}
			c := m.vcall(sb, sbUflow, 0)
			if c == lcxxEOF || m.Halt != "" {
				break
			}
			m.RAM[s+uint32(i)] = byte(c)
			i++
		}
		m.Ret(uint32(i))
	})
	reg(sb_+"6xsputnEPKci", func(m *Machine) {
		sb, s, n := m.Arg(0), m.Arg(1), int32(m.Arg(2))
		var i int32
		for i < n {
			if p, e := m.r32(sb+sbPptr), m.r32(sb+sbEpptr); p < e {
				k := min(int32(e-p), n-i)
				copy(m.RAM[p:p+uint32(k)], m.RAM[s+uint32(i):])
				m.w32(sb+sbPptr, p+uint32(k))
				i += k
				continue
			}
			if m.vcall(sb, sbOverflow, 0, uint32(m.RAM[s+uint32(i)])) == lcxxEOF || m.Halt != "" {
				break
			}
			i++
		}
		m.Ret(uint32(i))
	})

	// ---- basic_ostream<char> ----
	reg(os_+"6sentryC1ERS3_", func(m *Machine) { // (this, os): ok if the stream is good
		s, os := m.Arg(0), m.Arg(1)
		m.RAM[s] = byte(b2w(m.r32(m.iosOf(os)+iosState) == 0))
		m.w32(s+4, os)
		m.Ret(s)
	})
	reg(os_+"6sentryD1Ev", retThis)
	reg(os_+"5writeEPKci", func(m *Machine) {
		os, s, n := m.Arg(0), m.Arg(1), m.Arg(2)
		ios := m.iosOf(os)
		if m.r32(ios+iosState) == 0 && n > 0 {
			if m.vcall(m.r32(ios+iosRdbuf), sbXsputn, 0, s, n) != n {
				m.iosSetState(ios, iosBad)
			}
		}
		m.Ret(os)
	})
	putInt := func(signed bool, mask uint32) HostFunc {
		return func(m *Machine) {
			os := m.Arg(0)
			ios := m.iosOf(os)
			v := int64(m.Arg(1) & mask)
			if signed {
				v = int64(int32(m.Arg(1)))
			}
			if m.r32(ios+iosState) == 0 {
				out := m.formatInt(ios, v, signed)
				if m.sputn(m.r32(ios+iosRdbuf), []byte(out)) != uint32(len(out)) {
					m.iosSetState(ios, iosBad)
				}
			}
			m.Ret(os)
		}
	}
	reg(os_+"lsEi", putInt(true, 0xffffffff))
	reg(os_+"lsEj", putInt(false, 0xffffffff))
	reg(os_+"lsEt", putInt(false, 0xffff))

	// ---- basic_istream<char> ----
	reg(is_+"4readEPci", func(m *Machine) {
		is, s, n := m.Arg(0), m.Arg(1), m.Arg(2)
		ios := m.iosOf(is)
		var got uint32
		if m.r32(ios+iosState) == 0 {
			got = m.vcall(m.r32(ios+iosRdbuf), sbXsgetn, 0, s, n)
			if got != n {
				m.iosSetState(ios, iosFail|iosEOF)
			}
		} else {
			m.iosSetState(ios, iosFail)
		}
		m.w32(is+4, got) // gcount
		m.Ret(is)
	})
	// seekoff(off, dir, which) and seekpos(pos, which) give an fpos
	// through a struct-return buffer; -1 in its offset is failure
	seekResult := func(m *Machine, call func(sret uint32)) int64 {
		buf := m.malloc(fposBytes)
		clear(m.bytes(buf, fposBytes))
		call(buf)
		off := int64(uint64(m.r32(buf+128)) | uint64(m.r32(buf+132))<<32)
		m.free(buf)
		return off
	}
	const modeIn = 0x08
	seekg := func(m *Machine, is uint32, off int64, dir uint32, abs bool) {
		ios := m.iosOf(is)
		m.w32(ios+iosState, m.r32(ios+iosState)&^iosEOF)
		if m.r32(ios+iosState)&(iosFail|iosBad) != 0 {
			return
		}
		sb := m.r32(ios + iosRdbuf)
		var r int64
		if abs {
			pos := make([]uint32, fposBytes/4+1)
			pos[32], pos[33] = uint32(off), uint32(uint64(off)>>32)
			pos[34] = modeIn
			r = seekResult(m, func(sret uint32) { m.vcall(sb, sbSeekpos, sret, pos...) })
		} else {
			r = seekResult(m, func(sret uint32) {
				m.vcall(sb, sbSeekoff, sret, uint32(off), uint32(uint64(off)>>32), dir, modeIn)
			})
		}
		if r == -1 {
			m.iosSetState(ios, iosFail)
		}
	}
	reg(is_+"5seekgExNS_8ios_base7seekdirE", func(m *Machine) { // (this, off in r1:r2, dir in r3)
		is := m.Arg(0)
		seekg(m, is, int64(uint64(m.Arg(1))|uint64(m.Arg(2))<<32), m.Arg(3), false)
		m.Ret(is)
	})
	reg(is_+"5seekgENS_4fposI11__mbstate_tEE", func(m *Machine) { // (this, fpos by value from r1)
		is := m.Arg(0)
		seekg(m, is, int64(uint64(m.Arg(1+32))|uint64(m.Arg(1+33))<<32), 0, true)
		m.Ret(is)
	})
	reg(is_+"5tellgEv", func(m *Machine) { // (sret, this)
		ret, is := m.Arg(0), m.Arg(1)
		ios := m.iosOf(is)
		off := int64(-1)
		if m.r32(ios+iosState)&(iosFail|iosBad) == 0 {
			sb := m.r32(ios + iosRdbuf)
			off = seekResult(m, func(sret uint32) { m.vcall(sb, sbSeekoff, sret, 0, 0, 1, modeIn) })
		}
		clear(m.bytes(ret, fposBytes))
		m.w32(ret+128, uint32(off))
		m.w32(ret+132, uint32(uint64(off)>>32))
	})

	// ---- the stream destructors: the base-object ones do nothing (the
	// templates in the app destroy their own parts); the deleting ones
	// free; the thunks find the whole object first ----
	for _, c := range []string{is_, os_, ios2_} {
		reg(c+"D2Ev", retThis)
		reg(c+"D1Ev", retThis)
		reg(c+"D0Ev", func(m *Machine) { m.free(m.Arg(0)) })
	}
	thunk := func(adjust func(m *Machine, this uint32) uint32, target string) HostFunc {
		return func(m *Machine) {
			m.CPU.R[0] = adjust(m, m.Arg(0))
			m.importFn(target)(m)
		}
	}
	virt := func(m *Machine, this uint32) uint32 { return this + uint32(int32(m.r32(m.r32(this)-12))) }
	for _, c := range []string{"13basic_istream", "13basic_ostream", "14basic_iostream"} {
		for _, d := range []string{"D0Ev", "D1Ev"} {
			reg("__ZTv0_n12_NSt3__1"+c+"IcNS_11char_traitsIcEEE"+d, thunk(virt, "__ZNSt3__1"+c+"IcNS_11char_traitsIcEEE"+d))
		}
	}
	for _, d := range []string{"D0Ev", "D1Ev"} {
		reg("__ZThn8_NSt3__114basic_iostreamIcNS_11char_traitsIcEEE"+d,
			thunk(func(m *Machine, this uint32) uint32 { return this - 8 }, ios2_+d))
	}

	// ---- shared_ptr's counts: vptr, owners +4, weak owners +8; vtable
	// 0-1 destructors, 2 __on_zero_shared, 3 __get_deleter, 4
	// __on_zero_shared_weak ----
	const swc = "__ZNSt3__119__shared_weak_count"
	reg(swc+"12__add_sharedEv", func(m *Machine) { c := m.Arg(0); m.w32(c+4, m.r32(c+4)+1) })
	reg(swc+"16__release_sharedEv", func(m *Machine) {
		c := m.Arg(0)
		n := m.r32(c+4) - 1
		m.w32(c+4, n)
		if n != lcxxEOF { // -1: the last owner has gone
			return
		}
		m.vcall(c, 2, 0)
		w := m.r32(c+8) - 1
		m.w32(c+8, w)
		if w == lcxxEOF {
			m.vcall(c, 4, 0)
		}
	})
	reg(swc+"D2Ev", retThis)
	reg("__ZNKSt3__119__shared_weak_count13__get_deleterERKSt9type_info", func(m *Machine) { m.Ret(0) })

	// ---- the rest ----
	reg("__ZNKSt3__120__vector_base_commonILb1EE20__throw_length_errorEv", func(m *Machine) {
		m.stop("std::vector too long (libc++ threw length_error)")
	})
	reg("__ZNKSt3__120__vector_base_commonILb1EE20__throw_out_of_rangeEv", func(m *Machine) {
		m.stop("std::vector index out of range (libc++ threw out_of_range)")
	})
	sortWords := func(signed bool) HostFunc { // (first, last, less&)
		return func(m *Machine) {
			first, last := m.Arg(0), m.Arg(1)
			if last <= first {
				return
			}
			n := (last - first) / 4
			v := make([]uint32, n)
			for i := range v {
				v[i] = m.r32(first + uint32(4*i))
			}
			if signed {
				slices.SortFunc(v, func(a, b uint32) int { return cmp.Compare(int32(a), int32(b)) })
			} else {
				slices.Sort(v)
			}
			for i, x := range v {
				m.w32(first+uint32(4*i), x)
			}
		}
	}
	reg("__ZNSt3__16__sortIRNS_6__lessIiiEEPiEEvT0_S5_T_", sortWords(true))
	reg("__ZNSt3__16__sortIRNS_6__lessIjjEEPjEEvT0_S5_T_", sortWords(false))
}
