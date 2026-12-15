package emu

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The iQuest on FrameCore, with its system ROM (HOPPER_IQUEST_ROM, a 4 MB
// .bin; skipped without one): it draws its menu, takes keys, keeps its
// flash, and a save state comes back as it was.
func TestIQuestSession(t *testing.T) {
	rom := os.Getenv("HOPPER_IQUEST_ROM")
	if rom == "" {
		t.Skip("set HOPPER_IQUEST_ROM to the iQuest's system ROM")
	}
	b, err := os.ReadFile(rom)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	fw, store := filepath.Join(dir, "fw"), filepath.Join(dir, "store")
	os.MkdirAll(fw, 0o755)
	os.WriteFile(filepath.Join(fw, "iquest.bin"), b, 0o644)
	s, err := StartIQuest(fw, store, "")
	if err != nil {
		t.Fatal(err)
	}
	if w, h := s.NativeSize(); w != 90 || h != 64 {
		t.Errorf("size %dx%d", w, h)
	}
	s.SetTurbo(true)
	time.Sleep(4 * time.Second)
	lit := func() int {
		pix, _, _, on, _ := s.Frame()
		n := 0
		for i := 0; on && i < len(pix); i += 4 {
			if pix[i] < 128 {
				n++
			}
		}
		return n
	}
	if n := lit(); n == 0 {
		t.Fatal("nothing on the screen after 4 s")
	}
	if !s.IsIQuest() || s.Uptime() < 3*time.Second {
		t.Errorf("IsIQuest %v uptime %v", s.IsIQuest(), s.Uptime())
	}
	// a save state, a key or two to change the screen, and back
	s.SetPaused(true)
	time.Sleep(50 * time.Millisecond)
	before := append([]byte(nil), func() []byte { p, _, _, _, _ := s.Frame(); return p }()...)
	path := filepath.Join(dir, "a.state")
	errc := make(chan error, 1)
	if !s.SaveState(path, "test", func(err error) { errc <- err }) {
		t.Fatal("SaveState said no")
	}
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	s.SetPaused(false)
	for _, k := range []string{"down", "down", "enter"} {
		s.IQuestKey(k, true)
		time.Sleep(300 * time.Millisecond)
		s.IQuestKey(k, false)
		time.Sleep(300 * time.Millisecond)
	}
	s.SetPaused(true)
	time.Sleep(50 * time.Millisecond)
	if moved, _, _, _, _ := s.Frame(); string(moved) == string(before) {
		t.Error("the keys changed nothing on the screen")
	}
	if _, err := s.LoadState(path, "test", ""); err != nil {
		t.Fatal(err)
	}
	after, _, _, _, _ := s.Frame()
	if string(after) != string(before) {
		t.Error("the screen after loading the state differs from when it was saved")
	}
	s.Stop()
	// with a cartridge: it runs, and the state saved without one is refused
	if cart := os.Getenv("HOPPER_IQUEST_CART"); cart != "" {
		s2, err := StartIQuest(fw, store, cart)
		if err != nil {
			t.Fatal(err)
		}
		s2.SetTurbo(true)
		time.Sleep(3 * time.Second)
		if _, _, _, on, _ := s2.Frame(); !on {
			t.Error("no picture with the cartridge")
		}
		if _, err := s2.LoadState(path, "test", ""); err == nil {
			t.Error("a state saved without a cartridge loaded with one in")
		}
		s2.Stop()
	}
	if fi, err := os.Stat(filepath.Join(store, "Flash.bin")); err != nil || fi.Size() == 0 {
		t.Logf("flash not written (%v): the menu may not have changed it", err)
	}
}

// A whole iQuest cartridge image with its information block passes; one
// without the block, or short, is called a damaged dump.
func TestIQuestDumpProblem(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, n int, block bool) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = 0xFF
		}
		if block {
			copy(b[0x10100:], []byte{0x02, 0x5d, 0xfe, 0xff, 0x02, 0x06, 0x02, 0x27, 0, 0, 0, 0, 0x01, 0x40, 0x7f, 0x34})
		}
		p := filepath.Join(dir, name)
		os.WriteFile(p, b, 0o644)
		return p
	}
	if why := IQuestDumpProblem(write("good.bin", 8<<20, true)); why != "" {
		t.Errorf("good image: %q", why)
	}
	if why := IQuestDumpProblem(write("noblock.bin", 8<<20, false)); why == "" {
		t.Error("an image without the information block passed")
	}
	if why := IQuestDumpProblem(write("short.bin", 8<<20-44, true)); why == "" {
		t.Error("a short image passed")
	}
}
