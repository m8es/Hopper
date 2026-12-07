package emu

import (
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/systems/gpl16250"
	"leapemu/systems/spg2xx"
)

// Plug & Play TV games: JAKKS Pacific's joystick games, each a whole
// console in the controller. The SPG2xx ones run on the ClickStart's chip
// core with the JAKKS board's wiring, behind the same session the
// ClickStart uses (save states and rewind included), without its mouse
// pointer or keyboard.

// The controller, as the games read it on port A (pressed = 1). The
// directions are the same on every game; the buttons are wired one of two
// ways: the digital joysticks (Batman, Fantastic Four, most) and the
// analog-stick controllers (the Star Wars games), told apart by whether
// the game reads the stick (spg2xx.Machine.AnalogPad).
const (
	pnpRight = 1 << 12
	pnpLeft  = 1 << 13
	pnpDown  = 1 << 14
	pnpUp    = 1 << 15
)

var (
	pnpDigital = map[string]uint16{"a": 1 << 11, "b": 1 << 9, "c": 1 << 10, "menu": 1 << 8}
	pnpAnalog  = map[string]uint16{"a": 1 << 10, "b": 1 << 11, "c": 1 << 9, "menu": 1 << 5}
)

// StartPlugNPlay starts the game in the ROM file at path; memFile keeps its
// save memory.
func StartPlugNPlay(path, memFile string, firmwareDir ...string) (*Session, error) {
	if isNANDGame(path) {
		dirs := append([]string{filepath.Dir(path)}, firmwareDir...)
		return startNANDPlugNPlay(path, dirs)
	}
	if isGPL16250Game(path) {
		return startGPPlugNPlay(path)
	}
	rom, err := loadWords(path)
	if err != nil {
		return nil, err
	}
	m := spg2xx.NewJAKKS(rom)
	if spg110Games[romCRC(path)] {
		m.UseSPG110()
	}
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: spg2xx.ScreenW, nativeH: spg2xx.ScreenH}
	s.cs = &clickCore{m: m, pix: make([]byte, spg2xx.ScreenW*spg2xx.ScreenH*4), wantX: -1, started: time.Now(),
		memFile: memFile, store: &s.store, pnp: true}
	s.cartName = filepath.Base(path)
	if memFile != "" {
		if b, err := os.ReadFile(memFile); err == nil && len(b) == 1024 {
			m.SetEEPROM(b)
		}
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

// IsPlugNPlay reports whether this session is a Plug & Play TV game.
func (s *Session) IsPlugNPlay() bool {
	return s.cs != nil && s.cs.pnp && !s.cs.vs || s.mg != nil && s.mg.pnp
}

// PlugNPlayButton presses or releases a controller input: "up", "down",
// "left", "right", "a", "b", "c" or "menu".
func (s *Session) PlugNPlayButton(name string, down bool) {
	if !s.IsPlugNPlay() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mg != nil {
		gpPlugNPlayButton(s.mg.m.Bus, name, down, s.mg.swapAB)
		return
	}
	m := s.cs.m
	if s.cs.smartv {
		bit := smartvButtons[name]
		if bit == 0 {
			return
		}
		if down {
			m.PortIn[0] |= bit
		} else {
			m.PortIn[0] &^= bit
		}
		return
	}
	bit := map[string]uint16{"up": pnpUp, "down": pnpDown, "left": pnpLeft, "right": pnpRight}[name]
	if bit == 0 {
		btns := pnpDigital
		if m.AnalogPad() {
			btns = pnpAnalog
		}
		if bit = btns[name]; bit == 0 {
			return
		}
	}
	if down {
		m.PortIn[0] |= bit
	} else {
		m.PortIn[0] &^= bit
	}
}

// PlugNPlayGameOK reports whether the file at path looks like a Plug & Play
// game ROM Hopper can run: a ROM image of 1 to 8 MB.
func PlugNPlayGameOK(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".bin", ".u1", ".u2", ".u3", ".u4", ".u5":
	default:
		return false
	}
	return fi.Size() >= 1<<20 && fi.Size() <= 8<<20 || isNANDGame(path)
}

