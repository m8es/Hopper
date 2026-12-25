package gba

import "math/bits"

// The services of the stand-in (standin.asm) that reckon or move data are done
// here. Its program asks for them with a coprocessor instruction, which
// nothing else in the console answers: one begins a service, and for those
// that go over a stretch of memory another does the next bit of it, over and
// over, so that interrupts come in between as they do on the console. What
// a service remembers is in R0 to R3, R12 and those of R4 to R6 that the program
// has saved: no more than the console's own saves, since games clear memory
// right up to their stacks.
//
// What they do and give is from their public description (GBATEK); how long
// they take is measured.

const (
	askBegin = 0xEE000010 // and the service's number
	askMore  = 0xEE000110 // the same
)

// refused: the services don't read the console's own program.
func refused(from, n uint32) bool {
	return n != 0 && (from>>25&7 == 0 || (from+n)>>25&7 == 0)
}

// serve answers one of the stand-in's instructions, and reports whether it
// was one. Zero says that the service is done.
func (m *Machine) serve(op uint32) bool {
	n := op&0xF | op>>13&0x10
	switch {
	case op&^0x2000F == askBegin:
		m.Z = m.serveBegin(n)
	case op&^0x2000F == askMore:
		m.Z = m.serveMore(n)
	default:
		return false
	}
	return true
}

func (m *Machine) serveBegin(n uint32) (done bool) {
	r := &m.R
	m.idle(costBegin[n])
	switch n {
	case 0x06:
		m.divide(r[0], r[1])
	case 0x07:
		m.divide(r[1], r[0])
	case 0x08:
		m.root()
	case 0x09:
		m.idle(47)
		r[0] = m.arcTan(r[0])
	case 0x0A:
		m.arcTan2(int32(r[0]), int32(r[1]))
	case 0x0E, 0x0F:
		return int32(r[2]) <= 0
	case 0x0B, 0x0C:
		size := uint32(4)
		if n == 0x0B && r[2]&(1<<26) == 0 {
			size = 2
		}
		k := r[2] & 0x1FFFFF
		if n == 0x0C {
			k = (k + 7) &^ 7
		}
		if k == 0 || refused(r[0], k*4) {
			m.idle(4)
			if n == 0x0B {
				r[3] = 0x170
			}
			return true
		}
		switch {
		case size == 2:
			m.idle(21)
		case n == 0x0C && r[2]&(1<<24) != 0:
			m.idle(27)
		default:
			m.idle(19)
		}
		r[4], r[5] = r[0], r[1] // to be given back
		r[2], r[3] = k, r[2]
		if r[3]&(1<<24) != 0 { // the same over and over
			if size == 4 {
				if r[12] = m.read32(r[0]); n == 0x0C {
					r[12] = bits.RotateLeft32(r[12], -int(r[0]&3)*8)
				}
				r[0] += 4
			} else {
				r[12] = m.loadHalf(r[0])
			}
		}
		return false
	case 0x10:
		r[3], r[12], r[4], r[5] = r[2], 0, 0, 0
		r[2] = uint32(m.read16(r[3]))
		return refused(r[0], r[2]) || r[2] == 0
	case 0x1F:
		m.midiKey()
	default: // the packed ones begin with their kind and size
		head := m.read32(r[0])
		size := head >> 8
		if refused(r[0]+4, size&0x1FFFFF) {
			return true
		}
		r[0] += 4
		r[2], r[3], r[12], r[4] = size, 0, 0, 0
		if n != 0x16 && n != 0x18 {
			r[5] = 0
		}
		if n == 0x13 {
			r[3] = r[0] + 1 // the tree's root
			r[4] = r[3]
			r[0] += uint32(m.read8(r[0]))*2 + 2
			r[12] = head & 15
		}
		return size == 0
	}
	return true
}

