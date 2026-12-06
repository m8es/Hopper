package emu

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"leapemu/systems/gpl16250"
)

// The MobiGo 2 keeps the child's name in a settings record ("E2PM") that
// it loads from its flash into memory at start-up. Hopper can give it
// another name: it rewrites the name in the loaded record, and the MobiGo
// saves it back to its flash itself (with the error-correction codes the
// flash needs) the next time it saves its settings.

const (
	mgNameFile  = "name.txt"
	mgNameBytes = 10 // the name field of the record
	// In memory the record is kept from its 7th word on (without its
	// "E2PM" header and sequence number); its next 8 words do not change
	// from one save to the next and find it, and the name follows them,
	// after one word more.
	mgSigWords = 8
	mgNameWord = mgSigWords + 1
)

// MobiGoName is the name chosen for the MobiGo 2's child in storageDir,
// or "" for the console's own.
func MobiGoName(storageDir string) string {
	b, _ := os.ReadFile(filepath.Join(storageDir, mgNameFile))
	return CleanMobiGoName(string(b))
}

// SetMobiGoName chooses the child's name ("" keeps the console's own); the
// MobiGo 2 uses it from its next start.
func SetMobiGoName(storageDir, name string) error {
	name = CleanMobiGoName(name)
	p := filepath.Join(storageDir, mgNameFile)
	if name == "" {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(storageDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(name+"\r\n"), 0o644)
}

// CleanMobiGoName keeps what the MobiGo's name may hold: letters and
// digits, up to 10.
func CleanMobiGoName(name string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		if (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') && b.Len() < mgNameBytes {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// mgNamer puts the chosen name into the settings record in memory.
type mgNamer struct {
	name  [mgNameBytes / 2]uint16 // as the record holds it, two letters a word
	sig   [mgSigWords]uint16      // the record's words before the name
	on    bool
	sdram int // where the record's copy in SDRAM is, once found (0: not yet)
	wait  int // frames until SDRAM is searched again, after a search found nothing
}

// newMGNamer prepares to put name into the record that the console's flash
// image nand holds; it does nothing when name is "" or nand has no record.
func newMGNamer(name string, nand []byte) mgNamer {
	var n mgNamer
	at := mgRecord(nand)
	if name == "" || at < 0 || at+12+2*mgSigWords > len(nand) {
		return n
	}
	for i := range n.sig {
		n.sig[i] = binary.LittleEndian.Uint16(nand[at+12+2*i:])
	}
	n.on = true
	for i := 0; i < len(name) && i < mgNameBytes; i++ {
		n.name[i/2] |= uint16(name[i]) << (8 * (i % 2))
	}
	return n
}

// mgRecord finds a settings record in nand: an "E2PM" header followed by
// its sequence number. The number grows each time the console saves its
// settings, so it is not part of what is searched for; a header followed by
// erased bytes (0xff) is the flash's spare data, not a record.
func mgRecord(nand []byte) int {
	for off := 0; ; {
		i := bytes.Index(nand[off:], []byte("E2PM"))
		if i < 0 {
			return -1
		}
		at := off + i
		if at+12 <= len(nand) && !bytes.Equal(nand[at+4:at+8], []byte{0xff, 0xff, 0xff, 0xff}) {
			return at
		}
		off = at + 4
	}
}

// record reports whether mem[i:] holds the settings record.
func (n *mgNamer) record(mem []uint16, i int) bool {
	if i+mgNameWord+mgNameBytes/2 > len(mem) || mem[i] != n.sig[0] {
		return false
	}
	for k := 1; k < mgSigWords; k++ {
		if mem[i+k] != n.sig[k] {
			return false
		}
	}
	return true
}

// apply runs after each frame: it renames the record wherever it is loaded
// (the working copy in the chip's own RAM, and a copy in SDRAM).
func (n *mgNamer) apply(b *gpl16250.Bus) {
	if !n.on {
		return
	}
	const iram = 0x2800 // the chip's own RAM
	found := false
	for i := 0; i < iram && i < len(b.Mem); i++ {
		if n.record(b.Mem, i) {
			n.put(b.Mem, i)
			found = true
		}
	}
	if !found {
		return
	}
	if n.sdram <= 0 || !n.record(b.SDRAM, n.sdram) {
		if n.wait > 0 {
			n.wait--
			return
		}
		n.sdram, n.wait = -1, 60
		for i := 1; i < len(b.SDRAM); i++ {
			if n.record(b.SDRAM, i) {
				n.sdram = i
				break
			}
		}
	}
	if n.sdram > 0 {
		n.put(b.SDRAM, n.sdram)
	}
}

func (n *mgNamer) put(mem []uint16, rec int) {
	copy(mem[rec+mgNameWord:], n.name[:])
}
