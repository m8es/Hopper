package arcade

import "encoding/binary"

// The Model 2C cabinets beside The House of the Dead's: what each wires to
// the I/O chip's ports B, C and D and to its analog inputs, following the
// published descriptions. Every switch is active low unless noted.

// m2Def is a Model 2 set from the published lists (m2sets.go).
type m2Def struct {
	Name, Parent, Title, Year, Maker string
	Cabinet                          string         // the control panel, a key of m2Cabinets
	Sizes                            map[string]int // each region's full size
	Board                            string         // "": Model 2C-CRX
	Key                              uint32         // the 315-5881's, on boards that have one
	Repeats                          []m2Repeat
	ROMs                             []ROM
}

// m2Repeat is a small ROM that shows again and again: Size bytes at From
// repeat up to End.
type m2Repeat struct {
	Region          string
	From, Size, End int
}

// regions grows the loaded ROMs to their regions' sizes and fills in the
// repeats.
func (d *m2Def) regions(rs Regions) Regions {
	out := Regions{}
	for k, b := range rs {
		if n := d.Sizes[k]; n > len(b) {
			b = append(make([]byte, 0, n), b...)[:n]
		}
		out[k] = b
	}
	for _, r := range d.Repeats {
		b := out[r.Region]
		for o := r.From + r.Size; o < r.End; o += r.Size {
			copy(b[o:r.End], b[r.From:r.From+r.Size])
		}
	}
	return out
}

// m2Cabinet is a control panel: move works its wheel, levers and pedals
// out once a frame; ports are the I/O chip's port B bits 4-7 (the low four
// are the coins, test and service everywhere), C and D; analog is its
// analog inputs.
type m2Cabinet struct {
	boot   func(frame int, in *Input) // what must be pressed to start it up
	move   func(p *m2Panel, in Input)
	ports  func(p *m2Panel, in Input) (b, c, d uint8) // 1: closed
	analog func(p *m2Panel) [4]uint8
	highD  uint8 // port D's switches that are active high
	// guns are light guns, read through the I/O chip's serial channel, not
	// analog inputs: the readings at the screen's left, right, top and
	// bottom.
	guns     *[4]float32
	swapTest bool // the test and service switches are the other way round
	// eeprom is what a new cabinet's EEPROM holds, by word: calibration
	// the game's own factory settings leave out.
	eeprom map[int]uint16
}

// m2Panel is the cabinet's state.
type m2Panel struct {
	x, y       uint8 // the wheel, handle or board: 0x80 is centred
	gas, brake uint8
	gunX, gunY uint8
	gear       uint8 // Sega Rally's shifter: 0 neutral, 1 to 4
	shifting   bool  // a shift button is down
	view       uint8 // the last of the view buttons pressed, from 0
	viewing    bool  // it still is
	brake2     uint8 // the hand brake
	out        uint8 // what the game last wrote to port E, the drive board
}

// m2Pad is a joystick with its up to four buttons, as ports C and D wire
// one for each player.
func m2Pad(p uint32) uint8 {
	return m2Bit(p&InB1 != 0, 0) | m2Bit(p&InB2 != 0, 1) | m2Bit(p&InB3 != 0, 2) | m2Bit(p&InB4 != 0, 3) |
		m2Bit(p&InDown != 0, 4) | m2Bit(p&InUp != 0, 5) | m2Bit(p&InRight != 0, 6) | m2Bit(p&InLeft != 0, 7)
}

// shiftGear moves a shifter one gear at each press, first to fourth.
func (p *m2Panel) shiftGear(in Input) {
	up := in.P1&InB6 != 0 || in.P1&InUp != 0 && !in.Stick
	down := in.P1&InB5 != 0 || in.P1&InDown != 0 && !in.Stick
	if up != down && !p.shifting {
		if up {
			p.gear = min(p.gear+1, 4)
		} else {
			p.gear = max(p.gear, 2) - 1
		}
	}
	p.shifting = up || down
}

