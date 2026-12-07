package dump

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// vrdump (github.com/1Cadio/vrdump) is a V.Reader cartridge dumper by
// 1Cadio. Its SD card holds SDBoot\SDBoot.bin (a boot stub and VTech's own
// Linux kernel with one launcher added) and vrdump\override (the dumper, an
// ARM program). With the card in at power-on the console boots normally,
// shows "VRDUMP 1.4 READY" and writes each cartridge put in to
// vrdump\dumps\<book name>.img (the cartridge drive's 512-byte sectors) with
// <book name>.txt (size, CRC32, read-error count) beside it.
//
// Hopper does not carry vrdump: SDBoot.bin holds VTech's kernel, so the
// owner downloads it and Hopper copies it onto a card and brings the dumps
// in afterwards.

// VrdumpFiles are the files of a vrdump download: SDBoot\SDBoot.bin and
// vrdump\override, by their place on the card.
type VrdumpFiles map[string][]byte

const (
	vrdumpBoot     = "SDBoot/SDBoot.bin"
	vrdumpOverride = "vrdump/override"
)

// ReadVrdump reads a vrdump download: the zip GitHub gives ("Code",
// "Download ZIP"), its unpacked folder, or any file inside that folder.
func ReadVrdump(path string) (VrdumpFiles, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() && strings.EqualFold(filepath.Ext(path), ".zip") {
		return readVrdumpZip(path)
	}
	dir := path
	if !fi.IsDir() {
		dir = filepath.Dir(path)
	}
	// the chosen folder, or one or two levels up (a file inside SDBoot or
	// vrdump was chosen), or one level down (the folder holding the
	// unpacked vrdump-main)
	cands := []string{dir, filepath.Dir(dir), filepath.Dir(filepath.Dir(dir))}
	if ents, err := os.ReadDir(dir); err == nil {
		for _, e := range ents {
			if e.IsDir() {
				cands = append(cands, filepath.Join(dir, e.Name()))
			}
		}
	}
	for _, d := range cands {
		files := VrdumpFiles{}
		for _, n := range []string{vrdumpBoot, vrdumpOverride} {
			if b, err := readFold(d, n); err == nil {
				files[n] = b
			}
		}
		if len(files) == 2 {
			return files, files.check()
		}
	}
	return nil, errors.New("no vrdump here: Hopper looks for SDBoot\\SDBoot.bin and vrdump\\override (download vrdump from github.com/1Cadio/vrdump with Code, Download ZIP, and choose that zip)")
}

// readFold reads dir/rel matching each part's letter case loosely (FAT
// cards and zips unpacked on other systems change it).
func readFold(dir, rel string) ([]byte, error) {
	p := dir
	for _, part := range strings.Split(rel, "/") {
		ents, err := os.ReadDir(p)
		if err != nil {
			return nil, err
		}
		found := ""
		for _, e := range ents {
			if strings.EqualFold(e.Name(), part) {
				found = e.Name()
				break
			}
		}
		if found == "" {
			return nil, os.ErrNotExist
		}
		p = filepath.Join(p, found)
	}
	return os.ReadFile(p)
}

func readVrdumpZip(path string) (VrdumpFiles, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	files := VrdumpFiles{}
	for _, f := range z.File {
		name := strings.ToLower(f.Name)
		for _, want := range []string{vrdumpBoot, vrdumpOverride} {
			// GitHub's zip puts everything under vrdump-<branch>/
			if name == strings.ToLower(want) || strings.HasSuffix(name, "/"+strings.ToLower(want)) {
				if f.UncompressedSize64 > 64<<20 {
					return nil, errors.New(f.Name + " is too big to be vrdump's")
				}
				r, err := f.Open()
				if err != nil {
					return nil, err
				}
				b, err := io.ReadAll(r)
				r.Close()
				if err != nil {
					return nil, err
				}
				files[want] = b
			}
		}
	}
	if len(files) != 2 {
		return nil, errors.New("that zip is not vrdump: it needs SDBoot/SDBoot.bin and vrdump/override")
	}
	return files, files.check()
}

func (f VrdumpFiles) check() error {
	o := f[vrdumpOverride]
	// a 32-bit little-endian ARM program
	if len(o) < 52 || string(o[:4]) != "\x7fELF" || o[4] != 1 || o[5] != 1 || o[18] != 40 {
		return errors.New("vrdump\\override is not the dumper (not a 32-bit ARM program)")
	}
	if len(f[vrdumpBoot]) < 256<<10 {
		return errors.New("SDBoot\\SDBoot.bin is too small to be vrdump's (an unfinished download?)")
	}
	return nil
}

// Version is the version the dumper shows ("1.4"), or "".
func (f VrdumpFiles) Version() string {
	m := regexp.MustCompile(`VRDUMP (\d+\.\d+)`).FindSubmatch(f[vrdumpOverride])
	if m == nil {
		return ""
	}
	return string(m[1])
}