// isNANDGame reports whether path is a dump of a JAKKS game's NAND flash
// (Cars 2, Toy Story Mania, ...): 512-byte pages with 16 spare bytes each,
// 32 MB or more.
func isNANDGame(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() || strings.ToLower(filepath.Ext(path)) != ".bin" {
		return false
	}
	n := fi.Size()
	return n >= 32<<20 && n <= 512<<20 && n%528 == 0
}

// findGPBootROM looks in dirs for the GPL16250VA's boot ROM (128 KB), which
// starts the NAND games: a file named like gpl16250va_bootrom_v7.bin first.
func findGPBootROM(dirs []string) []byte {
	var any []byte
	for _, d := range dirs {
		ents, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if e.IsDir() {
				continue
			}
			if fi, err := e.Info(); err != nil || fi.Size() != 0x20000 {
				continue
			}
			b, err := os.ReadFile(filepath.Join(d, e.Name()))
			if err != nil {
				continue
			}
			name := strings.ToLower(e.Name())
			if strings.Contains(name, "v7") {
				return b
			}
			if any == nil {
				any = b
			}
		}
	}
	return any
}

func startNANDPlugNPlay(path string, dirs []string) (*Session, error) {
	boot := findGPBootROM(dirs)
	if boot == nil {
		return nil, errors.New("this game is on NAND flash and starts from the GPL16250VA's boot ROM: put gpl16250va_bootrom_v7.bin (128 KB, it comes with the game's dump) in Firmware\\PlugNPlay")
	}
	nand, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m, err := gpl16250.New(gpl16250.Firmware{InternalROM: boot, NAND: nand})
	if err != nil {
		return nil, err
	}
	return gpPlugNPlaySession(m, path, false), nil
}

// The GeneralPlus GPL16250 games (JAKKS' later ones: Phineas and Ferb,
// Spider-Man Spider Sense, Toy Story Toys on the Move...) run from their ROM
// on the MobiGo's chip core, on a TV board. They are told from the SPG2xx
// games by their reset vector (word 0xfff7), which is 0xf800 on every one.
func isGPL16250Game(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 2)
	if _, err := f.ReadAt(b, 0xfff7*2); err != nil {
		return false
	}
	return b[0] == 0x00 && b[1] == 0xf8
}

// The GPL16250 games' controller: pressed pulls a pin low. The older games
// (Power Rangers to the Rescue) set pull-ups on exactly these inputs: port A
// 10-14 (the pad and menu), port B 7-8 (A, B) and port C 11 (C).
var gpPads = map[string]struct {
	port int // 0 A, 1 B, 2 C
	bit  uint16
}{
	"up": {0, 1 << 13}, "down": {0, 1 << 10}, "left": {0, 1 << 12}, "right": {0, 1 << 11},
	"a": {1, 1 << 7}, "b": {1, 1 << 8}, "c": {2, 1 << 11}, "menu": {0, 1 << 14},
}

// gpPads2 is the newer games' controller (the virtual-3D chip mode, 0x707f
// bit 9: Phineas and Ferb, Toys on the Move, Spider Sense, Bikini Bottom
// 500), all on port A: up 8, down 9, right 10, left 11, A 12, B 13, menu 15
// (Phineas and Ferb's input code reads bits 8-13 and 15; bit 14 is no
// button, so these controllers have no C).
var gpPads2 = map[string]struct {
	port int
	bit  uint16
}{
	"up": {0, 1 << 8}, "down": {0, 1 << 9}, "right": {0, 1 << 10}, "left": {0, 1 << 11},
	"a": {0, 1 << 12}, "b": {0, 1 << 13}, "c": {0, 1 << 14}, "menu": {0, 1 << 15},
}

// gpAimDirs steer the light gun games' camera spot (Toy Story Mania).
var gpAimDirs = map[string][2]int{"up": {0, -1}, "down": {0, 1}, "left": {-1, 0}, "right": {1, 0}}

