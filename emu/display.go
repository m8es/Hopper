package emu

import (
	"fmt"
	"runtime/metrics"
	"strings"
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
