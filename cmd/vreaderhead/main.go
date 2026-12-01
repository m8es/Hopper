// vreaderhead runs the V.Reader's kernel headlessly and prints its serial
// console, for bringing up the emulation.
//
//	vreaderhead -kernel linux_kernel.bin -secs 10 [-io]
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"leapemu/core/arm"
	"leapemu/fatfs"
	"leapemu/systems/w55va91"
)

func main() {
	kernel := flag.String("kernel", "", "linux_kernel.bin from the V.Reader update card")
	secs := flag.Float64("secs", 5, "emulated seconds to run")
	io := flag.Bool("io", false, "log the first use of unknown registers")
	cmd := flag.String("append", "", "kernel command line (empty: the kernel's own)")
	sd := flag.String("sd", "", "SD card image (the V.Reader update card); boots from it with Hopper's start-up script")
	taps := flag.String("tap", "", "touches, \"x,y@seconds;...\", each held for 0.15 s")
	wav := flag.String("wav", "", "write the sound played to this .wav file")
	saveCard := flag.String("savecard", "", "write the SD card image here at the end (with the console's changes)")
	cart := flag.String("cart", "", "V.Reader cartridge dump to insert")
	cartAt := flag.Float64("cartat", 0, "when to insert the cartridge (emulated seconds; 0 = from power-on)")
	keys := flag.String("key", "", "keys, \"row,col@seconds;...\", each held for 0.2 s")
	shots := flag.Float64("shots", 0, "save the screen to screen-N.png every this many emulated seconds")
	profile := flag.String("profile", "", "start-up script to boot with instead of Hopper's V.Reader one")
	cardDir := flag.String("carddir", "", "build the SD card from this folder (NAND1-1, NAND1-2 inside) instead of -sd")
	ixl := flag.Bool("ixl", false, "the iXL's 320x240 screen")
	run := flag.String("run", "", "shell commands to run (in the background) after the console's start-up script")
	flag.Parse()
	if *ixl {
		w55va91.Panel = w55va91.IXLPanel
	}
	img, err := os.ReadFile(*kernel)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	m := w55va91.New()
	m.Console = os.Stdout
	if *io {
		m.Debug = os.Stderr
	}
	var initrd []byte
	if *cardDir != "" {
		files := map[string][]byte{}
		filepath.Walk(*cardDir, func(p string, fi os.FileInfo, err error) error {
			if err == nil && !fi.IsDir() {
				rel, _ := filepath.Rel(*cardDir, p)
				files[filepath.ToSlash(rel)], _ = os.ReadFile(p)
			}
			return nil
		})
		img, err := fatfs.Build(256<<20, files)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		os.WriteFile("/tmp/ixlcard.img", img, 0o644)
		*sd = "/tmp/ixlcard.img"
	}
	if *sd != "" {
		card, err := os.ReadFile(*sd)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		m.InsertSD(card)
		m.SetUniqueKey(w55va91.CardFile(card, "LOADER/UNIQUE_KEY.BIN"))
		files := map[string]string{"etc/profile": w55va91.BootProfile}
		if *profile != "" {
			b, _ := os.ReadFile(*profile)
			files["etc/profile"] = string(b)
		}
		if *run != "" {
			// started the way the console starts its own background
			// programs: from a script that ends at once, so the job does
			// not belong to the start-up shell (whose jobs end with it)
			files["usr/hopperrun.sh"] = *run + "\n"
			files["usr/hopperstart.sh"] = "/bin/sh /usr/hopperrun.sh < /dev/null > /dev/null 2>&1 &\n"
			files["etc/profile"] += "/bin/sh /usr/hopperstart.sh\n"
		}
		initrd = w55va91.Overlay(files)
	}
	if err := m.LoadKernelInitrd(img, *cmd, initrd); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	hist := map[uint32]int{}
	type tap struct {
		x, y int
		at   float64
	}
	var tapList []tap
	for _, t := range strings.Split(*taps, ";") {
		var tp tap
		if _, err := fmt.Sscanf(t, "%d,%d@%g", &tp.x, &tp.y, &tp.at); err == nil {
			tapList = append(tapList, tp)
		}
	}
	var keyList []tap
	for _, t := range strings.Split(*keys, ";") {
		var tp tap
		if _, err := fmt.Sscanf(t, "%d,%d@%g", &tp.x, &tp.y, &tp.at); err == nil {
			keyList = append(keyList, tp)
		}
	}
	var cartDump []byte
	if *cart != "" {
		if cartDump, err = os.ReadFile(*cart); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		if *cartAt == 0 {
			m.InsertCartridge(cartDump)
		}
	}
	if t := os.Getenv("TRACEPCS"); t != "" {
		want := map[uint32]bool{}
		for _, f := range strings.Split(t, ",") {
			v, _ := strconv.ParseUint(f, 16, 32)
			want[uint32(v)] = true
		}
		m.CPU.Trace = func(c *arm.CPU, pc, insn uint32, thumb bool) {
			if want[pc] {
				fmt.Fprintf(os.Stderr, "[pc %08x] r0=%08x r1=%08x r2=%08x r3=%08x lr=%08x t=%.3f\n", pc, c.R[0], c.R[1], c.R[2], c.R[3], c.R[14], float64(m.NowNS)/1e9)
			}
		}
	}
	var pcm []int16
	rate := 0
	next := *shots
	for t := 0.0; t < *secs; t += 0.01 {
		m.Run(10e6)
		if cartDump != nil && *cartAt > 0 && t >= *cartAt && !m.CartridgeIn() {
			m.InsertCartridge(cartDump)
		}
		if *wav != "" {
			o, r := m.TakeAudio()
			pcm = append(pcm, o...)
			if r != 0 {
				rate = r
			}
		}
		for _, tp := range tapList {
			if t >= tp.at && t < tp.at+0.01 {
				m.Touch(tp.x, tp.y, true)
			}
			if t >= tp.at+0.15 && t < tp.at+0.16 {
				m.Touch(tp.x, tp.y, false)
			}
		}
		for _, k := range keyList {
			if t >= k.at && t < k.at+0.01 {
				m.Key(k.x, k.y, true)
			}
			if t >= k.at+0.2 && t < k.at+0.21 {
				m.Key(k.x, k.y, false)
			}
		}
		if *shots > 0 && t >= next {
			next += *shots
			saveShot(m, fmt.Sprintf("screen-%03d.png", int(t)))
		}
		if os.Getenv("IRQS") != "" && int(t*100)%50 == 0 {
			fmt.Fprintf(os.Stderr, "irq %.2f %08x\n", t, m.PendingIRQ())
		}
		if t > *secs/2 {
			hist[m.CPU.R[15]&^0xff]++
		}
	}
	for pc, n := range hist {
		if n > 5 {
			fmt.Fprintf(os.Stderr, "PC %08x %d\n", pc, n)
		}
	}
	if d := os.Getenv("DUMPRAM"); d != "" {
		os.WriteFile(d, m.RAM, 0o644)
	}
	c := m.CPU
	fmt.Fprintf(os.Stderr, "\n--- %.2fs, %d instructions, pc=%08x mode=%x halted=%v irq=%v\n", float64(m.NowNS)/1e9, c.Insns, c.R[15], c.Mode, c.Halted, c.IRQLine)
	if *wav != "" && rate != 0 {
		writeWAV(*wav, pcm, rate)
		var sum float64
		for _, v := range pcm {
			sum += float64(v) * float64(v)
		}
		fmt.Fprintf(os.Stderr, "sound: %d samples at %d Hz, rms %.0f\n", len(pcm)/2, rate, math.Sqrt(sum/float64(max(len(pcm), 1))))
	}
	if *saveCard != "" {
		os.WriteFile(*saveCard, m.SDImage(), 0o644)
	}
	if f := os.Getenv("RAMDUMP"); f != "" {
		os.WriteFile(f, m.RAM, 0o644)
	}
	// the kernel's log buffer, if the console never came up
	if i := bytes.Index(m.RAM[0x10000:], []byte("<5>Linux version")); i >= 0 {
		i += 0x10000 - 4
		end := i + 4000
		if end > len(m.RAM) {
			end = len(m.RAM)
		}
		fmt.Fprintf(os.Stderr, "--- log buffer at %x:\n%s\n", i, bytes.TrimRight(m.RAM[i:end], "\x00"))
	}
}

func saveShot(m *w55va91.Machine, name string) {
	px := make([]uint32, w55va91.Panel.W*w55va91.Panel.H)
	if !m.Screen(px) {
		return
	}
	im := image.NewRGBA(image.Rect(0, 0, w55va91.Panel.W, w55va91.Panel.H))
	for i, v := range px {
		im.Pix[4*i], im.Pix[4*i+1], im.Pix[4*i+2], im.Pix[4*i+3] = byte(v>>16), byte(v>>8), byte(v), 255
	}
	f, _ := os.Create(name)
	png.Encode(f, im)
	f.Close()
}

func writeWAV(name string, pcm []int16, rate int) {
	b := make([]byte, 44+2*len(pcm))
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+2*len(pcm)))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 2)
	binary.LittleEndian.PutUint32(b[24:], uint32(rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(rate*4))
	binary.LittleEndian.PutUint16(b[32:], 4)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(2*len(pcm)))
	for i, v := range pcm {
		binary.LittleEndian.PutUint16(b[44+2*i:], uint16(v))
	}
	os.WriteFile(name, b, 0o644)
}