// pickView presses the next or the last of n view buttons.
func (p *m2Panel) pickView(next, back bool, n uint8) {
	if next != back && !p.viewing {
		if next {
			p.view = (p.view + 1) % n
		} else {
			p.view = (p.view + n - 1) % n
		}
	}
	p.viewing = next != back
}

func (p *m2Panel) viewButton() uint8 { return m2Bit(p.viewing, uint(p.view)) }

func (p *m2Panel) bike() [4]uint8 { return [4]uint8{p.gas, p.brake, ^p.x, 0xFF} }

// m2Starts are both players' start buttons on port B.
func m2Starts(in Input) uint8 {
	return m2Bit(in.P1&InStart != 0, 4) | m2Bit(in.P2&InStart != 0, 5)
}

func (p *m2Panel) padPorts(in Input) (b, c, d uint8) {
	return m2Starts(in), m2Pad(in.P1), m2Pad(in.P2)
}

func (p *m2Panel) noAnalog() [4]uint8 { return [4]uint8{0xFF, 0xFF, 0xFF, 0xFF} }

// m2Joystick is a joystick and buttons for each of two players.
var m2Joystick = &m2Cabinet{ports: (*m2Panel).padPorts, analog: (*m2Panel).noAnalog}

func m2Bit(on bool, b uint) uint8 {
	if on {
		return 1 << b
	}
	return 0
}

// m2Toward moves a lever: at once to a stick's place, else a step a frame
// towards what the keys ask, springing back faster.
func m2Toward(v uint8, target int, atOnce bool) uint8 {
	if atOnce {
		return uint8(target)
	}
	step := 12
	if target == 0x80 {
		step = 20
	}
	w := int(v)
	switch {
	case w < target:
		w = min(w+step, target)
	case w > target:
		w = max(w-step, target)
	}
	return uint8(w)
}

// levers moves x with left and right and y with up (0xFF) and down.
func (p *m2Panel) levers(in Input) {
	x, y := in.Analog()
	p.x = m2Toward(p.x, int(x), in.Stick)
	p.y = m2Toward(p.y, int(y), in.Stick)
}

// drive is a racing cabinet, as on Model 3: button 1 or the stick up is the
// gas, button 2 or the stick down the brake.
func (p *m2Panel) drive(in Input) {
	x, y := in.Analog()
	p.x = m2Toward(p.x, int(x), in.Stick)
	p.gas, p.brake = 0, 0
	if in.Stick {
		if y > 0x90 {
			p.gas = uint8(min((int(y)-0x90)*255/0x60, 255))
		} else if y < 0x70 {
			p.brake = uint8(min((0x70-int(y))*255/0x60, 255))
		}
	}
	if in.P1&InB1 != 0 {
		p.gas = 0xFF
	}
	if in.P1&InB2 != 0 {
		p.brake = 0xFF
	}
}

// drivePorts: the views are buttons 4 and 3; up and down shift, and so do
// buttons 6 and 5 (a controller's bumpers, its stick being the wheel).
func (p *m2Panel) drivePorts(in Input) (b, c, d uint8) {
	up := in.P1&InB6 != 0 || in.P1&InUp != 0 && !in.Stick
	down := in.P1&InB5 != 0 || in.P1&InDown != 0 && !in.Stick
	if up && down { // the shifter can't be both ways at once
		up, down = false, false
	}
	return m2Bit(in.P1&InStart != 0, 6),
		m2Bit(in.P1&InB4 != 0, 0) | m2Bit(in.P1&InB3 != 0, 1) | m2Bit(up, 4) | m2Bit(down, 5), 0
}

// m2Pedals is up and down as the buttons drive takes for its pedals.
func m2Pedals(p uint32) uint32 {
	var b uint32
	if p&InUp != 0 {
		b |= InB1
	}
	if p&InDown != 0 {
		b |= InB2
	}
	return b
}

