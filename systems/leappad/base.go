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
