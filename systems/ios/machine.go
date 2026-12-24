package ios

import (
	"encoding/binary"
	"errors"
	"fmt"
	"leapemu/ttf"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"leapemu/core/arm"
)

// Guest memory layout. The CPU runs with its MMU off, so guest addresses are
// RAM offsets.
//
// iOS: the app's image, then the import stubs, below imageLimit; the main
// thread's stack below stackTop; the heap (other threads' stacks too) from
// heapBase, above the stack: 256 MB of it in 512 MB, as an iPad of the
// time had in all (the heap below the stack had 176 MB, which Finding
// Nemo's start outgrew). Android keeps its libraries and heap above the
// stack too (androidLibBase).
const (
	// one 8-byte stub per imported function, here unless the app
	// reaches past (Machine.stubAt)
	stubBaseDefault  = 0x01000000
	stubLimitDefault = 0x01400000
	imageLimit       = 0x02000000 // the app's image and its stubs end below
	stackTop         = 0x0f000000 // the main thread's stack grows down from here
	stackSize        = 8 << 20
	heapBase         = 0x10000000
	heapLimit        = 0x20000000
	ramSize          = heapLimit

	svcCall   = 0       // stub: call import n (n in r12)
	svcReturn = 0xfffff // return trap for calls from Go into guest code
)

// HostFunc implements an imported function. It reads its arguments with
// m.Arg and returns through m.Ret (or Jumps to guest code).
type HostFunc func(m *Machine)

