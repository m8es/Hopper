package emu

import (
	"os"

	"leapemu/systems/lf1000"
	"leapemu/systems/lf2000"
)

// SetGLThread says whether the LeapPad2, the Didj and the Leapster
// Explorer fill their 3D graphics on a second core (gles.SetAsync), from
// the next game started: Settings' "Draw 3D on a second core". The pixels
// are the same either way; it takes work off the core that runs the
// console, for slower PCs. HOPPER_GLTHREAD=0 or =1 overrides it.
func SetGLThread(on bool) {
	switch os.Getenv("HOPPER_GLTHREAD") {
	case "0":
		on = false
	case "1":
		on = true
	}
	lf2000.GLThread, lf1000.GLThread = on, on
}
