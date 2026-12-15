package emu

import (
	"sync/atomic"
	"testing"
	"time"

	"leapemu/systems/lf2000"
)

// testCore is the smallest FrameCore: a 4x2 picture whose red is the
// frame number, a click of sound a frame, and what the player did.
type testCore struct {
	frames  int
	buttons []lf2000.Button
	touches int
	kept    atomic.Int32
}

func (c *testCore) RunFrame()         { c.frames++ }
func (c *testCore) TakeAudio() []byte { return make([]byte, AudioRate/60*4) }
func (c *testCore) Screen(dst []byte) ([]byte, int, int) {
	if len(dst) != 4*2*4 {
		dst = make([]byte, 4*2*4)
	}
	for i := 0; i < len(dst); i += 4 {
		dst[i], dst[i+3] = byte(c.frames), 255
	}
	return dst, 4, 2
}
func (c *testCore) Button(b lf2000.Button, down bool) {
	if down {
		c.buttons = append(c.buttons, b)
	}
}
func (c *testCore) Touch(x, y int, down bool) { c.touches++ }
func (c *testCore) Keep()                     { c.kept.Add(1) }

// A FrameCore runs in a session with nothing else written for it: frames
// at about 60 a second, its picture and sound, input, pause, and Keep
// when stopped.
func TestFrameCoreSession(t *testing.T) {
	c := &testCore{}
	s := StartFrameCore(c, "")
	if w, h := s.NativeSize(); w != 4 || h != 2 {
		t.Errorf("native size %dx%d", w, h)
	}
	time.Sleep(300 * time.Millisecond)
	pix, w, h, on, gen := s.Frame()
	if !on || w != 4 || h != 2 || len(pix) != 32 || gen == 0 || pix[0] == 0 {
		t.Fatalf("frame: on %v %dx%d %d bytes gen %d red %d", on, w, h, len(pix), gen, pix[0])
	}
	if up := s.Uptime(); up < 200*time.Millisecond || up > 400*time.Millisecond {
		t.Errorf("uptime %v after 300 ms", up)
	}
	if s.AudioBuffered() == 0 {
		t.Error("no sound came through")
	}
	s.Button(lf2000.BtnHome, true)
	s.Touch(1, 1, true)
	s.SetPaused(true)
	time.Sleep(50 * time.Millisecond)
	_, _, _, _, g1 := s.Frame()
	time.Sleep(100 * time.Millisecond)
	if _, _, _, _, g2 := s.Frame(); g2 != g1 {
		t.Error("frames went on while paused")
	}
	s.Stop()
	if len(c.buttons) != 1 || c.buttons[0] != lf2000.BtnHome || c.touches != 1 {
		t.Errorf("input: buttons %v touches %d", c.buttons, c.touches)
	}
	if c.kept.Load() == 0 {
		t.Error("Keep not called at stop")
	}
	if _, err := s.LoadState("x", "", ""); err == nil {
		t.Error("LoadState should say states aren't available")
	}
}