// Machine is a running app.
type Machine struct {
	bike bikeState // the Smart Cycle's bike (smartcycle.go)
	// AndroidTV makes an Android app see a TV box (a remote, no touch
	// screen): set before AndroidStart
	AndroidTV bool
	// AndroidCPUs is how many processors an Android app is told of (set
	// before AndroidStart; 0: 2)
	AndroidCPUs int
	fontsByName map[string]*ttf.Font                   // the app's own fonts (fonts.go)
	mkFont      func(name uint32, size float32) uint32 // makes a UIFont (widgets.go)
	mixr        *mixer                                 // sound output (mixer.go)
	inDisplay   map[uint32]bool                        // layers whose -display is running
	caAnims     map[uint32][]*runningAnim              // layer -> its running animations
	audioEnds   []audioEnd
	finishAudio func()
	appeared    map[uint32]bool // view controllers that have had viewDidAppear:
	loadNib     func(name string, owner, ext uint32) uint32
	skew        float64 // emulated time a nested run loop let pass
	// the clock (clock, advance): where it stood when this frame began
	// (clockAt and clockFrame alike), and the instructions and skew then
	clockAt, clockFrame float64
	clockIns            uint64
	clockSkew           float64
	touchEndHooks       []func(t *touchState)
	glCrop              func(t *glTex) ([4]float32, bool)
	logged              map[string]bool
	CPU                 *arm.CPU
	helper              *helperCore // the second processor, when on (cores.go)
	big                 sync.Mutex  // the Machine, with the helper on (cores.go)
	RAM                 []byte
	App                 *App
	Android             *AndroidApp // set when running an Android app (android.go)
	libs                []*ELFLib   // its libraries
	jni                 *jniState   // its Java (jni.go)
	glSetCurrent        func(g *glCtx)
	glTexImage          func(name uint32, rgba []byte, w, h int) // sets a texture's picture (gles.go)
	rq                  *rasterQueue                             // triangles waiting to be drawn (glfast.go)
	gpu                 *gpuState                                // the PC's OpenGL, when it draws (gpu.go)
	// UseGPU asks for an Android game to be drawn by the PC's graphics
	// card (set before AndroidStart; Hopper's own drawing stays if the
	// card can't be used). GPULog is told what came of it.
	UseGPU         bool
	GPULog         func(string)
	glWrap         bool      // GL calls registered from now on draw the queue first
	egl            *eglState // Android's EGL (egl.go)
	sigActs        map[uint32]sigAction
	mainSigs       []uint32 // signals waiting for the main thread
	inMainSig      bool     // it is in a handler for one
	segvFrames     []uint32 // the frames of SIGSEGV handlers running (androidsegv.go), innermost last
	javaQueue      []func() // Java work posted to other threads (android_java.go)
	inJavaQueue    bool
	activity       uint32   // the activity object's handle
	dpadHeld       [4]bool  // D-pad buttons a controller's stick stands in for (see leanStick)
	lastErr        []string // what the app last wrote to its error output (see aborted)
	frameCallbacks []*jobj  // Choreographer frame callbacks waiting for the next frame
	Exe            *MachO
	Log            func(format string, a ...any)
	Halt           string // set when the app stops: why

	imports []importSlot
	// Android: the cell that holds the running thread's table of
	// thread-specific values (and, after it, its id), and each thread's
	// table
	tlsOn       bool // Android: TPIDRURO holds the running thread's table
	tlsTables   map[uint32]uint32
	guestCode   uint32 // where the next routine of guestRoutine goes
	importIdx   map[string]int
	heap        allocator
	codesAt     uint32            // where the heap's size codes are in guest memory (Android; guestalloc.go)
	aligned     map[uint32]uint32 // memalign's addresses past the start of their block: the block
	retHit      int               // return traps seen
	retDone     []bool            // per active Call: its return trap was hit
	depth       int               // nested calls from Go into guest code
	Trace       bool
	Lenient     bool   // unimplemented calls return 0 instead of stopping (for surveying an app)
	lfAct       uint32 // a LeapFrog app's LFMainActivity object (leapfrog.go)
	iw          bool   // an IceWave game (icewave.go)
	iwButtons   uint32 // its button word
	iwSounds    map[int32]*slObject
	iwNext      int32
	fp          bool     // a First Playable game (firstplayable.go)
	na          *naState // a native activity (nativeactivity.go)
	fpVideoDone bool
	fpMusic     int32
	xaPlayers   []*xaObject    // OpenMAX AL media players (openmaxal.go)
	lfVideo     lfVideo        // the picture LeapFrog's video texture shows (lfvideo.go)
	slPlayers   []*slObject    // OpenSL ES audio players (opensl.go)
	missing     map[string]int // imports called that have no implementation

	// set from another goroutine (GiveUp): the app stops with this at the
	// next turn of Call's loop
	giveUp atomic.Pointer[string]

	stubAt uint32 // where the import stubs start, if not at stubBaseDefault

	objc *objcRuntime

	StorageDir       string // where the app's Documents, Library and tmp live
	stretBuf         uint32 // struct result buffer while a host method runs
	postNotification func(name string, object uint32)
	flushStd         func()    // logs what stdout and stderr hold without a newline yet
	timers           []uint32  // scheduled NSTimers
	later            []delayed // performSelector:...afterDelay: and friends
	uniq             uint32
	start            time.Time
	files            map[uint32]*cFile
	nextFile         uint32
	ui               uiState
	frames           int
	ticks            int64 // emulated time the frames have covered, in 1/tickRate s
	mainParked       bool  // UIApplicationMain has taken over the main thread
	parkNow          bool
	imageCache       map[string]uint32
	ctxStack         []uint32 // UIGraphics context stack
	imageCtx         []bool
	screen           *bitmap
	glPrograms       map[uint32]*glProgram
	emptyRep         uint32
	loadingView      map[uint32]bool    // view controllers inside -loadView
	threads          []*gThread         // threads other than the main one
	curThread        *gThread           // the one running (nil: main)
	mainSaved        *arm.Context       // the main thread's registers while a worker runs
	errnoP           uint32             // where errno lives
	frameHooks       []func(m *Machine) // run once a frame, after timers and animations
	tilt             [2]float64         // the lean asked for (SetTilt): right, toward, as sines
	typeHook         func(r rune)       // types into the text field being edited
	threadDepth      int                // call depth when its slice began
	yielded          bool               // the running worker gave up the processor
	inThreadRun      bool
	nextThreadID     uint32
	bundleCache      map[string][]byte // bundle files already read
	bundleOrder      []string          // their names, least recently used first
	bundleCacheSize  int               // libstdc++'s shared empty string _Rep
	laterBlocks      []uint32          // animation completion blocks to call next frame
}

