// Package arcade holds Hopper's arcade boards. Each board is a Game,
// made from a ROM set: the files of one game, as the public lists of
// arcade ROM dumps name them (a .zip per game, holding the chips' dumps
// by their part names). The boards are written from public descriptions
// of the hardware.
package arcade

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Input is one moment of the cabinet's controls: bit masks of In*.
type Input struct {
	P1, P2 uint32
	Coin1  bool
	Coin2  bool
	Svc    bool // the service (free credit) button
	Test   bool // the test (operator menu) button

	// Stick is player 1's analog stick when one is held (StickX right,
	// StickY up, -32768..32767); otherwise games with an analog stick
	// read the joystick directions as full deflection.
	Stick          bool
	StickX, StickY int16
}

// Analog is player 1's stick as two 8-bit readings centred on 0x80 (x
// right, y up), from the analog stick or the joystick directions.
func (in Input) Analog() (x, y uint8) {
	if in.Stick {
		return uint8((int(in.StickX) + 32768) >> 8), uint8((int(in.StickY) + 32768) >> 8)
	}
	x, y = 0x80, 0x80
	switch {
	case in.P1&InLeft != 0:
		x = 0x00
	case in.P1&InRight != 0:
		x = 0xFF
	}
	switch {
	case in.P1&InDown != 0:
		y = 0x00
	case in.P1&InUp != 0:
		y = 0xFF
	}
	return
}

// Player control bits.
const (
	InUp = 1 << iota
	InDown
	InLeft
	InRight
	InB1
	InB2
	InB3
	InB4
	InB5
	InB6
	InStart
	// a second stick, where a controller has one
	InAimUp
	InAimDown
	InAimLeft
	InAimRight
)

// Game is a running arcade board.
type Game interface {
	// RunFrame runs one video frame with the given controls.
	RunFrame(in Input)
	// Screen draws the picture as RGBA into dst (reused if big enough).
	Screen(dst []byte) ([]byte, int, int)
	// TakeAudio is the sound since the last call: 32 kHz 16-bit stereo,
	// little-endian.
	TakeAudio() []byte
	// FrameRate is the board's frames a second.
	FrameRate() float64
}

// NVRAM is a Game whose board keeps memory with the power off (backup RAM,
// an EEPROM: settings, bookkeeping, high scores).
type NVRAM interface {
	// NVRAM is the memory's contents, and whether it changed since the
	// last call.
	NVRAM() ([]byte, bool)
	// SetNVRAM restores the contents (before the first frame).
	SetNVRAM(b []byte)
}

// ROM is one chip of a set: its file name in the zip, its size, and
// where it goes in its region. A chip on a wide bus is interleaved: Chunk
// bytes of it every Stride bytes of the region (Swap reverses each chunk,
// for 16-bit chips dumped low byte first).
type ROM struct {
	Name   string
	Size   int
	Region string
	Offset int
	Stride int
	Chunk  int
	Swap   bool
}

// names is the chip's file names, lower case: Name may list other names
// the same chip goes by in older set lists, separated by |.
func (r ROM) names() []string {
	return strings.Split(strings.ToLower(r.Name), "|")
}

// in is whether one of the chip's names is in have.
func (r ROM) in(have map[string]bool) bool {
	for _, n := range r.names() {
		if have[n] {
			return true
		}
	}
	return false
}

// end is where the chip's last byte lands in its region, plus one.
func (r ROM) end() int {
	if r.Stride == 0 {
		return r.Offset + r.Size
	}
	return r.Offset + (r.Size/r.Chunk-1)*r.Stride + r.Chunk
}

// place copies the chip's bytes b into region dst.
func (r ROM) place(dst, b []byte) {
	if r.Stride == 0 {
		copy(dst[r.Offset:], b)
		return
	}
	n := r.Size / r.Chunk
	for k := 0; k < n; k++ {
		src := b[k*r.Chunk : (k+1)*r.Chunk]
		d := dst[r.Offset+k*r.Stride:]
		for j := 0; j < r.Chunk; j++ {
			if r.Swap {
				d[j] = src[r.Chunk-1-j]
			} else {
				d[j] = src[j]
			}
		}
	}
}

