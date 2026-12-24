package arcade

// The Model 2C cabinets beside The House of the Dead's: what each wires to
// the I/O chip's ports B, C and D and to its analog inputs, following the
// published descriptions. Every switch is active low unless noted.

// m2Def is a Model 2 set from the published lists (m2sets.go).
type m2Def struct {
	Name, Parent, Title, Year, Maker string
	Cabinet                          string         // the control panel, a key of m2Cabinets
	Sizes                            map[string]int // each region's full size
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
	move     func(p *m2Panel, in Input)
	ports    func(p *m2Panel, in Input) (b, c, d uint8) // 1: closed
	analog   func(p *m2Panel) [4]uint8
	highD    uint8 // port D's switches that are active high
	swapTest bool  // the test and service switches are the other way round
	// eeprom is what a new cabinet's EEPROM holds, by word: calibration
	// the game's own factory settings leave out.
	eeprom map[int]uint16
}

// m2Panel is the cabinet's state.
type m2Panel struct {
	x, y       uint8 // the wheel, handle or board: 0x80 is centred
	gas, brake uint8
	gunX, gunY uint8
}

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

func init() {
	for i := range m2Defs {
		d := &m2Defs[i]
		cab := m2Cabinets[d.Cabinet]
		register(&Set{Name: d.Name, Title: d.Title, Year: d.Year, Maker: d.Maker, Parent: d.Parent,
			ROMs: d.ROMs, Board: "Model 2C-CRX", New: func(rs Regions, dips uint32) (Game, error) {
				gm, err := newModel2(d.regions(rs))
				if err != nil {
					return nil, err
				}
				g := gm.(*model2)
				g.cab = cab
				g.keepNV = true
				for i, w := range cab.eeprom {
					g.eeprom.Mem[i] = w
				}
				g.net = &m2net{ram: make([]byte, 0x4000)}
				g.fb = make([]byte, 0x100000)
				g.panel = m2Panel{x: 0x80, y: 0x80, gunX: 0x80, gunY: 0x80}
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