type delayed struct {
	at          float64
	target, arg uint32
	arg2, arg3  uint32
	nargs       int // 0/1: one argument; 2 or 3: more
	sel         string
}

// tickRate counts emulated frame time: a common multiple of 60 frames and
// 32000 sound samples a second, so both are whole numbers of ticks.
const tickRate = 960000

// clock is seconds since the app started: emulated time, advanced by
// each frame, so runs repeat exactly and timers keep pace with frames.
func (m *Machine) clock() float64 {
	return m.clockAt + float64(m.mainCPU().Insns-m.clockIns)*insnTime + m.skew - m.clockSkew
}

// insnTime is how long an instruction takes on the app's clock within a
// frame: about what a PC's translated code takes (a nanosecond each ran a
// frame of Barbie's heaviest ride past its sixtieth of a second, and the
// clock a fifth fast there).
const insnTime = 0.4e-9

// advance lets dt (in ticks) of the app's time pass at the start of a
// frame. Within a frame the clock moves on with the instructions run and
// the waits (skew); a frame begins dt after the one before, or where the
// clock already is when the work in between took longer, so that the
// clock keeps real pace and never goes back. (It added the instructions
// on top of the frames' time, which ran it at about twice real time in
// a Unity game: 12 million instructions a frame are 12 ms more.)
func (m *Machine) advance(dt int64) {
	m.ticks += dt
	at := max(m.clockFrame+float64(dt)/tickRate, m.clock())
	m.clockAt, m.clockFrame, m.clockIns, m.clockSkew = at, at, m.mainCPU().Insns, m.skew
}

// Now is the emulated wall clock: the start time plus emulated time, so
// every clock an app reads agrees with the frames it has been given.
func (m *Machine) Now() time.Time {
	return m.start.Add(time.Duration(m.clock() * float64(time.Second)))
}

type importSlot struct {
	name string
	fn   HostFunc
	stub uint32
	n    int // times called
}

// callCounts is how often each import has been called (those called).
func (m *Machine) callCounts() map[string]int {
	out := map[string]int{}
	for i := range m.imports {
		if s := &m.imports[i]; s.n > 0 {
			out[s.name] = s.n
		}
	}
	return out
}

// NewMachine loads an app's executable, ready to start.
func NewMachine(app *App) (*Machine, error) {
	b, err := app.ReadFile(app.Executable)
	if err != nil {
		return nil, err
	}
	exe, err := ParseMachO(b)
	if err != nil {
		return nil, err
	}
	m := &Machine{App: app, Exe: exe, RAM: make([]byte, ramSize), importIdx: map[string]int{},
		missing: map[string]int{}, Log: func(string, ...any) {}, start: time.Now()}
	m.heap.init(heapBase, heapLimit)
	// an app whose image reaches past the stubs' usual place (Finding
	// Nemo's 17 MB of code) has them just above it, below the heap
	var end uint64
	for _, s := range exe.Segments {
		if s.VMSize != 0 && s.Name != "__PAGEZERO" {
			end = max(end, uint64(s.VMAddr)+uint64(s.VMSize))
		}
	}
	if end > stubBaseDefault {
		at := (end + 0xfffff) &^ 0xfffff
		if at+stubLimitDefault-stubBaseDefault <= imageLimit {
			m.stubAt = uint32(at)
		}
	}
	for _, s := range exe.Segments {
		if s.VMSize == 0 || s.Name == "__PAGEZERO" {
			continue
		}
		if uint64(s.VMAddr)+uint64(s.VMSize) > uint64(m.stubBase()) {
			return nil, fmt.Errorf("the app is too large (%s ends at %#x)", s.Name, s.VMAddr+s.VMSize)
		}
		n := min(s.FileSize, s.VMSize)
		if uint64(s.FileOff)+uint64(n) > uint64(len(exe.data)) {
			return nil, fmt.Errorf("segment %s runs past the end of the file", s.Name)
		}
		copy(m.RAM[s.VMAddr:], exe.data[s.FileOff:s.FileOff+n])
	}
	m.initCPU()
	m.objc = newObjC(m)
	registerAll(m)
	if err := m.bindImports(); err != nil {
		return nil, err
	}
	if err := m.objc.loadImage(); err != nil {
		return nil, err
	}
	return m, nil
}

