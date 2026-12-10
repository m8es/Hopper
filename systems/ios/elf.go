package ios

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
)

// ELF shared objects (Android's armeabi-v7a .so libraries) for the Android
// app runner, which shares the iOS runner's ARM machine and host functions:
// a library's imports from Android's own libraries (libc, libm, liblog,
// libGLESv2...) are bound to the host functions of the same name, and its
// imports from the app's other libraries to their exports.

// ELFLib is a loaded library.
type ELFLib struct {
	Name      string
	Base      uint32            // where it was loaded
	Size      uint32            // bytes of address space it takes
	Exports   map[string]uint32 // defined symbols, at their loaded addresses
	Needed    []string
	Init      []uint32 // DT_INIT then DT_INIT_ARRAY, to run in order
	relocs    []elfReloc
	exidx     [2]uint32 // ARM unwind table: start, size (loaded addresses)
	segments  []elfSeg
	initArray [2]uint32 // DT_INIT_ARRAY address and size, before loading
	jniLoaded bool      // its JNI_OnLoad has been called
	data      []byte
}

type elfSeg struct {
	vaddr, memsz, filesz, off uint32
}

type elfReloc struct {
	off  uint32 // loaded address
	typ  uint32
	sym  string
	bind elf.SymBind
}

const (
	rArmAbs32    = 2
	rArmGlobDat  = 21
	rArmJumpSlot = 22
	rArmRelative = 23
)