// serveMore does the next bit of service n.
func (m *Machine) serveMore(n uint32) (done bool) {
	r := &m.R
	switch n {
	case 0x0B:
		m.copyOne()
	case 0x0C:
		m.copyEight()
	case 0x0E:
		m.bgAffine()
	case 0x0F:
		m.objAffine()
	case 0x10:
		done = m.unpackUnit()
	case 0x11, 0x12:
		done = m.unpackLZ(n == 0x12)
	case 0x13:
		done = m.unpackBit()
	case 0x14, 0x15:
		done = m.unpackRun(n == 0x15)
	case 0x18:
		done = m.undiffWide()
	default:
		done = m.undiff(n == 0x17)
	}
	if n < 0x10 {
		r[2]--
		done = int32(r[2]) <= 0
	}
	if !done { // where they got to is what they leave, but for these
		return false
	}
	switch {
	case n == 0x0B && r[3]&(1<<26) == 0:
		r[0], r[1] = r[4], r[5]
	case n == 0x0C && r[3]&(1<<24) != 0:
		r[0] = r[4]
	}
	switch n { // games go even by what is left in R3
	case 0x0C:
		r[3] = r[12]
	case 0x10, 0x11:
		r[3] = 0
	case 0x12:
		r[1] -= r[5] >> 8 & 1
		r[3] = r[5] & 0xFF
	case 0x13:
		r[3] = r[5]
	case 0x15:
		r[1] -= r[5] >> 8 & 1
	case 0x18:
		r[3] = r[12]
		return true
	}
	if n == 0x0B || n >= 0x14 {
		r[3] = 0x170
	}
	return true
}

// --- reckoning ---

func (m *Machine) divide(n, by uint32) {
	a, b := int64(int32(n)), int64(int32(by))
	if b == 0 { // the console's own never comes back from this
		m.R[0], m.R[1], m.R[3] = 1|uint32(a>>63), n, 1
		return
	}
	q := a / b
	m.R[0], m.R[1] = uint32(q), uint32(a%b)
	m.R[3] = uint32(max(q, -q))
	m.idle(max(17, 13*bits.Len32(m.R[3])-1))
}

func (m *Machine) root() {
	n := m.R[0]
	v := uint32(0)
	for bit := uint32(1) << 15; bit > 0; bit >>= 1 {
		if t := v | bit; t*t <= n {
			v = t
		}
	}
	m.R[0] = v
	if m.R[1], m.R[3] = 0, 1; v > 0 {
		m.R[3] = n / v
		m.R[1] = uint32((uint64(v) + uint64(m.R[3])) / 2)
	}
	// the console's own comes nearer and nearer by dividing
	if n == 0 {
		m.idle(46)
		return
	}
	k := (bits.Len32(n) - 1) >> 1
	m.idle(22 + 19*k)
	for x := uint32(2) << k; n != 1<<(2*k); {
		q := n / x
		m.idle(15 + 13*bits.Len32(q)/2)
		if q >= x {
			break
		}
		x = (x + q) / 2
	}
}

// arcTan takes a tangent (1.14) and gives the angle, 0x10000 being a whole
// turn, by the console's polynomial.
func (m *Machine) arcTan(t uint32) uint32 {
	x := int32(t)
	sq := -(x * x >> 14)
	v := int32(0xA9)
	for _, k := range [...]int32{0x390, 0x91C, 0xFB6, 0x16AA, 0x2081, 0x3651, 0xA2F9} {
		v = v*sq>>14 + k
	}
	m.R[1], m.R[3] = uint32(sq), uint32(v)
	return uint32(v * x >> 16)
}

// arcTan2 gives the direction of a point.
func (m *Machine) arcTan2(x, y int32) {
	m.R[3] = 0x170
	quarter := uint32(0)
	switch {
	case y == 0:
		m.R[0] = uint32(x) >> 31 << 15
		m.idle(24)
		return
	case x == 0:
		m.R[0] = 0x4000 | uint32(y)>>31<<15
		m.idle(24)
		return
	case max(x, -x) > max(y, -y) || max(x, -x) == max(y, -y) && (x > 0 || y > 0): // nearer to the x axis
		if x < 0 {
			quarter = 0x8000
		}
		m.divide(uint32(y)<<14, uint32(x))
		m.R[0] = quarter + m.arcTan(m.R[0])
	default:
		quarter = 0x4000 | uint32(y)>>31<<15
		m.divide(uint32(x)<<14, uint32(y))
		m.R[0] = quarter - m.arcTan(m.R[0])
	}
	m.R[0] &= 0xFFFF
	m.R[3] = 0x170
	m.idle(120)
}

