package ios

import (
	"errors"
	"math"
	"os"
	"sync/atomic"
	"time"
)

// Android's NativeActivity: an app whose activity is all native code
// (VTech's InnoTab apps for Android). The library named by the manifest's
// android.app.lib_name exports ANativeActivity_onCreate, which fills in
// the activity's callbacks; usually native_app_glue then runs the app's
// android_main on a thread of its own, which takes the activity's
// commands from a pipe and input from an AInputQueue through ALooper.
// Hopper plays the activity: it makes the ANativeActivity, calls the
// callbacks as Android would (start, resume, window, input queue, focus)
// and serves ALooper and the input queue.

// ANativeActivity's fields (32-bit): callbacks, vm, env, clazz,
// internalDataPath, externalDataPath, sdkVersion, instance, assetManager,
// obbPath.
const naSize = 40

// the callbacks' order in ANativeActivityCallbacks
const (
	naOnStart = iota
	naOnResume
	naOnSaveInstanceState
	naOnPause
	naOnStop
	naOnDestroy
	naOnWindowFocusChanged
	naOnNativeWindowCreated
	naOnNativeWindowResized
	naOnNativeWindowRedrawNeeded
	naOnNativeWindowDestroyed
	naOnInputQueueCreated
	naOnInputQueueDestroyed
	naOnContentRectChanged
	naOnConfigurationChanged
	naOnLowMemory
	naCallbacks
)

const (
	naWindow     = 0x600 // the ANativeWindow (egl.go)
	naInputQueue = 0x7a0 // the AInputQueue
)

// naLooper is a thread's ALooper: the descriptors it watches.
type naLooper struct {
	fds []naFd
}

type naFd struct {
	fd, ident, events, cb, data uint32
	input                       bool // the input queue
}

// naEvent is an input event: a touch (motion) or a key.
type naEvent struct {
	key         bool
	action      uint32
	x, y        float32
	code        uint32
	downTime    int64
	addr        uint32 // its guest handle
	pointerID   uint32
	pointers    int
	source      uint32
	eventTimeNs int64
}

// naState is the NativeActivity runner's state.
type naState struct {
	activity  uint32
	callbacks uint32
	loopers   map[uint32]*naLooper // by thread
	byAddr    map[uint32]*naLooper
	nextLoop  uint32
	queue     []*naEvent // input waiting
	events    map[uint32]*naEvent
	nextEv    uint32
	queueLoop *naLooper
	downTime  int64
	rotFns    []uint32     // VTech's PPU_getScreenRotation: every library's own copy
	rot       atomic.Int32 // what it last said, in degrees
}

// nativeActivityLib is the library the manifest names for the native
// activity (android.app.lib_name), "" if the app has none.
func (a *AndroidApp) nativeActivityLib() string {
	b, err := a.ReadFile("AndroidManifest.xml")
	if err != nil {
		return ""
	}
	lib := ""
	axmlElements(b, func(tag string, attrs map[string]string) {
		if tag == "meta-data" && attrs["name"] == "android.app.lib_name" && lib == "" && attrs["value"] != "" {
			lib = "lib" + attrs["value"] + ".so"
		}
	})
	return lib
}

// isNativeActivity reports whether the loaded app's activity is native.
func (m *Machine) isNativeActivity() bool {
	return m.naOnCreate() != 0
}

func (m *Machine) naOnCreate() uint32 {
	name := m.Android.nativeActivityLib()
	for _, l := range m.libs {
		if name != "" && l.Name != name {
			continue
		}
		if v, ok := l.Exports["ANativeActivity_onCreate"]; ok {
			return v
		}
	}
	return 0
}

