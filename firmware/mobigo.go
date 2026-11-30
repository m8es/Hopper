package firmware

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// MobiGo 2 firmware: three images told apart by size.
const (
	mgROMSize  = 131072
	mgSPISize  = 2097152
	mgNANDSize = 138412032
)

var partRe = regexp.MustCompile(`(?i)^(.*)\.part(\d+)$`)

// mgSource is a file on disk or an entry in a zip.
type mgSource struct {
	name string
	size int64
	open func() (io.ReadCloser, error)
}

func mgSources(src string) ([]mgSource, func(), error) {
	st, err := os.Stat(src)
	if err != nil {
		return nil, nil, err
	}
	if !st.IsDir() {
		if strings.EqualFold(filepath.Ext(src), ".zip") {
			z, err := zip.OpenReader(src)
			if err != nil {
				return nil, nil, fmt.Errorf("%s is not a zip Hopper can read", filepath.Base(src))
			}
			var out []mgSource
			for _, f := range z.File {
				f := f
				if f.FileInfo().IsDir() {
					continue
				}
				out = append(out, mgSource{name: f.Name, size: int64(f.UncompressedSize64), open: f.Open})
			}
			return out, func() { z.Close() }, nil
		}
		return []mgSource{{name: src, size: st.Size(), open: func() (io.ReadCloser, error) { return os.Open(src) }}}, func() {}, nil
	}
	var out []mgSource
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			p := filepath.Join(dir, e.Name())
			if e.IsDir() {
				if depth < 3 {
					walk(p, depth+1)
				}
				continue
			}
			if fi, err := e.Info(); err == nil {
				out = append(out, mgSource{name: p, size: fi.Size(), open: func() (io.ReadCloser, error) { return os.Open(p) }})
			}
		}
	}
	walk(src, 0)
	return out, func() {}, nil
}

func copySources(dst string, parts []mgSource) error {
	tmp := dst + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	for _, p := range parts {
		r, err := p.open()
		if err != nil {
			f.Close()
			os.Remove(tmp)
			return err
		}
		_, err = io.Copy(f, r)
		r.Close()
		if err != nil {
			f.Close()
			os.Remove(tmp)
			return err
		}
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// ImportMobiGo2 copies the MobiGo 2's internal ROM, SPI flash and NAND flash
// from src (a folder, a zip or a single file) into dst, naming them
// internalrom.bin, spi.bin and nand.bin. A NAND split into numbered .part
// files is joined. Images already in dst are kept when src lacks them.
func ImportMobiGo2(src, dst string, say func(string)) error {
	srcs, done, err := mgSources(src)
	if err != nil {
		return err
	}
	defer done()
	var rom, spi, nand []mgSource
	groups := map[string][]mgSource{}
	for _, s := range srcs {
		switch s.size {
		case mgROMSize:
			rom = []mgSource{s}
		case mgSPISize:
			spi = []mgSource{s}
		case mgNANDSize:
			nand = []mgSource{s}
		}
		if m := partRe.FindStringSubmatch(s.name); m != nil {
			groups[m[1]] = append(groups[m[1]], s)
		}
	}
	if nand == nil {
		for _, g := range groups {
			sort.Slice(g, func(i, j int) bool { return g[i].name < g[j].name })
			var n int64
			for _, s := range g {
				n += s.size
			}
			if n == mgNANDSize {
				nand = g
			}
		}
	}
	if rom == nil && spi == nil && nand == nil {
		return errors.New("no MobiGo 2 firmware there: Hopper looks for a 128 KB internal ROM, a 2 MB SPI image and a 132 MB NAND image")
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, it := range []struct {
		parts []mgSource
		name  string
	}{{rom, "internalrom.bin"}, {spi, "spi.bin"}, {nand, "nand.bin"}} {
		if it.parts == nil {
			continue
		}
		if say != nil {
			say("Copying " + it.name)
		}
		if err := copySources(filepath.Join(dst, it.name), it.parts); err != nil {
			return err
		}
	}
	var miss []string
	for _, n := range []string{"internalrom.bin", "spi.bin", "nand.bin"} {
		if _, err := os.Stat(filepath.Join(dst, n)); err != nil {
			miss = append(miss, n)
		}
	}
	if len(miss) != 0 {
		return fmt.Errorf("added what was there; still missing %s", strings.Join(miss, ", "))
	}
	return nil
}

// ImportMobiGo1 copies the MobiGo's 8 MiB (or 2 MiB) system ROM from a .bin
// or a zip holding it into dst as mobigo.bin.
func ImportMobiGo1(src, dst string) error {
	srcs, done, err := mgSources(src)
	if err != nil {
		return err
	}
	defer done()
	for _, s := range srcs {
		if s.size == 0x800000 || s.size == 0x200000 {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
			return copySources(filepath.Join(dst, "mobigo.bin"), []mgSource{s})
		}
	}
	return errors.New("no MobiGo system ROM there (Hopper looks for an 8 MB file)")
}
