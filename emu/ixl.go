package emu

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"leapemu/discfs"
	"leapemu/fatfs"
	"leapemu/systems/w55va91"
)

// The Fisher-Price iXL is the V.Reader's chip (W55VA91) with a 320x240
// screen, a four-layer display engine and four buttons. Hopper runs it on the
// V.Reader's core: a Session with vr set and vr.ixl true.
//
// Its firmware is Fisher-Price's DeviceFiles package: InitFirmware\Conprog.bin
// (the kernel with its start-up files) and InitNand1/InitNand2 (what the
// console's two flash partitions hold). Hopper lays those out on an SD card
// image kept in Storage\iXL (card.bin) and binds its two folders where the
// system expects its flash. Titles come from the iXL PC discs: the files under
// "Program Files\Fisher-Price\iXL\Titles" are copied onto the card (as the
// desktop software would copy them to an SD card) and listed in the menu's
// XML\Index.xml.

// IXLBootProfile replaces the start-up script in the kernel's own files: as
// Fisher-Price's, but loading the SD driver instead of the NAND ones and
// binding the card's NAND1-1 and NAND1-2 folders as the flash partitions.
// It must not end: when the login shell exits, init starts it (and the whole
// system) again.
const IXLBootProfile = `export QWS_MOUSE_PROTO="Tslib:/dev/input/event0"
export TSLIB_CONFFILE="/usr/gui/tslib/ts.conf"
export TSLIB_PLUGINDIR="/usr/gui/tslib"
export TSLIB_TSDEVICE="/dev/input/event0"
export QWS_KEYBOARD="kpd:/dev/keypad"
export LGUI_HOME="/usr/local/lgui"
export TSLIB_FBDEVICE=/dev/fb0
export TSLIB_CALIBFILE=/mnt/nand1-1/pointercal
/sbin/insmod /usr/nuc930_sdio.ko
usleep 1500000
mkdir /mnt/card
/bin/mount -t vfat -o shortname=mixed,noatime /dev/sda1 /mnt/card
/bin/mount -o bind /mnt/card/NAND1-1 /mnt/nand1-1
/bin/mount -o bind /mnt/card/NAND1-2 /mnt/nand1-2
cd /mnt/nand1-1
/mnt/nand1-1/SystemManager &
usleep 1500
/mnt/nand1-1/TVP &
while true; do sleep 3600; done
`

// ixlFastStart is how much of the iXL's start-up runs unpaced: its screen
// stays black until its menu program starts, about 10 s in.
const ixlFastStart = 9.5e9

