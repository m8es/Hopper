package ios

import (
	"encoding/binary"
	"math"
)

// OpenSL ES for Android apps (Wwise plays through it): an engine, output
// mixes and audio players fed by Android simple buffer queues, whose PCM
// goes to the machine's mixer. Each interface is a pointer to a pointer
// to a table of functions, as in the C API; host functions find their
// object from the interface pointer passed as the first argument.

type slObject struct {
	kind  string // "engine", "mix", "player"
	itfs  map[string]uint32
	state uint32 // SL_OBJECT_STATE_*
	// a player
	playing  bool
	rate     int // samples a second
	channels int
	bits     int
	queue    []slBuf
	pos      int     // bytes of queue[0] played
	frac     float64 // resampling position
	cb, ctx  uint32  // buffer queue callback
	playCB   uint32
	vol      float32
	id       uint32
}

type slBuf struct{ addr, size uint32 }

// slIIDs are the interface IDs apps import (SL_IID_*), by name.
var slIIDNames = []string{"ENGINE", "PLAY", "BUFFERQUEUE", "ANDROIDSIMPLEBUFFERQUEUE", "VOLUME", "ANDROIDCONFIGURATION",
	"EFFECTSEND", "SEEK", "PLAYBACKRATE", "ENVIRONMENTALREVERB", "PRESETREVERB", "OUTPUTMIX", "OBJECT", "ENGINECAPABILITIES",
	"MUTESOLO", "METADATAEXTRACTION", "PREFETCHSTATUS", "RECORD", "ANDROIDEFFECT", "NULL"}

