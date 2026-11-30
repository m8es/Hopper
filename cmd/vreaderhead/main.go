// vreaderhead runs the V.Reader's kernel headlessly and prints its serial
// console, for bringing up the emulation.
//
//	vreaderhead -kernel linux_kernel.bin -secs 10 [-io]
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"

	"leapemu/systems/w55va91"
)

func main() {
	kernel := flag.String("kernel", "", "linux_kernel.bin from the V.Reader update card")
	secs := flag.Float64("secs", 5, "emulated seconds to run")
	io := flag.Bool("io", false, "log the first use of unknown registers")
	cmd := flag.String("append", "", "kernel command line (empty: the kernel's own)")
	sd := flag.String("sd", "", "SD card image (the V.Reader update card); boots from it with Hopper's start-up script")
	taps := flag.String("tap", "", "touches, \"x,y@seconds;...\", each held for 0.15 s")
	shots := flag.Float64("shots", 0, "save the screen to screen-N.png every this many emulated seconds")
	flag.Parse()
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
	if *sd != "" {
		card, err := os.ReadFile(*sd)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		m.InsertSD(card)
		m.SetUniqueKey(w55va91.CardFile(card, "LOADER/UNIQUE_KEY.BIN"))
		initrd = w55va91.Overlay(map[string]string{"etc/profile": w55va91.BootProfile})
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
	next := *shots
	for t := 0.0; t < *secs; t += 0.01 {
		m.Run(10e6)
		for _, tp := range tapList {
			if t >= tp.at && t < tp.at+0.01 {
				m.Touch(tp.x, tp.y, true)
			}
			if t >= tp.at+0.15 && t < tp.at+0.16 {
				m.Touch(tp.x, tp.y, false)
			}
		}
		if *shots > 0 && t >= next {
			next += *shots
			saveShot(m, fmt.Sprintf("screen-%03d.png", int(t)))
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
	c := m.CPU
	fmt.Fprintf(os.Stderr, "\n--- %.2fs, %d instructions, pc=%08x mode=%x halted=%v irq=%v\n", float64(m.NowNS)/1e9, c.Insns, c.R[15], c.Mode, c.Halted, c.IRQLine)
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
	px := make([]uint32, w55va91.ScreenW*w55va91.ScreenH)
	if !m.Screen(px) {
		return
	}
	im := image.NewRGBA(image.Rect(0, 0, w55va91.ScreenW, w55va91.ScreenH))
	for i, v := range px {
		im.Pix[4*i], im.Pix[4*i+1], im.Pix[4*i+2], im.Pix[4*i+3] = byte(v>>16), byte(v>>8), byte(v), 255
	}
	f, _ := os.Create(name)
	png.Encode(f, im)
	f.Close()
}
