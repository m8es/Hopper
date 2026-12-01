// Command fwscan looks through an archive (.tar, .tar.gz, .tgz, .zip, nested
// ones too) or a folder for console firmware: kernel images, file-system
// images, boot loaders, flash dumps and update packages. It reads only; it
// extracts nothing.
//
//	fwscan [-all] [-find word,word] archive-or-folder...
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type hit struct {
	path string
	size int64
	kind string
	note string
	rank int // 3 firmware image, 2 likely, 1 tool or hint
}

var (
	hits      []hit
	words     []string
	showAll   = flag.Bool("all", false, "also list every file over 1 MB")
	nFiles    int
	nBytes    int64
	nFixtures int
	rootfs    = map[string]int{} // folders named rootfs, and the files in them
)

func main() {
	find := flag.String("find", "innotab,vtech,InnoTab 3S,IT3S,IT3", "comma-separated words to look for inside binary files")
	flag.Parse()
	for _, w := range strings.Split(*find, ",") {
		if w = strings.TrimSpace(w); w != "" {
			words = append(words, w)
		}
	}
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: fwscan [-all] [-find words] archive-or-folder...")
		os.Exit(2)
	}
	for _, p := range flag.Args() {
		fi, err := os.Stat(p)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		if fi.IsDir() {
			filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				f, err := os.Open(q)
				if err != nil {
					return nil
				}
				st, _ := f.Stat()
				file(q, st.Size(), f, 0)
				f.Close()
				return nil
			})
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		file(p, fi.Size(), f, 0)
		f.Close()
	}
	report()
}

// file looks at one file (or archive member) of the given size.
func file(name string, size int64, r io.Reader, depth int) {
	nFiles++
	nBytes += size
	low := strings.ToLower(name)
	// Read the start; keep the whole file only when it is worth a closer look.
	keep := size <= 64<<20 && (size >= 256<<10 || isArchiveName(low))
	var data []byte
	if keep {
		data, _ = io.ReadAll(io.LimitReader(r, size))
	} else {
		data = make([]byte, 64<<10)
		n, _ := io.ReadFull(r, data)
		data = data[:n]
		if depth < 4 && isArchive(low, data) && !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
			// too big to hold: read it as it comes
			nFiles--
			stream(name, io.MultiReader(bytes.NewReader(data), r), depth+1)
			return
		}
		io.Copy(io.Discard, r)
	}
	if depth < 4 && isArchive(low, data) {
		nFiles--
		archive(name, data, depth+1)
		return
	}
	sniff(name, size, data, keep)
}

func isArchiveName(low string) bool {
	for _, e := range []string{".tar", ".tar.gz", ".tgz", ".zip", ".gz"} {
		if strings.HasSuffix(low, e) {
			return true
		}
	}
	return false
}

func isArchive(low string, b []byte) bool {
	return len(b) > 2 && (b[0] == 0x1f && b[1] == 0x8b || bytes.HasPrefix(b, []byte("PK\x03\x04")) ||
		len(b) > 262 && string(b[257:262]) == "ustar")
}

// archive walks the members of a tar, gzip or zip held in data. A top-level
// archive too big for memory is streamed instead (see stream).
func archive(name string, data []byte, depth int) {
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return
		}
		for _, f := range z.File {
			if f.FileInfo().IsDir() {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			file(name+"!"+f.Name, int64(f.UncompressedSize64), rc, depth)
			rc.Close()
		}
		return
	}
	stream(name, bytes.NewReader(data), depth)
}

func stream(name string, r io.Reader, depth int) {
	br := newPeek(r)
	head, _ := br.peek(512)
	if len(head) > 2 && head[0] == 0x1f && head[1] == 0x8b {
		zr, err := gzip.NewReader(br)
		if err != nil {
			return
		}
		defer zr.Close()
		inner := newPeek(zr)
		h, _ := inner.peek(512)
		if len(h) > 262 && string(h[257:262]) == "ustar" {
			tarWalk(name, inner, depth)
			return
		}
		// a single compressed file
		file(strings.TrimSuffix(name, ".gz")+"(gunzipped)", 1<<62, inner, depth)
		return
	}
	tarWalk(name, br, depth)
}

func tarWalk(name string, r io.Reader, depth int) {
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err != nil {
			return
		}
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeRegA {
			continue
		}
		file(name+"!"+h.Name, h.Size, tr, depth)
	}
}

