package ui

import (
	"fmt"
	"strconv"
	"time"
)

// volumeSteps are the volumes offered, in percent.
var volumeSteps = []int{10, 25, 50, 75, 100, 125, 150, 200, 300, 400}

// The Settings page offers fewer: every console's volume.
func volumeNames() []string {
	var n []string
	for _, v := range []int{25, 50, 75, 100, 150, 200, 300} {
		n = append(n, strconv.Itoa(v)+"%")
	}
	return n
}

// volumeIndex is the Settings choice showing v.
func volumeIndex(v int) int {
	for i, s := range []int{25, 50, 75, 100, 150, 200, 300} {
		if s >= v {
			return i
		}
	}
	return 6
}

func (a *App) masterVolume() int {
	if a.Set.Volume <= 0 {
		return 100
	}
	return a.Set.Volume
}

// consoleVolume is the running console's own volume, in percent.
func (a *App) consoleVolume() int {
	if v, ok := a.Set.Volumes[a.runSys]; ok && v > 0 {
		return v
	}
	return 100
}

// gain is what the sound is multiplied by, in percent.
func (a *App) gain() int { return a.masterVolume() * a.consoleVolume() / 100 }

// stepVolume moves the running console's own volume one step up or down.
func (a *App) stepVolume(dir int) {
	if a.runSys == "" {
		return
	}
	cur, i := a.consoleVolume(), 0
	for i < len(volumeSteps)-1 && volumeSteps[i] < cur {
		i++
	}
	i = max(0, min(len(volumeSteps)-1, i+dir))
	if a.Set.Volumes == nil {
		a.Set.Volumes = map[string]int{}
	}
	a.Set.Volumes[a.runSys] = volumeSteps[i]
	a.save()
	a.volShownAt = time.Now()
}

// applyGain scales 16-bit little-endian samples by pct percent, clipping.
func applyGain(b []byte, pct int) {
	if pct == 100 {
		return
	}
	for i := 0; i+1 < len(b); i += 2 {
		v := int(int16(uint16(b[i])|uint16(b[i+1])<<8)) * pct / 100
		v = max(-32768, min(32767, v))
		b[i], b[i+1] = byte(v), byte(v>>8)
	}
}

// drawVolume draws the play window's volume control ending at x: a minus
// button, the running console's volume and a plus button. It returns its
// width.
func (a *App) drawVolume(c *Canvas, right, y int) int {
	label := fmt.Sprintf("%d%%", a.consoleVolume())
	bw := a.F.Strong.Width("+") + a.px(28)
	lw := a.F.Small.Width("Volume 400%") + a.px(8)
	w := 2*bw + lw + a.px(8)
	x := right - w
	a.button(c, x, y, bw, "-", false, func() { a.stepVolume(-1) })
	tx := x + bw + a.px(4)
	f := a.F.Small
	text := "Volume " + label
	col := Color(cMuted)
	if time.Since(a.volShownAt) < 2*time.Second {
		col = cInk
	}
	c.Text(f, tx+(lw-f.Width(text))/2, y+(a.px(38)-f.Height())/2, text, col)
	a.button(c, x+bw+lw+a.px(8), y, bw, "+", false, func() { a.stepVolume(1) })
	return w
}
