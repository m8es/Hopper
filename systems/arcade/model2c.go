package arcade

// The Model 2A and 2C games besides The House of the Dead: their ROM sets
// (m2sets.go) and cabinets.

type m2Copy struct {
	region        string
	from, to, len int
}

type m2Def struct {
	name, parent, title, year, maker string
	input                            string
	sizes                            map[string]int // the regions' sizes: smaller ROMs repeat by the copies
	copies                           []m2Copy
	roms                             []ROM
}

func init() {
	for i := range m2Sets {
		d := &m2Sets[i]
		board := "Model 2C-CRX"
		if d.sizes["tgptab"] > 0 {
			board = "Model 2A-CRX"
		}
		register(&Set{Name: d.name, Title: d.title, Year: d.year, Maker: d.maker, Parent: d.parent,
			ROMs: d.roms, Board: board, New: func(rs Regions, dips uint32) (Game, error) { return d.make(rs) }})
	}
}

func (d *m2Def) make(rs Regions) (Game, error) {
	rs2 := Regions{}
	for k, b := range rs {
		rs2[k] = b
	}
	for k, n := range d.sizes {
		if len(rs2[k]) < n {
			b := make([]byte, n)
			copy(b, rs2[k])
			rs2[k] = b
		}
	}
	for _, c := range d.copies {
		b := rs2[c.region]
		copy(b[c.to:c.to+c.len], b[c.from:c.from+c.len])
	}
	game, err := newModel2(rs2)
	if err != nil {
		return nil, err
	}
	g := game.(*model2)
	g.cab = d.input
	switch {
	case len(rs2["dsbz80"]) > 0: // the Z80 music board (DSB1)
		m := newM3DSB1(rs2["dsbz80"], rs2["mpeg"])
		g.snd.dsb, g.snd.music = m.m3dsb, m
	case len(rs2["mpegcpu"]) > 0: // the 68000 one (DSB2)
		m := newM3DSB(rs2["mpegcpu"], rs2["mpeg"])
		g.snd.dsb, g.snd.music = m, m
	}
	g.adc = [8]uint8{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80}
	return g, nil
}

// controls moves the cabinet's analog controls.
func (g *model2) controls(in Input) {
	// ease moves a control towards a side while its key is held, and back
	// to rest when it isn't; a stick places it
	ease := func(n int, lo, hi bool, stick int16) {
		if in.Stick {
			g.adc[n] = uint8(0x80 + int(stick)*0x7F/32768)
			return
		}
		to, step := 0x80, 16
		if lo {
			to, step = 0, 12
		} else if hi {
			to, step = 0xFF, 12
		}
		v := int(g.adc[n])
		if v < to {
			v = min(v+step, to)
		} else {
			v = max(v-step, to)
		}
		g.adc[n] = uint8(v)
	}
	left, right := in.P1&InLeft != 0, in.P1&InRight != 0
	up, down := in.P1&InUp != 0, in.P1&InDown != 0
	pedal := func(on bool, stick int) uint8 {
		if on {
			return 0xFF
		}
		if in.Stick && stick > 0 {
			return uint8(min(stick*0xFF/32767, 0xFF))
		}
		return 0
	}
	switch g.cab {
	case "indy500", "overrev":
		ease(0, left, right, in.StickX)
		g.adc[1] = pedal(in.P1&InB1 != 0, int(in.StickY))
		g.adc[2] = pedal(in.P1&InB2 != 0, -int(in.StickY))
		if g.cab == "overrev" { // its pedals read the other way
			g.adc[1], g.adc[2] = ^g.adc[1], ^g.adc[2]
		}
	case "srallyc":
		ease(0, left, right, in.StickX)
		g.adc[1] = pedal(in.P1&InB1 != 0, int(in.StickY))
		g.adc[2] = pedal(in.P1&InB2 != 0, -int(in.StickY))
		pressed := in.P1 &^ g.prevP1
		g.prevP1 = in.P1
		switch {
		case pressed&InUp != 0:
			g.gear = min(g.gear+1, 3)
		case pressed&InDown != 0:
			g.gear = max(g.gear-1, 0)
		}
	case "manxtt", "motoraid": // the throttle, the brake, the bike's lean
		g.adc[0] = pedal(in.P1&InB1 != 0, int(in.StickY))
		g.adc[1] = pedal(in.P1&InB2 != 0, -int(in.StickY))
		ease(2, right, left, -max(in.StickX, -32767))
	case "skytargt":
		ease(0, up, down, -max(in.StickY, -32767))
		ease(2, right, left, -max(in.StickX, -32767))
	case "topskatr": // the board turns and swings
		ease(0, left, right, in.StickX)
		ease(1, left, right, in.StickX)
	case "waverunr": // handle bar and roll together, throttle, pitch
		ease(0, left, right, in.StickX)
		ease(1, left, right, in.StickX)
		g.adc[2] = 0xFF
		if in.P1&InB1 != 0 {
			g.adc[2] = 0
		}
		ease(3, up, down, -max(in.StickY, -32767))
	case "segawski":
		ease(0, left, right, in.StickX)
	case "bel":
		g.adc[0], g.adc[2] = uint8(g.gunX*255), uint8(g.gunY*255)
	}
}

