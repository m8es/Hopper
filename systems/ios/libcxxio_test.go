package ios

import (
	"testing"

	"leapemu/core/arm"
)

// An ostream as libc++ lays it out (vptr, its basic_ios found through
// vptr[-3]) over a stream buffer with room in its put area: ios_base::init,
// operator<< with the stream's flags, write, and the ctype facet.
func TestLibcxxIO(t *testing.T) {
	m := &Machine{RAM: make([]byte, 0x1800000)}
	m.CPU = arm.New(m.RAM, 0, nil)
	m.importIdx = map[string]int{}
	m.heap.init(0x1500000, 0x1800000)
	registerLibcxxIO(m)
	call := func(name string, args ...uint32) uint32 {
		for i, a := range args {
			m.CPU.R[i] = a
		}
		m.imports[m.importIdx[name]].fn(m)
		return m.CPU.R[0]
	}
	const os, vt, sb, buf = 0x2000, 0x3000, 0x4000, 0x5000
	m.w32(vt-12, 8) // the basic_ios is 8 bytes into the object
	m.w32(os, vt)
	// the stream buffer's vtable: libc++'s base members (xsputn at 12)
	const sbvt = 0x3800
	m.w32(sb, sbvt)
	m.w32(sbvt+4*sbXsputn, m.stubFor("__ZNSt3__115basic_streambufIcNS_11char_traitsIcEEE6xsputnEPKci"))
	ios := uint32(os + 8)
	call("__ZNSt3__18ios_base4initEPv", ios, sb)
	m.w32(ios+iosFill, lcxxEOF)
	m.w32(sb+sbPbase, buf)
	m.w32(sb+sbPptr, buf)
	m.w32(sb+sbEpptr, buf+256)
	const o = "__ZNSt3__113basic_ostreamIcNS_11char_traitsIcEEE"
	call(o+"lsEi", os, uint32(0xffffffd6)) // -42
	m.w32(ios+iosFlags, fmtHex|fmtShowbase|fmtUpper)
	m.w32(ios+iosWidth, 8)
	call(o+"lsEj", os, 0xbeef)
	copy(m.RAM[0x6000:], "|ok")
	call(o+"5writeEPKci", os, 0x6000, 3)
	if got := string(m.RAM[buf:m.r32(sb+sbPptr)]); got != "-42  0XBEEF|ok" {
		t.Fatalf("wrote %q", got)
	}
	if m.r32(ios+iosWidth) != 0 || m.r32(ios+iosState) != 0 {
		t.Errorf("width %d state %d", m.r32(ios+iosWidth), m.r32(ios+iosState))
	}
	// the ctype facet: its table says 'a' is lower and alpha, and its
	// vtable's do_toupper works
	l := m.lio()
	l.ctypeID = 0x7000
	ct := call("__ZNKSt3__16locale9use_facetERNS0_2idE", m.r32(ios+iosLoc), 0x7000)
	if ct == 0 || m.r32(m.r32(ct+8)+4*'a')&0x1100 != 0x1100 {
		t.Fatalf("ctype facet %#x", ct)
	}
	up := m.r32(m.r32(ct) + 3*4) // do_toupper(c)
	if i := m.imports[(up-m.stubBase())/8]; i.fn == nil {
		t.Fatal("do_toupper has no host function")
	} else {
		m.CPU.R[0], m.CPU.R[1] = ct, 'q'
		i.fn(m)
		if m.CPU.R[0] != 'Q' {
			t.Errorf("toupper('q') = %q", rune(m.CPU.R[0]))
		}
	}
	if call("__ZNKSt3__16locale9has_facetERNS0_2idE", 0, 0x7100) != 0 {
		t.Error("has_facet of an unknown id")
	}
}
