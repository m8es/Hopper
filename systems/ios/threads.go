package ios

// Threads, cooperatively. pthread_create makes a thread with its own
// stack and registers; it doesn't run at once. Other threads run in
// slices: after each frame, and whenever the running thread blocks
// (sleeping, waiting on a condition, a semaphore, a held mutex or a join,
// or yielding). A thread other than the main one that blocks gives up
// the processor where it stands and carries on from there in its next
// slice. Only one thread runs at a time, so apps that keep a worker
// thread looping (audio mixers, loaders) run, and their locks hold.

import (
	"math"
	"sync/atomic"
	"time"
	"unsafe"

	"leapemu/core/arm"
)

type gThread struct {
	id      uint32      // the pthread_t handle
	run     arm.Context // registers, flags and IT state where it stands
	d       [32]uint64
	fpscr   uint32
	started bool
	done    bool
	ret     uint32
	wake    float64 // clock time it sleeps until
	stack   uint32
	stackN  uint32 // its size
	joiner  bool
	detach  bool
	// signals sent to it, and the handlers it is in (signals.go)
	sigPending []uint32
	sigFrames  []sigFrame
	// waitAddr: it waits for something at that address (a semaphore,
	// condition or mutex) and does not run until it is woken there, or
	// until waitUntil
	waitAddr  uint32
	waitUntil float64
	name      string // as the app named it
	insns     uint64 // instructions it has run
	onCore    bool   // a processor is running it (cores.go)
	mainOnly  bool   // it calls what only the main processor may (the graphics card's): never on the helper
}

type mutexState struct {
	owner   uint32 // thread id holding it, 0 free
	count   int    // for recursive mutexes
	waiting bool   // another thread is waiting to take it
}

// Android's mutexes keep their state in their own word (a bionic
// pthread_mutex_t is one int), so that taking a free one, and letting go
// of one taken once, are done by a few instructions of the app's own kind
// (guestMutexLock, guestMutexUnlock) without leaving the translated code.
// The word: the owner's thread id >> 8 in bits 16-31 (0: free), bits
// 13-15 bionic's (the type and shared flags, kept as found), bit 12 set
// while another thread waits for it, and the times taken in bits 0-11.
const (
	mxCount   = 0xfff
	mxWaiters = 0x1000
	mxKeep    = 0xe000
)

// casWord changes the word at a from old to new if it is still old (the
// other processor's own code may change it meanwhile).
func (m *Machine) casWord(a, old, new uint32) bool {
	if !m.ok(a, 4) || a&3 != 0 {
		m.w32(a, new)
		return true
	}
	return atomic.CompareAndSwapUint32((*uint32)(unsafe.Pointer(&m.RAM[a])), old, new)
}

// mutexTake makes thread me the owner of the mutex at p, taken once,
// whatever it was (a wait given up on, or a condition's wait ending).
func (m *Machine) mutexTake(p, me uint32) {
	for {
		w := m.r32(p)
		if m.casWord(p, w, w&(mxKeep|mxWaiters)|me>>8<<16|1) {
			return
		}
	}
}

// mutexFree lets go of the mutex at p altogether, and wakes the threads
// that wait for it; it reports whether there were any.
func (m *Machine) mutexFree(p uint32) bool {
	for {
		w := m.r32(p)
		if m.casWord(p, w, w&mxKeep) {
			if w&mxWaiters != 0 {
				m.wakeWaiters(p)
				return true
			}
			return false
		}
	}
}

// mainRetake takes the mutex at p again for the main thread after a
// condition wait: as pthread_mutex_lock does, waiting while another
// thread has it. (It took it outright, and with a second processor the
// thread that had it could be inside it on the other one at that moment:
// two threads in Mono's loader at once.)
func (m *Machine) mainRetake(p uint32) {
	me := uint32(mainThreadID)
	var start time.Time
	for tries := 0; !m.givesUp(tries/10, &start); tries++ {
		w := m.r32(p)
		switch owner := w >> 16 << 8; {
		case owner == 0:
			if m.casWord(p, w, w&(mxKeep|mxWaiters)|me>>8<<16|1) {
				return
			}
			continue
		case owner == me>>8<<8:
			return
		}
		if w&mxWaiters == 0 && !m.casWord(p, w, w|mxWaiters) {
			continue
		}
		m.mainWaits()
		m.runThreads(100000)
	}
	m.mutexTake(p, me) // (rather than hang)
}

