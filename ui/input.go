package ui

import (
	"fmt"
	"leapemu/systems/arcade"
	"leapemu/systems/gb"
	"leapemu/systems/gba"
	"leapemu/systems/leapster"
	"leapemu/systems/nes"
	"leapemu/systems/snes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/emu"
)

// Controls: every action the keyboard or a controller can trigger, the
// bindings for each, and the pages that show and change them.

type action struct {
	id, label, group string
	key              uint32 // default keyboard key (Windows virtual-key code), 0 = none
	pad              int    // default controller input (padXxx), -1 = none
	hold             bool   // acts while held (needs the release too)
}

// Controller inputs: the 16 XInput button bits, then triggers and sticks
// treated as buttons.
const (
	padDUp = iota
	padDDown
	padDLeft
	padDRight
	padStart
	padBack
	padLS
	padRS
	padLB
	padRB
	padGuide
	_
	padA
	padB
	padX
	padY
	padLT
	padRT
	padCount
)

var padNames = [padCount]string{padDUp: "D-pad up", padDDown: "D-pad down", padDLeft: "D-pad left", padDRight: "D-pad right",
	padStart: "Start", padBack: "Back", padLS: "Left stick click", padRS: "Right stick click", padLB: "Left bumper", padRB: "Right bumper",
	padGuide: "Guide", padA: "A", padB: "B", padX: "X", padY: "Y", padLT: "Left trigger", padRT: "Right trigger"}

var actions = []action{
	{"up", "Direction pad up", "Tablet", 0x26, padDUp, true},
	{"down", "Direction pad down", "Tablet", 0x28, padDDown, true},
	{"left", "Direction pad left", "Tablet", 0x25, padDLeft, true},
	{"right", "Direction pad right", "Tablet", 0x27, padDRight, true},
	{"home", "Home button", "Tablet", 0x24, padStart, true},
	{"volup", "Volume up", "Tablet", 0x21, padRB, true},
	{"voldown", "Volume down", "Tablet", 0x22, padLB, true},
	{"shake", "Shake the tablet", "Tablet", 0x77, padX, false},
	{"touch", "Touch at the pointer", "Tablet", 0, padA, true},
	{"tiltleft", "Tilt left", "Tablet", 'A', -1, true},
	{"tiltright", "Tilt right", "Tablet", 'D', -1, true},
	{"tiltup", "Tilt away from you", "Tablet", 'W', -1, true},
	{"tiltdown", "Tilt toward you", "Tablet", 'S', -1, true},
	{"tiltmod", "Left stick tilts (hold)", "Tablet", 0, padLT, true},
	{"btn_a", "A button", "Didj, Explorer, Plug & Play and Pixter Multimedia", 'Z', padA, true},
	{"btn_b", "B button", "Didj, Explorer, Plug & Play and Pixter Multimedia", 'X', padB, true},
	{"btn_l", "Left shoulder", "Didj and Explorer", 'Q', padLB, true},
	{"btn_r", "Right shoulder", "Didj and Explorer", 'E', padRB, true},
	{"btn_hint", "Hint", "Didj and Explorer", 'H', -1, true},
	{"btn_pause", "Pause button", "Didj and Explorer", 'P', padStart, true},
	{"btn_back", "Back arrow", "Explorer games on the LeapPad2", 0x08, -1, true},
	{"quicksave", "Quick save", "Emulator", 0x74, -1, false},
	{"quickload", "Quick load", "Emulator", 0x76, -1, false},
	{"pause", "Pause / resume", "Emulator", 0x75, -1, false},
	{"fast", "Fast-forward (hold)", "Emulator", 0x09, padRT, true},
	{"rewind", "Rewind (hold)", "Emulator", 0x79, -1, true},
	{"slow", "Slow motion", "Emulator", 0xDB, -1, false},
	{"framestep", "Step one frame", "Emulator", 0xDD, -1, false},
	{"rotate", "Rotate the picture", "Emulator", 0x78, padY, false},
	{"fullscreen", "Full screen", "Emulator", 0x7A, -1, false},
	{"screenshot", "Screenshot", "Emulator", 0x7B, -1, false},
	{"controls", "Show this page", "Emulator", 0x70, padBack, false},
	{"restart", "Restart the game", "Emulator", 0, -1, false},
}

// keyName gives a readable name for a Windows virtual-key code.
func keyName(vk uint32) string {
	names := map[uint32]string{0x08: "Backspace", 0x09: "Tab", 0x0D: "Enter", 0x10: "Shift", 0x11: "Ctrl", 0x12: "Alt", 0x13: "Pause",
		0x14: "Caps Lock", 0x20: "Space", 0x21: "Page Up", 0x22: "Page Down", 0x23: "End", 0x24: "Home", 0x25: "Left arrow", 0x26: "Up arrow",
		0x27: "Right arrow", 0x28: "Down arrow", 0x2D: "Insert", 0x2E: "Delete", 0xBA: ";", 0xBB: "=", 0xBC: ",", 0xBD: "-", 0xBE: ".",
		0xBF: "/", 0xC0: "`", 0xDB: "[", 0xDC: "\\", 0xDD: "]", 0xDE: "'", 0x6A: "Numpad *", 0x6B: "Numpad +", 0x6D: "Numpad -", 0x6E: "Numpad .", 0x6F: "Numpad /"}
	switch {
	case vk == 0:
		return "Not set"
	case names[vk] != "":
		return names[vk]
	case vk >= '0' && vk <= '9', vk >= 'A' && vk <= 'Z':
		return string(rune(vk))
	case vk >= 0x60 && vk <= 0x69:
		return fmt.Sprintf("Numpad %d", vk-0x60)
	case vk >= 0x70 && vk <= 0x87:
		return fmt.Sprintf("F%d", vk-0x6F)
	}
	return fmt.Sprintf("Key %d", vk)
}

func padName(b int) string {
	if b < 0 || b >= padCount || padNames[b] == "" {
		return "Not set"
	}
	return padNames[b]
}

func (a *App) keyFor(id string) uint32 {
	if v, ok := a.Set.Keys[id]; ok {
		return v
	}
	for _, ac := range actions {
		if ac.id == id {
			return ac.key
		}
	}
	return 0
}

func (a *App) padFor(id string) int {
	if v, ok := a.Set.Pad[id]; ok {
		return v
	}
	for _, ac := range actions {
		if ac.id == id {
			return ac.pad
		}
	}
	return -1
}

// setKey binds vk to an action and takes it away from any other action.
func (a *App) setKey(id string, vk uint32) {
	a.padMu.Lock()
	if a.Set.Keys == nil {
		a.Set.Keys = map[string]uint32{}
	}
	for _, ac := range actions {
		if vk != 0 && ac.id != id && a.keyFor(ac.id) == vk {
			a.Set.Keys[ac.id] = 0
		}
	}
	a.Set.Keys[id] = vk
	a.padMu.Unlock()
	a.save()
}

func (a *App) setPad(id string, b int) {
	if a.Set.Pad == nil {
		a.Set.Pad = map[string]int{}
	}
	for _, ac := range actions {
		if b >= 0 && ac.id != id && a.padFor(ac.id) == b {
			a.Set.Pad[ac.id] = -1
		}
	}
	a.Set.Pad[id] = b
}

// KeyEvent handles a key press or release. repeat marks keyboard
// auto-repeat. It reports whether the key was used.
func (a *App) KeyEvent(vk uint32, down, repeat bool) bool {
	a.testKey(vk, down)
	if a.ixlName.on && a.page == pgFirmware {
		return false // typing a name: the keys are characters, not actions
	}
	if a.Sess != nil && a.PlayOpen && a.Sess.IOSEditing() && vk != 0x1B {
		return false // an iOS text field: the keys are characters
	}
	if a.capKey != "" {
		if !down {
			return true
		}
		switch vk {
		case 0x1B: // Esc: leave it as it was
		case 0x2E, 0x08: // Delete, Backspace: no key
			a.setKey(a.capKey, 0)
		default:
			a.setKey(a.capKey, vk)
		}
		a.capKey = ""
		return true
	}
	if vk == 0x11 || vk == 0xA2 || vk == 0xA3 {
		a.ctrlHeld = down
	}
	if vk == 'R' && a.ctrlHeld && a.Sess != nil && a.PlayOpen {
		if down && !repeat {
			a.restartGame()
		}
		return true
	}
	if vk == 0x1B && down && a.Fullscreen {
		a.toggleFS()
		return true
	}
	if a.innotabKey(vk, down) {
		return true
	}
	if a.leappadKey(vk, down) {
		return true
	}
	if a.beenaKey(vk, down) {
		return true
	}
	if a.vreaderKey(vk, down) {
		return true
	}
	if a.teleKey(vk, down) {
		return true
	}
	if a.vsKey(vk, down) {
		return true
	}
	if a.pxKey(vk, down) {
		return true
	}
	if a.vfKey(vk, down) {
		return true
	}
	if a.picoKey(vk, down) {
		return true
	}
	if a.lstKey(vk, down) {
		return true
	}
	if a.n64Key(vk, down) {
		return true
	}
	if a.arcadeKey(vk, down) {
		return true
	}
	if a.nesKey(vk, down) {
		return true
	}
	if a.flashKey(vk, down) {
		return true
	}
	if a.snesKey(vk, down) || a.gbcKey(vk, down) || a.gbaKey(vk, down) {
		return true
	}
	if a.scKey(vk, down) {
		return true
	}
	if a.lfKey(vk, down) {
		return true
	}
	if a.pnpKey(vk, down) {
		return true
	}
	if a.mobigoKey(vk, down) {
		return true
	}
	if a.iquestKey(vk, down) {
		return true
	}
	if a.clickKey(vk, down) {
		return true
	}
	for _, ac := range actions {
		if a.keyFor(ac.id) == vk && vk != 0 {
			if repeat {
				return true
			}
			a.doAction(ac, down, false)
			return true
		}
	}
	return false
}

// vsPad gives the V.Smile button a controller action presses; "" ignores
// the action (the tablets' volume buttons share the bumpers).
var vsPad = map[string]string{"shake": "red", "rotate": "yellow", "btn_l": "green", "btn_r": "blue",
	"tiltmod": "help", "volup": "", "voldown": ""}

// mgPad gives the MobiGo key a controller action presses.
var mgPad = map[string]string{"up": "up", "down": "down", "left": "left", "right": "right",
	"btn_b": "exit", "home": "ok", "rotate": "help", "volup": "volup", "voldown": "voldown"}

