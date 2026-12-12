package ios

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

// LeapFrog's Android apps (the LeapPad Epic, Platinum, Ultra and Academy
// games and e-books, packages com.leapfrog.ANDS.* and com.leapfrog.AND4.*):
// LeapFrog's own engine in one native library, driven from a small Java
// activity (LFMainActivity) through native methods it registers in
// JNI_OnLoad. The activity's GLSurfaceView makes the GL context and calls
// naDrawFrame once a frame; touches and the tablet's buttons arrive as
// naTouchDown/Move/Up and naPress.../naRelease... Hopper stands in for that
// Java side.

// LeapFrog tablets' screen
const (
	lfScreenW = 1024
	lfScreenH = 600
)

// IsLeapFrogApp reports whether the app is one of LeapFrog's (its library
// registers LFMainActivity's natives in JNI_OnLoad).
func (a *AndroidApp) IsLeapFrogApp() bool {
	return strings.HasPrefix(a.Package, "com.leapfrog.")
}

// lfClass is the app's LFMainActivity class, as JNI names it.
func (m *Machine) lfClass() string {
	return strings.ReplaceAll(m.Android.Package, ".", "/") + "/LFMainActivity"
}

// lfCall calls one of LFMainActivity's native methods, if the app has it.
func (m *Machine) lfCall(method string, args ...uint32) (uint32, bool) {
	if m.Halt != "" {
		return 0, false
	}
	return m.CallNative(m.lfClass()+"."+method, m.lfAct, args...)
}

// LeapFrogStart starts a LeapFrog app: its libraries' constructors and
// JNI_OnLoad, the activity, the GL surface (ES 1 or 2, as the app asks)
// and resume.
func (m *Machine) LeapFrogStart() error {
	m.egl.surfW, m.egl.surfH = lfScreenW, lfScreenH
	// the player's folder for this title, as the tablet makes it when
	// the title is installed (/Local/<player>/0x<product id>/)
	if id := lfProductID(m.Android.Package); id != "" {
		if dir, ok := m.androidHostPath("/Local/0/" + id); ok {
			os.MkdirAll(dir, 0o755)
		}
	}
	if m.UseGPU {
		if err := m.StartGPU(); err != nil && m.GPULog != nil {
			m.GPULog("gpu: not used: " + err.Error())
		}
	}
	// Triangles are drawn as they come, not queued behind the app: with
	// the queue a strip of the picture scaled to the screen came out
	// black in titles that draw their frame to a texture first (Photo
	// Fracture, the Get Ready for Kindergarten books), not yet understood
	m.rq.async = false
	if m.isIceWave() {
		return m.iceWaveStart()
	}
	if m.isFirstPlayable() {
		return m.firstPlayableStart()
	}
	if !m.Android.IsLeapFrogApp() && m.isNativeActivity() {
		return m.nativeActivityStart()
	}
	m.RunInitialisers()
	jl := m.LibSymbol("JNI_OnLoad")
	if jl == 0 {
		return errors.New("the app's library has no JNI_OnLoad")
	}
	m.Call(jl, m.jni.vm, 0)
	if m.Halt != "" {
		return errors.New(m.Halt)
	}
	if m.jni.natives[m.lfClass()+".naDrawFrame()V"] == 0 {
		return errors.New("the app's library did not register LFMainActivity's methods")
	}
	m.lfAct = m.Activity()
	// the GLSurfaceView's context, current on the thread that draws
	api := uint32(1)
	if r, _ := m.lfCall("naIsGLES2Enabled()I"); r != 0 {
		api = 2
	}
	m.lfMakeContext(api)
	cls := strings.ReplaceAll(m.Android.Package, ".", "/") + "/"
	obj := func(c string) uint32 { return m.jni.ref(&jobj{cls: cls + c}) }
	m.lfCall("naInitUIManager(L"+cls+"LFUIManager;)V", obj("LFUIManager"))
	m.lfCall("naInitWidgetToActivityAdapter(L"+cls+"LFWidgetToActivityAdapter;)V", obj("LFWidgetToActivityAdapter"))
	m.lfCall("naInitPlayerProfileServiceAdapter(L"+cls+"LFProfileManager;)V", obj("LFProfileManager"))
	m.lfCall("naInitLoggingServiceAdapter(L"+cls+"LFLoggingServiceAdapter;)V", obj("LFLoggingServiceAdapter"))
	m.lfCall("naInitMainActivity(L"+cls+"LFMainActivity;Ljava/lang/String;)V", m.lfAct, m.jni.newString(m.Android.extDir()))
	// The activity sizes its GLSurfaceView's buffer to the "host device"
	// the engine picks for the title (640x480 for a 320x240 game, say)
	// and the screen scales that up: so the surface is that size.
	w, _ := m.lfCall("naGetHostDeviceWidth()I")
	h, _ := m.lfCall("naGetHostDeviceHeight()I")
	if int32(w) > 0 && int32(h) > 0 && w <= 4096 && h <= 4096 && (int(w) != m.egl.surfW || int(h) != m.egl.surfH) {
		m.egl.surfW, m.egl.surfH = int(w), int(h)
		m.lfMakeContext(api)
	}
	surf := m.jni.ref(&jobj{cls: "android/view/Surface"})
	m.lfCall("naLFGLSurfaceViewSurfaceCreated(Landroid/view/Surface;)V", surf)
	m.lfCall("naLFGLSurfaceViewSurfaceChanged(Landroid/view/Surface;)V", surf)
	m.lfCall("naResume()V")
	if m.Halt != "" {
		return errors.New(m.Halt)
	}
	return nil
}

