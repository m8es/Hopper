package leappad

import "bytes"

// Touch areas: the book engine tests the pen against shapes stored in the
// cartridge, lists of 4-byte points (x in the low 13 bits of the first
// word, y in the low 13 bits of the second, bit 13 of y set on the right
// page). Bits 6-5 of a shape's first byte give its kind: 1 is a rectangle
// (two corners), 2 a polygon whose last point has bit 7 of its first byte set.

// Shape is one touch area in page coordinates (1/150 inch).
type Shape struct {
	Right bool     // on the right page
	Poly  bool     // a polygon (else a rectangle given by two corners)
	Pts   [][2]int // x, y
}

// shapeHook is where the engine reads a shape's first byte: the start of
// its "is it a rectangle" test, MOV DPL,lo / MOV DPH,hi / MOVX A,@DPTR /
// SWAP A / RRC A / ANL A,#3 / XRL A,#1 / JZ.
type shapeHook struct {
	bank   uint16
	pc     uint16
	lo, hi byte // internal RAM holding the shape's address
}

func findShapeHook(cart []byte) *shapeHook {
	sig := []byte{0x85, 0, 0x82, 0x85, 0, 0x83, 0xE0, 0xC4, 0x13, 0x54, 0x03, 0x64, 0x01, 0x60, 0x03}
	for i := 0; i+len(sig) <= len(cart); i++ {
		i0 := bytes.IndexByte(cart[i:], 0x85)
		if i0 < 0 {
			break
		}
		i += i0
		if i+len(sig) > len(cart) {
			break
		}
		ok := true
		for j, b := range sig {
			if j != 1 && j != 4 && cart[i+j] != b {
				ok = false
				break
			}
		}
		if ok && i >= 0x20000 {
			return &shapeHook{bank: uint16(CartBank + i/0x8000), pc: uint16(0x8000 + i%0x8000), lo: cart[i+1], hi: cart[i+4]}
		}
	}
	return nil
}

// decodeShape reads the shape at cartridge offset a.
func decodeShape(cart []byte, a uint32) (Shape, bool) {
	word := func(o uint32) int {
		if int(o)+1 >= len(cart) {
			return 0
		}
		return int(cart[o])<<8 | int(cart[o+1])
	}
	if int(a)+8 > len(cart) {
		return Shape{}, false
	}
	kind := cart[a] >> 5 & 3
	s := Shape{Right: word(a+2)&0x2000 != 0}
	switch kind {
	case 1:
		s.Pts = [][2]int{{word(a) & 0x1FFF, word(a+2) & 0x1FFF}, {word(a+4) & 0x1FFF, word(a+6) & 0x1FFF}}
	case 2:
		s.Poly = true
		for i := uint32(0); i < 256; i++ {
			o := a + 4*i
			if int(o)+4 > len(cart) {
				return Shape{}, false
			}
			s.Pts = append(s.Pts, [2]int{word(o) & 0x1FFF, word(o+2) & 0x1FFF})
			if cart[o]&0x80 != 0 {
				break
			}
		}
		if len(s.Pts) < 3 {
			return Shape{}, false
		}
	default:
		return Shape{}, false
	}
	return s, true
}

// TouchAreas finds the touch areas the book is using now. It runs a copy of
// the machine with the pen put down where nothing should be (the page
// corners), so the engine tests every shape of the open spread, and
// collects the shapes it reads. The machine itself is not changed.
func (m *Machine) TouchAreas() []Shape {
	return TouchAreasOf(m.Cart, m.Geom, m.CaptureState())
}

// TouchAreasOf is TouchAreas for a captured state (it can run on another
// goroutine while the machine goes on).
func TouchAreasOf(cart []byte, geom PenGeom, st *State) []Shape {
	m := &Machine{Cart: cart, Geom: geom}
	h := findShapeHook(m.Cart)
	if h == nil {
		return nil
	}
	seen := map[uint32]bool{}
	var out []Shape
	g := m.Geom
	// page corners and gaps in the bottom row: places no area should cover
	probes := [][2]float64{{g.AX*890 + g.RightX, g.AY*20 + g.Y}, {g.AX*700 + g.LeftX, g.AY*1345 + g.Y},
		{g.AX*400 + g.RightX, g.AY*1345 + g.Y}, {g.AX*250 + g.LeftX, g.AY*1345 + g.Y}}
	for _, p := range probes {
		c := New(m.Cart)
		c.Geom = m.Geom
		if c.RestoreState(st) != nil {
			return nil
		}
		c.snd.Mute = true
		c.shapeAt = func() {
			lo, hi := c.CPU.IRAM[h.lo], c.CPU.IRAM[h.hi]
			if hi >= 0x80 {
				return
			}
			a := uint32(c.Bank[2])*0x8000 + uint32(hi)<<8 | uint32(lo)
			if a < CartBank*0x8000 {
				return
			}
			a -= CartBank * 0x8000
			if seen[a] {
				return
			}
			seen[a] = true
			if s, ok := decodeShape(m.Cart, a); ok {
				out = append(out, s)
			}
		}
		c.shapeHook = h
		c.PenX, c.PenY = p[0], p[1]
		// pen up, then down for a while, then up
		c.Run(CPUHz / 20)
		c.PenDown = true
		c.Run(CPUHz / 8)
		c.PenDown = false
		c.Run(CPUHz * 3 / 4)
	}
	return out
}
