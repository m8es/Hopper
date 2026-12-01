package dump

import (
	"errors"
	"fmt"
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
// BOOKn.OK (so the console can use the name again). It returns the files
// made.
func ImportVReaderCopies(dir string, say func(string)) ([]string, error) {
	vols, err := removableVolumes()
	if err != nil {
		return nil, err
	}
	var roots []string
	for _, v := range vols {
		roots = append(roots, v.Name+string(os.PathSeparator))
	}
	return importVReaderCopies(roots, dir, say)
}

func importVReaderCopies(roots []string, dir string, say func(string)) ([]string, error) {
	var made []string
	busy, seen := false, false
	for _, root := range roots {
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
			out, err := importOne(src, dir, say)
			if err != nil {
				return made, fmt.Errorf("%s: %v", src, err)
			}
			made = append(made, out)
			os.Rename(src, strings.TrimSuffix(src, filepath.Ext(src))+".OK")
		}
	}
	switch {
	case len(made) > 0:
		return made, nil
	case busy:
		return nil, errors.New("the V.Reader has not finished copying onto that SD card (COPYING.TXT is still there). Put the card back in the V.Reader with the book cartridge and wait a minute")
	case seen:
		return nil, errors.New("the SD card's HOPPER folder has no new copies. Put it in the V.Reader (switched on, with Hopper's helper installed and a book cartridge in) and wait a minute")
	}
	return nil, errors.New("no SD card with a HOPPER folder found. Put the SD card in the PC and try again")
}

func importOne(src, dir string, say func(string)) (string, error) {
	f, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	sectors := fi.Size() / vrPage
	if fi.Size()%vrPage != 0 || sectors < 2048 || sectors > 512<<11 {
		return "", errors.New("not the size of a cartridge copy")
	}
	if _, ok, what := lookAtVolume(f); !ok {
		return "", errors.New("not a book cartridge copy: " + what)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "V.Reader book "+time.Now().Format("2006-01-02 150405"))
	for i := 2; ; i++ {
		if _, err := os.Stat(path + ".bin"); err != nil {
			break
		}
		path = filepath.Join(dir, fmt.Sprintf("V.Reader book %s (%d)", time.Now().Format("2006-01-02 150405"), i))
	}
	path += ".bin"
	out, err := os.Create(path + ".tmp")
	if err != nil {
		return "", err
	}
	last := time.Now()
	err = VReaderImage(f, sectors, out, func(done, total int64) {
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
