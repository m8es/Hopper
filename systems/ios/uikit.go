package ios

import (
	"fmt"
	"math"
	"time"
)

// UIKit: the application object and its run loop, the screen, the device,
// and views on top of Core Animation layers (layer.go).

// Screen size in points (the iPad; iPhone-only apps get 320 x 480).
func (m *Machine) screenSize() (float32, float32) {
	if m.App.IPad() || m.App.iPad {
		return 768, 1024
	}
	return 320, 480
}

func registerUIKit(m *Machine) {
	o := m.objc
	auto := o.autorelease
	resp := o.defineHost("UIResponder", "NSObject", 4)
	app := o.defineHost("UIApplication", "UIResponder", 64)
	screen := o.defineHost("UIScreen", "NSObject", 4)
	dev := o.defineHost("UIDevice", "NSObject", 4)

	resp.inst["nextResponder"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	resp.inst["becomeFirstResponder"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	resp.inst["resignFirstResponder"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	resp.inst["isFirstResponder"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	resp.inst["canBecomeFirstResponder"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	for _, s := range []string{"touchesBegan:withEvent:", "touchesMoved:withEvent:", "touchesEnded:withEvent:",
		"touchesCancelled:withEvent:", "motionBegan:withEvent:", "motionEnded:withEvent:", "motionCancelled:withEvent:"} {
		s := s
		resp.inst[s] = func(m *Machine, self, sel uint32) {
			// pass along the responder chain
			if next, _ := o.msgSend(self, "nextResponder"); next != 0 {
				o.msgSend(next, s, m.Arg(2), m.Arg(3))
			}
		}
	}

	// ---- UIApplication ----
	app.class["sharedApplication"] = func(m *Machine, self, sel uint32) { m.Ret(m.ui.app) }
	app.inst["delegate"] = func(m *Machine, self, sel uint32) { m.Ret(m.ui.delegate) }
	app.inst["setDelegate:"] = func(m *Machine, self, sel uint32) { m.ui.delegate = m.Arg(2) }
	app.inst["keyWindow"] = func(m *Machine, self, sel uint32) { m.Ret(m.ui.keyWindow) }
	app.inst["windows"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(m.ui.windows, false))) }
	app.inst["applicationState"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	app.inst["statusBarOrientation"] = func(m *Machine, self, sel uint32) { m.Ret(m.ui.orientation) }
	app.inst["setStatusBarOrientation:"] = func(m *Machine, self, sel uint32) { m.ui.orientation = m.Arg(2) }
	app.inst["setStatusBarOrientation:animated:"] = app.inst["setStatusBarOrientation:"]
	app.inst["isStatusBarHidden"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	app.inst["statusBarFrame"] = func(m *Machine, self, sel uint32) { m.retRect(Rect{}) }
	for _, s := range []string{"setStatusBarHidden:", "setStatusBarHidden:animated:", "setStatusBarHidden:withAnimation:",
		"setStatusBarStyle:", "setStatusBarStyle:animated:", "setIdleTimerDisabled:", "setNetworkActivityIndicatorVisible:",
		"setApplicationIconBadgeNumber:", "registerForRemoteNotificationTypes:", "beginIgnoringInteractionEvents",
		"endIgnoringInteractionEvents", "setApplicationSupportsShakeToEdit:", "cancelAllLocalNotifications",
		"beginReceivingRemoteControlEvents", "endReceivingRemoteControlEvents", "scheduleLocalNotification:",
		"unregisterForRemoteNotifications"} {
		app.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	app.inst["isIgnoringInteractionEvents"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	app.inst["isIdleTimerDisabled"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	app.inst["applicationIconBadgeNumber"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	app.inst["canOpenURL:"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	app.inst["openURL:"] = func(m *Machine, self, sel uint32) {
		m.Log("ios: the app asked to open %s (not opened)", o.describe(m.Arg(2)))
		m.Ret(0)
	}
	app.inst["beginBackgroundTaskWithExpirationHandler:"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	app.inst["endBackgroundTask:"] = func(m *Machine, self, sel uint32) {}
	app.inst["sendAction:to:from:forEvent:"] = func(m *Machine, self, sel uint32) {
		target := m.Arg(3)
		if target == 0 {
			m.Ret(0)
			return
		}
		o.msgSend(target, o.selName(m.Arg(2)), m.Arg(4), m.Arg(5))
		m.Ret(1)
	}
	app.inst["sendEvent:"] = func(m *Machine, self, sel uint32) { m.ui.deliverEvent(m.Arg(2)) }
	app.inst["nextResponder"] = func(m *Machine, self, sel uint32) { m.Ret(m.ui.delegate) }

	// ---- UIScreen ----
	screen.class["mainScreen"] = func(m *Machine, self, sel uint32) {
		if m.ui.screen == 0 {
			m.ui.screen = o.alloc(screen.cls)
			o.refs[m.ui.screen] = 1 << 30
		}
		m.Ret(m.ui.screen)
	}
	screen.class["screens"] = func(m *Machine, self, sel uint32) {
		s, _ := o.msgSend(self, "mainScreen")
		m.Ret(auto(o.newArray([]uint32{s}, false)))
	}
	screen.inst["bounds"] = func(m *Machine, self, sel uint32) {
		w, h := m.screenSize()
		m.retRect(Rect{0, 0, w, h})
	}
	screen.inst["applicationFrame"] = screen.inst["bounds"]
	screen.inst["scale"] = func(m *Machine, self, sel uint32) { m.RetF(1) }
	screen.inst["brightness"] = func(m *Machine, self, sel uint32) { m.RetF(0.8) }
	screen.inst["setBrightness:"] = func(m *Machine, self, sel uint32) {}
	screen.inst["currentMode"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	screen.inst["preferredMode"] = screen.inst["currentMode"] // nil, as currentMode
	screen.inst["setCurrentMode:"] = func(m *Machine, self, sel uint32) {}
	screen.inst["setOverscanCompensation:"] = func(m *Machine, self, sel uint32) {}
	screen.inst["overscanCompensation"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	screen.inst["availableModes"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(nil, false))) }
	screen.inst["displayLinkWithTarget:selector:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(m.newDisplayLink(m.Arg(2), m.Arg(3))))
	}

	// ---- UIDevice (an iPad 2 on iOS 6.1) ----
	dev.class["currentDevice"] = func(m *Machine, self, sel uint32) {
		if m.ui.device == 0 {
			m.ui.device = o.alloc(dev.cls)
			o.refs[m.ui.device] = 1 << 30
		}
		m.Ret(m.ui.device)
	}
	str := func(s string) Method { return func(m *Machine, self, sel uint32) { m.Ret(auto(o.newString(s))) } }
	isPad := m.App.iPad
	model := "iPhone"
	if isPad {
		model = "iPad"
	}
	dev.inst["model"] = str(model)
	dev.inst["localizedModel"] = str(model)
	dev.inst["systemName"] = str("iPhone OS")
	dev.inst["systemVersion"] = str(systemVersion(m.App.MinOS))
	dev.inst["name"] = str("Hopper")
	dev.inst["uniqueIdentifier"] = str("0000000000000000000000000000000000000000")
	dev.inst["userInterfaceIdiom"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(isPad)) }
	dev.inst["orientation"] = func(m *Machine, self, sel uint32) { m.Ret(m.ui.deviceOrientation()) }
	dev.inst["isMultitaskingSupported"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	dev.inst["isGeneratingDeviceOrientationNotifications"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	dev.inst["beginGeneratingDeviceOrientationNotifications"] = func(m *Machine, self, sel uint32) {}
	dev.inst["endGeneratingDeviceOrientationNotifications"] = func(m *Machine, self, sel uint32) {}
	dev.inst["setBatteryMonitoringEnabled:"] = func(m *Machine, self, sel uint32) {}
	dev.inst["isBatteryMonitoringEnabled"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	dev.inst["batteryLevel"] = func(m *Machine, self, sel uint32) { m.RetF(1) }
	dev.inst["batteryState"] = func(m *Machine, self, sel uint32) { m.Ret(3) } // full
	dev.inst["setProximityMonitoringEnabled:"] = func(m *Machine, self, sel uint32) {}
	dev.inst["playInputClick"] = func(m *Machine, self, sel uint32) {}
	dev.inst["identifierForVendor"] = func(m *Machine, self, sel uint32) { m.Ret(0) }

	m.Register("_UIApplicationMain", func(m *Machine) { m.uiMain(m.Arg(2), m.Arg(3)) })
}

// uiState is UIKit's global state.
type uiState struct {
	app, delegate, screen, device uint32
	keyWindow                     uint32
	windows                       []uint32
	orientation                   uint32 // UIInterfaceOrientation
	turnPending                   bool   // the first view controller is still to be told it turned from portrait
	turnAsked                     int    // the frame it was asked whether it may turn
	displayLinks                  []uint32
	running                       bool
	touch                         *touchState
	editing                       uint32 // the UITextField being typed into
	claimed                       bool
	rootVC                        map[uint32]uint32
	animDepth                     int
	animID, animCtx               uint32
	animDelegate, animStopSel     uint32
}

func (u *uiState) deviceOrientation() uint32 { return u.orientation }

// infoKey reads an Info.plist key as iOS does on an iPad: the "~ipad"
// form of the key first (Toy Story Read Along 1.0 names its orientations
// only in UISupportedInterfaceOrientations~ipad).
func (m *Machine) infoKey(k string) any {
	if v, ok := m.App.Info[k+"~ipad"]; ok {
		return v
	}
	return m.App.Info[k]
}

// uiMain is UIApplicationMain: make the application and its delegate,
// tell the delegate the app launched, then return to the caller, which is
// the event loop's job from here on (RunFrame).
func (m *Machine) uiMain(principal, delegateName uint32) {
	o := m.objc
	// the orientation the app starts in
	m.ui.orientation = 1
	// An empty UIInterfaceOrientation (Unity's Spider-Man) starts the app
	// as the device is held: in its first supported orientation, with the
	// first view controller told of the turn once the app is running.
	s, _ := m.infoKey("UIInterfaceOrientation").(string)
	if s != "" {
		m.ui.orientation = map[string]uint32{"UIInterfaceOrientationPortrait": 1, "UIInterfaceOrientationPortraitUpsideDown": 2,
			"UIInterfaceOrientationLandscapeLeft": 4, "UIInterfaceOrientationLandscapeRight": 3}[s]
	} else if l, ok := m.infoKey("UISupportedInterfaceOrientations").([]any); ok && len(l) > 0 {
		if s, ok := l[0].(string); ok {
			m.ui.orientation = map[string]uint32{"UIInterfaceOrientationPortrait": 1, "UIInterfaceOrientationPortraitUpsideDown": 2,
				"UIInterfaceOrientationLandscapeLeft": 4, "UIInterfaceOrientationLandscapeRight": 3}[s]
		}
	}
	if m.ui.orientation == 0 {
		m.ui.orientation = 1
	}
	keyed := m.infoKey("UIInterfaceOrientation") != nil
	m.ui.turnPending = keyed && s == "" && m.ui.orientation != 1
	cls := o.hosts["UIApplication"].cls
	if principal != 0 {
		if c := o.classByName(o.str(principal)); c != 0 {
			cls = c
		}
	} else if s, ok := m.App.Info["NSPrincipalClass"].(string); ok {
		if c := o.classByName(s); c != 0 {
			cls = c
		}
	}
	a, _ := o.msgSend(cls, "alloc")
	m.ui.app = a
	a, _ = o.msgSend(a, "init")
	if a != 0 {
		m.ui.app = a
	}
	o.refs[m.ui.app] = 1 << 30
	if m.Halt != "" {
		return
	}
	if delegateName != 0 {
		dcls := o.classByName(o.str(delegateName))
		if dcls == 0 {
			m.stop("the app's delegate class " + o.str(delegateName) + " was not found")
			return
		}
		d, _ := o.msgSend(dcls, "alloc")
		d, _ = o.msgSend(d, "init")
		m.ui.delegate = d
	}
	mainNib, _ := m.App.Info["NSMainNibFile~ipad"].(string)
	if mainNib == "" {
		mainNib, _ = m.infoKey("NSMainNibFile").(string)
	}
	if mainNib != "" {
		// the main nib's File's Owner is the application; it usually
		// supplies the delegate and the window
		if m.loadNib(mainNib, m.ui.app, 0) == 0 && m.ui.delegate == 0 {
			m.stop("the app's main Interface Builder file " + mainNib + " could not be loaded")
			return
		}
	}
	d := m.ui.delegate
	if d != 0 {
		if o.respondsTo(o.isa(d), "application:willFinishLaunchingWithOptions:") {
			o.msgSend(d, "application:willFinishLaunchingWithOptions:", m.ui.app, 0)
		}
		if o.respondsTo(o.isa(d), "application:didFinishLaunchingWithOptions:") {
			o.msgSend(d, "application:didFinishLaunchingWithOptions:", m.ui.app, 0)
		} else if o.respondsTo(o.isa(d), "applicationDidFinishLaunching:") {
			o.msgSend(d, "applicationDidFinishLaunching:", m.ui.app)
		}
	}
	if m.Halt != "" {
		return
	}
	m.postNotification("UIApplicationDidFinishLaunchingNotification", m.ui.app)
	if d != 0 && o.respondsTo(o.isa(d), "applicationDidBecomeActive:") {
		o.msgSend(d, "applicationDidBecomeActive:", m.ui.app)
	}
	m.postNotification("UIApplicationDidBecomeActiveNotification", m.ui.app)
	m.ui.running = true
	// UIApplicationMain never returns: park the main thread here; RunFrame
	// drives the app from now on
	m.CPU.Halted = true
	m.mainParked = true
	m.parkNow = true
}

// RunFrame runs one frame's worth of the app's event handling: due
// timers, display links and delayed messages, then draws the screen.
func (m *Machine) RunFrame() { m.runFrame(tickRate / 60) }

// RunFrameFor runs a frame that stands for dt of the app's time: more
// than 1/60 s when the PC can't keep up, so the app's clock, animations
// and sound keep real time at a lower frame rate, as a slow device's do.
// dt is held between 1/240 and 1/15 s (frames that start a little early
// or late even out: the steps add up to real time).
func (m *Machine) RunFrameFor(dt time.Duration) {
	t := int64(dt.Seconds()*tickRate + 0.5)
	m.runFrame(min(max(t, tickRate/240), tickRate/15))
}

func (m *Machine) runFrame(dt int64) {
	if m.Halt != "" || !m.ui.running {
		return
	}
	t0 := time.Now()
	m.objc.pushPool()
	tok := uint32(len(m.objc.pools))
	m.runTimers()
	if t := m.ui.touch; t != nil {
		m.gestureStep(t, 4) // a finger held down: long presses begin
	}
	m.syncAppearance()
	m.layoutPass()
	m.tickAnimations()
	m.fireDisplayLinks()
	for _, h := range m.frameHooks {
		h(m)
	}
	m.objc.popPool(tok)
	m.rq.flush()
	m.frames++
	m.advance(dt)
	m.mixFrame()
	m.runThreads(300000)
	// what is left of a 60th of a second goes to the other threads, as for
	// Android apps (or as long again as the frame took): Unity 5 loads
	// its scenes on a worker thread ("UnityPreload"), which a fixed slice a
	// frame starved (Finding Nemo stayed black)
	frame := min(time.Duration(dt)*time.Second/tickRate, time.Second/60)
	m.runThreadsFor(t0, max(frame*3/4, time.Since(t0)*2))
}

// Frames is how many frames have run.
func (m *Machine) Frames() int { return m.frames }

func deg(r float32) float32 { return r * 180 / math.Pi }

var _ = fmt.Sprint

// systemVersion is the iOS version Hopper reports: 6.1, or the app's
// MinimumOSVersion when that is later (an app never runs on an older iOS
// than it asks for; Finding Nemo, for iOS 7, checks).
func systemVersion(minOS string) string {
	parse := func(v string) (int, int) {
		var a, b int
		fmt.Sscanf(v, "%d.%d", &a, &b)
		return a, b
	}
	ma, mb := parse(minOS)
	if ma > 6 || ma == 6 && mb > 1 {
		return fmt.Sprintf("%d.%d", ma, mb)
	}
	return "6.1"
}
