package ios

import (
	"time"

	"leapemu/core/arm"
)

// Signals between threads, for Android apps: Mono's garbage collector
// stops the world by signalling each thread (its handler notes where the
// thread's stack is, says so through a semaphore and waits in sigsuspend
// until a second signal lets it go on). A signal for another thread waits
// until that thread next runs; it then runs the handler on its own stack,
// above a Linux signal frame holding its registers, and carries on from
// the registers in that frame when the handler returns. The main thread's
// handler runs at its next system call, or while it waits in one.

// sigAction is a handler set with sigaction.
type sigAction struct {
	handler uint32
	flags   uint32
}

const (
	saSiginfo = 4
	sigIgn    = 1
)

// tidBase is what a thread's kernel number (gettid) has over its handle.
const tidBase = 1000

// sigFrame is a thread's state while a handler runs.
type sigFrame struct {
	saved arm.Context
	d     [32]uint64
	fpscr uint32
	uc    uint32 // the ucontext on its stack
}

func registerSignals(m *Machine) {
	reg := m.Register
	acts := map[uint32]sigAction{}
	m.sigActs = acts
	// sigaction(sig, act, oldact): bionic's struct is handler, mask,
	// flags, restorer
	reg("_sigaction", func(m *Machine) {
		sig, act, old := m.Arg(0), m.Arg(1), m.Arg(2)
		if old != 0 {
			a := acts[sig]
			clear(m.bytes(old, 16))
			m.w32(old, a.handler)
			m.w32(old+8, a.flags)
		}
		if act != 0 {
			acts[sig] = sigAction{m.r32(act), m.r32(act + 8)}
			if sig == linuxSIGSEGV {
				m.androidNullGuardOn()
			}
		}
		m.Ret(0)
	})
	reg("___hopper_segvreturn", func(m *Machine) { m.segvReturn() })
	reg("_bsd_signal", func(m *Machine) {
		sig := m.Arg(0)
		prev := acts[sig].handler
		acts[sig] = sigAction{handler: m.Arg(1)}
		m.Ret(prev)
	})
	reg("_signal", m.importFn("_bsd_signal"))
	reg("_sigprocmask", func(m *Machine) {
		if p := m.Arg(2); p != 0 {
			m.w32(p, 0)
			m.w32(p+4, 0)
		}
		m.Ret(0)
	})
	reg("_pthread_sigmask", m.importFn("_sigprocmask"))
	reg("_sigemptyset", func(m *Machine) { m.w32(m.Arg(0), 0); m.w32(m.Arg(0)+4, 0); m.Ret(0) })
	reg("_sigfillset", func(m *Machine) { m.w32(m.Arg(0), ^uint32(0)); m.w32(m.Arg(0)+4, ^uint32(0)); m.Ret(0) })
	reg("_sigaddset", func(m *Machine) {
		if s := m.Arg(1) - 1; s < 64 {
			p := m.Arg(0) + s/32*4
			m.w32(p, m.r32(p)|1<<(s%32))
		}
		m.Ret(0)
	})
	reg("_sigdelset", func(m *Machine) {
		if s := m.Arg(1) - 1; s < 64 {
			p := m.Arg(0) + s/32*4
			m.w32(p, m.r32(p)&^(1<<(s%32)))
		}
		m.Ret(0)
	})
	reg("_sigismember", func(m *Machine) {
		s := m.Arg(1) - 1
		m.Ret(b2u(s < 64 && m.r32(m.Arg(0)+s/32*4)&(1<<(s%32)) != 0))
	})
	// kill sends thread id a signal; the result is 0 or an errno.
	kill := func(m *Machine, id, sig uint32) uint32 {
		if sig == 0 {
			return 0 // "is it alive?"
		}
		a := acts[sig]
		if a.handler <= sigIgn {
			return 0
		}
		if id == m.curThreadID() { // to itself: now
			m.Call(a.handler, sig, 0, 0)
			return 0
		}
		if id == mainThreadID {
			m.mainSigs = append(m.mainSigs, sig)
			return 0
		}
		for _, t := range m.threads {
			if t.id == id && !t.done {
				t.sigPending = append(t.sigPending, sig)
				m.kickHelper()
				return 0
			}
		}
		return 3 // ESRCH
	}
	reg("_pthread_kill", func(m *Machine) { m.Ret(kill(m, m.Arg(0), m.Arg(1))) })
	// tkill names the thread by the kernel's number for it (gettid): the
	// one Mono's collector uses. A thread it does not reach is not
	// stopped, and what only its stack holds is taken for garbage.
	reg("_tkill", func(m *Machine) {
		if e := kill(m, m.Arg(0)-tidBase, m.Arg(1)); e != 0 {
			m.w32(m.errnoP, e)
			m.Ret(^uint32(0))
			return
		}
		m.Ret(0)
	})
	reg("_raise", func(m *Machine) {
		sig := m.Arg(0)
		if a := acts[sig]; a.handler > sigIgn {
			m.Call(a.handler, sig, 0, 0)
			m.Ret(0)
			return
		}
		m.stop("the app raised signal " + itoa32(sig))
	})
	// sigsuspend: wait for a signal; one that came is handled here (its
	// handler runs now) and the call returns -1 (EINTR)
	reg("_sigsuspend", func(m *Machine) {
		t := m.curThread
		if t == nil {
			// (the main thread: the others run meanwhile)
			var start time.Time
			for i := 0; len(m.mainSigs) == 0 && !m.givesUp(i/10, &start); i++ {
				m.mainWaits()
				m.runThreads(100000)
			}
			if len(m.mainSigs) > 0 {
				sig := m.mainSigs[0]
				m.mainSigs = m.mainSigs[1:]
				if a := acts[sig]; a.handler > sigIgn {
					m.Call(a.handler, sig, 0, 0)
				}
			}
			m.w32(m.errnoP, 4) // EINTR
			m.Ret(^uint32(0))
			return
		}
		if len(t.sigPending) == 0 {
			if m.retryLater() {
				return
			}
			m.w32(m.errnoP, 4)
			m.Ret(^uint32(0))
			return
		}
		sig := t.sigPending[0]
		t.sigPending = t.sigPending[1:]
		if a := acts[sig]; a.handler > sigIgn {
			m.Call(a.handler, sig, 0, 0)
		}
		m.w32(m.errnoP, 4) // EINTR
		m.Ret(^uint32(0))
	})
	// the end of a handler run by deliverSignal: back to where the
	// thread was, as the ucontext now says
	reg("___hopper_sigreturn", func(m *Machine) {
		t := m.curThread
		if t == nil || len(t.sigFrames) == 0 {
			m.stop("a signal handler returned with nowhere to go")
			return
		}
		f := t.sigFrames[len(t.sigFrames)-1]
		t.sigFrames = t.sigFrames[:len(t.sigFrames)-1]
		c := m.CPU
		ctx := f.saved
		mc := f.uc + 20 + 12 // uc_mcontext: trap_no, error_code, oldmask, then r0..r15, cpsr
		for i := 0; i < 16; i++ {
			ctx.R[i] = m.r32(mc + uint32(i)*4)
		}
		ctx.CPSR = m.r32(mc + 64)
		c.Restore(ctx)
		c.D, c.FPSCR = f.d, f.fpscr
	})
}