// sine of 256ths of a turn, 1.14, cut off toward 0.
func sine(n uint32) int32 {
	n &= 255
	v := int32(sines[min(n&127, 128-n&127)])
	if n >= 128 {
		return -v
	}
	return v
}

// sines are those of the first quarter.
var sines = [65]int16{
	0, 402, 803, 1205, 1605, 2005, 2404, 2801, 3196, 3589, 3980, 4369, 4756,
	5139, 5519, 5896, 6269, 6639, 7005, 7366, 7723, 8075, 8423, 8765, 9102,
	9434, 9759, 10079, 10393, 10701, 11002, 11297, 11585, 11866, 12139, 12406,
	12665, 12916, 13159, 13395, 13622, 13842, 14053, 14255, 14449, 14634,
	14810, 14978, 15136, 15286, 15426, 15557, 15678, 15790, 15892, 15985,
	16069, 16142, 16206, 16260, 16305, 16339, 16364, 16379, 16384,
}

// turned is the matrix for a size and an angle.
func (m *Machine) turned(sx, sy, angle uint16) (pa, pb, pc, pd int32) {
	s, c := sine(uint32(angle>>8)), sine(uint32(angle>>8)+64)
	x, y := int32(int16(sx)), int32(int16(sy))
	return x * c >> 14, -(x * s >> 14), y * s >> 14, y * c >> 14
}

func (m *Machine) bgAffine() {
	r := &m.R
	ox, oy := int32(m.read32(r[0])), int32(m.read32(r[0]+4))
	cx, cy := int32(m.loadSigned(r[0]+8)), int32(m.loadSigned(r[0]+10))
	sx, sy := uint16(m.loadSigned(r[0]+12)), uint16(m.loadSigned(r[0]+14))
	pa, pb, pc, pd := m.turned(sx, sy, uint16(m.loadHalf(r[0]+16)))
	m.write32(r[1]+8, uint32(ox-pa*cx-pb*cy))
	m.write32(r[1]+12, uint32(oy-pc*cx-pd*cy))
	for i, v := range [4]int32{pa, pb, pc, pd} {
		m.write16(r[1]+uint32(i)*2, uint16(v))
	}
	r[3] = uint32(pa)
	r[0] += 20
	r[1] += 16
	m.idle(63)
}

func (m *Machine) objAffine() {
	r := &m.R
	sx, sy := uint16(m.loadSigned(r[0])), uint16(m.loadSigned(r[0]+2))
	pa, pb, pc, pd := m.turned(sx, sy, uint16(m.loadHalf(r[0]+4)))
	for _, v := range [4]int32{pa, pb, pc, pd} {
		m.write16(r[1], uint16(v))
		r[1] += r[3]
	}
	r[0] += 8
	m.idle(39)
}

// keyRate is how fast key n of a keyboard plays: twice as fast an octave up.
func keyRate(n uint32) uint32 {
	return [12]uint32{ // 2^31 times the 12th root of 2, over and over
		2147483648, 2275179671, 2410468894, 2553802834, 2705659852, 2866546760,
		3037000500, 3217589947, 3408917802, 3611622603, 3826380858, 4053909305,
	}[n%12] >> (14 - n/12)
}

func (m *Machine) midiKey() {
	key, part := m.R[1], uint64(m.R[2]<<24)
	if key > 178 {
		key, part = 178, 255<<24
	}
	low, high := keyRate(key), keyRate(key+1)
	rate := uint64(low) + uint64(high-low)*part>>32
	m.R[0], m.R[1] = uint32(uint64(m.read32(m.R[0]+4))*rate>>32), uint32(rate)
	m.R[3] = 0x170
	m.idle(89)
}

// --- moving ---

