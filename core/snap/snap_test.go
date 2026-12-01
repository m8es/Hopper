package snap

import (
	"bytes"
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

// Number arrays take a quick path that must write the very bytes the slow
// one would, so states saved before it still load.
func TestNumsSameBytes(t *testing.T) {
	type nums struct {
		A [5]uint16
		B []int16
		C []uint32
		D [3]int32
		E []uint64
		F []int64
		G []uint16
		H []uint16
	}
	type wrapped struct { // named element types go the slow way
		A [5]u16
		B []i16
		C []u32
		D [3]i32
		E []u64
		F []i64
		G []u16
		H []u16
	}
	v := nums{A: [5]uint16{1, 0xffff, 3, 0, 9}, B: []int16{-1, 2, -32768}, C: []uint32{7, 0xffffffff}, D: [3]int32{-5, 6, -2147483648},
		E: []uint64{1 << 63, 5}, F: []int64{-9, 9}, G: []uint16{}}
	w := wrapped{A: [5]u16{{1}, {0xffff}, {3}, {0}, {9}}, B: []i16{{-1}, {2}, {-32768}}, C: []u32{{7}, {0xffffffff}}, D: [3]i32{{-5}, {6}, {-2147483648}},
		E: []u64{{1 << 63}, {5}}, F: []i64{{-9}, {9}}, G: []u16{}}
	c := &Codec{}
	fast, slow := c.Encode(nil, &v), c.Encode(nil, &w)
	if !bytes.Equal(fast, slow) {
		t.Fatalf("quick path wrote %d bytes that differ from the slow path's %d", len(fast), len(slow))
	}
	var back nums
	if _, err := c.Decode(fast, &back); err != nil || !reflect.DeepEqual(v, back) {
		t.Fatalf("round trip: %v\n%+v\n%+v", err, v, back)
	}
}

type (
	u16 struct{ V uint16 }
	i16 struct{ V int16 }
	u32 struct{ V uint32 }
	i32 struct{ V int32 }
	u64 struct{ V uint64 }
	i64 struct{ V int64 }
)

type transOld struct {
	A uint64
	B [2]transInnerOld
}
type transInnerOld struct{ X int }
type transNew struct {
	A uint64
	B [2]transInnerNew
	c []int
}
type transInnerNew struct {
	X     int
	cache [3]uint64
}

// Transient fields leave the signature as it was before they were added,
// also through structs held by value.
func TestTransient(t *testing.T) {
	c := &Codec{Transient: map[string]bool{"transNew.c": true, "transInnerNew.cache": true}}
	if c.transientBytes(reflect.TypeOf(transNew{})) != reflect.TypeOf(transNew{}).Size()-reflect.TypeOf(transOld{}).Size() {
		t.Fatalf("transient bytes %d, size difference %d", c.transientBytes(reflect.TypeOf(transNew{})), reflect.TypeOf(transNew{}).Size()-reflect.TypeOf(transOld{}).Size())
	}
	v := transNew{A: 5, c: []int{1}}
	v.B[1].cache[0] = 9
	var w transNew
	if _, err := c.Decode(c.Encode(nil, &v), &w); err != nil || w.A != 5 || w.c != nil || w.B[1].cache[0] != 0 {
		t.Fatalf("round trip %+v %v", w, err)
	}
}

// A damaged state must leave what it was being loaded into as it was.
func TestDamagedLeavesUntouched(t *testing.T) {
	c := &Codec{SkipTypes: map[string]bool{"snap.outer": true}}
	src := &outer{A: 1, in: inner{a: 2, buf: []byte{3}}, p: &leaf{4, "four"}, list: []inner{{a: 6}}}
	data := c.Encode(nil, src)
	dst := &outer{A: 9, in: inner{a: 8, buf: []byte{7, 7}, m: map[uint32]*leaf{1: {1, "one"}}}, q: &leaf{5, "five"}}
	want := c.Encode(nil, dst)
	for _, cut := range []int{1, 9, len(data) / 2, len(data) - 1} {
		if _, err := c.Decode(data[:cut], dst); err == nil {
			t.Fatalf("data cut to %d bytes was accepted", cut)
		}
		if got := c.Encode(nil, dst); !bytes.Equal(got, want) {
			t.Fatalf("data cut to %d bytes changed the value", cut)
		}
	}
	bad := append([]byte(nil), data...)
	for i := 0; i < 8; i++ {
		bad[8+3+8+i] = 0x7f // A, flags, in.a, then the buf length: far past the data
	}
	if _, err := c.Decode(bad, dst); err == nil || !bytes.Equal(c.Encode(nil, dst), want) {
		t.Fatal("a bad length was accepted or changed the value")
	}
}
