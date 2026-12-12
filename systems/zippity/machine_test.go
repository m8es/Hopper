package zippity

import "testing"

// a machine with no system software, for testing the devices
func testMachine() *Machine {
	return New(make([]byte, 128*pageSize))
}

func TestDMAWidths(t *testing.T) {
	m := testMachine()
	copy(m.RAM[0x1000:], []byte{1, 2, 3, 4, 5, 6, 7, 8})
	// a halfword copy of 3 halfwords
	m.Write(0xD0300004, 4, 0x1000)
	m.Write(0xD0300008, 4, 0x2000)
	m.Write(0xD030000C, 4, 3)
	m.Write(0xD0300000, 4, 0x1109)
	if got := m.RAM[0x2000:0x2008]; string(got) != string([]byte{1, 2, 3, 4, 5, 6, 0, 0}) {
		t.Fatalf("halfword copy: % x", got)
	}
	// a byte fill (source fixed) of 4 bytes
	m.Write(0xD0300008, 4, 0x3000)
	m.Write(0xD030000C, 4, 4)
	m.Write(0xD0300000, 4, 0x189)
	if got := m.RAM[0x3000:0x3005]; string(got) != string([]byte{1, 1, 1, 1, 0}) {
		t.Fatalf("fill: % x", got)
	}
	if m.Read(0xD03001FC, 4)&1 == 0 {
		t.Fatal("channel 0 not marked done")
	}
}

func TestPPUHalfwords(t *testing.T) {
	m := testMachine()
	m.Write(0xD0501000, 2, 0x1234)
	m.Write(0xD0501002, 2, 0x5678)
	if v := m.Read(0xD0501000, 4); v != 0x56781234 {
		t.Fatalf("palette word %08x", v)
	}
	if v := m.Read(0xD0501002, 2); v&0xFFFF != 0x5678 {
		t.Fatalf("upper half %04x", v)
	}
}

func TestCorners(t *testing.T) {
	m := testMachine()
	// a 64 x 64 square at the top left, as the system software gives it
	xy := []int16{-320, 255, -257, 255, -257, 192, -320, 192}
	for k, v := range xy {
		m.Write(0xD0500300+uint32(4*k), 2, uint32(uint16(v)))
	}
	want := []uint32{0, 0, 63, 63, 0}
	for k, w := range want {
		if v := m.Read(0xD0500320+uint32(4*k), 2) & 0xFFFF; v != w {
			t.Fatalf("corner out %d: %d, want %d", k, v, w)
		}
	}
}

func TestRemotePacket(t *testing.T) {
	m := testMachine()
	m.Remote(1<<0 | 1<<5)
	var b [4]byte
	for i := range b {
		if m.Read(0xC0060010, 4)&0x10 != 0 {
			t.Fatal("receive FIFO empty")
		}
		b[i] = byte(m.Read(0xC0060000, 4))
	}
	w0 := uint16(b[0]) | uint16(b[1])<<8
	w1 := uint16(b[2]) | uint16(b[3])<<8
	if w0^w1 != 1 || w0 != 1<<3|1<<11 {
		t.Fatalf("packet %04x %04x", w0, w1)
	}
	if m.Read(0xC0060010, 4)&0x10 == 0 {
		t.Fatal("FIFO not empty after the packet")
	}
}
