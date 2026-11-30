package lf2000

// SPI NOR flash (PMC PM25LD040, 512 KB) on SPI channel 0. It holds the boot
// loader and the tablet's manufacturing data (locale, serial, calibration).
// Chip select is GPIO B12, active low.

type SPINor struct {
	Data   []byte
	Dirty  bool
	cmd    byte
	n      int
	addr   uint32
	wel    bool
	active bool
}

func NewSPINor() *SPINor {
	d := make([]byte, 512<<10)
	for i := range d {
		d[i] = 0xff
	}
	return &SPINor{Data: d}
}

// Deselect ends the current command (chip select released).
func (f *SPINor) Deselect() {
	if f.active && (f.cmd == 0x02 || f.cmd == 0xD8 || f.cmd == 0x20 || f.cmd == 0xD7 || f.cmd == 0xC7 || f.cmd == 0x60 || f.cmd == 0x01) {
		f.wel = false
	}
	f.active, f.n = false, 0
}

var norID = []byte{0x7F, 0x9D, 0x7E}

// Transfer shifts tx out and returns what the chip shifted back.
func (f *SPINor) Transfer(tx []byte) []byte {
	rx := make([]byte, len(tx))
	for i, b := range tx {
		rx[i] = f.shift(b)
	}
	return rx
}

func (f *SPINor) shift(b byte) byte {
	if !f.active {
		f.active, f.cmd, f.n, f.addr = true, b, 0, 0
		switch b {
		case 0x06:
			f.wel = true
		case 0x04:
			f.wel = false
		case 0xC7, 0x60:
			if f.wel {
				for i := range f.Data {
					f.Data[i] = 0xff
				}
				f.Dirty = true
			}
		}
		return 0xff
	}
	f.n++
	switch f.cmd {
	case 0x9F:
		return norID[(f.n-1)%3]
	case 0xAB, 0x90:
		return 0x7E
	case 0x05:
		if f.wel {
			return 2
		}
		return 0
	case 0x03, 0x0B, 0x02, 0xD8, 0x20, 0xD7:
		if f.n <= 3 {
			f.addr = f.addr<<8 | uint32(b)
			if f.n == 3 && f.wel {
				var size uint32
				switch f.cmd {
				case 0xD8:
					size = 0x10000
				case 0x20, 0xD7:
					size = 0x1000
				}
				if size != 0 {
					base := f.addr &^ (size - 1) % uint32(len(f.Data))
					for i := base; i < base+size && int(i) < len(f.Data); i++ {
						f.Data[i] = 0xff
					}
					f.Dirty = true
				}
			}
			return 0xff
		}
		if f.cmd == 0x0B && f.n == 4 {
			return 0xff // dummy byte
		}
		a := f.addr % uint32(len(f.Data))
		switch f.cmd {
		case 0x03, 0x0B:
			f.addr++
			return f.Data[a]
		case 0x02:
			if f.wel {
				f.Data[a] &= b
				f.Dirty = true
				// programming wraps within the 256-byte page
				f.addr = f.addr&^0xff | (f.addr+1)&0xff
			}
		}
	}
	return 0xff
}
