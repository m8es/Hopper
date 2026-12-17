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
//
// The panel is touched by one finger at a time and the tablet reads it
// every few milliseconds, so presses are queued (exPump) rather than
// touched at once: each touch lasts at least exHoldNS of the tablet's time
// and the panel is let go for exGapNS between two buttons. A quick tap of
// a key, shorter than a reading, is still seen, and pressing B while A is
// held lifts the finger and presses B rather than sliding across to it
// (which the game does not take as a press). When B is let go, A, still
// held, is pressed again.
func (s *Session) ExplorerButton(name string, down bool) bool {
	p, known := explorerButtons[name]
	if !known || s.m == nil {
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
	s.mu.Lock()
	defer s.mu.Unlock()
	if down {
		for _, e := range s.exQueue {
			if e.name == name && !e.released {
				return true // already held
			}
		}
		s.exQueue = append(s.exQueue, &exPress{name: name, x: p[0], y: p[1]})
	} else {
		for i := len(s.exQueue) - 1; i >= 0; i-- {
			if e := s.exQueue[i]; e.name == name && !e.released {
				e.released = true
				break
			}
		}
	}
	s.exPump()
	return true
}

// exPress is one press of an Explorer button, waiting or being touched.
type exPress struct {
	name     string
	x, y     int
	released bool // its key is up
	served   bool // it has been touched
}

const (
	exHoldNS = uint64(80e6) // the shortest touch
	exGapNS  = uint64(50e6) // the finger off the panel between two buttons
)

// exPump touches and lets go of the queued Explorer buttons as the tablet's
// time passes (called with s.mu held, from the run loop and on each key).
func (s *Session) exPump() {
	if len(s.exQueue) == 0 && s.exCur == nil {
		return
	}
	if s.userTouching || s.tapUp != 0 {
		return // the mouse or an automatic tap has the panel
	}
	now := s.m.NowNS
	if c := s.exCur; c != nil {
		newer, after := false, false // a press made after this one, waiting
		for _, e := range s.exQueue {
			if e == c {
				after = true
			} else if after && !e.served {
				newer = true
				break
			}
		}
		if (c.released || newer) && now-s.exSince >= exHoldNS {
			s.m.SetTouch(c.x, c.y, false)
			s.exCur, s.exSince = nil, now
			if !c.released {
				c.served = false // held still: pressed again when its turn comes
			}
		}
	}
	// forget presses that are over
	q := s.exQueue[:0]
	for _, e := range s.exQueue {
		if !(e.released && e.served && e != s.exCur) {
			q = append(q, e)
		}
	}
	for i := len(q); i < len(s.exQueue); i++ {
		s.exQueue[i] = nil
	}
	s.exQueue = q
	if s.exCur != nil || s.exSince != 0 && now-s.exSince < exGapNS {
		return
	}
	// the oldest press not yet touched; among held keys the newest wins,
	// so a button held under a tap comes back after it
	var next *exPress
	for _, e := range s.exQueue {
		if !e.served && e.released {
			next = e
			break
		}
	}
	if next == nil {
		for i := len(s.exQueue) - 1; i >= 0; i-- {
			if e := s.exQueue[i]; !e.served {
				next = e
				break
			}
		}
	}
	if next == nil {
		return
	}
	next.served = true
	s.exCur, s.exSince = next, now
	s.m.SetTouch(next.x, next.y, true)
}

// While a Leapster Explorer game runs on the LeapPad2, the tablet's event
// library turns the d-pad's key codes a quarter turn (its d-pad orientation
// is 3: the key the kernel calls right arrives as down, up as right), and
// the game, made for the Explorer, takes them as they come: right moved
// Wolverine's menu cursor down. So for such a game each direction presses
// the pin that arrives as that direction.
var explorerDpadPin = map[lf2000.Button]lf2000.Button{
	lf2000.BtnRight: lf2000.BtnUp,
	lf2000.BtnDown:  lf2000.BtnRight,
	lf2000.BtnLeft:  lf2000.BtnDown,
	lf2000.BtnUp:    lf2000.BtnLeft,
}

// explorerDpad is the button to press for b: turned for an Explorer game,
// and on release the one its press used.
func (s *Session) explorerDpad(b lf2000.Button, down bool) lf2000.Button {
	pin, dir := explorerDpadPin[b]
	if !dir {
		return b
	}
	s.fmu.Lock()
	defer s.fmu.Unlock()
	if !down {
		if p, ok := s.exDpad[b]; ok {
			delete(s.exDpad, b)
			return p
		}
		return b
	}
	if s.exWin[2] == 0 {
		return b
	}
	if s.exDpad == nil {
		s.exDpad = map[lf2000.Button]lf2000.Button{}
	}
	s.exDpad[b] = pin
	return pin
}