// givesUp says whether a wait that has had tries turns since start has
// gone on so long that nobody will end it. A turn is a millisecond of the
// app's time on one processor; with helpers it ends whenever one of them
// has finished a slice, so 2000 turns could pass in a few milliseconds
// while a loader held the lock, and the main thread then took it from the
// thread that was inside it (Blaze: Mono aborted, sooner the faster the
// PC). Then what counts is how long it really took.
func (m *Machine) givesUp(tries int, start *time.Time) bool {
	if m.Halt != "" {
		return true
	}
	if tries <= 2000 {
		return false
	}
	if m.helper == nil {
		return true
	}
	if start.IsZero() {
		*start = time.Now()
	}
	return time.Since(*start) > 10*time.Second
}

func (m *Machine) curThreadID() uint32 {
	if m.curThread == nil {
		return mainThreadID
	}
	return m.curThread.id
}

const mainThreadID = 0x1000

// workerStack is the size of each thread's stack but the main one's.
const workerStack = 512 << 10

// runThreads gives each other runnable thread a slice. budget is in
// instructions per thread.
func (m *Machine) runThreads(budget int) {
	if m.curThread == nil && len(m.javaQueue) > 0 {
		m.runJavaQueue()
	}
	if len(m.threads) == 0 || m.inThreadRun {
		return
	}
	m.inThreadRun = true
	defer func() { m.inThreadRun = false }()
	now := m.clock()
	for _, t := range append([]*gThread(nil), m.threads...) {
		if t.done || t.onCore || (t.wake > now || t.waitAddr != 0 && now < t.waitUntil) && len(t.sigPending) == 0 || m.Halt != "" {
			continue
		}
		t.waitAddr = 0
		m.runSlice(t, budget)
	}
	// forget finished threads nobody will join
	keep := m.threads[:0]
	for _, t := range m.threads {
		if !t.done || t.joiner {
			keep = append(keep, t)
		}
	}
	m.threads = keep
}

// runThreadsFor gives the other threads turns until d of host time has
// passed since start or none can run: a game loading on worker threads
// (Unity's level loads) gets the time the main thread leaves over.
func (m *Machine) runThreadsFor(start time.Time, d time.Duration) {
	for m.Halt == "" && time.Since(start) < d {
		now := m.clock()
		ready := false
		for _, t := range m.threads {
			if !t.done && !t.onCore && (t.wake <= now && (t.waitAddr == 0 || now >= t.waitUntil) || len(t.sigPending) > 0) {
				ready = true
				break
			}
		}
		if !ready {
			return
		}
		before := m.CPU.Insns
		m.runThreads(300000)
		if m.CPU.Insns == before {
			return
		}
	}
}

// runSlice runs thread t until it blocks, ends, or spends the budget.
func (m *Machine) runSlice(t *gThread, budget int) {
	c := m.CPU
	saved := c.Save()
	savedD, savedFPSCR := c.D, c.FPSCR
	prev := m.curThread
	prevDepth := m.threadDepth
	if prev == nil {
		m.mainSaved = &saved
		defer func() { m.mainSaved = nil }()
	}
	m.curThread = t
	t.onCore = true
	defer func() { t.onCore = false }()
	m.androidThreadCells()
	m.threadDepth = m.depth
	t.started = true
	m.deliverSignal(t)
	// the thread's registers
	c.Restore(t.run)
	c.D, c.FPSCR = t.d, t.fpscr
	m.yielded = false
	start := c.Insns
	for !t.done && !m.yielded && m.Halt == "" && int(c.Insns-start) < budget {
		c.Halted = false
		m.runCPU(c, min(budget-int(c.Insns-start), 1<<16)+1)
		m.checkTranslator()
		if c.Halted && !t.done && !m.yielded && m.Halt == "" {
			break // halted for some other reason
		}
	}
	// keep where it stands
	t.insns += c.Insns - start
	t.run = c.Save()
	t.d, t.fpscr = c.D, c.FPSCR
	m.yielded = false
	m.curThread = prev
	m.androidThreadCells()
	m.threadDepth = prevDepth
	c.Restore(saved)
	c.D, c.FPSCR = savedD, savedFPSCR
	if m.Halt == "" {
		c.Halted = false
	} else {
		c.Halted = true
	}
}

// block is called by host functions that wait: a thread other than the
// main one gives up the processor (the host function's result is already
// set, and it resumes after the call); the main thread lets the others
// run a slice. sleep is how long to wait, in seconds.
func (m *Machine) block(sleep float64) {
	if t := m.curThread; t != nil {
		if m.depth != m.threadDepth {
			return // inside a callback the host made: can't stop here
		}
		t.wake = m.clock() + sleep
		m.yielded = true
		m.CPU.Halted = true
		return
	}
	// the main thread: let the others run; time passes as it sleeps
	m.skew += math.Min(sleep, 0.05)
	m.runThreads(200000)
}