// nativeActivityStart makes the activity and takes it as far as running
// with its window and focus.
func (m *Machine) nativeActivityStart() error {
	onCreate := m.naOnCreate()
	m.na = &naState{loopers: map[uint32]*naLooper{}, byAddr: map[uint32]*naLooper{}, events: map[uint32]*naEvent{}}
	if m.Android.IsInnoTabApp() {
		// a stage library may hold its own copy of the InnoTab layer
		// (Costume Photo's libavatarStage): each copy keeps its own state
		for _, l := range m.libs {
			if f := l.Exports["PPU_getScreenRotation"]; f != 0 {
				m.na.rotFns = append(m.na.rotFns, f)
			}
		}
	}
	m.RunInitialisers()
	for _, l := range m.libs {
		if jl, ok := l.Exports["JNI_OnLoad"]; ok {
			m.Call(jl, m.jni.vm, 0)
		}
	}
	if m.Halt != "" {
		return errors.New(m.Halt)
	}
	m.lfMakeContext(2)
	if m.Android.IsInnoTabApp() {
		// the guest's (no profile: user -1) app data folder, as the
		// tablet's system software makes it
		if dir, ok := m.androidHostPath("/user.-1/appdata"); ok {
			os.MkdirAll(dir, 0o755)
		}
	}
	na := m.na
	na.callbacks = m.malloc(naCallbacks * 4)
	clear(m.bytes(na.callbacks, naCallbacks*4))
	na.activity = m.malloc(naSize)
	clear(m.bytes(na.activity, naSize))
	a := m.Android
	m.lfAct = m.Activity()
	m.w32(na.activity, na.callbacks)
	m.w32(na.activity+4, m.jni.vm)
	m.w32(na.activity+8, m.jni.env)
	m.w32(na.activity+12, m.lfAct)
	m.w32(na.activity+16, m.cstr(a.dataDir()+"/files"))
	m.w32(na.activity+20, m.cstr(a.extDir()+"/files"))
	m.w32(na.activity+24, 19)
	m.w32(na.activity+32, 0x7700) // AAssetManager_fromJava's
	m.w32(na.activity+36, m.cstr(a.obbDir()))
	m.Call(onCreate, na.activity, 0, 0)
	m.naCallback(naOnStart)
	m.naCallback(naOnResume)
	m.naCallback(naOnNativeWindowCreated, naWindow)
	m.naCallback(naOnInputQueueCreated, naInputQueue)
	m.naCallback(naOnWindowFocusChanged, 1)
	if m.Halt != "" {
		return errors.New(m.Halt)
	}
	return nil
}

// naCallback calls one of the activity's callbacks, if it set it.
func (m *Machine) naCallback(i int, args ...uint32) {
	if m.Halt != "" {
		return
	}
	if fn := m.r32(m.na.callbacks + uint32(i)*4); fn != 0 {
		m.Call(fn, append([]uint32{m.na.activity}, args...)...)
	}
}

// nativeActivityStep lets dt pass: the app's own thread draws and swaps.
func (m *Machine) nativeActivityStep(dt time.Duration) bool {
	if m.Halt != "" {
		return false
	}
	m.advance(min(max(int64(dt.Seconds()*tickRate+0.5), tickRate/240), tickRate/15))
	m.runJavaQueue()
	t0 := time.Now()
	m.runThreads(300000)
	m.runThreadsFor(t0, max(dt*3/4, time.Since(t0)*2))
	m.mixFrame()
	rot := int32(0)
	for _, f := range m.na.rotFns {
		if m.Halt != "" {
			break
		}
		if r, _ := m.Call(f); r != 0 {
			rot = int32(r)
			break
		}
	}
	m.na.rot.Store(rot)
	return m.Halt == ""
}

// AppTurns is how many quarter turns clockwise the picture should be given
// so that the app's own content is upright: VTech's InnoTab titles made for
// holding the tablet upright draw turned (PPU_setScreenRotation) on a
// landscape screen.
func (m *Machine) AppTurns() int {
	if m.na == nil {
		return 0
	}
	if r := m.na.rot.Load(); r != 0 {
		return int(4-r/90) & 3
	}
	if m.Android.IsInnoTabApp() {
		return m.Android.innoTabTurns()
	}
	return 0
}

// nativeActivityTouch queues a touch: AMotionEvent down 0, up 1, move 2.
func (m *Machine) nativeActivityTouch(kind int, x, y float64) {
	na := m.na
	action := map[int]uint32{0: 0, 1: 2, 2: 1}[kind]
	now := int64(m.clock() * 1e9)
	if kind == 0 {
		na.downTime = now
	}
	na.queue = append(na.queue, &naEvent{action: action, x: float32(x), y: float32(y), pointers: 1,
		source: 0x1002, downTime: na.downTime, eventTimeNs: now})
}

// nativeActivityKey queues a key press or release (Android key codes).
func (m *Machine) nativeActivityKey(code uint32, down bool) {
	act := uint32(1)
	if down {
		act = 0
	}
	now := int64(m.clock() * 1e9)
	m.na.queue = append(m.na.queue, &naEvent{key: true, action: act, code: code, source: 0x101, downTime: now, eventTimeNs: now})
}

// cstr puts a C string in the heap.
func (m *Machine) cstr(s string) uint32 {
	p := m.malloc(uint32(len(s) + 1))
	copy(m.bytes(p, uint32(len(s)+1)), s+"\x00")
	return p
}

