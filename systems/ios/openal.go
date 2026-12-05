package ios

// OpenAL: devices and contexts are kept so apps run; buffers hold PCM and
// sources play them through the mixer (mixer.go).

type alSource struct {
	buffer  uint32
	queue   []uint32
	looping bool
	gain    float32
	pitch   float32
}

func init() { extraRegistrations = append(extraRegistrations, registerOpenAL) }

func registerOpenAL(m *Machine) {
	reg := m.Register
	sources := map[uint32]*alSource{}
	buffers := map[uint32]*sound{}
	var nextID uint32 = 1
	var ctx uint32
	reg("_alcOpenDevice", func(m *Machine) { m.Ret(0xa1c0) })
	reg("_alcCloseDevice", func(m *Machine) { m.Ret(1) })
	reg("_alcCreateContext", func(m *Machine) { m.Ret(0xa1c1) })
	reg("_alcDestroyContext", func(m *Machine) {})
	reg("_alcMakeContextCurrent", func(m *Machine) { ctx = m.Arg(0); m.Ret(1) })
	reg("_alcGetCurrentContext", func(m *Machine) { m.Ret(ctx) })
	reg("_alcGetContextsDevice", func(m *Machine) { m.Ret(0xa1c0) })
	reg("_alcProcessContext", func(m *Machine) {})
	reg("_alcSuspendContext", func(m *Machine) {})
	reg("_alcGetError", func(m *Machine) { m.Ret(0) })
	reg("_alcGetString", func(m *Machine) { m.Ret(m.objc.constCString("Hopper")) })
	reg("_alcGetProcAddress", func(m *Machine) { m.Ret(0) })
	reg("_alcGetIntegerv", func(m *Machine) {
		if m.Arg(3) != 0 {
			m.w32(m.Arg(3), 0)
		}
	})
	reg("_alGetError", func(m *Machine) { m.Ret(0) })
	gen := func(kind string) HostFunc {
		return func(m *Machine) {
			for i := uint32(0); i < m.Arg(0); i++ {
				id := nextID
				nextID++
				if kind == "s" {
					sources[id] = &alSource{gain: 1, pitch: 1}
				} else {
					buffers[id] = nil
				}
				m.w32(m.Arg(1)+4*i, id)
			}
		}
	}
	del := func(kind string) HostFunc {
		return func(m *Machine) {
			for i := uint32(0); i < m.Arg(0); i++ {
				id := m.r32(m.Arg(1) + 4*i)
				if kind == "s" {
					delete(sources, id)
					delete(m.mix().voices, 0x80000000|id)
				} else {
					delete(buffers, id)
				}
			}
		}
	}
	reg("_alGenSources", gen("s"))
	reg("_alGenBuffers", gen("b"))
	reg("_alDeleteSources", del("s"))
	reg("_alDeleteBuffers", del("b"))
	reg("_alIsSource", func(m *Machine) { _, ok := sources[m.Arg(0)]; m.Ret(b2w(ok)) })
	reg("_alIsBuffer", func(m *Machine) { _, ok := buffers[m.Arg(0)]; m.Ret(b2w(ok)) })
	// (buffer, format, data, size, frequency)
	reg("_alBufferData", func(m *Machine) {
		ch, bits := 1, 16
		switch m.Arg(1) {
		case 0x1100:
			bits = 8
		case 0x1102:
			ch, bits = 2, 8
		case 0x1103:
			ch = 2
		}
		data := append([]byte(nil), m.bytes(m.Arg(2), m.Arg(3))...)
		if bits == 8 { // OpenAL 8-bit is unsigned
			for i := range data {
				data[i] ^= 0x80
			}
		}
		buffers[m.Arg(0)] = pcmSound(data, float64(m.Arg(4)), ch, bits, true, false, 0)
	})
	src := func(id uint32) *alSource {
		if s, ok := sources[id]; ok {
			return s
		}
		return &alSource{}
	}
	voiceOf := func(m *Machine, id uint32) *mixVoice { return m.mix().voices[0x80000000|id] }
	reg("_alSourcei", func(m *Machine) {
		s := src(m.Arg(0))
		switch m.Arg(1) {
		case 0x1009: // AL_BUFFER
			s.buffer = m.Arg(2)
		case 0x1007: // AL_LOOPING
			s.looping = m.Arg(2) != 0
		}
	})
	reg("_alSourcef", func(m *Machine) {
		switch m.Arg(1) {
		case 0x100a: // AL_GAIN
			src(m.Arg(0)).gain = m.ArgF(2)
			if v := voiceOf(m, m.Arg(0)); v != nil {
				v.vol = m.ArgF(2)
			}
		case 0x1003: // AL_PITCH
			src(m.Arg(0)).pitch = m.ArgF(2)
		}
	})
	reg("_alSourceQueueBuffers", func(m *Machine) {
		s := src(m.Arg(0))
		for i := uint32(0); i < m.Arg(1); i++ {
			s.queue = append(s.queue, m.r32(m.Arg(2)+4*i))
		}
	})
	reg("_alSourceUnqueueBuffers", func(m *Machine) {
		s := src(m.Arg(0))
		n := int(m.Arg(1))
		for i := 0; i < n && len(s.queue) > 0; i++ {
			m.w32(m.Arg(2)+uint32(4*i), s.queue[0])
			s.queue = s.queue[1:]
		}
	})
	for _, n := range []string{"_alSourcefv", "_alSource3f", "_alSourceiv", "_alListenerf", "_alListenerfv", "_alListener3f",
		"_alDistanceModel", "_alDopplerFactor", "_alSpeedOfSound"} {
		reg(n, func(m *Machine) {})
	}
	reg("_alSourcePlay", func(m *Machine) {
		id := m.Arg(0)
		s := src(id)
		var snd *sound
		if s.buffer != 0 {
			snd = buffers[s.buffer]
		} else if len(s.queue) > 0 { // the queued buffers, one after another
			snd = &sound{}
			for _, b := range s.queue {
				if q := buffers[b]; q != nil {
					snd.rate = q.rate
					snd.pcm = append(snd.pcm, q.pcm...)
				}
			}
		}
		if snd == nil || snd.rate == 0 {
			return
		}
		if s.pitch > 0 && s.pitch != 1 {
			snd = &sound{pcm: snd.pcm, rate: snd.rate * float64(s.pitch)}
		}
		if v := voiceOf(m, id); v != nil && !v.playing && v.snd == snd && v.pos > 0 && v.pos < float64(snd.frames()) {
			v.playing = true // resume after a pause
			return
		}
		loops := 0
		if s.looping {
			loops = -1
		}
		m.mix().voices[0x80000000|id] = &mixVoice{snd: snd, vol: s.gain, loops: loops, playing: true}
	})
	stop := func(m *Machine) {
		if v := voiceOf(m, m.Arg(0)); v != nil {
			v.playing = false
		}
	}
	reg("_alSourceStop", func(m *Machine) { stop(m); delete(m.mix().voices, 0x80000000|m.Arg(0)) })
	reg("_alSourcePause", stop)
	reg("_alSourceRewind", func(m *Machine) {
		if v := voiceOf(m, m.Arg(0)); v != nil {
			v.pos, v.playing = 0, false
		}
	})
	reg("_alGetSourcei", func(m *Machine) {
		v := uint32(0)
		switch m.Arg(1) {
		case 0x1010: // AL_SOURCE_STATE
			v = 0x1014 // stopped
			if vc := voiceOf(m, m.Arg(0)); vc != nil {
				if vc.playing {
					v = 0x1012
				} else if vc.pos > 0 && vc.pos < float64(vc.snd.frames()) {
					v = 0x1013 // paused
				}
			}
		case 0x1015: // buffers queued
			v = uint32(len(src(m.Arg(0)).queue))
		case 0x1016: // buffers processed: all of them once the source has played them
			if vc := voiceOf(m, m.Arg(0)); vc == nil || !vc.playing {
				v = uint32(len(src(m.Arg(0)).queue))
			}
		}
		m.w32(m.Arg(2), v)
	})
	reg("_alGetSourcef", func(m *Machine) { m.setF32(m.Arg(2), 0) })
	reg("_alGetBufferi", func(m *Machine) { m.w32(m.Arg(2), 0) })
	reg("_alGetProcAddress", func(m *Machine) { m.Ret(0) })
	reg("_alGetString", func(m *Machine) { m.Ret(m.objc.constCString("Hopper")) })
	reg("_alIsExtensionPresent", func(m *Machine) { m.Ret(0) })
}
