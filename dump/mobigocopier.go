package dump

import (
	"encoding/binary"
	"fmt"
)

// The MobiGo 2 cartridge copier: a small program of Hopper's own that runs
// on the console in place of one built-in game (the "G1" slot) and copies
// the cartridge into a file on the console's own storage, which Hopper then
// fetches over USB.
//
// Facts it relies on, learned from the MobiGo 2 homebrew SDK
// (github.com/MaxNiftyNine/MobiGo2StarterProject, MIT) and Hopper's own
// MobiGo 2 work:
//
//   - A G1 program is an MBA file of exactly 0x214000 bytes: a 0x1000-byte
//     header, then a body loaded at word 0x0C8800 (file offset 0x1000 =
//     word 0x0C8800). The firmware calls the entry at word 0x0E1A55 and
//     takes the return as the end of the game.
//   - Firmware services are far calls to fixed addresses: 0x75F46 starts the
//     application runtime (one far pointer to two scratch words), 0x75F48
//     runs one frame (a far pointer to three far function pointers: start,
//     frame, stop), 0x75F4A shuts it down; 0x75FA2 opens a file (far pointer
//     to the path packed two ASCII characters a word, mode: 2 write), 0x75FA4
//     closes it, 0x75FA8 writes (far pointer, 32-bit byte count, handle),
//     0x75FAA truncates, 0x75FAC seeks (handle, 32-bit offset). Arguments are
//     pushed last first, 32-bit values high word first (so the low word is
//     at the lower address); results come back in R1 (and R2).
//   - The cartridge is the console's fourth chip select. Its first word is at
//     0x20000 plus the sizes of chip selects 0-2 (each (reg>>8)+1 64K-word
//     pages, registers 0x7820-0x7822). The processor reaches it through the
//     window at 0x200000-0x3FFFFF, 2M words at a time, chosen by bits 0-5 of
//     register 0x7810.
//   - Title RAM 0x5000-0x67FF belongs to the running game. The watchdog is
//     kept alive by writing 0xA005 to 0x780B.
//
// The copier copies 8M words (16 MB, the largest MobiGo cartridge) in 4096-
// word pieces: each piece is read with interrupts off (the window is moved
// away from where the system expects it), then written to the file with the
// firmware's own file functions. The file, A:\CARTDUMP.BIN, is made by
// Hopper beforehand (the firmware's file functions are proven on existing
// files); a copy that stopped early is shorter than 16 MB.

const (
	mgcBody     = 0x0C8800 // word address of file offset 0x1000
	mgcEntry    = 0x0E1A55
	mgcCompat   = 0x0F3E5C
	mgcFileSize = 0x214000
	mgcBuf      = 0x5000 // 4096-word piece
	mgcVars     = 0x6000
)

// RAM variables
const (
	vPath    = mgcVars + 0x00 // 16 words: "A:\CARTDUMP.BIN"
	vDesc    = mgcVars + 0x20 // 6 words: start, frame, stop (far)
	vScratch = mgcVars + 0x28 // 2 words
	vHandle  = mgcVars + 0x2A
	vChunk   = mgcVars + 0x2B
	vCSHi    = mgcVars + 0x2C
	vFR      = mgcVars + 0x2D
	v7810    = mgcVars + 0x2E
	vStatus  = mgcVars + 0x2F
	vDS      = mgcVars + 0x30
)

// registers
const (
	rSP = iota
	rR1
	rR2
	rR3
	rR4
	rBP
	rSR
	rPC
)

type mgasm struct {
	w      []uint16
	labels map[string]int
	fix    []struct {
		at   int
		name string
		cond int
	}
	farFix []struct {
		at   int
		name string
	}
	fixDesc bool
	descAt  int
}

func (a *mgasm) emit(ws ...uint16) { a.w = append(a.w, ws...) }
func (a *mgasm) label(name string) { a.labels[name] = len(a.w) }
func (a *mgasm) addr(name string) uint32 {
	return uint32(mgcEntry + a.labels[name])
}

// instructions
func (a *mgasm) li(rd int, v uint16) { a.emit(0x9000|uint16(rd)<<9|0x108|uint16(rd), v) }
func (a *mgasm) ld(rd int, addr uint16) {
	a.emit(0x9000|uint16(rd)<<9|0x110|uint16(rd), addr)
}
func (a *mgasm) st(rd int, addr uint16) {
	a.emit(0xD000|uint16(rd)<<9|0x118|uint16(rd), addr)
}
func (a *mgasm) mov(rd, rs int) { a.emit(0x9000 | uint16(rd)<<9 | 0x100 | uint16(rs)) }
func (a *mgasm) addi(rd int, v uint16) {
	a.emit(0x0000|uint16(rd)<<9|0x108|uint16(rd), v)
}
func (a *mgasm) andi(rd int, v uint16) {
	a.emit(0xB000|uint16(rd)<<9|0x108|uint16(rd), v)
}
func (a *mgasm) ori(rd int, v uint16) {
	a.emit(0xA000|uint16(rd)<<9|0x108|uint16(rd), v)
}
func (a *mgasm) cmpi(rd int, v uint16) {
	a.emit(0x4000|uint16(rd)<<9|0x108|uint16(rd), v)
}
func (a *mgasm) add(rd, rs int) { a.emit(0x0000 | uint16(rd)<<9 | 0x100 | uint16(rs)) }
func (a *mgasm) or(rd, rs int)  { a.emit(0xA000 | uint16(rd)<<9 | 0x100 | uint16(rs)) }

