// headless boots a firmware without a window; for development and tests.
package main

import (
	"bufio"
	"encoding/binary"
	"flag"
	"fmt"
	"hash/fnv"
	"image"
	_ "image/jpeg"
	"image/png"
	"os"
	"runtime/pprof"
	"sort"
	"strings"
	"time"

	"leapemu/core/arm"
	"leapemu/firmware"
	"leapemu/systems/lf2000"
)

func main() {
	kernel := flag.String("kernel", "", "kernel uImage")
	rootfs := flag.String("rootfs", "", "rootfs.tar.gz (booted as initramfs)")
	initrd := flag.String("initrd", "", "initrd/initramfs")
	cmdline := flag.String("append", "", "kernel command line")
	secs := flag.Float64("secs", 5, "virtual seconds to run")
	debug := flag.Bool("io", false, "trace MMIO")
	trace := flag.Uint64("trace", 0, "trace last N instructions at exit")
	prof := flag.Bool("prof", false, "sample PC histogram")
	profFrom := flag.Float64("proffrom", 0, "start profiling at this virtual second")
	mips := flag.Int("mips", 200, "virtual CPU speed (MIPS)")
	script := flag.String("type", "", "console input script: 'secs:text;secs:text' (\\n appended)")
	stamp := flag.Bool("stamp", false, "prefix console lines with virtual time")
	norFile := flag.String("nor", "", "SPI NOR image (loaded if present, saved at exit)")
	camPic := flag.String("campic", "", "a picture (PNG or JPEG) for the camera to see")
	touch := flag.String("touch", "", "touch script: 'secs:x,y,holdsecs[,x2,y2]@@...' (with x2,y2: a drag)")
	nandIn := flag.String("nand", "", "load internal storage image")
	nandOut := flag.String("nandout", "", "save internal storage image at exit")
	shot := flag.String("shot", "", "write PNG screenshot at exit")
	cart := flag.String("cart", "", "cartridge file; 'secs:file' inserts it that many seconds after power-on")
	saveSt := flag.String("savestate", "", "'secs:file' writes a save state at that time")
	loadSt := flag.String("loadstate", "", "start from a save state file instead of booting (times then count from 0)")
	hd := flag.Int("hd", 1, "internal 3D resolution multiplier (1-4)")
	grav := flag.String("grav", "", "motion sensor script: 'secs:x,y,z@@...' in g")
	btns := flag.String("btn", "", "button script: 'secs:name,holdsecs@@...' (up down left right home volup voldown shake)")
	wav := flag.String("wav", "", "write the tablet's sound output to a WAV file")
	glTrace := flag.String("gltrace", "", "write OpenGL ES call trace to file")
	glShot := flag.String("glshot", "", "write the last OpenGL frame as PNG at exit")
	cpuprof := flag.String("pprof", "", "write CPU profile")
	flag.Parse()
	if *cpuprof != "" {
		f, _ := os.Create(*cpuprof)
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}
	m := lf2000.New()
	if *camPic != "" {
		cf, err := os.Open(*camPic)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		img, _, err := image.Decode(cf)
		cf.Close()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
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
	m.Console = os.Stdout
	if *stamp {
		m.Console = &stamper{m: m, bol: true}
	}
	m.SetSpeed(*mips)
	if *debug {
		m.Debug = os.Stderr
	}
	if v := os.Getenv("HIDELAYER"); v != "" {
		m.HideLayer = int(v[0] - '0')
	}
	var pcm []byte
	if *wav != "" {
		m.AudioOut = func(b []byte) { pcm = append(pcm, b...) }
		defer func() {
			h := make([]byte, 44)
			copy(h, "RIFF")
			binary.LittleEndian.PutUint32(h[4:], uint32(36+len(pcm)))
			copy(h[8:], "WAVEfmt ")
			binary.LittleEndian.PutUint32(h[16:], 16)
			binary.LittleEndian.PutUint16(h[20:], 1)
			binary.LittleEndian.PutUint16(h[22:], 2)
			binary.LittleEndian.PutUint32(h[24:], lf2000.AudioRate)
			binary.LittleEndian.PutUint32(h[28:], lf2000.AudioRate*4)
			binary.LittleEndian.PutUint16(h[32:], 4)
			binary.LittleEndian.PutUint16(h[34:], 16)
			copy(h[36:], "data")
			binary.LittleEndian.PutUint32(h[40:], uint32(len(pcm)))
			os.WriteFile(*wav, append(h, pcm...), 0o644)
		}()
	}
	if os.Getenv("MLCTRACE") != "" {
		m.MLCTrace = &stamper{m: m, bol: true}
	}
	if *glTrace != "" {
		f, _ := os.Create(*glTrace)
		bw := bufio.NewWriterSize(f, 1<<20)
		defer bw.Flush()
		m.GLTrace = bw
	}
	defer func() {
		if *glShot != "" {
			img := &image.RGBA{Pix: m.GL.Front, Stride: m.GL.W * 4, Rect: image.Rect(0, 0, m.GL.W, m.GL.H)}
			f, _ := os.Create(*glShot)
			png.Encode(f, img)
			f.Close()
			fmt.Fprintf(os.Stderr, "gl frames: %d\n", m.GL.Frames)
		}
	}()
	k, err := os.ReadFile(*kernel)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	m.LoadKernel(k)
	var rd []byte
	if *initrd != "" {
		rd, _ = os.ReadFile(*initrd)
	}
	if *rootfs != "" {
		tgz, err := os.ReadFile(*rootfs)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		rd, err = firmware.BuildInitramfs(tgz)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "initramfs %d MB\n", len(rd)>>20)
	}
	if *nandIn != "" {
		if f, err := os.Open(*nandIn); err == nil {
			if err := m.Flash.Load(f); err != nil {
				fmt.Println("nand:", err)
			}
			f.Close()
		}
	}
	if *norFile != "" {
		if b, err := os.ReadFile(*norFile); err == nil && len(b) == len(m.NOR.Data) {
			copy(m.NOR.Data, b)
		}
		defer func() { os.WriteFile(*norFile, m.NOR.Data, 0o644) }()
	}
	if *nandOut != "" {
		defer func() {
			f, _ := os.Create(*nandOut)
			m.Flash.Save(f)
			f.Close()
		}()
	}
	m.Cmdline = *cmdline
	m.Boot(rd)
	var ring []uint32
	if *trace > 0 {
		ring = make([]uint32, *trace*2)
		i := 0
		m.CPU.Trace = func(c *arm.CPU, pc, insn uint32, th bool) {
			ring[i] = pc
			ring[i+1] = insn
			i = (i + 2) % len(ring)
		}
		defer func() {
			for j := 0; j < len(ring); j += 2 {
				k := (i + j) % len(ring)
				fmt.Fprintf(os.Stderr, "%08x: %08x\n", ring[k], ring[k+1])
			}
		}()
	}
	t0 := time.Now()
	hist := map[uint32]int{}
	steps := int(*secs * 1000)
	type ev struct {
		at  float64
		txt string
	}
	var evs []ev
	for _, part := range strings.Split(*script, "@@") {
		if k := strings.Index(part, ":"); k > 0 {
			var at float64
			fmt.Sscanf(part[:k], "%g", &at)
			evs = append(evs, ev{at, part[k+1:] + "\n"})
		}
	}
	type tev struct {
		at   float64
		x, y int
		down bool
	}
	var tevs []tev
	for _, part := range strings.Split(*touch, "@@") {
		var at, hold float64
		var x, y, x2, y2 int
		if n, _ := fmt.Sscanf(part, "%g:%d,%d,%g,%d,%d", &at, &x, &y, &hold, &x2, &y2); n == 6 {
			// a drag from (x, y) to (x2, y2) over hold seconds
			for i := 0; i <= 20; i++ {
				tevs = append(tevs, tev{at + hold*float64(i)/20, x + (x2-x)*i/20, y + (y2-y)*i/20, true})
			}
			tevs = append(tevs, tev{at + hold + 0.02, x2, y2, false})
		} else if n >= 4 {
			tevs = append(tevs, tev{at, x, y, true}, tev{at + hold, x, y, false})
		}
	}
	type bev struct {
		at   float64
		b    lf2000.Button
		down bool
	}
	var bevs []bev
	names := map[string]lf2000.Button{"up": lf2000.BtnUp, "down": lf2000.BtnDown, "left": lf2000.BtnLeft, "right": lf2000.BtnRight, "home": lf2000.BtnHome, "volup": lf2000.BtnVolUp, "voldown": lf2000.BtnVolDown}
	for _, part := range strings.Split(*btns, "@@") {
		var at, hold float64
		var name string
		part = strings.NewReplacer(":", " ", ",", " ").Replace(part)
		if n, _ := fmt.Sscanf(part, "%g %s %g", &at, &name, &hold); n == 3 {
			if name == "shake" {
				bevs = append(bevs, bev{at, -1, true})
				continue
			}
			bevs = append(bevs, bev{at, names[name], true}, bev{at + hold, names[name], false})
		}
	}
	type gev struct {
		at float64
		g  [3]float64
	}
	var gevs []gev
	for _, part := range strings.Split(*grav, "@@") {
		var e gev
		if n, _ := fmt.Sscanf(strings.NewReplacer(":", " ", ",", " ").Replace(part), "%g %g %g %g", &e.at, &e.g[0], &e.g[1], &e.g[2]); n == 4 {
			gevs = append(gevs, e)
		}
	}
	sort.Slice(bevs, func(i, j int) bool { return bevs[i].at < bevs[j].at })
	cartAt, cartFile := -1.0, *cart
	if k := strings.Index(cartFile, ":"); k > 0 {
		if _, err := fmt.Sscanf(cartFile[:k], "%g", &cartAt); err == nil {
			cartFile = cartFile[k+1:]
		}
	}
	var cartChip *lf2000.NAND
	if cartFile != "" {
		img, err := os.ReadFile(cartFile)
		if err == nil {
			cartChip, err = lf2000.NewCartNAND(img)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "cartridge:", err)
			os.Exit(1)
		}
		if cartAt < 0 {
			m.InsertCart(cartChip)
			cartChip = nil
		}
	}
	m.GL.SetScale(*hd)
	saveAt, saveFile := -1.0, ""
	if k := strings.Index(*saveSt, ":"); k > 0 {
		fmt.Sscanf((*saveSt)[:k], "%g", &saveAt)
		saveFile = (*saveSt)[k+1:]
	}
	if *loadSt != "" {
		f, err := os.Open(*loadSt)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		st, err := lf2000.ReadState(f, false)
		f.Close()
		if err == nil {
			err = m.RestoreState(st)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "load state:", err)
			os.Exit(1)
		}
	}
	for i := 0; i < steps; i++ {
		if saveFile != "" && float64(i)/1000 >= saveAt {
			st := m.CaptureState()
			f, _ := os.Create(saveFile)
			st.WriteTo(f)
			f.Close()
			saveFile = ""
		}
		if cartChip != nil && float64(i)/1000 >= cartAt {
			m.InsertCart(cartChip)
			cartChip = nil
		}
		for len(gevs) > 0 && float64(i)/1000 >= gevs[0].at {
			m.Gravity = gevs[0].g
			gevs = gevs[1:]
		}
		for len(bevs) > 0 && float64(i)/1000 >= bevs[0].at {
			if bevs[0].b < 0 {
				m.Shake(800e6)
			} else {
				m.SetButton(bevs[0].b, bevs[0].down)
			}
			bevs = bevs[1:]
		}
		for len(tevs) > 0 && float64(i)/1000 >= tevs[0].at {
			m.SetTouch(tevs[0].x, tevs[0].y, tevs[0].down)
			tevs = tevs[1:]
		}
		for len(evs) > 0 && float64(i)/1000 >= evs[0].at {
			m.ConsoleInput([]byte(evs[0].txt))
			evs = evs[1:]
		}
		m.Run(1e6)
		if *prof && !m.CPU.Halted && float64(i) > *profFrom*1000 {
			hist[m.CPU.R[15]&^0xff]++
		}
	}
	if *shot != "" {
		w, h := m.ScreenSize()
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		on := m.Render(img.Pix, w, h)
		f, _ := os.Create(*shot)
		png.Encode(f, img)
		f.Close()
		fmt.Fprintf(os.Stderr, "screenshot %dx%d on=%v\n", w, h, on)
		m.DumpDisplayRegs(os.Stderr)
	}
	if *prof {
		for pc, n := range hist {
			if n > steps/4000 {
				fmt.Fprintf(os.Stderr, "PROF %08x %d\n", pc, n)
			}
		}
	}
	rh := fnv.New64a()
	rh.Write(m.RAM)
	fmt.Fprintf(os.Stderr, "RAM hash %016x\n", rh.Sum64())
	fmt.Fprintf(os.Stderr, "\n--- virtual %.2fs, host %.2fs, insns %d\n%s", float64(m.NowNS)/1e9, time.Since(t0).Seconds(), m.CPU.Insns, m.CPU)
}

type stamper struct {
	m   *lf2000.Machine
	bol bool
}

func (s *stamper) Write(p []byte) (int, error) {
	for _, b := range p {
		if s.bol {
			fmt.Printf("[%7.3f] ", float64(s.m.NowNS)/1e9)
			s.bol = false
		}
		os.Stdout.Write([]byte{b})
		if b == '\n' {
			s.bol = true
		}
	}
	return len(p), nil
}
