package emu

import (
	"errors"
	"time"

	"leapemu/systems/lf2000"
)

// FrameCore is the whole of what a new console has to give the session:
// a machine that runs a frame at a time. The session does the rest (its
// own goroutine, the frame pacing in step with the monitor, sound,
// pause, single-step, turbo, slow motion, crash recovery, the picture
// handed to the window, speed and uptime), so a console needs no
// changes in session.go. StartFrameCore runs one.
//
// Methods are called with the session's lock held, one at a time.
type FrameCore interface {
	// RunFrame emulates one frame of FrameTime.
	RunFrame()
	// TakeAudio is the sound made since the last call (32 kHz 16-bit
	// stereo, little-endian: AudioRate), or nil.
	TakeAudio() []byte
	// Screen draws the picture as RGBA into dst (reused when its size
	// fits) and returns it, with its size.
	Screen(dst []byte) (pix []byte, w, h int)
	// Button and Touch are the player's input: the play bar's and mapped
	// keys' buttons, and the mouse on the picture (in its pixels).
	Button(b lf2000.Button, down bool)
	Touch(x, y int, down bool)
	// Keep writes what the console keeps between runs (a flash, saves),
	// if it changed: every few seconds while it runs, and when stopped.
	Keep()
}

// FrameTime is how long a FrameCore's frame lasts.
const FrameTime = time.Second / 60

// keepEvery is how often a running FrameCore's Keep is called.
const keepEvery = 2 * time.Second

// frameCoreRun is the session's side of a running FrameCore.
type frameCoreRun struct {
	c      FrameCore
	pix    []byte
	w, h   int
	picGen uint64
	frames uint64
	kept   time.Time
}

// StartFrameCore runs c in a new session.
func StartFrameCore(c FrameCore) *Session {
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1)}
	s.core = &frameCoreRun{c: c, kept: time.Now()}
	s.core.pix, s.core.w, s.core.h = c.Screen(nil)
	s.nativeW, s.nativeH = s.core.w, s.core.h
	go s.frameCoreLoop()
	return s
}

func (s *Session) frameCoreLoop() {
	defer close(s.done)
	var pacer framePacer
	winStart, winFrames := time.Now(), 0
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		iterAt := time.Now()
		s.mu.Lock()
		paused, turbo := s.paused, s.turbo
		r := s.core
		if !paused && !s.off {
			if s.guard(r.c.RunFrame) {
				r.frames++
				if pcm := r.c.TakeAudio(); len(pcm) > 0 && !turbo {
					s.audioIn(pcm)
				}
				s.fmu.Lock()
				r.pix, r.w, r.h = r.c.Screen(r.pix)
				r.picGen++
				s.nativeW, s.nativeH = r.w, r.h
				s.fmu.Unlock()
				if time.Since(r.kept) >= keepEvery {
					r.kept = time.Now()
					s.guard(r.c.Keep)
				}
				s.frameDone()
				select {
				case s.frameCh <- struct{}{}:
				default:
				}
			}
		}
		idle := paused || s.off || s.crash != ""
		s.mu.Unlock()
		s.pace.busy(time.Since(iterAt))
		if idle {
			time.Sleep(20 * time.Millisecond)
			pacer.reset()
			winStart, winFrames = time.Now(), 0
			continue
		}
		winFrames++
		pacer.wait(s, FrameTime, turbo)
		if el := time.Since(winStart); el >= time.Second {
			s.mu.Lock()
			s.setSpeed(float64(winFrames) * float64(FrameTime) / float64(el))
			s.mu.Unlock()
			winStart, winFrames = time.Now(), 0
		}
	}
}

// The session's methods for a FrameCore session (each Session method
// calls these first when s.core is set).

func (s *Session) coreStop() {
	close(s.stop)
	<-s.done
	s.mu.Lock()
	s.guard(s.core.c.Keep)
	s.mu.Unlock()
}

func (s *Session) coreUptime() time.Duration {
	return time.Duration(s.core.frames) * FrameTime
}

func (s *Session) coreFrame() (pix []byte, w, h int, on bool, gen uint64) {
	s.fmu.Lock()
	defer s.fmu.Unlock()
	r := s.core
	if r.pix == nil || r.picGen == 0 {
		return nil, r.w, r.h, false, 0
	}
	if len(s.frame) != len(r.pix) {
		s.frame = make([]byte, len(r.pix))
	}
	if s.fseq != r.picGen || s.fgen == 0 {
		copy(s.frame, r.pix)
		s.fseq = r.picGen
		s.fgen = r.picGen<<1 | 1
	}
	return s.frame, r.w, r.h, true, s.fgen
}

var errCoreNoStates = errors.New("save states are not available for this console yet")
