package fatfs

import (
	"encoding/binary"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"unicode/utf16"
)

// Build makes a disk image (an MBR with one FAT16 partition) of size bytes
// holding the given files, with long names where a name is not 8.3. Paths
// use "/"; folders are made as needed.
func Build(size int, files map[string][]byte) ([]byte, error) {
	const bps = 512
	const partStart = 2048 // sectors
	total := size/bps - partStart
	spc := 4
	for total/spc > 65000 {
		spc *= 2
	}
	if spc > 64 {
		return nil, errors.New("image too large for FAT16")
	}
	const rootN = 512
	clusters := total / spc
	spf := (clusters+2)*2/bps + 1
	img := make([]byte, size)
	b := img[partStart*bps:]
	// boot sector
	copy(b, []byte{0xeb, 0x3c, 0x90})
	copy(b[3:], "HOPPER  ")
	binary.LittleEndian.PutUint16(b[11:], bps)
	b[13] = byte(spc)
	binary.LittleEndian.PutUint16(b[14:], 1)
	b[16] = 2
	binary.LittleEndian.PutUint16(b[17:], rootN)
	if total < 65536 {
		binary.LittleEndian.PutUint16(b[19:], uint16(total))
	} else {
		binary.LittleEndian.PutUint32(b[32:], uint32(total))
	}
	b[21] = 0xf8
	binary.LittleEndian.PutUint16(b[22:], uint16(spf))
	binary.LittleEndian.PutUint16(b[24:], 63)
	binary.LittleEndian.PutUint16(b[26:], 255)
	binary.LittleEndian.PutUint32(b[28:], partStart)
	b[36] = 0x80
	b[38] = 0x29
	binary.LittleEndian.PutUint32(b[39:], 0x20261201)
	copy(b[43:], "HOPPER     ")
	copy(b[54:], "FAT16   ")
	b[510], b[511] = 0x55, 0xaa
	// MBR
	pe := img[446:]
	pe[4] = 0x06
	binary.LittleEndian.PutUint32(pe[8:], partStart)
	binary.LittleEndian.PutUint32(pe[12:], uint32(total))
	img[510], img[511] = 0x55, 0xaa

	fat := b[bps : bps+spf*bps]
	root := b[(1+2*spf)*bps : (1+2*spf)*bps+rootN*32]
	data := b[(1+2*spf)*bps+rootN*32:]
	clsz := spc * bps
	next := 2
	setFAT := func(c, v int) { binary.LittleEndian.PutUint16(fat[2*c:], uint16(v)) }
	setFAT(0, 0xfff8)
	setFAT(1, 0xffff)
	alloc := func(n int) (int, error) {
		if n == 0 {
			return 0, nil
		}
		if next+n > clusters+2 {
			return 0, errors.New("the files do not fit in the image")
		}
		first := next
		for i := 0; i < n; i++ {
			if i == n-1 {
				setFAT(next, 0xffff)
			} else {
				setFAT(next, next+1)
			}
			next++
		}
		return first, nil
	}
	clusterAt := func(c int) []byte { return data[(c-2)*clsz : (c-1)*clsz] }

	// the folder tree
	type node struct {
		name  string
		dir   bool
		data  []byte
		kids  map[string]*node
		first int
	}
	top := &node{dir: true, kids: map[string]*node{}}
	sortedKeys := func(m map[string]*node) []string {
		var k []string
		for n := range m {
			k = append(k, n)
		}
		sort.Strings(k)
		return k
	}
	var get func(p string) *node
	get = func(p string) *node {
		if p == "" || p == "." {
			return top
		}
		parent := get(path.Dir(p))
		n := parent.kids[path.Base(p)]
		if n == nil {
			n = &node{name: path.Base(p), dir: true, kids: map[string]*node{}}
			parent.kids[n.name] = n
		}
		return n
	}
	for p, d := range files {
		p = strings.Trim(path.Clean(p), "/")
		dir := get(path.Dir(p))
		dir.kids[path.Base(p)] = &node{name: path.Base(p), data: d}
	}
	// file contents first
	var place func(n *node) error
	place = func(n *node) error {
		for _, k := range n.kids {
			if k.dir {
				if err := place(k); err != nil {
					return err
				}
				continue
			}
			c, err := alloc((len(k.data) + clsz - 1) / clsz)
			if err != nil {
				return err
			}
			k.first = c
			for i := 0; i*clsz < len(k.data); i++ {
				copy(clusterAt(c+i), k.data[i*clsz:])
			}
		}
		return nil
	}
	if err := place(top); err != nil {
		return nil, err
	}
	// folders: entries for each, children first so their clusters are known
	var entries func(n *node, self, parent int) []byte
	var build func(n *node, parent int) error
	build = func(n *node, parent int) error {
		// size the folder: . and .. plus each child's slots
		slots := 2
		names := sortedKeys(n.kids)
		for _, nm := range names {
			slots += 1 + lfnSlots(nm)
		}
		c, err := alloc((slots*32 + clsz - 1) / clsz)
		if err != nil {
			return err
		}
		n.first = c
		for _, nm := range names {
			if k := n.kids[nm]; k.dir {
				if err := build(k, c); err != nil {
					return err
				}
			}
		}
		buf := entries(n, c, parent)
		cnt := (slots*32 + clsz - 1) / clsz
		for i := 0; i < cnt; i++ {
			copy(clusterAt(c+i), buf[i*clsz:])
		}
		return nil
	}
	entries = func(n *node, self, parent int) []byte {
		var out []byte
		if self >= 0 {
			out = append(out, dirent([]byte(".          "), 0x10, self, 0)...)
			out = append(out, dirent([]byte("..         "), 0x10, parent, 0)...)
		}
		used := map[string]bool{}
		for _, nm := range sortedKeys(n.kids) {
			k := n.kids[nm]
			short, long := shortFor(nm, used)
			if long {
				out = append(out, lfnEntries(nm, short)...)
			}
			attr := byte(0x20)
			size := len(k.data)
			if k.dir {
				attr, size = 0x10, 0
			}
			out = append(out, dirent(short, attr, k.first, size)...)
		}
		return out
	}
	for _, nm := range sortedKeys(top.kids) {
		if k := top.kids[nm]; k.dir {
			if err := build(k, 0); err != nil {
				return nil, err
			}
		}
	}
	rb := entries(top, -1, 0)
	if len(rb) > len(root) {
		return nil, errors.New("too many files in the top folder")
	}
	copy(root, rb)
	copy(b[bps+spf*bps:], fat) // second FAT
	return img, nil
}