type nullBus struct{}

// Read gives zeros, except in the page Linux maps at the top of every ARM
// process: its "kuser helpers", small routines at fixed addresses that
// code built for old ARM cores calls for atomics and the thread pointer
// (Adobe AIR's runtime calls __kuser_cmpxchg at 0xffff0fc0). The code
// here is the kernel's own.
func (nullBus) Read(addr uint32, size int) uint32 {
	if addr >= 0xffff0f60 {
		if w, ok := kuserPage[addr&^3]; ok {
			return w
		}
	}
	return 0
}

var kuserPage = func() map[uint32]uint32 {
	p := map[uint32]uint32{}
	put := func(a uint32, ws ...uint32) {
		for i, w := range ws {
			p[a+uint32(i)*4] = w
		}
	}
	// __kuser_cmpxchg64(oldval *, newval *, ptr *)
	put(0xffff0f60, 0xe92d00f0, 0xe1c040d0, 0xe1c160d0, 0xe1b20f9f, 0xe0303004, 0x00313005,
		0x01a23f96, 0x03330001, 0x0afffff9, 0xe8bd00f0, 0xe2730000, 0xe12fff1e)
	// __kuser_memory_barrier
	put(0xffff0fa0, 0xf57ff05b, 0xe12fff1e)
	// __kuser_cmpxchg(oldval, newval, ptr): 0 (and C set) if stored
	put(0xffff0fc0, 0xe1923f9f, 0xe0533000, 0x01823f91, 0x03330001, 0x0afffffa, 0xe2730000, 0xe12fff1e)
	// __kuser_get_tls
	put(0xffff0fe0, 0xee1d0f70, 0xe12fff1e)
	// __kuser_helper_version
	put(0xffff0ffc, 3)
	return p
}()

func (nullBus) Write(addr uint32, size int, v uint32) {}

// stop halts the app with a reason.
func (m *Machine) stop(why string) {
	if m.Halt == "" {
		if m.flushStd != nil {
			m.flushStd() // the last words, often an error with no newline
		}
		m.Halt = why
		m.Log("ios: stopped: %s", why)
	}
	m.CPU.Halted = true
}

// ---- imports ----

// Register implements an imported function by name (with its leading
// underscore, as the executable names it).
func (m *Machine) Register(name string, fn HostFunc) {
	if m.glWrap {
		fn = glFlushFirst(name, fn)
	}
	if i, ok := m.importIdx[name]; ok {
		m.imports[i].fn = fn
		return
	}
	stub := m.stubBase() + uint32(len(m.imports))*8
	m.importIdx[name] = len(m.imports)
	m.imports = append(m.imports, importSlot{name: name, fn: fn, stub: stub})
	idx := uint32(len(m.imports) - 1)
	// svc #(index+1); bx lr — index 0 is never used so a stray "svc #0" stops
	m.w32(stub, 0xef000000|(idx+1))
	m.w32(stub+4, 0xe12fff1e)
}

// stubFor returns the address guest code calls for an import, creating an
// unimplemented stub if needed.
func (m *Machine) stubFor(name string) uint32 {
	if i, ok := m.importIdx[name]; ok {
		return m.imports[i].stub
	}
	m.Register(name, nil)
	return m.imports[len(m.imports)-1].stub
}

// data symbols: imports that are variables or constants, not functions
var dataSymbols = map[string]func(m *Machine) uint32{}

