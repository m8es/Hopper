package dump

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The V.Reader's USB link is a USB drive: its usbManager program serves the
// console's own memory and, with a cartridge in, the cartridge (it names
// "nand2-1", the cartridge's mount, and the disks sdb to sde in its list of
// drives). The cartridge shows up in Windows as a small removable drive
// holding a "Books" folder. Its sectors are the cartridge chip's pages, so
// reading the drive whole gives the cartridge; Hopper's dumps add the 16
// spare bytes each page has on the chip (all 0xFF on these cartridges).
const (
	vrPage  = 512
	vrSpare = 16
)

// Volume is a removable drive that may be a cartridge.
type Volume struct {
	Path string // what to open: \\.\E: on Windows
	Name string // "E:"
}

// IsVReaderCart checks a drive's first sectors: a FAT16 volume of at most
// 128 MB whose root folder holds a Books folder.
func IsVReaderCart(r io.ReaderAt) (sectors int64, ok bool) {
	sectors, ok, _ = lookAtVolume(r)
	return
}

// lookAtVolume is IsVReaderCart with a description of what the drive holds,
// for the message when no cartridge is found.
func lookAtVolume(r io.ReaderAt) (sectors int64, ok bool, what string) {
	b := make([]byte, 512)
	if _, err := r.ReadAt(b, 0); err != nil {
		return 0, false, "its first sector could not be read (" + err.Error() + ")"
	}
	if b[510] != 0x55 || b[511] != 0xaa {
		return 0, false, fmt.Sprintf("no file system Hopper knows (first bytes %x)", b[:8])
	}
	bps := int(binary.LittleEndian.Uint16(b[11:]))
	res := int64(binary.LittleEndian.Uint16(b[14:]))
	nfat := int64(b[16])
	rootN := int(binary.LittleEndian.Uint16(b[17:]))
	total := int64(binary.LittleEndian.Uint16(b[19:]))
	spf := int64(binary.LittleEndian.Uint16(b[22:]))
	if total == 0 {
		total = int64(binary.LittleEndian.Uint32(b[32:]))
	}
	if bps != 512 || rootN == 0 || spf == 0 || nfat == 0 || nfat > 2 || rootN > 4096 {
		kind := "not a FAT12 or FAT16 volume"
		if string(b[82:87]) == "FAT32" {
			kind = "a FAT32 volume"
		} else if string(b[3:7]) == "NTFS" {
			kind = "an NTFS volume"
		} else if string(b[3:8]) == "EXFAT" {
			kind = "an exFAT volume"
		}
		return 0, false, kind
	}
	root := make([]byte, (rootN*32+511)/512*512)
	if _, err := r.ReadAt(root, (res+nfat*spf)*512); err != nil {
		return 0, false, "its folder list could not be read (" + err.Error() + ")"
	}
	var names []string
	books := false
	for e := 0; e+32 <= len(root) && root[e] != 0; e += 32 {
		if root[e] == 0xe5 || root[e+11]&0x0f == 0x0f || root[e+11]&0x08 != 0 {
			continue
		}
		name := strings.TrimSpace(string(root[e : e+8]))
		if ext := strings.TrimSpace(string(root[e+8 : e+11])); ext != "" {
			name += "." + ext
		}
		if root[e+11]&0x10 != 0 {
			if strings.HasPrefix(strings.ToUpper(name), "BOOKS") { // "Books" is kept as BOOKS~1 with a long name
				books = true
			}
			name += "\\"
		}
		if len(names) < 12 {
			names = append(names, name)
		}
	}
	what = fmt.Sprintf("a FAT volume of %d MB holding %s", total>>11, strings.Join(names, ", "))
	if len(names) == 0 {
		what = fmt.Sprintf("an empty FAT volume of %d MB", total>>11)
	}
	if !books {
		return 0, false, what + " (no Books folder)"
	}
	if total < 2048 || total > 512<<11 {
		return 0, false, what + " (not the size of a cartridge)"
	}
	return total, true, what
}

// VReaderImage reads a cartridge drive (sectors of 512 bytes) and writes it
// as a cartridge dump: every page followed by its 16 spare bytes, padded
// to the chip's size (a power of two).
func VReaderImage(r io.ReaderAt, sectors int64, w io.Writer, progress func(done, total int64)) error {
	pages := int64(1)
	for pages < sectors {
		pages <<= 1
	}
	const batch = 256
	in := make([]byte, batch*vrPage)
	out := make([]byte, batch*(vrPage+vrSpare))
	for i := range out {
		out[i] = 0xff
	}
	for p := int64(0); p < pages; p += batch {
		for i := range in {
			in[i] = 0xff
		}
		if p < sectors {
			n := min(int64(batch), sectors-p)
			if _, err := r.ReadAt(in[:n*vrPage], p*vrPage); err != nil && err != io.EOF {
				return fmt.Errorf("the cartridge could not be read at sector %d: %v", p, err)
			}
		}
		for i := 0; i < batch; i++ {
			copy(out[i*(vrPage+vrSpare):], in[i*vrPage:(i+1)*vrPage])
		}
		if _, err := w.Write(out); err != nil {
			return err
		}
		if progress != nil {
			progress(p+batch, pages)
		}
	}
	return nil
}

// DumpVReaderCartridge finds the V.Reader's cartridge among the PC's
// removable drives and copies it to a file in dir.
func DumpVReaderCartridge(dir string, say func(string)) (string, error) {
	say("Looking for the V.Reader's cartridge drive…")
	vols, err := removableVolumes()
	if err != nil {
		return "", err
	}
	var denied bool
	var seen []string
	for _, v := range vols {
		f, err := os.Open(v.Path)
		if err != nil {
			if os.IsPermission(err) {
				denied = true
			}
			seen = append(seen, v.Name+" could not be opened ("+err.Error()+")")
			continue
		}
		sectors, ok, what := lookAtVolume(f)
		if !ok {
			f.Close()
			seen = append(seen, v.Name+" is "+what)
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			f.Close()
			return "", err
		}
		path := filepath.Join(dir, "V.Reader book "+time.Now().Format("2006-01-02 150405")+".bin")
		out, err := os.Create(path + ".tmp")
		if err != nil {
			f.Close()
			return "", err
		}
		last := time.Now()
		err = VReaderImage(f, sectors, out, func(done, total int64) {
			if time.Since(last) > 300*time.Millisecond {
				last = time.Now()
				say(fmt.Sprintf("Copying the cartridge from drive %s: %d of %d MB", v.Name, done>>11, total>>11))
			}
		})
		f.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(path + ".tmp")
			return "", err
		}
		return path, os.Rename(path+".tmp", path)
	}
	found := "Windows shows no removable drives at all."
	if len(seen) > 0 {
		found = "What Hopper found: " + strings.Join(seen, "; ") + "."
	}
	if denied {
		return "", errors.New("Windows did not let Hopper read a removable drive directly. Close any window showing that drive, or start Hopper with \"Run as administrator\", and try again. " + found)
	}
	return "", errors.New("no V.Reader cartridge drive found. Put the cartridge in, connect the V.Reader with its USB cable and turn it on; when Windows shows its drives, try again. " + found)
}
