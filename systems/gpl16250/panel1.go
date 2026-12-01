package gpl16250

// The MobiGo 1's touch panel is wired differently from the MobiGo 2's (found
// by following Scooby-Doo: Mystery Town's own panel driver). It is a
// four-wire panel with one plate between IOE7 and IOE8 and the other
// between IOE9 and IOE10; ADC channels 0-3 read IOE8, IOE7, IOE9 and IOE10.
// Software drives one plate's two ends (one high, one low), which spreads a
// voltage along it, and reads the other plate, which the finger connects to
// the driven one at the touch point. It calibrates by reading the driven
// ends themselves. An untouched, undriven plate floats high (the board's
// pull-up), which software also reads as "not touched".
//
// TouchADCX and TouchADCY are what the other plate reads at the touch point
// while the IOE7-IOE8 or IOE9-IOE10 plate is driven with its higher-numbered
// end high (0..0xfff); see MobiGo1Touch for how the screen maps onto them.

const (
	panel1Pins = 0x0780
	panel1Low  = 0x040 // what the ADC reads on a pin driven low / high
	panel1High = 0xfc0
)

var panel1ADCPin = [4]uint16{0x0100, 0x0080, 0x0200, 0x0400}

// MobiGo1Touch is the plate positions for screen pixel x, y on a MobiGo 1:
// they span what its software calibrates to (the driven ends' readings
// less its 0x70 margin), so the screen's edges are the panel's.
func MobiGo1Touch(x, y int) (ax, ay uint16) {
	const lo, hi = panel1Low + 0x70, panel1High - 0x70
	return uint16(hi - x*(hi-lo)/W), uint16(hi - y*(hi-lo)/H)
}

func (b *Bus) isMobiGo1() bool { return len(b.BoardROM) != 0 }

// plateLevel is a plate's voltage at the touch point and whether something
// sets it. lo and hi are its two pins; pos is the touch reading with hi high.
func (b *Bus) plateLevel(lo, hi uint16, pos uint16) (uint16, bool) {
	driven := b.mm(0x7882) & panel1Pins
	level := b.mm(0x7881) & driven
	dl, dh := driven&lo != 0, driven&hi != 0
	switch {
	case dl && dh:
		vl, vh := level&lo != 0, level&hi != 0
		switch {
		case vl == vh && vl:
			return panel1High, true
		case vl == vh:
			return panel1Low, true
		case vh: // the reading rises toward the high end
			return pos, true
		default:
			return 0xfff - pos, true
		}
	case dl:
		if level&lo != 0 {
			return panel1High, true
		}
		return panel1Low, true
	case dh:
		if level&hi != 0 {
			return panel1High, true
		}
		return panel1Low, true
	}
	return 0xfff, false
}

// plate is the voltage on plate a (true: IOE7-IOE8) as the ADC sees it.
func (b *Bus) plate(a bool) uint16 {
	pa, pb := b.TouchADCX, b.TouchADCY
	v, ok := uint16(0), false
	if a {
		v, ok = b.plateLevel(0x0080, 0x0100, pa)
	} else {
		v, ok = b.plateLevel(0x0200, 0x0400, pb)
	}
	if ok || !b.TouchPressed {
		return v
	}
	// floating: the finger joins it to the other plate
	if a {
		v, _ = b.plateLevel(0x0200, 0x0400, pb)
	} else {
		v, _ = b.plateLevel(0x0080, 0x0100, pa)
	}
	return v
}

// panel1ADC is what ADC channel ch reads on a MobiGo 1 while software has a
// panel pin driven (ok false otherwise: the channel's normal source).
func (b *Bus) panel1ADC(ch uint8) (v uint16, ok bool) {
	driven := b.mm(0x7882) & panel1Pins
	if !b.isMobiGo1() || driven == 0 || ch > 3 {
		return 0, false
	}
	pin := panel1ADCPin[ch]
	if driven&pin != 0 {
		if b.mm(0x7881)&pin != 0 {
			return panel1High, true
		}
		return panel1Low, true
	}
	return b.plate(ch < 2), true
}

// panel1GPIO is port E's input with the panel pins as a MobiGo 1 reads
// them: an undriven pin reads its plate's level.
func (b *Bus) panel1GPIO(in uint16) uint16 {
	driven := b.mm(0x7882) & panel1Pins
	if !b.isMobiGo1() || driven == 0 {
		return in
	}
	in &^= panel1Pins &^ driven
	if driven&0x0180 == 0 && b.plate(true) >= 0x800 {
		in |= 0x0180
	}
	if driven&0x0600 == 0 && b.plate(false) >= 0x800 {
		in |= 0x0600
	}
	return in
}
