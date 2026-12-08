package emu

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"leapemu/systems/spg2xx"
)

// The ClickStart is a second machine behind the same Session the interface
// already drives: a Session with cs set runs the SPG240 core, and the
// LeapPad2-only calls (tilt, buttons, serial console, setup stages) do
// nothing.

type clickCore struct {
	m       *spg2xx.Machine
	pix     []byte // copy of the last finished frame
	gen     uint64
	frames  uint64
	picGen  uint64 // changes only when the picture does
	picHash uint64
	wantX   int // where the pointer should be, screen pixels; -1 = leave it
	wantY   int
	button  bool
	dpad    byte // keyboard direction pad, low four bits of the status byte
	wasDown bool
	settle  int // frames to wait before the next pointer correction
	t       clickTrack
	pcm     []byte
	insns   uint64
	started time.Time
	memFile string // where the profile memory is kept
	store   *storeStatus
	pnp     bool // a Plug & Play TV game: no pointer, keyboard or speech chip
	smartv  bool // a SmarTV Adventures cartridge (its buttons sit elsewhere on port A)
	vs      bool // a V.Smile (pnp is set too: no pointer)
}

// saveMem writes the profile memory if the console changed it. Called with
// s.mu held or after the loop has stopped.
func (c *clickCore) saveMem() {
	if c.memFile == "" {
		return
	}
	if b, dirty := c.m.EEPROM(true); dirty {
		os.MkdirAll(filepath.Dir(c.memFile), 0o755)
		err := writeSynced(c.memFile, b)
		if c.store != nil {
			c.store.note(err)
		}
	}
}

// Key codes of the ClickStart keyboard: 1-26 letters, 27-36 digits 0-9, then
// the keys below. The arrows are not keys but bits (see ClickDpad).
const (
	ClickKeyQuestion  = 37
	ClickKeyPeriod    = 38
	ClickKeySpace     = 39
	ClickKeyEnter     = 40
	ClickKeyCaps      = 41 // the "Aa" key
	ClickKeyBackspace = 42
	ClickKeyPicture1  = 43 // four yellow picture keys (smiley, note, boat, cat; which is which is not known)
	ClickKeyHint      = 47
	ClickKeyPause     = 48

	ClickDown  = 1 // ClickDpad bits
	ClickLeft  = 2
	ClickRight = 4
	ClickUp    = 8
)

// ClickKeyFor maps a character to the keyboard's code; 0 when it has none.
func ClickKeyFor(r rune) byte {
	switch {
	case r >= 'a' && r <= 'z':
		return byte(r-'a') + 1
	case r >= 'A' && r <= 'Z':
		return byte(r-'A') + 1
	case r >= '0' && r <= '9':
		return byte(r-'0') + 27
	case r == ' ':
		return ClickKeySpace
	case r == 8:
		return ClickKeyBackspace
	case r == '?':
		return ClickKeyQuestion
	case r == '.':
		return ClickKeyPeriod
	case r == '\r' || r == '\n':
		return ClickKeyEnter
	}
	return 0
}

// loadWords reads a ROM as 16-bit words from a .bin file, or from the
// largest file inside a .zip.
func loadWords(path string) ([]uint16, error) {
	var b []byte
	if strings.EqualFold(filepath.Ext(path), ".zip") {
		z, err := zip.OpenReader(path)
		if err != nil {
			return nil, damagedZip(path, err)
		}
		defer z.Close()
		var best *zip.File
		for _, f := range z.File {
			if best == nil || f.UncompressedSize64 > best.UncompressedSize64 {
				best = f
			}
		}
		if best == nil || best.UncompressedSize64 > 64<<20 {
			return nil, errors.New("no ROM inside " + filepath.Base(path))
		}
		r, err := best.Open()
		if err != nil {
			return nil, damagedZip(path, err)
		}
		b, err = io.ReadAll(r)
		r.Close()
		if err != nil {
			return nil, damagedZip(path, err)
		}
	} else {
		var err error
		if b, err = os.ReadFile(path); err != nil {
			return nil, err
		}
	}
	if len(b) < 1<<20 {
		return nil, fmt.Errorf("%s is too small to be a ROM dump (it is only %d bytes)", filepath.Base(path), len(b))
	}
	w := make([]uint16, len(b)/2)
	for i := range w {
		w[i] = uint16(b[i*2]) | uint16(b[i*2+1])<<8
	}
	return w, nil
}

