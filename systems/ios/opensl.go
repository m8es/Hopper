package ios

import (
	"encoding/binary"
	"math"
	"strings"
	"sync"

	"leapemu/core/vorbis"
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
	ctx2     uint32 // the play callback's context
	vol      float32
	id       uint32
	// a player of a file (an Android file descriptor or URI source),
	// decoded in the background: what Android's own decoders do
	file     *slFile
	frame    float64 // the play head, in the file's frames
	loop     bool
	mask     uint32 // play events asked for
	period   uint32 // HEADATNEWPOS every this many milliseconds
	lastPos  uint32
	events   []uint32 // play events to tell the app (slPump)
	mb       int16    // the volume level set, in millibels
	bufsDone uint32   // buffers played (BufferQueue.GetState's playIndex)
	dry      bool     // the queue ran out (HEADATEND said) and nothing was enqueued since
	// a recorder
	recState uint32
	ended    bool
	paused   bool // SL_PLAYSTATE_PAUSED (not playing, not stopped)
	pfCB     uint32
	pfCtx    uint32
	pfSent   bool
}

// slFile is a sound file a player plays, being decoded.
type slFile struct {
	mu    sync.Mutex
	snd   *vorbis.Sound
	ready bool
	err   error
}

func (f *slFile) sound() *vorbis.Sound {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.ready {
		return nil
	}
	return f.snd
}

// failed reports a file that could not be decoded (it plays as silence
// of no length).
func (f *slFile) failed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ready && f.snd == nil
}

