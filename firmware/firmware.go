// Package firmware imports LeapFrog firmware files the user supplies.
package firmware

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"leapemu/guest"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Set is an imported firmware: a kernel image and the root filesystem archive.
type Set struct {
	Kernel []byte // u-boot uImage
	RootFS []byte // rootfs.tar.gz
	Bulk   []byte // bulk-content.tar.gz: factory contents of /LF/Bulk (optional)
}

// LoadDir loads kernel.uImage and rootfs.tar.gz from a folder.
func LoadDir(dir string) (*Set, error) {
	k, err := os.ReadFile(filepath.Join(dir, "kernel.uImage"))
	if err != nil {
		return nil, fmt.Errorf("kernel.uImage is missing from %s", dir)
	}
	r, err := os.ReadFile(filepath.Join(dir, "rootfs.tar.gz"))
	if err != nil {
		return nil, fmt.Errorf("rootfs.tar.gz is missing from %s", dir)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "bulk-content.tar.gz"))
	return &Set{Kernel: k, RootFS: r, Bulk: b}, nil
}

// ImportZip copies kernel.uImage and rootfs.tar.gz out of a firmware zip into dir.
func ImportZip(zipPath, dir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	found := 0
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, f := range zr.File {
		base := path.Base(f.Name)
		if base != "kernel.uImage" && base != "rootfs.tar.gz" && base != "bulk-content.tar.gz" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		if err := writeFileAtomic(filepath.Join(dir, base), data); err != nil {
			return err
		}
		if base != "bulk-content.tar.gz" {
			found++
		}
	}
	if found < 2 {
		return errors.New("the zip does not contain both kernel.uImage and rootfs.tar.gz")
	}
	return nil
}

// BuildInitramfs converts the root filesystem archive into a "newc" cpio
// archive the kernel can boot from RAM. Nothing in the firmware is modified;
// three device nodes and /init are added so the stock init can start.
func BuildInitramfs(rootfsTarGz []byte) ([]byte, error) {
	return buildInitramfs(rootfsTarGz, nil, nil)
}

// BuildContentInitramfs makes a small installer system (shell, libraries and
// flash tools from the firmware) plus one piece of factory content under /bulk.
func BuildContentInitramfs(rootfsTarGz, contentTar []byte) ([]byte, error) {
	keep := func(name string) bool {
		for _, p := range []string{"bin", "sbin", "lib", "etc", "usr", "usr/sbin", "dev", "proc", "sys", "tmp", "mnt", "var"} {
			if name == p {
				return true
			}
		}
		for _, p := range []string{"bin/", "sbin/", "lib/", "etc/", "usr/sbin/"} {
			if strings.HasPrefix(name, p) {
				return true
			}
		}
		return false
	}
	return buildInitramfs(rootfsTarGz, keep, contentTar)
}

