package snes

import "math"

// APU is the sound module: an SPC700 with 64 KB of RAM, three timers and
// the DSP. The console's boot ROM for the SPC700 is not included; iplHLE
// does the same job (the upload protocol games use) in Go.
type APU struct {
	cpu  SPC
	ram  [0x10000]byte
	port [4]byte // written by the SPC700, read by the main CPU
	in   [4]byte // written by the main CPU, read by the SPC700

	ctrl    byte
	dspAddr byte
	timer   [3]apuTimer

	cycles  uint64 // SPC700 cycles run
	sampleC int    // cycles towards the next 32 kHz sample

	ipl iplState

	dsp     DSP
	samples []int16
}

type apuTimer struct {
	on      bool
	target  byte
	stage   byte
	counter byte // 4 bits
	div     int
}

type iplState struct {
	active bool
	phase  int
	want   byte
	echo   byte
	fresh  bool // no byte of this block yet: the echo may still be in the port
	addr   uint16
	wait   int // SPC700 cycles until the next step, as the loader's own code takes
}

const (
	masterHz = 21477272
	spcHz    = 1024000
)

func (a *APU) reset() {
	a.cpu = SPC{}
	a.ram = [0x10000]byte{}
	a.port, a.in = [4]byte{}, [4]byte{}
	a.ctrl = 0xB0
	a.dspAddr = 0
	a.timer = [3]apuTimer{}
	a.cycles, a.sampleC = 0, 0
	a.ipl = iplState{}
	a.dsp.reset()
	a.cpu.PC = 0xFFC0
	a.samples = a.samples[:0]
}

// runTo runs the SPC700 until it has caught up with master clock t.
func (a *APU) runTo(t uint64) {
	target := t * spcHz / masterHz
	for a.cycles < target {
		n := a.step()
		a.cycles += uint64(n)
		a.tick(n)
	}
}

func (a *APU) tick(n int) {
	for i := range a.timer {
		tm := &a.timer[i]
		period := 128
		if i == 2 {
			period = 16
		}
		tm.div += n
		for tm.div >= period {
			tm.div -= period
			if !tm.on {
				continue
			}
			tm.stage++
			if tm.stage == tm.target {
				tm.stage = 0
				tm.counter = (tm.counter + 1) & 0x0F
			}
		}
	}
	a.sampleC += n
	for a.sampleC >= 32 {
		a.sampleC -= 32
		l, r := a.dsp.sample(a)
		a.samples = append(a.samples, l, r)
	}
}

func (a *APU) read(addr uint16) byte {
	if addr >= 0xF0 && addr < 0x100 {
		switch addr {
		case 0xF2:
			return a.dspAddr
		case 0xF3:
			return a.dsp.read(a.dspAddr & 0x7F)
		case 0xF4, 0xF5, 0xF6, 0xF7:
			return a.in[addr-0xF4]
		case 0xFD, 0xFE, 0xFF:
			tm := &a.timer[addr-0xFD]
			v := tm.counter
			tm.counter = 0
			return v
		case 0xF0, 0xF1, 0xFA, 0xFB, 0xFC:
			return 0
		}
		return a.ram[addr]
	}
	if addr >= 0xFFC0 && a.ctrl&0x80 != 0 {
		return iplROM[addr-0xFFC0]
	}
	return a.ram[addr]
}

func (a *APU) write(addr uint16, v byte) {
	if addr >= 0xF0 && addr < 0x100 {
		switch addr {
		case 0xF1:
			for i := range a.timer {
				on := v&(1<<i) != 0
				if on && !a.timer[i].on {
					a.timer[i].stage = 0
					a.timer[i].counter = 0
				}
				a.timer[i].on = on
			}
			if v&0x10 != 0 {
				a.in[0], a.in[1] = 0, 0
			}
			if v&0x20 != 0 {
				a.in[2], a.in[3] = 0, 0
			}
			a.ctrl = v
		case 0xF2:
			a.dspAddr = v
		case 0xF3:
			if a.dspAddr < 0x80 {
				a.dsp.write(a.dspAddr, v)
			}
		case 0xF4, 0xF5, 0xF6, 0xF7:
			a.port[addr-0xF4] = v
		case 0xFA, 0xFB, 0xFC:
			a.timer[addr-0xFA].target = v
		}
	}
	a.ram[addr] = v // writes always reach RAM, even under the boot area
}

