package beena

import (
	"bytes"
	"testing"
)

func TestSDCRC(t *testing.T) {
	if c := crc7([]byte{0x40, 0, 0, 0, 0}); c != 0x4a {
		t.Errorf("crc7 CMD0 %02x", c)
	}
	if c := crc16(bytes.Repeat([]byte{0xff}, 512)); c != 0x7fa1 {
		t.Errorf("crc16 %04x", c)
	}
}

// spiHost drives the card through the registers as the games do.
type spiHost struct{ m *Machine }

func (h spiHost) ctl(v uint32) { h.m.Write(0x50030008, 4, v) }

func (h spiHost) xfer(b byte) byte {
	var in byte
	for i := 7; i >= 0; i-- {
		v := uint32(0) // selected
		if b>>uint(i)&1 != 0 {
			v |= 0x40
		}
		h.ctl(v)
		h.ctl(v | 0x20) // clock high: the card takes the bit
		in = in<<1 | byte(h.m.Read(0x5003000c, 4)>>4&1)
		h.ctl(v)
	}
	return in
}

func (h spiHost) cmd(c byte, arg uint32) byte {
	h.xfer(0xff)
	for _, b := range []byte{0x40 | c, byte(arg >> 24), byte(arg >> 16), byte(arg >> 8), byte(arg), 0x95} {
		h.xfer(b)
	}
	for i := 0; i < 8; i++ {
		if r := h.xfer(0xff); r&0x80 == 0 {
			return r
		}
	}
	return 0xff
}

func (h spiHost) readData(n int) []byte {
	for i := 0; i < 100; i++ {
		if h.xfer(0xff) == 0xfe {
			break
		}
	}
	d := make([]byte, n)
	for i := range d {
		d[i] = h.xfer(0xff)
	}
	if c := uint16(h.xfer(0xff))<<8 | uint16(h.xfer(0xff)); c != crc16(d) {
		return nil
	}
	return d
}

func TestSDCard(t *testing.T) {
	m := New(make([]byte, biosLen), nil)
	if m.Read(0x5003000c, 4)&0x80 == 0 {
		t.Fatal("a card without one")
	}
	m.SD = NewSDCard(NewSDImage(32))
	h := spiHost{m}
	if m.Read(0x5003000c, 4)&0x80 != 0 {
		t.Fatal("no card")
	}
	h.ctl(8) // deselected: idle clocks
	for i := 0; i < 80; i++ {
		h.ctl(8 | 0x20)
		h.ctl(8)
	}
	if r := h.cmd(0, 0); r != 1 {
		t.Fatalf("CMD0 %02x", r)
	}
	h.cmd(55, 0)
	if r := h.cmd(41, 0); r != 0 {
		t.Fatalf("ACMD41 %02x", r)
	}
	if r := h.cmd(59, 0); r != 0 {
		t.Fatalf("CMD59 %02x", r)
	}
	if h.cmd(9, 0) != 0 {
		t.Fatal("CMD9")
	}
	csd := h.readData(16)
	if csd == nil || csd[15] != crc7(csd[:15])<<1|1 {
		t.Fatalf("CSD % x", csd)
	}
	if h.cmd(17, 0) != 0 {
		t.Fatal("CMD17")
	}
	mbr := h.readData(512)
	if mbr == nil || mbr[510] != 0x55 || mbr[511] != 0xaa || mbr[446+4] != 6 {
		t.Fatal("partition table")
	}
	// write a block and read it back
	blk := bytes.Repeat([]byte{0xa5, 0x5a}, 256)
	if h.cmd(24, 100*512) != 0 {
		t.Fatal("CMD24")
	}
	h.xfer(0xff)
	h.xfer(0xfe)
	for _, b := range blk {
		h.xfer(b)
	}
	c := crc16(blk)
	h.xfer(byte(c >> 8))
	h.xfer(byte(c))
	if r := h.xfer(0xff) & 0x1f; r != 0x05 {
		t.Fatalf("data response %02x", r)
	}
	for i := 0; i < 10 && h.xfer(0xff) != 0xff; i++ {
	}
	if !m.SD.Dirty[100] {
		t.Fatal("block not marked")
	}
	h.cmd(17, 100*512)
	if got := h.readData(512); !bytes.Equal(got, blk) {
		t.Fatal("read back differs")
	}
}
