package emu

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The InnoTab 2 starts from a memory dump (INNOTAB_DUMP: a folder with
// userdata.bin), reaches its sign-in screen, keeps what it wrote and starts
// again from that.
func TestInnoTabStartsAndKeepsItsChanges(t *testing.T) {
	dir := os.Getenv("INNOTAB_DUMP")
	if dir == "" {
		t.Skip("set INNOTAB_DUMP to a folder with an InnoTab 2 memory dump")
	}
	store := t.TempDir()
	run := func() {
		s, err := StartInnoTab(dir, store, "")
		if err != nil {
			t.Fatal(err)
		}
		s.SetTurbo(true)
		deadline := time.Now().Add(5 * time.Minute)
		for s.Uptime() < 40*time.Second {
			if time.Now().After(deadline) {
				t.Fatal("too slow")
			}
			if s.Crash() != "" {
				t.Fatal(s.Crash())
			}
			time.Sleep(100 * time.Millisecond)
		}
		pix, w, h, on, _ := s.Frame()
		if !on || w != 480 || h != 272 {
			t.Fatalf("frame %dx%d on=%v", w, h, on)
		}
		colours := map[[3]byte]bool{}
		for i := 0; i < len(pix); i += 4 * 97 {
			colours[[3]byte{pix[i], pix[i+1], pix[i+2]}] = true
		}
		if len(colours) < 20 {
			t.Fatalf("the screen has only %d colours: no menu", len(colours))
		}
		s.Stop()
	}
	run()
	fi, err := os.Stat(filepath.Join(store, "changes.bin"))
	if err != nil || fi.Size() <= 24 {
		t.Fatalf("nothing kept: %v", err)
	}
	t.Logf("kept %d KB of changes", fi.Size()>>10)
	run() // again, over the kept changes
}

func TestInnoTabCartTitles(t *testing.T) {
	for in, want := range map[string]string{
		"innotab_tmnt_turtle_power_gpr27p01ga_c279.bin":   "Tmnt Turtle Power",
		"80-230403-103 - Mickey Mouse Clubhouse (UK).bin": "Mickey Mouse Clubhouse (UK)",
	} {
		if got := VReaderCartTitle(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

// A save state of the InnoTab 2 loads back, in the same session and in a
// new one (as Continue does), and the tablet runs on from it.
func TestInnoTabSaveState(t *testing.T) {
	dir := os.Getenv("INNOTAB_DUMP")
	if dir == "" {
		t.Skip("set INNOTAB_DUMP to a folder with an InnoTab 2 memory dump")
	}
	store := t.TempDir()
	statePath := filepath.Join(store, "States", "one.state")
	wait := func(s *Session, d time.Duration) {
		deadline := time.Now().Add(5 * time.Minute)
		for s.Uptime() < d {
			if time.Now().After(deadline) {
				t.Fatal("too slow")
			}
			if s.Crash() != "" {
				t.Fatal(s.Crash())
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	colours := func(s *Session) int {
		pix, _, _, _, _ := s.Frame()
		c := map[[3]byte]bool{}
		for i := 0; i < len(pix); i += 4 * 97 {
			c[[3]byte{pix[i], pix[i+1], pix[i+2]}] = true
		}
		return len(c)
	}
	s, err := StartInnoTab(dir, store, "")
	if err != nil {
		t.Fatal(err)
	}
	s.SetTurbo(true)
	wait(s, 60*time.Second)
	if n := colours(s); n < 20 {
		t.Fatalf("no menu before saving (%d colours)", n)
	}
	saved := s.Uptime()
	done := make(chan error, 1)
	if !s.SaveState(statePath, "test", func(err error) { done <- err }) {
		t.Fatal("SaveState refused")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	wait(s, saved+5*time.Second)
	if _, err := s.LoadState(statePath, "test", ""); err != nil {
		t.Fatal(err)
	}
	if d := s.Uptime() - saved; d < -time.Second || d > time.Second {
		t.Fatalf("loaded at %v, saved at %v", s.Uptime(), saved)
	}
	wait(s, saved+3*time.Second)
	s.Stop()
	info, err := ReadStateInfo(statePath)
	if err != nil || info.ThumbW != 240 || info.Version != "test" {
		t.Fatalf("state info %+v, %v", info, err)
	}
	fi, _ := os.Stat(statePath)
	t.Logf("state: %d MB", fi.Size()>>20)
	// a new session, as Continue starts one
	s2, err := StartInnoTab(dir, store, "")
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Stop()
	s2.SetTurbo(true)
	if _, err := s2.LoadState(statePath, "test", ""); err != nil {
		t.Fatal(err)
	}
	wait(s2, saved+3*time.Second)
	if n := colours(s2); n < 20 {
		t.Fatalf("after loading in a new session, the screen has only %d colours", n)
	}
}
