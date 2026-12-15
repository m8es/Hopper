package ios

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/json"
	"hash"
	"math"
	"strconv"
	"strings"
)

// More of the runtime newer apps lean on: ARC entry points, Grand Central
// Dispatch (one thread: async work runs on a later frame), locks, operation
// queues, subscripting, JSON and property-list serialization, and odds and
// ends of libc and CommonCrypto.

const blockSel = "\x00block" // a delayed entry whose target is a block to call

func init() { extraRegistrations = append(extraRegistrations, registerRuntime2) }

func registerRuntime2(m *Machine) {
	o := m.objc
	auto := o.autorelease
	reg := m.Register
	// ---- ARC ----
	reg("_objc_retainAutoreleaseReturnValue", func(m *Machine) { m.Ret(auto(o.retain(m.Arg(0)))) })
	reg("_objc_retainAutoreleasedReturnValue", func(m *Machine) { m.Ret(o.retain(m.Arg(0))) })
	reg("_objc_unsafeClaimAutoreleasedReturnValue", func(m *Machine) { m.Ret(m.Arg(0)) })
	reg("_objc_retainBlock", func(m *Machine) { m.Ret(o.copyBlock(m.Arg(0))) })
	reg("_objc_loadWeakRetained", func(m *Machine) { m.Ret(o.retain(m.r32(m.Arg(0)))) })
	reg("_objc_loadWeak", func(m *Machine) { m.Ret(m.r32(m.Arg(0))) })
	store := func(m *Machine) { m.w32(m.Arg(0), m.Arg(1)); m.Ret(m.Arg(1)) }
	reg("_objc_storeWeak", store)
	reg("_objc_initWeak", store)
	reg("_objc_destroyWeak", func(m *Machine) { m.w32(m.Arg(0), 0) })
	reg("_objc_copyWeak", func(m *Machine) { m.w32(m.Arg(0), m.r32(m.Arg(1))) })
	reg("_objc_moveWeak", func(m *Machine) { m.w32(m.Arg(0), m.r32(m.Arg(1))); m.w32(m.Arg(1), 0) })
	setProp := func(cp bool) HostFunc {
		return func(m *Machine) {
			// (self, _cmd, newValue, offset)
			self, v, off := m.Arg(0), m.Arg(2), m.Arg(3)
			if cp && v != 0 {
				v, _ = o.msgSend(v, "copy")
			} else {
				o.retain(v)
			}
			old := m.r32(self + off)
			m.w32(self+off, v)
			o.release(old)
		}
	}
	reg("_objc_setProperty_nonatomic", setProp(false))
	reg("_objc_setProperty_atomic", setProp(false))
	reg("_objc_setProperty_nonatomic_copy", setProp(true))
	reg("_objc_setProperty_atomic_copy", setProp(true))
	reg("_objc_alloc", func(m *Machine) { r, _ := o.msgSend(m.Arg(0), "alloc"); m.Ret(r) })
	reg("_objc_alloc_init", func(m *Machine) {
		r, _ := o.msgSend(m.Arg(0), "alloc")
		r, _ = o.msgSend(r, "init")
		m.Ret(r)
	})
	reg("_objc_opt_class", func(m *Machine) { r, _ := o.msgSend(m.Arg(0), "class"); m.Ret(r) })
	reg("_objc_opt_new", func(m *Machine) { r, _ := o.msgSend(m.Arg(0), "new"); m.Ret(r) })
	reg("_objc_opt_self", func(m *Machine) { m.Ret(m.Arg(0)) })
	reg("_objc_opt_isKindOfClass", func(m *Machine) { r, _ := o.msgSend(m.Arg(0), "isKindOfClass:", m.Arg(1)); m.Ret(r) })
	reg("_objc_opt_respondsToSelector", func(m *Machine) {
		r, _ := o.msgSend(m.Arg(0), "respondsToSelector:", m.Arg(1))
		m.Ret(r)
	})

	// ---- Grand Central Dispatch, on one thread ----
	queues := map[uint32]bool{}
	mainQ := m.malloc(16)
	globalQ := m.malloc(16)
	queues[mainQ], queues[globalQ] = true, true
	dataSymbols["__dispatch_main_q"] = func(m *Machine) uint32 { return mainQ }
	reg("_dispatch_get_main_queue", func(m *Machine) { m.Ret(mainQ) })
	reg("_dispatch_get_global_queue", func(m *Machine) { m.Ret(globalQ) })
	reg("_dispatch_get_current_queue", func(m *Machine) { m.Ret(mainQ) })
	reg("_dispatch_queue_create", func(m *Machine) { q := m.malloc(16); queues[q] = true; m.Ret(q) })
	for _, n := range []string{"_dispatch_retain", "_dispatch_release", "_dispatch_set_target_queue", "_dispatch_suspend", "_dispatch_resume",
		"_dispatch_queue_set_specific", "_dispatch_source_cancel"} {
		reg(n, func(m *Machine) {})
	}
	later := func(m *Machine, block uint32, delay float64) {
		b := o.copyBlock(block)
		m.later = append(m.later, delayed{at: m.clock() + delay, target: b, sel: blockSel})
	}
	reg("_dispatch_async", func(m *Machine) { later(m, m.Arg(1), 0) })
	reg("_dispatch_barrier_async", func(m *Machine) { later(m, m.Arg(1), 0) })
	reg("_dispatch_sync", func(m *Machine) { o.callBlock(m.Arg(1)) })
	reg("_dispatch_barrier_sync", func(m *Machine) { o.callBlock(m.Arg(1)) })
	reg("_dispatch_async_f", func(m *Machine) { m.Call(m.Arg(2), m.Arg(1)) })
	reg("_dispatch_sync_f", func(m *Machine) { m.Call(m.Arg(2), m.Arg(1)) })
	reg("_dispatch_once", func(m *Machine) {
		if pred := m.Arg(0); m.r32(pred) == 0 {
			m.w32(pred, 0xffffffff)
			o.callBlock(m.Arg(1))
		}
	})
	reg("_dispatch_once_f", func(m *Machine) {
		if pred := m.Arg(0); m.r32(pred) == 0 {
			m.w32(pred, 0xffffffff)
			m.Call(m.Arg(2), m.Arg(1))
		}
	})
	// dispatch_time(when, delta): nanoseconds on the emulated clock
	reg("_dispatch_time", func(m *Machine) {
		base := uint64(m.Arg(0)) | uint64(m.Arg(1))<<32
		delta := int64(uint64(m.Arg(2)) | uint64(m.Arg(3))<<32)
		if base == 0 {
			base = uint64(m.clock() * 1e9)
		}
		m.Ret64(uint64(int64(base) + delta))
	})
	reg("_dispatch_walltime", m.importFn("_dispatch_time"))
	reg("_dispatch_after", func(m *Machine) {
		// (dispatch_time_t when [r0,r1], queue r2, block r3)
		when := uint64(m.Arg(0)) | uint64(m.Arg(1))<<32
		d := float64(when)/1e9 - m.clock()
		if when == math.MaxUint64 {
			return
		}
		later(m, m.Arg(3), max(d, 0))
	})
	reg("_dispatch_group_create", func(m *Machine) { m.Ret(m.malloc(16)) })
	reg("_dispatch_group_async", func(m *Machine) { later(m, m.Arg(2), 0) })
	reg("_dispatch_group_notify", func(m *Machine) { later(m, m.Arg(2), 0.001) })
	reg("_dispatch_group_wait", func(m *Machine) { m.Ret(0) })
	reg("_dispatch_group_enter", func(m *Machine) {})
	reg("_dispatch_group_leave", func(m *Machine) {})
	reg("_dispatch_queue_get_label", func(m *Machine) { m.Ret(m.objc.constCString("com.apple.main-thread")) })
	reg("_dispatch_get_specific", func(m *Machine) { m.Ret(0) })
	reg("_dispatch_source_create", func(m *Machine) { m.Ret(m.malloc(32)) })
	reg("_dispatch_source_set_timer", func(m *Machine) {})
	reg("_dispatch_source_set_event_handler", func(m *Machine) {})
	reg("_dispatch_apply", func(m *Machine) {
		for i := uint32(0); i < m.Arg(0); i++ {
			o.callBlock(m.Arg(2), i)
		}
	})

	// ---- locks: one thread, so they always succeed ----
	for _, cls := range []string{"NSLock", "NSRecursiveLock", "NSCondition", "NSConditionLock"} {
		l := o.defineHost(cls, "NSObject", 4)
		for _, s := range []string{"lock", "unlock", "signal", "broadcast", "wait", "setName:", "lockWhenCondition:", "unlockWithCondition:"} {
			l.inst[s] = func(m *Machine, self, sel uint32) {}
		}
		for _, s := range []string{"tryLock", "lockBeforeDate:", "waitUntilDate:", "tryLockWhenCondition:"} {
			l.inst[s] = func(m *Machine, self, sel uint32) { m.Ret(1) }
		}
		l.inst["initWithCondition:"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	}
	reg("_pthread_mutex_trylock", func(m *Machine) { m.Ret(0) })

	// ---- operation queues: operations run on a later frame ----
	oq := o.defineHost("NSOperationQueue", "NSObject", 4)
	op := o.defineHost("NSOperation", "NSObject", 4)
	bop := o.defineHost("NSBlockOperation", "NSOperation", 4)
	o.defineHost("NSInvocationOperation", "NSOperation", 4)
	var mainQueue uint32
	oq.class["mainQueue"] = func(m *Machine, self, sel uint32) {
		if mainQueue == 0 {
			mainQueue = o.alloc(oq.cls)
			o.refs[mainQueue] = 1 << 30
		}
		m.Ret(mainQueue)
	}
	oq.class["currentQueue"] = oq.class["mainQueue"]
	oq.inst["addOperation:"] = func(m *Machine, self, sel uint32) {
		opObj := o.retain(m.Arg(2))
		m.later = append(m.later, delayed{at: m.clock(), target: opObj, sel: "start"})
	}
	oq.inst["addOperationWithBlock:"] = func(m *Machine, self, sel uint32) { later(m, m.Arg(2), 0) }
	oq.inst["addOperations:waitUntilFinished:"] = func(m *Machine, self, sel uint32) {
		for _, it := range o.array(m.Arg(2)).items {
			o.msgSend(self, "addOperation:", it)
		}
	}
	for _, s := range []string{"setMaxConcurrentOperationCount:", "cancelAllOperations", "waitUntilAllOperationsAreFinished", "setSuspended:", "setName:"} {
		oq.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	oq.inst["operationCount"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	oq.inst["operations"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(nil, false))) }
	type opState struct {
		cancelled, finished, executing bool
		blocks                         []uint32
		completion                     uint32
	}
	ost := func(self uint32) *opState {
		if s, ok := o.state[self].(*opState); ok {
			return s
		}
		s := &opState{}
		o.state[self] = s
		return s
	}
	op.inst["start"] = func(m *Machine, self, sel uint32) {
		s := ost(self)
		if s.cancelled || s.finished {
			return
		}
		s.executing = true
		o.msgSend(self, "main")
		s.executing, s.finished = false, true
		if s.completion != 0 {
			o.callBlock(s.completion)
		}
	}
	op.inst["main"] = func(m *Machine, self, sel uint32) {
		for _, b := range ost(self).blocks {
			o.callBlock(b)
		}
	}
	op.inst["cancel"] = func(m *Machine, self, sel uint32) { ost(self).cancelled = true }
	op.inst["isCancelled"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(ost(self).cancelled)) }
	op.inst["isFinished"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(ost(self).finished)) }
	op.inst["isExecuting"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(ost(self).executing)) }
	op.inst["isConcurrent"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	op.inst["isReady"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	op.inst["setCompletionBlock:"] = func(m *Machine, self, sel uint32) { ost(self).completion = o.copyBlock(m.Arg(2)) }
	op.inst["setQueuePriority:"] = func(m *Machine, self, sel uint32) {}
	op.inst["setThreadPriority:"] = func(m *Machine, self, sel uint32) {}
	op.inst["addDependency:"] = func(m *Machine, self, sel uint32) {}
	op.inst["waitUntilFinished"] = func(m *Machine, self, sel uint32) {}
	bop.class["blockOperationWithBlock:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(self)
		ost(p).blocks = []uint32{o.copyBlock(m.Arg(2))}
		m.Ret(auto(p))
	}
	bop.inst["addExecutionBlock:"] = func(m *Machine, self, sel uint32) {
		s := ost(self)
		s.blocks = append(s.blocks, o.copyBlock(m.Arg(2)))
	}

	// ---- key-value coding on defaults reads the stored values ----
	ud := o.hosts["NSUserDefaults"]
	ud.inst["valueForKey:"] = func(m *Machine, self, sel uint32) { r, _ := o.msgSend(self, "objectForKey:", m.Arg(2)); m.Ret(r) }
	ud.inst["setValue:forKey:"] = func(m *Machine, self, sel uint32) {
		if m.Arg(2) == 0 {
			o.msgSend(self, "removeObjectForKey:", m.Arg(3))
			return
		}
		o.msgSend(self, "setObject:forKey:", m.Arg(2), m.Arg(3))
	}

	// dictionaries made from property lists answered mutation on older
	// iOS (Core Foundation did not check), and apps rely on it
	nsd := o.hosts["NSDictionary"]
	nsd.inst["setObject:forKey:"] = func(m *Machine, self, sel uint32) {
		if m.Arg(2) == 0 || m.Arg(3) == 0 {
			return
		}
		o.dictSet(o.dict(self), m.Arg(3), m.Arg(2))
	}
	nsd.inst["removeObjectForKey:"] = func(m *Machine, self, sel uint32) { o.dictRemove(o.dict(self), m.Arg(2)) }
	nsa := o.hosts["NSArray"]
	nsa.inst["addObject:"] = func(m *Machine, self, sel uint32) {
		if m.Arg(2) != 0 {
			a := o.array(self)
			a.items = append(a.items, o.retain(m.Arg(2)))
		}
	}

	// ---- subscripting ----
	dict := o.hosts["NSDictionary"]
	dict.inst["objectForKeyedSubscript:"] = func(m *Machine, self, sel uint32) { m.Ret(o.dictGet(self, m.Arg(2))) }
	o.hosts["NSMutableDictionary"].inst["setObject:forKeyedSubscript:"] = func(m *Machine, self, sel uint32) {
		if m.Arg(2) == 0 {
			o.dictRemove(o.dict(self), m.Arg(3))
			return
		}
		o.dictSet(o.dict(self), m.Arg(3), m.Arg(2))
	}
	arr := o.hosts["NSArray"]
	arr.inst["objectAtIndexedSubscript:"] = func(m *Machine, self, sel uint32) {
		r, _ := o.msgSend(self, "objectAtIndex:", m.Arg(2))
		m.Ret(r)
	}
	o.hosts["NSMutableArray"].inst["setObject:atIndexedSubscript:"] = func(m *Machine, self, sel uint32) {
		n := uint32(len(o.array(self).items))
		if m.Arg(3) >= n {
			o.msgSend(self, "addObject:", m.Arg(2))
			return
		}
		o.msgSend(self, "replaceObjectAtIndex:withObject:", m.Arg(3), m.Arg(2))
	}
	set := o.hosts["NSSet"]
	initSet := func(self uint32, items []uint32) {
		a := &nsArray{mutable: o.isKindName(self, "NSMutableSet")}
		seen := map[string]bool{}
		for _, it := range items {
			if k := o.keyOf(it); !seen[k] {
				seen[k] = true
				a.items = append(a.items, o.retain(it))
			}
		}
		o.state[self] = a
	}
	set.inst["initWithArray:"] = func(m *Machine, self, sel uint32) { initSet(self, o.array(m.Arg(2)).items); m.Ret(self) }
	set.inst["initWithSet:"] = set.inst["initWithArray:"]
	set.inst["initWithObjects:"] = func(m *Machine, self, sel uint32) {
		var items []uint32
		for i := 2; i < 64; i++ {
			v := m.Arg(i)
			if v == 0 {
				break
			}
			items = append(items, v)
		}
		initSet(self, items)
		m.Ret(self)
	}
	set.inst["initWithObjects:count:"] = func(m *Machine, self, sel uint32) {
		var items []uint32
		for i := uint32(0); i < m.Arg(3); i++ {
			items = append(items, m.r32(m.Arg(2)+4*i))
		}
		initSet(self, items)
		m.Ret(self)
	}
	o.hosts["NSObject"].class["instanceMethodForSelector:"] = func(m *Machine, self, sel uint32) {
		name := o.selName(m.Arg(2))
		im, ok := o.lookup(self, name, m.Arg(2))
		if ok && im.guest != 0 {
			m.Ret(im.guest)
			return
		}
		if ok {
			m.Ret(o.impAddress(im, name))
			return
		}
		m.Ret(m.stubFor("_objc_msgSend"))
	}
	o.hosts["NSObject"].class["methodForSelector:"] = func(m *Machine, self, sel uint32) {
		im, ok := o.lookup(o.isa(self), o.selName(m.Arg(2)), m.Arg(2))
		if ok && im.guest != 0 {
			m.Ret(im.guest)
			return
		}
		m.Ret(m.stubFor("_objc_msgSend"))
	}
	// StoreKit: purchases are unavailable
	skq := o.defineHost("SKPaymentQueue", "NSObject", 4)
	var skShared uint32
	skq.class["defaultQueue"] = func(m *Machine, self, sel uint32) {
		if skShared == 0 {
			skShared = o.alloc(skq.cls)
			o.refs[skShared] = 1 << 30
		}
		m.Ret(skShared)
	}
	skq.class["canMakePayments"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	for _, s := range []string{"addTransactionObserver:", "removeTransactionObserver:", "addPayment:", "finishTransaction:", "restoreCompletedTransactions"} {
		skq.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	skq.inst["transactions"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(nil, false))) }
	skr := o.defineHost("SKProductsRequest", "NSObject", 4)
	skr.inst["initWithProductIdentifiers:"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	for _, s := range []string{"setDelegate:", "start", "cancel"} {
		skr.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	// UIWebView: no web engine; scripts return empty strings
	web := o.defineHost("UIWebView", "UIView", 4)
	web.inst["stringByEvaluatingJavaScriptFromString:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newString(""))) }
	for _, s := range []string{"loadRequest:", "loadHTMLString:baseURL:", "loadData:MIMEType:textEncodingName:baseURL:", "setDelegate:",
		"setScalesPageToFit:", "stopLoading", "reload", "goBack", "goForward", "setDataDetectorTypes:", "setAllowsInlineMediaPlayback:",
		"setMediaPlaybackRequiresUserAction:"} {
		web.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	web.inst["isLoading"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	web.inst["canGoBack"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	web.inst["canGoForward"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	web.inst["scrollView"] = func(m *Machine, self, sel uint32) { m.Ret(0) }

	// ---- NSTimer, the init form ----
	tm := o.hosts["NSTimer"]
	tm.inst["initWithFireDate:interval:target:selector:userInfo:repeats:"] = func(m *Machine, self, sel uint32) {
		// (date, interval[double], target, sel, userInfo, repeats): Apple's
		// armv7 ABI doesn't align the double, so it is in r3 and the first
		// stack word, and the rest follow it (Brave's page timers)
		interval := m.ArgD(3)
		t, _ := o.msgSend(o.hosts["NSTimer"].cls, "timerWithTimeInterval:target:selector:userInfo:repeats:",
			uint32(math.Float64bits(interval)), uint32(math.Float64bits(interval)>>32), m.Arg(5), m.Arg(6), m.Arg(7), m.Arg(8))
		o.release(self)
		if fire := m.Arg(2); fire != 0 {
			if ts, ok := o.state[t].(*nsTimer); ok {
				ts.fire = o.date(fire).Sub(m.start).Seconds()
			}
		}
		m.Ret(o.retain(t))
	}

	// ---- JSON and property lists ----
	js := o.defineHost("NSJSONSerialization", "NSObject", 4)
	js.class["JSONObjectWithData:options:error:"] = func(m *Machine, self, sel uint32) {
		var v any
		d := json.NewDecoder(strings.NewReader(string(o.dataBytes(m.Arg(2)))))
		d.UseNumber()
		if err := d.Decode(&v); err != nil {
			if p := m.Arg(4); p != 0 {
				e, _ := o.msgSend(o.hosts["NSError"].cls, "errorWithDomain:code:userInfo:", auto(o.newString("NSCocoaErrorDomain")), 3840, 0)
				m.w32(p, e)
			}
			m.Ret(0)
			return
		}
		m.Ret(auto(o.fromGo(jsonToPlist(v), m.Arg(3)&1 != 0)))
	}
	js.class["isValidJSONObject:"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	js.class["dataWithJSONObject:options:error:"] = func(m *Machine, self, sel uint32) {
		b, err := json.Marshal(o.toGo(m.Arg(2)))
		if err != nil {
			m.Ret(0)
			return
		}
		m.Ret(auto(o.newData(b, false)))
	}
	ps := o.defineHost("NSPropertyListSerialization", "NSObject", 4)
	parse := func(m *Machine, data, opt, fmtp uint32) uint32 {
		v, err := ParsePlist(o.dataBytes(data))
		if err != nil {
			return 0
		}
		if fmtp != 0 {
			m.w32(fmtp, 100) // XML
		}
		return auto(o.fromGo(v, opt != 0))
	}
	ps.class["propertyListFromData:mutabilityOption:format:errorDescription:"] = func(m *Machine, self, sel uint32) {
		m.Ret(parse(m, m.Arg(2), m.Arg(3), m.Arg(4)))
	}
	ps.class["propertyListWithData:options:format:error:"] = ps.class["propertyListFromData:mutabilityOption:format:errorDescription:"]
	ps.class["dataFromPropertyList:format:errorDescription:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newData(m.encodePlist(m.Arg(2)), false)))
	}
	ps.class["dataWithPropertyList:format:options:error:"] = ps.class["dataFromPropertyList:format:errorDescription:"]
	ps.class["propertyList:isValidForFormat:"] = func(m *Machine, self, sel uint32) { m.Ret(1) }

	// ---- NSDecimalNumber: kept as a double ----
	dn := o.defineHost("NSDecimalNumber", "NSNumber", 4)
	dn.class["decimalNumberWithString:"] = func(m *Machine, self, sel uint32) {
		f, _ := strconv.ParseFloat(strings.TrimSpace(o.str(m.Arg(2))), 64)
		m.Ret(auto(o.newNumber(nsNumber{kind: 'f', f: f})))
	}
	dn.class["zero"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newNumber(nsNumber{kind: 'f'}))) }
	dn.class["one"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newNumber(nsNumber{kind: 'f', f: 1}))) }

	// ---- libc odds and ends ----
	reg("___udivsi3", func(m *Machine) {
		if m.Arg(1) == 0 {
			m.Ret(0)
			return
		}
		m.Ret(m.Arg(0) / m.Arg(1))
	})
	reg("___divsi3", func(m *Machine) {
		if m.Arg(1) == 0 {
			m.Ret(0)
			return
		}
		m.Ret(uint32(int32(m.Arg(0)) / int32(m.Arg(1))))
	})
	reg("___umodsi3", func(m *Machine) {
		if m.Arg(1) == 0 {
			m.Ret(0)
			return
		}
		m.Ret(m.Arg(0) % m.Arg(1))
	})
	reg("___modsi3", func(m *Machine) {
		if m.Arg(1) == 0 {
			m.Ret(0)
			return
		}
		m.Ret(uint32(int32(m.Arg(0)) % int32(m.Arg(1))))
	})
	a64 := func(m *Machine, i int) uint64 { return uint64(m.Arg(i)) | uint64(m.Arg(i+1))<<32 }
	// the divide-and-remainder helpers: quotient returned, remainder through
	// the pointer (32-bit: r2; 64-bit: the stack after the two pairs);
	// division by zero gives 0 and 0, as the others here do
	reg("___udivmodsi4", func(m *Machine) {
		a, b, q, r := m.Arg(0), m.Arg(1), uint32(0), uint32(0)
		if b != 0 {
			q, r = a/b, a%b
		}
		if p := m.Arg(2); p != 0 {
			m.w32(p, r)
		}
		m.Ret(q)
	})
	reg("___divmodsi4", func(m *Machine) {
		a, b, q, r := int32(m.Arg(0)), int32(m.Arg(1)), int32(0), int32(0)
		if b != 0 && !(a == math.MinInt32 && b == -1) {
			q, r = a/b, a%b
		} else if b == -1 {
			q = a // MinInt32 / -1 overflows to itself
		}
		if p := m.Arg(2); p != 0 {
			m.w32(p, uint32(r))
		}
		m.Ret(uint32(q))
	})
	reg("___udivmoddi4", func(m *Machine) {
		a, b, q, r := a64(m, 0), a64(m, 2), uint64(0), uint64(0)
		if b != 0 {
			q, r = a/b, a%b
		}
		if p := m.Arg(4); p != 0 {
			m.w64(p, r)
		}
		m.Ret64(q)
	})
	reg("___divmoddi4", func(m *Machine) {
		a, b, q, r := int64(a64(m, 0)), int64(a64(m, 2)), int64(0), int64(0)
		if b != 0 && !(a == math.MinInt64 && b == -1) {
			q, r = a/b, a%b
		} else if b == -1 {
			q = a
		}
		if p := m.Arg(4); p != 0 {
			m.w64(p, uint64(r))
		}
		m.Ret64(uint64(q))
	})
	reg("___moddi3", func(m *Machine) {
		a, b := int64(a64(m, 0)), int64(a64(m, 2))
		if b == 0 {
			m.Ret64(0)
			return
		}
		m.Ret64(uint64(a % b))
	})
	reg("___umoddi3", func(m *Machine) {
		a, b := a64(m, 0), a64(m, 2)
		if b == 0 {
			m.Ret64(0)
			return
		}
		m.Ret64(a % b)
	})
	reg("___divdi3", func(m *Machine) {
		a, b := int64(a64(m, 0)), int64(a64(m, 2))
		if b == 0 {
			m.Ret64(0)
			return
		}
		m.Ret64(uint64(a / b))
	})
	reg("___udivdi3", func(m *Machine) {
		a, b := a64(m, 0), a64(m, 2)
		if b == 0 {
			m.Ret64(0)
			return
		}
		m.Ret64(a / b)
	})
	reg("_if_nametoindex", func(m *Machine) { m.Ret(0) })
	reg("_if_indextoname", func(m *Machine) { m.Ret(0) })

	// ---- CommonCrypto: HMAC; CCCrypt reports failure (nothing to decrypt) ----
	reg("_CCHmac", func(m *Machine) {
		// (alg, key, keyLen, data, dataLen, macOut)
		var h func() hash.Hash
		n := uint32(20)
		switch m.Arg(0) {
		case 1:
			h, n = md5.New, 16
		case 2:
			h, n = sha256.New, 32
		default:
			h = sha1.New
		}
		mac := hmac.New(h, append([]byte(nil), m.bytes(m.Arg(1), m.Arg(2))...))
		mac.Write(m.bytes(m.Arg(3), m.Arg(4)))
		copy(m.bytes(m.Arg(5), n), mac.Sum(nil))
	})
	reg("_CCCrypt", func(m *Machine) { m.Ret(uint32(0xfffffffd) - 4300 + 3) }) // kCCDecodeError-ish failure

	// ---- things that are absent on this device ----
	asi := o.defineHost("ASIdentifierManager", "NSObject", 4)
	var asiShared uint32
	asi.class["sharedManager"] = func(m *Machine, self, sel uint32) {
		if asiShared == 0 {
			asiShared = o.alloc(asi.cls)
			o.refs[asiShared] = 1 << 30
		}
		m.Ret(asiShared)
	}
	asi.inst["isAdvertisingTrackingEnabled"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	asi.inst["advertisingIdentifier"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	cap := o.defineHost("AVCaptureDevice", "NSObject", 4)
	cap.class["authorizationStatusForMediaType:"] = func(m *Machine, self, sel uint32) { m.Ret(1) } // restricted
	cap.class["devicesWithMediaType:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(nil, false))) }
	cap.class["defaultDeviceWithMediaType:"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	cap.class["requestAccessForMediaType:completionHandler:"] = func(m *Machine, self, sel uint32) {
		b := o.copyBlock(m.Arg(3))
		m.later = append(m.later, delayed{at: m.clock(), target: b, sel: blockSel})
	}
	nsb := o.defineHost("NSNetServiceBrowser", "NSObject", 4)
	for _, s := range []string{"setDelegate:", "searchForServicesOfType:inDomain:", "stop", "scheduleInRunLoop:forMode:", "searchForBrowsableDomains"} {
		nsb.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	view := o.hosts["UIView"]
	view.inst["setGestureRecognizers:"] = func(m *Machine, self, sel uint32) {
		for _, g := range o.array(m.Arg(2)).items {
			o.msgSend(self, "addGestureRecognizer:", g)
		}
	}
	reg("_alGetListenerf", func(m *Machine) { m.setF32(m.Arg(1), 1) })
	reg("_alGetListenerfv", func(m *Machine) {})
	reg("_alGetListener3f", func(m *Machine) {})

	// UIAlertView: shown as nothing; the cancel button (or the first button)
	// is "pressed" so apps waiting on an answer carry on. Unity plugins
	// (Prime31 Etcetera) pause the player while an alert is up and resume
	// it from the delegate, so the answer must come however the delegate was
	// set. The alert's text goes to the log.
	alert := o.defineHost("UIAlertView", "UIView", 4)
	type alertState struct {
		delegate, title, message uint32
		buttons                  []uint32
	}
	stateOf := func(self uint32) *alertState {
		st, _ := o.state[self+3].(*alertState)
		if st == nil {
			st = &alertState{}
			o.state[self+3] = st
		}
		return st
	}
	alert.inst["initWithTitle:message:delegate:cancelButtonTitle:otherButtonTitles:"] = func(m *Machine, self, sel uint32) {
		title, msg, del := m.Arg(2), m.Arg(3), m.Arg(4)
		o.initView(self)
		st := &alertState{delegate: del, title: o.retain(title), message: o.retain(msg)}
		if c := m.Arg(5); c != 0 {
			st.buttons = append(st.buttons, o.retain(c))
		}
		if b := m.Arg(6); b != 0 { // the first of a nil-terminated list
			st.buttons = append(st.buttons, o.retain(b))
			for a := (&varargs{m: m, idx: 7}); ; {
				x := a.word()
				if x == 0 || len(st.buttons) > 16 {
					break
				}
				st.buttons = append(st.buttons, o.retain(x))
			}
		}
		o.state[self+3] = st
		m.Ret(self)
	}
	alert.inst["setDelegate:"] = func(m *Machine, self, sel uint32) { stateOf(self).delegate = m.Arg(2) }
	alert.inst["delegate"] = func(m *Machine, self, sel uint32) { m.Ret(stateOf(self).delegate) }
	alert.inst["setTitle:"] = func(m *Machine, self, sel uint32) { stateOf(self).title = o.retain(m.Arg(2)) }
	alert.inst["setMessage:"] = func(m *Machine, self, sel uint32) { stateOf(self).message = o.retain(m.Arg(2)) }
	alert.inst["title"] = func(m *Machine, self, sel uint32) { m.Ret(stateOf(self).title) }
	alert.inst["message"] = func(m *Machine, self, sel uint32) { m.Ret(stateOf(self).message) }
	alert.inst["show"] = func(m *Machine, self, sel uint32) {
		st := stateOf(self)
		m.Log("ios: alert %q: %q (answered with its first button)", o.str(st.title), o.str(st.message))
		if st.delegate == 0 {
			return
		}
		if o.respondsTo(o.isa(st.delegate), "alertView:clickedButtonAtIndex:") {
			o.retain(st.delegate)
			o.retain(self)
			m.later = append(m.later, delayed{at: m.clock() + 0.1, target: st.delegate, sel: "alertView:clickedButtonAtIndex:", arg: self, arg2: 0, nargs: 2})
		}
	}
	for _, s := range []string{"dismissWithClickedButtonIndex:animated:", "setAlertViewStyle:", "setCancelButtonIndex:"} {
		alert.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	alert.inst["addButtonWithTitle:"] = func(m *Machine, self, sel uint32) {
		st := stateOf(self)
		st.buttons = append(st.buttons, o.retain(m.Arg(2)))
		m.Ret(uint32(len(st.buttons) - 1))
	}
	alert.inst["numberOfButtons"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(max(1, len(stateOf(self).buttons)))) }
	alert.inst["buttonTitleAtIndex:"] = func(m *Machine, self, sel uint32) {
		st := stateOf(self)
		if i := int32(m.Arg(2)); i >= 0 && int(i) < len(st.buttons) {
			m.Ret(st.buttons[i])
			return
		}
		m.Ret(0)
	}
	alert.inst["cancelButtonIndex"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	alert.inst["isVisible"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	alert.inst["textFieldAtIndex:"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
}

// jsonToPlist converts decoded JSON (with json.Number) into the value
// types fromGo understands.
func jsonToPlist(v any) any {
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			v[k] = jsonToPlist(x)
		}
		return v
	case []any:
		for i, x := range v {
			v[i] = jsonToPlist(x)
		}
		return v
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i
		}
		f, _ := v.Float64()
		return f
	case nil:
		return nil
	}
	return v
}
