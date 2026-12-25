package ui

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"leapemu/core/sevenz"
	"leapemu/dump"
	"leapemu/emu"
	"leapemu/firmware"
)

// What a file or folder dropped on Hopper is for.
const (
	dropLeapPad    = "LeapPad2 firmware"
	dropClickStart = "ClickStart BIOS"
	dropMobiGo     = "MobiGo ROM"
	dropMobiGo2    = "MobiGo 2 firmware"
	dropVReader    = "V.Reader update card"
	dropDidj       = "Didj flash dump"
	dropIXL        = "iXL DeviceFiles"
	dropGame       = "game" // a cartridge or an iXL disc
	dropInnoTab    = "InnoTab 2 memory dump"
	dropInnoTabReg = "InnoTab 2 chip registers"
	dropArchive    = "7z archive"
	dropExplorer   = "Leapster Explorer package"
	dropCollection = "zip of games" // see collection.go
)

const (
	clickBIOSSize = 8 << 20
	didjDumpSize  = 131072 * 2112
	mg2ROMSize    = 131072
	mg2NANDSize   = 138412032
	clickHeaderAt = 0x1fffa1 * 2 // the ClickStart BIOS's (and cartridges') "WP" word
)

// identifyDrop works out what a dropped file or folder is. For a game it
// also gives the console's Cartridges folder name.
func identifyDrop(p string) (kind, sys string, err error) {
	fi, err := os.Stat(p)
	if err != nil {
		return "", "", err
	}
	if fi.IsDir() {
		return identifyFolder(p)
	}
	size := fi.Size()
	ext := strings.ToLower(filepath.Ext(p))
	switch {
	case ext == ".lfp" || ext == ".lf2":
		if ext == ".lfp" && firmware.IsFirmwareBase(p) {
			return dropLeapPad, "", nil
		}
		if emu.ExplorerPackageKind(p) != "" {
			return dropExplorer, "", nil
		}
		return "", "", errors.New("that LeapFrog package is not system software Hopper uses (the LeapPad2's Firmware-Base, the Leapster Explorer's packages or the Didj's Lightning libraries). Drop the whole folder of packages instead")
	case ext == ".zip":
		return identifyZip(p)
	case ext == ".7z" || sevenz.IsArchive(p):
		return dropArchive, "", nil
	case size == didjDumpSize:
		return dropDidj, "", nil
	case size == clickBIOSSize:
		if hasClickHeader(p) {
			return dropClickStart, "", nil
		}
		return dropMobiGo, "", nil
	case size == mg2NANDSize && emu.InnoTabCartOK(p):
		return dropGame, "InnoTab", nil
	case size == mg2ROMSize || size == mg2NANDSize:
		return dropMobiGo2, "", nil
	case size == 544: // the eMMC chip's EXT_CSD, CID and CSD, saved beside the InnoTab's dump
		return dropInnoTabReg, "", nil
	}
	if sys := cartSystem(p); sys != "" {
		return dropGame, sys, nil
	}
	if ext == ".bin" && vflashDisc(p) {
		return dropGame, "VFlash", nil
	}
	if (ext == ".iso" || ext == ".bin") && emu.IXLDiscOK(p) {
		return dropGame, "iXL", nil
	}
	if size >= 32<<20 && size%512 == 0 {
		if emu.InnoTabDumpOK(p) {
			return dropInnoTab, "", nil
		}
		if size <= 4<<30 {
			return dropVReader, "", nil // checked properly when it is added
		}
	}
	return "", "", fmt.Errorf("Hopper does not recognise %s (%s)", filepath.Base(p), sizeText(size))
}

func identifyFolder(p string) (kind, sys string, err error) {
	if _, err := emu.IXLFirmware(p); err == nil {
		return dropIXL, "", nil
	}
	if firmware.IsHopperFirmware(p) || len(firmware.FindConnectCaches([]string{p}, 2)) > 0 || hasLeapPadBase(p) {
		return dropLeapPad, "", nil
	}
	var mg2, found, it bool
	walkFiles(p, 3, func(f string, size int64) {
		found = true
		if size >= 256<<20 && emu.InnoTabDumpOK(f) {
			it = true
		}
		if size == mg2ROMSize || (size == mg2NANDSize && !emu.InnoTabCartOK(f)) || strings.Contains(strings.ToLower(filepath.Base(f)), ".part") {
			mg2 = true
		}
	})
	if it {
		return dropInnoTab, "", nil
	}
	if mg2 {
		return dropMobiGo2, "", nil
	}
	if !found {
		return "", "", errors.New("that folder is empty")
	}
	return "folder", "", nil // look at each file in it
}

