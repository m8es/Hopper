package ios

import "encoding/binary"

// OpenMAX AL for Android apps (LeapFrog's engine plays its videos through
// it): an engine, output mixes and media players fed MPEG-2 transport
// streams through an Android buffer queue. A player takes every buffer it
// is given. When the host can decode video (HostVideo), the player gathers
// the whole stream, then plays it: its frames go to LeapFrog's video
// texture (lfvideo.go) and its sound to the mixer, and at the end it tells
// the app the video has ended. Without a decoder it says so once the app
// marks the end of the stream (or after a few seconds of nothing new), so
// games go on past their videos.

type xaObject struct {
	kind  string
	itfs  map[string]uint32
	state uint32 // XA_PLAYSTATE_*
	// buffer queue: what the app has enqueued and not yet been told of
	bqCB, bqCtx uint32
	queue       []xaBuf
	eos         bool
	// play callback
	playCB, playCtx uint32
	mask            uint32
	ended           bool
	idle            int // frames playing with nothing to do
	played          int // frames playing
	// decoding (when the host can)
	ts       []byte // the stream gathered so far
	tried    bool   // the stream was handed to the decoder
	stream   VideoStream
	start    float64 // clock when the picture began, less time paused
	pausedAt float64 // clock when paused, 0 when not
	next     []byte  // the next frame and its time
	nextW    int
	nextH    int
	nextT    float64
	streamOK bool
	voice    uint32 // its sound's key in the mixer, 0 for none
}

// xaMaxStream caps a gathered stream (LeapFrog's videos are a few MB).
const xaMaxStream = 128 << 20

// reset forgets a player's stream, its decoding and its sound.
func (o *xaObject) reset(m *Machine) {
	if o.stream != nil {
		o.stream.Close()
	}
	if o.voice != 0 {
		delete(m.mix().voices, o.voice)
	}
	o.ts, o.tried, o.stream, o.next, o.streamOK, o.voice, o.pausedAt = nil, false, nil, nil, false, 0, 0
}

// xaVoices numbers the mixer voices of videos' sounds.
var xaVoices uint32 = 0xfa000000

type xaBuf struct{ ctx, data, size, items, nItems uint32 }

var xaIIDNames = []string{"ENGINE", "PLAY", "ANDROIDBUFFERQUEUESOURCE", "STREAMINFORMATION", "VOLUME", "OBJECT",
	"SEEK", "PREFETCHSTATUS", "OUTPUTMIX", "NULL", "VIDEOPOSTPROCESSING", "DYNAMICINTERFACEMANAGEMENT", "METADATAEXTRACTION",
	"PLAYBACKRATE", "SNAPSHOT", "CONFIGEXTENSION", "ANDROIDBUFFERQUEUE"}

const (
	xaPlayStopped   = 1
	xaPlayPaused    = 2
	xaPlayPlaying   = 3
	xaHeadAtEnd     = 1
	xaItemKeyEOS    = 1
	xaSuccess       = 0
	xaFeatureUnsupp = 12
)