// lfMakeContext makes the surface's GL context (ES api) and makes it
// current, as GLSurfaceView does before it calls the app.
func (m *Machine) lfMakeContext(api uint32) {
	e := m.egl
	g := newGLCtx(0, api, nil)
	g.share.nextRB++
	col := g.share.nextRB
	g.share.nextRB++
	dep := g.share.nextRB
	g.share.rb[col] = &glRB{glSurface: glSurface{w: e.surfW, h: e.surfH, pix: make([]byte, e.surfW*e.surfH*4)}}
	g.share.rb[dep] = &glRB{glSurface: glSurface{w: e.surfW, h: e.surfH}, depth: make([]float32, e.surfW*e.surfH),
		sten: make([]uint8, e.surfW*e.surfH), isDep: true}
	g.fbos[0] = &glFBO{color: col, depth: dep}
	e.next++
	h := 0x700 + e.next
	e.ctxs[h] = g
	e.cur = h
	m.glSetCurrent(g)
}

// LeapFrogStep runs one frame of a LeapFrog app standing for dt of its
// time: naDrawFrame, the swap GLSurfaceView does after it, and the other
// threads' turn. It reports whether the app is still running.
func (m *Machine) LeapFrogStep(dt time.Duration) bool {
	if m.iw {
		return m.iceWaveStep(dt)
	}
	if m.fp {
		return m.firstPlayableStep(dt)
	}
	if m.na != nil {
		return m.nativeActivityStep(dt)
	}
	if m.Halt != "" {
		return false
	}
	m.advance(min(max(int64(dt.Seconds()*tickRate+0.5), tickRate/240), tickRate/15))
	m.runJavaQueue()
	t0 := time.Now()
	f0 := m.frames
	m.lfCall("naDrawFrame()V")
	if m.frames == f0 && m.Halt == "" {
		// GLSurfaceView swaps after onDrawFrame (some titles swap
		// themselves, from their own loop)
		m.importFn("_eglSwapBuffers")(m)
	}
	m.runThreads(300000)
	m.runThreadsFor(t0, max(min(dt, time.Second/60)*3/4, time.Since(t0)*2))
	m.xaPump()
	m.mixFrame()
	return m.Halt == ""
}

