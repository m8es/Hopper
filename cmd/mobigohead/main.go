// Command mobigohead runs a MobiGo headless, for testing: it can print a
// state trace (to compare with the reference emulator) and save frames.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strings"

	"leapemu/systems/gpl16250"
)

func fnv(p []uint16) uint64 {
	h := uint64(1469598103934665603)
	for _, v := range p {
		h ^= uint64(v)
		h *= 1099511628211
	}
	return h
}

func must(p string) []byte {
	if p == "" {
		return nil
	}
	b, err := os.ReadFile(p)
	if err != nil {
		log.Fatal(err)
	}
	return b
}

func main() {
	fw := flag.String("fw", "", "folder with internalrom.bin, spi.bin and nand.bin (MobiGo 2)")
	m1 := flag.String("m1", "", "MobiGo 1 ROM (instead of -fw)")
	cart := flag.String("cart", "", "cartridge")
	steps := flag.Uint64("steps", 1e8, "instructions to run")
	trace := flag.Uint64("trace", 0, "print state every N instructions")
	every := flag.Uint64("frames", 0, "save a frame every N instructions")
	out := flag.String("out", "/tmp/mg", "frame file prefix")
	jumps := flag.Int("jumps", 0, "print the first N jumps into the banked window (0x200000 and up)")
	jumpsAfter := flag.Uint64("jumpsafter", 0, "start the jump log after this many instructions")
	lenient := flag.Bool("lenient", false, "treat undefined ALU operations as no-ops")
	tap := flag.String("tap", "", "touch the screen: x,y@instruction[;x,y@instruction...]")
	hold := flag.Uint64("hold", 3000000, "instructions each touch is held for")
	prof := flag.String("cpuprofile", "", "write a CPU profile here")
	flag.Parse()
	if *prof != "" {
		f, err := os.Create(*prof)
		if err != nil {
			log.Fatal(err)
		}
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}

	f := gpl16250.Firmware{Cart: must(*cart)}
	if *m1 != "" {
		f.BoardROM = must(*m1)
	} else {
		f.InternalROM = must(filepath.Join(*fw, "internalrom.bin"))
		f.SPI = must(filepath.Join(*fw, "spi.bin"))
		f.NAND = must(filepath.Join(*fw, "nand.bin"))
	}
	m, err := gpl16250.New(f)
	if err != nil {
		log.Fatal(err)
	}
	b, c := m.Bus, m.CPU
	c.LenientALU = *lenient
	type touch struct {
		x, y int
		at   uint64
	}
	var taps []touch
	for _, t := range strings.Split(*tap, ";") {
		var tt touch
		if _, err := fmt.Sscanf(t, "%d,%d@%d", &tt.x, &tt.y, &tt.at); err == nil {
			taps = append(taps, tt)
		}
	}
	n := 0
	for i := uint64(1); i <= *steps; i++ {
		pc0 := c.LPC()
		m.Step()
		if *jumps > 0 && i > *jumpsAfter {
			if pc := c.LPC(); (pc >= 0x200000) != (pc0 >= 0x200000) {
				fmt.Printf("jump %06x -> %06x at %d bank=%04x mcs=%04x %04x %04x %04x\n", pc0, pc, i, b.MMIO[0x7810-0x7000],
					b.MMIO[0x7820-0x7000], b.MMIO[0x7821-0x7000], b.MMIO[0x7822-0x7000], b.MMIO[0x7823-0x7000])
				*jumps--
			}
		}
		if len(m.Audio.Out) > 1<<22 {
			m.Audio.Out = m.Audio.Out[:0]
		}
		for _, t := range taps {
			if i == t.at {
				ax := uint16(0x0e80 - t.x*(0x0e80-0x0186)/319)
				ay := uint16(0x0d5c - t.y*(0x0d5c-0x02b6)/239)
				if *m1 != "" {
					ax, ay = gpl16250.MobiGo1Touch(int(t.x), int(t.y))
				}
				b.SetTouch(true, ax, ay)
			} else if i == t.at+*hold {
				b.SetTouch(false, 0, 0)
			}
		}
		if c.Fault != nil {
			log.Fatalf("after %d instructions: %v", i, c.Fault)
		}
		if *trace != 0 && i%*trace == 0 {
			fmt.Printf("%d pc=%06x sp=%x r=%x,%x,%x,%x bp=%x sr=%x fr=%x cyc=%d mem=%016x mmio=%016x snd=%016x sd=%016x\n",
				i, c.LPC(), c.R[0], c.R[1], c.R[2], c.R[3], c.R[4], c.R[5], c.R[6], c.FR(), b.Cycles,
				fnv(b.Mem), fnv(b.MMIO[:]), fnv(b.SoundRAM[:]), fnv(b.SDRAM))
		}
		if *every != 0 && i%*every == 0 {
			var sum float64
			for _, v := range m.Audio.Out {
				sum += float64(v) * float64(v)
			}
			rms := 0.0
			if len(m.Audio.Out) > 0 {
				rms = math.Sqrt(sum / float64(len(m.Audio.Out)))
			}
			fmt.Printf("frame %d at %d: sound rms %.0f\n", n, i, rms)
			m.Audio.Out = m.Audio.Out[:0]
			m.Video.Compose(b, c, false)
			img := image.NewRGBA(image.Rect(0, 0, gpl16250.W, gpl16250.H))
			for p, v := range m.Video.Pixels {
				img.Set(p%gpl16250.W, p/gpl16250.W, color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255})
			}
			fo, _ := os.Create(fmt.Sprintf("%s_%04d.png", *out, n))
			png.Encode(fo, img)
			fo.Close()
			n++
		}
	}
}