func registerOpenMAXAL(m *Machine) {
	reg := m.Register
	objs := map[uint32]*xaObject{}
	iids := map[uint32]string{}
	for i, n := range xaIIDNames {
		id := m.malloc(16)
		binary.LittleEndian.PutUint32(m.bytes(id, 4), uint32(0x5a000000+i))
		ptr := m.malloc(4)
		m.w32(ptr, id)
		iids[id] = n
		p := ptr
		androidData["XA_IID_"+n] = func(m *Machine) uint32 { return p }
	}
	table := func(itf string, methods ...string) uint32 {
		t := m.malloc(uint32(len(methods)) * 4)
		for i, n := range methods {
			m.w32(t+uint32(i)*4, m.stubFor("xa:"+itf+"."+n))
		}
		return t
	}
	newItf := func(o *xaObject, name string, vt uint32) uint32 {
		p := m.malloc(4)
		m.w32(p, vt)
		o.itfs[name] = p
		objs[p] = o
		return p
	}
	objVT := table("Object", "Realize", "Resume", "GetState", "GetInterface", "RegisterCallback", "AbortAsyncOperation",
		"Destroy", "SetPriority", "GetPriority", "SetLossOfControlInterfaces")
	engineVT := table("Engine", "CreateCameraDevice", "CreateRadioDevice", "CreateLEDDevice", "CreateVibraDevice",
		"CreateMediaPlayer", "CreateMediaRecorder", "CreateOutputMix", "CreateMetadataExtractor", "CreateExtensionObject",
		"GetImplementationInfo", "QuerySupportedProfiles", "QueryNumSupportedInterfaces", "QuerySupportedInterfaces",
		"QueryNumSupportedExtensions", "QuerySupportedExtension", "IsExtensionSupported", "QueryLEDCapabilities",
		"QueryVibraCapabilities")
	playVT := table("Play", "SetPlayState", "GetPlayState", "GetDuration", "GetPosition", "RegisterCallback",
		"SetCallbackEventsMask", "GetCallbackEventsMask", "SetMarkerPosition", "ClearMarkerPosition", "GetMarkerPosition",
		"SetPositionUpdatePeriod", "GetPositionUpdatePeriod")
	bqVT := table("BQ", "RegisterCallback", "Clear", "Enqueue", "GetState", "SetCallbackEventsMask", "GetCallbackEventsMask")
	siVT := table("SI", "QueryMediaContainerInformation", "QueryStreamType", "QueryStreamInformation", "QueryStreamName",
		"RegisterStreamChangeCallback", "QueryActiveStreams", "SetActiveStream")
	volVT := table("Volume", "SetVolumeLevel", "GetVolumeLevel", "GetMaxVolumeLevel", "SetMute", "GetMute",
		"EnableStereoPosition", "IsEnabledStereoPosition", "SetStereoPosition", "GetStereoPosition")
	newObj := func(kind string) (*xaObject, uint32) {
		o := &xaObject{kind: kind, itfs: map[string]uint32{}, state: xaPlayStopped}
		p := newItf(o, "OBJECT", objVT)
		switch kind {
		case "engine":
			newItf(o, "ENGINE", engineVT)
		case "player":
			newItf(o, "PLAY", playVT)
			bq := newItf(o, "ANDROIDBUFFERQUEUESOURCE", bqVT)
			o.itfs["ANDROIDBUFFERQUEUE"] = bq
			newItf(o, "STREAMINFORMATION", siVT)
			newItf(o, "VOLUME", volVT)
		}
		return o, p
	}
	reg("_xaCreateEngine", func(m *Machine) {
		_, p := newObj("engine")
		m.w32(m.Arg(0), p)
		m.Ret(xaSuccess)
	})
	ok := func(m *Machine) { m.Ret(xaSuccess) }
	for _, n := range []string{"Realize", "Resume", "RegisterCallback", "AbortAsyncOperation", "SetPriority",
		"GetPriority", "SetLossOfControlInterfaces"} {
		reg("xa:Object."+n, ok)
	}
	reg("xa:Object.GetState", func(m *Machine) { m.w32(m.Arg(1), 2); m.Ret(xaSuccess) }) // REALIZED
	reg("xa:Object.GetInterface", func(m *Machine) {
		o := objs[m.Arg(0)]
		name := iids[m.Arg(1)]
		if o == nil || o.itfs[name] == 0 {
			m.Ret(xaFeatureUnsupp)
			return
		}
		m.w32(m.Arg(2), o.itfs[name])
		m.Ret(xaSuccess)
	})
	reg("xa:Object.Destroy", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			for _, p := range o.itfs {
				delete(objs, p)
			}
			m.xaPlayers = delete1(m.xaPlayers, o)
			o.reset(m)
		}
		m.Ret(0)
	})
	reg("xa:Engine.CreateOutputMix", func(m *Machine) {
		_, p := newObj("mix")
		m.w32(m.Arg(1), p)
		m.Ret(xaSuccess)
	})
	reg("xa:Engine.CreateMediaPlayer", func(m *Machine) {
		o, p := newObj("player")
		m.w32(m.Arg(1), p)
		m.xaPlayers = append(m.xaPlayers, o)
		m.Ret(xaSuccess)
	})
	for _, n := range []string{"CreateCameraDevice", "CreateRadioDevice", "CreateLEDDevice", "CreateVibraDevice",
		"CreateMediaRecorder", "CreateMetadataExtractor", "CreateExtensionObject", "GetImplementationInfo",
		"QuerySupportedProfiles", "QuerySupportedInterfaces", "QuerySupportedExtension", "QueryLEDCapabilities",
		"QueryVibraCapabilities"} {
		reg("xa:Engine."+n, func(m *Machine) { m.Ret(xaFeatureUnsupp) })
	}
	reg("xa:Engine.QueryNumSupportedInterfaces", func(m *Machine) { m.w32(m.Arg(2), 0); m.Ret(xaSuccess) })
	reg("xa:Engine.QueryNumSupportedExtensions", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(xaSuccess) })
	reg("xa:Engine.IsExtensionSupported", func(m *Machine) { m.w32(m.Arg(2), 0); m.Ret(xaSuccess) })
	reg("xa:Play.SetPlayState", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			was := o.state
			o.state = m.Arg(1)
			if o.state != xaPlayPlaying {
				o.idle = 0
			}
			if o.state == xaPlayStopped {
				o.played, o.ended = 0, false
				o.reset(m)
			}
			// a decoded video holds its place (and its sound) while paused
			if o.stream != nil && o.state == xaPlayPaused && was == xaPlayPlaying && o.pausedAt == 0 {
				o.pausedAt = m.clock()
				if v := m.mix().voices[o.voice]; v != nil {
					v.playing = false
				}
			}
			if o.stream != nil && o.state == xaPlayPlaying && o.pausedAt != 0 {
				o.start += m.clock() - o.pausedAt
				o.pausedAt = 0
				if v := m.mix().voices[o.voice]; v != nil {
					v.playing = true
				}
			}
		}
		m.Ret(xaSuccess)
	})
	reg("xa:Play.GetPlayState", func(m *Machine) {
		st := uint32(xaPlayStopped)
		if o := objs[m.Arg(0)]; o != nil {
			st = o.state
		}
		m.w32(m.Arg(1), st)
		m.Ret(xaSuccess)
	})
	reg("xa:Play.GetDuration", func(m *Machine) { m.w32(m.Arg(1), 0xffffffff); m.Ret(xaSuccess) }) // unknown
	reg("xa:Play.GetPosition", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(xaSuccess) })
	reg("xa:Play.RegisterCallback", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.playCB, o.playCtx = m.Arg(1), m.Arg(2)
		}
		m.Ret(xaSuccess)
	})
	reg("xa:Play.SetCallbackEventsMask", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.mask = m.Arg(1)
		}
		m.Ret(xaSuccess)
	})
	reg("xa:Play.GetCallbackEventsMask", func(m *Machine) {
		var v uint32
		if o := objs[m.Arg(0)]; o != nil {
			v = o.mask
		}
		m.w32(m.Arg(1), v)
		m.Ret(xaSuccess)
	})
	for _, n := range []string{"SetMarkerPosition", "ClearMarkerPosition", "SetPositionUpdatePeriod"} {
		reg("xa:Play."+n, ok)
	}
	for _, n := range []string{"GetMarkerPosition", "GetPositionUpdatePeriod"} {
		reg("xa:Play."+n, func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(xaSuccess) })
	}
	reg("xa:BQ.RegisterCallback", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.bqCB, o.bqCtx = m.Arg(1), m.Arg(2)
		}
		m.Ret(xaSuccess)
	})
	reg("xa:BQ.Clear", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			o.queue, o.eos, o.ended, o.played = nil, false, false, 0
			o.reset(m)
		}
		m.Ret(xaSuccess)
	})
	reg("xa:BQ.Enqueue", func(m *Machine) {
		if o := objs[m.Arg(0)]; o != nil {
			b := xaBuf{ctx: m.Arg(1), data: m.Arg(2), size: m.Arg(3), items: m.Arg(4), nItems: m.Arg(5)}
			if b.nItems >= 8 && b.items != 0 && m.r32(b.items) == xaItemKeyEOS {
				o.eos = true
			}
			o.queue = append(o.queue, b)
		}
		m.Ret(xaSuccess)
	})
	reg("xa:BQ.GetState", func(m *Machine) {
		var n uint32
		if o := objs[m.Arg(0)]; o != nil {
			n = uint32(len(o.queue))
		}
		m.w32(m.Arg(1), n)   // count
		m.w32(m.Arg(1)+4, 0) // index
		m.Ret(xaSuccess)
	})
	reg("xa:BQ.SetCallbackEventsMask", ok)
	reg("xa:BQ.GetCallbackEventsMask", func(m *Machine) { m.w32(m.Arg(1), 1); m.Ret(xaSuccess) })
	reg("xa:SI.QueryMediaContainerInformation", func(m *Machine) {
		// container type MPEG_TS (0x0b), no duration known, two streams
		if p := m.Arg(1); p != 0 {
			m.w32(p, 0x0b)
			m.w32(p+4, 0xffffffff)
			m.w32(p+8, 2)
		}
		m.Ret(xaSuccess)
	})
	for _, n := range []string{"QueryStreamType", "QueryStreamInformation", "QueryStreamName", "QueryActiveStreams"} {
		reg("xa:SI."+n, func(m *Machine) { m.Ret(xaFeatureUnsupp) })
	}
	reg("xa:SI.RegisterStreamChangeCallback", ok)
	reg("xa:SI.SetActiveStream", ok)
	reg("xa:Volume.GetVolumeLevel", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(xaSuccess) })
	reg("xa:Volume.GetMaxVolumeLevel", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(xaSuccess) })
	reg("xa:Volume.GetMute", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(xaSuccess) })
	for _, n := range []string{"SetVolumeLevel", "SetMute", "EnableStereoPosition", "SetStereoPosition"} {
		reg("xa:Volume."+n, ok)
	}
	for _, n := range []string{"IsEnabledStereoPosition", "GetStereoPosition"} {
		reg("xa:Volume."+n, func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(xaSuccess) })
	}
}