// WriteVrdumpCard copies vrdump onto the SD card whose top folder is root:
// SDBoot\SDBoot.bin, vrdump\override and an empty vrdump\dumps. Files of
// the same names are replaced; nothing else on the card changes.
func WriteVrdumpCard(files VrdumpFiles, root string) error {
	if err := files.check(); err != nil {
		return err
	}
	if fs := volumeFS(root); fs != "" && !strings.HasPrefix(strings.ToUpper(fs), "FAT") {
		return fmt.Errorf("that card is formatted %s; the V.Reader reads only FAT or FAT32 cards. Format it as FAT32 first (this erases it)", fs)
	}
	for _, rel := range []string{vrdumpBoot, vrdumpOverride} {
		dst := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst+".tmp", files[rel], 0o644); err != nil {
			os.Remove(dst + ".tmp")
			return fmt.Errorf("writing %s: %v", rel, err)
		}
		os.Remove(dst)
		if err := os.Rename(dst+".tmp", dst); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "vrdump", "dumps"), 0o755); err != nil {
		return err
	}
	// read back: a card that drops writes is worse than no card
	for _, rel := range []string{vrdumpBoot, vrdumpOverride} {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil || !bytes.Equal(b, files[rel]) {
			return fmt.Errorf("%s did not read back the same from the card", rel)
		}
	}
	return nil
}

// vrdumpReport is what <book>.txt says about a dump.
type vrdumpReport struct {
	crc       uint32
	hasCRC    bool
	errors    int
	hasErrors bool
}

var (
	reCRC  = regexp.MustCompile(`(?i)crc(?:32)?\s*[:=]?\s*(?:0x)?([0-9a-f]{8})\b`)
	reErrs = regexp.MustCompile(`(?i)read errors?\s*[:=]?\s*(\d+)`)
)

func parseVrdumpReport(s string) vrdumpReport {
	var r vrdumpReport
	if m := reCRC.FindStringSubmatch(s); m != nil {
		v, _ := strconv.ParseUint(m[1], 16, 32)
		r.crc, r.hasCRC = uint32(v), true
	}
	if m := reErrs.FindStringSubmatch(s); m != nil {
		r.errors, _ = strconv.Atoi(m[1])
		r.hasErrors = true
	}
	return r
}

// vrdumpDumps lists root\vrdump\dumps\*.img.
func vrdumpDumps(root string) []string {
	var out []string
	for _, d := range []string{"vrdump", "VRDUMP"} {
		ents, err := os.ReadDir(filepath.Join(root, d, "dumps"))
		if err != nil {
			continue
		}
		for _, e := range ents {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".img") {
				out = append(out, filepath.Join(root, d, "dumps", e.Name()))
			}
		}
		break
	}
	sort.Strings(out)
	return out
}

// checkVrdump compares a dump with its report. It returns a note for the
// owner (read errors) or an error (the file is not what the dumper wrote).
func checkVrdump(img string) (note string, err error) {
	txt, rerr := os.ReadFile(strings.TrimSuffix(img, filepath.Ext(img)) + ".txt")
	if rerr != nil {
		return "", nil // older dumps or a lost report: the volume check still runs
	}
	rep := parseVrdumpReport(string(txt))
	if rep.hasCRC {
		f, err := os.Open(img)
		if err != nil {
			return "", err
		}
		h := crc32.NewIEEE()
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return "", err
		}
		if h.Sum32() != rep.crc {
			return "", fmt.Errorf("its CRC32 is %08X but vrdump wrote %08X: the file was damaged on the card. Dump the cartridge again", h.Sum32(), rep.crc)
		}
	}
	if rep.errors > 0 {
		return fmt.Sprintf("%s had %d read errors on the console; clean the cartridge's contacts and dump it again", filepath.Base(img), rep.errors), nil
	}
	return "", nil
}

// mbrOffset gives the byte offset of the first partition when sector 0 is
// a partition table rather than a FAT boot sector, else 0.
func mbrOffset(r io.ReaderAt) int64 {
	b := make([]byte, 512)
	if _, err := r.ReadAt(b, 0); err != nil || b[510] != 0x55 || b[511] != 0xaa {
		return 0
	}
	if b[0] == 0xeb || b[0] == 0xe9 { // a boot sector's jump
		return 0
	}
	if t := b[0x1c2]; t == 0 {
		return 0
	}
	lba := int64(b[0x1c6]) | int64(b[0x1c7])<<8 | int64(b[0x1c8])<<16 | int64(b[0x1c9])<<24
	return lba * 512
}

type offsetReader struct {
	r   io.ReaderAt
	off int64
}

func (o offsetReader) ReadAt(p []byte, at int64) (int, error) { return o.r.ReadAt(p, at+o.off) }
