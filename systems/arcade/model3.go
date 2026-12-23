package arcade

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"time"

	"leapemu/core/ppc"
)

// Sega Model 3 (1996-1999): a PowerPC 603e main processor, Lockheed
// Martin's Real3D Pro-1000 3D pipeline, a 2D tile generator, and a 68000
// with two SCSP sound chips (plus an MPEG music board). Written from the
// public descriptions of the board: its address map, system registers and
// controls, and the ROM layouts of the published set lists.

func m3crom(names [4]string, size, off int) []ROM {
	var l []ROM
	for i, n := range names { // the program is four 16-bit chips side by side
		l = append(l, ROM{Name: n, Size: size, Region: "crom", Offset: off + i*2, Stride: 8, Chunk: 2, Swap: true})
	}
	return l
}

func init() {
	common := []ROM{}
	for i, n := range [][4]string{
		{"mpr-21342.04", "mpr-21341.03", "mpr-21340.02", "mpr-21339.01"},
		{"mpr-21346.08", "mpr-21345.07", "mpr-21344.06", "mpr-21343.05"},
		{"mpr-21350.12", "mpr-21349.11", "mpr-21348.10", "mpr-21347.09"},
	} {
		common = append(common, m3crom(n, 0x400000, 0x800000+i*0x1000000)...)
	}
	for i := 0; i < 16; i++ {
		common = append(common, ROM{Name: fmt.Sprintf("mpr-%d.%d", 21359+i, 26+i), Size: 0x400000, Region: "vrom", Offset: i * 2, Stride: 32, Chunk: 2})
	}
	common = append(common,
		ROM{Name: "epr-21383.21", Size: 0x80000, Region: "sndcpu", Swap: true, Stride: 2, Chunk: 2},
		ROM{Name: "mpr-21355.22", Size: 0x400000, Region: "samples", Swap: true, Stride: 2, Chunk: 2},
		ROM{Name: "mpr-21357.24", Size: 0x400000, Region: "samples", Offset: 0x400000, Swap: true, Stride: 2, Chunk: 2},
		ROM{Name: "epr-21384.2", Size: 0x20000, Region: "mpegcpu", Swap: true, Stride: 2, Chunk: 2},
		ROM{Name: "mpr-21375.18", Size: 0x400000, Region: "mpeg"},
		ROM{Name: "mpr-21376.20", Size: 0x400000, Region: "mpeg", Offset: 0x400000},
		ROM{Name: "mpr-21377.22", Size: 0x400000, Region: "mpeg", Offset: 0x800000},
		ROM{Name: "mpr-21378.24", Size: 0x400000, Region: "mpeg", Offset: 0xC00000},
	)
	sw := func(name, title string, prog [4]string, parent string) {
		roms := append(m3crom(prog, 0x200000, 0), common...)
		register(&Set{Name: name, Title: title, Year: "1998", Maker: "Sega, LucasArts", Parent: parent,
			ROMs: roms, Board: "Model 3 (Step 2.1)", New: func(rs Regions, dips uint32) (Game, error) {
				return newModel3(rs, 0x31272A01) // the security chip's key
			}})
	}
	sw("swtrilgy", "Star Wars Trilogy Arcade (Export, Rev A)", [4]string{"epr-21382a.20", "epr-21381a.19", "epr-21380a.18", "epr-21379a.17"}, "")
	sw("swtrilgya", "Star Wars Trilogy Arcade (Export)", [4]string{"epr-21382.20", "epr-21381.19", "epr-21380.18", "epr-21379.17"}, "swtrilgy")

	// Sega Rally 2 (Step 2.0): no security chip
	sr := m3crom([4]string{"epr-20635.20", "epr-20634.19", "epr-20633.18", "epr-20632.17"}, 0x200000, 0)
	for i, n := range [][4]string{
		{"mpr-20605.4", "mpr-20604.3", "mpr-20603.2", "mpr-20602.1"},
		{"mpr-20609.8", "mpr-20608.7", "mpr-20607.6", "mpr-20606.5"},
		{"mpr-20613.12", "mpr-20612.11", "mpr-20611.10", "mpr-20610.9"},
	} {
		sr = append(sr, m3crom(n, 0x400000, 0x800000+i*0x1000000)...)
	}
	for i := 0; i < 16; i++ {
		sr = append(sr, ROM{Name: fmt.Sprintf("mpr-%d.%d", 20616+i, 26+i), Size: 0x400000, Region: "vrom", Offset: i * 2, Stride: 32, Chunk: 2})
	}
	sr = append(sr,
		ROM{Name: "epr-20636.21", Size: 0x80000, Region: "sndcpu", Swap: true, Stride: 2, Chunk: 2},
		ROM{Name: "mpr-20614.22", Size: 0x400000, Region: "samples", Swap: true, Stride: 2, Chunk: 2},
		ROM{Name: "mpr-20615.24", Size: 0x400000, Region: "samples", Offset: 0x400000, Swap: true, Stride: 2, Chunk: 2},
		ROM{Name: "epr-20641.2", Size: 0x20000, Region: "mpegcpu", Swap: true, Stride: 2, Chunk: 2},
		ROM{Name: "mpr-20637.57", Size: 0x400000, Region: "mpeg"},
		ROM{Name: "mpr-20638.58", Size: 0x400000, Region: "mpeg", Offset: 0x400000},
		ROM{Name: "mpr-20639.59", Size: 0x400000, Region: "mpeg", Offset: 0x800000},
		ROM{Name: "mpr-20640.60", Size: 0x400000, Region: "mpeg", Offset: 0xC00000},
	)
	m3driving := func(key uint32, d2 bool) func(rs Regions, dips uint32) (Game, error) {
		return func(rs Regions, dips uint32) (Game, error) {
			g, err := newModel3(rs, key)
			if err == nil {
				m := g.(*model3)
				m.driving, m.daytona = true, d2
				m.wheel, m.gas, m.brake = 0x80, 0x30, 0x30
				if d2 {
					m.gas, m.brake = 0, 0
					m.romPCI = true
					copy(m.eeprom.Mem[:], daytona2Settings())
				}
			}
			return g, err
		}
	}
	// Daytona USA 2 (Step 2.1): the data ROMs are also read through a PCI
	// ROM board, which switches the bank too
	d2 := func(name, title string, prog, c0, c1, c2, c3 [4]string, vrom0, snd, mpeg0 int, key uint32) {
		r := m3crom(prog, 0x200000, 0)
		r = append(r, m3crom(c0, 0x800000, 0x800000)...)
		r = append(r, m3crom(c1, 0x800000, 0x2800000)...)
		r = append(r, m3crom(c2, 0x400000, 0x4800000)...)
		r = append(r, m3crom(c3, 0x400000, 0x6800000)...)
		for i := 0; i < 16; i++ {
			r = append(r, ROM{Name: fmt.Sprintf("mpr-%d.%d", vrom0+i, 26+i), Size: 0x400000, Region: "vrom", Offset: i * 2, Stride: 32, Chunk: 2})
		}
		r = append(r,
			ROM{Name: fmt.Sprintf("epr-%d.21", snd), Size: 0x20000, Region: "sndcpu", Swap: true, Stride: 2, Chunk: 2},
			ROM{Name: fmt.Sprintf("mpr-%d.22", snd+1), Size: 0x400000, Region: "samples", Swap: true, Stride: 2, Chunk: 2},
			ROM{Name: fmt.Sprintf("mpr-%d.24", snd+3), Size: 0x400000, Region: "samples", Offset: 0x400000, Swap: true, Stride: 2, Chunk: 2},
			ROM{Name: fmt.Sprintf("mpr-%d.23", snd+2), Size: 0x400000, Region: "samples", Offset: 0x800000, Swap: true, Stride: 2, Chunk: 2},
			ROM{Name: fmt.Sprintf("mpr-%d.25", snd+4), Size: 0x400000, Region: "samples", Offset: 0xC00000, Swap: true, Stride: 2, Chunk: 2},
			ROM{Name: fmt.Sprintf("epr-%d.ic2", mpeg0), Size: 0x20000, Region: "mpegcpu", Swap: true, Stride: 2, Chunk: 2},
		)
		for i := 0; i < 4; i++ {
			r = append(r, ROM{Name: fmt.Sprintf("mpr-%d.ic%d", mpeg0+1+i, 18+2*i), Size: 0x400000, Region: "mpeg", Offset: i * 0x400000})
		}
		register(&Set{Name: name, Title: title, Year: "1998", Maker: "Sega",
			ROMs: r, Board: "Model 3 (Step 2.1)", New: m3driving(key, true)})
	}
	d2("daytona2", "Daytona USA 2: Battle on the Edge (Rev A)",
		[4]string{"epr-20864a.20", "epr-20863a.19", "epr-20862a.18", "epr-20861a.17"},
		[4]string{"mpr-20848.4", "mpr-20847.3", "mpr-20846.2", "mpr-20845.1"},
		[4]string{"mpr-20852.8", "mpr-20851.7", "mpr-20850.6", "mpr-20849.5"},
		[4]string{"mpr-20856.12", "mpr-20855.11", "mpr-20854.10", "mpr-20853.9"},
		[4]string{"mpr-20860.16", "mpr-20859.15", "mpr-20858.14", "mpr-20857.13"},
		20870, 20865, 20886, 0x29250E16)

	// Step 1.x sets: the program in the top 2 MB of the fixed ROM, whose
	// lower 6 MB mirror the first data bank
	step1 := func(prog [4]string, banks [][4]string, vrom0 int, snd []ROM) []ROM {
		var r []ROM
		r = append(r, m3crom(banks[0], 0x400000, 0)...) // the mirror, cut short by what follows
		r = append(r, m3crom(prog, 0x80000, 0x600000)...)
		for i, b := range banks {
			r = append(r, m3crom(b, 0x400000, 0x800000+i*0x1000000)...)
		}
		// 2 MB video ROMs fill the upper half of the Real3D's 64 MB
		// space
		for i := 0; i < 16; i++ {
			r = append(r, ROM{Name: fmt.Sprintf("mpr-%d.%d", vrom0+i, 26+i), Size: 0x200000, Region: "vrom", Offset: 0x2000000 + i*2, Stride: 32, Chunk: 2})
		}
		return append(r, snd...)
	}
	m3snd := func(prog string, s22, s24 string) []ROM {
		return []ROM{
			{Name: prog, Size: 0x80000, Region: "sndcpu", Swap: true, Stride: 2, Chunk: 2},
			{Name: s22, Size: 0x400000, Region: "samples", Swap: true, Stride: 2, Chunk: 2},
			{Name: s24, Size: 0x400000, Region: "samples", Offset: 0x400000, Swap: true, Stride: 2, Chunk: 2},
		}
	}
	register(&Set{Name: "vf3c", Title: "Virtua Fighter 3 (Rev C)", Year: "1996", Maker: "Sega",
		ROMs: step1([4]string{"epr-19230c.20", "epr-19229c.19", "epr-19228c.18", "epr-19227c.17"},
			[][4]string{
				{"mpr-19196.4", "mpr-19195.3", "mpr-19194.2", "mpr-19193.1"},
				{"mpr-19200.8", "mpr-19199.7", "mpr-19198.6", "mpr-19197.5"},
				{"mpr-19204.12", "mpr-19203.11", "mpr-19202.10", "mpr-19201.9"},
				{"mpr-19208.16", "mpr-19207.15", "mpr-19206.14", "mpr-19205.13"},
			}, 19211, m3snd("epr-19231.21|epr19231.21", "mpr-19209.22", "mpr-19210.24")),
		Board: "Model 3 (Step 1.0)", New: func(rs Regions, dips uint32) (Game, error) {
			g, err := newModel3(rs, 0)
			if err == nil {
				g.(*model3).setStep(0x10)
				g.(*model3).joy = true
			}
			return g, err
		}})
	register(&Set{Name: "scudau", Title: "Scud Race (Australia)", Year: "1996", Maker: "Sega",
		ROMs: step1([4]string{"epr-19734.20", "epr-19733.19", "epr-19732.18", "epr-19731.17"},
			[][4]string{
				{"mpr-19661.04", "mpr-19660.03", "mpr-19659.02", "mpr-19658.01"},
				{"mpr-19665.08", "mpr-19664.07", "mpr-19663.06", "mpr-19662.05"},
				{"mpr-19669.12", "mpr-19668.11", "mpr-19667.10", "mpr-19666.09"},
			}, 19672, append(m3snd("epr-19692.21", "mpr-19670.22", "mpr-19671.24"),
				ROM{Name: "epr-19612.2", Size: 0x20000, Region: "dsbz80"},
				ROM{Name: "mpr-19603.57", Size: 0x200000, Region: "mpeg"},
				ROM{Name: "mpr-19604.58", Size: 0x200000, Region: "mpeg", Offset: 0x200000},
				ROM{Name: "mpr-19605.59", Size: 0x200000, Region: "mpeg", Offset: 0x400000},
				ROM{Name: "mpr-19606.60", Size: 0x200000, Region: "mpeg", Offset: 0x600000})),
		Board: "Model 3 (Step 1.5)", New: func(rs Regions, dips uint32) (Game, error) {
			g, err := m3driving(0, true)(rs, dips)
			if err == nil {
				g.(*model3).setStep(0x15)
				g.(*model3).romPCI = false
				g.(*model3).eeprom = newEEPROM93C46()
				copy(g.(*model3).eeprom.Mem[:], scudSettings())
			}
			return g, err
		}})

	register(&Set{Name: "srally2", Title: "Sega Rally 2", Year: "1998", Maker: "Sega",
		ROMs: sr, Board: "Model 3 (Step 2.0)", New: func(rs Regions, dips uint32) (Game, error) {
			g, err := newModel3(rs, 0)
			if err == nil {
				g.(*model3).driving = true
				g.(*model3).wheel, g.(*model3).gas, g.(*model3).brake = 0x80, 0x30, 0x30
			}
			return g, err
		}})
}