// FindClickBIOS looks in the ClickStart firmware folder for the BIOS ROM
// (an 8 MB file, zipped or not).
func FindClickBIOS(dir string) (string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("the folder %s does not exist yet", dir)
	}
	var names []string
	for _, e := range ents {
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if !e.IsDir() && (ext == ".zip" || ext == ".bin") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, n := range names {
		if w, err := loadWords(filepath.Join(dir, n)); err == nil && len(w) == 4<<20 {
			return filepath.Join(dir, n), nil
		}
	}
	return "", fmt.Errorf("no ClickStart BIOS (an 8 MB .bin, or a .zip holding one) was found in %s", dir)
}

// ClickCartTitle checks that a file is a ClickStart cartridge. The name in a
// cartridge's header is abbreviated and laid out for the console's own menu,
// so the file's name makes the better title and "" is returned.
func ClickCartTitle(path string) (string, error) {
	const at = 0x1fffa1
	if !strings.EqualFold(filepath.Ext(path), ".zip") {
		// A plain file: read just the header word, not the whole ROM (the
		// Games page checks every cartridge each time Hopper starts).
		f, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			return "", err
		}
		var h [2]byte
		if fi.Size() < 1<<20 || fi.Size() < (at+0x40)*2 {
			return "", errors.New("not a ClickStart cartridge")
		}
		if _, err := f.ReadAt(h[:], at*2); err != nil || uint16(h[0])|uint16(h[1])<<8 != 0x5057 {
			return "", errors.New("not a ClickStart cartridge")
		}
		return "", nil
	}
	w, err := loadWords(path)
	if err != nil {
		return "", err
	}
	if len(w) < at+0x40 || w[at] != 0x5057 {
		return "", errors.New("not a ClickStart cartridge")
	}
	return "", nil
}

// StartClick turns on a ClickStart with the given BIOS and, when cart is not
// empty, that cartridge in its slot. memFile, when not empty, holds the
// console's profile memory between runs.
func StartClick(bios, cart, memFile string) (*Session, error) {
	bw, err := loadWords(bios)
	if err != nil {
		return nil, err
	}
	m := spg2xx.New(bw)
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: spg2xx.ScreenW, nativeH: spg2xx.ScreenH}
	s.cs = &clickCore{m: m, pix: make([]byte, spg2xx.ScreenW*spg2xx.ScreenH*4), wantX: -1, started: time.Now(), memFile: memFile, store: &s.store}
	if memFile != "" {
		if b, err := os.ReadFile(memFile); err == nil && len(b) == 1024 {
			m.SetEEPROM(b)
		}
	}
	if cart != "" {
		cw, err := loadWords(cart)
		if err != nil {
			return nil, err
		}
		m.Cart, s.cartName = cw, filepath.Base(cart)
		m.CPU.Reset() // the console starts from the cartridge's own vectors
	}
	m.AudioOut = func(pcm []int16) {
		b := s.cs.pcm[:0]
		for _, v := range pcm {
			b = append(b, byte(v), byte(v>>8))
		}
		s.cs.pcm = b
		s.audioIn(b)
	}
	go s.clickLoop()
	return s, nil
}

