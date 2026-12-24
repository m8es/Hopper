package sharc

// The I/O processor: its registers, the two external DMA channels (6 and
// 7), and the host's way in.

func (c *CPU) iopRead(a uint32) uint32 {
	switch a {
	case 0x00:
		return c.SYSCON
	case 0x37:
		return c.dmaStatus
	}
	return 0
}

// IOPWrite writes an I/O processor register.
func (c *CPU) IOPWrite(a, v uint32) {
	switch {
	case a == 0x00:
		c.SYSCON = v
	case a == 0x04: // the external port's buffer, 16 bits at a time
		c.HostDMA(c.hostShift, v)
		c.hostShift = (c.hostShift + 1) % 3
	case a == 0x1C || a == 0x1D:
		ch := a - 0x1C
		c.dma[ch].Control = v
		if v&1 != 0 {
			c.startDMA(ch)
		}
	case a >= 0x40 && a < 0x50:
		d := &c.dma[a>>3&1]
		*[...]*uint32{&d.IntIndex, &d.IntMod, &d.IntCount, &d.ChainPtr,
			&d.GP, &d.ExtIndex, &d.ExtMod, &d.ExtCount}[a&7] = v
	}
}

// HostIOP is the host writing one of those registers. The host's DMA
// control write only sets up its own transfer.
func (c *CPU) HostIOP(a, v uint32) {
	if a == 0x1C {
		if v != 0 {
			c.dma[0].Control = v
		}
		return
	}
	c.IOPWrite(a, v)
}

// HostDMA is the host sending the nth 16-bit piece of a program: three
// pieces, lowest first, make an instruction.
func (c *CPU) HostDMA(n, v uint32) {
	d := &c.dma[0]
	a := d.IntIndex&0x1FFFF | 0x20000
	sh := n % 3 * 16
	c.write48(a, c.read48(a)&^(0xFFFF<<sh)|uint64(v&0xFFFF)<<sh)
	if n%3 == 2 {
		d.IntIndex += d.IntMod
	}
}

// How a transfer packs words.
const (
	pack16to32 = 1
	pack8to48  = 4
)

func (c *CPU) startDMA(ch uint32) {
	d := &c.dma[ch]
	out := d.Control>>2&1 != 0
	if d.Control>>1&1 != 0 {
		c.chainDMA(ch, d.ChainPtr, out)
		return
	}
	t := transfer{Active: true, Pack: d.Control >> 6 & 3, Transmt: out}
	in := d.IntIndex&0x1FFFF | 0x20000
	if out {
		t.Src, t.SrcMod, t.Count = in, d.IntMod, int32(d.IntCount)
		t.Dst, t.DstMod = d.ExtIndex, d.ExtMod
	} else {
		t.Src, t.SrcMod, t.Count = d.ExtIndex, d.ExtMod, int32(d.ExtCount)
		t.Dst, t.DstMod = in, d.IntMod
	}
	if d.Control>>5&1 != 0 {
		t.Pack = pack8to48
	}
	c.xfer[ch] = t
	c.dmaStatus |= 0x40 << ch
}

// chainDMA starts a transfer described by a block in memory, which is
// stored downwards from ptr.
func (c *CPU) chainDMA(ch, ptr uint32, out bool) {
	p := ptr&0x1FFFF | 0x20000
	w := func(n uint32) uint32 { return c.read32(p - n) }
	t := transfer{Active: true, Chained: true, Transmt: out, Chain: w(3)}
	in := w(0)&0x1FFFF | 0x20000
	if out {
		t.Src, t.SrcMod, t.Count = in, w(1), int32(w(2))
		t.Dst, t.DstMod = w(5), w(6)
	} else {
		t.Src, t.SrcMod, t.Count = w(5), w(6), int32(w(7))
		t.Dst, t.DstMod = in, w(1)
	}
	c.xfer[ch] = t
	c.dmaStatus |= 0x40 << ch
}

// stepDMA moves one word of a channel's transfer.
func (c *CPU) stepDMA(ch uint32) {
	t := &c.xfer[ch]
	if !t.Active {
		return
	}
	if t.Count > 0 {
		if t.Src >= external && !c.bus.Ready(t.Src, false) || t.Dst >= external && !c.bus.Ready(t.Dst, true) {
			return
		}
		switch t.Pack {
		case 0:
			c.write32(t.Dst, c.read32(t.Src))
			t.Src += t.SrcMod
			t.Count--
		case pack16to32:
			v := c.read32(t.Src)<<16 | c.read32(t.Src+1)&0xFFFF
			c.write32(t.Dst, v)
			t.Src += 2 * t.SrcMod
			t.Count -= 2
		case pack8to48:
			v := uint64(0)
			for i := uint32(0); i < 6; i++ {
				v |= uint64(c.read32(t.Src+i)&0xFF) << (8 * i)
			}
			c.write48(t.Dst, v)
			t.Src += 6 * t.SrcMod
			t.Count -= 6
		default:
			c.bad()
			t.Count = 0
		}
		t.Dst += t.DstMod
	}
	if t.Count > 0 {
		return
	}
	t.Active = false
	c.dmaStatus &^= 0x40 << ch
	if !t.Chained || t.Chain&0x20000 != 0 {
		c.raise(uint(16 + ch))
	}
	if t.Chain&0x1FFFF != 0 {
		c.chainDMA(ch, t.Chain, t.Transmt)
	}
}
