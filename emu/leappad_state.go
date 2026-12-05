package emu

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"leapemu/systems/leappad"
)

// padThumb shrinks the open book's picture to a save-state thumbnail.
func padThumb(pix []byte) (int, int, []byte) {
	const tw = 200
	th := tw * padH / padW
	out := make([]byte, tw*th*4)
	if len(pix) < padW*padH*4 {
		return tw, th, out
	}
	for y := 0; y < th; y++ {
		for x := 0; x < tw; x++ {
			copy(out[(y*tw+x)*4:(y*tw+x)*4+4], pix[((y*padH/th)*padW+x*padW/tw)*4:])
		}
	}
	return tw, th, out
}

func (s *Session) padSave(path, version string, done func(error)) bool {
	s.mu.Lock()
	if s.off {
		s.mu.Unlock()
		return false
	}
	c := s.lp
	st := c.m.CaptureState()
	st.Page = c.cur
	s.fmu.Lock()
	st.ThumbW, st.ThumbH, st.Thumb = padThumb(c.pix)
	s.fmu.Unlock()
	info := StateInfo{Version: version, Cart: s.cartName, Saved: time.Now(), Uptime: float64(c.m.CPU.Cycles) / leappad.CPUHz}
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

func (s *Session) padLoad(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := leappad.ReadState(f)
	if err != nil {
		return "", err
	}
	var info StateInfo
	json.Unmarshal(st.Meta, &info)
	s.mu.Lock()
	defer s.mu.Unlock()
	if info.Cart != s.cartName {
		if info.Cart == "" {
			return "", errors.New("this state is not from a LeapPad book")
		}
		return "", fmt.Errorf("this state belongs to %s; open that book first", info.Cart)
	}
	c := s.lp
	if err := c.m.RestoreState(st); err != nil {
		return "", err
	}
	c.spreadSeq = c.m.SpreadSeq
	if n := len(c.names); n > 0 && st.Page >= 0 {
		c.cur = st.Page % n
	}
	if c.showAreas {
		c.areasAt = c.frames + 1
	}
	s.fmu.Lock()
	c.dirty = true
	s.fmu.Unlock()
	s.setOff(false)
	s.amu.Lock()
	s.abuf = s.abuf[:0]
	s.amu.Unlock()
	return info.Cart, nil
}

// readPadStateInfo reads a LeapPad save state's description and thumbnail.
func readPadStateInfo(f *os.File) (*StateInfo, bool) {
	st, err := leappad.ReadState(f)
	if err != nil {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(st.Meta, info)
	info.ThumbW, info.ThumbH, info.Thumb = st.ThumbW, st.ThumbH, st.Thumb
	return info, true
}