// lsr4/lsl4: rd = rd >> 4 / << 4
func (a *mgasm) lsr4(rd int) { a.emit(0x9000 | uint16(rd)<<9 | 0x140 | 7<<3 | uint16(rd)) }
func (a *mgasm) lsl4(rd int) { a.emit(0x9000 | uint16(rd)<<9 | 0x140 | 3<<3 | uint16(rd)) }
func (a *mgasm) lsr1(rd int) { a.emit(0x9000 | uint16(rd)<<9 | 0x140 | 4<<3 | uint16(rd)) }

// rd = D:[rs++] and [rs++] = rd
func (a *mgasm) ldDInc(rd, rs int) { a.emit(0x9000 | uint16(rd)<<9 | 0x0F0 | uint16(rs)) }
func (a *mgasm) stInc(rd, rs int)  { a.emit(0xD000 | uint16(rd)<<9 | 0x0D0 | uint16(rs)) }

func (a *mgasm) push(r int) { a.emit(0xD000 | uint16(r)<<9 | 0x088) }
func (a *mgasm) pop(r int)  { a.emit(0x9000 | uint16(r-1)<<9 | 0x088) }
func (a *mgasm) addSP(n uint16) {
	a.emit(0x0040 | n) // SP += n
}
func (a *mgasm) call(t uint32) { a.emit(0xF040|uint16(t>>16&0x3f), uint16(t)) }
func (a *mgasm) retf()         { a.emit(0x9A90) }
func (a *mgasm) intOff()       { a.emit(0xF140) }
func (a *mgasm) getFR(rd int)  { a.emit(0xF030 | uint16(rd)) }
func (a *mgasm) setFR(rs int)  { a.emit(0xF038 | uint16(rs)) }
func (a *mgasm) getDS(rd int)  { a.emit(0xF020 | uint16(rd)) }
func (a *mgasm) setDS(rs int)  { a.emit(0xF028 | uint16(rs)) }

// conditional short jumps (cond: 4 jne, 5 je, 14 jmp)
func (a *mgasm) j(cond int, name string) {
	a.fix = append(a.fix, struct {
		at   int
		name string
		cond int
	}{len(a.w), name, cond})
	a.emit(0)
}

// far goto
func (a *mgasm) gotoFar(name string) {
	a.farFix = append(a.farFix, struct {
		at   int
		name string
	}{len(a.w), name})
	a.emit(0, 0)
}

func (a *mgasm) link() error {
	for _, f := range a.fix {
		t, ok := a.labels[f.name]
		if !ok {
			return fmt.Errorf("no label %s", f.name)
		}
		d := t - (f.at + 1)
		switch {
		case d >= 0 && d < 64:
			a.w[f.at] = uint16(f.cond)<<12 | 7<<9 | uint16(d)
		case d < 0 && -d < 64:
			a.w[f.at] = uint16(f.cond)<<12 | 7<<9 | 1<<6 | uint16(-d)
		default:
			return fmt.Errorf("jump to %s too far (%d)", f.name, d)
		}
	}
	for _, f := range a.farFix {
		t := a.addr(f.name)
		a.w[f.at], a.w[f.at+1] = 0xFE80|uint16(t>>16&0x3f), uint16(t)
	}
	return nil
}

// packPath stores a path two characters a word (first in the low byte).
func (a *mgasm) packPath(at uint16, s string) {
	b := []byte(s)
	for i := 0; i < 16; i++ {
		var v uint16
		if 2*i < len(b) {
			v = uint16(b[2*i])
		}
		if 2*i+1 < len(b) {
			v |= uint16(b[2*i+1]) << 8
		}
		a.li(rR1, v)
		a.st(rR1, at+uint16(i))
	}
}

// pushFar pushes a far pointer to a RAM word address.
func (a *mgasm) pushFar(addr uint16) {
	a.li(rR1, 0)
	a.push(rR1)
	a.li(rR1, addr)
	a.push(rR1)
}

func (a *mgasm) pushImm(v uint16) {
	a.li(rR1, v)
	a.push(rR1)
}

