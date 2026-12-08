package gpl16250

import "math/bits"

const (
	csBase     = 0x030000 // first external chip-select word
	sdramWords = 0x400000 // 4M x 16-bit SDRAM
	mmioBase   = 0x007000
	mmioEnd    = 0x007fff
	none32     = ^uint32(0)
	none64     = ^uint64(0)
)

// Bus is the GPL16250 address space and its peripherals.
type Bus struct {
	Mem         []uint16 // internal RAM and the space below the chip selects
	CartMem     []uint16
	SDRAM       []uint16
	MMIO        [0x1000]uint16
	RowScroll   [0x100]uint16
	RowZoom     [0x100]uint16
	TX3         [0x200]uint16
	Palette     [0x1000]uint16
	Sprites     [0x800]uint16
	SoundRAM    [0x400]uint16
	SPUStartSeq [32]uint32

	BoardROM               []uint16 // MobiGo 1: CS0 NOR and the low boot mirror
	InternalROM            []uint16
	internalROMBase        uint32
	internalROMShadowLow   bool
	internalROMFetchMirror bool

	cartDirty     bool
	cartCS3Start  uint32
	cartCS3Words  uint32
	cartIndexMask uint32
	cartWords     int
	cartPow2      bool

	SPI   SPINor
	NAND  NAND
	Accel Accelerometer

	Cycles                uint64
	ClockChangeGeneration uint64

	AudioFIFOLevelA, AudioFIFOLevelB uint8
	AudioFIFOA, AudioFIFOB           []uint16
	AudioSharedFIFONextB             bool

	lastFramebufferBase    uint32
	lastPPUFramebufferBase uint32
	lastFramebufferValid   bool
	PPUGoPending           bool
	PPUGoDueCycles         uint64
	PPUFramebufferValid    bool

	lastVideoScanline       uint32
	nextVideoEdgeCycles     uint64
	lastPeriodicUpdate      uint64
	nextPeriodicEventCycles uint64
	lastTimerCycles         uint64
	timerPhase              [4]uint64
	timerAnyEnabled         bool
	lastTimebaseCycles      uint64
	timebasePhase           [3]uint64
	lastSchedulerCycles     uint64
	schedulerPhase          uint64
	lastRTCCycles           uint64
	rtcPhase                uint64
	lastSPUBeatCycles       uint64
	spuBeatPhase            uint64
	spuBeatElapsedTicks     uint64
	periodicClockHz         uint64

	usbDeviceEnabledCycle       uint64
	usbSuspendLatched           bool
	usbDMAProgrammed            uint32
	usbDMATransferred           uint32
	usbEP0, usbBulkIn, usbIntIn []byte

	SleepRequested         bool
	powerLatchSeenHigh     bool
	PoweroffRequested      bool
	SystemResetRequested   bool
	SystemResetPreserveMem bool
	watchdogEnabled        bool
	watchdogResetCPUOnly   bool
	watchdogExpireCycles   uint64

	// MBA application hand-off (only used when an .MBA overlay is applied).
	mbaWatchdogEntry          uint32
	mbaWatchdogHandoffPending bool
	mbaAppEntry               uint32
	mbaAppEntryPinned         bool
	mbaAppHandoffPending      bool
	mbaAppActive              bool
	mbaEntryStackValid        bool
	mbaEntryStackAddress      uint32
	mbaLaunchCount            uint32
	mbaReturnCount            uint32
	PowerResetCount           uint32

	GPIOAInput, GPIOBInput, GPIOCInput, GPIODInput, GPIOEInput uint16

	MatrixPressed [6]uint16
	TouchPressed  bool
	TouchADCX     uint16
	TouchADCY     uint16
	BatteryADC    uint16

	adcManualPending   bool
	adcManualDueCycles uint64
	adcManualChannel   uint8
	adcManualData      uint16
	adcAutoData        uint16

	// Efuse values written at power-on (board settings).
	Efuse [3]uint16

	irq irqCache // not saved: see irqCache

	// TV is 1 on a television board (the JAKKS Pacific TV games): the
	// picture is timed for NTSC, 262 lines a frame at 60 frames a second,
	// and the vertical blank interrupt comes at line 240 whatever the LCD
	// compare line says. Not saved: it is part of how the machine is built.
	TV int
	// spiRx counts bytes received on the SPI port and not yet read (TV
	// boards' status register; not saved).
	spiRx int
	// writes and mmioReads count data writes and register reads, so a
	// TV board's wait loops can be recognised (not saved).
	writes, mmioReads uint64
	// aim is the light gun games' camera spot (Toy Story Mania): x, y in
	// camera pixels and the held direction dx, dy (not saved).
	aim [4]int32
}