// The console only understands mouse movement, so to put its pointer under
// the person's mouse Hopper has to know where the pointer is on screen. The
// pointer is a sprite, but which of the 256 it is differs between programs
// and screens. It is found by experiment: nudge the mouse a little one way and
// back along each axis, and see which sprite follows. From then on its
// position on screen is read each frame and the difference to where it should
// be is sent as movement. When the sprite stops following (a new screen or a
// cartridge's own code took over), the search runs again.
type clickTrack struct {
	known    bool
	key      uint32  // the pointer sprite's tile and attributes
	gx, gy   float64 // screen pixels per count of movement
	phase    int     // probe step
	wait     int
	snap     map[uint32][2]int
	cand     map[uint32][2]int // sprite -> movement seen for the first nudge of an axis
	candX    map[uint32]float64
	sign     int // direction of the next probe's first nudge
	misses   int // corrections in a row the pointer did not react to
	lastX    int
	lastY    int
	sentMove bool
	idle     int // frames until the next probe attempt
	blocked  bool
	blockX   int
	blockY   int
}

const probeCounts = 24

var debugPointer = os.Getenv("HOPPER_DEBUG_POINTER") != ""

// spritePos returns where sprite n's top-left corner is drawn, in screen
// pixels, and whether it is shown at all (the same sums as the renderer).
func spritePos(m *spg2xx.Machine, n int) (x, y int, shown bool) {
	s := m.PPU[0x400+n*4 : 0x404+n*4]
	if s[0] == 0 {
		return 0, 0, false
	}
	attr := s[3]
	tw := 8 << (attr >> 4 & 3)
	th := 8 << (attr >> 6 & 3)
	if m.PPU[0x42]&2 != 0 {
		return int(s[1] & 0x1ff), int(s[2] & 0x1ff), true
	}
	x = 160 + int(int16(s[1]<<7)>>7) - tw/2
	y = 120 - int(int16(s[2]<<7)>>7) - th/2 + 8
	return x, y, true
}

// Sprites are known by their picture (tile and attributes), not their slot:
// programs hand slots out afresh every frame, and a pointer is often several
// sprites. Pictures used by more than one sprite at once are left out.
func spriteKeys(m *spg2xx.Machine) map[uint32][2]int {
	out := map[uint32][2]int{}
	dup := map[uint32]bool{}
	for n := 0; n < 256; n++ {
		x, y, ok := spritePos(m, n)
		if !ok {
			continue
		}
		k := uint32(m.PPU[0x400+n*4])<<16 | uint32(m.PPU[0x403+n*4])
		if _, seen := out[k]; seen {
			dup[k] = true
		}
		out[k] = [2]int{x, y}
	}
	for k := range dup {
		delete(out, k)
	}
	return out
}

func (c *clickCore) snapSprites() { c.t.snap = spriteKeys(c.m) }

// moved lists the sprites that moved since the snapshot, and by how much.
func (c *clickCore) moved() map[uint32][2]int {
	out := map[uint32][2]int{}
	for k, now := range spriteKeys(c.m) {
		if was, ok := c.t.snap[k]; ok {
			if dx, dy := now[0]-was[0], now[1]-was[1]; dx != 0 || dy != 0 {
				out[k] = [2]int{dx, dy}
			}
		}
	}
	return out
}

// pointerPos finds the pointer sprite by its picture; false when it is not
// on screen.
func (c *clickCore) pointerPos() (x, y int, ok bool) {
	for n := 0; n < 256; n++ {
		if uint32(c.m.PPU[0x400+n*4])<<16|uint32(c.m.PPU[0x403+n*4]) == c.t.key {
			return spritePos(c.m, n)
		}
	}
	return 0, 0, false
}

