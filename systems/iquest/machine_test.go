package iquest

import (
	"bytes"
	"testing"
)

func TestFlashCommands(t *testing.T) {
	m := New(make([]byte, 0x8000))
	m.writeReg(0x0A, 0x02) // data window on the storage flash
	m.writeReg(0x0B, 0x00)
	cmd := func(a uint16, v byte) { m.XWrite(a, v) }
	cmd(0x5555, 0xAA)
	cmd(0x2AAA, 0x55)
	cmd(0x5555, 0x90)
	if a, b := m.XRead(0), m.XRead(1); a != 0xBF || b != 0xD7 {
		t.Fatalf("ID %02x %02x, want BF D7", a, b)
	}
	cmd(0, 0xF0)
	cmd(0x5555, 0xAA)
	cmd(0x2AAA, 0x55)
	cmd(0x5555, 0xA0)
	cmd(0x1234, 0x5A)
	if v := m.XRead(0x1234); v != 0x5A || !m.FlashDirty {
		t.Fatalf("programmed byte %02x (dirty %v)", v, m.FlashDirty)
	}
	for _, v := range []byte{0xAA, 0x55, 0x80, 0xAA, 0x55} {
		a := uint16(0x5555)
		if v == 0x55 {
			a = 0x2AAA
		}
		cmd(a, v)
	}
	cmd(0x1000, 0x30) // sector erase
	if v := m.XRead(0x1234); v != 0xFF {
		t.Fatalf("after erase %02x", v)
	}
}

func TestKeyboardRows(t *testing.T) {
	m := New(make([]byte, 0x8000))
	m.SetKey('W', true) // row 1, column 1
	m.writeReg(0x49, ^byte(0x02))
	if v := m.readReg(0x1F); v != 0xFD {
		t.Fatalf("row 1 reads %02x, want FD", v)
	}
	m.writeReg(0x49, ^byte(0x01))
	if v := m.readReg(0x1F); v != 0xFF {
		t.Fatalf("row 0 reads %02x, want FF", v)
	}
	m.SetKey('m', true) // row 5 (FC49 bit 7), column 6
	m.writeReg(0x49, ^byte(0x80))
	if v := m.readReg(0x1F); v != 0xBF {
		t.Fatalf("row 5 reads %02x, want BF", v)
	}
}

func TestScreenLayout(t *testing.T) {
	m := New(make([]byte, 0x8000))
	m.XRAM[frontBuf+ScreenW+3] = 0x80 // page 1, column 3, top row
	if !m.Pixel(3, 8) || m.Pixel(3, 9) || m.Pixel(4, 8) {
		t.Fatal("pixel layout")
	}
	pix := make([]byte, ScreenW*ScreenH*4)
	m.Screen(pix)
	if o := 4 * (8*ScreenW + 3); pix[o] != inkRGB[0] {
		t.Fatal("screen colour")
	}
}

func TestClockSeconds(t *testing.T) {
	m := New(make([]byte, 0x8000))
	m.CPU.Cycles += 5 * m.hz()
	if v := uint32(m.readReg(1))<<24 | uint32(m.readReg(2))<<16 | uint32(m.readReg(3))<<8 | uint32(m.readReg(4)); v != clockBase+5 {
		t.Fatalf("clock %d", v)
	}
}

func TestEnterDel(t *testing.T) {
	m := New(make([]byte, 0x8000))
	m.SetKey('\n', true)
	if v := m.readReg(0x48); v&3 != 2 {
		t.Fatalf("Enter: FC48 %02x", v)
	}
	m.SetKey('\b', true)
	m.SetKey('\n', false)
	if v := m.readReg(0x48); v&3 != 1 {
		t.Fatalf("Del: FC48 %02x", v)
	}
}

func TestStartAt(t *testing.T) {
	rom := make([]byte, 0x140000)
	rom[0x1013D] = 0x13 // the default record at 0x130000
	rom[0x130021] = AppTryMe
	m := New(rom)
	if !m.StartAt(AppMenu) || m.ROM[0x130021] != AppMenu || rom[0x130021] != AppTryMe {
		t.Fatal("StartAt")
	}
}

func TestStateRoundTrip(t *testing.T) {
	rom := make([]byte, 0x8000)
	// a loop that counts in XDATA 0x8000: MOV DPTR,#8000; MOVX A,@DPTR; INC A; MOVX @DPTR,A; SJMP back
	copy(rom, []byte{0x90, 0x80, 0x00, 0xE0, 0x04, 0xF0, 0x80, 0xF8})
	a := New(rom)
	a.Run(12345)
	var b bytes.Buffer
	if _, err := a.CaptureState().WriteTo(&b); err != nil {
		t.Fatal(err)
	}
	st, err := ReadState(&b)
	if err != nil {
		t.Fatal(err)
	}
	c := New(rom)
	if err := c.RestoreState(st); err != nil {
		t.Fatal(err)
	}
	a.Run(5000)
	c.Run(5000)
	if a.XRAM != c.XRAM || a.CPU.PC != c.CPU.PC || a.CPU.Cycles != c.CPU.Cycles {
		t.Fatalf("diverged: %02x vs %02x", a.XRAM[0x8000], c.XRAM[0x8000])
	}
}