// NewBus returns a bus in its power-on state with the MobiGo board's
// default inputs.
func NewBus() *Bus {
	b := &Bus{
		Mem:   make([]uint16, csBase),
		SDRAM: make([]uint16, sdramWords),
	}
	for i := range b.SDRAM {
		b.SDRAM[i] = 0xffff
	}
	b.lastVideoScanline = none32
	b.lastPeriodicUpdate = none64
	b.lastTimerCycles = none64
	b.lastTimebaseCycles = none64
	b.lastSchedulerCycles = none64
	b.lastRTCCycles = none64
	b.lastSPUBeatCycles = none64
	b.usbDeviceEnabledCycle = none64
	b.mbaWatchdogEntry = none32
	b.mbaAppEntry = none32
	b.SPI.init()
	b.NAND.init()
	b.Accel.init()
	b.applyResetDefaults()
	b.Efuse = [3]uint16{0, 0, 0x0300}
	b.applyBoardSettings()
	return b
}

// applyBoardSettings sets the board's input pins and fuses (the reference
// emulator's defaults for a MobiGo).
func (b *Bus) applyBoardSettings() {
	b.GPIOAInput = 0x7fff
	b.GPIOBInput = 0xfffe
	b.GPIOCInput = 0xfeff
	b.GPIODInput = 0xffff
	b.GPIOEInput = 0
	b.BatteryADC = 0x0500
	b.MMIO[0x7ae0-mmioBase] = b.Efuse[0]
	b.MMIO[0x7ae1-mmioBase] = b.Efuse[1]
	b.MMIO[0x7ae2-mmioBase] = b.Efuse[2]
	b.internalROMBase = 0x008000
	b.internalROMShadowLow = false
	b.internalROMFetchMirror = false
	b.irq.ok, b.irq.csOK, b.irq.codeOK = false, false, false
}

func (b *Bus) mm(a uint32) uint16 { return b.MMIO[a-mmioBase] }
func (b *Bus) setMM(a uint32, v uint16) {
	b.MMIO[a-mmioBase] = v
	b.irq.ok, b.irq.csOK, b.irq.codeOK = false, false, false
}
func (b *Bus) orMM(a uint32, v uint16) {
	b.MMIO[a-mmioBase] |= v
	b.irq.ok, b.irq.csOK, b.irq.codeOK = false, false, false
}
func (b *Bus) clrMM(a uint32, v uint16) {
	b.MMIO[a-mmioBase] &^= v
	b.irq.ok, b.irq.csOK, b.irq.codeOK = false, false, false
}

// irqCache holds the interrupt lines as last worked out from the
// registers; any register change clears ok, and the processor works them
// out again before its next instruction.
type irqCache struct {
	ok   bool
	fiq  bool
	line int
	// the chip selects' start addresses (mcsStart), valid while csOK
	csOK bool
	cs   [4]uint32
	// MobiGo 1: the 64K-word page of code last fetched from, while codeOK
	codeOK   bool
	codePage uint32
	code     []uint16
}