// Set describes a game: its zip name, title, the parent set whose zip can
// hold shared files, its ROMs, and the board that runs it.
type Set struct {
	Name   string
	Title  string
	Year   string
	Maker  string
	Parent string
	ROMs   []ROM
	Board  string
	New    func(rs Regions, dips uint32) (Game, error)
	Dips   uint32 // the factory DIP switch settings
	Rotate int    // the monitor's turn: 0, or 90 (a tall picture)

	// The chips of a board that takes cartridges, in a zip of their own
	// beside the games'.
	BIOS     string // its name, without .zip
	BIOSROMs []ROM

	// Extra are files the set can do without; a region that none of them
	// fills isn't there. They may also lie loose beside the zip.
	Extra []ROM
}

// Regions are the loaded ROM areas by name ("maincpu", "gfx1", ...).
type Regions map[string][]byte

var sets = map[string]*Set{}

func register(s *Set) { sets[s.Name] = s }

// Lookup finds a set by its zip name (without .zip).
func Lookup(name string) *Set { return sets[strings.ToLower(name)] }

// Sets is every set Hopper knows, by name.
func Sets() []*Set {
	var l []*Set
	for _, s := range sets {
		l = append(l, s)
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Name < l[j].Name })
	return l
}

// Load reads a set's ROMs from its zip (and its parent's zip, in the same
// folder, for files it doesn't hold). Files are found by name.
func (s *Set) Load(dir string) (Regions, error) {
	return s.LoadZip(filepath.Join(dir, s.Name+".zip"))
}

// Identify finds the set a zip holds by the names of the files in it, for
// a zip that was renamed (srally2_1.zip, say). Of the sets with files in
// the zip, it takes the one with the most of its own ROMs there; a tie
// goes to the set with every ROM there, then to the larger set.
func Identify(path string) *Set {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil
	}
	defer z.Close()
	have := map[string]bool{}
	for _, f := range z.File {
		have[strings.ToLower(filepath.Base(f.Name))] = true
	}
	var best *Set
	bestN, bestAll := 0, false
	for _, st := range Sets() {
		n := 0
		for _, r := range st.ROMs {
			if r.in(have) {
				n++
			}
		}
		all := n == len(st.ROMs)
		if n > bestN || n == bestN && n > 0 && all && !bestAll {
			best, bestN, bestAll = st, n, all
		}
	}
	return best
}

// Find is the set a zip at path holds: the set named like the zip when
// the zip (with its parent's) has its ROMs, else the set its files show.
func Find(path string) *Set {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if s := Lookup(name); s != nil && s.complete(path) {
		return s
	}
	return Identify(path)
}

// complete is whether the zip at path, with the parent's beside it,
// holds every ROM of the set.
func (s *Set) complete(path string) bool {
	have := map[string]bool{}
	list := func(p string) {
		if z, err := zip.OpenReader(p); err == nil {
			for _, f := range z.File {
				have[strings.ToLower(filepath.Base(f.Name))] = true
			}
			z.Close()
		}
	}
	list(path)
	if s.Parent != "" {
		list(filepath.Join(filepath.Dir(path), s.Parent+".zip"))
	}
	for _, r := range s.ROMs {
		if !r.in(have) {
			return false
		}
	}
	return true
}

