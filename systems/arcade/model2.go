package arcade

import (
	"encoding/binary"
	"fmt"

	"leapemu/core/i960"
)

// Sega Model 2 (1994-1998): an Intel i960KB main processor, a geometry
// processor (Model 2A: Fujitsu's TGP) feeding a polygon renderer, the
// tile generator of the System 24 family, and a 68000 with an SCSP for
// sound. Written from public descriptions of the board: its address map,
// system registers and the ROM layouts of the published set lists.

func init() {
	var roms []ROM
	pair := func(a, b string, size, off int, region string) {
		roms = append(roms,
			ROM{Name: a, Size: size, Region: region, Offset: off, Stride: 4, Chunk: 2},
			ROM{Name: b, Size: size, Region: region, Offset: off + 2, Stride: 4, Chunk: 2})
	}
	pair("epr-19696.15", "epr-19697.16", 0x80000, 0, "prog")
	pair("epr-19694.13", "epr-19695.14", 0x80000, 0x100000, "prog")
	pair("mpr-19700.7", "mpr-19701.8", 0x400000, 0, "data")
	pair("mpr-19702.9", "mpr-19703.10", 0x400000, 0x800000, "data") // the TGP's program at 0x748000
	pair("mpr-19704.11", "mpr-19705.12", 0x400000, 0x1000000, "data")
	pair("epr-19698.5", "epr-19699.6", 0x80000, 0x1800000, "data")
	pair("mpr-19715.17", "mpr-19714.18", 0x400000, 0, "poly")
	pair("mpr-19713.19", "mpr-19712.20", 0x400000, 0x800000, "poly")
	pair("mpr-19711.21", "mpr-19710.22", 0x400000, 0x1000000, "poly")
	pair("mpr-19709.23", "mpr-19708.24", 0x400000, 0x1800000, "poly")
	pair("mpr-19716.25", "mpr-19717.26", 0x400000, 0, "tex")
	pair("mpr-19718.27", "mpr-19719.28", 0x400000, 0x800000, "tex")
	roms = append(roms,
		ROM{Name: "epr-19707.29", Size: 0x80000, Region: "unk", Offset: 0},
		ROM{Name: "epr-19706.30", Size: 0x80000, Region: "unk", Offset: 0x80000},
		ROM{Name: "epr-19720.31", Size: 0x80000, Region: "sndcpu", Swap: true, Stride: 2, Chunk: 2},
		ROM{Name: "mpr-19721.32", Size: 0x400000, Region: "samples", Swap: true, Stride: 2, Chunk: 2},
		ROM{Name: "mpr-19722.34", Size: 0x400000, Region: "samples", Offset: 0x400000, Swap: true, Stride: 2, Chunk: 2},
	)
	register(&Set{Name: "hotd", Title: "The House of the Dead", Year: "1997", Maker: "Sega",
		ROMs: roms, Board: "Model 2A-CRX", New: func(rs Regions, dips uint32) (Game, error) {
			return newModel2(rs)
		}})
}

const (
	m2Clock = 25000000
	m2FPS   = 57.5
	m2W     = 496
	m2H     = 384
)

type model2 struct {
	cpu  *i960.CPU
	prog []byte
	data []byte
	poly []byte // the polygon (model) ROMs, also at 0x06000000
	tex  []byte // the texture ROMs
	ram  []byte // 0x00200000 (256 KB)
	ram2 []byte // 0x00500000 (1 MB)
	back []byte // 0x01D00000 backup RAM
	tile []byte // 0x01000000 the tile generator's memory and registers
	pal  []byte // 0x01800000 palette and colour tables
	buf  []byte // 0x00900000 the polygon buffer
	ftab []byte // 0x00800000 the geometry function table (in and out counts)
	r10  []byte // 0x10000000
	r11  []byte // 0x11000000

	irqSt, irqEn uint32
	geoFlip      uint32 // 0x0098000C bit 2: toggles as each frame is drawn
	timer        [4]int // the timers' remaining clocks (0: stopped); each raises bit 2+n

	unmapped map[uint32]int // debugging: unknown addresses touched
	in       Input
	pix      []byte
	frames   int
}

func newModel2(rs Regions) (Game, error) {
	g := &model2{prog: rs["prog"], data: rs["data"], poly: rs["poly"], tex: rs["tex"],
		ram: make([]byte, 0x40000), ram2: make([]byte, 0x100000), back: make([]byte, 0x4000),
		ftab: make([]byte, 0x4000), r10: make([]byte, 0x200000), r11: make([]byte, 0x800000),
		tile: make([]byte, 0x100000), pal: make([]byte, 0x40000), buf: make([]byte, 0x100000),
		unmapped: map[uint32]int{}}
	g.cpu = i960.New(g)
	g.cpu.Reset()
	return g, nil
}

func (g *model2) FrameRate() float64 { return m2FPS }
func (g *model2) TakeAudio() []byte  { return nil }

func (g *model2) note(a uint32, what string) {
	k := a &^ 3
	if g.unmapped[k] == 0 && len(g.unmapped) < 4096 && m2Log != nil {
		m2Log(fmt.Sprintf("%s %08x at pc %08x", what, a, g.cpu.IP))
	}
	g.unmapped[k]++
}

// m2Log sees the first touch of each unknown address (debugging).
var m2Log func(string)

