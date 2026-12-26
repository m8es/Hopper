// Package flash plays Flash movies (.swf). The player is Ruffle
// (https://ruffle.rs) with a renderer that needs no graphics card, built to
// WebAssembly (player/, build.sh) and run in this process by wazero. A
// movie sees no files, network or clock but what this package gives it, and
// everything about it lies in the module's memory: a copy of that is a save
// state, and the same inputs always give the same run.
package flash

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

//go:embed flash.wasm.gz
var packed []byte

// SampleRate is the rate of the sound (16-bit stereo).
const SampleRate = 32000

// Options say how a movie is started.
type Options struct {
	// URL is the address the movie believes it was loaded from.
	URL string
	// Params are its FlashVars.
	Params map[string]string
	// Scale is how many pixels a pixel of the movie gets each way (0: 1).
	Scale float64
	// Seed and Start fix chance and the clock it sees; the same ones give
	// the same run. A zero Start is the time now.
	Seed  uint64
	Start time.Time
	// Saves are what it stored in earlier runs, by name.
	Saves map[string][]byte
	// File finds a file the movie asks for beside itself, by its address.
	File func(url string) ([]byte, bool)
	// Log gets the movie's trace lines and the player's warnings.
	Log func(line string)
}

// Machine is a running movie.
type Machine struct {
	ctx  context.Context
	mod  api.Module
	mem  api.Memory
	opt  Options
	fn   map[string]api.Function
	host hostState

	crash string // the last thing it said before stopping
	file  []byte
	w, h  int
	fps   float64
	owed  int // samples due, in 1/60ths
}

// hostState is what this side keeps for the movie: it goes into save states.
type hostState struct {
	Now   int64 // the clock, in nanoseconds since Start
	Start int64 // Start in Unix nanoseconds
	Rand  uint64
	Saves int64 // counts every time saved games changed
}

type machineKey struct{}

// engine holds the compiled player, shared by all machines.
var engine struct {
	mu   sync.Mutex
	rt   wazero.Runtime
	code wazero.CompiledModule
	err  error
}

// CacheDir, if set before the first movie starts, keeps the compiled player
// between runs of the program, so it starts at once.
var CacheDir string

func compiled() (wazero.Runtime, wazero.CompiledModule, error) {
	e := &engine
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.code != nil || e.err != nil {
		return e.rt, e.code, e.err
	}
	e.rt, e.code, e.err = compile()
	return e.rt, e.code, e.err
}

// Ready compiles the player now, so that the first movie starts at once.
func Ready() error {
	_, _, err := compiled()
	return err
}

func compile() (wazero.Runtime, wazero.CompiledModule, error) {
	z, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, nil, err
	}
	code, err := io.ReadAll(z)
	if err != nil {
		return nil, nil, err
	}
	ctx := context.Background()
	cfg := wazero.NewRuntimeConfig()
	if CacheDir != "" {
		// without a cache it only starts slower
		if c, err := wazero.NewCompilationCacheWithDir(CacheDir); err == nil {
			cfg = cfg.WithCompilationCache(c)
		}
	}
	rt := wazero.NewRuntimeWithConfig(ctx, cfg)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		return nil, nil, err
	}
	of := func(ctx context.Context) *Machine { return ctx.Value(machineKey{}).(*Machine) }
	str := func(m api.Module, at, n uint32) string {
		b, _ := m.Memory().Read(at, n)
		return string(b)
	}
	_, err = rt.NewHostModuleBuilder("hopper").
		NewFunctionBuilder().WithFunc(func(ctx context.Context, m api.Module, kind, at, n uint32) {
		s, fm := str(m, at, n), of(ctx)
		if kind == 2 {
			fm.crash = s
		}
		if fm.opt.Log != nil {
			fm.opt.Log(s)
		}
	}).Export("log").
		NewFunctionBuilder().WithFunc(func(ctx context.Context, m api.Module, at, n uint32) int64 {
		fm := of(ctx)
		if fm.opt.File == nil {
			return -1
		}
		b, ok := fm.opt.File(str(m, at, n))
		if !ok {
			return -1
		}
		fm.file = b
		return int64(len(b))
	}).Export("file_size").
		NewFunctionBuilder().WithFunc(func(ctx context.Context, m api.Module, to uint32) {
		fm := of(ctx)
		m.Memory().Write(to, fm.file)
		fm.file = nil
	}).Export("file_read").
		NewFunctionBuilder().WithFunc(func(ctx context.Context, m api.Module, at, n uint32) {
		// pages a game links to stay closed
		if fm := of(ctx); fm.opt.Log != nil {
			fm.opt.Log("wants to open " + str(m, at, n))
		}
	}).Export("open_url").
		Instantiate(ctx)
	if err != nil {
		return nil, nil, err
	}
	mod, err := rt.CompileModule(ctx, code)
	return rt, mod, err
}

