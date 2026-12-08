package pixter

// The vectored interrupt controller at 0xfffff000, laid out like the
// ARM PL190: IRQStatus 0x000, FIQStatus 0x004, RawIntr 0x008,
// IntSelect 0x00c, IntEnable 0x010 (write 1s to enable), IntEnClear
// 0x014, SoftInt 0x018, SoftIntClear 0x01c, VectAddr 0x030,
// DefVectAddr 0x034, VectAddr0-15 0x100, VectCtrl0-15 0x200 (bit 5
// enable, bits 4:0 source).
//
// Sources: 0 watchdog, 4-6 timers 0-2, 7-13 external interrupts 0-6,
// 15 RTC, 16 ADC, 17 brown-out, 18 pen, 19 LCD, 20-24 SSP, 25-27
// UART1, 28 UART0, 29 UART2, 30 DMA.

type vic struct {
	raw, sel, en, soft uint32
	def                uint32
	addr               [16]uint32
	ctl                [16]uint32
	stack              []int // vector slots in service, 16 = default
	cur                uint32
}

func (v *vic) reset() { *v = vic{} }

func (v *vic) status() uint32 { return (v.raw | v.soft) & v.en }

func (v *vic) irq() uint32 { return v.status() &^ v.sel }
func (v *vic) fiq() uint32 { return v.status() & v.sel }

// masked is the IRQ set that may interrupt now: only sources more
// urgent than the one in service.
func (v *vic) irqLine() bool {
	s := v.irq()
	if s == 0 {
		return false
	}
	if len(v.stack) == 0 {
		return true
	}
	top := v.stack[len(v.stack)-1]
	for i := 0; i < top && i < 16; i++ {
		if v.ctl[i]&0x20 != 0 && s&(1<<(v.ctl[i]&31)) != 0 {
			return true
		}
	}
	return false
}

func (v *vic) read(o uint32) uint32 {
	switch o {
	case 0x000:
		return v.irq()
	case 0x004:
		return v.fiq()
	case 0x008:
		return v.raw | v.soft
	case 0x00c:
		return v.sel
	case 0x010:
		return v.en
	case 0x018:
		return v.soft
	case 0x030:
		// Reading the vector address marks the most urgent request as
		// in service.
		s := v.irq()
		for i := 0; i < 16; i++ {
			if v.ctl[i]&0x20 != 0 && s&(1<<(v.ctl[i]&31)) != 0 {
				v.stack = append(v.stack, i)
				v.cur = v.addr[i]
				return v.cur
			}
		}
		v.stack = append(v.stack, 16)
		v.cur = v.def
		return v.cur
	case 0x034:
		return v.def
	}
	if o >= 0x100 && o < 0x140 {
		return v.addr[(o-0x100)/4]
	}
	if o >= 0x200 && o < 0x240 {
		return v.ctl[(o-0x200)/4]
	}
	return 0
}

func (v *vic) write(o, x uint32) {
	switch o {
	case 0x00c:
		v.sel = x
	case 0x010:
		v.en |= x
	case 0x014:
		v.en &^= x
	case 0x018:
		v.soft |= x
	case 0x01c:
		v.soft &^= x
	case 0x030:
		if n := len(v.stack); n > 0 {
			v.stack = v.stack[:n-1]
		}
	case 0x034:
		v.def = x
	}
	if o >= 0x100 && o < 0x140 {
		v.addr[(o-0x100)/4] = x
	}
	if o >= 0x200 && o < 0x240 {
		v.ctl[(o-0x200)/4] = x & 0x3f
	}
}
