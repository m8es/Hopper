package gpl16250

import "math/bits"

const (
	// AudioRate is the rate the sound unit is mixed at.
	AudioRate      = 48000
	spuServiceRate = 281250
	phaseScale     = 1 << 19
)

type imaState struct{ Signal, Step int }

var imaSteps = [89]int{
	7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45,
	50, 55, 60, 66, 73, 80, 88, 97, 107, 118, 130, 143, 157, 173, 190, 209,
	230, 253, 279, 307, 337, 371, 408, 449, 494, 544, 598, 658, 724, 796,
	876, 963, 1060, 1166, 1282, 1411, 1552, 1707, 1878, 2066, 2272, 2499,
	2749, 3024, 3327, 3660, 4026, 4428, 4871, 5358, 5894, 6484, 7132, 7845,
	8630, 9493, 10442, 11487, 12635, 13899, 15289, 16818, 18500, 20350,
	22385, 24623, 27086, 29794, 32767,
}
var imaIndex = [16]int{-1, -1, -1, -1, 2, 4, 6, 8, -1, -1, -1, -1, 2, 4, 6, 8}

func clampI(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (s *imaState) clock(n uint8) int16 {
	ds := imaSteps[s.Step]
	d := ds >> 3
	if n&1 != 0 {
		d += ds >> 2
	}
	if n&2 != 0 {
		d += ds >> 1
	}
	if n&4 != 0 {
		d += ds
	}
	if n&8 != 0 {
		s.Signal -= d
	} else {
		s.Signal += d
	}
	s.Signal = clampI(s.Signal, -32768, 32767)
	s.Step = clampI(s.Step+imaIndex[n&15], 0, 88)
	return int16(s.Signal)
}

type spuChannel struct {
	Playing        bool
	WaveAddr       uint32
	EnvelopeAddr   uint32
	RateAccum      uint64
	ServiceAccum   uint64
	EnvelopeFrames uint32
	RampdownFrames uint32
	SampleShift    uint8
	Previous       uint16
	Current        uint16
	IMA            imaState
	A36Header      uint16
	A36Remaining   uint8
	A36Prev        [2]int16
	StartSequence  uint32
}

func newChannel() spuChannel { return spuChannel{EnvelopeFrames: 4, Previous: 0x8000, Current: 0x8000} }

// Audio is the sound unit (32-channel SPU) and the two DAC FIFOs.
type Audio struct {
	Ch              [32]spuChannel
	LastCycles      uint64
	NextMixCycle    uint64
	FramePhase      uint64
	FramePhaseClock uint64
	DirectPhaseA    uint64
	DirectPhaseB    uint64
	ResetCount      uint32
	DirectA         int16
	DirectB         int16
	ActiveChannels  uint32
	TimelineStarted bool

	// Out collects interleaved stereo samples at AudioRate.
	Out []int16

	mix  mixCache   // not saved: the mixer's working values, set up for each run
	fade *fadeState // not saved: channels cut off, fading out (see stopChannel)
}

// fadeState fades out what a channel was playing when it stopped, over
// fadeLen samples (1.3 ms), instead of cutting it off: a cut at a sample
// far from silence is a click. Games stop channels mid-sound all the time
// (Hello Kitty and Jake leave one at -4800 and cut it).
type fadeState struct {
	lastL, lastR [32]int32 // each playing channel's last contribution
	left, right  [32]int32 // what is fading
	n            [32]int32 // samples of fade left
	any          uint32    // channels fading
}

const fadeLen = 64

func newAudio() *Audio {
	a := &Audio{FramePhaseClock: 1}
	for i := range a.Ch {
		a.Ch[i] = newChannel()
	}
	return a
}

// spuCtrlR reads an SPU control register.
func spuCtrlR(b *Bus, bank, off uint32) uint16 { return b.MMIO[0x7b80+bank*0x20+off-mmioBase] }

// spuCtrl is an SPU control register, for changing it.
func spuCtrl(b *Bus, bank, off uint32) *uint16 {
	b.irq.ok, b.irq.csOK, b.irq.codeOK = false, false, false // the caller may change it
	return &b.MMIO[0x7b80+bank*0x20+off-mmioBase]
}
func chReg(b *Bus, ch, off uint32) *uint16    { return &b.SoundRAM[ch*0x10+off] }
func phaseReg(b *Bus, ch, off uint32) *uint16 { return &b.SoundRAM[0x200+ch*0x10+off] }
func chMask(ch uint32) uint16                 { return 1 << (ch & 15) }
func chBit(b *Bus, ch, off uint32) bool       { return spuCtrlR(b, ch>>4, off)&chMask(ch) != 0 }

func waveAddress(b *Bus, ch uint32) uint32 {
	return uint32(*chReg(b, ch, 0)) | uint32(*chReg(b, ch, 1)&0x3f)<<16
}

func loopAddress(b *Bus, ch uint32) uint32 {
	return uint32(*chReg(b, ch, 2)) | uint32((*chReg(b, ch, 1)>>6)&0x3f)<<16
}

func pitch(b *Bus, ch uint32) uint32 {
	return uint32(*phaseReg(b, ch, 0)&7)<<16 | uint32(*phaseReg(b, ch, 4))
}

func readSPUWord(b *Bus, addr uint32) uint16 {
	bank := uint32(spuCtrlR(b, 0, 0x1f)) << 22
	return b.dmaRead(bank | addr&addrMask)
}

func storeWaveAddress(b *Bus, ch, addr uint32) {
	m := chReg(b, ch, 1)
	*m = *m&^0x3f | uint16(addr>>16)&0x3f
	*chReg(b, ch, 0) = uint16(addr)
}

func (a *Audio) resetTimeline(b *Bus) {
	for i := range a.Ch {
		a.Ch[i] = newChannel()
	}
	a.LastCycles, a.NextMixCycle = b.Cycles, b.Cycles
	a.FramePhase, a.FramePhaseClock = 0, 1
	a.DirectPhaseA, a.DirectPhaseB = 0, 0
	a.DirectA, a.DirectB = 0, 0
	a.ActiveChannels = 0
	a.ResetCount = b.PowerResetCount
	a.TimelineStarted = false
}

func (a *Audio) hardwareActive(b *Bus) bool {
	gate := b.mm(0x78ff)&1 != 0 || b.TV != 0 // TV boards have no amplifier gate
	dacA := b.mm(0x78f0)&0x2000 != 0
	dacB := b.mm(0x78f8)&0x2000 != 0
	spu := b.mm(0x7b80) != 0 || b.mm(0x7ba0) != 0
	return gate && ((dacA && (spu || len(b.AudioFIFOA) != 0)) || (dacB && len(b.AudioFIFOB) != 0))
}

// fadeOut starts fading what channel i was playing (it is stopping, or
// starting again from the top).
func (a *Audio) fadeOut(i uint32) {
	if a.fade == nil {
		a.fade = &fadeState{}
	}
	fd := a.fade
	if a.Ch[i].Playing && (fd.lastL[i] != 0 || fd.lastR[i] != 0) {
		// (a fade already running on this channel is replaced: rare)
		fd.left[i], fd.right[i], fd.n[i] = fd.lastL[i], fd.lastR[i], fadeLen
		fd.any |= 1 << i
	}
	fd.lastL[i], fd.lastR[i] = 0, 0
}

func (a *Audio) startChannel(b *Bus, i uint32) {
	a.fadeOut(i)
	s := &a.Ch[i]
	*s = newChannel()
	s.Playing = true
	s.StartSequence = b.SPUStartSeq[i]
	s.WaveAddr = waveAddress(b, i)
	s.EnvelopeAddr = uint32(*chReg(b, i, 8)) | uint32(*chReg(b, i, 7)&0x3f)<<16
	if *chReg(b, i, 1)>>12&3 == 0 {
		// software mode: the program feeds the sample register itself
		s.Previous = *chReg(b, i, 9)
		s.Current = *chReg(b, i, 0x0b)
	} else {
		// playing from memory: the latches start at the middle (silence)
		// and take samples as the channel fetches them. Taking whatever
		// the program left in the registers made a full-scale pop when
		// games turn channels on before giving them a pitch (SpongeBob,
		// Scooby-Doo, Cars 2, Chuggington, Dinosaur Train turn on 16 such
		// channels with the registers cleared to 0, i.e. -32768).
		*chReg(b, i, 9), *chReg(b, i, 0x0b) = 0x8000, 0x8000
	}
	a.ActiveChannels |= 1 << i
	*spuCtrl(b, i>>4, 0x0f) |= chMask(i)
}

func (a *Audio) stopChannel(b *Bus, i uint32, natural bool) {
	a.fadeOut(i)
	a.Ch[i].Playing = false
	a.ActiveChannels &^= 1 << i
	m := chMask(i)
	if !natural {
		*spuCtrl(b, i>>4, 0) &^= m
	}
	*spuCtrl(b, i>>4, 0x0f) &^= m
	if natural {
		*spuCtrl(b, i>>4, 0x03) |= m
		*spuCtrl(b, i>>4, 0x0b) |= m
	}
}

func (a *Audio) syncChannels(b *Bus) {
	enabled := uint32(spuCtrlR(b, 0, 0)) | uint32(spuCtrlR(b, 1, 0))<<16
	rem := enabled | a.ActiveChannels
	for rem != 0 {
		i := uint32(bits.TrailingZeros32(rem))
		rem &= rem - 1
		en := enabled&(1<<i) != 0
		stopped := chBit(b, i, 0x0b)
		if !en {
			if a.Ch[i].Playing {
				a.stopChannel(b, i, false)
			}
		} else if !stopped && (!a.Ch[i].Playing || a.Ch[i].StartSequence != b.SPUStartSeq[i]) {
			a.startChannel(b, i)
		}
	}
}

func unsignedSample(s int) uint16 { return uint16(int16(clampI(s, -32768, 32767))) ^ 0x8000 }

var a36Filters = [32][2]int{
	{0, 0}, {60, 0}, {115, -52}, {98, -55}, {122, -60}, {127, -64},
	{64, 0}, {-64, 0}, {-75, -36}, {63, -6}, {6, 19}, {54, -12},
	{-24, -32}, {73, -21}, {-42, -15}, {65, -3}, {23, -7}, {75, -14},
	{10, -30}, {85, -34}, {65, -33}, {97, -47}, {-9, -12}, {86, -26},
	{39, 15}, {79, -47}, {41, -27}, {98, -38}, {38, -50}, {111, -52},
	{0, 0}, {0, 0},
}

func decodeADPCM36(s *spuChannel, n uint8) uint16 {
	shift := uint(s.A36Header & 0x0f)
	f := a36Filters[(s.A36Header>>4)&0x1f]
	sn := int16(uint16(n) << 12)
	v := int(sn)>>shift + int(s.A36Prev[0])*f[0]/64 + int(s.A36Prev[1])*f[1]/64
	v = clampI(v, -32768, 32767)
	s.A36Prev[1] = s.A36Prev[0]
	s.A36Prev[0] = int16(v)
	return unsignedSample(v)
}

func (a *Audio) handleEndMarker(b *Bus, i uint32, tone uint16) bool {
	if tone == 1 {
		a.stopChannel(b, i, true)
		return false
	}
	s := &a.Ch[i]
	s.WaveAddr = loopAddress(b, i)
	s.SampleShift = 0
	s.A36Remaining = 0
	*chReg(b, i, 1) &^= 0x8000
	storeWaveAddress(b, i, s.WaveAddr)
	return true
}

func (a *Audio) fetchSample(b *Bus, i uint32) bool {
	s := &a.Ch[i]
	mode := chReg(b, i, 1)
	tone := (*mode >> 12) & 3
	s.Previous = s.Current
	*chReg(b, i, 9) = s.Previous
	if tone == 0 {
		s.Current = *chReg(b, i, 0x0b)
		return true
	}
	for attempt := 0; attempt < 2; attempt++ {
		compressed := *mode&0x8000 != 0
		a36 := compressed && *chReg(b, i, 0x0d)&0x8000 != 0
		if a36 && s.A36Remaining == 0 {
			s.A36Header = readSPUWord(b, s.WaveAddr)
			if s.A36Header == 0xffff {
				if !a.handleEndMarker(b, i, tone) {
					return false
				}
				continue
			}
			s.WaveAddr++
			s.SampleShift = 0
			s.A36Remaining = uint8((s.A36Header>>9)&0x1f + 1)
		}
		raw := readSPUWord(b, s.WaveAddr)
		pcm8 := !compressed && *mode&0x4000 == 0
		var end bool
		if pcm8 {
			end = uint8(raw>>s.SampleShift) == 0xff
		} else {
			end = !a36 && raw == 0xffff && s.SampleShift == 0
		}
		if end {
			if !a.handleEndMarker(b, i, tone) {
				return false
			}
			continue
		}
		switch {
		case compressed:
			n := uint8((raw >> s.SampleShift) & 0x0f)
			if a36 {
				s.Current = decodeADPCM36(s, n)
			} else {
				s.Current = unsignedSample(int(s.IMA.clock(n)))
			}
			s.SampleShift += 4
			if a36 {
				s.A36Remaining--
			}
			if s.SampleShift == 16 || (a36 && s.A36Remaining == 0) {
				s.SampleShift = 0
				s.WaveAddr++
			}
		case *mode&0x4000 != 0:
			s.Current = raw
			s.WaveAddr++
		default:
			by := uint8(raw >> s.SampleShift)
			s.Current = uint16(by) * 0x0101
			s.SampleShift ^= 8
			if s.SampleShift == 0 {
				s.WaveAddr++
			}
		}
		*chReg(b, i, 9) = s.Previous
		*chReg(b, i, 0x0b) = s.Current
		storeWaveAddress(b, i, s.WaveAddr)
		return true
	}
	return false
}

var envCounts = [16]uint32{4, 8, 16, 32, 64, 128, 256, 512, 1024, 2048, 4096, 8192, 8192, 8192, 8192, 8192}
var rampCounts = [8]uint32{13 * 4, 13 * 16, 13 * 64, 13 * 256, 13 * 1024, 13 * 4096, 13 * 8192, 13 * 8192}

func envelopeFrameCount(b *Bus, i uint32) uint32 {
	sel := spuCtrlR(b, i>>4, 0x06+(i&15)/4)
	return envCounts[(sel>>((i&3)*4))&0x0f]
}

func rampdownFrameCount(b *Bus, i uint32) uint32 { return rampCounts[*phaseReg(b, i, 3)&7] }

func (a *Audio) envelopeTick(b *Bus, i uint32) {
	data := chReg(b, i, 5)
	count := uint8(*data >> 8)
	if count != 0 {
		count--
	}
	if count != 0 {
		*data = uint16(count)<<8 | *data&0x007f
		return
	}
	env0 := *chReg(b, i, 4)
	target := uint8((env0 >> 8) & 0x7f)
	inc := uint8(env0 & 0x7f)
	level := uint8(*data & 0x7f)
	if level != target {
		if env0&0x0080 != 0 {
			if inc > level {
				level = 0
			} else {
				level -= inc
			}
			if level < target {
				level = target
			}
			if level == 0 {
				a.stopChannel(b, i, true)
				return
			}
		} else {
			nl := uint(level) + uint(inc)
			if uint(target) < nl {
				nl = uint(target)
			}
			level = uint8(nl)
		}
	}
	env1 := chReg(b, i, 6)
	if level == target {
		if *env1&0x0100 != 0 {
			rep := uint16((*env1 >> 9) & 0x7f)
			if rep != 0 {
				rep--
			}
			*env1 = *env1&0x01ff | rep<<9
			if rep == 0 {
				*chReg(b, i, 4) = readSPUWord(b, a.Ch[i].EnvelopeAddr)
				a.Ch[i].EnvelopeAddr++
				*chReg(b, i, 6) = readSPUWord(b, a.Ch[i].EnvelopeAddr)
				a.Ch[i].EnvelopeAddr++
				*chReg(b, i, 0x0a) = readSPUWord(b, a.Ch[i].EnvelopeAddr)
				a.Ch[i].EnvelopeAddr++
			}
		} else {
			*chReg(b, i, 4) = readSPUWord(b, a.Ch[i].EnvelopeAddr)
			a.Ch[i].EnvelopeAddr++
			*chReg(b, i, 6) = readSPUWord(b, a.Ch[i].EnvelopeAddr)
			a.Ch[i].EnvelopeAddr++
		}
	}
	count = uint8(*env1)
	*data = uint16(count)<<8 | uint16(level)
}

func (a *Audio) serviceEnvelope(b *Bus, i uint32) {
	s := &a.Ch[i]
	s.ServiceAccum += spuServiceRate
	den := uint64(AudioRate) * 4
	for s.ServiceAccum >= den {
		s.ServiceAccum -= den
		if chBit(b, i, 0x0a) {
			if s.RampdownFrames != 0 {
				s.RampdownFrames--
			}
			if s.RampdownFrames == 0 {
				dec := uint((*chReg(b, i, 0x0a) >> 9) & 0x7f)
				env := chReg(b, i, 5)
				level := uint(*env & 0x7f)
				next := uint(0)
				if dec < level {
					next = level - dec
				}
				*env = *env&0xff00 | uint16(next)
				if next == 0 {
					a.stopChannel(b, i, true)
					return
				}
				s.RampdownFrames = rampdownFrameCount(b, i)
			}
		} else if !chBit(b, i, 0x15) {
			if s.EnvelopeFrames != 0 {
				s.EnvelopeFrames--
			}
			if s.EnvelopeFrames == 0 {
				a.envelopeTick(b, i)
				s.EnvelopeFrames = envelopeFrameCount(b, i)
			}
		}
	}
}

type mixCache struct {
	active      uint32
	rateDen     uint64
	interpolate bool
	volShift    int
	mainVolume  int32
	rateStep    [32]uint64
	leftGain    [32]int32
	rightGain   [32]int32
}

func (a *Audio) prepareMix(b *Bus) *mixCache {
	c := &a.mix
	*c = mixCache{active: a.ActiveChannels, rateDen: uint64(AudioRate) * phaseScale}
	ctl := spuCtrlR(b, 0, 0x0d)
	c.interpolate = ctl&0x0200 == 0
	c.volShift = [4]int{4, 2, 0, -1}[(ctl>>6)&3]
	c.mainVolume = int32(spuCtrlR(b, 0, 1) & 0x7f)
	rem := c.active
	for rem != 0 {
		i := uint32(bits.TrailingZeros32(rem))
		rem &= rem - 1
		c.rateStep[i] = uint64(pitch(b, i)) * spuServiceRate
		vol := int32(*chReg(b, i, 3) & 0x7f)
		pan := int32((*chReg(b, i, 3) >> 8) & 0x7f)
		if pan < 0x40 {
			c.leftGain[i] = 0x7f * vol
			c.rightGain[i] = pan * 2 * vol
		} else {
			c.leftGain[i] = (0x7f - pan) * 2 * vol
			c.rightGain[i] = 0x7f * vol
		}
	}
	return c
}

func clamp32(v int32) int32 {
	if v < -32768 {
		return -32768
	}
	if v > 32767 {
		return 32767
	}
	return v
}

func (a *Audio) mixSPU(b *Bus, c *mixCache) (int32, int32) {
	var left, right int32
	rem := c.active
	for rem != 0 {
		i := uint32(bits.TrailingZeros32(rem))
		rem &= rem - 1
		s := &a.Ch[i]
		if !s.Playing {
			continue
		}
		s.RateAccum += c.rateStep[i]
		for s.RateAccum >= c.rateDen && s.Playing {
			s.RateAccum -= c.rateDen
			if !a.fetchSample(b, i) {
				break
			}
		}
		if !s.Playing {
			continue
		}
		smp := int32(int16(s.Current ^ 0x8000))
		if c.interpolate {
			prev := int32(int16(s.Previous ^ 0x8000))
			f := s.RateAccum * 256 / c.rateDen
			if f > 256 {
				f = 256
			}
			smp = (prev*int32(256-f) + smp*int32(f)) >> 8
		}
		smp = (smp * int32(*chReg(b, i, 5)&0x7f)) >> 7
		cl, cr := (smp*c.leftGain[i])>>14, (smp*c.rightGain[i])>>14
		left += cl
		right += cr
		if fd := a.fade; fd != nil {
			fd.lastL[i], fd.lastR[i] = cl, cr
		}
		a.serviceEnvelope(b, i)
	}
	if fd := a.fade; fd != nil && fd.any != 0 {
		rem := fd.any
		for rem != 0 {
			i := uint32(bits.TrailingZeros32(rem))
			rem &= rem - 1
			fd.n[i]--
			left += fd.left[i] * fd.n[i] / fadeLen
			right += fd.right[i] * fd.n[i] / fadeLen
			if fd.n[i] == 0 {
				fd.any &^= 1 << i
			}
		}
	}
	if wl := spuCtrlR(b, 0, 0x10); wl != 0 {
		left += int32(int16(wl ^ 0x8000))
	}
	if wr := spuCtrlR(b, 0, 0x11); wr != 0 {
		right += int32(int16(wr ^ 0x8000))
	}
	if c.volShift >= 0 {
		left >>= uint(c.volShift)
		right >>= uint(c.volShift)
	} else {
		left *= 2
		right *= 2
	}
	left = (left * c.mainVolume) >> 7
	right = (right * c.mainVolume) >> 7
	// Sums past full scale are held there, whether or not the game asked
	// for saturation (control bit 15). Without it the sum would wrap to
	// the other end, a loud crack: the MobiGo 1 firmware sets a main
	// volume (0x57) at which Chuggington and Disney Princess reach it,
	// with bit 15 off.
	left, right = clamp32(left), clamp32(right)
	// the output latches: no interrupt or memory window depends on them
	b.MMIO[0x7b92-mmioBase] = uint16(left)
	b.MMIO[0x7b93-mmioBase] = uint16(right)
	return left, right
}

func dacSourceRate(b *Bus, clock uint64) uint32 {
	ctrl := b.mm(0x78f0)
	if ctrl&0x0400 != 0 {
		rates := [9]uint32{44100, 48000, 32000, 22050, 24000, 16000, 11250, 12000, 8000}
		if sel := ctrl & 0x0f; int(sel) < len(rates) {
			return rates[sel]
		}
		return 0
	}
	t := b.mm(0x78e0)
	if t&0x2000 == 0 {
		return 0
	}
	return uint32(b.timerEffectiveHz(t, clock) / 2)
}

func (a *Audio) consumeFIFO(b *Bus, chB bool) {
	fifo, level, held := &b.AudioFIFOA, &b.AudioFIFOLevelA, &a.DirectA
	ctrlAddr, fifoAddr := uint32(0x78f0), uint32(0x78f2)
	if chB {
		fifo, level, held = &b.AudioFIFOB, &b.AudioFIFOLevelB, &a.DirectB
		ctrlAddr, fifoAddr = 0x78f8, 0x78fa
	}
	if len(*fifo) != 0 {
		s := (*fifo)[0]
		*fifo = (*fifo)[1:]
		*level = uint8(len(*fifo))
		if b.mm(0x78f0)&0x0800 != 0 {
			*held = int16(s)
		} else {
			*held = int16(s ^ 0x8000)
		}
	} else {
		*level = 0
		b.orMM(fifoAddr, 0x4000)
	}
	if thr := (b.mm(fifoAddr) >> 4) & 0x0f; uint16(*level) < thr {
		b.orMM(ctrlAddr, 0x8000)
	}
}

func (a *Audio) mixDirectDAC(b *Bus, rate uint32) (int32, int32) {
	if b.mm(0x78f0)&0x2000 != 0 {
		a.DirectPhaseA += uint64(rate)
		for rate != 0 && a.DirectPhaseA >= AudioRate {
			a.DirectPhaseA -= AudioRate
			a.consumeFIFO(b, false)
		}
	} else {
		a.DirectA = 0
	}
	if b.mm(0x78f8)&0x2000 != 0 {
		a.DirectPhaseB += uint64(rate)
		for rate != 0 && a.DirectPhaseB >= AudioRate {
			a.DirectPhaseB -= AudioRate
			a.consumeFIFO(b, true)
		}
		return int32(a.DirectA), int32(a.DirectB)
	}
	return int32(a.DirectA), int32(a.DirectA)
}

func (a *Audio) render(b *Bus, frames uint64, rate uint32) {
	c := a.prepareMix(b)
	gate := b.mm(0x78ff)&1 != 0 || b.TV != 0 // TV boards have no amplifier gate
	for i := uint64(0); i < frames; i++ {
		l, r := a.mixSPU(b, c)
		dl, dr := a.mixDirectDAC(b, rate)
		l += dl
		r += dr
		if !gate {
			l, r = 0, 0
		}
		a.Out = append(a.Out, int16(clamp32(l)), int16(clamp32(r)))
	}
}

func (a *Audio) rescaleFramePhase(clock uint64) {
	if clock == a.FramePhaseClock {
		return
	}
	hi, lo := bits.Mul64(a.FramePhase, clock)
	a.FramePhase, _ = bits.Div64(hi, lo, a.FramePhaseClock)
	a.FramePhaseClock = clock
}

// pump mixes the sound up to the bus's current cycle; elapsedClock is the
// clock rate that was in force over the elapsed time.
func (a *Audio) pump(b *Bus, elapsedClock uint64) {
	if a.ResetCount != b.PowerResetCount || b.Cycles < a.LastCycles {
		a.resetTimeline(b)
	}
	elapsed := b.Cycles - a.LastCycles
	a.LastCycles = b.Cycles
	clock := b.SystemClockHz()
	rate := dacSourceRate(b, clock)
	dacOn := (b.mm(0x78f0)|b.mm(0x78f8))&0x2000 != 0
	mixFrames := uint64(4)
	if dacOn && rate != 0 {
		mixFrames = 1
	}
	if !a.TimelineStarted {
		a.NextMixCycle = b.Cycles + cyclesUntilSourceTicks(mixFrames, 0, AudioRate, clock)
		if !a.hardwareActive(b) {
			return
		}
		a.TimelineStarted = true
		a.syncChannels(b)
		return
	}
	a.syncChannels(b)
	a.rescaleFramePhase(elapsedClock)
	frames := accumulateSourceTicks(&a.FramePhase, elapsed, AudioRate, elapsedClock)
	if frames != 0 {
		r := rate
		if clock != elapsedClock {
			r = dacSourceRate(b, elapsedClock)
		}
		a.render(b, frames, r)
	}
	a.rescaleFramePhase(clock)
	a.NextMixCycle = b.Cycles + cyclesUntilSourceTicks(mixFrames, a.FramePhase, AudioRate, clock)
}