// probe runs one step of the search for the pointer sprite.
func (c *clickCore) probe() {
	t, m := &c.t, c.m
	if t.wait > 0 {
		t.wait--
		return
	}
	nudge := func(dx, dy int) {
		c.snapSprites()
		m.Pad.DX, m.Pad.DY = dx, dy
		t.wait = 8
		t.phase++
	}
	if t.sign == 0 {
		t.sign = 1
	}
	n := probeCounts * t.sign
	switch t.phase {
	case 0:
		nudge(n, 0)
	case 1:
		t.cand = c.moved()
		if debugPointer {
			fmt.Fprintf(os.Stderr, "pointer probe x first %v\n", t.cand)
		}
		nudge(-n, 0)
	case 2: // a sprite that moved sideways only, and back again
		back := c.moved()
		t.candX = map[uint32]float64{}
		for s, d := range t.cand {
			if e, ok := back[s]; ok && d[0] != 0 && d[1] == 0 && e[0] == -d[0] && e[1] == 0 {
				t.candX[s] = float64(d[0]) / float64(n)
			}
		}
		nudge(0, n)
	case 3:
		t.cand = c.moved()
		nudge(0, -n)
	case 4:
		back := c.moved()
		t.phase = 0
		found := false
		var best uint32
		var gy float64
		for k, d := range t.cand {
			e, ok := back[k]
			if _, alsoX := t.candX[k]; !ok || !alsoX || d[0] != 0 || d[1] == 0 || e[1] != -d[1] || e[0] != 0 {
				continue
			}
			// Of a pointer made of several sprites, take the top-left one.
			if p, q := t.snap[k], t.snap[best]; !found || p[1] < q[1] || p[1] == q[1] && p[0] < q[0] {
				best, gy, found = k, float64(d[1])/float64(n), true
			}
		}
		if !found {
			if debugPointer {
				fmt.Fprintf(os.Stderr, "pointer probe failed: x %v, y first %v, y back %v\n", t.candX, t.cand, back)
			}
			// Not found: the program may not be reading the mouse right now,
			// or the pointer sat against an edge. Try again shortly, nudging
			// the other way.
			t.sign, t.idle = -t.sign, 45
			return
		}
		t.known, t.key = true, best
		if debugPointer {
			x, y, _ := c.pointerPos()
			fmt.Fprintf(os.Stderr, "pointer: sprite %x at %d,%d gain %.3f,%.3f (candidates x %v y %v)\n", best, x, y, t.candX[best], float64(t.cand[best][1])/float64(n), t.candX, t.cand)
		}
		t.gx, t.gy = t.candX[best], gy
		t.misses, t.sentMove, t.blocked = 0, false, false
	}
}

// pointer steers the console's pointer toward where the person's mouse is.
func (c *clickCore) pointer() {
	m, t := c.m, &c.t
	m.Pad.Buttons = c.dpad & 0x0f
	if c.button {
		m.Pad.Buttons |= 0x10
	}
	if c.button != c.wasDown {
		// Hold still around a press or release so it counts as a click.
		c.wasDown, c.settle = c.button, 4
	}
	if c.settle > 0 {
		c.settle--
		return
	}
	if c.wantX < 0 || m.Pad.DX != 0 || m.Pad.DY != 0 {
		return
	}
	if !t.known {
		if t.idle > 0 {
			t.idle--
			return
		}
		if c.button {
			return // never wiggle during a press
		}
		c.probe()
		return
	}
	px, py, shown := c.pointerPos()
	if !shown {
		t.known, t.phase, t.idle = false, 0, 20
		return
	}
	if t.sentMove {
		// Did the last correction do anything? If the sprite stopped
		// following, the program has changed: search again.
		if px == t.lastX && py == t.lastY {
			t.misses++
			if t.misses >= 9 {
				t.known, t.phase, t.idle = false, 0, 20
				return
			}
			if t.misses%3 == 0 {
				// Probably against an edge: leave it until the mouse moves.
				t.blockX, t.blockY, t.blocked = c.wantX, c.wantY, true
			}
		} else {
			t.misses = 0
		}
		t.sentMove = false
	}
	ex, ey := c.wantX-px, c.wantY-py
	if ex > -2 && ex < 2 {
		ex = 0
	}
	if ey > -2 && ey < 2 {
		ey = 0
	}
	if ex == 0 && ey == 0 {
		return
	}
	if t.blocked {
		if t.blockX == c.wantX && t.blockY == c.wantY {
			return
		}
		t.blocked = false
	}
	dx := int(float64(ex) / t.gx)
	dy := int(float64(ey) / t.gy)
	if dx == 0 && ex != 0 {
		dx = sgn(ex) * sgnF(t.gx)
	}
	if dy == 0 && ey != 0 {
		dy = sgn(ey) * sgnF(t.gy)
	}
	// The console takes a few frames to act on a movement, so wait for the
	// result before correcting again; otherwise the pointer swings back and
	// forth around the target.
	m.Pad.DX, m.Pad.DY = dx, dy
	t.lastX, t.lastY, t.sentMove = px, py, true
	c.settle = 4
}

