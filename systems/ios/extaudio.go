package ios

// ExtAudioFile: reading a sound file as PCM in the format the app asks
// for (its "client format"). Files are decoded whole by the mixer's
// decoders (or the host's), then converted on Read: sample rate, channel
// count, 16/32-bit integer or float, interleaved or not.

import (
	"encoding/binary"
	"math"
)

type extAudio struct {
	snd *sound
	pos float64 // in frames of the client rate
	// client format
	rate     float64
	ch       int
	bits     int
	float    bool
	nonInter bool
}

func init() { extraRegistrations = append(extraRegistrations, registerExtAudio) }

func registerExtAudio(m *Machine) {
	o := m.objc
	files := map[uint32]*extAudio{}
	var next uint32 = 0xEA000000
	reg := m.Register
	const (
		propFileFormat    = 0x66666d74 // 'ffmt'
		propClientFormat  = 0x63666d74 // 'cfmt'
		propFileLength    = 0x2366726d // '#frm'
		propChannelLayout = 0x636c6f74
		errNoFile         = 0x77686174 // 'what'
	)
	open := func(m *Machine, url, out uint32) {
		p, _ := o.msgSend(url, "path")
		snd := m.soundFor(o.str(p))
		if snd == nil || snd.frames() == 0 {
			if out != 0 {
				m.w32(out, 0)
			}
			m.Ret(errNoFile)
			return
		}
		next++
		files[next] = &extAudio{snd: snd, rate: snd.rate, ch: 2, bits: 16}
		if out != 0 {
			m.w32(out, next)
		}
		m.Ret(0)
	}
	reg("_ExtAudioFileOpenURL", func(m *Machine) { open(m, m.Arg(0), m.Arg(1)) })
	reg("_ExtAudioFileOpen", func(m *Machine) { m.Ret(errNoFile) }) // FSRef: not used on iOS
	reg("_ExtAudioFileDispose", func(m *Machine) { delete(files, m.Arg(0)); m.Ret(0) })
	writeASBD := func(m *Machine, a uint32, rate float64, ch, bits int, isFloat, nonInter bool) {
		b := make([]byte, 40)
		binary.LittleEndian.PutUint64(b, math.Float64bits(rate))
		binary.LittleEndian.PutUint32(b[8:], 0x6c70636d) // 'lpcm'
		flags := uint32(8)                               // packed
		if isFloat {
			flags |= 1
		} else {
			flags |= 4 // signed integer
		}
		bpf := ch * bits / 8
		if nonInter {
			flags |= 0x20
			bpf = bits / 8
		}
		binary.LittleEndian.PutUint32(b[12:], flags)
		binary.LittleEndian.PutUint32(b[16:], uint32(bpf))
		binary.LittleEndian.PutUint32(b[20:], 1)
		binary.LittleEndian.PutUint32(b[24:], uint32(bpf))
		binary.LittleEndian.PutUint32(b[28:], uint32(ch))
		binary.LittleEndian.PutUint32(b[32:], uint32(bits))
		for i, x := range b {
			m.w8(a+uint32(i), x)
		}
	}
	reg("_ExtAudioFileGetProperty", func(m *Machine) {
		f := files[m.Arg(0)]
		if f == nil {
			m.Ret(errNoFile)
			return
		}
		size, out := m.Arg(2), m.Arg(3)
		switch m.Arg(1) {
		case propFileFormat:
			writeASBD(m, out, f.snd.rate, 2, 16, false, false)
			if size != 0 {
				m.w32(size, 40)
			}
		case propClientFormat:
			writeASBD(m, out, f.rate, f.ch, f.bits, f.float, f.nonInter)
			if size != 0 {
				m.w32(size, 40)
			}
		case propFileLength:
			n := uint64(f.snd.frames())
			m.w32(out, uint32(n))
			m.w32(out+4, uint32(n>>32))
			if size != 0 {
				m.w32(size, 8)
			}
		default:
			if size != 0 && out != 0 {
				for i := uint32(0); i < m.r32(size) && i < 64; i++ {
					m.w8(out+i, 0)
				}
			}
		}
		m.Ret(0)
	})
	reg("_ExtAudioFileGetPropertyInfo", func(m *Machine) {
		if m.Arg(2) != 0 {
			n := uint32(40)
			if m.Arg(1) == propFileLength {
				n = 8
			}
			m.w32(m.Arg(2), n)
		}
		if m.Arg(3) != 0 {
			m.w8(m.Arg(3), 1)
		}
		m.Ret(0)
	})
	reg("_ExtAudioFileSetProperty", func(m *Machine) {
		f := files[m.Arg(0)]
		if f == nil {
			m.Ret(errNoFile)
			return
		}
		if m.Arg(1) == propClientFormat {
			a := m.Arg(3)
			b := m.bytes(a, 40)
			f.rate = math.Float64frombits(binary.LittleEndian.Uint64(b))
			flags := binary.LittleEndian.Uint32(b[12:])
			f.ch = int(binary.LittleEndian.Uint32(b[28:]))
			f.bits = int(binary.LittleEndian.Uint32(b[32:]))
			f.float = flags&1 != 0
			f.nonInter = flags&0x20 != 0
			if f.rate <= 0 {
				f.rate = f.snd.rate
			}
			if f.ch <= 0 {
				f.ch = 2
			}
			if f.bits != 8 && f.bits != 16 && f.bits != 32 {
				f.bits = 16
			}
		}
		m.Ret(0)
	})
	reg("_ExtAudioFileSeek", func(m *Machine) {
		if f := files[m.Arg(0)]; f != nil {
			off := int64(uint64(m.Arg(1)) | uint64(m.Arg(2))<<32) // r1:r2 in Apple's ABI
			f.pos = float64(off) * f.rate / f.snd.rate
		}
		m.Ret(0)
	})
	reg("_ExtAudioFileTell", func(m *Machine) {
		if f := files[m.Arg(0)]; f != nil && m.Arg(1) != 0 {
			n := uint64(f.pos * f.snd.rate / f.rate)
			m.w32(m.Arg(1), uint32(n))
			m.w32(m.Arg(1)+4, uint32(n>>32))
		}
		m.Ret(0)
	})
	reg("_ExtAudioFileRead", func(m *Machine) {
		f := files[m.Arg(0)]
		ioFrames, abl := m.Arg(1), m.Arg(2)
		if f == nil || ioFrames == 0 || abl == 0 {
			m.Ret(errNoFile)
			return
		}
		want := int(m.r32(ioFrames))
		nb := int(m.r32(abl))
		type buf struct{ ch, size, data uint32 }
		var bufs []buf
		for i := 0; i < nb && i < 16; i++ {
			b := abl + 4 + uint32(12*i)
			bufs = append(bufs, buf{m.r32(b), m.r32(b + 4), m.r32(b + 8)})
		}
		bps := f.bits / 8
		// frames that fit
		if len(bufs) > 0 {
			per := bps * f.ch
			if f.nonInter {
				per = bps
			}
			if per > 0 {
				want = min(want, int(bufs[0].size)/per)
			}
		}
		step := f.snd.rate / f.rate
		total := f.snd.frames()
		n := 0
		put := func(a uint32, v float32) {
			switch {
			case f.float && bps == 4:
				m.w32(a, math.Float32bits(v))
			case bps == 4:
				m.w32(a, uint32(int32(max(-1, min(1, v))*2147483647)))
			case bps == 2:
				x := int16(max(-1, min(1, v)) * 32767)
				m.w8(a, byte(x))
				m.w8(a+1, byte(uint16(x)>>8))
			default:
				m.w8(a, byte(int8(max(-1, min(1, v))*127))+128)
			}
		}
		for ; n < want; n++ {
			sp := f.pos * step
			i := int(sp)
			if i >= total {
				break
			}
			fr := float32(sp - float64(i))
			j := min(i+1, total-1)
			l := f.snd.pcm[2*i]*(1-fr) + f.snd.pcm[2*j]*fr
			r := f.snd.pcm[2*i+1]*(1-fr) + f.snd.pcm[2*j+1]*fr
			for c := 0; c < f.ch; c++ {
				v := l
				switch {
				case f.ch == 1:
					v = (l + r) / 2
				case c == 1:
					v = r
				case c > 1:
					v = 0
				}
				if f.nonInter {
					if c < len(bufs) {
						put(bufs[c].data+uint32(n*bps), v)
					}
				} else if len(bufs) > 0 {
					put(bufs[0].data+uint32((n*f.ch+c)*bps), v)
				}
			}
			f.pos++
		}
		m.w32(ioFrames, uint32(n))
		for i, b := range bufs {
			size := n * bps
			if !f.nonInter {
				size *= f.ch
			}
			m.w32(abl+4+uint32(12*i)+4, uint32(size))
			_ = b
		}
		m.Ret(0)
	})
}
