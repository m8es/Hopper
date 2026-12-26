package emu

import (
	"archive/zip"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"leapemu/systems/flash"
	"leapemu/systems/flash/flashtest"
)

func writeFlashZip(t *testing.T, p string, files map[string]string) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for n, s := range files {
		w, _ := z.Create(n)
		w.Write([]byte(s))
	}
	z.Close()
	f.Close()
}

func TestFlashFiles(t *testing.T) {
	d := t.TempDir()
	movie := string(flashtest.Movie())
	os.WriteFile(filepath.Join(d, "game.swf"), []byte(movie), 0o644)
	os.MkdirAll(filepath.Join(d, "game", "levels"), 0o755)
	os.WriteFile(filepath.Join(d, "game", "levels", "1.xml"), []byte("one"), 0o644)
	os.WriteFile(filepath.Join(filepath.Dir(d), "secret.txt"), []byte("no"), 0o644)
	writeFlashZip(t, filepath.Join(d, "pack.zip"), map[string]string{
		"readme.txt": "hello", "pack/part.swf": movie + movie, "pack/pack.swf": movie, "pack/levels/1.xml": "two"})
	for p, want := range map[string]string{"game.swf": "one", "pack.zip": "two"} {
		p = filepath.Join(d, p)
		if !FlashOK(p) {
			t.Errorf("%s is not taken for a Flash game", p)
		}
		b, f, err := openFlash(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if string(b) != movie {
			t.Errorf("%s: another movie was started", p)
		}
		for _, u := range []string{flashRoot + "levels/1.xml", "https://example.com/levels/1.xml?x=1"} {
			if b, ok := f.read(u); !ok || string(b) != want {
				t.Errorf("%s: %s reads %q", p, u, b)
			}
		}
		for _, u := range []string{flashRoot + "../secret.txt", "file:///../secret.txt", "file:///flash/levels/..%2f..%2f..%2fsecret.txt",
			"file://" + filepath.ToSlash(filepath.Dir(d)) + "/secret.txt", flashRoot + "levels", "https://example.com/"} {
			if b, ok := f.read(u); ok {
				t.Errorf("%s: %s reads %q", p, u, b)
			}
		}
	}
	// a website in a zip, as Flashpoint keeps games
	writeFlashZip(t, filepath.Join(d, "site.zip"), map[string]string{
		"content/www.example.com/games/a/game.swf": movie, "content/www.example.com/data/1.xml": "three", "content/cdn.example.com/1.xml": "four"})
	swf, opt, err := OpenFlash(filepath.Join(d, "site.zip"))
	if err != nil || string(swf) != movie {
		t.Fatal(err)
	}
	for u, want := range map[string]string{"http://www.example.com/data/1.xml": "three", "http://cdn.example.com/1.xml?a=b": "four"} {
		if b, _ := opt.File(u); string(b) != want {
			t.Errorf("%s reads %q", u, b)
		}
	}
	writeFlashZip(t, filepath.Join(d, "other.zip"), map[string]string{"a.nes": "NES"})
	if FlashOK(filepath.Join(d, "other.zip")) {
		t.Error("a zip without a movie is taken for a Flash game")
	}
	// a counter without its address is not the movie itself
	if _, ok := opt.File(opt.URL + "?id=12"); ok {
		t.Error("a movie that asks for ?id=12 gets itself")
	}
}

func TestFlashTaps(t *testing.T) {
	down, up := FlashEvent{Kind: FlashKeyDown, Code: 32}, FlashEvent{Kind: FlashKeyUp, Code: 32}
	other := FlashEvent{Kind: FlashKeyUp, Code: 37}
	now, later := splitTaps([]FlashEvent{other, down, up, down})
	if !reflect.DeepEqual(now, []FlashEvent{other, down}) || !reflect.DeepEqual(later, []FlashEvent{up, down}) {
		t.Errorf("now %v, later %v", now, later)
	}
	if now, later := splitTaps([]FlashEvent{up, down}); len(now) != 2 || later != nil {
		t.Errorf("now %v, later %v", now, later)
	}
}

// TestFlashSession plays the test movie as Hopper does: keys, a save state,
// and what it stores.
func TestFlashSession(t *testing.T) {
	d := t.TempDir()
	cart := filepath.Join(d, "box.swf")
	os.WriteFile(cart, flashtest.Movie(), 0o644)
	old := flash.CacheDir
	flash.CacheDir = ""
	defer func() { flash.CacheDir = old }()
	s, err := StartFlash("", cart, 1)
	if err != nil {
		t.Fatal(err)
	}
	s.Stop()
	store := filepath.Join(d, "store")
	if s, err = StartFlash(store, cart, 1); err != nil {
		t.Fatal(err)
	}
	where := func() string {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.fl.m.Values("_root.box._x")[0]
	}
	wait := func(what string, ok func() bool) {
		t.Helper()
		for range 200 {
			if ok() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("%s did not happen", what)
	}
	wait("the start", func() bool { return where() == "10" })
	s.FlashInput(FlashEvent{Kind: FlashKeyDown, Code: 39})
	wait("moving", func() bool { return where() != "10" })
	s.FlashInput(FlashEvent{Kind: FlashKeyUp, Code: 39})
	time.Sleep(100 * time.Millisecond)
	s.SetPaused(true)
	time.Sleep(50 * time.Millisecond)
	kept := where()
	state := filepath.Join(d, "x.state")
	errc := make(chan error, 1)
	s.SaveState(state, "test", func(err error) { errc <- err })
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	if info, err := ReadStateInfo(state); err != nil || info.Cart != "box.swf" {
		t.Errorf("the state says %+v, %v", info, err)
	}
	s.SetPaused(false)
	s.FlashInput(FlashEvent{Kind: FlashKeyDown, Code: 39})
	wait("moving on", func() bool { return where() != kept })
	s.SetPaused(true)
	if _, err := s.LoadState(state, "test", d); err != nil {
		t.Fatal(err)
	}
	if v := where(); v != kept {
		t.Errorf("after loading, the box is at %s and not at %s", v, kept)
	}
	s.Stop()
	if len(readFlashSaves(filepath.Join(store, "box.sav"))) != 1 {
		t.Error("what the movie stored was not kept")
	}
}
