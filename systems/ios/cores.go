package ios

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"leapemu/core/arm"
)

// A second processor for the app's helper threads (Unity's job workers):
// a phone runs them on its other cores while the main thread goes on, and
// one processor taking every thread in turn makes them part of each frame.
//
// The rules. Guest memory is shared (exclusive stores are atomic: see
// arm.CPU.SetSharedMemory). Everything else in the Machine is Hopper's own
// and belongs to whoever holds m.big: the main side (the goroutine running
// the app's frames, and whatever the emulator calls in between, see
// MainEnter) or the helper. Each side lets go of it only while its
// processor runs the app's code (runCPU), and takes it again for every
// system call (svcOn). While a side holds it, the Machine's per-processor
// fields (m.CPU, the running thread, the call depth...) are that side's:
// loadCore and saveCore swap them.

// coreState is one processor's share of the Machine.
type coreState struct {
	cpu         *arm.CPU
	curThread   *gThread
	mainSaved   *arm.Context
	retDone     []bool
	depth       int
	threadDepth int
	yielded     bool
	inThreadRun bool
	parkNow     bool
}

type helperCore struct {
	c          *arm.CPU
	st, mainSt coreState
	stop       chan struct{}
	done       chan struct{}
	mainHeld   int      // MainEnter's nesting
	running    *gThread // the thread the helper runs now
	// wake tells an idle helper the main side made a system call (which
	// may have made a thread runnable); moved tells a waiting main side
	// the helper finished a slice (so a turn of the main thread's wait
	// is worth as much work as it was on one processor). Both hold at most one
	// signal: no sleeping on timers, whose steps are coarse on Windows.
	wake, moved chan struct{}
	// where the main side's time goes (the log's per-frame lines): its
	// turns waiting for the helper, and waiting for the Machine at a call
	waitT, lockT time.Duration
	waits        int
	// holds: the helper's goroutine has the Machine (so that a panic on
	// it can be turned into the app's stop without a lock left wrong)
	holds bool
}

func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (m *Machine) saveCore(st *coreState) {
	st.cpu, st.curThread, st.mainSaved, st.retDone = m.CPU, m.curThread, m.mainSaved, m.retDone
	st.depth, st.threadDepth, st.yielded, st.inThreadRun, st.parkNow = m.depth, m.threadDepth, m.yielded, m.inThreadRun, m.parkNow
}

func (m *Machine) loadCore(st *coreState) {
	m.CPU, m.curThread, m.mainSaved, m.retDone = st.cpu, st.curThread, st.mainSaved, st.retDone
	m.depth, m.threadDepth, m.yielded, m.inThreadRun, m.parkNow = st.depth, st.threadDepth, st.yielded, st.inThreadRun, st.parkNow
}

// mainCPU is the main thread's processor (the app's clock counts its
// instructions).
func (m *Machine) mainCPU() *arm.CPU {
	if h := m.helper; h != nil && m.CPU == h.c {
		return h.mainSt.cpu
	}
	return m.CPU
}

// stateOf is the core state of the side running c.
func (m *Machine) stateOf(c *arm.CPU) *coreState {
	if m.helper.c == c {
		return &m.helper.st
	}
	return &m.helper.mainSt
}

// runCPU runs the app's code on c, letting the other side have the
// Machine meanwhile.
func (m *Machine) runCPU(c *arm.CPU, n int) {
	h := m.helper
	if h == nil {
		c.Run(n)
		return
	}
	st := m.stateOf(c)
	m.saveCore(st)
	if c == h.c {
		h.holds = false
	}
	m.big.Unlock()
	c.Run(n)
	m.big.Lock()
	if c == h.c {
		h.holds = true
	}
	m.loadCore(st)
}

// svcOn is a processor's SVC hook with the helper core on: the Machine is
// taken for the system call.
func (m *Machine) svcOn(helper bool) arm.SVCHook {
	return func(c *arm.CPU, imm uint32) {
		if !m.big.TryLock() {
			t0 := time.Now()
			m.big.Lock()
			if !helper {
				m.helper.lockT += time.Since(t0)
			}
		}
		if helper {
			m.helper.holds = true
		}
		st := &m.helper.mainSt
		if helper {
			st = &m.helper.st
		}
		m.loadCore(st)
		if helper && m.mainOnlyCall(imm) {
			// this thread works with the graphics card, whose context is
			// the main processor's: it goes back there, the call again
			if t := m.curThread; t != nil {
				t.mainOnly = true
				c.R[15] -= 4
				m.yielded = true
				c.Halted = true
			}
		} else {
			m.svc(c, imm)
		}
		m.saveCore(st)
		if helper {
			m.helper.holds = false
		}
		m.big.Unlock()
	}
}