// LeapFrogTouch passes a touch (down, moving or up) at x, y in the
// screen's pixels.
func (m *Machine) LeapFrogTouch(kind int, x, y float64) {
	if m.iw {
		m.iceWaveTouch(kind, x, y)
		return
	}
	if m.fp {
		m.firstPlayableTouch(kind, x, y)
		return
	}
	if m.na != nil {
		m.nativeActivityTouch(kind, x, y)
		return
	}
	fx, fy := math.Float32bits(float32(x)), math.Float32bits(float32(y))
	switch kind {
	case 0:
		m.lfCall("naTouchDown(FF)V", fx, fy)
	case 1:
		m.lfCall("naTouchMove(FF)V", fx, fy)
	default:
		m.lfCall("naTouchUp(FF)V", fx, fy)
	}
}

// LeapFrogButton presses or lets go of one of the tablet's buttons: "A",
// "B", "Back", "Hint", "Home", "Pause", or "Joystick" with dir (the
// direction code the app expects).
func (m *Machine) LeapFrogButton(name string, down bool, dir int) {
	if m.iw {
		m.iceWaveButton(name, down, dir)
		return
	}
	if m.fp {
		m.firstPlayableButton(name, down, dir)
		return
	}
	if m.na != nil {
		// a native activity takes Android's keys: the direction pad,
		// its centre (OK) and Back
		code := map[string]uint32{"A": 23, "B": 4, "Back": 4}[name]
		if name == "Joystick" {
			code = map[int]uint32{1: 19, 2: 20, 4: 22, 8: 21}[dir]
		}
		if code != 0 {
			m.nativeActivityKey(code, down)
		}
		return
	}
	verb := "naRelease"
	if down {
		verb = "naPress"
	}
	switch name {
	case "Joystick":
		m.lfCall(verb+"Joystick(I)V", uint32(dir))
	case "Pause":
		if down {
			m.lfCall("naPressPause()Z")
		} else {
			m.lfCall("naReleasePause()V")
		}
	default:
		m.lfCall(verb + name + "()V")
	}
}

// lfAsset reads one of a LeapFrog app's own files: they are in the .apk's
// assets, under the title's folder (assets/AP_XXXX/), and the engine opens
// them by paths relative to that folder (it works in external storage).
func (m *Machine) lfAsset(p string) ([]byte, bool) {
	a := m.Android
	if a == nil || !a.IsLeapFrogApp() || p == "" {
		return nil, false
	}
	rel := p
	for _, pre := range []string{"/sdcard/", "/storage/emulated/0/", "/mnt/sdcard/"} {
		rel = strings.TrimPrefix(rel, pre)
	}
	rel = strings.TrimPrefix(rel, "/")
	title := a.Package[strings.LastIndexByte(a.Package, '.')+1:]
	for _, name := range []string{"assets/" + title + "/" + rel, "assets/" + rel} {
		if b, err := a.ReadFile(name); err == nil {
			return b, true
		}
	}
	return nil, false
}

// stringPool reads the first string pool of a resource file (a binary
// XML file or resources.arsc): its strings in order.
func stringPool(b []byte) []string {
	le := binary.LittleEndian
	if len(b) < 8 {
		return nil
	}
	p := int(le.Uint16(b[2:])) // past the file's own header
	for p+28 <= len(b) {
		typ, size := le.Uint16(b[p:]), int(le.Uint32(b[p+4:]))
		if size < 8 || p+size > len(b) {
			return nil
		}
		if typ == 0x0001 {
			c := b[p : p+size]
			n := int(le.Uint32(c[8:]))
			utf8 := le.Uint32(c[16:])&(1<<8) != 0
			start := int(le.Uint32(c[20:]))
			var out []string
			for i := 0; i < n && 28+4*i+4 <= len(c); i++ {
				out = append(out, poolString(c, start+int(le.Uint32(c[28+4*i:])), utf8))
			}
			return out
		}
		p += size
	}
	return nil
}

// LeapFrogTitle is a LeapFrog app's name as the tablet shows it.
func (a *AndroidApp) LeapFrogTitle() string {
	b, _ := a.ReadFile("resources.arsc")
	return lfTitle(b)
}