// IXLFirmware finds the DeviceFiles package in dir (or a folder inside it):
// the folder holding InitFirmware\Conprog.bin, InitNand1 and InitNand2.
func IXLFirmware(dir string) (string, error) {
	ok := func(d string) bool {
		for _, p := range []string{"InitFirmware/Conprog.bin", "InitNand1/SystemManager", "InitNand1/TVP", "InitNand2/XML/Index.xml"} {
			if _, err := os.Stat(filepath.Join(d, p)); err != nil {
				return false
			}
		}
		return true
	}
	if ok(dir) {
		return dir, nil
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("the folder %s does not exist yet", dir)
	}
	for _, e := range ents {
		if e.IsDir() && ok(filepath.Join(dir, e.Name())) {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", errors.New("no iXL DeviceFiles package (InitFirmware, InitNand1, InitNand2) was found")
}

// readTree reads every file under dir, by slash path relative to it.
func readTree(dir, prefix string, into map[string][]byte) error {
	return filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if fi.IsDir() || strings.EqualFold(fi.Name(), "Thumbs.db") {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		into[prefix+filepath.ToSlash(rel)] = b
		return nil
	})
}

// ixlFirstProfile is the child the console starts with, so its menu can
// be reached: the iXL normally gets its children from the PC software.
const ixlFirstProfile = `  <Profile1>
    <name>Player</name>
    <background>1</background>
    <image>Profile1.jpg</image>
    <gender>boy</gender>
    <color>blue</color>
    <snack>apple</snack>
    <drink>milk</drink>
    <animal>dog</animal>
    <story>Read Me</story>
  </Profile1>
`

// IXLChildName is the name chosen for the iXL's first child (Hopper's
// "Player" until one is set), kept in storageDir.
func IXLChildName(storageDir string) string {
	b, _ := os.ReadFile(filepath.Join(storageDir, "child.txt"))
	return strings.TrimSpace(string(b))
}

// SetIXLChildName chooses the first child's name; the iXL uses it from its
// next start. Letters, digits, spaces, hyphens and apostrophes, up to 12.
func SetIXLChildName(storageDir, name string) error {
	name = CleanIXLName(name)
	if name == "" {
		return errors.New("the name is empty")
	}
	if err := os.MkdirAll(storageDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(storageDir, "child.txt"), []byte(name+"\r\n"), 0o644)
}

// CleanIXLName keeps what a name on the iXL's list may hold.
func CleanIXLName(name string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(name) {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == ' ' || r == '-' || r == '\''
		if ok && n < 12 {
			b.WriteRune(r)
			n++
		}
	}
	return strings.TrimSpace(b.String())
}

// ixlRename puts name into the card's first profile, in place; it reports
// whether the card changed.
func ixlRename(card []byte, name string) bool {
	f, err := fatfs.Open(card)
	if err != nil {
		return false
	}
	const up = "NAND1-2/XML/userProfiles.xml"
	x, err := f.ReadFile(up)
	if err != nil {
		return false
	}
	s := string(x)
	i := strings.Index(s, "<Profile1>")
	j := strings.Index(s, "</Profile1>")
	if i < 0 || j < i {
		return false
	}
	a := strings.Index(s[i:j], "<name>")
	b := strings.Index(s[i:j], "</name>")
	if a < 0 || b < a {
		return false
	}
	a, b = i+a+len("<name>"), i+b
	if s[a:b] == name {
		return false
	}
	return f.Overwrite(up, []byte(s[:a]+name+s[b:])) == nil
}

// ixlCardSize is the card for files totalling n bytes: room for them and
// for the console's own pictures and drawings, in steps of 64 MB.
func ixlCardSize(n int) int {
	size := n + n/4 + 96<<20
	size = (size + 64<<20 - 1) &^ (64<<20 - 1)
	return max(size, 128<<20)
}

func ixlBuildCard(files map[string][]byte) ([]byte, error) {
	n := 0
	for _, d := range files {
		n += len(d) + 32<<10
	}
	return fatfs.Build(ixlCardSize(n), files)
}

// IXLTitle is a title read from a disc.
type IXLTitle struct {
	Name  string            // as its title.xml says ("Dinosaurs")
	Dir   string            // the folder Hopper gives it on the card
	Files map[string][]byte // by path under the title's folder
}

var xmlField = regexp.MustCompile(`<name>([^<]*)</name>`)

// ixlZipTitle reads a title from a zip of its folder (title.xml at the top,
// or in one folder), as titles were also passed around.
func ixlZipTitle(path string) (*IXLTitle, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	prefix := ""
	found := false
	for _, f := range z.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if strings.EqualFold(filepath.Base(name), "title.xml") && strings.Count(name, "/") <= 1 {
			if !found || len(name) < len(prefix)+len("title.xml") {
				prefix = name[:len(name)-len("title.xml")]
				found = true
			}
		}
	}
	if !found {
		return nil, errors.New("this zip holds no iXL title (no title.xml)")
	}
	t := &IXLTitle{Files: map[string][]byte{}}
	for _, f := range z.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if f.FileInfo().IsDir() || !strings.HasPrefix(name, prefix) {
			continue
		}
		rel := name[len(prefix):]
		if rel == "" || strings.EqualFold(rel, "Uninstall.exe") || strings.EqualFold(filepath.Base(rel), "Thumbs.db") {
			continue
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
		if strings.EqualFold(rel, "title.xml") {
			rel = "title.xml"
		}
		t.Files[rel] = b
	}
	return t, nil
}

