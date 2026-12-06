package beena

import (
	"bytes"
	"os"
	"testing"
)

// A saved and reloaded Beena carries on exactly as the original.
func TestStateRoundTrip(t *testing.T) {
	b, err := os.ReadFile("/tmp/bios.bin")
	if err != nil {
		t.Skip("no BIOS")
	}
	c, err := os.ReadFile("/tmp/beena/Tomica de Asobou! (Japan).bin")
	if err != nil {
		t.Skip("no cartridge")
	}
	m := New(b, c)
	for i := 0; i < 1200; i++ {
		m.RunFrame()
	}
	var buf bytes.Buffer
	if _, err := m.CaptureState().WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 300; i++ {
		m.RunFrame()
	}
	want := append([]uint32(nil), m.Frame...)
	st, err := ReadState(bytes.NewReader(buf.Bytes()), false)
	if err != nil {
		t.Fatal(err)
	}
	m2 := New(b, c)
	if err := m2.RestoreState(st); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 300; i++ {
		m2.RunFrame()
	}
	diff := 0
	for i := range want {
		if want[i] != m2.Frame[i] {
			diff++
		}
	}
	t.Logf("state %d bytes, %d pixels differ", buf.Len(), diff)
	if diff != 0 {
		t.Fatal("reloaded machine diverged")
	}
}
