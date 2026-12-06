package emu

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanMobiGoName(t *testing.T) {
	for in, want := range map[string]string{"m8es": "m8es", " Ma ria! ": "Maria", "abcdefghijklm": "abcdefghij", "": ""} {
		if got := CleanMobiGoName(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	nand := append(make([]byte, 100), []byte("E2PM\xa1\x00\x00\x00\xc1\x15\x17\x00\xaa\x00\x08\x65\x67\x45\x44\x72\x00\x58\x11\x50\xe0\x00\xb2\x39\x13\x01vali\x00\x00\x00\x00\x00\x00")...)
	n := newMGNamer("m8es", nand)
	if !n.on || n.name != [5]uint16{0x386d, 0x7365} || n.sig[0] != 0x00aa || n.sig[7] != 0x39b2 {
		t.Fatalf("%+v", n)
	}
	mem := make([]uint16, 64)
	copy(mem[10:], n.sig[:])
	copy(mem[10+mgNameWord:], []uint16{0x6176, 0x696c})
	if !n.record(mem, 10) || n.record(mem, 11) {
		t.Fatal("record not found")
	}
	n.put(mem, 10)
	if mem[10+mgNameWord] != 0x386d || mem[10+mgNameWord+1] != 0x7365 || mem[10+mgNameWord+2] != 0 {
		t.Fatalf("% x", mem[10+mgNameWord:])
	}
	// After the console has saved its settings a few times the record's
	// sequence number has moved on, and spare data with an "E2PM" header
	// may come first.
	later := append([]byte("E2PM\xff\xff\xff\xff\xff\xff\xff\xff"), nand[100:]...)
	later[12+4] = 0xac
	if l := newMGNamer("m8es", later); !l.on || l.sig != n.sig {
		t.Fatalf("later save: %+v", l)
	}
	if newMGNamer("", nand).on || newMGNamer("x", nil).on {
		t.Fatal("on without a name or record")
	}
}

// MG2_FW=folder with internalrom.bin, spi.bin and nand.bin; MG2_CART a
// cartridge; MG2_SHOT where to save the screen at the end.
func TestMobiGoName(t *testing.T) {
	fw := os.Getenv("MG2_FW")
	if fw == "" {
		t.Skip("MG2_FW not set")
	}
	store := t.TempDir()
	if err := SetMobiGoName(store, "m8es"); err != nil {
		t.Fatal(err)
	}
	s, err := StartMobiGo(true, fw, os.Getenv("MG2_CART"), store)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	s.SetTurbo(true)
	for s.Uptime() < 28*time.Second {
		time.Sleep(50 * time.Millisecond)
	}
	s.mu.Lock()
	b := s.mg.m.Bus
	if !s.mg.namer.on {
		t.Fatal("namer off")
	}
	found := false
	n := &s.mg.namer
	for i := 0; i < 0x2800; i++ {
		if n.record(b.Mem, i) {
			found = true
			if b.Mem[i+mgNameWord] != 0x386d || b.Mem[i+mgNameWord+1] != 0x7365 || b.Mem[i+mgNameWord+2] != 0 {
				t.Errorf("name in memory: % x", b.Mem[i+mgNameWord:i+mgNameWord+5])
			}
		}
	}
	s.mu.Unlock()
	if !found {
		t.Fatalf("no settings record in memory: % x", s.mg.m.Bus.Mem[0x130:0x160])
	}
	if os.Getenv("MG2_OPENCART") != "" { // the Cartridge button, then the game's sign-in
		s.Touch(60, 95, true)
		time.Sleep(300 * time.Millisecond)
		s.Touch(60, 95, false)
		up := s.Uptime()
		for k := 1; k <= 9; k++ {
			for s.Uptime() < up+time.Duration(k)*5*time.Second {
				time.Sleep(20 * time.Millisecond)
			}
			if d := os.Getenv("MG2_SHOTS"); d != "" {
				pix, w, h, _, _ := s.Frame()
				im := image.NewRGBA(image.Rect(0, 0, w, h))
				copy(im.Pix, pix)
				f, _ := os.Create(filepath.Join(d, fmt.Sprintf("c%02d.png", k)))
				png.Encode(f, im)
				f.Close()
			}
		}
	}
	if p := os.Getenv("MG2_SHOT"); p != "" {
		pix, w, h, _, _ := s.Frame()
		im := image.NewRGBA(image.Rect(0, 0, w, h))
		copy(im.Pix, pix)
		f, _ := os.Create(filepath.Clean(p))
		png.Encode(f, im)
		f.Close()
	}
}
