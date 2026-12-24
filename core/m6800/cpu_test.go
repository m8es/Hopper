package m6800

import "testing"

type ram [0x10000]uint8

func (r *ram) Read(a uint16) uint8     { return r[a] }
func (r *ram) Write(a uint16, v uint8) { r[a] = v }

func start(prog ...uint8) (*CPU, *ram) {
	m := &ram{}
	copy(m[0x1000:], prog)
	m[0xFFFE], m[0xFFF8], m[0xFFF9] = 0x10, 0x11, 0x00
	c := New(m)
	c.Reset()
	c.S = 0x01FF
	return c, m
}

// steps runs n instructions and returns the clocks they took.
func steps(c *CPU, n int) (cyc int) {
	for range n {
		cyc += c.Step()
	}
	return
}

func TestLoop(t *testing.T) {
	c, m := start(
		0x4F,     // CLRA
		0xC6, 10, // LDAB #10
		0x1B,       // loop: ABA
		0x5A,       // DECB
		0x26, 0xFC, // BNE loop
		0x97, 0x20, // STAA $20
	)
	if n := steps(c, 2+30+1); n != 4+10*8+4 {
		t.Errorf("%d clocks", n)
	}
	if m[0x20] != 55 || c.Bad != 0 {
		t.Errorf("the sum is %d", m[0x20])
	}
}

func TestCalls(t *testing.T) {
	c, m := start(
		0xCE, 0x20, 0x00, // LDX #$2000
		0x8D, 0x03, // BSR +3
		0xDF, 0x40, // STX $40
		0x3F,       // (not reached)
		0x86, 0x5A, // LDAA #$5A
		0xA7, 0x07, // STAA 7,X
		0x36, 0x33, // PSHA, PULB
		0x08, // INX
		0x39, // RTS
	)
	steps(c, 9)
	if m[0x2007] != 0x5A || c.B != 0x5A || m[0x40] != 0x20 || m[0x41] != 0x01 || c.S != 0x01FF {
		t.Errorf("%02x %02x %02x%02x S %04x", m[0x2007], c.B, m[0x40], m[0x41], c.S)
	}
}

// TestWait: WAI stacks the state once, and an interrupt returns after it.
func TestWait(t *testing.T) {
	c, m := start(0x0E, 0x86, 7, 0x3E, 0x97, 0x20)          // CLI, LDAA #7, WAI, STAA $20
	copy(m[0x1100:], []uint8{0x7C, 0x00, 0x21, 0x4F, 0x3B}) // INC $21, CLRA, RTI
	steps(c, 10)
	if m[0x21] != 0 || c.S != 0x01FF-7 {
		t.Fatalf("did not wait: S %04x", c.S)
	}
	c.IRQ = true
	c.Step()
	c.IRQ = false
	steps(c, 4)
	if m[0x21] != 1 || m[0x20] != 7 || c.S != 0x01FF {
		t.Errorf("count %d, A %d, S %04x", m[0x21], m[0x20], c.S)
	}
}

func TestFlags(t *testing.T) {
	c, _ := start()
	c.CC = FlagC
	c.X = 0x1234
	c.bus.Write(0x1000, 0x8C)
	c.bus.Write(0x1001, 0x12)
	c.bus.Write(0x1002, 0x34)
	if n := c.Step(); n != 3 || c.CC != FlagC|FlagZ {
		t.Errorf("CPX: %d clocks, flags %02x", n, c.CC)
	}
	for a := range 100 { // every decimal sum
		for b := range 100 {
			c.A = c.add(uint8(a/10<<4|a%10), uint8(b/10<<4|b%10), 0)
			c.daa()
			n := int(c.A>>4)*10 + int(c.A&15)
			if c.CC&FlagC != 0 {
				n += 100
			}
			if n != a+b {
				t.Fatalf("%d+%d is %d", a, b, n)
			}
		}
	}
	for op, want := range map[uint8]bool{0x22: false, 0x23: true, 0x2C: false, 0x2D: true, 0x2E: false, 0x2F: true, 0x20: true} {
		c.CC = FlagN | FlagC
		if c.cond(op) != want {
			t.Errorf("branch %02x is %v", op, !want)
		}
	}
}
