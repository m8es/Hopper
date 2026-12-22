package n64

import (
	"encoding/binary"
	"hash/crc32"
)

func crc32IEEE(b []byte) uint32 { return crc32.ChecksumIEEE(b) }

// --- AI: sound ---

func (m *Machine) aiRead(n uint32) uint32 {
	switch n {
	case 1: // LEN: what is left of the playing buffer
		if m.aiN == 0 {
			return 0
		}
		left := int(m.aiQ[0].len) - int(m.aiPos)*4
		if left < 0 {
			left = 0
		}
		return uint32(left) &^ 7
	case 3: // STATUS
		var s uint32 = 1 << 24 // DMA enabled
		if m.aiN >= 2 {
			s |= 1<<31 | 1
		}
		if m.aiN >= 1 {
			s |= 1 << 30
		}
		return s
	}
	return 0
}

func (m *Machine) aiWrite(n, v uint32) {
	switch n {
	case 0:
		m.aiDRAM = v & 0xFFFFF8
	case 1:
		ln := v & 0x3FFF8
		if ln == 0 || m.aiN >= 2 {
			return
		}
		m.aiQ[m.aiN] = struct{ addr, len uint32 }{m.aiDRAM, ln}
		m.aiN++
		if m.aiN == 1 { // starts at once: the queue has room again
			m.aiPos = 0
			m.raise(miAI)
		}
	case 2:
		m.aiCtrl = v & 1
	case 3:
		m.lower(miAI)
	case 4:
		m.aiDac = v & 0x3FFF
	case 5:
		m.aiBit = v & 0xF
	}
}

// audioLine plays a line's worth of sound (lines a frame).
func (m *Machine) audioLine(lines int) {
	outPerLine := float64(OutRate) / FrameHz / float64(lines)
	m.aiFrac += outPerLine
	n := int(m.aiFrac)
	m.aiFrac -= float64(n)
	rate := float64(VIClockHz) / float64(m.aiDac+1)
	step := rate / OutRate
	for i := 0; i < n; i++ {
		var l, r int16
		if m.aiN > 0 && m.aiDac > 0 {
			b := m.aiQ[0]
			o := b.addr + uint32(m.aiPos)*4
			if o+4 <= uint32(len(m.RDRAM)) {
				l = int16(binary.BigEndian.Uint16(m.RDRAM[o:]))
				r = int16(binary.BigEndian.Uint16(m.RDRAM[o+2:]))
			}
			m.aiPos += step
			if uint32(m.aiPos)*4 >= b.len { // this buffer is done: the next starts
				m.aiPos = 0
				m.aiQ[0] = m.aiQ[1]
				m.aiN--
				if m.aiN > 0 {
					m.raise(miAI)
				}
			}
		}
		m.aiOut = append(m.aiOut, byte(l), byte(l>>8), byte(r), byte(r>>8))
	}
}

// TakeAudio returns the sound made since the last call: 16-bit stereo,
// little-endian, at OutRate.
func (m *Machine) TakeAudio() []byte {
	b := m.aiOut
	m.aiOut = nil
	return b
}

// --- VI: the picture ---

// Screen draws what the video interface shows into dst (RGBA, reused when
// its size fits) and returns it with its size.
func (m *Machine) Screen(dst []byte) ([]byte, int, int) {
	ctrl := m.vi[viCtrl]
	hv, vv := m.vi[viHVideo], m.vi[viVVideo]
	hstart, hend := int(hv>>16&0x3FF), int(hv&0x3FF)
	vstart, vend := int(vv>>16&0x3FF), int(vv&0x3FF)
	xs, ys := int(m.vi[viXScale]&0xFFF), int(m.vi[viYScale]&0xFFF)
	w := (hend - hstart) * xs / 1024
	h := (vend - vstart) / 2 * ys / 1024
	if ctrl&3 < 2 || w <= 0 || h <= 0 || w > 1024 || h > 1024 {
		w, h = 320, 240
		if len(dst) != w*h*4 {
			dst = make([]byte, w*h*4)
		}
		for i := range dst {
			dst[i] = 0
			if i&3 == 3 {
				dst[i] = 255
			}
		}
		return dst, w, h
	}
	if len(dst) != w*h*4 {
		dst = make([]byte, w*h*4)
	}
	origin := m.vi[viOrigin] & 0xFFFFFF
	stride := int(m.vi[viWidth] & 0xFFF)
	rd := m.RDRAM
	for y := 0; y < h; y++ {
		row := dst[y*w*4 : (y+1)*w*4]
		for x := 0; x < w; x++ {
			var r, g, b byte
			if ctrl&3 == 2 {
				a := int(origin) + (y*stride+x)*2
				if a+2 <= len(rd) {
					p := binary.BigEndian.Uint16(rd[a:])
					r, g, b = byte(p>>11)<<3|byte(p>>13), byte(p>>6&31)<<3|byte(p>>8&7), byte(p>>1&31)<<3|byte(p>>3&7)
				}
			} else {
				a := int(origin) + (y*stride+x)*4
				if a+4 <= len(rd) {
					r, g, b = rd[a], rd[a+1], rd[a+2]
				}
			}
			row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = r, g, b, 255
		}
	}
	return dst, w, h
}