var m2Cabinets = map[string]*m2Cabinet{
	"stcc": {move: (*m2Panel).drive, ports: (*m2Panel).drivePorts,
		analog: func(p *m2Panel) [4]uint8 { return [4]uint8{p.x, p.gas, p.brake, 0xFF} }},
	// Over Rev's pedals read high when released.
	"overrev": {move: (*m2Panel).drive, ports: (*m2Panel).drivePorts,
		analog: func(p *m2Panel) [4]uint8 { return [4]uint8{p.x, ^p.gas, ^p.brake, 0xFF} }},

	// Wave Runner: the handle bar and the ride's roll go together; the
	// throttle lever is button 1, low when gripped; up and down pitch. Button 4 is the view.
	// Port D bit 3 is the safety sensor, active high, clear when all is well.
	"waverunr": {highD: 0x08,
		move: func(p *m2Panel, in Input) {
			p.levers(in)
			p.gas = 0xFF
			if in.P1&InB1 != 0 {
				p.gas = 0
			}
		},
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			return m2Bit(in.P1&InStart != 0, 6), m2Bit(in.P1&InB4 != 0, 0), 0
		},
		analog: func(p *m2Panel) [4]uint8 { return [4]uint8{p.x, p.x, p.gas, p.y} }},

	// Top Skater: left and right lean the board (curving, which reads high
	// to the left), up and down
	// turn it (slide); button 1 jumps with the front, 2 with the tail;
	// 4 and 5 select left and right.
	"topskatr": {move: (*m2Panel).levers,
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			return m2Bit(in.P1&InB5 != 0, 4) | m2Bit(in.P1&InB1 != 0, 5) | m2Bit(in.P1&InStart != 0, 6) | m2Bit(in.P1&InB4 != 0, 7),
				m2Bit(in.P1&InB2 != 0, 0), 0
		},
		analog: func(p *m2Panel) [4]uint8 { return [4]uint8{^p.x, p.y, 0xFF, 0xFF} }},

	// Sega Water Ski: left and right slide, buttons 1 and 2 pitch left and
	// right, up and down select and Start sets.
	"segawski": {move: (*m2Panel).levers,
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			return m2Bit(in.P1&InDown != 0, 6),
				m2Bit(in.P1&InStart != 0, 0) | m2Bit(in.P1&InUp != 0, 1) | m2Bit(in.P1&InB1 != 0, 2) | m2Bit(in.P1&InB2 != 0, 3), 0
		},
		analog: func(p *m2Panel) [4]uint8 { return [4]uint8{p.x, 0xFF, 0xFF, 0xFF} }},

	// Indy 500 and Super GT 24h: as Touring Car.
	"indy500": {move: (*m2Panel).drive, ports: (*m2Panel).drivePorts,
		analog: func(p *m2Panel) [4]uint8 { return [4]uint8{p.x, p.gas, p.brake, 0xFF} }},
	"sgt24h": {move: (*m2Panel).drive, ports: (*m2Panel).drivePorts,
		analog: func(p *m2Panel) [4]uint8 { return [4]uint8{p.x, p.gas, p.brake, 0xFF} }},

	// The fighters, and the shooters and others with a joystick.
	"vf2": m2Joystick, "doa": m2Joystick, "schamp": m2Joystick, "dynamcop": m2Joystick,
	"zerogun": m2Joystick, "pltkids": m2Joystick,

	// Virtua Striker: buttons 1 to 3 are the short pass, the long pass and
	// the shot, as on Virtua Striker 2.
	"vstriker": {analog: (*m2Panel).noAnalog,
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			turn := func(v uint8) uint8 { return v&^7 | v&1<<2 | v>>1&3 }
			return m2Starts(in), turn(m2Pad(in.P1)), turn(m2Pad(in.P2))
		}},

	// Virtual On's two levers, worked as Virtual On 2's are.
	"von": {analog: (*m2Panel).noAnalog,
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			l, r := twinLevers(in)
			return m2Starts(in), m2Pad(l), m2Pad(r)
		}},

	// Rail Chase 2: a gun on a lever each, high to the left and to the top.
	// The ride answers its commands on port D.
	"rchase2": {
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			switch p.out {
			case 0xE0, 0x0E:
				d = 1
			case 0xD0, 0x0D:
				d = 2
			case 0xB0, 0x0B:
				d = 4
			case 0x70, 0x07:
				d = 8
			}
			return m2Starts(in), m2Bit(in.P1&InB1 != 0, 0) | m2Bit(in.P2&InB1 != 0, 1), d
		},
		analog: func(p *m2Panel) [4]uint8 {
			return [4]uint8{0x80, ^m2Aim(p.gunX, 96, 61, 128, 192), 0x80, ^m2Aim(p.gunY, 128, 58, 128, 214)}
		}},

	// Gunblade NY: a mounted gun each, player 1's to the left of the screen.
	"gunblade": {
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			return m2Starts(in), m2Bit(in.P1&InB1 != 0, 0) | m2Bit(in.P2&InB1 != 0, 1), 0
		},
		analog: func(p *m2Panel) [4]uint8 {
			return [4]uint8{m2Aim(p.gunX, 128, 114, 178, 242), 0x80, m2Aim(p.gunY, 128, 29, 97, 165), 0x80}
		 }},

	// Virtua Cop 2: light guns; button 2 shoots off the screen, which
	// reloads.
	"vcop2": {guns: &[4]float32{137, 630, 36, 425}, analog: (*m2Panel).noAnalog,
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			return m2Starts(in), m2Bit(in.P1&(InB1|InB2) != 0, 0) | m2Bit(in.P2&InB1 != 0, 1), 0
		}},

	// Sega Rally: as the racing games, with a four-gear shifter that up and
	// down move a gear at a time, the hand brake on button 3 and the view
	// on button 4.
	"srallyc": {
		move: func(p *m2Panel, in Input) {
			p.drive(in)
			p.shiftGear(in)
			p.brake2 = 0
			if in.P1&InB3 != 0 {
				p.brake2 = 0xFF
			}
		},
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			shifter := [5]uint8{0, 2, 1, 6, 5}[p.gear] // these read high
			return m2Bit(in.P1&InB4 != 0, 5) | m2Bit(in.P1&InStart != 0, 6), 0x70 &^ (shifter << 4), ^p.brake2
		},
		analog: func(p *m2Panel) [4]uint8 { return [4]uint8{p.x, p.gas, p.brake, 0xFF} }},

	// Daytona USA: as Sega Rally, without the hand brake. Its four view
	// buttons, which also pick the music, are worked by two: button 4
	// presses the next one and button 3 the one before.
	"daytona": {
		move: func(p *m2Panel, in Input) {
			p.drive(in)
			p.shiftGear(in)
			p.pickView(in.P1&InB4 != 0, in.P1&InB3 != 0, 4)
		},
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			shifter := [5]uint8{0, 2, 1, 6, 5}[p.gear] // these read high
			v := p.viewButton()
			return m2Bit(in.P1&InStart != 0, 4) | v<<5, v>>3 | 0x70&^(shifter<<4), 0
		},
		analog: func(p *m2Panel) [4]uint8 { return [4]uint8{p.x, p.gas, p.brake, 0xFF} }},

	// Desert Tank: up and down are the pedals, buttons 1 and 2 the machine
	// gun and the cannon, 4 the next of the three views, and 3 puts the
	// tank in reverse and back.
	"desert": {
		move: func(p *m2Panel, in Input) {
			held := in
			held.P1 &^= InB1 | InB2
			if !in.Stick {
				held.P1 |= m2Pedals(in.P1)
			}
			p.drive(held)
			if in.P1&InB3 != 0 && !p.shifting {
				p.gear ^= 1
			}
			p.shifting = in.P1&InB3 != 0
			p.pickView(in.P1&InB4 != 0, false, 3)
		},
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			return m2Bit(in.P1&InStart != 0, 4) | p.viewButton()<<5,
				m2Bit(p.gear == 0, 0) | m2Bit(in.P1&InB1 != 0, 4) | m2Bit(in.P1&InB2 != 0, 5), 0
		},
		analog: func(p *m2Panel) [4]uint8 { return [4]uint8{p.x, p.gas, p.brake, 0xFF} }},

	// Virtua Cop: as Virtua Cop 2.
	"vcop": {guns: &[4]float32{0x83, 0x276, 0x24, 0x1A9}, analog: (*m2Panel).noAnalog,
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			return m2Starts(in), m2Bit(in.P1&(InB1|InB2) != 0, 0) | m2Bit(in.P2&InB1 != 0, 1), 0
		}},

	// Manx TT and Motor Raid: left and right lean the bike; the throttle
	// and brake are as the racing games', and up and down shift. Motor
	// Raid punches with button 3 and kicks with button 4 instead.
	// The wait for Manx TT's moving bike is passed by a visit to the test
	// menu.
	"manxtt": {boot: func(frame int, in *Input) {
		if frame >= 600 && frame < 606 || frame >= 700 && frame < 706 {
			in.Test = true
		}
	}, move: (*m2Panel).drive, analog: (*m2Panel).bike,
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			_, c, _ = p.drivePorts(in)
			return m2Bit(in.P1&InStart != 0, 6), c & 0x30, 0
		}},
	"motoraid": {move: (*m2Panel).drive, analog: (*m2Panel).bike,
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			return m2Bit(in.P1&InStart != 0, 6), m2Bit(in.P1&InB3 != 0, 4) | m2Bit(in.P1&InB4 != 0, 5), 0
		}},

	// Sky Target: a flight stick (low to the top, high to the left), the machine gun,
	// missiles and the view.
	"skytargt": {move: (*m2Panel).levers,
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			return m2Bit(in.P1&InB3 != 0, 5) | m2Bit(in.P1&InStart != 0, 6), m2Bit(in.P1&InB1 != 0, 4) | m2Bit(in.P1&InB2 != 0, 5), 0
		},
		analog: func(p *m2Panel) [4]uint8 { return [4]uint8{^p.y, 0xFF, ^p.x, 0xFF} }},

	// Dynamite Baseball: button 3 swings the bat.
	"dynabb": {
		move: func(p *m2Panel, in Input) {
			swing := func(v uint8, on bool) uint8 {
				if on {
					return uint8(min(int(v)+50, 255))
				}
				return uint8(max(int(v)-50, 0))
			}
			p.gas, p.brake = swing(p.gas, in.P1&InB3 != 0), swing(p.brake, in.P2&InB3 != 0)
		},
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			return m2Starts(in), m2Pad(in.P1 &^ InB3), m2Pad(in.P2 &^ InB3)
		},
		analog: func(p *m2Panel) [4]uint8 { return [4]uint8{p.gas, p.brake, 0xFF, 0xFF} }},

	// Behind Enemy Lines: mounted guns read as analog inputs (up reads
	// high), a trigger and a missile button each; the game draws the sights.
	// Their calibration (each axis's lowest reading, 0, then its range, 255)
	// is set from the test menu on a real cabinet; the EEPROM keeps the
	// settings twice.
	"bel": {swapTest: true,
		eeprom: map[int]uint16{11: 0x00FF, 12: 0, 13: 0xFF00, 11 + 32: 0x00FF, 12 + 32: 0, 13 + 32: 0xFF00},
		ports: func(p *m2Panel, in Input) (b, c, d uint8) {
			return m2Bit(in.P1&InStart != 0, 4) | m2Bit(in.P2&InStart != 0, 5),
				m2Bit(in.P1&InB1 != 0, 0) | m2Bit(in.P2&InB1 != 0, 1) | m2Bit(in.P1&InB2 != 0, 4) | m2Bit(in.P2&InB2 != 0, 5), 0
		},
		analog: func(p *m2Panel) [4]uint8 { return [4]uint8{p.gunX, 0x80, ^p.gunY, 0x80} }},
}