func (b *Bus) applyResetDefaults() {
	b.MMIO = [0x1000]uint16{}
	b.irq.ok, b.irq.csOK, b.irq.codeOK = false, false, false
	for _, kv := range [][2]uint32{
		{0x703c, 0x0020}, {0x7042, 0x0001}, {0x707f, 0x0001}, {0x7800, 0x8688},
		{0x7804, 0xffff}, {0x7805, 0xffff}, {0x780f, 0x0001}, {0x7817, 0x0010},
		{0x781f, 0x0101}, {0x7810, 0x0001}, {0x7820, 0x003f}, {0x7821, 0x003f},
		{0x7822, 0x003f}, {0x7823, 0x003f}, {0x7824, 0x003f}, {0x7825, 0x012f},
		{0x782b, 0x0300}, {0x782c, 0x0300}, {0x7840, 0x030f}, {0x7841, 0x007f},
		{0x78a5, 0x0008}, {0x78f0, 0x8000}, {0x78f2, 0x0100}, {0x78f8, 0x8000},
		{0x78fa, 0x0100}, {0x78fd, 0x000c}, {0x78fe, 0x0013}, {0x7961, 0x0080},
		{0x7970, 0x083e}, {0x7ae2, 0x0300}, {0x7869, 0x0010},
	} {
		b.MMIO[kv[0]-mmioBase] = uint16(kv[1])
	}
	b.cartDirty = true
}

// SystemReset returns the peripherals to their reset state (a watchdog or
// software reset; memory is kept).
func (b *Bus) SystemReset() {
	b.RowScroll = [0x100]uint16{}
	b.RowZoom = [0x100]uint16{}
	b.TX3 = [0x200]uint16{}
	b.Sprites = [0x800]uint16{}
	b.SoundRAM = [0x400]uint16{}
	b.SPUStartSeq = [32]uint32{}
	b.applyResetDefaults()

	b.NAND.Command, b.NAND.AddrLow, b.NAND.AddrHigh = 0, 0, 0
	b.NAND.Ctrl, b.NAND.Type, b.NAND.Cursor, b.NAND.Effective = 0, 0, 0, 0
	b.NAND.Status = 0x40
	b.SPI.resetTransaction()
	b.SPI.ChipSelected = false
	b.AudioFIFOLevelA, b.AudioFIFOLevelB = 0, 0
	b.AudioFIFOA, b.AudioFIFOB = b.AudioFIFOA[:0], b.AudioFIFOB[:0]
	b.AudioSharedFIFONextB = false

	b.Cycles = 0
	b.lastVideoScanline = none32
	b.nextVideoEdgeCycles = 0
	b.lastPeriodicUpdate = none64
	b.nextPeriodicEventCycles = 0
	b.lastTimerCycles = none64
	b.timerPhase = [4]uint64{}
	b.timerAnyEnabled = false
	b.lastTimebaseCycles = none64
	b.timebasePhase = [3]uint64{}
	b.lastSchedulerCycles = none64
	b.schedulerPhase = 0
	b.lastRTCCycles = none64
	b.rtcPhase = 0
	b.lastSPUBeatCycles = none64
	b.spuBeatPhase = 0
	b.spuBeatElapsedTicks = 0
	b.periodicClockHz = 0
	b.usbDeviceEnabledCycle = none64
	b.usbSuspendLatched = false
	b.usbDMAProgrammed, b.usbDMATransferred = 0, 0
	b.SleepRequested = false
	b.powerLatchSeenHigh = false
	b.PoweroffRequested = false
	b.SystemResetRequested = false
	b.SystemResetPreserveMem = false
	b.watchdogEnabled = false
	b.watchdogResetCPUOnly = false
	b.watchdogExpireCycles = 0
	b.mbaWatchdogHandoffPending = b.mbaWatchdogEntry != none32
	b.mbaAppHandoffPending = b.mbaAppEntry != none32
	b.mbaAppActive = false
	b.mbaEntryStackValid = false
	b.mbaEntryStackAddress = 0
	b.adcManualPending = false
	b.adcManualDueCycles = 0
	b.adcManualChannel = 0
	b.adcManualData = 0
	b.Accel.resetBus()
	b.lastFramebufferBase = 0
	b.lastPPUFramebufferBase = 0
	b.lastFramebufferValid = false
	b.PPUGoPending = false
	b.PPUGoDueCycles = 0
	b.PPUFramebufferValid = false
	b.PowerResetCount++
}

func (b *Bus) internalROMBaseContains(addr uint32) bool {
	if len(b.BoardROM) != 0 {
		return (addr >= 0x8000 && addr < 0x10000) || (addr >= 0x20000 && addr < csBase)
	}
	if len(b.InternalROM) == 0 || addr < b.internalROMBase {
		return false
	}
	return addr-b.internalROMBase < uint32(len(b.InternalROM))
}