// --- saves ---

// SaveData is the cartridge's own memory: EEPROM (on the joybus), SRAM or
// FlashRAM (on the PI bus at 0x08000000).
type SaveData struct {
	eeprom []byte
	sram   []byte // SRAM, or FlashRAM's contents
	pak    []byte // the Controller Pak in controller 1 (32 KB)
	flash  bool
	fState flashState
	Dirty  bool
	// guessed: the save chip is the default, not the game's known one;
	// FlashRAM commands then turn it into FlashRAM.
	guessed bool
}

type flashState struct {
	mode   int    // 0 read array, 1 status, 2 erase, 3 write, 4 ID
	status uint64 // as read in status mode
	offset uint32 // the sector or page chosen
	erase  bool   // an erase is set up, for the next execute
	page   [128]byte
}

// saveTypes names the save memory of well-known cartridges by game code
// (the header's two letters); the rest get a 4 Kbit EEPROM and 32 KB of
// SRAM, which covers most.
var saveTypes = map[string]string{
	"SM": "eeprom4", "MK": "eeprom4", "PW": "eeprom4", "YS": "eeprom16", "MV": "eeprom16",
	"ZL": "sram", "ZS": "flash", "PO": "flash", "AL": "sram", "MF": "sram", "KT": "eeprom4",
	"FZ": "sram", "NB": "eeprom16", "DO": "eeprom16", "SQ": "eeprom16", "CZ": "flash",
	"PF": "flash", "PS": "flash", "P2": "flash", "PN": "flash", "MQ": "flash",
	// more of the US cartridges, from the published lists of save chips
	"TE": "sram", "B7": "eeprom16", "CW": "eeprom16", "MX": "eeprom16", "YW": "sram",
	"JF": "flash", "M8": "eeprom16", "M6": "flash", "RI": "sram", "OB": "sram",
	"PD": "eeprom16", "P3": "flash", "CC": "flash", "FU": "eeprom16",
	"KJ": "flash",
}

func (s *SaveData) init(h Header) {
	kind, guessed := "eeprom4", true
	if len(h.Code) == 4 {
		if k, ok := saveTypes[h.Code[1:3]]; ok {
			kind, guessed = k, false
		}
	}
	*s = SaveData{guessed: guessed}
	switch kind {
	case "eeprom4":
		s.eeprom = filled(512)
		s.sram = filled(32 << 10)
	case "eeprom16":
		s.eeprom = filled(2048)
	case "sram":
		s.sram = filled(32 << 10)
	case "flash":
		s.sram = filled(128 << 10)
		s.flash = true
	}
	s.pak = blankPak()
}

// blankPak is a freshly formatted 32 KB Controller Pak: the ID block and
// its three copies in page 0, the page table (every page free) in pages 1
// and 2 with its checksum, and an empty note table, laid out as the
// public descriptions of the Controller Pak file system give them.
func blankPak() []byte {
	b := make([]byte, 32<<10)
	var id [32]byte
	for i := 0; i < 24; i++ {
		id[i] = byte(0x40 + i) // repaired, random and serial: any values
	}
	id[0], id[1], id[2], id[3] = 0, 0, 0, 0 // not marked for repair
	id[25] = 1                              // device id: bit 0 set
	id[26] = 1                              // one bank
	var sum, inv uint16
	for i := 0; i < 28; i += 2 {
		w := uint16(id[i])<<8 | uint16(id[i+1])
		sum += w
		inv += ^w
	}
	id[28], id[29] = byte(sum>>8), byte(sum)
	id[30], id[31] = byte(inv>>8), byte(inv)
	for _, o := range []int{0x20, 0x60, 0x80, 0xC0} {
		copy(b[o:], id[:])
	}
	for _, pg := range []int{0x100, 0x200} {
		var c byte
		for e := 5; e < 128; e++ {
			b[pg+e*2+1] = 3 // a free page
			c += 3
		}
		b[pg+1] = c
	}
	return b
}

// pakCRC is the check byte the Controller Pak sends after 32 bytes.
func pakCRC(data []byte) byte {
	var crc byte
	for i := 0; i <= 32; i++ {
		for mask := byte(0x80); mask != 0; mask >>= 1 {
			tap := crc&0x80 != 0
			crc <<= 1
			if i < 32 && data[i]&mask != 0 {
				crc |= 1
			}
			if tap {
				crc ^= 0x85
			}
		}
	}
	return crc
}

func filled(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = 0xFF
	}
	return b
}

// Bytes is the save memory as one file (EEPROM, then SRAM or Flash, then
// the Controller Pak).
func (s *SaveData) Bytes() []byte {
	return append(append(append([]byte{}, s.eeprom...), s.sram...), s.pak...)
}