// waitOn is retryLater for a wait on something at addr: the worker does
// not run again until wakeWaiters(addr) is called, or timeout seconds pass.
func (m *Machine) waitOn(addr uint32, timeout float64) bool {
	if !m.retryLater() {
		return false
	}
	t := m.curThread
	t.waitAddr, t.waitUntil = addr, m.clock()+timeout
	return true
}

// wakeWaiters lets the threads waiting on addr run again.
func (m *Machine) wakeWaiters(addr uint32) {
	woke := false
	for _, t := range m.threads {
		if t.waitAddr == addr {
			t.waitAddr = 0
			woke = true
		}
	}
	if woke {
		m.kickHelper()
	}
}

// retryLater makes the running worker give up the processor and call the
// current host function again when it next runs (the SVC that called it is
// re-executed, with the same arguments), so it can wait for a lock that
// another thread holds. It reports false where that isn't possible: on the
// main thread, or inside a callback the host made.
func (m *Machine) retryLater() bool {
	t := m.curThread
	if t == nil || m.depth != m.threadDepth {
		return false
	}
	c := m.CPU
	if c.T {
		return false // stubs are ARM code; a Thumb SVC isn't one of them
	}
	c.R[15] -= 4
	t.wake = m.clock()
	m.yielded = true
	c.Halted = true
	return true
}

// spawnMessage starts a thread that sends sel to target with arg (for
// NSThread and performSelectorInBackground:). It returns the thread.
func (m *Machine) spawnMessage(target, sel, arg uint32) *gThread {
	o := m.objc
	o.retain(target)
	o.retain(arg)
	t := m.newThread(m.imports[m.importIdx["_objc_msgSend"]].stub, target)
	t.run.R[1], t.run.R[2] = sel, arg
	t.run.CPSR &^= 1 << 5 // the stub is ARM code
	return t
}

func (m *Machine) newThread(fn, arg uint32) *gThread {
	return m.newThreadStack(fn, arg, workerStack)
}

// newThreadStack is newThread with a stack of at least size bytes.
func (m *Machine) newThreadStack(fn, arg, size uint32) *gThread {
	size = min(max(size, workerStack), 16<<20)
	size = (size + 4095) &^ 4095
	m.nextThreadID += 0x100
	t := &gThread{id: 0x2000 + m.nextThreadID, stackN: size}
	t.stack = m.malloc(size)
	sp := (t.stack + size - 64) &^ 7
	t.run.R[0] = arg
	t.run.R[13] = sp
	t.run.R[14] = m.imports[m.importIdx["___hopper_thread_exit"]].stub
	t.run.R[15] = fn &^ 1
	t.run.CPSR = 0x10 // user mode, ARM
	if fn&1 != 0 {
		t.run.CPSR |= 1 << 5 // Thumb
	}
	m.threads = append(m.threads, t)
	m.kickHelper()
	return t
}

