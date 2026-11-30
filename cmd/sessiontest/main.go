// sessiontest runs the same session the Windows program runs (including
// first-use storage setup) and saves what the Play page shows.
package main

import (
	"fmt"
	"os"
	"time"

	"leapemu/emu"
	"leapemu/ui"
)

func main() {
	dir, out := os.Args[1], os.Args[2]
	var after time.Duration = 40 * time.Second
	if len(os.Args) > 3 {
		after, _ = time.ParseDuration(os.Args[3])
	}
	a := ui.NewApp(dir, 1)
	c := ui.NewCanvas(520, 820)
	a.OpenPlay = func(string) { a.PlayOpen = true }
	a.ClosePlay = func() { a.PlayOpen = false }
	a.Launch("leappad2", a.Set.Cart, "LeapPad2")
	if a.Sess == nil {
		fmt.Println("could not power on")
		os.Exit(1)
	}
	last := -1
	t0 := time.Now()
	var doneAt time.Time
	for {
		st, _ := a.Sess.Setup()
		if st != last {
			fmt.Printf("%6.0fs stage %d\n", time.Since(t0).Seconds(), st)
			last = st
			a.DrawPlay(c)
			os.WriteFile(fmt.Sprintf("%s/stage%d.png", out, st), c.PNG(), 0o644)
			if st == 0 {
				doneAt = time.Now()
			}
		}
		if st == emu.StageFailed || (st == 0 && time.Since(doneAt) > after) {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	a.DrawPlay(c)
	os.WriteFile(out+"/final.png", c.PNG(), 0o644)
	lines := a.Sess.Console(4000)
	for _, l := range lines {
		fmt.Println(l)
	}
	a.PowerOff()
}
