package firmware

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// LeapFrog Connect, LeapFrog's own program for the tablet, downloads the
// tablet's system software as packages and keeps them in a cache folder:
// files named <md5>_<sha1>.lfp (zip archives), .lf2 and .lf3. The
// "Firmware-Base" package holds the kernel (kernel.bin) and the system image
// (an UBI image, *erootfs.ubi). Hopper builds its firmware folder from them.

// IsFirmwareBase reports whether a package file is LeapFrog's Firmware-Base.
func IsFirmwareBase(pkg string) bool {
	zr, err := zip.OpenReader(pkg)
	if err != nil {
		return false
	}
	defer zr.Close()
	k, r := false, false
	for _, f := range zr.File {
		b := path.Base(f.Name)
		k = k || strings.HasSuffix(b, "kernel.bin")
		r = r || strings.HasSuffix(b, "erootfs.ubi")
	}
	return k && r
}

// ImportFirmwareBase builds kernel.uImage and rootfs.tar.gz in dir from a
// Firmware-Base package. progress, if set, is told what is happening.
func ImportFirmwareBase(pkg, dir string, progress func(string)) error {
	say := func(s string) {
		if progress != nil {
			progress(s)
		}
	}
	zr, err := zip.OpenReader(pkg)
	if err != nil {
		return fmt.Errorf("%s is not a LeapFrog package: %v", filepath.Base(pkg), err)
	}
	defer zr.Close()
	var kernel, image []byte
	for _, f := range zr.File {
		b := path.Base(f.Name)
		if !strings.HasSuffix(b, "kernel.bin") && !strings.HasSuffix(b, "erootfs.ubi") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(rc, 256<<20))
		rc.Close()
		if err != nil {
			return err
		}
		if strings.HasSuffix(b, "kernel.bin") {
			kernel = data
		} else {
			image = data
		}
	}
	if kernel == nil || image == nil {
		return errors.New("this package is not LeapFrog's Firmware-Base (no kernel or system image in it)")
	}
	if len(kernel) < 64 || !bytes.Equal(kernel[:4], []byte{0x27, 0x05, 0x19, 0x56}) {
		return errors.New("the kernel in the package is not a U-Boot image")
	}
	say("Reading the system image")
	tgz, err := UBIFSToTar(image)
	if err != nil {
		return fmt.Errorf("the system image could not be read: %v", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(dir, "kernel.uImage"), kernel); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, "rootfs.tar.gz"), tgz)
}

// writeFileAtomic writes to a temporary name and renames, so a crash or a
// full disk never leaves a half-written file under the real name.
func writeFileAtomic(name string, data []byte) error {
	tmp := name + ".part"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, name)
}

// ImportConnectFolder builds Hopper's whole LeapPad2 firmware folder
// (kernel.uImage, rootfs.tar.gz and bulk-content.tar.gz) from a folder of
// LeapFrog Connect packages. say reports progress in words.
func ImportConnectFolder(src, dir string, say func(string)) (BulkReport, error) {
	if say == nil {
		say = func(string) {}
	}
	say("Checking LeapFrog's packages")
	pkgs, bad, err := PackageFiles(src)
	if err != nil {
		return BulkReport{}, err
	}
	base := ""
	for _, p := range pkgs {
		if strings.EqualFold(filepath.Ext(p), ".lfp") && IsFirmwareBase(p) {
			base = p
		}
	}
	if base == "" {
		msg := "this folder has no LeapPad2 Firmware-Base package"
		if len(bad) > 0 {
			msg += fmt.Sprintf(" (%d packages are damaged and were skipped)", len(bad))
		}
		return BulkReport{}, errors.New(msg)
	}
	say("Building the tablet's system software")
	if err := ImportFirmwareBase(base, dir, say); err != nil {
		return BulkReport{}, err
	}
	list, err := fileFromTarGz(filepath.Join(dir, "rootfs.tar.gz"), "erootfs.md5")
	if err != nil {
		return BulkReport{}, fmt.Errorf("the system image has no file list: %v", err)
	}
	say("Building the built-in apps and language pack")
	tgz, rep, err := BuildBulk(pkgs, list, func(done, total int) {
		say(fmt.Sprintf("Building the built-in apps and language pack (%d of %d packages)", done, total))
	})
	if err != nil {
		return rep, err
	}
	rep.Skipped += len(bad)
	return rep, writeFileAtomic(filepath.Join(dir, "bulk-content.tar.gz"), tgz)
}

func fileFromTarGz(archive, name string) ([]byte, error) {
	f, err := os.Open(archive)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err != nil {
			return nil, err
		}
		if strings.TrimPrefix(path.Clean(h.Name), "rootfs/") == name {
			return io.ReadAll(tr)
		}
	}
}

// FindConnectCaches looks under the given folders (to a few levels) for
// folders holding LeapFrog Connect packages with a LeapPad2 Firmware-Base,
// as LeapFrog Connect leaves them after updating a tablet.
func FindConnectCaches(roots []string, depth int) []string {
	var found []string
	seen := map[string]bool{}
	var walk func(dir string, d int)
	walk = func(dir string, d int) {
		if d > depth || seen[dir] {
			return
		}
		seen[dir] = true
		ents, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		pk := false
		for _, e := range ents {
			if !e.IsDir() && cacheName.MatchString(strings.ToLower(e.Name())) && strings.HasSuffix(strings.ToLower(e.Name()), ".lfp") {
				if IsFirmwareBase(filepath.Join(dir, e.Name())) {
					pk = true
					break
				}
			}
		}
		if pk {
			found = append(found, dir)
			return
		}
		for _, e := range ents {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				walk(filepath.Join(dir, e.Name()), d+1)
			}
		}
	}
	for _, r := range roots {
		walk(r, 0)
	}
	return found
}

// IsHopperFirmware reports whether dir already holds a firmware folder in
// Hopper's own layout (kernel.uImage and rootfs.tar.gz).
func IsHopperFirmware(dir string) bool {
	_, e1 := os.Stat(filepath.Join(dir, "kernel.uImage"))
	_, e2 := os.Stat(filepath.Join(dir, "rootfs.tar.gz"))
	return e1 == nil && e2 == nil
}

// CopyHopperFirmware copies a firmware folder in Hopper's layout.
func CopyHopperFirmware(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, n := range []string{"kernel.uImage", "rootfs.tar.gz", "bulk-content.tar.gz"} {
		b, err := os.ReadFile(filepath.Join(src, n))
		if err != nil {
			if n == "bulk-content.tar.gz" {
				continue
			}
			return err
		}
		if err := writeFileAtomic(filepath.Join(dst, n), b); err != nil {
			return err
		}
	}
	return nil
}