// Load puts a file Bytes wrote back (ignored if its size does not fit;
// files from before the Controller Pak keep the blank pak).
func (s *SaveData) Load(b []byte) {
	if s.guessed && !s.flash && (len(b) == len(s.eeprom)+128<<10 || len(b) == len(s.eeprom)+128<<10+len(s.pak)) {
		s.becomeFlash() // saved after the game showed it uses FlashRAM
	}
	n := len(s.eeprom) + len(s.sram)
	if len(b) != n && len(b) != n+len(s.pak) {
		return
	}
	copy(s.eeprom, b)
	copy(s.sram, b[len(s.eeprom):])
	if len(b) > n {
		copy(s.pak, b[n:])
	}
}

func (s *SaveData) readByte(p uint32) byte {
	if s.flash {
		return byte(s.flashRead(p&^3) >> (24 - (p&3)*8))
	}
	o := int(p - 0x08000000)
	if o >= 0 && o < len(s.sram) {
		return s.sram[o]
	}
	return 0xFF
}

// dmaByte is byte i of a PI copy from the save memory that starts at
// start. FlashRAM is addressed in 16-bit words: in read mode, the copy
// starts at twice start's offset.
func (s *SaveData) dmaByte(start, i uint32) byte {
	if s.flash && s.fState.mode == 0 {
		o := int(start-0x08000000)*2 + int(i)
		if o >= 0 && o < len(s.sram) {
			return s.sram[o]
		}
		return 0xFF
	}
	return s.readByte(start + i)
}

func (s *SaveData) writeByte(p uint32, v byte) {
	if s.flash {
		if s.fState.mode == 3 {
			s.fState.page[p&127] = v
		}
		return
	}
	o := int(p - 0x08000000)
	if o >= 0 && o < len(s.sram) {
		s.sram[o] = v
		s.Dirty = true
	}
}

func (s *SaveData) read32(p uint32) uint32 {
	if s.flash {
		return s.flashRead(p)
	}
	o := int(p - 0x08000000)
	if o >= 0 && o+4 <= len(s.sram) {
		return binary.BigEndian.Uint32(s.sram[o:])
	}
	return 0xFFFFFFFF
}

// becomeFlash turns the default save memory into FlashRAM: a game not in
// saveTypes has written a FlashRAM command (SRAM ends at 0x08008000, so no
// SRAM game writes up there).
func (s *SaveData) becomeFlash() {
	s.sram = filled(128 << 10)
	s.flash = true
	s.fState = flashState{}
}

func (s *SaveData) write32(p uint32, v uint32) {
	if !s.flash && s.guessed && p >= 0x08010000 && p < 0x08020000 {
		s.becomeFlash()
	}
	if s.flash {
		if p >= 0x08010000 {
			s.flashCommand(v)
		}
		return
	}
	o := int(p - 0x08000000)
	if o >= 0 && o+4 <= len(s.sram) {
		binary.BigEndian.PutUint32(s.sram[o:], v)
		s.Dirty = true
	}
}

// FlashRAM (Macronix-style command set). The status word carries the
// chip's identity, an MX29L1100 (…00C2001E): games that read it to pick
// their flash routines wait forever on an unknown chip.
func (s *SaveData) flashRead(p uint32) uint32 {
	f := &s.fState
	switch f.mode {
	case 1, 4:
		if p&4 == 0 {
			return uint32(f.status >> 32)
		}
		return uint32(f.status)
	}
	o := int(p - 0x08000000)
	if o >= 0 && o+4 <= len(s.sram) {
		return binary.BigEndian.Uint32(s.sram[o:])
	}
	return 0xFFFFFFFF
}

// flashErase runs the erase set up by 4B or 3C.
func (s *SaveData) flashErase() {
	f := &s.fState
	if !f.erase {
		return
	}
	if f.offset == 0xFFFFFFFF {
		for i := range s.sram {
			s.sram[i] = 0xFF
		}
	} else {
		for i := uint32(0); i < 128*128 && int(f.offset+i) < len(s.sram); i++ {
			s.sram[f.offset+i] = 0xFF
		}
	}
	f.erase = false
	s.Dirty = true
}

func (s *SaveData) flashCommand(v uint32) {
	f := &s.fState
	switch v >> 24 {
	case 0x4B: // set up a sector erase: the 16 KB sector holding this page
		f.offset, f.erase = ((v&0xFFFF)&^127)*128, true
	case 0x3C: // set up a chip erase
		f.offset, f.erase = 0xFFFFFFFF, true
	case 0x78: // run the erase set up, then report in status mode
		s.flashErase()
		f.mode, f.status = 1, 0x1111800800C2001E
	case 0xA5: // program the page buffer at a page: done at once
		f.offset = (v & 0xFFFF) * 128
		if int(f.offset)+128 <= len(s.sram) {
			copy(s.sram[f.offset:], f.page[:])
			s.Dirty = true
		}
		f.mode, f.status = 1, 0x1111800400C2001E
	case 0xB4: // write mode
		f.mode = 3
		for i := range f.page {
			f.page[i] = 0xFF
		}
	case 0xD2: // status mode
		f.mode = 1
	case 0xE1: // status mode
		f.mode, f.status = 1, 0x1111800100C2001E
	case 0xF0: // read mode
		f.mode = 0
	}
}
