package lf2000

import "fmt"

// I2C master controller (register layout follows the Samsung S3C design, with
// a separate pending/hold register at 0x24) and simple register-map slaves.

// RegDev is an I2C slave whose first written byte selects a register.
type RegDev struct {
	Regs    [256]byte
	ptr     byte
	gotPtr  bool
	OnWrite func(reg, val byte)
	OnRead  func(reg byte) (byte, bool)
	prev    byte // register of the previous read
}

func (d *RegDev) lastReg() byte { return d.prev }

func (d *RegDev) start() { d.gotPtr = false }
func (d *RegDev) write(b byte) {
	if !d.gotPtr {
		d.ptr, d.gotPtr = b, true
		return
	}
	d.Regs[d.ptr] = b
	if d.OnWrite != nil {
		d.OnWrite(d.ptr, b)
	}
	d.ptr++
}
func (d *RegDev) read() byte {
	v := d.Regs[d.ptr]
	defer func(r byte) { d.prev = r }(d.ptr)
	if d.OnRead != nil {
		if o, ok := d.OnRead(d.ptr); ok {
			v = o
		}
	}
	d.ptr++
	return v
}

type i2c struct {
	m       *Machine
	irq     int
	iccr    uint32
	icsr    uint32
	idsr    byte
	regs    map[uint32]uint32
	busy    bool
	nack    bool
	pend    bool
	restart bool
	dummy   bool
	rx      bool
	devs    map[byte]*RegDev
	cur     *RegDev
}

func (c *i2c) addrPhase() {
	addr := c.idsr >> 1
	c.rx = c.idsr&1 != 0
	c.cur = c.devs[addr]
	c.nack = c.cur == nil
	if c.m.Debug != nil && c.irq == 33 {
		fmt.Fprintf(c.m.Debug, "[i2c1] start %02x rx=%v\n", addr, c.rx)
	}
	if c.nack && c.m.Debug != nil {
		fmt.Fprintf(c.m.Debug, "[i2c] bus irq%d: no device at 0x%02x\n", c.irq, addr)
	}
	if c.cur != nil && !c.rx {
		c.cur.start()
	}
	c.busy = true
	c.restart = false
	c.dummy = c.rx
	c.pend = true
}

func (c *i2c) upd() { c.m.SetIRQ(c.irq, c.pend && c.iccr&0x20 != 0) }

func (c *i2c) read(off uint32) uint32 {
	switch off {
	case 0x00:
		return c.iccr
	case 0x04:
		v := c.icsr &^ 0x2f
		if c.busy {
			v |= 0x20
		}
		if c.nack {
			v |= 1
		}
		return v
	case 0x0c:
		return uint32(c.idsr)
	case 0x24:
		if c.pend {
			return 1
		}
		return 0
	}
	return c.regs[off]
}

func (c *i2c) write(off, v uint32) {
	switch off {
	case 0x00:
		c.iccr = v
	case 0x04:
		c.icsr = v
		if v&0x20 != 0 {
			if !c.busy {
				c.addrPhase()
			} else {
				c.restart = true
			}
		} else if c.busy {
			c.busy, c.cur, c.restart = false, nil, false
		}
	case 0x0c:
		c.idsr = byte(v)
	case 0x24:
		if v&2 != 0 && c.busy && !c.pend {
			switch {
			case c.restart:
				c.addrPhase()
			case c.rx && c.dummy:
				// the first release after the address byte only turns the bus around
				c.dummy = false
				c.pend = true
			case c.rx:
				c.idsr = 0xff
				if c.cur != nil {
					c.idsr = c.cur.read()
				}
				if c.m.Debug != nil && c.irq == 33 {
					fmt.Fprintf(c.m.Debug, "[i2c1] rd %02x\n", c.idsr)
				}
				c.pend = true
			default:
				c.nack = c.cur == nil
				if c.cur != nil {
					c.cur.write(c.idsr)
				}
				if c.m.Debug != nil && c.irq == 33 {
					fmt.Fprintf(c.m.Debug, "[i2c1] wr %02x\n", c.idsr)
				}
				c.pend = true
			}
		}
		if v&1 != 0 && v&2 == 0 {
			c.pend = false
		}
	default:
		c.regs[off] = v
	}
	c.upd()
}

// ---- DMA ----

type dmaCh struct {
	src, dst uint32
	length   uint16
	reqid    uint16
	mode     uint32
	waiting  bool
	doneAt   uint64 // virtual time at which a paced (audio) transfer finishes; 0 = none
}

func (m *Machine) dmaRead(off uint32) uint32 {
	ch := &m.dma[off>>7]
	switch off & 0x7f {
	case 0x00:
		return ch.src
	case 0x04:
		return ch.dst
	case 0x08:
		return uint32(ch.length)
	case 0x0a:
		return uint32(ch.reqid)
	case 0x0c:
		return ch.mode
	}
	return 0
}