const (
	m3Clock = 166000000 // Step 2.x
	m3FPS   = 57.524
	m3W     = 496
	m3H     = 384
)

// IRQ bits of the system registers.
const (
	m3IrqVBL  = 0x02
	m3IrqLine = 0x0C
	m3IrqSnd  = 0x40
)

type model3 struct {
	cpu   *ppc.CPU
	ram   []byte // 8 MB
	crom  []byte // fixed 8 MB, then the banks
	bank  []byte
	bankR byte
	vrom  []byte

	irqEn, irqSt byte

	inBank  byte
	outPort byte

	// the force-feedback joystick board, simulated: it reports ready, and
	// its forces are not played
	driveOut   byte
	driveReady bool
	in         Input

	backup [0x20000]byte
	secRAM [0x20000]byte

	// tile generator: a little-endian device; its memories are kept as the
	// 32-bit words it sees
	tgVRAM [0x40000]uint32
	tgPal  [0x8000]uint32
	tgReg  [0x40]uint32

	// Real3D memories (kept for the renderer to come)
	cullLo [0x400000]byte
	cullHi [0x100000]byte
	poly   [0x400000]byte

	step  byte    // the board: 0x10, 0x15, 0x20 or 0x21
	clock int     // the processor's clock
	ipc   int     // instructions run per two clocks
	scsi  *ncr810 // Step 1.x: the 53C810 SCRIPTS processor, a DMA engine

	pciAddr  uint32
	jtag     *jtag
	crypt    *crypt5881
	r3d      *real3d
	snd      *m3sound
	sndFrac  float64
	sndHold  uint64 // the sound interrupt stays off until this instruction count
	uartMode bool   // the USART's next control write is a mode byte
	uartTx   bool
	uartRx   []byte // bytes from the sound board's MIDI out
	txEmpty  uint64 // when the byte sent has left the shifter (instruction count)
	drawn    bool   // the 3D of this frame is drawn

	idleLoops, notIdle []uint32
	adcCh              uint8
	backupDirty        bool
	eeprom             *eeprom93c46

	net *m3net // the network board, or nil (most games then run as single cabinets)

	pingPong bool   // the Real3D's double-buffer bit, flipped every frame
	r3dStat  uint32 // the Real3D's status words: every read sees them inverted

	stepHook func() // debugging: called before every instruction

	// Real3D DMA device (C2000000): little-endian registers
	dmaSrc, dmaDst, dmaData uint32
	dmaStat, dmaCfg         byte
	frames                  int

	pix []byte

	driving bool        // a racing cabinet: wheel, pedals and shifter
	ctl     *m3Controls // a driving cabinet's buttons, from the set list
	single  bool        // set the EEPROM's Link ID to single once the game has written it
	gun     bool        // light guns on the I/O chip's serial channels (The Lost World)
	gunX    float32     // player 1's aim, 0 to 1 across and down the screen
	gunY    float32
	gunSel  byte  // the register chosen
	lemans  bool  // Le Mans 24: made the master of its (one-cabinet) link
	twin    bool  // Virtual On 2's two levers
	truck   bool  // Magical Truck Adventure's two levers and foot pedals
	ski     bool  // Ski Champ's skis, poles and select buttons
	gunLo   uint8 // the mounted guns' range on the ADC
	gunHi   uint8
	aimSet  bool // L.A. Machineguns: give the settings the guns' range
	agun    bool // mounted guns on the ADC (Ocean Hunter, L.A. Machineguns)
	gunData byte // the serial reply
	joy     bool // joysticks and four buttons each on ports 08 and 0C (Virtua Fighter 3)
	daytona bool // Daytona USA 2's controls: four view buttons, a three-switch shifter

	// the PCI ROM board (Daytona USA 2): device 16, a 16 MB window
	romPCI         bool
	romBAR, romCmd uint32
	romBank        byte

	wheel, gas, brake uint8 // the ADC readings (0x80 the wheel's centre)
	gear              int   // 1 to 4
	prevP1            uint32
}

