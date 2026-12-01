package firmware

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Building the tablet's built-in content (/LF/Bulk: the built-in apps,
// language pack, themes) from LeapFrog Connect's cached packages.
//
// The system image lists every factory file of /LF/Bulk with its checksum
// (erootfs.md5). Each package is placed where its files belong: by the
// checksum of its meta.inf when the factory image has that exact package,
// otherwise by matching file checksums, otherwise (a newer version of a
// package the factory image has) by its PackageID.

type pkgFile struct {
	name string
	data []byte
	sum  string
}

// PackageFiles lists the LeapFrog packages in a folder (.lfp and .lf2; the
// .lf3 format is not readable), checking each against the SHA-1 in its
// cache name when it has one. Damaged files are returned in bad.
func PackageFiles(dir string) (good, bad []string, err error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	for _, e := range ents {
		n := e.Name()
		ext := strings.ToLower(filepath.Ext(n))
		if e.IsDir() {
			// LeapFrog Connect unpacks some packages into a folder
			if _, err := os.Stat(filepath.Join(dir, n, "meta.inf")); err == nil {
				good = append(good, filepath.Join(dir, n))
			}
			continue
		}
		if ext != ".lfp" && ext != ".lf2" {
			continue
		}
		p := filepath.Join(dir, n)
		if ok, checked := verifyCacheName(p); checked && !ok {
			bad = append(bad, p)
			continue
		}
		good = append(good, p)
	}
	sort.Strings(good)
	return good, bad, nil
}

var cacheName = regexp.MustCompile(`^[0-9a-f]{32}_([0-9a-f]{40})\.lf[p23]$`)

// verifyCacheName checks a file named <md5>_<sha1>.lf? against its SHA-1.
func verifyCacheName(p string) (ok, checked bool) {
	m := cacheName.FindStringSubmatch(strings.ToLower(filepath.Base(p)))
	if m == nil {
		return true, false
	}
	f, err := os.Open(p)
	if err != nil {
		return false, true
	}
	defer f.Close()
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return false, true
	}
	return hex.EncodeToString(h.Sum(nil)) == m[1], true
}

func readPackage(p string) ([]pkgFile, error) {
	var out []pkgFile
	add := func(name string, data []byte) {
		s := md5.Sum(data)
		out = append(out, pkgFile{name, data, hex.EncodeToString(s[:])})
	}
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		err := filepath.WalkDir(p, func(f string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(p, f)
			add(filepath.ToSlash(rel), b)
			return nil
		})
		return out, err
	}
	if strings.EqualFold(filepath.Ext(p), ".lfp") {
		zr, err := zip.OpenReader(p)
		if err != nil {
			return nil, err
		}
		defer zr.Close()
		for _, f := range zr.File {
			if strings.HasSuffix(f.Name, "/") {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			b, err := io.ReadAll(io.LimitReader(rc, 512<<20))
			rc.Close()
			if err != nil {
				return nil, err
			}
			add(f.Name, b)
		}
		return out, nil
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var r io.Reader = bufio.NewReader(f)
	head, _ := r.(*bufio.Reader).Peek(3)
	switch {
	case bytes.HasPrefix(head, []byte("BZh")):
		r = bzip2.NewReader(r)
	case bytes.HasPrefix(head, []byte{0x1f, 0x8b}):
		gz, err := gzip.NewReader(r)
		if err != nil {
			return nil, err
		}
		r = gz
	}
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(tr, 512<<20))
		if err != nil {
			return nil, err
		}
		add(strings.TrimPrefix(h.Name, "./"), b)
	}
	return out, nil
}

// BulkReport says how complete the built content is.
type BulkReport struct {
	Packages, Used, Skipped   int
	Needed, Exact, Substitute int
}

func (r BulkReport) String() string {
	return fmt.Sprintf("%d of %d factory files found exactly, %d from other versions, from %d of %d packages",
		r.Exact, r.Needed, r.Substitute, r.Used, r.Packages)
}

