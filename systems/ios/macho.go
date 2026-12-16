package ios

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// MachO is the part of an armv7 Mach-O executable the loader needs.
type MachO struct {
	Segments  []Segment
	Dylibs    []string
	EntryPC   uint32   // from LC_UNIXTHREAD (start in crt1) or LC_MAIN
	EntryMain bool     // EntryPC is main() itself (LC_MAIN)
	Binds     []Bind   // pointers to fill with imported symbols' addresses
	Rebases   []uint32 // pointers to slide (unused while loaded at its own address)
	Symbols   map[string]uint32
	data      []byte
}

// Segment is a loaded segment of the executable.
type Segment struct {
	Name     string
	VMAddr   uint32
	VMSize   uint32
	FileOff  uint32
	FileSize uint32
	Sections []Section
}

// Section is a section within a segment.
type Section struct {
	Seg, Name string
	Addr      uint32
	Size      uint32
	Offset    uint32
}

// Bind is a pointer the executable wants set to an imported symbol.
type Bind struct {
	Addr   uint32
	Symbol string
	Addend int32
	Weak   bool // a weak import may be left at zero
	Lazy   bool
}

const (
	lcSegment     = 0x1
	lcSymtab      = 0x2
	lcUnixThread  = 0x5
	lcLoadDylib   = 0xc
	lcEncryption  = 0x21
	lcDyldInfo    = 0x22
	lcReqDyld     = 0x80000000
	lcLoadWeak    = 0x18 | lcReqDyld
	lcMain        = 0x28 | lcReqDyld
	cpuTypeARM    = 12
	cpuSubtypeV7  = 9
	cpuSubtypeV7S = 11
	cpuSubtypeV6  = 6
	machoMagic32  = 0xfeedface
	fatMagic      = 0xcafebabe
)

// ParseMachO reads an executable, picking the 32-bit ARM slice of a fat
// (universal) file.
func ParseMachO(b []byte) (*MachO, error) {
	if len(b) < 28 {
		return nil, errors.New("executable too short")
	}
	if binary.BigEndian.Uint32(b) == fatMagic {
		n := binary.BigEndian.Uint32(b[4:])
		best, bestRank := []byte(nil), -1
		for i := uint32(0); i < n && 8+20*i+20 <= uint32(len(b)); i++ {
			e := b[8+20*i:]
			cpu, sub := binary.BigEndian.Uint32(e), binary.BigEndian.Uint32(e[4:])
			off, size := binary.BigEndian.Uint32(e[8:]), binary.BigEndian.Uint32(e[12:])
			if cpu != cpuTypeARM || uint64(off)+uint64(size) > uint64(len(b)) {
				continue
			}
			rank := map[uint32]int{cpuSubtypeV7: 3, cpuSubtypeV7S: 2, cpuSubtypeV6: 1}[sub]
			if rank > bestRank {
				best, bestRank = b[off:off+size], rank
			}
		}
		if best == nil {
			return nil, errors.New("no 32-bit ARM code in this app (64-bit only apps aren't supported)")
		}
		b = best
	}
	le := binary.LittleEndian
	switch le.Uint32(b) {
	case machoMagic32:
	case 0xfeedfacf:
		return nil, errors.New("this is a 64-bit app; only 32-bit iOS apps are supported")
	default:
		return nil, errors.New("not a Mach-O executable")
	}
	if le.Uint32(b[4:]) != cpuTypeARM {
		return nil, errors.New("not an ARM executable")
	}
	m := &MachO{data: b, Symbols: map[string]uint32{}}
	ncmds := le.Uint32(b[16:])
	p := uint32(28)
	var dyldInfo []uint32
	var symoff, nsyms, stroff, strsize uint32
	for i := uint32(0); i < ncmds; i++ {
		if p+8 > uint32(len(b)) {
			return nil, errors.New("load commands run past the end")
		}
		cmd, size := le.Uint32(b[p:]), le.Uint32(b[p+4:])
		if size < 8 || p+size > uint32(len(b)) {
			return nil, errors.New("bad load command")
		}
		c := b[p : p+size]
		switch cmd {
		case lcSegment:
			s := Segment{Name: cstr(c[8:24]), VMAddr: le.Uint32(c[24:]), VMSize: le.Uint32(c[28:]),
				FileOff: le.Uint32(c[32:]), FileSize: le.Uint32(c[36:])}
			ns := le.Uint32(c[48:])
			for j := uint32(0); j < ns && 56+68*j+68 <= size; j++ {
				e := c[56+68*j:]
				s.Sections = append(s.Sections, Section{Name: cstr(e[0:16]), Seg: cstr(e[16:32]),
					Addr: le.Uint32(e[32:]), Size: le.Uint32(e[36:]), Offset: le.Uint32(e[40:])})
			}
			m.Segments = append(m.Segments, s)
		case lcLoadDylib, lcLoadWeak:
			off := le.Uint32(c[8:])
			if off < size {
				m.Dylibs = append(m.Dylibs, cstr(c[off:]))
			}
		case lcUnixThread:
			// flavor, count, then r0..r15, cpsr
			if size >= 16+17*4 {
				m.EntryPC = le.Uint32(c[16+15*4:])
			}
		case lcMain:
			m.EntryPC = uint32(le.Uint64(c[8:]))
			m.EntryMain = true
		case lcEncryption:
			if le.Uint32(c[16:]) != 0 {
				return nil, errors.New("this app is still encrypted by the App Store; it has to be decrypted on the iPhone or iPad it was bought for")
			}
		case lcDyldInfo, lcDyldInfo | lcReqDyld:
			dyldInfo = make([]uint32, 10)
			for j := range dyldInfo {
				dyldInfo[j] = le.Uint32(c[8+4*j:])
			}
		case lcSymtab:
			symoff, nsyms, stroff, strsize = le.Uint32(c[8:]), le.Uint32(c[12:]), le.Uint32(c[16:]), le.Uint32(c[20:])
		}
		p += size
	}
	if m.EntryMain {
		m.EntryPC += m.textBase() // LC_MAIN gives an offset into __TEXT
	}
	// exported symbols of the executable itself (for the log and the trace)
	if uint64(symoff)+uint64(nsyms)*12 <= uint64(len(b)) && uint64(stroff)+uint64(strsize) <= uint64(len(b)) {
		strs := b[stroff : stroff+strsize]
		for i := uint32(0); i < nsyms; i++ {
			e := b[symoff+12*i:]
			typ := e[4]
			if typ&0xe0 != 0 || typ&0x0e != 0x0e { // stabs, or undefined
				continue
			}
			n := le.Uint32(e)
			if n < uint32(len(strs)) {
				val := le.Uint32(e[8:])
				if le.Uint16(e[6:])&0x0008 != 0 { // N_ARM_THUMB_DEF
					val |= 1
				}
				m.Symbols[cstr(strs[n:])] = val
			}
		}
	}
	if dyldInfo != nil {
		get := func(off, size uint32) []byte {
			if size == 0 || uint64(off)+uint64(size) > uint64(len(b)) {
				return nil
			}
			return b[off : off+size]
		}
		if err := m.rebase(get(dyldInfo[0], dyldInfo[1])); err != nil {
			return nil, err
		}
		if err := m.bind(get(dyldInfo[2], dyldInfo[3]), false, false); err != nil {
			return nil, err
		}
		if err := m.bind(get(dyldInfo[4], dyldInfo[5]), true, false); err != nil {
			return nil, err
		}
		if err := m.bind(get(dyldInfo[6], dyldInfo[7]), false, true); err != nil {
			return nil, err
		}
	} else {
		return nil, errors.New("this app is older than iOS 3.1's linker format; not supported yet")
	}
	return m, nil
}