func newModel3(rs Regions, key uint32) (Game, error) {
	g := &model3{ram: make([]byte, 8<<20), crom: rs["crom"], vrom: rs["vrom"], step: 0x21, clock: m3Clock, ipc: 1}
	g.uartMode = true
	g.r3d = newReal3D()
	g.snd = newM3Sound(rs["sndcpu"], rs["samples"])
	g.snd.chip[0].midiOut = func(b byte) {
		if len(g.uartRx) < 0x100 {
			g.uartRx = append(g.uartRx, b)
		}
	}
	switch {
	case len(rs["dsbz80"]) > 0: // the Z80 music board (DSB1)
		d := newM3DSB1(rs["dsbz80"], rs["mpeg"])
		g.snd.dsb, g.snd.music = d.m3dsb, d
	case len(rs["mpegcpu"]) > 0: // the 68000 one (DSB2)
		d := newM3DSB(rs["mpegcpu"], rs["mpeg"])
		g.snd.dsb, g.snd.music = d, d
	}
	g.crypt = &crypt5881{key: key, read: func(a uint32) uint16 {
		if a < 0x8000 {
			return uint16(binary.BigEndian.Uint32(g.secRAM[a*4:]) >> 16)
		}
		return 0
	}}
	g.setBank(0xFF)
	g.jtag = newJTAGStep21()
	g.eeprom = newEEPROM93C46()
	g.cpu = ppc.New(g, 0x00081203) // 603e (stretch)
	g.cpu.TBDiv = 16
	g.cpu.SoftTLB = true // a 603e: the program reloads the TLB itself
	return g, nil
}

// setStep makes the board an earlier revision: Step 1.0 (a 66 MHz 603e)
// or 1.5 (100 MHz), with the MPC105 bridge and the 53C810 for DMA.
func (g *model3) setStep(step byte) {
	g.step = step
	if step < 0x20 {
		g.clock = 66000000
		if step == 0x15 {
			g.clock = 100000000
		}
		g.ipc = 2 // these boards' games need about an instruction a clock
		g.cpu.TBDiv = uint32(16 * 2 * g.clock / m3Clock)
		g.scsi = &ncr810{g: g}
		g.jtag = newJTAGStep1(step)
	}
}

var m3EmptyBank []byte

func (g *model3) setBank(v byte) {
	g.bankR = v
	idx := int(^v & 0xF)
	if g.step < 0x20 {
		// Step 1.x boards decode three bank bits: The Lost World writes
		// the bank's complement in bits 0-2 and leaves bit 3 clear
		idx &= 7
	}
	off := 0x800000 + idx*0x800000
	if off+0x800000 <= len(g.crom) {
		g.bank = g.crom[off : off+0x800000]
	} else {
		// a bank past the set's ROMs reads as zeros, the ROM region
		// being 0x8800000 bytes whatever the set fills (The Lost World
		// reads a picture header from one)
		if m3EmptyBank == nil {
			m3EmptyBank = make([]byte, 0x800000)
		}
		g.bank = m3EmptyBank
	}
	if g.cpu != nil {
		g.cpu.FlushPages()
	}
}

// Page gives the PowerPC plain memory pages: RAM and the program ROM.
func (g *model3) Page(pa uint32) ([]byte, bool) {
	switch {
	case pa < 0x800000:
		return g.ram[pa : pa+4096], true
	case pa >= 0xFF800000:
		o := pa & 0x7FFFFF
		return g.crom[o : o+4096], false
	case pa >= 0xFF000000 && g.bank != nil:
		o := pa & 0x7FFFFF
		return g.bank[o : o+4096], false
	}
	return nil, false
}

// NVRAM is the backup RAM followed by the EEPROM's words (big-endian).
func (g *model3) NVRAM() ([]byte, bool) {
	dirty := g.backupDirty || g.eeprom.Dirty
	g.backupDirty, g.eeprom.Dirty = false, false
	b := append([]byte(nil), g.backup[:]...)
	for _, w := range g.eeprom.Mem {
		b = append(b, byte(w>>8), byte(w))
	}
	return b, dirty
}

func (g *model3) SetNVRAM(b []byte) {
	if len(b) != len(g.backup)+2*len(g.eeprom.Mem) {
		return
	}
	copy(g.backup[:], b)
	for i := range g.eeprom.Mem {
		o := len(g.backup) + 2*i
		g.eeprom.Mem[i] = uint16(b[o])<<8 | uint16(b[o+1])
	}

}

func (g *model3) FrameRate() float64 { return m3FPS }

// updateIRQ sets the processor's interrupt line: the enabled system
// interrupts, or the Real3D DMA's finished transfer (not masked).
func (g *model3) updateIRQ() {
	g.cpu.IRQ = g.irqSt&g.irqEn != 0 || g.dmaStat&1 != 0 || g.scsi != nil && g.scsi.irq
}

// cfgAddr and cfgData are whether a is the PCI bridge's CONFIG_ADDR or
// CONFIG_DATA: the MPC106's at FEC00000 and FEE00000, the MPC105's
// (Step 1.x) also at F0800000 and F0C00000.
func (g *model3) cfgAddr(a uint32) bool {
	return a >= 0xFEC00000 && a < 0xFEE00000 || g.step < 0x20 && a >= 0xF0800000 && a < 0xF0C00000
}

func (g *model3) cfgData(a uint32) bool {
	return a >= 0xFEE00000 && a < 0xFF000000 || g.step < 0x20 && a >= 0xF0C00000 && a < 0xF0E00000
}

// --- the bus (big-endian) ---

func (g *model3) Read32(a uint32) uint32 {
	if g.romPCI && a >= 0x80000000 && a < 0xF0000000 {
		if o := g.romWindow(a); o >= 0 {
			return g.romRead(o)
		}
	}
	switch {
	case a < 0x800000:
		return binary.BigEndian.Uint32(g.ram[a:])
	case a >= 0xFF800000:
		return binary.BigEndian.Uint32(g.crom[a&0x7FFFFF:])
	case a >= 0xFF000000:
		if g.bank == nil {
			return 0xFFFFFFFF
		}
		return binary.BigEndian.Uint32(g.bank[a&0x7FFFFF:])
	case a >= 0xFEE00000 || g.step < 0x20 && g.cfgData(a): // CONFIG_DATA (a little-endian bus)
		return bits.ReverseBytes32(g.pciRead())
	case a >= 0xC2000000 && a < 0xC2000100:
		if a&0xFF == 0x14 {
			return bits.ReverseBytes32(g.dmaData)
		}
	case a >= 0xC0000000 && a < 0xC1000000 && g.net != nil: // the network board
		return g.net.read32(a)
	case a >= 0x84000000 && a < 0x84000040: // Real3D status (read directly on Step 1.x)
		return bits.ReverseBytes32(g.r3dStatus(a & 0x3F))
	case a >= 0xF1000000 && a < 0xF1200000:
		if w := g.tgWord(a); w != nil {
			return bits.ReverseBytes32(*w)
		}
	case m3io(a, 0x1A) && a&0x3F == 0x1C: // security: the decrypted stream
		if g.crypt.firstRead {
			g.crypt.firstRead = false
			return 0xFFFF0000
		}
		return uint32(g.crypt.decrypt()) << 16
	}
	return uint32(g.Read8(a))<<24 | uint32(g.Read8(a+1))<<16 | uint32(g.Read8(a+2))<<8 | uint32(g.Read8(a+3))
}

func (g *model3) Read64(a uint32) uint64 {
	return uint64(g.Read32(a))<<32 | uint64(g.Read32(a+4))
}

func (g *model3) Read16(a uint32) uint16 {
	return uint16(g.Read8(a))<<8 | uint16(g.Read8(a+1))
}

