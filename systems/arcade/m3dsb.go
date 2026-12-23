package arcade

import "leapemu/core/m68k"

// The Digital Sound Board (DSB2) that plays Model 3 music: a 68000 at 11
// MHz with 128 KB of RAM and its own program, and an MPEG audio decoder
// reading the music ROM. The main board's MIDI bytes reach it too: each
// is latched for the 68000 with interrupt 1; interrupt 2 is a 1 kHz timer.
// The 68000 drives the decoder with byte commands: start and end
// addresses (14h, 24h + three bytes), play (74h), stop (84h), volume
// (B0h left, A1h right + a byte) and mono modes (A0h, B1h).
//
// 68000 map: 000000 program, C00001 the command latch, C00003 its status,
// E00003 the decoder's command port, E80001 the decoder's status, F00000
// RAM.

type m3dsb struct {
	cpu   *m68k.CPU
	prog  []byte
	ram   [0x20000]byte
	mpeg  []byte
	fifo  []byte
	latch byte
	cyc   int // clocks run into the current frame
	next  int // when the next timer interrupt is due

	// the decoder
	state      int
	start, end int
	vol        [2]int
	stereo     int // 0 stereo, 1 left only, 2 right only
	playing    bool
	dec        mp2Decoder
	pos, limit int  // the play position and the track's end, in bits
	loop       bool // at the end, go back to loopAt
	loopAt     int
	loopEnd    int // DSB1: where a looped track ends, if not where it did
	pcm        []int16
	out        []int16 // 32 kHz stereo, with volume
}

const (
	dsbClock = 11000000
	dsbTimer = dsbClock / 1000
)

func newM3DSB(prog, mpeg []byte) *m3dsb {
	d := &m3dsb{prog: prog, mpeg: mpeg, vol: [2]int{0xFF, 0xFF}, next: dsbTimer}
	d.cpu = m68k.New(d)
	d.cpu.Ack = func(int) int {
		d.cpu.IPL = 0
		return -1
	}
	d.cpu.Reset()
	return d
}

func (d *m3dsb) Read8(a uint32) uint8 {
	a &= 0xFFFFFF
	switch {
	case a < 0x20000:
		if int(a) < len(d.prog) {
			return d.prog[a]
		}
	case a == 0xC00001:
		return d.latch
	case a == 0xC00003:
		return 1
	case a == 0xE80001:
		return 1
	case a >= 0xF00000 && a < 0xF20000:
		return d.ram[a&0x1FFFF]
	}
	return 0
}

func (d *m3dsb) Read16(a uint32) uint16 {
	return uint16(d.Read8(a))<<8 | uint16(d.Read8(a+1))
}

func (d *m3dsb) Write8(a uint32, v uint8) {
	a &= 0xFFFFFF
	switch {
	case a >= 0xF00000 && a < 0xF20000:
		d.ram[a&0x1FFFF] = v
	case a == 0xE00003:
		d.command(v)
	}
}

func (d *m3dsb) Write16(a uint32, v uint16) {
	d.Write8(a, uint8(v>>8))
	d.Write8(a+1, uint8(v))
}

func (d *m3dsb) send(b byte) {
	if len(d.fifo) < 0x100 {
		d.fifo = append(d.fifo, b)
	}
}

// play starts the track from start to end.
func (d *m3dsb) play() {
	d.dec = mp2Decoder{}
	d.loop = false
	d.limit = d.end * 8
	d.pos = mp2Sync(d.mpeg, d.start*8, 8*4096)
	d.playing = d.pos >= 0
	d.pcm = d.pcm[:0]
}

