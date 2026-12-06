package ios

// Audio units: the RemoteIO output unit. An app (or a sound engine such
// as FMOD) sets a stream format and a render callback, starts the unit,
// and the mixer pulls samples from the callback as emulated time passes.

import (
	"encoding/binary"
	"math"
)

type audioUnit struct {
	rate     float64
	flags    uint32
	bpf      uint32 // bytes per frame (per buffer when not interleaved)
	ch       uint32
	bits     uint32
	proc     uint32
	refCon   uint32
	running  bool
	abl      uint32 // guest AudioBufferList and its buffers
	ts       uint32 // guest AudioTimeStamp
	actFlags uint32
	bufFr    uint32 // frames the guest buffers hold
	sampleT  float64
	pending  []float32 // rendered but not yet mixed (interleaved stereo at rate)
	pos      float64   // read position in pending, in frames
}

const auMaxChunk = 1024

func init() { extraRegistrations = append(extraRegistrations, registerAudioUnit) }

func registerAudioUnit(m *Machine) {
	reg := m.Register
	units := map[uint32]*audioUnit{}
	const component = 0x7f00a001
	reg("_AudioComponentFindNext", func(m *Machine) {
		if m.Arg(0) == component {
			m.Ret(0) // only one
			return
		}
		m.Ret(component)
	})
	reg("_AudioComponentInstanceNew", func(m *Machine) {
		p := m.malloc(16)
		units[p] = &audioUnit{rate: 44100, flags: 0xc, bpf: 4, ch: 2, bits: 16}
		m.w32(m.Arg(1), p)
		m.Ret(0)
	})
	reg("_AudioComponentInstanceDispose", func(m *Machine) {
		if u := units[m.Arg(0)]; u != nil {
			u.running = false
			m.mix().removePull(m.Arg(0))
			delete(units, m.Arg(0))
		}
		m.Ret(0)
	})
	for _, n := range []string{"_AudioUnitInitialize", "_AudioUnitUninitialize", "_AudioUnitReset",
		"_AudioUnitAddPropertyListener", "_AudioUnitRemovePropertyListenerWithUserData", "_AudioUnitSetParameter"} {
		reg(n, func(m *Machine) { m.Ret(0) })
	}
	// AudioUnitSetProperty(unit, id, scope, element, data, size)
	reg("_AudioUnitSetProperty", func(m *Machine) {
		u := units[m.Arg(0)]
		args := m.stackArgs(2)
		data := args[0]
		if u == nil || data == 0 {
			m.Ret(0)
			return
		}
		switch m.Arg(1) {
		case 8: // kAudioUnitProperty_StreamFormat
			// the format the app renders in: the input scope of the output
			// element (and the output scope of the input element, ignored)
			if m.Arg(2) == 1 && m.Arg(3) == 0 {
				u.rate = math.Float64frombits(uint64(m.r32(data)) | uint64(m.r32(data+4))<<32)
				u.flags, u.bpf, u.ch, u.bits = m.r32(data+12), m.r32(data+24), m.r32(data+28), m.r32(data+32)
				if u.rate <= 0 || u.rate > 192000 {
					u.rate = 44100
				}
				u.ch = max(1, min(u.ch, 8))
			}
		case 23: // kAudioUnitProperty_SetRenderCallback
			u.proc, u.refCon = m.r32(data), m.r32(data+4)
		}
		m.Ret(0)
	})
	// AudioUnitGetProperty(unit, id, scope, element, data, size*)
	reg("_AudioUnitGetProperty", func(m *Machine) {
		u := units[m.Arg(0)]
		args := m.stackArgs(2)
		data, sizep := args[0], args[1]
		if u == nil || data == 0 {
			m.Ret(0)
			return
		}
		switch m.Arg(1) {
		case 8:
			b := m.bytes(data, 40)
			clear(b)
			binary.LittleEndian.PutUint64(b, math.Float64bits(u.rate))
			binary.LittleEndian.PutUint32(b[8:], 0x6c70636d) // 'lpcm'
			binary.LittleEndian.PutUint32(b[12:], u.flags)
			binary.LittleEndian.PutUint32(b[16:], u.bpf)
			binary.LittleEndian.PutUint32(b[20:], 1)
			binary.LittleEndian.PutUint32(b[24:], u.bpf)
			binary.LittleEndian.PutUint32(b[28:], u.ch)
			binary.LittleEndian.PutUint32(b[32:], u.bits)
			if sizep != 0 {
				m.w32(sizep, 40)
			}
		case 14: // kAudioUnitProperty_MaximumFramesPerSlice
			m.w32(data, 4096)
		default:
			if sizep != 0 {
				clear(m.bytes(data, min(m.r32(sizep), 64)))
			}
		}
		m.Ret(0)
	})
	reg("_AudioUnitGetPropertyInfo", func(m *Machine) {
		args := m.stackArgs(2)
		if args[0] != 0 {
			n := uint32(4)
			if m.Arg(1) == 8 {
				n = 40
			}
			m.w32(args[0], n)
		}
		if args[1] != 0 {
			m.w8(args[1], 1)
		}
		m.Ret(0)
	})
	reg("_AudioOutputUnitStart", func(m *Machine) {
		u := units[m.Arg(0)]
		if u != nil && !u.running {
			u.running = true
			id := m.Arg(0)
			m.mix().addPull(id, func(n int, buf []float32) { m.pullUnit(u, n, buf) })
		}
		m.Ret(0)
	})
	reg("_AudioOutputUnitStop", func(m *Machine) {
		if u := units[m.Arg(0)]; u != nil {
			u.running = false
			m.mix().removePull(m.Arg(0))
		}
		m.Ret(0)
	})
}