func delete1(s []*xaObject, o *xaObject) []*xaObject {
	for i, x := range s {
		if x == o {
			return append(s[:i], s[i+1:]...)
		}
	}
	return s
}

// xaPump runs once a frame: playing players hand their buffers back to the
// app (it refills them) and, at the end of the stream, say so.
func (m *Machine) xaPump() {
	for _, o := range append([]*xaObject(nil), m.xaPlayers...) {
		if o.state != xaPlayPlaying || o.ended {
			continue
		}
		if o.stream != nil {
			m.xaShow(o)
			continue
		}
		gather := HostVideo != nil && !o.tried
		got := 0
		// When decoding, the whole stream is gathered at once: buffers
		// the app refills from their callbacks are taken again at once
		for range 4096 {
			q := o.queue
			o.queue = nil
			for _, b := range q {
				if gather && b.data != 0 && b.size > 0 && len(o.ts)+int(b.size) <= xaMaxStream {
					o.ts = append(o.ts, m.bytes(b.data, b.size)...)
				}
				if o.bqCB != 0 && m.Halt == "" {
					m.Call(o.bqCB, o.itfs["ANDROIDBUFFERQUEUESOURCE"], o.bqCtx, b.ctx, b.data, b.size, b.size, 0, 0)
				}
			}
			got += len(q)
			if !gather || len(q) == 0 || o.eos || m.Halt != "" {
				break
			}
		}
		if got == 0 {
			o.idle++
		} else {
			o.idle = 0
		}
		o.played++
		if gather && (o.eos || o.idle > 60) {
			// the whole stream is here (or nothing more is coming): play it
			o.tried = true
			if m.xaOpen(o) {
				m.xaShow(o)
				continue
			}
		}
		// Without pictures a video is ended soon: at the end of its
		// stream, after a second with nothing new, or after two seconds
		// of play whatever the app still sends
		if o.eos || o.idle > 60 || (!gather && o.played > 120) {
			m.xaEnd(o)
		}
	}
}

