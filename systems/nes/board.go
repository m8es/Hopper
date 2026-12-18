package nes

// Board is the cartridge's hardware: its ROMs, work RAM and mapper. All
// mappers share one set of fields, so a save state is a plain walk of the
// struct: the program is seen through four 8 KB windows ($8000, $A000,
// $C000, $E000) and the characters through eight 1 KB ones.
type Board struct {
	PRG    []byte `state:"-"`
	CHR    []byte // ROM (kept out of states unless it is RAM, see state.go)
	CHRRAM bool
	WRAM   [0x2000]byte // $6000-$7FFF
	Kept   bool         // a battery keeps WRAM
	Number int

	prgMap [4]int // offsets into PRG
	chrMap [8]int // offsets into CHR
	mirror int
	fixed  int // the mirroring from the file, for mappers that do not set it

	reg   [8]byte // the mapper's registers (meaning by mapper)
	mmc3R [8]byte // MMC3's eight bank registers

	// MMC1's serial port
	shift, shiftN byte

	// MMC3's scanline counter
	irqCounter, irqLatch byte
	irqReload, irqOn     bool
	IRQ                  bool

	// MMC2 and MMC4's tile latches (0xFD or 0xFE)
	latch [2]byte

	// nametable pages chosen one by one (TxSROM), when mirror is MirrorMapped
	ntMap [4]byte

	// FME-7's CPU-cycle counter and its $6000 window
	fmeCount  uint16
	fmeIRQ    bool // counting raises the IRQ
	fmeOn     bool // counting
	wramIsROM bool
	wramBank  int
}

// MirrorMapped: each quarter of the nametables picks its page (ntMap).
const MirrorMapped = 5

// Mappers this board knows (iNES numbers).
var Supported = map[int]string{
	0: "NROM", 1: "MMC1", 2: "UxROM", 3: "CNROM", 4: "MMC3", 7: "AxROM",
	9: "MMC2", 10: "MMC4", 11: "Color Dreams", 34: "BNROM", 66: "GxROM", 71: "Camerica",
	33: "Taito TC0190", 69: "Sunsoft FME-7", 75: "VRC1", 79: "NINA-003/006", 87: "Jaleco J87",
	113: "NINA-006 (HES)", 118: "TxSROM", 152: "Bandai 152", 184: "Sunsoft-1", 232: "Camerica Quattro",
}

func newBoard(c *Cart) *Board {
	b := &Board{PRG: c.PRG, CHR: c.CHR, CHRRAM: c.CHRRAM, Kept: c.Battery, Number: c.Mapper, mirror: c.Mirror, fixed: c.Mirror}
	if c.Trainer != nil {
		copy(b.WRAM[0x1000:], c.Trainer)
	}
	b.reset()
	return b
}

func (b *Board) prgBanks8() int { return len(b.PRG) / 0x2000 }
func (b *Board) chrBanks1() int { return len(b.CHR) / 0x400 }

// setPRG8 maps 8 KB bank n (negative: from the end) into window w.
func (b *Board) setPRG8(w, n int) {
	c := b.prgBanks8()
	if n < 0 {
		n += c
	}
	b.prgMap[w] = (n % c) * 0x2000
}

func (b *Board) setPRG16(w, n int) { b.setPRG8(w, n*2); b.setPRG8(w+1, n*2+1) }
func (b *Board) setPRG32(n int)    { b.setPRG16(0, n*2); b.setPRG16(2, n*2+1) }

// setCHR1 maps 1 KB bank n into window w.
func (b *Board) setCHR1(w, n int) {
	c := b.chrBanks1()
	if c == 0 {
		return
	}
	b.chrMap[w] = ((n%c + c) % c) * 0x400
}

func (b *Board) setCHR(w, size, n int) { // size in KB
	for i := 0; i < size; i++ {
		b.setCHR1(w+i, n*size+i)
	}
}

func (b *Board) reset() {
	for i := range b.chrMap {
		b.setCHR1(i, i)
	}
	b.setPRG16(0, 0)
	b.setPRG16(2, -1)
	b.setPRG8(2, -2)
	b.setPRG8(3, -1)
	switch b.Number {
	case 0:
		if len(b.PRG) <= 0x4000 {
			b.setPRG16(2, 0)
		}
	case 1:
		b.reg = [8]byte{0x0C}
		b.mmc1Update()
	case 4:
		b.mmc3R = [8]byte{0, 2, 4, 5, 6, 7, 0, 1}
		b.mmc3Update(0)
	case 7, 11, 34, 66:
		b.setPRG32(0)
		if b.Number == 7 {
			b.mirror = MirrorSingleA
		}
	case 9:
		b.setPRG8(0, 0)
		b.setPRG8(1, -3)
		b.setPRG8(2, -2)
		b.setPRG8(3, -1)
		b.latch = [2]byte{0xFE, 0xFE}
	case 10:
		b.latch = [2]byte{0xFE, 0xFE}
	case 79, 113:
		b.setPRG32(0)
	case 118:
		b.mmc3R = [8]byte{0, 2, 4, 5, 6, 7, 0, 1}
		b.mmc3Update(0)
	case 232:
		b.setPRG16(0, 0)
		b.setPRG16(2, 3)
	}
}

