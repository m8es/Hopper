package snap

import (
	"reflect"
	"testing"
)

type inner struct {
	a   int16
	buf []byte
	m   map[uint32]*leaf
}
type leaf struct {
	x float32
	s string
}
type outer struct {
	A     uint32
	flags [3]bool
	in    inner
	p, q  *leaf
	back  *outer // back-reference, skipped by type
	fn    func()
	raw   [4]byte
	keep  int // skipped by name
	list  []inner
}

func TestRoundTrip(t *testing.T) {
	c := &Codec{Skip: map[string]bool{"outer.keep": true}, SkipTypes: map[string]bool{"snap.outer": true}}
	called := false
	src := &outer{A: 7, flags: [3]bool{true, false, true}, in: inner{-3, []byte{1, 2, 3}, map[uint32]*leaf{9: {1.5, "nine"}, 4: nil}},
		p: &leaf{2.5, "p"}, raw: [4]byte{9, 8, 7, 6}, keep: 111, list: []inner{{a: 5}, {buf: []byte{}}}}
	src.back = src
	data := c.Encode(nil, src)
	dst := &outer{keep: 222, q: &leaf{9, "old"}, fn: func() { called = true }}
	dst.back = dst
	rest, err := c.Decode(data, dst)
	if err != nil || len(rest) != 0 {
		t.Fatalf("decode: %v, %d bytes left", err, len(rest))
	}
	if dst.keep != 222 || dst.back != dst || dst.fn == nil {
		t.Error("skipped fields were touched")
	}
	dst.fn()
	if !called || dst.q != nil || dst.p == nil || *dst.p != *src.p {
		t.Error("pointers or wiring wrong")
	}
	if dst.A != 7 || dst.flags != src.flags || dst.raw != src.raw || !reflect.DeepEqual(dst.in, src.in) || !reflect.DeepEqual(dst.list, src.list) {
		t.Errorf("values differ: %+v", dst)
	}
	if _, err := c.Decode(data[:len(data)-3], &outer{}); err == nil {
		t.Error("truncated data was accepted")
	}
	if c.Signature(src) == (&Codec{}).Signature(src) {
		t.Error("signature ignores the skip rules")
	}
}
