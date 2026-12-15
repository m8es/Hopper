package emu

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"leapemu/fatfs"
	"leapemu/systems/w55va91"
)

// The V.Reader dumper card, built from the owner's own VTech update card.
//
// The V.Reader's boot ROM runs SDBoot\SDBoot.bin from an SD card that is in
// at power-on (VTech's updates work this way). Hopper's SDBoot.bin is a
// small boot stub of its own followed by pieces of the owner's update card:
// the console's unique-key block (LOADER\UniqueKey.bin) and its Linux kernel
// (NAND1-1\linux_kernel.bin), plus a small extra initramfs. The stub puts
// the key block where the boot loader keeps it (0xFFE76000), the initramfs
// at 0x1800000 and the kernel at 0, writes boot tags at 0x100 and starts
// the kernel as the boot loader does (r1 = 1860). The kernel then boots the
// console's own system from its built-in flash as always: the extra
// initramfs replaces only /etc/profile, the start-up script, with the
// kernel's own copy plus one line that starts Hopper's cartridge copier
// (the helper scripts, in the same initramfs) in the background. Nothing
// is written to the console: without the card it starts as before.
//
// (vrdump by 1Cadio, which works this way and was tried on a real V.Reader,
// showed the boot ROM's side: the file is loaded at 0 and entered at 0; the
// key block goes to 0xFFE76000 with the word at 0xFFE79FE0 cleared.)

// vrStub is the boot stub (ARM, 404 bytes, assembled from
// tools/vreader/stub.s). Header words at 0x20: key offset and length,
// kernel offset and length, initramfs offset and length.
var vrStub = []uint32{
	0xea000015, 0x00000000, 0x00000000, 0x00000000, 0x00000000, 0x00000000,
	0x00000000, 0x00000000, 0x00000000, 0x00000000, 0x00000000, 0x00000000,
	0x00000000, 0x00000000, 0x00000000, 0x00000000, 0x70706f48, 0x56207265,
	0x6165522e, 0x20726564, 0x706d7564, 0x62207265, 0x00746f6f, 0xe321f0d3,
	0xe3a00000, 0xe3a0161f, 0xe3a02b01, 0xe4903004, 0xe4813004, 0xe2522004,
	0x1afffffb, 0xe3a00000, 0xee070f9a, 0xee070f15, 0xe59f10f0, 0xe12fff11,
	0xe59fd0ec, 0xe51f007c, 0xe51f207c, 0xe59f10e4, 0xeb000020, 0xe59f10e0,
	0xe3a03000, 0xe5813000, 0xe51f0088, 0xe51f2088, 0xe3a01506, 0xeb000019,
	0xe51f00a0, 0xe51f20a0, 0xe3a01000, 0xeb000015, 0xe3a01c01, 0xe28f0068,
	0xe3a0203c, 0xeb000011, 0xe51f30b4, 0xe501300c, 0xee17ff7e, 0x1afffffd,
	0xe3a00000, 0xee070f15, 0xee070f9a, 0xee110f10, 0xe3c00a01, 0xe3c00005,
	0xee010f10, 0xe1a00000, 0xe1a00000, 0xe3a00000, 0xe59f1070, 0xe3a02c01,
	0xe3a03000, 0xe12fff13, 0xe3520000, 0xd12fff1e, 0xe4903004, 0xe4813004,
	0xe2522004, 0xcafffffb, 0xe12fff1e, 0x00000005, 0x54410001, 0x00000000,
	0x00001000, 0x00000000, 0x00000004, 0x54410002, 0x02000000, 0x00000000,
	0x00000004, 0x54420005, 0x01800000, 0x00000000, 0x00000000, 0x00000000,
	0x01f00090, 0x01f00000, 0xffe76000, 0xffe79fe0, 0x00000744,
}

// VReaderDumperBoot builds SDBoot.bin for the dumper card from an update
// card image.
func VReaderDumperBoot(card []byte) ([]byte, error) { return vrDumperBoot(card, "") }

