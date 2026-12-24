// arcadehead runs an arcade game without a window, by itself or with the
// AI Player at the controls, and saves pictures.
//
//	arcadehead -game hotd.zip -frames 6000 -ai -shot 300 -out shots -objects 600
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime/pprof"
	"time"

	"leapemu/systems/arcade"
)

func main() {
	game := flag.String("game", "", "the game's ROM set (.zip)")
	frames := flag.Int("frames", 3600, "frames to run")
	ai := flag.Bool("ai", false, "let the AI Player play")
	shot := flag.Int("shot", 0, "save a picture every this many frames")
	from := flag.Int("from", 0, "the first frame to save or describe")
	out := flag.String("out", ".", "folder for the pictures")
	objects := flag.Int("objects", 0, "print what the AI Player sees every this many frames")
	marks := flag.Bool("marks", false, "ring the heads the AI Player sees")
	seed := flag.Uint64("seed", 0, "the AI Player's luck (0: different every time)")
	load := flag.String("load", "", "begin from a state saved by -hurt")
	hurt := flag.Bool("hurt", false, "when the AI Player loses a life, save the pictures before it and a state")
	learn := flag.String("learn", "", "file where the AI Player keeps what it learns")
	prof := flag.String("cpuprofile", "", "write a CPU profile")
	flag.Parse()
	if *prof != "" {
		f, err := os.Create(*prof)
		if err == nil {
			pprof.StartCPUProfile(f)
			defer pprof.StopCPUProfile()
		}
	}
	die := func(err error) {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	set := arcade.Find(*game)
	if set == nil {
		die(fmt.Errorf("%s is not a ROM set Hopper knows", *game))
	}
	rs, err := set.LoadZip(*game)
	die(err)
	g, err := set.New(rs, set.Dips)
	die(err)
	var p *arcade.AutoPlayer
	if *ai {
		if a, ok := g.(arcade.AIGame); ok {
			p, _ = a.NewAI().(*arcade.AutoPlayer)
		}
		if p == nil {
			die(fmt.Errorf("the AI Player doesn't know %s", set.Title))
		}
		if b, err := os.ReadFile(*learn); err == nil {
			die(p.Learn(b))
		}
		if *seed != 0 {
			p.Seed(*seed)
		}
		g = p
	}
	if *load != "" {
		b, err := os.ReadFile(*load)
		die(err)
		s, ok := g.(arcade.Snapshotter)
		if !ok {
			die(fmt.Errorf("%s has no save states", set.Title))
		}
		die(s.Restore(b))
	}
	die(os.MkdirAll(*out, 0o755))
	var pix []byte
	picture := func(name string) {
		var w, h int
		pix, w, h = g.Screen(pix)
		im := &image.RGBA{Pix: pix, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
		if p != nil && *marks {
			for _, m := range p.Marks() {
				ring(im, m)
			}
		}
		o, err := os.Create(filepath.Join(*out, name))
		die(err)
		die(png.Encode(o, im))
		die(o.Close())
	}
	// -hurt: the last few pictures, and two states to go back to
	const every = 12
	var recent []string
	var states [2][]byte
	lives := 0
	start := time.Now()
	for f := 1; f <= *frames; f++ {
		g.RunFrame(arcade.Input{})
		g.TakeAudio()
		if f < *from {
			continue
		}
		if p != nil && *objects > 0 && f%*objects == 0 {
			fmt.Print(p.Describe())
		}
		if *shot > 0 && f%*shot == 0 {
			picture(fmt.Sprintf("%06d.png", f))
		}
		if p != nil && *hurt {
			if f%every == 0 {
				n := fmt.Sprintf("recent%d.png", f/every%6)
				picture(n)
				if recent = append(recent, n); len(recent) > 6 {
					recent = recent[1:]
				}
			}
			if f%150 == 0 {
				states[0], states[1] = states[1], g.(arcade.Snapshotter).Snapshot(states[0][:0])
			}
			n, playing := p.Lives()
			if playing && n < lives {
				fmt.Printf("hurt at frame %d, %d lives\n%s", f, n, p.Describe())
				for i, r := range recent {
					b, err := os.ReadFile(filepath.Join(*out, r))
					die(err)
					die(os.WriteFile(filepath.Join(*out, fmt.Sprintf("hurt%06d-%d.png", f, i)), b, 0o644))
				}
				if states[0] != nil {
					die(os.WriteFile(filepath.Join(*out, fmt.Sprintf("hurt%06d.state", f)), states[0], 0o644))
				}
			}
			lives = n
		}
	}
	el := time.Since(start).Seconds()
	fmt.Printf("%d frames in %.1f s, %.0f%% of the game's speed\n", *frames, el, float64(*frames)/g.FrameRate()/el*100)
	if p != nil {
		fmt.Print(p.Describe())
		if *learn != "" {
			die(os.WriteFile(*learn, p.Lessons(), 0o644))
		}
	}
}

// ring draws a square round a head: yellow, or red for the one aimed at.
func ring(im *image.RGBA, m arcade.Mark) {
	c := color.RGBA{255, 255, 0, 255}
	if m.Aimed {
		c = color.RGBA{255, 0, 0, 255}
	}
	x0, y0, x1, y1 := int(m.X-m.R), int(m.Y-m.R), int(m.X+m.R), int(m.Y+m.R)
	for x := x0; x <= x1; x++ {
		im.Set(x, y0, c)
		im.Set(x, y1, c)
	}
	for y := y0; y <= y1; y++ {
		im.Set(x0, y, c)
		im.Set(x1, y, c)
	}
}