func cstr(b []byte) string {
	if i := strings.IndexByte(string(b), 0); i >= 0 {
		return string(b[:i])
	}
	return string(b)
}

func (m *MachO) textBase() uint32 {
	for _, s := range m.Segments {
		if s.Name == "__TEXT" {
			return s.VMAddr
		}
	}
	return 0
}

// Section finds a section by segment and name.
func (m *MachO) Section(seg, name string) (Section, bool) {
	for _, s := range m.Segments {
		for _, x := range s.Sections {
			if x.Seg == seg && x.Name == name {
				return x, true
			}
		}
	}
	return Section{}, false
}

func uleb(b []byte, p *int) uint64 {
	var v uint64
	var shift uint
	for *p < len(b) {
		c := b[*p]
		*p++
		v |= uint64(c&0x7f) << shift
		if c&0x80 == 0 {
			break
		}
		shift += 7
	}
	return v
}

func sleb(b []byte, p *int) int64 {
	var v int64
	var shift uint
	var c byte
	for *p < len(b) {
		c = b[*p]
		*p++
		v |= int64(c&0x7f) << shift
		shift += 7
		if c&0x80 == 0 {
			break
		}
	}
	if shift < 64 && c&0x40 != 0 {
		v |= -1 << shift
	}
	return v
}

func (m *MachO) segAddr(i int) (uint32, error) {
	if i < 0 || i >= len(m.Segments) {
		return 0, fmt.Errorf("bad segment %d in linker info", i)
	}
	return m.Segments[i].VMAddr, nil
}

func (m *MachO) rebase(b []byte) error {
	var addr uint32
	p := 0
	for p < len(b) {
		op, imm := b[p]&0xf0, b[p]&0x0f
		p++
		switch op {
		case 0x00: // done
			return nil
		case 0x10: // set type
		case 0x20: // segment and offset
			base, err := m.segAddr(int(imm))
			if err != nil {
				return err
			}
			addr = base + uint32(uleb(b, &p))
		case 0x30:
			addr += uint32(uleb(b, &p))
		case 0x40:
			addr += uint32(imm) * 4
		case 0x50:
			for i := 0; i < int(imm); i++ {
				m.Rebases = append(m.Rebases, addr)
				addr += 4
			}
		case 0x60:
			n := uleb(b, &p)
			for i := uint64(0); i < n; i++ {
				m.Rebases = append(m.Rebases, addr)
				addr += 4
			}
		case 0x70:
			m.Rebases = append(m.Rebases, addr)
			addr += 4 + uint32(uleb(b, &p))
		case 0x80:
			n, skip := uleb(b, &p), uleb(b, &p)
			for i := uint64(0); i < n; i++ {
				m.Rebases = append(m.Rebases, addr)
				addr += 4 + uint32(skip)
			}
		default:
			return fmt.Errorf("unknown rebase opcode %#x", op)
		}
	}
	return nil
}

