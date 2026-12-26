package emu

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"leapemu/systems/flash"
	"leapemu/systems/lf2000"
)

// flashCore is a running Flash movie on emu.FrameCore.
type flashCore struct {
	m     *flash.Machine
	files *flashFiles
	pcm   []byte // the last frame's sound
	save  string // where what the movie stores is kept

	mu     sync.Mutex
	events []FlashEvent // since the last frame
	held   map[FlashEvent]bool

	pointer flash.Pointer // as of the last picture (under the session's fmu)

	flashSeat // who else may play (only in some builds)
}

// FlashEvent is something done with the mouse or the keyboard.
type FlashEvent struct {
	Kind FlashEventKind
	// Code is a key by Windows' number for it, which is Flash's too, a mouse
	// button (flash.Left...), or a character.
	Code int
	// X and Y are the mouse's place in the picture's pixels, or in Y how far
	// the wheel turned.
	X, Y float64
}

// FlashEventKind says what an event is.
type FlashEventKind uint8

// The kinds of events.
const (
	FlashMove FlashEventKind = iota
	FlashDown                // a mouse button, where the mouse is
	FlashUp
	FlashWheel
	FlashKeyDown
	FlashKeyUp
	FlashText
)

// mostFlash is the biggest file read for a movie.
const mostFlash = 512 << 20

// flashFiles finds a movie, and the files that belong to it: in the .zip it
// is in, or in the folder with its name beside it, or right beside it.
type flashFiles struct {
	dirs []string
	zip  map[string]*zip.File
	z    *zip.ReadCloser
	base string // the folder of the movie in the .zip
}

func (f *flashFiles) Close() {
	if f.z != nil {
		f.z.Close()
	}
}

func readZipped(e *zip.File) ([]byte, error) {
	if e.UncompressedSize64 > mostFlash {
		return nil, errors.New(e.Name + " is too big")
	}
	r, err := e.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, mostFlash))
}