// ParseELF reads an ARM shared object, ready to be placed at base.
func ParseELF(name string, b []byte, base uint32) (*ELFLib, error) {
	f, err := elf.NewFile(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if f.Class != elf.ELFCLASS32 || f.Machine != elf.EM_ARM || f.Type != elf.ET_DYN {
		return nil, fmt.Errorf("%s is not a 32-bit ARM shared library", name)
	}
	l := &ELFLib{Name: name, Base: base, Exports: map[string]uint32{}}
	var dyn []byte
	for _, p := range f.Progs {
		switch p.Type {
		case elf.PT_LOAD:
			l.segments = append(l.segments, elfSeg{uint32(p.Vaddr), uint32(p.Memsz), uint32(p.Filesz), uint32(p.Off)})
			if end := uint32(p.Vaddr + p.Memsz); end > l.Size {
				l.Size = end
			}
		case elf.PT_DYNAMIC:
			if p.Off+p.Filesz > uint64(len(b)) {
				return nil, fmt.Errorf("%s: dynamic table past the end", name)
			}
			dyn = b[p.Off : p.Off+p.Filesz]
		case elf.PT_ARM_EXIDX:
			l.exidx = [2]uint32{base + uint32(p.Vaddr), uint32(p.Memsz)}
		}
	}
	l.Size = (l.Size + 0xfff) &^ 0xfff
	// file offset of a virtual address (they are equal for the first
	// segment and shifted for the data segment)
	off := func(va uint32) (uint32, bool) {
		for _, s := range l.segments {
			if va >= s.vaddr && va < s.vaddr+s.filesz {
				return va - s.vaddr + s.off, true
			}
		}
		return 0, false
	}
	tags := map[elf.DynTag][]uint32{}
	for i := 0; i+8 <= len(dyn); i += 8 {
		t := elf.DynTag(binary.LittleEndian.Uint32(dyn[i:]))
		if t == elf.DT_NULL {
			break
		}
		tags[t] = append(tags[t], binary.LittleEndian.Uint32(dyn[i+4:]))
	}
	one := func(t elf.DynTag) uint32 {
		if v := tags[t]; len(v) > 0 {
			return v[0]
		}
		return 0
	}
	strtab, _ := off(one(elf.DT_STRTAB))
	str := func(i uint32) string {
		p := strtab + i
		e := p
		for int(e) < len(b) && b[e] != 0 {
			e++
		}
		if int(e) > len(b) {
			return ""
		}
		return string(b[p:e])
	}
	for _, n := range tags[elf.DT_NEEDED] {
		l.Needed = append(l.Needed, str(n))
	}
	// the symbol table: as many entries as the hash table's chain
	symtab, _ := off(one(elf.DT_SYMTAB))
	nsym := uint32(0)
	if h, ok := off(one(elf.DT_HASH)); ok && int(h)+8 <= len(b) {
		nsym = binary.LittleEndian.Uint32(b[h+4:])
	}
	type sym struct {
		name  string
		value uint32
		shndx uint16
		bind  elf.SymBind
	}
	syms := make([]sym, nsym)
	for i := uint32(0); i < nsym; i++ {
		p := symtab + i*16
		if int(p)+16 > len(b) {
			break
		}
		s := sym{name: str(binary.LittleEndian.Uint32(b[p:])), value: binary.LittleEndian.Uint32(b[p+4:]),
			shndx: binary.LittleEndian.Uint16(b[p+14:]), bind: elf.ST_BIND(b[p+12])}
		syms[i] = s
		if s.shndx != 0 && s.name != "" && (s.bind == elf.STB_GLOBAL || s.bind == elf.STB_WEAK) {
			l.Exports[s.name] = base + s.value
		}
	}
	readRel := func(at, size uint32) error {
		p, ok := off(at)
		if size == 0 {
			return nil
		}
		if !ok || int(p+size) > len(b) {
			return fmt.Errorf("%s: relocations past the end", name)
		}
		for i := uint32(0); i+8 <= size; i += 8 {
			o := binary.LittleEndian.Uint32(b[p+i:])
			info := binary.LittleEndian.Uint32(b[p+i+4:])
			r := elfReloc{off: base + o, typ: info & 0xff}
			if si := info >> 8; si != 0 && si < uint32(len(syms)) {
				r.sym, r.bind = syms[si].name, syms[si].bind
			}
			l.relocs = append(l.relocs, r)
		}
		return nil
	}
	if err := readRel(one(elf.DT_REL), one(elf.DT_RELSZ)); err != nil {
		return nil, err
	}
	if err := readRel(one(elf.DT_JMPREL), one(elf.DT_PLTRELSZ)); err != nil {
		return nil, err
	}
	if v := one(elf.DT_INIT); v != 0 {
		l.Init = append(l.Init, base+v)
	}
	l.initArray = [2]uint32{one(elf.DT_INIT_ARRAY), one(elf.DT_INIT_ARRAYSZ)}
	l.data = b
	return l, nil
}

// Load copies the library's segments into memory (zeroing what the file
// does not fill).
func (l *ELFLib) Load(mem []byte) error {
	if uint64(l.Base)+uint64(l.Size) > uint64(len(mem)) {
		return fmt.Errorf("%s does not fit in memory", l.Name)
	}
	for _, s := range l.segments {
		dst := mem[l.Base+s.vaddr : l.Base+s.vaddr+s.memsz]
		clear(dst)
		if uint64(s.off)+uint64(s.filesz) > uint64(len(l.data)) {
			return fmt.Errorf("%s: a segment runs past the end of the file", l.Name)
		}
		copy(dst, l.data[s.off:s.off+s.filesz])
	}
	return nil
}

// Relocate fixes the library's pointers once it is in memory. resolve finds
// an imported symbol (0 when nothing provides it: weak imports stay 0).
// It returns the symbols nothing provided.
func (l *ELFLib) Relocate(mem []byte, resolve func(name string) uint32) []string {
	var unresolved []string
	seen := map[string]bool{}
	for _, r := range l.relocs {
		if uint64(r.off)+4 > uint64(len(mem)) {
			continue
		}
		cur := binary.LittleEndian.Uint32(mem[r.off:])
		var v uint32
		switch r.typ {
		case rArmRelative:
			v = l.Base + cur
		case rArmGlobDat, rArmJumpSlot, rArmAbs32:
			s := resolve(r.sym)
			if s == 0 && r.bind != elf.STB_WEAK && !seen[r.sym] {
				seen[r.sym] = true
				unresolved = append(unresolved, r.sym)
			}
			v = s
			if r.typ == rArmAbs32 {
				v += cur
			}
		default:
			continue
		}
		binary.LittleEndian.PutUint32(mem[r.off:], v)
	}
	// DT_INIT_ARRAY holds pointers relocated above
	if a, n := l.initArray[0], l.initArray[1]; a != 0 {
		for i := uint32(0); i+4 <= n; i += 4 {
			if f := binary.LittleEndian.Uint32(mem[l.Base+a+i:]); f != 0 && f != 0xffffffff {
				l.Init = append(l.Init, f)
			}
		}
	}
	return unresolved
}
