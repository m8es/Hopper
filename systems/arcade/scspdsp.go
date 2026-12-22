package arcade

// The SCSP's effect DSP: a 128-step program run once a sample over the
// slots' effect sends (MIXS), with a 128-entry TEMP ring, 32 MEMS
// registers, a delay ring in sound RAM (at RBP, RBL words long) and 16
// outputs (EFREG), which are mixed by slots 0-15's EFSDL/EFPAN. Timing
// follows Mednafen's hardware-tested SCSP as described in Supermodel's
// notes: a memory read or write starts in one step and is done in the
// next; IWT stores the word read two or three steps before.
//
// Registers: 700h COEF (64), 780h MADRS (32), 800h MPRO (128 x 4 words),
// C00h TEMP, E00h MEMS, E80h MIXS (two words each), EC0h EFREG (16).

type scspDSP struct {
	coef     [64]uint16
	madrs    [32]uint16
	mpro     [128 * 4]uint16
	temp     [128]int32
	mems     [32]int32
	mixs     [16]int32
	efreg    [16]int16
	exts     [2]int16
	rbl, rbp uint32
	dec      uint32
	lastStep int
	stopped  bool

	inputs, acc, frc, y, adrs int32
	readPending               int
	writePending              bool
	rwAddr                    uint32
	writeVal                  uint16
	memVal                    int32
}

func sext(bits uint, v uint32) int32 { return int32(v<<(32-bits)) >> (32 - bits) }

func dspPack(v int32) uint16 {
	val := uint32(v)
	sign := val >> 23 & 1
	t := (val ^ val<<1) & 0xFFFFFF
	exp := uint32(0)
	for k := 0; k < 12; k++ {
		if t&0x800000 != 0 {
			break
		}
		t <<= 1
		exp++
	}
	if exp < 12 {
		val = val << exp & 0x3FFFFF
	} else {
		val <<= 11
	}
	val >>= 11
	val &= 0x7FF
	val |= sign << 15
	val |= exp << 11
	return uint16(val)
}

func dspUnpack(v uint16) int32 {
	sign := int32(v >> 15 & 1)
	exp := int32(v >> 11 & 0xF)
	u := int32(v&0x7FF) << 11
	if exp > 11 {
		exp = 11
		u |= sign << 22
	} else {
		u |= (sign ^ 1) << 22
	}
	u |= sign << 23
	u = u << 8 >> 8
	return u >> uint(exp)
}

func (d *scspDSP) word(ram []byte, a uint32) uint16 {
	o := (a & 0x7FFFF) * 2
	return uint16(ram[o])<<8 | uint16(ram[o+1])
}

func (d *scspDSP) memAccess(ram []byte) {
	if d.readPending != 0 {
		w := d.word(ram, d.rwAddr)
		if d.readPending == 2 {
			d.memVal = int32(int16(w)) << 8
		} else {
			d.memVal = dspUnpack(w)
		}
		d.readPending = 0
	} else if d.writePending {
		o := (d.rwAddr & 0x7FFFF) * 2
		ram[o], ram[o+1] = byte(d.writeVal>>8), byte(d.writeVal)
		d.writePending = false
	}
}

func (d *scspDSP) start() {
	d.stopped = false
	i := 127
	for ; i >= 0; i-- {
		p := d.mpro[i*4:]
		if p[0] != 0 || p[1] != 0 || p[2] != 0 || p[3] != 0 {
			break
		}
	}
	d.lastStep = i + 1
}

