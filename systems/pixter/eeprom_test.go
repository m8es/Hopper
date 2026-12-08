package pixter

import "testing"

// A bit-banged master writing two bytes and reading them back.
type i2cMaster struct{ e *i2cEEPROM }

func (m i2cMaster) set(scl, sda bool) { m.e.lines(scl, sda) }
func (m i2cMaster) start() {
	m.set(true, true)
	m.set(true, false)
	m.set(false, false)
}
func (m i2cMaster) stop() {
	m.set(false, false)
	m.set(true, false)
	m.set(true, true)
}
func (m i2cMaster) send(b byte) bool {
	for i := 7; i >= 0; i-- {
		bit := b>>uint(i)&1 != 0
		m.set(false, bit)
		m.set(true, bit)
		m.set(false, bit)
	}
	m.set(false, true)
	m.set(true, true)
	ack := !m.e.sda()
	m.set(false, true)
	return ack
}
func (m i2cMaster) recv(more bool) byte {
	var b byte
	for i := 0; i < 8; i++ {
		m.set(false, true)
		m.set(true, true)
		b = b<<1 | b2b(m.e.sda())
	}
	m.set(false, !more)
	m.set(true, !more)
	m.set(false, !more)
	return b
}

func TestEEPROM(t *testing.T) {
	e := &i2cEEPROM{}
	m := i2cMaster{e}
	m.start()
	if !m.send(0xa2) || !m.send(0x10) || !m.send(0x5a) || !m.send(0xc3) {
		t.Fatal("no ack on write")
	}
	m.stop()
	if e.Mem[0x110] != 0x5a || e.Mem[0x111] != 0xc3 {
		t.Fatalf("mem %02x %02x", e.Mem[0x110], e.Mem[0x111])
	}
	m.start()
	m.send(0xa2)
	m.send(0x10)
	m.start()
	if !m.send(0xa3) {
		t.Fatal("no ack on read address")
	}
	a := m.recv(true)
	b := m.recv(false)
	m.stop()
	if a != 0x5a || b != 0xc3 {
		t.Fatalf("read %02x %02x", a, b)
	}
}