// iplROM is what reads of $FFC0-$FFFF see while the boot area is mapped.
// Only the reset vector matters; the loader itself is iplHLE.
var iplROM = func() (r [64]byte) {
	r[0x3E], r[0x3F] = 0xC0, 0xFF
	return
}()

// iplHLE runs the boot loader's upload protocol while the SPC700 is in
// the boot area. It returns false when the processor is running code.
func (a *APU) iplHLE() bool {
	s := &a.cpu
	if a.ctrl&0x80 == 0 || s.PC < 0xFFC0 {
		a.ipl.active = false
		return false
	}
	p := &a.ipl
	if !p.active {
		p.active = true
		p.phase = 0
	}
	if p.wait > 0 {
		p.wait -= 2
		return true
	}
	switch p.phase {
	case 0: // start: clear the zero page, say we are ready
		s.SP = 0xEF
		for i := 0; i < 0xF0; i++ {
			a.ram[i] = 0
		}
		// clearing the zero page takes the loader about 1,400 cycles;
		// a CPU restarting it ("execute at $FFC0") reads the echo of its
		// last index meanwhile (Rock 'N Roll Racing waits for it)
		p.phase, p.wait = 5, 1400
	case 5:
		a.port[0], a.port[1] = 0xAA, 0xBB
		p.phase = 1
	case 1: // wait for $CC
		if a.in[0] == 0xCC {
			p.phase, p.echo, p.wait = 4, 0xCC, 12
		}
	case 2: // receiving bytes
		v := a.in[0]
		switch {
		case v == p.want:
			p.phase, p.wait = 3, 4
		case p.fresh && v == p.echo:
			// the CPU has not answered the block's echo yet
		case int8(v-p.want) > 0:
			p.phase, p.echo, p.wait = 4, v, 12
		}
	case 3: // the index arrived; read the byte a moment later, as the
		// loader's own instructions do, so the data write has landed
		a.write(p.addr, a.in[1])
		a.port[0] = p.want
		p.fresh = false
		p.addr++
		p.want++
		p.phase = 2
	case 4:
		p.phase = a.blockStart(p.echo)
	}
	return true
}

// blockStart reads the next block's address and command from the ports.
func (a *APU) blockStart(echo byte) int {
	p := &a.ipl
	p.addr = uint16(a.in[2]) | uint16(a.in[3])<<8
	a.ram[0], a.ram[1] = byte(p.addr), byte(p.addr>>8)
	cmd := a.in[1]
	a.port[0] = echo
	if cmd == 0 {
		s := &a.cpu
		s.A, s.X, s.Y = 0, 0, 0
		s.PSW = fZ
		s.PC = p.addr
		p.active = false
		return 0
	}
	p.want = 0
	p.fresh = true
	return 2
}

// --- DSP ---

// DSP is the sound chip's mixer: eight BRR sample voices with envelopes,
// noise, pitch modulation and an echo with an 8-tap filter.
type DSP struct {
	reg        [128]byte
	voice      [8]dspVoice
	noise      int32
	count      int
	echoAt     int
	firBuf     [2][8]int32
	firPos     int
	everyOther bool
	konLatch   byte
}

type dspVoice struct {
	addr     uint16 // the BRR block being played
	offset   int    // the nibble within the block, 0-15
	buf      [12]int32
	bufPos   int
	pitchCnt int
	env      int32
	stage    int // 0 attack, 1 decay, 2 sustain, 3 release
	hidden   int32
	konDelay int
	out      int32
}

const (
	stAttack = iota
	stDecay
	stSustain
	stRelease
)

