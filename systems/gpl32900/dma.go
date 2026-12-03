package gpl32900

import (
	"fmt"
	"os"
)

// The APB DMA engines: "C" (0x92B00000, lines 60-63) moves SD card data,
// "A" (0x93010000, lines 24-27) feeds the sound output (channel 0) and
// takes the microphone (channel 1). Per channel: buffer A start/end, the
// peripheral's address, buffer B start/end and control (bit 0 peripheral
// to memory, bits 4-5 width, bit 3 two buffers, bit 6 interrupt, bit 7
// on). Status bit 8+n tells which buffer channel n is on (1: B).

type apbdma struct {
	r       [0x20]uint32 // registers by word
	intf    uint32       // finished channels
	irqBase int
	// a running audio channel: the buffer it is on and how far into it
	onB [4]bool
	pos [4]uint32
	acc [4]uint64 // ns not yet spent
}

func (a *apbdma) ctrl(ch int) uint32 { return a.r[(0x6c>>2)+ch] }
func (a *apbdma) buf(ch int, b bool) (start, end uint32) {
	if b {
		return a.r[(0x4c>>2)+ch], a.r[(0x5c>>2)+ch]
	}
	return a.r[(0x08>>2)+ch], a.r[(0x18>>2)+ch]
}

func (m *Machine) dmaRead(a *apbdma, off uint32) uint32 {
	switch off {
	case 0x00:
		v := uint32(0)
		for ch := 0; ch < 4; ch++ {
			if a.ctrl(ch)&0x80 != 0 {
				v |= 1 << ch
			}
			if a.onB[ch] {
				v |= 0x100 << ch
			}
		}
		return v
	case 0x04:
		return a.intf
	case 0x7c:
		return 0
	}
	if off < 0x80 {
		return a.r[off>>2]
	}
	return 0
}

func (m *Machine) dmaWrite(a *apbdma, off, v uint32) {
	switch {
	case off == 0x04:
		a.intf &^= v
		m.dmaIRQ(a)
		return
	case off == 0x7c:
		return
	case off >= 0x6c && off < 0x7c:
		ch := int(off-0x6c) >> 2
		was := a.ctrl(ch)
		a.r[off>>2] = v
		if v&0x80 != 0 && was&0x80 == 0 {
			a.onB[ch], a.pos[ch], a.acc[ch] = false, 0, 0
			if a == &m.apbC {
				m.sdDMA(ch)
			}
		}
		return
	}
	if off < 0x80 {
		a.r[off>>2] = v
	}
}

func (m *Machine) dmaIRQ(a *apbdma) {
	for ch := 0; ch < 4; ch++ {
		m.SetIRQ(a.irqBase+ch, a.intf>>ch&1 != 0)
	}
}

// sdDMA runs an SD channel's transfer at once: buffer A (then B) to or from
// the SD controller named by the peripheral address.
func (m *Machine) sdDMA(ch int) {
	a := &m.apbC
	ctrl := a.ctrl(ch)
	periph := a.r[(0x28>>2)+ch] & 0xffffff // the low bits of its (virtual) address
	var s *sdc
	switch periph &^ 0xfff {
	case 0xb0b000:
		s = &m.sd[0]
	case 0xb0c000:
		s = &m.sd[1]
	}
	width := uint32(1) << (ctrl >> 4 & 3)
	if width > 4 {
		width = 4
	}
	for _, b := range []bool{false, true} {
		if b && ctrl&8 == 0 {
			break
		}
		start, end := a.buf(ch, b)
		end += width
		if end <= start || end > RAMSize || s == nil || s.card == nil {
			continue
		}
		mem := m.RAM[start:end]
		m.note("[dma] ch%d %s %x..%x (%d bytes) card addr %x\n", ch, map[bool]string{true: "read", false: "write"}[ctrl&1 != 0], start, end, end-start, s.card.addr)
		if ctrl&1 != 0 {
			s.card.read(mem)
		} else {
			s.card.write(mem)
		}
	}
	a.r[(0x6c>>2)+ch] &^= 0x80
	if ctrl&0x40 != 0 {
		a.intf |= 1 << ch
		m.dmaIRQ(a)
	}
}

// audioTick moves the sound channels on to now: channel 0 plays memory
// out at the sound rate (16-bit stereo), channel 1 records silence.
var audioTrace = os.Getenv("AUDIOTRACE") != ""

func (m *Machine) audioTick(elapsed uint64) {
	a := &m.apbA
	rate := m.SoundRate
	if rate == 0 {
		rate = 48000
	}
	bytesPerSec := uint64(rate) * 4
	for ch := 0; ch < 2; ch++ {
		ctrl := a.ctrl(ch)
		if ctrl&0x80 == 0 {
			continue
		}
		a.acc[ch] += elapsed * bytesPerSec
		n := uint32(a.acc[ch]/1e9) &^ 3 // whole frames: a part one would split a sample
		a.acc[ch] -= uint64(n) * 1e9
		for n > 0 {
			start, end := a.buf(ch, a.onB[ch])
			size := end + 4 - start
			if end < start || size > 1<<20 {
				break
			}
			k := min(n, size-a.pos[ch])
			if ch == 0 && start+a.pos[ch]+k <= RAMSize && len(m.audio) < 1<<20 {
				b := m.RAM[start+a.pos[ch] : start+a.pos[ch]+k]
				for i := 0; i+1 < len(b); i += 2 {
					m.audio = append(m.audio, int16(uint16(b[i])|uint16(b[i+1])<<8))
				}
			}
			a.pos[ch] += k
			n -= k
			if a.pos[ch] >= size {
				if audioTrace && ch == 0 {
					fmt.Printf("[aud] t=%.4f done %v %08x+%x ctrl=%x r00..=%x\n", float64(m.NowNS)/1e9, a.onB[ch], start, size, ctrl, a.r[:8])
				}
				a.pos[ch] = 0
				if ctrl&8 != 0 {
					a.onB[ch] = !a.onB[ch]
				}
				if ctrl&0x40 != 0 {
					a.intf |= 1 << ch
					m.dmaIRQ(a)
				}
				if ctrl&8 == 0 {
					a.r[(0x6c>>2)+ch] &^= 0x80
					break
				}
			}
		}
	}
}

// TakeAudio hands over the sound played since the last call: 16-bit
// stereo samples, and their rate.
func (m *Machine) TakeAudio() ([]int16, int) {
	out := m.audio
	m.audio = m.audioSpare[:0]
	m.audioSpare = out
	if sp := m.spu.out; len(sp) != 0 {
		// the sound unit's mix over the DMA's (both at 48 kHz)
		for len(out) < len(sp) {
			out = append(out, 0)
		}
		for i, v := range sp {
			out[i] = int16(max(-32768, min(32767, int32(out[i])+int32(v))))
		}
		m.spu.out = sp[:0]
	}
	rate := m.SoundRate
	if rate == 0 {
		rate = 48000
	}
	return out, rate
}