func (b *Bus) internalROMShadowContains(addr uint32) bool {
	if !b.internalROMShadowLow || len(b.InternalROM) == 0 {
		return false
	}
	if addr >= mmioBase && addr <= mmioEnd {
		return false
	}
	return addr < uint32(len(b.InternalROM))
}

func (b *Bus) internalROMBaseRead(addr uint32) uint16 {
	if len(b.BoardROM) != 0 {
		off := addr
		if addr >= 0x20000 {
			off = addr - 0x20000
		}
		return b.BoardROM[off%uint32(len(b.BoardROM))]
	}
	return b.InternalROM[addr-b.internalROMBase]
}

func (b *Bus) bankedReal(addr uint32) (uint32, bool) {
	bank := uint32(b.mm(0x7810) & 0x3f)
	real := int64(addr-0x200000) + int64(bank)*0x200000 - csBase
	return uint32(real), real >= 0
}

// codeWindow is the memory behind the whole 64K-word page holding addr
// (addr >= csBase), when that page is one stretch of ROM, SDRAM or
// cartridge as ReadCode would read it, else nil.
func (b *Bus) codeWindow(addr uint32) []uint16 {
	pageStart := addr &^ 0xffff
	page := func(mem []uint16, off uint32) []uint16 {
		n := len(mem)
		if n < 0x10000 || n&(n-1) != 0 || off&0xffff != 0 {
			return nil
		}
		i := off & uint32(n-1)
		return mem[i : i+0x10000]
	}
	if rom := b.InternalROM; len(rom) != 0 {
		// the internal ROM's windows take precedence (see ReadCode)
		if b.internalROMFetchMirror || b.internalROMBase < pageStart+0x10000 && b.internalROMBase+uint32(len(rom)) > pageStart {
			return nil
		}
		if len(b.BoardROM) == 0 && len(b.CartMem) == 0 && addr < 0x200000 {
			return page(b.SDRAM, (pageStart-csBase)&b.sdramMask())
		}
	}
	phys := pageStart
	if addr >= 0x200000 {
		r, ok := b.bankedReal(pageStart)
		if !ok {
			return nil
		}
		phys = r + csBase
	}
	if len(b.BoardROM) != 0 {
		switch {
		case phys < b.mcsStart(1):
			return page(b.BoardROM, phys-0x20000)
		case phys < b.mcsStart(2):
			return page(b.SDRAM, phys-b.mcsStart(1))
		case len(b.CartMem) != 0 && phys < b.mcsStart(3):
			return page(b.CartMem, phys-b.mcsStart(2))
		}
		return nil
	}
	if len(b.CartMem) != 0 {
		b.refreshCartAperture()
		if phys >= b.cartCS3Start && phys-b.cartCS3Start < b.cartCS3Words {
			if phys-b.cartCS3Start+0x10000 > b.cartCS3Words || !b.cartPow2 {
				return nil
			}
			return page(b.CartMem, (phys-b.cartCS3Start)&b.cartIndexMask)
		}
	}
	return page(b.SDRAM, (phys-csBase)&b.sdramMask())
}

// ReadCode is an instruction fetch.
func (b *Bus) ReadCode(addr uint32) uint16 {
	addr &= addrMask
	if c := &b.irq; c.codeOK && addr>>16 == c.codePage {
		return c.code[addr&0xffff]
	}
	if addr >= csBase {
		if w := b.codeWindow(addr); w != nil {
			c := &b.irq
			c.code, c.codePage, c.codeOK = w, addr>>16, true
			return w[addr&0xffff]
		}
	}
	if addr>>16 == 2 && len(b.BoardROM) >= 0x10000 && !b.internalROMFetchMirror {
		// the board ROM's first page (0x20000-0x2FFFF, below the chip
		// selects) never changes: cache it like a chip-select window
		c := &b.irq
		c.code, c.codePage, c.codeOK = b.BoardROM[:0x10000], 2, true
		return c.code[addr&0xffff]
	}
	rom := b.InternalROM
	if addr >= mmioBase && addr <= mmioEnd {
		if len(rom) != 0 && addr < uint32(len(rom)) {
			return rom[addr]
		}
		return b.readMMIO(addr)
	}
	if b.internalROMFetchMirror && len(rom) != 0 && addr >= 0x010000 {
		if m := addr & 0xffff; m < uint32(len(rom)) {
			return rom[m]
		}
	}
	if addr >= csBase && addr < 0x200000 && len(b.BoardROM) == 0 && len(b.CartMem) == 0 {
		return b.SDRAM[(addr-csBase)&b.sdramMask()] // MobiGo 2 code in SDRAM
	}
	if b.internalROMBaseContains(addr) {
		return b.internalROMBaseRead(addr)
	}
	if b.internalROMShadowContains(addr) {
		return rom[addr]
	}
	if addr < csBase {
		return b.Mem[addr]
	}
	if addr < 0x200000 {
		return b.csRead(addr - csBase)
	}
	if r, ok := b.bankedReal(addr); ok {
		return b.csRead(r)
	}
	return 0
}