// Battery reports whether the cartridge keeps its work RAM.
func (b *Board) Battery() bool { return b.Kept }

// Mirroring is the nametable arrangement now.
func (b *Board) Mirroring() int { return b.mirror }

// readPRG reads $6000-$FFFF.
func (b *Board) readPRG(a uint16) byte {
	if a < 0x8000 {
		if b.wramIsROM {
			return b.PRG[b.wramBank+int(a&0x1FFF)]
		}
		return b.WRAM[a&0x1FFF]
	}
	w := int(a>>13) & 3
	return b.PRG[b.prgMap[w]+int(a&0x1FFF)]
}

func (b *Board) writePRG(a uint16, v byte) {
	if a < 0x8000 {
		switch b.Number {
		case 87:
			b.setCHR(0, 8, int(v&1)<<1|int(v>>1&1))
			return
		case 184:
			b.setCHR(0, 4, int(v&7))
			b.setCHR(4, 4, int(v>>4&7))
			return
		}
		if !b.wramIsROM {
			b.WRAM[a&0x1FFF] = v
		}
		return
	}
	switch b.Number {
	case 1:
		b.mmc1Write(a, v)
	case 2:
		b.setPRG16(0, int(v))
	case 3:
		b.setCHR(0, 8, int(v))
	case 4, 118:
		b.mmc3Write(a, v)
	case 7:
		b.setPRG32(int(v & 7))
		b.mirror = MirrorSingleA
		if v&0x10 != 0 {
			b.mirror = MirrorSingleB
		}
	case 9, 10:
		b.mmc2Write(a, v)
	case 11:
		b.setPRG32(int(v & 3))
		b.setCHR(0, 8, int(v>>4))
	case 34:
		b.setPRG32(int(v))
	case 66:
		b.setPRG32(int(v >> 4 & 3))
		b.setCHR(0, 8, int(v&3))
	case 33:
		b.taitoWrite(a, v)
	case 69:
		b.fmeWrite(a, v)
	case 75:
		b.vrc1Write(a, v)
	case 152:
		b.setPRG16(0, int(v>>4&7))
		b.setCHR(0, 8, int(v&15))
		b.mirror = MirrorSingleA
		if v&0x80 != 0 {
			b.mirror = MirrorSingleB
		}
	case 232:
		if a < 0xC000 {
			b.reg[0] = v >> 3 & 3
		} else {
			b.reg[1] = v & 3
		}
		b.setPRG16(0, int(b.reg[0])*4+int(b.reg[1]))
		b.setPRG16(2, int(b.reg[0])*4+3)
	case 71:
		if a >= 0xC000 {
			b.setPRG16(0, int(v))
		} else if a < 0xA000 && a >= 0x9000 { // Fire Hawk's one-screen select
			b.mirror = MirrorSingleA
			if v&0x10 != 0 {
				b.mirror = MirrorSingleB
			}
		}
	}
}

// readCHR reads the pattern tables ($0000-$1FFF).
func (b *Board) readCHR(a uint16) byte {
	v := b.CHR[b.chrMap[a>>10&7]+int(a&0x3FF)]
	if b.Number == 9 || b.Number == 10 {
		b.mmc2Latch(a)
	}
	return v
}

func (b *Board) writeCHR(a uint16, v byte) {
	if b.CHRRAM {
		b.CHR[b.chrMap[a>>10&7]+int(a&0x3FF)] = v
	}
}

// --- MMC1 ---

func (b *Board) mmc1Write(a uint16, v byte) {
	if v&0x80 != 0 {
		b.shift, b.shiftN = 0, 0
		b.reg[0] |= 0x0C
		b.mmc1Update()
		return
	}
	b.shift |= (v & 1) << b.shiftN
	b.shiftN++
	if b.shiftN < 5 {
		return
	}
	b.reg[a>>13&3] = b.shift
	b.shift, b.shiftN = 0, 0
	b.mmc1Update()
}

