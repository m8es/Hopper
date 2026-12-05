package ios

// MPMoviePlayerController: there is no video decoder, so a movie "plays"
// as a black view and finishes at once, the way a player that hit the end
// would report it. Books that open with a movie then carry on.

type moviePlayer struct {
	url      uint32
	view     uint32
	playing  bool
	finished bool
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
		p.finished = false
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
	mp.inst["play"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		p.playing = true
		post(m, self, "MPMoviePlayerLoadStateDidChangeNotification", 0, 0.02)
		post(m, self, "MPMoviePlayerNowPlayingMovieDidChangeNotification", 0, 0.02)
		finish(m, self)
	}
	mp.inst["stop"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		if p.playing {
			finish(m, self)
		}
		p.playing = false
	}
	mp.inst["pause"] = func(m *Machine, self, sel uint32) { st(self).playing = false }
	mp.inst["isPreparedToPlay"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	mp.inst["loadState"] = func(m *Machine, self, sel uint32) { m.Ret(3) } // playable | playthrough OK
	mp.inst["playbackState"] = func(m *Machine, self, sel uint32) {
		if st(self).playing {
			m.Ret(1)
			return
		}
		m.Ret(0)
	}
	mp.inst["duration"] = func(m *Machine, self, sel uint32) { m.RetD(0) }
	mp.inst["playableDuration"] = mp.inst["duration"]
	mp.inst["currentPlaybackTime"] = mp.inst["duration"]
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
