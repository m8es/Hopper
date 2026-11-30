// playtest runs a real-time session the way the Windows program does (pacing,
// adaptive processor speed, sound being drained at the sound card's rate) and
// prints, every few seconds, how evenly the tablet ran.
//
//	playtest <appdir> <total secs> "<secs>:x,y@@..." [cartridge file]
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"leapemu/emu"
	"leapemu/firmware"
)

func main() {
	dir := os.Args[1]
	var total float64
	fmt.Sscanf(os.Args[2], "%g", &total)
	type tap struct {
		at   float64
		x, y int
	}
	var taps []tap
	for _, p := range strings.Split(os.Args[3], "@@") {
		var t tap
		if n, _ := fmt.Sscanf(p, "%g:%d,%d", &t.at, &t.x, &t.y); n == 3 {
			taps = append(taps, t)
		}
	}
	fw, err := firmware.LoadDir(dir + "/Firmware/LeapPad2")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	s, err := emu.Start(fw, emu.Options{StoragePath: dir + "/Storage/LeapPad2/internal-storage.nand"})
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	if v := os.Getenv("HD"); v != "" {
		s.SetHD(int(v[0] - '0'))
	}
	if len(os.Args) > 4 {
		if err := s.InsertCart(os.Args[4]); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	}
	// Drain sound exactly as a sound card would: 20 ms every 20 ms.
	underruns, chunks := 0, 0
	go func() {
		buf := make([]byte, emu.AudioRate*4/50)
		next := time.Now()
		started := false
		for {
			next = next.Add(20 * time.Millisecond)
			time.Sleep(time.Until(next))
			if !started {
				if s.AudioBuffered() < 3*len(buf) {
					continue
				}
				started = true
			}
			chunks++
			if s.PullAudio(buf) < len(buf) {
				underruns++
				started = false
			}
		}
	}()
	start := time.Now()
	last := s.Stats()
	lastT, lastU, lastC := time.Now(), 0, 0
	var release time.Time
	for {
		time.Sleep(20 * time.Millisecond)
		st := s.Stats()
		v := st.Virtual.Seconds()
		if len(taps) > 0 && v >= taps[0].at {
			s.Touch(taps[0].x, taps[0].y, true)
			release = time.Now().Add(400 * time.Millisecond)
			taps = taps[1:]
		}
		if !release.IsZero() && time.Now().After(release) {
			s.Touch(0, 0, false)
			release = time.Time{}
		}
		if el := time.Since(lastT); el >= 5*time.Second {
			fmt.Printf("t=%5.0fs  speed %3.0f%%  processor %3.0f MIPS (host %3.0f)  3D %4.1f fps  sound gaps %d/%d\n", v,
				(st.Virtual-last.Virtual).Seconds()/el.Seconds()*100, st.MIPS, st.HostMIPS,
				float64(st.Frames3D-last.Frames3D)/(st.Virtual-last.Virtual).Seconds(), underruns-lastU, chunks-lastC)
			last, lastT, lastU, lastC = st, time.Now(), underruns, chunks
		}
		if time.Since(start).Seconds() > total {
			break
		}
	}
	s.Stop()
}
