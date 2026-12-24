package arcade

import (
	"encoding/binary"
	"fmt"

	"leapemu/core/i960"
	"leapemu/core/mb86233"
	"leapemu/core/mb86235"
)

// Sega Model 2 (1994-1998): an Intel i960KB main processor, a geometry
// processor (Model 2C: Fujitsu's MB86235 "TGPx4") feeding a polygon
// renderer, the tile generator of the System 24 family, and a 68000 with
// an SCSP for sound. The address map, registers and ROM layouts follow
// the published descriptions (MAME's driver, as facts).

func init() {
	hotd := func(name, title, p15, p16, parent string) {
		var roms []ROM
		pair := func(a, b string, size, off int, region string) {
			roms = append(roms,
				ROM{Name: a, Size: size, Region: region, Offset: off, Stride: 4, Chunk: 2},
				ROM{Name: b, Size: size, Region: region, Offset: off + 2, Stride: 4, Chunk: 2})
		}
		pair(p15, p16, 0x80000, 0, "prog")
		pair("epr-19694.13", "epr-19695.14", 0x80000, 0x100000, "prog")
		pair("mpr-19704.11", "mpr-19705.12", 0x400000, 0, "data")
		pair("mpr-19702.9", "mpr-19703.10", 0x400000, 0x800000, "data")
		pair("mpr-19700.7", "mpr-19701.8", 0x400000, 0x1000000, "data")
		pair("epr-19698.5", "epr-19699.6", 0x80000, 0x1800000, "data")
		pair("epr-19707.29", "epr-19706.30", 0x80000, 0, "copro")
		pair("mpr-19715.17", "mpr-19711.21", 0x400000, 0, "poly")
		pair("mpr-19714.18", "mpr-19710.22", 0x400000, 0x800000, "poly")
		pair("mpr-19713.19", "mpr-19709.23", 0x400000, 0x1000000, "poly")
		pair("mpr-19712.20", "mpr-19708.24", 0x400000, 0x1800000, "poly")
		pair("mpr-19718.27", "mpr-19716.25", 0x400000, 0, "tex")
		pair("mpr-19719.28", "mpr-19717.26", 0x400000, 0x800000, "tex")
		roms = append(roms,
			ROM{Name: "epr-19720.31", Size: 0x80000, Region: "sndcpu", Swap: true, Stride: 2, Chunk: 2},
			ROM{Name: "mpr-19721.32", Size: 0x400000, Region: "samples", Swap: true, Stride: 2, Chunk: 2},
			ROM{Name: "mpr-19722.34", Size: 0x400000, Region: "samples", Offset: 0x400000, Swap: true, Stride: 2, Chunk: 2},
		)
		register(&Set{Name: name, Title: title, Year: "1997", Maker: "Sega", Parent: parent,
			ROMs: roms, Board: "Model 2C-CRX", New: func(rs Regions, dips uint32) (Game, error) {
				data := make([]byte, 0x2000000)
				copy(data, rs["data"])
				for o := 0x1900000; o < len(data); o += 0x100000 { // the data EPROMs repeat through the last 8 MB
					copy(data[o:o+0x100000], data[0x1800000:0x1900000])
				}
				rs["data"] = data
				g, err := newModel2(rs)
				if err == nil {
					g.(*model2).hotd = true
				}
				return g, err
			}})
	}
	hotd("hotd", "The House of the Dead (Revision A)", "epr-19696a.15", "epr-19697a.16", "")
	hotd("hotdo", "The House of the Dead", "epr-19696.15", "epr-19697.16", "hotd")
}

const (
	m2Clock   = 25000000 // the i960
	m2Copro   = 20000000 // the TGPx4
	m2FPS     = 57.52
	m2W       = 496
	m2H       = 384
	m2Slice   = 256 // instructions run between the two processors' turns
	m2BufSize = 0x20000
)