func (b *Board) mmc1Update() {
	ctl := b.reg[0]
	b.mirror = [4]int{MirrorSingleA, MirrorSingleB, MirrorVertical, MirrorHorizontal}[ctl&3]
	if ctl&0x10 != 0 {
		b.setCHR(0, 4, int(b.reg[1]))
		b.setCHR(4, 4, int(b.reg[2]))
	} else {
		b.setCHR(0, 8, int(b.reg[1]>>1))
	}
	hi := 0
	if len(b.PRG) > 256<<10 { // SUROM: the CHR register picks the 256 KB half
		hi = int(b.reg[1]&0x10) << 0
	}
	bank := int(b.reg[3]&0x0F) | hi
	switch ctl >> 2 & 3 {
	case 0, 1:
		b.setPRG16(0, bank&^1)
		b.setPRG16(2, bank|1)
	case 2:
		b.setPRG16(0, hi)
		b.setPRG16(2, bank)
	case 3:
		b.setPRG16(0, bank)
		b.setPRG16(2, hi|0x0F)
	}
}

// --- MMC3 ---

func (b *Board) mmc3Write(a uint16, v byte) {
	even := a&1 == 0
	switch {
	case a < 0xA000 && even:
		b.reg[0] = v // bank select (kept apart from the bank registers)
		b.mmc3Update(-1)
	case a < 0xA000:
		b.mmc3Bank(b.reg[0]&7, v)
	case a < 0xC000 && even:
		if b.fixed != MirrorFour {
			b.mirror = MirrorVertical
			if v&1 != 0 {
				b.mirror = MirrorHorizontal
			}
		}
	case a < 0xC000:
		// PRG RAM protect: ignored
	case a < 0xE000 && even:
		b.irqLatch = v
	case a < 0xE000:
		b.irqCounter, b.irqReload = 0, true
	case even:
		b.irqOn, b.IRQ = false, false
	default:
		b.irqOn = true
	}
}

// the eight bank registers, kept in mmc3R
func (b *Board) mmc3Bank(r, v byte) {
	b.mmc3R[r] = v
	b.mmc3Update(-1)
}

func (b *Board) mmc3Update(_ int) {
	sel := b.reg[0]
	r := b.mmc3R
	inv := 0
	if sel&0x80 != 0 {
		inv = 4
	}
	b.setCHR1(0^inv, int(r[0]&^1))
	b.setCHR1(1^inv, int(r[0]|1))
	b.setCHR1(2^inv, int(r[1]&^1))
	b.setCHR1(3^inv, int(r[1]|1))
	b.setCHR1(4^inv, int(r[2]))
	b.setCHR1(5^inv, int(r[3]))
	b.setCHR1(6^inv, int(r[4]))
	b.setCHR1(7^inv, int(r[5]))
	if sel&0x40 != 0 {
		b.setPRG8(0, -2)
		b.setPRG8(2, int(r[6]))
	} else {
		b.setPRG8(0, int(r[6]))
		b.setPRG8(2, -2)
	}
	b.setPRG8(1, int(r[7]))
	b.setPRG8(3, -1)
	if b.Number == 118 { // the CHR banks' bit 7 picks each nametable page
		b.mirror = MirrorMapped
		if sel&0x80 == 0 {
			b.ntMap = [4]byte{r[0] >> 7, r[0] >> 7, r[1] >> 7, r[1] >> 7}
		} else {
			b.ntMap = [4]byte{r[2] >> 7, r[3] >> 7, r[4] >> 7, r[5] >> 7}
		}
	}
}

// Scanline clocks MMC3's counter (the PPU calls it once a rendered line,
// when the sprite fetches raise address line 12).
func (b *Board) Scanline() {
	if b.Number != 4 {
		return
	}
	if b.irqCounter == 0 || b.irqReload {
		b.irqCounter, b.irqReload = b.irqLatch, false
	} else {
		b.irqCounter--
	}
	if b.irqCounter == 0 && b.irqOn {
		b.IRQ = true
	}
}

// --- MMC2 / MMC4 ---

func (b *Board) mmc2Write(a uint16, v byte) {
	switch a & 0xF000 {
	case 0xA000:
		if b.Number == 9 {
			b.setPRG8(0, int(v&0x0F))
		} else {
			b.setPRG16(0, int(v&0x0F))
		}
	case 0xB000, 0xC000, 0xD000, 0xE000:
		b.reg[(a>>12)-0xB] = v & 0x1F
		b.mmc2Update()
	case 0xF000:
		b.mirror = MirrorVertical
		if v&1 != 0 {
			b.mirror = MirrorHorizontal
		}
	}
}

func (b *Board) mmc2Update() {
	lo, hi := b.reg[0], b.reg[2]
	if b.latch[0] == 0xFE {
		lo = b.reg[1]
	}
	if b.latch[1] == 0xFE {
		hi = b.reg[3]
	}
	b.setCHR(0, 4, int(lo))
	b.setCHR(4, 4, int(hi))
}

