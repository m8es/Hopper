package dump

import (
	"bytes"
	"crypto/rand"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeTablet behaves as the LeapPad2's dftpdevice was seen to: replies on
// the second connection, a block per completed acknowledgement, the first
// acknowledgement starting the flow.
type fakeTablet struct {
	cmdL, dataL net.Listener
	files       map[string][]byte
	listing     map[string]string
}

func newFakeTablet(t *testing.T) *fakeTablet {
	f := &fakeTablet{files: map[string][]byte{}, listing: map[string]string{}}
	var err error
	if f.cmdL, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	f.dataL, _ = net.Listen("tcp", "127.0.0.1:0")
	go f.serve()
	return f
}

func (f *fakeTablet) serve() {
	cmd, err := f.cmdL.Accept()
	if err != nil {
		return
	}
	defer cmd.Close()
	var data net.Conn
	buf := make([]byte, 4096)
	var pend []byte
	next := func() (string, bool) {
		for {
			if i := bytes.IndexByte(pend, 0); i >= 0 {
				s := string(pend[:i])
				pend = pend[i+1:]
				return s, true
			}
			n, err := cmd.Read(buf)
			if err != nil {
				return "", false
			}
			pend = append(pend, buf[:n]...)
		}
	}
	say := func(s string) { data.Write(append([]byte(s), 0)) }
	for {
		c, ok := next()
		if !ok {
			return
		}
		switch {
		case strings.HasPrefix(c, "ETHR "):
			data, _ = f.dataL.Accept()
			defer data.Close()
			say("200 OK")
		case strings.HasPrefix(c, "LIST "):
			if l, ok := f.listing[c[5:]]; ok {
				say(l + "200 OK")
			} else {
				say("550 Path not found: " + c[5:])
			}
		case strings.HasPrefix(c, "RETR "):
			body, ok := f.files[c[5:]]
			if !ok {
				say("550 Path not found: " + c[5:])
				continue
			}
			say("200 OK")
			out := 0 // bytes sent and not yet acknowledged
			for {
				a, ok := next()
				if !ok {
					return
				}
				if !strings.HasPrefix(a, "100 ACK: ") {
					say("503 Bad response: " + a)
					break
				}
				n, _ := strconv.Atoi(a[9:])
				out -= n
				if out > 0 {
					continue
				}
				if len(body) == 0 {
					say("101 EOF")
					break
				}
				blk := body
				if len(blk) > dftpBlock {
					blk = blk[:dftpBlock]
				}
				body = body[len(blk):]
				data.Write(blk)
				out = len(blk)
				if len(blk) < dftpBlock {
					// a short block is the last: EOF follows its acknowledgement
					for out > 0 {
						a, ok := next()
						if !ok {
							return
						}
						n, _ := strconv.Atoi(strings.TrimPrefix(a, "100 ACK: "))
						out -= n
					}
					say("101 EOF")
					break
				}
			}
		case c == "DCON":
			return
		default:
			say("500 Unknown command: " + c)
		}
	}
}

func TestDFTP(t *testing.T) {
	f := newFakeTablet(t)
	big := make([]byte, 3*dftpBlock) // ends on a block boundary, like a flash partition
	rand.Read(big)
	odd := make([]byte, 2*dftpBlock+777)
	rand.Read(odd)
	f.files["/dev/mtd7"] = big
	f.files["/LF/Cart/a.bin"] = odd
	f.files["/proc/mtd"] = []byte("dev:    size   erasesize  name\nmtd7: 00060000 00020000 \"Cartridge\"\n")
	f.listing["/LF/Cart"] = "D 0000000480 755 ../\r\nD 0000000512 777 ./\r\nD 0000001024 777 lib/\r\n  0000262921 644 a.bin\r\n"
	c, err := DialDFTP(f.cmdL.Addr().String(), f.dataL.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Timeout = 5 * time.Second
	ents, err := c.List("/LF/Cart")
	if err != nil || len(ents) != 2 || !ents[0].Dir || ents[0].Name != "lib" || ents[1].Size != 262921 || ents[1].Mode != 0o644 {
		t.Fatalf("list: %v %+v", err, ents)
	}
	if _, err := c.List("/nowhere"); err == nil {
		t.Fatal("listing a missing folder should fail")
	}
	for _, tc := range []struct {
		path string
		size int64
		want []byte
	}{
		{"/dev/mtd7", int64(len(big)), big},
		{"/LF/Cart/a.bin", int64(len(odd)), odd},
		{"/LF/Cart/a.bin", -1, odd},
		{"/dev/mtd7", -1, big},
		{"/proc/mtd", -1, f.files["/proc/mtd"]},
	} {
		var got bytes.Buffer
		n, err := c.Retr(tc.path, tc.size, &got, nil)
		if err != nil || n != int64(len(tc.want)) || !bytes.Equal(got.Bytes(), tc.want) {
			t.Fatalf("%s (size %d): %v, %d bytes of %d", tc.path, tc.size, err, n, len(tc.want))
		}
	}
	if _, err := c.Retr("/missing", -1, &bytes.Buffer{}, nil); err == nil {
		t.Fatal("a missing file should fail")
	}
}
