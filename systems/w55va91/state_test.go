package w55va91

import (
	"bytes"
	"os"
	"testing"
)

// TestStateRoundTrip needs the update card image in VREADER_CARD (and
// optionally a cartridge in VREADER_CART): a state saved and loaded again
// must continue exactly as the original run did.
func TestStateRoundTrip(t *testing.T) {
	path := os.Getenv("VREADER_CARD")
	if path == "" {
		t.Skip("VREADER_CARD not set")
	}
	pristine, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m := New()
	m.InsertSD(append([]byte(nil), pristine...))
	m.SetUniqueKey(CardFile(pristine, "LOADER/UNIQUE_KEY.BIN"))
	if c := os.Getenv("VREADER_CART"); c != "" {
		b, err := os.ReadFile(c)
		if err != nil {
			t.Fatal(err)
		}
		m.InsertCartridge(b)
	}
	if err := m.LoadKernelInitrd(CardFile(pristine, "NAND1-1/LINUX_KERNEL.BIN"), "", Overlay(map[string]string{"etc/profile": BootProfile})); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 45; i++ {
		m.Run(1e9)
	}
	st := m.CaptureState(pristine)
	var buf bytes.Buffer
	if _, err := st.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	t.Logf("state file %d KB", buf.Len()/1024)
	m.Touch(240, 136, true)
	m.Run(100e6)
	m.Touch(240, 136, false)
	m.Run(5e9)
	want := append([]byte(nil), m.RAM...)
	wantIns := m.CPU.Insns

	st2, err := ReadState(&buf, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.RestoreState(st2, pristine); err != nil {
		t.Fatal(err)
	}
	m.Touch(240, 136, true)
	m.Run(100e6)
	m.Touch(240, 136, false)
	m.Run(5e9)
	if m.CPU.Insns != wantIns || !bytes.Equal(m.RAM, want) {
		diff := 0
		for i := range want {
			if want[i] != m.RAM[i] {
				diff++
			}
		}
		t.Fatalf("restored run differs: insns %d vs %d, %d bytes of memory", m.CPU.Insns, wantIns, diff)
	}
}
