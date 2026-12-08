package emu

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"leapemu/systems/pixter"
)

// The original Pixter (Classic): its sessions share pixterCore with the
// Pixter Color, with cl set instead of m.

// PixterClassicFirmware finds the original Pixter's console ROM in dir: a
// "PIXTER CLASSIC!" .pci dump that is not a cartridge. The Classic's ROM is
// preferred, then the Plus's, then the 2.0's; ram is the model's RAM size.
func PixterClassicFirmware(dir string) (d *pixter.Dump, ram int, err error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0, errors.New("the folder " + dir + " does not exist yet: put the Pixter's console ROM (such as PixterClassic_ConsoleROM_Classic.pci) in it")
	}
	rank := func(n string) int {
		n = strings.ToLower(n)
		switch {
		case strings.Contains(n, "plus"):
			return 1
		case strings.Contains(n, "2.0"):
			return 2
		}
		return 0
	}
	var names []string
	for _, e := range ents {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".pci") {
			names = append(names, e.Name())
		}
	}
	sort.Slice(names, func(i, j int) bool {
		if ri, rj := rank(names[i]), rank(names[j]); ri != rj {
			return ri < rj
		}
		return names[i] < names[j]
	})
	for _, n := range names {
		d, err := PixterDump(filepath.Join(dir, n))
		if err != nil || d.Kind != pixter.KindClassic || len(d.Code) < 0x40000 {
			continue
		}
		ram := 2048
		if rank(n) > 0 || len(d.Code) > 0x40000 {
			ram = 4096 // the Plus and 2.0
		}
		return d, ram, nil
	}
	return nil, 0, errors.New("no Pixter console ROM (PixterClassic_ConsoleROM_Classic.pci, _Plus or _2.0) was found in " + dir)
}

// PixterClassicCartOK checks that a file is a Pixter Classic cartridge
// dump (not a console ROM).
func PixterClassicCartOK(path string) bool {
	if !strings.EqualFold(filepath.Ext(path), ".pci") || strings.Contains(strings.ToLower(filepath.Base(path)), "consolerom") {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	kind, _, err := pixter.Probe(f)
	return err == nil && kind == pixter.KindClassic
}

// PixterClassicCartTitle is a cartridge's name from its file name.
func PixterClassicCartTitle(name string) string {
	t := strings.TrimSuffix(name, filepath.Ext(name))
	t = strings.TrimPrefix(t, "PixterClassic_")
	return spaceCamel(t)
}

// spaceCamel puts spaces between words run together ("ArtSafari" ->
// "Art Safari").
func spaceCamel(s string) string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			p := s[i-1]
			if p >= 'a' && p <= 'z' || p >= '0' && p <= '9' {
				b.WriteByte(' ')
			}
		}
		if r == '_' {
			r = ' '
		}
		b.WriteRune(r)
	}
	return b.String()
}

// StartPixterClassic turns on a Pixter with the console ROM in fwDir, its
// EEPROM kept in storeDir, and the cartridge at cart (or none).
func StartPixterClassic(fwDir, storeDir, cart string) (*Session, error) {
	fw, ram, err := PixterClassicFirmware(fwDir)
	if err != nil {
		return nil, err
	}
	var cd *pixter.Dump
	var ct pixter.Tunes
	if cart != "" {
		var ft *pixter.FileTunes
		if cd, ft, err = pixter.OpenDump(cart); err != nil || cd.Kind != pixter.KindClassic {
			return nil, errors.New(filepath.Base(cart) + " is not a Pixter cartridge dump")
		}
		ct = ft
	}
	pc := &pixterCore{cl: pixter.NewClassic(fw.Code, cd, ram)}
	pc.cl.SetMelodies(fw.Tunes(), ct)
	if ft, ok := ct.(*pixter.FileTunes); ok {
		pc.files = ft
	}
	if storeDir != "" {
		os.MkdirAll(storeDir, 0o755)
		pc.flash = filepath.Join(storeDir, "EEPROM.bin")
		if b, err := os.ReadFile(pc.flash); err == nil {
			pc.cl.SetEEPROM(b)
		}
		pc.flash2 = filepath.Join(storeDir, "Flash.bin") // the Plus's drawings
		if b, err := os.ReadFile(pc.flash2); err == nil {
			pc.cl.SetFlash(b)
		}
	}
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: pixter.ClassicScreen, nativeH: pixter.ClassicTouchH}
	s.px = pc
	if cart != "" {
		s.cartName = filepath.Base(cart)
	}
	go s.pixterLoop()
	return s, nil
}

func (c *pixterCore) classicSave(path, cart, version string, done func(error)) {
	st := c.cl.CaptureState()
	info := StateInfo{Version: version, Cart: cart, Saved: time.Now(), Uptime: float64(c.frames) / 60}
	st.Meta, _ = json.Marshal(info)
	go func() {
		err := writeStateFile(path, func(f *os.File) error { _, err := st.WriteTo(f); return err })
		if done != nil {
			done(err)
		}
	}()
}

// writeStateFile writes a state through a temporary file.
func writeStateFile(path string, write func(f *os.File) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path + ".tmp")
	if err != nil {
		return err
	}
	if err := write(f); err != nil {
		f.Close()
		os.Remove(path + ".tmp")
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

var _ = fmt.Sprint