// BuildBulk builds bulk-content.tar.gz from packages, guided by the system
// image's erootfs.md5.
func BuildBulk(pkgs []string, erootfsMD5 []byte, progress func(done, total int)) ([]byte, BulkReport, error) {
	need := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(erootfsMD5))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.HasPrefix(f[1], "./LF/Bulk/") {
			need[strings.TrimPrefix(f[1], "./LF/Bulk/")] = f[0]
		}
	}
	if len(need) == 0 {
		return nil, BulkReport{}, errors.New("the system image lists no built-in content")
	}
	byMD5 := map[string][]string{}
	byMeta := map[string]string{}
	for p, m := range need {
		byMD5[m] = append(byMD5[m], p)
		if path.Base(p) == "meta.inf" {
			byMeta[m] = path.Dir(p)
		}
	}
	rep := BulkReport{Packages: len(pkgs), Needed: len(need)}
	have, sub := map[string]bool{}, map[string]bool{}
	var raw bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&raw, gzip.BestSpeed)
	tw := tar.NewWriter(gz)
	when := time.Unix(1375000000, 0)
	put := func(p string, data []byte) error {
		mode := int64(0o644)
		if strings.HasSuffix(p, ".so") || !strings.Contains(path.Base(p), ".") {
			mode = 0o755
		}
		if err := tw.WriteHeader(&tar.Header{Name: p, Size: int64(len(data)), Mode: mode, ModTime: when, Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	}
	// place adds file f as factory path p, if the factory image wants it.
	place := func(p string, f pkgFile) (bool, error) {
		want, ok := need[p]
		switch {
		case !ok || have[p]:
			return false, nil
		case want == f.sum:
			have[p] = true
			rep.Exact++
			if sub[p] {
				rep.Substitute--
			}
		case sub[p]:
			return false, nil
		default:
			sub[p] = true
			rep.Substitute++
		}
		return true, put(p, f.data)
	}
	for i, pkg := range pkgs {
		if progress != nil {
			progress(i, len(pkgs))
		}
		files, err := readPackage(pkg)
		if err != nil {
			rep.Skipped++
			continue
		}
		used := false
		// 1. the factory image has this exact package
		target, strip := "", ""
		for _, f := range files {
			if path.Base(f.name) == "meta.inf" {
				if d, ok := byMeta[f.sum]; ok {
					target, strip = d, cleanDir(path.Dir(f.name))
				}
				break
			}
		}
		// 2. otherwise, where its files' checksums say it goes
		if target == "" {
			votes := map[[2]string]int{}
			for _, f := range files {
				for _, p := range byMD5[f.sum] {
					if path.Base(p) != path.Base(f.name) {
						continue
					}
					k := 0 // shared ending of the two paths
					for k < len(p) && k < len(f.name) && p[len(p)-1-k] == f.name[len(f.name)-1-k] {
						k++
					}
					votes[[2]string{strings.TrimSuffix(p[:len(p)-k], "/"), strings.TrimSuffix(f.name[:len(f.name)-k], "/")}]++
				}
			}
			best := 0
			for k, v := range votes {
				if v > best || v == best && k[0] < target {
					best, target, strip = v, k[0], k[1]
				}
			}
		}
		if target != "" || strip != "" {
			for _, f := range files {
				if strip != "" && !strings.HasPrefix(f.name, strip+"/") {
					continue
				}
				rel := strings.TrimPrefix(strings.TrimPrefix(f.name, strip), "/")
				p := rel
				if target != "" {
					p = target + "/" + rel
				}
				ok, err := place(p, f)
				if err != nil {
					return nil, rep, err
				}
				used = used || ok
			}
		} else {
			// 3. a different version of a package the factory image has
			pid, dir := packageID(files)
			tdir := ""
			if pid != "" {
				for _, top := range []string{"Downloads", "ProgramFiles"} {
					for p := range need {
						if strings.HasPrefix(p, top+"/"+pid+"/") {
							tdir = top + "/" + pid
						}
					}
				}
			}
			if tdir != "" {
				for _, f := range files {
					rel := strings.TrimPrefix(strings.TrimPrefix(f.name, dir), "/")
					ok, err := place(tdir+"/"+rel, f)
					if err != nil {
						return nil, rep, err
					}
					used = used || ok
				}
			}
		}
		if used {
			rep.Used++
		}
	}
	if progress != nil {
		progress(len(pkgs), len(pkgs))
	}
	if err := tw.Close(); err != nil {
		return nil, rep, err
	}
	gz.Close()
	if rep.Exact+rep.Substitute == 0 {
		return nil, rep, errors.New("none of the packages belong to the tablet's built-in content")
	}
	return raw.Bytes(), rep, nil
}

var packageIDRe = regexp.MustCompile(`PackageID\s*=\s*"?([^"\r\n]+)`)

func packageID(files []pkgFile) (id, dir string) {
	for _, f := range files {
		if path.Base(f.name) == "meta.inf" {
			if m := packageIDRe.FindSubmatch(f.data); m != nil {
				return strings.TrimSpace(string(m[1])), cleanDir(path.Dir(f.name))
			}
		}
	}
	return "", ""
}

func cleanDir(d string) string {
	if d == "." || d == "/" {
		return ""
	}
	return d
}
