package ios

import "strings"

// AVFoundation playback: AVURLAsset, AVPlayerItem, AVPlayer and
// AVPlayerLayer, and the CMTime functions they need. A player plays its
// item for as long as the file lasts, with the sound (and the picture, in
// an AVPlayerLayer) from the host's decoders when it has them, as
// MPMoviePlayerController does (movie.go); time observers are called as
// time passes, and AVPlayerItemDidPlayToEndTimeNotification is posted at
// the end. Frozen Story Theater plays its songs this way.

type avItem struct {
	url    uint32
	length float64 // seconds; 0 until read
	loaded bool
}

type avObserver struct {
	every    float64 // periodic: seconds between calls; 0 for boundary times
	times    []float64
	block    uint32
	next     float64 // when the periodic one is next due
	lastTime float64
}

type avPlayerState struct {
	item     uint32
	playing  bool
	rate     float32
	start    float64 // clock when playback last began
	elapsed  float64 // played before that
	finished bool
	layer    uint32 // an AVPlayerLayer showing it
	obs      map[uint32]*avObserver
	snd      *sound
	sndTried bool
	stream   VideoStream
	next     []byte
	nextW    int
	nextH    int
	nextT    float64
	streamOK bool
	frame    *bitmap
	volume   float32
}

const cmTimescale = 600

// cmTimeWords is a CMTime's six words: value (64 bits), timescale, flags
// (1: valid) and epoch (64 bits).
func cmTimeWords(sec float64) [6]uint32 {
	v := int64(sec*cmTimescale + 0.5)
	if sec < 0 {
		v = int64(sec*cmTimescale - 0.5)
	}
	return [6]uint32{uint32(v), uint32(uint64(v) >> 32), cmTimescale, 1, 0, 0}
}

// cmSeconds reads a CMTime from six words.
func cmSeconds(w [6]uint32) float64 {
	v := int64(uint64(w[0]) | uint64(w[1])<<32)
	if w[2] == 0 || w[3]&1 == 0 {
		return 0
	}
	return float64(v) / float64(int32(w[2]))
}

func (m *Machine) argCMTime(i int) [6]uint32 {
	var w [6]uint32
	for k := range w {
		w[k] = m.Arg(i + k)
	}
	return w
}

// retCMTime returns a CMTime through the struct result buffer.
func (m *Machine) retCMTime(sec float64) {
	w := cmTimeWords(sec)
	b := m.stretBuf
	if b == 0 {
		m.stop("a CMTime result with no buffer")
		return
	}
	for k, v := range w {
		m.w32(b+uint32(4*k), v)
	}
	m.Ret(b)
}

func init() { extraRegistrations = append(extraRegistrations, registerAVPlayer) }