type model2 struct {
	cpu   *i960.CPU
	copro *mb86235.CPU // Model 2C's coprocessor
	tgp   *mb86233.CPU // or the TGP, on a 2A
	prog  []byte
	data  []byte // 32 MB: the last 8 MB repeat the small data EPROMs
	cdata []byte // the TGPx4's data ROM
	poly  []byte // the polygon (model) ROMs
	tex   []byte // the texture ROMs
	ram   []byte // 0x00200000 (256 KB)
	ram2  []byte // 0x00500000 (1 MB)
	back  []byte // 0x01D00000 backup RAM
	buf   []byte // 0x00900000 the geometry buffer (shared with the TGPx4)
	tile  []byte // 0x01000000 the tile generator's memory
	char  []byte // 0x01080000 its characters
	pal   []byte // 0x01800000 palette
	xlat  []byte // 0x01810000 colour tables
	luma  []byte // 0x11400000
	texR  []byte // 0x11000000 texture RAM (0 and 1)

	irqSt, irqEn uint32
	timer        [4]int // remaining 25 MHz clocks (0: stopped)
	videoCtl     uint32
	renderMode   uint32
	frameNum     uint32

	coproCtl uint32
	coproCnt int
	fifoIn   []uint32
	fifoOut  []uint32
	geoCtl   uint32
	geoWrite uint32 // where geometry commands go in the buffer
	geoRead  uint32

	link         m2link
	tgpBus       *m2TGPBus
	geo          *m2Geo
	snd          *m2sound
	sndFrac      float64
	uartMode     bool   // the UART's next control write is a mode byte
	uartTx       bool   // transmitting is enabled
	uartHold     uint64 // the UART is busy sending until this instruction count
	eeprom       *eeprom93c46
	ioPort       [7]uint8
	ioCfg        uint8
	ioCtrl       bool    // port A bit 0: port B reads the EEPROM
	gunMux       uint8   // the light guns' serial multiplexer
	gunX, gunY   float32 // player 1's aim, 0-1 across the screen
	crtcX, crtcY int     // the 3D's screen offsets, from the sync registers

	cab    string   // the cabinet's controls, when not The House of the Dead's
	adc    [8]uint8 // their analog readings
	adcN   uint8    // the next one read
	gear   int      // a racing cabinet's, from 0
	prevP1 uint32   // last frame's controls
	hotd   bool     // The House of the Dead (it has an AI player)

	unmapped map[uint32]int // debugging: unknown addresses touched
	in       Input
	pix      []byte
	frames   int
}

func newModel2(rs Regions) (Game, error) {
	data := rs["data"]
	if len(data) < 0x2000000 {
		d := make([]byte, 0x2000000)
		copy(d, data)
		data = d
	}
	g := &model2{prog: rs["prog"], data: data, cdata: rs["copro"], poly: rs["poly"], tex: rs["tex"],
		ram: make([]byte, 0x40000), ram2: make([]byte, 0x100000), back: make([]byte, 0x4000),
		buf: make([]byte, m2BufSize), tile: make([]byte, 0x10000), char: make([]byte, 0x80000),
		pal: make([]byte, 0x4000), xlat: make([]byte, 0xC000), luma: make([]byte, 0x10000),
		texR: make([]byte, 0x400000), unmapped: map[uint32]int{}}
	for i := range g.back {
		g.back[i] = 0xFF
	}
	g.geo = &m2Geo{owner: g, zClip: 0xFF}
	g.eeprom = newEEPROM93C46()
	g.snd = newM2Sound(rs["sndcpu"], rs["samples"])
	g.uartMode = true
	g.ioCfg = 0xFF
	g.gunX, g.gunY = 0.5, 0.5
	for i := range g.ioPort {
		g.ioPort[i] = 0xFF
	}
	g.crtcX, g.crtcY = 84, 130
	g.cpu = i960.New(g)
	g.cpu.Reset()
	if t := rs["tgptab"]; len(t) > 0 {
		newM2TGP(g, t)
	} else {
		g.copro = mb86235.New(&m2CoproBus{g}, &m2FIFOs{g})
	}
	return g, nil
}