func (m *Machine) copyOne() {
	r := &m.R
	m.idle(3)
	if r[3]&(1<<24) == 0 {
		m.idle(1)
	}
	if r[3]&(5<<24) == 0 {
		m.idle(1)
	}
	if r[3]&(1<<26) != 0 {
		if r[3]&(1<<24) == 0 {
			r[12] = m.read32(r[0])
			r[0] += 4
		}
		m.write32(r[1], r[12])
		r[1] += 4
		return
	}
	if r[3]&(1<<24) == 0 {
		r[12] = m.loadHalf(r[0]) // some games count on odd addresses
		r[0] += 2
	}
	m.write16(r[1], uint16(r[12]))
	r[1] += 2
}

func (m *Machine) copyEight() {
	r := &m.R
	var v [8]uint32
	if r[3]&(1<<24) == 0 {
		for i := range v {
			v[i] = m.readBlock(r[0], i == 0)
			r[0] += 4
		}
		r[12] = v[1]
		m.idle(2)
	} else {
		m.idle(1)
		for i := range v {
			v[i] = r[12]
		}
	}
	for i := range v {
		m.writeBlock(r[1], v[i], i == 0)
		r[1] += 4
	}
	r[2] -= 7
}

// --- unpacking ---

// put stores the next byte of what is unpacked: by itself, or where that
// isn't possible (video memory) with its neighbour, R5 having the first one
// and bit 8 saying so.
func (m *Machine) put(v byte, pairs bool) {
	r := &m.R
	switch {
	case !pairs:
		m.write8(r[1], v)
	case r[5]&0x100 == 0:
		r[5] = 0x100 | uint32(v)
		r[1]++
		return
	default:
		m.write16(r[1]-1, uint16(r[5]&0xFF)|uint16(v)<<8)
		r[5] = 0
	}
	r[1]++
}

// unpackLZ: a byte of 8 flags, then for each a byte, or two that say how far
// back and how many to copy. R3 has the flags to come below a 1, R12 how many
// are still to copy and R4 from how far back.
func (m *Machine) unpackLZ(pairs bool) (done bool) {
	r := &m.R
	cost := &costLZ[0]
	if pairs {
		cost = &costLZ[1]
	}
	switch {
	case r[12] > 0:
		at := r[1] - r[4]
		var v byte
		if pairs { // of what is stored already
			second := (at ^ r[1] ^ r[5]>>8) & 1
			v = byte(m.loadHalf(at-second) >> (second * 8))
		} else {
			v = m.read8(at)
		}
		m.put(v, pairs)
		r[12]--
		m.idle(cost.copy)
		if r[12] > 0 {
			return false
		}
	case r[3]&0xFF == 0:
		r[3] = uint32(m.read8(r[0]))<<1 | 1
		r[0]++
		m.idle(cost.flags)
		return false
	case r[3]&0x100 != 0:
		a, b := m.read8(r[0]), m.read8(r[0]+1)
		r[0] += 2
		r[12] = uint32(a>>4) + 3
		r[4] = uint32(a&15)<<8 + uint32(b) + 1
		r[2] -= r[12]
		r[3] = r[3] << 1 & 0x1FF
		m.idle(cost.copied)
		return false
	default:
		m.put(m.read8(r[0]), pairs)
		r[0]++
		r[2]--
		r[3] = r[3] << 1 & 0x1FF
		m.idle(cost.one)
	}
	return int32(r[2]) <= 0
}

// unpackRun: a length, its top bit saying whether one byte follows that is
// repeated, or as many as that. R12 has how many are to come, R4 the one, or
// 100.
func (m *Machine) unpackRun(pairs bool) (done bool) {
	r := &m.R
	cost := &costRun[0]
	if pairs {
		cost = &costRun[1]
	}
	if r[12] == 0 {
		n := uint32(m.read8(r[0]))
		r[0]++
		if n&0x80 != 0 {
			r[12] = n&0x7F + 3
			r[4] = uint32(m.read8(r[0]))
			r[0]++
			m.idle(cost.same)
		} else {
			r[12], r[4] = n+1, 0x100
			m.idle(cost.other)
		}
		r[2] -= r[12]
		return false
	}
	if r[5] != 0 {
		m.idle(1)
	}
	if r[4] == 0x100 {
		m.put(m.read8(r[0]), pairs)
		r[0]++
		m.idle(cost.otherEach)
	} else {
		m.put(byte(r[4]), pairs)
		m.idle(cost.sameEach)
	}
	r[12]--
	return r[12] == 0 && int32(r[2]) <= 0
}