func (d *DSP) reset() {
	*d = DSP{}
	d.reg[0x6C] = 0xE0
	d.noise = 0x4000
	for i := range d.voice {
		d.voice[i].stage = stRelease
	}
}

func (d *DSP) read(r byte) byte { return d.reg[r] }

func (d *DSP) write(r byte, v byte) {
	d.reg[r] = v
	switch r {
	case 0x4C:
		d.konLatch |= v
	case 0x7C: // writing ENDX clears it
		d.reg[0x7C] = 0
	}
}

var envRates = [32]int{
	0, 2048, 1536, 1280, 1024, 768, 640, 512, 384, 320, 256, 192, 160, 128, 96, 80,
	64, 48, 40, 32, 24, 20, 16, 12, 10, 8, 6, 5, 4, 3, 2, 1,
}

var envOffsets = [32]int{
	0, 0, 1040, 536, 0, 1040, 536, 0, 1040, 536, 0, 1040, 536, 0, 1040, 536,
	0, 1040, 536, 0, 1040, 536, 0, 1040, 536, 0, 1040, 536, 0, 1040, 0, 0,
}

func (d *DSP) rateHit(rate int) bool {
	if rate == 0 {
		return false
	}
	return (d.count+envOffsets[rate])%envRates[rate] == 0
}

// interp is the chip's interpolation table: a windowed sinc in 512 points
// that rises from two samples away (0) to the sample itself (511). The four
// that belong to a place between two samples sum to 2048.
var interp = func() (t [512]int32) {
	var raw [512]float64
	for i := range raw {
		k := float64(i) + 0.5
		window := 1 + 0.5*(math.Cos(2*math.Pi*k/1023)-1) + 0.08*(math.Cos(4*math.Pi*k/1023)-1)
		raw[511-i] = math.Sin(1.28*math.Pi*k/1024) * window / k
	}
	for i := range 128 {
		four := [4]int{i, 255 - i, 256 + i, 511 - i}
		sum := 0.0
		for _, j := range four {
			sum += raw[j]
		}
		for _, j := range four {
			t[j] = int32(raw[j]*2048/sum + 0.5)
		}
	}
	return
}()

func clamp16(v int32) int32 {
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return v
}

// decodeBRR fills four samples of the voice's ring buffer.
func (d *DSP) decodeBRR(a *APU, v *dspVoice) {
	hdr := a.ram[v.addr]
	shift := int(hdr >> 4)
	filter := hdr >> 2 & 3
	for k := 0; k < 4; k++ {
		b := a.ram[v.addr+1+uint16((v.offset+k)>>1)]
		var n int32
		if (v.offset+k)&1 == 0 {
			n = int32(int8(b) >> 4)
		} else {
			n = int32(int8(b<<4) >> 4)
		}
		var s int32
		if shift <= 12 {
			s = n << shift >> 1
		} else {
			s = (n >> 3) << 11 // shift 13-15: -2048 or 0
			if n >= 0 {
				s = 0
			}
		}
		p1 := v.buf[(v.bufPos+11)%12]
		p2 := v.buf[(v.bufPos+10)%12] >> 1
		switch filter {
		case 1:
			s += p1>>1 + (-p1)>>5
		case 2:
			s += p1 + (-(p1 + p1>>1))>>5 - p2 + p2>>4
		case 3:
			s += p1 + (-(p1 + p1<<2 + p1<<3))>>7 - p2 + (p2*3)>>4
		}
		s = clamp16(s)
		s = int32(int16(s << 1))
		v.buf[v.bufPos] = s
		v.bufPos = (v.bufPos + 1) % 12
	}
}

