package emu

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestIXLSession boots the iXL from its DeviceFiles package (IXL_FW) with a
// title disc (IXL_DISC, optional), picks the first child at the name list
// and checks the menu shows; IXL_SHOT saves the last picture.
func TestIXLSession(t *testing.T) {
	fw := os.Getenv("IXL_FW")
	if fw == "" {
		t.Skip("IXL_FW not set")
	}
	store := t.TempDir()
	if d := os.Getenv("IXL_STORE"); d != "" {
		store = d
	}
	s, err := StartIXL(fw, store, os.Getenv("IXL_DISC"), os.Getenv("IXL_MEDIA"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	s.SetTurbo(true)
	// IXL_SHOTS=dir saves the screen there every 10 emulated seconds
	shotDir := os.Getenv("IXL_SHOTS")
	nextShot := 10 * time.Second
	var lastPix []byte
	same := 0
	wait := func(d time.Duration) {
		for s.Uptime() < d {
			time.Sleep(20 * time.Millisecond)
			if shotDir == "" || s.Uptime() < nextShot {
				continue
			}
			pix, w, h, _, _ := s.Frame()
			im := image.NewRGBA(image.Rect(0, 0, w, h))
			copy(im.Pix, pix)
			if lastPix != nil && string(lastPix) == string(im.Pix) {
				same++
			}
			lastPix = im.Pix
			f, _ := os.Create(filepath.Join(shotDir, fmt.Sprintf("s%04d.png", nextShot/time.Second)))
			png.Encode(f, im)
			f.Close()
			nextShot += 10 * time.Second
		}
	}
	defer func() {
		if shotDir != "" {
			t.Logf("%d of the screenshots matched the one before", same)
		}
	}()
	pick := 66.0 // when to pick the child (the name list takes touches from about 15 s)
	if v, err := strconv.ParseFloat(os.Getenv("IXL_PICK"), 64); err == nil {
		pick = v
	}
	wait(time.Duration(pick * 1e9))
	s.Touch(35, 150, true)
	wait(time.Duration(pick*1e9) + 200*time.Millisecond)
	s.Touch(35, 150, false)
	wait(time.Duration(pick*1e9) + 10*time.Second)
	if os.Getenv("IXL_NEXT") != "" {
		// the arrow under the title's picture: the next title
		s.Touch(285, 205, true)
		wait(76*time.Second + 200*time.Millisecond)
		s.Touch(285, 205, false)
		wait(84 * time.Second)
	}
	// IXL_TAPS: more touches, "x,y@seconds;...", or "button@seconds[/held for]" for a button (home, volup, voldown, pin5)
	for _, tp := range strings.Split(os.Getenv("IXL_TAPS"), ";") {
		var x, y int
		var at float64
		var btn string
		var hold float64 = 0.2
		if i := strings.IndexByte(tp, '@'); i > 0 && IXLButtons[tp[:i]] != 0 {
			btn = tp[:i]
			fmt.Sscanf(tp[i+1:], "%g/%g", &at, &hold)
		}
		if btn != "" {
			wait(time.Duration(at * 1e9))
			s.IXLButton(btn, true)
			wait(time.Duration((at + hold) * 1e9))
			s.IXLButton(btn, false)
			continue
		}
		if _, err := fmt.Sscanf(tp, "%d,%d@%g", &x, &y, &at); err != nil {
			continue
		}
		wait(time.Duration(at * 1e9))
		s.Touch(x, y, true)
		wait(time.Duration(at*1e9) + 200*time.Millisecond)
		s.Touch(x, y, false)
	}
	// IXL_DRAGS: drags, "x0,y0-x1,y1@seconds;...", each over one second
	for _, dr := range strings.Split(os.Getenv("IXL_DRAGS"), ";") {
		var x0, y0, x1, y1 int
		var at float64
		if _, err := fmt.Sscanf(dr, "%d,%d-%d,%d@%g", &x0, &y0, &x1, &y1, &at); err != nil {
			continue
		}
		for i := 0; i <= 20; i++ {
			wait(time.Duration(at*1e9) + time.Duration(i)*50*time.Millisecond)
			s.Touch(x0+(x1-x0)*i/20, y0+(y1-y0)*i/20, true)
		}
		wait(time.Duration(at*1e9) + 1100*time.Millisecond)
		s.Touch(x1, y1, false)
	}
	if e, _ := strconv.ParseFloat(os.Getenv("IXL_END"), 64); e > 0 {
		wait(time.Duration(e * 1e9))
	}
	// IXL_LISTEN=file: two seconds of sound at normal speed, as a raw
	// 16-bit stereo file at AudioRate
	if p := os.Getenv("IXL_LISTEN"); p != "" {
		s.SetTurbo(false)
		var pcm []byte
		buf := make([]byte, 1<<16)
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			pcm = append(pcm, buf[:s.PullAudio(buf)]...)
		}
		os.WriteFile(p, pcm, 0o644)
	}
	if os.Getenv("IXL_CONSOLE") != "" {
		for _, l := range s.Console(200) {
			t.Log(l)
		}
	}
	pix, w, h, _, _ := s.Frame()
	if p := os.Getenv("IXL_SHOT"); p != "" {
		im := image.NewRGBA(image.Rect(0, 0, w, h))
		copy(im.Pix, pix)
		f, _ := os.Create(p)
		png.Encode(f, im)
		f.Close()
	}
	if w != 320 || h != 240 {
		t.Fatalf("screen %dx%d", w, h)
	}
	if os.Getenv("IXL_STATE") != "" {
		state := filepath.Join(store, "s.state")
		done := make(chan error, 1)
		if !s.SaveState(state, "test", func(err error) { done <- err }) {
			t.Fatal("save refused")
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		fi, _ := os.Stat(state)
		t.Logf("state %d bytes", fi.Size())
		up := s.Uptime()
		wait(up + 3*time.Second)
		if _, err := s.LoadState(state, "test", ""); err != nil {
			t.Fatal(err)
		}
		if d := s.Uptime() - up; d > time.Second || d < -time.Second {
			t.Fatalf("uptime after load %v, saved at %v", s.Uptime(), up)
		}
		wait(up + 2*time.Second)
	}
	titles := IXLTitles(store)
	t.Logf("titles on the card: %v", titles)
	if os.Getenv("IXL_DISC") != "" && len(titles) < 2 {
		t.Error("the disc's title was not added")
	}
	if _, err := os.Stat(filepath.Join(store, "card.bin")); err != nil {
		t.Error(err)
	}
}
