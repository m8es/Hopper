package ios

import (
	"fmt"
	"math"
)

func mathFloat64bits(f float64) uint64 { return math.Float64bits(f) }
func mathFloat32bits(f float32) uint32 { return math.Float32bits(f) }

// registerAll installs every implemented library function and class.
func registerAll(m *Machine) {
	registerFoundationCore(m)
	registerCollections(m)
	registerScanner(m)
	registerFoundation2(m)
	registerObjC(m)
	registerLibc(m)
	registerUIKit(m)
	registerLayers(m)
	registerCG(m)
	registerImages(m)
	registerEvents(m)
	registerViewControllers(m)
	for _, f := range extraRegistrations {
		f(m)
	}
	registerThreads(m) // last: replaces the single-thread stand-ins
	wrapGLFlush(m)
}

// extraRegistrations lets other files add libraries.
var extraRegistrations []func(m *Machine)

// Start sets up the main thread and runs the app's start-up: its static
// initializers, +load methods, then main (through crt1's start). It returns
// when the app's code hands control to the system (UIApplicationMain) or
// stops.
func (m *Machine) Start() {
	c := m.CPU
	// stack: argc, argv[0], 0, envp 0, apple 0 (as the kernel leaves it)
	exe := m.newCString(m.bundlePath() + "/" + m.App.Executable)
	sp := uint32(stackTop - 64)
	m.w32(sp, 1)
	m.w32(sp+4, exe)
	m.w32(sp+8, 0)
	m.w32(sp+12, 0)
	m.w32(sp+16, exe)
	m.w32(sp+20, 0)
	c.R[13] = sp
	// static initializers (C++ constructors)
	if s, ok := m.Exe.Section("__DATA", "__mod_init_func"); ok {
		for a := s.Addr; a < s.Addr+s.Size && m.Halt == ""; a += 4 {
			// (argc, argv, envp, apple, program vars)
			m.Call(m.r32(a), 1, sp+4, sp+12, sp+16)
		}
	}
	if m.Halt != "" {
		return
	}
	m.objc.runLoads()
	if m.Halt != "" {
		return
	}
	c.R[13] = sp
	if m.Exe.EntryMain {
		m.Call(m.Exe.EntryPC, 1, sp+4, sp+12, sp+16)
	} else {
		// crt1's start reads argc from the stack
		m.Call(m.Exe.EntryPC)
	}
	if m.Halt == "" && !m.mainParked {
		m.stop("main returned")
	}
}

// Summary describes how far the app got.
func (m *Machine) Summary() string {
	return fmt.Sprintf("%s; %d imports called, %d not implemented", m.Halt, len(m.callCounts()), len(m.missing))
}

// runTimers fires due timers and delayed messages once.
func (m *Machine) runTimers() {
	if m.finishAudio != nil {
		m.finishAudio()
	}
	o := m.objc
	now := m.clock()
	// delayed performs
	if len(m.later) > 0 {
		var due []delayed
		keep := m.later[:0]
		for _, d := range m.later {
			if d.at <= now {
				due = append(due, d)
			} else {
				keep = append(keep, d)
			}
		}
		m.later = keep
		for _, d := range due {
			if m.Halt != "" {
				return
			}
			switch {
			case d.sel == blockSel:
				o.callBlock(d.target)
				o.release(d.target)
				continue
			}
			switch d.nargs {
			case 2:
				o.msgSend(d.target, d.sel, d.arg, d.arg2)
				o.release(d.target)
				o.release(d.arg)
			case 3:
				o.msgSend(d.target, d.sel, d.arg, d.arg2, d.arg3)
				o.release(d.target)
			default:
				o.msgSend(d.target, d.sel, d.arg)
				o.release(d.target)
				o.release(d.arg)
			}
		}
	}
	keep := m.timers[:0]
	var fire []uint32
	for _, t := range m.timers {
		st, ok := o.state[t].(*nsTimer)
		if !ok || !st.valid {
			o.release(t)
			continue
		}
		keep = append(keep, t)
		if st.fire <= now {
			fire = append(fire, t)
		}
	}
	m.timers = keep
	for _, t := range fire {
		if m.Halt != "" {
			return
		}
		st := o.state[t].(*nsTimer)
		o.retain(t)
		o.msgSend(st.target, st.sel, t)
		if st.repeats {
			st.fire += st.interval
			if st.fire < now {
				st.fire = now + st.interval
			}
		} else {
			st.valid = false
		}
		o.release(t)
	}
}
