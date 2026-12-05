package ios

// MPMoviePlayerController: there is no video decoder, so a movie "plays"
// as a black view for as long as the file says it lasts (from its QuickTime
// header; a moment when that can't be read), then finishes the way a
// player that hit the end would report it. Books that time narration and
// page turns from the movie then carry on as they would on a device.

import (
	"encoding/binary"
	"strings"
)

type moviePlayer struct {
	url      uint32
	view     uint32
	playing  bool
	finished bool
	gen      int     // bumped on each play, so a stale end is ignored
	start    float64 // clock when playback began
	length   float64 // seconds, 0 when unknown
	elapsed  float64 // played before the last pause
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
	st := func(self uint32) *moviePlayer {
		if p, ok := o.state[self].(*moviePlayer); ok {
			return p
		}
		p := &moviePlayer{}
		o.state[self] = p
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
	finish := func(m *Machine, self uint32) {
		p := st(self)
		if p.finished {
			return
		}
		p.finished, p.playing = true, false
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
		p.playing, p.finished = true, false
		p.gen++
		p.start = m.clock() - p.elapsed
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
	mp.inst["naturalSize"] = func(m *Machine, self, sel uint32) { m.retSize(0, 0) }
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
			o.release(p.url)
			o.release(p.view)
		}
		delete(o.state, self)
		m.free(self)
	}
	_ = auto
}