// decodeSLFile starts decoding a player's file. Ogg Vorbis is what most
// apps play this way; other formats (First Playable's .m4a: AAC) go to the
// host's decoder when there is one; what neither decodes plays as silence
// of no length.
func decodeSLFile(data []byte) *slFile {
	f := &slFile{}
	b := append([]byte(nil), data...)
	go func() {
		s, err := vorbis.Decode(b)
		if err != nil && HostDecoder != nil {
			if pcm, ch, rate := HostDecoder(b, sniffExt(b)); len(pcm) > 0 && ch > 0 && rate > 0 {
				s, err = &vorbis.Sound{Rate: int(rate + 0.5), Channels: ch, Samples: pcm}, nil
			}
		}
		f.mu.Lock()
		f.snd, f.err, f.ready = s, err, true
		f.mu.Unlock()
	}()
	return f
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
	anyVT := table("Any", "M0", "M1", "M2", "M3", "M4", "M5", "M6", "M7", "M8", "M9", "M10", "M11", "M12", "M13", "M14", "M15")
	for i := 0; i < 16; i++ {
		reg("sl:Any.M"+itoa32(uint32(i)), func(m *Machine) { m.Ret(slSuccess) })
	}
	seekVT := table("Seek", "SetPosition", "SetLoop", "GetLoop")
	pfVT := table("Prefetch", "GetPrefetchStatus", "GetFillLevel", "RegisterCallback", "SetCallbackEventsMask",
		"GetCallbackEventsMask", "SetFillUpdatePeriod", "GetFillUpdatePeriod")
	recVT := table("Record", "SetRecordState", "GetRecordState", "SetDurationLimit", "GetPosition", "RegisterCallback",
		"SetCallbackEventsMask", "GetCallbackEventsMask", "SetMarkerPosition", "ClearMarkerPosition", "GetMarkerPosition",
		"SetPositionUpdatePeriod", "GetPositionUpdatePeriod")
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
			newItf(o, "SEEK", seekVT)
			newItf(o, "PREFETCHSTATUS", pfVT)
		case "recorder":
			// a microphone that hears nothing: buffers are taken and
			// never filled
			newItf(o, "RECORD", recVT)
			bq := newItf(o, "BUFFERQUEUE", bqVT)
			o.itfs["ANDROIDSIMPLEBUFFERQUEUE"] = bq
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
		if o != nil && o.itfs[name] == 0 && o.kind != "engine" && name != "" && name != "NULL" {
			// an interface Hopper does not keep (effects, playback rate,
			// metadata...): one whose every method succeeds and changes
			// nothing
			newItf(o, name, anyVT)
		}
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
			for i, x := range m.slPlayers {
				if x == o {
					m.slPlayers = append(m.slPlayers[:i], m.slPlayers[i+1:]...)
					break
				}
			}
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
		if loc := m.r32(src); loc != 0 {
			switch m.r32(loc) {
			case 0x800007BC: // SL_DATALOCATOR_ANDROIDFD: fd, offset, length
				fd := int32(m.r32(loc + 4))
				off := int64(m.r32(loc+8)) | int64(m.r32(loc+12))<<32
				n := int64(m.r32(loc+16)) | int64(m.r32(loc+20))<<32
				if f := m.files[uint32(fd-2)]; fd >= 2 && f != nil {
					d := f.data
					if off >= 0 && off <= int64(len(d)) {
						d = d[off:]
					}
					if n >= 0 && n < int64(len(d)) { // -1: to the end
						d = d[:n]
					}
					o.file = decodeSLFile(d)
				}
			case 1: // SL_DATALOCATOR_URI
				uri := strings.TrimPrefix(m.cstring(m.r32(loc+4)), "file://")
				if b, ok := m.androidFile(uri); ok {
					o.file = decodeSLFile(b)
				}
			}
		}
		if o.file != nil {
			m.Log("android: OpenSL file player")
		} else if format != 0 && m.r32(format) == 2 { // SL_DATAFORMAT_PCM
			o.channels = int(m.r32(format + 4))
			o.rate = int(m.r32(format+8) / 1000) // milliHertz
			o.bits = int(m.r32(format + 12))
		}
		if o.file == nil {
			m.Log("android: OpenSL player at %d Hz, %d channels, %d bits", o.rate, o.channels, o.bits)
		}
		m.w32(m.Arg(1), p)
		m.slPlayers = append(m.slPlayers, o)
		x := m.mix()
		x.addPull(o.id, func(n int, buf []float32) { m.slRender(o, n, buf) })
		m.Ret(slSuccess)
	})
	reg("sl:Engine.CreateAudioRecorder", func(m *Machine) {
		_, p := newObj("recorder")
		m.w32(m.Arg(1), p)
		m.Log("android: OpenSL recorder (silent)")
		m.Ret(slSuccess)
	})
	reg("sl:Record.SetRecordState", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.recState = m.Arg(1)
		}
		m.Ret(slSuccess)
	})
	reg("sl:Record.GetRecordState", func(m *Machine) {
		st := uint32(1) // SL_RECORDSTATE_STOPPED
		if o := objs[m.Arg(0)]; o != nil && o.recState != 0 {
			st = o.recState
		}
		m.w32(m.Arg(1), st)
		m.Ret(slSuccess)
	})
	reg("sl:Record.GetPosition", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(slSuccess) })
	reg("sl:Record.GetMarkerPosition", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(slSuccess) })
	reg("sl:Record.GetCallbackEventsMask", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(slSuccess) })
	reg("sl:Record.GetPositionUpdatePeriod", func(m *Machine) { m.w32(m.Arg(1), 1000); m.Ret(slSuccess) })
	for _, n := range []string{"SetDurationLimit", "RegisterCallback", "SetCallbackEventsMask", "SetMarkerPosition",
		"ClearMarkerPosition", "SetPositionUpdatePeriod"} {
		reg("sl:Record."+n, func(m *Machine) { m.Ret(slSuccess) })
	}
	for _, n := range []string{"CreateLEDDevice", "CreateVibraDevice", "CreateMidiPlayer", "CreateListener",
		"Create3DGroup", "CreateMetadataExtractor", "CreateExtensionObject", "QuerySupportedInterfaces", "QuerySupportedExtension"} {
		reg("sl:Engine."+n, func(m *Machine) { m.Ret(slFeatureUnsupport) })
	}
	reg("sl:Engine.QueryNumSupportedInterfaces", func(m *Machine) { m.w32(m.Arg(2), 0); m.Ret(slSuccess) })
	reg("sl:Engine.QueryNumSupportedExtensions", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(slSuccess) })
	reg("sl:Engine.IsExtensionSupported", func(m *Machine) { m.w32(m.Arg(2), 0); m.Ret(slSuccess) })
	reg("sl:Play.SetPlayState", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			st := m.Arg(1)
			o.playing = st == 3 // SL_PLAYSTATE_PLAYING
			o.paused = st == 2
			if st == 1 { // STOPPED: back to the start
				o.frame, o.lastPos, o.ended = 0, 0, false
			}
			if o.playing && o.ended { // played again from the end
				o.frame, o.lastPos, o.ended = 0, 0, false
			}
		}
		m.Ret(slSuccess)
	})
	reg("sl:Play.GetPlayState", func(m *Machine) {
		st := uint32(1)
		if o := objs[m.Arg(0)]; o != nil {
			switch {
			case o.playing:
				st = 3
			case o.paused || o.file == nil:
				st = 2
			}
		}
		m.w32(m.Arg(1), st)
		m.Ret(slSuccess)
	})
	reg("sl:Play.GetDuration", func(m *Machine) {
		d := uint32(0xffffffff) // SL_TIME_UNKNOWN
		if o := objs[m.Arg(0)]; o != nil && o.file != nil {
			if s := o.file.sound(); s != nil && s.Rate > 0 {
				d = uint32(int64(s.Frames()) * 1000 / int64(s.Rate))
			}
		}
		m.w32(m.Arg(1), d)
		m.Ret(slSuccess)
	})
	reg("sl:Play.GetPosition", func(m *Machine) {
		var v uint32
		if o := objs[m.Arg(0)]; o != nil {
			v = o.posMs()
		}
		m.w32(m.Arg(1), v)
		m.Ret(slSuccess)
	})
	reg("sl:Play.RegisterCallback", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.playCB, o.ctx2 = m.Arg(1), m.Arg(2)
		}
		m.Ret(slSuccess)
	})
	reg("sl:Play.SetCallbackEventsMask", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.mask = m.Arg(1)
		}
		m.Ret(slSuccess)
	})
	reg("sl:Play.GetCallbackEventsMask", func(m *Machine) {
		var v uint32
		if o := objs[m.Arg(0)]; o != nil {
			v = o.mask
		}
		m.w32(m.Arg(1), v)
		m.Ret(slSuccess)
	})
	reg("sl:Play.SetPositionUpdatePeriod", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.period = m.Arg(1)
		}
		m.Ret(slSuccess)
	})
	reg("sl:Play.GetPositionUpdatePeriod", func(m *Machine) {
		var v uint32
		if o := objs[m.Arg(0)]; o != nil {
			v = o.period
		}
		m.w32(m.Arg(1), v)
		m.Ret(slSuccess)
	})
	reg("sl:Play.GetMarkerPosition", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(slSuccess) })
	for _, n := range []string{"SetMarkerPosition", "ClearMarkerPosition"} {
		reg("sl:Play."+n, func(m *Machine) { m.Ret(slSuccess) })
	}
	reg("sl:Seek.SetPosition", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil && o.file != nil {
			ms := m.Arg(1)
			rate := 44100
			if s := o.file.sound(); s != nil {
				rate = s.Rate
			}
			o.frame = float64(ms) * float64(rate) / 1000
			o.lastPos, o.ended = ms, false
		}
		m.Ret(slSuccess)
	})
	reg("sl:Seek.SetLoop", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.loop = m.Arg(1) != 0
		}
		m.Ret(slSuccess)
	})
	reg("sl:Seek.GetLoop", func(m *Machine) {
		var v uint32
		if o := objs[m.Arg(0)]; o != nil && o.loop {
			v = 1
		}
		m.w32(m.Arg(1), v)
		m.w32(m.Arg(2), 0)
		m.w32(m.Arg(3), 0xffffffff)
		m.Ret(slSuccess)
	})
	reg("sl:Prefetch.GetPrefetchStatus", func(m *Machine) { m.w32(m.Arg(1), 2); m.Ret(slSuccess) }) // SUFFICIENTDATA
	reg("sl:Prefetch.GetFillLevel", func(m *Machine) { m.w32(m.Arg(1), 1000); m.Ret(slSuccess) })
	reg("sl:Prefetch.RegisterCallback", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.pfCB, o.pfCtx = m.Arg(1), m.Arg(2)
		}
		m.Ret(slSuccess)
	})
	reg("sl:Prefetch.GetCallbackEventsMask", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(slSuccess) })
	reg("sl:Prefetch.GetFillUpdatePeriod", func(m *Machine) { m.w32(m.Arg(1), 100); m.Ret(slSuccess) })
	for _, n := range []string{"SetCallbackEventsMask", "SetFillUpdatePeriod"} {
		reg("sl:Prefetch."+n, func(m *Machine) { m.Ret(slSuccess) })
	}
	reg("sl:BufferQueue.Enqueue", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.queue = append(o.queue, slBuf{m.Arg(1), m.Arg(2)})
			o.dry = false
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
		n, done := uint32(0), uint32(0)
		if o := objs[m.Arg(0)]; o != nil {
			n, done = uint32(len(o.queue)), o.bufsDone
		}
		m.w32(m.Arg(1), n)
		m.w32(m.Arg(1)+4, done) // playIndex: the buffers played so far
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
			o.mb = int16(m.Arg(1))
			o.vol = float32(math.Pow(10, float64(o.mb)/2000)) // millibels
		}
		m.Ret(slSuccess)
	})
	// SLmillibel and SLpermille are 16 bits: writing a word overwrote
	// what is next to them (VTech's newer InnoTab layer keeps the level
	// beside its stack guard)
	reg("sl:Volume.GetVolumeLevel", func(m *Machine) {
		mb := int16(0)
		if o := objs[m.Arg(0)]; o != nil {
			mb = o.mb
		}
		m.w16(m.Arg(1), uint16(mb))
		m.Ret(slSuccess)
	})
	reg("sl:Volume.GetMaxVolumeLevel", func(m *Machine) { m.w16(m.Arg(1), 0); m.Ret(slSuccess) })
	reg("sl:Volume.GetStereoPosition", func(m *Machine) { m.w16(m.Arg(1), 0); m.Ret(slSuccess) })
	reg("sl:Volume.GetMute", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(slSuccess) })
	reg("sl:Volume.IsEnabledStereoPosition", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(slSuccess) })
	for _, n := range []string{"SetMute", "EnableStereoPosition", "SetStereoPosition"} {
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
	if o.file != nil {
		o.renderFile(n, buf)
		return
	}
	bps := o.bits / 8 * o.channels // bytes a frame
	if bps <= 0 || o.rate <= 0 {
		return
	}
	step := float64(o.rate) / AudioRate
	for i := 0; i < n; i++ {
		for len(o.queue) > 0 && o.pos+bps > int(o.queue[0].size) {
			o.queue = o.queue[1:]
			o.pos = 0
			o.bufsDone++
			if o.cb != 0 {
				m.Call(o.cb, o.itfs["BUFFERQUEUE"], o.ctx) // it enqueues the next buffer
			}
			if len(o.queue) == 0 {
				// starved: silence. The play head is at the end of what
				// was queued (VTech's InnoTab layer waits for this to end
				// its sound streams)
				if !o.dry {
					o.dry = true
					if o.mask&1 != 0 { // SL_PLAYEVENT_HEADATEND
						o.events = append(o.events, 1)
					}
				}
				return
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

// posMs is a player's play head in milliseconds.
func (o *slObject) posMs() uint32 {
	if o.file == nil {
		return 0
	}
	s := o.file.sound()
	if s == nil || s.Rate == 0 {
		return 0
	}
	return uint32(o.frame * 1000 / float64(s.Rate))
}

// renderFile mixes n frames of a file player's sound into buf.
func (o *slObject) renderFile(n int, buf []float32) {
	s := o.file.sound()
	if s == nil {
		if o.file.failed() {
			o.finish()
		}
		return // still decoding: the head waits
	}
	frames := s.Frames()
	if frames == 0 || s.Channels == 0 {
		o.finish()
		return
	}
	step := float64(s.Rate) / AudioRate
	ch := s.Channels
	for i := 0; i < n; i++ {
		f := int(o.frame)
		if f >= frames {
			if o.loop {
				o.frame -= float64(frames)
				f = int(o.frame)
			} else {
				o.finish()
				return
			}
		}
		l := s.Samples[f*ch]
		r := l
		if ch > 1 {
			r = s.Samples[f*ch+1]
		}
		buf[2*i] += l * o.vol
		buf[2*i+1] += r * o.vol
		o.frame += step
	}
	if o.period > 0 && o.mask&0x10 != 0 { // SL_PLAYEVENT_HEADATNEWPOS
		if p := o.posMs(); p >= o.lastPos+o.period {
			o.lastPos = p - p%o.period
			o.events = append(o.events, 0x10)
		}
	}
}

// finish ends a file player's play at the end of its sound: it pauses
// there (OpenSL ES 1.0.1) and says so.
func (o *slObject) finish() {
	o.playing, o.paused, o.ended = false, true, true
	if o.mask&1 != 0 { // SL_PLAYEVENT_HEADATEND
		o.events = append(o.events, 1)
	}
}

// slPump tells the apps' players' callbacks what happened while sound was
// made: a player's end, its play head moving.
func (m *Machine) slPump() {
	for _, o := range append([]*slObject(nil), m.slPlayers...) {
		if o.pfCB != 0 && !o.pfSent && o.file != nil && o.file.sound() != nil && m.Halt == "" {
			o.pfSent = true
			// SL_PREFETCHEVENT_STATUSCHANGE | FILLLEVELCHANGE
			m.Call(o.pfCB, o.itfs["PREFETCHSTATUS"], o.pfCtx, 3)
		}
		ev := o.events
		o.events = nil
		for _, e := range ev {
			if o.playCB != 0 && m.Halt == "" {
				m.Call(o.playCB, o.itfs["PLAY"], o.ctx2, e)
			}
		}
	}
}

// sniffExt names a sound file's format from its first bytes, for the
// host's decoder ("" when unknown).
func sniffExt(b []byte) string {
	switch {
	case len(b) >= 12 && string(b[4:8]) == "ftyp":
		return ".m4a"
	case len(b) >= 3 && string(b[:3]) == "ID3", len(b) >= 2 && b[0] == 0xff && b[1]&0xe0 == 0xe0:
		return ".mp3"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WAVE":
		return ".wav"
	case len(b) >= 4 && string(b[:4]) == "OggS":
		return ".ogg"
	}
	return ""
}