// command takes a byte for the decoder.
func (d *m3dsb) command(b byte) {
	const (
		idle = iota
		start1
		start2
		start3
		end1
		end2
		end3
		monoL
		monoR
		volL
		volR
		skip
		gotA4
		gotB4
	)
	switch d.state {
	case idle:
		switch b {
		case 0x14, 0x15:
			d.state = start1
		case 0x24, 0x25:
			d.state = end1
		case 0x74, 0x75:
			d.play()
		case 0x84, 0x85:
			d.playing = false
		case 0xA0:
			d.state = monoL
		case 0xB1:
			d.state = monoR
		case 0xB0, 0xB6:
			d.state = volL
		case 0xA1, 0xA7:
			d.state = volR
		case 0xA4:
			d.state = gotA4
		case 0xB4:
			d.state = gotB4
		case 0xA3, 0xA5, 0xB2, 0xB5:
			d.state = skip
		}
	case start1:
		d.start = d.start&0x00FFFF | int(b)<<16
		d.state = start2
	case start2:
		d.start = d.start&0xFF00FF | int(b)<<8
		d.state = start3
	case start3:
		d.start = d.start&0xFFFF00 | int(b)
		d.state = idle
		if d.playing { // a loop: at the end, go on from here
			d.loop = true
			d.loopAt = d.start * 8
			d.limit = d.end * 8
		}
	case end1:
		d.end = d.end&0x00FFFF | int(b)<<16
		d.state = end2
	case end2:
		d.end = d.end&0xFF00FF | int(b)<<8
		d.state = end3
	case end3:
		d.end = d.end&0xFFFF00 | int(b)
		d.stereo = 0
		d.state = idle
	case monoL:
		d.stereo = 0
		if b != 0 {
			d.stereo = 1
		}
		d.state = idle
	case monoR:
		d.stereo = 0
		if b != 0 {
			d.stereo = 2
		}
		d.state = idle
	case volL:
		d.vol[0] = int(b)
		d.state = idle
	case volR:
		d.vol[1] = int(b)
		d.state = idle
	case gotA4:
		d.state = idle
		if b == 0x75 {
			d.play()
		}
	case gotB4:
		d.state = idle
		if b == 0x96 {
			d.playing = false
		}
	default:
		d.state = idle
	}
}

// runFrame runs the 68000 for a frame of n samples at 44.1 kHz and
// decodes the music for it.
func (d *m3dsb) runFrame(n44 int) {
	for _, b := range d.fifo {
		d.latch = b
		d.cpu.IPL = 1
		for c := 0; c < 500; {
			k := d.cpu.Step()
			c += k
			d.cyc += k
		}
	}
	d.fifo = d.fifo[:0]
	period := dsbClock * n44 / 44100
	for d.cyc < period {
		if d.cyc >= d.next {
			d.cpu.IPL = 2
			d.next += dsbTimer
		}
		d.cyc += d.cpu.Step()
	}
	d.cyc -= period
	d.next -= period
	d.decode(n44 * 32000 / 44100)
}

// decode adds about n samples of music at 32 kHz to out.
func (d *m3dsb) decode(n int) {
	for len(d.pcm)/2 < n && d.playing {
		if d.pos < 0 || d.pos+32 > d.limit {
			if !d.loop {
				d.playing = false
				break
			}
			d.pos = mp2Sync(d.mpeg, d.loopAt, 8*4096)
			if d.pos < 0 {
				d.playing = false
				break
			}
			if d.loopEnd != 0 {
				d.limit = d.loopEnd
			}
		}
		var buf [1152 * 2]int16
		bits, k := d.dec.decode(d.mpeg, d.pos, buf[:])
		if bits == 0 {
			d.pos = mp2Sync(d.mpeg, d.pos+1, 8*4096)
			if d.pos < 0 {
				d.playing = false
			}
			continue
		}
		d.pos += bits
		d.pcm = append(d.pcm, buf[:2*k]...)
	}
	for i := 0; i < n; i++ {
		var l, r int16
		if 2*i+1 < len(d.pcm) {
			l, r = d.pcm[2*i], d.pcm[2*i+1]
		}
		switch d.stereo {
		case 1:
			r = l
		case 2:
			l = r
		}
		vl, vr := d.vol[0], d.vol[1]
		if d.stereo == 1 {
			vr = vl
		} else if d.stereo == 2 {
			vl = vr
		}
		d.out = append(d.out, int16(int(l)*vl/255), int16(int(r)*vr/255))
	}
	if used := min(2*n, len(d.pcm)); used > 0 {
		d.pcm = append(d.pcm[:0], d.pcm[used:]...)
	}
}
