package emu

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/metrics"
	"strings"
	"sync"
	"time"
)

// dispStats counts, for hopper-gpu.log, how evenly a Smart Cycle game's
// pictures reach the screen: for each new picture, the monitor refreshes
// the one before it stayed up; how long the window took to draw; and the
// Go runtime's collection pauses. Uneven counts (3 3 3 2, or a 5 now and
// then at 240 Hz) are the stutter a player sees even at full speed.
type dispStats struct {
	lastTick  uint64
	hist      [9]int // refreshes a picture stayed up; [8]: 8 or more
	pictures  int
	locked    int
	paintN    int
	paintSum  time.Duration
	paintMax  time.Duration
	paintLate int // drawings longer than one refresh
	since     time.Time
	gc        []uint64 // the GC pause histogram at since
}

// PresentInfo, when set, says how the window puts pictures on the screen.
var PresentInfo func() string

// SoundInfo, when set, says how the sound output fared since it was last
// asked (for the "display:" lines).
var SoundInfo func() string

// newPicture notes a new picture going up at refresh tick (fmu held).
func (d *dispStats) newPicture(tick uint64, locked bool) {
	if d.lastTick != 0 && tick > d.lastTick {
		d.hist[min(int(tick-d.lastTick), 8)]++
	}
	d.lastTick = tick
	d.pictures++
	if locked {
		d.locked++
	}
}

// Painted is told by the window how long drawing the play window took,
// once a picture of the game was on it. Every 5 seconds what was counted
// goes to hopper-gpu.log for a Smart Cycle game.
func (s *Session) Painted(took time.Duration) {
	c := s.io
	if c == nil || c.droid == nil || c.lf {
		s.consolePainted(took)
		return
	}
	period := time.Duration(s.vb.period.Load())
	s.fmu.Lock()
	d := &c.disp
	d.paintN++
	d.paintSum += took
	d.paintMax = max(d.paintMax, took)
	if period > 0 && took > period {
		d.paintLate++
	}
	if d.since.IsZero() {
		d.since = time.Now()
		d.gc, _ = gcPauses()
	}
	var line string
	if el := time.Since(d.since); el >= 5*time.Second {
		counts, buckets := gcPauses()
		n, mx := uint64(0), 0.0
		for i, v := range counts {
			if i < len(d.gc) {
				v -= d.gc[i]
			}
			if n += v; v > 0 {
				mx = buckets[i+1]
			}
		}
		var b strings.Builder
		hz := 0.0
		if period > 0 {
			hz = float64(time.Second) / float64(period)
		}
		fmt.Fprintf(&b, "display: %.1f Hz, %d pictures in %.1fs (%d in step); refreshes each stayed up:", hz, d.pictures, el.Seconds(), d.locked)
		for i, v := range d.hist {
			if v > 0 {
				fmt.Fprintf(&b, " %dx%d", i, v)
			}
		}
		fmt.Fprintf(&b, "; drawing %.1f ms avg, %.1f max, %d over a refresh; GC %d pauses, longest %.2f ms",
			float64(d.paintSum)/float64(d.paintN)/1e6, float64(d.paintMax)/1e6, d.paintLate, n, mx*1e3)
		if s.vb.dwmCount != 0 {
			b.WriteString("; refreshes counted by the compositor")
		} else {
			b.WriteString("; refreshes counted by time")
		}
		if PresentInfo != nil {
			b.WriteString("; " + PresentInfo())
		}
		if SoundInfo != nil {
			b.WriteString("; " + SoundInfo())
		}
		line = b.String()
		*d = dispStats{lastTick: d.lastTick, since: time.Now(), gc: counts}
	}
	s.fmu.Unlock()
	if line != "" && c.m != nil && c.m.GPULog != nil {
		c.m.GPULog(line)
	}
}

// gcPauses is Go's histogram of the times it has stopped the program
// to collect: the counts, and the buckets' edges in seconds.
func gcPauses() ([]uint64, []float64) {
	sm := []metrics.Sample{{Name: "/sched/pauses/total/gc:seconds"}}
	metrics.Read(sm)
	if sm[0].Value.Kind() != metrics.KindFloat64Histogram {
		return nil, nil
	}
	h := sm[0].Value.Float64Histogram()
	return append([]uint64(nil), h.Counts...), h.Buckets
}

// consoleDisp is dispStats for the consoles (every session but the
// Android and iOS apps, which count their own in Painted): a picture is
// counted when its frame is finished (frameDone), and every 5 seconds a
// "display:" line goes to hopper-gpu.log, which then shows whether the
// pictures stayed up for even numbers of refreshes.
type consoleDisp struct {
	mu    sync.Mutex
	d     dispStats
	lines int
}

// consolePicture counts a finished frame (frameDone).
func (s *Session) consolePicture() {
	if s.io != nil {
		return
	}
	tick := s.vb.tick.Load()
	if tick == 0 {
		return // the window isn't counting refreshes
	}
	_, locked := s.refreshesPerFrame(time.Second / 60)
	s.cdisp.mu.Lock()
	s.cdisp.d.newPicture(tick, locked)
	s.cdisp.mu.Unlock()
}

func (s *Session) consolePainted(took time.Duration) {
	period := time.Duration(s.vb.period.Load())
	cd := &s.cdisp
	cd.mu.Lock()
	d := &cd.d
	d.paintN++
	d.paintSum += took
	d.paintMax = max(d.paintMax, took)
	if period > 0 && took > period {
		d.paintLate++
	}
	if d.since.IsZero() {
		d.since = time.Now()
	}
	var line string
	if el := time.Since(d.since); el >= 5*time.Second && d.pictures > 0 {
		var b strings.Builder
		hz := 0.0
		if period > 0 {
			hz = float64(time.Second) / float64(period)
		}
		fmt.Fprintf(&b, "display: %.1f Hz, %d pictures in %.1fs (%d in step); refreshes each stayed up:", hz, d.pictures, el.Seconds(), d.locked)
		for i, v := range d.hist {
			if v > 0 {
				fmt.Fprintf(&b, " %dx%d", i, v)
			}
		}
		fmt.Fprintf(&b, "; drawing %.1f ms avg, %.1f max, %d over a refresh; speed %.3f", float64(d.paintSum)/float64(d.paintN)/1e6, float64(d.paintMax)/1e6, d.paintLate, s.Speed())
		if PresentInfo != nil {
			b.WriteString("; " + PresentInfo())
		}
		if SoundInfo != nil {
			b.WriteString("; " + SoundInfo())
		}
		line = b.String()
		*d = dispStats{lastTick: d.lastTick, since: time.Now()}
	}
	first := cd.lines == 0
	if line != "" {
		cd.lines++
	}
	n := cd.lines
	cd.mu.Unlock()
	if line != "" && n <= 2000 {
		appendGPULog(line, first)
	}
}

// appendGPULog adds a line to hopper-gpu.log beside the program (a new
// log, headed "console started", with the first line).
func appendGPULog(line string, first bool) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	path := filepath.Join(filepath.Dir(exe), "hopper-gpu.log")
	if first {
		os.WriteFile(path, []byte(time.Now().Format("2006-01-02 15:04:05")+" console started\r\n"), 0o644)
	}
	if f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		f.WriteString(line + "\r\n")
		f.Close()
	}
}