// ReadIXLDisc reads the title on an iXL PC disc (.iso or .bin), or in a zip
// of its folder.
func ReadIXLDisc(path string) (*IXLTitle, error) {
	if strings.EqualFold(filepath.Ext(path), ".zip") {
		t, err := ixlZipTitle(path)
		if err != nil {
			return nil, err
		}
		return ixlFinishTitle(t, path)
	}
	d, err := discfs.Open(path)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	list, err := d.Files()
	if err != nil {
		return nil, err
	}
	const marker = "/fisher-price/ixl/titles/"
	t := &IXLTitle{Files: map[string][]byte{}}
	for _, f := range list {
		low := strings.ToLower(f.Path)
		i := strings.Index(low, marker)
		if i < 0 {
			continue
		}
		rel := f.Path[i+len(marker):]
		if strings.EqualFold(rel, "Uninstall.exe") || strings.EqualFold(filepath.Base(rel), "Thumbs.db") {
			continue
		}
		b, err := d.Read(f)
		if err != nil {
			return nil, err
		}
		t.Files[rel] = b
	}
	return ixlFinishTitle(t, path)
}

// ixlFinishTitle names a title read from path and checks it is whole.
func ixlFinishTitle(t *IXLTitle, path string) (*IXLTitle, error) {
	xml, ok := t.Files["title.xml"]
	if !ok {
		return nil, errors.New("this is not an iXL disc (it has no iXL title)")
	}
	if m := xmlField.FindSubmatch(xml); m != nil {
		t.Name = strings.TrimSpace(string(m[1]))
	}
	if t.Name == "" {
		t.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if len(t.Files) < 3 {
		return t, fmt.Errorf("the %s disc is a download installer: it fetched its games and stories from Fisher-Price's website, which has closed. The full disc Fisher-Price mailed on request (version 2.0) has them", t.Name)
	}
	t.Dir = ixlDirName(t.Name)
	return t, nil
}

func ixlDirName(name string) string {
	var b []rune
	for _, r := range name {
		// letters, digits, - and _ only: the iXL's Flash player cannot open
		// a game in a folder whose name has a space or an apostrophe (Toy
		// Story's and Mickey's Clubhouse's games stopped at their loading
		// picture)
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b = append(b, r)
		}
	}
	s := string(b)
	if s == "" || strings.EqualFold(s, "Base") {
		s = "Title"
	}
	return s
}

// IXLDiscTitle is a disc's title name for the library, or "" if it has none.
func IXLDiscTitle(path string) string {
	if strings.EqualFold(filepath.Ext(path), ".zip") {
		z, err := zip.OpenReader(path)
		if err != nil {
			return ""
		}
		defer z.Close()
		for _, f := range z.File {
			if strings.EqualFold(filepath.Base(f.Name), "title.xml") && strings.Count(f.Name, "/") <= 1 {
				if b, err := readZipFile(f); err == nil {
					if m := xmlField.FindSubmatch(b); m != nil {
						return strings.TrimSpace(string(m[1]))
					}
				}
			}
		}
		return ""
	}
	d, err := discfs.Open(path)
	if err != nil {
		return ""
	}
	defer d.Close()
	list, err := d.Files()
	if err != nil {
		return ""
	}
	for _, f := range list {
		if strings.HasSuffix(strings.ToLower(f.Path), "/fisher-price/ixl/titles/title.xml") {
			b, err := d.Read(f)
			if err == nil {
				if m := xmlField.FindSubmatch(b); m != nil {
					return spacedLike(strings.TrimSpace(string(m[1])), path)
				}
			}
		}
	}
	return ""
}

