package ios

// MPMoviePlayerController. A movie plays for as long as the file says it
// lasts (from its QuickTime header; a moment when that can't be read), then
// finishes the way a player that hit the end would report it, so books that
// time narration and page turns from the movie carry on as on a device.
// Hopper has no video decoder of its own: the picture and sound come from
// HostVideo and HostDecoder when the host program provides them (the
// Windows build uses Media Foundation); otherwise the movie is a black view.

import (
	"encoding/binary"
	"strings"
)

// VideoStream gives a movie's frames in order: RGBA rows (alpha 255), the
// size, and the time in seconds each is shown from; ok false at the end.
type VideoStream interface {
	Next() (rgba []byte, w, h int, t float64, ok bool)
	Close()
}

// HostVideo, when set, opens a movie file's video for decoding. ext is the
// file's extension. nil when the movie cannot be decoded.
var HostVideo func(data []byte, ext string) VideoStream

type moviePlayer struct {
	url      uint32
	view     uint32
	playing  bool
	finished bool
	gen      int     // bumped on each play, so a stale end is ignored
	start    float64 // clock when playback began
	length   float64 // seconds, 0 when unknown
	elapsed  float64 // played before the last pause
	// decoding (when the host can)
	stream   VideoStream
	next     []byte // the frame after the one shown, and its time
	nextT    float64
	nextW    int
	nextH    int
	streamOK bool // false: the stream ended or could not be opened
	frame    *bitmap
	snd      *sound
	sndTried bool
}

// movieLength reads a QuickTime/MP4 file's length from its mvhd atom.
func movieLength(b []byte) float64 {
	var walk func(b []byte) float64
	walk = func(b []byte) float64 {
		for len(b) >= 8 {
			n := int(binary.BigEndian.Uint32(b))
			typ := string(b[4:8])
			hdr := 8
			if n == 1 && len(b) >= 16 {
				n, hdr = int(binary.BigEndian.Uint64(b[8:])), 16
			} else if n == 0 {
				n = len(b)
			}
			if n < hdr || n > len(b) {
				return 0
			}
			body := b[hdr:n]
			switch typ {
			case "moov":
				if d := walk(body); d > 0 {
					return d
				}
			case "mvhd":
				if len(body) >= 32 && body[0] == 1 {
					ts := binary.BigEndian.Uint32(body[20:])
					if ts > 0 {
						return float64(binary.BigEndian.Uint64(body[24:])) / float64(ts)
					}
				} else if len(body) >= 20 {
					ts := binary.BigEndian.Uint32(body[12:])
					if ts > 0 {
						return float64(binary.BigEndian.Uint32(body[16:])) / float64(ts)
					}
				}
			}
			b = b[n:]
		}
		return 0
	}
	return walk(b)
}

func init() { extraRegistrations = append(extraRegistrations, registerMovie) }