// doAction carries out an action. fromPad calls arrive on the controller
// thread: tablet inputs are applied at once, everything else is queued for
// the window thread.
func (a *App) doAction(ac action, down, fromPad bool) {
	s := a.Sess
	playing := s != nil && a.PlayOpen
	if playing && ac.group != "Emulator" && ac.id != "touch" && ac.id != "tiltmod" {
		verb := "released"
		if down {
			verb = "pressed"
		}
		a.testSent("%s %s", ac.label, verb)
	}
	if fromPad && s != nil && s.IsVSmile() && !s.IsVSmileBaby() {
		// A V.Smile game is mostly played with the four coloured buttons,
		// so on a controller they take X, Y and the bumpers (whatever
		// those are set to for the tablets), and the left trigger is Help.
		if name, ok := vsPad[ac.id]; ok {
			if name != "" && (playing || !down) {
				s.VSmileButton(name, down)
			}
			return
		}
	}
	if fromPad && s != nil && s.IsVFlash() {
		// the V.Flash's coloured buttons, as the V.Smile's
		if name, ok := vsPad[ac.id]; ok {
			if name != "" && (playing || !down) {
				s.VFlashButton(name, down)
			}
			return
		}
	}
	if fromPad && s != nil && s.IsSmartCycle() {
		// the direction pad is the bike's joystick (menus); the left stick
		// only steers (SmartCycleAnalog), since a game can take the
		// joystick in a race too: Hot Wheels starts its race again on
		// joystick right
		if i, ok := map[string]int{"up": 0, "right": 1, "down": 2, "left": 3}[ac.id]; ok {
			if playing || !down {
				s.SmartCycleButton([]string{"up", "right", "down", "left"}[i], down)
			}
			return
		}
		if name, ok := scPad[ac.id]; ok {
			if name != "" && (playing || !down) {
				s.SmartCycleButton(name, down)
			}
			return
		}
	}
	if fromPad && s != nil && s.IsTelestory() && (ac.id == "shake" || ac.id == "rotate") {
		// X and Y are the Telestory's yellow and green buttons (A red, B blue)
		if playing || !down {
			s.TelestoryButton(map[string]string{"shake": "yellow", "rotate": "green"}[ac.id], down)
		}
		return
	}
	if fromPad && s != nil && s.IsMobiGo() {
		// A MobiGo on a controller: the pad and stick are its arrows, B its
		// Exit key (back), Start its OK key and Y Help. A stays a touch at
		// the pointer (the right stick moves it).
		if name, ok := mgPad[ac.id]; ok {
			if playing || !down {
				a.testKeySent("MobiGo key", name, down)
				s.MobiGoKey(name, down)
			}
			return
		}
	}
	dirs := map[string]int{"up": 0, "right": 1, "down": 2, "left": 3}
	if i, ok := dirs[ac.id]; ok {
		if playing || !down {
			if s != nil {
				// Directions follow the picture: "up" is whichever pad
				// direction points up on screen in the current rotation.
				btns := []emu.Button{emu.BtnUp, emu.BtnRight, emu.BtnDown, emu.BtnLeft}
				s.Button(btns[(i+4-a.viewRot())&3], down)
			}
		}
		return
	}
	switch ac.id {
	case "btn_a", "btn_b", "btn_l", "btn_r", "btn_hint", "btn_pause":
		if s != nil && s.IsTelestory() && (playing || !down) {
			s.TelestoryButton(map[string]string{"btn_a": "red", "btn_b": "blue", "btn_l": "prev", "btn_r": "next", "btn_hint": "read", "btn_pause": "menu"}[ac.id], down)
			return
		}
		if s != nil && s.IsVSmileBaby() && (playing || !down) {
			s.VSmileButton(map[string]string{"btn_a": "ball", "btn_b": "exit", "btn_l": "cloud", "btn_r": "red", "btn_hint": "yellow", "btn_pause": "exit"}[ac.id], down)
			return
		}
		if s != nil && s.IsVSmile() && (playing || !down) {
			s.VSmileButton(map[string]string{"btn_a": "ok", "btn_b": "quit", "btn_l": "help", "btn_r": "abc", "btn_hint": "help", "btn_pause": "abc"}[ac.id], down)
			return
		}
		if s != nil && s.IsVFlash() && (playing || !down) {
			s.VFlashButton(map[string]string{"btn_a": "enter", "btn_b": "exit", "btn_l": "lr", "btn_r": "lr", "btn_hint": "help", "btn_pause": "exit"}[ac.id], down)
			return
		}
		if s != nil && s.IsPlugNPlay() && (playing || !down) {
			s.PlugNPlayButton(map[string]string{"btn_a": "a", "btn_b": "b", "btn_l": "c", "btn_r": "c", "btn_pause": "menu"}[ac.id], down)
			return
		}
		if s != nil && s.IsPixterMulti() && (playing || !down) {
			s.PixterButton(map[string]string{"btn_a": "a", "btn_b": "b"}[ac.id], down)
			return
		}
		if s != nil && s.IsDidj() && (playing || !down) {
			s.DidjButton(map[string]string{"btn_a": "A", "btn_b": "B", "btn_l": "L", "btn_r": "R", "btn_hint": "Hint", "btn_pause": "Pause"}[ac.id], down)
			return
		}
		if s != nil && (playing || !down) {
			// a Leapster Explorer game on the LeapPad2: the buttons it
			// draws beside the game
			s.ExplorerButton(map[string]string{"btn_a": "A", "btn_b": "B", "btn_l": "L", "btn_r": "R", "btn_hint": "Hint", "btn_pause": "Pause"}[ac.id], down)
		}
		return
	case "btn_back":
		if s != nil && (playing || !down) {
			s.ExplorerButton("Back", down)
		}
		return
	case "home", "volup", "voldown":
		if s != nil && s.IsDidj() && fromPad && ac.id != "home" {
			return // on the Didj the bumpers are its shoulder buttons
		}
		if _, _, _, _, ex := explorerOn(s); ex && fromPad && ac.id != "home" && down {
			return // and in an Explorer game on the LeapPad2, its L and R
		}
		if s != nil && (playing || !down) {
			s.Button(map[string]emu.Button{"home": emu.BtnHome, "volup": emu.BtnVolUp, "voldown": emu.BtnVolDown}[ac.id], down)
		}
		return
	case "shake":
		if down && playing {
			s.Shake()
		}
		return
	case "tiltleft", "tiltright", "tiltup", "tiltdown":
		i := map[string]int{"tiltup": 0, "tiltright": 1, "tiltdown": 2, "tiltleft": 3}[ac.id]
		a.tiltKeys[i] = down && playing
		a.applyTilt()
		return
	case "tiltmod":
		a.tiltMod = down
		if !down {
			a.tiltStick = [2]float64{}
		}
		a.applyTilt()
		return
	case "touch":
		if _, _, _, _, ex := explorerOn(s); ex && fromPad && down {
			return // the controller's A is the Explorer game's A button (btn_a)
		}
		if s != nil && (playing || !down) {
			a.padTouch(down)
		}
		return
	case "fast":
		if s != nil {
			s.SetTurbo(down || a.Set.Turbo)
		}
		return
	case "rewind":
		if s == nil {
			return
		}
		if down {
			switch {
			case !s.CanRewind():
				a.toast("Rewind works on the ClickStart and the MobiGos")
				return
			case a.Set.NoRewind:
				a.toast("Rewind is switched off (Save states page)")
				return
			}
			if left, _ := s.RewindLeft(); left < 1 {
				a.toast("Nothing to rewind yet")
			} else {
				a.toast("Rewinding…")
			}
		}
		s.SetRewind(down)
		return
	}
	if !down {
		return
	}
	if fromPad {
		a.queue = append(a.queue, ac.id) // padMu is held by the caller
		return
	}
	a.runEmuAction(ac.id)
}

func (a *App) runEmuAction(id string) {
	switch id {
	case "quicksave":
		a.SaveSlot(0)
	case "quickload":
		a.LoadSlot(0)
	case "pause":
		if a.Sess != nil {
			a.Sess.SetPaused(!a.Sess.Paused())
		}
	case "slow":
		if a.Sess != nil {
			n := map[int]int{1: 2, 2: 4, 4: 1}[a.Sess.Slow()]
			a.Sess.SetSlow(n)
			a.toast(map[int]string{1: "Normal speed", 2: "Slow motion: half speed", 4: "Slow motion: quarter speed"}[n])
		}
	case "framestep":
		if a.Sess != nil {
			was := a.Sess.Paused()
			a.Sess.StepFrame()
			if !was {
				a.toast("Paused. " + keyName(a.keyFor("framestep")) + " again moves one frame; " + keyName(a.keyFor("pause")) + " carries on.")
			}
		}
	case "rotate":
		a.rotate()
	case "fullscreen":
		a.toggleFS()
	case "screenshot":
		a.Screenshot()
	case "controls":
		a.showControls()
	case "restart":
		a.restartGame()
	}
}

// restartGame starts the running game again from the beginning (the
// console is switched off and on with the same cartridge). The moment it
// was in is not kept for "Continue".
func (a *App) restartGame() {
	if a.Sess == nil {
		a.toast("Nothing is running to restart")
		return
	}
	if a.saving {
		a.toast("Still busy with the last save or load")
		return
	}
	sysID, cart, title := a.runSys, a.runCart, a.playTitle
	a.endSessionFor(sysID) // same console next: no "Continue" moment is saved
	a.Launch(sysID, cart, title)
	if a.Sess != nil {
		a.toast("Restarted")
	}
}

// applyTilt sends the lean asked for by the tilt keys or the controller's
// stick to the tablet. Directions are as seen on screen, so they are turned
// back by the picture's rotation first.
func (a *App) applyTilt() {
	s := a.Sess
	if s == nil {
		return
	}
	if s.IsMobiGo() {
		a.applyMobiGoTilt()
		return
	}
	dx, dy := a.tiltStick[0]+a.tiltPadV[0], a.tiltStick[1]+a.tiltPadV[1] // right, toward the viewer
	if a.tiltKeys[1] {
		dx += 1
	}
	if a.tiltKeys[3] {
		dx -= 1
	}
	if a.tiltKeys[2] {
		dy += 1
	}
	if a.tiltKeys[0] {
		dy -= 1
	}
	if l := math.Hypot(dx, dy); l > 1 { // the same strength in every direction
		dx, dy = dx/l, dy/l
	}
	switch a.viewRot() {
	case 1:
		dx, dy = dy, -dx
	case 2:
		dx, dy = -dx, -dy
	case 3:
		dx, dy = -dy, dx
	}
	if a.Set.TiltFlipX {
		dx = -dx
	}
	if a.Set.TiltFlipY {
		dy = -dy
	}
	if q := [2]int{int(math.Round(dx * 4)), int(math.Round(dy * 4))}; q != a.tiltLogged {
		a.tiltLogged = q
		a.testSent("Tilt %+.2f right, %+.2f toward you", dx, dy)
	}
	s.SetTilt(dx, dy)
}