func (m *MachO) bind(b []byte, weak, lazy bool) error {
	var addr uint32
	var sym string
	var addend int64
	var weakImport bool
	p := 0
	add := func() {
		if sym != "" {
			m.Binds = append(m.Binds, Bind{Addr: addr, Symbol: sym, Addend: int32(addend), Weak: weakImport || weak, Lazy: lazy})
		}
	}
	for p < len(b) {
		op, imm := b[p]&0xf0, b[p]&0x0f
		p++
		switch op {
		case 0x00: // done (lazy binds use it to end each entry)
			if !lazy {
				return nil
			}
		case 0x10, 0x30: // dylib ordinal (immediate or special)
		case 0x20:
			uleb(b, &p)
		case 0x40: // symbol name
			weakImport = imm&1 != 0
			e := p
			for e < len(b) && b[e] != 0 {
				e++
			}
			sym = string(b[p:e])
			p = e + 1
		case 0x50: // type
		case 0x60:
			addend = sleb(b, &p)
		case 0x70:
			base, err := m.segAddr(int(imm))
			if err != nil {
				return err
			}
			addr = base + uint32(uleb(b, &p))
		case 0x80:
			addr += uint32(uleb(b, &p))
		case 0x90:
			add()
			addr += 4
		case 0xa0:
			add()
			addr += 4 + uint32(uleb(b, &p))
		case 0xb0:
			add()
			addr += 4 + uint32(imm)*4
		case 0xc0:
			n, skip := uleb(b, &p), uleb(b, &p)
			for i := uint64(0); i < n; i++ {
				add()
				addr += 4 + uint32(skip)
			}
		default:
			return fmt.Errorf("unknown bind opcode %#x", op)
		}
	}
	return nil
}

// machoSlice finds, in the start of an executable, where the 32-bit ARM
// code Hopper runs begins (the same slice ParseMachO picks): 0 for a thin
// file; ok false when the fat header names none.
func machoSlice(b []byte) (uint64, bool) {
	if len(b) < 8 || binary.BigEndian.Uint32(b) != fatMagic {
		return 0, true
	}
	n := binary.BigEndian.Uint32(b[4:])
	best, bestRank := uint64(0), -1
	for i := uint32(0); i < n && 8+20*i+20 <= uint32(len(b)); i++ {
		e := b[8+20*i:]
		cpu, sub := binary.BigEndian.Uint32(e), binary.BigEndian.Uint32(e[4:])
		if cpu != cpuTypeARM {
			continue
		}
		rank := map[uint32]int{cpuSubtypeV7: 3, cpuSubtypeV7S: 2, cpuSubtypeV6: 1}[sub]
		if rank > bestRank {
			best, bestRank = uint64(binary.BigEndian.Uint32(e[8:])), rank
		}
	}
	return best, bestRank >= 0
}

// machoHeaderNeed says how much of the file's start holds the chosen
// slice's header and load commands, or done when that can't be known
// (not a Mach-O, no ARM slice).
func machoHeaderNeed(b []byte) (uint64, bool) {
	off, ok := machoSlice(b)
	if !ok {
		return 0, true
	}
	if uint64(len(b)) < off+28 {
		return off + 4096, false
	}
	h := b[off:]
	if binary.LittleEndian.Uint32(h) != machoMagic32 {
		return 0, true
	}
	return off + 28 + uint64(binary.LittleEndian.Uint32(h[20:])), false // sizeofcmds
}

// machoEncrypted reports whether the chosen slice's code is still
// encrypted (LC_ENCRYPTION_INFO with a non-zero cryptid), from the
// header and load commands at the start of the file.
func machoEncrypted(b []byte) bool {
	off, ok := machoSlice(b)
	if !ok || uint64(len(b)) < off+28 {
		return false
	}
	h := b[off:]
	le := binary.LittleEndian
	if le.Uint32(h) != machoMagic32 {
		return false
	}
	ncmds := le.Uint32(h[16:])
	p := uint32(28)
	for i := uint32(0); i < ncmds; i++ {
		if uint64(p)+8 > uint64(len(h)) {
			return false
		}
		cmd, size := le.Uint32(h[p:]), le.Uint32(h[p+4:])
		if size < 8 || uint64(p)+uint64(size) > uint64(len(h)) {
			return false
		}
		if cmd == lcEncryption && size >= 20 && le.Uint32(h[p+16:]) != 0 {
			return true
		}
		p += size
	}
	return false
}