func (a *mgasm) pushVar(addr uint16) {
	a.ld(rR1, addr)
	a.push(rR1)
}

const (
	svcSetup    = 0x075F46
	svcStep     = 0x075F48
	svcFinalize = 0x075F4A
	svcOpen     = 0x075FA2
	svcClose    = 0x075FA4
	svcWrite    = 0x075FA8
	svcTruncate = 0x075FAA
	svcSeek     = 0x075FAC
)

// mobiGoCopierCode assembles the copier, to be placed at the entry.
func mobiGoCopierCode() ([]uint16, error) {
	a := &mgasm{labels: map[string]int{}}
	// ---- entry: runtime setup, one step with our callbacks, finalize ----
	a.label("entry")
	a.push(rBP)
	a.packPath(vPath, `A:\CARTDUMP.BIN`)
	a.li(rR1, 0)
	a.st(rR1, vScratch)
	a.st(rR1, vScratch+1)
	a.li(rR1, 0xE0E0) // not run yet
	a.st(rR1, vStatus)
	// the callback descriptor: start, frame, stop (null)
	a.fixDesc = true
	a.descAt = len(a.w)
	for i := 0; i < 6; i++ {
		a.li(rR1, 0)
		a.st(rR1, vDesc+uint16(i))
	}
	a.pushFar(vScratch)
	a.call(svcSetup)
	a.addSP(2)
	a.cmpi(rR1, 0)
	a.j(5, "exit") // setup failed
	a.label("steploop")
	a.pushFar(vDesc)
	a.call(svcStep)
	a.addSP(2)
	a.cmpi(rR1, 0)
	a.j(4, "steploop")
	a.call(svcFinalize)
	a.label("exit")
	a.li(rR1, 0)
	a.pop(rBP)
	a.retf()

	// ---- frame(now): end the game ----
	a.label("frame")
	a.li(rR1, 0)
	a.li(rR2, 0)
	a.retf()

	// ---- start(): the copy ----
	a.label("start")
	a.push(rBP)
	// open A:\CARTDUMP.BIN for writing
	a.pushImm(2)
	a.pushFar(vPath)
	a.call(svcOpen)
	a.addSP(3)
	a.st(rR1, vHandle)
	a.cmpi(rR1, 0x8000) // negative: no file
	a.j(0, "opened")    // jb: below 0x8000
	a.li(rR1, 0xE001)
	a.st(rR1, vStatus)
	a.gotoFar("ret")
	a.label("opened")
	// seek 0, truncate
	a.pushImm(0)
	a.pushImm(0)
	a.pushVar(vHandle)
	a.call(svcSeek)
	a.addSP(3)
	a.pushVar(vHandle)
	a.call(svcTruncate)
	a.addSP(1)
	// first word of the cartridge: 0x20000 + chip selects 0-2
	a.li(rR2, 2)
	for i := uint16(0); i < 3; i++ {
		a.ld(rR1, 0x7820+i)
		a.lsr4(rR1)
		a.lsr4(rR1)
		a.andi(rR1, 0xff)
		a.addi(rR1, 1)
		a.add(rR2, rR1)
	}
	a.st(rR2, vCSHi)
	a.li(rR1, 0)
	a.st(rR1, vChunk)

	a.label("piece")
	// physical high word = csHi + chunk>>4; low word = (chunk&15)<<12
	a.ld(rR2, vChunk)
	a.lsr4(rR2)
	a.ld(rR1, vCSHi)
	a.add(rR2, rR1) // R2 = physical high word
	a.mov(rR4, rR2)
	a.andi(rR4, 0x1f)
	a.ori(rR4, 0x20) // R4 = window segment
	a.lsr4(rR2)
	a.lsr1(rR2) // R2 = bank (physical >> 21)
	a.ld(rR3, vChunk)
	a.andi(rR3, 15)
	a.lsl4(rR3)
	a.lsl4(rR3)
	a.lsl4(rR3) // R3 = low word
	// interrupts off, window moved, DS kept
	a.getFR(rR1)
	a.st(rR1, vFR)
	a.intOff()
	a.getDS(rR1)
	a.st(rR1, vDS)
	a.ld(rR1, 0x7810)
	a.st(rR1, v7810)
	a.andi(rR1, 0xffc0)
	a.or(rR1, rR2)
	a.st(rR1, 0x7810)
	a.setDS(rR4)
	a.mov(rR2, rR3)
	a.li(rR3, mgcBuf)
	a.li(rR4, 4096)
	a.label("copy")
	a.ldDInc(rR1, rR2)
	a.stInc(rR1, rR3)
	a.addi(rR4, 0xffff) // R4 -= 1
	a.j(4, "copy")
	a.ld(rR1, v7810)
	a.st(rR1, 0x7810)
	a.ld(rR1, vDS)
	a.setDS(rR1)
	a.ld(rR1, vFR)
	a.setFR(rR1)
	a.li(rR1, 0xA005)
	a.st(rR1, 0x780B)
	// write the piece: (buffer, 8192, handle)
	a.pushVar(vHandle)
	a.pushImm(0)
	a.pushImm(8192)
	a.pushFar(mgcBuf)
	a.call(svcWrite)
	a.addSP(5)
	a.cmpi(rR1, 8192)
	a.j(5, "wrote")
	a.li(rR1, 0xE002)
	a.st(rR1, vStatus)
	a.gotoFar("close")
	a.label("wrote")
	a.ld(rR1, vChunk)
	a.addi(rR1, 1)
	a.st(rR1, vChunk)
	a.cmpi(rR1, 2048)
	a.j(5, "allcopied")
	a.gotoFar("piece")
	a.label("allcopied")
	a.li(rR1, 0x4F4B) // "OK"
	a.st(rR1, vStatus)
	a.label("close")
	a.pushVar(vHandle)
	a.call(svcClose)
	a.addSP(1)
	a.label("ret")
	a.li(rR1, 1)
	a.li(rR2, 0)
	a.pop(rBP)
	a.retf()

	// fill in the descriptor now that the callbacks' addresses are known
	start, frame := a.addr("start"), a.addr("frame")
	vals := []uint16{uint16(start), uint16(start >> 16), uint16(frame), uint16(frame >> 16), 0, 0}
	for i, v := range vals {
		a.w[a.descAt+4*i+1] = v // the li's immediate
	}
	if err := a.link(); err != nil {
		return nil, err
	}
	return a.w, nil
}

