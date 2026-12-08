package spg2xx

// Sound unit of the SPG2xx: 16 channels of 8-bit, 16-bit or 4-bit ADPCM
// samples read straight from ROM, each with a pitch, volume, pan and an
// envelope that the program or a table in ROM drives. The unit works in
// steps of 281250/4 Hz; a "beat" counter in the same steps interrupts the
// program to run its music player.
//
// Channel n: 0x3000 + n*16 (wave), 0x3200 + n*16 (phase). Globals at 0x3400.
//
// Register behaviour follows what is published about the chip in MAME's
// spg2xx_audio and in the Ribbit emulator's notes on the ClickStart.

// AudioRate is the rate of the samples AudioOut receives.
const AudioRate = 32000

const (
	spuTicks2 = 140625 // twice the unit's step rate, to stay in whole numbers

	chWaveLo   = 0x0
	chMode     = 0x1
	chLoopLo   = 0x2
	chPan      = 0x3
	chEnv0     = 0x4
	chEnvData  = 0x5
	chEnv1     = 0x6
	chEnvHi    = 0x7
	chEnvLo    = 0x8
	chWavePrev = 0x9
	chEnvLoop  = 0xa
	chWave     = 0xb

	gEnable   = 0x400
	gVolume   = 0x401
	gFIQEn    = 0x402
	gFIQStat  = 0x403
	gBeatBase = 0x404
	gBeat     = 0x405
	gEnvClk   = 0x406
	gRampDown = 0x40a
	gStop     = 0x40b
	gControl  = 0x40d
	gStatus   = 0x40f
	gEnvMode  = 0x415
	gRelease  = 0x416
	gEnvIRQ   = 0x417
)

type spuChan struct {
	acc      uint32 // position between samples, in 1/2^19 of a sample
	shift    uint   // position inside the current word (8-bit and ADPCM data)
	envAddr  uint32
	envFrame uint32
	rampFrm  uint32
	adSignal int32
	adStep   int32
	fiqOn    bool
	fiqAcc   uint32
}

type spu struct {
	ch       [16]spuChan
	tickAcc  uint32
	beatBase uint16
	outAcc   uint32
	sumL     int32
	sumR     int32
	sumN     int32
	buf      []int16
}

var envFrames = [16]uint32{4, 8, 16, 32, 64, 128, 256, 512, 1024, 2048, 4096, 8192, 8192, 8192, 8192, 8192}
var rampFrames = [8]uint32{13 * 4, 13 * 16, 13 * 64, 13 * 256, 13 * 1024, 13 * 4096, 13 * 8192, 13 * 8192}

// OKI (Dialogic) ADPCM.
var okiSteps = [49]int32{16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45, 50, 55, 60, 66, 73, 80, 88, 97, 107, 118, 130, 143, 157, 173, 190, 209, 230, 253, 279, 307, 337, 371, 408, 449, 494, 544, 598, 658, 724, 796, 876, 963, 1060, 1166, 1282, 1411, 1552}
var okiIndex = [8]int32{-1, -1, -1, -1, 2, 4, 6, 8}

func (c *spuChan) adpcm(n uint16) int32 {
	step := okiSteps[c.adStep]
	d := step >> 3
	if n&1 != 0 {
		d += step >> 2
	}
	if n&2 != 0 {
		d += step >> 1
	}
	if n&4 != 0 {
		d += step
	}
	if n&8 != 0 {
		d = -d
	}
	c.adSignal += d
	if c.adSignal > 2047 {
		c.adSignal = 2047
	} else if c.adSignal < -2048 {
		c.adSignal = -2048
	}
	c.adStep += okiIndex[n&7]
	if c.adStep < 0 {
		c.adStep = 0
	} else if c.adStep > 48 {
		c.adStep = 48
	}
	return c.adSignal * 16
}

func (m *Machine) spuRead(addr uint32) uint16 { return m.SPU[addr-0x3000] }

func (m *Machine) spuEnvFrames(n uint) uint32 {
	return envFrames[m.SPU[gEnvClk+n/4]>>(n%4*4)&0xf]
}