// Read is a data read.
func (b *Bus) Read(addr uint32) uint16 {
	addr &= addrMask
	switch {
	case addr >= 0x7c00 && addr <= 0x7fff:
		return b.SoundRAM[addr-0x7c00]
	case addr >= mmioBase && addr <= mmioEnd:
		b.mmioReads++
		return b.readMMIO(addr)
	case b.internalROMBaseContains(addr):
		return b.internalROMBaseRead(addr)
	case addr >= csBase && addr < 0x200000:
		return b.csRead(addr - csBase)
	case addr >= 0x200000:
		if r, ok := b.bankedReal(addr); ok {
			return b.csRead(r)
		}
		return 0
	}
	return b.Mem[addr]
}

// Write is a data write.
func (b *Bus) Write(addr uint32, v uint16) {
	addr &= addrMask
	if addr != 0x780c { // clearing the watchdog does not stop a loop being a wait
		b.writes++
	}
	switch {
	case addr >= 0x7c00 && addr <= 0x7fff:
		off := addr - 0x7c00
		b.SoundRAM[off] = v
		if off < 0x200 && off&0x0f <= 1 {
			b.SPUStartSeq[off>>4]++
		}
		return
	case addr >= mmioBase && addr <= mmioEnd:
		b.writeMMIO(addr, v)
		return
	case b.internalROMBaseContains(addr):
		return
	case addr >= csBase && addr < 0x200000:
		b.csWrite(addr-csBase, v)
		return
	case addr >= 0x200000:
		if r, ok := b.bankedReal(addr); ok {
			b.csWrite(r, v)
		}
		return
	}
	b.Mem[addr] = v
}

func (b *Bus) mcsStart(index uint32) uint32 {
	if !b.irq.csOK {
		for i := range b.irq.cs {
			b.irq.cs[i] = b.mcsStartSlow(uint32(i))
		}
		b.irq.csOK = true
	}
	return b.irq.cs[index&3]
}

func (b *Bus) mcsStartSlow(index uint32) uint32 {
	start := uint32(0x020000)
	for i := uint32(0); i < index; i++ {
		ctrl := b.MMIO[0x7820-mmioBase+i]
		start += uint32((ctrl>>8)&0xff+1) << 16
	}
	return start
}

func (b *Bus) refreshCartAperture() {
	if !b.cartDirty && b.cartWords == len(b.CartMem) {
		return
	}
	b.cartCS3Start = b.mcsStart(3)
	b.cartCS3Words = uint32((b.mm(0x7823)>>8)&0xff+1) << 16
	b.cartWords = len(b.CartMem)
	b.cartPow2 = b.cartWords != 0 && bits.OnesCount(uint(b.cartWords)) == 1
	b.cartIndexMask = 0
	if b.cartPow2 {
		b.cartIndexMask = uint32(b.cartWords - 1)
	}
	b.cartDirty = false
}

func (b *Bus) cartAddress(offset uint32) (uint32, bool) {
	if len(b.CartMem) == 0 {
		return 0, false
	}
	b.refreshCartAperture()
	phys := offset + csBase
	if phys < b.cartCS3Start || phys-b.cartCS3Start >= b.cartCS3Words {
		return 0, false
	}
	rel := phys - b.cartCS3Start
	if b.cartPow2 {
		return rel & b.cartIndexMask, true
	}
	return uint32(uint64(rel) % uint64(b.cartWords)), true
}