// m2Aim is where a lever stands to point its gun at v of the screen's 0 to
// 255: at lo for 0, mid for the point at, hi for 255. The games as set up at
// the factory don't point the guns at the middle of the screen when their
// levers are; these were measured from where the sights went.
func m2Aim(v uint8, at, lo, mid, hi int) uint8 {
	if n := int(v); n < at {
		return uint8(lo + (mid-lo)*n/at)
	} else {
		return uint8(mid + (hi-mid)*(n-at)/(255-at))
	}
}

// m2WideIOP are the Model 2B games that write the SHARC's registers whole.
var m2WideIOP = map[string]bool{"schamp": true, "sfight": true, "fvipers": true, "fvipersb": true,
	"vstriker": true, "vstrikero": true, "gunblade": true, "von": true, "vonj": true, "vonr": true,
	"vonu": true, "rchase2": true}

// m2Fixes are words of a game's program that need changing: these games
// overwrite their own interrupt table and never put it right.
var m2Fixes = map[string]map[int]uint32{
	"pltkids": {0x730: 0x08000004}, "zerogun": {0x700: 0x08000004}, "sgt24h": {0x56578: 0x08000004},
}

func m2AllDefs() []m2Def {
	return append(append(m2Defs[:len(m2Defs):len(m2Defs)], m2bDefs...), append(m2aDefs[:len(m2aDefs):len(m2aDefs)], m2oDefs...)...)
}

