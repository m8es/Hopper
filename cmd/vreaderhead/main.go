// vreaderhead runs the V.Reader's kernel headlessly and prints its serial
// console, for bringing up the emulation.
//
//	vreaderhead -kernel linux_kernel.bin -secs 10 [-io]
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"

	"leapemu/systems/w55va91"
)

func main() {
	kernel := flag.String("kernel", "", "linux_kernel.bin from the V.Reader update card")
	secs := flag.Float64("secs", 5, "emulated seconds to run")
	io := flag.Bool("io", false, "log the first use of unknown registers")
	cmd := flag.String("append", "", "kernel command line (empty: the kernel's own)")
	sd := flag.String("sd", "", "SD card image (the V.Reader update card); boots from it with Hopper's start-up script")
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
		initrd = w55va91.Overlay(map[string]string{"etc/profile": w55va91.BootProfile})
	}
	if err := m.LoadKernelInitrd(img, *cmd, initrd); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	hist := map[uint32]int{}
	for t := 0.0; t < *secs; t += 0.01 {
		m.Run(10e6)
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