func (g *model2) FrameRate() float64 { return m2FPS }
func (g *model2) TakeAudio() []byte  { return g.snd.take() }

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
	case a >= 0x00900000 && a < 0x00980000:
		return g.buf[(a-0x00900000)&(m2BufSize-1):]
	case a >= 0x01000000 && a < 0x01200000:
		switch o := a & 0xFFFFF; {
		case o < 0x10000:
			return g.tile[o:]
		case o >= 0x80000:
			return g.char[o-0x80000:]
		}
	case a >= 0x01800000 && a < 0x01804000:
		return g.pal[a-0x01800000:]
	case a >= 0x01810000 && a < 0x0181C000:
		return g.xlat[a-0x01810000:]
	case a >= 0x01D00000 && a < 0x01D04000:
		return g.back[a-0x01D00000:]
	case a >= 0x02000000 && a < 0x04000000:
		return g.data[a-0x02000000:]
	case a >= 0x06000000 && a < 0x07000000:
		return g.data[a-0x06000000+0x1000000:]
	case a >= 0x11000000 && a < 0x11400000:
		return g.texR[a-0x11000000:]
	case a >= 0x11400000 && a < 0x11410000:
		return g.luma[a-0x11400000:]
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
	if a < 0x200000 || a >= 0x02000000 && a < 0x08000000 {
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
	switch {
	case a == 0x00E80000:
		return g.irqSt
	case a == 0x00E80004:
		return g.irqEn
	case a >= 0x00F00000 && a < 0x00F00010:
		if g.timer[a>>2&3] == 0 { // stopped
			return 0xFFFFF
		}
		return uint32(g.timer[a>>2&3]/2) & 0xFFFFF
	case a == 0x00980000:
		return g.coproCtl
	case a == 0x00980004: // bit 0: the TGPx4's output FIFO is empty
		if len(g.fifoOut) == 0 {
			return 1
		}
		return 0
	case a == 0x0098000C: // the frame being drawn (bit 2) and the video control bits
		return (g.frameNum&1)<<2 | g.videoCtl&3
	case a == 0x00980014:
		if g.coproCnt == 0 {
			return 0xFFFFFFFF
		}
		return 0
	case a >= 0x00980030 && a < 0x00980040: // the geometry chip's ID string
		id := "\x00TAH\x00AKO\x00ZAK\x00MTK"
		o := a - 0x00980030
		return uint32(id[o]) | uint32(id[o+1])<<8 | uint32(id[o+2])<<16 | uint32(id[o+3])<<24
	case a >= 0x00884000 && a < 0x00888000: // the TGPx4's output
		return g.popOut()
	case a == 0x00802008:
		return g.geoWrite
	case a == 0x00803008:
		return g.geoRead
	case a >= 0x10000000 && a < 0x10200000:
		return g.renderMode
	case a >= 0x12000000 && a < 0x12800000: // a 2A's texture RAM: 16 bits a word
		return uint32(binary.LittleEndian.Uint16(g.texR[m2aTexel(a):]))
	case a >= 0x12800000 && a < 0x12820000:
		return uint32(g.luma[a>>2&0x7FFF*2])
	case a >= 0x10400000 && a < 0x10600000: // the polygons drawn
		return uint32(len(g.geo.polys))
	case a&^0x10000 >= 0x01A00000 && a&^0x10000 < 0x01A04004: // the link board
		return g.link.read(a & 0xFFFF)
	case a >= 0x01C00000 && a < 0x01C00020: // the I/O chip: a register in bytes 0 and 2
		n := (a - 0x01C00000) / 2
		return uint32(g.ioRead(n)) | uint32(g.ioRead(n+1))<<16
	case a == 0x01C80000: // the sound board's UART: data, then status
		st := uint32(0x80) // DSR
		if g.uartHold == 0 {
			st |= 0x05 // TxRDY, TxEMPTY
		}
		return st << 16
	}
	g.note(a, "read")
	return 0
}

