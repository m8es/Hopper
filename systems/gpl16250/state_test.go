package gpl16250

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestStateRoundTrip needs the owner's firmware: set MOBIGO_FW to a folder
// holding internalrom.bin, spi.bin and nand.bin.
func TestStateRoundTrip(t *testing.T) {
	dir := os.Getenv("MOBIGO_FW")
	if dir == "" {
		t.Skip("MOBIGO_FW not set")
	}
	rd := func(n string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	pristine := rd("nand.bin")
	fw := Firmware{InternalROM: rd("internalrom.bin"), SPI: rd("spi.bin"), NAND: append([]byte(nil), pristine...)}
	m, _ := New(fw)
	m.RunCycles(150e6)
	var buf bytes.Buffer
	st := m.CaptureState(pristine)
	st.WriteTo(&buf)
	t.Logf("state %d KB, %d changed NAND pages", buf.Len()/1024, len(st.nand)/(4+nandPageBytes))
	m.RunCycles(60e6)
	want := Signature(m) ^ fnvState(m)

	fw.NAND = append([]byte(nil), pristine...)
	m2, _ := New(fw)
	m2.RunCycles(1e6) // a different state, overwritten by the restore
	st2, err := ReadState(&buf, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := m2.RestoreState(st2, pristine); err != nil {
		t.Fatal(err)
	}
	m2.RunCycles(60e6)
	if got := Signature(m2) ^ fnvState(m2); got != want {
		t.Fatalf("restored machine diverged: pc %06x vs %06x", m2.CPU.LPC(), m.CPU.LPC())
	}
}

func fnvState(m *Machine) uint64 {
	h := uint64(1469598103934665603)
	for _, p := range [][]uint16{m.Bus.Mem, m.Bus.SDRAM, m.Bus.MMIO[:], m.Bus.SoundRAM[:]} {
		for _, v := range p {
			h ^= uint64(v)
			h *= 1099511628211
		}
	}
	return h ^ uint64(m.CPU.LPC()) ^ m.Bus.Cycles<<20
}

// TestFastIRQ checks the fast interrupt check against the plain one on
// random register contents.
func TestFastIRQ(t *testing.T) {
	b := NewBus()
	c := newCPU(b)
	seed := uint32(1)
	rnd := func() uint16 { seed = seed*1103515245 + 12345; return uint16(seed >> 12) }
	offs := []uint32{0x78c0, 0x78c8, 0x78d0, 0x78d8, 0x78b0, 0x78b1, 0x78b2, 0x7935, 0x7936, 0x78a4, 0x78a5, 0x78a6,
		0x78f0, 0x78f8, 0x7961, 0x7a80, 0x7a88, 0x7a90, 0x7a98, 0x7abf, 0x7a3a, 0x7a39, 0x7a3c, 0x7a3b, 0x7a59,
		0x7062, 0x7063, 0x7b82, 0x7b83, 0x7ba2, 0x7ba3, 0x7b97, 0x7bb7, 0x7b85}
	for i := 0; i < 200000; i++ {
		for _, o := range offs {
			v := rnd()
			if rnd()&3 != 0 {
				v = 0 // mostly quiet, like the real thing
			}
			b.MMIO[o-mmioBase] = v
		}
		if got, want := b.fastIRQLine(), c.pendingIRQLine(); got != want {
			t.Fatalf("irq line %d, want %d", got, want)
		}
		if got, want := b.fastFIQ(), b.audioFIQAsserted(); got != want {
			t.Fatalf("fiq %v, want %v", got, want)
		}
	}
}
