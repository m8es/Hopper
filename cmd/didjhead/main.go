// didjhead runs the LeapFrog Didj (systems/lf1000) headlessly and prints its
// serial console, for bringing up the emulation.
//
//	didjhead -nand didj_nand.bin -secs 20 [-io]
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"runtime/pprof"
	"strings"

	"leapemu/systems/lf1000"
	"leapemu/systems/lf2000"
)

func main() {
	nand := flag.String("nand", "", "raw dump of the Didj's flash (2048-byte pages + 64 spare bytes)")
	kernel := flag.String("kernel", "", "kernel.bin (default: the one in the flash dump's Kernel0)")
	secs := flag.Float64("secs", 10, "emulated seconds to run")
	io := flag.Bool("io", false, "log the first use of each register")
	cmd := flag.String("append", "", "kernel command line (default: the boot loader's)")
	typeIn := flag.String("type", "", "text typed on the serial console")
	typeAt := flag.Float64("typeat", 8, "when to type it (emulated seconds)")
	shots := flag.Float64("shots", 0, "save the screen to didj-N.png every this many emulated seconds")
	trace := flag.String("trace", "", "log every access to this block (AUDIO, DMA, ...)")
	press := flag.String("press", "", "buttons, \"name@seconds;...\", each held for 0.2 s (A, B, Up, Home...)")
	cart := flag.String("cart", "", "cartridge file to insert at power-on")
	gl := flag.Bool("gl", true, "replace the system's OpenGL library with Hopper's stand-in")
	gltrace := flag.Bool("gltrace", false, "log OpenGL calls")
	prof := flag.String("cpuprofile", "", "write a CPU profile here")
	mach := flag.Uint("mach", 0, "machine number for the kernel (0: the Didj's; 2028: the Leapster Explorer's)")
	saveNand := flag.String("savenand", "", "write the flash here at the end (Hopper's storage format; -nand reads it back)")
	ramDump := flag.String("ramdump", "", "write the RAM here at the end")
	flag.Parse()
	if *prof != "" {
		f, _ := os.Create(*prof)
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}
	if *trace != "" {
		lf1000.TraceRegs = func(off uint32) bool { return lf1000.BlockName(off) == *trace }
	}
	m := lf1000.New()
	if *mach == lf1000.ExplorerMachID {
		m = lf1000.NewRAM(lf1000.ExplorerRAMSize)
	}
	m.Console = os.Stdout
	if *io {
		m.Debug = os.Stderr
	}
	if *cmd != "" {
		m.Cmdline = *cmd
	}
	img, err := os.ReadFile(*nand)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	id := []byte{0x2C, 0xDA, 0x80, 0x15, 0x50}
	if len(img) == 2*276824064 {
		id = []byte{0x2C, 0xDC, 0x90, 0x95, 0x56} // a 512 MB Micron chip
	}
	if len(img) > 2 && img[0] == 0x1f && img[1] == 0x8b { // saved with -savenand
		id = []byte{0x2C, 0xDC, 0x90, 0x95, 0x56}
		m.Flash = lf2000.NewNANDImage(id, 2048, 64, 64, nil)
		m.Flash.Pages = 262144
		if err := m.Flash.Load(bytes.NewReader(img)); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	} else {
		m.Flash = lf2000.NewNANDImage(id, 2048, 64, 64, img)
	}
	if *gl {
		if ch, err := lf1000.InstallGL(m.Flash); err != nil {
			fmt.Println("installing the OpenGL stand-in:", err)
		} else if ch {
			fmt.Fprintln(os.Stderr, "OpenGL stand-in installed")
		}
	}
	if *gltrace {
		m.GLTrace = os.Stderr
	}
	var k []byte
	if *kernel != "" {
		k, err = os.ReadFile(*kernel)
	} else {
		k = m.FlashData(0x200000, 0x200000)
	}
	if err == nil {
		err = m.LoadKernel(k)
	}
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	if *cart != "" {
		b, err := os.ReadFile(*cart)
		if err == nil {
			if *mach == lf1000.ExplorerMachID {
				var c *lf2000.NAND
				if c, err = lf1000.NewExplorerCart(b); err == nil {
					m.InsertExplorerCart(c)
				}
			} else {
				var c *lf1000.CartNAND
				if c, err = lf1000.NewCartNAND(b); err == nil {
					m.InsertCart(c)
				}
			}
		}
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	}
	m.MachID = uint64(*mach)
	if *mach == lf1000.ExplorerMachID {
		m.CPU.SetStaleSection(0xfc000000, 0xc0000000)
		m.CPU.SetRAMMirror(0x80000000)
	}
	m.Boot()
	hist := map[uint32]int{}
	next := *shots
	for t := 0.0; t < *secs; t += 0.01 {
		m.Run(10e6)
		if *typeIn != "" && t >= *typeAt {
			m.ConsoleInput([]byte(strings.ReplaceAll(*typeIn, `\n`, "\n")))
			*typeIn = ""
		}
		for _, p := range strings.Split(*press, ";") {
			var name string
			var at float64
			if i := strings.Index(p, "@"); i > 0 {
				name = p[:i]
				fmt.Sscanf(p[i+1:], "%g", &at)
				if t >= at && t < at+0.01 {
					m.SetButton(name, true)
				}
				if t >= at+0.2 && t < at+0.21 {
					m.SetButton(name, false)
				}
			}
		}
		if *shots > 0 && t >= next {
			next += *shots
			saveShot(m, fmt.Sprintf("didj-%03d.png", int(t+0.5)))
		}
		if t > *secs*0.8 {
			hist[m.CPU.R[15]&^0xff]++
		}
	}
	for pc, n := range hist {
		if n > 3 {
			fmt.Fprintf(os.Stderr, "PC %08x %d\n", pc, n)
		}
	}
	m.DumpDisplayRegs(os.Stderr)
	if *saveNand != "" {
		f, _ := os.Create(*saveNand)
		m.Flash.Save(f)
		f.Close()
	}
	if *ramDump != "" {
		os.WriteFile(*ramDump, m.RAM, 0o644)
	}
	c := m.CPU
	fmt.Fprintf(os.Stderr, "\n--- %.2fs, %d instructions, pc=%08x lr=%08x mode=%x halted=%v irq=%v\n", float64(m.NowNS)/1e9, c.Insns, c.R[15], c.R[14], c.Mode, c.Halted, c.IRQLine)
}

func saveShot(m *lf1000.Machine, name string) {
	w, h := m.ScreenSize()
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	m.Render(im.Pix, w, h)
	f, err := os.Create(name)
	if err != nil {
		return
	}
	png.Encode(f, im)
	f.Close()
}