// ioW32 writes the registers (mask: the bytes written).
func (g *model2) ioW32(a, v, mask uint32) {
	switch {
	case a == 0x00E80000: // zero bits acknowledge
		g.irqSt &= v | ^mask
		g.irqLines()
		return
	case a == 0x00E80004:
		g.irqEn = g.irqEn&^mask | v&mask
		g.irqLines()
		g.soundIRQ()
		return
	case a >= 0x00E00000 && a < 0x00E00038: // wait states
		return
	case a >= 0x00F00000 && a < 0x00F00010: // a timer starts: a count of 25 MHz clocks
		g.timer[a>>2&3] = int(v&0xFFFFF)*2 + 1
		return
	case a == 0x00980000:
		if (v^g.coproCtl)&0x80000000 != 0 {
			if v&0x80000000 != 0 { // program upload begins
				g.coproCnt = 0
				g.coproHalt(true)
			} else { // and the TGPx4 starts
				g.coproHalt(false)
			}
		}
		g.coproCtl = v
		return
	case a == 0x00980008:
		g.geoCtl = v
		return
	case a == 0x0098000C:
		g.videoCtl = g.videoCtl&^mask | v&mask
		return
	case a >= 0x00880000 && a < 0x00884000: // a function call: its number from the address
		g.fifoIn = append(g.fifoIn, v&0x800FFFFF|((a>>4)&0xFF)<<23)
		return
	case a >= 0x00884000 && a < 0x00888000:
		if g.coproCtl&0x80000000 != 0 { // the program, two words an instruction
			g.coproLoad(v)
		} else {
			g.fifoIn = append(g.fifoIn, v)
		}
		return
	case a >= 0x00804000 && a < 0x00808000: // the geometrizer's program (ignored) or data
		if g.geoCtl&0x80000000 == 0 {
			g.pushGeo(v)
		}
		return
	case a == 0x00801008:
		g.geoWrite = v & 0xFFFFF
		return
	case a == 0x00803008:
		g.geoRead = v & 0xFFFFF
		return
	case a >= 0x00800000 && a < 0x00801000: // geometry commands into the buffer
		fn := (a >> 4) & 0x3F
		switch {
		case v&0x80000000 != 0:
			g.pushGeo(v&0x800FFFFF | fn<<23)
		case a&0xF == 0:
			r := v&0xFFFFF | fn<<23
			if (a>>4)&0xC0 != 0 && fn&0xF == 1 {
				r |= (a >> 10 & 3) << 29
			}
			g.pushGeo(r)
		}
		return
	case a >= 0x00800000 && a < 0x00804000:
		return
	case a >= 0x10000000 && a < 0x10200000:
		g.renderMode = v
		return
	case a >= 0x12000000 && a < 0x12800000:
		if mask&0xFFFF != 0 {
			binary.LittleEndian.PutUint16(g.texR[m2aTexel(a):], uint16(v))
		}
		return
	case a >= 0x12800000 && a < 0x12820000:
		if mask&0xFF != 0 {
			g.luma[a>>2&0x7FFF*2] = byte(v)
		}
		return
	case a == 0x01C80000: // the sound board's UART
		if mask&0xFF != 0 { // data: on to the sound board; busy for a byte's time
			g.snd.midi(uint8(v))
			g.uartHold = g.cpu.Cycles + 2000
		}
		if mask&0xFF0000 != 0 { // mode, then commands (bit 0 transmit enable, bit 6 reset)
			c := uint8(v >> 16)
			switch {
			case g.uartMode:
				g.uartMode = false
			case c&0x40 != 0:
				g.uartMode = true
			default:
				g.uartTx = c&1 != 0
			}
		}
		g.soundIRQ()
		return
	case a&^0x10000 >= 0x01A00000 && a&^0x10000 < 0x01A04004:
		g.link.write(a&0xFFFF, v, mask)
		return
	case a >= 0x01C00000 && a < 0x01C00020:
		n := (a - 0x01C00000) / 2
		if mask&0xFF != 0 {
			g.ioWrite(n, uint8(v))
		}
		if mask&0xFF0000 != 0 {
			g.ioWrite(n+1, uint8(v>>16))
		}
		return
	case a&^0x100000 == 0x01040000: // the horizontal and vertical sync registers place the 3D
		g.crtcX = 84 + int(int16(v))
		return
	case a&^0x100000 == 0x01060000:
		g.crtcY = 130 + int(int16(v))
		return
	case a >= 0x01020000 && a < 0x01080000 || a >= 0x01120000 && a < 0x01180000:
		return
	case a == 0x0181C000: // the 3D's z clip
		g.geo.zClip = v
		return
	}
	g.note(a, fmt.Sprintf("write %08x to", v))
}

// m2aTexel is where a 2A's texture RAM address lies in texR.
func m2aTexel(a uint32) uint32 { return a>>22&1*0x200000 + a>>2&0x7FFFF*2 }

func (g *model2) pushGeo(v uint32) {
	binary.LittleEndian.PutUint32(g.buf[g.geoWrite&(m2BufSize-4):], v)
	g.geoWrite += 4
}

// popOut is a read of the TGPx4's output: the i960 waits on an empty
// FIFO, so the TGPx4 runs until it has written something.
func (g *model2) popOut() uint32 {
	for tries := 0; len(g.fifoOut) == 0 && tries < 400; tries++ {
		if g.coproRun(m2Slice) == 0 {
			break
		}
	}
	if len(g.fifoOut) == 0 {
		return 0
	}
	v := g.fifoOut[0]
	g.fifoOut = g.fifoOut[1:]
	return v
}

// irqLines drives the processor's pins: bit 0 (the vertical blank) on
// INT0, bit 1 on INT1, bits 2-9 on INT2, bits 10-11 on INT3.
func (g *model2) irqLines() {
	r := g.irqSt
	g.cpu.SetIRQ(0, r&1 != 0)
	g.cpu.SetIRQ(1, r&2 != 0)
	g.cpu.SetIRQ(2, r&0x3FC != 0)
	g.cpu.SetIRQ(3, r&0xC00 != 0)
}