func init() {
	extraRegistrations = append(extraRegistrations, registerNativeActivity)
}

func registerNativeActivity(m *Machine) {
	reg := m.Register
	looper := func(m *Machine) *naLooper {
		na := m.na
		if na == nil {
			return nil
		}
		id := m.curThreadID()
		l := na.loopers[id]
		if l == nil {
			l = &naLooper{}
			na.loopers[id] = l
			na.nextLoop++
			na.byAddr[0x7b00+na.nextLoop] = l
		}
		return l
	}
	addrOf := func(m *Machine, l *naLooper) uint32 {
		for a, x := range m.na.byAddr {
			if x == l {
				return a
			}
		}
		return 0
	}
	reg("_ALooper_prepare", func(m *Machine) {
		if l := looper(m); l != nil {
			m.Ret(addrOf(m, l))
			return
		}
		m.Ret(0)
	})
	reg("_ALooper_forThread", func(m *Machine) {
		if m.na == nil {
			m.Ret(0)
			return
		}
		if l := m.na.loopers[m.curThreadID()]; l != nil {
			m.Ret(addrOf(m, l))
			return
		}
		m.Ret(0)
	})
	reg("_ALooper_acquire", func(m *Machine) {})
	reg("_ALooper_release", func(m *Machine) {})
	reg("_ALooper_wake", func(m *Machine) {})
	// ALooper_addFd(looper, fd, ident, events, callback, data)
	reg("_ALooper_addFd", func(m *Machine) {
		if m.na == nil {
			m.Ret(0xffffffff)
			return
		}
		l := m.na.byAddr[m.Arg(0)]
		if l == nil {
			m.Ret(0xffffffff)
			return
		}
		fd := m.Arg(1)
		for i := range l.fds {
			if l.fds[i].fd == fd {
				l.fds = append(l.fds[:i], l.fds[i+1:]...)
				break
			}
		}
		l.fds = append(l.fds, naFd{fd: fd, ident: m.Arg(2), events: m.Arg(3), cb: m.Arg(4), data: m.Arg(5)})
		m.Ret(1)
	})
	reg("_ALooper_removeFd", func(m *Machine) {
		if m.na == nil {
			m.Ret(0)
			return
		}
		if l := m.na.byAddr[m.Arg(0)]; l != nil {
			for i := range l.fds {
				if l.fds[i].fd == m.Arg(1) {
					l.fds = append(l.fds[:i], l.fds[i+1:]...)
					m.Ret(1)
					return
				}
			}
		}
		m.Ret(0)
	})
	// ALooper_pollAll(timeout ms, &fd, &events, &data): an ident with
	// something to read, or ALOOPER_POLL_TIMEOUT (-3) after the wait
	poll := func(m *Machine) {
		l := looper(m)
		timeout, outFd, outEv, outData := int32(m.Arg(0)), m.Arg(1), m.Arg(2), m.Arg(3)
		if l != nil {
			for _, f := range l.fds {
				ready := false
				if f.input {
					ready = len(m.na.queue) > 0
				} else if file := m.files[f.fd-2]; f.fd >= 2 && file != nil && file.pipe != nil {
					ready = len(file.pipe.b) > 0
				}
				if !ready {
					continue
				}
				if f.cb != 0 {
					m.Call(f.cb, f.fd, 1, f.data)
					m.Ret(0xfffffffe) // ALOOPER_POLL_CALLBACK
					return
				}
				if outFd != 0 {
					m.w32(outFd, f.fd)
				}
				if outEv != 0 {
					m.w32(outEv, 1) // ALOOPER_EVENT_INPUT
				}
				if outData != 0 {
					m.w32(outData, f.data)
				}
				m.Ret(f.ident)
				return
			}
		}
		// ALOOPER_POLL_TIMEOUT. Outside a native activity the app's
		// looper never has events of its own (input comes through Java),
		// and a loop that polls until it gets none must end.
		m.Ret(0xfffffffd)
		if m.na == nil {
			return
		}
		switch {
		case timeout < 0:
			m.block(1.0 / 120)
		case timeout > 0:
			m.block(float64(timeout) / 1000)
		}
	}
	reg("_ALooper_pollAll", poll)
	reg("_ALooper_pollOnce", poll)

	// the input queue
	reg("_AInputQueue_attachLooper", func(m *Machine) {
		if m.na == nil {
			return
		}
		if l := m.na.byAddr[m.Arg(1)]; l != nil {
			l.fds = append(l.fds, naFd{fd: 0x7fff, ident: m.Arg(2), cb: m.Arg(3), data: m.Arg(4), input: true})
			m.na.queueLoop = l
		}
	})
	reg("_AInputQueue_detachLooper", func(m *Machine) {
		if m.na == nil || m.na.queueLoop == nil {
			return
		}
		l := m.na.queueLoop
		for i := range l.fds {
			if l.fds[i].input {
				l.fds = append(l.fds[:i], l.fds[i+1:]...)
				break
			}
		}
	})
	reg("_AInputQueue_hasEvents", func(m *Machine) {
		if m.na != nil && len(m.na.queue) > 0 {
			m.Ret(1)
			return
		}
		m.Ret(0)
	})
	reg("_AInputQueue_getEvent", func(m *Machine) {
		na := m.na
		if na == nil || len(na.queue) == 0 {
			m.Ret(0xffffffff)
			return
		}
		e := na.queue[0]
		na.queue = na.queue[1:]
		na.nextEv++
		e.addr = 0x7c000 + na.nextEv
		na.events[e.addr] = e
		m.w32(m.Arg(1), e.addr)
		m.Ret(0)
	})
	reg("_AInputQueue_preDispatchEvent", func(m *Machine) { m.Ret(0) })
	reg("_AInputQueue_finishEvent", func(m *Machine) {
		if m.na != nil {
			delete(m.na.events, m.Arg(1))
		}
	})
	ev := func(m *Machine) *naEvent {
		if m.na == nil {
			return nil
		}
		return m.na.events[m.Arg(0)]
	}
	retEv := func(f func(e *naEvent) uint32) HostFunc {
		return func(m *Machine) {
			if e := ev(m); e != nil {
				m.Ret(f(e))
				return
			}
			m.Ret(0)
		}
	}
	retF := func(f func(e *naEvent) float32) HostFunc {
		return func(m *Machine) {
			v := float32(0)
			if e := ev(m); e != nil {
				v = f(e)
			}
			m.RetF(v)
		}
	}
	reg("_AInputEvent_getType", retEv(func(e *naEvent) uint32 {
		if e.key {
			return 1 // AINPUT_EVENT_TYPE_KEY
		}
		return 2 // MOTION
	}))
	reg("_AInputEvent_getSource", retEv(func(e *naEvent) uint32 { return e.source }))
	reg("_AInputEvent_getDeviceId", retEv(func(e *naEvent) uint32 { return 1 }))
	reg("_AKeyEvent_getAction", retEv(func(e *naEvent) uint32 { return e.action }))
	reg("_AKeyEvent_getKeyCode", retEv(func(e *naEvent) uint32 { return e.code }))
	reg("_AKeyEvent_getRepeatCount", retEv(func(e *naEvent) uint32 { return 0 }))
	reg("_AKeyEvent_getMetaState", retEv(func(e *naEvent) uint32 { return 0 }))
	reg("_AKeyEvent_getFlags", retEv(func(e *naEvent) uint32 { return 0 }))
	reg("_AKeyEvent_getScanCode", retEv(func(e *naEvent) uint32 { return 0 }))
	reg("_AMotionEvent_getAction", retEv(func(e *naEvent) uint32 { return e.action }))
	reg("_AMotionEvent_getFlags", retEv(func(e *naEvent) uint32 { return 0 }))
	reg("_AMotionEvent_getMetaState", retEv(func(e *naEvent) uint32 { return 0 }))
	reg("_AMotionEvent_getEdgeFlags", retEv(func(e *naEvent) uint32 { return 0 }))
	reg("_AMotionEvent_getPointerCount", retEv(func(e *naEvent) uint32 { return uint32(e.pointers) }))
	reg("_AMotionEvent_getPointerId", retEv(func(e *naEvent) uint32 { return e.pointerID }))
	reg("_AMotionEvent_getToolType", retEv(func(e *naEvent) uint32 { return 1 })) // finger
	reg("_AMotionEvent_getHistorySize", retEv(func(e *naEvent) uint32 { return 0 }))
	reg("_AMotionEvent_getX", retF(func(e *naEvent) float32 { return e.x }))
	reg("_AMotionEvent_getY", retF(func(e *naEvent) float32 { return e.y }))
	reg("_AMotionEvent_getRawX", retF(func(e *naEvent) float32 { return e.x }))
	reg("_AMotionEvent_getRawY", retF(func(e *naEvent) float32 { return e.y }))
	reg("_AMotionEvent_getPressure", retF(func(e *naEvent) float32 { return 1 }))
	reg("_AMotionEvent_getSize", retF(func(e *naEvent) float32 { return 0.1 }))
	reg("_AMotionEvent_getXPrecision", retF(func(e *naEvent) float32 { return 1 }))
	reg("_AMotionEvent_getYPrecision", retF(func(e *naEvent) float32 { return 1 }))
	reg("_AMotionEvent_getAxisValue", retF(func(e *naEvent) float32 { return 0 }))
	ret64 := func(f func(e *naEvent) int64) HostFunc {
		return func(m *Machine) {
			v := int64(0)
			if e := ev(m); e != nil {
				v = f(e)
			}
			m.Ret64(uint64(v))
		}
	}
	reg("_AMotionEvent_getDownTime", ret64(func(e *naEvent) int64 { return e.downTime }))
	reg("_AMotionEvent_getEventTime", ret64(func(e *naEvent) int64 { return e.eventTimeNs }))
	reg("_AKeyEvent_getDownTime", ret64(func(e *naEvent) int64 { return e.downTime }))
	reg("_AKeyEvent_getEventTime", ret64(func(e *naEvent) int64 { return e.eventTimeNs }))

	// ANativeActivity's own calls
	reg("_ANativeActivity_finish", func(m *Machine) { m.stop("the app exited (0)") })
	reg("_ANativeActivity_setWindowFlags", func(m *Machine) {})
	reg("_ANativeActivity_setWindowFormat", func(m *Machine) {})
	reg("_ANativeActivity_showSoftInput", func(m *Machine) {})
	reg("_ANativeActivity_hideSoftInput", func(m *Machine) {})

	// sensors: a manager with none (the bike is the game's input; Unity
	// asks for the accelerometer and gyroscope and does without)
	var sensorMgr uint32
	reg("_ASensorManager_getInstance", func(m *Machine) {
		if sensorMgr == 0 {
			sensorMgr = m.malloc(16)
		}
		m.Ret(sensorMgr)
	})
	reg("_ASensorManager_getInstanceForPackage", m.importFn("_ASensorManager_getInstance"))
	reg("_ASensorManager_getDefaultSensor", func(m *Machine) { m.Ret(0) })
	reg("_ASensorManager_getSensorList", func(m *Machine) {
		if p := m.Arg(1); p != 0 {
			m.w32(p, 0)
		}
		m.Ret(0)
	})
	reg("_ASensorManager_createEventQueue", func(m *Machine) { m.Ret(m.malloc(16)) })
	reg("_ASensorManager_destroyEventQueue", func(m *Machine) { m.Ret(0) })
	reg("_ASensorEventQueue_enableSensor", func(m *Machine) { m.Ret(0xffffffff) })
	reg("_ASensorEventQueue_disableSensor", func(m *Machine) { m.Ret(0) })
	reg("_ASensorEventQueue_setEventRate", func(m *Machine) { m.Ret(0) })
	reg("_ASensorEventQueue_hasEvents", func(m *Machine) { m.Ret(0) })
	reg("_ASensorEventQueue_getEvents", func(m *Machine) { m.Ret(0) })

	// configuration: a landscape tablet, English (US)
	reg("_AConfiguration_new", func(m *Machine) { m.Ret(m.malloc(64)) })
	reg("_AConfiguration_delete", func(m *Machine) {})
	reg("_AConfiguration_fromAssetManager", func(m *Machine) {})
	reg("_AConfiguration_getOrientation", func(m *Machine) { m.Ret(2) })
	reg("_AConfiguration_getDensity", func(m *Machine) { m.Ret(160) })
	reg("_AConfiguration_getScreenSize", func(m *Machine) { m.Ret(3) })
	reg("_AConfiguration_getSdkVersion", func(m *Machine) { m.Ret(19) })
	reg("_AConfiguration_getTouchscreen", func(m *Machine) { m.Ret(3) })
	reg("_AConfiguration_getKeyboard", func(m *Machine) { m.Ret(1) })
	reg("_AConfiguration_getNavigation", func(m *Machine) { m.Ret(1) })
	reg("_AConfiguration_getLanguage", func(m *Machine) {
		if p := m.Arg(1); p != 0 {
			m.RAM[p], m.RAM[p+1] = 'e', 'n'
		}
	})
	reg("_AConfiguration_getCountry", func(m *Machine) {
		if p := m.Arg(1); p != 0 {
			m.RAM[p], m.RAM[p+1] = 'U', 'S'
		}
	})
	_ = math.Pi
}
