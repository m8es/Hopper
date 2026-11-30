package emu

import (
	"os"
	"testing"
)

// Reads a real cartridge file when LEAPEMU_CART points at one.
func TestReadCartInfo(t *testing.T) {
	path := os.Getenv("LEAPEMU_CART")
	if path == "" {
		t.Skip("LEAPEMU_CART not set")
	}
	info, err := ReadCartInfo(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Title == "" || info.Version == "" || len(info.Icon) < 8 || string(info.Icon[1:4]) != "PNG" {
		t.Fatalf("incomplete: title %q version %q icon %d bytes", info.Title, info.Version, len(info.Icon))
	}
	t.Logf("title %q, version %s, device %s, icon %d bytes", info.Title, info.Version, info.Device, len(info.Icon))
	if _, err := ReadCartInfo(os.Args[0]); err == nil {
		t.Error("a non-cartridge file was accepted")
	}
}