// dirent is a 32-byte short entry.
func dirent(name []byte, attr byte, first, size int) []byte {
	e := make([]byte, 32)
	copy(e, name)
	e[11] = attr
	binary.LittleEndian.PutUint16(e[22:], 12<<11)
	binary.LittleEndian.PutUint16(e[24:], uint16((2026-1980)<<9|12<<5|1))
	e[14], e[15], e[16], e[17] = e[22], e[23], e[24], e[25]
	binary.LittleEndian.PutUint16(e[26:], uint16(first))
	binary.LittleEndian.PutUint32(e[28:], uint32(size))
	return e
}

// shortFor gives a name's 8.3 entry name, and whether it needs a long name.
func shortFor(name string, used map[string]bool) ([]byte, bool) {
	if n, err := name83(name); err == nil && strings.ToUpper(name) == name && !used[string(n)] {
		used[string(n)] = true
		return n, false
	}
	clean := func(s string) string {
		var o []byte
		for _, r := range strings.ToUpper(s) {
			if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("$%'-_@~`!(){}^#&", r) {
				o = append(o, byte(r))
			}
		}
		return string(o)
	}
	base, ext := name, ""
	if i := strings.LastIndex(name, "."); i > 0 {
		base, ext = name[:i], name[i+1:]
	}
	b, x := clean(base), clean(ext)
	if len(x) > 3 {
		x = x[:3]
	}
	if b == "" {
		b = "FILE"
	}
	for i := 1; ; i++ {
		tail := fmt.Sprintf("~%d", i)
		bb := b
		if len(bb)+len(tail) > 8 {
			bb = bb[:8-len(tail)]
		}
		out := []byte(fmt.Sprintf("%-8s%-3s", bb+tail, x))
		if !used[string(out)] {
			used[string(out)] = true
			return out, true
		}
	}
}

func lfnSlots(name string) int { return (len(utf16.Encode([]rune(name))) + 12) / 13 }

// lfnEntries are the long-name entries that go before a short entry.
func lfnEntries(name string, short []byte) []byte {
	var sum byte
	for _, c := range short[:11] {
		sum = (sum&1)<<7 + sum>>1 + c
	}
	u := utf16.Encode([]rune(name))
	n := (len(u) + 12) / 13
	u = append(u, 0)
	for len(u)%13 != 0 {
		u = append(u, 0xffff)
	}
	var out []byte
	for i := n; i >= 1; i-- {
		e := make([]byte, 32)
		e[0] = byte(i)
		if i == n {
			e[0] |= 0x40
		}
		e[11] = 0x0f
		e[13] = sum
		part := u[(i-1)*13 : i*13]
		k := 0
		for _, r := range [][2]int{{1, 11}, {14, 26}, {28, 32}} {
			for j := r[0]; j < r[1]; j += 2 {
				binary.LittleEndian.PutUint16(e[j:], part[k])
				k++
			}
		}
		out = append(out, e...)
	}
	return out
}