func (g *model3) Read8(a uint32) uint8 {
	if g.scsi != nil && a >= 0x80000000 {
		if r := g.scsi.window(a); r >= 0 {
			return g.scsi.read(r)
		}
	}
	if g.romPCI && a >= 0x80000000 && a < 0xF0000000 {
		if o := g.romWindow(a); o >= 0 {
			return uint8(g.romRead(o&^3) >> (24 - 8*(o&3)))
		}
	}
	switch {
	case a < 0x800000:
		return g.ram[a]
	case a >= 0xFF800000:
		return g.crom[a&0x7FFFFF]
	case g.cfgData(a): // CONFIG_DATA, a byte at a time
		return uint8(g.pciRead() >> (8 * (a & 3)))
	case a >= 0xFF000000:
		if g.bank == nil {
			return 0xFF
		}
		return g.bank[a&0x7FFFFF]
	case a >= 0xF1000000 && a < 0xF1200000:
		if w := g.tgWord(a); w != nil {
			return uint8(*w >> (8 * (a & 3)))
		}
		return 0xFF
	case a >= 0x8C000000 && a < 0x8C400000:
		return g.cullLo[a&0x3FFFFF]
	case a >= 0x8E000000 && a < 0x8E100000:
		return g.cullHi[a&0xFFFFF]
	case a >= 0x98000000 && a < 0x98400000:
		return g.poly[a&0x3FFFFF]
	case m3io(a, 0x04): // controls (also mirrored at FE)
		if m3InHook != nil {
			if m, ok := m3InHook(a & 0x3F); ok {
				return g.readInput(a&0x3F) & m
			}
		}
		return g.readInput(a & 0x3F)
	case m3io(a, 0x0C) || m3io(a, 0x0D):
		return g.backup[a&0x1FFFF]
	case m3io(a, 0x10):
		return g.readSys(a & 0x3F)
	case m3io(a, 0x1A): // security board registers: never busy
		if a&0x3F == 0x1C {
			return 0xFF // data (the decryption is not modelled)
		}
		return 0
	case m3io(a, 0x18) || m3io(a, 0x19): // security board RAM
		return g.secRAM[a&0x1FFFF]
	case m3io(a, 0x14): // real-time clock
		switch a & 3 { // the digit, then the batteries' two "good" bits
		case 0:
			return g.rtc(a >> 2 & 0xF)
		case 1:
			return 3
		}
		return 0
	case m3io(a, 0x08): // sound board USART: status (DSR, TxEMPTY, TxRDY, RxRDY)
		if a&7 == 4 {
			s := uint8(0x80)
			if g.sndHold == 0 {
				s = 0x85
			}
			if len(g.uartRx) > 0 {
				s |= 0x02
			}
			return s
		}
		if a&7 == 0 && len(g.uartRx) > 0 { // data: a byte from the sound board's MIDI out
			b := g.uartRx[0]
			g.uartRx = g.uartRx[1:]
			return b
		}
		return 0
	case a >= 0x84000000 && a < 0x84000040: // Real3D status
		return 0
	case a >= 0xC0000000 && a < 0xC1000000 && g.net != nil: // the network board
		return g.net.read8(a)
	case a >= 0xC2000000 && a < 0xC2000100:
		switch a & 0xFF {
		case 0x0C:
			return g.dmaStat
		case 0x0E:
			return g.dmaCfg
		}
		return 0
	}
	return 0xFF
}

func (g *model3) Write8(a uint32, v uint8) {
	if g.scsi != nil && a >= 0x80000000 {
		if r := g.scsi.window(a); r >= 0 {
			g.scsi.write(r, v)
			return
		}
	}
	if g.net != nil && a >= 0xC0000000 && a < 0xC1000000 {
		g.net.write8(a, v)
		return
	}
	if g.romPCI && a >= 0x80000000 && a < 0xF0000000 {
		if o := g.romWindow(a); o >= 0 {
			if o>>2 == 0x800000>>2 {
				g.romBank = ^v & 15
				g.setBank(v)
			}
			return
		}
	}
	if g.cfgData(a) { // CONFIG_DATA, a byte at a time
		sh := 8 * (a & 3)
		g.pciWrite(g.pciRead()&^(0xFF<<sh) | uint32(v)<<sh)
		return
	}
	switch {
	case a < 0x800000:
		g.ram[a] = v
	case a >= 0xF1000000 && a < 0xF1200000:
		if w := g.tgWord(a); w != nil {
			sh := 8 * (a & 3)
			g.tgWrite(a, *w&^(0xFF<<sh)|uint32(v)<<sh)
		}
	case a >= 0x8C000000 && a < 0x8C400000:
		g.cullLo[a&0x3FFFFF] = v
	case a >= 0x8E000000 && a < 0x8E100000:
		g.cullHi[a&0xFFFFF] = v
	case a >= 0x98000000 && a < 0x98400000:
		g.poly[a&0x3FFFFF] = v
	case a >= 0xC2000000 && a < 0xC2000100:
		switch a & 0xFF {
		case 0x0D:
			if v&1 != 0 {
				g.dmaStat &^= 1
				g.updateIRQ()
			}
		case 0x0E:
			g.dmaCfg = v
		}
	case m3io(a, 0x04):
		switch a & 0x3F {
		case 0:
			g.inBank = v
			g.eeprom.write(v&0x40 != 0, v&0x80 != 0, v&0x20 != 0)
		case 0x3C:
			g.adcCh = v & 7
		case 0x20: // output port: bit 4 puts the drive board's reply on port 0x0C
			g.outPort = v
		case 0x24: // serial channel 1 out: the light guns' commands
			if g.gun {
				g.gunCommand(v)
			}
		case 0x28: // serial channel 2 out
			g.gunData = v
		case 0x10: // commands to the force-feedback board
			if m3DriveLog != nil {
				m3DriveLog(true, v)
			}
			g.driveOut = v
			if v == 0xC0 {
				g.driveReady = true
			}
		}
	case m3io(a, 0x08): // the sound board's MIDI port: an i8251 USART
		switch a & 0xF {
		case 0: // data: straight to the sound board; the USART is ready
			// again (the sound interrupt) shortly after
			g.snd.midi(v)
			g.sndHold = g.cpu.Cycles + 500
			g.txEmpty = g.cpu.Cycles + uint64(g.clock*g.ipc/2/3125) // ten bits at 31250 baud
			g.soundIRQ()
		case 4: // mode, then commands (bit 0 transmit enable, bit 6 reset)
			if m3UARTLog != nil {
				m3UARTLog(v, g.uartMode)
			}
			if g.uartMode {
				g.uartMode = false
			} else if v&0x40 != 0 {
				g.uartMode = true
			} else {
				g.uartTx = v&1 != 0
			}
			g.soundIRQ()
		}
	case m3io(a, 0x0C) || m3io(a, 0x0D):
		if g.backup[a&0x1FFFF] != v {
			g.backup[a&0x1FFFF] = v
			g.backupDirty = true
		}
	case m3io(a, 0x18) || m3io(a, 0x19):
		g.secRAM[a&0x1FFFF] = v
	case m3io(a, 0x10):
		g.writeSys(a&0x3F, v)
	}
}

func (g *model3) Write16(a uint32, v uint16) {
	g.Write8(a, uint8(v>>8))
	g.Write8(a+1, uint8(v))
}

func (g *model3) Write32(a uint32, v uint32) {
	if a < 0x800000 {
		binary.BigEndian.PutUint32(g.ram[a:], v)
		return
	}
	switch {
	case a >= 0xC0000000 && a < 0xC1000000 && g.net != nil:
		g.net.write32(a, v)
		return
	case g.cfgAddr(a): // CONFIG_ADDR
		g.pciAddr = bits.ReverseBytes32(v)
		return
	case g.cfgData(a): // CONFIG_DATA
		g.pciWrite(bits.ReverseBytes32(v))
		return
	case a >= 0xC2000000 && a < 0xC2000100:
		g.dmaWrite32(a&0xFF, bits.ReverseBytes32(v))
		return
	case a>>24 == 0x88: // the Real3D command port: the frame is ready
		g.r3d.cmd = true
		g.r3d.flushFIFO()
		return
	case a>>24 == 0x90:
		// records of three words, one after another
		g.texturePort(a&0xFFFFFF%12, bits.ReverseBytes32(v))
		return
	case a >= 0x94000000 && a < 0x94100000:
		if len(g.r3d.fifo) < 0x40000 {
			g.r3d.fifo = append(g.r3d.fifo, bits.ReverseBytes32(v))
		}
		return
	case a >= 0xF1000000 && a < 0xF1200000:
		if g.tgWord(a) != nil {
			g.tgWrite(a, bits.ReverseBytes32(v))
		}
		return
	case m3io(a, 0x1A):
		switch a & 0x3F {
		case 0x10, 0x14: // the stream's address
			g.crypt.setAddrLow(0)
			g.crypt.setAddrHigh(0)
			g.crypt.firstRead = true
		case 0x18: // the sub-key, byte-swapped
			k := uint16(v >> 16)
			g.crypt.setSubkey(k>>8 | k<<8)
		}
		return
	}
	g.Write8(a, uint8(v>>24))
	g.Write8(a+1, uint8(v>>16))
	g.Write8(a+2, uint8(v>>8))
	g.Write8(a+3, uint8(v))
}