// tickRead is how far the clock moves when it is read, so a movie that
// waits for time to pass gets there.
const tickRead = 20 * time.Microsecond

// randSource gives the movie its chance numbers.
type randSource struct{ m *Machine }

func (r randSource) Read(p []byte) (int, error) {
	for i := range p {
		if i%8 == 0 {
			r.m.host.Rand += 0x9e3779b97f4a7c15
		}
		p[i] = byte(mix(r.m.host.Rand) >> (i % 8 * 8))
	}
	return len(p), nil
}

func mix(z uint64) uint64 {
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

// instance makes a module of the player that belongs to m.
func (m *Machine) instance() error {
	rt, code, err := compiled()
	if err != nil {
		return err
	}
	m.ctx = context.WithValue(context.Background(), machineKey{}, m)
	read := func() int64 {
		m.host.Now += int64(tickRead)
		return m.host.Now
	}
	cfg := wazero.NewModuleConfig().WithName("").WithStartFunctions("_initialize").
		WithRandSource(randSource{m}).
		WithNanotime(read, 1000).
		WithWalltime(func() (int64, int32) {
			t := m.host.Start + read()
			return t / 1e9, int32(t % 1e9)
		}, 1000)
	m.mod, err = rt.InstantiateModule(m.ctx, code, cfg)
	if err != nil {
		return err
	}
	m.mem = m.mod.Memory()
	m.fn = map[string]api.Function{}
	return nil
}

// New starts a movie.
func New(swf []byte, opt Options) (*Machine, error) {
	if !IsSWF(swf) {
		return nil, errors.New("this is not a Flash movie (.swf)")
	}
	if opt.Scale <= 0 {
		opt.Scale = 1
	}
	if opt.Start.IsZero() {
		opt.Start = time.Now()
	}
	if opt.Seed == 0 {
		opt.Seed = rand.Uint64()
	}
	if opt.URL == "" {
		opt.URL = "file:///movie.swf"
	}
	m := &Machine{opt: opt}
	m.host.Start, m.host.Rand = opt.Start.UnixNano(), opt.Seed
	if err := m.instance(); err != nil {
		return nil, err
	}
	fail := func(err error) (*Machine, error) {
		m.Close()
		return nil, err
	}
	for name, b := range opt.Saves {
		at, n, err := m.put([]byte(name))
		if err != nil {
			return fail(err)
		}
		dat, dn, err := m.put(b)
		if err != nil {
			return fail(err)
		}
		if _, err := m.call("hopper_put_save", at, n, dat, dn); err != nil {
			return fail(err)
		}
	}
	var params strings.Builder
	for k, v := range opt.Params {
		fmt.Fprintf(&params, "%s=%s\n", k, v)
	}
	var args []uint64
	for _, b := range [][]byte{swf, []byte(opt.URL), []byte(params.String())} {
		at, n, err := m.put(b)
		if err != nil {
			return fail(err)
		}
		args = append(args, at, n)
	}
	r, err := m.call("hopper_load", append(args, api.EncodeF64(opt.Scale))...)
	if err != nil {
		return fail(err)
	}
	if int32(r) != 0 {
		return fail(errors.New("Flash can't start this movie: " + m.crash))
	}
	return m, m.look()
}

// look reads what stays the same for a movie.
func (m *Machine) look() error {
	size, err := m.call("hopper_size")
	if err != nil {
		return err
	}
	fps, err := m.call("hopper_fps")
	m.w, m.h, m.fps = int(size>>16), int(size&0xffff), api.DecodeF64(fps)
	return err
}

// IsSWF reports whether b starts like a Flash movie.
func IsSWF(b []byte) bool {
	return len(b) >= 8 && (b[0] == 'F' || b[0] == 'C' || b[0] == 'Z') && b[1] == 'W' && b[2] == 'S'
}

// Close ends the movie and frees its memory.
func (m *Machine) Close() error {
	if m.mod == nil {
		return nil
	}
	return m.mod.Close(m.ctx)
}

func (m *Machine) call(name string, args ...uint64) (uint64, error) {
	f := m.fn[name]
	if f == nil {
		f = m.mod.ExportedFunction(name)
		if f == nil {
			return 0, errors.New("the Flash player has no " + name)
		}
		m.fn[name] = f
	}
	r, err := f.Call(m.ctx, args...)
	if err != nil {
		if m.crash != "" {
			return 0, errors.New("the Flash player stopped: " + m.crash)
		}
		return 0, fmt.Errorf("the Flash player stopped: %w", err)
	}
	if len(r) == 0 {
		return 0, nil
	}
	return r[0], nil
}

// must is call for what can only fail when the player crashes; the session
// catches the panic and shows it.
func (m *Machine) must(name string, args ...uint64) uint64 {
	r, err := m.call(name, args...)
	if err != nil {
		panic(err)
	}
	return r
}

func (m *Machine) put(b []byte) (at, n uint64, err error) {
	at, err = m.call("hopper_alloc", uint64(len(b)))
	if err != nil {
		return 0, 0, err
	}
	if len(b) > 0 && !m.mem.Write(uint32(at), b) {
		return 0, 0, errors.New("no room for the movie")
	}
	return at, uint64(len(b)), nil
}

// Size is the picture's size, and FPS the movie's own frames a second.
func (m *Machine) Size() (w, h int) { return m.w, m.h }
func (m *Machine) FPS() float64     { return m.fps }

// Tick is a sixtieth of a second.
const Tick = time.Second / 60

// RunTick runs a sixtieth of a second and returns its sound (nil when
// quiet is set, which only skips copying it out).
func (m *Machine) RunTick(quiet bool) []byte {
	next := m.host.Now - m.host.Now%int64(Tick) + int64(Tick)
	m.must("hopper_tick", api.EncodeF64(1000.0/60))
	if m.host.Now < next {
		m.host.Now = next
	}
	m.owed += SampleRate
	n := m.owed / 60
	m.owed %= 60
	at := m.must("hopper_audio", uint64(n))
	if quiet {
		return nil
	}
	b, _ := m.mem.Read(uint32(at), uint32(n*4))
	return bytes.Clone(b)
}

// Picture draws the picture into dst (RGBA; reused when it fits). changed is
// false when it is the same as at the last call; dst then stays as it is.
func (m *Machine) Picture(dst []byte) (pix []byte, changed bool) {
	n := m.w * m.h * 4
	always := uint64(0)
	if len(dst) != n {
		dst, always = make([]byte, n), 1
	}
	if m.must("hopper_render", always) == 0 {
		return dst, false
	}
	at := m.must("hopper_pixels")
	b, _ := m.mem.Read(uint32(at), uint32(n))
	copy(dst, b)
	return dst, true
}

// MouseMove puts the mouse on a pixel of the picture.
func (m *Machine) MouseMove(x, y float64) {
	m.must("hopper_mouse_move", api.EncodeF64(x), api.EncodeF64(y))
}

// Mouse buttons.
const (
	Left = iota
	Middle
	Right
)

// MouseButton presses or lets go of a mouse button where the mouse is.
func (m *Machine) MouseButton(b int, down bool) {
	m.must("hopper_mouse_button", uint64(b), flag(down))
}

// Wheel turns the mouse wheel (up is positive).
func (m *Machine) Wheel(lines float64) { m.must("hopper_wheel", api.EncodeF64(lines)) }

// Key presses or lets go of a key, by Flash's number for it (Key.LEFT is
// 37; letters are their capitals).
func (m *Machine) Key(code int, down bool) { m.must("hopper_key", uint64(code), flag(down)) }

// Text types a character into the text field that has the focus.
func (m *Machine) Text(c rune) { m.must("hopper_text", uint64(c)) }

// Pointer is what the mouse pointer should be over the picture.
type Pointer int

// The pointers a movie can ask for.
const (
	PointerNone Pointer = iota // the movie draws its own, or wants none
	PointerArrow
	PointerHand
	PointerText
)

func (m *Machine) Pointer() Pointer { return Pointer(m.must("hopper_pointer")) }

// Thing is something on the movie's stage.
type Thing struct {
	Deep   int    // how deep it is nested; what holds it comes before it
	Kind   string // MovieClip, Graphic, EditText, Bitmap, Avm2Button, ...
	Name   string // its instance name
	Class  string // its class, or its character's number in the file
	X0, Y0 float64
	X1, Y1 float64 // its bounds, in the movie's pixels
	Frame  int     // the frame it is at
	Alpha  float64 // how opaque it is (0 when it is hidden; a button that works is never quite 0)
	Text   string
}

// Stage lists what is on the stage, from back to front.
func (m *Machine) Stage() []Thing {
	var out []Thing
	for l := range strings.Lines(m.text(m.must("hopper_stage"))) {
		f := strings.Split(strings.TrimSuffix(l, "\n"), "\t")
		if len(f) != 11 {
			continue
		}
		t := Thing{Kind: f[1], Name: f[2], Class: f[3], Text: f[10]}
		t.Deep, _ = strconv.Atoi(f[0])
		for i, v := range []*float64{&t.X0, &t.Y0, &t.X1, &t.Y1} {
			*v, _ = strconv.ParseFloat(f[4+i], 64)
		}
		t.Frame, _ = strconv.Atoi(f[8])
		t.Alpha, _ = strconv.ParseFloat(f[9], 64)
		out = append(out, t)
	}
	return out
}

// Values reads variables of the movie's program by their paths, such as
// "_root.hero.health": "undefined" for one that is not there. In an
// ActionScript 3 movie a step may also be the name of something on the stage,
// "#2" for the third thing in a clip or a place in an array, and the first
// step the name of a class.
func (m *Machine) Values(paths ...string) []string {
	at, n, err := m.put([]byte(strings.Join(paths, "\n")))
	if err != nil {
		panic(err)
	}
	return strings.Split(strings.TrimSuffix(m.text(m.must("hopper_values", at, n)), "\n"), "\n")
}

// Members lists what the thing at a path holds, as "name=value".
func (m *Machine) Members(path string) []string {
	v := m.Values(path + ".*")[0]
	if v == "" || v == "undefined" {
		return nil
	}
	return strings.Split(v, "\x1f")
}

// text reads what a call answered with: the place times 2^32, and the length.
func (m *Machine) text(r uint64) string {
	b, _ := m.mem.Read(uint32(r>>32), uint32(r))
	return string(b)
}

func flag(on bool) uint64 {
	if on {
		return 1
	}
	return 0
}

// Saves returns everything the movie has stored, by name, if that changed
// since the last call. flush first has the movie write out what it holds.
func (m *Machine) Saves(flush bool) (map[string][]byte, bool) {
	r := m.must("hopper_saves", flag(flush))
	if r == 0 {
		return nil, false
	}
	b, _ := m.mem.Read(uint32(r>>32), uint32(r))
	out := map[string][]byte{}
	for len(b) >= 8 {
		k, v := int(binary.LittleEndian.Uint32(b)), int(binary.LittleEndian.Uint32(b[4:]))
		if len(b) < 8+k+v {
			break
		}
		out[string(b[8:8+k])] = bytes.Clone(b[8+k : 8+k+v])
		b = b[8+k+v:]
	}
	return out, true
}

// State is a copy of a running movie.
type State struct {
	mem  []byte
	host hostState
	owed int
}

// Snapshot copies the movie as it is now. old's memory is used again if it
// is given; it must not be needed any more.
func (m *Machine) Snapshot(old *State) *State {
	s := old
	if s == nil {
		s = &State{}
	}
	b, _ := m.mem.Read(0, m.mem.Size())
	s.mem = append(s.mem[:0], b...)
	s.host, s.owed = m.host, m.owed
	return s
}

// Restore goes back to a snapshot, of this machine or of another that plays
// the same movie.
func (m *Machine) Restore(s *State) error {
	size := int(m.mem.Size())
	if len(s.mem) > size {
		if _, ok := m.mem.Grow(uint32((len(s.mem) - size + 65535) / 65536)); !ok {
			return errors.New("no room for the save state")
		}
	}
	b, _ := m.mem.Read(0, m.mem.Size())
	copy(b, s.mem)
	// memory never shrinks: what is above the copy goes back to what fresh
	// memory holds
	clear(b[len(s.mem):])
	m.host, m.owed = s.host, s.owed
	return m.look() // it may have been drawn at another scale
}

// Copy starts another machine with the same movie at the same point.
func (m *Machine) Copy() (*Machine, error) {
	c := &Machine{opt: m.opt}
	if err := c.instance(); err != nil {
		return nil, err
	}
	if err := c.Restore(m.Snapshot(nil)); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

const stateMagic = "HOPPER-FLASH-1"

// codeSum tells builds of the player apart: a copy of one's memory means
// nothing to another.
var codeSum = sync.OnceValue(func() uint64 {
	h := uint64(14695981039346656037)
	for _, b := range packed {
		h = (h ^ uint64(b)) * 1099511628211
	}
	return h
})

// WriteTo writes a snapshot out.
func (s *State) WriteTo(w io.Writer) (int64, error) {
	head := []any{[]byte(stateMagic), codeSum(), s.host, int64(s.owed), uint64(len(s.mem))}
	for _, v := range head {
		if err := binary.Write(w, binary.LittleEndian, v); err != nil {
			return 0, err
		}
	}
	z, err := gzip.NewWriterLevel(w, gzip.BestSpeed)
	if err != nil {
		return 0, err
	}
	if _, err := z.Write(s.mem); err != nil {
		return 0, err
	}
	return 0, z.Close()
}

// ErrOtherBuild means that a save state is from another version of Hopper.
var ErrOtherBuild = errors.New("this save state was made by another version of Hopper's Flash player")

// ReadState reads what WriteTo wrote.
func ReadState(r io.Reader) (*State, error) {
	magic := make([]byte, len(stateMagic))
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != stateMagic {
		return nil, errors.New("not a Flash save state")
	}
	var sum, n uint64
	var owed int64
	s := &State{}
	for _, v := range []any{&sum, &s.host, &owed, &n} {
		if err := binary.Read(r, binary.LittleEndian, v); err != nil {
			return nil, err
		}
	}
	if sum != codeSum() {
		return nil, ErrOtherBuild
	}
	if n > math.MaxUint32 {
		return nil, errors.New("not a Flash save state")
	}
	s.owed = int(owed)
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	s.mem = make([]byte, n)
	_, err = io.ReadFull(z, s.mem)
	return s, err
}
