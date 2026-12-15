package ios

import "testing"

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
