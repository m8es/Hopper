package leappad

// A stand-in for the base unit's ROM.
//
// Hopper never uses LeapFrog's base ROM. Book cartridges carry their own
// kernel and only look things up in the base: a resource directory (pen
// correction matrices, a default calibration) and the base's instrument
// tables. This builds the few structures they read, from Hopper's own data:
//   - the resource directory pointer at 0x10140 (read by kernel and library),
//   - pen correction matrices (resource 3): sixteen identity matrices,
//   - the base sound tables at 0x10128 and 0x101A4, where every sound is
//     silent.

const (
	baseSize   = 0x20000
	baseDir    = 0x12000 // resource directory
	baseMatrix = 0x0010  // resource 3, relative to the directory
	baseCal    = 0x0100  // resource 5 (default calibration), relative
)

func be16(b []byte, v int) { b[0], b[1] = byte(v>>8), byte(v) }
func be32(b []byte, v uint32) {
	b[0], b[1], b[2], b[3] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
}

// makeBase builds the stand-in base ROM for a cartridge.
func makeBase(cart []byte) []byte {
	b := make([]byte, baseSize)
	// Base sound tables (0x10128, and 0x101A4 for the second set): sound n
	// is the 16-bit entry at table + 2n, an offset from the table to the
	// sound's event list, with entry 127 standing in for empty entries. The
	// base's own sounds (its start-up jingle, for one) are not available, so
	// every entry here leads to one silent event that ends the sound.
	const table = 0x13000
	be32(b[0x10128:], table)
	be32(b[0x101A4:], table)
	be16(b[table+0xFE:], 0x4000)
	copy(b[table+0x4000:], []byte{0x00, 0x80, 0x00, 0x00})
	be32(b[0x10140:], baseDir)
	d := b[baseDir:]
	d[0] = 0x00 // below 0x80: an EEPROM is fitted, use it
	be16(d[3:], baseMatrix)
	be16(d[5:], baseCal)
	for i := 0; i < 16; i++ {
		m := d[baseMatrix+8*i:]
		be16(m[0:], 0x4000) // 1.0 in 2.14 fixed point
		be16(m[6:], 0x4000)
	}
	return b
}

// defaultEEPROM is a calibrated EEPROM for Hopper's ideal digitiser: version
// 4, correction matrix 0 for both pages, a valid checksum.
func defaultEEPROM(e *i2cEEPROM) {
	d := e.Data
	for i := 0; i < 0x7E; i++ {
		d[i] = 0
	}
	d[0] = 4
	sum := 0
	for i := 0; i < 0x7E; i++ {
		sum += int(d[i])
	}
	cs := 0xFFFF - sum
	d[0x7E], d[0x7F] = byte(cs>>8), byte(cs)
}

// UseBaseROM puts a dump of the base unit's ROM in place of the stand-in:
// the cartridge then finds the base's own sounds and instruments (its
// start-up jingle, chimes, the instruments some books' music uses) and the
// speech codebook. The cartridge's kernel still starts first, as with the
// stand-in. The pen correction matrices (resource 3) are set to identity,
// since Hopper's pen is ideal, and the EEPROM-fitted flag is kept.
func (m *Machine) UseBaseROM(rom []byte) {
	n := 1
	for n < len(rom) {
		n <<= 1
	}
	b := make([]byte, n) // a power of two, so the chip select mirrors it
	copy(b, rom)
	for i := len(rom); i < n; i++ {
		b[i] = 0xFF
	}
	if len(b) > 0x10144 {
		dir := int(b[0x10140])<<24 | int(b[0x10141])<<16 | int(b[0x10142])<<8 | int(b[0x10143])
		if dir > 0 && dir+7 < len(b) {
			if mat := dir + (int(b[dir+3])<<8 | int(b[dir+4])); mat > dir && mat+16*8 <= len(b) {
				for i := 0; i < 16; i++ {
					q := b[mat+8*i:]
					be16(q[0:], 0x4000)
					be16(q[2:], 0)
					be16(q[4:], 0)
					be16(q[6:], 0x4000)
				}
			}
		}
	}
	m.Base = b
	m.realBase = true
	if len(rom) >= CodebookOffset+CodebookSize && ValidCodebook(rom[CodebookOffset:]) {
		m.Codebook = append([]byte(nil), rom[CodebookOffset:CodebookOffset+CodebookSize]...)
	}
}
