package ui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMobiGoTwin(t *testing.T) {
	if mobiGoTwin("mobigo") != "mobigo2" || mobiGoTwin("mobigo2") != "mobigo" || mobiGoTwin("leappad2") != "" {
		t.Fatal("wrong twins")
	}
}

func TestDropMemoryResumes(t *testing.T) {
	dir := t.TempDir()
	a := &App{Dir: dir}
	states := filepath.Join(dir, "Storage", "MobiGo2", "States")
	os.MkdirAll(states, 0o755)
	for _, n := range []string{"resume-a.state", "resume-b.state", "slot1.state"} {
		os.WriteFile(filepath.Join(states, n), []byte("x"), 0o644)
	}
	n, dest := 0, ""
	if err := a.dropMemoryResumes("mobigo2", &n, &dest); err != nil {
		t.Fatal(err)
	}
	if n != 2 || dest == "" {
		t.Fatalf("moved %d to %q", n, dest)
	}
	left, _ := filepath.Glob(filepath.Join(states, "*"))
	if len(left) != 1 || filepath.Base(left[0]) != "slot1.state" {
		t.Fatalf("left %v", left)
	}
}
