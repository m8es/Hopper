package arcade

// eeprom93c46 is a 93C46 serial EEPROM: 64 16-bit words over a
// three-wire interface (chip select, clock, data in, plus data out). A
// command is a start bit, two opcode bits and six address bits, clocked
// in on rising edges while chip select is high.
type eeprom93c46 struct {
	Mem      [64]uint16
	Dirty    bool
	cs, clk  bool
	shift    uint32 // bits clocked in
	n        int    // how many
	out      uint16 // bits to clock out (READ)
	outN     int
	do       bool
	writeOK  bool
	pendWr   int // WRITE/WRAL: the address (or -1 for all) waiting for its 16 data bits
	pendData bool
	prog     bool // a write or erase was taken: busy once chip select drops
	busy     int  // the reads for which DO still says busy

	bytes int // 1 if the chip is wired for 128 bytes, not 64 words
}

func newEEPROM93C46() *eeprom93c46 {
	e := &eeprom93c46{}
	for i := range e.Mem {
		e.Mem[i] = 0xFFFF
	}
	return e
}

// newEEPROM93C46x8 is the chip wired to hold 128 bytes, with seven address
// bits. Mem has the even bytes high.
func newEEPROM93C46x8() *eeprom93c46 {
	e := newEEPROM93C46()
	e.bytes = 1
	return e
}

func (e *eeprom93c46) load(addr int) uint16 {
	if e.bytes == 0 {
		return e.Mem[addr]
	}
	return e.Mem[addr>>1] >> (8 * (^addr & 1)) & 0xFF
}

func (e *eeprom93c46) store(addr int, v uint16) {
	if e.bytes != 0 {
		sh := 8 * (^addr & 1)
		addr >>= 1
		v = e.Mem[addr]&^(0xFF<<sh) | v&0xFF<<sh
	}
	e.Mem[addr] = v
	e.Dirty, e.prog = true, true
}

// readDO reads the data out line; while programming (chip selected), the
// first few reads say busy.
func (e *eeprom93c46) readDO() bool {
	if e.busy > 0 && e.cs {
		e.busy--
		e.do = e.busy == 0
		return false
	}
	return e.do
}

// write sets the three input lines.
func (e *eeprom93c46) write(cs, clk, di bool) {
	if !cs {
		e.cs, e.n, e.shift, e.outN, e.pendData = false, 0, 0, 0, false
		e.do = true // ready
		if e.prog { // programming: busy (DO low) for a while once selected again
			e.prog, e.busy = false, 4
		}
		e.clk = clk
		return
	}
	e.cs = true
	if e.busy > 0 {
		if clk && !e.clk && di { // a command's start bit: the status poll is over
			e.busy = 0
		}
		e.do = e.busy == 0
	}
	if clk && !e.clk { // rising edge
		e.rise(di)
	}
	e.clk = clk
}

func (e *eeprom93c46) rise(di bool) {
	if e.outN > 0 {
		e.outN--
		e.do = e.out>>e.outN&1 != 0
		return
	}
	if e.n == 0 && !di {
		return // waiting for the start bit
	}
	e.shift <<= 1
	if di {
		e.shift |= 1
	}
	e.n++
	bits := 16 >> e.bytes
	if e.pendData {
		if e.n == bits+1 { // the start bit counted once
			v := uint16(e.shift)
			if e.writeOK {
				if e.pendWr < 0 {
					e.fill(v)
				} else {
					e.store(e.pendWr, v)
				}
			}
			e.pendData, e.n, e.shift = false, 0, 0
			e.do = true
		}
		return
	}
	abits := 6 + e.bytes
	if e.n < 3+abits {
		return
	}
	op := e.shift >> abits & 3
	addr := int(e.shift) & (1<<abits - 1)
	e.n, e.shift = 0, 0
	switch op {
	case 2: // READ: a dummy 0, then the word
		e.out = e.load(addr)
		e.outN = bits
		e.do = false
	case 1: // WRITE
		e.pendWr, e.pendData, e.n = addr, true, 1
	case 3: // ERASE
		if e.writeOK {
			e.store(addr, 0xFFFF)
		}
	case 0:
		switch addr >> (abits - 2) {
		case 0: // EWDS
			e.writeOK = false
		case 3: // EWEN
			e.writeOK = true
		case 1: // WRAL
			e.pendWr, e.pendData, e.n = -1, true, 1
		case 2: // ERAL
			if e.writeOK {
				e.fill(0xFFFF)
			}
		}
	}
}

func (e *eeprom93c46) fill(v uint16) {
	for i := range 64 << e.bytes {
		e.store(i, v)
	}
}
