package lf2000

import (
	"bytes"
	"math/rand"
	"testing"
)

// A state written as its difference from a base image comes back with the
// same flash contents, and refuses any other base.
func TestStateDelta(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	page := func() []byte {
		d := make([]byte, 2112)
		rng.Read(d)
		return d
	}
	base := NewNAND1G()
	for p := uint32(0); p < 400; p++ {
		base.data[p*3] = page()
	}
	cur := base.Snapshot()
	delete(cur.data, 30)                              // erased since
	cur.data[60] = page()                             // rewritten
	cur.data[100001] = page()                         // new
	cur.data[9] = append([]byte(nil), cur.data[9]...) // same contents, other memory
	st := &State{Meta: []byte("{}"), ThumbW: 1, ThumbH: 1, Thumb: make([]byte, 4), blob: []byte{1, 2, 3},
		ramIdx: []uint32{5}, ramData: make([]byte, 4096), flash: cur, pageFull: 2112}
	var baseFile, full, delta bytes.Buffer
	if err := base.Save(&baseFile); err != nil {
		t.Fatal(err)
	}
	if _, err := st.WriteTo(&full); err != nil {
		t.Fatal(err)
	}
	n, err := st.WriteDelta(&delta, bytes.NewReader(baseFile.Bytes()))
	if err != nil || n != 2 {
		t.Fatalf("%d pages written, %v", n, err)
	}
	if delta.Len() > full.Len()/50 {
		t.Fatalf("difference file is %d bytes, whole is %d", delta.Len(), full.Len())
	}
	got, err := ReadState(bytes.NewReader(delta.Bytes()), false)
	if err != nil || !got.NeedsBase() {
		t.Fatal(err)
	}
	other := base.Snapshot()
	other.data[3] = page()
	if got.SetBase(other) == nil {
		t.Fatal("a different base was accepted")
	}
	b, err := ReadFlashBase(bytes.NewReader(baseFile.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if err := got.SetBase(b); err != nil {
		t.Fatal(err)
	}
	if len(got.flash.data) != len(cur.data) {
		t.Fatalf("%d pages, want %d", len(got.flash.data), len(cur.data))
	}
	for p, d := range cur.data {
		if !bytes.Equal(got.flash.data[p], d) {
			t.Fatalf("page %d differs", p)
		}
	}
	// a damaged base is noticed
	bad := append([]byte(nil), baseFile.Bytes()...)
	bad[len(bad)/2] ^= 0x55
	if _, err := ReadFlashBase(bytes.NewReader(bad)); err == nil {
		if _, err := st.WriteDelta(&bytes.Buffer{}, bytes.NewReader(bad)); err == nil {
			t.Fatal("a damaged base went unnoticed")
		}
	}
	// the old whole-chip format still reads
	old, err := ReadState(bytes.NewReader(full.Bytes()), false)
	if err != nil || old.NeedsBase() || len(old.flash.data) != len(cur.data) {
		t.Fatal("whole state", err)
	}
}