// Tick runs on the window thread several times a second: it carries out
// actions queued by the controller thread.
func (a *App) Tick() {
	a.padMu.Lock()
	q := a.queue
	a.queue = nil
	r := a.saveDone
	a.saveDone = nil
	a.padMu.Unlock()
	if a.Sess != nil && time.Since(a.playSince) > time.Minute {
		a.notePlay()
	}
	if a.Sess != nil {
		// A failed save of the console's storage is said once, when it
		// starts failing; a later successful save clears it.
		if a.Sess.PoweredOff() {
			if c := a.Sess.Crash(); c != "" && c != a.crashShown {
				a.crashShown = c
				if len(c) > 2000 {
					c = c[:2000]
				}
				a.logProblem("running the console (internal error)", c)
			}
		}
		if p := a.Sess.StorageProblem(); p != a.storeProblem {
			a.storeProblem = p
			if p != "" {
				a.fail("saving the console's storage", "Progress could not be saved to the Storage folder ("+p+"). Check that the disk has room and the folder can be written to.")
			}
		}
	}
	if r != nil {
		a.saving = false
		switch {
		case r.slot < 0 && r.err != nil:
			a.fail("continuing a game", "Could not continue where you left off ("+r.err.Error()+"). The game has been started from the beginning.")
		case r.slot < 0:
			a.toast("Continued where you left off")
		case r.load && r.err != nil:
			a.fail("loading a save state", "Could not load: "+r.err.Error())
		case r.load:
			if a.Set.Cart != r.cart {
				a.Set.Cart = r.cart
				a.save()
			}
			a.toast(slotName(r.slot) + " loaded")
		case r.err != nil:
			a.fail("saving a state", slotName(r.slot)+" could not be saved: "+r.err.Error())
		default:
			a.toast(slotName(r.slot) + " saved")
		}
	}
	for _, id := range q {
		if strings.HasPrefix(id, "nav:") {
			a.navigate(id[4:])
			continue
		}
		a.runEmuAction(id)
	}
}

// ---- controller ----

// PadInput is one reading of a controller.
type PadInput struct {
	Connected      bool
	Buttons        uint16 // XInput button bits
	LT, RT         uint8
	LX, LY, RX, RY int16 // sticks; up is positive Y
}

// Vibration is how hard the first controller's motors should run (0 to
// 65535, left and right): a Nintendo 64 game's Rumble Pak while it plays.
func (a *App) Vibration() (left, right uint16) {
	a.padMu.Lock()
	s, open := a.Sess, a.PlayOpen
	a.padMu.Unlock()
	if s != nil && open && s.IsN64() && s.N64Motor() {
		return 0xC000, 0xC000
	}
	return 0, 0
}

// PlayerPadState takes a reading of another controller, for player 2, 3 or
// 4 (player 1..3), called from the controller thread like PadState. Only
// the consoles with more than one controller port use it: the Nintendo 64
// (players 2 to 4), the Super Nintendo and the NES (player 2). Menus and
// shortcuts stay on the first controller.
func (a *App) PlayerPadState(player int, in PadInput) {
	if player < 1 || player > 3 {
		return
	}
	a.padMu.Lock()
	defer a.padMu.Unlock()
	s := a.Sess
	if s == nil {
		return
	}
	if !a.PlayOpen {
		// the controller stays plugged in, with nothing held
		in = PadInput{Connected: in.Connected}
	}
	switch {
	case s.IsN64():
		s.N64PlayerPad(player, in.Connected, n64PadButtons(in), stick80(in.LX), stick80(in.LY))
	case player == 1 && s.IsSNES():
		s.SNESPad2(snesPadButtons(in))
	case player == 1 && s.IsNES():
		s.NESPad2(nesPadButtons(in))
	case player == 1 && s.IsArcade():
		s.ArcadePad2(arcadePadButtons(in))
	}
}

