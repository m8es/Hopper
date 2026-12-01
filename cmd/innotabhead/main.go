// Command innotabhead runs an InnoTab 2 headless from a dump of its
// built-in storage, printing its serial console.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"leapemu/core/arm"
	"log"
	"os"
	"strings"
	"time"

	"leapemu/systems/gpl32900"
)

func main() {
	disk := flag.String("disk", "", "dump of the InnoTab 2's eMMC (userdata.bin)")
	secs := flag.Float64("secs", 10, "emulated seconds to run")
	debug := flag.String("debug", "", "write the first use of each register here")
	ecsd := flag.String("regs", "", "the eMMC register dump (ecsd_csd.bin), if there is one")
	traceFrom := flag.Float64("tracefrom", 0, "from this many emulated seconds, report the first exception vector reached")
	dump := flag.String("dump", "", "at the end, save memory: hexaddr,hexlen,file (virtual addresses)")
	ppuDump := flag.String("ppudump", "", "save the PPU registers at each frame to this file")
	shots := flag.String("shots", "", "at the end, save the layers as pictures with this prefix")
	logbuf := flag.Bool("logbuf", false, "print the kernel's log buffer at the end")
	flag.Parse()
	f, err := os.Open(*disk)
	if err != nil {
		log.Fatal(err)
	}
	fi, _ := f.Stat()
	regs, _ := os.ReadFile(*ecsd)
	m := gpl32900.New()
	m.Console = os.Stdout
	if *debug != "" {
		d, err := os.Create(*debug)
		if err != nil {
			log.Fatal(err)
		}
		defer d.Close()
		m.Debug = d
	}
	if err := m.LoadFromDisk(gpl32900.NewDisk(f, fi.Size()), regs); err != nil {
		log.Fatal(err)
	}
	fmt.Fprintf(os.Stderr, "cmdline: %s\n", m.Cmdline)
	m.Boot()
	t0 := time.Now()
	end := uint64(*secs * 1e9)
	var ring [256]uint32
	n := 0
	stopped := false
	for m.NowNS < end && !stopped {
		if *traceFrom > 0 && m.CPU.Trace == nil && float64(m.NowNS)/1e9 >= *traceFrom {
			m.CPU.Trace = func(c *arm.CPU, pc, insn uint32, thumb bool) {
				ring[n&255] = pc
				n++
				if (pc == 0xffff0004 || pc == 0xffff000c) && !stopped {
					stopped = true
					fmt.Fprintf(os.Stderr, "\nexception vector %08x; the last instructions:\n", pc)
					for i := max(0, n-200); i < n; i++ {
						fmt.Fprintf(os.Stderr, "%08x ", ring[i&255])
					}
					fmt.Fprintf(os.Stderr, "\nr0-r3 %x %x %x %x lr %x sp %x cpsr mode %x DFAR %x DFSR %x IFAR %x IFSR %x SCTLR %x\n", c.R[0], c.R[1], c.R[2], c.R[3], c.R[14], c.R[13], c.Mode, c.DFAR, c.DFSR, c.IFAR, c.IFSR, c.SCTLR)
				}
			}
		}
		m.Run(10000000)
	}
	if *logbuf {
		// the kernel's printk buffer, for when the console says nothing
		if i := bytes.Index(m.RAM, []byte("<5>Linux version")); i >= 0 {
			end := i
			for end < len(m.RAM) && end < i+1<<17 && m.RAM[end] != 0 {
				end++
			}
			os.Stderr.Write(m.RAM[i:end])
		}
	}
	if m.CPU.Trace != nil && !stopped {
		fmt.Fprintf(os.Stderr, "\nthe last instructions traced:\n")
		for i := max(0, n-200); i < n; i++ {
			fmt.Fprintf(os.Stderr, "%08x ", ring[i&255])
		}
		c := m.CPU
		fmt.Fprintf(os.Stderr, "\nr0-r3 %x %x %x %x lr %x sp %x mode %x DFAR %x DFSR %x IFAR %x IFSR %x SCTLR %x\n", c.R[0], c.R[1], c.R[2], c.R[3], c.R[14], c.R[13], c.Mode, c.DFAR, c.DFSR, c.IFAR, c.IFSR, c.SCTLR)
	}
	if *dump != "" {
		var va, n uint32
		var file string
		fmt.Sscanf(strings.ReplaceAll(*dump, ",", " "), "%x %x %s", &va, &n, &file)
		b := make([]byte, n)
		for i := range b {
			b[i], _ = m.CPU.PeekVirt(va + uint32(i))
		}
		os.WriteFile(file, b, 0o644)
	}
	fmt.Fprint(os.Stderr, m.DispState())
	fmt.Fprintf(os.Stderr, "ppu frames: %d\n", m.PPUFrames())
	if *ppuDump != "" {
		b := make([]byte, 0, 4*len(m.PPURegs()))
		for _, v := range m.PPURegs() {
			b = binary.LittleEndian.AppendUint32(b, v)
		}
		os.WriteFile(*ppuDump+".regs", b, 0o644)
		os.WriteFile(*ppuDump+".ram", m.RAM, 0o644)
	}
	if *shots != "" {
		pix := make([]uint32, gpl32900.ScreenW*gpl32900.ScreenH)
		m.Frame(pix)
		img := image.NewRGBA(image.Rect(0, 0, gpl32900.ScreenW, gpl32900.ScreenH))
		for i, c := range pix {
			img.Set(i%gpl32900.ScreenW, i/gpl32900.ScreenW, color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255})
		}
		f, _ := os.Create(*shots + ".png")
		png.Encode(f, img)
		f.Close()
	}
	fmt.Fprint(os.Stderr, m.DebugState())
	fmt.Fprintf(os.Stderr, "\n%.1f emulated s in %v, %d instructions, pc=%08x\n", float64(m.NowNS)/1e9, time.Since(t0), m.CPU.Insns, m.CPU.R[15])
}