func (m *Machine) dmaWrite(off, v uint32) {
	ch := &m.dma[off>>7]
	switch off & 0x7f {
	case 0x00:
		ch.src = v
	case 0x04:
		ch.dst = v
	case 0x08:
		ch.length = uint16(v)
	case 0x0a:
		ch.reqid = uint16(v)
	case 0x0c:
		pend := ch.mode & (1 << 17)
		if v&(1<<17) != 0 {
			pend = 0
		}
		busy := ch.mode & (1 << 16)
		ch.mode = v&^(1<<17|1<<16) | pend | busy
		if v&(1<<19) != 0 && busy == 0 {
			m.dmaRun(ch)
		} else if v&(1<<19) == 0 && busy != 0 {
			ch.doneAt, ch.mode = 0, ch.mode&^(1<<16) // stopped by the driver
			m.dmaSched()
		}
	}
	m.dmaIRQ()
}

func (m *Machine) dmaIRQ() {
	any := false
	for i := range m.dma {
		if m.dma[i].mode&(1<<17) != 0 && m.dma[i].mode&(1<<18) != 0 {
			any = true
		}
	}
	m.SetIRQ(3, any)
}

func isIO(a uint32) bool { return a-IOBase < IOSize }

// dmaRun performs a transfer. Memory-to-peripheral data is handed to the
// peripheral model; peripheral-to-memory data is taken from it. SPI is
// full-duplex, so a receive transfer started before its transmit half waits.
func (m *Machine) dmaRun(ch *dmaCh) {
	n := int(ch.length) + 1
	done := func() { ch.mode = ch.mode&^(1<<19|1<<16) | 1<<17 }
	switch {
	case isIO(ch.dst) && ch.dst>>12 == 0xC000F: // SPI0 transmit
		if buf := m.ramAt(ch.src, n); buf != nil {
			m.spi0rx = append(m.spi0rx, m.NOR.Transfer(buf)...)
		}
		done()
		for i := range m.dma {
			if w := &m.dma[i]; w.waiting {
				m.dmaRun(w)
			}
		}
	case isIO(ch.src) && ch.src>>12 == 0xC000F: // SPI0 receive
		if len(m.spi0rx) < n {
			ch.waiting = true
			ch.mode |= 1 << 16
			return
		}
		ch.waiting = false
		if buf := m.ramAt(ch.dst, n); buf != nil {
			copy(buf, m.spi0rx[:n])
			m.ramWritten(ch.dst, n)
		}
		m.spi0rx = m.spi0rx[n:]
		done()
	case isIO(ch.dst) && ch.dst>>12 == 0xC001B: // I2S playback: takes as long as the samples last
		if buf := m.ramAt(ch.src, n); buf != nil && m.AudioOut != nil {
			m.AudioOut(buf)
		}
		ch.mode |= 1<<16 | 1<<19
		ch.doneAt = m.NowNS + uint64(n)*1e9/(AudioRate*4)
		m.dmaSched()
	case isIO(ch.src) && ch.src>>12 == 0xC001B:
		// I2S recording (the microphone): it fills at the sample rate,
		// with what AudioIn gives or silence. Finishing at once made a
		// recording program's driver spin.
		if buf := m.ramAt(ch.dst, n); buf != nil {
			if m.AudioIn == nil || !m.AudioIn(buf) {
				for i := range buf {
					buf[i] = 0
				}
			}
			m.ramWritten(ch.dst, n)
		}
		ch.mode |= 1<<16 | 1<<19
		ch.doneAt = m.NowNS + uint64(n)*1e9/(AudioRate*4)
		m.dmaSched()
	case isIO(ch.src):
		if buf := m.ramAt(ch.dst, n); buf != nil {
			for i := range buf {
				buf[i] = 0
			}
			m.ramWritten(ch.dst, n)
		}
		done()
	default:
		done()
	}
}

// AudioRate is the sample rate of the I2S output. The firmware's sound setup
// (ALSA dmix on hw:0) is fixed at 32 kHz, 16-bit little-endian stereo.
const AudioRate = 32000

// dmaSched records the earliest pending paced-transfer completion.
func (m *Machine) dmaSched() {
	m.dmaNext = 0
	for i := range m.dma {
		if t := m.dma[i].doneAt; t != 0 && (m.dmaNext == 0 || t < m.dmaNext) {
			m.dmaNext = t
		}
	}
}

// dmaTick completes paced transfers whose time has come.
func (m *Machine) dmaTick() {
	for i := range m.dma {
		ch := &m.dma[i]
		if ch.doneAt != 0 && ch.doneAt <= m.NowNS {
			ch.doneAt = 0
			ch.mode = ch.mode&^(1<<19|1<<16) | 1<<17
		}
	}
	m.dmaSched()
	m.dmaIRQ()
}