func (m *Machine) bindImports() error {
	lazy := map[string]bool{}
	for _, b := range m.Exe.Binds {
		if b.Lazy {
			lazy[b.Symbol] = true
		}
	}
	resolved := map[string]uint32{}
	for _, b := range m.Exe.Binds {
		v, ok := resolved[b.Symbol]
		if !ok {
			_, isFunc := m.importIdx[b.Symbol]
			own, defined := m.Exe.Symbols[b.Symbol]
			switch {
			case defined && own != 0 && m.importIdx[b.Symbol] == 0 && dataSymbols[b.Symbol] == nil:
				v = own // the app defines it itself (weak definitions, C++ templates)
			case dataSymbols[b.Symbol] != nil:
				v = dataSymbols[b.Symbol](m)
			case strings.HasPrefix(b.Symbol, "_OBJC_CLASS_$_") || strings.HasPrefix(b.Symbol, "_OBJC_METACLASS_$_"):
				v = m.objc.classSymbol(b.Symbol)
			case constants[b.Symbol] != nil || looksLikeStringConstant(b.Symbol) && !lazy[b.Symbol] && !isFunc:
				v = m.objc.constant(b.Symbol)
			case lazy[b.Symbol] || isFunc:
				v = m.stubFor(b.Symbol)
			case isDataName(b.Symbol) || looksLikeStringConstant(b.Symbol):
				v = m.objc.constant(b.Symbol)
			default:
				v = m.stubFor(b.Symbol)
			}
			resolved[b.Symbol] = v
		}
		m.w32(b.Addr, v+uint32(b.Addend))
	}
	if uint32(len(m.imports))*8 >= m.stubLimit()-m.stubBase()-8 {
		return errors.New("too many imports")
	}
	return nil
}

// isDataName guesses that an import is a variable: constants (kCF..., NS...Key,
// UI...Notification) and C++ vtables.
func isDataName(s string) bool {
	if strings.HasPrefix(s, "__ZTV") || strings.HasPrefix(s, "__ZTI") || strings.HasPrefix(s, "_k") {
		return true
	}
	for _, suf := range []string{"Key", "Notification", "Identity", "Mode", "Category", "Constant", "Name", "Type", "Domain", "Attribute", "AttributeName"} {
		if strings.HasSuffix(s, suf) && !strings.HasPrefix(s, "_CF") && !strings.HasPrefix(s, "_CG") && !strings.HasPrefix(s, "_gl") {
			return true
		}
	}
	return false
}

func (m *Machine) svc(c *arm.CPU, imm uint32) {
	switch {
	case imm == svcReturn:
		m.retHit++
		// calls nest strictly, so the trap belongs to the innermost Call
		if n := len(m.retDone); n > 0 {
			m.retDone[n-1] = true
		}
		c.Halted = true
		return
	case imm == 0 && m.Android != nil: // a Linux system call, made directly
		m.linuxSyscall(c)
		return
	case imm == 0 || int(imm) > len(m.imports):
		m.stop(fmt.Sprintf("stray SVC #%d at %#x", imm, c.R[15]))
		return
	}
	m.deliverMainSignal()
	s := &m.imports[imm-1]
	s.n++
	if m.Trace {
		if s.name == "_objc_msgSend" && c.R[0] != 0 {
			m.Log("ios: [%s %s] (%#x, %#x) from %#x self %#x", m.objc.className(m.objc.isa(c.R[0])), m.objc.selName(c.R[1]), c.R[2], c.R[3], c.R[14], c.R[0])
		} else {
			m.Log("ios: [%x] %s(%#x, %#x, %#x, %#x) from %#x", m.curThreadID(), s.name, c.R[0], c.R[1], c.R[2], c.R[3], c.R[14])
			switch s.name {
			case "_open", "_fopen", "_stat", "_lstat", "_opendir", "_access", "_mkdir", "_unlink", "_rename":
				m.Log("ios:   path %q", m.cstring(c.R[0]))
			}
		}
	}
	if s.fn == nil {
		m.missing[s.name]++
		if m.Lenient {
			if m.missing[s.name] == 1 {
				m.Log("ios: missing %s (returning 0)", s.name)
			}
			c.R[0], c.R[1] = 0, 0
			return
		}
		m.stop(fmt.Sprintf("%s is not implemented (called from %#x)", s.name, c.R[14]&^1))
		return
	}
	s.fn(m)
}