// spacedLike gives title the spaces it has in the disc file's name: the
// discs' TITLE.XML has "HandyManny" where the file is "Disney Handy Manny
// (USA)". Titles not found in the name come back unchanged.
func spacedLike(title, path string) string {
	if strings.Contains(title, " ") {
		return title
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	var squeezed []rune
	var at []int // where each letter of squeezed is in name
	for i, r := range name {
		if r != ' ' {
			squeezed = append(squeezed, unicode.ToLower(r))
			at = append(at, i)
		}
	}
	want := []rune(strings.ToLower(title))
	i := strings.Index(string(squeezed), string(want))
	if i < 0 || len(want) == 0 {
		return title
	}
	k := len([]rune(string(squeezed)[:i])) // rune index of the match
	end := at[k+len(want)-1]
	_, size := utf8.DecodeRuneInString(name[end:])
	return name[at[k] : end+size]
}

// IXLDiscOK reports whether a file looks like a CD image (or a zip with an
// iXL title).
func IXLDiscOK(path string) bool {
	if strings.EqualFold(filepath.Ext(path), ".zip") {
		return IXLDiscTitle(path) != ""
	}
	d, err := discfs.Open(path)
	if err != nil {
		return false
	}
	d.Close()
	return true
}

// ixlAddTitle puts a title on the card's files and lists it in Index.xml.
func ixlAddTitle(files map[string][]byte, t *IXLTitle) {
	ixlDropOldCopy(files, t)
	prefix := "Titles/" + t.Dir + "/"
	for p := range files {
		if strings.HasPrefix(strings.ToLower(p), strings.ToLower(prefix)) {
			delete(files, p)
		}
	}
	for p, b := range t.Files {
		files[prefix+p] = b
	}
	idx := "NAND1-2/XML/Index.xml"
	xml := string(files[idx])
	entry := "\t<Software>\n\t\t<name>" + t.Name + "</name>\n\t\t<description>" + t.Name +
		"</description>\n\t\t<directory>" + t.Dir + "</directory>\n\t\t<nand>false</nand>\n\t</Software>\n"
	if !ixlListed([]byte(xml), t.Dir) {
		if i := strings.LastIndex(xml, "</Contents>"); i >= 0 {
			xml = xml[:i] + entry + xml[i:]
			files[idx] = []byte(xml)
		}
	}
}

// ixlDropOldCopy takes off the card a copy of the same title that an
// earlier Hopper put in another folder (one with a space in its name,
// whose games would not start), so the title is not listed twice.
func ixlDropOldCopy(files map[string][]byte, t *IXLTitle) {
	idx := "NAND1-2/XML/Index.xml"
	xml := string(files[idx])
	block := regexp.MustCompile(`(?s)\t?<Software>.*?</Software>\n?`)
	clean := xmlComment.ReplaceAllString(xml, "")
	for _, m := range block.FindAllString(clean, -1) {
		name := xmlField.FindStringSubmatch(m)
		dir := regexp.MustCompile(`<directory>([^<]*)</directory>`).FindStringSubmatch(m)
		if name == nil || dir == nil || strings.TrimSpace(name[1]) != t.Name || dir[1] == t.Dir || strings.EqualFold(dir[1], "Base") {
			continue
		}
		xml = strings.Replace(xml, m, "", 1)
		old := strings.ToLower("Titles/" + dir[1] + "/")
		for p := range files {
			if strings.HasPrefix(strings.ToLower(p), old) {
				delete(files, p)
			}
		}
	}
	files[idx] = []byte(xml)
}

const ixlIndex = "NAND1-2/XML/Index.xml"

var ixlSoftware = regexp.MustCompile(`(?s)\t?<Software>.*?</Software>\n?`)

// ixlTitleNext moves the title in folder dir to just after the built-in
// Fisher-Price title (folder Base) in an Index.xml's list. The iXL's menu
// always opens on the built-in title, and its up arrow goes to the next one
// in the list, so one tap reaches a title started from Hopper. The list is
// returned unchanged when it does not list both or already has dir next.
func ixlTitleNext(index []byte, dir string) []byte {
	xml := string(index)
	comments := xmlComment.FindAllStringIndex(xml, -1)
	inComment := func(i int) bool {
		for _, c := range comments {
			if i >= c[0] && i < c[1] {
				return true
			}
		}
		return false
	}
	var blocks [][]int
	for _, m := range ixlSoftware.FindAllStringIndex(xml, -1) {
		if !inComment(m[0]) {
			blocks = append(blocks, m)
		}
	}
	base, want := -1, -1
	for i, m := range blocks {
		switch b := xml[m[0]:m[1]]; {
		case strings.Contains(b, "<directory>Base</directory>"):
			base = i
		case strings.Contains(b, "<directory>"+dir+"</directory>"):
			want = i
		}
	}
	if base < 0 || want < 0 || want == base+1 {
		return index
	}
	t := xml[blocks[want][0]:blocks[want][1]]
	if !strings.HasSuffix(t, "\n") {
		t += "\n"
	}
	at := blocks[base][1] // just after the built-in title
	if !strings.HasSuffix(xml[blocks[base][0]:at], "\n") {
		t = "\n" + t
	}
	w := blocks[want]
	if w[0] > at {
		return []byte(xml[:at] + t + xml[at:w[0]] + xml[w[1]:])
	}
	return []byte(xml[:w[0]] + xml[w[1]:at] + t + xml[at:])
}

// ixlNextTitle reports whether the card lists the title in dir right after
// the built-in one.
func ixlNextTitle(card []byte, dir string) bool {
	f, err := fatfs.Open(card)
	if err != nil {
		return false
	}
	b, err := f.ReadFile(ixlIndex)
	return err == nil && string(ixlTitleNext(b, dir)) == string(b)
}

// ixlHasTitle reports whether the card's Index.xml lists the folder dir.
func ixlHasTitle(card []byte, dir string) bool {
	f, err := fatfs.Open(card)
	if err != nil {
		return false
	}
	b, err := f.ReadFile("NAND1-2/XML/Index.xml")
	return err == nil && ixlListed(b, dir)
}

var xmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// ixlListed reports whether an Index.xml lists the folder dir. The stock
// Index.xml has titles commented out (Batman, Handy Manny, Toy Story...),
// which do not count.
func ixlListed(index []byte, dir string) bool {
	return bytes.Contains(xmlComment.ReplaceAll(index, nil), []byte("<directory>"+dir+"</directory>"))
}

// StartIXL starts an iXL from the DeviceFiles package in fwDir, keeping its
// card in storageDir. disc, if given, is a title disc whose title is put on
// the card first (once). New pictures and songs in mediaDir's Photos and
// Music folders are put on the card too (see ixlmedia.go).
func StartIXL(fwDir, storageDir, disc, mediaDir string) (*Session, error) {
	pkg, err := IXLFirmware(fwDir)
	if err != nil {
		return nil, err
	}
	var title *IXLTitle
	if disc != "" {
		if title, err = ReadIXLDisc(disc); err != nil {
			return nil, err
		}
	}
	kernel, err := os.ReadFile(filepath.Join(pkg, "InitFirmware", "Conprog.bin"))
	if err != nil {
		return nil, err
	}
	livePath := filepath.Join(storageDir, "card.bin")
	basePath := filepath.Join(storageDir, "base.bin")
	img, err := os.ReadFile(livePath)
	fresh := err != nil
	if fresh {
		files := map[string][]byte{}
		if err := readTree(filepath.Join(pkg, "InitNand1"), "NAND1-1/", files); err != nil {
			return nil, err
		}
		if err := readTree(filepath.Join(pkg, "InitNand2"), "NAND1-2/", files); err != nil {
			return nil, err
		}
		up := "NAND1-2/XML/userProfiles.xml"
		if x := string(files[up]); x != "" && !strings.Contains(x, "<Profile1>") {
			if i := strings.LastIndex(x, "</Contents>"); i >= 0 {
				files[up] = []byte(x[:i] + ixlFirstProfile + x[i:])
			}
		}
		if title != nil {
			ixlAddTitle(files, title)
			files[ixlIndex] = ixlTitleNext(files[ixlIndex], title.Dir)
		}
		ixlAddMedia(files, mediaDir)
		if img, err = ixlBuildCard(files); err != nil {
			return nil, err
		}
	} else if newTitle, repair, reorder := title != nil && !ixlHasTitle(img, title.Dir), ixlFirmwareID(pkg) != ixlCardFirmware(storageDir), title != nil && !ixlNextTitle(img, title.Dir); newTitle || repair || reorder || ixlMediaPending(img, mediaDir) {
		// rebuild the card with everything already on it and what is new
		f, err := fatfs.Open(img)
		if err != nil {
			return nil, err
		}
		files := f.Files()
		if repair {
			if err := ixlRepairFiles(files, pkg); err != nil {
				return nil, err
			}
		}
		if newTitle {
			ixlAddTitle(files, title)
		}
		if title != nil {
			files[ixlIndex] = ixlTitleNext(files[ixlIndex], title.Dir)
		}
		ixlAddMedia(files, mediaDir)
		if img, err = ixlBuildCard(files); err != nil {
			return nil, err
		}
		fresh = true
	}
	renamed := false
	if name := IXLChildName(storageDir); name != "" {
		renamed = ixlRename(img, name)
	}
	if renamed && !fresh {
		if err := writeSynced(livePath+".tmp", img); err != nil {
			return nil, err
		}
		if err := os.Rename(livePath+".tmp", livePath); err != nil {
			return nil, err
		}
	}
	if fresh {
		if err := os.MkdirAll(storageDir, 0o755); err != nil {
			return nil, err
		}
		for _, p := range []string{livePath, basePath} {
			if err := writeSynced(p+".tmp", img); err != nil {
				return nil, err
			}
			if err := os.Rename(p+".tmp", p); err != nil {
				return nil, err
			}
		}
	} else if _, err := os.Stat(basePath); err != nil {
		if err := writeSynced(basePath, img); err != nil {
			return nil, err
		}
	}
	os.WriteFile(filepath.Join(storageDir, ixlFirmwareFile), []byte(ixlFirmwareID(pkg)), 0o644)
	live, err := os.OpenFile(livePath, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	setIXLMode(true, img)
	m := w55va91.New()
	m.InsertSD(img)
	initrd := w55va91.Overlay(map[string]string{"etc/profile": IXLBootProfile})
	if err := m.LoadKernelInitrd(kernel, "", initrd); err != nil {
		live.Close()
		return nil, err
	}
	p := w55va91.Panel
	c := &vreaderCore{m: m, live: live, last: time.Now(), fwCard: basePath, ixl: true,
		pix: make([]byte, p.W*p.H*4), px: make([]uint32, p.W*p.H)}
	for i := 3; i < len(c.pix); i += 4 {
		c.pix[i] = 255
	}
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: p.W, nativeH: p.H}
	if title != nil {
		c.ixlPick.want = true
	}
	c.store = &s.store
	s.vr = c
	// a disc only puts its title on the card, so states do not depend on it
	go s.vreaderLoop()
	return s, nil
}

// setIXLMode switches the W55VA91 core between the V.Reader and the iXL
// (it runs one console at a time).
func setIXLMode(on bool, card []byte) {
	w55va91.IXL = on
	w55va91.TouchCalib = [7]int64{}
	if !on {
		w55va91.Panel = w55va91.VReaderPanel
		return
	}
	w55va91.Panel = w55va91.IXLPanel
	if f, err := fatfs.Open(card); err == nil {
		if b, err := f.ReadFile("NAND1-1/pointercal"); err == nil {
			w55va91.TouchCalib = w55va91.ParseCalib(string(b))
		}
	}
}

// IsIXL reports whether this session is an iXL.
func (s *Session) IsIXL() bool { return s.vr != nil && s.vr.ixl }

// IXLButtons are the iXL's buttons by name, with the port C pin each is on,
// as the system software answers them: pin 14 leaves a game for the menu,
// 4 and 3 step the volume up and down. Pin 5 makes the menu play a sound;
// what the button is called is not known.
var IXLButtons = map[string]int{"home": w55va91.IXLKey14, "volup": w55va91.IXLKey4, "voldown": w55va91.IXLKey3, "pin5": w55va91.IXLKey5}

// IXLButton presses or releases an iXL button named as in IXLButtons.
func (s *Session) IXLButton(name string, down bool) {
	pin, ok := IXLButtons[name]
	if !s.IsIXL() || !ok {
		return
	}
	s.mu.Lock()
	s.vr.touched = true
	s.vr.m.IXLButton(pin, down)
	s.mu.Unlock()
}

// IXLTitles lists the titles on the iXL's card in storageDir.
func IXLTitles(storageDir string) []string {
	img, err := os.ReadFile(filepath.Join(storageDir, "card.bin"))
	if err != nil {
		return nil
	}
	f, err := fatfs.Open(img)
	if err != nil {
		return nil
	}
	b, _ := f.ReadFile("NAND1-2/XML/Index.xml")
	b = xmlComment.ReplaceAll(b, nil)
	var out []string
	for _, m := range regexp.MustCompile(`(?s)<Software>.*?<name>([^<]*)</name>`).FindAllSubmatch(b, -1) {
		out = append(out, string(m[1]))
	}
	sort.Strings(out)
	return out
}

// ixlBaseID names the card a state is a difference from: states saved
// before a title was added cannot be loaded on the new card.
func ixlBaseID(path string) string {
	fi, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d-%d", fi.Size(), fi.ModTime().Unix())
}

// ixlFirmwareFile, in the iXL's storage folder, names the firmware its card
// was last built or checked against.
const ixlFirmwareFile = "firmware.id"

// ixlFirmwareID sums up a DeviceFiles package: the kernel's size and every
// file of InitNand1 and InitNand2 by path and size.
func ixlFirmwareID(pkg string) string {
	h := fnv.New64a()
	if fi, err := os.Stat(filepath.Join(pkg, "InitFirmware", "Conprog.bin")); err == nil {
		fmt.Fprintf(h, "kernel %d\n", fi.Size())
	}
	for _, d := range []string{"InitNand1", "InitNand2"} {
		root := filepath.Join(pkg, d)
		filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
			if err != nil || fi.IsDir() || strings.EqualFold(fi.Name(), "Thumbs.db") {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			fmt.Fprintf(h, "%s/%s %d\n", d, strings.ToLower(filepath.ToSlash(rel)), fi.Size())
			return nil
		})
	}
	return fmt.Sprintf("%016x", h.Sum64())
}