// step runs the program once (one sample).
func (d *scspDSP) step(ram []byte) {
	if d.stopped {
		return
	}
	rbl := d.rbl
	if rbl == 0 {
		rbl = 8 * 1024
	}
	for st := 0; st < d.lastStep; st++ {
		ip := d.mpro[st*4:]
		tra := uint32(ip[0] >> 8 & 0x7F)
		twt := ip[0]>>7&1 != 0
		twa := uint32(ip[0] & 0x7F)
		xsel := ip[1]>>15&1 != 0
		ysel := ip[1] >> 13 & 3
		ira := ip[1] >> 6 & 0x3F
		iwt := ip[1]>>5&1 != 0
		iwa := ip[1] & 0x1F
		table := ip[2]>>15&1 != 0
		mwt := ip[2]>>14&1 != 0
		mrd := ip[2]>>13&1 != 0
		ewt := ip[2]>>12&1 != 0
		ewa := ip[2] >> 8 & 0xF
		adrl := ip[2]>>7&1 != 0
		frcl := ip[2]>>6&1 != 0
		shift := ip[2] >> 4 & 3
		yrl := ip[2]>>3&1 != 0
		negb := ip[2]>>2&1 != 0
		zero := ip[2]>>1&1 != 0
		bsel := ip[2]&1 != 0
		coef := ip[3] >> 9 & 0x3F
		nofl := ip[3]>>8&1 != 0
		masa := ip[3] >> 2 & 0x1F
		adreb := ip[3]>>1&1 != 0
		nxadr := ip[3]&1 != 0

		switch {
		case ira <= 0x1F:
			d.inputs = sext(24, uint32(d.mems[ira]))
		case ira <= 0x2F:
			d.inputs = sext(20, uint32(d.mixs[ira-0x20])) << 4
		case ira <= 0x31:
			d.inputs = int32(d.exts[ira-0x30]) << 8
		}
		inputs := d.inputs
		var y int32
		switch ysel {
		case 0:
			y = d.frc
		case 1:
			y = int32(d.coef[coef] >> 3)
		case 2:
			y = d.y >> 11 & 0x1FFF
		default:
			y = d.y >> 4 & 0x0FFF
		}
		y = sext(13, uint32(y))
		if yrl {
			d.y = inputs & 0xFFFFFF
		}
		shifted := d.acc
		if shift == 1 || shift == 2 {
			shifted *= 2
		}
		if shift < 2 {
			shifted = min(max(shifted, -0x800000), 0x7FFFFF)
		} else {
			shifted = sext(24, uint32(shifted))
		}
		if frcl {
			if shift == 3 {
				d.frc = shifted & 0x0FFF
			} else {
				d.frc = shifted >> 11 & 0x1FFF
			}
		}
		temp := sext(24, uint32(d.temp[(tra+d.dec)&0x7F]))
		x := temp
		if xsel {
			x = inputs
		}
		b := temp
		if bsel {
			b = d.acc
		}
		if negb {
			b = -b
		}
		if zero {
			b = 0
		}
		prod := int64(x) * int64(y) >> 12
		d.acc = sext(26, uint32(int32(prod)+b))
		if ewt {
			d.efreg[ewa] = int16(shifted >> 8)
		}
		if twt {
			d.temp[(twa+d.dec)&0x7F] = shifted
		}
		if iwt {
			d.mems[iwa] = d.memVal
		}
		d.memAccess(ram)
		addr := uint32(d.madrs[masa])
		if nxadr {
			addr++
		}
		if adreb {
			addr += uint32(sext(12, uint32(d.adrs)))
		}
		if !table {
			addr += d.dec
			addr &= rbl - 1
		} else {
			addr &= 0xFFFF
		}
		d.rwAddr = (addr + d.rbp<<12) & 0x7FFFF
		if mrd {
			d.readPending = 1
			if nofl {
				d.readPending = 2
			}
		}
		if mwt {
			d.writePending = true
			if nofl {
				d.writeVal = uint16(shifted >> 8)
			} else {
				d.writeVal = dspPack(shifted)
			}
		}
		if adrl {
			if shift == 3 {
				d.adrs = shifted >> 12 & 0xFFF
			} else {
				d.adrs = inputs >> 16 & 0xFFF
			}
		}
	}
	for st := d.lastStep; st < 128 && st < d.lastStep+2; st++ {
		d.memAccess(ram)
		d.rwAddr = (((uint32(d.madrs[0]) + d.dec) & (rbl - 1)) + d.rbp<<12) & 0x7FFFF
		d.inputs = sext(24, uint32(d.mems[0]))
		t := sext(24, uint32(d.temp[d.dec&0x7F]))
		prod := int64(t) * int64(sext(13, uint32(d.frc))) >> 12
		d.acc = sext(26, uint32(int32(prod)+t))
	}
	d.dec--
	d.mixs = [16]int32{}
}

func (d *scspDSP) read(a uint32) uint16 {
	switch {
	case a < 0x780:
		return d.coef[(a-0x700)/2]
	case a < 0x7C0:
		return d.madrs[(a-0x780)/2]
	case a < 0x800:
		return 0
	case a < 0xC00:
		return d.mpro[(a-0x800)/2]
	case a < 0xE00:
		t := d.temp[a>>2&0x7F]
		if a&2 != 0 {
			return uint16(t >> 8)
		}
		return uint16(t & 0xFF)
	case a < 0xE80:
		m := d.mems[a>>2&0x1F]
		if a&2 != 0 {
			return uint16(m >> 8)
		}
		return uint16(m & 0xFF)
	case a < 0xEC0:
		m := d.mixs[a>>2&0xF]
		if a&2 != 0 {
			return uint16(m >> 4)
		}
		return uint16(m & 0xF)
	case a < 0xEE0:
		return uint16(d.efreg[(a-0xEC0)/2])
	}
	return 0
}

func (d *scspDSP) write(a uint32, v uint16) {
	switch {
	case a < 0x780:
		d.coef[(a-0x700)/2] = v
	case a < 0x7C0:
		d.madrs[(a-0x780)/2] = v
	case a < 0x800:
	case a < 0xC00:
		d.mpro[(a-0x800)/2] = v
	case a < 0xE00:
		t := &d.temp[a>>2&0x7F]
		if a&2 != 0 {
			*t = int32(int16(v))<<8 | *t&0xFF
		} else {
			*t = *t&^0xFF | int32(v&0xFF)
		}
	case a < 0xE80:
		m := &d.mems[a>>2&0x1F]
		if a&2 != 0 {
			*m = int32(int16(v))<<8 | *m&0xFF
		} else {
			*m = *m&^0xFF | int32(v&0xFF)
		}
	case a < 0xEC0:
		m := &d.mixs[a>>2&0xF]
		if a&2 != 0 {
			*m = int32(int16(v))<<4 | *m&0xF
		} else {
			*m = *m&^0xF | int32(v&0xF)
		}
	case a < 0xEE0:
		d.efreg[(a-0xEC0)/2] = int16(v)
	}
	if a == 0xBF0 {
		d.start()
	}
}