func identifyZip(p string) (kind, sys string, err error) {
	z, err := zip.OpenReader(p)
	if err != nil {
		return "", "", fmt.Errorf("%s is not a zip Hopper can read", filepath.Base(p))
	}
	defer z.Close()
	if isCollection(z.File) {
		return dropCollection, "", nil
	}
	var kernel, rootfs, mg2 bool
	var eight *zip.File
	for _, f := range z.File {
		b := path.Base(f.Name)
		size := f.UncompressedSize64
		switch {
		case b == "kernel.uImage":
			kernel = true
		case b == "rootfs.tar.gz":
			rootfs = true
		case size == mg2ROMSize || size == mg2NANDSize || strings.Contains(strings.ToLower(b), ".part"):
			mg2 = true
		case size == clickBIOSSize:
			eight = f
		}
	}
	switch {
	case kernel && rootfs:
		return dropLeapPad, "", nil
	case mg2:
		return dropMobiGo2, "", nil
	case eight != nil:
		r, err := eight.Open()
		if err != nil {
			return "", "", err
		}
		defer r.Close()
		if _, err := io.CopyN(io.Discard, r, clickHeaderAt); err != nil {
			return "", "", err
		}
		var h [2]byte
		if _, err := io.ReadFull(r, h[:]); err == nil && h[0] == 0x57 && h[1] == 0x50 {
			return dropClickStart, "", nil
		}
		return dropMobiGo, "", nil
	}
	if sys := cartSystem(p); sys != "" {
		return dropGame, sys, nil
	}
	return "", "", fmt.Errorf("Hopper does not recognise what is in %s", filepath.Base(p))
}

func hasClickHeader(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	var h [2]byte
	_, err = f.ReadAt(h[:], clickHeaderAt)
	return err == nil && h[0] == 0x57 && h[1] == 0x50
}

// hasLeapPadBase reports whether a folder (or one in it) holds the
// LeapPad2's packages: its Firmware-Base, or any whose meta.inf names a
// LeapPad. A folder of another console's packages (the Explorer's, the
// Didj's) is looked at file by file instead.
func hasLeapPadBase(dir string) bool {
	found := false
	walkFiles(dir, 2, func(f string, _ int64) {
		found = found || strings.EqualFold(filepath.Ext(f), ".lfp") && (firmware.IsFirmwareBase(f) || lfpForLeapPad(f))
	})
	return found
}

// lfpForLeapPad reports whether a package's meta.inf names a LeapPad as
// its device.
func lfpForLeapPad(p string) bool {
	z, err := zip.OpenReader(p)
	if err != nil {
		return false
	}
	defer z.Close()
	for _, f := range z.File {
		if path.Base(f.Name) != "meta.inf" || f.UncompressedSize64 > 64<<10 {
			continue
		}
		r, err := f.Open()
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(r)
		r.Close()
		for _, l := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok && strings.EqualFold(k, "Device") && strings.Contains(v, "LeapPad") {
				return true
			}
		}
	}
	return false
}

// walkFiles calls fn for each file under dir, depth folders down at most.
func walkFiles(dir string, depth int, fn func(path string, size int64)) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		full := filepath.Join(dir, e.Name())
		if e.IsDir() {
			if depth > 0 && !strings.HasPrefix(e.Name(), ".") {
				walkFiles(full, depth-1, fn)
			}
			continue
		}
		if fi, err := e.Info(); err == nil {
			fn(full, fi.Size())
		}
	}
}

func sizeText(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}

// dropQueue holds dropped paths waiting to be added; one job adds them all
// in turn, so dropping several files at once works.
type dropQueue struct {
	mu    sync.Mutex
	paths []string
}

func (q *dropQueue) push(p string) {
	q.mu.Lock()
	q.paths = append(q.paths, p)
	q.mu.Unlock()
}

func (q *dropQueue) pop() (string, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.paths) == 0 {
		return "", false
	}
	p := q.paths[0]
	q.paths = q.paths[1:]
	return p, true
}

// dropAdd takes a dropped file or folder: firmware goes to its console,
// games to the console's Cartridges folder. The Set up page shows what
// came of it.
func (a *App) dropAdd(p string) {
	a.drops.push(p)
	a.drainDrops()
}