// ixlCardFirmware is the firmware the card in storageDir was last built or
// checked against ("" for a card from before Hopper kept track).
func ixlCardFirmware(storageDir string) string {
	b, _ := os.ReadFile(filepath.Join(storageDir, ixlFirmwareFile))
	return strings.TrimSpace(string(b))
}

// ixlRepairFiles brings a card's files up to the firmware package: any file
// of the package the card lacks is put back (a card built from an
// incomplete copy makes the iXL say a file is damaged), and the system
// programs on NAND1-1 are replaced by the package's (except the touch
// calibration). The child's data (titles, profiles, pictures, songs and
// the lists of them) is kept.
func ixlRepairFiles(files map[string][]byte, pkg string) error {
	fw := map[string][]byte{}
	if err := readTree(filepath.Join(pkg, "InitNand1"), "NAND1-1/", fw); err != nil {
		return err
	}
	if err := readTree(filepath.Join(pkg, "InitNand2"), "NAND1-2/", fw); err != nil {
		return err
	}
	have := map[string]string{}
	for p := range files {
		have[strings.ToLower(p)] = p
	}
	for p, b := range fw {
		cur, ok := have[strings.ToLower(p)]
		switch {
		case !ok:
			files[p] = b
		case strings.HasPrefix(p, "NAND1-1/") && !strings.EqualFold(p, "NAND1-1/pointercal") && !bytes.Equal(files[cur], b):
			files[cur] = b
		}
	}
	return nil
}