// PadState takes a controller reading. It is called every few milliseconds
// from the controller thread.
func (a *App) PadState(in PadInput) {
	a.padMu.Lock()
	defer a.padMu.Unlock()
	now := time.Now()
	dt := now.Sub(a.padAt).Seconds()
	a.padAt = now
	if dt > 0.05 {
		dt = 0.05
	}
	a.padOn = in.Connected
	if !in.Connected {
		in = PadInput{}
	}
	a.test.pad = in
	var bits uint32 = uint32(in.Buttons)
	if in.LT > 60 {
		bits |= 1 << padLT
	}
	if in.RT > 60 {
		bits |= 1 << padRT
	}
	changed := bits ^ a.padBits
	if a.capPad != "" && changed&bits != 0 {
		for b := 0; b < padCount; b++ {
			if changed&bits&(1<<uint(b)) != 0 {
				a.setPad(a.capPad, b)
				a.capPad = ""
				a.padDirty = true
				break
			}
		}
		a.padBits = bits
		return
	}
	if s := a.Sess; s != nil && s.IsArcade() {
		// the controller is the cabinet's: it plays the game directly
		if a.PlayOpen {
			s.ArcadePad(in.Connected, arcadePadButtons(in))
			s.ArcadeStick(in.LX, in.LY)
		} else {
			s.ArcadePad(false, 0)
		}
		a.padBits = bits &^ (1<<padLT | 1<<padRT)
		if in.Buttons&0x0020 == 0 { // Back still opens the menu
			return
		}
	}
	if s := a.Sess; s != nil && s.IsNES() {
		// the controller is the NES's: it plays the game directly
		if a.PlayOpen {
			s.NESPad(in.Connected, nesPadButtons(in))
		} else {
			s.NESPad(false, 0)
		}
		a.padBits = bits &^ (1<<padLT | 1<<padRT)
		if in.Buttons&0x0020 == 0 { // Back still opens the menu
			return
		}
	}
	if s := a.Sess; s != nil && s.IsGBC() {
		// the controller is the Game Boy Color's: it plays the game directly
		if a.PlayOpen {
			s.GBCPad(in.Connected, gbcPadButtons(in))
		} else {
			s.GBCPad(false, 0)
		}
		a.padBits = bits &^ (1<<padLT | 1<<padRT)
		if in.Buttons&0x0020 == 0 { // Back still opens the menu
			return
		}
	}
	if s := a.Sess; s != nil && s.IsGBA() {
		// the controller is the Game Boy Advance's: it plays the game directly
		if a.PlayOpen {
			s.GBAPad(in.Connected, gbaPadButtons(in))
		} else {
			s.GBAPad(false, 0)
		}
		a.padBits = bits &^ (1<<padLT | 1<<padRT)
		if in.Buttons&0x0020 == 0 { // Back still opens the menu
			return
		}
	}
	if s := a.Sess; s != nil && s.IsSNES() {
		// the controller is the Super Nintendo's: it plays the game directly
		if a.PlayOpen {
			s.SNESPad(in.Connected, snesPadButtons(in))
		} else {
			s.SNESPad(false, 0)
		}
		a.padBits = bits &^ (1<<padLT | 1<<padRT)
		if in.Buttons&0x0020 == 0 { // Back still opens the menu
			return
		}
	}
	if s := a.Sess; s != nil && s.IsN64() {
		// the controller is the N64's: it plays the game directly
		if a.PlayOpen {
			s.N64Pad(in.Connected, n64PadButtons(in), stick80(in.LX), stick80(in.LY))
		} else {
			s.N64Pad(false, 0, 0, 0)
		}
		a.padBits = bits &^ (1<<padLT | 1<<padRT)
		if in.Buttons&0x0020 == 0 { // Back still opens the menu
			return
		}
	}
	if s := a.Sess; s != nil && s.IsLeapster() {
		// the controller is the Leapster's buttons
		if a.PlayOpen {
			s.LeapsterPad(lstPadButtons(in))
		} else {
			s.LeapsterPad(0)
		}
		a.padBits = bits &^ (1<<padLT | 1<<padRT)
		if in.Buttons&0x0020 == 0 { // Back still opens the menu
			return
		}
	}
	if s := a.Sess; s != nil && s.IsSmartCycle() {
		// a racing game's controls: the right trigger pedals, the left
		// pedals backwards, both as far as they are pressed, and the left
		// stick turns the handlebar as far as it leans (the triggers'
		// own actions, fast-forward and tilt, are not for the bike)
		if a.PlayOpen {
			s.SmartCycleAnalog(float64(in.RT)/255, float64(in.LT)/255, float64(in.LX)/32768)
		} else {
			s.SmartCycleAnalog(0, 0, 0)
		}
		bits &^= 1<<padLT | 1<<padRT
	}
	if a.Sess == nil && a.capPad == "" {
		a.padNav(in, now) // nothing running: the controller chooses a game
	} else {
		a.navBits = 0
	}
	// The left stick doubles as the direction pad.
	const dead = 12000
	stick := [4]bool{in.LY > dead, in.LX > dead, in.LY < -dead, in.LX < -dead} // up right down left
	if a.tiltMod {
		// With the tilt button held the left stick leans the tablet instead.
		stick = [4]bool{}
		lx, ly := float64(in.LX)/32768, -float64(in.LY)/32768
		if lx > -0.15 && lx < 0.15 {
			lx = 0
		}
		if ly > -0.15 && ly < 0.15 {
			ly = 0
		}
		if t := [2]float64{lx, ly}; t != a.tiltStick {
			a.tiltStick = t
			a.applyTilt()
		}
	}
	smartCycle := a.Sess != nil && a.Sess.IsSmartCycle() // the stick steers it (SmartCycleAnalog)
	for _, ac := range actions {
		b := a.padFor(ac.id)
		down := b >= 0 && bits&(1<<uint(b)) != 0
		was := b >= 0 && a.padBits&(1<<uint(b)) != 0
		if i, ok := map[string]int{"up": 0, "right": 1, "down": 2, "left": 3}[ac.id]; ok && !smartCycle {
			down = down || stick[i]
			was = was || a.padStick[i]
		}
		if down != was && (a.Sess != nil || !down || ac.id == "controls") {
			a.doAction(ac, down, true)
		}
	}
	a.padBits, a.padStick = bits, stick
	// The right stick moves a pointer over the tablet's screen.
	rx, ry := float64(in.RX), float64(in.RY)
	if rx > -8000 && rx < 8000 {
		rx = 0
	}
	if ry > -8000 && ry < 8000 {
		ry = 0
	}
	if (rx != 0 || ry != 0) && a.Sess != nil {
		const speed = 260.0 // screen pixels per second at full tilt
		dx, dy := rx/32768*speed*dt, -ry/32768*speed*dt
		switch a.viewRot() {
		case 1:
			dx, dy = dy, -dx
		case 2:
			dx, dy = -dx, -dy
		case 3:
			dx, dy = -dy, dx
		}
		w, h := a.Sess.NativeSize()
		a.ptrX, a.ptrY = clampF(a.ptrX+dx, 0, float64(w-1)), clampF(a.ptrY+dy, 0, float64(h-1))
		a.ptrSeen = now
		if a.ptrDown {
			a.Sess.Touch(int(a.ptrX), int(a.ptrY), true)
		}
	}
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// padTouch presses or lifts the pointer (padMu held).
func (a *App) padTouch(down bool) {
	a.ptrDown = down
	a.ptrSeen = time.Now()
	if a.Sess != nil {
		a.Sess.Touch(int(a.ptrX), int(a.ptrY), down)
	}
}

// pointer reports where the controller's pointer is, in tablet screen
// pixels, and whether it should be drawn.
func (a *App) pointer() (x, y int, show, down bool) {
	a.padMu.Lock()
	defer a.padMu.Unlock()
	return int(a.ptrX), int(a.ptrY), a.padOn && time.Since(a.ptrSeen) < 4*time.Second, a.ptrDown
}

// drawPointer marks where the controller's pointer is on the tablet picture.
func (a *App) drawPointer(c *Canvas) {
	px, py, show, down := a.pointer()
	if !show || a.scr.w == 0 || a.Sess == nil {
		return
	}
	var rx, ry int
	// The pointer is in tablet pixels; the picture may be an HD frame.
	nw, nh := a.Sess.NativeSize()
	if a.scr.cw > 0 { // only part of the panel is shown
		px, py = (px-a.scr.cx)*a.scr.sw/a.scr.cw, (py-a.scr.cy)*a.scr.sh/a.scr.ch
		if px < 0 || py < 0 || px >= a.scr.sw || py >= a.scr.sh {
			return
		}
	} else {
		px, py = px*a.scr.sw/nw, py*a.scr.sh/nh
	}
	rw, rh := a.scr.sw, a.scr.sh
	switch a.scr.rot {
	case 0:
		rx, ry = px, py
	case 1:
		rx, ry, rw, rh = a.scr.sh-1-py, px, rh, rw
	case 2:
		rx, ry = a.scr.sw-1-px, a.scr.sh-1-py
	default:
		rx, ry, rw, rh = py, a.scr.sw-1-px, rh, rw
	}
	x := a.scr.x + (rx*a.scr.w+a.scr.w/2)/rw
	y := a.scr.y + (ry*a.scr.h+a.scr.h/2)/rh
	r := a.px(11)
	c.RoundRect(x-r, y-r, 2*r, 2*r, r, 0xFFFFFF)
	in := r - a.px(3)
	col := Color(cLeaf)
	if down {
		col = cSun
	}
	c.RoundRect(x-in, y-in, 2*in, 2*in, in, col)
}

// ---- Controls page ----

// fitText cuts s short with "…" so it is at most w pixels wide in f.
func fitText(f *Font, s string, w int) string {
	if f.Width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && f.Width(string(r)+"…") > w {
		r = r[:len(r)-1]
	}
	for len(r) > 0 && r[len(r)-1] == ' ' {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func (a *App) drawControls(c *Canvas, x, y, w int) {
	a.padMu.Lock()
	padOn, capPad := a.padOn, a.capPad
	if a.padDirty {
		a.padDirty = false
		defer a.save()
	}
	a.padMu.Unlock()
	sub := "Click a key or controller button to change it, then press the new one (Esc keeps the old one, Delete clears a key). The mouse touches the screen; on a controller the left stick is also the direction pad and the right stick moves a pointer."
	y -= a.px(8)
	y = a.heading(c, x, y, w, "Controls", sub)
	// Two columns: the tablet's and the handhelds' controls on the left, the
	// emulator's on the right with the notes on each console's keys below.
	w = min(w, a.px(940))
	y += a.ownBanner(c, x, y, w, "keys and controller buttons")
	x0, yTop := x, y
	gap := a.px(28)
	colW := (w - gap) / 2
	single := colW < a.px(420) // a narrow window: one column, the notes last
	if single {
		colW = min(w, a.px(560))
	}
	cw := min(a.px(128), (colW-a.px(16))/3) // label, keyboard and controller share the column
	rh := a.px(27)
	padState := "No controller"
	if padOn {
		padState = "Controller on"
	}
	var colK, colP int
	place := func(cx int) { x, colK, colP = cx, cx+colW-2*cw-a.px(6), cx+colW-cw }
	place(x0)
	yLeft := y
	group := ""
	for _, ac := range actions {
		if ac.group != group {
			if ac.group == "Emulator" && !single { // the right column
				yLeft = y
				place(x0 + colW + gap)
				y = yTop
			} else if group != "" {
				y += a.px(14)
			}
			group = ac.group
			// a long heading takes a second line rather than being cut short
			lines := wrapTitle(a.F.Strong, group, colK-x-a.px(8), 3)
			for i, l := range lines {
				c.Text(a.F.Strong, x, y+i*a.px(22), l, cInk)
			}
			c.Text(a.F.Small, colK+a.px(10), y+a.px(3), "Keyboard", cMuted)
			lbl := "Controller"
			if group == "Tablet" {
				lbl = padState
			}
			c.Text(a.F.Small, colP+a.px(10), y+a.px(3), fitText(a.F.Small, lbl, cw-a.px(10)), cMuted)
			y += a.px(26) + (len(lines)-1)*a.px(22)
		}
		// the action's name: smaller type, then cut short, when it is too long
		room := colK - x - a.px(12)
		f := a.F.Body
		if f.Width(ac.label) > room {
			f = a.F.Small
		}
		c.Text(f, x+a.px(4), y+(rh-f.Height())/2, fitText(f, ac.label, room), cInk)
		id := ac.id
		cell := func(cx int, text string, active bool, fn func()) {
			line, bg, fg := cLine, cCard, cInk
			if active {
				line, bg, text = cLeaf, Color(cPick), "Press one…"
			} else if text == "Not set" {
				fg = cMuted
			}
			c.Outline(cx, y+a.px(2), cw, rh-a.px(4), a.px(6), 1, line, bg)
			c.Text(a.F.Small, cx+a.px(10), y+(rh-a.F.Small.Height())/2, fitText(a.F.Small, text, cw-a.px(16)), fg)
			a.hits = append(a.hits, hit{cx, y, cw, rh, fn})
		}
		if ac.id != "touch" && ac.id != "tiltmod" {
			cell(colK, keyName(a.keyFor(id)), a.capKey == id, func() {
				a.padMu.Lock()
				a.capPad = ""
				a.padMu.Unlock()
				if a.capKey == id {
					a.capKey = ""
				} else {
					a.capKey = id
				}
			})
		} else {
			c.Text(a.F.Small, colK+a.px(10), y+(rh-a.F.Small.Height())/2, fitText(a.F.Small, map[string]string{"touch": "Mouse click", "tiltmod": "Controller only"}[ac.id], cw-a.px(10)), cMuted)
		}
		cell(colP, padName(a.padFor(id)), capPad == id, func() {
			a.capKey = ""
			a.padMu.Lock()
			if a.capPad == id {
				a.capPad = ""
			} else {
				a.capPad = id
			}
			a.padMu.Unlock()
		})
		y += rh
	}
	yEnd := yLeft
	if single {
		yEnd = y
	}
	// the right column ends sooner: the notes on each console's keys go there
	ny := y + a.px(14)
	for _, note := range []string{
		"Esc always leaves full screen. Ctrl+R also restarts the game. Tablet keys act while the game window is open.",
		"Slow motion steps through half speed, quarter speed and normal. Step one frame pauses the game, then moves it on one frame each time.",
		"ClickStart: your mouse is its mouse and your keyboard its keyboard (letters, digits, . ? space, Enter, backspace, arrows, Caps Lock = Aa, End = Hint, Pause). F2, F3, F4 and Insert are its four picture keys.",
		"MobiGo: click or drag on the screen to touch it; letters, Space, Enter and Backspace type; arrows are its direction pad, Ctrl is OK, Esc, F3 or * is Exit (back to the game's menu; F3 also in full screen, where Esc leaves full screen), F2 is Help, [ and ] are its arrow keys, / is ?. The tilt keys above (W, A, S, D unless changed), Home, End, Page Up and Page Down tilt it; the tilt keys do not type. On a game controller the pad or left stick is its arrows, B is Exit (back), Start is OK, Y is Help and A touches at the pointer (moved with the right stick).",
		"V.Reader: click or drag to touch; letters, digits, Space and Backspace type; Enter is OK, the arrows are its arrows, Esc or * is Exit (back to the game's menu), F2 Help, = and - volume, F3 brightness, F4 music, Insert Backpack, Home Game; hold End for power.",
		"Didj and Leapster Explorer: the arrows are the direction pad, Z and X are A and B, Q and E the shoulder buttons, P Pause, H Hint, Home the Home button, Page Up and Page Down volume. A Leapster Explorer game on the LeapPad2 takes the same A, B, shoulder, Pause and Hint keys, and Backspace for its Back arrow (they press the buttons the tablet draws beside the game), and full screen shows the game alone.",
		"InnoTab 2: click or drag to touch; Esc or Home is its Home button, F1 Help, = and - volume, F3 and F4 brightness, F5 the camera's shutter, End power. Its menus are drawn for holding it upright: Rotate (F9) turns the picture.",
		"iXL: click or drag to touch; Home is its Home button, Page Up and Page Down its volume. The picture turns by itself for games, stories and menus; Rotate (F9) turns it further.",
		"LeapPad: click the page pictures to touch them with the pen; Left and Right (or Page Up and Page Down) turn the pictures, G touches GO for the page shown, End is the power button.",
		"V.Smile and V.Smile Motion: the arrows are the joystick, Enter or Space OK, Z X C V the red, yellow, green and blue buttons, H Help, Esc or Backspace Quit, A ABC. On a controller: A OK, B Quit, X Y and the bumpers red, yellow, green, blue, left trigger Help, Start ABC.",
		"V.Flash: the arrows are the joystick, Enter or Space Enter, Z X C V the red, yellow, green and blue buttons, H Help, Esc or Backspace Exit, A the L/R button. On a controller: A Enter, B Exit, X Y and the bumpers red, yellow, green, blue. There is no sound yet.",
		"V.Smile Baby: Z X C V B are the yellow, blue, orange, green and red keys, N the cloud, Space or Enter the ball, Esc Exit, 1 2 3 the mode switch.",
		"Telestory: Left and Right turn the page, Z X C V are the red, blue, yellow and green buttons, R Read To Me, Enter or Esc Menu. On a controller: A B X Y red, blue, yellow, green; the bumpers turn the page. On the headphones screen, red (TV) shows the pictures; green (No TV) is the toy's listen-only mode, with a blank screen: Ctrl+R (or Restart rather than Continue) brings the choice back.",
		"Smart Cycle: the keyboard is the bike. Up pedals (hold Shift as well to pedal hard), Down pedals backwards, Left and Right turn the handlebar. W A S D are the joystick and Enter or Space its button (Select in the menus); Backspace is Back; Z and X are the left and right handlebar buttons, and the mouse touches the screen. Where a menu waits on a picture of the bike, press Z (or pedal). On a controller, as in a racing game: the right trigger pedals (the further it is pressed, the faster), the left trigger pedals backwards, and the left stick steers as far as it leans; the direction pad is the joystick (for menus) and A its button; the bumpers are the handlebar buttons and Start is Back. B, Y and X pedal too (normal, hard, backwards).",
		"Plug & Play: the arrows are the joystick, Space A, Backspace B, C the C button, Enter or Esc Menu; the blaster games aim with the mouse.",
		"SmarTV Adventures: the arrows move, Space or Z is OK, Enter or Esc pauses, X (or Backspace), C and D the other buttons. On a controller: A OK, B and the bumpers the others, Start pause.",
		"Pixter, Pixter Color and Pixter Multimedia: click or drag to touch with the stylus; the dark strip under the Pixter and Pixter Color screens is the row of printed buttons. The Multimedia's pad is the arrows, A is Space or Z and B Backspace or X (A and B on a controller).",
		"Beena: 1 to 6 open the book at that page and 0 closes it, Page Up and Page Down turn it; the arrows and Space are the left pad and its button, I J K L and Enter the right pad; B moves the pen between the TV and the book; T English, S subtitles; End resets.",
	} {
		ny = a.wrap(c, a.F.Small, x, ny, colW, note, cMuted) + a.px(6)
	}
	if single {
		yEnd = ny // after the notes
	}
	x, y = x0, yEnd+a.px(18)
	bw := a.button(c, x, y, 0, "Restore defaults", false, func() {
		a.padMu.Lock()
		a.Set.Keys, a.Set.Pad, a.capPad = nil, nil, ""
		a.padMu.Unlock()
		a.capKey = ""
		a.save()
		a.toast("Controls are back to their defaults")
	})
	_ = bw
}

// ---- save states ----

const stateSlots = 12 // the quick save and eleven numbered slots, shown six to a page

func (a *App) statePath(slot int) string {
	name := "quick.state"
	if slot > 0 {
		name = fmt.Sprintf("slot%d.state", slot)
	}
	folder := "LeapPad2"
	if a.Sess != nil && a.Sess.Upright() {
		if sys, ok := emu.SystemByID(a.runSys); ok {
			folder = sys.Folder // each console keeps its own slots
		}
	}
	return filepath.Join(a.Dir, "Storage", folder, "States", name)
}

func slotName(slot int) string {
	if slot == 0 {
		return "Quick save"
	}
	return fmt.Sprintf("Slot %d", slot)
}

// SaveSlot saves the tablet's state into a slot.
func (a *App) SaveSlot(slot int) {
	if a.Sess == nil {
		a.toast("Turn on a console or game first")
		return
	}
	if a.saving {
		a.toast("Still busy with the last save or load")
		return
	}
	ok := a.Sess.SaveState(a.statePath(slot), Version, func(err error) {
		a.padMu.Lock()
		a.saveDone = &saveResult{slot: slot, err: err}
		a.padMu.Unlock()
	})
	if !ok && a.Sess.IsIOS() {
		a.toast("Save states are not available for iOS apps yet")
		return
	}
	if !ok && a.Sess.IsSmartCycle() {
		a.toast("Save states are not available for Smart Cycle games yet (the games save their own progress)")
		return
	}
	if !ok && a.Sess.IsLeapFrogApp() {
		a.toast("Save states are not available for LeapFrog apps yet (the apps save their own progress)")
		return
	}
	if !ok {
		a.toast("The tablet cannot be saved while it is being set up")
		return
	}
	a.saving = true
	a.toast(slotName(slot) + ": saving…")
}

// LoadSlot restores the tablet from a slot.
func (a *App) LoadSlot(slot int) {
	if a.Sess == nil {
		a.toast("Turn on a console or game first")
		return
	}
	if _, err := os.Stat(a.statePath(slot)); err != nil {
		a.toast(slotName(slot) + " is empty")
		return
	}
	if a.saving {
		a.toast("Still busy with the last save or load")
		return
	}
	a.saving = true
	a.toast(slotName(slot) + ": loading…")
	sess, path, dir := a.Sess, a.statePath(slot), a.cartDir()
	go func() {
		// Reading a state takes a few seconds; keep the window responsive.
		cart, err := sess.LoadState(path, Version, dir)
		a.padMu.Lock()
		a.saveDone = &saveResult{slot: slot, err: err, load: true, cart: cart}
		a.padMu.Unlock()
	}()
}

type saveResult struct {
	slot int
	err  error
	load bool
	cart string
}

type slotInfo struct {
	mod   time.Time
	info  *emu.StateInfo
	thumb []byte // as stored
}

func (a *App) slot(i int) *slotInfo {
	fi, err := os.Stat(a.statePath(i))
	if err != nil {
		a.slots[i] = nil
		return nil
	}
	if s := a.slots[i]; s != nil && s.mod.Equal(fi.ModTime()) {
		return s
	}
	info, err := emu.ReadStateInfo(a.statePath(i))
	if err != nil {
		a.slots[i] = &slotInfo{mod: fi.ModTime()}
		return a.slots[i]
	}
	a.slots[i] = &slotInfo{mod: fi.ModTime(), info: info, thumb: info.Thumb}
	return a.slots[i]
}

func (a *App) drawStates(c *Canvas, x, y, w int) {
	ytitle := y
	sub := "Freeze the console exactly as it is and come back to that moment later. Each console has its own slots: turn one on to use them."
	if a.Sess != nil {
		name := "LeapPad2"
		if sys, ok := emu.SystemByID(a.runSys); ok {
			name = sys.Name
		}
		sub = "Freeze the console exactly as it is and come back to that moment later. These are the " + name + "'s slots; each console has its own."
	}
	y = a.heading(c, x, y, w, "Save states", sub)
	w = min(w, a.px(820))
	gap := a.px(16)
	cwid := (w - 2*gap) / 3
	tw, th := cwid-a.px(24), (cwid-a.px(24))*272/480
	chgt := th + a.px(104)
	// which six: a switch at the right of the title
	{
		labels := []string{"Quick save and 1 to 5", "Slots 6 to 11"}
		bx := x + w
		for k := len(labels) - 1; k >= 0; k-- {
			bw := a.F.Small.Width(labels[k]) + a.px(28)
			bx -= bw
			k := k
			col, ink := Color(cCard), Color(cMuted)
			if a.slotPage == k {
				col, ink = cLeaf, cInk
			}
			c.Outline(bx, ytitle+a.px(4), bw, a.px(30), a.px(15), 1, cLine, col)
			c.Text(a.F.Small, bx+a.px(14), ytitle+a.px(4)+(a.px(30)-a.F.Small.Height())/2, labels[k], ink)
			a.hits = append(a.hits, hit{bx, ytitle + a.px(4), bw, a.px(30), func() { a.slotPage = k }})
			bx -= a.px(8)
		}
	}
	for n := 0; n < 6; n++ {
		i := a.slotPage*6 + n
		cx, cy := x+(n%3)*(cwid+gap), y+(n/3)*(chgt+gap)
		c.Outline(cx, cy, cwid, chgt, a.px(12), 1, cLine, cCard)
		tx, ty := cx+a.px(12), cy+a.px(12)
		c.Fill(tx, ty, tw, th, cDeep)
		var s *slotInfo
		line := "Turn on a console to use"
		if a.Sess != nil {
			s, line = a.slot(i), "Empty"
		}
		if s != nil && s.info != nil {
			if len(s.thumb) == s.info.ThumbW*s.info.ThumbH*4 && s.info.ThumbW > 0 {
				// Shown the way the picture is currently turned, fitted into the frame.
				pix, pw, ph := turnRGBA(s.thumb, s.info.ThumbW, s.info.ThumbH, a.viewRot())
				dw, dh := tw, tw*ph/pw
				if dh > th {
					dw, dh = th*pw/ph, th
				}
				c.BlitRGBA(pix, pw, ph, tx+(tw-dw)/2, ty+(th-dh)/2, dw, dh, true)
			}
			line = s.info.Saved.Format("2 Jan 15:04")
			if s.info.Version != Version {
				line += "  (from version " + s.info.Version + ", cannot be loaded)"
			} else if s.info.Cart != "" {
				name := s.info.Cart
				for a.F.Small.Width(line+", "+name) > tw && len(name) > 6 {
					name = name[:len(name)-2]
				}
				if name != s.info.Cart {
					name += "…"
				}
				line += ", " + name
			}
		} else if s != nil {
			line = "Unreadable file"
		}
		title := slotName(i)
		if i == 0 {
			title += "   (" + keyName(a.keyFor("quicksave")) + " / " + keyName(a.keyFor("quickload")) + ")"
		}
		c.Text(a.F.Strong, tx, ty+th+a.px(10), title, cInk)
		c.Text(a.F.Small, tx, ty+th+a.px(34), line, cMuted)
		slot := i
		bx := tx
		if a.Sess == nil {
			continue
		}
		bx += a.button(c, bx, ty+th+a.px(54), 0, "Save", false, func() { a.SaveSlot(slot) }) + a.px(8)
		if s != nil && s.info != nil && s.info.Version == Version {
			a.button(c, bx, ty+th+a.px(54), 0, "Load", true, func() { a.LoadSlot(slot) })
		}
	}
	ry := y + 2*(chgt+gap)
	ry += a.toggle(c, x, ry, w, "Rewind", "Hold "+keyName(a.keyFor("rewind"))+" to run a ClickStart or MobiGo game backwards, up to two minutes.", !a.Set.NoRewind, func() {
		a.Set.NoRewind = !a.Set.NoRewind
		a.save()
		if a.Sess != nil {
			a.Sess.SetRewindEnabled(!a.Set.NoRewind)
		}
	})
	_ = ry
}

// turnRGBA rotates a picture by quarter turns clockwise.
func turnRGBA(src []byte, w, h, rot int) ([]byte, int, int) {
	rot &= 3
	if rot == 0 {
		return src, w, h
	}
	nw, nh := w, h
	if rot&1 != 0 {
		nw, nh = h, w
	}
	dst := make([]byte, nw*nh*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch rot {
			case 1:
				dx, dy = h-1-y, x
			case 2:
				dx, dy = w-1-x, h-1-y
			default:
				dx, dy = y, w-1-x
			}
			copy(dst[(dy*nw+dx)*4:(dy*nw+dx)*4+4], src[(y*w+x)*4:(y*w+x)*4+4])
		}
	}
	return dst, nw, nh
}

// stateFolderName is the Storage sub-folder of the running console.
func (a *App) stateFolderName() string {
	if sys, ok := emu.SystemByID(a.runSys); ok {
		return sys.Folder
	}
	return "LeapPad2"
}

// innotabKey passes the PC keyboard to a running InnoTab 2's buttons:
// Esc or Home is its Home button, F1 Help, + and - the volume, F3 and F4
// the brightness, F5 the camera's shutter, End the power button.
// leappadKey turns the original LeapPad's book: Left/Page Up back, Right/
// Page Down on. G touches GO for the page shown; End is the power button.
func (a *App) leappadKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsLeapPad() || !a.PlayOpen {
		return false
	}
	switch vk {
	case 0x25, 0x21: // Left, Page Up
		if down {
			a.Sess.TurnPage(-1)
		}
	case 0x27, 0x22: // Right, Page Down
		if down {
			a.Sess.TurnPage(1)
		}
	case 0x23: // End
		if down {
			a.Sess.PadPower()
		}
	case 'G':
		if down {
			a.Sess.PadGo()
		}
	default:
		return false
	}
	return true
}

func (a *App) innotabKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsInnoTab() || !a.PlayOpen {
		return false
	}
	name := map[uint32]string{
		0x1B: "home", 0x24: "home", 0x70: "help", 0xBB: "volup", 0x6B: "volup", 0xBD: "voldown", 0x6D: "voldown",
		0x72: "brightdown", 0x73: "brightup", 0x74: "shutter", 0x23: "power",
	}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("InnoTab key", name, down)
	a.Sess.InnoTabButton(name, down)
	return true
}

