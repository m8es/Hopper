package ios

import (
	"bytes"
	"encoding/binary"
	"math"
)

// AVAudioPlayer: a sound plays for as long as its file lasts, then tells
// its delegate it finished, so apps that wait for narration or music to
// end carry on; sounds Hopper can decode (mixer.go) are heard. NSMapTable and
// +[NSBundle bundleForClass:] live here too.

type audioPlayer struct {
	url, delegate uint32
	path          string // the file, for the mixer
	snd           *sound // decoded data (initWithData:)
	duration      float64
	playing       bool
	started       float64 // clock when play began
	offset        float64 // position when play began
	loops         int32
	volume, pan   float32
	gen           int // invalidates scheduled finishes
}

func init() { extraRegistrations = append(extraRegistrations, registerAudio) }

// soundDuration reads a sound file's length in seconds from its header.
func soundDuration(b []byte) float64 {
	switch {
	case len(b) > 12 && string(b[:4]) == "caff":
		var rate float64
		var fpp, bpp uint32
		var frames int64 = -1
		var dataSize int64 = -1
		for p := 8; p+12 <= len(b); {
			typ := string(b[p : p+4])
			size := int64(binary.BigEndian.Uint64(b[p+4:]))
			body := p + 12
			switch typ {
			case "desc":
				if body+32 <= len(b) {
					rate = math.Float64frombits(binary.BigEndian.Uint64(b[body:]))
					bpp = binary.BigEndian.Uint32(b[body+12:])
					fpp = binary.BigEndian.Uint32(b[body+16:])
				}
			case "pakt":
				if body+16 <= len(b) {
					frames = int64(binary.BigEndian.Uint64(b[body+8:]))
				}
			case "data":
				dataSize = size - 4
				if size < 0 {
					dataSize = int64(len(b) - body - 4)
				}
			}
			if size < 0 || body+int(size) > len(b) || typ == "data" {
				if typ == "data" {
					break
				}
				break
			}
			p = body + int(size)
		}
		if rate <= 0 {
			return 1
		}
		if frames > 0 {
			return float64(frames) / rate
		}
		if bpp > 0 && fpp > 0 && dataSize > 0 {
			return float64(dataSize) / float64(bpp) * float64(fpp) / rate
		}
	case len(b) > 44 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WAVE":
		var byteRate uint32
		for p := 12; p+8 <= len(b); {
			id := string(b[p : p+4])
			size := int(binary.LittleEndian.Uint32(b[p+4:]))
			if id == "fmt " && p+16 <= len(b) {
				byteRate = binary.LittleEndian.Uint32(b[p+16:])
			}
			if id == "data" && byteRate > 0 {
				return float64(size) / float64(byteRate)
			}
			p += 8 + size + size&1
		}
	case len(b) > 12 && string(b[4:8]) == "ftyp":
		if i := bytes.Index(b, []byte("mvhd")); i > 0 && i+24 < len(b) {
			v := b[i+4]
			if v == 1 && i+36 < len(b) {
				ts := binary.BigEndian.Uint32(b[i+24:])
				d := binary.BigEndian.Uint64(b[i+28:])
				if ts > 0 {
					return float64(d) / float64(ts)
				}
			}
			ts := binary.BigEndian.Uint32(b[i+16:])
			d := binary.BigEndian.Uint32(b[i+20:])
			if ts > 0 {
				return float64(d) / float64(ts)
			}
		}
	default:
		// MP3: estimate from the first frame's bit rate
		p := 0
		if len(b) > 10 && string(b[:3]) == "ID3" {
			p = 10 + int(b[6]&0x7f)<<21 | int(b[7]&0x7f)<<14 | int(b[8]&0x7f)<<7 | int(b[9]&0x7f)
		}
		for ; p+4 < len(b) && p < 1<<16; p++ {
			if b[p] == 0xff && b[p+1]&0xe0 == 0xe0 {
				rates := [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
				br := rates[b[p+2]>>4]
				if br > 0 {
					return float64(len(b)-p) * 8 / float64(br*1000)
				}
			}
		}
	}
	return 1
}

func registerAudio(m *Machine) {
	o := m.objc
	auto := o.autorelease
	ap := o.defineHost("AVAudioPlayer", "NSObject", 4)
	st := func(self uint32) *audioPlayer {
		if p, ok := o.state[self].(*audioPlayer); ok {
			return p
		}
		p := &audioPlayer{volume: 1, duration: 1}
		o.state[self] = p
		return p
	}
	position := func(m *Machine, p *audioPlayer) float64 {
		if !p.playing {
			return p.offset
		}
		t := p.offset + m.clock() - p.started
		if p.loops < 0 && p.duration > 0 {
			return math.Mod(t, p.duration)
		}
		return min(t, p.duration)
	}
	ap.inst["initWithContentsOfURL:error:"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		p.url = o.retain(m.Arg(2))
		pathObj, _ := o.msgSend(m.Arg(2), "path")
		b, err := m.readGuestFile(o.str(pathObj))
		if err != nil {
			if e := m.Arg(3); e != 0 {
				m.w32(e, 0)
			}
			o.release(self)
			m.Ret(0)
			return
		}
		p.duration = soundDuration(b)
		p.path = o.str(pathObj)
		m.Ret(self)
	}
	ap.inst["initWithData:error:"] = func(m *Machine, self, sel uint32) {
		b := o.dataBytes(m.Arg(2))
		st(self).duration = soundDuration(b)
		st(self).snd = decodeSound(b)
		m.Ret(self)
	}
	// the player's voice in the mixer follows its state
	voice := func(m *Machine, self uint32, p *audioPlayer) *mixVoice {
		x := m.mix()
		v := x.voices[self]
		if v == nil {
			snd := p.snd
			if snd == nil && p.path != "" {
				snd = m.soundFor(p.path)
			}
			if snd == nil {
				return nil
			}
			v = &mixVoice{snd: snd}
			x.voices[self] = v
		}
		v.vol, v.pan, v.loops = p.volume, p.pan, int(p.loops)
		return v
	}
	ap.inst["url"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).url) }
	ap.inst["setDelegate:"] = func(m *Machine, self, sel uint32) { st(self).delegate = m.Arg(2) }
	ap.inst["delegate"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).delegate) }
	ap.inst["prepareToPlay"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	ap.inst["play"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		if p.playing {
			m.Ret(1)
			return
		}
		p.playing, p.started = true, m.clock()
		p.gen++
		if v := voice(m, self, p); v != nil {
			v.pos = p.offset * v.snd.rate
			v.playing = true
		}
		if p.loops >= 0 && p.delegate != 0 {
			left := p.duration*float64(p.loops+1) - p.offset
			gen := p.gen
			o.retain(self)
			m.audioEnds = append(m.audioEnds, audioEnd{at: m.clock() + max(left, 0.01), player: self, gen: gen})
		}
		m.Ret(1)
	}
	ap.inst["playAtTime:"] = ap.inst["play"]
	silence := func(m *Machine, self uint32) {
		if v := m.mix().voices[self]; v != nil {
			v.playing = false
		}
	}
	ap.inst["pause"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		p.offset = position(m, p)
		p.playing = false
		p.gen++
		silence(m, self)
	}
	ap.inst["stop"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		p.playing = false
		p.gen++
		silence(m, self)
	}
	ap.inst["isPlaying"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(st(self).playing)) }
	ap.inst["playing"] = ap.inst["isPlaying"]
	ap.inst["duration"] = func(m *Machine, self, sel uint32) { m.RetD(st(self).duration) }
	ap.inst["currentTime"] = func(m *Machine, self, sel uint32) { m.RetD(position(m, st(self))) }
	ap.inst["setCurrentTime:"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		p.offset = m.ArgD(2)
		if p.playing {
			p.playing = false
			o.msgSend(self, "play")
		}
	}
	ap.inst["deviceCurrentTime"] = func(m *Machine, self, sel uint32) { m.RetD(m.clock()) }
	ap.inst["numberOfLoops"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(st(self).loops)) }
	ap.inst["setNumberOfLoops:"] = func(m *Machine, self, sel uint32) { st(self).loops = int32(m.Arg(2)) }
	ap.inst["volume"] = func(m *Machine, self, sel uint32) { m.RetF(st(self).volume) }
	ap.inst["setVolume:"] = func(m *Machine, self, sel uint32) {
		st(self).volume = m.ArgF(2)
		if v := m.mix().voices[self]; v != nil {
			v.vol = m.ArgF(2)
		}
	}
	ap.inst["pan"] = func(m *Machine, self, sel uint32) { m.RetF(st(self).pan) }
	ap.inst["setPan:"] = func(m *Machine, self, sel uint32) {
		st(self).pan = m.ArgF(2)
		if v := m.mix().voices[self]; v != nil {
			v.pan = m.ArgF(2)
		}
	}
	for _, s := range []string{"setMeteringEnabled:", "updateMeters", "setEnableRate:", "setRate:"} {
		ap.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	ap.inst["averagePowerForChannel:"] = func(m *Machine, self, sel uint32) { m.RetF(-160) }
	ap.inst["peakPowerForChannel:"] = ap.inst["averagePowerForChannel:"]
	ap.inst["numberOfChannels"] = func(m *Machine, self, sel uint32) { m.Ret(2) }
	ap.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if p, ok := o.state[self].(*audioPlayer); ok {
			p.gen++
			o.release(p.url)
		}
		delete(m.mix().voices, self)
		delete(o.state, self)
		m.free(self)
	}
	m.finishAudio = func() {
		if len(m.audioEnds) == 0 {
			return
		}
		now := m.clock()
		var due []audioEnd
		keep := m.audioEnds[:0]
		for _, e := range m.audioEnds {
			if e.at <= now {
				due = append(due, e)
			} else {
				keep = append(keep, e)
			}
		}
		m.audioEnds = keep
		for _, e := range due {
			p, ok := o.state[e.player].(*audioPlayer)
			if ok && p.gen == e.gen && p.playing {
				p.playing, p.offset = false, 0
				if p.delegate != 0 && o.respondsTo(o.isa(p.delegate), "audioPlayerDidFinishPlaying:successfully:") {
					o.msgSend(p.delegate, "audioPlayerDidFinishPlaying:successfully:", e.player, 1)
				}
			}
			o.release(e.player)
		}
	}

	// NSMapTable as a dictionary that does not copy keys
	mt := o.defineHost("NSMapTable", "NSMutableDictionary", 4)
	mk := func(m *Machine, self, sel uint32) {
		p, d := o.newDict(true)
		_ = d
		o.state[p] = o.state[p] // dictionary state
		r := o.alloc(mt.cls)
		o.state[r] = o.state[p]
		delete(o.state, p)
		m.free(p)
		m.Ret(auto(r))
	}
	for _, s := range []string{"mapTableWithKeyOptions:valueOptions:", "strongToStrongObjectsMapTable", "weakToStrongObjectsMapTable",
		"strongToWeakObjectsMapTable", "weakToWeakObjectsMapTable", "mapTableWithStrongToStrongObjects", "mapTableWithWeakToStrongObjects",
		"mapTableWithStrongToWeakObjects"} {
		mt.class[s] = mk
	}
	mt.inst["initWithKeyOptions:valueOptions:capacity:"] = func(m *Machine, self, sel uint32) {
		p, _ := o.newDict(true)
		o.state[self] = o.state[p]
		delete(o.state, p)
		m.free(p)
		m.Ret(self)
	}
	mt.inst["dictionaryRepresentation"] = func(m *Machine, self, sel uint32) {
		r, _ := o.msgSend(o.hosts["NSDictionary"].cls, "dictionaryWithDictionary:", self)
		m.Ret(r)
	}
	bundle := o.hosts["NSBundle"]
	bundle.class["bundleForClass:"] = func(m *Machine, self, sel uint32) {
		r, _ := o.msgSend(bundle.cls, "mainBundle")
		m.Ret(r)
	}
	bundle.class["bundleWithIdentifier:"] = bundle.class["bundleForClass:"]
}

type audioEnd struct {
	at     float64
	player uint32
	gen    int
}