// openFlash reads the movie at p, a .swf or a .zip with one in it.
func openFlash(p string) ([]byte, *flashFiles, error) {
	name := strings.TrimSuffix(p, filepath.Ext(p))
	f := &flashFiles{dirs: []string{name, filepath.Dir(p)}}
	if strings.ToLower(filepath.Ext(p)) != ".zip" {
		b, err := os.ReadFile(p)
		return b, f, err
	}
	z, err := zip.OpenReader(p)
	if err != nil {
		return nil, nil, err
	}
	f.dirs, f.z, f.zip = nil, z, map[string]*zip.File{}
	var all []*zip.File
	for _, e := range z.File {
		n := path.Clean(strings.ReplaceAll(e.Name, `\`, "/"))
		f.zip[strings.ToLower(n)] = e
		if strings.EqualFold(path.Ext(n), ".swf") {
			all = append(all, e)
		}
	}
	if len(all) == 0 {
		f.Close()
		return nil, nil, errors.New("no Flash movie (.swf) in the zip")
	}
	// the movie to start is the one named as the zip is, or else the
	// outermost, and of those the biggest; the others are its parts
	first := func(e *zip.File) (bool, int, uint64) {
		n := strings.ReplaceAll(e.Name, `\`, "/")
		same := strings.EqualFold(strings.TrimSuffix(path.Base(n), path.Ext(n)), filepath.Base(name))
		return same, strings.Count(n, "/"), e.UncompressedSize64
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, ad, as := first(all[i])
		b, bd, bs := first(all[j])
		if a != b {
			return a
		}
		if ad != bd {
			return ad < bd
		}
		return as > bs
	})
	f.base = path.Dir(strings.ReplaceAll(all[0].Name, `\`, "/"))
	b, err := readZipped(all[0])
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return b, f, nil
}

// flashRoot is the folder a movie believes it is in.
const flashRoot = "file:///flash/"

// read finds a file by the address the movie asks for. Files elsewhere, on
// the PC or on the internet, are never read: of an address on a website the
// path is looked for here, and then only the file's name.
func (f *flashFiles) read(address string) ([]byte, bool) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, false
	}
	full := strings.TrimPrefix(u.Path, "/")
	if u.Scheme == "file" {
		full = strings.TrimPrefix(full, "flash/")
	}
	full = path.Clean(full)
	if f.zip != nil && u.Host != "" {
		// a zip of a website, as Flashpoint keeps its games
		for _, top := range []string{"content", ""} {
			if e := f.zip[strings.ToLower(path.Join(top, u.Host, full))]; e != nil {
				b, err := readZipped(e)
				return b, err == nil
			}
		}
	}
	for _, n := range []string{full, path.Base(full)} {
		if !filepath.IsLocal(filepath.FromSlash(n)) || n == "." {
			continue
		}
		if f.zip != nil {
			if e := f.zip[strings.ToLower(path.Join(f.base, n))]; e != nil {
				b, err := readZipped(e)
				return b, err == nil
			}
			continue
		}
		for _, d := range f.dirs {
			p := filepath.Join(d, filepath.FromSlash(n))
			if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Size() <= mostFlash {
				b, err := os.ReadFile(p)
				return b, err == nil
			}
		}
	}
	return nil, false
}

// FlashOK checks that a file looks like a Flash movie, or a .zip with one.
func FlashOK(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".swf":
		f, err := os.Open(p)
		if err != nil {
			return false
		}
		defer f.Close()
		b := make([]byte, 8)
		_, err = io.ReadFull(f, b)
		return err == nil && flash.IsSWF(b)
	case ".zip":
		z, err := zip.OpenReader(p)
		if err != nil {
			return false
		}
		defer z.Close()
		for _, e := range z.File {
			if strings.EqualFold(path.Ext(e.Name), ".swf") {
				return true
			}
		}
	}
	return false
}

// ReadyFlash gets the Flash player ready ahead of the first game, which
// takes seconds the first time. storeDir is where it keeps what it made.
func ReadyFlash(storeDir string) {
	flashReady.Do(func() {
		if flash.CacheDir == "" && storeDir != "" {
			flash.CacheDir = filepath.Join(storeDir, "Player")
		}
		flash.Ready()
	})
}

var flashReady sync.Once

func flashGame(cart string) ([]byte, *flashFiles, flash.Options, error) {
	swf, files, err := openFlash(cart)
	name := strings.TrimSuffix(filepath.Base(cart), filepath.Ext(cart))
	opt := flash.Options{URL: flashRoot + url.PathEscape(name) + ".swf"}
	if err == nil {
		opt.File = func(address string) ([]byte, bool) {
			// "?id=1" is the web page the movie was on, where a counter
			// is asked for with nothing before it: not the movie again
			if own, _, query := strings.Cut(address, "?"); query && own == opt.URL {
				return nil, false
			}
			return files.read(address)
		}
	}
	return swf, files, opt, err
}

// OpenFlash reads a Flash game, a .swf or a .zip, for a program that runs it
// without Hopper's window: the movie, and where it is and finds its files, as
// it does in Hopper.
func OpenFlash(cart string) ([]byte, flash.Options, error) {
	swf, _, opt, err := flashGame(cart)
	return swf, opt, err
}

// StartFlash plays the Flash movie at cart; what it stores is kept in
// storeDir. scale is how many pixels each of the movie's gets each way.
func StartFlash(storeDir, cart string, scale float64) (*Session, error) {
	if cart == "" {
		return nil, errors.New("choose a game: Flash does nothing without one")
	}
	ReadyFlash(storeDir)
	swf, files, opt, err := flashGame(cart)
	if err != nil {
		return nil, err
	}
	opt.Scale = scale
	name := strings.TrimSuffix(filepath.Base(cart), filepath.Ext(cart))
	core := &flashCore{files: files, held: map[FlashEvent]bool{}}
	if storeDir != "" {
		os.MkdirAll(storeDir, 0o755)
		core.save = filepath.Join(storeDir, name+".sav")
		opt.Saves = readFlashSaves(core.save)
	}
	core.m, err = flash.New(swf, opt)
	if err != nil {
		files.Close()
		return nil, err
	}
	core.openSeat(storeDir)
	s := StartFrameCore(core, filepath.Base(cart))
	s.fl = core
	return s, nil
}

// What a movie stores is kept as a .zip with a file for each thing.
func readFlashSaves(p string) map[string][]byte {
	z, err := zip.OpenReader(p)
	if err != nil {
		return nil
	}
	defer z.Close()
	out := map[string][]byte{}
	for _, e := range z.File {
		if b, err := readZipped(e); err == nil {
			out[strings.TrimSuffix(e.Name, ".sol")] = b
		}
	}
	return out
}

func writeFlashSaves(p string, saves map[string][]byte) error {
	return writeStateFile(p, func(f *os.File) error {
		z := zip.NewWriter(f)
		names := make([]string, 0, len(saves))
		for n := range saves {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			w, err := z.Create(n + ".sol")
			if err != nil {
				return err
			}
			if _, err := w.Write(saves[n]); err != nil {
				return err
			}
		}
		return z.Close()
	})
}

func (c *flashCore) RunFrame() {
	c.mu.Lock()
	ev := c.events
	c.events = nil
	c.mu.Unlock()
	now, later := splitTaps(c.seated(ev))
	for _, e := range now {
		c.do(e)
	}
	if len(later) > 0 {
		c.mu.Lock()
		c.events = append(later, c.events...)
		c.mu.Unlock()
	}
	c.pcm = c.m.RunTick(false)
}

// splitTaps keeps a key or button that was pressed and let go within one
// frame down until the next: a game that only looks whether a key is down
// would miss it. What came after waits with it, to stay in order.
func splitTaps(ev []FlashEvent) (now, later []FlashEvent) {
	type key struct {
		mouse bool
		code  int
	}
	pressed := map[key]bool{}
	for i, e := range ev {
		k := key{e.Kind == FlashDown || e.Kind == FlashUp, e.Code}
		switch e.Kind {
		case FlashDown, FlashKeyDown:
			pressed[k] = true
		case FlashUp, FlashKeyUp:
			if pressed[k] {
				return ev[:i], append([]FlashEvent(nil), ev[i:]...)
			}
		}
	}
	return ev, nil
}

func (c *flashCore) do(e FlashEvent) {
	switch e.Kind {
	case FlashMove:
		c.m.MouseMove(e.X, e.Y)
	case FlashDown, FlashUp:
		c.m.MouseButton(e.Code, e.Kind == FlashDown)
	case FlashWheel:
		c.m.Wheel(e.Y)
	case FlashKeyDown, FlashKeyUp:
		c.m.Key(e.Code, e.Kind == FlashKeyDown)
	case FlashText:
		c.m.Text(rune(e.Code))
	}
}

func (c *flashCore) TakeAudio() []byte { return c.pcm }

func (c *flashCore) Screen(dst []byte) ([]byte, int, int) {
	w, h := c.m.Size()
	pix, _ := c.m.Picture(dst)
	c.pointer = c.m.Pointer()
	return pix, w, h
}

// Button: the play bar's arrows are the arrow keys, Home is Enter.
func (c *flashCore) Button(b lf2000.Button, down bool) {
	if k := map[lf2000.Button]int{lf2000.BtnUp: 38, lf2000.BtnDown: 40, lf2000.BtnLeft: 37, lf2000.BtnRight: 39,
		lf2000.BtnHome: 13}[b]; k != 0 {
		c.key(k, down)
	}
}

func (c *flashCore) key(code int, down bool) {
	kind := FlashKeyUp
	if down {
		kind = FlashKeyDown
	}
	c.add(FlashEvent{Kind: kind, Code: code})
}

func (c *flashCore) add(e ...FlashEvent) {
	c.mu.Lock()
	c.events = append(c.events, e...)
	c.mu.Unlock()
}

// Touch: the mouse, which also moves without a button down.
func (c *flashCore) Touch(x, y int, down bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, FlashEvent{Kind: FlashMove, X: float64(x) + 0.5, Y: float64(y) + 0.5})
	left := FlashEvent{Kind: FlashDown, Code: flash.Left}
	if c.held[left] == down {
		return
	}
	c.held[left] = down
	if !down {
		left.Kind = FlashUp
	}
	c.events = append(c.events, left)
}

func (c *flashCore) Keep() { c.keep(false) }

func (c *flashCore) keep(flush bool) {
	c.keepSeat()
	if saves, changed := c.m.Saves(flush); changed && c.save != "" {
		writeFlashSaves(c.save, saves)
	}
}

func (c *flashCore) Close() error {
	defer c.files.Close()
	defer c.m.Close()
	// a movie writes out what it holds when it is closed
	defer func() { recover() }() // it may have crashed
	c.keep(true)
	return nil
}

// IsFlash reports whether this session is a Flash game.
func (s *Session) IsFlash() bool { return s.fl != nil }

// FlashInput gives a Flash game something done with the mouse or keyboard.
func (s *Session) FlashInput(e ...FlashEvent) {
	if s.fl != nil {
		s.fl.add(e...)
	}
}

// FlashPointer is what the mouse pointer should look like over the picture
// (false: this is no Flash game).
func (s *Session) FlashPointer() (flash.Pointer, bool) {
	if s.fl == nil {
		return flash.PointerArrow, false
	}
	s.fmu.Lock()
	defer s.fmu.Unlock()
	return s.fl.pointer, true
}

// CaptureState takes the movie's state now (as bytes, written out later).
func (c *flashCore) CaptureState(meta []byte) io.WriterTo {
	return &flashState{meta: meta, s: c.m.Snapshot(nil)}
}

const flashStateMagic = "HOPPER-FLASH"

type flashState struct {
	meta []byte
	s    *flash.State
}

func (f *flashState) WriteTo(w io.Writer) (int64, error) {
	var b bytes.Buffer
	b.WriteString(flashStateMagic)
	binary.Write(&b, binary.LittleEndian, uint32(len(f.meta)))
	b.Write(f.meta)
	n, err := w.Write(b.Bytes())
	if err != nil {
		return int64(n), err
	}
	m, err := f.s.WriteTo(w)
	return int64(n) + m, err
}

func readFlashMeta(r io.Reader) ([]byte, error) {
	head := make([]byte, len(flashStateMagic)+4)
	if _, err := io.ReadFull(r, head); err != nil || string(head[:len(flashStateMagic)]) != flashStateMagic {
		return nil, errors.New("not a Flash save state")
	}
	n := binary.LittleEndian.Uint32(head[len(flashStateMagic):])
	if n > 1<<20 {
		return nil, errors.New("not a Flash save state")
	}
	meta := make([]byte, n)
	_, err := io.ReadFull(r, meta)
	return meta, err
}

// ReadState reads what CaptureState wrote.
func (c *flashCore) ReadState(r io.Reader) ([]byte, func() error, error) {
	meta, err := readFlashMeta(r)
	if err != nil {
		return nil, nil, err
	}
	st, err := flash.ReadState(r)
	if err != nil {
		return nil, nil, err
	}
	return meta, func() error {
		if err := c.m.Restore(st); err != nil {
			return err
		}
		c.mu.Lock()
		c.events = nil
		clear(c.held)
		c.reseat()
		c.mu.Unlock()
		return nil
	}, nil
}

// readFlashStateInfo reads a Flash save state's description.
func readFlashStateInfo(f *os.File) (*StateInfo, bool) {
	meta, err := readFlashMeta(f)
	if err != nil {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(meta, info)
	return info, true
}