func (d *DSP) sample(a *APU) (int16, int16) {
	d.count--
	if d.count < 0 {
		d.count = 0x77FF
	}
	flg := d.reg[0x6C]
	d.everyOther = !d.everyOther
	if d.everyOther && d.konLatch != 0 {
		kon := d.konLatch
		d.konLatch = 0
		for i := 0; i < 8; i++ {
			if kon&(1<<i) != 0 {
				d.keyOn(a, i)
			}
		}
	}
	kof := d.reg[0x5C]
	if flg&0x80 != 0 {
		kof = 0xFF
	}

	if d.rateHit(int(flg & 0x1F)) {
		fb := (d.noise ^ d.noise>>1) & 1
		d.noise = d.noise>>1 | fb<<14
	}
	noise := int32(int16(d.noise << 1))

	pmon := d.reg[0x2D] &^ 1
	non := d.reg[0x3D]
	eon := d.reg[0x4D]
	var ml, mr, el, er int32
	var prevOut int32
	for i := 0; i < 8; i++ {
		v := &d.voice[i]
		base := byte(i << 4)
		if kof&(1<<i) != 0 && v.konDelay == 0 {
			v.stage = stRelease
		}
		pitch := int(d.reg[base+2]) | int(d.reg[base+3]&0x3F)<<8
		if pmon&(1<<i) != 0 {
			pitch += (int(prevOut>>5) * pitch) >> 10
			if pitch < 0 {
				pitch = 0
			}
			if pitch > 0x3FFF {
				pitch = 0x3FFF
			}
		}

		var s int32
		if v.konDelay > 0 {
			v.konDelay--
			if v.konDelay == 0 {
				v.pitchCnt = 0
			}
			v.env, v.hidden = 0, 0
		} else {
			// interpolate the four newest samples at the pitch counter
			f := (v.pitchCnt >> 4) & 0xFF
			idx := v.bufPos + (v.pitchCnt >> 12)
			p := [4]int32{v.buf[idx%12], v.buf[(idx+1)%12], v.buf[(idx+2)%12], v.buf[(idx+3)%12]}
			out := interp[255-f]*p[0]>>11 + interp[511-f]*p[1]>>11 + interp[256+f]*p[2]>>11
			out = int32(int16(out))
			out += interp[f] * p[3] >> 11
			s = clamp16(out) &^ 1
			if non&(1<<i) != 0 {
				s = noise
			}
			d.envelope(v, base)
		}
		s = s * v.env >> 11
		v.out = s
		prevOut = s
		d.reg[base+8] = byte(v.env >> 4)
		d.reg[base+9] = byte(s >> 7)

		l := s * int32(int8(d.reg[base])) >> 7
		r := s * int32(int8(d.reg[base+1])) >> 7
		ml = clamp16(ml + l)
		mr = clamp16(mr + r)
		if eon&(1<<i) != 0 {
			el = clamp16(el + l)
			er = clamp16(er + r)
		}

		if v.konDelay == 0 {
			v.pitchCnt += pitch
			if v.pitchCnt >= 0x4000 {
				v.pitchCnt -= 0x4000
				d.advance(a, v, i)
			}
		}
	}

	// echo
	esa := uint16(d.reg[0x6D]) << 8
	edl := int(d.reg[0x7D]&0x0F) * 0x800
	if edl == 0 {
		edl = 4
	}
	ea := esa + uint16(d.echoAt)
	inL := int32(int16(uint16(a.ram[ea])|uint16(a.ram[ea+1])<<8)) >> 1
	inR := int32(int16(uint16(a.ram[ea+2])|uint16(a.ram[ea+3])<<8)) >> 1
	d.firBuf[0][d.firPos] = inL
	d.firBuf[1][d.firPos] = inR
	var fl, fr int32
	for k := 0; k < 8; k++ {
		c := int32(int8(d.reg[byte(k<<4)|0x0F]))
		j := (d.firPos + 1 + k) & 7
		fl += d.firBuf[0][j] * c >> 6
		fr += d.firBuf[1][j] * c >> 6
	}
	d.firPos = (d.firPos + 1) & 7
	fl = clamp16(int32(int16(fl)))
	fr = clamp16(int32(int16(fr)))

	outL := clamp16(ml*int32(int8(d.reg[0x0C]))>>7 + fl*int32(int8(d.reg[0x2C]))>>7)
	outR := clamp16(mr*int32(int8(d.reg[0x1C]))>>7 + fr*int32(int8(d.reg[0x3C]))>>7)

	if flg&0x20 == 0 {
		efb := int32(int8(d.reg[0x0D]))
		wl := clamp16(el+fl*efb>>7) &^ 1
		wr := clamp16(er+fr*efb>>7) &^ 1
		a.ram[ea], a.ram[ea+1] = byte(wl), byte(wl>>8)
		a.ram[ea+2], a.ram[ea+3] = byte(wr), byte(wr>>8)
	}
	d.echoAt += 4
	if d.echoAt >= edl {
		d.echoAt = 0
	}
	if flg&0x40 != 0 {
		return 0, 0
	}
	return int16(outL), int16(outR)
}

