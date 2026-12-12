package ios

import (
	"bytes"
	"errors"
	"time"
)

// Frima Studio's IceWave engine, which a few of LeapFrog's tablet games
// are made with (Alphabet Stew and the other "EIT" titles): one native
// library whose exported Java_com_frimastudio_IceWaveActivity_* functions
// the game's activity calls. EngineInit once the GL surface is up,
// EngineUpdate once a frame (it draws, GLES 2), EngineTouchDown/Move/Up
// with a finger id and the point, and EngineSendButtons with a button
// word. Hopper stands in for the activity.

const iwClass = "com/frimastudio/IceWaveActivity"

// isIceWaveDex reports whether an app's classes.dex has IceWave's activity.
func isIceWaveDex(dex []byte) bool {
	return bytes.Contains(dex, []byte("Lcom/frimastudio/IceWaveActivity;"))
}

// isIceWave reports whether the loaded app is an IceWave game.
func (m *Machine) isIceWave() bool {
	return m.LibSymbol("Java_com_frimastudio_IceWaveActivity_EngineInit") != 0
}

// iwCall calls one of the engine's exported entry points.
func (m *Machine) iwCall(name string, args ...uint32) uint32 {
	if m.Halt != "" {
		return 0
	}
	fn := m.LibSymbol("Java_com_frimastudio_IceWaveActivity_" + name)
	if fn == 0 {
		return 0
	}
	r, _ := m.Call(fn, append([]uint32{m.jni.env, m.lfAct}, args...)...)
	return r
}

// iceWaveStart starts an IceWave game: constructors, JNI_OnLoad, the GL
// surface (ES 2), then the engine as the activity's surface callbacks
// start it.
func (m *Machine) iceWaveStart() error {
	m.iw = true
	m.RunInitialisers()
	if jl := m.LibSymbol("JNI_OnLoad"); jl != 0 {
		m.Call(jl, m.jni.vm, 0)
	}
	if m.Halt != "" {
		return errors.New(m.Halt)
	}
	m.lfAct = m.jni.ref(&jobj{cls: iwClass})
	m.lfMakeContext(2)
	m.startGPUFor(2)
	// onSurfaceCreated, then onSurfaceChanged (the last number is the
	// screen's density in dots an inch)
	m.iwCall("EngineResizeScreen", uint32(m.egl.surfW), uint32(m.egl.surfH), 160)
	m.iwCall("EngineInit", 1)
	m.iwCall("EngineResizeScreen", uint32(m.egl.surfW), uint32(m.egl.surfH), 160)
	m.iwCall("EngineOnResume", 0)
	if m.Halt != "" {
		return errors.New(m.Halt)
	}
	return nil
}

// iceWaveStep runs one frame: EngineUpdate draws it, then the swap.
func (m *Machine) iceWaveStep(dt time.Duration) bool {
	if m.Halt != "" {
		return false
	}
	m.advance(min(max(int64(dt.Seconds()*tickRate+0.5), tickRate/240), tickRate/15))
	m.runJavaQueue()
	t0 := time.Now()
	f0 := m.frames
	m.iwCall("EngineUpdate")
	if m.frames == f0 && m.Halt == "" {
		m.importFn("_eglSwapBuffers")(m)
	}
	m.runThreads(300000)
	m.runThreadsFor(t0, max(min(dt, time.Second/60)*3/4, time.Since(t0)*2))
	m.mixFrame()
	return m.Halt == ""
}

// iceWaveTouch passes one finger's touch at x, y in the surface's pixels.
func (m *Machine) iceWaveTouch(kind int, x, y float64) {
	// the engine's points count up from the bottom of the screen (it
	// turns a landscape tablet's points round itself only for the
	// orientations it knows)
	xi, yi := uint32(int32(x)), uint32(int32(float64(m.egl.surfH)-y))
	switch kind {
	case 0:
		m.iwCall("EngineTouchDown", 0, xi, yi)
	case 1:
		m.iwCall("EngineTouchMove", 0, xi, yi)
	default:
		m.iwCall("EngineTouchUp", 0, xi, yi)
	}
}