func init() {
	for _, d := range m2AllDefs() {
		cab := m2Cabinets[d.Cabinet]
		if d.Board == "" {
			d.Board = "Model 2C-CRX"
		}
		register(&Set{Name: d.Name, Title: d.Title, Year: d.Year, Maker: d.Maker, Parent: d.Parent,
			ROMs: d.ROMs, Board: d.Board, New: func(rs Regions, dips uint32) (Game, error) {
				rs = d.regions(rs)
				gm, err := newModel2(rs)
				if err != nil {
					return nil, err
				}
				g := gm.(*model2)
				for a, w := range m2Fixes[d.Cabinet] {
					binary.LittleEndian.PutUint32(g.prog[a:], w)
				}
				switch d.Board {
				case "Model 2B-CRX":
					g.useSharc(m2WideIOP[d.Name])
				case "Model 2A-CRX":
					g.useTGP(rs["tables"])
				case "Model 2":
					g.useTGP(rs["tables"])
					g.useModel1Boards(rs)
				}
				if d.Key != 0 || d.Cabinet == "doa" {
					g.prot = newM2Prot(d.Key)
				}
				g.cab = cab
				g.keepNV = true
				for i, w := range cab.eeprom {
					g.eeprom.Mem[i] = w
				}
				g.net = &m2net{ram: make([]byte, 0x4000)}
				g.fb = make([]byte, 0x100000)
				g.panel = m2Panel{x: 0x80, y: 0x80, gear: 1, gunX: 0x80, gunY: 0x80}
				return g, nil
			}})
	}
}

