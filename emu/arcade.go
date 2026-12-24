package emu

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"leapemu/systems/arcade"
	"leapemu/systems/lf2000"
)

// arcadeCore is a running arcade board on emu.FrameCore.
type arcadeCore struct {
	g arcade.Game

	mu    sync.Mutex
	keys  map[string]bool // keyboard, by control name
	pad   uint32          // the PC controller (player 1)
	padOn bool
	pad2  uint32   // a second PC controller: player 2
	stick [2]int16 // the PC controller's left stick (x, y up)
	coin  int      // frames the coin switch stays closed
	save  string   // where the board's NVRAM is kept, if it has any
	set   string   // the ROM set's name

	ai    arcade.AI // plays instead of the player, or nil
	hasAI bool      // the game has an AI player
	learn string    // where what it learns is kept (arcadeai.go)

	lessons, kept []byte // what it learned, and what of that is written down
}

// arcadeControls are the controls by name: joystick, buttons 1-6, start,
// and the coin and service switches.
var arcadeControls = map[string]uint32{
	"up": arcade.InUp, "down": arcade.InDown, "left": arcade.InLeft, "right": arcade.InRight,
	"b1": arcade.InB1, "b2": arcade.InB2, "b3": arcade.InB3, "b4": arcade.InB4,
	"b5": arcade.InB5, "b6": arcade.InB6, "start": arcade.InStart,
}

// ArcadeGameOK reports whether path is a ROM set Hopper knows (a .zip
// named after the game, as in the public ROM set lists, or a renamed one
// known by the files in it).
func ArcadeGameOK(path string) bool {
	if !strings.EqualFold(filepath.Ext(path), ".zip") {
		return false
	}
	return arcadeSet(path) != nil
}

// arcadeSet is the set a zip holds: by its name, else by its files.
func arcadeSet(path string) *arcade.Set { return arcade.Find(path) }

// ArcadeTitle is the game's name for a ROM set's zip, or "".
func ArcadeTitle(path string) string {
	if s := arcadeSet(path); s != nil {
		return s.Title + " (" + s.Year + ")"
	}
	return ""
}

// StartArcade turns on the board for the ROM set at path; a board's
// battery-backed memory is kept in storeDir (game.nv).
func StartArcade(storeDir, path string) (*Session, error) {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	set := arcadeSet(path)
	if set == nil {
		return nil, errors.New(name + ".zip is not an arcade game Hopper knows yet")
	}
	name = set.Name
	rs, err := set.LoadZip(path)
	if err != nil {
		return nil, err
	}
	g, err := set.New(rs, set.Dips)
	if err != nil {
		return nil, err
	}
	core := &arcadeCore{g: g, keys: map[string]bool{}, set: name}
	if a, ok := g.(arcade.AIGame); ok {
		core.hasAI = a.NewAI() != nil
	}
	if nv, ok := g.(arcade.NVRAM); ok && storeDir != "" {
		os.MkdirAll(storeDir, 0o755)
		core.save = filepath.Join(storeDir, name+".nv")
		if b, err := os.ReadFile(core.save); err == nil {
			nv.SetNVRAM(b)
		}
	}
	if core.hasAI && storeDir != "" {
		core.learn = filepath.Join(storeDir, name+".ai")
	}
	var fc FrameCore = core
	if _, ok := g.(arcade.Snapshotter); ok {
		fc = arcadeStates{core}
	}
	s := StartFrameCore(fc, set.Title)
	s.arcade = core
	return s, nil
}

func (c *arcadeCore) RunFrame() {
	c.mu.Lock()
	var in arcade.Input
	for k, on := range c.keys {
		if !on {
			continue
		}
		switch k {
		case "coin":
			c.coin = 6
		case "coin2":
			in.Coin2 = true
		case "service":
			in.Svc = true
		case "test":
			in.Test = true
		case "start2":
			in.P2 |= arcade.InStart
		default:
			if n, ok := strings.CutPrefix(k, "p2"); ok {
				in.P2 |= arcadeControls[n]
			} else {
				in.P1 |= arcadeControls[k]
			}
		}
	}
	if c.padOn {
		const dead = 3000
		if x, y := c.stick[0], c.stick[1]; x > dead || x < -dead || y > dead || y < -dead {
			in.Stick, in.StickX, in.StickY = true, x, y
		}
		in.P1 |= c.pad &^ (1 << 31)
		if c.pad&(1<<31) != 0 {
			c.coin = 6
		}
	}
	in.P2 |= c.pad2 &^ (1 << 31)
	if c.ai != nil { // the player's switches still work
		me := in
		in = c.ai.Input()
		in.Coin1, in.Coin2, in.Test, in.Svc = in.Coin1 || me.Coin1, in.Coin2 || me.Coin2, in.Test || me.Test, in.Svc || me.Svc
	}
	if c.coin > 0 {
		// a coin closes the switch for a few frames, as a real one falls
		in.Coin1 = true
		c.coin--
	}
	c.mu.Unlock()
	c.g.RunFrame(in)
}

func (c *arcadeCore) TakeAudio() []byte                    { return c.g.TakeAudio() }
func (c *arcadeCore) Screen(dst []byte) ([]byte, int, int) { return c.g.Screen(dst) }
func (c *arcadeCore) Touch(x, y int, down bool)            {}