// vreaderKey passes the PC keyboard to a running V.Reader: typing, OK,
// the arrows, Exit (Esc, or *), Help (F2), volume and its other buttons;
// End is power.
// Tab is left to Hopper's fast-forward.
func (a *App) vreaderKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsVReader() || !a.PlayOpen {
		return false
	}
	if vk == 0x23 { // End
		a.Sess.VReaderPower(down)
		return true
	}
	if vk == 0x10 || vk == 0xA0 || vk == 0xA1 { // Shift: for Shift+8, the * key
		a.vrShift = down
		return false
	}
	if vk == 0x6A || vk == '8' && (a.vrShift || !down && a.keyHeldAs[vk] == "exit") { // *: the Exit key, out of an activity to the game's menu
		if a.keyHeldAs == nil {
			a.keyHeldAs = map[uint32]string{}
		}
		if down {
			a.keyHeldAs[vk] = "exit"
		} else {
			delete(a.keyHeldAs, vk) // released as pressed, even if Shift went first
		}
		a.testKeySent("V.Reader key", "exit", down)
		a.Sess.VReaderKey("exit", down)
		return true
	}
	name := ""
	switch {
	case vk >= 'A' && vk <= 'Z':
		name = string(rune(vk - 'A' + 'a'))
	case vk >= '0' && vk <= '9':
		name = string(rune(vk))
	case vk >= 0x60 && vk <= 0x69: // number pad
		name = string(rune(vk - 0x60 + '0'))
	default:
		name = map[uint32]string{
			0x0D: "ok", 0x25: "left", 0x27: "right", 0x1B: "exit", 0x71: "help",
			0xBB: "volup", 0x6B: "volup", 0xBD: "voldown", 0x6D: "voldown",
			0x72: "brightness", 0x73: "music", 0x2D: "backpack", 0x24: "game",
			0x21: "previous", 0x22: "next", 0x08: "backspace", 0x2E: "delete",
			0x20: "space", 0xBE: "period", 0x14: "caps",
		}[vk]
	}
	if name == "" {
		return false
	}
	a.testKeySent("V.Reader key", name, down)
	a.Sess.VReaderKey(name, down)
	return true
}

