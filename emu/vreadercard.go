package emu

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"leapemu/fatfs"
)

// BuildVReaderHelperCard turns a copy of VTech's V.Reader update card image
// into one that also installs Hopper's cartridge copier. Only the console's
// start-up script changes (the helper's lines are added at its end), with
// its checksum in VERSION.TXT; a HOPPER folder is added so the same card
// can afterwards receive copies. img is changed in place.
func BuildVReaderHelperCard(img []byte) error {
	f, err := fatfs.Open(img)
	if err != nil {
		return fmt.Errorf("this is not a V.Reader update card image (%v)", err)
	}
	script, err := f.ReadFile("NAND1-1/EXEC_S~1")
	if err != nil {
		return errors.New("this is not a V.Reader update card image (no start-up script)")
	}
	s := string(script)
	if strings.Contains(s, "# Hopper:") {
		return errors.New("this card already carries Hopper's helper")
	}
	if !strings.HasPrefix(s, "#!/bin/sh") || !strings.Contains(s, "/usr/usbManager &") {
		return errors.New("the card's start-up script is not the one Hopper knows; nothing was changed")
	}
	versions, err := f.ReadFile("NAND1-2/VERSION.TXT")
	if err != nil {
		return errors.New("this is not a V.Reader update card image (no VERSION.TXT)")
	}
	ns := []byte(strings.TrimRight(s, "\n") + "\n" + VReaderHelperStart())
	nv, err := setVReaderChecksum(string(versions), "exec_script", ns)
	if err != nil {
		return err
	}
	if err := f.WriteFile("NAND1-1/EXEC_S~1", ns); err != nil {
		return err
	}
	if err := f.WriteFile("NAND1-2/VERSION.TXT", []byte(nv)); err != nil {
		return err
	}
	if _, err := f.ReadFile("HOPPER"); err != nil { // not there yet (a folder reads as an error too)
		f.MkDir("", "HOPPER")
	}
	return nil
}

// VReaderChecksum is the checksum VTech's VERSION.TXT gives each file: the
// sum of its 32-bit little-endian words, the last one padded with zeros.
func VReaderChecksum(b []byte) uint32 {
	var sum uint32
	for i := 0; i < len(b); i += 4 {
		var w [4]byte
		copy(w[:], b[i:])
		sum += binary.LittleEndian.Uint32(w[:])
	}
	return sum
}

// setVReaderChecksum replaces the checksum on name's line ("name=version/SUM").
func setVReaderChecksum(versions, name string, data []byte) (string, error) {
	lines := strings.Split(versions, "\r\n")
	for i, l := range lines {
		k, v, ok := strings.Cut(l, "=")
		if !ok || !strings.EqualFold(k, name) {
			continue
		}
		ver, _, ok := strings.Cut(v, "/")
		if !ok {
			break
		}
		lines[i] = k + "=" + ver + "/" + fmt.Sprintf("%X", VReaderChecksum(data))
		return strings.Join(lines, "\r\n"), nil
	}
	return "", errors.New("the card's VERSION.TXT has no line for " + name)
}