func (g *model3) Write64(a uint32, v uint64) {
	g.Write32(a, uint32(v>>32))
	g.Write32(a+4, uint32(v))
}

// dmaWrite32 is a 32-bit write to the Real3D DMA device: source,
// destination, then the length in words, which copies at once (bytes
// reversed in each word when configuration bit 7 is set); register 10 is a
// command (bit 29: the ID, which reads as the Step 1 Real3D's).
func (g *model3) dmaWrite32(r, v uint32) {
	switch r {
	case 0x00:
		g.dmaSrc = v
	case 0x04:
		g.dmaDst = v
	case 0x08:
		if m3DMALog != nil {
			m3DMALog(g.dmaSrc, g.dmaDst, v)
		}
		for ; v != 0; v-- {
			w := g.Read32(g.dmaSrc)
			if g.dmaCfg&0x80 != 0 {
				w = bits.ReverseBytes32(w)
			}
			g.Write32(g.dmaDst, w)
			g.dmaSrc += 4
			g.dmaDst += 4
		}
		if g.dmaCfg&1 != 0 {
			g.dmaStat |= 1
			g.updateIRQ()
		}
	case 0x10:
		switch {
		case v&0x20000000 != 0:
			g.dmaData = 0x16C311DB
		case v&0x80000000 != 0: // read a Real3D register
			g.dmaData = 0xFFFFFFFF
			if v&0x3F == 0 { // status: bit 25 is the frame's ping-pong buffer
				g.dmaData = 0xFDFFFFFF
				if g.pingPong {
					g.dmaData |= 0x02000000
				}
			}
		}
	case 0x14:
		g.dmaData = 0xFFFFFFFF
	}
}

// pciRead answers a PCI configuration read: the MPC106 bridge is device
// 0, the Real3D Pro-1000 (Step 2.x) device 13; no other device answers.
func (g *model3) pciRead() uint32 {
	dev := g.pciAddr >> 11 & 31
	reg := g.pciAddr & 0xFC
	if g.pciAddr>>16&0xFF != 0 {
		return 0xFFFFFFFF
	}
	if dev == 16 && g.romPCI {
		switch reg {
		case 0:
			return 0x182711DB
		case 4:
			return g.romCmd
		case 0x10:
			return g.romBAR
		}
		return 0
	}
	if dev == 14 && g.scsi != nil {
		switch reg {
		case 0:
			return 0x00011000
		case 4:
			return g.scsi.cmd
		case 8:
			return 0x01000001 // a SCSI controller, revision 1
		case 0x10:
			return g.scsi.ioBAR | 1
		case 0x14:
			return g.scsi.memBAR
		}
		return 0
	}
	if reg != 0 {
		return 0xFFFFFFFF
	}
	switch dev {
	case 0:
		if g.step < 0x20 {
			return 0x00011057 // MPC105
		}
		return 0x00021057
	case 13:
		if g.step < 0x20 {
			return 0x16C311DB // the Step 1 Real3D
		}
		return 0x178611DB
	}
	return 0xFFFFFFFF
}

// r3dStatus reads a Real3D status register: its bits alternate from read
// to read (the games wait for a change), and bit 25 of the first is the
// frame's ping-pong buffer.
func (g *model3) r3dStatus(r uint32) uint32 {
	g.r3dStat = ^g.r3dStat
	v := g.r3dStat
	if r == 0 {
		v &^= 0x02000000
		if g.pingPong {
			v |= 0x02000000
		}
	}
	return v
}

// pciWrite is a PCI configuration write; only the ROM board takes any.
func (g *model3) pciWrite(v uint32) {
	if g.scsi != nil && g.pciAddr>>16&0xFF == 0 && g.pciAddr>>11&31 == 14 {
		switch g.pciAddr & 0xFC {
		case 4:
			g.scsi.cmd = v & 7
		case 0x10:
			g.scsi.ioBAR = v &^ 0xFF
		case 0x14:
			g.scsi.memBAR = v &^ 0xFF
		}
		return
	}
	if !g.romPCI || g.pciAddr>>16&0xFF != 0 || g.pciAddr>>11&31 != 16 {
		return
	}
	switch g.pciAddr & 0xFC {
	case 4:
		g.romCmd = v & 2
	case 0x10:
		g.romBAR = v & 0xFF000000
	}
}

// romWindow is the offset into the PCI ROM board's window of address a,
// or -1.
func (g *model3) romWindow(a uint32) int {
	if !g.romPCI || g.romCmd == 0 || g.romBAR == 0 || a&0xFF000000 != g.romBAR {
		return -1
	}
	return int(a & 0xFFFFFF)
}

// romRead reads the ROM board's window: the data ROMs from the bank
// after the selected one.
func (g *model3) romRead(o int) uint32 {
	if o >= 0x800000 {
		return 0xFFFFFFFF
	}
	p := 0x800000*(1+int(g.romBank)) + o
	if p+4 > len(g.crom) {
		return 0xFFFFFFFF
	}
	return binary.BigEndian.Uint32(g.crom[p:])
}

// tgWord is the tile generator word at bus address a (VRAM, palette or
// registers), or nil.
func (g *model3) tgWord(a uint32) *uint32 {
	switch {
	case a < 0xF1100000:
		return &g.tgVRAM[a>>2&0x3FFFF]
	case a < 0xF1120000:
		return &g.tgPal[a>>2&0x7FFF]
	case a >= 0xF1180000 && a < 0xF1180100:
		return &g.tgReg[a>>2&0x3F]
	}
	return nil
}

// tgWrite stores a tile generator word; register 10 acknowledges
// interrupts.
func (g *model3) tgWrite(a uint32, v uint32) {
	*g.tgWord(a) = v
	if a >= 0xF1180000 && a&0xFC == 0x10 {
		g.irqSt &^= uint8(v)
		g.updateIRQ()
	}
}

// rtc reads the real-time clock's 4-bit registers (seconds, minutes,
// hours, day, month and year as BCD digits, then the weekday). It keeps
// emulated time from 1 January 2000, so a run repeats exactly.
func (g *model3) rtc(r uint32) uint8 {
	t := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(float64(g.cpu.Cycles) / float64(g.clock*g.ipc/2) * float64(time.Second)))
	d := func(v, tens int) uint8 {
		if tens == 1 {
			return uint8(v / 10)
		}
		return uint8(v % 10)
	}
	switch r {
	case 0, 1:
		return d(t.Second(), int(r))
	case 2, 3:
		return d(t.Minute(), int(r-2))
	case 4, 5:
		return d(t.Hour(), int(r-4))
	case 6, 7:
		return d(t.Day(), int(r-6))
	case 8, 9:
		return d(int(t.Month()), int(r-8))
	case 10, 11:
		return d(t.Year()%100, int(r-10))
	case 12:
		return uint8(t.Weekday())
	}
	return 0
}

// m3io reports whether a is in the F0 or FE (mirror) device area at
// F0xx0000 with xx = blk.
// daytona2Settings is the EEPROM Daytona USA 2 writes on its first start,
// with Link ID set to single: the game's own default is the master of a
// linked pair, which stops at start-up without the network board. Two
// copies of the settings follow the header; the first has a CRC.
func daytona2Settings() []uint16 {
	return m3Settings([2]uint16{0xA210, 0x0143}, []uint16{0x0001, 0x0004, 0x02FF, 0xFF01, 0x0101, 0x0001, 0x0100, 0x0000, 0x0000,
		0x0000, // Link ID (high byte): 0 single, 1 master, 2 slave
		0x0101, 0x0100, 0x8080, 0x0300, 0x0000, 0x0808, 0x0402, 0x0808, 0x0808, 0x0102,
		0x0101, 0x0101, 0x0101, 0x0707, 0x0000, 0x0000, 0x0000, 0x0000, 0x0000})
}

// scudSettings is Scud Race's first-start EEPROM with Link ID single.
func scudSettings() []uint16 {
	return m3Settings([2]uint16{0xA218, 0x0104}, []uint16{0x0001, 0x0001, 0xFFFF, 0xFF01, 0x0101, 0x0001, 0x0200, 0x0000, 0x0000,
		0x0000, // Link ID
		0x0101, 0x0100, 0x8080, 0x0300, 0x0000, 0x0000, 0x0000, 0x0000, 0x0000, 0x0000,
		0x0000, 0x0000, 0x0000, 0x0000, 0x0000, 0x0000, 0x0000, 0x0000, 0x0000})
}