// mobigoKey passes the PC keyboard to a running MobiGo: its keyboard,
// direction pad, OK/Exit/Help buttons and motion sensor.
func (a *App) mobigoKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsMobiGo() || !a.PlayOpen {
		return false
	}
	tilt := map[uint32]int{0x24: 0, 0x23: 1, 0x21: 2, 0x22: 3} // Home, End, Page Up, Page Down
	if d, ok := tilt[vk]; ok {
		a.mgTilt[d] = down
		a.applyMobiGoTilt()
		return true
	}
	// the Controls page's tilt keys tilt it too (by default W, A, S and D,
	// which then do not type: set other tilt keys there to type them)
	for i, id := range []string{"tiltup", "tiltright", "tiltdown", "tiltleft"} {
		if a.keyFor(id) == vk {
			a.tiltKeys[i] = down
			a.applyMobiGoTilt()
			return true
		}
	}
	if vk == 0x10 || vk == 0xA0 || vk == 0xA1 { // Shift: for Shift+8, the * key
		a.vrShift = down
		return false
	}
	var name string
	switch {
	case vk == 0x6A || vk == '8' && a.vrShift: // *: the Exit key, back to the game's menu (as on the V.Reader)
		name = "exit"
	case vk >= 'A' && vk <= 'Z':
		name = string(rune(vk - 'A' + 'a'))
	default:
		name = map[uint32]string{
			0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
			0x11: "ok", 0xa2: "ok", 0xa3: "ok", 0x1b: "exit", 0x72: "exit", 0x71: "help",
			0x20: "space", 0x0d: "enter", 0x08: "delete", 0x2e: "delete", 0x14: "caps",
			0xdb: "keyleft", 0xdd: "keyright", 0xbf: "question", 0x90: "num",
		}[vk]
	}
	// A key is released as what it was pressed as: Shift+8 is *, and Shift
	// is often let go before the 8.
	if a.keyHeldAs == nil {
		a.keyHeldAs = map[uint32]string{}
	}
	if down {
		if name != "" {
			a.keyHeldAs[vk] = name
		}
	} else if held, ok := a.keyHeldAs[vk]; ok {
		name = held
		delete(a.keyHeldAs, vk)
	}
	if name == "" {
		return false
	}
	a.testKeySent("MobiGo key", name, down)
	a.Sess.MobiGoKey(name, down)
	return true
}

// clickKey passes the PC keyboard to a running ClickStart, which has a real
// keyboard of its own: letters, digits, space and backspace. Other keys keep
// their Hopper meaning. The console is told about at most two held keys.
func (a *App) clickKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsClick() || !a.PlayOpen {
		return false
	}
	// The arrow pad is four bits of its own, not key codes.
	if bit := map[uint32]byte{0x25: emu.ClickLeft, 0x26: emu.ClickUp, 0x27: emu.ClickRight, 0x28: emu.ClickDown}[vk]; bit != 0 {
		if down {
			a.clickArrows |= bit
		} else {
			a.clickArrows &^= bit
		}
		a.testKeySent("ClickStart arrows", keyName(vk), down)
		a.Sess.ClickDpad(a.clickArrows)
		return true
	}
	var code byte
	switch {
	case vk >= 'A' && vk <= 'Z', vk >= '0' && vk <= '9', vk == ' ', vk == 8, vk == 0x0d:
		code = emu.ClickKeyFor(rune(vk))
	case vk >= 0x60 && vk <= 0x69: // number pad
		code = emu.ClickKeyFor(rune('0' + vk - 0x60))
	case vk == 0xbe: // .
		code = emu.ClickKeyPeriod
	case vk == 0xbf: // / and ?
		code = emu.ClickKeyQuestion
	case vk == 0x14: // Caps Lock: the Aa key
		code = emu.ClickKeyCaps
	case vk == 0x13: // Pause
		code = emu.ClickKeyPause
	case vk == 0x23: // End: Hint
		code = emu.ClickKeyHint
	case vk >= 0x71 && vk <= 0x74 && vk != 0x74: // F2, F3, F4 and Insert: the four picture keys
		code = emu.ClickKeyPicture1 + byte(vk-0x71)
	case vk == 0x2d:
		code = emu.ClickKeyPicture1 + 3
	}
	if code == 0 {
		return false
	}
	held := a.clickHeld[:0]
	for _, k := range a.clickHeld {
		if k != code {
			held = append(held, k)
		}
	}
	if down {
		held = append(held, code)
	}
	a.clickHeld = held
	var k1, k2 byte
	if n := len(held); n > 0 {
		k1 = held[n-1]
		if n > 1 {
			k2 = held[n-2]
		}
	}
	a.testKeySent("ClickStart key", keyName(vk), down)
	a.Sess.ClickKeys(k1, k2)
	return true
}

// beenaKey passes the PC keyboard to a running Beena: 1-6 open the book at
// that page and 0 (or the ` key) closes it, Page Up/Page Down turn back and
// on; the arrows and Space are the left pad and its red button; I J K L and
// Enter the right pad; B switches the pen between the TV and the book's
// page; T switches English translation on and off; S the spoken-line
// subtitles (off at first); F7 copies the spoken lines out for transcribing; F8 saves the picture
// for writing a translation pack; End resets.
func (a *App) beenaKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsBeena() || !a.PlayOpen {
		return false
	}
	switch {
	case vk >= '0' && vk <= '6':
		if down {
			a.Sess.BeenaPage(int(vk - '0'))
		}
		return true
	case vk >= 0x60 && vk <= 0x66: // number pad
		if down {
			a.Sess.BeenaPage(int(vk - 0x60))
		}
		return true
	case vk == 0xC0: // `
		if down {
			a.Sess.BeenaPage(0)
		}
		return true
	case vk == 0x21 || vk == 0x22: // Page Up, Page Down
		if down {
			d := 1
			if vk == 0x21 {
				d = -1
			}
			a.Sess.BeenaPage(a.Sess.BeenaPageNow() + d)
		}
		return true
	case vk == 0x23: // End
		if down {
			a.Sess.BeenaReset()
		}
		return true
	case vk == 'T':
		if down {
			switch on, have := a.Sess.BeenaEnglish(true); {
			case !have:
				a.toast("This cartridge has no English translation pack yet")
			case on:
				a.toast("English on")
			default:
				a.toast("English off: the game's own Japanese")
			}
		}
		return true
	case vk == 'S':
		if down {
			a.toggleBeenaSubs()
		}
		return true
	case vk == 0x76: // F7
		if down {
			if dir, n, err := a.Sess.BeenaExportVoices(); err != nil {
				a.toast("Could not copy the spoken lines: " + err.Error())
			} else {
				a.toast(fmt.Sprintf("Copied %d spoken lines to %s (see the README there)", n, filepath.Base(dir)))
			}
		}
		return true
	case vk == 0x77: // F8
		if down {
			if name, err := a.Sess.BeenaCapture(); err != nil {
				a.toast("Could not save the capture: " + err.Error())
			} else {
				a.toast("Saved " + filepath.Base(name) + " for the translation pack")
			}
		}
		return true
	case vk == 'B':
		if down {
			if a.Sess.BeenaBookPen(true) {
				a.toast("The pen now touches the book's open page (the picture stands for the page). B again for the TV")
			} else {
				a.toast("The pen now touches the TV picture")
			}
		}
		return true
	}
	left := map[uint32]string{0x26: "up", 0x28: "down", 0x25: "left", 0x27: "right", 0x20: "red"}
	right := map[uint32]string{'I': "up", 'K': "down", 'J': "left", 'L': "right", 0x0D: "red"}
	if n, ok := left[vk]; ok {
		a.Sess.BeenaPad(false, n, down)
		return true
	}
	if n, ok := right[vk]; ok {
		a.Sess.BeenaPad(true, n, down)
		return true
	}
	return false
}

// pxKey passes the PC keyboard to a Pixter Multimedia: the arrows are its
// pad, Space or Z its A button and Backspace or X its B button.
func (a *App) pxKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsPixterMulti() || !a.PlayOpen {
		return false
	}
	name := map[uint32]string{0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
		0x20: "a", 'Z': "a", 0x08: "b", 'X': "b"}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("Pixter", name, down)
	a.Sess.PixterButton(name, down)
	return true
}

// pnpKey passes the PC keyboard to a Plug & Play game's controller: the
// arrows are its joystick, Space its A button, Backspace B, C the C button
// and Enter, V or Esc its Menu (pause) button (Z and X reach A and B
// through the Controls page).
func (a *App) pnpKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsPlugNPlay() || !a.PlayOpen {
		return false
	}
	name := map[uint32]string{0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
		0x0d: "menu", 0x20: "a", 0x08: "b", 'C': "c", 'V': "menu", 0x1b: "menu", 'D': "d"}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("Plug & Play", name, down)
	a.Sess.PlugNPlayButton(name, down)
	return true
}

