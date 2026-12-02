package gpl32900

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// On a cold start the start-up script leaves the system clock at 1970
// (its "hwclock -s" reads nothing), so the console asks for the date every
// time; the real console starts from a saved snapshot instead. Hopper hands
// the kernel a second, small initramfs after VTech's, holding the same
// script with the clock set just before the menu starts. Nothing on the
// disk changes.

// cpioFile is a file of a "newc" cpio archive.
type cpioFile struct {
	name string
	mode uint32
	data []byte
}

// readCpio lists the files of a newc archive.
func readCpio(b []byte) ([]cpioFile, error) {
	var out []cpioFile
	p := 0
	for p+110 <= len(b) {
		h := b[p : p+110]
		if string(h[:6]) != "070701" {
			return out, fmt.Errorf("not a newc cpio archive at %d", p)
		}
		field := func(i int) uint32 {
			v, _ := strconv.ParseUint(string(h[6+8*i:14+8*i]), 16, 32)
			return uint32(v)
		}
		mode, size, nameLen := field(1), field(6), field(11)
		p += 110
		if p+int(nameLen) > len(b) {
			break
		}
		name := strings.TrimRight(string(b[p:p+int(nameLen)]), "\x00")
		p = (p + int(nameLen) + 3) &^ 3
		if name == "TRAILER!!!" {
			break
		}
		if p+int(size) > len(b) {
			return out, fmt.Errorf("%s runs past the archive", name)
		}
		out = append(out, cpioFile{name, mode, b[p : p+int(size)]})
		p = (p + int(size) + 3) &^ 3
	}
	return out, nil
}

// writeCpio makes a newc archive of files.
func writeCpio(files []cpioFile) []byte {
	var b bytes.Buffer
	pad := func() {
		for b.Len()%4 != 0 {
			b.WriteByte(0)
		}
	}
	put := func(ino int, f cpioFile) {
		fmt.Fprintf(&b, "070701%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X",
			ino, f.mode, 0, 0, 1, 0, len(f.data), 0, 0, 0, 0, len(f.name)+1, 0)
		b.WriteString(f.name)
		b.WriteByte(0)
		pad()
		b.Write(f.data)
		pad()
	}
	for i, f := range files {
		put(i+1, f)
	}
	put(0, cpioFile{name: "TRAILER!!!"})
	return b.Bytes()
}

var initrdArg = regexp.MustCompile(`initrd=0x([0-9a-fA-F]+),0x([0-9a-fA-F]+)`)

// clockFix sets the system clock just before the menu starts, in place of
// the background "hwclock -s" (which, on this kernel, reads nothing even
// once /dev/rtc0 is there). The console keeps local time.
func clockFix(t time.Time) string {
	return "date -u " + t.Format("010215042006.05") + " >/dev/null\n"
}

// patchInitrd adds the second initramfs after VTech's (which the boot
// loader has put in memory) and lengthens it on the command line.
func (m *Machine) patchInitrd() error {
	sm := initrdArg.FindStringSubmatch(m.Cmdline)
	if sm == nil {
		return nil
	}
	start, _ := strconv.ParseUint(sm[1], 16, 32)
	size, _ := strconv.ParseUint(sm[2], 16, 32)
	if start+size > uint64(len(m.RAM)) {
		return fmt.Errorf("initrd past the end of memory")
	}
	zr, err := gzip.NewReader(bytes.NewReader(m.RAM[start : start+size]))
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		return err
	}
	files, err := readCpio(raw)
	if err != nil {
		return err
	}
	var rc *cpioFile
	for i := range files {
		if files[i].name == "init.project.rc" {
			rc = &files[i]
		}
	}
	if rc == nil {
		return nil
	}
	s := string(rc.data)
	if !strings.Contains(s, "hwclock -s &\n") || !strings.Contains(s, "echo > /dev/mdev.seq\n") {
		return nil // not the script this was made for: leave it
	}
	s = strings.Replace(s, "hwclock -s &\n", "", 1)
	s = strings.Replace(s, "echo > /dev/mdev.seq\n", "echo > /dev/mdev.seq\n"+clockFix(m.bootClock())+m.InitExtra, 1)
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write(writeCpio([]cpioFile{{rc.name, rc.mode, []byte(s)}}))
	zw.Close()
	at := (start + size + 3) &^ 3
	end := at + uint64(gz.Len())
	if end > uint64(len(m.RAM)) {
		return fmt.Errorf("no room for the added initramfs")
	}
	clear(m.RAM[start+size : at])
	copy(m.RAM[at:], gz.Bytes())
	m.Cmdline = strings.Replace(m.Cmdline, sm[0], fmt.Sprintf("initrd=0x%08x,0x%08x", start, end-start), 1)
	return nil
}