// deliverMainSignal runs the main thread's handler for its first pending
// signal, on its own stack with its registers above, where a collector
// looks for what they point at.
func (m *Machine) deliverMainSignal() {
	if len(m.mainSigs) == 0 || m.inMainSig || m.curThread != nil {
		return
	}
	sig := m.mainSigs[0]
	m.mainSigs = m.mainSigs[1:]
	a := m.sigActs[sig]
	if a.handler <= sigIgn {
		return
	}
	m.inMainSig = true
	c := m.CPU
	ctx, d, fpscr := c.Save(), c.D, c.FPSCR
	c.R[13] = (c.R[13] - 64) &^ 7
	for i, r := range ctx.R {
		m.w32(c.R[13]+uint32(i)*4, r)
	}
	m.Call(a.handler, sig, 0, 0)
	halted := c.Halted
	c.Restore(ctx)
	c.D, c.FPSCR, c.Halted = d, fpscr, halted
	m.inMainSig = false
}

// deliverSignal starts thread t's handler for its first pending signal,
// if it has one and is not already in a handler: called as it is about
// to run.
func (m *Machine) deliverSignal(t *gThread) {
	if len(t.sigPending) == 0 || len(t.sigFrames) > 0 || m.sigActs == nil {
		return
	}
	sig := t.sigPending[0]
	t.sigPending = t.sigPending[1:]
	a := m.sigActs[sig]
	if a.handler <= sigIgn {
		return
	}
	// the frame: siginfo (128 bytes) and ucontext (~744 bytes) below its sp
	sp := (t.run.R[13] - 1024) &^ 7
	uc := sp
	info := sp + 768
	clear(m.bytes(sp, 1024))
	mc := uc + 20 + 12
	for i := 0; i < 16; i++ {
		m.w32(mc+uint32(i)*4, t.run.R[i])
	}
	m.w32(mc+64, t.run.CPSR)
	m.w32(info, sig)
	t.sigFrames = append(t.sigFrames, sigFrame{saved: t.run, d: t.d, fpscr: t.fpscr, uc: uc})
	ctx := t.run
	ctx.R[0], ctx.R[1], ctx.R[2] = sig, info, uc
	ctx.R[13] = sp - 64
	ctx.R[14] = m.stubFor("___hopper_sigreturn")
	ctx.R[15] = a.handler &^ 1
	ctx.CPSR &^= 1 << 5
	if a.handler&1 != 0 {
		ctx.CPSR |= 1 << 5
	}
	ctx.IT = 0
	t.run = ctx
	t.wake = 0
}
