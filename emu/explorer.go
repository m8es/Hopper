package emu

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/bzip2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"leapemu/guest"
	"leapemu/systems/lf1000"
	"leapemu/systems/lf2000"
)

// The Leapster Explorer (2010) is the Didj's successor on the same LF1000
// chip, so it runs behind the Didj's session code (s.dj, with explorer set).
//
// Its firmware is the package set LeapFrog Connect downloads for it: Firmware
// Base.lfp (a zip with the boot screens, the kernel and the root file system
// as UBI images, each named "<partition>,<size>,<name>"), Firmware Bulk
// Empty.lfp (the empty Bulk partition) and the language packs (.lf2: bzip2
// tar archives of a folder for /LF/Bulk). Hopper builds the console's flash
// from them, as Connect's updater would write it, and keeps its own copy in
// Storage\LeapsterExplorer\flash.nand. Files that belong inside the console's
// file systems (the language packs, Hopper's OpenGL stand-in) go into a
// partition of Hopper's own at the end of the flash; on first start the
// console's shell unpacks them into place.

// explorerSetupFile records in storage that the setup ran ("setup.ok" was
// an earlier version's, which left the "doom" marks in place).
const explorerSetupFile = "setup2.ok"

// ExplorerSetupFile marks a Leapster Explorer storage whose first set-up has run.
const ExplorerSetupFile = explorerSetupFile

// explorerSetupScript runs on the console's serial shell until it has
// succeeded once. It unpacks Hopper's partition (the language packs and the
// OpenGL stand-in) unless that was done, and removes the "doom" marks the
// menu program leaves on packages it found missing on its first start (it
// starts before the packs are in place); with them, a game that needs a
// language pack asks for it to be downloaded. It prints HOPPER-SETUP-42
// (computed, so the echoed command does not match) when done, then restarts
// the menu program.
const explorerSetupScript = "cd /LF/Bulk && { [ -d LanguagePack_en/Audio ] || tar -xf /dev/mtd5 2>/dev/null; }; " +
	"if [ -d .hopper ]; then cp .hopper/libopengles_lite.so /LF/Base/Brio/lib/ && rm -r .hopper; fi; " +
	"rm -f /LF/doom /LF/Bulk/*/doom; sync; cd / && " +
	"echo HOPPER-SETUP-$((40+2)) && killall AppManager\n"

// explorerSetupAt is when (console time) the setup script is typed: the
// shell is up well before.
const explorerSetupAt = 20e9

// ExplorerPackages are the firmware packages Hopper uses, found in a folder.
type ExplorerPackages struct {
	Base, BulkEmpty string   // .lfp files
	Bulk            []string // .lf2 language packs (folders for /LF/Bulk)
}

// ExplorerFirmware finds the Explorer's packages in dir (or a folder in it).
func ExplorerFirmware(dir string) (*ExplorerPackages, error) {
	var p ExplorerPackages
	var walk func(d string, depth int)
	walk = func(d string, depth int) {
		entries, _ := os.ReadDir(d)
		for _, e := range entries {
			path := filepath.Join(d, e.Name())
			if e.IsDir() {
				if depth < 2 {
					walk(path, depth+1)
				}
				continue
			}
			switch strings.ToLower(filepath.Ext(e.Name())) {
			case ".lfp":
				switch explorerLFPKind(path) {
				case "base":
					if p.Base == "" {
						p.Base = path
					}
				case "bulk":
					if p.BulkEmpty == "" {
						p.BulkEmpty = path
					}
				}
			case ".lf2":
				if top := lf2Folder(path); strings.HasPrefix(top, "LanguagePack") {
					p.Bulk = append(p.Bulk, path)
				}
			}
		}
	}
	walk(dir, 0)
	sort.Strings(p.Bulk)
	switch {
	case p.Base == "":
		return nil, errors.New("no Leapster Explorer firmware (Firmware Base.lfp from LeapFrog Connect's downloads) was found")
	case p.BulkEmpty == "":
		return nil, errors.New("Firmware Bulk Empty.lfp was not found next to Firmware Base.lfp")
	case len(p.Bulk) == 0:
		return nil, errors.New("the language packs (Language Pack.lf2 and Language Pack EN.lf2) were not found next to Firmware Base.lfp")
	}
	return &p, nil
}

// explorerLFPKind tells a Firmware Base package ("base") or a Bulk Empty
// one ("bulk") by the files inside.
func explorerLFPKind(path string) string {
	z, err := zip.OpenReader(path)
	if err != nil {
		return ""
	}
	defer z.Close()
	kind := ""
	for _, f := range z.File {
		switch {
		case strings.HasSuffix(f.Name, ",erootfs.ubi"):
			kind = "base"
		case strings.HasSuffix(f.Name, ",bulk.ubi") && kind == "":
			kind = "bulk"
		}
	}
	if kind == "base" {
		for _, f := range z.File {
			if strings.HasSuffix(f.Name, "meta.inf") {
				if b, err := readZipFile(f); err == nil && !strings.Contains(string(b), "LeapsterExplorer") {
					return "" // another console's (the LeapPad Explorer's)
				}
			}
		}
	}
	return kind
}