// vrDumperBoot is VReaderDumperBoot with the start-up script to add the
// copier to given (for tests in Hopper's V.Reader, which boots from the SD
// card); "" takes the kernel's own.
func vrDumperBoot(card []byte, profile string) ([]byte, error) {
	key := w55va91.CardFile(card, "LOADER/UNIQUE_KEY.BIN")
	kernel := w55va91.CardFile(card, "NAND1-1/LINUX_KERNEL.BIN")
	if len(key) < 0x3fe8 || len(kernel) < 0x100000 {
		return nil, errors.New("the V.Reader update card image lacks its kernel or key block (Set up page)")
	}
	key = key[:0x3fe8]
	if len(kernel) > 0x1700000 {
		return nil, errors.New("the update card's kernel is too large")
	}
	kernel = append([]byte(nil), kernel...)
	// The kernel's machine description (number 1860) says where its boot
	// tags are; VTech's says nowhere (0). Point it at 0x100.
	desc := make([]byte, 8)
	binary.LittleEndian.PutUint32(desc, w55va91.MachineNr)
	binary.LittleEndian.PutUint32(desc[4:], 0xfff80000)
	i := bytes.Index(kernel, desc)
	if i < 0 {
		return nil, errors.New("the update card's kernel is not one Hopper knows (no machine description)")
	}
	binary.LittleEndian.PutUint32(kernel[i+16:], 0x100)

	if profile == "" {
		var err error
		if profile, err = vrKernelProfile(kernel); err != nil {
			return nil, err
		}
	}
	// before the touch-screen calibration (which waits for touches when the
	// console has no calibration yet) or else before the menu
	at := strings.Index(profile, "\n/usr/ts_calibrate")
	if at < 0 {
		at = strings.Index(profile, "\n/mnt/nand1-1/exec_script")
	}
	if at < 0 {
		return nil, errors.New("the kernel's start-up script is not one Hopper knows")
	}
	start := "\n# Hopper: copy book cartridges to the SD card's HOPPER folder\n" +
		"/bin/sh " + vrHelperDir + "/paint.sh < /dev/null > /dev/null 2>&1 &\n" +
		"/bin/sh " + vrHelperDir + "/loop.sh < /dev/null > /dev/null 2>&1 &\n" +
		"/bin/sh " + vrHelperDir + "/hello.sh < /dev/null > /dev/null 2>&1 &"
	profile = profile[:at] + start + profile[at:]
	files := map[string][]byte{"etc/profile": []byte(profile)}
	for n, s := range vrDumperScripts() {
		files["tmp/hopper/"+n] = []byte(s)
	}
	for n, text := range vrBanners {
		files["tmp/hopper/"+n+".raw"] = vrBanner(text)
	}
	files["tmp/hopper/now.raw"] = vrBanner(vrBanners["ready"])
	// gzipped (the kernel unpacks it): the whole file then stays as small
	// as vrdump's, which works on real V.Readers (the boot ROM may load
	// only so much)
	var gz bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	zw.Write(vrCpio(files, []string{"tmp", "tmp/hopper"}))
	zw.Close()
	initrd := gz.Bytes()

	const stubLen = 0x400
	keyOff := uint32(stubLen)
	kernOff := (keyOff + uint32(len(key)) + 15) &^ 15
	initOff := (kernOff + uint32(len(kernel)) + 15) &^ 15
	out := make([]byte, int(initOff)+len(initrd))
	for i, w := range vrStub {
		binary.LittleEndian.PutUint32(out[4*i:], w)
	}
	for i, v := range []uint32{keyOff, uint32(len(key)), kernOff, uint32((len(kernel) + 3) &^ 3), initOff, uint32(len(initrd))} {
		binary.LittleEndian.PutUint32(out[0x20+4*i:], v)
	}
	copy(out[keyOff:], key)
	copy(out[kernOff:], kernel)
	copy(out[initOff:], initrd)
	return out, nil
}

// vrKernelProfile reads /etc/profile from the kernel's built-in initramfs
// (a gzipped cpio archive inside the uncompressed kernel).
func vrKernelProfile(kernel []byte) (string, error) {
	for i := 0; ; {
		j := bytes.Index(kernel[i:], []byte{0x1f, 0x8b, 8})
		if j < 0 {
			break
		}
		i += j
		zr, err := gzip.NewReader(bytes.NewReader(kernel[i:]))
		i++
		if err != nil {
			continue
		}
		zr.Multistream(false)
		cpio, err := io.ReadAll(zr)
		if len(cpio) < 6 || string(cpio[:6]) != "070701" {
			continue
		}
		_ = err // the stream may end in padding
		if p, ok := cpioFile(cpio, "etc/profile"); ok {
			return string(p), nil
		}
	}
	return "", errors.New("the kernel's start-up script was not found in it")
}

// cpioFile finds a file in a "newc" cpio archive (names with or without a
// leading slash).
func cpioFile(a []byte, want string) ([]byte, bool) {
	hex := func(b []byte) int {
		var v int
		fmt.Sscanf(string(b), "%08x", &v)
		return v
	}
	for o := 0; o+110 <= len(a) && string(a[o:o+6]) == "070701"; {
		size, nlen := hex(a[o+54:o+62]), hex(a[o+94:o+102])
		if nlen < 1 || o+110+nlen > len(a) {
			break
		}
		name := strings.TrimPrefix(string(a[o+110:o+110+nlen-1]), "/")
		p := (o + 110 + nlen + 3) &^ 3
		if p+size > len(a) {
			break
		}
		if name == want {
			return a[p : p+size], true
		}
		if name == "TRAILER!!!" {
			break
		}
		o = (p + size + 3) &^ 3
	}
	return nil, false
}