// sniff decides what a file is from its first bytes and its name.
func sniff(name string, size int64, b []byte, whole bool) {
	low := strings.ToLower(name)
	base := low[strings.LastIndexAny(low, "/!")+1:]
	fixture := strings.Contains(low, "/tests/") || strings.Contains(low, "/test/") || strings.Contains(low, "/testdata/")
	add := func(rank int, kind, note string) {
		if fixture && rank >= 2 {
			nFixtures++ // an open-source project's own test data, not a console's
			return
		}
		hits = append(hits, hit{name, size, kind, note, rank})
	}
	for _, d := range []string{"/rootfs/", "/system/"} {
		if i := strings.Index(name, d); i >= 0 { // as written: source folders say System
			rootfs[name[:i+len(d)-1]]++
		}
	}
	be32 := func(o int) uint32 {
		if len(b) < o+4 {
			return 0
		}
		return binary.BigEndian.Uint32(b[o:])
	}
	le32 := func(o int) uint32 {
		if len(b) < o+4 {
			return 0
		}
		return binary.LittleEndian.Uint32(b[o:])
	}
	switch {
	case be32(0) == 0x27051956:
		img := strings.TrimRight(string(b[32:64]), "\x00")
		add(3, "U-Boot image (uImage)", fmt.Sprintf("name %q, %d bytes of data, arch %d, type %d", img, be32(12), b[29], b[30]))
		return
	case le32(0x24) == 0x016f2818:
		add(3, "Linux kernel (zImage)", "")
		return
	case bytes.HasPrefix(b, []byte("hsqs")) || bytes.HasPrefix(b, []byte("sqsh")):
		add(3, "SquashFS file system image", "")
		return
	case le32(0) == 0x28cd3d45 || be32(0) == 0x28cd3d45:
		add(3, "CramFS file system image", "")
		return
	case bytes.HasPrefix(b, []byte("UBI#")):
		add(3, "UBI flash image", "")
		return
	case le32(0) == 0x06101831:
		add(3, "UBIFS image", "")
		return
	case len(b) > 2 && (b[0] == 0x85 && b[1] == 0x19 || b[0] == 0x19 && b[1] == 0x85):
		add(3, "JFFS2 file system image", "")
		return
	case len(b) > 0x43a && b[0x438] == 0x53 && b[0x439] == 0xef:
		add(3, "ext2/3/4 file system image", "")
		return
	case bytes.HasPrefix(b, []byte("ANDROID!")):
		add(3, "Android boot image", "")
		return
	case len(b) >= 512 && b[510] == 0x55 && b[511] == 0xaa && (bytes.Contains(b[:512], []byte("FAT")) || bytes.Contains(b[:512], []byte("MSDOS"))):
		add(3, "FAT disk or card image", "")
		return
	case bytes.HasPrefix(b, []byte("\x7fELF")):
		if strings.Contains(base, "vmlinux") || bytes.Contains(b, []byte("Linux version")) {
			add(3, "Linux kernel (ELF)", "")
			return
		}
	}
	textish := len(b) > 0 && bytes.IndexByte(b[:min(len(b), 4096)], 0) < 0
	nameHint := ""
	for _, k := range []string{"uimage", "zimage", "vmlinux", "rootfs", "u-boot", "uboot", "bootloader", "firmware", "upgrade", "update", "nand", "flash", "rom", ".img", ".ubi", ".pkg", ".lfp", ".bin", "pack"} {
		if strings.Contains(base, k) {
			nameHint = k
			break
		}
	}
	found := []string{}
	if whole && !textish {
		for _, w := range words {
			if bytes.Contains(bytes.ToLower(b), bytes.ToLower([]byte(w))) {
				found = append(found, w)
			}
		}
	}
	isCode := strings.HasSuffix(base, ".c") || strings.HasSuffix(base, ".h") || strings.HasSuffix(base, ".a") || strings.HasSuffix(base, ".o") || strings.HasSuffix(base, ".so") || strings.Contains(base, ".so.")
	switch {
	case nameHint != "" && !textish && !isCode && size >= 64<<10:
		note := "name suggests " + nameHint
		if len(found) > 0 {
			note += "; contains " + strings.Join(found, ", ")
		}
		add(2, "binary with a firmware-like name", note)
	case strings.HasSuffix(base, ".exe") || !textish && !isCode && (strings.Contains(base, "packtool") || strings.Contains(base, "packer") || strings.Contains(base, "upgradebin") || strings.HasSuffix(base, "_pack.x")):
		add(1, "tool", "")
	case len(found) > 0 && size >= 1<<20 && !isCode:
		add(1, "large binary", "contains "+strings.Join(found, ", "))
	case *showAll && size >= 1<<20:
		add(0, "large file", "")
	}
}

