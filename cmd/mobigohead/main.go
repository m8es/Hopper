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
	"os"
	"path/filepath"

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
	flag.Parse()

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
	n := 0
	for i := uint64(1); i <= *steps; i++ {
		m.Step()
		if c.Fault != nil {
			log.Fatalf("after %d instructions: %v", i, c.Fault)
		}
		if *trace != 0 && i%*trace == 0 {
			fmt.Printf("%d pc=%06x sp=%x r=%x,%x,%x,%x bp=%x sr=%x fr=%x cyc=%d mem=%016x mmio=%016x snd=%016x sd=%016x\n",
				i, c.LPC(), c.R[0], c.R[1], c.R[2], c.R[3], c.R[4], c.R[5], c.R[6], c.FR(), b.Cycles,
				fnv(b.Mem), fnv(b.MMIO[:]), fnv(b.SoundRAM[:]), fnv(b.SDRAM))
		}
		if *every != 0 && i%*every == 0 {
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
