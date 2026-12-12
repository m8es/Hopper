package ios

import (
	"bytes"
	"compress/zlib"
	"io"
	"math/rand"
	"testing"
)

// An inflate stream fed in small pieces gives the whole data back, and
// says it has ended only after the last piece.
func TestInflaterPieces(t *testing.T) {
	data := make([]byte, 3<<20)
	r := rand.New(rand.NewSource(1))
	for i := range data {
		data[i] = byte(r.Intn(16)) // compressible
	}
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(data)
	w.Close()
	in := z.Bytes()
	f := newInflater(15)
	var out []byte
	for len(in) > 0 {
		n := min(len(in), 1+r.Intn(70000))
		f.feed(in[:n])
		in = in[n:]
		o, fin, err := f.take()
		out = append(out, o...)
		if fin != (len(in) == 0) {
			t.Fatalf("finished %v with %d bytes still to give (err %v)", fin, len(in), err)
		}
		if fin && err != io.EOF {
			t.Fatalf("ended with %v", err)
		}
	}
	if !bytes.Equal(out, data) {
		t.Fatalf("got %d bytes back of %d", len(out), len(data))
	}
}

// A stream given up before its end lets its decoder go.
func TestInflaterClose(t *testing.T) {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(bytes.Repeat([]byte("hopper "), 50000))
	w.Close()
	f := newInflater(15)
	f.feed(z.Bytes()[:100])
	f.close()
	f.feed(nil) // returns at once: the decoder has stopped
	if _, fin, _ := f.take(); !fin {
		t.Fatal("not finished after close")
	}
}
