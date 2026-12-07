package ui

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"leapemu/emu"
)

func TestEraseSaves(t *testing.T) {
	dir := t.TempDir()
	a := &App{Dir: dir}
	pnp, _ := emu.SystemByID("plugnplay")
	vs, _ := emu.SystemByID("vsmile")
	a.games = []*game{
		{sys: pnp, file: "Bowling.bin", path: "p1"},
		{sys: pnp, file: "Golf.bin", path: "p2"},
		{sys: vs, file: "Alphabet Park.bin", path: "p3"},
	}
	store := filepath.Join(dir, "Storage", "PlugNPlay")
	mk := func(p string) {
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	mk(filepath.Join(store, "Bowling.eeprom"))
	mk(filepath.Join(store, "Golf.eeprom"))
	mk(filepath.Join(store, "States", "resume-Bowling.state"))
	mk(filepath.Join(store, "States", "slot3.state"))
	mk(filepath.Join(store, "go-12345678-v1.json")) // not a save
	mk(a.resumePath("vsmile", "Alphabet Park.bin"))

	got := a.gameSaveFiles("plugnplay", "Bowling.bin")
	sort.Strings(got)
	want := []string{filepath.Join(store, "Bowling.eeprom"), filepath.Join(store, "States", "resume-Bowling.state")}
	sort.Strings(want)
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("game saves = %v, want %v", got, want)
	}
	if n, _, err := a.moveToErased("plugnplay", got); n != 2 || err != nil {
		t.Fatalf("moved %d, %v", n, err)
	}
	if len(a.gameSaveFiles("plugnplay", "Bowling.bin")) != 0 || !fileExists(filepath.Join(store, "Golf.eeprom")) {
		t.Fatal("erasing one game touched the wrong files")
	}
	all := a.consoleSaveFiles("plugnplay") // Golf's EEPROM and the slot, not the cache file
	if len(all) != 2 {
		t.Fatalf("console saves = %v", all)
	}
	if len(a.consoleSaveFiles("vsmile")) != 1 {
		t.Fatal("the V.Smile game's moment should count as a console save")
	}
	if fileExists(filepath.Join(store, "go-12345678-v1.json")) == false {
		t.Fatal("the GO cache is not a save")
	}
}

// A console's reset also takes its own memory (made again from the firmware)
// but keeps its name.
func TestResetConsoleMemory(t *testing.T) {
	dir := t.TempDir()
	a := &App{Dir: dir}
	store := filepath.Join(dir, "Storage", "MobiGo2")
	for _, n := range []string{"nand.bin", "nand.bin.bak", "name.txt", "States/resume-(console).state"} {
		os.MkdirAll(filepath.Dir(filepath.Join(store, n)), 0o755)
		os.WriteFile(filepath.Join(store, n), []byte("x"), 0o644)
	}
	got := a.consoleSaveFiles("mobigo2")
	if len(got) != 3 {
		t.Fatalf("console reset = %v", got)
	}
	for _, f := range got {
		if filepath.Base(f) == "name.txt" {
			t.Fatal("the console's name is not progress")
		}
	}
	if saveStem("Game.eeprom.bak") != "Game" || saveStem("Game.eeprom") != "Game" {
		t.Fatal("saveStem")
	}
}
