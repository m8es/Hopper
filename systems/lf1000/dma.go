package lf1000

import "fmt"

// DMA controller: 8 channels of 0x80 bytes at 0xC0000000 (the LF2000's
// design: SRCADDR 0x00, DSTADDR 0x04, LENGTH 0x08 (bytes - 1), REQID 0x0A,
// MODE 0x0C with bit 16 busy, 17 interrupt pending, 18 interrupt enable,
// 19 run). The LF1000 adds a small command queue per channel: CMDWAIT 0x20,
// CMDSTOP 0x24, CMDBUSY 0x28 and CMDSPACE 0x2C (free entries). Transfers
// here finish at once, except sound, which takes as long as it plays.

type dmaCh struct {
	src, dst uint32
	length   uint16
	reqid    uint16
	mode     uint32
	doneAt   uint64 // when a paced (sound) transfer finishes; 0 = none
	queue    []dmaJob
	cmd      dmaJob // the command registers (0x10-0x1C)
}

// dmaJob is a transfer written while the channel was busy: the LF1000
// queues it and starts it when the current one ends.
type dmaJob struct {
	src, dst uint32
	length   uint16
	mode     uint32
}

// AudioRate is the I2S output rate (16-bit stereo).
const AudioRate = 32000

func (m *Machine) dmaRead(off uint32) uint32 {
	ch := &m.dma[off>>7]
	if m.Debug != nil && m.Trace(off) {
		fmt.Fprintf(m.Debug, "[dma] %.4f R ch%d+%02x src=%x mode=%x q=%d\n", float64(m.NowNS)/1e9, off>>7, off&0x7f, ch.src, ch.mode, len(ch.queue))
	}
	switch off & 0x7f {
	case 0x00:
		if ch.doneAt != 0 && ch.mode&(1<<16) != 0 && m.MachID == ExplorerMachID {
			// a sound transfer under way: the source address moves on as it
			// plays (the Explorer's sound driver reads it as the play position)
			n := uint64(ch.length) + 1
			left := (ch.doneAt - min(ch.doneAt, m.NowNS)) * AudioRate * 4 / 1e9
			return ch.src + uint32(n-min(n, left))&^3
		}
		return ch.src
	case 0x04:
		return ch.dst
	case 0x08:
		return uint32(ch.length)
	case 0x0a:
		return uint32(ch.reqid)
	case 0x0c:
		return ch.mode
	case 0x28: // CMDBUSY
		return ch.mode >> 16 & 1
	case 0x2c: // CMDSPACE
		return uint32(7 - min(len(ch.queue), 7))
	}
	return 0
}

func (m *Machine) dmaWrite(off, v uint32, size int) {
	ch := &m.dma[off>>7]
	if m.Debug != nil && m.Trace(off) {
		fmt.Fprintf(m.Debug, "[dma] %.4f W%d ch%d+%02x <= %x\n", float64(m.NowNS)/1e9, size, off>>7, off&0x7f, v)
	}
	switch off & 0x7f {
	case 0x00:
		ch.src = v
	case 0x04:
		ch.dst = v
	case 0x08:
		ch.length = uint16(v)
		if size == 4 {
			ch.reqid = uint16(v >> 16)
		}
	case 0x0a:
		ch.reqid = uint16(v)
	case 0x0c:
		pend := ch.mode & (1 << 17)
		if v&(1<<17) != 0 {
			pend = 0
		}
		busy := ch.mode & (1 << 16)
		ch.mode = v&^(1<<17|1<<16) | pend | busy
		switch {
		case v&(1<<19) != 0 && busy == 0:
			m.dmaRun(ch)
		case v&(1<<20) != 0 && busy != 0: // stop
			ch.stop(m)
		}
	case 0x10:
		ch.cmd.src = v
	case 0x14:
		ch.cmd.dst = v
	case 0x18:
		ch.cmd.length = uint16(v)
	case 0x1c: // writing the command's mode pushes it onto the queue
		if v&(1<<19) != 0 {
			j := ch.cmd
			j.mode = v &^ (1<<17 | 1<<16)
			if ch.mode&(1<<16) == 0 {
				ch.src, ch.dst, ch.length = j.src, j.dst, j.length
				ch.mode = j.mode | ch.mode&(1<<17)
				m.dmaRun(ch)
			} else {
				ch.queue = append(ch.queue, j)
			}
		}
	case 0x20: // CMDWAIT: the next command waits for this one (they always do here)
	case 0x24: // CMDSTOP
		if v&1 != 0 {
			ch.stop(m)
		}
	}
	m.dmaIRQ()
}

func (ch *dmaCh) stop(m *Machine) {
	ch.doneAt, ch.mode, ch.queue = 0, ch.mode&^(1<<16|1<<19), nil
	m.dmaSched()
}

func (m *Machine) dmaIRQ() {
	any := false
	for i := range m.dma {
		if m.dma[i].mode&(1<<17) != 0 && m.dma[i].mode&(1<<18) != 0 {
			any = true
		}
	}
	m.SetIRQ(3, any)
}

func (m *Machine) ramAt(phys uint32, n int) []byte {
	if phys >= uint32(len(m.RAM)) || int(phys)+n > len(m.RAM) {
		return nil
	}
	return m.RAM[phys : int(phys)+n]
}

func isIO(a uint32) bool { return a-IOBase < IOSize }

func (m *Machine) dmaRun(ch *dmaCh) {
	n := int(ch.length) + 1
	done := func() {
		ch.mode = ch.mode&^(1<<19|1<<16) | 1<<17
		if len(ch.queue) > 0 {
			j := ch.queue[0]
			ch.queue = ch.queue[1:]
			ch.src, ch.dst, ch.length = j.src, j.dst, j.length
			ch.mode = j.mode | 1<<17
			m.dmaRun(ch)
		}
	}
	switch {
	case isIO(ch.dst) && (ch.dst-IOBase)>>11 == offAudio>>11: // I2S playback
		if buf := m.ramAt(ch.src, n); buf != nil && m.AudioOut != nil {
			m.AudioOut(buf)
		}
		ch.mode |= 1<<16 | 1<<19
		ch.doneAt = m.NowNS + uint64(n)*1e9/(AudioRate*4)
		m.dmaSched()
	case isIO(ch.src):
		if buf := m.ramAt(ch.dst, n); buf != nil {
			for i := range buf {
				buf[i] = 0
			}
		}
		done()
	case !isIO(ch.dst):
		if s, d := m.ramAt(ch.src, n), m.ramAt(ch.dst, n); s != nil && d != nil {
			copy(d, s)
		}
		done()
	default:
		done()
	}
}

func (m *Machine) dmaSched() {
	m.dmaNext = 0
	for i := range m.dma {
		if t := m.dma[i].doneAt; t != 0 && (m.dmaNext == 0 || t < m.dmaNext) {
			m.dmaNext = t
		}
	}
}

func (m *Machine) dmaTick() {
	for i := range m.dma {
		ch := &m.dma[i]
		if ch.doneAt != 0 && ch.doneAt <= m.NowNS {
			ch.doneAt = 0
			ch.mode = ch.mode&^(1<<19|1<<16) | 1<<17
			if len(ch.queue) > 0 {
				j := ch.queue[0]
				ch.queue = ch.queue[1:]
				ch.src, ch.dst, ch.length = j.src, j.dst, j.length
				ch.mode = j.mode | ch.mode&(1<<17)
				m.dmaRun(ch)
			}
		}
	}
	m.dmaSched()
	m.dmaIRQ()
}