func gpPlugNPlayButton(b *gpl16250.Bus, name string, down, swapAB bool) {
	pads := gpPads
	if b.Read(0x707f)&0x0200 != 0 {
		pads = gpPads2
		if swapAB { // SpongeBob Bikini Bottom 500 has A and B the other way round
			switch name {
			case "a":
				name = "b"
			case "b":
				name = "a"
			}
		}
	}
	p, ok := pads[name]
	if !ok {
		return
	}
	in := [3]*uint16{&b.GPIOAInput, &b.GPIOBInput, &b.GPIOCInput}[p.port]
	if down {
		*in &^= p.bit
	} else {
		*in |= p.bit
	}
	if d, ok := gpAimDirs[name]; ok && b.NAND.Small != 0 {
		if down {
			b.SetAimMove(d[0], d[1])
		} else {
			b.SetAimMove(0, 0)
		}
	}
	if bit := map[string]uint16{"a": 1, "b": 2, "c": 4}[name]; b.NAND.Small != 0 && bit != 0 {
		// Toy Story Mania's blaster buttons are port A 0-2 (on pull-downs,
		// so pressed reads high); the other NAND games leave those pins be.
		if down {
			b.GPIOAInput &^= bit
		} else {
			b.GPIOAInput |= bit
		}
	}
}

func startGPPlugNPlay(path string) (*Session, error) {
	rom, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	rom0 := rom
	for len(rom) < 0x800000 { // the chip sees the ROM repeated through 8 MB
		rom = append(rom, rom...)
	}
	m, err := gpl16250.New(gpl16250.Firmware{BoardROM: rom[:0x800000]})
	if err != nil {
		return nil, err
	}
	m.Bus.TV = 1
	return gpPlugNPlaySession(m, path, crc32.ChecksumIEEE(rom0) == 0x6ba1d335), nil
}

func gpPlugNPlaySession(m *gpl16250.Machine, path string, swapAB bool) *Session {
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: gpl16250.W, nativeH: gpl16250.H}
	s.cartName = filepath.Base(path)
	c := &mobigoCore{pix: make([]byte, gpl16250.W*gpl16250.H*4), m: m, model: m.Model, pnp: true,
		swapAB: swapAB}
	c.lastSave = time.Now()
	c.store = &s.store
	s.mg = c
	s.rw.every = 60
	go s.mobigoLoop()
	return s
}

// spg110Games are the JAKKS games on the SPG110, by their ROM's CRC-32: the
// chip runs the same programs as the SPG2xx but keeps its registers
// elsewhere, and nothing in the ROM says which it is.
var spg110Games = map[uint32]bool{
	0xf43d5d12: true, // Thomas & Friends (US)
	0x2bbfa218: true, // Thomas & Friends (UK)
	0x797b10f4: true, // Blue's Room
	0x16b0b39f: true, // Bob the Builder
	0xe88e117f: true, // Disney (red)
	0x8a815acc: true, // SpongeBob: Dunk-a-Doodle-Do / pineapple
}

func romCRC(path string) uint32 {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return crc32.ChecksumIEEE(b)
}

// SmarTV Adventures' controller on port A (pressed = 1), found by pressing
// each line on Amusement Park: bit 0 up, 1 left, 2 right, 3 down, 14 OK,
// 5 pause, and 6-8 the other buttons.
var smartvButtons = map[string]uint16{"up": 1 << 0, "left": 1 << 1, "right": 1 << 2, "down": 1 << 3,
	"a": 1 << 14, "menu": 1 << 5, "b": 1 << 6, "c": 1 << 7, "d": 1 << 8}

// SmarTVCartOK checks that a file can be a SmarTV Adventures cartridge: a
// SunPlus ROM of 1 to 16 MB.
func SmarTVCartOK(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir() && strings.EqualFold(filepath.Ext(path), ".bin") && fi.Size() >= 1<<20 && fi.Size() <= 16<<20
}

// StartSmarTV turns on a SmarTV Adventures with the cartridge at path.
func StartSmarTV(path string) (*Session, error) {
	rom, err := loadWords(path)
	if err != nil {
		return nil, err
	}
	m := spg2xx.NewJAKKS(rom)
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: spg2xx.ScreenW, nativeH: spg2xx.ScreenH}
	s.cs = &clickCore{m: m, pix: make([]byte, spg2xx.ScreenW*spg2xx.ScreenH*4), wantX: -1, started: time.Now(),
		store: &s.store, pnp: true, smartv: true}
	s.cartName = filepath.Base(path)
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