func registerMovie(m *Machine) {
	o := m.objc
	auto := o.autorelease
	mp := o.defineHost("MPMoviePlayerController", "NSObject", 4)
	o.defineHost("MPMoviePlayerViewController", "UIViewController", 4)
	players := map[uint32]*moviePlayer{}
	st := func(self uint32) *moviePlayer {
		if p, ok := o.state[self].(*moviePlayer); ok {
			return p
		}
		p := &moviePlayer{}
		o.state[self] = p
		players[self] = p
		return p
	}
	center := func() uint32 {
		c, _ := o.msgSend(o.hosts["NSNotificationCenter"].cls, "defaultCenter")
		return c
	}
	post := func(m *Machine, self uint32, name string, info uint32, delay float64) {
		n := o.newString(name)
		o.refs[n] = 1 << 30
		o.retain(self)
		o.retain(info)
		m.later = append(m.later, delayed{at: m.clock() + delay, target: o.retain(center()), sel: "postNotificationName:object:userInfo:",
			arg: n, arg2: self, arg3: info, nargs: 3})
	}
	// ---- picture and sound (when the host decodes) ----
	moviePath := func(p *moviePlayer) string {
		if p.url == 0 {
			return ""
		}
		pathObj, _ := o.msgSend(p.url, "path")
		path := o.str(pathObj)
		if path == "" {
			path = strings.TrimPrefix(o.str(p.url), "file://")
		}
		return path
	}
	extOf := func(path string) string {
		if i := strings.LastIndexByte(path, '.'); i >= 0 && !strings.ContainsRune(path[i:], '/') {
			return strings.ToLower(path[i:])
		}
		return ".mp4"
	}
	closeStream := func(p *moviePlayer) {
		if p.stream != nil {
			p.stream.Close()
		}
		p.stream, p.next, p.streamOK = nil, nil, false
	}
	openStream := func(m *Machine, p *moviePlayer) {
		closeStream(p)
		if HostVideo == nil {
			return
		}
		path := moviePath(p)
		b, err := m.readGuestFile(path)
		if err != nil {
			return
		}
		if p.stream = HostVideo(b, extOf(path)); p.stream == nil {
			return
		}
		p.streamOK = true
		p.next, p.nextW, p.nextH, p.nextT, p.streamOK = p.stream.Next()
		if !p.sndTried && HostDecoder != nil {
			p.sndTried = true
			p.snd = hostSound(b, path)
		}
	}
	// soundVoice starts or stops the movie's sound in the mixer
	soundVoice := func(m *Machine, self uint32, p *moviePlayer, on bool, at float64) {
		x := m.mix()
		v := x.voices[self]
		if v == nil {
			if !on || p.snd == nil {
				return
			}
			v = &mixVoice{snd: p.snd, vol: 1}
			x.voices[self] = v
		}
		if on {
			v.pos, v.playing = at*p.snd.rate, true
		} else {
			v.playing = false
		}
	}
	// showFrames moves each playing movie's picture to the current time
	m.frameHooks = append(m.frameHooks, func(m *Machine) {
		for _, p := range players {
			if !p.playing || p.stream == nil || p.view == 0 {
				continue
			}
			t := m.clock() - p.start
			var show []byte
			var w, h int
			for p.streamOK && p.next != nil && p.nextT <= t {
				show, w, h = p.next, p.nextW, p.nextH
				p.next, p.nextW, p.nextH, p.nextT, p.streamOK = p.stream.Next()
			}
			if show == nil || w <= 0 || h <= 0 || len(show) < w*h*4 {
				continue
			}
			if p.frame == nil || p.frame.w != w || p.frame.h != h {
				p.frame = newBitmap(w, h)
			}
			copy(p.frame.pix, show)
			l := o.layerOf(p.view)
			l.eagl, l.glImage = true, p.frame
		}
	})
	finish := func(m *Machine, self uint32) {
		p := st(self)
		if p.finished {
			return
		}
		p.finished, p.playing = true, false
		soundVoice(m, self, p, false, 0)
		closeStream(p)
		key := o.newString("MPMoviePlayerPlaybackDidFinishReasonUserInfoKey")
		val := o.newNumber(nsNumber{kind: 'i', i: 0}) // MPMovieFinishReasonPlaybackEnded
		d, dd := o.newDict(false)
		o.dictSet(dd, key, val)
		post(m, self, "MPMoviePlayerPlaybackStateDidChangeNotification", 0, 0.05)
		post(m, self, "MPMoviePlayerPlaybackDidFinishNotification", d, 0.1)
	}
	mp.inst["initWithContentURL:"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		p.url = o.retain(m.Arg(2))
		m.Ret(self)
	}
	mp.inst["init"] = func(m *Machine, self, sel uint32) { st(self); m.Ret(self) }
	mp.inst["setContentURL:"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		closeStream(p)
		soundVoice(m, self, p, false, 0)
		if v := m.mix().voices[self]; v != nil {
			delete(m.mix().voices, self)
		}
		p.snd, p.sndTried, p.frame = nil, false, nil
		o.retain(m.Arg(2))
		o.release(p.url)
		p.url = m.Arg(2)
		p.finished, p.length, p.elapsed = false, 0, 0
		p.gen++
	}
	mp.inst["contentURL"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).url) }
	mp.inst["view"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		if p.view == 0 {
			v := o.alloc(o.hosts["UIView"].cls)
			v, _ = o.msgSend(v, "initWithFrame:", 0, 0, f32w(320), f32w(240))
			p.view = v
		}
		m.Ret(p.view)
	}
	mp.inst["backgroundView"] = mp.inst["view"]
	mp.inst["prepareToPlay"] = func(m *Machine, self, sel uint32) {
		post(m, self, "MPMoviePlayerLoadStateDidChangeNotification", 0, 0.02)
		post(m, self, "MPMediaPlaybackIsPreparedToPlayDidChangeNotification", 0, 0.02)
	}
	lengthOf := func(m *Machine, p *moviePlayer) float64 {
		if p.length == 0 && p.url != 0 {
			pathObj, _ := o.msgSend(p.url, "path")
			path := o.str(pathObj)
			if path == "" {
				path = strings.TrimPrefix(o.str(p.url), "file://")
			}
			if b, err := m.readGuestFile(path); err == nil {
				p.length = movieLength(b)
			}
			if p.length <= 0 || p.length > 3600 {
				p.length = 0.1
			}
		}
		return p.length
	}
	mp.inst["play"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		if p.playing {
			return
		}
		if p.finished {
			p.elapsed = 0
		}
		fromStart := p.elapsed == 0
		p.playing, p.finished = true, false
		p.gen++
		p.start = m.clock() - p.elapsed
		if fromStart || p.stream == nil {
			openStream(m, p)
		}
		soundVoice(m, self, p, true, p.elapsed)
		p.elapsed = 0
		post(m, self, "MPMoviePlayerLoadStateDidChangeNotification", 0, 0.02)
		post(m, self, "MPMoviePlayerPlaybackStateDidChangeNotification", 0, 0.02)
		post(m, self, "MPMoviePlayerNowPlayingMovieDidChangeNotification", 0, 0.02)
		post(m, self, "MPMoviePlayerContentPreloadDidFinishNotification", 0, 0.03) // iOS 3 apps start here
		o.retain(self)
		m.later = append(m.later, delayed{at: p.start + lengthOf(m, p) + 0.02, target: self, sel: "_hopperMovieEnded:", arg: uint32(p.gen)})
	}
	mp.inst["_hopperMovieEnded:"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		if int(m.Arg(2)) == p.gen && p.playing {
			finish(m, self)
		}
		o.release(self)
	}
	mp.inst["stop"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		if p.playing {
			finish(m, self)
		}
		p.playing = false
	}
	mp.inst["pause"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		if p.playing {
			p.elapsed += m.clock() - p.start
			p.playing = false
			soundVoice(m, self, p, false, 0)
			p.gen++
			post(m, self, "MPMoviePlayerPlaybackStateDidChangeNotification", 0, 0.02)
		}
	}
	mp.inst["isPreparedToPlay"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	mp.inst["loadState"] = func(m *Machine, self, sel uint32) { m.Ret(3) } // playable | playthrough OK
	mp.inst["playbackState"] = func(m *Machine, self, sel uint32) {
		if st(self).playing {
			m.Ret(1)
			return
		}
		m.Ret(0)
	}
	mp.inst["duration"] = func(m *Machine, self, sel uint32) { m.RetD(lengthOf(m, st(self))) }
	mp.inst["playableDuration"] = mp.inst["duration"]
	mp.inst["currentPlaybackTime"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		t := 0.0
		if p.playing {
			t = m.clock() - p.start
		} else if p.finished {
			t = lengthOf(m, p)
		}
		if l := lengthOf(m, p); t > l {
			t = l
		}
		m.RetD(t)
	}
	mp.inst["currentPlaybackRate"] = func(m *Machine, self, sel uint32) { m.RetF(0) }
	mp.inst["naturalSize"] = func(m *Machine, self, sel uint32) {
		if p := st(self); p.frame != nil {
			m.retSize(float32(p.frame.w), float32(p.frame.h))
			return
		}
		m.retSize(0, 0)
	}
	mp.inst["isFullscreen"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	mp.inst["thumbnailImageAtTime:timeOption:"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	for _, s := range []string{"setControlStyle:", "setShouldAutoplay:", "setScalingMode:", "setFullscreen:", "setFullscreen:animated:",
		"setRepeatMode:", "setMovieSourceType:", "setUseApplicationAudioSession:", "setMovieControlMode:", "setBackgroundColor:",
		"setInitialPlaybackTime:", "setEndPlaybackTime:", "setCurrentPlaybackTime:", "setAllowsAirPlay:", "requestThumbnailImagesAtTimes:timeOption:",
		"cancelAllThumbnailImageRequests", "beginSeekingForward", "beginSeekingBackward", "endSeeking", "setCurrentPlaybackRate:"} {
		mp.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	// Getters make the class look like the iOS 3.2+ player: apps check
	// instancesRespondToSelector:@selector(controlStyle) to pick the newer
	// notifications and delegate calls.
	for _, s := range []string{"controlStyle", "scalingMode", "repeatMode", "movieSourceType", "movieControlMode", "initialPlaybackTime", "endPlaybackTime", "allowsAirPlay"} {
		mp.inst[s] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	}
	mp.inst["shouldAutoplay"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	mp.inst["useApplicationAudioSession"] = mp.inst["shouldAutoplay"]
	mp.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if p, ok := o.state[self].(*moviePlayer); ok {
			closeStream(p)
			delete(m.mix().voices, self)
			o.release(p.url)
			o.release(p.view)
		}
		delete(players, self)
		delete(o.state, self)
		m.free(self)
	}
	_ = auto
}