func (m *Machine) spuWrite(addr uint32, v uint16) {
	r := addr - 0x3000
	switch {
	case r < 0x200: // channel registers
		switch r & 0xf {
		case chPan:
			v &= 0x7f7f
		case chEnvData:
			v &= 0xff7f
		}
		m.SPU[r] = v
		return
	case r < 0x400: // phase registers
		o := r & 0xf
		if o < 4 {
			v &= 7
		}
		m.SPU[r] = v
		if (o == 0 || o == 4) && r < 0x300 {
			m.spu.ch[r>>4&0xf].acc = 0
		}
		return
	}
	switch r {
	case gEnable:
		changed := m.SPU[r] ^ v
		m.SPU[r] = v
		for n := uint(0); n < 16; n++ {
			bit := uint16(1) << n
			if changed&bit == 0 {
				continue
			}
			if v&bit != 0 {
				if m.SPU[gStop]&bit == 0 && m.SPU[gStatus]&bit == 0 {
					m.spuStart(n)
				}
			} else if m.SPU[gStatus]&bit != 0 {
				m.spuStop(n)
			}
		}
	case gVolume:
		m.SPU[r] = v & 0x7f
	case gFIQStat, gEnvIRQ: // write 1 to clear
		m.SPU[r] &^= v
		m.updateIRQ()
	case gBeatBase:
		m.SPU[r] = v & 0x07ff
		m.spu.beatBase = v & 0x07ff
	case gBeat: // bit 15 enable, bit 14 status (write 1 to clear), bits 13-0 count
		st := m.SPU[r] & 0x4000 &^ v
		m.SPU[r] = v&^0x4000 | st
		m.updateIRQ()
	case gEnvClk, gEnvClk + 1, gEnvClk + 2, gEnvClk + 3:
		changed := m.SPU[r] ^ v
		m.SPU[r] = v
		first := uint(r-gEnvClk) * 4
		for i := uint(0); i < 4; i++ {
			if changed&(0xf<<(4*i)) != 0 {
				m.spu.ch[first+i].envFrame = m.spuEnvFrames(first + i)
			}
		}
	case gRampDown:
		old := m.SPU[r]
		m.SPU[r] = v & m.SPU[gStatus]
		for n := uint(0); n < 16; n++ {
			if (old^m.SPU[r])&v&(1<<n) != 0 {
				m.spu.ch[n].rampFrm = rampFrames[m.SPU[0x200+n*16+3]&7]
			}
		}
	case gStop: // write 1 to clear; a channel still enabled then starts
		old := m.SPU[r]
		m.SPU[r] &^= v
		for n := uint(0); n < 16; n++ {
			bit := uint16(1) << n
			if (old^m.SPU[r])&bit != 0 && m.SPU[gEnable]&bit != 0 && m.SPU[gStatus]&bit == 0 {
				m.spuStart(n)
			}
		}
	case gControl:
		m.SPU[r] = v & 0x9fe8
	case gStatus:
	default:
		m.SPU[r] = v
	}
}

func (m *Machine) spuStart(n uint) {
	c := &m.spu.ch[n]
	m.SPU[gStatus] |= 1 << n
	reg := m.SPU[n*16 : n*16+16]
	reg[chEnvData] = reg[chEnvData]&0x7f | reg[chEnv1]&0xff<<8
	*c = spuChan{
		envAddr:  uint32(reg[chEnvHi]&0x3f)<<16 | uint32(reg[chEnvLo]),
		envFrame: c.envFrame,
		fiqOn:    m.SPU[gFIQEn]&(1<<n) != 0,
	}
	if c.envFrame == 0 {
		c.envFrame = 4
	}
}

func (m *Machine) spuStop(n uint) {
	bit := uint16(1) << n
	m.SPU[gStatus] &^= bit
	m.SPU[n*16+chMode] &^= 0x8000
	m.SPU[gRelease] &^= bit
	m.SPU[gRampDown] &^= bit
	m.spu.ch[n].fiqOn = false
}

