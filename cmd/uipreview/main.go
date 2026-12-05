// uipreview renders each page of the interface to PNG files for review.
//
//	uipreview <appdir> <outdir> [scale] [on]
//
// With "on" it also turns the tablet on and renders the play window.
package main

import (
	"fmt"
	"os"
	"time"

	"leapemu/ui"
)

func main() {
	dir := os.Args[1]
	out := os.Args[2]
	scale := 1.0
	if len(os.Args) > 3 {
		fmt.Sscanf(os.Args[3], "%g", &scale)
	}
	a := ui.NewApp(dir, scale)
	a.OpenPlay = func(string) { a.PlayOpen = true }
	a.ClosePlay = func() { a.PlayOpen = false }
	c := ui.NewCanvas(int(1180*scale), int(740*scale))
	a.MouseMove(int(520*scale), int(330*scale)) // hover a card
	a.Draw(c)
	if len(os.Args) > 4 && os.Args[4] == "toast" {
		a.Toast("This cartridge file looks badly dumped: data bit 7 is almost always 0, so the game will likely freeze or glitch. Clean the cartridge's contacts and dump it again.")
		a.Draw(c)
		os.WriteFile(out+"/toast.png", c.PNG(), 0o644)
		return
	}
	if len(os.Args) > 4 && os.Args[4] == "clickstart" {
		// Play window with a ClickStart: pointer onto the picture, a key, a click.
		a.Launch("clickstart", "Learning Carnival (UK).zip", "Learning Carnival (UK)")
		time.Sleep(16 * time.Second)
		p := ui.NewCanvas(int(700*scale), int(600*scale))
		a.DrawPlay(p)
		x, y, w, h := a.ScreenRect()
		mx, my := x+w*85/320, y+h*115/240
		a.PlayMouseMove(mx, my)
		time.Sleep(3 * time.Second)
		a.PlayMouseDown(mx, my)
		time.Sleep(200 * time.Millisecond)
		a.PlayMouseUp(mx, my)
		time.Sleep(10 * time.Second)
		a.KeyEvent(0x74, true, false) // F5: quick save
		a.KeyEvent(0x74, false, false)
		time.Sleep(time.Second)
		a.Tick()
		a.DrawPlay(p)
		os.WriteFile(out+"/play.png", p.PNG(), 0o644)
	} else if len(os.Args) > 4 && os.Args[4] == "mobigo2" {
		// Play window with a MobiGo 2: wait for the menu, tap an icon, save.
		a.Launch("mobigo2", "", "MobiGo 2")
		time.Sleep(20 * time.Second)
		p := ui.NewCanvas(int(700*scale), int(600*scale))
		a.DrawPlay(p)
		a.PlayMouseDown(int(700*scale)-int(20*scale), int(600*scale)-int(22*scale)) // pull the tilt pad down and right
		a.PlayMouseMove(int(700*scale), int(600*scale))
		a.DrawPlay(p)
		os.WriteFile(out+"/menu.png", p.PNG(), 0o644)
		a.PlayMouseUp(0, 0)
		x, y, w, h := a.ScreenRect()
		mx, my := x+w*160/320, y+h*200/240 // the paint icon
		a.PlayMouseDown(mx, my)
		time.Sleep(200 * time.Millisecond)
		a.PlayMouseUp(mx, my)
		time.Sleep(8 * time.Second)
		a.KeyEvent(0x74, true, false) // F5: quick save
		a.KeyEvent(0x74, false, false)
		time.Sleep(2 * time.Second)
		a.Tick()
		a.DrawPlay(p)
		os.WriteFile(out+"/play.png", p.PNG(), 0o644)
	} else if len(os.Args) > 4 && os.Args[4] == "ixl" {
		// Play window with an iXL: pick the child on the name list, then the menu.
		a.Launch("ixl", "", "iXL")
		p := ui.NewCanvas(int(700*scale), int(600*scale))
		time.Sleep(20 * time.Second)
		a.Tick()
		a.DrawPlay(p)
		os.WriteFile(out+"/names.png", p.PNG(), 0o644)
		time.Sleep(55 * time.Second)
		x, y, w, h := a.ScreenRect()
		mx, my := x+w*35/320, y+h*150/240 // the first child
		a.PlayMouseDown(mx, my)
		time.Sleep(200 * time.Millisecond)
		a.PlayMouseUp(mx, my)
		time.Sleep(12 * time.Second)
		a.Tick()
		a.DrawPlay(p)
		os.WriteFile(out+"/play.png", p.PNG(), 0o644)
	} else if len(os.Args) > 4 && os.Args[4] == "vreader" {
		// Play window with a V.Reader and a book: open it, save, load.
		cart := ""
		if len(os.Args) > 5 {
			cart = os.Args[5]
		}
		a.Launch("vreader", cart, "V.Reader")
		time.Sleep(25 * time.Second)
		p := ui.NewCanvas(int(700*scale), int(600*scale))
		a.DrawPlay(p)
		os.WriteFile(out+"/menu.png", p.PNG(), 0o644)
		x, y, w, h := a.ScreenRect()
		mx, my := x+w*208/480, y+h*113/272 // the book on the menu
		a.PlayMouseDown(mx, my)
		time.Sleep(200 * time.Millisecond)
		a.PlayMouseUp(mx, my)
		time.Sleep(10 * time.Second)
		a.KeyEvent(0x74, true, false) // F5: quick save
		a.KeyEvent(0x74, false, false)
		time.Sleep(4 * time.Second)
		a.Tick()
		a.DrawPlay(p)
		os.WriteFile(out+"/saved.png", p.PNG(), 0o644)
		a.KeyEvent(0x1B, true, false) // Esc: Exit
		a.KeyEvent(0x1B, false, false)
		time.Sleep(3 * time.Second)
		a.KeyEvent(0x76, true, false) // F7: quick load
		a.KeyEvent(0x76, false, false)
		time.Sleep(3 * time.Second)
		a.Tick()
		a.DrawPlay(p)
		os.WriteFile(out+"/play.png", p.PNG(), 0o644)
	} else if len(os.Args) > 4 {
		a.Launch("leappad2", "", "LeapPad2")
		time.Sleep(22 * time.Second)
		p := ui.NewCanvas(int(520*scale), int(820*scale))
		a.DrawPlay(p)
		os.WriteFile(out+"/play.png", p.PNG(), 0o644)
	}
	for p := 0; p < 10; p++ {
		a.SetPage(p)
		a.Draw(c)
		os.WriteFile(fmt.Sprintf("%s/page%d.png", out, p), c.PNG(), 0o644)
	}
	a.SetPage(0)
	for _, r := range "dora" {
		a.Char(r)
	}
	a.Draw(c)
	os.WriteFile(out+"/search.png", c.PNG(), 0o644)
	a.Char(27)
	// notes: open the first "i" mark of a few pages
	for _, t := range []struct {
		page, x, y int
		name       string
	}{{4, 0, 0, "note-setup"}, {5, 0, 0, "note-dump"}, {3, 0, 0, "note-settings"}} {
		a.SetPage(t.page)
		a.Draw(c)
		if a.ClickNote(t.name[5:]) {
			a.Draw(c)
			os.WriteFile(fmt.Sprintf("%s/%s.png", out, t.name), c.PNG(), 0o644)
		}
	}
	os.WriteFile(out+"/icon.png", ui.IconPNG(256), 0o644)
	a.PowerOff()
}
