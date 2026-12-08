package emu

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/systems/pixter"
)

// The Pixter Multimedia: its sessions share pixterCore, with mm set.

// PixterMultiFirmware finds the Pixter Multimedia's console ROM (a
// "PIXTER MULTI!!!" .pci dump that is not a cartridge) in dir.
func PixterMultiFirmware(dir string) (*pixter.Dump, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, errors.New("the folder " + dir + " does not exist yet: put the Pixter Multimedia's console ROM (PixterMulti_ConsoleROM.pci) in it")
	}
	for _, e := range ents {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".pci") {
			continue
		}
		d, err := PixterDump(filepath.Join(dir, e.Name()))
		if err == nil && d.Kind == pixter.KindMulti && len(d.Code) == 0x400000 {
			return d, nil
		}
	}
	return nil, errors.New("no Pixter Multimedia console ROM (PixterMulti_ConsoleROM.pci) was found in " + dir)
}

// PixterMultiCartOK checks that a file is a Pixter Multimedia cartridge
// dump (a NAND image, not the console ROM).
func PixterMultiCartOK(path string) bool {
	if !strings.EqualFold(filepath.Ext(path), ".pci") || strings.Contains(strings.ToLower(filepath.Base(path)), "consolerom") {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	kind, _, err := pixter.Probe(f)
	return err == nil && kind == pixter.KindMulti
}

// PixterMultiCartTitle is a cartridge's name from its file name.
func PixterMultiCartTitle(name string) string {
	t := strings.TrimSuffix(name, filepath.Ext(name))
	t = strings.TrimPrefix(t, "PixterMulti_")
	return spaceCamel(t)
}

// StartPixterMulti turns on a Pixter Multimedia with the console ROM in
// fwDir and the cartridge at cart (or none).
func StartPixterMulti(fwDir, storeDir, cart string) (*Session, error) {
	fw, err := PixterMultiFirmware(fwDir)
	if err != nil {
		return nil, err
	}
	var code []byte
	if cart != "" {
		cd, err := PixterDump(cart)
		if err != nil || cd.Kind != pixter.KindMulti {
			return nil, errors.New(filepath.Base(cart) + " is not a Pixter Multimedia cartridge dump")
		}
		code = cd.Code
	}
	pc := &pixterCore{mm: pixter.NewMulti(fw.Code, code)}
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: pixter.MultiScreenW, nativeH: pixter.MultiScreenH}
	s.px = pc
	if cart != "" {
		s.cartName = filepath.Base(cart)
	}
	if storeDir != "" {
		os.MkdirAll(storeDir, 0o755)
		pc.flash = filepath.Join(storeDir, "Save chip.bin")
		if b, err := os.ReadFile(pc.flash); err == nil {
			pc.mm.SetFlash(b)
		}
	}
	go s.pixterLoop()
	return s, nil
}

// PixterButton presses or releases a Pixter button: "up", "down", "left",
// "right", "a" or "b" (the Multimedia's pad and buttons).
func (s *Session) PixterButton(name string, down bool) {
	if s.px == nil || s.px.mm == nil {
		return
	}
	n, ok := map[string]int{"right": 0, "down": 1, "left": 2, "up": 3, "a": 4, "b": 5}[name]
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.px.mm.Button(n, down)
}

// IsPixterMulti reports a Pixter Multimedia session.
func (s *Session) IsPixterMulti() bool { return s.px != nil && s.px.mm != nil }