func (b *Board) mmc2Latch(a uint16) {
	t := a & 0x1FF8
	switch {
	case a&0x1FFF == 0x0FD8 || (b.Number == 10 && t == 0x0FD8):
		b.latch[0] = 0xFD
	case a&0x1FFF == 0x0FE8 || (b.Number == 10 && t == 0x0FE8):
		b.latch[0] = 0xFE
	case t == 0x1FD8:
		b.latch[1] = 0xFD
	case t == 0x1FE8:
		b.latch[1] = 0xFE
	default:
		return
	}
	b.mmc2Update()
}

// writeLow takes writes to $4020-$5FFF (the NINA boards' register).
func (b *Board) writeLow(a uint16, v byte) {
	if a&0xE100 != 0x4100 {
		return
	}
	switch b.Number {
	case 79:
		b.setPRG32(int(v >> 3 & 1))
		b.setCHR(0, 8, int(v&7))
	case 113:
		b.setPRG32(int(v >> 3 & 7))
		b.setCHR(0, 8, int(v&7)|int(v>>3&8))
		b.mirror = MirrorHorizontal
		if v&0x80 != 0 {
			b.mirror = MirrorVertical
		}
	}
}

// --- Taito TC0190 (33) ---

func (b *Board) taitoWrite(a uint16, v byte) {
	switch a & 0xA003 {
	case 0x8000:
		b.setPRG8(0, int(v&0x3F))
		b.mirror = MirrorVertical
		if v&0x40 != 0 {
			b.mirror = MirrorHorizontal
		}
	case 0x8001:
		b.setPRG8(1, int(v&0x3F))
	case 0x8002:
		b.setCHR(0, 2, int(v))
	case 0x8003:
		b.setCHR(2, 2, int(v))
	case 0xA000, 0xA001, 0xA002, 0xA003:
		b.setCHR1(4+int(a&3), int(v))
	}
}

// --- Konami VRC1 (75) ---

func (b *Board) vrc1Write(a uint16, v byte) {
	switch a & 0xF000 {
	case 0x8000:
		b.setPRG8(0, int(v&0x0F))
	case 0x9000:
		b.mirror = MirrorVertical
		if v&1 != 0 {
			b.mirror = MirrorHorizontal
		}
		b.reg[0] = b.reg[0]&0x0F | (v>>1&1)<<4
		b.reg[1] = b.reg[1]&0x0F | (v>>2&1)<<4
		b.setCHR(0, 4, int(b.reg[0]))
		b.setCHR(4, 4, int(b.reg[1]))
	case 0xA000:
		b.setPRG8(1, int(v&0x0F))
	case 0xC000:
		b.setPRG8(2, int(v&0x0F))
	case 0xE000:
		b.reg[0] = b.reg[0]&0x10 | v&0x0F
		b.setCHR(0, 4, int(b.reg[0]))
	case 0xF000:
		b.reg[1] = b.reg[1]&0x10 | v&0x0F
		b.setCHR(4, 4, int(b.reg[1]))
	}
}

// --- Sunsoft FME-7 (69) ---

func (b *Board) fmeWrite(a uint16, v byte) {
	if a < 0xA000 {
		b.reg[0] = v & 0x0F
		return
	}
	if a >= 0xC000 {
		return // the sound chip (5B) of Gimmick! is not modelled
	}
	switch c := b.reg[0]; {
	case c < 8:
		b.setCHR1(int(c), int(v))
	case c == 8:
		b.wramIsROM = v&0x40 == 0
		b.wramBank = (int(v&0x3F) % b.prgBanks8()) * 0x2000
	case c < 0x0C:
		b.setPRG8(int(c-9), int(v&0x3F))
	case c == 0x0C:
		b.mirror = [4]int{MirrorVertical, MirrorHorizontal, MirrorSingleA, MirrorSingleB}[v&3]
	case c == 0x0D:
		b.fmeIRQ, b.fmeOn = v&1 != 0, v&0x80 != 0
		b.IRQ = false
	case c == 0x0E:
		b.fmeCount = b.fmeCount&0xFF00 | uint16(v)
	case c == 0x0F:
		b.fmeCount = b.fmeCount&0x00FF | uint16(v)<<8
	}
}

// Cycles runs the board's CPU-cycle counters (FME-7) for n cycles.
func (b *Board) Cycles(n int) {
	if b.Number != 69 || !b.fmeOn {
		return
	}
	if int(b.fmeCount) < n {
		if b.fmeIRQ {
			b.IRQ = true
		}
	}
	b.fmeCount -= uint16(n)
}

// ntPage gives the nametable page (0-3) a PPU address uses.
func (b *Board) ntPage(a uint16) int {
	n := int(a>>10) & 3
	switch b.mirror {
	case MirrorHorizontal:
		return n >> 1
	case MirrorVertical:
		return n & 1
	case MirrorSingleA:
		return 0
	case MirrorSingleB:
		return 1
	case MirrorMapped:
		return int(b.ntMap[n])
	}
	return n
}
