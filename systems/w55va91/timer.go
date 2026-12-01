package w55va91

import "fmt"

// Timers and interrupt controller, laid out as on Winbond's W90P710 family
// (the V.Reader kernel uses the same addresses).
//
// Timer (0xFFF81000): TCR0/TCR1 control (bit 30 count enable, bit 29
// interrupt enable, bits 28-27 mode: 0 one-shot, 1 periodic, 2 toggle; bit 26
// reset; bit 25 counting; bits 7-0 prescale), TICR0/TICR1 start count, TDR0/TDR1 count now, TISR
// interrupt flags (write 1 to clear), WTCR watchdog.
//
// Interrupt controller (0xFFF82000): SCRn source control, IRSR raw status,
// IASR active status, ISR, IPER (number of the interrupt to serve, times 4),
// ISNR (its number), IMR mask, OISR output status, MECR/MDCR enable/disable,
// SSCR/SCCR software set/clear, EOSCR end of service.

// TimerHz is the timers' input clock: the 27 MHz crystal. The kernel
// programs 540 x 100 counts per tick, which at 27 MHz is a tick every 2 ms
// (the kernel's HZ is 500). Counting at 5.4 MHz instead, as Hopper did until
// 0.19.0, ran the console's clock at a fifth of its speed: start-up took
// half a minute and books played in jerks, with the sound in bursts.
var TimerHz uint64 = 27000000

// Interrupt numbers, as far as known.
var (
	IRQTimer0 = 11
	IRQTimer1 = 12
	IRQUART0  = 10 // the kernels' own resource table says 10; 9 is the ADC's
)

type timer struct {
	tcr, ticr uint32
	start     uint64 // when the count was last loaded (ns)
	period    uint64 // ns per full count, 0 = stopped
}

type timers struct {
	m    *Machine
	t    [2]timer
	tisr uint32
	wtcr uint32
}

func (t *timer) load(now uint64) {
	t.start = now
	t.rate()
}

// rate works out the period from the timer's settings.
func (t *timer) rate() {
	t.period = 0
	if t.tcr&(1<<30) == 0 || t.ticr == 0 {
		return
	}
	pre := uint64(t.tcr&0xff) + 1
	t.period = uint64(t.ticr&0xffffff) * pre * 1e9 / TimerHz
	if t.period == 0 {
		t.period = 1
	}
}

func (ts *timers) read(r uint32) uint32 {
	now := ts.m.NowNS
	switch r {
	case 0x00, 0x04:
		t := &ts.t[r/4]
		v := t.tcr
		if t.period != 0 {
			v |= 1 << 25 // counting
		}
		return v
	case 0x08, 0x0c:
		return ts.t[(r-8)/4].ticr
	case 0x10, 0x14:
		t := &ts.t[(r-0x10)/4]
		if t.period == 0 {
			return 0
		}
		left := t.period - (now-t.start)%t.period
		return uint32(uint64(t.ticr&0xffffff) * left / t.period)
	case 0x18:
		return ts.tisr
	case 0x1c:
		return ts.wtcr
	}
	ts.m.note("R", timReg+r, 0)
	return 0
}

func (ts *timers) write(r, v uint32) {
	now := ts.m.NowNS
	if ts.m.Debug != nil && r < 0x10 {
		fmt.Fprintf(ts.m.Debug, "[timer] %02x <= %08x  pc=%08x\n", r, v, ts.m.CPU.R[15])
	}
	switch r {
	case 0x00, 0x04:
		t := &ts.t[r/4]
		t.tcr = v &^ (1 << 26)
		t.load(now)
	case 0x08, 0x0c:
		t := &ts.t[(r-8)/4]
		t.ticr = v
		t.load(now)
	case 0x18:
		ts.tisr &^= v
		ts.m.aic.update()
	case 0x1c:
		// watchdog: bit 0 restarts its count and clears itself at once. The
		// time-out itself is not modelled, so the watchdog never bites.
		ts.wtcr = v &^ 1
	default:
		ts.m.note("W", timReg+r, v)
	}
}

