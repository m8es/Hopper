package ios

import (
	"testing"
	"unicode"
	"unicode/utf16"
)

func u16(s string) []uint16 { return utf16.Encode([]rune(s)) }

func ustr(u []uint16) string { return string(utf16.Decode(u)) }

// NSScanner as iOS behaves: white space skipped before each scan, strings
// matched without regard to case, numbers clamped, nothing consumed when
// a scan fails.
func TestScanner(t *testing.T) {
	s := newScanner(u16(`  name, "a, b" ,Value 42 -7 0x1F 3.5e2 x`))
	if u, ok := s.scanUpToString(u16(",")); !ok || ustr(u) != "name" {
		t.Fatalf("up to , = %q %v", ustr(u), ok)
	}
	if _, ok := s.scanString(u16(",")); !ok {
		t.Fatal("comma")
	}
	if _, ok := s.scanString(u16("x")); ok || s.loc != 7 {
		t.Fatalf("failed scan moved to %d", s.loc)
	}
	s.scanString(u16(`"`))
	if u, ok := s.scanUpToString(u16(`"`)); !ok || ustr(u) != "a, b" {
		t.Fatalf("quoted %q", ustr(u))
	}
	s.scanString(u16(`"`))
	s.scanString(u16(","))
	if u, ok := s.scanString(u16("VALUE")); !ok || ustr(u) != "Value" {
		t.Fatalf("case-insensitive %q %v", ustr(u), ok)
	}
	if v, ok := s.scanInt(-1<<31, 1<<31-1); !ok || v != 42 {
		t.Fatalf("int %d", v)
	}
	if v, ok := s.scanInt(-1<<31, 1<<31-1); !ok || v != -7 {
		t.Fatalf("negative %d", v)
	}
	if v, ok := s.scanHex(); !ok || v != 0x1f {
		t.Fatalf("hex %x", v)
	}
	if v, ok := s.scanFloat(); !ok || v != 350 {
		t.Fatalf("float %v", v)
	}
	if s.atEnd() {
		t.Fatal("at end before x")
	}
	if _, ok := s.scanInt(-1<<31, 1<<31-1); ok {
		t.Fatal("int from x")
	}
	if u, ok := s.scanSet(unicode.IsLetter, true); !ok || ustr(u) != "x" || !s.atEnd() {
		t.Fatalf("letters %q end %v", ustr(u), s.atEnd())
	}
	if _, ok := s.scanUpToString(u16(",")); ok {
		t.Fatal("scan at the end")
	}
	c := newScanner(u16("99999999999"))
	if v, _ := c.scanInt(-1<<31, 1<<31-1); v != 1<<31-1 {
		t.Fatalf("clamped %d", v)
	}
	k := newScanner(u16("Abc"))
	k.caseSens = true
	if _, ok := k.scanString(u16("abc")); ok {
		t.Fatal("case-sensitive matched")
	}
	k.skip = nil
	k2 := newScanner(u16(" a"))
	k2.skip = nil
	if _, ok := k2.scanString(u16("a")); ok {
		t.Fatal("skipped with no skip set")
	}
}
