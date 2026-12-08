package ui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUninstallPlan(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	docs := filepath.Join(home, "Documents")
	data := filepath.Join(docs, AppName)
	prog := filepath.Join(root, "Programs", AppName)
	for _, d := range []string{filepath.Join(data, "Firmware"), prog} {
		os.MkdirAll(d, 0o755)
	}
	os.WriteFile(filepath.Join(prog, AppName+".exe"), nil, 0o644)
	homes := []string{home, docs}

	// installed: the program folder goes whole; data only when asked
	whole, files, err := UninstallPlan(prog, data, false, homes)
	if err != nil || len(whole) != 1 || whole[0] != prog || len(files) != 0 {
		t.Fatalf("keep: %v %v %v", whole, files, err)
	}
	whole, _, err = UninstallPlan(prog, data, true, homes)
	if err != nil || len(whole) != 2 || whole[0] != data {
		t.Fatalf("all: %v %v", whole, err)
	}

	// portable: one folder holds both
	port := filepath.Join(home, "Desktop", "LeapPad2 Emulator")
	os.MkdirAll(filepath.Join(port, "Storage"), 0o755)
	os.WriteFile(filepath.Join(port, AppName+".exe"), nil, 0o644)
	whole, files, err = UninstallPlan(port, port, false, homes)
	if err != nil || len(whole) != 0 || len(files) != 1 || files[0] != filepath.Join(port, AppName+".exe") {
		t.Fatalf("portable keep: %v %v %v", whole, files, err)
	}
	whole, files, err = UninstallPlan(port, port, true, homes)
	if err != nil || len(whole) != 1 || whole[0] != port || len(files) != 0 {
		t.Fatalf("portable all: %v %v %v", whole, files, err)
	}

	// never a home folder, a folder above one, or a folder that is not Hopper's
	os.MkdirAll(filepath.Join(docs, "Storage"), 0o755)
	for _, d := range []string{docs, home, root, filepath.Join(root, "Programs")} {
		if _, _, err := UninstallPlan(prog, d, true, homes); err == nil {
			t.Errorf("%s was allowed", d)
		}
	}
	// a program folder holding other files keeps them
	os.WriteFile(filepath.Join(prog, "notes.txt"), nil, 0o644)
	whole, files, _ = UninstallPlan(prog, data, false, homes)
	if len(whole) != 0 || len(files) != 1 {
		t.Fatalf("shared program folder: %v %v", whole, files)
	}
}
