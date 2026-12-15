package ios

import (
	"archive/zip"
	"bytes"
	"testing"
)

// A Unity game whose settings say its files are in an OBB is missing it
// when none came with it; one that keeps them in its .apk is not.
func TestMissingOBB(t *testing.T) {
	apk := func(settings string) *zip.Reader {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		f, _ := w.Create("assets/bin/Data/settings.xml")
		f.Write([]byte(settings))
		w.Close()
		r, _ := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
		return r
	}
	split := `<settings><integer name="splash_mode">1</integer><bool name="useObb">True</bool></settings>`
	whole := `<settings><integer name="splash_mode">1</integer></settings>`
	if a := (&AndroidApp{apk: apk(split), obbs: map[string][]byte{}}); !a.MissingOBB() {
		t.Error("a split game with no OBB: not reported missing")
	}
	if a := (&AndroidApp{apk: apk(split), obbs: map[string][]byte{"/sdcard/x.obb": {1}}}); a.MissingOBB() {
		t.Error("a split game with its OBB: reported missing")
	}
	if a := (&AndroidApp{apk: apk(whole), obbs: map[string][]byte{}}); a.MissingOBB() {
		t.Error("a game whole in its .apk: reported missing")
	}
	a := &AndroidApp{Package: "com.fisherprice.smartcycleblazeGoogle", VersionCode: 15}
	if n := a.OBBName(); n != "main.15.com.fisherprice.smartcycleblazeGoogle.obb" {
		t.Errorf("OBBName %q", n)
	}
}
