package ios

// LeapFrog's engine shows its videos through a texture: the activity's
// createVideoSurface(texture) wraps the texture in a SurfaceTexture and
// returns a Surface on it, which the engine gives OpenMAX AL as the
// player's window. When the SurfaceTexture has a new picture the activity
// calls naOnVideoFrameAvailable; the engine then, on its GL thread, calls
// updateVideoTexture (SurfaceTexture.updateTexImage) and draws the texture
// (GL_TEXTURE_EXTERNAL_OES) into its own. Here the player's frames come
// from the host's decoder (openmaxal.go) and updateVideoTexture copies the
// latest one into the texture.

type lfVideo struct {
	tex  uint32 // the texture createVideoSurface was given
	pix  []byte // the newest frame, RGBA, and its size
	w, h int
	new  bool // pix not yet copied into the texture
}

func init() {
	javaMethods["*.createVideoSurface(I)Landroid/view/Surface;"] = func(c *jcall) uint64 {
		c.m.lfVideo.tex = uint32(c.Int(0))
		return c.New(&jobj{cls: "android/view/Surface"})
	}
	// ()V in some titles, ()I (0, or -1 on an exception) in others
	update := func(c *jcall) uint64 {
		v := &c.m.lfVideo
		if v.new && v.tex != 0 && c.m.glTexImage != nil {
			v.new = false
			c.m.glTexImage(v.tex, v.pix, v.w, v.h)
		}
		return 0
	}
	javaMethods["*.updateVideoTexture()V"] = update
	javaMethods["*.updateVideoTexture()I"] = update
}

// lfVideoFrame hands the engine a decoded frame.
func (m *Machine) lfVideoFrame(rgba []byte, w, h int) {
	v := &m.lfVideo
	if v.tex == 0 || m.lfAct == 0 {
		return
	}
	v.pix, v.w, v.h, v.new = append([]byte(nil), rgba...), w, h, true
	m.lfCall("naOnVideoFrameAvailable()V")
}