// stackArgs returns the 5th, 6th, ... arguments of the current call.
func (m *Machine) stackArgs(n int) []uint32 {
	out := make([]uint32, n)
	sp := m.CPU.R[13]
	for i := range out {
		out[i] = m.r32(sp + uint32(4*i))
	}
	return out
}

// pullUnit adds n output frames from the unit's render callback to buf.
func (m *Machine) pullUnit(u *audioUnit, n int, buf []float32) {
	if u.proc == 0 || !u.running || m.Halt != "" {
		return
	}
	step := u.rate / AudioRate
	need := int(math.Ceil(u.pos+float64(n)*step)) + 2
	for len(u.pending)/2 < need {
		if !m.renderUnit(u) {
			return
		}
	}
	for i := 0; i < n; i++ {
		p := int(u.pos)
		f := float32(u.pos - float64(p))
		l := u.pending[2*p] + (u.pending[2*p+2]-u.pending[2*p])*f
		r := u.pending[2*p+1] + (u.pending[2*p+3]-u.pending[2*p+1])*f
		buf[2*i] += l
		buf[2*i+1] += r
		u.pos += step
	}
	drop := int(u.pos)
	u.pending = append(u.pending[:0], u.pending[2*drop:]...)
	u.pos -= float64(drop)
}

// renderUnit calls the render callback for one chunk; false if it failed.
func (m *Machine) renderUnit(u *audioUnit) bool {
	inter := u.flags&(1<<5) == 0
	nbuf := uint32(1)
	if !inter {
		nbuf = u.ch
	}
	bpf := u.bpf
	if bpf == 0 {
		bpf = u.bits / 8
		if inter {
			bpf *= u.ch
		}
	}
	if u.abl == 0 {
		u.bufFr = auMaxChunk
		u.abl = m.malloc(8 + 16*nbuf)
		for i := uint32(0); i < nbuf; i++ {
			b := u.abl + 4 + 12*i
			ch := u.ch
			if !inter {
				ch = 1
			}
			m.w32(b, ch)
			m.w32(b+8, m.malloc(u.bufFr*bpf+16))
		}
		u.ts = m.malloc(64)
		u.actFlags = m.malloc(4)
	}
	frames := uint32(512)
	m.w32(u.abl, nbuf)
	for i := uint32(0); i < nbuf; i++ {
		b := u.abl + 4 + 12*i
		m.w32(b+4, frames*bpf)
		clear(m.bytes(m.r32(b+8), frames*bpf))
	}
	clear(m.bytes(u.ts, 64))
	binary.LittleEndian.PutUint64(m.bytes(u.ts, 8), math.Float64bits(u.sampleT))
	m.w32(u.ts+56, 1) // kAudioTimeStampSampleTimeValid
	m.w32(u.actFlags, 0)
	m.Call(u.proc, u.refCon, u.actFlags, u.ts, 0, frames, u.abl)
	if m.Halt != "" {
		return false
	}
	u.sampleT += float64(frames)
	silent := m.r32(u.actFlags)&0x10 != 0 // kAudioUnitRenderAction_OutputIsSilence
	sample := func(p uint32) float32 {
		switch {
		case u.flags&1 != 0 && u.bits == 32: // float
			return math.Float32frombits(m.r32(p))
		case u.bits == 32:
			v := float32(int32(m.r32(p)))
			if fb := u.flags >> 7 & 0x3f; fb != 0 { // fixed point, e.g. 8.24
				return v / float32(uint32(1)<<fb)
			}
			return v / 2147483648
		case u.bits == 16:
			return float32(int16(m.r16(p))) / 32768
		case u.bits == 8:
			return (float32(m.r8(p)) - 128) / 128
		}
		return 0
	}
	ss := u.bits / 8
	for f := uint32(0); f < frames; f++ {
		var l, r float32
		if !silent {
			if inter {
				base := m.r32(u.abl + 12) + f*bpf
				l = sample(base)
				r = l
				if u.ch > 1 {
					r = sample(base + ss)
				}
			} else {
				l = sample(m.r32(u.abl+12) + f*bpf)
				r = l
				if nbuf > 1 {
					r = sample(m.r32(u.abl+24) + f*bpf)
				}
			}
		}
		u.pending = append(u.pending, l, r)
	}
	return true
}