// vsKey passes the PC keyboard to a V.Smile joystick: the arrows are the
// stick, Enter or Space is OK, Z X C V the red, yellow, green and blue
// buttons, H Help, Esc or Backspace Quit and A the ABC button.
func (a *App) vsKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsVSmile() || !a.PlayOpen {
		return false
	}
	if a.Sess.IsVSmileBaby() {
		name := map[uint32]string{'Z': "yellow", 'X': "blue", 'C': "orange", 'V': "green", 'B': "red",
			'N': "cloud", 0x20: "ball", 0x0d: "ball", 0x1b: "exit", 0x08: "exit", '1': "mode1", '2': "mode2", '3': "mode3"}[vk]
		if name == "" {
			return false
		}
		a.testKeySent("V.Smile Baby", name, down)
		a.Sess.VSmileButton(name, down)
		return true
	}
	name := map[uint32]string{0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
		0x0d: "ok", 0x20: "ok", 'Z': "red", 'X': "yellow", 'C': "green", 'V': "blue",
		'H': "help", 0x1b: "quit", 0x08: "quit", 'A': "abc"}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("V.Smile", name, down)
	a.Sess.VSmileButton(name, down)
	return true
}

// vfKey passes the PC keyboard to a V.Flash's controller: the arrows are
// its joystick, Enter or Space Enter, Z X C V the red, yellow, green and
// blue buttons, H Help, Esc or Backspace Exit, A the L/R button.
func (a *App) vfKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsVFlash() || !a.PlayOpen {
		return false
	}
	name := map[uint32]string{0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
		0x0d: "enter", 0x20: "enter", 'Z': "red", 'X': "yellow", 'C': "green", 'V': "blue",
		'H': "help", 0x1b: "exit", 0x08: "exit", 'A': "lr"}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("V.Flash", name, down)
	a.Sess.VFlashButton(name, down)
	return true
}

// picoKey passes the PC keyboard to a Sega Pico: arrows are the
// direction buttons, X, Space and Enter the red button, Page Up/Down and
// 0-6 turn the Storyware book's pages, and Shift puts the pen over the
// page instead of the drawing pad.
func (a *App) picoKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsPico() || !a.PlayOpen {
		return false
	}
	switch {
	case vk >= '0' && vk <= '6':
		a.Sess.PicoKey("page", down, int(vk-'0'))
		if down {
			a.toast(picoPageName(int(vk - '0')))
		}
		return true
	case vk == 0x21 || vk == 0x22: // Page Up / Page Down
		name := "pageprev"
		if vk == 0x22 {
			name = "pagenext"
		}
		a.Sess.PicoKey(name, down, 0)
		if down {
			a.toast(picoPageName(a.Sess.PicoPage()))
		}
		return true
	case vk == 0x10 || vk == 0xA0 || vk == 0xA1: // Shift
		a.Sess.PicoKey("onpage", down, 0)
		return true
	}
	name := map[uint32]string{0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
		'X': "red", 0x20: "red", 0x0d: "red"}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("Sega Pico", name, down)
	a.Sess.PicoKey(name, down, 0)
	return true
}

// lstKey passes the PC keyboard to a Leapster: arrows are the d-pad, X
// and Enter A, Z and Backspace B, H Hint, Esc Home, P Pause, + and -
// the volume, 1 brightness, and 2 and 3 the contrast down and up.
func (a *App) lstKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsLeapster() || !a.PlayOpen {
		return false
	}
	name := map[uint32]string{0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
		'X': "a", 0x0d: "a", 0x20: "a", 'Z': "b", 0x08: "b", 'H': "hint", 0x1b: "home", 'P': "pause",
		0xBB: "volup", 0x6B: "volup", 0xBD: "voldown", 0x6D: "voldown",
		'1': "bright", '2': "contrastdown", '3': "contrastup"}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("Leapster", name, down)
	a.Sess.LeapsterKey(name, down)
	return true
}

func picoPageName(n int) string {
	if n == 0 {
		return "Pico: the book is closed"
	}
	return "Pico: page " + string(rune('0'+n)) + " of the book"
}

// n64Key passes the PC keyboard to a Nintendo 64 game: arrows lean the
// stick, X is A, C B, Z Z, Enter Start, Q L, E R, I J K L the C buttons
// and T F G H the d-pad.
func (a *App) n64Key(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsN64() || !a.PlayOpen {
		return false
	}
	name := map[uint32]string{0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
		'X': "a", 'C': "b", 'Z': "z", 0x0d: "start", 'Q': "l", 'E': "r",
		'I': "cup", 'K': "cdown", 'J': "cleft", 'L': "cright",
		'T': "dup", 'G': "ddown", 'F': "dleft", 'H': "dright"}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("Nintendo 64", name, down)
	a.Sess.N64Key(name, down)
	return true
}

// What some builds add to the play page of an arcade, Super Nintendo or
// Game Boy Color game: buttons, and keys before the usual ones. Neither is set in a normal build.
var (
	arcadeExtraBar func(a *App) []barButton
	arcadeExtraKey func(a *App, vk uint32, down bool) bool
)

// arcadeKey passes the PC keyboard to an arcade game: arrows the
// joystick, Z X C A S D buttons 1-6, 1 or Enter Start, 2 player 2's
// Start, 5 or Backspace a coin, 6 a coin in the second slot, 9 the
// service switch. Player 2 has I J K L for the joystick and the number
// pad's 1-6 for the buttons.
func (a *App) arcadeKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsArcade() || !a.PlayOpen {
		return false
	}
	if arcadeExtraKey != nil && arcadeExtraKey(a, vk, down) {
		return true
	}
	name := map[uint32]string{0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
		'Z': "b1", 'X': "b2", 'C': "b3", 'A': "b4", 'S': "b5", 'D': "b6",
		'1': "start", 0x0d: "start", '2': "start2", '5': "coin", 0x08: "coin", '6': "coin2", '9': "service", 0x71: "test",
		'I': "p2up", 'K': "p2down", 'J': "p2left", 'L': "p2right",
		0x61: "p2b1", 0x62: "p2b2", 0x63: "p2b3", 0x64: "p2b4", 0x65: "p2b5", 0x66: "p2b6"}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("Arcade", name, down)
	a.Sess.ArcadeKey(name, down)
	return true
}

// arcadePadButtons maps a PC controller to an arcade player's controls:
// the d-pad or left stick the joystick, A B X Y and the bumpers buttons
// 1-6, the right stick the second one, Start Start and either trigger a
// coin (bit 31).
func arcadePadButtons(in PadInput) uint32 {
	var b uint32
	set := func(on bool, v uint32) {
		if on {
			b |= v
		}
	}
	x := in.Buttons
	const dead = 16000
	set(x&0x0001 != 0 || in.LY > dead, arcade.InUp)
	set(x&0x0002 != 0 || in.LY < -dead, arcade.InDown)
	set(x&0x0004 != 0 || in.LX < -dead, arcade.InLeft)
	set(x&0x0008 != 0 || in.LX > dead, arcade.InRight)
	set(x&0x1000 != 0, arcade.InB1)
	set(x&0x2000 != 0, arcade.InB2)
	set(x&0x4000 != 0, arcade.InB3)
	set(x&0x8000 != 0, arcade.InB4)
	set(x&0x0100 != 0, arcade.InB5)
	set(x&0x0200 != 0, arcade.InB6)
	set(x&0x0010 != 0, arcade.InStart)
	set(in.RY > dead, arcade.InAimUp)
	set(in.RY < -dead, arcade.InAimDown)
	set(in.RX < -dead, arcade.InAimLeft)
	set(in.RX > dead, arcade.InAimRight)
	set(in.LT > 100 || in.RT > 100, 1<<31)
	return b
}

// nesKey passes the PC keyboard to an NES game: arrows the d-pad, X A, Z
// B, Enter Start and Shift Select.
func (a *App) nesKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsNES() || !a.PlayOpen {
		return false
	}
	if arcadeExtraKey != nil && arcadeExtraKey(a, vk, down) {
		return true
	}
	name := map[uint32]string{0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
		'X': "a", 'Z': "b", 0x0d: "start", 0x10: "select", 0xA0: "select", 0xA1: "select"}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("NES", name, down)
	a.Sess.NESKey(name, down)
	return true
}

// flashKey passes the PC keyboard to a Flash game: every key but the
// function keys, which stay Hopper's. Windows' numbers for the keys are the
// ones Flash uses, and a key held down repeats there too.
func (a *App) flashKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsFlash() || !a.PlayOpen {
		return false
	}
	switch {
	case arcadeExtraKey != nil && arcadeExtraKey(a, vk, down):
		return true
	case vk >= 0x70 && vk <= 0x87: // F1 to F24
		return false
	case vk == 0xA0 || vk == 0xA1:
		vk = 0x10 // Shift
	case vk == 0xA2 || vk == 0xA3:
		vk = 0x11 // Ctrl
	}
	kind := emu.FlashKeyUp
	if down {
		kind = emu.FlashKeyDown
	}
	a.testKeySent("Flash", keyName(vk), down)
	a.Sess.FlashInput(emu.FlashEvent{Kind: kind, Code: int(vk)})
	return true
}

// snesKey passes the PC keyboard to a Super Nintendo game: arrows the
// d-pad, X A, Z B, S X, A Y, Q L, W R, Enter Start and Shift Select.
func (a *App) snesKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsSNES() || !a.PlayOpen {
		return false
	}
	if arcadeExtraKey != nil && arcadeExtraKey(a, vk, down) {
		return true
	}
	name := map[uint32]string{0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
		'X': "a", 'Z': "b", 'S': "x", 'A': "y", 'Q': "l", 'W': "r",
		0x0d: "start", 0x10: "select", 0xA0: "select", 0xA1: "select"}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("Super Nintendo", name, down)
	a.Sess.SNESKey(name, down)
	return true
}

// gbcKey passes the PC keyboard to a Game Boy or Game Boy Color game: arrows the
// d-pad, X A, Z B, Enter Start and Shift Select.
func (a *App) gbcKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsGBC() || !a.PlayOpen {
		return false
	}
	if arcadeExtraKey != nil && arcadeExtraKey(a, vk, down) {
		return true
	}
	name := map[uint32]string{0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
		'X': "a", 'Z': "b", 0x0d: "start", 0x10: "select", 0xA0: "select", 0xA1: "select"}[vk]
	if name == "" {
		return false
	}
	console := "Game Boy Color"
	if a.Sess.IsOriginalGB() {
		console = "Game Boy"
	}
	a.testKeySent(console, name, down)
	a.Sess.GBCKey(name, down)
	return true
}

// gbcPadButtons maps a PC controller to the Game Boy Color's buttons: the
// d-pad or left stick the d-pad, A A, B or X B, Y Select and Start Start
// (Back stays Hopper's menu).
func gbcPadButtons(in PadInput) byte {
	var b byte
	set := func(on bool, v byte) {
		if on {
			b |= v
		}
	}
	x := in.Buttons
	const dead = 16000
	set(x&0x0001 != 0 || in.LY > dead, gb.BtnUp)
	set(x&0x0002 != 0 || in.LY < -dead, gb.BtnDown)
	set(x&0x0004 != 0 || in.LX < -dead, gb.BtnLeft)
	set(x&0x0008 != 0 || in.LX > dead, gb.BtnRight)
	set(x&0x1000 != 0, gb.BtnA)
	set(x&0x2000 != 0 || x&0x4000 != 0, gb.BtnB)
	set(x&0x8000 != 0, gb.BtnSelect)
	set(x&0x0010 != 0, gb.BtnStart)
	return b
}

