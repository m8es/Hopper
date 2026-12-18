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
