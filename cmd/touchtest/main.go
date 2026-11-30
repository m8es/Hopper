// touchtest drives the interface the way a user would: powers on, waits, then
// clicks on the drawn screen, to check the mouse-to-touch path end to end.
package main

import (
	"fmt"
	"os"
	"time"

	"leapemu/ui"
)

func main() {
	dir, out := os.Args[1], os.Args[2]
	a := ui.NewApp(dir, 1)
	a.Set.Rotate = 3
	c := ui.NewCanvas(1180, 740)
	a.PowerOn()
	if a.Sess == nil {
		fmt.Println("could not power on")
		os.Exit(1)
	}
	wait := func(d time.Duration) { time.Sleep(d); a.Draw(c) }
	wait(40 * time.Second)
	os.WriteFile(out+"/a.png", c.PNG(), 0o644)
	// click the US flag: panel (302,75) -> with 270 rotation, find by scanning the mapping
	click := func(px, py int) {
		// rotated (rx,ry) for rot 3: px = sw-1-ry, py = rx  => rx = py, ry = sw-1-px
		rx, ry := py, 479-px
		x := 0
		y := 0
		fmt.Sscan("0 0", &x, &y)
		sx, sy, sw, sh := a.ScreenRect()
		x, y = sx+rx*sw/272+1, sy+ry*sh/480+1
		a.MouseDown(x, y)
		time.Sleep(400 * time.Millisecond)
		a.MouseUp(x, y)
	}
	click(302, 75)
	wait(12 * time.Second)
	os.WriteFile(out+"/b.png", c.PNG(), 0o644)
	for _, l := range a.Sess.Console(25) {
		fmt.Println(l)
	}
	a.PowerOff()
}
