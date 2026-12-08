package vflash

import (
	"bytes"
	"testing"

	"leapemu/core/arm"
)

// A tiny raw disc: an ISO 9660 volume with 0SYSTEM/BOOT.BIN.
func testDisc(t *testing.T, boot []byte) *Disc {
	const n = 40
	img := make([]byte, n*rawSector)
	data := func(lba int) []byte { return img[lba*rawSector+16 : lba*rawSector+16+2048] }
	rec := func(b []byte, name string, lba, size uint32, dir bool) int {
		l := 33 + len(name)
		if l%2 == 1 {
			l++
		}
		b[0] = byte(l)
		put32(b[2:], lba)
		put32(b[10:], size)
		if dir {
			b[25] = 2
		}
		b[32] = byte(len(name))
		copy(b[33:], name)
		return l
	}
	pvd := data(16)
	pvd[0] = 1
	copy(pvd[1:], "CD001")
	rec(pvd[156:], "\\x00", 20, 2048, true)
	root := data(20)
	o := rec(root, "\\x00", 20, 2048, true)
	o += rec(root[o:], "\\x01", 20, 2048, true)
	rec(root[o:], "0SYSTEM", 21, 2048, true)
	sys := data(21)
	o = rec(sys, "\\x00", 21, 2048, true)
	rec(sys[o:], "BOOT.BIN;1", 22, uint32(len(boot)), false)
	for i := 0; i < len(boot); i += 2048 {
		copy(data(22+i/2048), boot[i:])
	}
	d, err := NewDisc(bytes.NewReader(img), int64(len(img)))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func put32(b []byte, v uint32) {
	b[0], b[1], b[2], b[3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
}

func TestDiscFile(t *testing.T) {
	boot := make([]byte, 5000)
	for i := range boot {
		boot[i] = byte(i * 7)
	}
	d := testDisc(t, boot)
	got, err := d.File("0SYSTEM/BOOT.BIN")
	if err != nil || !bytes.Equal(got, boot) {
		t.Fatalf("BOOT.BIN: %v (%d bytes)", err, len(got))
	}
	if _, err := d.File("0SYSTEM/NOPE.BIN"); err == nil {
		t.Fatal("found a file that is not there")
	}
	if _, err := New(make([]byte, 2<<20), d); err == nil {
		t.Fatal("a BOOT.BIN loading at address 0 was accepted")
	}
}

// The controller's packet: FF 01 N, the payload in 3-character words, a
// checksum word.
func TestJoyPacket(t *testing.T) {
	p := joyEncode([]byte{1, 2})
	want := []byte{0xff, 1, 2, 0x41, 0x60, 0x40, 0x46, 0x40, 0x40}
	if !bytes.Equal(p, want) {
		t.Fatalf("packet % x, want % x", p, want)
	}
	if r := joyReport(0, 0, BtnEnter); len(r) != 3+4*3 {
		t.Fatalf("report is %d bytes", len(r))
	}
}

func TestHalfFloat(t *testing.T) {
	for _, x := range []int32{1 << 12, -3 << 12, 12345, 1 << 20} {
		h := fixToHalf(x)
		back := halfToFix(uint16(h))
		d, tol := back-x, x/256
		if tol < 0 {
			tol = -tol
		}
		if d > tol+1 || d < -tol-1 {
			t.Fatalf("%d -> %04x -> %d", x, h, back)
		}
	}
}

// A game polling the free-running counter for its next frame makes time
// jump to the next count instead of running the loop; a few reads don't.
func TestCounterWait(t *testing.T) {
	m := &Machine{regs: map[uint32]uint32{}, ram: make([]byte, 4096)}
	m.CPU = arm.New(m.ram, ramBase, m)
	first := m.Read(0x900c000c, 4)
	for i := 0; i < spinReads-2; i++ {
		if v := m.Read(0x900c000c, 4); v != first {
			t.Fatalf("read %d: %04x, want %04x (no wait yet)", i, v, first)
		}
	}
	for i := 0; i < 2*spinReads; i++ {
		m.Read(0x900c000c, 4)
	}
	if v := m.Read(0x900c000c, 4); v != first-2 || m.Skipped == 0 {
		t.Fatalf("after a wait: %04x (skipped %d), want %04x", v, m.Skipped, first-2)
	}
}
