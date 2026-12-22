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
	files := map[string][]byte{}
	wanted := map[string]bool{}
	for _, r := range s.ROMs {
		wanted[strings.ToLower(r.Name)] = true
	}
	read := func(name string) error {
		z, err := zip.OpenReader(filepath.Join(dir, name+".zip"))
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
	if err := read(s.Name); err != nil {
		return nil, fmt.Errorf("can't read %s.zip: %w", s.Name, err)
	}
	if s.Parent != "" {
		read(s.Parent) // optional: the set may hold everything itself
	}
	sizes := map[string]int{}
	for _, r := range s.ROMs {
		if e := r.end(); e > sizes[r.Region] {
			sizes[r.Region] = e
		}
	}
	rs := Regions{}
	for k, n := range sizes {
		rs[k] = make([]byte, n)
	}
	var missing []string
	for _, r := range s.ROMs {
		b, ok := files[strings.ToLower(r.Name)]
		if !ok || len(b) != r.Size {
			missing = append(missing, r.Name)
			continue
		}
		r.place(rs[r.Region], b)
	}
	if len(missing) > 0 {
		return nil, errors.New("the ROM set is missing " + strings.Join(missing, ", "))
	}
	return rs, nil
}
