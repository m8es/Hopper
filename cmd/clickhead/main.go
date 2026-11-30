// clickhead runs the ClickStart machine without a window, for development.
//
//	clickhead -bios clikstrt.bin [-cart game.bin] -frames 600 -shot out.png [-io]
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"sort"
	"strings"

	"leapemu/systems/spg2xx"
)

func words(path string) []uint16 {
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	w := make([]uint16, len(b)/2)
	for i := range w {
		w[i] = uint16(b[i*2]) | uint16(b[i*2+1])<<8
	}
	return w
}

func main() {
	bios := flag.String("bios", "", "BIOS ROM")
	cart := flag.String("cart", "", "cartridge ROM")
	frames := flag.Int("frames", 300, "frames to run")
	shot := flag.String("shot", "", "PNG screenshot at the end; with -every, a numbered series")
	every := flag.Int("every", 0, "also save a screenshot every N frames")
	io := flag.Bool("io", false, "log first use of registers that are not modelled")
	prof := flag.Int("prof", 0, "from this frame on, count where the program runs")
	trap := flag.Bool("trap", false, "stop when the program leaves ROM and show how it got there")
	script := flag.String("in", "", "input script: frame:k=code frame:b=code frame:m=dx,dy, separated by spaces")
	dump := flag.Bool("dump", false, "print picture registers at the end")
	wav := flag.String("wav", "", "write the sound to this WAV file")
	vlog := flag.Bool("voice", false, "log commands sent to the speech chip")
	ramdiff := flag.String("ramdiff", "", "f1,f2: list RAM words that differ between two frames")
	ports := flag.String("ports", "", "f1,f2: count port register bit changes between two frames")
	eep := flag.String("eeprom", "", "profile memory file: loaded at start if present, written at the end")
	lst := flag.String("loadstate", "", "start from this save state")
	flag.Parse()
	m := spg2xx.New(words(*bios))
	if *cart != "" {
		m.Cart = words(*cart)
		m.CPU.Reset() // the reset vector comes from the cartridge
	}
	if *io {
		m.Debug = os.Stderr
	}
	if *lst != "" {
		f, err := os.Open(*lst)
		if err == nil {
			var st *spg2xx.State
			if st, err = spg2xx.ReadState(f, false); err == nil {
				err = m.RestoreState(st)
			}
			f.Close()
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "loadstate:", err)
			os.Exit(1)
		}
	}
	if *eep != "" {
		if *io {
			n := 0
			m.EEPROMLog(func(ev string, b byte) {
				if n++; n > 3000 {
					return
				}
				if ev == "S" || ev == "P" {
					fmt.Fprintf(os.Stderr, " %s", ev)
					if ev == "P" {
						fmt.Fprintf(os.Stderr, " @%d\n", m.Frames)
					}
				} else {
					fmt.Fprintf(os.Stderr, " %s%02x", ev, b)
				}
			})
		}
		if b, err := os.ReadFile(*eep); err == nil {
			m.SetEEPROM(b)
		}
		defer func() {
			b, dirty := m.EEPROM(true)
			fmt.Fprintln(os.Stderr, "eeprom changed:", dirty)
			os.WriteFile(*eep, b, 0o644)
		}()
	}
	save := func(name string) {
		img := image.NewRGBA(image.Rect(0, 0, spg2xx.ScreenW, spg2xx.ScreenH))
		m.Render(img.Pix)
		f, _ := os.Create(name)
		png.Encode(f, img)
		f.Close()
	}
	if *trap {
		var h [64]uint32
		m.CPU.Hist = &h
		done := false
		m.Trap = func() bool {
			if l := m.CPU.LPC(); !done && l < 0x4000 && l >= 0x2800 {
				done = true
				for i := 0; i < 64; i++ {
					fmt.Fprintf(os.Stderr, "%06x ", h[(m.CPU.HistN+i)&63])
				}
				fmt.Fprintf(os.Stderr, "\n%s\n", m.CPU)
				return true
			}
			return done
		}
	}
	var pcm []int16
	if *wav != "" {
		m.AudioOut = func(b []int16) { pcm = append(pcm, b...) }
		defer func() {
			f, _ := os.Create(*wav)
			n := uint32(len(pcm) * 2)
			hdr := make([]byte, 44)
			copy(hdr, "RIFF")
			binary.LittleEndian.PutUint32(hdr[4:], 36+n)
			copy(hdr[8:], "WAVEfmt ")
			binary.LittleEndian.PutUint32(hdr[16:], 16)
			binary.LittleEndian.PutUint16(hdr[20:], 1)
			binary.LittleEndian.PutUint16(hdr[22:], 2)
			binary.LittleEndian.PutUint32(hdr[24:], spg2xx.AudioRate)
			binary.LittleEndian.PutUint32(hdr[28:], spg2xx.AudioRate*4)
			binary.LittleEndian.PutUint16(hdr[32:], 4)
			binary.LittleEndian.PutUint16(hdr[34:], 16)
			copy(hdr[36:], "data")
			binary.LittleEndian.PutUint32(hdr[40:], n)
			f.Write(hdr)
			binary.Write(f, binary.LittleEndian, pcm)
			f.Close()
			var peak, nz int
			for _, v := range pcm {
				if v != 0 {
					nz++
				}
				if int(v) > peak {
					peak = int(v)
				}
			}
			fmt.Fprintf(os.Stderr, "sound: %d samples, %d non-zero, peak %d\n", len(pcm)/2, nz, peak)
		}()
	}
	if *vlog {
		blocks, last := 0, uint16(1)
		m.VoiceLog = func(cmd uint16) {
			if cmd == 0 {
				blocks++
				last = 0
				return
			}
			if last == 0 {
				fmt.Fprintf(os.Stderr, "  [%d blocks]\n", blocks)
				blocks = 0
			}
			last = cmd
			fmt.Fprintf(os.Stderr, "voice %5d: %04x  left %d blocks, data at %02x%04x\n", m.Frames, cmd, (uint32(m.RAM[0x12fe])<<16|uint32(m.RAM[0x12fd]))/30, m.RAM[0x12fb], m.RAM[0x12fa])
		}
	}
	var pf1, pf2 uint64
	fmt.Sscanf(*ports, "%d,%d", &pf1, &pf2)
	portLast := map[uint32]uint16{}
	portChg := map[uint32]*[16]int{}
	var portSeq []string
	if *ports != "" {
		m.PortLog = func(r uint32, v uint16) {
			if m.Frames < pf1 || m.Frames >= pf2 {
				portLast[r] = v
				return
			}
			d := portLast[r] ^ v
			portLast[r] = v
			if portChg[r] == nil {
				portChg[r] = new([16]int)
			}
			for b := 0; b < 16; b++ {
				if d>>uint(b)&1 != 0 {
					portChg[r][b]++
				}
			}
			if d != 0 && (r < 0x0b || d&^0x1c00 != 0) && len(portSeq) < 400 {
				portSeq = append(portSeq, fmt.Sprintf("%02x=%04x", r, v))
			}
		}
		defer func() {
			for r, c := range portChg {
				fmt.Fprintf(os.Stderr, "port reg %02x bit changes (bit0..15): %v\n", r, *c)
			}
			fmt.Fprintln(os.Stderr, strings.Join(portSeq, " "))
		}()
	}
	hist := map[uint32]int{}
	type ev struct {
		frame int
		kind  byte
		a, b  int
	}
	var evs []ev
	for _, f := range strings.Fields(*script) {
		var e ev
		if n, _ := fmt.Sscanf(f, "%d:%c=%d,%d", &e.frame, &e.kind, &e.a, &e.b); n >= 3 {
			evs = append(evs, e)
		}
	}
	var rf1, rf2 int
	fmt.Sscanf(*ramdiff, "%d,%d", &rf1, &rf2)
	var snapRAM [0x2800]uint16
	for i := 0; i < *frames; i++ {
		if *ramdiff != "" && i == rf1 {
			snapRAM = m.RAM
		}
		if *ramdiff != "" && i == rf2 {
			for a := range snapRAM {
				if d := int(int16(m.RAM[a] - snapRAM[a])); d != 0 && d > -400 && d < 400 {
					fmt.Fprintf(os.Stderr, "ram %04x: %d -> %d (%+d)\n", a, int16(snapRAM[a]), int16(m.RAM[a]), d)
				}
			}
		}
		for _, e := range evs {
			if e.frame == i {
				switch e.kind {
				case 'k':
					m.Pad.Key1 = byte(e.a)
				case 'b':
					m.Pad.Key2 = byte(e.a)
				case 's':
					m.Pad.Buttons = byte(e.a)
				case 'm':
					m.Pad.DX += e.a
					m.Pad.DY += e.b
				}
			}
		}
		if *prof > 0 && i >= *prof {
			for l := 0; l < 2000; l++ {
				for k := 0; k < 37; k++ {
					m.CPU.Step()
				}
				hist[m.CPU.LPC()&^0xf]++
			}
		}
		m.RunFrame()
		if *every > 0 && *shot != "" && (i+1)%*every == 0 {
			save(fmt.Sprintf("%s.%04d.png", *shot, i+1))
		}
	}
	if *shot != "" {
		save(*shot)
	}
	if *prof > 0 {
		type kv struct {
			a uint32
			n int
		}
		var l []kv
		for a, n := range hist {
			l = append(l, kv{a, n})
		}
		sort.Slice(l, func(i, j int) bool { return l[i].n > l[j].n })
		for i := 0; i < len(l) && i < 25; i++ {
			fmt.Fprintf(os.Stderr, "%06x %d\n", l[i].a, l[i].n)
		}
		sp := uint32(m.CPU.R[0])
		fmt.Fprint(os.Stderr, "stack:")
		for a := sp + 1; a < sp+40 && a < 0x2800; a++ {
			fmt.Fprintf(os.Stderr, " %04x", m.RAM[a])
		}
		fmt.Fprintln(os.Stderr)
	}
	if *dump {
		for r := 0x10; r < 0x80; r += 8 {
			fmt.Fprintf(os.Stderr, "ppu %02x:", r)
			for i := 0; i < 8; i++ {
				fmt.Fprintf(os.Stderr, " %04x", m.PPU[r+i])
			}
			fmt.Fprintln(os.Stderr)
		}
		fmt.Fprint(os.Stderr, "spu 3400:")
		for i := 0; i < 0x19; i++ {
			fmt.Fprintf(os.Stderr, " %04x", m.SPU[0x400+i])
		}
		fmt.Fprint(os.Stderr, "\nspu ch0:")
		for i := 0; i < 16; i++ {
			fmt.Fprintf(os.Stderr, " %04x", m.SPU[i])
		}
		fmt.Fprintf(os.Stderr, "\nspu writes %d\n", m.SPUWrites)
		fmt.Fprint(os.Stderr, "pal:")
		for i := 0; i < 32; i++ {
			fmt.Fprintf(os.Stderr, " %04x", m.PPU[0x300+i])
		}
		fmt.Fprint(os.Stderr, "\nmap1:")
		for i := uint32(0); i < 8; i++ {
			fmt.Fprintf(os.Stderr, " %04x/%04x", m.Read(uint32(m.PPU[0x14])+i), m.Read(uint32(m.PPU[0x15])+i))
		}
		fmt.Fprint(os.Stderr, "\nmap2:")
		for i := uint32(0); i < 8; i++ {
			fmt.Fprintf(os.Stderr, " %04x/%04x", m.Read(uint32(m.PPU[0x1a])+i), m.Read(uint32(m.PPU[0x1b])+i))
		}
		fmt.Fprintln(os.Stderr)
	}
	fmt.Fprintf(os.Stderr, "voice: %s  ram 1353=%04x 12ff=%04x 1301=%04x 1300=%04x 12fd=%04x io21=%04x io22=%04x\n", m.VoiceState(), m.RAM[0x1353], m.RAM[0x12ff], m.RAM[0x1301], m.RAM[0x1300], m.RAM[0x12fd], m.IO[0x21], m.IO[0x22])
	fmt.Fprintf(os.Stderr, "frames %d, instructions %d, unknown ops %d\n%s\n", m.Frames, m.CPU.Insns, m.UnknownOp, m.CPU)
	fmt.Fprintf(os.Stderr, "ppu: p1 %04x %04x %04x %04x %04x %04x  p2 %04x %04x %04x %04x %04x %04x  seg %04x %04x %04x  spr %04x  irq %04x/%04x  io irq %04x/%04x  extmem %04x\n",
		m.PPU[0x10], m.PPU[0x11], m.PPU[0x12], m.PPU[0x13], m.PPU[0x14], m.PPU[0x15], m.PPU[0x16], m.PPU[0x17], m.PPU[0x18], m.PPU[0x19], m.PPU[0x1a], m.PPU[0x1b],
		m.PPU[0x20], m.PPU[0x21], m.PPU[0x22], m.PPU[0x42], m.PPU[0x62], m.PPU[0x63], m.IO[0x21], m.IO[0x22], m.IO[0x23])
}