// iceWaveButton: Back is the engine's back button; the others go into the
// button word EngineSendButtons takes (the tablet's: the Brio bits).
func (m *Machine) iceWaveButton(name string, down bool, dir int) {
	bit := map[string]uint32{"A": 0x10, "B": 0x20, "Hint": 0x200, "Pause": 0x100}[name]
	switch name {
	case "Back":
		if down {
			m.iwCall("EngineBackButton")
		}
		return
	case "Joystick":
		m.iwButtons &^= 0xf
		if down {
			m.iwButtons |= uint32(dir) & 0xf
		}
	default:
		if down {
			m.iwButtons |= bit
		} else {
			m.iwButtons &^= bit
		}
	}
	m.iwCall("EngineSendButtons", m.iwButtons)
}

// iwSound is one of JavaSoundManager's sounds or clips: a file player
// mixed like OpenSL's.
func (m *Machine) iwSound(p string, loop bool) int32 {
	a := m.Android
	if a == nil {
		return 0
	}
	var b []byte
	for _, name := range []string{"assets/" + p, "assets/sound/" + p, p} {
		if d, err := a.ReadFile(name); err == nil {
			b = d
			break
		}
	}
	if b == nil {
		if d, ok := m.androidFile(p); ok {
			b = d
		}
	}
	if b == nil {
		m.logOnce("icewave: sound not found " + p)
		return 0
	}
	m.iwNext++
	o := &slObject{kind: "player", itfs: map[string]uint32{}, vol: 1, id: 0x7000 + uint32(m.iwNext), file: decodeSLFile(b), loop: loop}
	if m.iwSounds == nil {
		m.iwSounds = map[int32]*slObject{}
	}
	m.iwSounds[m.iwNext] = o
	m.mix().addPull(o.id, func(n int, buf []float32) { m.slRender(o, n, buf) })
	return m.iwNext
}