func registerAVPlayer(m *Machine) {
	o := m.objc
	auto := o.autorelease
	reg := m.Register

	// ---- CMTime ----
	writeTime := func(p uint32, sec float64) {
		for k, v := range cmTimeWords(sec) {
			m.w32(p+uint32(4*k), v)
		}
	}
	reg("_CMTimeGetSeconds", func(m *Machine) { m.RetD(cmSeconds(m.argCMTime(0))) })
	reg("_CMTimeMake", func(m *Machine) { // (sret, value 64 bits in r2:r3, timescale on the stack)
		v, ts := int64(uint64(m.Arg(2))|uint64(m.Arg(3))<<32), int32(m.Arg(4))
		w := [6]uint32{uint32(v), uint32(uint64(v) >> 32), uint32(ts), 1, 0, 0}
		if ts <= 0 {
			w[3] = 0
		}
		for k, x := range w {
			m.w32(m.Arg(0)+uint32(4*k), x)
		}
	})
	reg("_CMTimeMakeWithSeconds", func(m *Machine) { writeTime(m.Arg(0), m.ArgD(2)) })
	reg("_CMTimeCompare", func(m *Machine) {
		a, b := cmSeconds(m.argCMTime(0)), cmSeconds(m.argCMTime(6))
		switch {
		case a < b:
			m.Ret(0xffffffff)
		case a > b:
			m.Ret(1)
		default:
			m.Ret(0)
		}
	})
	for _, n := range []string{"_kCMTimeZero", "_kCMTimeInvalid", "_kCMTimeIndefinite", "_kCMTimePositiveInfinity"} {
		valid := n == "_kCMTimeZero"
		dataSymbols[n] = func(m *Machine) uint32 {
			p := m.malloc(24)
			if valid {
				m.w32(p+8, cmTimescale)
				m.w32(p+12, 1)
			}
			return p
		}
	}

	// ---- AVURLAsset and AVPlayerItem ----
	asset := o.defineHost("AVURLAsset", "NSObject", 4)
	o.defineHost("AVAsset", "NSObject", 4)
	itemCls := o.defineHost("AVPlayerItem", "NSObject", 4)
	itemOf := func(self uint32) *avItem {
		if it, ok := o.state[self].(*avItem); ok {
			return it
		}
		it := &avItem{}
		o.state[self] = it
		return it
	}
	pathOf := func(url uint32) string {
		if url == 0 {
			return ""
		}
		p, _ := o.msgSend(url, "path")
		s := o.str(p)
		if s == "" {
			s = strings.TrimPrefix(o.str(url), "file://")
		}
		return s
	}
	lengthOf := func(m *Machine, it *avItem) float64 {
		if !it.loaded {
			it.loaded = true
			if b, err := m.readGuestFile(pathOf(it.url)); err == nil {
				it.length = movieLength(b)
			}
		}
		return it.length
	}
	newWithURL := func(cls, url uint32) uint32 {
		p := o.alloc(cls)
		itemOf(p).url = o.retain(url)
		return p
	}
	asset.inst["initWithURL:options:"] = func(m *Machine, self, sel uint32) {
		itemOf(self).url = o.retain(m.Arg(2))
		m.Ret(self)
	}
	asset.class["URLAssetWithURL:options:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(newWithURL(asset.cls, m.Arg(2)))) }
	asset.class["assetWithURL:"] = asset.class["URLAssetWithURL:options:"]
	asset.inst["URL"] = func(m *Machine, self, sel uint32) { m.Ret(itemOf(self).url) }
	asset.inst["duration"] = func(m *Machine, self, sel uint32) { m.retCMTime(lengthOf(m, itemOf(self))) }
	asset.inst["loadValuesAsynchronouslyForKeys:completionHandler:"] = func(m *Machine, self, sel uint32) {
		if b := m.Arg(3); b != 0 {
			m.laterBlocks = append(m.laterBlocks, o.copyBlock(b))
		}
	}
	asset.inst["statusOfValueForKey:error:"] = func(m *Machine, self, sel uint32) { m.Ret(2) } // loaded
	asset.inst["tracksWithMediaType:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(nil, false))) }
	asset.inst["isPlayable"] = func(m *Machine, self, sel uint32) { m.Ret(1) }

	itemCls.inst["initWithURL:"] = func(m *Machine, self, sel uint32) {
		itemOf(self).url = o.retain(m.Arg(2))
		m.Ret(self)
	}
	itemCls.inst["initWithAsset:"] = func(m *Machine, self, sel uint32) {
		if a, ok := o.state[m.Arg(2)].(*avItem); ok {
			itemOf(self).url = o.retain(a.url)
		}
		m.Ret(self)
	}
	itemCls.class["playerItemWithURL:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(newWithURL(itemCls.cls, m.Arg(2)))) }
	itemCls.class["playerItemWithAsset:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(itemCls.cls)
		if a, ok := o.state[m.Arg(2)].(*avItem); ok {
			itemOf(p).url = o.retain(a.url)
		}
		m.Ret(auto(p))
	}
	itemCls.inst["asset"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(newWithURL(asset.cls, itemOf(self).url)))
	}
	itemCls.inst["duration"] = func(m *Machine, self, sel uint32) { m.retCMTime(lengthOf(m, itemOf(self))) }
	itemCls.inst["status"] = func(m *Machine, self, sel uint32) { m.Ret(1) } // ready to play
	itemCls.inst["error"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	itemCls.inst["isPlaybackLikelyToKeepUp"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	itemCls.inst["isPlaybackBufferEmpty"] = func(m *Machine, self, sel uint32) { m.Ret(0) }

	// ---- AVPlayer ----
	pl := o.defineHost("AVPlayer", "NSObject", 4)
	o.defineHost("AVQueuePlayer", "AVPlayer", 4)
	players := map[uint32]*avPlayerState{}
	st := func(self uint32) *avPlayerState {
		if p, ok := players[self]; ok {
			return p
		}
		p := &avPlayerState{obs: map[uint32]*avObserver{}, volume: 1}
		players[self] = p
		return p
	}
	now := func(m *Machine, p *avPlayerState) float64 {
		t := p.elapsed
		if p.playing {
			t += m.clock() - p.start
		}
		return t
	}
	closeStream := func(p *avPlayerState) {
		if p.stream != nil {
			p.stream.Close()
		}
		p.stream, p.next, p.streamOK = nil, nil, false
	}
	// media opens the item's sound and picture (when the host decodes)
	media := func(m *Machine, p *avPlayerState) {
		if p.sndTried || p.item == 0 {
			return
		}
		p.sndTried = true
		path := pathOf(itemOf(p.item).url)
		b, err := m.readGuestFile(path)
		if err != nil {
			return
		}
		if HostDecoder != nil {
			p.snd = hostSound(b, path)
		}
		if HostVideo != nil && p.layer != 0 {
			ext := ".mp4"
			if i := strings.LastIndexByte(path, '.'); i >= 0 {
				ext = strings.ToLower(path[i:])
			}
			if p.stream = HostVideo(b, ext); p.stream != nil {
				p.streamOK = true
				p.next, p.nextW, p.nextH, p.nextT, p.streamOK = p.stream.Next()
			}
		}
	}
	voice := func(m *Machine, self uint32, p *avPlayerState, on bool) {
		x := m.mix()
		v := x.voices[self]
		if v == nil {
			if !on || p.snd == nil {
				return
			}
			v = &mixVoice{snd: p.snd, vol: p.volume}
			x.voices[self] = v
		}
		if on {
			v.pos, v.playing, v.vol = now(m, p)*p.snd.rate, true, p.volume
		} else {
			v.playing = false
		}
	}
	center := func() uint32 {
		c, _ := o.msgSend(o.hosts["NSNotificationCenter"].cls, "defaultCenter")
		return c
	}
	setItem := func(m *Machine, self, item uint32) {
		p := st(self)
		voice(m, self, p, false)
		delete(m.mix().voices, self)
		closeStream(p)
		o.retain(item)
		o.release(p.item)
		p.item = item
		p.playing, p.finished, p.elapsed = false, false, 0
		p.snd, p.sndTried, p.frame = nil, false, nil
		for _, ob := range p.obs {
			ob.next, ob.lastTime = 0, 0
		}
	}
	pl.inst["initWithURL:"] = func(m *Machine, self, sel uint32) {
		setItem(m, self, auto(newWithURL(itemCls.cls, m.Arg(2))))
		m.Ret(self)
	}
	pl.inst["initWithPlayerItem:"] = func(m *Machine, self, sel uint32) { setItem(m, self, m.Arg(2)); m.Ret(self) }
	pl.inst["init"] = func(m *Machine, self, sel uint32) { st(self); m.Ret(self) }
	pl.class["playerWithURL:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(self)
		setItem(m, p, auto(newWithURL(itemCls.cls, m.Arg(2))))
		m.Ret(auto(p))
	}
	pl.class["playerWithPlayerItem:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(self)
		setItem(m, p, m.Arg(2))
		m.Ret(auto(p))
	}
	pl.inst["initWithItems:"] = func(m *Machine, self, sel uint32) {
		if items := o.array(m.Arg(2)).items; len(items) > 0 {
			setItem(m, self, items[0])
		}
		m.Ret(self)
	}
	pl.inst["replaceCurrentItemWithPlayerItem:"] = func(m *Machine, self, sel uint32) { setItem(m, self, m.Arg(2)) }
	pl.inst["currentItem"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).item) }
	play := func(m *Machine, self uint32) {
		p := st(self)
		if p.playing || p.item == 0 {
			return
		}
		if p.finished {
			return // at the end: a seek starts it again
		}
		media(m, p)
		p.playing, p.start, p.rate = true, m.clock(), 1
		voice(m, self, p, true)
	}
	pause := func(m *Machine, self uint32) {
		p := st(self)
		if !p.playing {
			return
		}
		p.elapsed = now(m, p)
		p.playing, p.rate = false, 0
		voice(m, self, p, false)
	}
	pl.inst["play"] = func(m *Machine, self, sel uint32) { play(m, self) }
	pl.inst["pause"] = func(m *Machine, self, sel uint32) { pause(m, self) }
	pl.inst["rate"] = func(m *Machine, self, sel uint32) { m.RetF(st(self).rate) }
	pl.inst["setRate:"] = func(m *Machine, self, sel uint32) {
		if m.ArgF(2) > 0 {
			play(m, self)
		} else {
			pause(m, self)
		}
	}
	pl.inst["status"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	pl.inst["error"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	pl.inst["volume"] = func(m *Machine, self, sel uint32) { m.RetF(st(self).volume) }
	pl.inst["setVolume:"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		p.volume = m.ArgF(2)
		if v := m.mix().voices[self]; v != nil {
			v.vol = p.volume
		}
	}
	for _, s := range []string{"setMuted:", "setActionAtItemEnd:", "setAllowsExternalPlayback:", "setUsesExternalPlaybackWhileExternalScreenIsActive:"} {
		pl.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	pl.inst["currentTime"] = func(m *Machine, self, sel uint32) { m.retCMTime(now(m, st(self))) }
	seek := func(m *Machine, self uint32, t float64, done uint32) {
		p := st(self)
		was := p.playing
		pause(m, self)
		p.elapsed, p.finished = max(t, 0), false
		if p.stream != nil { // the picture starts again from the top
			closeStream(p)
			p.sndTried = false
			snd := p.snd
			media(m, p)
			if p.snd == nil {
				p.snd = snd
			}
		}
		if was {
			play(m, self)
		}
		if done != 0 {
			b := o.copyBlock(done)
			m.laterBlocks = append(m.laterBlocks, b) // (called with finished = YES: r1 is left as is)
		}
	}
	pl.inst["seekToTime:"] = func(m *Machine, self, sel uint32) { seek(m, self, cmSeconds(m.argCMTime(2)), 0) }
	pl.inst["seekToTime:toleranceBefore:toleranceAfter:"] = pl.inst["seekToTime:"]
	pl.inst["seekToTime:completionHandler:"] = func(m *Machine, self, sel uint32) {
		seek(m, self, cmSeconds(m.argCMTime(2)), m.Arg(8))
	}
	// time observers: a token object each, its block called with the time
	tokenCls := o.defineHost("AVPlayerTimeObserver", "NSObject", 4)
	addObs := func(m *Machine, self uint32, ob *avObserver) uint32 {
		tok := o.alloc(tokenCls.cls)
		ob.block = o.copyBlock(ob.block)
		st(self).obs[tok] = ob
		return tok
	}
	pl.inst["addPeriodicTimeObserverForInterval:queue:usingBlock:"] = func(m *Machine, self, sel uint32) {
		every := cmSeconds(m.argCMTime(2))
		if every <= 0 {
			every = 0.1
		}
		m.Ret(auto(addObs(m, self, &avObserver{every: every, block: m.Arg(9)})))
	}
	pl.inst["addBoundaryTimeObserverForTimes:queue:usingBlock:"] = func(m *Machine, self, sel uint32) {
		ob := &avObserver{block: m.Arg(4)}
		for _, v := range o.array(m.Arg(2)).items {
			var w [6]uint32
			if b := o.msgSendStret(v, "CMTimeValue", 24); len(b) == 24 {
				for k := range w {
					w[k] = uint32(b[4*k]) | uint32(b[4*k+1])<<8 | uint32(b[4*k+2])<<16 | uint32(b[4*k+3])<<24
				}
			}
			ob.times = append(ob.times, cmSeconds(w))
		}
		m.Ret(auto(addObs(m, self, ob)))
	}
	pl.inst["removeTimeObserver:"] = func(m *Machine, self, sel uint32) { delete(st(self).obs, m.Arg(2)) }

	// ---- AVPlayerLayer: a layer showing the player's picture ----
	lc := o.defineHost("AVPlayerLayer", "CALayer", 4)
	layerPlayer := map[uint32]uint32{}
	attach := func(l, player uint32) {
		if old := layerPlayer[l]; old != 0 {
			st(old).layer = 0
		}
		layerPlayer[l] = player
		if player != 0 {
			st(player).layer = l
		}
	}
	lc.class["playerLayerWithPlayer:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(self)
		p, _ = o.msgSend(p, "init")
		attach(p, m.Arg(2))
		m.Ret(auto(p))
	}
	lc.inst["player"] = func(m *Machine, self, sel uint32) { m.Ret(layerPlayer[self]) }
	lc.inst["setPlayer:"] = func(m *Machine, self, sel uint32) { attach(self, m.Arg(2)) }
	for _, s := range []string{"setVideoGravity:"} {
		lc.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	lc.inst["isReadyForDisplay"] = func(m *Machine, self, sel uint32) { m.Ret(1) }

	// each frame: the observers, the picture and the end
	m.frameHooks = append(m.frameHooks, func(m *Machine) {
		for self, p := range players {
			if !p.playing {
				continue
			}
			t := now(m, p)
			length := 0.0
			if p.item != 0 {
				length = lengthOf(m, itemOf(p.item))
			}
			if length <= 0 {
				length = 1 // a moment, when the length can't be read
			}
			for tok, ob := range p.obs {
				if _, ok := p.obs[tok]; !ok {
					continue
				}
				call := false
				if ob.every > 0 {
					call = t >= ob.next
					for ob.next <= t {
						ob.next += ob.every
					}
				} else {
					for _, bt := range ob.times {
						if ob.lastTime < bt && bt <= t {
							call = true
						}
					}
				}
				ob.lastTime = t
				if call {
					w := cmTimeWords(t)
					if ob.every > 0 { // block(CMTime): the time from r2 (8-byte aligned)
						o.callBlock(ob.block, 0, w[0], w[1], w[2], w[3], w[4], w[5])
					} else {
						o.callBlock(ob.block)
					}
				}
			}
			if p.layer != 0 && p.stream != nil {
				var show []byte
				var w, h int
				for p.streamOK && p.next != nil && p.nextT <= t {
					show, w, h = p.next, p.nextW, p.nextH
					p.next, p.nextW, p.nextH, p.nextT, p.streamOK = p.stream.Next()
				}
				if show != nil && w > 0 && h > 0 && len(show) >= w*h*4 {
					if p.frame == nil || p.frame.w != w || p.frame.h != h {
						p.frame = newBitmap(w, h)
					}
					copy(p.frame.pix, show)
					l := o.layerOf(p.layer)
					l.eagl, l.glImage = true, p.frame
				}
			}
			if t >= length {
				p.elapsed, p.playing, p.finished, p.rate = length, false, true, 0
				voice(m, self, p, false)
				n := o.newString("AVPlayerItemDidPlayToEndTimeNotification")
				o.refs[n] = 1 << 30
				if p.item != 0 {
					o.retain(p.item)
				}
				m.later = append(m.later, delayed{at: m.clock(), target: o.retain(center()),
					sel: "postNotificationName:object:", arg: n, arg2: p.item, nargs: 2})
			}
		}
	})
}
