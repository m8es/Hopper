// clicktest drives a ClickStart through emu.Session the way the interface
// does (pointer positions, key presses) and saves pictures, for development.
//
//	clicktest -bios clikstrt.zip [-cart game.zip] -out dir
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/emu"
)

func main() {
	bios := flag.String("bios", "", "BIOS ROM (.bin or .zip)")
	cart := flag.String("cart", "", "cartridge ROM (.bin or .zip)")
	out := flag.String("out", ".", "folder for pictures")
	mem := flag.String("mem", "", "profile memory file")
	steps := flag.String("do", "", "script: t:key=c t:click=x,y t:move=x,y t:shot=name t:code=n (raw key code), seconds of console time")
	flag.Parse()
	if *cart != "" {
		t, err := emu.ClickCartTitle(*cart)
		fmt.Printf("cartridge title %q %v\n", t, err)
	}
	s, err := emu.StartClick(*bios, *cart, *mem)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	s.SetTurbo(true)
	loud := 0
	buf := make([]byte, 1<<16)
	until := func(sec float64) {
		for s.Uptime() < time.Duration(sec*float64(time.Second)) {
			time.Sleep(2 * time.Millisecond)
			n := s.PullAudio(buf)
			for _, b := range buf[:n] {
				if b != 0 {
					loud++
				}
			}
		}
	}
	click := func(x, y int, at float64) {
		until(at)
		s.Touch(x, y, false)
		until(at + 1)
		s.Touch(x, y, true)
		until(at + 1.2)
		s.Touch(x, y, false)
	}
	shot := func(name string) {
		pix, w, h, _, _ := s.Frame()
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		copy(img.Pix, pix)
		f, _ := os.Create(filepath.Join(*out, name+".png"))
		png.Encode(f, img)
		f.Close()
	}
	key := func(r rune, at float64) {
		until(at)
		s.ClickKeys(emu.ClickKeyFor(r), 0)
		until(at + 0.1)
		s.ClickKeys(0, 0)
	}
	for _, f := range strings.Fields(*steps) {
		var t float64
		var what, arg string
		parts := strings.SplitN(f, ":", 2)
		fmt.Sscanf(parts[0], "%g", &t)
		kv := strings.SplitN(parts[1], "=", 2)
		what, arg = kv[0], kv[1]
		until(t)
		var x, y int
		fmt.Sscanf(arg, "%d,%d", &x, &y)
		switch what {
		case "key":
			key(rune(arg[0]), t)
		case "code":
			s.ClickKeys(byte(x), 0)
			until(t + 0.1)
			s.ClickKeys(0, 0)
		case "dpad":
			s.ClickDpad(byte(x))
			until(t + 0.15)
			s.ClickDpad(0)
		case "slots":
			base := int(s.ClickPeek(0x136d)) + 0xab
			n := 0
			for i := 0; i <= 0x40; i++ {
				if s.ClickPeek(base+i*29)&0x40 != 0 {
					n++
				}
			}
			fmt.Printf("%.1f s: %d object slots in use, next %d\n", t, n, s.ClickPeek(0x1237))
		case "move":
			s.Touch(x, y, false)
		case "click":
			click(x, y, t)
		case "shot":
			shot(arg)
		case "save":
			ch := make(chan error, 1)
			fmt.Println("save started:", s.SaveState(arg, "test", func(err error) { ch <- err }), <-ch)
		case "load":
			_, err := s.LoadState(arg, "test", "")
			fmt.Println("load:", err)
			if info, err := emu.ReadStateInfo(arg); err == nil {
				fmt.Printf("state info: cart %q, %.1f s, picture %dx%d\n", info.Cart, info.Uptime, info.ThumbW, info.ThumbH)
			}
		}
	}
	fmt.Println("non-zero sound bytes:", loud)
	st := s.Stats()
	fmt.Printf("uptime %v, host speed %.0f MIPS, sound buffered %d\n", s.Uptime(), st.HostMIPS, s.AudioBuffered())
	s.Stop()
}
