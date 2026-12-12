package zippity

// The sound unit at 0xD0400000 is laid out like Sunplus/GeneralPlus SPG2xx
// sound, with 32-bit registers (read from how the system software drives
// it, and checked against the sounds it plays):
//
//	0xE00         channels on, one bit each (0xE80 holds bits 16-31 again)
//	0xE04         main volume (7 bits)
//	0x1000+ch*64  a channel's attributes, a word each: 0 start address (in
//	              halfwords), 1 mode (bit 15 ADPCM, bit 14 16-bit samples,
//	              bits 12-13 one-shot or loop), 2 loop address, 3 volume
//	              (bits 0-6) and pan (bits 8-14), 5 envelope level (bits 0-6)
//	0x1800+ch*64  its phase registers: 4 the rate, as on the SPG2xx
//	              (rate = phase * 281250 / 2^19 Hz: 0x7482 is 16 kHz)
//
// Samples are 4-bit IMA ADPCM, four to a halfword low nibble first (the
// cartridges' "SPF2ALP" sounds), or 16-bit; 0xFFFF ends a sound.

const (
	spuBase  = 0xD0400000
	spuRate  = 32000 // what Hopper plays
	spuChans = 32
)

type spuChan struct {
	on        bool
	addr      uint32 // halfword address of the current word
	nib       int    // nibble within it
	pred      int32
	idx       int
	frac      uint64 // position between samples, 32.32
	cur, prev int32
}

type spu struct {
	ch     [spuChans]spuChan
	out    []byte
	acc    uint64 // output samples owed, 32.32
	enable uint32
}

var imaSteps = [89]int32{7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45,
	50, 55, 60, 66, 73, 80, 88, 97, 107, 118, 130, 143, 157, 173, 190, 209, 230, 253, 279, 307, 337, 371,
	408, 449, 494, 544, 598, 658, 724, 796, 876, 963, 1060, 1166, 1282, 1411, 1552, 1707, 1878, 2066,
	2272, 2499, 2749, 3024, 3327, 3660, 4026, 4428, 4871, 5358, 5894, 6484, 7132, 7845, 8630, 9493,
	10442, 11487, 12635, 13899, 15289, 16818, 18500, 20350, 22385, 24623, 27086, 29794, 32767}

var imaIndex = [8]int{-1, -1, -1, -1, 2, 4, 6, 8}

func (m *Machine) spuReg(ch, i int) uint32 { return m.regs[spuBase+0x1000+uint32(ch)*64+uint32(i)*4] }

func (m *Machine) halfword(a uint32) uint32 {
	o := memAt(a * 2)
	if int(o)+1 >= len(m.mem) {
		return 0xFFFF
	}
	return uint32(m.mem[o]) | uint32(m.mem[o+1])<<8
}

// next decodes the channel's next sample; false at the end of the sound.
func (m *Machine) spuNext(c *spuChan, ch int) bool {
	mode := m.spuReg(ch, 1)
	w := m.halfword(c.addr)
	if w == 0xFFFF {
		if mode>>12&3 == 2 { // loop
			c.addr = m.spuReg(ch, 2)
			c.nib = 0
			w = m.halfword(c.addr)
			if w == 0xFFFF {
				return false
			}
		} else {
			return false
		}
	}
	if mode&0x8000 == 0 { // 16-bit samples, offset binary
		c.cur = int32(w) - 0x8000
		c.addr++
		return true
	}
	n := int(w >> (4 * c.nib) & 15)
	st := imaSteps[c.idx]
	d := st >> 3
	if n&4 != 0 {
		d += st
	}
	if n&2 != 0 {
		d += st >> 1
	}
	if n&1 != 0 {
		d += st >> 2
	}
	if n&8 != 0 {
		c.pred -= d
	} else {
		c.pred += d
	}
	c.pred = max(-32768, min(32767, c.pred))
	c.idx = max(0, min(88, c.idx+imaIndex[n&7]))
	c.cur = c.pred
	if c.nib++; c.nib == 4 {
		c.nib = 0
		c.addr++
	}
	return true
}

// spuRun makes a 60th of a second of sound.
func (m *Machine) spuRun() {
	s := &m.snd
	en := m.regs[spuBase+0xE00]
	for ch := 0; ch < spuChans; ch++ {
		bit := uint32(1) << ch
		c := &s.ch[ch]
		if en&bit != 0 && s.enable&bit == 0 { // just switched on
			*c = spuChan{on: true, addr: m.spuReg(ch, 0)}
		}
		if en&bit == 0 {
			c.on = false
		}
	}
	s.enable = en
	s.acc += uint64(spuRate) << 32 / 60
	n := int(s.acc >> 32)
	s.acc &= 1<<32 - 1
	main := int32(m.regs[spuBase+0xE04] & 0x7F)
	for i := 0; i < n; i++ {
		var l, r int32
		for ch := 0; ch < spuChans; ch++ {
			c := &s.ch[ch]
			if !c.on {
				continue
			}
			phase := uint64(m.regs[spuBase+0x1800+uint32(ch)*64+16]&0xFFFF) | uint64(m.regs[spuBase+0x1800+uint32(ch)*64]&7)<<16
			c.frac += phase * 281250 << 13 / spuRate // samples per output sample, 32.32
			for c.frac >= 1<<32 {
				c.frac -= 1 << 32
				c.prev = c.cur
				if !m.spuNext(c, ch) {
					c.on = false
					m.regs[spuBase+0xE00] &^= 1 << ch
					m.regs[spuBase+0xE80] &^= 1 << ch >> 16
					s.enable &^= 1 << ch
					break
				}
			}
			if !c.on {
				continue
			}
			pv := m.spuReg(ch, 3)
			vol := int32(pv&0x7F) * int32(m.spuReg(ch, 5)&0x7F)
			pan := int32(pv >> 8 & 0x7F)
			v := c.cur * vol / (127 * 127)
			l += v * (127 - pan) / 64
			r += v * pan / 64
		}
		l = max(-32768, min(32767, l*main/127))
		r = max(-32768, min(32767, r*main/127))
		s.out = append(s.out, byte(l), byte(l>>8), byte(r), byte(r>>8))
	}
}

// TakeAudio hands over the sound made since the last call: 16-bit stereo
// at 32 kHz.
func (m *Machine) TakeAudio() []byte {
	b := m.snd.out
	m.snd.out = nil
	return b
}
