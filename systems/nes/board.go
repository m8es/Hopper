package nes

// Board is the cartridge's hardware: its ROMs, work RAM and mapper. All
// mappers share one set of fields, so a save state is a plain walk of the
// struct: the program is seen through four 8 KB windows ($8000, $A000,
// $C000, $E000) and the characters through eight 1 KB ones.
type Board struct {
	PRG    []byte `state:"-"`
	CHR    []byte // ROM (kept out of states unless it is RAM, see state.go)
	CHRRAM bool
	WRAM   []byte // work RAM, seen through the window at $6000-$7FFF
	wram   int    // the 8 KB of it seen there
	at     uint64 // CPU cycle of the write under way
	last   uint64 // MMC1: cycle of the last write to its port
	Kept   bool   // a battery keeps WRAM
	Number int

	prgMap [4]int // offsets into PRG
	chrMap [8]int // offsets into CHR
	mirror int
	fixed  int // the mirroring from the file, for mappers that do not set it

	reg    [8]byte // the mapper's registers (meaning by mapper)
	mmc3R  [8]byte // MMC3's eight bank registers
	ramboR [8]byte // RAMBO-1's extra ones (R8, R9 and RF in 0, 1 and 7)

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

	// MMC5
	m5       [0x40]byte   // $5100-$513F as written ($513E: the IRQ's line, $513F: IRQ enable)
	exram    [0x400]byte  // $5C00-$5FFF
	exram2   [0x2000]byte // TQROM's character RAM
	chrMapB  [8]int       // the background's CHR banks with 8x16 sprites
	prgIsRAM [4]bool      // windows showing work RAM
	ramMap   [4]int       // and where in it
	m5Line   byte         // scanline counter
	m5In     bool         // in frame
	m5Mul    [2]byte
	BigSpr   bool `state:"-"` // the PPU's 8x16 sprites (set by the PPU)
	SprFetch bool `state:"-"` // the PPU is fetching sprites (set by the PPU)
}

// MirrorMapped: each quarter of the nametables picks its page (ntMap).
const MirrorMapped = 5

// Mappers this board knows (iNES numbers).
var Supported = map[int]string{
	0: "NROM", 1: "MMC1", 2: "UxROM", 3: "CNROM", 4: "MMC3", 7: "AxROM",
	9: "MMC2", 10: "MMC4", 11: "Color Dreams", 34: "BNROM", 66: "GxROM", 71: "Camerica",
	33: "Taito TC0190", 69: "Sunsoft FME-7", 75: "VRC1", 79: "NINA-003/006", 87: "Jaleco J87",
	5: "MMC5", 64: "Tengen RAMBO-1", 113: "NINA-006 (HES)", 118: "TxSROM", 119: "TQROM", 13: "CPROM", 47: "NES-QJ", 68: "Sunsoft-4", 206: "Namco 118", 152: "Bandai 152", 184: "Sunsoft-1", 232: "Camerica Quattro",
}

func newBoard(c *Cart) *Board {
	b := &Board{PRG: c.PRG, CHR: c.CHR, CHRRAM: c.CHRRAM, Kept: c.Battery, Number: c.Mapper, mirror: c.Mirror, fixed: c.Mirror, WRAM: make([]byte, workRAM(c))}
	if c.Trainer != nil {
		copy(b.WRAM[0x1000:], c.Trainer)
	}
	if c.Mapper == 13 {
		b.CHR = make([]byte, 0x4000)
	}
	b.reset()
	return b
}

