package ios

import (
	"bytes"
	"errors"
	"time"
)

// First Playable's engine ("Nitro"/DSLib), which a few of LeapFrog's
// tablet games are made with (Letter Factory Adventures: Letter Carnival,
// TMNT: Math in a Half-Shell, Paw Patrol): one native library exporting
// Java_com_firstplayable_android_* functions. The activity calls
// BaseActivity.NitroInit(base path, activity class, asset manager) and
// NitroMain once; its GLSurfaceView's renderer calls
// DSLibRenderer.nativeResize and then UpdateFrame once a frame (GLES 1);
// touches come as nativeBeginTouchEvent, one nativeAddTouchData per finger
// and nativeEndTouchEvent. Hopper stands in for that Java side.

const fpPkg = "com/firstplayable/android/"

// isFirstPlayableDex reports whether an app's classes.dex has the engine's
// activity.
func isFirstPlayableDex(dex []byte) bool {
	return bytes.Contains(dex, []byte("Lcom/firstplayable/android/DSLibRenderer;"))
}

// isFirstPlayable reports whether the loaded app is one of these games.
func (m *Machine) isFirstPlayable() bool {
	return m.LibSymbol("Java_com_firstplayable_android_BaseActivity_NitroInit") != 0
}

// fpCall calls one of the engine's exported functions (all static: the
// second argument is the class).
func (m *Machine) fpCall(cls, name string, args ...uint32) uint32 {
	if m.Halt != "" {
		return 0
	}
	fn := m.LibSymbol("Java_com_firstplayable_android_" + cls + "_" + name)
	if fn == 0 {
		return 0
	}
	r, _ := m.Call(fn, append([]uint32{m.jni.env, m.jni.class(fpPkg + cls)}, args...)...)
	return r
}

func (m *Machine) firstPlayableStart() error {
	m.fp = true
	m.RunInitialisers()
	for _, l := range m.libs {
		if jl, ok := l.Exports["JNI_OnLoad"]; ok {
			m.Call(jl, m.jni.vm, 0)
		}
	}
	if m.Halt != "" {
		return errors.New(m.Halt)
	}
	m.lfAct = m.Activity()
	m.lfMakeContext(1)
	str := m.jni.newString
	assets := m.jni.ref(&jobj{cls: "android/content/res/AssetManager"})
	m.fpCall("BaseActivity", "NitroInit", str(m.Android.dataDir()+"/files/"), str(fpPkg+"BaseActivity"), assets)
	m.fpCall("BaseActivity", "NitroMain")
	m.fpCall("DSLibRenderer", "nativeResize", uint32(m.egl.surfW), uint32(m.egl.surfH))
	m.fpCall("BaseActivity", "nativeResume")
	if m.Halt != "" {
		return errors.New(m.Halt)
	}
	return nil
}

func (m *Machine) firstPlayableStep(dt time.Duration) bool {
	if m.Halt != "" {
		return false
	}
	m.advance(min(max(int64(dt.Seconds()*tickRate+0.5), tickRate/240), tickRate/15))
	m.runJavaQueue()
	t0 := time.Now()
	f0 := m.frames
	m.fpCall("DSLibRenderer", "UpdateFrame")
	if m.fpVideoDone {
		m.fpVideoDone = false
		m.fpCall("VideoManager", "handleVideoComplete")
	}
	if m.frames == f0 && m.Halt == "" {
		m.importFn("_eglSwapBuffers")(m)
	}
	m.runThreads(300000)
	m.runThreadsFor(t0, max(min(dt, time.Second/60)*3/4, time.Since(t0)*2))
	m.xaPump()
	m.mixFrame()
	return m.Halt == ""
}

// firstPlayableTouch passes one finger. nativeAddTouchData(x, y, type,
// released): the activity's types are down 0, move 1, up 3 (cancel 4).
func (m *Machine) firstPlayableTouch(kind int, x, y float64) {
	typ, up := uint32(0), uint32(0)
	switch kind {
	case 1:
		typ = 1
	case 2:
		typ, up = 3, 1
	}
	m.fpCall("DSLibGLSurfaceView", "nativeBeginTouchEvent")
	m.fpCall("DSLibGLSurfaceView", "nativeAddTouchData", uint32(int32(x)), uint32(int32(y)), typ, up)
	m.fpCall("DSLibGLSurfaceView", "nativeEndTouchEvent")
}

func (m *Machine) firstPlayableButton(name string, down bool, dir int) {
	if name == "Back" && down {
		m.fpCall("BaseActivity", "handleBackButton")
	}
}

func init() {
	const ba = fpPkg + "BaseActivity."
	files := func(c *jcall) uint64 { return c.Str2(c.m.Android.dataDir() + "/files") }
	javaMethods[ba+"getBasePath()Ljava/lang/String;"] = files
	javaMethods[ba+"getDocBasePath()Ljava/lang/String;"] = files
	javaMethods[ba+"GetLocale()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("en_US") }
	javaMethods[ba+"setFrameTimeCap(I)V"] = func(c *jcall) uint64 { return 0 }
	javaMethods[fpPkg[:len(fpPkg)-len("android/")]+"lflib/LFUtils.usingLFUtils()Z"] = func(c *jcall) uint64 { return 0 }
	// videos are not shown: each ends at once (the engine waits for
	// VideoManager.handleVideoComplete)
	video := func(c *jcall) uint64 { c.m.fpVideoDone = true; return 0 }
	javaMethods[ba+"StartVideo(Ljava/lang/String;Z)V"] = video
	javaMethods[ba+"StartVideo(Ljava/lang/String;)V"] = video
	// sounds from the .apk's assets, by handle
	play := func(c *jcall) uint64 {
		m := c.m
		p := c.Str(0)
		h := m.iwSound(p, c.Int(2) != 0)
		if o := m.iwSounds[h]; o != nil {
			o.vol = c.Float(1)
			o.frame, o.ended, o.paused, o.playing = 0, false, false, true
		}
		return uint64(uint32(h))
	}
	for _, cls := range []string{ba, fpPkg + "JavaSound."} {
		javaMethods[cls+"PlayAPKSound(Ljava/lang/String;FIZ)I"] = play
		javaMethods[cls+"PlayAPKMusic(Ljava/lang/String;FIZ)I"] = func(c *jcall) uint64 {
			m := c.m
			if o := m.iwSounds[m.fpMusic]; o != nil {
				o.playing = false
			}
			h := play(c)
			m.fpMusic = int32(h)
			return h
		}
		javaMethods[cls+"IsSoundPlaying(I)I"] = func(c *jcall) uint64 {
			if o := c.m.iwSounds[c.Int(0)]; o != nil && o.playing && !o.file.failed() {
				return 1
			}
			return 0
		}
		javaMethods[cls+"IsMusicPlaying()I"] = func(c *jcall) uint64 {
			if o := c.m.iwSounds[c.m.fpMusic]; o != nil && o.playing && !o.file.failed() {
				return 1
			}
			return 0
		}
		javaMethods[cls+"StopSound(I)V"] = func(c *jcall) uint64 {
			if o := c.m.iwSounds[c.Int(0)]; o != nil {
				o.playing = false
			}
			return 0
		}
		javaMethods[cls+"StopMusic()V"] = func(c *jcall) uint64 {
			if o := c.m.iwSounds[c.m.fpMusic]; o != nil {
				o.playing = false
			}
			return 0
		}
		javaMethods[cls+"SetSoundVolume(IF)V"] = func(c *jcall) uint64 {
			if o := c.m.iwSounds[c.Int(0)]; o != nil {
				o.vol = c.Float(1)
			}
			return 0
		}
	}
}
