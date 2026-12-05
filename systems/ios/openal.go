package ios

// OpenAL, silent for now: devices, contexts, buffers and sources are kept
// so apps run; sources report "stopped".

type alSource struct {
	buffer  uint32
	playing bool
	looping bool
	gain    float32
}

func init() { extraRegistrations = append(extraRegistrations, registerOpenAL) }

func registerOpenAL(m *Machine) {
	reg := m.Register
	sources := map[uint32]*alSource{}
	buffers := map[uint32][]byte{}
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
					sources[id] = &alSource{gain: 1}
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
	reg("_alBufferData", func(m *Machine) {
		buffers[m.Arg(0)] = append([]byte(nil), m.bytes(m.Arg(2), m.Arg(3))...)
	})
	src := func(id uint32) *alSource {
		if s, ok := sources[id]; ok {
			return s
		}
		return &alSource{}
	}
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
		if m.Arg(1) == 0x100a { // AL_GAIN
			src(m.Arg(0)).gain = m.ArgF(2)
		}
	})
	for _, n := range []string{"_alSourcefv", "_alSource3f", "_alSourceiv", "_alListenerf", "_alListenerfv", "_alListener3f",
		"_alDistanceModel", "_alDopplerFactor", "_alSpeedOfSound", "_alSourceQueueBuffers", "_alSourceUnqueueBuffers",
		"_alSourcePause", "_alSourceRewind"} {
		reg(n, func(m *Machine) {})
	}
	reg("_alSourcePlay", func(m *Machine) { src(m.Arg(0)).playing = true })
	reg("_alSourceStop", func(m *Machine) { src(m.Arg(0)).playing = false })
	reg("_alGetSourcei", func(m *Machine) {
		v := uint32(0)
		switch m.Arg(1) {
		case 0x1010: // AL_SOURCE_STATE: report stopped (nothing is mixed yet)
			v = 0x1014
		case 0x1015, 0x1016: // buffers queued / processed
			v = 0
		}
		m.w32(m.Arg(2), v)
	})
	reg("_alGetSourcef", func(m *Machine) { m.setF32(m.Arg(2), 0) })
	reg("_alGetBufferi", func(m *Machine) { m.w32(m.Arg(2), 0) })
	reg("_alGetProcAddress", func(m *Machine) { m.Ret(0) })
	reg("_alGetString", func(m *Machine) { m.Ret(m.objc.constCString("Hopper")) })
	reg("_alIsExtensionPresent", func(m *Machine) { m.Ret(0) })
}
