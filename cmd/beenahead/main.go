// Command beenahead runs an Advanced Pico Beena without a window, saving
// pictures of the screen, for testing.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"strconv"

	"leapemu/core/arm"
	"strings"
	"time"

	"leapemu/systems/beena"
)

func main() {
	bios := flag.String("bios", "", "9h0-0008.bios.ic1")
	cart := flag.String("cart", "", "cartridge dump")
	frames := flag.Int("frames", 600, "frames to run")
	every := flag.Int("every", 120, "save shot-N.png every this many frames (0: only the last)")
	page := flag.Int("page", 0, "storybook page open (0 closed)")
	taps := flag.String("tap", "", "pen touches on the screen, \"x,y@frame;...\" (704 x 480), each held 6 frames")
	pages := flag.String("pages", "", "page changes, \"page@frame;...\"")
	flag.Parse()
	b, err := os.ReadFile(*bios)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	var c []byte
	if *cart != "" {
		if c, err = os.ReadFile(*cart); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	}
	m := beena.New(b, c)
	if os.Getenv("FIXTIME") != "" {
		t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
		m.Now = func() time.Time { return t0.Add(time.Duration(m.Frames) * time.Second / 60) }
	}
	m.Page = *page
	fmt.Println("cart:", m.CartTitle())
	t0 := time.Now()
	type ev struct{ x, y, f int }
	var tv []ev
	for _, p := range strings.Split(*taps, ";") {
		var e ev
		if _, err := fmt.Sscanf(p, "%d,%d@%d", &e.x, &e.y, &e.f); err == nil {
			tv = append(tv, e)
		}
	}
	pv := map[int]int{}
	for _, p := range strings.Split(*pages, ";") {
		var pg, f int
		if _, err := fmt.Sscanf(p, "%d@%d", &pg, &f); err == nil {
			pv[f] = pg
		}
	}
	for f := 1; f <= *frames; f++ {
		m.PenDown = false
		for _, e := range tv {
			if f >= e.f && f < e.f+6 {
				m.PenX, m.PenY, m.PenDown = float64(e.x)/beena.ScreenW, float64(e.y)/beena.ScreenH, true
			}
		}
		if pg, ok := pv[f]; ok {
			m.Page = pg
		}
		if tf, _ := strconv.Atoi(os.Getenv("TRACEFRAME")); tf == f {
			tw, _ := os.Create("trace.txt")
			defer tw.Close()
			m.CPU.Trace = func(c *arm.CPU, pc, insn uint32, thumb bool) {
				fmt.Fprintf(tw, "%08x %08x %08x %08x %08x %08x\n", pc, insn, c.R[0], c.R[1], c.R[2], c.R[3])
			}
		} else {
			m.CPU.Trace = nil
		}
		m.RunFrame()
		if (*every > 0 && f%*every == 0) || f == *frames {
			save(fmt.Sprintf("shot-%04d.png", f), m.Frame)
			fmt.Printf("frame %d pc=%08x T=%v mode=%x insns=%d vctl=%08x\n", f, m.CPU.R[15], m.CPU.T, m.CPU.Mode, m.Insns, m.VReg(0x10))
		}
	}
	el := time.Since(t0)
	fmt.Printf("%d frames in %v (%.1f%% of real speed)\n", *frames, el, float64(*frames)/60/el.Seconds()*100)
}

func save(name string, pix []uint32) {
	img := image.NewRGBA(image.Rect(0, 0, beena.ScreenW, beena.ScreenH))
	for i, p := range pix {
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = byte(p>>16), byte(p>>8), byte(p), 255
	}
	f, _ := os.Create(name)
	png.Encode(f, img)
	f.Close()
}