func readZipFile(f *zip.File) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

// lf2Folder is the top folder of an .lf2 package, or "" when it is not one
// (or holds loose files).
func lf2Folder(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	tr := tar.NewReader(bzip2.NewReader(f))
	h, err := tr.Next()
	if err != nil {
		return ""
	}
	name := strings.TrimPrefix(h.Name, "./")
	i := strings.IndexByte(name, '/')
	if i <= 0 {
		return ""
	}
	return name[:i]
}

// lfpPart reads the file for flash partition n ("<n>,<size>,<name>") from
// a firmware package.
func lfpPart(path string, n int) ([]byte, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	prefix := fmt.Sprintf("%d,", n)
	for _, f := range z.File {
		if strings.HasPrefix(filepath.Base(f.Name), prefix) {
			return readZipFile(f)
		}
	}
	return nil, fmt.Errorf("%s has no partition %d", filepath.Base(path), n)
}

// explorerStaging is the tar archive for Hopper's partition: the language
// packs' folders and, in .hopper, the OpenGL stand-in.
func explorerStaging(p *ExplorerPackages) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, path := range p.Bulk {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		tr := tar.NewReader(bzip2.NewReader(f))
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				f.Close()
				return nil, fmt.Errorf("%s: %v", filepath.Base(path), err)
			}
			h.Uname, h.Gname, h.Uid, h.Gid = "", "", 0, 0
			if err := tw.WriteHeader(h); err != nil {
				f.Close()
				return nil, err
			}
			if _, err := io.Copy(tw, tr); err != nil {
				f.Close()
				return nil, err
			}
		}
		f.Close()
	}
	gl := guest.DidjGL
	tw.WriteHeader(&tar.Header{Name: ".hopper/", Typeflag: tar.TypeDir, Mode: 0o755})
	tw.WriteHeader(&tar.Header{Name: ".hopper/libopengles_lite.so", Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(gl))})
	tw.Write(gl)
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if buf.Len() > lf1000.ExplorerFlash-lf1000.ExplorerHopper {
		return nil, errors.New("the language packs do not fit in the space Hopper keeps for them")
	}
	return buf.Bytes(), nil
}

func newExplorerFlash() *lf2000.NAND {
	n := lf2000.NewNANDImage(lf1000.ExplorerFlashID, 2048, 64, 64, nil)
	n.Pages = lf1000.ExplorerFlash / 2048
	return n
}

// BuildExplorerFlash makes the console's flash from its packages.
func BuildExplorerFlash(p *ExplorerPackages) (*lf2000.NAND, error) {
	n := newExplorerFlash()
	put := func(off int, data []byte) {
		for i := 0; i < len(data); i += 2048 {
			chunk := data[i:min(i+2048, len(data))]
			blank := true
			for _, b := range chunk {
				if b != 0xff {
					blank = false
					break
				}
			}
			if !blank {
				n.SetPage(uint32((off+i)/2048), lf1000.ExplorerPage(chunk))
			}
		}
	}
	for _, part := range []struct {
		pkg  string
		n    int
		off  int
		need bool
	}{
		{p.Base, 1, lf1000.ExplorerScreens, false},
		{p.Base, 2, lf1000.ExplorerKernel, true},
		{p.Base, 3, lf1000.ExplorerRFS, true},
		{p.BulkEmpty, 4, lf1000.ExplorerBulk, true},
	} {
		b, err := lfpPart(part.pkg, part.n)
		if err != nil {
			if part.need {
				return nil, err
			}
			continue
		}
		put(part.off, b)
	}
	stage, err := explorerStaging(p)
	if err != nil {
		return nil, err
	}
	put(lf1000.ExplorerHopper, stage)
	explorerMfgData(n)
	return n, nil
}

// explorerMfgData puts the factory data (locale en-us) in both of its
// partitions when they are blank: flash built by an earlier Hopper had none,
// and without it the system has no locale, so games ask for a language pack.
func explorerMfgData(n *lf2000.NAND) {
	data := lf1000.ExplorerMfgBlock("en-us")
	for _, off := range []int{lf1000.ExplorerMfgData, lf1000.ExplorerMfgData + 0x20000} {
		p := uint32(off / 2048)
		if n.PageData(p) != nil {
			continue
		}
		n.SetPage(p, lf1000.ExplorerPage(data[:2048]))
		n.SetPage(p+1, lf1000.ExplorerPage(data[2048:]))
	}
}

