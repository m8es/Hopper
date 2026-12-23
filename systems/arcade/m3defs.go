package arcade

import "fmt"

// m3Def is a Model 3 set from the published lists (m3sets.go).
type m3Def struct {
	Name, Parent, Title, Year, Maker string
	Step                             byte
	Key                              uint32 // the 315-5881 security chip's key, if the board has one
	Input                            string // the control panel, as the lists name it
	Machine                          string
	ROMs                             []ROM
}

// m3Controls describes a driving cabinet's buttons on input register 08:
// the view buttons (in order), sequential shift up and down (-1: none),
// or an H shifter's three switches (bits 4 to 6).
type m3Controls struct {
	view     []int
	up, down int
	gear3    bool
}

var m3Driving = map[string]*m3Controls{
	"scud":     {view: []int{0, 1, 2, 3}, up: -1, down: -1, gear3: true},
	"daytona2": {view: []int{0, 1, 2, 3}, up: -1, down: -1, gear3: true},
	"lemans24": {view: []int{0, 1, 2, 3}, up: 4, down: 5},
	"dirtdvls": {view: []int{0}, up: 4, down: 5},
	"eca":      {view: []int{0}, up: 6, down: 7},
	"harley":   {view: []int{0, 1}, up: 5, down: 4},
}

func init() {
	for _, d := range m3Defs {
		d := d
		board := fmt.Sprintf("Model 3 (Step %d.%d)", d.Step>>4, d.Step&15)
		register(&Set{Name: d.Name, Title: d.Title, Year: d.Year, Maker: d.Maker, Parent: d.Parent,
			ROMs: d.ROMs, Board: board, New: func(rs Regions, dips uint32) (Game, error) {
				gm, err := newModel3(rs, d.Key)
				if err != nil {
					return gm, err
				}
				g := gm.(*model3)
				if d.Step < 0x20 {
					g.setStep(d.Step)
				} else {
					g.step = d.Step
				}
				g.romPCI = d.Machine == "daytona2"
				switch {
				case m3Driving[d.Input] != nil:
					g.driving, g.daytona = true, true
					g.ctl = m3Driving[d.Input]
					g.wheel = 0x80
					g.single = d.Input == "scud" || d.Input == "daytona2" || d.Input == "lemans24"
				case d.Input == "swtrilgy":
				default:
					g.joy = true
				}
				return g, nil
			}})
	}
}
