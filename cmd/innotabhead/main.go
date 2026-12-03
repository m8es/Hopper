// Command innotabhead runs an InnoTab 2 headless from a dump of its
// built-in storage, printing its serial console.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"leapemu/core/arm"
	"log"
	"os"
	"runtime/pprof"
	"sort"
	"strings"
	"time"

	"leapemu/systems/gpl32900"
)

func main() {
	disk := flag.String("disk", "", "dump of the InnoTab 2's eMMC (userdata.bin)")
	secs := flag.Float64("secs", 10, "emulated seconds to run")
	debug := flag.String("debug", "", "write the first use of each register here")
	ecsd := flag.String("regs", "", "the eMMC register dump (ecsd_csd.bin), if there is one")
	traceFrom := flag.Float64("tracefrom", 0, "from this many emulated seconds, report the first exception vector reached")
	dump := flag.String("dump", "", "at the end, save memory: hexaddr,hexlen,file (virtual addresses)")
	replay := flag.String("replay", "", "draw one PPU frame from a -ppudump and save it as -shots, without booting")
	conIn := flag.String("type", "", "type on the serial console: second:text;... (\\n ends a line)")
	saveAt := flag.String("savestate", "", "second:file: save the machine then")
	loadFrom := flag.String("loadstate", "", "start from a saved machine instead of booting")
	ovgLog := flag.Bool("ovglog", false, "print the OpenVG engine's registers at each command")
	trace := flag.String("trace", "", "trace every access to unmodelled registers in lo-hi (hex)")
	initCmd := flag.String("initcmd", "", "shell commands to run just before the menu starts")
	pcHist := flag.Float64("pchist", 0, "from this second, count where the processor runs (top 25 at the end)")
	wav := flag.String("wav", "", "write the sound played to this WAV file")
	cart := flag.String("cart", "", "cartridge dump to put in the slot")
	tilts := flag.String("tilts", "", "lean the tablet: second:right,toward;... (sines, -0.6 to 0.6), held until the next")
	keys := flag.String("keys", "", "buttons: second:n;... held 0.2 s (0 Exit, 1 Help, 2 Vol-, 3 Vol+, 4 Bright-, 5 Shutter, 6 Bright+, 7 Power)")
	taps := flag.String("taps", "", "touches: second:x,y;second:x,y (each held 0.15 s)")
	shotsAt := flag.String("shotsat", "", "also save pictures at these seconds (comma-separated), as -shots_N.png")
	ppuDump := flag.String("ppudump", "", "save the PPU registers at each frame to this file")
	shots := flag.String("shots", "", "at the end, save the layers as pictures with this prefix")
	logbuf := flag.Bool("logbuf", false, "print the kernel's log buffer at the end")
	camPic := flag.String("campic", "", "a picture (PNG or JPEG) for the camera to see")
	prof := flag.String("cpuprofile", "", "write a CPU profile here")
	flag.Parse()
	if *prof != "" {
		pf, err := os.Create(*prof)
		if err != nil {
			log.Fatal(err)
		}
		pprof.StartCPUProfile(pf)
		defer pprof.StopCPUProfile()
	}
	if *replay != "" {
		m := gpl32900.New()
		ram, err := os.ReadFile(*replay + ".ram")
		if err != nil {
			log.Fatal(err)
		}
		copy(m.RAM, ram)
		b, err := os.ReadFile(*replay + ".regs")
		if err != nil {
			log.Fatal(err)
		}
		regs := make([]uint32, len(b)/4)
		for i := range regs {
			regs[i] = binary.LittleEndian.Uint32(b[i*4:])
		}
		m.ReplayPPU(regs)
		m.ShowPPU()
		savePNG(m, *shots)
		return
	}
	f, err := os.Open(*disk)
	if err != nil {
		log.Fatal(err)
	}
	fi, _ := f.Stat()
	regs, _ := os.ReadFile(*ecsd)
	m := gpl32900.New()
	m.Console = os.Stdout
	if *debug != "" {
		d, err := os.Create(*debug)
		if err != nil {
			log.Fatal(err)
		}
		defer d.Close()
		m.Debug = d
	}
	m.InitExtra = *initCmd
	if *ovgLog {
		m.OVGLog(func(s string) { fmt.Fprint(os.Stderr, s) })
	}
	if *trace != "" {
		fmt.Sscanf(*trace, "%x-%x", &m.TraceLo, &m.TraceHi)
	}
	if *cart != "" {
		cf, err := os.Open(*cart)
		if err != nil {
			log.Fatal(err)
		}
		cfi, _ := cf.Stat()
		m.InsertCartridge(cf, cfi.Size())
	}
	if *camPic != "" {
		cf, err := os.Open(*camPic)
		if err != nil {
			log.Fatal(err)
		}
		img, _, err := image.Decode(cf)
		cf.Close()
		if err != nil {
			log.Fatal(err)
		}
		m.Camera = func(w, h int, pix []uint32) bool {
			b := img.Bounds()
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					r, g, bl, _ := img.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h).RGBA()
					pix[y*w+x] = (r>>8)<<16 | (g>>8)<<8 | bl>>8
				}
			}
			return true
		}
	}
	if err := m.LoadFromDisk(gpl32900.NewDisk(f, fi.Size()), regs); err != nil {
		log.Fatal(err)
	}
	fmt.Fprintf(os.Stderr, "cmdline: %s\n", m.Cmdline)
	m.Boot()
	if *loadFrom != "" {
		sf, err := os.Open(*loadFrom)
		if err != nil {
			log.Fatal(err)
		}
		gpl32900.LooseStates = true
		if err := m.LoadState(sf); err != nil {
			log.Fatal(err)
		}
		sf.Close()
		if *cart != "" { // the slot's reader is not in the state
			cf, _ := os.Open(*cart)
			cfi, _ := cf.Stat()
			m.InsertCartridge(cf, cfi.Size())
		}
		fmt.Fprintf(os.Stderr, "state loaded at %.1f s\n", float64(m.NowNS)/1e9)
	}
	var saveSec float64
	var saveFile string
	if at, file, ok := strings.Cut(*saveAt, ":"); ok {
		fmt.Sscan(at, &saveSec)
		saveFile = file
	}
	type tap struct {
		at       float64
		x, y     int
		down, up bool
	}
	var tapList []*tap
	for _, f := range strings.Split(*taps, ";") {
		var t tap
		if n, _ := fmt.Sscanf(f, "%g:%d,%d", &t.at, &t.x, &t.y); n == 3 {
			tapList = append(tapList, &t)
		}
	}
	type key struct {
		at       float64
		n        int
		down, up bool
	}
	var keyList []*key
	for _, f := range strings.Split(*keys, ";") {
		var k key
		if n, _ := fmt.Sscanf(f, "%g:%d", &k.at, &k.n); n == 2 {
			keyList = append(keyList, &k)
		}
	}
	type typed struct {
		at   float64
		text string
		done bool
	}
	var typeList []*typed
	for _, f := range strings.Split(*conIn, ";") {
		at, text, ok := strings.Cut(f, ":")
		var t typed
		if _, err := fmt.Sscan(at, &t.at); ok && err == nil {
			t.text = strings.ReplaceAll(text, `\n`, "\n")
			typeList = append(typeList, &t)
		}
	}
	var shotTimes []float64
	for _, f := range strings.Split(*shotsAt, ",") {
		var v float64
		if _, err := fmt.Sscan(f, &v); err == nil {
			shotTimes = append(shotTimes, v)
		}
	}
	t0 := time.Now()
	end := uint64(*secs * 1e9)
	var ring [256]uint32
	n := 0
	stopped := false
	var hist map[uint32]int
	var sound []int16
	soundRate := 48000
	for m.NowNS < end && !stopped {
		if *traceFrom > 0 && m.CPU.Trace == nil && float64(m.NowNS)/1e9 >= *traceFrom {
			m.CPU.Trace = func(c *arm.CPU, pc, insn uint32, thumb bool) {
				ring[n&255] = pc
				n++
				if (pc == 0xffff0004 || pc == 0xffff000c) && !stopped {
					stopped = true
					fmt.Fprintf(os.Stderr, "\nexception vector %08x; the last instructions:\n", pc)
					for i := max(0, n-200); i < n; i++ {
						fmt.Fprintf(os.Stderr, "%08x ", ring[i&255])
					}
					fmt.Fprintf(os.Stderr, "\nr0-r3 %x %x %x %x lr %x sp %x cpsr mode %x DFAR %x DFSR %x IFAR %x IFSR %x SCTLR %x\n", c.R[0], c.R[1], c.R[2], c.R[3], c.R[14], c.R[13], c.Mode, c.DFAR, c.DFSR, c.IFAR, c.IFSR, c.SCTLR)
				}
			}
		}
		if *pcHist > 0 && hist == nil && float64(m.NowNS)/1e9 >= *pcHist {
			hist = map[uint32]int{}
			m.CPU.Trace = func(c *arm.CPU, pc, insn uint32, thumb bool) { hist[pc]++ }
		}
		for _, tl := range strings.Split(*tilts, ";") { // the latest that has come
			var at, r, tw float64
			if _, err := fmt.Sscanf(tl, "%g:%g,%g", &at, &r, &tw); err == nil && float64(m.NowNS)/1e9 >= at {
				m.SetTilt(r, tw)
			}
		}
		m.Run(10000000)
		now := float64(m.NowNS) / 1e9
		if smp, rate := m.TakeAudio(); *wav != "" {
			sound = append(sound, smp...)
			soundRate = rate
		}
		for _, t := range tapList {
			switch {
			case now >= t.at && now < t.at+0.15 && !t.down:
				m.Touch(true, t.x, t.y)
				t.down = true
			case now >= t.at+0.15 && t.down && !t.up:
				m.Touch(false, t.x, t.y)
				t.up = true
			}
		}
		for _, k := range keyList {
			switch {
			case now >= k.at && !k.down:
				m.SetButton(k.n, true)
				k.down = true
			case now >= k.at+0.2 && !k.up:
				m.SetButton(k.n, false)
				k.up = true
			}
		}
		for _, t := range typeList {
			if now >= t.at && !t.done {
				m.ConsoleInput([]byte(t.text))
				t.done = true
			}
		}
		if saveFile != "" && now >= saveSec {
			sf, err := os.Create(saveFile)
			if err == nil {
				err = m.SaveState(sf)
				sf.Close()
			}
			fmt.Fprintf(os.Stderr, "state saved at %.1f s: %v\n", now, err)
			saveFile = ""
		}
		for len(shotTimes) > 0 && now >= shotTimes[0] {
			savePNG(m, fmt.Sprintf("%s_%g", *shots, shotTimes[0]))
			shotTimes = shotTimes[1:]
		}
	}
	if *logbuf {
		// the kernel's printk buffer, for when the console says nothing
		if i := bytes.Index(m.RAM, []byte("<5>Linux version")); i >= 0 {
			end := i
			for end < len(m.RAM) && end < i+1<<17 && m.RAM[end] != 0 {
				end++
			}
			os.Stderr.Write(m.RAM[i:end])
		}
	}
	if m.CPU.Trace != nil && !stopped {
		fmt.Fprintf(os.Stderr, "\nthe last instructions traced:\n")
		for i := max(0, n-200); i < n; i++ {
			fmt.Fprintf(os.Stderr, "%08x ", ring[i&255])
		}
		c := m.CPU
		fmt.Fprintf(os.Stderr, "\nr0-r3 %x %x %x %x lr %x sp %x mode %x DFAR %x DFSR %x IFAR %x IFSR %x SCTLR %x\n", c.R[0], c.R[1], c.R[2], c.R[3], c.R[14], c.R[13], c.Mode, c.DFAR, c.DFSR, c.IFAR, c.IFSR, c.SCTLR)
	}
	if *wav != "" {
		writeWAV(*wav, sound, soundRate)
	}
	if hist != nil {
		type kv struct {
			pc uint32
			n  int
		}
		var l []kv
		total := 0
		for k, v := range hist {
			l = append(l, kv{k, v})
			total += v
		}
		sort.Slice(l, func(i, j int) bool { return l[i].n > l[j].n })
		for _, e := range l[:min(25, len(l))] {
			fmt.Printf("pc %08x %5.2f%%\n", e.pc, float64(e.n)*100/float64(total))
		}
		pages := map[uint32]int{}
		for k, v := range hist {
			pages[k>>12] += v
		}
		var pl []kv
		for k, v := range pages {
			pl = append(pl, kv{k << 12, v})
		}
		sort.Slice(pl, func(i, j int) bool { return pl[i].n > pl[j].n })
		for _, e := range pl[:min(15, len(pl))] {
			fmt.Printf("page %08x %5.2f%%\n", e.pc, float64(e.n)*100/float64(total))
		}
	}
	if *dump != "" {
		var va, n uint32
		var file string
		fmt.Sscanf(strings.ReplaceAll(*dump, ",", " "), "%x %x %s", &va, &n, &file)
		b := make([]byte, n)
		for i := range b {
			b[i], _ = m.CPU.PeekVirt(va + uint32(i))
		}
		os.WriteFile(file, b, 0o644)
	}
	fmt.Fprint(os.Stderr, m.DispState())
	fmt.Fprintf(os.Stderr, "ppu frames: %d\n", m.PPUFrames())
	if *ppuDump != "" {
		b := make([]byte, 0, 4*len(m.PPURegs()))
		for _, v := range m.PPURegs() {
			b = binary.LittleEndian.AppendUint32(b, v)
		}
		os.WriteFile(*ppuDump+".regs", b, 0o644)
		os.WriteFile(*ppuDump+".ram", m.RAM, 0o644)
	}
	if *shots != "" {
		savePNG(m, *shots)
	}
	fmt.Fprint(os.Stderr, m.DebugState())
	fmt.Fprintf(os.Stderr, "\n%.1f emulated s in %v, %d instructions, pc=%08x\n", float64(m.NowNS)/1e9, time.Since(t0), m.CPU.Insns, m.CPU.R[15])
}