func (b *Bus) csRead(offset uint32) uint16 {
	if len(b.BoardROM) != 0 {
		phys := offset + csBase
		if phys < b.mcsStart(1) {
			return b.BoardROM[wrapIndex(phys-0x20000, len(b.BoardROM))]
		}
		if phys < b.mcsStart(2) {
			return b.SDRAM[(phys-b.mcsStart(1))&b.sdramMask()]
		}
		// The MobiGo's cartridge slot is on chip select 2 (its system
		// looks for the cartridge header at the start of that window).
		if n := len(b.CartMem); n != 0 && phys < b.mcsStart(3) {
			return b.CartMem[wrapIndex(phys-b.mcsStart(2), n)]
		}
	}
	if co, ok := b.cartAddress(offset); ok {
		return b.CartMem[co]
	}
	if len(b.BoardROM) != 0 {
		return 0xffff
	}
	return b.SDRAM[offset&b.sdramMask()]
}

// wrapIndex is i modulo n, without a division when n is a power of two (as
// ROM and cartridge sizes are).
func wrapIndex(i uint32, n int) uint32 {
	if n&(n-1) == 0 {
		return i & uint32(n-1)
	}
	return i % uint32(n)
}

func (b *Bus) csWrite(offset uint32, v uint16) {
	if len(b.BoardROM) != 0 {
		phys := offset + csBase
		if phys < b.mcsStart(1) {
			return
		}
		if phys < b.mcsStart(2) {
			b.SDRAM[(phys-b.mcsStart(1))&b.sdramMask()] = v
			return
		}
		if len(b.CartMem) != 0 && phys < b.mcsStart(3) {
			return // cartridge ROM
		}
	}
	if _, ok := b.cartAddress(offset); ok {
		return
	}
	if len(b.BoardROM) != 0 {
		return
	}
	b.SDRAM[offset&b.sdramMask()] = v
}

func (b *Bus) dmaRead(offset uint32) uint16 {
	if offset < csBase {
		return b.Read(offset)
	}
	return b.csRead(offset - csBase)
}

// sdramMask turns an offset into an SDRAM index: SDRAM is 4M words (8 MB),
// or 16M (32 MB) on the NAND TV boards.
func (b *Bus) sdramMask() uint32 { return uint32(len(b.SDRAM) - 1) }

// dmaSpan is the n words at offset as a slice of the memory behind them,
// when they all lie, one after another, in plain SDRAM (as frame buffers
// do); otherwise nil, and they must go word by word through dmaRead and
// dmaWrite.
func (b *Bus) dmaSpan(offset uint32, n uint32) []uint16 {
	if offset < csBase || n == 0 || len(b.SDRAM)&(len(b.SDRAM)-1) != 0 {
		return nil
	}
	phys := offset
	var i uint32
	if len(b.BoardROM) != 0 {
		lo, hi := b.mcsStart(1), b.mcsStart(2)
		if phys < lo || phys+n > hi || phys+n < phys {
			return nil
		}
		i = (phys - lo) & b.sdramMask()
	} else {
		if len(b.CartMem) != 0 {
			b.refreshCartAperture()
			if phys+n > b.cartCS3Start && phys < b.cartCS3Start+b.cartCS3Words {
				return nil // overlaps the cartridge window
			}
		}
		i = (offset - csBase) & b.sdramMask()
	}
	if i+n > uint32(len(b.SDRAM)) {
		return nil // wraps around the end of SDRAM
	}
	return b.SDRAM[i : i+n : i+n]
}

func (b *Bus) dmaWrite(offset uint32, v uint16) {
	if offset < csBase {
		b.Write(offset, v)
	} else {
		b.csWrite(offset-csBase, v)
	}
}

// ---- inputs ----

// SetMatrixKey presses or releases a key of the keyboard/button matrix.
func (b *Bus) SetMatrixKey(row, column int, pressed bool) {
	bit := uint16(1) << column
	if pressed {
		b.MatrixPressed[row] |= bit
	} else {
		b.MatrixPressed[row] &^= bit
	}
}

