// vreaderhead runs the V.Reader's kernel headlessly and prints its serial
// console, for bringing up the emulation.
//
//	vreaderhead -kernel linux_kernel.bin -secs 10 [-io]
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strconv"
	"strings"

	"leapemu/core/arm"
	"leapemu/fatfs"
	"leapemu/systems/w55va91"
)

func main() {
	kernel := flag.String("kernel", "", "linux_kernel.bin from the V.Reader update card")
	secs := flag.Float64("secs", 5, "emulated seconds to run")
	io := flag.Bool("io", false, "log the first use of unknown registers")
	cmd := flag.String("append", "", "kernel command line (empty: the kernel's own)")
	sd := flag.String("sd", "", "SD card image (the V.Reader update card); boots from it with Hopper's start-up script")
	taps := flag.String("tap", "", "touches, \"x,y@seconds;...\", each held for 0.15 s")
	wav := flag.String("wav", "", "write the sound played to this .wav file")
	saveCard := flag.String("savecard", "", "write the SD card image here at the end (with the console's changes)")
	cart := flag.String("cart", "", "V.Reader cartridge dump to insert")
	cartAt := flag.Float64("cartat", 0, "when to insert the cartridge (emulated seconds; 0 = from power-on)")
	keys := flag.String("key", "", "keys, \"row,col@seconds;...\", each held for 0.2 s")
	shots := flag.Float64("shots", 0, "save the screen to screen-N.png every this many emulated seconds")
	profile := flag.String("profile", "", "start-up script to boot with instead of Hopper's V.Reader one")
	cardDir := flag.String("carddir", "", "build the SD card from this folder (NAND1-1, NAND1-2 inside) instead of -sd")
	ixl := flag.Bool("ixl", false, "the iXL's 320x240 screen")
	run := flag.String("run", "", "shell commands to run (in the background) after the console's start-up script")
	flag.Parse()
	if p := os.Getenv("CPUPROF"); p != "" {
		f, _ := os.Create(p)
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}
	if *ixl {
		w55va91.Panel = w55va91.IXLPanel
		w55va91.IXL = true
		if *cardDir != "" {
			if b, err := os.ReadFile(filepath.Join(*cardDir, "NAND1-1", "pointercal")); err == nil {
				w55va91.TouchCalib = w55va91.ParseCalib(string(b))
			}
		}
	}
	img, err := os.ReadFile(*kernel)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	m := w55va91.New()
	m.Console = os.Stdout
	if *io {
		m.Debug = os.Stderr
	}
	var initrd []byte
	if *cardDir != "" {
		files := map[string][]byte{}
		filepath.Walk(*cardDir, func(p string, fi os.FileInfo, err error) error {
			if err == nil && !fi.IsDir() {
				rel, _ := filepath.Rel(*cardDir, p)
				files[filepath.ToSlash(rel)], _ = os.ReadFile(p)
			}
			return nil
		})
		img, err := fatfs.Build(256<<20, files)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		os.WriteFile("/tmp/ixlcard.img", img, 0o644)
		*sd = "/tmp/ixlcard.img"
	}
	if *sd != "" {
		card, err := os.ReadFile(*sd)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		m.InsertSD(card)
		if *ixl {
			if f, err := fatfs.Open(card); err == nil {
				if b, err := f.ReadFile("NAND1-1/pointercal"); err == nil {
					w55va91.TouchCalib = w55va91.ParseCalib(string(b))
				}
			}
		}
		m.SetUniqueKey(w55va91.CardFile(card, "LOADER/UNIQUE_KEY.BIN"))
		files := map[string]string{"etc/profile": w55va91.BootProfile}
		if *profile != "" {
			b, _ := os.ReadFile(*profile)
			files["etc/profile"] = string(b)
		}
		if *run != "" {
			// started the way the console starts its own background
			// programs: from a script that ends at once, so the job does
			// not belong to the start-up shell (whose jobs end with it)
			files["usr/hopperrun.sh"] = *run + "\n"
			files["usr/hopperstart.sh"] = "/bin/sh /usr/hopperrun.sh < /dev/null > /dev/null 2>&1 &\n"
			files["etc/profile"] += "/bin/sh /usr/hopperstart.sh\n"
		}
		initrd = w55va91.Overlay(files)
	}
	if err := m.LoadKernelInitrd(img, *cmd, initrd); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	hist := map[uint32]int{}
	type tap struct {
		x, y int
		at   float64
	}
	var tapList []tap
	for _, t := range strings.Split(*taps, ";") {
		var tp tap
		if _, err := fmt.Sscanf(t, "%d,%d@%g", &tp.x, &tp.y, &tp.at); err == nil {
			tapList = append(tapList, tp)
		}
	}
	type drag struct {
		x0, y0, x1, y1 int
		at             float64
	}
	var dragList []drag
	dragDur := 0.5
	if v, err := strconv.ParseFloat(os.Getenv("DRAGDUR"), 64); err == nil {
		dragDur = v
	}
	for _, t := range strings.Split(os.Getenv("DRAGS"), ";") {
		var d drag
		if _, err := fmt.Sscanf(t, "%d,%d,%d,%d@%g", &d.x0, &d.y0, &d.x1, &d.y1, &d.at); err == nil {
			dragList = append(dragList, d)
		}
	}
	var keyList []tap
	for _, t := range strings.Split(*keys, ";") {
		var tp tap
		if _, err := fmt.Sscanf(t, "%d,%d@%g", &tp.x, &tp.y, &tp.at); err == nil {
			keyList = append(keyList, tp)
		}
	}
	var cartDump []byte
	if *cart != "" {
		if cartDump, err = os.ReadFile(*cart); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		if *cartAt == 0 {
			m.InsertCartridge(cartDump)
		}
	}
	if t := os.Getenv("GPUTRACE"); t != "" {
		w55va91.GPUTrace = os.Stderr
		if v, err := strconv.ParseUint(t, 16, 32); err == nil && v > 1 {
			w55va91.TracePage = uint32(v)
		}
	}
	if t := os.Getenv("TRACEPCS"); t != "" {
		want := map[uint32]bool{}
		for _, f := range strings.Split(t, ",") {
			v, _ := strconv.ParseUint(f, 16, 32)
			want[uint32(v)] = true
		}
		after, _ := strconv.ParseFloat(os.Getenv("SYSCALLS"), 64)
		str := func(a uint32) string {
			var b []byte
			for i := uint32(0); i < 64; i++ {
				v, ok := m.CPU.PeekVirt(a + i)
				if !ok || v == 0 {
					break
				}
				b = append(b, v)
			}
			return string(b)
		}
		type pend struct{ n, pc, r1, r2 uint32 }
		pending := map[uint32]pend{}
		m.CPU.Trace = func(c *arm.CPU, pc, insn uint32, thumb bool) {
			if after > 0 && pc < 0xc0000000 {
				if p, ok := pending[c.R[13]]; ok && p.pc+4 == pc {
					delete(pending, c.R[13])
					extra := ""
					if p.n == 54 && p.r1 == 0x8010500c {
						var w [4]int32
						for i := range w {
							for j := uint32(0); j < 4; j++ {
								b, _ := c.PeekVirt(p.r2 + uint32(i)*4 + j)
								w[i] |= int32(b) << (8 * j)
							}
						}
						extra = fmt.Sprint(" ospace", w)
					}
					fmt.Fprintf(os.Stderr, "[ret %d] = %x sp=%x t=%.3f%s\n", p.n, c.R[0], c.R[13], float64(m.NowNS)/1e9, extra)
				}
			}
			if after > 0 && !thumb && insn&0x0f000000 == 0x0f000000 && pc < 0xc0000000 && float64(m.NowNS)/1e9 > after {
				pending[c.R[13]] = pend{c.R[7], pc, c.R[1], c.R[2]}
			}
			if after > 0 && !thumb && insn&0x0f000000 == 0x0f000000 && pc < 0xc0000000 && float64(m.NowNS)/1e9 > after {
				n := c.R[7]
				extra := ""
				switch n {
				case 5, 11, 39, 40, 10, 106, 195:
					extra = str(c.R[0])
				case 4:
					extra = fmt.Sprintf("%q", str(c.R[1]))
				}
				fmt.Fprintf(os.Stderr, "[sys %d] r0=%x r1=%x r2=%x sp=%x %s t=%.3f\n", n, c.R[0], c.R[1], c.R[2], c.R[13], extra, float64(m.NowNS)/1e9)
			}
			if want[pc] && os.Getenv("COMM") != "" {
				ti := c.R[13] &^ 0x1fff
				var tp uint32
				for i := uint32(0); i < 4; i++ {
					b, _ := c.PeekVirt(ti + 12 + i)
					tp |= uint32(b) << (8 * i)
				}
				// the task's name: the first run of letters in its struct after +0x100
				name := ""
				for o := uint32(0x100); o < 0x400 && name == ""; o += 4 {
					var b []byte
					for i := uint32(0); i < 16; i++ {
						v, _ := c.PeekVirt(tp + o + i)
						if v == 0 {
							break
						}
						if v < 32 || v > 126 {
							b = nil
							break
						}
						b = append(b, v)
					}
					if len(b) >= 2 && len(b) < 16 {
						name = fmt.Sprintf("%s@%x", b, o)
					}
				}
				regs := ti + 0x2000 - 80
				rd := func(a uint32) uint32 {
					var v uint32
					for i := uint32(0); i < 4; i++ {
						b, _ := c.PeekVirt(a + i)
						v |= uint32(b) << (8 * i)
					}
					return v
				}
				fmt.Fprintf(os.Stderr, "[task %08x %s] user pc=%08x lr=%08x sp=%08x r0=%x r1=%x r2=%x r3=%x\n", tp, name, rd(regs+60), rd(regs+56), rd(regs+52), rd(regs), rd(regs+4), rd(regs+8), rd(regs+12))
			}
			if want[pc] && os.Getenv("DEREF") != "" {
				for _, r := range []int{0, 1, 2, 3, 12} {
					var w []string
					for i := uint32(0); i < 4; i++ {
						var v uint32
						for j := uint32(0); j < 4; j++ {
							b, _ := c.PeekVirt(c.R[r] + i*4 + j)
							v |= uint32(b) << (8 * j)
						}
						w = append(w, fmt.Sprintf("%x", v))
					}
					fmt.Fprintf(os.Stderr, "  [r%d] %s\n", r, strings.Join(w, " "))
				}
			}
			if want[pc] {
				fmt.Fprintf(os.Stderr, "[pc %08x] r0=%08x r1=%08x r2=%08x r3=%08x r12=%08x lr=%08x t=%.3f\n", pc, c.R[0], c.R[1], c.R[2], c.R[3], c.R[12], c.R[14], float64(m.NowNS)/1e9)
			}
		}
	}
	if h := os.Getenv("IXLHOLD"); h != "" {
		for _, f := range strings.Split(h, ",") {
			n, _ := strconv.Atoi(f)
			m.IXLButton(n, true)
		}
	}
	// STATESAVE=file@seconds saves a state then; STATELOAD=file starts from one
	// (both against the -sd card as it was at power-on)
	var pristine []byte
	if *sd != "" {
		pristine, _ = os.ReadFile(*sd)
	}
	saveAt := -1.0
	savePath := ""
	if v := os.Getenv("STATESAVE"); v != "" {
		if i := strings.LastIndex(v, "@"); i > 0 {
			savePath = v[:i]
			saveAt, _ = strconv.ParseFloat(v[i+1:], 64)
		}
	}
	tStart := 0.0
	if p := os.Getenv("STATELOAD"); p != "" {
		f, err := os.Open(p)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		st, err := w55va91.ReadState(f, false)
		f.Close()
		if err == nil {
			err = m.RestoreState(st, pristine)
		}
		if err != nil {
			fmt.Println("state:", err)
			os.Exit(1)
		}
		tStart = float64(m.NowNS) / 1e9
	}
	peekAfter, _ := strconv.ParseFloat(os.Getenv("PEEKAFTER"), 64)
	var pcm []int16
	rate := 0
	next := tStart + *shots
	for t := tStart; t < *secs; t += 0.01 {
		if saveAt >= 0 && t >= saveAt {
			saveAt = -1
			st := m.CaptureState(pristine)
			f, _ := os.Create(savePath)
			st.WriteTo(f)
			f.Close()
			fmt.Fprintf(os.Stderr, "state saved at %.2f\n", t)
		}
		m.Run(10e6)
		if cartDump != nil && *cartAt > 0 && t >= *cartAt && !m.CartridgeIn() {
			m.InsertCartridge(cartDump)
		}
		if *wav != "" {
			o, r := m.TakeAudio()
			pcm = append(pcm, o...)
			if r != 0 {
				rate = r
			}
		}
		for _, d := range dragList {
			// 0.5 s from start to end, then lifted
			if f := (t - d.at) / dragDur; f >= 0 && f <= 1 {
				m.Touch(d.x0+int(f*float64(d.x1-d.x0)), d.y0+int(f*float64(d.y1-d.y0)), true)
			} else if f > 1 && f <= 1.03 {
				m.Touch(d.x1, d.y1, false)
			}
		}
		for _, tp := range tapList {
			if t >= tp.at && t < tp.at+0.01 {
				m.Touch(tp.x, tp.y, true)
			}
			if t >= tp.at+0.15 && t < tp.at+0.16 {
				m.Touch(tp.x, tp.y, false)
			}
		}
		for _, k := range keyList {
			if t >= k.at && t < k.at+0.01 {
				if *ixl {
					m.IXLButton(k.x, true)
				} else {
					m.Key(k.x, k.y, true)
				}
			}
			if t >= k.at+0.2 && t < k.at+0.21 {
				if *ixl {
					m.IXLButton(k.x, false)
				} else {
					m.Key(k.x, k.y, false)
				}
			}
		}
		if *shots > 0 && t >= next {
			next += *shots
			saveShot(m, fmt.Sprintf("screen-%03d.png", int(t)))
		}
		if pk := os.Getenv("PEEK"); pk != "" && t > peekAfter {
			var vals []string
			for _, f := range strings.Split(pk, ",") {
				a, _ := strconv.ParseUint(f, 16, 32)
				vals = append(vals, fmt.Sprintf("%x=%x", a, int32(binary.LittleEndian.Uint32(m.RAM[a:]))))
			}
			fmt.Fprintf(os.Stderr, "peek %.2f %s\n", t, strings.Join(vals, " "))
		}
		if os.Getenv("IRQS") != "" && int(t*100)%50 == 0 {
			fmt.Fprintf(os.Stderr, "irq %.2f %08x\n", t, m.PendingIRQ())
		}
		if t > *secs/2 {
			hist[m.CPU.R[15]&^0xff]++
		}
	}
	for pc, n := range hist {
		if n > 5 {
			fmt.Fprintf(os.Stderr, "PC %08x %d\n", pc, n)
		}
	}
	if d := os.Getenv("DUMPRAM"); d != "" {
		os.WriteFile(d, m.RAM, 0o644)
	}
	c := m.CPU
	fmt.Fprintf(os.Stderr, "\n--- %.2fs, %d instructions, pc=%08x mode=%x halted=%v irq=%v\n", float64(m.NowNS)/1e9, c.Insns, c.R[15], c.Mode, c.Halted, c.IRQLine)
	if *wav != "" && rate != 0 {
		writeWAV(*wav, pcm, rate)
		var sum float64
		for _, v := range pcm {
			sum += float64(v) * float64(v)
		}
		fmt.Fprintf(os.Stderr, "sound: %d samples at %d Hz, rms %.0f\n", len(pcm)/2, rate, math.Sqrt(sum/float64(max(len(pcm), 1))))
	}
	if *saveCard != "" {
		os.WriteFile(*saveCard, m.SDImage(), 0o644)
	}
	if f := os.Getenv("RAMDUMP"); f != "" {
		os.WriteFile(f, m.RAM, 0o644)
	}
	// the kernel's log buffer, if the console never came up
	if i := bytes.Index(m.RAM[0x10000:], []byte("<5>Linux version")); i >= 0 {
		i += 0x10000 - 4
		end := i + 4000
		if end > len(m.RAM) {
			end = len(m.RAM)
		}
		fmt.Fprintf(os.Stderr, "--- log buffer at %x:\n%s\n", i, bytes.TrimRight(m.RAM[i:end], "\x00"))
	}
}

func saveShot(m *w55va91.Machine, name string) {
	px := make([]uint32, w55va91.Panel.W*w55va91.Panel.H)
	if !m.Screen(px) {
		return
	}
	im := image.NewRGBA(image.Rect(0, 0, w55va91.Panel.W, w55va91.Panel.H))
	for i, v := range px {
		im.Pix[4*i], im.Pix[4*i+1], im.Pix[4*i+2], im.Pix[4*i+3] = byte(v>>16), byte(v>>8), byte(v), 255
	}
	f, _ := os.Create(name)
	png.Encode(f, im)
	f.Close()
}

func writeWAV(name string, pcm []int16, rate int) {
	b := make([]byte, 44+2*len(pcm))
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+2*len(pcm)))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 2)
	binary.LittleEndian.PutUint32(b[24:], uint32(rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(rate*4))
	binary.LittleEndian.PutUint16(b[32:], 4)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(2*len(pcm)))
	for i, v := range pcm {
		binary.LittleEndian.PutUint16(b[44+2*i:], uint16(v))
	}
	os.WriteFile(name, b, 0o644)
}