// undiff: each is what to add to the last (R4).
func (m *Machine) undiff(pairs bool) (done bool) {
	r := &m.R
	r[4] += uint32(m.read8(r[0]))
	r[0]++
	r[2]--
	m.put(byte(r[4]), pairs)
	m.idle(7)
	if pairs {
		m.idle(7)
	}
	return int32(r[2]) <= 0
}

func (m *Machine) undiffWide() (done bool) {
	r := &m.R
	r[12] = m.loadHalf(r[0])
	r[4] += r[12]
	m.write16(r[1], uint16(r[4]))
	r[0] += 2
	r[1] += 2
	r[2] -= 2
	m.idle(7)
	return int32(r[2]) <= 0
}

// unpackBit follows one bit of Huffman's code: R3 is the tree's root and R4
// where in it we are, R12 has the size of a unit, how many of the bits read
// are left (from bit 8) and how much of the word being made is there (from
// bit 16), R5 is that word and R6 the bits.
func (m *Machine) unpackBit() (done bool) {
	r := &m.R
	if r[12]>>8&0xFF == 0 {
		r[6] = m.read32(r[0])
		r[0] += 4
		r[12] |= 32 << 8
		m.idle(9)
	}
	node := uint32(m.read8(r[4]))
	way := r[6] >> 31
	r[6] <<= 1
	r[12] -= 1 << 8
	r[4] = r[4]&^1 + node&0x3F*2 + 2 + way
	m.idle(24)
	if node<<way&0x80 == 0 { // on it goes
		return false
	}
	unit := r[12] & 15
	r[5] = r[5]>>unit | uint32(m.read8(r[4]))<<(32-unit)
	r[12] += unit << 16
	r[4] = r[3]
	m.idle(14)
	if r[12]>>16 < 32 {
		return false
	}
	r[12] &= 0xFFFF
	m.write32(r[1], r[5])
	r[1] += 4
	r[2] -= 4
	return int32(r[2]) <= 0
}

// unpackUnit makes one unit of some bits into one of more: R3 is where that
// is described, R12 the byte read and from bit 8 how much of it is used, R4
// how much of the word being made (R5) is there.
func (m *Machine) unpackUnit() (done bool) {
	r := &m.R
	how := m.word(r[3])
	from, to := how>>16&0xFF, how>>24
	add := m.word(r[3] + 4)
	if r[12]>>8 == 0 {
		r[12] = uint32(m.read8(r[0]))
		r[0]++
		m.idle(12)
	}
	v := r[12] & 0xFF >> (r[12] >> 8) & (1<<from - 1)
	if v != 0 || add>>31 != 0 {
		v += add & 0x7FFFFFFF
	}
	r[5] |= v << r[4]
	r[4] += to
	m.idle(18)
	if r[4] >= 32 {
		m.write32(r[1], r[5])
		r[1] += 4
		r[4], r[5] = 0, 0
		m.idle(1)
	}
	if r[12] += from << 8; r[12]>>8 >= 8 {
		r[12] = 0
		r[2]--
		return r[2] == 0
	}
	return false
}

// How long they take, besides the memory they read and write.
var (
	costBegin = [32]int{0x10: 52, 0x11: 4, 0x12: 14, 0x13: 35, 0x14: 17, 0x15: 21, 0x16: 4, 0x17: 6, 0x18: 4}
	costLZ    = [2]struct{ flags, one, copied, copy int }{{5, 12, 21, 3}, {5, 16, 24, 17}}
	costRun   = [2]struct{ same, other, sameEach, otherEach int }{{13, 8, 2, 5}, {23, 16, 11, 11}}
)