// lfTitle finds the title in an app's resources.arsc: its strings hold it
// next after the licence warning every one of LeapFrog's apps has.
func lfTitle(arsc []byte) string {
	strs := stringPool(arsc)
	after := func(mark func(string) bool) string {
		for i, s := range strs {
			if mark(s) && i+1 < len(strs) {
				if t := strings.TrimSpace(strs[i+1]); t != "" && len(t) < 80 && t != "sans-serif" && t != "Application not licensed" {
					return t
				}
			}
		}
		return ""
	}
	if t := after(func(s string) bool { return strings.HasPrefix(s, "Oops, you do not have a license") }); t != "" {
		return t
	}
	// apps made by other studios have the app's name after the
	// template's greeting (IceWave's) or before the licence messages
	// (First Playable's)
	if t := after(func(s string) bool { return s == "Hello World!" }); t != "" {
		return t
	}
	for i, s := range strs {
		if s != "Problems identifying application." {
			continue
		}
		for _, k := range []int{i - 1, i + 1} {
			if k < 0 || k >= len(strs) {
				continue
			}
			t := strings.TrimSpace(strs[k])
			l := strings.ToLower(t)
			if t != "" && len(t) < 80 && !strings.Contains(t, "/") && !strings.Contains(l, "licen") && !strings.HasPrefix(l, "problems") {
				return t
			}
		}
	}
	return ""
}

// LeapFrogKind says what sort of LeapFrog app this is: "ebook", "game"
// or "other" (the tablet's own utilities, the reward store).
func (a *AndroidApp) LeapFrogKind() string {
	b, _ := a.ReadFile("AndroidManifest.xml")
	return lfKind(b)
}

// lfKind reads the content type an app's manifest declares.
func lfKind(manifest []byte) string {
	kind := "other"
	for _, s := range stringPool(manifest) {
		switch s {
		case "ebooks", "ebook", "e-book":
			return "ebook"
		case "learning-game", "jff-game", "game", "video", "learning-video":
			kind = "game"
		}
	}
	return kind
}

// LeapFrogEngine reports whether the app is built on an engine
// LeapFrogStart runs: LeapFrog's own, or Frima Studio's IceWave; others
// use Adobe AIR or other makers' engines.
func (a *AndroidApp) LeapFrogEngine() bool {
	if b, err := a.ReadFile("classes.dex"); err == nil && (isIceWaveDex(b) || isLFEngineDex(b) || isFirstPlayableDex(b)) {
		return true
	}
	for _, l := range a.Libraries() {
		if b := path.Base(l); b == "libnative-activity.so" || strings.HasPrefix(b, "libAP_") {
			return true
		}
	}
	return false
}

// isLFEngineDex reports whether an app's classes.dex has LeapFrog's
// activity with its native frame call: titles whose engine library has
// the title's own name (libStretchyMonkey2.so, libPPAD2.so) run like the
// rest.
func isLFEngineDex(dex []byte) bool {
	return bytes.Contains(dex, []byte("/LFMainActivity;")) && bytes.Contains(dex, []byte("naDrawFrame"))
}

// LeapFrogAppInfo describes a LeapFrog app file for the library without
// loading all of it.
type LeapFrogAppInfo struct {
	Package, Title, Version string
	Kind                    string // "game", "ebook" or "other"
	Engine                  bool   // LeapFrog's own engine (it can run)
	Icon                    []byte // PNG
	nativeActivity          bool
}