// spuFetch reads the next sample of channel n into its data register; false
// when a one-shot sample has ended.
func (m *Machine) spuFetch(n uint) bool {
	c := &m.spu.ch[n]
	reg := m.SPU[n*16 : n*16+16]
	mode := reg[chMode]
	tone := mode >> 12 & 3
	waddr := uint32(mode&0x3f)<<16 | uint32(reg[chWaveLo])
	setAddr := func(a uint32) {
		reg[chWaveLo] = uint16(a)
		reg[chMode] = reg[chMode]&^0x3f | uint16(a>>16)&0x3f
	}
	end := func(flag bool) bool { // the end marker: stop, or go round the loop
		if tone == 1 {
			if flag {
				m.SPU[gStop] |= 1 << n
			}
			m.spuStop(n)
			return false
		}
		setAddr(uint32(mode>>6&0x3f)<<16 | uint32(reg[chLoopLo]))
		c.shift = 0
		return true
	}
	reg[chWavePrev] = reg[chWave]
	raw := reg[chWave]
	if tone != 0 {
		raw = m.Read(waddr)
	}
	switch {
	case mode&0x8000 != 0: // ADPCM, four samples a word
		if tone != 0 && raw == 0xffff {
			if !end(true) {
				return false
			}
			reg[chMode] &^= 0x8000
			return true
		}
		reg[chWave] = uint16(c.adpcm(raw>>c.shift&0xf)) ^ 0x8000
		c.shift += 4
		if c.shift >= 16 {
			c.shift = 0
			setAddr(waddr + 1)
		}
	case mode&0x4000 != 0: // 16-bit
		if tone != 0 && raw == 0xffff {
			return end(false)
		}
		reg[chWave] = raw
		setAddr(waddr + 1)
	case tone != 0: // 8-bit, low byte first
		b := raw >> c.shift & 0xff
		if b == 0xff {
			return end(true)
		}
		reg[chWave] = b<<8 | b
		c.shift += 8
		if c.shift >= 16 {
			c.shift = 0
			setAddr(waddr + 1)
		}
	}
	return true
}

// spuEnvelope advances the automatic envelope of channel n by one step.
func (m *Machine) spuEnvelope(n uint) {
	c := &m.spu.ch[n]
	reg := m.SPU[n*16 : n*16+16]
	count := reg[chEnvData] >> 8
	if count > 0 {
		count--
		reg[chEnvData] = reg[chEnvData]&0x7f | count<<8
	}
	if count != 0 {
		return
	}
	cur := reg[chEnvData] & 0x7f
	e0 := reg[chEnv0]
	target, inc := e0>>8&0x7f, e0&0x7f
	next := cur
	if next != target {
		if e0&0x80 != 0 { // falling
			if inc > cur {
				next = 0
			} else {
				next = cur - inc
			}
			if next != 0 && next < target {
				next = target
			}
			if next == 0 {
				m.SPU[gStop] |= 1 << n
				m.spuStop(n)
				return
			}
		} else {
			next += inc
			if next > target {
				next = target
			}
		}
	}
	if next == target { // this segment is done: the next one comes from the table in ROM
		e1 := reg[chEnv1]
		if e1&0x100 != 0 {
			if rep := (e1>>9 - 1) & 0x7f; rep == 0 {
				reg[chEnv0], reg[chEnv1] = m.Read(c.envAddr), m.Read(c.envAddr+1)
				loop := m.Read(c.envAddr + 2)
				reg[chEnvLoop] = loop
				c.envAddr = (uint32(reg[chEnvHi]&0x3f)<<16 | uint32(reg[chEnvLo])) + uint32(loop&0x1ff)
			} else {
				reg[chEnv1] = e1&0x1ff | rep<<9
			}
		} else {
			reg[chEnv0], reg[chEnv1] = m.Read(c.envAddr), m.Read(c.envAddr+1)
			c.envAddr += 2
		}
	}
	reg[chEnvData] = next&0x7f | reg[chEnv1]&0xff<<8
}

