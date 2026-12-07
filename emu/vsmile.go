package emu

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"leapemu/systems/spg2xx"
)

// The V.Smile and V.Smile Motion: VTech's TV consoles on the SunPlus SPG2xx,
// run on the ClickStart's chip core with the V.Smile board (system ROM and
// cartridge behind the chip selects, joysticks on the UART; see
// systems/spg2xx/vsmile.go), behind the session the ClickStart uses.

// FindVSmileBIOS finds a V.Smile system ROM (2 MB, a .bin or a zip holding
// one) in dir. With several, the newest known version comes first.
func FindVSmileBIOS(dir string) (string, error) { return findVSmileROM(dir, 2<<20, "V.Smile") }

// FindVSmileBabyBIOS finds a V.Smile Baby system ROM (8 MB) in dir.
func FindVSmileBabyBIOS(dir string) (string, error) { return findVSmileROM(dir, 8<<20, "V.Smile Baby") }

func findVSmileROM(dir string, size int, what string) (string, error) {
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
	rank := func(n string) int {
		n = strings.ToLower(n)
		for i, k := range []string{"v103", "vmotionbios", "v102", "v100"} {
			if strings.Contains(n, k) {
				return i
			}
		}
		return 9
	}
	sort.Slice(names, func(i, j int) bool {
		if rank(names[i]) != rank(names[j]) {
			return rank(names[i]) < rank(names[j])
		}
		return names[i] < names[j]
	})
	for _, n := range names {
		if w, err := loadWords(filepath.Join(dir, n)); err == nil && len(w) == size/2 {
			return filepath.Join(dir, n), nil
		}
	}
	return "", fmt.Errorf("no %s system ROM (a %d MB .bin, or a .zip holding one) was found in %s", what, size>>20, dir)
}

// VSmileCartOK reports whether a file can be a V.Smile cartridge: a .bin of
// 1 to 16 MB, or a .zip holding one.
func VSmileCartOK(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".bin":
		return fi.Size() >= 256<<10 && fi.Size() <= 16<<20
	case ".zip":
		return fi.Size() < 16<<20
	}
	return false
}

// The V.Smile models StartVSmile knows.
const (
	VSmile = iota
	VSmileMotion
	VSmileBaby
)

// StartVSmile turns on a V.Smile of the given model with the system ROM at
// bios and the cartridge at cart (none when empty).
func StartVSmile(bios, cart string, model int) (*Session, error) {
	bw, err := loadWords(bios)
	if err != nil {
		return nil, err
	}
	var cw []uint16
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: spg2xx.ScreenW, nativeH: spg2xx.ScreenH}
	if cart != "" {
		if cw, err = loadWords(cart); err != nil {
			return nil, err
		}
		if len(cw) == 0 {
			return nil, errors.New("the cartridge file is empty")
		}
		s.cartName = filepath.Base(cart)
	}
	m := spg2xx.NewVSmile(bw, cw, model == VSmileMotion)
	if model == VSmileBaby {
		m = spg2xx.NewVSmileBaby(bw, cw)
	}
	s.cs = &clickCore{m: m, pix: make([]byte, spg2xx.ScreenW*spg2xx.ScreenH*4), wantX: -1, started: time.Now(),
		store: &s.store, pnp: true, vs: true}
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

// IsVSmile reports whether this session is a V.Smile.
func (s *Session) IsVSmile() bool { return s.cs != nil && s.cs.vs && !s.cs.m.IsTelestory() }

// IsVSmileBaby reports whether this session is a V.Smile Baby.
func (s *Session) IsVSmileBaby() bool { return s.IsVSmile() && s.cs.m.Board == spg2xx.BoardVSmileBaby }

// VSmileButton presses or releases a joystick input: "up", "down", "left",
// "right", "red", "yellow", "green", "blue", "ok", "quit", "help" or "abc".
// On a V.Smile Baby the keys are "yellow", "blue", "orange", "green",
// "red", "cloud", "ball" and "exit", and "mode1" to "mode3" move its switch.
func (s *Session) VSmileButton(name string, down bool) {
	if !s.IsVSmile() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cs.m.Board == spg2xx.BoardVSmileBaby {
		s.cs.m.BabyKey(name, down)
		return
	}
	j := &s.cs.m.Joy
	set := func(p *byte, bit byte) {
		if down {
			*p |= bit
		} else {
			*p &^= bit
		}
	}
	switch name {
	case "up":
		set(&j.Joy, 1)
	case "down":
		set(&j.Joy, 2)
	case "left":
		set(&j.Joy, 4)
	case "right":
		set(&j.Joy, 8)
	case "green":
		set(&j.Colors, 1)
	case "blue":
		set(&j.Colors, 2)
	case "yellow":
		set(&j.Colors, 4)
	case "red":
		set(&j.Colors, 8)
	case "ok":
		set(&j.Buttons, 1)
	case "quit":
		set(&j.Buttons, 2)
	case "help":
		set(&j.Buttons, 4)
	case "abc":
		set(&j.Buttons, 8)
	}
}
