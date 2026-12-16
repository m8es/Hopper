package ios

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	stdhash "hash"
	"math"
	"strings"
	"unicode/utf16"
)

// Core Foundation (toll-free bridged to the Foundation classes here),
// CommonCrypto, the audio session, the network (always offline) and
// key-value observing (accepted, never fires).

func init() { extraRegistrations = append(extraRegistrations, registerMisc) }

func registerMisc(m *Machine) {
	o := m.objc
	auto := o.autorelease
	reg := m.Register
	// ---- CFString ----
	reg("_CFStringCreateWithCString", func(m *Machine) { m.Ret(o.newString(m.cstring(m.Arg(1)))) })
	reg("_CFStringCreateWithCharacters", func(m *Machine) { // (alloc, UniChar *, count)
		u := make([]uint16, m.Arg(2))
		for i := range u {
			u[i] = m.r16(m.Arg(1) + uint32(2*i))
		}
		m.Ret(o.newStringU(u, false))
	})
	reg("_CFStringCreateWithBytes", func(m *Machine) { m.Ret(o.newString(string(m.bytes(m.Arg(1), m.Arg(2))))) })
	reg("_CFStringCreateCopy", func(m *Machine) { m.Ret(o.newStringU(o.strU(m.Arg(1)), false)) })
	reg("_CFStringCreateMutable", func(m *Machine) { m.Ret(o.newStringU(nil, true)) })
	reg("_CFStringCreateMutableCopy", func(m *Machine) { m.Ret(o.newStringU(o.strU(m.Arg(2)), true)) })
	reg("_CFStringGetLength", func(m *Machine) { m.Ret(uint32(len(o.strU(m.Arg(0))))) })
	reg("_CFStringGetFastestEncoding", func(m *Machine) { m.Ret(0x08000100) }) // UTF-8
	reg("_CFStringGetCStringPtr", func(m *Machine) {
		if m.Arg(0) == 0 {
			m.Ret(0)
			return
		}
		r, _ := o.msgSend(m.Arg(0), "UTF8String")
		m.Ret(r)
	})
	reg("_CFStringGetCString", func(m *Machine) {
		s := o.str(m.Arg(0))
		buf, n := m.Arg(1), m.Arg(2)
		if uint32(len(s))+1 > n {
			m.Ret(0)
			return
		}
		b := m.bytes(buf, uint32(len(s))+1)
		copy(b, s)
		b[len(s)] = 0
		m.Ret(1)
	})
	reg("_CFStringAppend", func(m *Machine) {
		if st, ok := o.state[m.Arg(0)].(*nsString); ok {
			st.u = append(st.u, o.strU(m.Arg(1))...)
		}
	})
	reg("_CFStringAppendCharacters", func(m *Machine) {
		if st, ok := o.state[m.Arg(0)].(*nsString); ok {
			for i := uint32(0); i < m.Arg(2); i++ {
				st.u = append(st.u, m.r16(m.Arg(1)+2*i))
			}
		}
	})
	reg("_CFStringAppendCString", func(m *Machine) {
		if st, ok := o.state[m.Arg(0)].(*nsString); ok {
			st.u = append(st.u, utf16.Encode([]rune(m.cstring(m.Arg(1))))...)
		}
	})
	reg("_CFStringAppendFormat", func(m *Machine) {
		if st, ok := o.state[m.Arg(0)].(*nsString); ok {
			s := m.cformat(o.str(m.Arg(2)), &varargs{m: m, idx: 3}, true)
			st.u = append(st.u, utf16.Encode([]rune(s))...)
		}
	})
	reg("_CFStringCreateWithFormat", func(m *Machine) {
		m.Ret(o.newString(m.cformat(o.str(m.Arg(2)), &varargs{m: m, idx: 3}, true)))
	})
	reg("_CFStringCompare", func(m *Machine) {
		a, b := o.str(m.Arg(0)), o.str(m.Arg(1))
		if m.Arg(2)&1 != 0 {
			a, b = strings.ToLower(a), strings.ToLower(b)
		}
		m.Ret(uint32(int32(strings.Compare(a, b))))
	})
	reg("_CFStringConvertEncodingToNSStringEncoding", func(m *Machine) {
		switch m.Arg(0) {
		case 0x08000100:
			m.Ret(4)
		case 0x0600:
			m.Ret(1)
		default:
			m.Ret(m.Arg(0))
		}
	})
	reg("_CFStringConvertNSStringEncodingToEncoding", func(m *Machine) {
		if m.Arg(0) == 4 {
			m.Ret(0x08000100)
			return
		}
		m.Ret(m.Arg(0))
	})
	reg("_CFStringConvertEncodingToIANACharSetName", func(m *Machine) { m.Ret(o.autorelease(o.newString("utf-8"))) })
	reg("_CFStringConvertIANACharSetNameToEncoding", func(m *Machine) { m.Ret(0x08000100) })
	reg("_CFURLCreateStringByAddingPercentEscapes", func(m *Machine) {
		r, _ := o.msgSend(m.Arg(1), "stringByAddingPercentEscapesUsingEncoding:", 4)
		m.Ret(o.retain(r))
	})
	reg("_CFURLCreateStringByReplacingPercentEscapesUsingEncoding", func(m *Machine) {
		r, _ := o.msgSend(m.Arg(1), "stringByReplacingPercentEscapesUsingEncoding:", 4)
		m.Ret(o.retain(r))
	})
	reg("_CFURLCreateWithFileSystemPath", func(m *Machine) { m.Ret(o.newURL(o.str(m.Arg(1)), true)) })
	reg("_CFURLCopyPathExtension", func(m *Machine) {
		r, _ := o.msgSend(m.Arg(0), "pathExtension")
		m.Ret(o.retain(r))
	})
	reg("_CFUUIDCreate", func(m *Machine) {
		m.uniq++
		m.Ret(o.newString(strings.ToUpper(strings.ReplaceAll(fmtUUID(m.uniq), "-", "-"))))
	})
	reg("_CFUUIDCreateString", func(m *Machine) { m.Ret(o.retain(m.Arg(1))) })
	reg("_CFErrorCopyDescription", func(m *Machine) { m.Ret(o.newString("error")) })
	reg("_CFNumberGetType", func(m *Machine) {
		if o.number(m.Arg(0)).kind == 'f' {
			m.Ret(13) // kCFNumberDoubleType
			return
		}
		m.Ret(9) // kCFNumberIntType
	})
	reg("_CFNumberGetValue", func(m *Machine) {
		n := o.number(m.Arg(0))
		p := m.Arg(2)
		switch m.Arg(1) {
		case 12, 6, 13: // float, float64, double
			if m.Arg(1) == 12 || m.Arg(1) == 5 {
				m.setF32(p, float32(n.float()))
			} else {
				m.w64(p, mathFloat64bits(n.float()))
			}
		case 4, 11: // SInt64, LongLong
			m.w64(p, uint64(n.int()))
		default:
			m.w32(p, uint32(n.int()))
		}
		m.Ret(1)
	})
	reg("_CFArrayCreateMutable", func(m *Machine) { m.Ret(o.newArray(nil, true)) })
	reg("_CFArrayGetCount", func(m *Machine) { m.Ret(uint32(len(o.array(m.Arg(0)).items))) })
	reg("_CFArrayGetValueAtIndex", func(m *Machine) {
		a := o.array(m.Arg(0)).items
		if i := m.Arg(1); i < uint32(len(a)) {
			m.Ret(a[i])
			return
		}
		m.Ret(0)
	})
	reg("_CFArrayAppendValue", func(m *Machine) { o.msgSend(m.Arg(0), "addObject:", m.Arg(1)) })
	reg("_CFDictionaryCreateMutable", func(m *Machine) { p, _ := o.newDict(true); m.Ret(p) })
	reg("_CFDictionaryCreate", func(m *Machine) {
		p, d := o.newDict(false)
		for i := uint32(0); i < m.Arg(3); i++ {
			o.dictSet(d, m.r32(m.Arg(1)+4*i), m.r32(m.Arg(2)+4*i))
		}
		m.Ret(p)
	})
	reg("_CFDictionaryGetValue", func(m *Machine) { m.Ret(o.dictGet(m.Arg(0), m.Arg(1))) })
	reg("_CFDictionaryContainsKey", func(m *Machine) { m.Ret(b2w(o.dictGet(m.Arg(0), m.Arg(1)) != 0)) })
	reg("_CFDictionarySetValue", func(m *Machine) { o.dictSet(o.dict(m.Arg(0)), m.Arg(1), m.Arg(2)) })
	reg("_CFDictionaryAddValue", m.importFn("_CFDictionarySetValue"))
	reg("_CFDictionaryRemoveValue", func(m *Machine) { o.dictRemove(o.dict(m.Arg(0)), m.Arg(1)) })
	reg("_CFDictionaryGetCount", func(m *Machine) { m.Ret(uint32(len(o.dict(m.Arg(0)).keys))) })
	reg("_CFDataGetBytePtr", func(m *Machine) { r, _ := o.msgSend(m.Arg(0), "bytes"); m.Ret(r) })
	reg("_CFDataGetLength", func(m *Machine) { m.Ret(uint32(len(o.dataBytes(m.Arg(0))))) })
	reg("_CFDataCreate", func(m *Machine) { m.Ret(o.newData(append([]byte(nil), m.bytes(m.Arg(1), m.Arg(2))...), false)) })
	reg("_CFRunLoopGetCurrent", func(m *Machine) { m.Ret(0x7000) })
	reg("_CFRunLoopGetMain", func(m *Machine) { m.Ret(0x7000) })
	reg("_CFGetTypeID", func(m *Machine) { m.Ret(1) })
	reg("_CFEqual", func(m *Machine) { m.Ret(b2w(o.keyOf(m.Arg(0)) == o.keyOf(m.Arg(1)))) })
	reg("_CFHash", func(m *Machine) { r, _ := o.msgSend(m.Arg(0), "hash"); m.Ret(r) })
	dataSymbols["_kCFBooleanTrue"] = func(m *Machine) uint32 {
		p := m.malloc(4)
		n := o.newNumber(nsNumber{kind: 'b', i: 1})
		o.refs[n] = 1 << 30
		m.w32(p, n)
		return p
	}
	dataSymbols["_kCFBooleanFalse"] = func(m *Machine) uint32 {
		p := m.malloc(4)
		n := o.newNumber(nsNumber{kind: 'b'})
		o.refs[n] = 1 << 30
		m.w32(p, n)
		return p
	}
	dataSymbols["_kCFCoreFoundationVersionNumber"] = func(m *Machine) uint32 {
		p := m.malloc(8)
		m.w64(p, mathFloat64bits(793.0))
		return p
	}
	dataSymbols["_kCFAllocatorDefault"] = func(m *Machine) uint32 { return m.malloc(4) }
	// NXGetLocalArchInfo: this is an armv7 (Unity asks)
	var archInfo uint32
	reg("_NXGetLocalArchInfo", func(m *Machine) {
		if archInfo == 0 {
			archInfo = m.malloc(20)
			name, desc := m.malloc(8), m.malloc(16)
			copy(m.bytes(name, 6), "armv7\x00")
			copy(m.bytes(desc, 7), "arm v7\x00")
			m.w32(archInfo, name)
			m.w32(archInfo+4, 12) // CPU_TYPE_ARM
			m.w32(archInfo+8, 9)  // CPU_SUBTYPE_ARM_V7
			m.w32(archInfo+12, 1) // NX_LittleEndian
			m.w32(archInfo+16, desc)
		}
		m.Ret(archInfo)
	})
	// ---- CommonCrypto ----
	hash := func(f func([]byte) []byte) HostFunc {
		return func(m *Machine) {
			sum := f(m.bytes(m.Arg(0), m.Arg(1)))
			if m.Arg(2) != 0 {
				copy(m.bytes(m.Arg(2), uint32(len(sum))), sum)
			}
			m.Ret(m.Arg(2))
		}
	}
	reg("_CC_MD5", hash(func(b []byte) []byte { s := md5.Sum(b); return s[:] }))
	reg("_CC_SHA1", hash(func(b []byte) []byte { s := sha1.Sum(b); return s[:] }))
	reg("_CC_SHA256", hash(func(b []byte) []byte { s := sha256.Sum256(b); return s[:] }))
	// the streaming forms: the hash is kept here, keyed by the app's
	// context struct (CC_SHA1_CTX and the rest)
	running := map[uint32]stdhash.Hash{}
	stream := func(name string, mk func() stdhash.Hash) {
		reg("_CC_"+name+"_Init", func(m *Machine) {
			running[m.Arg(0)] = mk()
			m.Ret(1)
		})
		reg("_CC_"+name+"_Update", func(m *Machine) {
			h := running[m.Arg(0)]
			if h == nil {
				h = mk()
				running[m.Arg(0)] = h
			}
			h.Write(m.bytes(m.Arg(1), m.Arg(2)))
			m.Ret(1)
		})
		reg("_CC_"+name+"_Final", func(m *Machine) { // (md, ctx)
			h := running[m.Arg(1)]
			if h == nil {
				h = mk()
			}
			delete(running, m.Arg(1))
			sum := h.Sum(nil)
			if m.Arg(0) != 0 {
				copy(m.bytes(m.Arg(0), uint32(len(sum))), sum)
			}
			m.Ret(1)
		})
	}
	stream("MD5", md5.New)
	stream("SHA1", sha1.New)
	stream("SHA256", sha256.New)
	// ---- audio session ----
	for _, n := range []string{"_AudioSessionInitialize", "_AudioSessionSetActive", "_AudioSessionSetProperty",
		"_AudioSessionAddPropertyListener", "_AudioSessionRemovePropertyListenerWithUserData"} {
		reg(n, func(m *Machine) { m.Ret(0) })
	}
	reg("_AudioSessionGetProperty", func(m *Machine) {
		// (id, size*, data*): answer zero for everything (no headphones, no
		// other audio playing)
		if p := m.Arg(2); p != 0 {
			n := uint32(4)
			if m.Arg(1) != 0 {
				n = max(m.r32(m.Arg(1)), 4)
			}
			clear(m.bytes(p, min(n, 64)))
			switch m.Arg(0) {
			case 0x63687372: // 'chsr' hardware sample rate
				binary.LittleEndian.PutUint64(m.bytes(p, 8), math.Float64bits(44100))
			case 0x63686264: // 'chbd' IO buffer duration
				m.w32(p, math.Float32bits(0.0232))
			case 0x63686f63: // 'choc' output channels
				m.w32(p, 2)
			case 0x63686f76: // 'chov' output volume: full, so apps don't warn it is off
				m.w32(p, math.Float32bits(1))
			}
		}
		m.Ret(0)
	})
	avs := o.defineHost("AVAudioSession", "NSObject", 4)
	var shared uint32
	avs.class["sharedInstance"] = func(m *Machine, self, sel uint32) {
		if shared == 0 {
			shared = o.alloc(avs.cls)
			o.refs[shared] = 1 << 30
		}
		m.Ret(shared)
	}
	for _, s := range []string{"setCategory:error:", "setActive:error:", "setDelegate:", "setPreferredHardwareSampleRate:error:",
		"setPreferredIOBufferDuration:error:", "setActive:withOptions:error:", "setCategory:withOptions:error:", "setMode:error:"} {
		avs.inst[s] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	}
	avs.inst["category"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newString("AVAudioSessionCategorySoloAmbient"))) }
	avs.inst["isOtherAudioPlaying"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	avs.inst["otherAudioPlaying"] = avs.inst["isOtherAudioPlaying"]
	avs.inst["inputIsAvailable"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	avs.inst["currentHardwareSampleRate"] = func(m *Machine, self, sel uint32) { m.RetD(44100) }
	avs.inst["sampleRate"] = avs.inst["currentHardwareSampleRate"]
	avs.inst["outputVolume"] = func(m *Machine, self, sel uint32) { m.RetF(1) }
	// The music player: apps read its volume (the device's) and warn
	// when it is zero; nothing plays from the music library.
	mpc := o.defineHost("MPMusicPlayerController", "NSObject", 4)
	var player uint32
	mpc.class["iPodMusicPlayer"] = func(m *Machine, self, sel uint32) {
		if player == 0 {
			player = o.alloc(mpc.cls)
			o.refs[player] = 1 << 30
		}
		m.Ret(player)
	}
	mpc.class["applicationMusicPlayer"] = mpc.class["iPodMusicPlayer"]
	mpc.class["systemMusicPlayer"] = mpc.class["iPodMusicPlayer"]
	mpc.inst["volume"] = func(m *Machine, self, sel uint32) { m.RetF(1) }
	for _, s := range []string{"setVolume:", "play", "pause", "stop", "beginGeneratingPlaybackNotifications",
		"endGeneratingPlaybackNotifications", "setQueueWithQuery:", "setQueueWithItemCollection:", "setShuffleMode:", "setRepeatMode:",
		"skipToNextItem", "skipToPreviousItem", "skipToBeginning", "setNowPlayingItem:"} {
		mpc.inst[s] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	}
	for _, s := range []string{"playbackState", "nowPlayingItem", "shuffleMode", "repeatMode"} {
		mpc.inst[s] = func(m *Machine, self, sel uint32) { m.Ret(0) } // stopped, none
	}
	// ---- networking: there is none ----
	req := o.defineHost("NSURLRequest", "NSObject", 4)
	o.defineHost("NSMutableURLRequest", "NSURLRequest", 4)
	req.class["requestWithURL:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(self)
		o.state[p] = o.retain(m.Arg(2))
		m.Ret(auto(p))
	}
	req.class["requestWithURL:cachePolicy:timeoutInterval:"] = req.class["requestWithURL:"]
	req.inst["initWithURL:"] = func(m *Machine, self, sel uint32) { o.state[self] = o.retain(m.Arg(2)); m.Ret(self) }
	req.inst["initWithURL:cachePolicy:timeoutInterval:"] = req.inst["initWithURL:"]
	req.inst["URL"] = func(m *Machine, self, sel uint32) { u, _ := o.state[self].(uint32); m.Ret(u) }
	// the headers a request carries by default; apps read the user agent
	// this way
	req.inst["valueForHTTPHeaderField:"] = func(m *Machine, self, sel uint32) {
		if strings.EqualFold(o.str(m.Arg(2)), "User-Agent") {
			m.Ret(auto(o.newString("Mozilla/5.0 (iPad; CPU OS 6_1 like Mac OS X) AppleWebKit/536.26 (KHTML, like Gecko) Mobile/10B141")))
			return
		}
		m.Ret(0)
	}
	req.inst["HTTPMethod"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newString("GET"))) }
	req.inst["allHTTPHeaderFields"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	for _, s := range []string{"setHTTPMethod:", "setHTTPBody:", "setValue:forHTTPHeaderField:", "addValue:forHTTPHeaderField:",
		"setTimeoutInterval:", "setCachePolicy:", "setHTTPShouldHandleCookies:", "setAllHTTPHeaderFields:", "setURL:"} {
		req.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	conn := o.defineHost("NSURLConnection", "NSObject", 4)
	offline := func(m *Machine) uint32 {
		e, _ := o.msgSend(o.hosts["NSError"].cls, "errorWithDomain:code:userInfo:", o.autorelease(o.newString("NSURLErrorDomain")), uint32(0xffffff17), 0) // -1001? -1009 offline
		return e
	}
	conn.class["sendSynchronousRequest:returningResponse:error:"] = func(m *Machine, self, sel uint32) {
		if p := m.Arg(3); p != 0 {
			m.w32(p, 0)
		}
		if p := m.Arg(4); p != 0 {
			m.w32(p, offline(m))
		}
		m.Ret(0)
	}
	connStart := func(m *Machine, self, delegate uint32) {
		// fail on the next frame, as an offline device would
		if delegate != 0 && o.respondsTo(o.isa(delegate), "connection:didFailWithError:") {
			o.retain(delegate)
			e := offline(m)
			o.retain(e)
			m.later = append(m.later, delayed{at: m.clock() + 0.05, target: delegate, sel: "connection:didFailWithError:", arg: self, arg2: e, nargs: 2})
		}
	}
	conn.class["connectionWithRequest:delegate:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(conn.cls)
		o.retain(p)
		connStart(m, p, m.Arg(3))
		m.Ret(auto(p))
	}
	conn.inst["initWithRequest:delegate:"] = func(m *Machine, self, sel uint32) {
		o.retain(self)
		connStart(m, self, m.Arg(3))
		m.Ret(self)
	}
	conn.inst["initWithRequest:delegate:startImmediately:"] = conn.inst["initWithRequest:delegate:"]
	conn.inst["start"] = func(m *Machine, self, sel uint32) {}
	conn.inst["cancel"] = func(m *Machine, self, sel uint32) {}
	conn.inst["scheduleInRunLoop:forMode:"] = func(m *Machine, self, sel uint32) {}
	cache := o.defineHost("NSURLCache", "NSObject", 4)
	cache.inst["initWithMemoryCapacity:diskCapacity:diskPath:"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	cache.class["setSharedURLCache:"] = func(m *Machine, self, sel uint32) {}
	cache.class["sharedURLCache"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.alloc(cache.cls))) }
	cache.inst["removeAllCachedResponses"] = func(m *Machine, self, sel uint32) {}
	cache.inst["cachedResponseForRequest:"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	u := o.hosts["NSURL"]
	part := func(f func(s string) string) Method {
		return func(m *Machine, self, sel uint32) {
			x, _ := o.state[self].(*nsURL)
			if x == nil {
				m.Ret(0)
				return
			}
			r := f(x.s)
			if r == "" {
				m.Ret(0)
				return
			}
			m.Ret(auto(o.newString(r)))
		}
	}
	u.inst["query"] = part(func(s string) string {
		if i := strings.IndexByte(s, '?'); i >= 0 {
			s = s[i+1:]
			if j := strings.IndexByte(s, '#'); j >= 0 {
				s = s[:j]
			}
			return s
		}
		return ""
	})
	u.inst["fragment"] = part(func(s string) string {
		if i := strings.IndexByte(s, '#'); i >= 0 {
			return s[i+1:]
		}
		return ""
	})
	u.inst["resourceSpecifier"] = part(func(s string) string {
		if i := strings.IndexByte(s, ':'); i >= 0 {
			return s[i+1:]
		}
		return s
	})
	u.inst["standardizedURL"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	u.inst["URLByDeletingLastPathComponent"] = func(m *Machine, self, sel uint32) {
		x, _ := o.state[self].(*nsURL)
		if x == nil {
			m.Ret(0)
			return
		}
		s := strings.TrimSuffix(x.s, "/")
		if i := strings.LastIndexByte(s, '/'); i >= 0 {
			s = s[:i]
		}
		m.Ret(auto(o.newURL(s, x.file)))
	}
	// reachability: never reachable
	reg("_SCNetworkReachabilityCreateWithName", func(m *Machine) { m.Ret(o.newData(nil, false)) })
	reg("_SCNetworkReachabilityCreateWithAddress", m.importFn("_SCNetworkReachabilityCreateWithName"))
	reg("_SCNetworkReachabilityGetFlags", func(m *Machine) { m.w32(m.Arg(1), 0); m.Ret(1) })
	for _, n := range []string{"_SCNetworkReachabilitySetCallback", "_SCNetworkReachabilityScheduleWithRunLoop", "_SCNetworkReachabilityUnscheduleFromRunLoop"} {
		reg(n, func(m *Machine) { m.Ret(1) })
	}
	// ---- strings from bytes ----
	str := o.hosts["NSString"]
	str.inst["initWithBytesNoCopy:length:encoding:freeWhenDone:"] = str.inst["initWithBytes:length:encoding:"]
	obj := o.hosts["NSObject"]
	obj.inst["setValue:forKey:"] = func(m *Machine, self, sel uint32) { m.setValueForKey(self, o.str(m.Arg(3)), m.Arg(2)) }
	// setValuesForKeysWithDictionary: setValue:forKey: for each entry
	// (NSNull as nil), so a dictionary's own setValue:forKey: is used
	obj.inst["setValuesForKeysWithDictionary:"] = func(m *Machine, self, sel uint32) {
		d := o.dict(m.Arg(2))
		if d == nil {
			return
		}
		null, _ := o.msgSend(o.hosts["NSNull"].cls, "null")
		for _, k := range append([]uint32(nil), d.keys...) {
			v := d.vals[o.keyOf(k)]
			if v == null {
				v = 0
			}
			o.msgSend(self, "setValue:forKey:", v, k)
		}
	}
	vc := o.hosts["UIViewController"]
	vc.inst["wantsFullScreenLayout"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	// ---- Security (keychain): empty ----
	reg("_SecItemCopyMatching", func(m *Machine) { m.Ret(uint32(0xffff9d70)) }) // errSecItemNotFound (-25300)
	reg("_SecItemAdd", func(m *Machine) { m.Ret(0) })
	reg("_SecItemUpdate", func(m *Machine) { m.Ret(0) })
	reg("_SecItemDelete", func(m *Machine) { m.Ret(0) })
}

func fmtUUID(n uint32) string {
	const hex = "0123456789ABCDEF"
	b := make([]byte, 0, 36)
	for i := 0; i < 32; i++ {
		if i == 8 || i == 12 || i == 16 || i == 20 {
			b = append(b, '-')
		}
		b = append(b, hex[(n>>(uint(i%8)*4))&15])
	}
	return string(b)
}