func registerThreads(m *Machine) {
	reg := m.Register
	threadByID := func(id uint32) *gThread {
		for _, t := range m.threads {
			if t.id == id {
				return t
			}
		}
		return nil
	}
	// Thread attributes, in Hopper's own layout of pthread_attr_t (36
	// bytes and a signature word): +0 signature, +4 detach state, +12
	// stack size. Apps set them only through these functions.
	const attrSig = 0x54485241 // "ARHT"
	reg("_pthread_attr_init", func(m *Machine) {
		if a := m.Arg(0); a != 0 {
			clear(m.bytes(a, 40))
			m.w32(a, attrSig)
			m.w32(a+4, 1) // PTHREAD_CREATE_JOINABLE
		}
		m.Ret(0)
	})
	reg("_pthread_attr_setdetachstate", func(m *Machine) { m.w32(m.Arg(0)+4, m.Arg(1)); m.Ret(0) })
	// one scheduler for every thread: the policy and priority asked for
	// are accepted and have no effect
	reg("_pthread_attr_setschedpolicy", func(m *Machine) { m.Ret(0) })
	reg("_pthread_attr_setschedparam", func(m *Machine) { m.Ret(0) })
	reg("_pthread_attr_getdetachstate", func(m *Machine) {
		v := uint32(1)
		if m.r32(m.Arg(0)) == attrSig {
			v = m.r32(m.Arg(0) + 4)
		}
		m.w32(m.Arg(1), v)
		m.Ret(0)
	})
	reg("_pthread_attr_setstacksize", func(m *Machine) {
		if m.Arg(1) < 16384 {
			m.Ret(22) // EINVAL
			return
		}
		m.w32(m.Arg(0)+12, m.Arg(1))
		m.Ret(0)
	})
	reg("_pthread_attr_getstacksize", func(m *Machine) {
		n := uint32(workerStack)
		if a := m.Arg(0); m.r32(a) == attrSig && m.r32(a+12) != 0 {
			n = m.r32(a + 12)
		}
		if m.Arg(1) != 0 {
			m.w32(m.Arg(1), n)
		}
		m.Ret(0)
	})
	reg("_pthread_create", func(m *Machine) {
		out, attr, fn, arg := m.Arg(0), m.Arg(1), m.Arg(2), m.Arg(3)
		size := uint32(workerStack)
		detached := attr != 0 && m.r32(attr+4) == 2 // PTHREAD_CREATE_DETACHED
		switch {
		case attr != 0 && m.Android != nil: // bionic: flags (1: detached), stack_base, stack_size
			size = max(size, m.r32(attr+8))
			detached = m.r32(attr)&1 != 0
		case attr != 0 && m.r32(attr) == attrSig:
			size = max(size, m.r32(attr+12))
		}
		t := m.newThreadStack(fn, arg, size)
		if detached {
			t.detach = true
		}
		if out != 0 {
			m.w32(out, t.id)
		}
		m.Ret(0)
	})
	exit := func(m *Machine, val uint32) {
		t := m.curThread
		if t == nil {
			m.stop("the main thread exited")
			return
		}
		t.done, t.ret = true, val
		m.yielded = true
		m.CPU.Halted = true
	}
	reg("___hopper_thread_exit", func(m *Machine) { exit(m, m.Arg(0)) })
	reg("_pthread_exit", func(m *Machine) { exit(m, m.Arg(0)) })
	reg("_pthread_self", func(m *Machine) { m.Ret(m.curThreadID()) })
	o := m.objc
	th := o.defineHost("NSThread", "NSObject", 4)
	th.class["detachNewThreadSelector:toTarget:withObject:"] = func(m *Machine, self, sel uint32) {
		m.spawnMessage(m.Arg(3), m.Arg(2), m.Arg(4))
	}
	o.hosts["NSObject"].inst["performSelectorInBackground:withObject:"] = func(m *Machine, self, sel uint32) {
		m.spawnMessage(self, m.Arg(2), m.Arg(3))
	}
	th.class["isMainThread"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(m.curThread == nil)) }
	th.class["sleepForTimeInterval:"] = func(m *Machine, self, sel uint32) { m.block(m.ArgD(2)) }
	th.class["sleepUntilDate:"] = func(m *Machine, self, sel uint32) {
		m.block(math.Max(0, o.date(m.Arg(2)).Sub(m.Now()).Seconds()))
	}
	type nsThread struct{ target, sel, arg uint32 }
	th.inst["initWithTarget:selector:object:"] = func(m *Machine, self, sel uint32) {
		o.state[self] = &nsThread{o.retain(m.Arg(2)), m.Arg(3), o.retain(m.Arg(4))}
		m.Ret(self)
	}
	th.inst["start"] = func(m *Machine, self, sel uint32) {
		if t, ok := o.state[self].(*nsThread); ok {
			m.spawnMessage(t.target, t.sel, t.arg)
		} else {
			m.spawnMessage(self, o.sel("main"), 0)
		}
	}
	th.inst["main"] = func(m *Machine, self, sel uint32) {}
	for _, s := range []string{"setName:", "setStackSize:", "setThreadPriority:", "cancel"} {
		th.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	th.class["setThreadPriority:"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	reg("_pthread_main_np", func(m *Machine) { m.Ret(b2w(m.curThread == nil)) })
	reg("_pthread_mach_thread_np", func(m *Machine) { m.Ret(m.Arg(0) | 0x3) })
	reg("_pthread_detach", func(m *Machine) {
		if t := threadByID(m.Arg(0)); t != nil {
			t.detach = true
		}
		m.Ret(0)
	})
	reg("_pthread_join", func(m *Machine) {
		t := threadByID(m.Arg(0))
		if t == nil {
			m.Ret(0)
			return
		}
		t.joiner = true
		for i := 0; i < 10000 && !t.done && m.Halt == ""; i++ {
			if m.curThread != nil {
				m.block(0)
				if m.yielded {
					// the joining thread is itself a worker: it will be
					// back here in its next slice; report success then
					m.Ret(0)
					return
				}
			} else {
				m.runSlice(t, 500000)
			}
		}
		if m.Arg(1) != 0 {
			m.w32(m.Arg(1), t.ret)
		}
		t.joiner = false
		m.Ret(0)
	})
	sleepFor := func(sec float64) HostFunc {
		return func(m *Machine) {
			m.Ret(0)
			m.block(sec)
		}
	}
	// The argument is read before Ret, which overwrites r0 where it was.
	reg("_usleep", func(m *Machine) { d := float64(m.Arg(0)) / 1e6; m.Ret(0); m.block(d) })
	reg("_sleep", func(m *Machine) { d := float64(m.Arg(0)); m.Ret(0); m.block(d) })
	reg("_nanosleep", func(m *Machine) {
		d := 0.0
		if p := m.Arg(0); p != 0 {
			d = float64(m.r32(p)) + float64(m.r32(p+4))/1e9
		}
		m.Ret(0)
		m.block(d)
	})
	reg("_sched_yield", sleepFor(0))
	// prctl(PR_SET_NAME) names the caller (Unity's threads on Android)
	if m.Android != nil || true {
		reg("_prctl", func(m *Machine) {
			if m.Arg(0) == 15 && m.curThread != nil && m.Arg(1) != 0 {
				m.curThread.name = m.cstring(m.Arg(1))
			}
			m.Ret(0)
		})
	}
	// Android's takes the thread; iOS's names the caller
	reg("_pthread_setname_np", func(m *Machine) {
		t, name := m.curThread, m.Arg(0)
		if m.Android != nil {
			t, name = threadByID(m.Arg(0)), m.Arg(1)
		}
		if t != nil && name != 0 {
			t.name = m.cstring(name)
		}
		m.Ret(0)
	})
	reg("_pthread_yield_np", sleepFor(0))
	reg("_thread_switch", sleepFor(0))
	reg("_thread_policy_set", func(m *Machine) { m.Ret(0) })
	reg("_thread_policy_get", func(m *Machine) { m.Ret(0) })

	// mutexes, with owners
	mtx := map[uint32]*mutexState{}
	// lockWord is lock for a mutex kept in its word (Android): what the
	// guest routine leaves here, a mutex taken already (by this thread or
	// another) or a contended change
	lockWord := func(m *Machine, try bool) {
		p := m.Arg(0)
		me := m.curThreadID()
		var start time.Time
		for tries := 0; ; tries++ {
			w := m.r32(p)
			switch owner := w >> 16 << 8; {
			case owner == 0:
				if m.casWord(p, w, w&(mxKeep|mxWaiters)|me>>8<<16|1) {
					m.Ret(0)
					return
				}
				continue
			case owner == me>>8<<8:
				if m.casWord(p, w, w&^mxCount|min(w&mxCount+1, mxCount)) {
					m.Ret(0)
					return
				}
				continue
			}
			if try {
				m.Ret(16) // EBUSY
				return
			}
			if w&mxWaiters == 0 && !m.casWord(p, w, w|mxWaiters) {
				continue
			}
			if m.givesUp(tries, &start) {
				m.Log("threads: thread %#x takes mutex %#x from %#x after waiting", me, p, w>>16<<8)
				break
			}
			if m.curThread != nil {
				if m.waitOn(p, 0.05) {
					return
				}
				m.Log("threads: thread %#x takes mutex %#x from %#x inside a host callback", me, p, w>>16<<8)
				break
			}
			m.mainWaits()
			m.runThreads(100000)
		}
		m.mutexTake(p, me)
		m.Ret(0)
	}
	lock := func(m *Machine, try bool) {
		if m.tlsOn {
			lockWord(m, try)
			return
		}
		p := m.Arg(0)
		s := mtx[p]
		if s == nil {
			s = &mutexState{}
			mtx[p] = s
		}
		me := m.curThreadID()
		for tries := 0; s.owner != 0 && s.owner != me; tries++ {
			if try || tries > 2000 || m.Halt != "" {
				if try {
					m.Ret(16) // EBUSY
					return
				}
				m.Log("threads: thread %#x takes mutex %#x from %#x after waiting", me, p, s.owner)
				break // give up waiting rather than hang
			}
			if m.curThread != nil {
				if m.Android != nil && m.waitOn(p, 0.05) || m.Android == nil && m.retryLater() {
					s.waiting = true
					return
				}
				m.Log("threads: thread %#x takes mutex %#x from %#x inside a host callback", me, p, s.owner)
				break // inside a host callback: it can't wait, so it takes the lock
			}
			// the main thread is blocked: time passes, so an owner that
			// sleeps (Unity's loader polls with nanosleep while it holds the
			// lock) wakes and can let go
			m.mainWaits()
			m.runThreads(100000)
		}
		s.owner = me
		s.count++
		m.Ret(0)
	}
	reg("_pthread_mutex_lock", func(m *Machine) { lock(m, false) })
	reg("_pthread_mutex_trylock", func(m *Machine) { lock(m, true) })
	reg("_pthread_mutex_unlock", func(m *Machine) {
		if m.tlsOn {
			p := m.Arg(0)
			for {
				w := m.r32(p)
				if w&mxCount > 1 {
					if m.casWord(p, w, w-1) {
						break
					}
					continue
				}
				if m.mutexFree(p) && m.curThread == nil {
					m.Ret(0)
					m.runThreads(20000) // (as below)
					return
				}
				break
			}
			m.Ret(0)
			return
		}
		s := mtx[m.Arg(0)]
		if s != nil {
			s.count--
			if s.count <= 0 {
				s.owner, s.count = 0, 0
				if m.Android != nil {
					m.wakeWaiters(m.Arg(0))
				}
			}
		}
		m.Ret(0)
		// The main thread let go of a mutex another thread waits for: a real
		// scheduler would hand it over now. Without this an app whose main
		// thread takes the lock again at once, and only ever waits while it
		// holds it, starves the other thread (Spider-Man's loader).
		if s != nil && s.owner == 0 && s.waiting && m.curThread == nil {
			s.waiting = false
			m.runThreads(20000)
		}
	})
	// spin locks: a word that is 0 when free. A thread that finds it taken
	// waits like it would for a mutex.
	spin := func(m *Machine, try bool) {
		p := m.Arg(0)
		for tries := 0; m.r32(p) != 0; tries++ {
			if try {
				m.Ret(0)
				return
			}
			if m.curThread != nil {
				if m.retryLater() {
					return
				}
				break
			}
			if tries > 2000 || m.Halt != "" || len(m.threads) == 0 {
				break // nobody else can free it: take it rather than hang
			}
			m.runThreads(100000)
		}
		m.w32(p, 1)
		m.Ret(1)
	}
	reg("_OSSpinLockLock", func(m *Machine) { spin(m, false) })
	reg("_OSSpinLockTry", func(m *Machine) { spin(m, true) })
	reg("_OSSpinLockUnlock", func(m *Machine) { m.w32(m.Arg(0), 0); m.Ret(0) })
	reg("_pthread_mutex_destroy", func(m *Machine) { delete(mtx, m.Arg(0)); m.Ret(0) })
	reg("_pthread_mutex_init", func(m *Machine) {
		if m.tlsOn {
			m.w32(m.Arg(0), 0)
		}
		m.Ret(0)
	})

	// condition variables: a counter of signals
	conds := map[uint32]int{}
	wait := func(m *Machine, timeout float64) {
		cv, mu := m.Arg(0), m.Arg(1)
		start := conds[cv]
		// release the mutex while waiting
		if s := mtx[mu]; s != nil {
			s.owner, s.count = 0, 0
		}
		woken := false
		if m.tlsOn {
			woken = m.mutexFree(mu)
		}
		if m.curThread != nil {
			m.Ret(0)
			if m.depth == m.threadDepth && !m.CPU.T {
				// it sleeps without the mutex, and takes it again when it
				// wakes: it resumes at pthread_mutex_lock(mu), which
				// returns 0 to the caller as pthread_cond_wait does (iOS
				// threads too: they used to keep the mutex while they
				// slept, and Finding Nemo's Unity preload thread spun on
				// Boehm's allocation lock under the GC finalizer's wait)
				if s := mtx[mu]; s != nil && s.waiting && !woken {
					m.wakeWaiters(mu) // the mutex it let go of
				}
				m.CPU.R[0] = mu
				m.CPU.R[15] = m.stubFor("_pthread_mutex_lock")
				m.curThread.wake = 0
				m.yielded = true
				m.CPU.Halted = true
				m.curThread.waitAddr, m.curThread.waitUntil = cv, m.clock()+math.Max(timeout, 0)+0.05
				if timeout > 0 {
					m.curThread.waitUntil = m.clock() + timeout
				}
				return
			}
			m.block(0.001)
			if s := mtx[mu]; s != nil {
				s.owner, s.count = m.curThreadID(), 1
			}
			if m.tlsOn {
				m.mutexTake(mu, m.curThreadID())
			}
			return
		}
		deadline := m.clock() + timeout
		for i := 0; conds[cv] == start && i < 2000 && m.Halt == ""; i++ {
			m.runThreads(100000)
			if timeout > 0 && m.clock() >= deadline {
				break
			}
			m.mainWaits()
		}
		if s := mtx[mu]; s != nil {
			s.owner, s.count = m.curThreadID(), 1
		}
		if m.tlsOn {
			m.mainRetake(mu)
		}
		if conds[cv] == start && timeout > 0 {
			m.Ret(60) // ETIMEDOUT
			return
		}
		m.Ret(0)
	}
	reg("_pthread_cond_wait", func(m *Machine) { wait(m, 0) })
	reg("_pthread_cond_timedwait", func(m *Machine) {
		to := 0.1
		if p := m.Arg(2); p != 0 {
			abs := float64(m.r32(p)) + float64(m.r32(p+4))/1e9
			to = math.Max(0, abs-float64(m.Now().UnixNano())/1e9)
		}
		wait(m, to)
	})
	// bionic's: the deadline is on CLOCK_MONOTONIC (the app's clock)
	monoWait := func(m *Machine) {
		to := 0.1
		if p := m.Arg(2); p != 0 {
			abs := float64(m.r32(p)) + float64(m.r32(p+4))/1e9
			to = math.Max(0, abs-m.clock())
		}
		wait(m, to)
	}
	reg("_pthread_cond_timedwait_monotonic_np", monoWait)
	reg("_pthread_cond_timedwait_monotonic", monoWait)
	reg("_pthread_cond_timedwait_relative_np", func(m *Machine) {
		to := 0.1
		if p := m.Arg(2); p != 0 {
			to = float64(m.r32(p)) + float64(m.r32(p+4))/1e9
		}
		wait(m, to)
	})
	reg("_pthread_cond_signal", func(m *Machine) { conds[m.Arg(0)]++; m.wakeWaiters(m.Arg(0)); m.Ret(0) })
	reg("_pthread_cond_broadcast", func(m *Machine) { conds[m.Arg(0)]++; m.wakeWaiters(m.Arg(0)); m.Ret(0) })

	// Mach semaphores: counts
	sems := map[uint32]int{}
	var nextSem uint32 = 0x5e00
	reg("_semaphore_create", func(m *Machine) {
		nextSem++
		sems[nextSem] = int(int32(m.Arg(3)))
		if m.Arg(1) != 0 {
			m.w32(m.Arg(1), nextSem)
		}
		m.Ret(0)
	})
	reg("_semaphore_signal", func(m *Machine) { sems[m.Arg(0)]++; m.Ret(0) })
	reg("_semaphore_signal_all", func(m *Machine) { sems[m.Arg(0)]++; m.Ret(0) })
	// a worker's timed wait: when it gives up, by thread and semaphore
	semDeadline := map[[2]uint32]float64{}
	semWait := func(m *Machine, timeout float64) {
		s := m.Arg(0)
		var key [2]uint32
		if t := m.curThread; t != nil {
			key = [2]uint32{t.id, s}
		}
		if sems[s] > 0 {
			sems[s]--
			delete(semDeadline, key)
			m.Ret(0)
			return
		}
		if t := m.curThread; t != nil {
			// a worker waits until the semaphore is signalled (it used to
			// go on after a millisecond as though it had been: Unity's
			// loader then ran ahead of the main thread, and Wreck-It's
			// story stopped with an InvalidCastException)
			if timeout >= 0 {
				dl, ok := semDeadline[key]
				if !ok {
					dl = m.clock() + timeout
					semDeadline[key] = dl
				}
				if m.clock() >= dl {
					delete(semDeadline, key)
					m.Ret(49) // KERN_OPERATION_TIMED_OUT
					return
				}
			}
			if m.retryLater() {
				t.wake = m.clock() + 0.0005
				return
			}
			// inside a callback the host made: it can't wait here
			delete(semDeadline, key)
			m.Ret(0)
			return
		}
		for i := 0; sems[s] <= 0 && i < 2000 && m.Halt == ""; i++ {
			m.runThreads(100000)
			m.mainWaits()
			if timeout >= 0 && float64(i)*0.001 > timeout {
				break
			}
		}
		if sems[s] > 0 {
			sems[s]--
			m.Ret(0)
			return
		}
		m.Ret(49) // KERN_OPERATION_TIMED_OUT
	}
	reg("_semaphore_wait", func(m *Machine) { semWait(m, -1) })
	reg("_semaphore_timedwait", func(m *Machine) {
		semWait(m, float64(m.Arg(1))+float64(m.Arg(2))/1e9)
	})
	reg("_semaphore_destroy", func(m *Machine) { delete(sems, m.Arg(0)); m.Ret(0) })
	// GCD semaphores: the same counts, keyed by the semaphore object. They
	// were stubs that never waited, so Unity 5's main thread went on before
	// its AsyncReadManager thread had read anything (Finding Nemo: "Could
	// not preload global game manager #0"), and its workers spun.
	reg("_dispatch_semaphore_create", func(m *Machine) {
		p := m.malloc(16)
		sems[p] = int(int32(m.Arg(0)))
		m.Ret(p)
	})
	reg("_dispatch_semaphore_signal", func(m *Machine) { sems[m.Arg(0)]++; m.Ret(0) })
	reg("_dispatch_semaphore_wait", func(m *Machine) {
		// (dsema, dispatch_time_t timeout in r1:r2: Apple's ABI doesn't
		// align it); FOREVER is ~0, NOW is 0, else absolute nanoseconds
		when := uint64(m.Arg(1)) | uint64(m.Arg(2))<<32
		timeout := -1.0
		if when != math.MaxUint64 {
			timeout = max(float64(when)/1e9-m.clock(), 0)
		}
		semWait(m, timeout)
		if m.CPU.R[0] == 49 { // timed out (KERN_OPERATION_TIMED_OUT): GCD says non-zero
			m.Ret(1)
		}
	})
	// ---- Mach thread ports, for garbage collectors (Boehm's in Mono) ----
	// A thread's port is its pthread handle | 3. Other threads never run
	// while one does, so suspending and resuming need do nothing.
	reg("_mach_thread_self", func(m *Machine) { m.Ret(m.curThreadID() | 3) })
	reg("_task_threads", func(m *Machine) {
		ids := []uint32{mainThreadID | 3}
		for _, t := range m.threads {
			if !t.done && t.started {
				ids = append(ids, t.id|3)
			}
		}
		list := m.malloc(uint32(4 * len(ids)))
		for i, id := range ids {
			m.w32(list+uint32(4*i), id)
		}
		if m.Arg(1) != 0 {
			m.w32(m.Arg(1), list)
		}
		if m.Arg(2) != 0 {
			m.w32(m.Arg(2), uint32(len(ids)))
		}
		m.Ret(0)
	})
	reg("_thread_suspend", func(m *Machine) { m.Ret(0) })
	reg("_thread_resume", func(m *Machine) { m.Ret(0) })
	// thread_get_state(port, flavor, state, count): ARM_THREAD_STATE (1) is
	// r0-r12, sp, lr, pc, cpsr; ARM_VFP_STATE (2) the VFP registers.
	reg("_thread_get_state", func(m *Machine) {
		id, flavor, out, cnt := m.Arg(0)&^3, m.Arg(1), m.Arg(2), m.Arg(3)
		var ctx *arm.Context
		var d *[32]uint64
		switch {
		case id == m.curThreadID():
			c := m.CPU.Save()
			ctx, d = &c, &m.CPU.D
		case id == mainThreadID:
			ctx = m.mainSaved
		default:
			for _, t := range m.threads {
				if t.id == id && !t.done {
					ctx, d = &t.run, &t.d
				}
			}
		}
		if ctx == nil || out == 0 || cnt == 0 {
			m.Ret(5) // KERN_FAILURE
			return
		}
		switch flavor {
		case 1:
			if m.r32(cnt) < 17 {
				m.Ret(4) // KERN_INVALID_ARGUMENT
				return
			}
			for i := 0; i < 16; i++ {
				m.w32(out+uint32(4*i), ctx.R[i])
			}
			m.w32(out+64, ctx.CPSR)
			m.w32(cnt, 17)
		case 2:
			n := min(m.r32(cnt), 65)
			for i := uint32(0); i < n; i++ {
				var v uint32
				if d != nil && i < 64 {
					v = uint32(d[i/2] >> (32 * (i & 1)))
				}
				m.w32(out+4*i, v)
			}
			m.w32(cnt, n)
		default:
			m.Ret(4)
			return
		}
		m.Ret(0)
	})
	// no shared memory objects: Mono then keeps its counters in its own memory
	reg("_shm_open", func(m *Machine) {
		if m.errnoP != 0 {
			m.w32(m.errnoP, 78) // ENOSYS
		}
		m.Ret(0xffffffff)
	})
	reg("_shm_unlink", func(m *Machine) { m.Ret(0xffffffff) })
	// each thread's own stack, for collectors that scan it
	stackOf := func(m *Machine, id uint32) (top, size uint32) {
		for _, t := range m.threads {
			if t.id == id {
				return t.stack + t.stackN, t.stackN
			}
		}
		return stackTop, stackSize
	}
	reg("_pthread_get_stackaddr_np", func(m *Machine) { top, _ := stackOf(m, m.Arg(0)); m.Ret(top) })
	reg("_pthread_get_stacksize_np", func(m *Machine) { _, n := stackOf(m, m.Arg(0)); m.Ret(n) })
}
