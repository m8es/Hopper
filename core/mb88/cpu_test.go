package mb88

import "testing"

type pins struct {
	in  [8]byte
	out [8][]byte
}

func (p *pins) In(port int) byte     { return p.in[port] }
func (p *pins) Out(port int, v byte) { p.out[port] = append(p.out[port], v) }

// TestInterrupt: a pull of the IRQ pin runs the program at 2, which adds
// two ports in decimal and puts the result out, and returns.
func TestInterrupt(t *testing.T) {
	rom := make([]byte, 1024)
	copy(rom, []byte{
		0x68, 0x20, // JPL 020
		0x58, 0x80, // LXI 0; LYI 0
		0x12, 0x1D, // INK; ST
		0x81, 0x13, // LYI 1; IN (R1)
		0x80, 0x23, 0x0E, 0x10, // LYI 0; RSTC; ADC; DAA
		0x01,       // OUTO
		0x3E, 0x04, // EN external
		0x3C, // RTI
	})
	copy(rom[0x20:], []byte{0x3E, 0x04, 0x96, 0xE3}) // EN external; LI 6; JMP 023
	p := &pins{}
	p.in[PortK], p.in[PortR1] = 7, 5
	c := New(rom, p)
	for i := 0; i < 5; i++ {
		c.Step()
	}
	for n := 1; n <= 2; n++ {
		c.SetIRQ(true)
		for i := 0; i < 20; i++ {
			c.Step()
		}
		c.SetIRQ(false)
		if len(p.out[PortO]) != n || p.out[PortO][n-1] != 0x12 { // 2, and the carry
			t.Fatalf("after %d interrupts port O had %x", n, p.out[PortO])
		}
	}
	if c.PC != 0x23 {
		t.Errorf("back at %03x", c.PC)
	}
}

// TestSerial: four bits make a nibble, first bit lowest, held until tested.
func TestSerial(t *testing.T) {
	rom := make([]byte, 1024)
	rom[0], rom[1] = 0x3E, 0x20 // EN serial, then NOPs
	p := &pins{}
	p.in[PortSI] = 1
	c := New(rom, p)
	c.Step() // two cycles, two bits
	c.Step()
	p.in[PortSI] = 0
	c.Step()
	if c.serial != 7 || !c.serialFull {
		t.Errorf("serial %x, full %v", c.serial, c.serialFull)
	}
}

// TestTimer: the TC pin's falls count, and the overflow is seen once.
func TestTimer(t *testing.T) {
	rom := make([]byte, 1024)
	copy(rom, []byte{0x3E, 0x40, 0x9F, 0x05, 0x9E, 0x06}) // EN TC; TH=F, TL=E
	c := New(rom, &pins{})
	for i := 0; i < 5; i++ {
		c.Step()
	}
	for i := 0; i < 2; i++ {
		if c.overflow {
			t.Fatal("overflow early")
		}
		c.SetTC(true)
		c.SetTC(false)
	}
	if !c.overflow || c.timer != 0 {
		t.Errorf("timer %02x, overflow %v", c.timer, c.overflow)
	}
}