// soundIRQ: interrupt bit 10 is the UART ready to send.
func (g *model2) soundIRQ() {
	if g.uartTx && g.uartHold == 0 && g.irqEn&0x400 != 0 {
		g.irqSt |= 0x400
		g.irqLines()
	}
}

// --- the I/O chip (Sega 315-5649) ---

func (g *model2) ioRead(n uint32) uint8 {
	switch {
	case n <= 6:
		if g.ioCfg>>n&1 == 0 {
			return g.ioPort[n]
		}
		return g.ioInput(n)
	case n == 0x0B:
		return 0
	case n == 0x0C: // serial channel 2: the light guns
		return g.gunRead()
	case n == 0x0D: // the serial status: receive buffers full, transmit empty
		return 0x0C
	case n == 0x0F: // the analog inputs, one after another
		v := g.adc[g.adcN]
		g.adcN = (g.adcN + 1) & 7
		return v
	}
	return 0xFF
}

func (g *model2) ioWrite(n uint32, v uint8) {
	switch {
	case n <= 6:
		g.ioPort[n] = v
		if n == 0 { // port A: the EEPROM's lines
			g.ioCtrl = v&1 != 0
			g.eeprom.write(v&0x40 != 0, v&0x80 != 0, v&0x20 != 0)
		}
	case n == 8:
		g.ioCfg = v
	case n == 0x0A:
		g.gunMux = v
	case n == 0x0F:
		g.adcN = v & 7
	}
}

// ioInput is the cabinet: port B the coins, test, service and starts
// (or the EEPROM), port C the guns' triggers; all active low.
func (g *model2) ioInput(n uint32) uint8 {
	in := g.in
	bit := func(on bool, b uint) uint8 {
		if on {
			return 1 << b
		}
		return 0
	}
	if g.cab != "" {
		v := g.cabInput(n)
		if n == 1 && g.ioCtrl {
			v = 0xD0 | v&0x0F
			if g.eeprom.readDO() {
				v |= 0x20
			}
		}
		return v
	}
	switch n {
	case 1:
		v := ^(bit(in.Coin1, 0) | bit(in.Coin2, 1) | bit(in.Test, 2) | bit(in.Svc, 3) |
			bit(in.P1&InStart != 0, 4) | bit(in.P2&InStart != 0, 5))
		if g.ioCtrl {
			do := uint8(0)
			if g.eeprom.readDO() {
				do = 1
			}
			return 0xC0 | do<<5 | 0x10 | v&0x0F
		}
		return v
	case 2:
		return ^(bit(in.P1&(InB1|InB2) != 0, 0) | bit(in.P2&InB1 != 0, 1))
	}
	return 0xFF
}

// The guns report positions in their own units (player 1: x 173-596,
// y 87-380); a shot near the edge is off screen (a reload).
func (g *model2) gunValues() (p1x, p1y uint16, off bool) {
	x, y := g.gunX, g.gunY
	off = g.in.P1&InB2 != 0 || x < 0.02 || x > 0.98 || y < 0.02 || y > 0.98
	if g.in.P1&InB2 != 0 {
		x, y = 0, 0
	}
	// the calibration marks lie 32 pixels in from the screen's sides and
	// 33 from its top and bottom
	if g.cab == "vcop2" {
		return uint16(137 + x*(630-137) + 0.5), uint16(36 + y*(425-36) + 0.5), off
	}
	p1x = uint16(173 + (x*(m2W-1)-32)*(596-173)/(m2W-64) + 0.5)
	p1y = uint16(87 + (y*(m2H-1)-33)*(380-87)/(m2H-66) + 0.5)
	return
}

func (g *model2) gunRead() uint8 {
	p1x, p1y, off := g.gunValues()
	ports := [4]uint16{p1y, p1x, 0xE9, 0x17B}
	if g.gunMux < 8 {
		v := ports[g.gunMux>>1]
		if g.gunMux&1 != 0 {
			return uint8(v >> 8)
		}
		return uint8(v)
	}
	d := uint8(0xFC)
	if off {
		d |= 1
	}
	return d
}