func registerOpenSL(m *Machine) {
	reg := m.Register
	objs := map[uint32]*slObject{} // interface pointer -> its object
	iids := map[uint32]string{}    // interface ID address -> name
	idOf := map[string]uint32{}
	for i, n := range slIIDNames {
		id := m.malloc(16) // the ID itself: 16 bytes
		binary.LittleEndian.PutUint32(m.bytes(id, 4), uint32(0x51a00000+i))
		ptr := m.malloc(4) // SL_IID_X is a pointer to it
		m.w32(ptr, id)
		iids[id] = n
		idOf[n] = id
		p := ptr
		androidData["SL_IID_"+n] = func(m *Machine) uint32 { return p }
	}
	const (
		slSuccess          = 0
		slFeatureUnsupport = 12
		slStateRealized    = 2
	)
	// a vtable of host functions named "sl:<itf>.<method>"
	table := func(itf string, methods ...string) uint32 {
		t := m.malloc(uint32(len(methods)) * 4)
		for i, n := range methods {
			m.w32(t+uint32(i)*4, m.stubFor("sl:"+itf+"."+n))
		}
		return t
	}
	newItf := func(o *slObject, name string, vt uint32) uint32 {
		p := m.malloc(4)
		m.w32(p, vt)
		o.itfs[name] = p
		objs[p] = o
		return p
	}
	objVT := table("Object", "Realize", "Resume", "GetState", "GetInterface", "RegisterCallback", "AbortAsyncOperation",
		"Destroy", "SetPriority", "GetPriority", "SetLossOfControlInterfaces")
	engineVT := table("Engine", "CreateLEDDevice", "CreateVibraDevice", "CreateAudioPlayer", "CreateAudioRecorder",
		"CreateMidiPlayer", "CreateListener", "Create3DGroup", "CreateOutputMix", "CreateMetadataExtractor",
		"CreateExtensionObject", "QueryNumSupportedInterfaces", "QuerySupportedInterfaces", "QueryNumSupportedExtensions",
		"QuerySupportedExtension", "IsExtensionSupported")
	playVT := table("Play", "SetPlayState", "GetPlayState", "GetDuration", "GetPosition", "RegisterCallback",
		"SetCallbackEventsMask", "GetCallbackEventsMask", "SetMarkerPosition", "ClearMarkerPosition", "GetMarkerPosition",
		"SetPositionUpdatePeriod", "GetPositionUpdatePeriod")
	bqVT := table("BufferQueue", "Enqueue", "Clear", "GetState", "RegisterCallback")
	volVT := table("Volume", "SetVolumeLevel", "GetVolumeLevel", "GetMaxVolumeLevel", "SetMute", "GetMute",
		"EnableStereoPosition", "IsEnabledStereoPosition", "SetStereoPosition", "GetStereoPosition")
	cfgVT := table("Config", "SetConfiguration", "GetConfiguration")
	var nextID uint32 = 0x5100
	newObj := func(kind string) (*slObject, uint32) {
		nextID++
		o := &slObject{kind: kind, itfs: map[string]uint32{}, vol: 1, id: nextID}
		p := newItf(o, "OBJECT", objVT)
		switch kind {
		case "engine":
			newItf(o, "ENGINE", engineVT)
		case "player":
			newItf(o, "PLAY", playVT)
			bq := newItf(o, "BUFFERQUEUE", bqVT)
			o.itfs["ANDROIDSIMPLEBUFFERQUEUE"] = bq
			newItf(o, "VOLUME", volVT)
			newItf(o, "ANDROIDCONFIGURATION", cfgVT)
		}
		return o, p
	}
	reg("_slCreateEngine", func(m *Machine) {
		_, p := newObj("engine")
		m.w32(m.Arg(0), p)
		m.Ret(slSuccess)
	})
	reg("sl:Object.Realize", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.state = slStateRealized
		}
		m.Ret(slSuccess)
	})
	reg("sl:Object.Resume", func(m *Machine) { m.Ret(slSuccess) })
	reg("sl:Object.GetState", func(m *Machine) { m.w32(m.Arg(1), slStateRealized); m.Ret(slSuccess) })
	reg("sl:Object.GetInterface", func(m *Machine) {
		o := objs[m.Arg(0)]
		name := iids[m.Arg(1)]
		if o == nil || o.itfs[name] == 0 {
			m.Ret(slFeatureUnsupport)
			return
		}
		m.w32(m.Arg(2), o.itfs[name])
		m.Ret(slSuccess)
	})
	reg("sl:Object.RegisterCallback", func(m *Machine) { m.Ret(slSuccess) })
	reg("sl:Object.AbortAsyncOperation", func(m *Machine) { m.Ret(0) })
	reg("sl:Object.Destroy", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.playing = false
			m.mix().removePull(o.id)
		}
		m.Ret(0)
	})
	for _, n := range []string{"SetPriority", "GetPriority", "SetLossOfControlInterfaces"} {
		reg("sl:Object."+n, func(m *Machine) { m.Ret(slSuccess) })
	}
	reg("sl:Engine.CreateOutputMix", func(m *Machine) {
		_, p := newObj("mix")
		m.w32(m.Arg(1), p)
		m.Ret(slSuccess)
	})
	// CreateAudioPlayer(self, &player, dataSource, dataSink, n, ids, req):
	// the source is a buffer queue locator and a PCM format
	reg("sl:Engine.CreateAudioPlayer", func(m *Machine) {
		o, p := newObj("player")
		src := m.Arg(2)
		format := m.r32(src + 4)
		o.rate, o.channels, o.bits = 44100, 2, 16
		if format != 0 && m.r32(format) == 2 { // SL_DATAFORMAT_PCM
			o.channels = int(m.r32(format + 4))
			o.rate = int(m.r32(format+8) / 1000) // milliHertz
			o.bits = int(m.r32(format + 12))
		}
		m.Log("android: OpenSL player at %d Hz, %d channels, %d bits", o.rate, o.channels, o.bits)
		m.w32(m.Arg(1), p)
		x := m.mix()
		x.addPull(o.id, func(n int, buf []float32) { m.slRender(o, n, buf) })
		m.Ret(slSuccess)
	})
	for _, n := range []string{"CreateLEDDevice", "CreateVibraDevice", "CreateAudioRecorder", "CreateMidiPlayer", "CreateListener",
		"Create3DGroup", "CreateMetadataExtractor", "CreateExtensionObject", "QuerySupportedInterfaces", "QuerySupportedExtension"} {
		reg("sl:Engine."+n, func(m *Machine) { m.Ret(slFeatureUnsupport) })
	}
	reg("sl:Engine.QueryNumSupportedInterfaces", func(m *Machine) { m.w32(m.Arg(2), 0); m.Ret(slSuccess) })
	reg("sl:Engine.QueryNumSupportedExtensions", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(slSuccess) })
	reg("sl:Engine.IsExtensionSupported", func(m *Machine) { m.w32(m.Arg(2), 0); m.Ret(slSuccess) })
	reg("sl:Play.SetPlayState", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.playing = m.Arg(1) == 3 // SL_PLAYSTATE_PLAYING
		}
		m.Ret(slSuccess)
	})
	reg("sl:Play.GetPlayState", func(m *Machine) {
		st := uint32(2)
		if o := objs[m.Arg(0)]; o != nil && o.playing {
			st = 3
		}
		m.w32(m.Arg(1), st)
		m.Ret(slSuccess)
	})
	for _, n := range []string{"GetDuration", "GetPosition", "GetCallbackEventsMask", "GetMarkerPosition", "GetPositionUpdatePeriod"} {
		reg("sl:Play."+n, func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(slSuccess) })
	}
	for _, n := range []string{"RegisterCallback", "SetCallbackEventsMask", "SetMarkerPosition", "ClearMarkerPosition", "SetPositionUpdatePeriod"} {
		reg("sl:Play."+n, func(m *Machine) { m.Ret(slSuccess) })
	}
	reg("sl:BufferQueue.Enqueue", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.queue = append(o.queue, slBuf{m.Arg(1), m.Arg(2)})
		}
		m.Ret(slSuccess)
	})
	reg("sl:BufferQueue.Clear", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.queue, o.pos = nil, 0
		}
		m.Ret(slSuccess)
	})
	reg("sl:BufferQueue.GetState", func(m *Machine) {
		n := uint32(0)
		if o := objs[m.Arg(0)]; o != nil {
			n = uint32(len(o.queue))
		}
		m.w32(m.Arg(1), n)
		m.w32(m.Arg(1)+4, 0)
		m.Ret(slSuccess)
	})
	reg("sl:BufferQueue.RegisterCallback", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.cb, o.ctx = m.Arg(1), m.Arg(2)
		}
		m.Ret(slSuccess)
	})
	reg("sl:Volume.SetVolumeLevel", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.vol = float32(math.Pow(10, float64(int16(m.Arg(1)))/2000)) // millibels
		}
		m.Ret(slSuccess)
	})
	reg("sl:Volume.GetVolumeLevel", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(slSuccess) })
	reg("sl:Volume.GetMaxVolumeLevel", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(slSuccess) })
	for _, n := range []string{"SetMute", "GetMute", "EnableStereoPosition", "IsEnabledStereoPosition", "SetStereoPosition", "GetStereoPosition"} {
		reg("sl:Volume."+n, func(m *Machine) { m.Ret(slSuccess) })
	}
	reg("sl:Config.SetConfiguration", func(m *Machine) { m.Ret(slSuccess) })
	reg("sl:Config.GetConfiguration", func(m *Machine) { m.Ret(slSuccess) })
}

