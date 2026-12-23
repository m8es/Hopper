package arcade

import (
	"encoding/binary"
	"fmt"
)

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
	"eca":      {view: []int{0}, up: 4, down: 5},
	"harley":   {view: []int{1, 0}, up: 5, down: 4},
}

func init() {
	// first releases from older set lists: the program ROMs without the
	// later revision's letter
	older := func(name, oname, title string) {
		for _, d := range m3Defs {
			if d.Name != name {
				continue
			}
			o := d
			o.Name, o.Parent, o.Title = oname, name, title
			o.ROMs = append([]ROM(nil), d.ROMs...)
			for i, r := range o.ROMs {
				if r.Region == "crom" && len(r.Name) == 13 && r.Name[:4] == "epr-" && r.Name[9] >= 'a' && r.Name[9] <= 'c' {
					o.ROMs[i].Name = r.Name[:9] + r.Name[10:]
				}
			}
			m3Defs = append(m3Defs, o)
			return
		}
	}
	older("lostwsga", "lostwsgao", "The Lost World: Jurassic Park")
	older("lemans24", "lemans24o", "Le Mans 24")
	for _, d := range m3Defs {
		if d.Name == "lostwsga" {
			o := d
			o.Name, o.Parent, o.Title = "lostwsgao", "lostwsga", "The Lost World: Jurassic Park"
			o.ROMs = append([]ROM(nil), d.ROMs...)
			for i, r := range o.ROMs {
				if len(r.Name) == 13 && r.Name[:7] == "epr-199" && r.Name[9] == 'a' {
					o.ROMs[i].Name = r.Name[:9] + r.Name[10:]
				}
			}
			m3Defs = append(m3Defs, o)
			break
		}
	}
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
				if d.Input == "lemans24" { // Le Mans 24 waits for the network board
					g.net = &m3net{typeTwo: true}
				}
				if len(d.Name) >= 3 && d.Name[:3] == "eca" {
					// the published drivers skip three checks of the
					// cabinet network in Emergency Call Ambulance
					for _, o := range []int{0x4A45E4, 0x5523B4, 0x5523D4} {
						if o+4 <= len(g.crom) {
							binary.BigEndian.PutUint32(g.crom[o:], 0x60000000)
						}
					}
				}
				switch {
				case d.Input == "von2":
					g.twin = true
				case d.Name == "magtruck":
					g.truck = true
				case m3Driving[d.Input] != nil:
					g.driving, g.daytona = true, true
					g.ctl = m3Driving[d.Input]
					g.wheel = 0x80
					g.single = d.Input == "scud" || d.Input == "daytona2" || d.Input == "lemans24"
					g.lemans = d.Input == "lemans24"
				case d.Input == "lostwsga":
					lostWorldFix(g.crom)
					g.gun = true
					g.gunX, g.gunY = 0.5, 0.5
				case d.Name[:3] == "oce" || d.Name[:3] == "lam":
					g.agun, g.joy = true, true
					g.gunLo, g.gunHi = 0x40, 0xC0 // Ocean Hunter's default calibration
					if d.Name[:3] == "oce" {
						// its sound is about a sixth of the other games'
						// level; an operator would turn the amplifier up
						g.snd.gain = 4
					}
					if d.Name[:3] == "lam" {
						g.gunLo, g.gunHi = 0, 0xFF
						g.aimSet = true
					}
					g.gunX, g.gunY = 0.5, 0.5
				case d.Input == "skichamp":
					g.ski = true
					g.snd.gain = 2 // quietly recorded too
				case d.Input == "swtrilgy":
				default:
					g.joy = true
				}
				return g, nil
			}})
	}
}

// lostWorldFix mends a copy loop in The Lost World's program that steps
// its destination with add r4,r4,r4 (doubling it) where addi r4,r4,4 is
// meant: the published lists' drivers make the same change.
func lostWorldFix(crom []byte) {
	for o := 0x600000; o+8 <= 0x800000 && o+8 <= len(crom); o += 4 {
		if binary.BigEndian.Uint32(crom[o:]) == 0x7C00252C && binary.BigEndian.Uint32(crom[o+4:]) == 0x7C842214 {
			binary.BigEndian.PutUint32(crom[o+4:], 0x38840004)
		}
	}
}