// update raises the timers' interrupts when they have counted out.
func (ts *timers) update() {
	now := ts.m.NowNS
	changed := false
	for i := range ts.t {
		t := &ts.t[i]
		if t.period == 0 || now < t.start+t.period {
			continue
		}
		ts.tisr |= 1 << i
		changed = true
		if (t.tcr>>27)&3 == 0 { // one-shot
			t.tcr &^= 1 << 30
			t.period = 0
		} else {
			t.start += (now - t.start) / t.period * t.period
		}
	}
	if changed {
		ts.m.aic.update()
	}
}

// next is when the next timer event is due (0 = none).
func (ts *timers) next() uint64 {
	var n uint64
	for i := range ts.t {
		t := &ts.t[i]
		if t.period != 0 {
			if e := t.start + t.period; n == 0 || e < n {
				n = e
			}
		}
	}
	return n
}

type aic struct {
	m     *Machine
	scr   [32]uint32
	imr   uint32
	soft  uint32
	serve int // interrupt being served, -1 none
}

// raw is the state of every interrupt source.
func (a *aic) raw() uint32 {
	m := a.m
	r := a.soft
	if m.tim.tisr&1 != 0 && m.tim.t[0].tcr&(1<<29) != 0 {
		r |= 1 << IRQTimer0
	}
	if m.tim.tisr&2 != 0 && m.tim.t[1].tcr&(1<<29) != 0 {
		r |= 1 << IRQTimer1
	}
	if m.uart.pending() {
		r |= 1 << IRQUART0
	}
	keyBits := uint32(keyIntBits)
	if IXL {
		keyBits = ixlKeyPins << 16
	}
	if m.gpio.isr&^(keyBits|cartIntBit) != 0 {
		r |= 1 << IRQGPIO
	}
	if m.gpio.isr&cartIntBit != 0 {
		r |= 1 << IRQCartridge
	}
	if m.gpio.isr&keyBits != 0 {
		r |= 1 << IRQKeypad
	}
	if m.apu.pending() {
		r |= 1 << IRQAPU
	}
	if m.lcdIRQ() {
		r |= 1 << IRQLCD
	}
	if m.adc.irq() {
		r |= 1 << IRQADC
	}
	if m.fmi.pending() {
		r |= 1 << IRQFMI
	}
	if m.gpuIRQ() {
		r |= 1 << IRQGPU
	}
	return r
}

func (a *aic) pendingNr() int {
	p := a.raw() & a.imr
	if p == 0 {
		return 0
	}
	for n := 1; n < 32; n++ {
		if p&(1<<n) != 0 {
			return n
		}
	}
	return 0
}

func (a *aic) update() {
	a.m.CPU.IRQLine = a.raw()&a.imr != 0
}

func (a *aic) read(r uint32) uint32 {
	switch {
	case r >= 0x04 && r <= 0x7c:
		return a.scr[r/4]
	}
	switch r {
	case 0x100:
		return a.raw()
	case 0x104, 0x108:
		return a.raw() & a.imr
	case 0x10c: // the number to serve, times 4
		return uint32(a.pendingNr()) << 2
	case 0x110:
		return uint32(a.pendingNr())
	case 0x114:
		return a.imr
	case 0x118:
		if a.raw()&a.imr != 0 {
			return 2
		}
		return 0
	}
	a.m.note("R", aicReg+r, 0)
	return 0
}

func (a *aic) write(r, v uint32) {
	switch {
	case r >= 0x04 && r <= 0x7c:
		a.scr[r/4] = v
		return
	}
	switch r {
	case 0x120:
		a.imr |= v
	case 0x124:
		a.imr &^= v
	case 0x128:
		a.soft |= v
	case 0x12c:
		a.soft &^= v
	case 0x130: // end of service
	default:
		a.m.note("W", aicReg+r, v)
	}
	a.update()
}

// PendingIRQ is the interrupts asking now, unmasked ones only (for tools).
func (m *Machine) PendingIRQ() uint32 { return m.aic.raw() & m.aic.imr }