func buildInitramfs(rootfsTarGz []byte, keep func(string) bool, contentTar []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(rootfsTarGz))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(zr)
	var out bytes.Buffer
	out.Grow(96 << 20)
	ino := uint32(300)
	emit := func(name string, mode uint32, uid, gid int, mtime int64, data []byte, maj, min uint32) {
		ino++
		fmt.Fprintf(&out, "070701%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X",
			ino, mode, uid, gid, 1, uint32(mtime), len(data), 0, 0, maj, min, len(name)+1, 0)
		out.WriteString(name)
		out.WriteByte(0)
		for out.Len()%4 != 0 {
			out.WriteByte(0)
		}
		out.Write(data)
		for out.Len()%4 != 0 {
			out.WriteByte(0)
		}
	}
	seen := map[string]bool{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		name := strings.TrimPrefix(path.Clean(h.Name), "rootfs")
		name = strings.TrimPrefix(name, "/")
		if name == "" || name == "." {
			continue
		}
		if keep != nil && !keep(name) {
			continue
		}
		seen[name] = true
		perm := uint32(h.Mode) & 0o7777
		switch h.Typeflag {
		case tar.TypeDir:
			emit(name, 0o040000|perm, h.Uid, h.Gid, h.ModTime.Unix(), nil, 0, 0)
		case tar.TypeSymlink:
			emit(name, 0o120000|0o777, h.Uid, h.Gid, h.ModTime.Unix(), []byte(h.Linkname), 0, 0)
		case tar.TypeReg:
			data, err := io.ReadAll(tr)
			if err != nil {
				return nil, err
			}
			if r, ok := guest.Files[name]; ok {
				data = r
			}
			emit(name, 0o100000|perm, h.Uid, h.Gid, h.ModTime.Unix(), data, 0, 0)
		case tar.TypeChar:
			emit(name, 0o020000|perm, h.Uid, h.Gid, h.ModTime.Unix(), nil, uint32(h.Devmajor), uint32(h.Devminor))
		case tar.TypeBlock:
			emit(name, 0o060000|perm, h.Uid, h.Gid, h.ModTime.Unix(), nil, uint32(h.Devmajor), uint32(h.Devminor))
		}
	}
	if !seen["dev"] {
		emit("dev", 0o040755, 0, 0, 0, nil, 0, 0)
	}
	if contentTar != nil {
		emit("bulk", 0o040755, 0, 0, 0, nil, 0, 0)
		made := map[string]bool{}
		cr := tar.NewReader(bytes.NewReader(contentTar))
		for {
			h, err := cr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			name := path.Clean(h.Name)
			// parent directories first
			dirs := strings.Split(path.Dir(name), "/")
			for i := range dirs {
				d := strings.Join(dirs[:i+1], "/")
				if d != "." && !made[d] {
					made[d] = true
					emit("bulk/"+d, 0o040755, 0, 0, h.ModTime.Unix(), nil, 0, 0)
				}
			}
			data, err := io.ReadAll(cr)
			if err != nil {
				return nil, err
			}
			emit("bulk/"+name, 0o100000|uint32(h.Mode)&0o777, 0, 0, h.ModTime.Unix(), data, 0, 0)
		}
	}
	// device nodes the stock init needs, unless the archive has them
	for _, d := range []struct {
		name         string
		mode         uint32
		major, minor uint32
	}{{"dev/console", 0o020600, 5, 1}, {"dev/null", 0o020666, 1, 3}, {"dev/ttyS0", 0o020600, 4, 64}} {
		if !seen[d.name] {
			emit(d.name, d.mode, 0, 0, 0, nil, d.major, d.minor)
		}
	}
	if !seen["init"] {
		emit("init", 0o120777, 0, 0, 0, []byte("sbin/init"), 0, 0)
	}
	emit("TRAILER!!!", 0, 0, 0, 0, nil, 0, 0)
	for out.Len()%512 != 0 {
		out.WriteByte(0)
	}
	return out.Bytes(), nil
}

// SplitBulk cuts the content archive into self-contained tar pieces of at
// most maxBytes each, so one piece at a time fits in the installer's memory.
func SplitBulk(tarGz []byte, maxBytes int) ([][]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(tarGz))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(zr)
	var parts [][]byte
	var buf *bytes.Buffer
	var tw *tar.Writer
	finish := func() {
		if tw != nil {
			tw.Close()
			parts = append(parts, buf.Bytes())
			tw = nil
		}
	}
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
		if tw != nil && buf.Len()+int(h.Size)+2048 > maxBytes {
			finish()
		}
		if tw == nil {
			buf = &bytes.Buffer{}
			buf.Grow(maxBytes)
			tw = tar.NewWriter(buf)
		}
		hh := &tar.Header{Name: h.Name, Mode: h.Mode, Size: h.Size, ModTime: h.ModTime, Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hh); err != nil {
			return nil, err
		}
		if _, err := io.Copy(tw, tr); err != nil {
			return nil, err
		}
	}
	finish()
	return parts, nil
}
