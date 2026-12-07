package dump

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"leapemu/fatfs"
)

// The V.Reader dumper card: SDBoot\SDBoot.bin (built by emu.VReaderDumperBoot
// from the owner's update card) and an empty HOPPER folder, where the
// console puts each book as BOOKn.BIN.

// SDCards lists the PC's removable drives formatted FAT or FAT32, as
// folder paths ("E:\").
func SDCards() ([]string, error) {
	vols, err := removableVolumes()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, v := range vols {
		root := v.Name + string(os.PathSeparator)
		if _, err := os.Stat(root); err != nil {
			continue // a card reader with no card in it
		}
		if fs := volumeFS(root); fs != "" && !strings.HasPrefix(strings.ToUpper(fs), "FAT") {
			continue
		}
		out = append(out, root)
	}
	return out, nil
}

// WriteVReaderDumperCard puts the dumper on the SD card whose top folder is
// root. Nothing else on the card changes, except that a VTech update there
// (its SDBoot.bin) is replaced, so the card cannot reflash the console.
func WriteVReaderDumperCard(boot []byte, root string) error {
	if fs := volumeFS(root); fs != "" && !strings.HasPrefix(strings.ToUpper(fs), "FAT") {
		return fmt.Errorf("that card is formatted %s; the V.Reader reads only FAT or FAT32 cards. Format it as FAT32 first (this erases it)", fs)
	}
	dir := filepath.Join(root, "SDBoot")
	if ents, err := os.ReadDir(root); err == nil {
		for _, e := range ents {
			if e.IsDir() && strings.EqualFold(e.Name(), "SDBoot") {
				dir = filepath.Join(root, e.Name())
			}
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(dir, "SDBoot.bin")
	if ents, err := os.ReadDir(dir); err == nil {
		for _, e := range ents {
			if strings.EqualFold(e.Name(), "SDBoot.bin") {
				dst = filepath.Join(dir, e.Name())
			}
		}
	}
	if err := os.WriteFile(dst+".tmp", boot, 0o644); err != nil {
		os.Remove(dst + ".tmp")
		return fmt.Errorf("writing to the card: %v", err)
	}
	os.Remove(dst)
	if err := os.Rename(dst+".tmp", dst); err != nil {
		return err
	}
	if b, err := os.ReadFile(dst); err != nil || !bytes.Equal(b, boot) {
		return errors.New("the card did not read back what was written; try another card")
	}
	hop := filepath.Join(root, "HOPPER")
	if ents, err := os.ReadDir(root); err == nil {
		for _, e := range ents {
			if e.IsDir() && strings.EqualFold(e.Name(), "HOPPER") {
				return nil
			}
		}
	}
	return os.MkdirAll(hop, 0o755)
}

// VReaderBookName, if set, turns the book's file name inside a cartridge
// ("Title280000Shrek4_V18.bin") into the name its copy gets in the games
// folder ("Shrek Forever After"); the UI sets it.
var VReaderBookName func(file string) string

// bookFileName finds the book file in a copy of a cartridge drive (512-byte
// sectors): the first file in its Books folder.
func bookFileName(r io.ReaderAt, size int64) string {
	if size > 512<<20 {
		return ""
	}
	img := make([]byte, size)
	if _, err := r.ReadAt(img, 0); err != nil && err != io.EOF {
		return ""
	}
	f, err := fatfs.Open(img)
	if err != nil {
		return ""
	}
	var names []string
	for p := range f.Files() {
		if strings.HasPrefix(strings.ToUpper(p), "BOOKS/") {
			names = append(names, p[len("BOOKS/"):])
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return ""
	}
	return names[0]
}
