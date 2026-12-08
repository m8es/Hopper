package pixter

// The LH75411 has five GPIO blocks (GPIO0 at 0xfffdf000 down to GPIO4 at
// 0xfffdb000). Each holds two 8-bit ports: data A at +0x00, data B at
// +0x04, direction A at +0x08 and direction B at +0x0c (1 = output).
// A read of a data register returns the output latch on output pins and
// the outside world on input pins.

// gpioPort is one 8-bit port.
type gpioPort struct {
	out, dir uint8
}

// gpioBlock numbers: block n sits at 0xfffdf000 - n*0x1000.
func gpioBlock(a uint32) int { return int(0xfffdf000-(a&^0xfff)) >> 12 }

// port index: block*2 + (0 for A, 1 for B).
func (m *Color) gpioRead(a uint32) uint32 {
	b := gpioBlock(a)
	p := &m.gpio[b*2+int(a>>2&1)]
	if a&8 != 0 {
		return uint32(p.dir)
	}
	in := m.pins(b*2 + int(a>>2&1))
	return uint32(p.out&p.dir | in&^p.dir)
}

func (m *Color) gpioWrite(a uint32, v uint32) {
	b := gpioBlock(a)
	i := b*2 + int(a>>2&1)
	p := &m.gpio[i]
	if a&8 != 0 {
		p.dir = uint8(v)
	} else {
		p.out = uint8(v)
	}
	m.pinsChanged(i)
}

// level is what a port's pins carry: the output latch where driven, the
// outside world elsewhere.
func (m *Color) level(i int) uint8 {
	p := &m.gpio[i]
	return p.out&p.dir | m.pins(i)&^p.dir
}

// Port indexes used by the board.
const (
	gpio1A = 2
	gpio1B = 3
	gpio2A = 4
	gpio2B = 5
	gpio4B = 9
)

// pins returns what the outside world drives onto port i (pulled up
// where nothing drives).
func (m *Color) pins(i int) uint8 {
	switch i {
	case gpio1A:
		if m.xbus.driving {
			return m.xbus.data & 0xe0
		}
	case gpio1B:
		if m.xbus.driving {
			return (m.xbus.data & 0x1f) << 2
		}
	case gpio2B:
		v := m.In[i] &^ 0x42
		if m.snd.inner.playing() {
			v |= 0x02
		}
		if m.snd.cart.playing() {
			v |= 0x40
		}
		return v
	}
	return m.In[i]
}

// pinsChanged is called after port i's latch or direction changes.
func (m *Color) pinsChanged(i int) {
	if i == gpio1B || i == gpio2B {
		m.melodyLines()
	}
	if i == gpio2A {
		ctl := m.level(gpio2A)
		bus := m.level(gpio1A)&0xe0 | m.level(gpio1B)>>2&0x1f
		m.xbus.strobe(ctl, bus)
	}
}
