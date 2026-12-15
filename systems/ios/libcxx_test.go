package ios

import (
	"testing"

	"leapemu/core/arm"
)

// libc++ strings: short ones in place, long ones with libc++'s capacities;
// a long one shrunk keeps its buffer; next_prime as libc++'s.
func TestLibcxxString(t *testing.T) {
	m := &Machine{RAM: make([]byte, 0x100000+8<<20)}
	m.heap.init(0x100000, 0x100000+8<<20)
	s := uint32(0x1000)
	m.lcxxSet(s, []byte("hello"), 0, true)
	if m.lcxxLong(s) || m.lcxxSize(s) != 5 || m.RAM[s] != 10 || m.cstring(s+1) != "hello" || m.lcxxCap(s) != 10 {
		t.Fatalf("short: byte0 %d size %d %q", m.RAM[s], m.lcxxSize(s), m.cstring(m.lcxxData(s)))
	}
	long := []byte("a string longer than ten")
	m.lcxxSet(s, long, 0, false)
	if !m.lcxxLong(s) || m.lcxxSize(s) != 24 || m.r32(s) != 33 || m.lcxxCap(s) != 31 || m.cstring(m.lcxxData(s)) != string(long) {
		t.Fatalf("long: words %#x %d %#x cap %d", m.r32(s), m.r32(s+4), m.r32(s+8), m.lcxxCap(s))
	}
	buf := m.r32(s + 8)
	m.lcxxSet(s, []byte("hi"), 0, false)
	if m.r32(s+8) != buf || m.lcxxSize(s) != 2 || m.cstring(m.lcxxData(s)) != "hi" {
		t.Errorf("shrunk: buffer %#x (was %#x), %q", m.r32(s+8), buf, m.cstring(m.lcxxData(s)))
	}
	for _, c := range [][2]uint32{{0, 10}, {10, 10}, {11, 15}, {15, 15}, {16, 31}, {24, 31}, {100, 111}} {
		if got := lcxxRecommend(c[0]); got != c[1] {
			t.Errorf("recommend(%d) = %d, want %d", c[0], got, c[1])
		}
	}
	for _, c := range [][2]uint32{{0, 0}, {1, 2}, {2, 2}, {3, 3}, {4, 5}, {14, 17}, {97, 97}, {100, 101}} {
		if got := lcxxNextPrime(c[0]); got != c[1] {
			t.Errorf("next_prime(%d) = %d, want %d", c[0], got, c[1])
		}
	}
}

// The libc++ string members added for Finding Nemo, called as an app does.
func TestLibcxxMembers(t *testing.T) {
	m := &Machine{RAM: make([]byte, 0x1800000)}
	m.CPU = arm.New(m.RAM, 0, nil)
	m.importIdx = map[string]int{}
	m.heap.init(0x1500000, 0x1800000)
	registerLibcxx(m)
	call := func(name string, args ...uint32) uint32 {
		for i, a := range args {
			if i < 4 {
				m.CPU.R[i] = a
			} else {
				m.w32(m.CPU.R[13]+uint32(4*(i-4)), a)
			}
		}
		m.imports[m.importIdx[name]].fn(m)
		return m.CPU.R[0]
	}
	m.CPU.R[13] = 0x1000
	s, cs := uint32(0x2000), uint32(0x3000)
	cstr := func(v string) uint32 { copy(m.RAM[cs:], v+"\x00"); return cs }
	str := func() string { return string(m.lcxxBytes(s)) }
	m.lcxxSet(s, []byte("hello world"), 0, true)
	if r := call(lcxxPrefixK+"4findEcm", s, 'o', 5); r != 7 {
		t.Errorf("find('o', 5) = %d", r)
	}
	if r := call(lcxxPrefixK+"4findEcm", s, 'z', 0); r != lcxxNpos {
		t.Errorf("find('z') = %#x", r)
	}
	if r := call(lcxxPrefixK+"4findEPKcmm", s, cstr("wor"), 0, 3); r != 6 {
		t.Errorf("find(\"wor\") = %d", r)
	}
	if r := call(lcxxPrefixK+"5rfindEPKcmm", s, cstr("o"), lcxxNpos, 1); r != 7 {
		t.Errorf("rfind(\"o\") = %d", r)
	}
	if r := int32(call(lcxxPrefixK+"7compareEPKc", s, cstr("hello world"))); r != 0 {
		t.Errorf("compare equal = %d", r)
	}
	if r := int32(call(lcxxPrefixK+"7compareEmmPKc", s, 6, 5, cstr("world"))); r != 0 {
		t.Errorf("compare(6, 5, world) = %d", r)
	}
	call(lcxxPrefix+"5eraseEmm", s, 5, lcxxNpos)
	if str() != "hello" {
		t.Errorf("erase: %q", str())
	}
	call(lcxxPrefix+"6insertEmPKc", s, 0, cstr(">> "))
	call(lcxxPrefix+"6appendEmc", s, 3, '!')
	if str() != ">> hello!!!" {
		t.Errorf("insert/append: %q", str())
	}
	call(lcxxPrefix+"7replaceEmmPKc", s, 3, 5, cstr("bye"))
	if str() != ">> bye!!!" {
		t.Errorf("replace: %q", str())
	}
	call(lcxxPrefix+"6resizeEmc", s, 12, '.')
	if str() != ">> bye!!!..." {
		t.Errorf("resize: %q", str())
	}
	// __grow_by keeps 3, drops 3, leaves a gap of 4; the caller sets the size
	m.lcxxSet(s, []byte("abcdefghij"), 0, false)
	call(lcxxPrefix+"9__grow_byEmmmmmm", s, m.lcxxCap(s), 20, 10, 3, 3, 4)
	b := m.lcxxBytes(s)
	if !m.lcxxLong(s) || m.lcxxCap(s) < 30 || string(b[:3]) != "abc" || string(b[7:]) != "ghij" {
		t.Errorf("__grow_by: %q cap %d", b, m.lcxxCap(s))
	}
}