// xaOpen starts decoding a gathered stream, and its sound.
func (m *Machine) xaOpen(o *xaObject) bool {
	ts := o.ts
	o.ts = nil
	if len(ts) == 0 {
		return false
	}
	if o.stream = HostVideo(ts, ".ts"); o.stream == nil {
		return false
	}
	o.next, o.nextW, o.nextH, o.nextT, o.streamOK = o.stream.Next()
	if !o.streamOK {
		o.stream.Close()
		o.stream = nil
		return false
	}
	o.start, o.pausedAt = m.clock(), 0
	if HostDecoder != nil {
		if snd := hostSound(ts, "video.ts"); snd != nil {
			xaVoices++
			o.voice = xaVoices
			m.mix().voices[o.voice] = &mixVoice{snd: snd, vol: 1, playing: true}
		}
	}
	return true
}

// xaShow moves a decoded video's picture to the current time, and ends
// the video after its last frame.
func (m *Machine) xaShow(o *xaObject) {
	t := m.clock() - o.start
	var show []byte
	var w, h int
	for o.streamOK && o.next != nil && o.nextT <= t {
		show, w, h = o.next, o.nextW, o.nextH
		o.next, o.nextW, o.nextH, o.nextT, o.streamOK = o.stream.Next()
	}
	if show != nil && w > 0 && h > 0 && len(show) >= w*h*4 {
		m.lfVideoFrame(show[:w*h*4], w, h)
	}
	if !o.streamOK || o.next == nil {
		o.reset(m)
		o.tried = true // not again until the app starts the stream over
		m.xaEnd(o)
	}
}

// xaEnd tells the app its video has ended.
func (m *Machine) xaEnd(o *xaObject) {
	// at the end of its content a player pauses itself (OpenMAX AL
	// 1.0.1, 8.32): LeapFrog's IsVideoPlaying asks for PLAYING
	o.ended = true
	o.state = xaPlayPaused
	if o.playCB != 0 && m.Halt == "" {
		m.Call(o.playCB, o.itfs["PLAY"], o.playCtx, xaHeadAtEnd)
	}
}
