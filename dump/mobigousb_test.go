package dump

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

// fakeMobiGo answers the mailbox as the console does, with files in memory.
type fakeMobiGo struct {
	boot    []byte
	base    int64
	files   map[string][]byte
	handles map[int]string
	pos     map[int]int
	next    int
	out     [][]byte // queued answers (each read pops one)
	pending *[2]int  // write in progress: handle, bytes left
}

func newFake() *fakeMobiGo {
	b := make([]byte, 512)
	binary.LittleEndian.PutUint16(b[11:], 512)
	binary.LittleEndian.PutUint16(b[14:], 4)
	b[16] = 2
	binary.LittleEndian.PutUint16(b[17:], 512)
	binary.LittleEndian.PutUint16(b[22:], 32)
	copy(b[54:], "FAT16   ")
	b[510], b[511] = 0x55, 0xaa
	return &fakeMobiGo{boot: b, base: 4 + 64 + 32, files: map[string][]byte{}, handles: map[int]string{}, pos: map[int]int{}, next: 1}
}

func (f *fakeMobiGo) ReadAt(p []byte, off int64) (int, error) {
	if off == 0 {
		copy(p, f.boot)
		return len(p), nil
	}
	if len(f.out) > 0 {
		copy(p, f.out[0])
		f.out = f.out[1:]
	}
	return len(p), nil
}

func st(v int) []byte {
	b := make([]byte, 512)
	binary.LittleEndian.PutUint16(b, uint16(int16(v)))
	return b
}

func (f *fakeMobiGo) WriteAt(p []byte, off int64) (int, error) {
	lba := off/512 - f.base
	if lba != 0x3C00 {
		return len(p), nil // setup sectors
	}
	if f.pending != nil {
		h := f.pending[0]
		name := f.handles[h]
		data := f.files[name]
		for len(data) < f.pos[h]+len(p) {
			data = append(data, 0)
		}
		copy(data[f.pos[h]:], p)
		f.files[name], f.pos[h] = data, f.pos[h]+len(p)
		f.pending[1] -= len(p)
		if f.pending[1] <= 0 {
			f.pending = nil
			f.out = append(f.out, st(0))
		}
		return len(p), nil
	}
	cmd := binary.LittleEndian.Uint32(p)
	path := strings.TrimRight(string(p[4:46]), "\x00")
	h := int(binary.LittleEndian.Uint16(p[4:]))
	switch cmd {
	case 2:
		if _, ok := f.files[path]; !ok {
			f.files[path] = nil
		}
		f.handles[f.next], f.pos[f.next] = path, 0
		f.out = append(f.out, st(f.next))
		f.next++
	case 3:
		n := int(binary.LittleEndian.Uint32(p[8:]))
		d := make([]byte, n)
		copy(d, f.files[f.handles[h]][min(f.pos[h], len(f.files[f.handles[h]])):])
		f.pos[h] += n
		f.out = append(f.out, d, st(0))
	case 4:
		f.pending = &[2]int{h, int(binary.LittleEndian.Uint32(p[8:]))}
	case 5:
		f.out = append(f.out, st(0))
	case 6:
		page := make([]byte, 512)
		n := 0
		for name, data := range f.files {
			if dir := name[:strings.LastIndex(name, `\`)]; dir == strings.TrimSuffix(path, `\`) {
				o := n * 28
				copy(page[o+4:], name[strings.LastIndex(name, `\`)+1:])
				binary.LittleEndian.PutUint16(page[o+18:], 1)
				binary.LittleEndian.PutUint32(page[o+24:], uint32(len(data)))
				n++
			}
		}
		binary.LittleEndian.PutUint16(page[n*28:], 0xffff)
		f.out = append(f.out, page)
	case 8:
		delete(f.files, path)
		f.out = append(f.out, st(0))
	case 0x0C:
		f.pos[int(binary.LittleEndian.Uint16(p[8:]))] = int(binary.LittleEndian.Uint32(p[4:]))
		f.out = append(f.out, st(0))
	case 0x0D:
		name := f.handles[h]
		if f.pos[h] < len(f.files[name]) {
			f.files[name] = f.files[name][:f.pos[h]]
		}
		f.out = append(f.out, st(0))
	}
	return len(p), nil
}

func TestMobiGoLinkFiles(t *testing.T) {
	f := newFake()
	l, err := newMobiGoLink(f)
	if err != nil {
		t.Fatal(err)
	}
	l.wait = 0
	if l.base != f.base {
		t.Fatalf("base %d", l.base)
	}
	data := bytes.Repeat([]byte("MobiGo!!"), 40000) // 320000 bytes: several pieces
	if err := l.WriteFile(`A:\BUNDLE\G1\135804G1.MBA`, data, nil); err != nil {
		t.Fatal(err)
	}
	size, ok, err := l.Size(`A:\BUNDLE\G1\135804G1.MBA`)
	if err != nil || !ok || size != uint32(len(data)) {
		t.Fatalf("size %d %v %v", size, ok, err)
	}
	if p, err := l.g1Path(); err != nil || p != `A:\BUNDLE\G1\135804G1.MBA` {
		t.Fatalf("g1 %q %v", p, err)
	}
	back, err := l.ReadFile(`A:\BUNDLE\G1\135804G1.MBA`, nil)
	if err != nil || !bytes.Equal(back, data) {
		t.Fatal("read back")
	}
	if err := l.Delete(`A:\BUNDLE\G1\135804G1.MBA`); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := l.Size(`A:\BUNDLE\G1\135804G1.MBA`); ok {
		t.Fatal("not deleted")
	}
}

// The whole round: install saves the game and puts the copier in its place;
// fetch (once the console has filled the copy) brings the cartridge in and
// puts the game back.
func TestMobiGoInstallFetch(t *testing.T) {
	f := newFake()
	l, _ := newMobiGoLink(f)
	l.wait = 0
	game := make([]byte, 0x214000)
	copy(game, "bM_gbMQa")
	game[0x2000] = 7
	f.files[`A:\BUNDLE\G1\135804G1.MBA`] = game
	state, carts := t.TempDir(), t.TempDir()
	say := func(string) {}
	if _, err := mobiGoInstall(l, state, say); err != nil {
		t.Fatal(err)
	}
	if !isCopier(f.files[`A:\BUNDLE\G1\135804G1.MBA`]) || len(f.files[mgDumpFile]) != 2 {
		t.Fatal("copier not installed")
	}
	if _, err := mobiGoFetch(l, state, carts, say); err == nil {
		t.Fatal("an unfinished copy was brought in")
	}
	cart := make([]byte, mgCartBytes)
	for i := range cart {
		cart[i] = byte(i * 7)
	}
	f.files[mgDumpFile] = cart
	path, err := mobiGoFetch(l, state, carts, say)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(f.files[`A:\BUNDLE\G1\135804G1.MBA`], game) {
		t.Fatal("the game was not put back")
	}
	if _, ok := f.files[mgDumpFile]; ok {
		t.Fatal("the copy was left on the console")
	}
	if path == "" {
		t.Fatal("no file")
	}
}