// cabInput is the cabinet's switches at ports B, C and D (active low).
func (g *model2) cabInput(n uint32) uint8 {
	in := g.in
	v := uint8(0)
	set := func(on bool, b uint) {
		if on {
			v |= 1 << b
		}
	}
	key := func(k uint32) bool { return in.P1&k != 0 }
	switch n {
	case 1:
		set(in.Coin1, 0)
		set(in.Coin2, 1)
		if g.cab == "bel" {
			set(in.Svc, 2)
			set(in.Test, 3)
			set(key(InStart), 4)
			set(in.P2&InStart != 0, 5)
			break
		}
		set(in.Test, 2)
		set(in.Svc, 3)
		if g.cab == "vf2" || g.cab == "vcop2" {
			set(key(InStart), 4)
			set(in.P2&InStart != 0, 5)
			break
		}
		if g.cab == "srallyc" || g.cab == "skytargt" { // the view button
			set(key(InB4), 5)
		}
		switch g.cab {
		case "topskatr":
			set(key(InB4) || key(InRight), 4)
			set(key(InB1), 5)
			set(key(InB3) || key(InLeft), 7)
		case "segawski":
			set(key(InDown), 6)
			return ^v
		}
		set(key(InStart), 6)
	case 2:
		switch g.cab {
		case "vf2":
			return ^m2Joystick(in.P1)
		case "vcop2":
			set(key(InB1|InB2), 0)
			set(in.P2&InB1 != 0, 1)
		case "srallyc": // the shifter's three switches: up, down, left
			set(g.gear == 0 || g.gear == 2, 4)
			set(g.gear == 1 || g.gear == 3, 5)
			set(g.gear < 2, 6)
		case "manxtt":
			set(key(InUp), 4)
			set(key(InDown), 5)
		case "motoraid", "skytargt":
			set(key(InB3) || g.cab == "skytargt" && key(InB1), 4)
			set(key(InB4) || g.cab == "skytargt" && key(InB2), 5)
		case "indy500", "overrev":
			set(key(InB3), 0)
			set(key(InB4), 1)
			set(key(InUp), 4)
			set(key(InDown), 5)
		case "topskatr":
			set(key(InB2), 0)
		case "waverunr":
			set(key(InB3), 0)
		case "segawski":
			set(key(InStart), 0)
			set(key(InUp), 1)
			set(key(InB1), 2)
			set(key(InB2), 3)
		case "bel":
			set(key(InB1), 0)
			set(in.P2&InB1 != 0, 1)
			set(key(InB2), 4)
			set(in.P2&InB2 != 0, 5)
		}
	case 3:
		switch g.cab {
		case "vf2":
			return ^m2Joystick(in.P2)
		case "waverunr":
			return 0xF7 // the safety sensor
		case "srallyc": // the hand brake
			if key(InB3) {
				return 0xFF
			}
			return 0
		}
	}
	return ^v
}

// m2Joystick is a player's joystick and four buttons on their port.
func m2Joystick(p uint32) uint8 {
	v := uint8(0)
	for b, k := range [8]uint32{InB1, InB2, InB3, InB4, InDown, InUp, InRight, InLeft} {
		if p&k != 0 {
			v |= 1 << b
		}
	}
	return v
}