// FrameRate is the board's video rate (Model 3: 57.5 Hz).
func (c *arcadeCore) FrameRate() float64 { return c.g.FrameRate() }

// Keep writes the board's NVRAM when it changed.
func (c *arcadeCore) Keep() {
	c.keepLessons()
	nv, ok := c.g.(arcade.NVRAM)
	if !ok || c.save == "" {
		return
	}
	b, dirty := nv.NVRAM()
	if dirty {
		writeStateFile(c.save, func(f *os.File) error { _, err := f.Write(b); return err })
	}
}

// Button: the play bar's arrows are the joystick, and Home inserts a coin.
func (c *arcadeCore) Button(b lf2000.Button, down bool) {
	n := map[lf2000.Button]string{lf2000.BtnUp: "up", lf2000.BtnDown: "down", lf2000.BtnLeft: "left",
		lf2000.BtnRight: "right", lf2000.BtnHome: "coin"}[b]
	if n != "" {
		c.mu.Lock()
		c.keys[n] = down
		c.mu.Unlock()
	}
}

// IsArcade reports whether this session is an arcade board.
func (s *Session) IsArcade() bool { return s.arcade != nil }

// ArcadeKey presses or lets go of a control by name: "up", "down",
// "left", "right", "b1"-"b6", "start", "start2", "coin", "coin2",
// "service"; with "p2" before it, player 2's joystick or button.
func (s *Session) ArcadeKey(name string, down bool) {
	if s.arcade == nil {
		return
	}
	s.arcade.mu.Lock()
	s.arcade.keys[name] = down
	s.arcade.mu.Unlock()
}

// ArcadeHasAI reports whether the game has an AI player.
func (s *Session) ArcadeHasAI() bool {
	if s.arcade == nil {
		return false
	}
	return s.arcade.hasAI
}

// ArcadeAI reports whether the AI plays, after switching it to on if set.
func (s *Session) ArcadeAI(set, on bool) bool {
	c := s.arcade
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if set {
		c.takeLessons()
		c.ai = nil
		if on {
			c.ai = c.newAI()
		}
	}
	return c.ai != nil
}

// ArcadePad sets player 1's controls from the PC controller (arcade.In*
// bits; bit 31 is the coin).
func (s *Session) ArcadePad(on bool, bits uint32) {
	if s.arcade == nil {
		return
	}
	s.arcade.mu.Lock()
	s.arcade.padOn, s.arcade.pad = on, bits
	s.arcade.mu.Unlock()
}

// ArcadeStick passes the PC controller's left stick (up is positive y) to
// games with an analog stick.
func (s *Session) ArcadeStick(x, y int16) {
	if s.arcade == nil {
		return
	}
	s.arcade.mu.Lock()
	s.arcade.stick = [2]int16{x, y}
	s.arcade.mu.Unlock()
}

// ArcadePad2 sets player 2's controls from another PC controller.
func (s *Session) ArcadePad2(bits uint32) {
	if s.arcade == nil {
		return
	}
	s.arcade.mu.Lock()
	s.arcade.pad2 = bits
	s.arcade.mu.Unlock()
}

// arcadeState is a captured state, written out later.
type arcadeState struct {
	meta []byte
	set  string
	snap []byte
}

func (st *arcadeState) WriteTo(w io.Writer) (int64, error) {
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(st.meta)))
	if _, err := w.Write(append(b, st.meta...)); err != nil {
		return 0, err
	}
	return 0, arcade.WriteState(w, st.set, st.snap)
}

// arcadeStates is an arcadeCore whose board has save states.
type arcadeStates struct{ *arcadeCore }

func (c arcadeStates) CaptureState(meta []byte) io.WriterTo {
	return &arcadeState{meta, c.set, c.g.(arcade.Snapshotter).Snapshot(nil)}
}

// ReadState reads what CaptureState wrote. A state that fails to load
// leaves the game as it was.
func (c arcadeStates) ReadState(r io.Reader) ([]byte, func() error, error) {
	meta, err := arcadeStateMeta(r)
	if err != nil {
		return nil, nil, err
	}
	b, err := arcade.ReadState(r, c.set)
	if err != nil {
		return nil, nil, err
	}
	return meta, func() error {
		g := c.g.(arcade.Snapshotter)
		before := g.Snapshot(nil)
		if err := g.Restore(b); err != nil {
			g.Restore(before)
			return err
		}
		c.mu.Lock()
		if c.ai != nil { // it starts afresh from there
			c.ai = c.newAI()
		}
		c.mu.Unlock()
		return nil
	}, nil
}

func arcadeStateMeta(r io.Reader) ([]byte, error) {
	var n [4]byte
	if _, err := io.ReadFull(r, n[:]); err != nil {
		return nil, err
	}
	ln := binary.LittleEndian.Uint32(n[:])
	if ln > 1<<20 {
		return nil, errors.New("not an arcade save state")
	}
	meta := make([]byte, ln)
	_, err := io.ReadFull(r, meta)
	return meta, err
}

// readArcadeStateInfo reads an arcade save state's description.
func readArcadeStateInfo(f *os.File) (*StateInfo, bool) {
	meta, err := arcadeStateMeta(f)
	if err != nil || arcade.StateSet(f) == "" {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(bytes.TrimSpace(meta), info)
	return info, true
}