func (d *DSP) keyOn(a *APU, i int) {
	v := &d.voice[i]
	base := byte(i << 4)
	dir := uint16(d.reg[0x5D]) << 8
	e := dir + uint16(d.reg[base+4])*4
	v.addr = uint16(a.ram[e]) | uint16(a.ram[e+1])<<8
	v.offset = 0
	v.buf = [12]int32{}
	v.bufPos = 0
	v.konDelay = 5
	v.env, v.hidden = 0, 0
	v.stage = stAttack
	d.reg[0x7C] &^= 1 << i
	// fill the buffer so playback starts with real data
	for k := 0; k < 3; k++ {
		d.advance(a, v, i)
	}
}

// advance decodes the voice's next group of four samples, following
// the block chain to its loop point at a block marked as the end.
func (d *DSP) advance(a *APU, v *dspVoice, i int) {
	d.decodeBRR(a, v)
	v.offset += 4
	if v.offset < 16 {
		return
	}
	v.offset = 0
	hdr := a.ram[v.addr]
	if hdr&1 == 0 {
		v.addr += 9
		return
	}
	d.reg[0x7C] |= 1 << i
	base := byte(i << 4)
	e := uint16(d.reg[0x5D])<<8 + uint16(d.reg[base+4])*4
	v.addr = uint16(a.ram[e+2]) | uint16(a.ram[e+3])<<8
	if hdr&2 == 0 {
		v.stage = stRelease
		v.env = 0
	}
}

func (d *DSP) envelope(v *dspVoice, base byte) {
	if v.stage == stRelease {
		v.env -= 8
		if v.env < 0 {
			v.env = 0
		}
		return
	}
	adsr1 := d.reg[base+5]
	adsr2 := d.reg[base+6]
	env := v.env
	var rate int
	if adsr1&0x80 != 0 {
		switch v.stage {
		case stAttack:
			rate = int(adsr1&0x0F)*2 + 1
			if rate == 31 {
				env += 1024
			} else {
				env += 32
			}
		case stDecay:
			rate = int(adsr1>>4&7)*2 + 16
			env -= ((env - 1) >> 8) + 1
		case stSustain:
			rate = int(adsr2 & 0x1F)
			env -= ((env - 1) >> 8) + 1
		}
	} else {
		g := d.reg[base+7]
		if g&0x80 == 0 {
			v.env = int32(g&0x7F) * 16
			v.stageCheck(adsr2)
			return
		}
		rate = int(g & 0x1F)
		switch g >> 5 & 3 {
		case 0:
			env -= 32
		case 1:
			env -= ((env - 1) >> 8) + 1
		case 2:
			env += 32
		case 3:
			if v.hidden < 0x600 {
				env += 32
			} else {
				env += 8
			}
		}
	}
	if !d.rateHit(rate) {
		return
	}
	v.hidden = env
	if env < 0 {
		env = 0
	}
	if env > 0x7FF {
		env = 0x7FF
		if v.stage == stAttack {
			v.stage = stDecay
		}
	}
	v.env = env
	v.stageCheck(adsr2)
}

func (v *dspVoice) stageCheck(adsr2 byte) {
	if v.stage == stDecay && v.env>>8 == int32(adsr2>>5) {
		v.stage = stSustain
	}
}
