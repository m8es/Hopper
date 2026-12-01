package emu

import (
	"fmt"
	"sort"
	"strings"
)

// The V.Reader cartridge copier ("helper"). The V.Reader does not offer its
// cartridge over USB, but its own software reads it, so a few lines added to
// the console's start-up script (exec_script, on VTech's update card) copy
// a cartridge onto an SD card:
//
//   - every 3 seconds: is a book cartridge in (/mnt/nand2-1/Books exists),
//     and an SD card with a folder called HOPPER? (Any folder /mnt/*/HOPPER
//     except the console's own memory and the cartridge: where exactly the
//     console mounts an SD card is not known for certain.)
//   - if so, the whole cartridge (its block device, read with cat) is copied
//     to HOPPER\BOOKn.PRT, renamed to BOOKn.BIN when complete, once per
//     insertion. COPYING.TXT is there while it works.
//
// The console's shell is busybox 1.15 hush built without if, loops, case
// or backquotes (VTech's busybox .config): only commands in order, && and
// ||, redirection and &. So the helper is a set of tiny scripts that loop
// by starting themselves again (exec), test with "busybox test", and find
// the cartridge's device by having stat write a command naming the
// mounted file system's device number. The scripts are written into the
// console's RAM (/tmp/hopper) at each start-up by the start-up script
// itself, so the card gains no files: only exec_script changes.

// vrHelperDir is where the scripts live on the console (RAM).
const vrHelperDir = "/tmp/hopper"

// VReaderHelperScripts are the helper's scripts by file name.
func VReaderHelperScripts() map[string]string {
	d := vrHelperDir
	sh := func(lines ...string) string { return strings.Join(lines, "\n") + "\n" }
	files := map[string]string{}
	files["loop.sh"] = sh(
		"busybox sleep 3",
		"busybox test -d /mnt/nand2-1/Books || busybox rm -f "+d+"/done",
		"busybox test -d /mnt/nand2-1/Books && busybox test ! -f "+d+"/done && /bin/sh "+d+"/found.sh",
		"exec /bin/sh "+d+"/loop.sh",
	)
	// stat names every /mnt/*/HOPPER folder (the shell expands the *) in a
	// command that offers it to dest.sh
	found := []string{
		"busybox stat -c \"/bin/sh " + d + "/dest.sh %n\" /mnt/*/HOPPER > " + d + "/each.sh",
		"/bin/sh " + d + "/each.sh",
	}
	files["dest.sh"] = sh(
		"busybox test \"$1\" = /mnt/nand1-1/HOPPER && exit 0",
		"busybox test \"$1\" = /mnt/nand1-2/HOPPER && exit 0",
		"busybox test \"$1\" = /mnt/nand2-1/HOPPER && exit 0",
		"busybox test -f "+d+"/done && exit 0",
		// stat writes a command naming the cartridge's device number (hex:
		// 810 is sdb, 811 sdb1, ...); that command runs the copy
		"busybox stat -c \"/bin/sh "+d+"/dev%D.sh $1\" /mnt/nand2-1 > "+d+"/run.sh",
		"/bin/sh "+d+"/run.sh",
	)
	files["found.sh"] = sh(found...)
	for i, disk := range []string{"sda", "sdb", "sdc", "sdd", "sde"} {
		for _, part := range []int{0, 1, 5} {
			files[fmt.Sprintf("dev8%x%x.sh", i, part)] = sh("/bin/sh " + d + "/copy.sh /dev/" + disk + " $1")
		}
	}
	cp := []string{
		"busybox echo copying > $2/COPYING.TXT",
		"busybox sync",
		"N=BOOK1",
	}
	for n := 1; n < 9; n++ {
		cp = append(cp, fmt.Sprintf("busybox test -e $2/BOOK%d.BIN && N=BOOK%d", n, n+1))
	}
	cp = append(cp,
		"busybox cat $1 > $2/$N.PRT && busybox mv $2/$N.PRT $2/$N.BIN",
		"busybox rm -f $2/COPYING.TXT",
		"busybox sync",
		"busybox echo done > "+d+"/done",
	)
	files["copy.sh"] = sh(cp...)
	return files
}

// VReaderHelperStart is what the start-up script gains: commands that write
// the helper's scripts into RAM and start it in the background. Every line
// is a plain command (the console's shell has no other kind); the scripts'
// text is written with single quotes, so nothing in it is expanded.
func VReaderHelperStart() string {
	files := VReaderHelperScripts()
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("\n# Hopper: copy a book cartridge to an SD card that has a HOPPER folder\n")
	b.WriteString("busybox mkdir -p " + vrHelperDir + "\n")
	for _, n := range names {
		for i, line := range strings.Split(strings.TrimSuffix(files[n], "\n"), "\n") {
			op := ">>"
			if i == 0 {
				op = ">"
			}
			b.WriteString("busybox echo '" + line + "' " + op + " " + vrHelperDir + "/" + n + "\n")
		}
	}
	// detached from the console's terminal: the menu program takes the
	// terminal over shortly after start-up, which would stop it
	b.WriteString("/bin/sh " + vrHelperDir + "/loop.sh < /dev/null > /dev/null 2>&1 &\n")
	return b.String()
}