// calibrateGuns gives L.A. Machineguns' settings its guns' whole range
// (words 19-22: each axis's highest and lowest reading, for players 1
// and 2) once the game has written its first-start default. That leaves
// them zero, and the guns then stay at the middle of the screen until an
// operator's AIM SET. The game's working copy of the settings, from word
// 7, is at 121C.
func (g *model3) calibrateGuns() {
	const work = 0x121C - 7*2
	m := g.eeprom.Mem[:]
	if m[0] != 0x4D33 || m[1] != 0x5345 || m[2] != 0x4741 || m[7] == 0xFFFF {
		return
	}
	for i := 7; i < 19; i++ {
		if binary.BigEndian.Uint16(g.ram[work+2*i:]) != m[i] || m[i+29] != m[i] {
			return // not both written yet
		}
	}
	g.aimSet = false
	if m[19]|m[20]|m[21]|m[22] != 0 {
		return
	}
	set := append([]uint16(nil), m[6:35]...)
	for i := 13; i < 17; i++ {
		set[i] = 0xFF00
		binary.BigEndian.PutUint16(g.ram[work+2*(i+6):], 0xFF00)
	}
	copy(m, m3Settings([2]uint16{m[4], m[5]}, set))
	g.eeprom.Dirty = true
}

// m3Settings builds an AM2 game's EEPROM: "M3SEGA", the CRC of the
// first copy, two header words, and two copies of the settings.
func m3Settings(hdr [2]uint16, set []uint16) []uint16 {
	m := []uint16{0x4D33, 0x5345, 0x4741, 0, hdr[0], hdr[1]}
	m = append(m, set...)
	m = append(m, set...)
	var c uint16 // CRC-16 (XMODEM) of the first copy
	for _, w := range set {
		for _, x := range []byte{byte(w >> 8), byte(w)} {
			c ^= uint16(x) << 8
			for i := 0; i < 8; i++ {
				if c&0x8000 != 0 {
					c = c<<1 ^ 0x1021
				} else {
					c <<= 1
				}
			}
		}
	}
	m[3] = c
	return m
}

// singleLink makes an AM2 racing game's settings a lone cabinet's once it
// has written them: Link ID (word 15's high byte, and its copy 29 words
// on) set to single, and the first copy's CRC made again. The games'
// own default is the master of a linked pair, which stops at start-up
// without the network board; an operator's later choice is kept.
func (g *model3) singleLink() {
	m := g.eeprom.Mem[:]
	crc := func() uint16 {
		var c uint16
		for _, w := range m[6:35] {
			for _, x := range []byte{byte(w >> 8), byte(w)} {
				c ^= uint16(x) << 8
				for i := 0; i < 8; i++ {
					if c&0x8000 != 0 {
						c = c<<1 ^ 0x1021
					} else {
						c <<= 1
					}
				}
			}
		}
		return c
	}
	if m[0] != 0x4D33 || m[1] != 0x5345 || m[2] != 0x4741 || m[3] != crc() {
		return // not written (or not finished) yet
	}
	g.single = false
	if m[15]>>8 == 0 {
		return
	}
	m[15] &= 0xFF
	m[44] &= 0xFF
	m[3] = crc()
	g.eeprom.Dirty = true
}

var m3DriveLog func(write bool, v uint8) // debugging
var m3DMALog func(src, dst, n uint32)    // debugging
var m3UARTLog func(v uint8, mode bool)   // debugging

func m3io(a uint32, blk uint32) bool {
	return (a>>24 == 0xF0 || a>>24 == 0xFE) && a>>16&0xFF == blk
}

func (g *model3) readSys(r uint32) uint8 {
	switch r {
	case 0x08:
		return g.bankR
	case 0x14:
		return g.irqEn
	case 0x18:
		return g.irqSt
	case 0x10: // JTAG TDO
		if g.jtag.tdo {
			return 0x20
		}
		return 0
	}
	return 0xFF
}

func (g *model3) writeSys(r uint32, v uint8) {
	switch r {
	case 0x08:
		g.setBank(v)
	case 0x14:
		g.irqEn = v
		g.updateIRQ()
	case 0x18:
		g.irqSt &^= v
		g.updateIRQ()
	case 0x0C:
		g.jtag.write(v)
	}
}

// readInput: register 4 is the bank chosen by register 0 (coins, test,
// service and starts; or service/test B and the EEPROM's data bit), 8
// and C the game's own buttons, all active low.
// m3InHook can hold bits of an input register low (debugging).
var m3InHook func(r uint32) (uint8, bool)

func (g *model3) readInput(r uint32) uint8 {
	in := g.in
	clr := func(b *uint8, on bool, bit uint) {
		if on {
			*b &^= 1 << bit
		}
	}
	switch r {
	case 0x00:
		return g.inBank
	case 0x04:
		d := uint8(0xFF)
		if g.inBank&1 == 0 && g.ski { // Ski Champ: the select buttons and the left pole
			clr(&d, in.Coin1, 0)
			clr(&d, in.Coin2, 1)
			clr(&d, in.Test, 2)
			clr(&d, in.Svc, 3)
			clr(&d, in.P1&(InB3|InB6) != 0, 4)                        // select 3 (green, right)
			clr(&d, in.P1&InB2 != 0, 5)                               // the left pole
			clr(&d, in.P1&InB4 != 0, 6)                               // select 1 (blue, left)
			clr(&d, (in.P1|in.P2)&InStart != 0 || in.P1&InB5 != 0, 7) // select 2 (red, decides)
		} else if g.inBank&1 == 0 {
			clr(&d, in.Coin1, 0)
			clr(&d, in.Coin2, 1)
			clr(&d, in.Test, 2)
			clr(&d, in.Svc, 3)
			clr(&d, in.P1&InStart != 0, 4)
			clr(&d, in.P2&InStart != 0, 5)
		} else if !g.eeprom.readDO() {
			d &^= 0x20 // bank 1 bit 5: the EEPROM's data out
		}
		return d
	case 0x30: // serial channel 2 in: the light guns' reply
		return g.gunData
	case 0x0C: // the force-feedback joystick board's reply
		if g.truck { // player 2's pedal
			d := uint8(0xFF)
			clr(&d, in.P2&(InB1|InB2) != 0, 0)
			return d
		}
		if g.twin {
			_, r := twinLevers(in)
			return joyPort(r)
		}
		if g.joy {
			return joyPort(in.P2)
		}
		if m3DriveLog != nil {
			m3DriveLog(false, 0)
		}
		if g.ski {
			if g.outPort&0x10 == 0 {
				return 0xFF // the foot sensor and the rest of bank 3
			}
			// The ski platform's board: it acknowledges a reset (0) with
			// 0xCE, then reports all well (0xFF).
			if g.driveOut == 0 {
				return 0xCE
			}
			return 0xFF
		}
		if !g.driveReady && !g.daytona {
			return 0xCB // ready: the board has finished its start-up
		}
		return 0xFF
	case 0x10:
		return g.driveOut
	case 0x18:
		return 0x7F
	case 0x3C: // the ADC: channel 0 the stick's Y, 1 its X, in turn
		x, y := in.Analog()
		ch := g.adcCh & 7
		g.adcCh++
		if g.truck { // each player's pump lever
			switch ch {
			case 0:
				if in.Stick {
					return uint8(0x80 + int(in.StickY)*0x7F/32768)
				}
				return truckLever(in.P1)
			case 1:
				return truckLever(in.P2)
			}
			return 0x80
		}
		if g.ski { // the skis: inclining (left and right), swinging (up and down)
			switch ch {
			case 0:
				switch {
				case in.Stick:
					return uint8(0x80 + int(in.StickX)*0x60/32768)
				case in.P1&InLeft != 0:
					return 0x20
				case in.P1&InRight != 0:
					return 0xE0
				}
				return 0x80
			case 1:
				switch {
				case in.Stick:
					return uint8(0x80 + int(in.StickY)*0x7F/32768)
				case in.P1&InUp != 0:
					return 0xFF
				case in.P1&InDown != 0:
					return 0x00
				}
				return 0x80
			}
			return 0x80
		}
		if g.agun { // mounted guns: across for players 1 and 2, then down
			switch ch {
			case 0:
				return uint8(float32(g.gunLo) + g.gunX*float32(g.gunHi-g.gunLo))
			case 2: // up is the high end
				return uint8(float32(g.gunHi) - g.gunY*float32(g.gunHi-g.gunLo))
			}
			return 0x80
		}
		if g.driving { // the wheel, the gas pedal, the brake pedal
			switch ch {
			case 0:
				return g.wheel
			case 1:
				return g.gas
			case 2, 3: // the brake (Harley-Davidson: front, then back)
				return g.brake
			}
			return 0
		}
		switch ch {
		case 0:
			return y
		case 1:
			return x
		}
		return 0
	case 0x08:
		if g.twin {
			l, _ := twinLevers(in)
			return joyPort(l)
		}
		if g.joy {
			return joyPort(in.P1)
		}
		if g.truck { // player 1's pedal
			d := uint8(0xFF)
			clr(&d, in.P1&(InB1|InB2) != 0, 0)
			return d
		}
		if g.ski { // the right pole
			d := uint8(0xFF)
			clr(&d, in.P1&InB1 != 0, 0)
			return d
		}
		if g.gun { // the triggers
			d := uint8(0xFF)
			clr(&d, in.P1&InB1 != 0, 0)
			return d
		}
		d := uint8(0xFF)
		if c := g.ctl; c != nil && !c.gear3 {
			for i, b := range []uint32{InB4, InB3, InB5, InB6} {
				if i < len(c.view) {
					clr(&d, in.P1&b != 0, uint(c.view[i]))
				}
			}
			if c.up >= 0 { // sequential shifting: up and down
				clr(&d, in.P1&InUp != 0 && !in.Stick, uint(c.up))
			}
			if c.down >= 0 {
				clr(&d, in.P1&InDown != 0 && !in.Stick, uint(c.down))
			}
			return d
		}
		if g.daytona {
			clr(&d, in.P1&InB4 != 0, 0) // view buttons 1 to 4
			clr(&d, in.P1&InB3 != 0, 1)
			clr(&d, in.P1&InB5 != 0, 2)
			clr(&d, in.P1&InB6 != 0, 3)
			// the shifter's three switches: up (1, 3), down (2, 4),
			// left (1, 2)
			clr(&d, g.gear == 1 || g.gear == 3, 4)
			clr(&d, g.gear == 2 || g.gear == 4, 5)
			clr(&d, g.gear == 1 || g.gear == 2, 6)
			return d
		}
		if g.driving {
			clr(&d, in.P1&InB4 != 0, 0) // view change
			clr(&d, in.P1&InB3 != 0, 1) // hand brake
			// the H-pattern shifter: up (1, 3) or down (2, 4), left (1,
			// 2) or right (3, 4)
			clr(&d, g.gear == 1 || g.gear == 3, 4)
			clr(&d, g.gear == 2 || g.gear == 4, 5)
			clr(&d, g.gear == 1 || g.gear == 2, 6)
			clr(&d, g.gear == 3 || g.gear == 4, 7)
			return d
		}
		// Star Wars Trilogy: event button G20, trigger G25
		clr(&d, in.P1&InB1 != 0, 5) // trigger 1
		clr(&d, in.P1&InB3 != 0, 4) // trigger 2
		clr(&d, in.P1&InB2 != 0, 0) // event 1
		clr(&d, in.P1&InB4 != 0, 1) // event 2
		return d
	}
	return 0xFF
}