func init() {
	const sm = "com/frimastudio/JavaSoundManager."
	const ei = "com/frimastudio/ExternalInterface."
	snd := func(c *jcall) *slObject { return c.m.iwSounds[c.Int(0)] }
	play := func(o *slObject) {
		if o != nil {
			o.frame, o.lastPos, o.ended, o.paused, o.playing = 0, 0, false, false, true
		}
	}
	stop := func(o *slObject) {
		if o != nil {
			o.playing, o.paused = false, false
		}
	}
	javaMethods[sm+"LoadSound(Ljava/lang/String;)I"] = func(c *jcall) uint64 { return uint64(uint32(c.m.iwSound(c.Str(0), false))) }
	javaMethods[sm+"CreateClip(Ljava/lang/String;Z)I"] = func(c *jcall) uint64 {
		return uint64(uint32(c.m.iwSound(c.Str(0), c.Bool(1))))
	}
	javaMethods[sm+"IsSoundLoaded(I)Z"] = func(c *jcall) uint64 {
		if snd(c) != nil {
			return 1
		}
		return 0
	}
	javaMethods[sm+"IsPlaying(I)Z"] = func(c *jcall) uint64 {
		if o := snd(c); o != nil {
		}
		if o := snd(c); o != nil && o.playing {
			return 1
		}
		return 0
	}
	// PlaySound(sound, volume, loop): the stream is the sound itself
	javaMethods[sm+"PlaySound(III)I"] = func(c *jcall) uint64 {
		o := snd(c)
		play(o)
		if o != nil {
			o.loop = c.Int(2) != 0
		}
		return uint64(uint32(c.Int(0)))
	}
	javaMethods[sm+"PlayClip(IZ)V"] = func(c *jcall) uint64 {
		if o := snd(c); o != nil {
			if o.paused && !o.ended {
				o.paused, o.playing = false, true
			} else {
				play(o)
			}
			o.loop = c.Bool(1)
		}
		return 0
	}
	for _, n := range []string{"StopSound(I)V", "StopClip(I)V"} {
		javaMethods[sm+n] = func(c *jcall) uint64 { stop(snd(c)); return 0 }
	}
	for _, n := range []string{"PauseSound(I)V", "PauseClip(I)V"} {
		javaMethods[sm+n] = func(c *jcall) uint64 {
			if o := snd(c); o != nil && o.playing {
				o.playing, o.paused = false, true
			}
			return 0
		}
	}
	for _, n := range []string{"ResumeSound(I)V", "ResumeClip(I)V"} {
		javaMethods[sm+n] = func(c *jcall) uint64 {
			if o := snd(c); o != nil && o.paused {
				o.playing, o.paused = true, false
			}
			return 0
		}
	}
	javaMethods[sm+"DeleteClip(I)V"] = func(c *jcall) uint64 {
		if o := snd(c); o != nil {
			stop(o)
			c.m.mix().removePull(o.id)
			delete(c.m.iwSounds, c.Int(0))
		}
		return 0
	}
	javaMethods[sm+"SetLooping(IZ)V"] = func(c *jcall) uint64 {
		if o := snd(c); o != nil {
			o.loop = c.Bool(1)
		}
		return 0
	}
	javaMethods[sm+"SetVolume(IFF)V"] = func(c *jcall) uint64 {
		if o := snd(c); o != nil {
			o.vol = (c.Float(1) + c.Float(2)) / 2
		}
		return 0
	}
	javaMethods[sm+"SeekTo(II)V"] = func(c *jcall) uint64 {
		if o := snd(c); o != nil && o.file != nil {
			if s := o.file.sound(); s != nil {
				o.frame = float64(c.Int(1)) * float64(s.Rate) / 1000
			}
		}
		return 0
	}
	javaMethods[sm+"PauseAllAudio()V"] = func(c *jcall) uint64 {
		for _, o := range c.m.iwSounds {
			if o.playing {
				o.playing, o.paused = false, true
			}
		}
		return 0
	}
	javaMethods[sm+"ResumeAllAudio()V"] = func(c *jcall) uint64 {
		for _, o := range c.m.iwSounds {
			if o.paused && !o.ended {
				o.playing, o.paused = true, false
			}
		}
		return 0
	}
	for _, n := range []string{"InitSounds(I)V", "SetSFXVolume(I)V", "CleanSounds()V", "AddPauseException(I)V"} {
		javaMethods[sm+n] = func(c *jcall) uint64 { return 0 }
	}
	javaMethods[ei+"GetAssetManager()Ljava/lang/Object;"] = func(c *jcall) uint64 {
		return c.New(&jobj{cls: "android/content/res/AssetManager"})
	}
	javaMethods[ei+"GetDocumentPath()Ljava/lang/String;"] = func(c *jcall) uint64 {
		return c.Str2(c.m.Android.dataDir() + "/files")
	}
	javaMethods[ei+"GetCachePath()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2(c.m.Android.cacheDir()) }
	javaMethods[ei+"GetMainObbPath()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("") }
	javaMethods[ei+"GetAppLabel()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2(c.m.Android.Package) }
	javaMethods[ei+"IsDeviceOnline()Z"] = func(c *jcall) uint64 { return 0 }
	javaMethods[ei+"IsRunningOnEmulator()Z"] = func(c *jcall) uint64 { return 0 }
	javaMethods[ei+"GetAccelerometerAvailable()Z"] = func(c *jcall) uint64 { return 0 }
	javaMethods[ei+"GetGyroscopeAvailable()Z"] = func(c *jcall) uint64 { return 0 }
	javaMethods[ei+"CanOpenURL(Ljava/lang/String;)Z"] = func(c *jcall) uint64 { return 0 }
}