// gbaKey passes the PC keyboard to a Game Boy Advance game: arrows the d-pad,
// X A, Z B, Q L, W R, Enter Start and Shift Select.
func (a *App) gbaKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsGBA() || !a.PlayOpen {
		return false
	}
	if arcadeExtraKey != nil && arcadeExtraKey(a, vk, down) {
		return true
	}
	name := map[uint32]string{0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
		'X': "a", 'Z': "b", 'Q': "l", 'W': "r", 0x0d: "start", 0x10: "select", 0xA0: "select", 0xA1: "select"}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("Game Boy Advance", name, down)
	a.Sess.GBAKey(name, down)
	return true
}

// gbaPadButtons maps a PC controller to the Game Boy Advance's buttons: the
// d-pad or left stick the d-pad, A A, B or X B, the bumpers or triggers L
// and R, Y Select and Start Start (Back stays Hopper's menu).
func gbaPadButtons(in PadInput) uint16 {
	var b uint16
	set := func(on bool, v uint16) {
		if on {
			b |= v
		}
	}
	x := in.Buttons
	const dead = 16000
	set(x&0x0001 != 0 || in.LY > dead, gba.BtnUp)
	set(x&0x0002 != 0 || in.LY < -dead, gba.BtnDown)
	set(x&0x0004 != 0 || in.LX < -dead, gba.BtnLeft)
	set(x&0x0008 != 0 || in.LX > dead, gba.BtnRight)
	set(x&0x1000 != 0, gba.BtnA)
	set(x&0x2000 != 0 || x&0x4000 != 0, gba.BtnB)
	set(x&0x0100 != 0 || in.LT > 100, gba.BtnL)
	set(x&0x0200 != 0 || in.RT > 100, gba.BtnR)
	set(x&0x8000 != 0, gba.BtnSelect)
	set(x&0x0010 != 0, gba.BtnStart)
	return b
}

// snesPadButtons maps a PC controller to the Super Nintendo's buttons by
// where they sit: the face buttons as on the Super Nintendo's pad (the
// bottom one B, the right one A, the left one Y, the top one X), the
// bumpers L and R, either trigger Select and Start Start (Back stays
// Hopper's menu).
func snesPadButtons(in PadInput) uint16 {
	var b uint16
	set := func(on bool, v uint16) {
		if on {
			b |= v
		}
	}
	x := in.Buttons
	const dead = 16000
	set(x&0x0001 != 0 || in.LY > dead, snes.BtnUp)
	set(x&0x0002 != 0 || in.LY < -dead, snes.BtnDown)
	set(x&0x0004 != 0 || in.LX < -dead, snes.BtnLeft)
	set(x&0x0008 != 0 || in.LX > dead, snes.BtnRight)
	set(x&0x1000 != 0, snes.BtnB)
	set(x&0x2000 != 0, snes.BtnA)
	set(x&0x4000 != 0, snes.BtnY)
	set(x&0x8000 != 0, snes.BtnX)
	set(x&0x0100 != 0, snes.BtnL)
	set(x&0x0200 != 0, snes.BtnR)
	set(in.LT > 100 || in.RT > 100, snes.BtnSelect)
	set(x&0x0010 != 0, snes.BtnStart)
	return b
}

// nesPadButtons maps a PC controller to the NES's buttons: the d-pad or
// left stick the d-pad, A A, B or X B, Y Select and Start Start (Back
// stays Hopper's menu).
func nesPadButtons(in PadInput) byte {
	var b byte
	set := func(on bool, v byte) {
		if on {
			b |= v
		}
	}
	x := in.Buttons
	const dead = 16000
	set(x&0x0001 != 0 || in.LY > dead, nes.BtnUp)
	set(x&0x0002 != 0 || in.LY < -dead, nes.BtnDown)
	set(x&0x0004 != 0 || in.LX < -dead, nes.BtnLeft)
	set(x&0x0008 != 0 || in.LX > dead, nes.BtnRight)
	set(x&0x1000 != 0, nes.BtnA)
	set(x&0x2000 != 0 || x&0x4000 != 0, nes.BtnB)
	set(x&0x8000 != 0, nes.BtnSelect)
	set(x&0x0010 != 0, nes.BtnStart)
	return b
}

// n64PadButtons maps a PC controller to the N64's buttons: A A, X B, B C
// down, Y C left, the triggers Z, the bumpers L and R, Start Start, the
// right stick the C buttons and the d-pad the d-pad.
// lstPadButtons maps a PC controller onto the Leapster's buttons: the
// d-pad or left stick the d-pad, A A, B B, X Hint, Y Home, Start Pause,
// the shoulder buttons the volume.
func lstPadButtons(in PadInput) uint32 {
	var b uint32
	set := func(on bool, name string) {
		if on {
			b |= leapster.ButtonBits[name]
		}
	}
	x := in.Buttons
	const dead = 16000
	set(x&0x0001 != 0 || in.LY > dead, "up")
	set(x&0x0002 != 0 || in.LY < -dead, "down")
	set(x&0x0004 != 0 || in.LX < -dead, "left")
	set(x&0x0008 != 0 || in.LX > dead, "right")
	set(x&0x1000 != 0, "a")
	set(x&0x2000 != 0, "b")
	set(x&0x4000 != 0, "hint")
	set(x&0x8000 != 0, "home")
	set(x&0x0010 != 0, "pause")
	set(x&0x0200 != 0, "volup")
	set(x&0x0100 != 0, "voldown")
	return b
}

func n64PadButtons(in PadInput) uint16 {
	var b uint16
	set := func(on bool, v uint16) {
		if on {
			b |= v
		}
	}
	x := in.Buttons
	set(x&0x1000 != 0, 0x8000)            // A
	set(x&0x4000 != 0, 0x4000)            // X: B
	set(x&0x2000 != 0, 0x0004)            // B: C down
	set(x&0x8000 != 0, 0x0002)            // Y: C left
	set(in.LT > 60 || in.RT > 60, 0x2000) // Z
	set(x&0x0010 != 0, 0x1000)            // Start
	set(x&0x0100 != 0, 0x0020)            // LB: L
	set(x&0x0200 != 0, 0x0010)            // RB: R
	set(x&0x0001 != 0, 0x0800)            // d-pad
	set(x&0x0002 != 0, 0x0400)
	set(x&0x0004 != 0, 0x0200)
	set(x&0x0008 != 0, 0x0100)
	const dead = 16000
	set(in.RY > dead, 0x0008)
	set(in.RY < -dead, 0x0004)
	set(in.RX < -dead, 0x0002)
	set(in.RX > dead, 0x0001)
	return b
}

// stick80 turns an XInput stick axis into the N64's range (about ±80).
func stick80(v int16) int8 {
	f := float64(v) / 32767 * 85
	if f > 80 {
		f = 80
	} else if f < -80 {
		f = -80
	}
	if f > -6 && f < 6 { // the dead zone
		f = 0
	}
	return int8(f)
}

// scKey passes the PC keyboard to a Smart Cycle game as the bike: Up
// pedals (with Shift, hard), Down pedals backwards, Left and Right turn the
// handlebar, W A S D are the joystick and Enter or Space its button (the
// menus' Select), Backspace the menus' Back, Z and X the handlebar's
// buttons.
func (a *App) scKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsSmartCycle() || !a.PlayOpen {
		return false
	}
	name := map[uint32]string{0x26: "pedal", 0x28: "back", 0x10: "fast", 0xA0: "fast", 0xA1: "fast",
		0x25: "steerleft", 0x27: "steerright", 'W': "up", 'A': "left", 'S': "down", 'D': "right",
		0x0d: "ok", 0x20: "ok", 'Z': "hleft", 'X': "hright", 0x08: "cancel"}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("Smart Cycle", name, down)
	a.Sess.SmartCycleButton(name, down)
	return true
}

// lfKey passes the PC keyboard to a LeapFrog tablet app: the arrows are
// the joystick, Z (or Enter) and X the A and B buttons, H Hint, P Pause
// and Backspace Back.
func (a *App) lfKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsLeapFrogApp() || !a.PlayOpen {
		return false
	}
	name := map[uint32]string{0x26: "up", 0x28: "down", 0x25: "left", 0x27: "right", 'Z': "a", 0x0d: "a", 'X': "b",
		'H': "hint", 'P': "pause", 0x08: "back"}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("LeapFrog app", name, down)
	a.Sess.LeapFrogButton(name, down)
	return true
}

// scPad gives the Smart Cycle control a controller action works: the pad
// is the joystick, A its button, B pedals (X backwards, Y hard), the
// bumpers the handlebar buttons. (The triggers pedal as far as they are
// pressed, and the stick steers as far as it leans: see PadState.)
var scPad = map[string]string{"btn_a": "ok", "btn_b": "pedal", "btn_pause": "cancel", "shake": "back", "rotate": "fast",
	"btn_l": "hleft", "btn_r": "hright", "volup": "", "voldown": ""}

// teleKey passes the PC keyboard to a Telestory: Left and Right turn the
// page, Z X C V are the red, blue, yellow and green buttons, R is Read To
// Me and Enter or Esc the Menu button.
func (a *App) teleKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsTelestory() || !a.PlayOpen {
		return false
	}
	name := map[uint32]string{0x25: "prev", 0x27: "next", 'Z': "red", 'X': "blue", 'C': "yellow", 'V': "green",
		'R': "read", 0x0d: "menu", 0x1b: "menu"}[vk]
	if name == "" {
		return false
	}
	a.testKeySent("Telestory", name, down)
	a.Sess.TelestoryButton(name, down)
	return true
}

// explorerOn reports a Leapster Explorer game's window on a LeapPad2 (see
// emu.Session.ExplorerWindow); false with no session.
func explorerOn(s *emu.Session) (x, y, w, h int, ok bool) {
	if s == nil {
		return 0, 0, 0, 0, false
	}
	return s.ExplorerWindow()
}

// iquestKey passes the PC keyboard to a running iQuest, which has a keyboard
// of its own: letters, digits, the arrows, space, '.', '-' and '+' (its
// volume), Enter, Backspace or Delete for Del, Esc for Menu and Tab for the
// key its software calls "a". Other keys keep their Hopper meaning.
func (a *App) iquestKey(vk uint32, down bool) bool {
	if a.Sess == nil || !a.Sess.IsIQuest() || !a.PlayOpen {
		return false
	}
	var name string
	switch {
	case vk >= 'A' && vk <= 'Z', vk >= '0' && vk <= '9', vk == ' ':
		name = string(rune(vk))
	case vk >= 0x60 && vk <= 0x69: // number pad
		name = string(rune('0' + vk - 0x60))
	default:
		name = map[uint32]string{
			0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
			0x0d: "enter", 0x08: "del", 0x2e: "del", 0x1b: "menu", 0x09: "a", 0xbe: ".", 0x6e: ".",
			0xbd: "-", 0x6d: "-", 0xbb: "+", 0x6b: "+",
		}[vk]
	}
	if name == "" {
		return false
	}
	a.testKeySent("iQuest key", name, down)
	a.Sess.IQuestKey(name, down)
	return true
}