func sgn(v int) int {
	if v < 0 {
		return -1
	}
	return 1
}

func sgnF(v float64) int {
	if v < 0 {
		return -1
	}
	return 1
}

func (s *Session) clickLoop() {
	defer close(s.done)
	const frame = time.Second / 60
	next := time.Now()
	winStart, winFrames := time.Now(), 0
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		s.mu.Lock()
		paused, turbo := s.paused || s.crash != "", s.turbo
		if !paused && s.rewinding {
			if c := s.cs; s.rwPhase%s.rw.step() == 0 {
				if raw := s.rw.back(); raw != nil && c.m.RestoreCore(raw) == nil {
					c.settle, c.wasDown, c.button = 0, false, false
					c.t = clickTrack{}
					s.fmu.Lock()
					c.m.Render(c.pix)
					c.frames++
					if picChange(c.pix, &c.picHash) {
						c.picGen++
					}
					s.fmu.Unlock()
					s.frameDone()
					select {
					case s.frameCh <- struct{}{}:
					default:
					}
				}
			}
			s.rwPhase++
		} else if !paused {
			c := s.cs
			if !c.pnp {
				c.pointer()
			}
			i0 := c.m.CPU.Insns
			t0 := time.Now()
			if !s.guard(c.m.RunFrame) {
				s.mu.Unlock()
				continue
			}
			if d := time.Since(t0); d > 0 {
				s.hostMIPS = s.hostMIPS*0.95 + float64(c.m.CPU.Insns-i0)/d.Seconds()/1e6*0.05
			}
			s.fmu.Lock()
			c.m.Render(c.pix)
			c.frames++
			if picChange(c.pix, &c.picHash) {
				c.picGen++
			}
			s.fmu.Unlock()
			if s.rwOn {
				s.rw.tick(c.m.CaptureCore)
			}
			if c.frames%120 == 0 {
				c.saveMem() // 1 KB, and only when it changed
			}
			s.frameDone()
			select {
			case s.frameCh <- struct{}{}:
			default:
			}
		}
		s.mu.Unlock()
		if paused {
			time.Sleep(20 * time.Millisecond)
			next = time.Now()
			winStart, winFrames = time.Now(), 0
			continue
		}
		winFrames++
		next = next.Add(frame * s.slowBy())
		now := time.Now()
		if turbo {
			next = now
		} else if d := next.Sub(now); d > 0 {
			s.sleepUntil(next)
		} else if d < -200*time.Millisecond {
			next = now
		}
		if el := time.Since(winStart); el >= time.Second {
			s.mu.Lock()
			s.setSpeed(float64(winFrames) * float64(frame) / float64(el))
			s.mu.Unlock()
			winStart, winFrames = time.Now(), 0
		}
	}
}

func (s *Session) clickFrame() (pix []byte, w, h int, on bool, gen uint64) {
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.cs
	if len(s.frame) != len(c.pix) {
		s.frame = make([]byte, len(c.pix))
	}
	if s.fseq != c.picGen || s.fgen == 0 {
		copy(s.frame, c.pix)
		s.fseq = c.picGen
		s.fgen = c.picGen<<1 | 1
	}
	return s.frame, spg2xx.ScreenW, spg2xx.ScreenH, true, s.fgen
}