// gunCommand takes a command on serial channel 1: 00 selects the
// register written to channel 2 before, 87 reads it into channel 2's
// reply: the guns' positions (Y then X, 10 bits in two bytes, player 1
// then 2) and, register 8, which guns point off the screen.
func (g *model3) gunCommand(v byte) {
	switch v {
	case 0x00:
		g.gunSel = g.gunData
	case 0x87:
		off := g.in.P1&InB2 != 0 || g.gunX < 0.01 || g.gunX > 0.99 || g.gunY < 0.01 || g.gunY > 0.99
		// the guns count in about the screen's pixels, 400 across at its
		// middle and 80 down at its top (the game's gun mark check)
		x, y := uint16(400+(g.gunX-0.5)*505), uint16(80.5+g.gunY*(m3H-1))
		if off {
			x, y = 0, 0
		}
		pos := [4]uint16{y, x, 0x200, 0x200}
		switch {
		case g.gunSel < 8:
			p := pos[g.gunSel>>1]
			if g.gunSel&1 == 0 {
				g.gunData = byte(p)
			} else {
				g.gunData = byte(p>>8) & 3
			}
		case g.gunSel == 8:
			g.gunData = 0
			if off {
				g.gunData = 1
			}
		}
	}
}

// aim moves player 1's crosshair: an analog stick places it, the
// joystick directions move it.
func (g *model3) aim(in Input) {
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

// joyPort is a player's joystick and four buttons, active low: buttons 1
// to 4, then down, up, right and left.
func joyPort(p uint32) uint8 {
	d := uint8(0xFF)
	for i, b := range []uint32{InB1, InB2, InB3, InB4, InDown, InUp, InRight, InLeft} {
		if p&b != 0 {
			d &^= 1 << i
		}
	}
	return d
}

// drive turns player 1's controls into a racing cabinet's: the stick or
// left and right steer (keys turn the wheel gradually), button 1 is the
// gas and button 2 the brake (or the stick up and down), and up and down
// shift gears one at a time.
func (g *model3) drive(in Input) {
	const lo, hi = 0x30, 0xD0
	target := 0x80
	if in.Stick {
		target = 0x80 + int(in.StickX)*0x50/32768
	} else if in.P1&InLeft != 0 {
		target = lo
	} else if in.P1&InRight != 0 {
		target = hi
	}
	w := int(g.wheel)
	if in.Stick {
		w = target
	} else {
		step := 10
		if target == 0x80 {
			step = 16 // let go: the wheel springs back faster
		}
		switch {
		case w < target:
			w = min(w+step, target)
		case w > target:
			w = max(w-step, target)
		}
	}
	g.wheel = uint8(min(max(w, lo), hi))

	pedal := func(on bool, amount int) uint8 {
		if g.daytona { // the pedals' full travel
			if on {
				return 0xFF
			}
			return uint8(max(0, min(amount*0xFF/0x9D, 0xFF)))
		}
		if on {
			return 0xCD
		}
		return uint8(0x30 + max(0, min(amount, 0x9D)))
	}
	up, down := 0, 0
	if in.Stick {
		up = int(in.StickY) * 0x9D / 32767
		down = -int(in.StickY) * 0x9D / 32768
	}
	g.gas = pedal(in.P1&InB1 != 0, up)
	g.brake = pedal(in.P1&InB2 != 0, down)

	pressed := in.P1 &^ g.prevP1
	g.prevP1 = in.P1
	if g.gear == 0 {
		g.gear = 1
	}
	if pressed&InUp != 0 && !in.Stick && g.gear < 4 {
		g.gear++
	}
	if pressed&InDown != 0 && !in.Stick && g.gear > 1 {
		g.gear--
	}
}

// --- running ---

func (g *model3) RunFrame(in Input) {
	g.in = in
	if g.gun || g.agun {
		g.aim(in)
	}
	if g.single {
		g.singleLink()
	}
	if g.aimSet && g.frames > 300 {
		g.calibrateGuns()
	}
	if g.lemans && g.ram[0x1227] == 1 && g.ram[0x1228] == 0x0C {
		// Le Mans 24 keeps its comm mode (0 master, 1 slave) here, read
		// from its EEPROM, and comes up a slave: alone, it is the master
		g.ram[0x1227] = 0
	}
	if g.driving {
		g.drive(in)
	}
	per := g.clock * g.ipc / 2 / 57 // the 603e retires about an instruction every other clock here
	flip := per * 2 / 3
	// The first line of the frame raises 0x08 and 0x04 (Virtual On 2
	// counts its texture uploads by 0x08).
	g.irqSt |= m3IrqLine
	g.updateIRQ()
	for i := 0; i < per; {
		if g.stepHook != nil {
			g.stepHook()
		}
		if i&255 == 0 {
			if g.sndHold > 0 && g.cpu.Cycles >= g.sndHold {
				g.sndHold = 0
				g.soundIRQ()
			}
			if g.txEmpty > 0 && g.cpu.Cycles >= g.txEmpty {
				g.txEmpty = 0
				g.soundIRQ()
			}
			if g.cpu.MSR&0x8000 != 0 && !g.cpu.IRQ && g.stepHook == nil && g.idle(g.cpu.PC) {
				// a poll loop with interrupts on: nothing changes until
				// the next interrupt, the ping-pong flip or the sound
				// port's ready
				next := per
				if i <= flip {
					next = flip
				}
				if g.sndHold > 0 {
					next = min(next, i+int(g.sndHold-g.cpu.Cycles)+1)
				}
				i += g.cpu.Idle(max(next-i, 0))
			} else if g.cpu.MSR&0x8000 != 0 && !g.cpu.IRQ && g.stepHook == nil {
				// any other wait loop: skip whole trips round it, up to
				// the next thing that happens
				next := per
				if i <= flip {
					next = flip
				}
				const look = 48
				if next-i > 4*look {
					ran, length := g.cpu.Settle(look)
					i += ran
					if length > 0 {
						for _, at := range [2]uint64{g.sndHold, g.txEmpty} {
							if at > 0 {
								next = min(next, i+int(int64(at-g.cpu.Cycles)))
							}
						}
						if n := next - i; n > 0 {
							i += g.cpu.SkipLoop(n, length)
						}
					}
				}
			}
		}
		if i >= per {
			break
		}
		g.cpu.Step()
		if i == flip {
			g.pingPong = !g.pingPong
			// the frame's scene is complete: draw it now, before the game
			// starts on the next one
			g.r3d.flushFIFO()
			g.render3D()
			g.drawn = true
		}
		i++
	}
	g.irqSt |= m3IrqVBL
	g.updateIRQ()
	g.r3d.flushFIFO()
	if g.net != nil {
		g.net.frame()
	}
	g.sndFrac += m3SndRate / m3FPS
	n := int(g.sndFrac)
	g.sndFrac -= float64(n)
	g.snd.run(n)
	g.frames++
}

// soundIRQ: the sound interrupt is the USART ready to transmit.
func (g *model3) soundIRQ() {
	// the USART reports TxRDY at each change of its transmitter: a
	// command, a byte written, the byte moved on to the shifter, and the
	// shifter empty again; each report while ready sets the interrupt
	// (an acknowledge in between is undone by the next)
	if g.uartTx && g.sndHold == 0 {
		g.irqSt |= m3IrqSnd
	} else {
		g.irqSt &^= m3IrqSnd
	}
	g.updateIRQ()
}

// idle reports whether pc is in a poll loop (remembering the loops seen).
func (g *model3) idle(pc uint32) bool {
	for _, l := range g.idleLoops {
		if pc-l <= 8 {
			return true
		}
	}
	for _, l := range g.notIdle {
		if pc == l {
			return false
		}
	}
	for _, start := range []uint32{pc, pc - 4, pc - 8} {
		if g.cpu.WaitLoop(start) {
			g.idleLoops = append(g.idleLoops, start)
			return true
		}
	}
	if len(g.notIdle) < 256 {
		g.notIdle = append(g.notIdle, pc)
	}
	return false
}

func (g *model3) TakeAudio() []byte { return g.snd.take() }

// Screen draws the tile generator's four layers (the 3D is still to
// come): each pair (A/A', B/B') chosen per 32 pixels by the stencil mask,
// B under A.
func (g *model3) Screen(dst []byte) ([]byte, int, int) {
	n := m3W * m3H * 4
	if cap(dst) < n {
		dst = make([]byte, n)
	}
	dst = dst[:n]
	for i := 0; i < n; i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = 0, 0, 0, 255
	}
	if !g.drawn { // before the first frame's ping-pong flip
		g.render3D()
		g.drawn = true
	}
	ctl := g.tgReg[0x20/4]
	g.drawLayers(dst, ctl, false)
	r := g.r3d
	r.wait()
	for i, c := range r.cover {
		if c {
			v := r.frameBuf[i]
			dst[i*4], dst[i*4+1], dst[i*4+2] = byte(v), byte(v>>8), byte(v>>16)
		}
	}
	g.drawLayers(dst, ctl, true)
	if g.gun { // player 1's crosshair
		cx, cy := int(g.gunX*(m3W-1)), int(g.gunY*(m3H-1))
		for d := -6; d <= 6; d++ {
			for _, p := range [][2]int{{cx + d, cy}, {cx, cy + d}} {
				if p[0] >= 0 && p[0] < m3W && p[1] >= 0 && p[1] < m3H && (d < -1 || d > 1) {
					o := (p[1]*m3W + p[0]) * 4
					dst[o], dst[o+1], dst[o+2] = 255, 32, 32
				}
			}
		}
	}
	return dst, m3W, m3H
}