func savePNG(m *gpl32900.Machine, name string) {
	pix := make([]uint32, gpl32900.ScreenW*gpl32900.ScreenH)
	m.Frame(pix)
	img := image.NewRGBA(image.Rect(0, 0, gpl32900.ScreenW, gpl32900.ScreenH))
	for i, c := range pix {
		img.Set(i%gpl32900.ScreenW, i/gpl32900.ScreenW, color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255})
	}
	f, err := os.Create(name + ".png")
	if err != nil {
		log.Fatal(err)
	}
	png.Encode(f, img)
	f.Close()
}

// writeWAV saves 16-bit stereo samples as a WAV file.
func writeWAV(name string, smp []int16, rate int) {
	var b bytes.Buffer
	le := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	le(uint32(36 + len(smp)*2))
	b.WriteString("WAVEfmt ")
	le(uint32(16))
	le(uint16(1))
	le(uint16(2))
	le(uint32(rate))
	le(uint32(rate * 4))
	le(uint16(4))
	le(uint16(16))
	b.WriteString("data")
	le(uint32(len(smp) * 2))
	le(smp)
	if err := os.WriteFile(name, b.Bytes(), 0o644); err != nil {
		log.Print(err)
	}
	fmt.Printf("%s: %.1f s of sound at %d Hz\n", name, float64(len(smp))/2/float64(rate), rate)
}
