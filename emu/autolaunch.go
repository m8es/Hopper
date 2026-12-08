package emu

import "strings"

// Starting a cartridge game straight from its card.
//
// The LeapPad2 firmware always boots to its sign-in screen and home screen;
// the game is started from the cartridge icon there. Hopper follows the
// firmware's own progress messages on the serial console and taps for the
// person: the profile they chose last time on the sign-in screen, the close
// button of the "Connect now" reminder, and then the cartridge icon. Nothing
// is tapped while the person is touching the screen themselves, and taps on
// the sign-in screen are remembered for next time.

// Panel positions (the firmware's own 480 x 272 coordinates).
var (
	profileX     = [4]int{108, 195, 281, 367} // the four sign-in columns
	profileY     = 150
	nagCloseX    = 86
	nagCloseY    = 228
	cartIconX    = 354
	cartIconY    = 45
	tapHoldNS    = uint64(150e6)
	settleNS     = uint64(1200e6)
	nagSettleNS  = uint64(900e6)
	launchGiveUp = uint64(240e9) // stop trying four minutes after power-on
)

type tap struct {
	at   uint64 // emulated time, ns
	x, y int
	why  int
}

const (
	tapProfile = iota + 1
	tapNag
	tapCart
)

// autoWatch reacts to the firmware's progress messages in normal running.
// Called with s.mu held.
func (s *Session) autoWatch(t string) {
	if i := strings.Index(t, "LoadNewApp path = "); i >= 0 {
		s.appPath = strings.TrimSpace(t[i+len("LoadNewApp path = "):])
		return
	}
	if !strings.HasPrefix(t, "trace:") {
		return
	}
	now := s.m.NowNS
	switch {
	case strings.Contains(t, "onLoadInit( _level0.mcContent.SignIn_mc )"):
		s.inSignIn = true
		if s.launchPending && s.opt.SignInColumn >= 0 && s.opt.SignInColumn < 4 {
			s.queueTap(now+settleNS, profileX[s.opt.SignInColumn], profileY, tapProfile)
		}
	case strings.Contains(t, "ReplaceTopState----------- HomePicker.swf"):
		s.inSignIn = false
	case strings.Contains(t, "PushState----------- ConnectNag.swf"):
		s.dropTaps(tapCart) // the reminder covers the home screen
	case strings.Contains(t, "onLoadInit( _level0.mcContent.ConnectNag_mc )"):
		if s.opt.CloseConnectNag {
			s.queueTap(now+nagSettleNS, nagCloseX, nagCloseY, tapNag)
		}
	case strings.Contains(t, "HomePickerState::Enter") || strings.Contains(t, "HomePickerState::Resume"):
		if s.launchPending && s.cart != nil {
			s.queueTap(now+settleNS, cartIconX, cartIconY, tapCart)
		}
	case strings.Contains(t, "LaunchApp.swf"):
		s.launchPending = false
		s.dropTaps(tapCart)
	}
}

func (s *Session) queueTap(at uint64, x, y, why int) {
	s.dropTaps(why)
	s.taps = append(s.taps, tap{at: at, x: x, y: y, why: why})
}

func (s *Session) dropTaps(why int) {
	k := s.taps[:0]
	for _, t := range s.taps {
		if t.why != why {
			k = append(k, t)
		}
	}
	s.taps = k
}

// runTaps presses and releases queued taps when their time comes. Called
// with s.mu held, after each slice of emulation.
func (s *Session) runTaps() {
	if s.stage != StageNone {
		return
	}
	now := s.m.NowNS
	if s.launchPending && now > launchGiveUp {
		s.launchPending = false
	}
	if s.tapUp != 0 && now >= s.tapUp {
		s.m.SetTouch(s.tapX, s.tapY, false)
		s.tapUp = 0
	}
	if s.tapUp != 0 || s.userTouching || len(s.taps) == 0 || now < s.taps[0].at {
		return
	}
	t := s.taps[0]
	s.taps = s.taps[1:]
	if t.why == tapCart {
		s.launchPending = false
	}
	s.tapX, s.tapY = t.x, t.y
	s.m.SetTouch(t.x, t.y, true)
	s.tapUp = now + tapHoldNS
}

// noteUserTouch remembers the sign-in column the person taps and stops
// automatic taps from fighting them. Called with s.mu held.
func (s *Session) noteUserTouch(x, y int, down bool) (column int) {
	s.userTouching = down
	column = -1
	if down && s.inSignIn {
		best := 1 << 30
		for i, px := range profileX {
			if d := (x - px) * (x - px); d < best {
				best, column = d, i
			}
		}
		if best > 40*40 {
			column = -1
		}
	}
	if down {
		s.dropTaps(tapProfile)
	}
	return column
}

// PlayingCart reports whether a cartridge's game (or an app) is running,
// not the console's own menus: for the MobiGos, whether the processor is
// mostly in cartridge memory.
func (s *Session) PlayingCart() bool {
	if s.mg != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.mg.inCart > 30
	}
	if s.small() || s.IsIOS() {
		return true
	}
	return s.InGame() // the LeapPad2 family: an app other than its own menus
}

// InGame reports whether the tablet is running something other than its own
// menus (a cartridge game, an app), which are drawn the other way up.
func (s *Session) InGame() bool {
	if s.cs != nil {
		return true
	}
	if s.vr != nil || s.mg != nil || s.it != nil {
		return false // no menus/games distinction (and no waiting on the console)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.appPath != "" && !strings.HasPrefix(s.appPath, "/LF/Base/LPAD/")
}