// slRender mixes n frames of a player's queued PCM into buf (stereo floats
// at AudioRate), calling the app's buffer queue callback as each buffer
// is used up.
func (m *Machine) slRender(o *slObject, n int, buf []float32) {
	if !o.playing {
		return
	}
	bps := o.bits / 8 * o.channels // bytes a frame
	if bps <= 0 || o.rate <= 0 {
		return
	}
	step := float64(o.rate) / AudioRate
	for i := 0; i < n; i++ {
		for len(o.queue) > 0 && o.pos+bps > int(o.queue[0].size) {
			done := o.queue[0]
			o.queue = o.queue[1:]
			o.pos = 0
			_ = done
			if o.cb != 0 {
				m.Call(o.cb, o.itfs["BUFFERQUEUE"], o.ctx) // it enqueues the next buffer
			}
			if len(o.queue) == 0 {
				return // starved: silence
			}
		}
		if len(o.queue) == 0 {
			if o.cb != 0 {
				m.Call(o.cb, o.itfs["BUFFERQUEUE"], o.ctx)
			}
			if len(o.queue) == 0 {
				return
			}
		}
		b := o.queue[0]
		a := b.addr + uint32(o.pos)
		var l, r float32
		if o.bits == 16 {
			l = float32(int16(m.r16(a))) / 32768
			r = l
			if o.channels > 1 {
				r = float32(int16(m.r16(a+2))) / 32768
			}
		} else {
			l = (float32(m.r8(a)) - 128) / 128
			r = l
			if o.channels > 1 {
				r = (float32(m.r8(a+1)) - 128) / 128
			}
		}
		buf[2*i] += l * o.vol
		buf[2*i+1] += r * o.vol
		o.frac += step
		for o.frac >= 1 {
			o.frac--
			o.pos += bps
		}
	}
}