// drainDrops starts the job that adds dropped things, unless a job is
// running: then syncWork calls again when it ends.
func (a *App) drainDrops() {
	if r, _, _, _ := a.work.get(); r {
		return
	}
	a.drops.mu.Lock()
	n := len(a.drops.paths)
	a.drops.mu.Unlock()
	if n == 0 {
		return
	}
	a.clearJobNote()
	a.run("Adding what you dropped…", func(say func(string)) (string, error) {
		var done, failed []string
		for {
			p, ok := a.drops.pop()
			if !ok {
				break
			}
			say("Looking at " + filepath.Base(p) + "…")
			res, err := a.addDropped(p, say)
			if err != nil {
				failed = append(failed, err.Error())
			} else if res != "" {
				done = append(done, res)
			}
		}
		msg := strings.Join(done, " ")
		if len(failed) > 0 {
			if msg != "" {
				msg += " "
			}
			return "", errors.New(msg + strings.Join(failed, " "))
		}
		return msg, nil
	})
}

// addDropped adds one dropped file or folder.
func (a *App) addDropped(p string, say func(string)) (string, error) {
	kind, sys, err := identifyDrop(p)
	if err != nil {
		return "", err
	}
	switch kind {
	case dropLeapPad:
		return a.importLeapPad(p, say)
	case dropClickStart:
		return a.addClickBIOS(p, say)
	case dropMobiGo:
		return a.addMobiGo1(p, say)
	case dropMobiGo2:
		return a.addMobiGo2(p, say)
	case dropVReader:
		return a.addVReaderCard(p, say)
	case dropDidj:
		return a.addDidjDump(p, say)
	case dropExplorer:
		return a.addExplorerPackage(p, say)
	case dropIXL:
		return a.addIXL(p, say)
	case dropGame:
		return a.addGame(p, sys, say)
	case dropInnoTab:
		return a.addInnoTab(p, say)
	case dropInnoTabReg:
		return a.addInnoTabRegs(p)
	case "folder":
		return a.addFolder(p, say)
	case dropCollection:
		return a.addCollection(p, say)
	case dropArchive:
		return a.addArchive(p, say)
	}
	return "", fmt.Errorf("Hopper does not recognise %s", filepath.Base(p))
}

// addExplorerPackage copies one of the Leapster Explorer's packages (or the
// Didj's Lightning libraries, which its games use) to its Firmware folder.
func (a *App) addExplorerPackage(p string, say func(string)) (string, error) {
	kind := emu.ExplorerPackageKind(p)
	sys, _ := emu.SystemByID("explorer")
	dst := filepath.Join(a.Dir, "Firmware", sys.Folder, filepath.Base(p))
	if _, err := os.Stat(dst); err != nil {
		say("Copying " + filepath.Base(p) + "…")
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		if err := copyFile(p, dst); err != nil {
			return "", err
		}
	}
	a.gamesAt = time.Time{} // the list of Explorer games may change
	if kind == "lightning" {
		return "Lightning libraries added for the Leapster Explorer (from the Didj's package): its games that need them are listed now, and the Explorer installs them the next time it starts.", nil
	}
	return "Leapster Explorer package " + filepath.Base(p) + " added.", nil
}

// addFolder adds every file in a folder Hopper recognises, and reports
// what it found.
func (a *App) addFolder(dir string, say func(string)) (string, error) {
	var files []string
	walkFiles(dir, 3, func(f string, _ int64) { files = append(files, f) })
	var done []string
	games := 0
	for _, f := range files {
		if fileExists(filepath.Dir(f) + ".swf") {
			continue // a part of the Flash game beside its folder, copied with it
		}
		kind, sys, err := identifyDrop(f)
		if err != nil {
			continue
		}
		var res string
		if kind == dropGame {
			if res, err = a.addGame(f, sys, say); err == nil && res != "" {
				games++
			}
			continue
		}
		if res, err = a.addDropped(f, say); err == nil {
			done = append(done, res)
		}
	}
	if games > 0 {
		done = append(done, fmt.Sprintf("Added %d game file(s).", games))
	}
	if len(done) == 0 {
		return "", fmt.Errorf("nothing in %s is firmware or a game Hopper recognises", filepath.Base(dir))
	}
	return strings.Join(done, " "), nil
}

