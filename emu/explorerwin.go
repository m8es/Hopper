package emu

import "leapemu/systems/lf2000"

// A Leapster Explorer game on the LeapPad2 runs in a 320 x 240 window at
// the left of the screen, and the firmware draws the Explorer's buttons
// beside it to be touched. Hopper can show the game's window alone (full
// screen) and press those buttons for the keyboard's and controller's A, B,
// L, R, Pause and Hint.

// noteExplorerWindow keeps where the game's window is (called with fmu held).
func (s *Session) noteExplorerWindow(ds *lf2000.DisplayState) {
	if x, y, w, h, ok := ds.ExplorerWindow(); ok {
		s.exWin = [4]int{x, y, w, h}
	} else {
		s.exWin = [4]int{}
	}
}

// ExplorerWindow reports where a Leapster Explorer game's picture is on a
// LeapPad2's screen, in the screen's own pixels; ok is false when no
// Explorer game is showing.
func (s *Session) ExplorerWindow() (x, y, w, h int, ok bool) {
	if s.m == nil {
		return 0, 0, 0, 0, false
	}
	s.fmu.Lock()
	defer s.fmu.Unlock()
	r := s.exWin
	return r[0], r[1], r[2], r[3], r[2] > 0
}

// explorerButtons are the centres of the buttons the LeapPad2 draws beside
// an Explorer game (its own 480 x 272 pixels).
var explorerButtons = map[string][2]int{
	"Pause": {368, 32}, "Back": {413, 32}, "Hint": {458, 32},
	"A": {387, 150}, "B": {443, 105}, "L": {379, 247}, "R": {446, 247},
}

// ExplorerButton presses or lets go of one of those buttons by touching it.
// It reports false when no Explorer game is showing (or the name is unknown).
func (s *Session) ExplorerButton(name string, down bool) bool {
	p, known := explorerButtons[name]
	if !known {
		return false
	}
	s.fmu.Lock()
	was := s.exHeld[name]
	s.fmu.Unlock()
	if !down && !was {
		return false // not pressed here: nothing to let go of
	}
	if _, _, _, _, ok := s.ExplorerWindow(); !ok && down {
		return false
	}
	s.fmu.Lock()
	if s.exHeld == nil {
		s.exHeld = map[string]bool{}
	}
	s.exHeld[name] = down
	s.fmu.Unlock()
	s.Touch(p[0], p[1], down)
	return true
}