// mem finds plain memory at a: the slice from a on, or nil.
func (g *model2) mem(a uint32) []byte {
	switch {
	case a < 0x200000:
		return g.prog[a:]
	case a >= 0x200000 && a < 0x240000:
		return g.ram[a-0x200000:]
	case a >= 0x500000 && a < 0x600000:
		return g.ram2[a-0x500000:]
	case a >= 0x00800000 && a < 0x00803000:
		return g.ftab[a-0x00800000:]
	case a >= 0x10000000 && a < 0x10200000:
		return g.r10[a-0x10000000:]
	case a >= 0x11000000 && a < 0x11800000:
		return g.r11[a-0x11000000:]
	case a >= 0x00900000 && a < 0x00980000:
		return g.buf[a-0x00900000:]
	case a >= 0x01000000 && a < 0x01100000:
		return g.tile[a-0x01000000:]
	case a >= 0x01800000 && a < 0x01840000:
		return g.pal[a-0x01800000:]
	case a >= 0x01D00000 && a < 0x01D04000:
		return g.back[a-0x01D00000:]
	case a >= 0x02000000 && a < 0x04000000:
		if o := a - 0x02000000; int(o) < len(g.data) {
			return g.data[o:]
		}

	}
	return nil
}

func (g *model2) Read32(a uint32) uint32 {
	if m := g.mem(a); len(m) >= 4 {
		return binary.LittleEndian.Uint32(m)
	}
	return g.io32(a)
}

func (g *model2) Read16(a uint32) uint16 {
	if m := g.mem(a); len(m) >= 2 {
		return binary.LittleEndian.Uint16(m)
	}
	return uint16(g.io32(a&^3) >> (8 * (a & 2)))
}

func (g *model2) Read8(a uint32) uint8 {
	if m := g.mem(a); len(m) >= 1 {
		return m[0]
	}
	return uint8(g.io32(a&^3) >> (8 * (a & 3)))
}

func (g *model2) writable(a uint32) []byte {
	if a < 0x200000 {
		return nil
	}
	if a >= 0x02000000 && a < 0x08000000 {
		return nil
	}
	return g.mem(a)
}

func (g *model2) Write32(a, v uint32) {
	if m := g.writable(a); len(m) >= 4 {
		binary.LittleEndian.PutUint32(m, v)
		return
	}
	if g.cpu.Internal(a, v) {
		return
	}
	g.ioW32(a, v, 0xFFFFFFFF)
}

func (g *model2) Write16(a uint32, v uint16) {
	if m := g.writable(a); len(m) >= 2 {
		binary.LittleEndian.PutUint16(m, v)
		return
	}
	sh := 8 * (a & 2)
	g.ioW32(a&^3, uint32(v)<<sh, 0xFFFF<<sh)
}

func (g *model2) Write8(a uint32, v uint8) {
	if m := g.writable(a); len(m) >= 1 {
		m[0] = v
		return
	}
	sh := 8 * (a & 3)
	g.ioW32(a&^3, uint32(v)<<sh, 0xFF<<sh)
}

// io32 reads the registers.
func (g *model2) io32(a uint32) uint32 {
	switch a {
	case 0x00E80000:
		return g.irqSt
	case 0x00E80004:
		return g.irqEn
	case 0x01C00000: // the cabinet inputs (active low); byte 2 bit 5 a ready line
		return 0xFFFFFFFF
	case 0x0098000C:
		return g.geoFlip
	case 0x00980004: // the geometry processor's status: bit 0 its output FIFO is empty
		return 1
	case 0x01C80000: // the sound board's port: data, then status (bit 0 ready)
		return 0x00010000
	case 0x01C00018: // the I/O board's serial port: always ready (bits 2, 3 of byte 1A)
		return 0x000C0000
	}
	g.note(a, "read")
	return 0
}

// ioW32 writes the registers (mask: the bytes written).
func (g *model2) ioW32(a, v, mask uint32) {
	switch a {
	case 0x00E80000: // the interrupt status: zero bits acknowledge
		g.irqSt &= v | ^mask
		g.irqLines()
		return
	case 0x00E80004:
		g.irqEn = g.irqEn&^mask | v&mask
		g.irqLines()
		return
	case 0x00F00000, 0x00F00004, 0x00F00008, 0x00F0000C: // timers: a count of 25 MHz clocks
		g.timer[(a>>2)&3] = int(v & 0xFFFFF)
		return
	}
	g.note(a, fmt.Sprintf("write %08x to", v))
}

// irqLines drives the processor's pins: the vertical blank (bit 0) on
// INT0, the rest on INT2.
func (g *model2) irqLines() {
	act := g.irqSt & g.irqEn
	g.cpu.SetIRQ(0, act&1 != 0)
	g.cpu.SetIRQ(2, act&^1 != 0)
}

func (g *model2) RunFrame(in Input) {
	g.in = in
	per := m2Clock / 2 / 57
	const chunk = 256 // instructions between timer updates (two clocks each)
	for i := 0; i < per; i += chunk {
		for k := 0; k < chunk; k++ {
			g.cpu.Step()
		}
		for n := range g.timer {
			if g.timer[n] > 0 {
				if g.timer[n] -= 2 * chunk; g.timer[n] <= 0 {
					g.timer[n] = 0
					g.irqSt |= 4 << n
					g.irqLines()
				}
			}
		}
	}
	g.geoFlip ^= 4
	g.irqSt |= 1 // the vertical blank
	g.irqLines()
	g.frames++
}

func (g *model2) Screen(dst []byte) ([]byte, int, int) {
	n := m2W * m2H * 4
	if len(dst) < n {
		dst = make([]byte, n)
	}
	for i := 3; i < n; i += 4 {
		dst[i] = 0xFF
	}
	return dst[:n], m2W, m2H
}