// cabInput is input port n (1-3: B, C, D) of a cabinet from m2Cabinets,
// as the I/O chip reads it.
func (g *model2) cabInput(n uint32) uint8 {
	in := g.in
	b, c, d := g.cab.ports(&g.panel, in)
	switch n {
	case 1:
		test, svc := in.Test, in.Svc
		if g.cab.swapTest {
			test, svc = svc, test
		}
		v := ^(b | m2Bit(in.Coin1, 0) | m2Bit(in.Coin2, 1) | m2Bit(test, 2) | m2Bit(svc, 3))
		if g.ioCtrl { // the EEPROM's data line in bit 5
			return 0xD0 | m2Bit(g.eeprom.readDO(), 5) | v&0x0F
		}
		return v
	case 2:
		return ^c
	case 3:
		return ^d ^ g.cab.highD
	}
	return 0xFF
}

// NVRAM is the backup RAM followed by the EEPROM's words (big-endian).
func (g *model2) NVRAM() ([]byte, bool) {
	b := append([]byte(nil), g.back...)
	for _, w := range g.eeprom.Mem {
		b = append(b, byte(w>>8), byte(w))
	}
	dirty := g.keepNV && string(b) != string(g.kept)
	g.kept = b
	return b, dirty
}

func (g *model2) SetNVRAM(b []byte) {
	if !g.keepNV || len(b) != len(g.back)+2*len(g.eeprom.Mem) {
		return
	}
	copy(g.back, b)
	for i := range g.eeprom.Mem {
		o := len(g.back) + 2*i
		g.eeprom.Mem[i] = uint16(b[o])<<8 | uint16(b[o+1])
	}
	g.kept = append([]byte(nil), b...)
}
