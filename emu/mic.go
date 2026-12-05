package emu

import (
	"sync"
	"time"
)

// The microphone: when a console program records (the LeapPad2's recording
// widgets), the host's sound input is asked for. The host side (Windows'
// waveIn) opens the PC's microphone only while MicWanted says so, and pushes
// what it hears with PushMic.

type mic struct {
	mu     sync.Mutex
	buf    []byte
	wanted time.Time
}

// MicWanted reports whether the console has been recording in the last
// second, so the PC's microphone should be open.
func (s *Session) MicWanted() bool {
	s.mic.mu.Lock()
	defer s.mic.mu.Unlock()
	return time.Since(s.mic.wanted) < time.Second
}

// PushMic hands the console recorded sound: 16-bit stereo at AudioRate.
// At most half a second is kept waiting.
func (s *Session) PushMic(pcm []byte) {
	s.mic.mu.Lock()
	defer s.mic.mu.Unlock()
	s.mic.buf = append(s.mic.buf, pcm...)
	if max := AudioRate * 4 / 2; len(s.mic.buf) > max {
		s.mic.buf = append(s.mic.buf[:0], s.mic.buf[len(s.mic.buf)-max&^3:]...)
	}
}

// micRead fills buf for the console with what the microphone heard,
// silence where it has nothing yet.
func (s *Session) micRead(buf []byte) bool {
	s.mic.mu.Lock()
	defer s.mic.mu.Unlock()
	s.mic.wanted = time.Now()
	n := copy(buf, s.mic.buf)
	s.mic.buf = append(s.mic.buf[:0], s.mic.buf[n:]...)
	for i := n; i < len(buf); i++ {
		buf[i] = 0
	}
	return true
}