// SetTouch sets the touch panel (ADC coordinates, 12 bits).
func (b *Bus) SetTouch(pressed bool, x, y uint16) {
	b.TouchADCX = x & 0x0fff
	b.TouchADCY = y & 0x0fff
	b.TouchPressed = pressed
}

func (b *Bus) touchAdjustedGPIOE(in uint16) uint16 {
	drivenHigh := b.mm(0x7881) & b.mm(0x7882) & b.mm(0x7883) & 0x0400
	if b.TouchPressed && drivenHigh != 0 {
		return in | 0x0100
	}
	return in &^ 0x0100
}

func (b *Bus) motionAdjustedGPIOE(in uint16) uint16 {
	in |= 0x00c0
	if b.Accel.sdaIsLow() {
		in &^= 0x0080
	}
	return in
}

func (b *Bus) updateAccelerometerI2C() {
	buf := b.mm(0x7881)
	b.Accel.observe(buf&0x0040 != 0, buf&0x0080 != 0)
}

func adcConversionCycles(setup uint16) uint64 {
	return [8]uint64{512, 256, 128, 64, 1024, 2048, 512, 512}[(setup>>8)&7]
}

func (b *Bus) activeMatrixRow() int {
	ioc := b.mm(0x7871) & b.mm(0x7872) & b.mm(0x7873)
	for row, pin := range [5]uint16{0x0080, 0x0040, 0x0400, 0x0200, 0x0020} {
		if ioc&pin != 0 {
			return row
		}
	}
	if b.mm(0x7881)&b.mm(0x7882)&b.mm(0x7883)&0x0004 != 0 {
		return 5
	}
	return -1
}

func (b *Bus) matrixAdjustedInput(addr uint32, in uint16) uint16 {
	row := b.activeMatrixRow()
	if row < 0 {
		return in
	}
	p := b.MatrixPressed[row]
	switch addr {
	case 0x7868:
		if len(b.BoardROM) != 0 {
			// The MobiGo 1 reads all nine columns on port B: six on bits
			// 10-15 and the other three on bits 5-7 (the MobiGo 2's port A
			// bits 11-13).
			return in&0x031f | (p&0x003f)<<10 | (p>>6&7)<<5
		}
		return in&0x03ff | (p&0x003f)<<10
	case 0x7860:
		return in&0xc7ff | (p&0x01c0)<<5
	}
	return in
}

func (b *Bus) gpioPadRead(dataAddr uint32, in uint16) uint16 {
	data := b.mm(dataAddr)
	dir := b.mm(dataAddr + 2)
	attr := b.mm(dataAddr + 3)
	out := data&attr | ^data&^attr
	if b.TV != 0 && b.NAND.Small != 0 {
		// The NAND games' controller pins: one on its pull-down (data 0,
		// attribute 0) rests low and a button pulls it high (the guitar
		// games' A13), while Hopper keeps them as pressed = low.
		var pad uint16
		switch dataAddr {
		case 0x7860:
			pad = 0x7c07 // A10-A14; A0-A2 (Toy Story Mania's buttons)
		case 0x7868:
			pad = 0x0180 // B7, B8
		case 0x7870:
			pad = 0x0800 // C11
		}
		in ^= pad & ^data & ^attr & ^dir
	}
	return in&^dir | out&dir
}

func (b *Bus) updatePowerLatch(written uint32) {
	const latch = 0x0010 // GPIO-D4
	dir, attr := b.mm(0x787a), b.mm(0x787b)
	resident := dir == latch && attr == latch
	high := b.mm(0x7879)&latch != 0
	if resident && high {
		b.powerLatchSeenHigh = true
		return
	}
	if written != 0x7879 || !b.powerLatchSeenHigh || !resident || high || b.PoweroffRequested {
		return
	}
	b.PoweroffRequested = true
}

// ---- USB (no host connected) ----

func (b *Bus) usbIRQ3Asserted() bool {
	pending := b.mm(0x7a3a)&b.mm(0x7a39) != 0 || b.mm(0x7a3c)&b.mm(0x7a3b) != 0 || b.mm(0x7a59)&3 == 3
	return pending && b.mm(0x78a4)&0x0008 == 0
}
