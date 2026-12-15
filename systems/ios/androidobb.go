package ios

import (
	"io"
	"regexp"
)

// unityUsesOBB finds Unity's "the game's files are in an OBB" setting.
var unityUsesOBB = regexp.MustCompile(`(?i)<bool name="useObb">\s*true\s*</bool>`)

// MissingOBB is true for a Unity game built to keep most of its files in
// an OBB expansion file (its settings.xml says useObb) when none came with
// it: neither inside an .xapk nor beside the .apk. Such a game starts on
// its first scene and then fails as soon as it needs what the OBB holds
// (Blaze stopped on its first loading screen).
func (a *AndroidApp) MissingOBB() bool {
	if len(a.obbs) > 0 || a.apk == nil {
		return false
	}
	for _, zf := range a.apk.File {
		if zf.Name != "assets/bin/Data/settings.xml" {
			continue
		}
		r, err := zf.Open()
		if err != nil {
			return false
		}
		b, _ := io.ReadAll(io.LimitReader(r, 1<<16))
		r.Close()
		return unityUsesOBB.Match(b)
	}
	return false
}

// OBBName is the name the game's main OBB file has (for telling an owner
// what to look for).
func (a *AndroidApp) OBBName() string {
	return "main." + itoa32(uint32(max(a.VersionCode, 1))) + "." + a.Package + ".obb"
}
