// flashhead plays a Flash movie without a window: it runs it for some time,
// with scripted input, saves pictures and sound, and says how fast it went.
//
//	flashhead -secs 10 -shot out.png movie.swf
//	flashhead -secs 20 -in "2:click 275,200 5:down 39 6:up 39" -every 1 -shot out-%03d.png movie.swf
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"leapemu/systems/flash"
)

type input struct {
	at   float64
	what string
	arg  string
}

func main() {
	secs := flag.Float64("secs", 5, "how long to run, in the movie's time")
	shot := flag.String("shot", "", "picture to save at the end, or with -every (then with %d in it)")
	every := flag.Float64("every", 0, "save a picture this often, in seconds")
	in := flag.String("in", "", "input: time:what arg ..., with move x,y  click x,y  press  release  down key  up key  text words")
	ticks := flag.Int("ticks", 0, "instead of -secs: this many of the movie's own frames")
	scale := flag.Float64("scale", 1, "pixels for each of the movie's pixels")
	wav := flag.String("wav", "", "sound file to save")
	url := flag.String("url", "", "the address the movie believes it is at")
	seed := flag.Uint64("seed", 1, "for chance")
	quiet := flag.Bool("q", false, "don't show the movie's log")
	draw := flag.Bool("draw", true, "draw every frame, as when it is played")
	check := flag.Bool("states", false, "check save states: halfway, save, run on, go back, run again, compare")
	look := flag.Bool("look", false, "say at the end what is on the stage")
	vars := flag.String("vars", "", "variables to read at the end, with commas between (_root.score,_root.hero._x)")
	flag.Parse()
	die := func(err error) {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	b, err := os.ReadFile(flag.Arg(0))
	die(err)
	var script []input
	words := strings.Fields(*in)
	for i := 0; i < len(words); i++ {
		t, what, ok := strings.Cut(words[i], ":")
		at, err := strconv.ParseFloat(t, 64)
		if !ok || err != nil {
			die(fmt.Errorf("-in: %q is not time:what", words[i]))
		}
		e := input{at: at, what: what}
		if i+1 < len(words) && !strings.Contains(words[i+1], ":") {
			i++
			e.arg = words[i]
		}
		script = append(script, e)
		if what == "click" {
			script = append(script, input{at: at + 0.1, what: "release"})
		}
	}
	sort.SliceStable(script, func(i, j int) bool { return script[i].at < script[j].at })
	flash.CacheDir = filepath.Join(os.TempDir(), "hopper-flash")
	t0 := time.Now()
	dir := filepath.Dir(flag.Arg(0))
	m, err := flash.New(b, flash.Options{URL: *url, Scale: *scale, Seed: *seed, Start: time.Unix(1700000000, 0),
		File: func(u string) ([]byte, bool) {
			b, err := os.ReadFile(filepath.Join(dir, filepath.Base(u)))
			return b, err == nil
		},
		Log: func(s string) {
			if !*quiet {
				fmt.Println("  |", s)
			}
		}})
	die(err)
	w, h := m.Size()
	fmt.Printf("%dx%d, %g frames a second, ready in %v\n", w, h, m.FPS(), time.Since(t0).Round(time.Millisecond))
	var pcm, pix []byte
	save := func(name string) {
		pix, _ = m.Picture(pix)
		f, err := os.Create(name)
		die(err)
		die(png.Encode(f, &image.NRGBA{Pix: pix, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}))
		die(f.Close())
	}
	if *ticks > 0 && m.FPS() > 0 {
		*secs = (float64(*ticks) + 0.05) / m.FPS()
	}
	n := int(math.Ceil(*secs * 60))
	step := int(*every * 60)
	do := func(e input) {
		x, y, _ := strings.Cut(e.arg, ",")
		fx, _ := strconv.ParseFloat(x, 64)
		fy, _ := strconv.ParseFloat(y, 64)
		switch e.what {
		case "move":
			m.MouseMove(fx, fy)
		case "click":
			m.MouseMove(fx, fy)
			m.MouseButton(flash.Left, true)
		case "press", "release":
			m.MouseButton(flash.Left, e.what == "press")
		case "down", "up":
			m.Key(int(fx), e.what == "down")
		case "text":
			for _, c := range e.arg {
				m.Text(c)
			}
		default:
			die(fmt.Errorf("-in: don't know %q", e.what))
		}
	}
	var run, drawn, slowest time.Duration
	frames := 0
	part := func(from, to int) {
		next := 0
		for next < len(script) && script[next].at*60 < float64(from) {
			next++
		}
		for i := from; i < to; i++ {
			for next < len(script) && script[next].at*60 <= float64(i) {
				do(script[next])
				next++
			}
			t := time.Now()
			pcm = append(pcm, m.RunTick(*wav == "" && !*check)...)
			a := time.Since(t)
			run += a
			if *draw {
				t = time.Now()
				var ch bool
				pix, ch = m.Picture(pix)
				if ch {
					frames++
				}
				d := time.Since(t)
				drawn += d
				a += d
			}
			slowest = max(slowest, a)
			if step > 0 && i%step == 0 && *shot != "" {
				save(fmt.Sprintf(*shot, i/step))
			}
		}
	}
	if *check {
		part(0, n/2)
		t := time.Now()
		s := m.Snapshot(nil)
		took := time.Since(t)
		pcm = nil
		part(n/2, n)
		a, ap := string(pcm), string(pix)
		t = time.Now()
		die(m.Restore(s))
		back := time.Since(t)
		pcm = nil
		part(n/2, n)
		fmt.Printf("save state in %v, back in %v; sound the same: %v, picture the same: %v\n", took, back, a == string(pcm), ap == string(pix))
		if a != string(pcm) || ap != string(pix) {
			os.Exit(1)
		}
	} else {
		part(0, n)
	}
	if *shot != "" && step == 0 {
		save(*shot)
	}
	if *wav != "" {
		die(os.WriteFile(*wav, append(wavHead(len(pcm)), pcm...), 0o644))
	}
	if *vars != "" {
		names := strings.Split(*vars, ",")
		for i, v := range m.Values(names...) {
			fmt.Printf("%s = %s\n", names[i], v)
		}
	}
	if *look {
		for _, t := range m.Stage() {
			fmt.Printf("%s%s %q %s  %.0f,%.0f to %.0f,%.0f  frame %d  alpha %.2f  %s\n", strings.Repeat("  ", t.Deep),
				t.Kind, t.Name, t.Class, t.X0, t.Y0, t.X1, t.Y1, t.Frame, t.Alpha, t.Text)
		}
	}
	fmt.Printf("%.1f s of the movie in %v (running %v, drawing %v for %d pictures, the slowest tick %v)\n",
		*secs, (run + drawn).Round(time.Millisecond), run.Round(time.Millisecond), drawn.Round(time.Millisecond), frames, slowest.Round(time.Millisecond))
}

func wavHead(n int) []byte {
	le := func(v, size int) []byte {
		b := make([]byte, size)
		for i := range b {
			b[i] = byte(v >> (8 * i))
		}
		return b
	}
	var b []byte
	for _, p := range [][]byte{[]byte("RIFF"), le(36+n, 4), []byte("WAVEfmt "), le(16, 4), le(1, 2), le(2, 2),
		le(flash.SampleRate, 4), le(flash.SampleRate*4, 4), le(4, 2), le(16, 2), []byte("data"), le(n, 4)} {
		b = append(b, p...)
	}
	return b
}