// workRAM is how much work RAM a cartridge gets. The files don't say, so it
// is the most its board can have.
func workRAM(c *Cart) int {
	switch {
	case c.Mapper == 1 && c.CHRRAM:
		return 32 << 10
	case c.Mapper == 5:
		return 64 << 10
	}
	return 8 << 10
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
	case 5:
		b.m5[0x00] = 3
		b.m5[0x17] = 0xFF
		b.mmc5PRG()
	case 47, 119, 206:
		b.mmc3R = [8]byte{0, 2, 4, 5, 6, 7, 0, 1}
		b.mmc3Update(0)
	case 118:
		b.mmc3R = [8]byte{0, 2, 4, 5, 6, 7, 0, 1}
		b.mmc3Update(0)
	case 64:
		b.mmc3R = [8]byte{0, 2, 4, 5, 6, 7, 0, 1}
		b.ramboUpdate()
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
	if a >= 0x8000 && b.prgIsRAM[a>>13&3] {
		return b.WRAM[b.ramMap[a>>13&3]+int(a&0x1FFF)]
	}
	if a < 0x8000 {
		if b.wramIsROM {
			return b.PRG[b.wramBank+int(a&0x1FFF)]
		}
		return b.WRAM[b.wram+int(a&0x1FFF)]
	}
	w := int(a>>13) & 3
	return b.PRG[b.prgMap[w]+int(a&0x1FFF)]
}

