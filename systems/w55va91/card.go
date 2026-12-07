package w55va91

import (
	"encoding/binary"
	"strings"
)

// The boot loader copies the "unique key" block from the flash's reserved
// area to on-chip memory at 0xFFE76000; the system manager driver hands it
// to programs (lmaid takes its keys from it: +0x1C the device's own key,
// +0x2C the key of the built-in flash's packages). The update card carries
// the block as LOADER\UNIQUE_KEY.BIN (16,360 bytes), which is where Hopper
// takes it from.
const uniqueKeyAt = 0xffe76000

// SetUniqueKey puts the unique-key block where the boot loader leaves it.
func (m *Machine) SetUniqueKey(b []byte) { m.uniqueKey = append([]byte(nil), b...) }

func (m *Machine) readUniqueKey(addr uint32, size int) (uint32, bool) {
	off := int(addr - uniqueKeyAt)
	if addr < uniqueKeyAt || off >= 0x4000 {
		return 0, false
	}
	var v uint32
	for i := 0; i < size; i++ {
		if off+i < len(m.uniqueKey) {
			v |= uint32(m.uniqueKey[off+i]) << (8 * i)
		}
	}
	return v, true
}

// writeUniqueKey stores into the block: it is on-chip memory, which a boot
// stub run from an SD card fills itself (Hopper's dumper card does).
func (m *Machine) writeUniqueKey(addr uint32, size int, v uint32) bool {
	off := int(addr - uniqueKeyAt)
	if addr < uniqueKeyAt || off >= 0x4000 {
		return false
	}
	if len(m.uniqueKey) < 0x4000 {
		m.uniqueKey = append(m.uniqueKey, make([]byte, 0x4000-len(m.uniqueKey))...)
	}
	for i := 0; i < size && off+i < 0x4000; i++ {
		m.uniqueKey[off+i] = byte(v >> (8 * i))
	}
	return true
}

// CardFile reads a file from the update card's FAT16 partition, by a path of
// 8.3 names such as "LOADER/UNIQUE~1.BIN" (a long name's start also matches,
// so "LOADER/UNIQUE_KEY.BIN" works too). It reports nil if it is not there.
func CardFile(img []byte, path string) []byte {
	part := partitionStart(img)
	if part < 0 || part+512 > len(img) {
		return nil
	}
	bs := img[part:]
	bps := int(binary.LittleEndian.Uint16(bs[11:]))
	spc := int(bs[13])
	res := int(binary.LittleEndian.Uint16(bs[14:]))
	nfat := int(bs[16])
	rootN := int(binary.LittleEndian.Uint16(bs[17:]))
	spf := int(binary.LittleEndian.Uint16(bs[22:]))
	if bps != 512 || spc == 0 || spf == 0 {
		return nil
	}
	fat := part + res*bps
	root := fat + nfat*spf*bps
	data := root + rootN*32
	if data > len(img) {
		return nil
	}
	clus := bps * spc
	chain := func(c int, limit int) []byte {
		var out []byte
		for n := 0; c >= 2 && c < 0xfff8 && n < 1<<16; n++ {
			o := data + (c-2)*clus
			if o+clus > len(img) {
				return nil
			}
			out = append(out, img[o:o+clus]...)
			if limit > 0 && len(out) >= limit {
				return out[:limit]
			}
			c = int(binary.LittleEndian.Uint16(img[fat+2*c:]))
		}
		return out
	}
	dir := img[root : root+rootN*32]
	parts := strings.Split(strings.ToUpper(path), "/")
	for i, want := range parts {
		var hit []byte
		for e := 0; e+32 <= len(dir); e += 32 {
			ent := dir[e : e+32]
			if ent[0] == 0 {
				break
			}
			if ent[0] == 0xe5 || ent[11] == 0x0f || ent[11]&8 != 0 {
				continue
			}
			if shortName(ent) == want || matchesLong(ent, want) {
				hit = ent
				break
			}
		}
		if hit == nil {
			return nil
		}
		c := int(binary.LittleEndian.Uint16(hit[26:]))
		if i == len(parts)-1 {
			if hit[11]&0x10 != 0 {
				return nil
			}
			return chain(c, int(binary.LittleEndian.Uint32(hit[28:])))
		}
		dir = chain(c, 0)
	}
	return nil
}

// partitionStart finds the FAT partition: the first MBR entry, or the
// image itself if it starts with a boot sector.
func partitionStart(img []byte) int {
	if len(img) < 512 || img[510] != 0x55 || img[511] != 0xaa {
		return -1
	}
	if img[0] == 0xeb || img[0] == 0xe9 {
		if string(img[54:57]) == "FAT" {
			return 0
		}
	}
	lba := int(binary.LittleEndian.Uint32(img[446+8:]))
	return lba * 512
}

func shortName(ent []byte) string {
	n := strings.TrimRight(string(ent[0:8]), " ")
	if x := strings.TrimRight(string(ent[8:11]), " "); x != "" {
		n += "." + x
	}
	return n
}

// matchesLong accepts a long name whose 8.3 alias is NAME~1.EXT.
func matchesLong(ent []byte, want string) bool {
	dot := strings.LastIndexByte(want, '.')
	base, ext := want, ""
	if dot >= 0 {
		base, ext = want[:dot], want[dot+1:]
	}
	base = strings.ReplaceAll(base, " ", "")
	if len(base) > 6 {
		base = base[:6]
	}
	alias := base + "~1"
	if ext != "" {
		alias += "." + ext
	}
	return shortName(ent) == alias
}