// drawLayers draws the tile generator layers below (or above) the 3D: each
// pair (A/A', B/B') chosen per 32 pixels by the stencil mask, B under A.
// Register 20 bits 8-11 put layers A, A', B and B' above the 3D.
func (g *model3) drawLayers(dst []byte, ctl uint32, above bool) {
	for pair := 1; pair >= 0; pair-- {
		for y := 0; y < m3H; y++ {
			mask := g.tgVRAM[0xF7000/4+y]
			if pair == 1 {
				mask &= 0xFFFF
			} else {
				mask >>= 16
			}
			for x := 0; x < m3W; x++ {
				// the mask's first bit covers the 16 overscan pixels and 16
				// visible ones
				bit := (x + 16) / 32
				layer := pair*2 + 1 // the alternate
				if mask>>(15-bit)&1 != 0 {
					layer = pair * 2
				}
				if (ctl>>(8+layer)&1 != 0) != above {
					continue
				}
				c, ok := g.tgPixel(layer, x, y, ctl)
				if !ok {
					continue
				}
				o := (y*m3W + x) * 4
				dst[o], dst[o+1], dst[o+2] = c[0], c[1], c[2]
			}
		}
	}
}

// tgPixel is layer l's colour at screen (x, y), or false if transparent
// or the layer is off.
func (g *model3) tgPixel(l, x, y int, ctl uint32) ([3]byte, bool) {
	sc := g.tgReg[0x60/4+l]
	if sc&0x80000000 == 0 {
		return [3]byte{}, false
	}
	ys := int(sc >> 16 & 0x1FF)
	xs := int(sc & 0x3FF)
	if sc&0x8000 != 0 { // per-line scroll from the table
		w := g.tgVRAM[(0xF6000+l*0x400)/4+((y+ys)&511)/2]
		if (y+ys)&1 == 0 {
			xs = int(w & 0xFFFF)
		} else {
			xs = int(w >> 16)
		}
	}
	mx := (x + xs) & 511
	my := (y + ys) & 511
	nt := (0xF8000 + l*0x2000) / 4
	w := g.tgVRAM[nt+(my/8)*32+(mx/8)/2]
	e := w & 0xFFFF
	if (mx/8)&1 == 0 {
		e = w >> 16
	}
	px, py := mx&7, my&7
	var pal uint32
	if ctl&(1<<(12+l)) != 0 { // 4-bit
		idx := (e&0x3FFF)<<1 | e>>15
		row := g.tgVRAM[(idx*32/4+uint32(py))&0x3FFFF]
		pix := row >> (28 - 4*px) & 0xF
		pal = e&0x7FF0 | pix
	} else { // 8-bit
		idx := e & 0x7FFF
		row := g.tgVRAM[(idx*64/4+uint32(py)*2+uint32(px)/4)&0x3FFFF]
		pix := row >> (24 - 8*(px&3)) & 0xFF
		pal = e&0x7F00 | pix
	}
	c := g.tgPal[pal&0x7FFF]
	if c&0x8000 != 0 {
		return [3]byte{}, false
	}
	r, gr, b := c&31, c>>5&31, c>>10&31
	return [3]byte{byte(r<<3 | r>>2), byte(gr<<3 | gr>>2), byte(b<<3 | b>>2)}, true
}

// truckLever is a Magical Truck Adventure pump lever, up or down.
func truckLever(p uint32) uint8 {
	switch {
	case p&InUp != 0:
		return 0xFF
	case p&InDown != 0:
		return 0
	}
	return 0x80
}

// twinLevers turns one player's controls into Virtual On 2's two levers,
// each with a trigger (button 1) and a turbo button (button 2). The
// joystick moves both together; button 1 is the left trigger, 2 the right
// (both at once the centre weapon), 3 both turbo buttons, 4 and 5 turn
// left and right (one lever back, the other forward) and 6 jumps (the
// levers apart). Player 2's controls work the right lever directly.
func twinLevers(in Input) (l, r uint32) {
	const dirs = InUp | InDown | InLeft | InRight
	p := in.P1
	l, r = p&dirs, p&dirs
	switch {
	case p&InB6 != 0:
		l, r = InLeft, InRight
	case p&InB4 != 0:
		l, r = InDown, InUp
	case p&InB5 != 0:
		l, r = InUp, InDown
	}
	if p&InB1 != 0 {
		l |= InB1
	}
	if p&InB2 != 0 {
		r |= InB1
	}
	if p&InB3 != 0 {
		l |= InB2
		r |= InB2
	}
	if q := in.P2; q&(dirs|InB1|InB2) != 0 {
		if q&dirs != 0 {
			r = r&^dirs | q&dirs
		}
		r |= q & (InB1 | InB2)
	}
	return l, r
}