// ClickKeys sets the keyboard keys held down (at most two reach the console).
func (s *Session) ClickKeys(k1, k2 byte) {
	if s.cs == nil {
		return
	}
	s.mu.Lock()
	s.cs.m.Pad.Key1, s.cs.m.Pad.Key2 = k1, k2
	s.mu.Unlock()
}

// IsClick reports whether this session is a ClickStart.
func (s *Session) IsClick() bool { return s.cs != nil && !s.cs.pnp }

// clickSave captures the console and writes the state in the background.
func (s *Session) clickSave(path, version string, done func(error)) bool {
	s.mu.Lock()
	st := s.cs.m.CaptureState()
	info := StateInfo{Version: version, Cart: s.cartName, Saved: time.Now(), Uptime: float64(s.cs.m.Frames) / 60}
	s.mu.Unlock()
	st.Meta, _ = json.Marshal(info)
	go func() {
		err := func() error {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			f, err := os.Create(path + ".tmp")
			if err != nil {
				return err
			}
			if _, err := st.WriteTo(f); err != nil {
				f.Close()
				os.Remove(path + ".tmp")
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
			return os.Rename(path+".tmp", path)
		}()
		if done != nil {
			done(err)
		}
	}()
	return true
}

// clickLoad puts the console back as it was when the state was saved. The
// state must belong to the cartridge that is in the slot now.
func (s *Session) clickLoad(path, version string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := spg2xx.ReadState(f, false)
	if err != nil {
		return "", err
	}
	var info StateInfo
	json.Unmarshal(st.Meta, &info)
	// A state loads in any version whose machine layout is the same; the
	// machine checks that and says so if not.
	_ = version
	s.mu.Lock()
	defer s.mu.Unlock()
	if info.Cart != s.cartName {
		what := "the console with no cartridge"
		if info.Cart != "" {
			what = info.Cart
		}
		return "", fmt.Errorf("this state belongs to %s; start that first", what)
	}
	if err := s.cs.m.RestoreState(st); err != nil {
		return "", err
	}
	s.cs.settle, s.cs.wasDown, s.cs.button = 0, false, false
	s.cs.t = clickTrack{}
	s.rw.reset()
	s.amu.Lock()
	s.abuf = s.abuf[:0]
	s.amu.Unlock()
	return info.Cart, nil
}

// ClickDpad sets which of the keyboard's direction keys are held, as the low
// four bits of the packet's status byte.
func (s *Session) ClickDpad(bits byte) {
	if s.cs == nil {
		return
	}
	s.mu.Lock()
	s.cs.dpad = bits & 0x0f
	s.mu.Unlock()
}

// ClickPeek reads a word of the console's RAM (development tools).
func (s *Session) ClickPeek(addr int) uint16 {
	if s.cs == nil || addr < 0 || addr >= len(s.cs.m.RAM) {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cs.m.RAM[addr]
}

// SetClickVoice turns the second sound chip's output (jingles, speech) on or off.
func (s *Session) SetClickVoice(on bool) {
	if s.cs == nil {
		return
	}
	s.mu.Lock()
	s.cs.m.SetVoiceMute(!on)
	s.mu.Unlock()
}

// damagedZip words a zip reader's error for the player: a zip that will not
// open or unpack is almost always damaged or only partly downloaded.
func damagedZip(path string, err error) error {
	if errors.Is(err, zip.ErrFormat) || errors.Is(err, zip.ErrChecksum) || errors.Is(err, zip.ErrAlgorithm) ||
		errors.Is(err, io.ErrUnexpectedEOF) || strings.Contains(err.Error(), "flate") {
		return fmt.Errorf("%s is damaged (%v): it may be only partly downloaded. Download or copy it again", filepath.Base(path), err)
	}
	return err
}