// addGame copies a cartridge file (with a picture of the same name) to the
// console's Cartridges folder; "" when it is already there.
func (a *App) addGame(p, sys string, say func(string)) (string, error) {
	dst := filepath.Join(a.Dir, "Cartridges", sys, filepath.Base(p))
	if _, err := os.Stat(dst); err == nil {
		return "", nil
	}
	unpacked := strings.Contains(p, string(filepath.Separator)+".unpacking-") // our own scratch copy: move it
	say("Copying " + filepath.Base(p) + "…")
	if !unpacked || os.MkdirAll(filepath.Dir(dst), 0o755) != nil || os.Rename(p, dst) != nil {
		if err := copyFile(p, dst); err != nil {
			return "", err
		}
	}
	base := strings.TrimSuffix(p, filepath.Ext(p))
	exts := []string{".png", ".jpg", ".jpeg"}
	if sys == "VFlash" {
		exts = append(exts, ".cue") // a disc image's track list goes with it
	}
	for _, ext := range exts {
		if _, err := os.Stat(base + ext); err == nil {
			copyFile(base+ext, strings.TrimSuffix(dst, filepath.Ext(dst))+ext)
		}
	}
	if sys == "Flash" {
		// the files that belong to the game are in a folder with its name
		if fi, err := os.Stat(base); err == nil && fi.IsDir() {
			if err := os.CopyFS(strings.TrimSuffix(dst, filepath.Ext(dst)), os.DirFS(base)); err != nil {
				return "", err
			}
		}
	}
	name := sys
	if s, ok := emu.SystemByID(strings.ToLower(sys)); ok {
		name = s.Name
	}
	return fmt.Sprintf("%s added to the %s games.", strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), name), nil
}

// vflashDisc reports whether a .bin is a raw (2352-byte sector) image of a
// V.Flash / V.Smile Pro disc.
func vflashDisc(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.Size()%2352 != 0 || fi.Size() < 32*2352 {
		return false
	}
	info, err := dump.ReadDiscInfo(rawSectors{f}, fi.Size()/2352)
	return err == nil && info.VFlash
}

// rawSectors serves the 2048 data bytes of each sector of a raw Mode 1
// image.
type rawSectors struct{ f *os.File }

func (r rawSectors) ReadAt(p []byte, off int64) (int, error) {
	n := 0
	for n < len(p) {
		lba, in := (off+int64(n))/2048, (off+int64(n))%2048
		k := min(len(p)-n, int(2048-in))
		m, err := r.f.ReadAt(p[n:n+k], lba*2352+16+in)
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// addArchive unpacks a 7z archive into a scratch folder next to the
// games and adds what is in it, as if its files had been dropped.
func (a *App) addArchive(p string, say func(string)) (string, error) {
	r, err := sevenz.Open(p)
	if err != nil {
		if err == sevenz.ErrIncomplete {
			return "", fmt.Errorf("%s is incomplete: it was cut short, as by an unfinished download. Download it again", filepath.Base(p))
		}
		return "", fmt.Errorf("%s: %v", filepath.Base(p), err)
	}
	defer r.Close()
	var total int64
	for _, f := range r.Files {
		total += f.Size
	}
	tmp, err := os.MkdirTemp(a.Dir, ".unpacking-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	var done int64
	err = r.Extract(func(f *sevenz.File) (io.Writer, error) {
		if f.Dir {
			return nil, nil
		}
		name := filepath.Clean(filepath.FromSlash(strings.ReplaceAll(f.Name, "\\", "/")))
		if filepath.IsAbs(name) || strings.HasPrefix(name, "..") {
			return nil, nil // not a path inside the archive: skip it
		}
		dst := filepath.Join(tmp, name)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		out, err := os.Create(dst)
		if err != nil {
			return nil, err
		}
		return &progressFile{File: out, say: say, name: filepath.Base(p), done: &done, total: total}, nil
	})
	if err != nil {
		if err == sevenz.ErrIncomplete {
			return "", fmt.Errorf("%s is incomplete: it was cut short, as by an unfinished download. Download it again", filepath.Base(p))
		}
		return "", fmt.Errorf("%s: %v", filepath.Base(p), err)
	}
	return a.addFolder(tmp, say)
}

// progressFile is a file being unpacked, reporting how far the archive is.
type progressFile struct {
	*os.File
	say   func(string)
	name  string
	done  *int64
	total int64
	last  int64
}

func (f *progressFile) Write(p []byte) (int, error) {
	n, err := f.File.Write(p)
	*f.done += int64(n)
	if f.total > 0 && *f.done-f.last > 8<<20 {
		f.last = *f.done
		f.say(fmt.Sprintf("Unpacking %s: %d%%…", f.name, *f.done*100/f.total))
	}
	return n, err
}

// unpackVFlash unpacks a V.Flash disc kept as a .7z next to it, once; the
// game is then started from its .bin.
func (a *App) unpackVFlash(p string) {
	if r, _, _, _ := a.work.get(); r {
		a.toast("Wait for the job that is running to finish, then start the game again")
		return
	}
	a.run("Unpacking "+filepath.Base(p)+"…", func(say func(string)) (string, error) {
		msg, err := a.addArchive(p, say)
		a.gamesAt = time.Time{} // look at the games again
		if err != nil {
			return "", err
		}
		return msg + " Start it again to play.", nil
	})
}