// kickHelper tells an idle helper processor that a thread may have become
// runnable (a post, an unlock, a new thread, a signal). Threads waiting
// on the app's clock are looked at by its millisecond tick instead.
func (m *Machine) kickHelper() {
	if h := m.helper; h != nil {
		signal(h.wake)
	}
}

// undefOn is a processor's undefined-instruction handler with the helper
// core on: like a system call, it takes the Machine (the handler may stop
// the app, or finish a call that returned in Thumb state).
func (m *Machine) undefOn(helper bool, f func(c *arm.CPU, pc, insn uint32) bool) func(c *arm.CPU, pc, insn uint32) bool {
	return func(c *arm.CPU, pc, insn uint32) bool {
		m.big.Lock()
		st := &m.helper.mainSt
		if helper {
			st = &m.helper.st
			m.helper.holds = true
		}
		m.loadCore(st)
		ok := f(c, pc, insn)
		m.saveCore(st)
		if helper {
			m.helper.holds = false
		}
		m.big.Unlock()
		return ok
	}
}

// mainOnlyCall: the import must run on the main processor's goroutine
// (the graphics card's context is current there).
func (m *Machine) mainOnlyCall(imm uint32) bool {
	if imm == 0 || imm == svcReturn || int(imm) > len(m.imports) {
		return false
	}
	n := m.imports[imm-1].name
	return strings.HasPrefix(n, "_gl") || strings.HasPrefix(n, "_egl") || strings.HasPrefix(n, "_ANativeWindow")
}

// codeWritten forgets the translations of [lo, hi) on every processor:
// the running one now, the other when it next hands back to Go.
func (m *Machine) codeWritten(lo, hi uint32) {
	m.CPU.JITInvalidate(lo, hi)
	if h := m.helper; h != nil {
		other := h.c
		if m.CPU == h.c {
			other = h.mainSt.cpu
		}
		other.JITInvalidateLater(lo, hi)
	}
}

// StartHelperCore gives the app a second processor for its helper
// threads; jit says whether it translates (as the main one does). Call it
// from the main side, outside any frame, once.
func (m *Machine) StartHelperCore(jit bool) {
	if m.helper != nil || m.Android == nil {
		return
	}
	main := m.CPU
	c := arm.New(m.RAM, 0, nullBus{})
	c.Reset()
	c.SetCPSR(arm.ModeUSR, 0x1f)
	c.CPACR, c.FPEXC = main.CPACR, main.FPEXC
	undef := main.OnUndef
	main.SetSharedMemory(true)
	c.SetSharedMemory(true)
	if jit {
		c.EnableJIT()
	}
	h := &helperCore{c: c, stop: make(chan struct{}), done: make(chan struct{}),
		wake: make(chan struct{}, 1), moved: make(chan struct{}, 1)}
	h.st.cpu = c
	m.saveCore(&h.mainSt)
	m.helper = h
	main.SetSVCHook(m.svcOn(false))
	c.SetSVCHook(m.svcOn(true))
	if undef != nil {
		main.OnUndef = m.undefOn(false, undef)
		c.OnUndef = m.undefOn(true, undef)
	}
	m.big.Lock()
	h.mainHeld = 1 // the main side holds it until it next lets go
	go m.helperLoop(h)
}

// MainEnter and MainLeave bracket the emulator's own calls into the
// Machine (the main side): with the helper core on, they take the
// Machine and give it back. They nest.
func (m *Machine) MainEnter() {
	h := m.helper
	if h == nil {
		return
	}
	if h.mainHeld == 0 {
		m.big.Lock()
		m.loadCore(&h.mainSt)
	}
	h.mainHeld++
}

func (m *Machine) MainLeave() {
	h := m.helper
	if h == nil {
		return
	}
	if h.mainHeld--; h.mainHeld == 0 {
		m.saveCore(&h.mainSt)
		m.big.Unlock()
	}
}

// StopHelperCore stops the helper's goroutine (the main side holds the
// Machine or not; either way it is free afterwards).
func (m *Machine) StopHelperCore() {
	h := m.helper
	if h == nil {
		return
	}
	close(h.stop)
	held := h.mainHeld > 0
	if held {
		m.saveCore(&h.mainSt)
		m.big.Unlock()
	}
	<-h.done
	if held {
		m.big.Lock()
		m.loadCore(&h.mainSt)
	}
}