// explorerFlash loads the console's own flash from storage, or builds it
// from the packages in fwDir (then fresh is set: the setup script has not
// run on it).
func explorerFlash(fwDir, storageDir string) (n *lf2000.NAND, live string, fresh bool, err error) {
	live = filepath.Join(storageDir, "flash.nand")
	if f, err := os.Open(live); err == nil {
		n := newExplorerFlash()
		err = n.Load(f)
		f.Close()
		if err == nil {
			explorerMfgData(n)
			_, serr := os.Stat(filepath.Join(storageDir, explorerSetupFile))
			return n, live, serr != nil, nil
		}
	}
	p, err := ExplorerFirmware(fwDir)
	if err != nil {
		return nil, "", false, err
	}
	if n, err = BuildExplorerFlash(p); err != nil {
		return nil, "", false, fmt.Errorf("preparing the Leapster Explorer's flash: %v", err)
	}
	os.Remove(filepath.Join(storageDir, explorerSetupFile))
	os.Remove(filepath.Join(storageDir, "setup.ok"))
	n.Dirty = true
	return n, live, true, nil
}

// StartExplorer turns on a Leapster Explorer with the packages in fwDir and
// the cartridge at cart (or none); its own flash lives in storageDir.
func StartExplorer(fwDir, storageDir, cart string) (*Session, error) {
	flash, live, fresh, err := explorerFlash(fwDir, storageDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(storageDir, 0o755); err != nil {
		return nil, err
	}
	c := &didjCore{live: live, pix: make([]byte, 320*240*4), cart: cart, fwDir: fwDir, vol: 0.75,
		explorer: true, setupDir: storageDir, setupPending: fresh}
	m, err := c.newMachine(flash, cart)
	if err != nil {
		return nil, err
	}
	c.m = m
	m.SetVolume(c.vol)
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: 320, nativeH: 240}
	c.store = &s.store
	c.last = time.Now()
	s.dj = c
	if cart != "" {
		s.cartName = filepath.Base(cart)
	}
	m.Console = conWriter{s}
	m.AudioOut = func(pcm []byte) {
		if !s.turbo {
			s.audioIn(append([]byte(nil), pcm...))
		}
	}
	m.Boot()
	go s.didjLoop()
	return s, nil
}

// newMachine makes the board for this core's console with flash and the
// cartridge at cart (or none), its kernel loaded and ready to boot.
func (c *didjCore) newMachine(flash *lf2000.NAND, cart string) (*lf1000.Machine, error) {
	m := lf1000.New()
	if c.explorer {
		m = lf1000.NewExplorer()
	}
	m.Flash = flash
	if cart != "" {
		img, err := os.ReadFile(cart)
		if err != nil {
			return nil, err
		}
		if c.explorer {
			cn, err := lf1000.NewExplorerCart(img)
			if err != nil {
				return nil, fmt.Errorf("%s: %v", filepath.Base(cart), err)
			}
			m.InsertExplorerCart(cn)
		} else {
			cn, err := lf1000.NewCartNAND(img)
			if err != nil {
				return nil, fmt.Errorf("%s: %v", filepath.Base(cart), err)
			}
			m.InsertCart(cn)
		}
	}
	kernel := m.FlashData(0x200000, 0x200000)
	if c.explorer {
		kernel = m.FlashData(lf1000.ExplorerKernel, 0x400000)
	}
	if err := m.LoadKernel(kernel); err != nil {
		return nil, err
	}
	return m, nil
}

// explorerStep runs the one-time setup (with the session lock held, after
// each frame): it types the setup script once the shell is up and, when
// the script reports success, records that in storage.
func (c *didjCore) explorerStep() {
	if !c.setupPending {
		return
	}
	if !c.setupTyped && c.m.NowNS >= explorerSetupAt {
		c.m.ConsoleInput([]byte("\n" + explorerSetupScript))
		c.setupTyped = true
	}
	if c.setupSeen {
		c.setupPending = false
		os.WriteFile(filepath.Join(c.setupDir, explorerSetupFile), []byte("language packs and OpenGL stand-in installed\r\n"), 0o644)
		os.Remove(filepath.Join(c.setupDir, "setup.ok"))
		c.saveTo(false)
	}
}

// ExplorerCartOK reports whether a file can be a Leapster Explorer
// cartridge: its FAT file system, 1 to 128 MB.
func ExplorerCartOK(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.IsDir() || fi.Size() < 1<<20 || fi.Size() > 128<<20 || fi.Size()%2048 != 0 {
		return false
	}
	var boot [512]byte
	if _, err := io.ReadFull(f, boot[:]); err != nil {
		return false
	}
	return boot[510] == 0x55 && boot[511] == 0xaa
}

// ExplorerGameIn reports whether a cartridge file (a LeapPad2 one, say) is
// a Leapster Explorer game that runs here, with its name: its meta.inf names
// the Leapster Explorer, and it does not need LeapFrog's Lightning package
// (LST3-0x00170030), which Connect installs separately and Hopper does not
// have.
func ExplorerGameIn(path string) (title string, ok bool) {
	if !ExplorerCartOK(path) {
		return "", false
	}
	name, device, depends, found := lf1000.CartMeta(path)
	if !found || !strings.Contains(device, "LeapsterExplorer") || strings.Contains(depends, "0x00170030") {
		return "", false
	}
	return name, true
}

// IsExplorer reports whether this session is a Leapster Explorer.
func (s *Session) IsExplorer() bool { return s.dj != nil && s.dj.explorer }
