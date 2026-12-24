package arcade

// z80DMA is Zilog's Z8410 DMA controller, as far as moving memory goes: it
// is programmed by a stream of bytes to its one port. Written from Zilog's
// data sheet.
type z80DMA struct {
	AtoB      bool
	StartA    uint16
	StartB    uint16
	Length    uint16 // less one
	StepA     int8
	StepB     int8
	CycleA    byte // clocks a byte takes on each side
	CycleB    byte
	ReadyHigh bool
	Restart   bool
	On        bool
	Force     bool
	Ready     bool // the pin
	A, B      uint16
	todo      [8]byte // the parameters still to come
	left      int
	readMask  byte
	Done      bool
}

// The parameters that can follow a command byte.
const (
	dmaALow = iota
	dmaAHigh
	dmaLenLow
	dmaLenHigh
	dmaBLow
	dmaBHigh
	dmaTimeA
	dmaTimeB
	dmaIRQ
	dmaMask
	dmaSkip
)

func (d *z80DMA) expect(what ...byte) {
	d.left = copy(d.todo[:], what)
}

func (d *z80DMA) reset() {
	ready := d.Ready
	*d = z80DMA{Ready: ready, CycleA: 4, CycleB: 4}
}

// write is a byte to the chip's port.
func (d *z80DMA) write(v byte) {
	if d.left > 0 {
		what := d.todo[0]
		copy(d.todo[:], d.todo[1:])
		d.left--
		d.parameter(what, v)
		return
	}
	var more []byte
	add := func(bit byte, what byte) {
		if v&bit != 0 {
			more = append(more, what)
		}
	}
	step := func() int8 {
		switch v >> 4 & 3 {
		case 0:
			return -1
		case 1:
			return 1
		}
		return 0
	}
	switch {
	case v&0x87 == 0x04: // group 1: port A
		d.StepA = step()
		add(0x40, dmaTimeA)
	case v&0x87 == 0x00: // group 2: port B
		d.StepB = step()
		add(0x40, dmaTimeB)
	case v&0x80 == 0: // group 0
		d.AtoB = v&4 != 0
		add(0x08, dmaALow)
		add(0x10, dmaAHigh)
		add(0x20, dmaLenLow)
		add(0x40, dmaLenHigh)
	case v&0x83 == 0x80: // group 3
		add(0x08, dmaSkip)
		add(0x10, dmaSkip)
		if v&0x40 != 0 {
			d.On = true
		}
	case v&0x83 == 0x81: // group 4
		add(0x04, dmaBLow)
		add(0x08, dmaBHigh)
		add(0x10, dmaIRQ)
	case v&0xC7 == 0x82: // group 5
		d.ReadyHigh = v&8 != 0
		d.Restart = v&0x20 != 0
	case v&0x83 == 0x83: // group 6
		d.command(v)
		return
	}
	d.expect(more...)
}

func (d *z80DMA) parameter(what, v byte) {
	lo := func(p *uint16) { *p = *p&0xFF00 | uint16(v) }
	hi := func(p *uint16) { *p = *p&0x00FF | uint16(v)<<8 }
	switch what {
	case dmaALow:
		lo(&d.StartA)
	case dmaAHigh:
		hi(&d.StartA)
	case dmaLenLow:
		lo(&d.Length)
	case dmaLenHigh:
		hi(&d.Length)
	case dmaBLow:
		lo(&d.StartB)
	case dmaBHigh:
		hi(&d.StartB)
	case dmaTimeA:
		d.CycleA = 4 - v&3
	case dmaTimeB:
		d.CycleB = 4 - v&3
		if v&0x20 != 0 {
			d.expect(dmaSkip) // the prescaler
		}
	case dmaIRQ:
		var more []byte
		if v&8 != 0 {
			more = append(more, dmaSkip)
		}
		if v&0x10 != 0 {
			more = append(more, dmaSkip)
		}
		d.expect(more...)
	case dmaMask:
		d.readMask = v
	}
}

func (d *z80DMA) command(v byte) {
	switch v {
	case 0xC3:
		d.reset()
	case 0xC7:
		d.CycleA = 4
	case 0xCB:
		d.CycleB = 4
	case 0xCF: // load
		d.A, d.B = d.StartA, d.StartB
		d.Force = false
		d.Done = false
	case 0xD3: // go on from here
		d.Done = false
	case 0xB3:
		d.Force = true
	case 0x87:
		d.On = true
	case 0x83:
		d.On = false
	case 0xBB:
		d.expect(dmaMask)
	}
}

// read is the chip's status.
func (d *z80DMA) read() byte {
	v := byte(0x3A)
	if d.Done {
		v &^= 0x20
		v |= 1
	}
	return v
}

// setReady sets the RDY pin.
func (d *z80DMA) setReady(on bool) { d.Ready = on }

// run moves the block if the chip is on and its RDY pin asks, and returns
// the clocks that took. A chip set to restart waits for RDY to go away and
// come back.
func (d *z80DMA) run(bus interface {
	Read(uint16) byte
	Write(uint16, byte)
}) int {
	ready := d.Force || d.Ready == d.ReadyHigh
	if !ready {
		if d.Restart {
			d.Done = false
		}
		return 0
	}
	if !d.On || d.Done {
		return 0
	}
	n := int(d.Length) + 1
	from, to, fromStep, toStep := d.A, d.B, d.StepA, d.StepB
	if !d.AtoB {
		from, to, fromStep, toStep = to, from, toStep, fromStep
	}
	for i := 0; i < n; i++ {
		bus.Write(to, bus.Read(from))
		from += uint16(int16(fromStep))
		to += uint16(int16(toStep))
	}
	d.A, d.B = from, to
	if !d.AtoB {
		d.A, d.B = to, from
	}
	d.Done = true
	if d.Restart {
		d.A, d.B = d.StartA, d.StartB
	} else {
		d.On = false
	}
	return n * int(d.CycleA+d.CycleB)
}