// ReadLeapFrogAppInfo reads an .apk's name, kind and picture.
func ReadLeapFrogAppInfo(p string) (LeapFrogAppInfo, error) {
	var info LeapFrogAppInfo
	z, err := zip.OpenReader(p)
	if err != nil {
		return info, err
	}
	defer z.Close()
	read := func(f *zip.File) []byte {
		r, err := f.Open()
		if err != nil {
			return nil
		}
		defer r.Close()
		b, _ := io.ReadAll(io.LimitReader(r, 64<<20))
		return b
	}
	var icon, large, preview, page *zip.File
	for _, f := range z.File {
		n := f.Name
		switch {
		case n == "AndroidManifest.xml":
			b := read(f)
			info.Kind = lfKind(b)
			info.nativeActivity = slices.Contains(stringPool(b), "android.app.lib_name")
			info.Package, info.Version, _ = manifestInfo(b)
		case n == "resources.arsc":
			info.Title = lfTitle(read(f))
		case strings.HasPrefix(n, "lib/armeabi"):
			if b := path.Base(n); b == "libnative-activity.so" || strings.HasPrefix(b, "libAP_") {
				info.Engine = true
			}
		case n == "classes.dex":
			if b := read(f); isIceWaveDex(b) || isLFEngineDex(b) || isFirstPlayableDex(b) {
				info.Engine = true
			}
		case strings.HasPrefix(n, "res/drawable") && path.Base(n) == "ic_launcher.png":
			if icon == nil || f.UncompressedSize64 > icon.UncompressedSize64 {
				icon = f
			}
		case !strings.HasPrefix(n, "assets/") || !strings.HasSuffix(strings.ToLower(n), ".png"):
		case path.Base(n) == "ic_launcher.png":
			if icon == nil || f.UncompressedSize64 > icon.UncompressedSize64 {
				icon = f
			}
		case path.Base(n) == "Large_Icon.png" || path.Base(n) == "Game_Icon.png":
			if large == nil || f.UncompressedSize64 > large.UncompressedSize64 {
				large = f
			}
		case path.Base(n) == "PreviewImage.png":
			preview = f
		case strings.Contains(n, "/IMAGE_FILES/") && strings.HasSuffix(n, "_01.png"):
			page = f // an e-book's cover
		}
	}
	if info.Package == "" {
		return info, errors.New(path.Base(p) + " is not an Android app")
	}
	if strings.HasPrefix(info.Package, "com.vtech.innotab.") {
		innoTabInfo(&info)
		info.Engine = info.nativeActivity
	}
	for _, f := range []*zip.File{icon, large, preview, page} {
		if f != nil {
			info.Icon = read(f)
			break
		}
	}
	if info.Title == "" {
		info.Title = info.Package[strings.LastIndexByte(info.Package, '.')+1:]
	}
	return info, nil
}

// The app's LFProfileManager (the tablet's player profiles): one player,
// the tablet set to US English.
func init() {
	javaMethods["*.getSystemLocale()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("en-us") }
	javaMethods["*.getActiveProfile()I"] = func(c *jcall) uint64 { return 0 }
	javaMethods["*.getActiveProfileUntranslated()I"] = func(c *jcall) uint64 { return 0 }
	javaMethods["*.getProfileGrade(I)I"] = func(c *jcall) uint64 { return uint64(lfGrade) }
	// LFWireless (two tablets racing over Wi-Fi): no network here, the
	// tablet's own address only
	javaMethods["*.getLocalWirelessAddress()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("192.168.1.2") }
	javaMethods["*.getBroadcastAddress()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("192.168.1.255") }
	javaMethods["*.getMatchedMilestones(ILjava/lang/String;)Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("") }
	javaMethods["*.getUnlockedMicroMods(ILjava/lang/String;)Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("") }
	javaMethods["*.getAllMilestones(I)Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("") }
}

// die() is how LeapFrog's engine asks its activity to close (the app's
// own Exit, or Home): the app has ended.
func init() {
	javaMethods["com/unity3d/player/UnityPlayerActivity.die()V"] = func(c *jcall) uint64 {
		if c.m.Android != nil && c.m.Android.IsLeapFrogApp() {
			c.m.stop("the app exited (0)")
		}
		return 0
	}
}

var lfGrade = 1

// lfProductID is the product id in a LeapFrog package name
// (com.leapfrog.ANDS.app.x001B0099.AP_LAP1: 0x001B0099).
func lfProductID(pkg string) string {
	for _, p := range strings.Split(pkg, ".") {
		if len(p) == 9 && p[0] == 'x' {
			return "0x" + p[1:]
		}
	}
	return ""
}