// LoadZip is Load from a zip at path (its parent's zip, if needed, is
// looked for in the same folder under the parent's name).
func (s *Set) LoadZip(path string) (Regions, error) {
	dir := filepath.Dir(path)
	files := map[string][]byte{}
	wanted := map[string]bool{}
	roms := append(s.ROMs[:len(s.ROMs):len(s.ROMs)], s.BIOSROMs...)
	for _, l := range [][]ROM{roms, s.Extra} {
		for _, r := range l {
			for _, n := range r.names() {
				wanted[n] = true
			}
		}
	}
	read := func(zp string) error {
		z, err := zip.OpenReader(zp)
		if err != nil {
			return err
		}
		defer z.Close()
		for _, f := range z.File {
			if f.UncompressedSize64 > 64<<20 || !wanted[strings.ToLower(filepath.Base(f.Name))] {
				continue
			}
			k := strings.ToLower(filepath.Base(f.Name))
			if _, ok := files[k]; ok {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return err
			}
			b, err := io.ReadAll(r)
			r.Close()
			if err != nil {
				return err
			}
			files[k] = b
		}
		return nil
	}
	if err := read(path); err != nil {
		return nil, fmt.Errorf("can't read %s: %w", filepath.Base(path), err)
	}
	if s.Parent != "" {
		read(filepath.Join(dir, s.Parent+".zip")) // optional: the set may hold everything itself
	}
	if s.BIOS != "" {
		read(filepath.Join(dir, s.BIOS+".zip"))
	}
	// chips that games share (Sega's lookup tables) may lie in another
	// game's zip beside this one
	lacking := func() bool {
		for _, r := range roms {
			ok := false
			for _, n := range r.names() {
				ok = ok || files[n] != nil
			}
			if !ok {
				return true
			}
		}
		return false
	}
	if lacking() {
		beside, _ := filepath.Glob(filepath.Join(dir, "*.zip"))
		for _, z := range beside {
			if read(z); !lacking() {
				break
			}
		}
	}
	// what a set can do without may be in a zip named after it or its
	// parent, with more to the name: ssf2t-tables.zip
	found := len(s.Extra) == 0
	for _, r := range s.Extra {
		for _, n := range r.names() {
			found = found || files[n] != nil
		}
	}
	if !found {
		for _, n := range []string{s.Name, s.Parent} {
			if n != "" {
				more, _ := filepath.Glob(filepath.Join(dir, n+"-*.zip"))
				for _, z := range more {
					read(z)
				}
			}
		}
	}
	sizes := map[string]int{}
	for _, r := range roms {
		if e := r.end(); e > sizes[r.Region] {
			sizes[r.Region] = e
		}
	}
	rs := Regions{}
	for k, n := range sizes {
		rs[k] = make([]byte, n)
	}
	var missing []string
	for _, r := range roms {
		var b []byte
		ok := false
		for _, n := range r.names() {
			if b, ok = files[n]; ok {
				break
			}
		}
		if !ok || len(b) != r.Size {
			name, _, _ := strings.Cut(r.Name, "|")
			missing = append(missing, name)
			continue
		}
		r.place(rs[r.Region], b)
	}
	if s.BIOS != "" && len(missing) == len(s.BIOSROMs) && strings.HasPrefix(s.BIOSROMs[0].Name, missing[0]) {
		return nil, fmt.Errorf("%s needs the %s board's own ROMs: put %s.zip beside it", s.Title, s.Board, s.BIOS)
	}
	if len(missing) > 0 {
		return nil, errors.New("the ROM set is missing " + strings.Join(missing, ", "))
	}
	extra := map[string]int{}
	for _, r := range s.Extra {
		extra[r.Region] = max(extra[r.Region], r.end())
	}
	for _, r := range s.Extra {
		for _, n := range r.names() {
			b := files[n]
			if b == nil {
				if fi, err := os.Stat(filepath.Join(dir, n)); err == nil && fi.Size() == int64(r.Size) {
					b, _ = os.ReadFile(filepath.Join(dir, n))
				}
			}
			if len(b) == r.Size {
				if rs[r.Region] == nil {
					rs[r.Region] = make([]byte, extra[r.Region])
				}
				r.place(rs[r.Region], b)
				break
			}
		}
	}
	return rs, nil
}
