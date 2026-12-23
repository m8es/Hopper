package arcade

import "leapemu/core/z80"

// The first Digital Sound Board (DSB1), on Scud Race and the other early
// Model 3 games: a Z80 with 32 KB of program and 32 KB of RAM, an i8251
// USART taking the main board's MIDI bytes (each raises the Z80's
// interrupt), and an MPEG audio decoder reading the music ROM. The Z80
// drives the decoder through I/O ports: E0 play (0 stop, 1 once, 2
// looping), E2-E4 the start address (reading them gives the play
// position), E5-E7 the end address, E8 the volume (inverted) and E9 the
// channel mode (0 stereo, 1 left, 2 right). A start or end written while
// a track plays is where the decoder goes on from when it ends.

type m3dsb1 struct {
	*m3dsb
	z     *z80.CPU
	zram  [0x8000]byte
	rx    []byte
	mode  byte // the play command
	start int  // as written
	end   int
	lpEnd int
}

const dsb1Clock = 4000000

func newM3DSB1(prog, mpeg []byte) *m3dsb1 {
	d := &m3dsb1{m3dsb: &m3dsb{prog: prog, mpeg: mpeg, vol: [2]int{0xFF, 0xFF}}}
	d.z = z80.New(d)
	return d
}

func (d *m3dsb1) Read(a uint16) byte {
	if a < 0x8000 {
		if int(a) < len(d.prog) {
			return d.prog[a]
		}
		return 0xFF
	}
	return d.zram[a&0x7FFF]
}

func (d *m3dsb1) Write(a uint16, v byte) {
	if a >= 0x8000 {
		d.zram[a&0x7FFF] = v
	}
}

func (d *m3dsb1) In(port uint16) byte {
	switch port & 0xFF {
	case 0xE2, 0xE3, 0xE4: // the play position
		p := max(d.pos, 0) >> 3
		return byte(p >> (8 * (2 - int(port&0xFF-0xE2))))
	case 0xF0: // the USART's data
		if len(d.rx) == 0 {
			return 0
		}
		b := d.rx[0]
		d.rx = d.rx[1:]
		d.z.IRQ = len(d.rx) > 0
		return b
	case 0xF1: // its status: TxRDY, TxEMPTY, RxRDY when a byte waits
		s := byte(0x85)
		if len(d.rx) > 0 {
			s |= 0x02
		}
		return s
	}
	return 0xFF
}

func (d *m3dsb1) Out(port uint16, v byte) {
	p := port & 0xFF
	switch {
	case p == 0xE0:
		d.mode = v
		switch v {
		case 0:
			d.playing = false
			d.pcm = d.pcm[:0]
		case 1, 2:
			d.m3dsb.start, d.m3dsb.end = d.start, d.end
			d.play()
			d.lpEnd = 0
			if v == 2 { // looping: from the start again, unless a new start is latched
				d.loop = true
				d.loopAt = d.start * 8
			}
		}
	case p >= 0xE2 && p <= 0xE4:
		sh := 8 * (2 - int(p-0xE2))
		d.start = d.start&^(0xFF<<sh) | int(v)<<sh
		if p == 0xE4 && d.playing && d.mode == 2 {
			d.loopAt = d.start * 8
		}
	case p >= 0xE5 && p <= 0xE7:
		sh := 8 * (2 - int(p-0xE5))
		d.end = d.end&^(0xFF<<sh) | int(v)<<sh
		if p == 0xE7 && d.playing {
			d.lpEnd = d.end * 8
			d.loopEnd = d.lpEnd
		}
	case p == 0xE8:
		vol := int(^v & 0x7F)
		d.vol = [2]int{vol * 2, vol * 2}
	case p == 0xE9:
		d.stereo = int(v & 3)
	}
}

func (d *m3dsb1) send(b byte) {
	if len(d.rx) < 0x100 {
		d.rx = append(d.rx, b)
		d.z.IRQ = true
	}
}

// runFrame runs the Z80 for a frame of n samples at 44.1 kHz and decodes
// the music for it.
func (d *m3dsb1) runFrame(n44 int) {
	period := dsb1Clock * n44 / 44100
	for c := 0; c < period; {
		c += d.z.Step()
	}
	d.decode(n44 * 32000 / 44100)
}