// aim moves player 1's crosshair: an analog stick places it, the
// joystick directions move it.
func (g *model2) aim(in Input) {
	if in.Stick {
		g.gunX = (float32(in.StickX) + 32768) / 65536
		g.gunY = 1 - (float32(in.StickY)+32768)/65536
		return
	}
	const step = 0.018
	if in.P1&InLeft != 0 {
		g.gunX -= step
	}
	if in.P1&InRight != 0 {
		g.gunX += step
	}
	if in.P1&InUp != 0 {
		g.gunY -= step
	}
	if in.P1&InDown != 0 {
		g.gunY += step
	}
	g.gunX = min(max(g.gunX, 0), 1)
	g.gunY = min(max(g.gunY, 0), 1)
}

// --- the TGPx4's buses ---

type m2CoproBus struct{ g *model2 }

func (b *m2CoproBus) Read32(a uint32) uint32 {
	g := b.g
	switch {
	case a >= 0x400000 && a < 0x800000:
		return binary.LittleEndian.Uint32(g.buf[(a*4)&(m2BufSize-4):])
	case a >= 0x800000 && a < 0xA00000:
		if o := int(a-0x800000) * 4; o+4 <= len(g.cdata) {
			return binary.LittleEndian.Uint32(g.cdata[o:])
		}
	}
	return 0
}

func (b *m2CoproBus) Write32(a, v uint32) {
	if a >= 0x400000 && a < 0x800000 {
		binary.LittleEndian.PutUint32(b.g.buf[(a*4)&(m2BufSize-4):], v)
	}
}

type m2FIFOs struct{ g *model2 }

func (f *m2FIFOs) Pop() uint32 {
	g := f.g
	v := g.fifoIn[0]
	g.fifoIn = g.fifoIn[1:]
	return v
}
func (f *m2FIFOs) Push(v uint32)  { f.g.fifoOut = append(f.g.fifoOut, v) }
func (f *m2FIFOs) InEmpty() bool  { return len(f.g.fifoIn) == 0 }
func (f *m2FIFOs) InFull() bool   { return len(f.g.fifoIn) >= 8 }
func (f *m2FIFOs) OutEmpty() bool { return len(f.g.fifoOut) == 0 }
func (f *m2FIFOs) OutFull() bool  { return len(f.g.fifoOut) >= 8 }
func (f *m2FIFOs) ClearIn()       { f.g.fifoIn = f.g.fifoIn[:0] }
func (f *m2FIFOs) ClearOut()      { f.g.fifoOut = f.g.fifoOut[:0] }

// --- running ---

func (g *model2) RunFrame(in Input) {
	if g.cab == "manxtt" && (g.frames >= 600 && g.frames < 606 || g.frames >= 700 && g.frames < 706) {
		in.Test = true // into the test menu and out: past the wait for the cabinet's moving bike
	}
	g.in = in
	g.aim(in)
	if g.cab != "" {
		g.controls(in)
	}
	per := m2Clock / 2 / 57
	coproSlice := m2Copro / 57 * m2Slice / per
	if g.tgp != nil {
		coproSlice = m2TGPClock / 57 * m2Slice / per
	}
	for i := 0; i < per; i += m2Slice {
		for k := 0; k < m2Slice; k++ {
			g.cpu.Step()
		}
		g.coproRun(coproSlice)
		if g.uartHold > 0 && g.cpu.Cycles >= g.uartHold {
			g.uartHold = 0
			g.soundIRQ()
		}
		for n := range g.timer {
			if g.timer[n] > 0 {
				if g.timer[n] -= 2 * m2Slice; g.timer[n] <= 0 {
					g.timer[n] = 0
					if g.irqEn&(4<<n) != 0 {
						g.irqSt |= 4 << n
						g.irqLines()
					}
				}
			}
		}
	}
	g.link.frame()
	g.frameNum++
	if g.videoCtl&1 == 0 || g.frameNum&1 == 0 { // the geometrizer starts the next frame
		g.geoParse()
	}
	if g.irqEn&1 != 0 { // the vertical blank
		g.irqSt |= 1
		g.irqLines()
	}
	g.sndFrac += m3SndRate / m2FPS
	ns := int(g.sndFrac)
	g.sndFrac -= float64(ns)
	g.snd.run(ns)
	g.frames++
}

func (g *model2) Screen(dst []byte) ([]byte, int, int) {
	n := m2W * m2H * 4
	if len(dst) < n {
		dst = make([]byte, n)
	}
	g.compose()
	copy(dst, g.pix)
	return dst[:n], m2W, m2H
}