// spuTick runs the unit for one of its own steps and adds the result to the
// output being gathered.
func (m *Machine) spuTick() {
	s := &m.spu
	// Beat counter: with the count at zero it interrupts at every beat.
	if s.beatBase > 0 {
		s.beatBase--
	}
	if s.beatBase == 0 {
		s.beatBase = m.SPU[gBeatBase]
		n := m.SPU[gBeat] & 0x3fff
		if n > 0 {
			n--
			m.SPU[gBeat] = m.SPU[gBeat]&0xc000 | n
		}
		if n == 0 && m.SPU[gBeat]&0x8000 != 0 && m.SPU[gBeat]&0x4000 == 0 {
			m.SPU[gBeat] |= 0x4000
			m.updateIRQ()
		}
	}
	var l, r int32
	interp := m.SPU[gControl]&0x0200 == 0
	for n := uint(0); n < 16 && m.SPU[gStatus] != 0; n++ {
		bit := uint16(1) << n
		if m.SPU[gStatus]&bit == 0 {
			continue
		}
		c := &s.ch[n]
		reg := m.SPU[n*16 : n*16+16]
		ph := m.SPU[0x200+n*16 : 0x200+n*16+8]
		step := (uint32(ph[0]&7)<<16 | uint32(ph[4])) * 4
		if c.fiqOn && step != 0 {
			if c.fiqAcc += step; c.fiqAcc >= 1<<19 {
				c.fiqAcc &= 1<<19 - 1
				if m.SPU[gFIQStat]&bit == 0 {
					m.SPU[gFIQStat] |= bit
					m.updateIRQ()
				}
			}
		}
		c.acc += step
		alive := true
		for c.acc >= 1<<19 {
			c.acc -= 1 << 19
			if !m.spuFetch(n) {
				alive = false
				break
			}
		}
		if !alive {
			continue
		}
		v := int32(int16(reg[chWave] ^ 0x8000))
		if interp {
			p := int32(int16(reg[chWavePrev] ^ 0x8000))
			f := int32(c.acc >> 11) // 0-255
			v = p*(0x100-f)>>8 + v*f>>8
		}
		v = v * int32(reg[chEnvData]&0x7f) >> 7
		vol, pan := int32(reg[chPan]&0x7f), int32(reg[chPan]>>8&0x7f)
		pl, pr := 0x7f*vol, 0x7f*vol
		if pan < 0x40 {
			pr = pan * 2 * vol
		} else {
			pl = (0x7f - pan) * 2 * vol
		}
		l += v * pl >> 14
		r += v * pr >> 14
		if m.SPU[gRampDown]&bit != 0 {
			if c.rampFrm > 0 {
				c.rampFrm--
			}
			if c.rampFrm == 0 {
				edd, off := reg[chEnvData]&0x7f, reg[chEnvLoop]>>9
				if edd > off {
					reg[chEnvData] = reg[chEnvData]&^0x7f | (edd - off)
					c.rampFrm = rampFrames[ph[3]&7]
				} else {
					m.SPU[gStop] |= bit
					m.spuStop(n)
				}
			}
		} else if m.SPU[gEnvMode]&bit == 0 {
			if c.envFrame > 0 {
				c.envFrame--
			}
			if c.envFrame == 0 {
				m.spuEnvelope(n)
				c.envFrame = m.spuEnvFrames(n)
			}
		}
	}
	shift := uint(4) // 16 channels
	if m.s110 != nil {
		shift = 3 // the SPG110's 8
	}
	if m.SPU[gControl]>>6&3 != 0 {
		shift = 2
	}
	main := int32(m.SPU[gVolume] & 0x7f)
	s.sumL += (l >> shift) * main >> 7
	s.sumR += (r >> shift) * main >> 7
	s.sumN++
	// Output at AudioRate: the average of the steps since the last sample,
	// plus the speech chip.
	if s.outAcc += 2 * AudioRate; s.outAcc >= spuTicks2 {
		s.outAcc -= spuTicks2
		// The speech chip's output, with any step from a sound starting,
		// stopping or running out turned into a short fade, not a click.
		vs := m.voiceSample() + m.Joy.voiceTail
		m.Joy.voiceTail -= m.Joy.voiceTail >> 5
		if m.Joy.voiceTail > -32 && m.Joy.voiceTail < 32 {
			m.Joy.voiceTail = 0
		}
		m.Joy.voiceLast = vs
		clip := func(v int32) int16 {
			v = v/s.sumN + vs
			if v > 32767 {
				v = 32767
			} else if v < -32768 {
				v = -32768
			}
			return int16(v)
		}
		s.buf = append(s.buf, clip(s.sumL), clip(s.sumR))
		s.sumL, s.sumR, s.sumN = 0, 0, 0
	}
}

// spuLine runs the sound unit for one scan line.
func (m *Machine) spuLine() {
	const perLine = 2 * 60 * linesPerFrame
	m.spu.tickAcc += spuTicks2
	for m.spu.tickAcc >= perLine {
		m.spu.tickAcc -= perLine
		m.spuTick()
	}
}