// Missing lists the unimplemented imports the app has called.
func (m *Machine) Missing() []string {
	var out []string
	for k := range m.missing {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ---- arguments and results (AAPCS) ----

// Arg returns 32-bit argument i: r0-r3, then the stack.
func (m *Machine) Arg(i int) uint32 {
	if i < 4 {
		return m.CPU.R[i]
	}
	return m.r32(m.CPU.R[13] + uint32(i-4)*4)
}

// ArgF returns a float argument passed in core registers (iOS armv7 uses
// the soft-float calling convention).
func (m *Machine) ArgF(i int) float32 { return math.Float32frombits(m.Arg(i)) }

// ArgD returns a double from argument words i and i+1 (callers align
// doubles to even words).
func (m *Machine) ArgD(i int) float64 {
	return math.Float64frombits(uint64(m.Arg(i)) | uint64(m.Arg(i+1))<<32)
}

// Ret sets the 32-bit result.
func (m *Machine) Ret(v uint32) { m.CPU.R[0] = v }

// Ret64 sets a 64-bit result (r0:r1).
func (m *Machine) Ret64(v uint64) { m.CPU.R[0], m.CPU.R[1] = uint32(v), uint32(v>>32) }

// RetF and RetD return floating point values in core registers.
func (m *Machine) RetF(v float32) { m.CPU.R[0] = math.Float32bits(v) }
func (m *Machine) RetD(v float64) { m.Ret64(math.Float64bits(v)) }

// Call runs a guest function and returns r0 (r1 in the second result).
// Arguments beyond the fourth go on the stack.
func (m *Machine) Call(fn uint32, args ...uint32) (uint32, uint32) {
	c := m.CPU
	saved := c.Save()
	sp := c.R[13]
	if len(args) > 4 {
		extra := args[4:]
		sp -= uint32(len(extra)) * 4
		sp &^= 7
		for i, a := range extra {
			m.w32(sp+uint32(i)*4, a)
		}
	} else {
		sp &^= 7
	}
	for i := 0; i < 4; i++ {
		if i < len(args) {
			c.R[i] = args[i]
		} else {
			c.R[i] = 0
		}
	}
	c.R[13] = sp
	c.R[14] = m.stubLimit() - 8 // the return trap (ARM code)
	c.Enter(fn)
	c.Halted = false
	m.depth++
	m.retDone = append(m.retDone, false)
	me := len(m.retDone) - 1
	for !m.retDone[me] && m.Halt == "" {
		if m.parkNow {
			m.parkNow = false
			break
		}
		c.Halted = false
		m.runCPU(c, 1<<20)
		m.checkTranslator()
		if why := m.giveUp.Load(); why != nil && m.Halt == "" {
			m.stop(*why)
		}
		if !c.Halted && len(m.threads) > 0 && m.curThread == nil && !m.retDone[me] {
			// the main thread is busy (perhaps waiting on a worker in a
			// loop): let the workers have a turn
			m.runThreads(200000)
			m.deliverMainSignal()
		}
		if m.depth > 200 {
			m.stop("calls nested too deeply")
		}
	}
	m.depth--
	m.retDone = m.retDone[:me]
	r0, r1 := c.R[0], c.R[1]
	c.Restore(saved)
	if m.Halt != "" {
		c.Halted = true
	} else {
		c.Halted = false
	}
	return r0, r1
}

// checkTranslator stops the app, saying why in the log, when translated
// code itself has failed (a fault the translator's checks missed).
func (m *Machine) checkTranslator() {
	if f := m.CPU.JITFault(); f != "" && m.Halt == "" {
		if m.GPULog != nil {
			m.GPULog("translator: " + f)
		}
		m.stop("the translated code failed: " + f)
	}
}

// ---- memory ----

func (m *Machine) ok(a, n uint32) bool {
	return uint64(a)+uint64(n) <= uint64(len(m.RAM)) && a >= 0x1000
}

func (m *Machine) r8(a uint32) byte {
	if !m.ok(a, 1) {
		m.stop(fmt.Sprintf("read from %#x", a))
		return 0
	}
	return m.RAM[a]
}
func (m *Machine) r16(a uint32) uint16 {
	if !m.ok(a, 2) {
		m.stop(fmt.Sprintf("read from %#x", a))
		return 0
	}
	return binary.LittleEndian.Uint16(m.RAM[a:])
}
func (m *Machine) r32(a uint32) uint32 {
	if !m.ok(a, 4) {
		m.stop(fmt.Sprintf("read from %#x", a))
		return 0
	}
	return binary.LittleEndian.Uint32(m.RAM[a:])
}
func (m *Machine) w8(a uint32, v byte) {
	if !m.ok(a, 1) {
		m.stop(fmt.Sprintf("write to %#x", a))
		return
	}
	m.RAM[a] = v
}
func (m *Machine) w16(a uint32, v uint16) {
	if !m.ok(a, 2) {
		m.stop(fmt.Sprintf("write to %#x", a))
		return
	}
	binary.LittleEndian.PutUint16(m.RAM[a:], v)
}
func (m *Machine) w32(a uint32, v uint32) {
	if !m.ok(a, 4) {
		m.stop(fmt.Sprintf("write to %#x", a))
		return
	}
	binary.LittleEndian.PutUint32(m.RAM[a:], v)
}
func (m *Machine) r64(a uint32) uint64 { return uint64(m.r32(a)) | uint64(m.r32(a+4))<<32 }
func (m *Machine) w64(a uint32, v uint64) {
	m.w32(a, uint32(v))
	m.w32(a+4, uint32(v>>32))
}

// bytes returns guest memory [a, a+n) (nil if out of range).
func (m *Machine) bytes(a, n uint32) []byte {
	if n == 0 {
		return nil
	}
	if !m.ok(a, n) {
		m.stop(fmt.Sprintf("access to %#x+%d", a, n))
		return nil
	}
	return m.RAM[a : a+n]
}

// cstring reads a NUL-terminated string.
func (m *Machine) cstring(a uint32) string {
	if a == 0 || !m.ok(a, 1) {
		return ""
	}
	e := a
	for e < uint32(len(m.RAM)) && m.RAM[e] != 0 {
		e++
	}
	return string(m.RAM[a:e])
}

// cnum reads the start of a string a number is parsed from: its leading
// white space and at most 400 bytes more. A parser that steps through a
// big text with strtod would otherwise copy the whole rest of the text at
// each number.
func (m *Machine) cnum(a uint32) string {
	if a == 0 || !m.ok(a, 1) {
		return ""
	}
	e := a
	for e < uint32(len(m.RAM)) && (m.RAM[e] == ' ' || m.RAM[e] >= '\t' && m.RAM[e] <= '\r') {
		e++
	}
	for lim := e + 400; e < uint32(len(m.RAM)) && e < lim && m.RAM[e] != 0; e++ {
	}
	return string(m.RAM[a:e])
}

// cstringMax reads a string of at most n bytes.
func (m *Machine) cstringMax(a uint32, n int) string {
	if a == 0 || !m.ok(a, 1) {
		return ""
	}
	e := a
	for lim := a + uint32(n); e < uint32(len(m.RAM)) && e < lim && m.RAM[e] != 0; e++ {
	}
	return string(m.RAM[a:e])
}

// newCString copies a string into a new heap block.
func (m *Machine) newCString(s string) uint32 {
	p := m.malloc(uint32(len(s) + 1))
	copy(m.RAM[p:], s)
	m.RAM[p+uint32(len(s))] = 0
	return p
}

// logOnce logs a message the first time it is seen.
func (m *Machine) logOnce(s string) {
	if m.logged == nil {
		m.logged = map[string]bool{}
	}
	if !m.logged[s] && m.Log != nil {
		m.logged[s] = true
		m.Log("ios: %s", s)
	}
}

func fmtSprintf(f string, a ...any) string { return fmt.Sprintf(f, a...) }

// stubBase and stubLimit bound the import stubs; the return trap is the
// last 8 bytes.
func (m *Machine) stubBase() uint32 {
	if m.stubAt != 0 {
		return m.stubAt
	}
	return stubBaseDefault
}

func (m *Machine) stubLimit() uint32 { return m.stubBase() + stubLimitDefault - stubBaseDefault }
