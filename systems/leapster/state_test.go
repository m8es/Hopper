package leapster

import (
	"bytes"
	"testing"
)

// A state taken and put back gives the same run.
func TestStateRoundTrip(t *testing.T) {
	// any code will do: both machines run the same words
	bios := make([]byte, 0x2000)
	for i := range bios {
		bios[i] = byte(i * 7)
	}
	m, err := New(bios, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.DRAM[100] = 7
	m.RAM[0x10005] = 9
	m.EEPROM = []byte{1, 2, 3}
	for i := 0; i < 50; i++ {
		m.Step()
	}
	var b bytes.Buffer
	if err := m.WriteState(&b); err != nil {
		t.Fatal(err)
	}
	m2, _ := New(bios, nil)
	if err := m2.ReadState(bytes.NewReader(b.Bytes())); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		m.Step()
		m2.Step()
	}
	if m.CPU.PC != m2.CPU.PC || m.CPU.R != m2.CPU.R || m.CPU.Cycles != m2.CPU.Cycles {
		t.Fatalf("runs differ: pc %x/%x", m.CPU.PC, m2.CPU.PC)
	}
	if m2.DRAM[100] != 7 || m2.RAM[0x10005] != 9 || !bytes.Equal(m2.EEPROM, []byte{1, 2, 3}) {
		t.Fatal("memory not restored")
	}
}

// A save EEPROM without a touch calibration gets the default one; one
// with a valid calibration is left alone.
func TestFixCalibration(t *testing.T) {
	e := make([]byte, eepromSize)
	for i := range e {
		e[i] = 0xFF
	}
	FixCalibration(e)
	if !bytes.Equal(e[:96], defaultEEPROM[:96]) {
		t.Fatal("calibration not added")
	}
	e[8] = 1 // change it, keeping it valid
	var sum byte
	for _, b := range e[:40] {
		sum += b
	}
	e[40] = ^sum
	FixCalibration(e)
	if e[8] != 1 {
		t.Fatal("a valid calibration was replaced")
	}
}

// The console's save chip (device bits 0x06, the BaseROM's) and the
// cartridge's are separate: a game writing its own address 0 leaves the
// touch calibration alone, and an unwritten cartridge chip reads erased.
func TestTwoEEPROMs(t *testing.T) {
	m, err := New(make([]byte, 0x2000), nil)
	if err != nil {
		t.Fatal(err)
	}
	xfer := func(write bool, dev, a uint32, v byte) byte {
		*m.reg(0x01800030) = a<<16 | dev<<8 | uint32(v)
		mode := uint32(3)
		if write {
			mode = 2
		}
		*m.reg(0x0180003C) = mode
		m.serialTransfer()
		return byte(*m.reg(0x01800038))
	}
	if got := xfer(false, 0x20, 0, 0); got != 0xFF {
		t.Fatalf("blank cartridge chip read %#x", got)
	}
	cal := xfer(false, 0x26, 4, 0)
	if cal != defaultEEPROM[4] {
		t.Fatalf("console calibration read %#x", cal)
	}
	xfer(true, 0x20, 4, 0x5A)
	if got := xfer(false, 0x26, 4, 0); got != cal {
		t.Fatalf("cartridge write reached the console chip: %#x", got)
	}
	if got := xfer(false, 0x20, 4, 0); got != 0x5A {
		t.Fatalf("cartridge chip read back %#x", got)
	}
	xfer(true, 0x26, 0x80, 1)
	if m.ConsoleEEPROM == nil || m.ConsoleEEPROM[0x80] != 1 || m.EEPROM[0x80] != 0xFF {
		t.Fatal("console write went astray")
	}
}