// vrCpio builds a "newc" cpio archive: the folders first, then the files.
func vrCpio(files map[string][]byte, dirs []string) []byte {
	var out []byte
	ino := 0x2000
	add := func(name string, mode uint32, data []byte) {
		ino++
		hdr := fmt.Sprintf("070701%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X",
			ino, mode, 0, 0, 1, 0, len(data), 0, 0, 0, 0, len(name)+1, 0)
		out = append(out, hdr...)
		out = append(out, name...)
		out = append(out, 0)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		out = append(out, data...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	for _, d := range dirs {
		add(d, 0o40755, nil)
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		add(n, 0o100755, files[n])
	}
	add("TRAILER!!!", 0, nil)
	for len(out)%512 != 0 {
		out = append(out, 0)
	}
	return out
}

// vrDumperScripts are the helper's scripts with a banner at the top of the
// screen saying what the copier is doing (paint.sh draws now.raw there
// every second; the other scripts choose which picture is now.raw).
func vrDumperScripts() map[string]string {
	d := vrHelperDir
	files := VReaderHelperScripts()
	files["paint.sh"] = "busybox sleep 1\n" +
		"busybox cat " + d + "/now.raw > /dev/fb0\n" +
		"exec /bin/sh " + d + "/paint.sh\n"
	// back to "ready" when the cartridge is taken out
	files["loop.sh"] = strings.Replace(files["loop.sh"],
		"busybox test -d /mnt/nand2-1/Books || busybox rm -f "+d+"/done\n",
		"busybox test -d /mnt/nand2-1/Books || busybox rm -f "+d+"/done\n"+
			"busybox test -d /mnt/nand2-1/Books || busybox cp "+d+"/ready.raw "+d+"/now.raw\n", 1)
	cp := files["copy.sh"]
	cp = strings.Replace(cp, "busybox echo copying > $2/COPYING.TXT\n",
		"busybox cp "+d+"/copying.raw "+d+"/now.raw\nbusybox echo copying > $2/COPYING.TXT\n", 1)
	cp = strings.Replace(cp, "busybox cat $1 > $2/$N.PRT && busybox mv $2/$N.PRT $2/$N.BIN\n",
		"busybox cat $1 > $2/$N.PRT && busybox mv $2/$N.PRT $2/$N.BIN && busybox cp "+d+"/done.raw "+d+"/now.raw || busybox cp "+d+"/failed.raw "+d+"/now.raw\n", 1)
	files["copy.sh"] = cp
	// HOPPER\BOOT.TXT on the card says the dumper started, with what the
	// console sees (written once, as soon as the card's HOPPER folder is
	// there), so a card that shows no banner can be told apart from one the
	// console never started from
	files["hello.sh"] = "busybox sleep 5\n" +
		"busybox test -f " + d + "/hello && exit 0\n" +
		"busybox stat -c \"/bin/sh " + d + "/log.sh %n\" /mnt/*/HOPPER > " + d + "/logs.sh\n" +
		"/bin/sh " + d + "/logs.sh\n" +
		"exec /bin/sh " + d + "/hello.sh\n"
	files["log.sh"] = "busybox test \"$1\" = /mnt/nand1-1/HOPPER && exit 0\n" +
		"busybox test \"$1\" = /mnt/nand1-2/HOPPER && exit 0\n" +
		"busybox test \"$1\" = /mnt/nand2-1/HOPPER && exit 0\n" +
		"busybox echo Hopper V.Reader dumper started > $1/BOOT.TXT\n" +
		"busybox uptime >> $1/BOOT.TXT\n" +
		"busybox cat /proc/mounts >> $1/BOOT.TXT\n" +
		"busybox ls -l /dev/fb0 /dev/sda /dev/sdb /dev/sdc >> $1/BOOT.TXT 2>&1\n" +
		"busybox dmesg >> $1/BOOT.TXT 2>&1\n" +
		"busybox sync\n" +
		"busybox echo yes > " + d + "/hello\n"
	return files
}

var vrBanners = map[string]string{
	"ready":   "HOPPER DUMPER READY - PUT A BOOK IN",
	"copying": "COPYING THE BOOK - DO NOT REMOVE IT",
	"done":    "DONE - SWAP BOOKS OR SWITCH OFF",
	"failed":  "COPY FAILED - CLEAN THE BOOK, TRY AGAIN",
}

// vrBanner draws a line of text as the top 24 rows of the V.Reader's frame
// buffer (RGB565, rows of 640 pixels of which 480 show).
func vrBanner(text string) []byte {
	const w, h, scale = 640, 24, 2
	px := make([]uint16, w*h)
	bg, fg := uint16(0x0010), uint16(0xffff) // dark blue, white
	for i := range px {
		px[i] = bg
	}
	x := (480 - len(text)*6*scale) / 2
	for _, r := range text {
		g := vrGlyphs[r]
		for col := 0; col < 5; col++ {
			for row := 0; row < 7; row++ {
				if g[col]>>row&1 == 0 {
					continue
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						xx, yy := x+col*scale+dx, 5+row*scale+dy
						if xx >= 0 && xx < w {
							px[yy*w+xx] = fg
						}
					}
				}
			}
		}
		x += 6 * scale
	}
	out := make([]byte, len(px)*2)
	for i, v := range px {
		binary.LittleEndian.PutUint16(out[2*i:], v)
	}
	return out
}

// vrGlyphs is a 5x7 font: five columns, bit 0 the top row.
var vrGlyphs = map[rune][5]byte{
	'A': {0x7e, 0x11, 0x11, 0x11, 0x7e}, 'B': {0x7f, 0x49, 0x49, 0x49, 0x36},
	'C': {0x3e, 0x41, 0x41, 0x41, 0x22}, 'D': {0x7f, 0x41, 0x41, 0x22, 0x1c},
	'E': {0x7f, 0x49, 0x49, 0x49, 0x41}, 'F': {0x7f, 0x09, 0x09, 0x09, 0x01},
	'G': {0x3e, 0x41, 0x49, 0x49, 0x7a}, 'H': {0x7f, 0x08, 0x08, 0x08, 0x7f},
	'I': {0x00, 0x41, 0x7f, 0x41, 0x00}, 'J': {0x20, 0x40, 0x41, 0x3f, 0x01},
	'K': {0x7f, 0x08, 0x14, 0x22, 0x41}, 'L': {0x7f, 0x40, 0x40, 0x40, 0x40},
	'M': {0x7f, 0x02, 0x0c, 0x02, 0x7f}, 'N': {0x7f, 0x04, 0x08, 0x10, 0x7f},
	'O': {0x3e, 0x41, 0x41, 0x41, 0x3e}, 'P': {0x7f, 0x09, 0x09, 0x09, 0x06},
	'Q': {0x3e, 0x41, 0x51, 0x21, 0x5e}, 'R': {0x7f, 0x09, 0x19, 0x29, 0x46},
	'S': {0x46, 0x49, 0x49, 0x49, 0x31}, 'T': {0x01, 0x01, 0x7f, 0x01, 0x01},
	'U': {0x3f, 0x40, 0x40, 0x40, 0x3f}, 'V': {0x1f, 0x20, 0x40, 0x20, 0x1f},
	'W': {0x3f, 0x40, 0x38, 0x40, 0x3f}, 'X': {0x63, 0x14, 0x08, 0x14, 0x63},
	'Y': {0x07, 0x08, 0x70, 0x08, 0x07}, 'Z': {0x61, 0x51, 0x49, 0x45, 0x43},
	'-': {0x08, 0x08, 0x08, 0x08, 0x08}, ',': {0x00, 0x50, 0x30, 0x00, 0x00},
	' ': {},
}

// VReaderDumperCardImage is a whole SD card image to write onto a card with
// a disk-image writer: VTech's own update card image (the owner's), whose
// start (before its FAT partition) holds the loaders that the V.Reader's
// boot ROM runs from a card at power-on, with its SDBoot\SDBoot.bin (VTech's
// flash writer) replaced by Hopper's dumper, its sample book removed for
// room and a HOPPER folder added. A card with only the files on it is
// started from only by consoles whose own loader looks at the card (those
// updated by VTech's update card); this one is started by the boot ROM
// itself, as VTech's update card is. Nothing on the card writes to the
// console's flash.
func VReaderDumperCardImage(card []byte) ([]byte, error) {
	boot, err := VReaderDumperBoot(card)
	if err != nil {
		return nil, err
	}
	img := append([]byte(nil), card...)
	if len(img) < 0x4400 || string(img[512+0x4001:512+0x4004]) != "UBW" {
		return nil, errors.New("the V.Reader update card image has no boot loaders at its start (Set up page: use VTech's own update card image)")
	}
	f, err := fatfs.Open(img)
	if err != nil {
		return nil, fmt.Errorf("the V.Reader update card image: %v", err)
	}
	f.WriteFile("NAND1-1/Books/Title_1.bin", nil) // the sample book: room for copies
	if err := f.WriteFile("SDBoot/SDBoot.bin", boot); err != nil {
		return nil, fmt.Errorf("putting the dumper on the card image: %v", err)
	}
	f.MkDir("", "HOPPER") // (already there: fine)
	return img, nil
}