func report() {
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].rank > hits[j].rank })
	fmt.Printf("Looked at %d files, %.1f MB.\n\n", nFiles, float64(nBytes)/(1<<20))
	titles := map[int]string{3: "Firmware-type images (kernels, file systems, flash or card images)", 2: "Binaries with firmware-like names", 1: "Tools and other hints", 0: "Other large files"}
	last := -1
	for i := 0; i < len(hits); {
		h := hits[i]
		if h.rank != last {
			fmt.Printf("== %s\n", titles[h.rank])
			last = h.rank
		}
		// many alike in one folder: one line for them all
		dir := h.path[:strings.LastIndexAny(h.path, "/!")+1]
		j := i + 1
		for j < len(hits) && hits[j].rank == h.rank && hits[j].kind == h.kind && strings.HasPrefix(hits[j].path, dir) && !strings.ContainsAny(hits[j].path[len(dir):], "/!") {
			j++
		}
		if j-i > 4 {
			fmt.Printf("  %d files in %s\n            %s (e.g. %s)\n", j-i, dir, h.kind, h.path[len(dir):])
			i = j
			continue
		}
		sz := fmt.Sprintf("%.1f MB", float64(h.size)/(1<<20))
		if h.size >= 1<<60 {
			sz = "?"
		}
		fmt.Printf("  %-9s %s\n            %s", sz, h.path, h.kind)
		if h.note != "" {
			fmt.Printf(" (%s)", h.note)
		}
		fmt.Println()
		i++
	}
	if nFixtures > 0 {
		fmt.Printf("\n(%d file-system images in open-source projects' test folders were left out.)\n", nFixtures)
	}
	dirs := make([]string, 0, len(rootfs))
	for d := range rootfs {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	for _, d := range dirs {
		n := rootfs[d]
		fmt.Printf("\nA root or system file system folder: %s (%d files)\n", d, n)
	}

	// What a complete firmware needs, and whether each part was seen.
	has := func(f func(h hit) bool) string {
		for _, h := range hits {
			if f(h) {
				return "found: " + h.path[strings.LastIndex(h.path, "!")+1:]
			}
		}
		return "not found"
	}
	base := func(h hit) string { return strings.ToLower(h.path[strings.LastIndexAny(h.path, "/!")+1:]) }
	fmt.Println("\nWhat a complete firmware would need:")
	fmt.Println("  boot loader:          ", has(func(h hit) bool { return strings.Contains(base(h), "boot") && h.rank >= 2 }))
	fmt.Println("  kernel:               ", has(func(h hit) bool { return strings.Contains(h.kind, "kernel") || strings.Contains(h.kind, "uImage") }))
	fmt.Println("  system file system:   ", has(func(h hit) bool {
		return h.rank == 3 && !strings.Contains(h.kind, "kernel") && !strings.Contains(h.kind, "uImage") && h.size >= 8<<20
	}))
	fmt.Println("  whole flash/NAND dump:", has(func(h hit) bool { return h.size >= 64<<20 && h.size < 1<<60 && h.rank >= 2 }))
}

// peekReader lets the first bytes of a stream be looked at before it is read.
type peekReader struct {
	r   io.Reader
	buf []byte
}

func newPeek(r io.Reader) *peekReader { return &peekReader{r: r} }

func (p *peekReader) peek(n int) ([]byte, error) {
	for len(p.buf) < n {
		b := make([]byte, n-len(p.buf))
		k, err := p.r.Read(b)
		p.buf = append(p.buf, b[:k]...)
		if err != nil {
			return p.buf, err
		}
	}
	return p.buf[:n], nil
}

func (p *peekReader) Read(b []byte) (int, error) {
	if len(p.buf) > 0 {
		n := copy(b, p.buf)
		p.buf = p.buf[n:]
		return n, nil
	}
	return p.r.Read(b)
}