// MobiGoCopierMBA builds the copier as a complete G1-slot MBA file. title
// is the name the menu file carries (the game it stands in for keeps its
// place in the menu).
func MobiGoCopierMBA() ([]byte, error) {
	code, err := mobiGoCopierCode()
	if err != nil {
		return nil, err
	}
	img := make([]byte, mgcFileSize)
	copy(img, "bM_gbMQa")
	for i, v := range []uint32{mgcFileSize / 2, 0x3BC0B, mgcCompat, mgcEntry, mgcBody, 0xFFFF, 0xFFFF, 0x00280642, 0x6E0} {
		binary.LittleEndian.PutUint32(img[8+4*i:], v)
	}
	copy(img[0x80:], "MGB_G1") // the slot's role name, which the firmware expects
	// palette and the 64x104 menu picture (4 bits a pixel): plain blue
	pal := []uint16{0x8000, 0x0C6F, 0x7FFF}
	for i, c := range pal {
		binary.LittleEndian.PutUint16(img[0xA0+2*i:], c)
	}
	for i := 0xC0; i < 0xDC0; i++ {
		img[i] = 0x11
	}
	// the launcher footer the G1 profile carries
	foot := [][2]uint32{
		{0xDC0, 0x000C8000}, {0xDC4, 0x003FD000}, {0xDC8, 0x00075C00}, {0xDCC, 0x00075FE0},
		{0xDD0, 0x000006EC}, {0xDD4, 0x00000756}, {0xDD8, 0xFFFFFFFF}, {0xDDC, 0xFFFFFFFF},
		{0xDE0, 0xFFFFFFFF}, {0xDE4, 0x00FFFFFF}, {0xE6C, 0xFFFFFFC0},
	}
	for o := 0xE70; o <= 0xE9C; o += 4 {
		foot = append(foot, [2]uint32{uint32(o), 0xFFFFFFFF})
	}
	foot = append(foot, [2]uint32{0xEA0, 3})
	for _, f := range foot {
		binary.LittleEndian.PutUint32(img[f[0]:], f[1])
	}
	copy(img[0x1000:], mgCopierMark) // unused body space: how Hopper knows its copier
	off := func(word uint32) int { return int(word-(mgcBody-0x800)) * 2 }
	at := off(mgcEntry)
	if at+2*len(code) > off(mgcCompat) {
		return nil, fmt.Errorf("copier too large")
	}
	for i, w := range code {
		binary.LittleEndian.PutUint16(img[at+2*i:], w)
	}
	// the address-like field 0x10 points here: a far goto to the entry
	binary.LittleEndian.PutUint16(img[off(mgcCompat):], 0xFE80|uint16(mgcEntry>>16&0x3f))
	binary.LittleEndian.PutUint16(img[off(mgcCompat)+2:], uint16(mgcEntry&0xffff))
	binary.LittleEndian.PutUint16(img[0x3C:], crc16CCITT(img[:0x3C]))
	return img, nil
}

func crc16CCITT(b []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, v := range b {
		crc ^= uint16(v) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}
