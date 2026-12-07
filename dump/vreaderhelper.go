package dump

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Copies made on the V.Reader by Hopper's helper (see emu.VReaderHelperStart):
// HOPPER\BOOKn.BIN on an SD card, each the cartridge's sectors as the
// console's own driver reads them (BOOKn.PRT while unfinished,
// COPYING.TXT while it works).

// ImportVReaderCopies looks at every removable drive for HOPPER\BOOK*.BIN,
// turns each into a cartridge file in dir and renames the original to
// BOOKn.OK (so the console can use the name again). It also brings in
// vrdump's dumps (vrdump\dumps\<book>.img, checked against <book>.txt) as
// <book>.bin, leaving them on the card; one already in dir is skipped. It
// returns the files made and notes for the owner (dumps with read errors).
func ImportVReaderCopies(dir string, say func(string)) ([]string, []string, error) {
	vols, err := removableVolumes()
	if err != nil {
		return nil, nil, err
	}
	var roots []string
	for _, v := range vols {
		roots = append(roots, v.Name+string(os.PathSeparator))
	}
	return importVReaderCopies(roots, dir, say)
}

func importVReaderCopies(roots []string, dir string, say func(string)) ([]string, []string, error) {
	var made, notes []string
	busy, seen, already := false, false, 0
	for _, root := range roots {
		for _, img := range vrdumpDumps(root) {
			seen = true
			book := strings.TrimSuffix(filepath.Base(img), filepath.Ext(img))
			name := safeName(book)
			if _, err := os.Stat(filepath.Join(dir, name+".bin")); err == nil {
				already++
				continue
			}
			if say != nil {
				say("Checking " + filepath.Base(img) + "…")
			}
			note, err := checkVrdump(img)
			if err != nil {
				return made, notes, fmt.Errorf("%s: %v", img, err)
			}
			out, err := importOne(img, dir, name, say)
			if err != nil {
				return made, notes, fmt.Errorf("%s: %v", img, err)
			}
			made = append(made, out)
			if note != "" {
				notes = append(notes, note)
			}
		}
		h := filepath.Join(root, "HOPPER")
		ents, err := os.ReadDir(h)
		if err != nil {
			continue
		}
		seen = true
		var books []string
		for _, e := range ents {
			n := strings.ToUpper(e.Name())
			switch {
			case n == "COPYING.TXT" || strings.HasSuffix(n, ".PRT"):
				busy = true
			case strings.HasPrefix(n, "BOOK") && strings.HasSuffix(n, ".BIN"):
				books = append(books, e.Name())
			}
		}
		sort.Strings(books)
		for _, b := range books {
			src := filepath.Join(h, b)
			out, err := importOne(src, dir, "", say)
			if err != nil {
				return made, notes, fmt.Errorf("%s: %v", src, err)
			}
			made = append(made, out)
			os.Rename(src, strings.TrimSuffix(src, filepath.Ext(src))+".OK")
		}
	}
	switch {
	case len(made) > 0:
		return made, notes, nil
	case already > 0 && !busy:
		return nil, nil, fmt.Errorf("every vrdump dump on the card is already in your games (%d). Dump more cartridges first", already)
	case busy:
		return nil, nil, errors.New("the V.Reader has not finished copying onto that SD card (COPYING.TXT is still there). Put the card back in the V.Reader with the book cartridge and wait a minute")
	case seen:
		return nil, nil, errors.New("the SD card has no new copies (HOPPER or vrdump\\dumps folder). Put it in the V.Reader (switched on, with Hopper's helper installed and a book cartridge in) and wait a minute")
	}
	return nil, nil, errors.New("no SD card with a HOPPER or vrdump folder found. Put the SD card in the PC and try again")
}

// importOne turns a copy of the cartridge drive into a cartridge file in
// dir named name.bin (a dated name when name is "").
func importOne(src, dir, name string, say func(string)) (string, error) {
	f, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	var r io.ReaderAt = f
	size := fi.Size()
	if off := mbrOffset(f); off > 0 && off < size {
		r, size = offsetReader{f, off}, size-off
	}
	sectors := size / vrPage
	if size%vrPage != 0 || sectors < 2048 || sectors > 512<<11 {
		return "", errors.New("not the size of a cartridge copy")
	}
	if _, ok, what := lookAtVolume(r); !ok {
		return "", errors.New("not a book cartridge copy: " + what)
	}
	if name == "" && VReaderBookName != nil {
		if b := bookFileName(r, size); b != "" {
			name = safeName(VReaderBookName(b))
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "V.Reader book "+time.Now().Format("2006-01-02 150405"))
	if name != "" {
		path = filepath.Join(dir, name)
	}
	for i := 2; ; i++ {
		if _, err := os.Stat(path + ".bin"); err != nil {
			break
		}
		if name != "" {
			path = filepath.Join(dir, fmt.Sprintf("%s (%d)", name, i))
			continue
		}
		path = filepath.Join(dir, fmt.Sprintf("V.Reader book %s (%d)", time.Now().Format("2006-01-02 150405"), i))
	}
	path += ".bin"
	out, err := os.Create(path + ".tmp")
	if err != nil {
		return "", err
	}
	last := time.Now()
	err = VReaderImage(r, sectors, out, func(done, total int64) {
		if say != nil && time.Since(last) > 300*time.Millisecond {
			last = time.Now()
			say(fmt.Sprintf("Bringing in %s: %d of %d MB", filepath.Base(src), done>>11, total>>11))
		}
	})
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path + ".tmp")
		return "", err
	}
	return path, os.Rename(path+".tmp", path)
}

// safeName drops the characters Windows does not allow in file names.
func safeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return -1
		}
		return r
	}, s)
	s = strings.TrimRight(strings.TrimSpace(s), ". ")
	if s == "" {
		s = "V.Reader book"
	}
	return s
}