func (m *Machine) helperLoop(h *helperCore) {
	defer close(h.done)
	idle := 0
	var tick *time.Ticker
	for {
		select {
		case <-h.stop:
			return
		default:
		}
		ran, ok := m.helperTurn(h)
		if !ok {
			return
		}
		if ran {
			signal(h.moved)
			idle = 0
			continue
		}
		// nothing to run: wait to be told a thread may run (kickHelper);
		// a thread sleeping on the app's clock is looked at again within
		// a millisecond regardless. (Looking again at once, or at every
		// system call, took the Machine from the main side about as often
		// as it made calls: a third of each call's cost.)
		if idle++; idle < 3 {
			runtime.Gosched()
			continue
		}
		if tick == nil {
			tick = time.NewTicker(time.Millisecond)
			defer tick.Stop()
		}
		select {
		case <-h.stop:
			return
		case <-h.wake:
		case <-tick.C:
		}
	}
}

// helperTurn is one turn of the helper processor: a slice of a thread,
// if one may run. A panic in it (a bug in Hopper) stops the app with a
// reason, as one on the main side does, rather than ending the program.
func (m *Machine) helperTurn(h *helperCore) (ran, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if !h.holds {
				m.big.Lock()
			}
			m.Halt = fmt.Sprintf("Hopper hit an internal error on the second processor (%v)", r)
			if m.Log != nil {
				m.Log("%s\n%s", m.Halt, debug.Stack())
			}
			h.holds, h.running = false, nil
			m.big.Unlock()
			ran, ok = false, false
		}
	}()
	m.big.Lock()
	h.holds = true
	m.loadCore(&h.st)
	if m.Halt == "" {
		if t := m.helperPick(); t != nil {
			ran = true
			h.running = t
			m.runSlice(t, 200000)
			h.running = nil
		}
	}
	m.saveCore(&h.st)
	h.holds = false
	m.big.Unlock()
	return ran, true
}

// helperPick is a thread the helper may run now: runnable, not on the
// main processor, and not one that works with the graphics card.
func (m *Machine) helperPick() *gThread {
	now := m.clock()
	for _, t := range m.threads {
		if t.done || t.onCore || t.mainOnly || !t.started {
			continue
		}
		if (t.wake > now || t.waitAddr != 0 && now < t.waitUntil) && len(t.sigPending) == 0 {
			continue
		}
		t.waitAddr = 0
		return t
	}
	return nil
}

// mainWaits is a turn of the main thread's waiting for another thread
// (a lock, a semaphore, a condition): a millisecond of the app's time
// passes, so a thread that sleeps meanwhile wakes (Unity's loader polls
// with nanosleep while it holds a lock the main thread wants). With the
// helper core running a thread, the main side lets it have the Machine
// until it finishes its slice (or a millisecond), and the app's time goes
// on by as long as that took.
func (m *Machine) mainWaits() {
	h := m.helper
	if h == nil || h.running == nil || m.CPU == h.c {
		m.skew += 0.001
		return
	}
	{
		st := &h.mainSt
		m.saveCore(st)
		select { // an old signal says nothing about this wait
		case <-h.moved:
		default:
		}
		t0 := time.Now()
		m.big.Unlock()
		select {
		case <-h.moved:
		case <-time.After(time.Millisecond):
		}
		m.big.Lock()
		d := time.Since(t0)
		h.waitT += d
		h.waits++
		// the app's time goes on as long as the wait really took (a
		// millisecond a turn, as on one processor, ran its clock at
		// several times real speed)
		m.skew += d.Seconds()
		m.loadCore(st)
	}
}

var _ sync.Locker = (*sync.Mutex)(nil)

// HangReport says where the processors and threads stand, for a report
// written when the app seems frozen. It reads without taking the Machine
// (whoever holds it may be what is stuck), so what it says may be a
// moment out of step.
func (m *Machine) HangReport() (out string) {
	defer func() {
		if r := recover(); r != nil {
			out += fmt.Sprintf("\n(report cut short: %v)", r)
		}
	}()
	var b strings.Builder
	c := m.mainCPU()
	fmt.Fprintf(&b, "halt %q; clock %.3f; main processor pc %#x lr %#x sp %#x\n", m.Halt, m.clock(), c.R[15], c.R[14], c.R[13])
	if h := m.helper; h != nil {
		fmt.Fprintf(&b, "second processor pc %#x lr %#x; main side holds the Machine %d deep", h.c.R[15], h.c.R[14], h.mainHeld)
		if t := h.running; t != nil {
			fmt.Fprintf(&b, "; it runs thread %#x %q", t.id, t.name)
		}
		b.WriteString("\n")
	}
	for _, t := range m.threads {
		fmt.Fprintf(&b, "thread %#x %q done %v started %v on a processor %v main-only %v wake %.3f waits at %#x until %.3f; pc %#x lr %#x; %dM instructions\n",
			t.id, t.name, t.done, t.started, t.onCore, t.mainOnly, t.wake, t.waitAddr, t.waitUntil, t.run.R[15], t.run.R[14], t.insns>>20)
	}
	return b.String()
}