func (b *Board) writePRG(a uint16, v byte) {
	if a < 0x8000 {
		switch b.Number {
		case 47: // two games, a half of the chips each
			b.reg[7] = v & 1
			b.mmc3Update(-1)
			return
		case 87:
			b.setCHR(0, 8, int(v&1)<<1|int(v>>1&1))
			return
		case 184:
			b.setCHR(0, 4, int(v&7))
			b.setCHR(4, 4, int(v>>4&7))
			return
		}
		if !b.wramIsROM {
			b.WRAM[b.wram+int(a&0x1FFF)] = v
		}
		return
	}
	if b.prgIsRAM[a>>13&3] {
		b.WRAM[b.ramMap[a>>13&3]+int(a&0x1FFF)] = v
		return
	}
	switch b.Number {
	case 1:
		b.mmc1Write(a, v)
	case 2:
		b.setPRG16(0, int(v))
	case 3:
		// The ROM answers on the same bus as the write, and a low bit wins
		// (Cybernoid counts on it).
		b.setCHR(0, 8, int(v&b.PRG[b.prgMap[a>>13&3]+int(a&0x1FFF)]))
	case 206: // MMC3's bank registers and nothing else
		if a < 0xA000 {
			b.mmc3Write(a, v&0x3F)
		}
	case 13: // 16 KB of character RAM, the upper window's bank chosen
		b.setCHR(4, 4, int(v&3))
	case 68:
		b.sunsoft4Write(a, v)
	case 4, 47, 118, 119:
		b.mmc3Write(a, v)
	case 64:
		b.ramboWrite(a, v)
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
	if b.Number == 5 && b.BigSpr && !b.SprFetch {
		return b.CHR[b.chrMapB[a>>10&7]+int(a&0x3FF)]
	}
	if b.Number == 119 {
		if n := b.tqBank(a); n&0x40 != 0 {
			return b.exram2[int(n&7)<<10|int(a&0x3FF)]
		}
	}
	v := b.CHR[b.chrMap[a>>10&7]+int(a&0x3FF)]
	if b.Number == 9 || b.Number == 10 {
		b.mmc2Latch(a)
	}
	return v
}

func (b *Board) writeCHR(a uint16, v byte) {
	if b.Number == 119 {
		if n := b.tqBank(a); n&0x40 != 0 {
			b.exram2[int(n&7)<<10|int(a&0x3FF)] = v
		}
		return
	}
	if b.CHRRAM {
		b.CHR[b.chrMap[a>>10&7]+int(a&0x3FF)] = v
	}
}

// tqBank is the 1 KB bank TQROM shows at a: bit 6 picks its RAM.
func (b *Board) tqBank(a uint16) byte {
	w := a >> 10 & 7
	if b.reg[0]&0x80 != 0 {
		w ^= 4
	}
	if w < 4 {
		return b.mmc3R[w>>1]&^1 | byte(w&1)
	}
	return b.mmc3R[w-2]
}

// --- MMC1 ---

func (b *Board) mmc1Write(a uint16, v byte) {
	// the port misses the second of two writes in a row, which is what an
	// INC or a DEC of it makes
	again := b.at == b.last && b.at != 0
	b.last = b.at
	if again {
		return
	}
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
		hi = int(b.reg[1] & 0x10)
	}
	if b.CHRRAM { // SOROM and SXROM: it picks the work RAM's bank too
		b.wram = int(b.reg[1]>>2&3) * 0x2000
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
	if b.Number == 47 {
		half := int(b.reg[7])
		for i := range b.prgMap {
			b.prgMap[i] = b.prgMap[i]&0x1FFFF | half<<17
		}
		for i := range b.chrMap {
			b.chrMap[i] = b.chrMap[i]&0x1FFFF | half<<17
		}
	}
	if b.Number == 118 { // the CHR banks' bit 7 picks each nametable page
		b.mirror = MirrorMapped
		if sel&0x80 == 0 {
			b.ntMap = [4]byte{r[0] >> 7, r[0] >> 7, r[1] >> 7, r[1] >> 7}
		} else {
			b.ntMap = [4]byte{r[2] >> 7, r[3] >> 7, r[4] >> 7, r[5] >> 7}
		}
	}
}

// countsLines reports whether the board counts the picture's lines.
func (b *Board) countsLines() bool {
	switch b.Number {
	case 4, 5, 47, 64, 118, 119:
		return true
	}
	return false
}

// Scanline clocks MMC3's counter (the PPU calls it once a rendered line,
// when the sprite fetches raise address line 12).
func (b *Board) Scanline() {
	if b.Number == 5 || !b.countsLines() {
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

// writeLow takes writes to $4020-$5FFF (the NINA boards' register,
// MMC5's registers and ExRAM).
func (b *Board) writeLow(a uint16, v byte) {
	if b.Number == 5 {
		b.mmc5Write(a, v)
		return
	}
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

// --- Sunsoft-4 (68) ---

func (b *Board) sunsoft4Write(a uint16, v byte) {
	switch r := a >> 12 & 7; r {
	case 0, 1, 2, 3:
		b.setCHR(int(r)*2, 2, int(v))
	case 4, 5:
		b.reg[r-4] = v | 0x80
	case 6:
		b.reg[2] = v
		b.mirror = [4]int{MirrorVertical, MirrorHorizontal, MirrorSingleA, MirrorSingleB}[v&3]
	case 7:
		b.setPRG16(0, int(v&15))
	}
}

// ntROM is a nametable byte that comes from character ROM (Sunsoft-4).
func (b *Board) ntROM(a uint16) (byte, bool) {
	if b.Number != 68 || b.reg[2]&0x10 == 0 {
		return 0, false
	}
	return b.CHR[(int(b.reg[b.ntPage(a)&1])<<10|int(a&0x3FF))%len(b.CHR)], true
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
	if b.Number != 69 || !b.fmeOn || n <= 0 {
		return
	}
	if int(b.fmeCount) < n {
		if b.fmeIRQ {
			b.IRQ = true
		}
	}
	b.fmeCount -= uint16(n)
}

// until is the number of cycles to the interrupt of a CPU-cycle counter.
func (b *Board) until() int {
	if b.Number != 69 || !b.fmeOn || !b.fmeIRQ {
		return never
	}
	return int(b.fmeCount) + 1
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

// --- MMC5 ---

// readLow reads $4020-$5FFF (MMC5's status, multiplier and ExRAM); ok is
// false where nothing answers.
func (b *Board) readLow(a uint16) (byte, bool) {
	if b.Number != 5 {
		return 0, false
	}
	switch {
	case a == 0x5204:
		v := byte(0)
		if b.IRQ {
			v |= 0x80
		}
		if b.m5In {
			v |= 0x40
		}
		b.IRQ = false
		return v, true
	case a == 0x5205:
		return byte(uint16(b.m5Mul[0]) * uint16(b.m5Mul[1])), true
	case a == 0x5206:
		return byte(uint16(b.m5Mul[0]) * uint16(b.m5Mul[1]) >> 8), true
	case a >= 0x5C00 && b.m5[0x04] >= 2:
		return b.exram[a&0x3FF], true
	}
	return 0, false
}

func (b *Board) mmc5Write(a uint16, v byte) {
	switch {
	case a >= 0x5C00:
		if b.m5[0x04] != 3 {
			b.exram[a&0x3FF] = v
		}
	case a == 0x5205 || a == 0x5206:
		b.m5Mul[a-0x5205] = v
	case a >= 0x5100 && a < 0x5140:
		b.m5[a-0x5100] = v
		switch r := a - 0x5100; {
		case r == 0x05:
			b.mirror = MirrorMapped
		case r == 0x13:
			b.wram = int(v&7) * 0x2000
		case r == 0x00 || (r >= 0x14 && r <= 0x17):
			b.mmc5PRG()
		case r == 0x01 || (r >= 0x20 && r <= 0x30):
			b.mmc5CHR(int(r))
		}
	case a == 0x5203:
		b.m5[0x3E] = v // the IRQ's line
	case a == 0x5204:
		b.m5[0x3F] = v & 0x80 // IRQ enable
	}
}

func (b *Board) mmc5PRG() {
	r := b.m5[0x14:0x18]
	set := func(w int, bank byte, size int) { // size in 8 KB windows
		for i := 0; i < size; i++ {
			b.prgIsRAM[w+i] = bank&0x80 == 0 && w+i < 3
			n := int(bank&0x7F)&^(size-1) + i
			b.ramMap[w+i] = n & 7 * 0x2000
			b.setPRG8(w+i, n)
		}
	}
	switch b.m5[0x00] & 3 {
	case 0:
		set(0, r[3]|0x80, 4)
	case 1:
		set(0, r[1], 2)
		set(2, r[3]|0x80, 2)
	case 2:
		set(0, r[1], 2)
		set(2, r[2], 1)
		set(3, r[3]|0x80, 1)
	case 3:
		set(0, r[0], 1)
		set(1, r[1], 1)
		set(2, r[2], 1)
		set(3, r[3]|0x80, 1)
	}
}

func (b *Board) mmc5CHR(reg int) {
	hi := int(b.m5[0x30]&3) << 8
	bank := func(i int) int { return int(b.m5[i]) | hi }
	mode := b.m5[0x01] & 3
	// sprites (and 8x8 backgrounds): $5120-$5127
	switch mode {
	case 0:
		b.setCHR(0, 8, bank(0x27))
	case 1:
		b.setCHR(0, 4, bank(0x23))
		b.setCHR(4, 4, bank(0x27))
	case 2:
		for i := 0; i < 4; i++ {
			b.setCHR(i*2, 2, bank(0x21+i*2))
		}
	case 3:
		for i := 0; i < 8; i++ {
			b.setCHR1(i, bank(0x20+i))
		}
	}
	// the background with 8x16 sprites: $5128-$512B, repeated over both halves
	keep := b.chrMap
	switch mode {
	case 0:
		b.setCHR(0, 8, bank(0x2B))
	case 1:
		b.setCHR(0, 4, bank(0x2B))
		b.setCHR(4, 4, bank(0x2B))
	case 2:
		b.setCHR(0, 2, bank(0x29))
		b.setCHR(2, 2, bank(0x2B))
		b.setCHR(4, 2, bank(0x29))
		b.setCHR(6, 2, bank(0x2B))
	case 3:
		for i := 0; i < 8; i++ {
			b.setCHR1(i, bank(0x28+i&3))
		}
	}
	b.chrMapB, b.chrMap = b.chrMap, keep
}

// mmc5Line is called at the start of each visible line while rendering.
func (b *Board) mmc5Line(y int) {
	if b.Number != 5 {
		return
	}
	if y == 0 {
		b.m5In, b.m5Line = true, 0
		b.IRQ = false
	} else {
		b.m5Line++
	}
	if b.m5Line == b.m5[0x3E] && b.m5[0x3E] != 0 {
		b.IRQ = true
	}
}

// mmc5Frame ends MMC5's frame (vblank, or rendering off).
func (b *Board) mmc5Frame() { b.m5In = false }

// IRQLine is the board's interrupt output.
func (b *Board) IRQLine() bool {
	if b.Number == 5 {
		return b.IRQ && b.m5[0x3F] != 0
	}
	return b.IRQ
}

// ntRead and ntWrite reach nametable addresses mapped by MMC5 to ExRAM or
// its fill mode; ok is false for the console's own nametable pages.
func (b *Board) ntRead(a uint16) (byte, int, bool) {
	q := int(a>>10) & 3
	sel := int(b.m5[0x05]>>(q*2)) & 3
	switch sel {
	case 0, 1:
		return 0, sel, false
	case 2:
		if b.m5[0x04] <= 1 {
			return b.exram[a&0x3FF], 0, true
		}
		return 0, 0, true
	}
	if a&0x3FF < 0x3C0 {
		return b.m5[0x06], 0, true
	}
	c := b.m5[0x07] & 3
	return c | c<<2 | c<<4 | c<<6, 0, true
}

// --- Tengen RAMBO-1 (64) ---

func (b *Board) ramboWrite(a uint16, v byte) {
	even := a&1 == 0
	switch {
	case a < 0xA000 && even:
		b.reg[0] = v
	case a < 0xA000:
		switch r := b.reg[0] & 0x0F; {
		case r < 8:
			b.mmc3R[r] = v
		case r == 8:
			b.ramboR[0] = v
		case r == 9:
			b.ramboR[1] = v
		case r == 0x0F:
			b.ramboR[7] = v
		}
	case a < 0xC000 && even:
		b.mirror = MirrorVertical
		if v&1 != 0 {
			b.mirror = MirrorHorizontal
		}
	case a < 0xC000:
	case a < 0xE000 && even:
		b.irqLatch = v
	case a < 0xE000:
		b.irqCounter, b.irqReload = 0, true
	case even:
		b.irqOn, b.IRQ = false, false
	default:
		b.irqOn = true
	}
	b.ramboUpdate()
}

func (b *Board) ramboUpdate() {
	sel := b.reg[0]
	r := b.mmc3R
	inv := 0
	if sel&0x80 != 0 {
		inv = 4
	}
	if sel&0x20 != 0 { // 1 KB banks throughout
		b.setCHR1(0^inv, int(r[0]))
		b.setCHR1(1^inv, int(b.ramboR[0]))
		b.setCHR1(2^inv, int(r[1]))
		b.setCHR1(3^inv, int(b.ramboR[1]))
	} else {
		b.setCHR1(0^inv, int(r[0]&^1))
		b.setCHR1(1^inv, int(r[0]|1))
		b.setCHR1(2^inv, int(r[1]&^1))
		b.setCHR1(3^inv, int(r[1]|1))
	}
	b.setCHR1(4^inv, int(r[2]))
	b.setCHR1(5^inv, int(r[3]))
	b.setCHR1(6^inv, int(r[4]))
	b.setCHR1(7^inv, int(r[5]))
	if sel&0x40 != 0 {
		b.setPRG8(0, int(b.ramboR[7]))
		b.setPRG8(1, int(r[6]))
		b.setPRG8(2, int(r[7]))
	} else {
		b.setPRG8(0, int(r[6]))
		b.setPRG8(1, int(r[7]))
		b.setPRG8(2, int(b.ramboR[7]))
	}
	b.setPRG8(3, -1)
}
