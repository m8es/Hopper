package gba

import (
	"math/rand"
	"os"
	"testing"
)

// call runs one service from a small program in IWRAM and returns how long
// it took.
func call(t *testing.T, m *Machine, swi byte, r [4]uint32) uint64 {
	t.Helper()
	copy(m.IWRAM[0x100:], []byte{swi, 0xDF, 0xFE, 0xE7}) // the service, then round and round
	copy(m.R[:4], r[:])
	m.T = true
	m.jump(0x03000100)
	from := m.Clock
	for m.R[15] != 0x03000104 || m.Pipe[0]&0xFFFF != 0xE7FE {
		if m.Clock >= m.Next {
			m.events()
		}
		m.step()
		if m.Clock-from > 1<<26 {
			t.Fatalf("service %#x never came back: at %#x", swi, m.R[15])
		}
	}
	return m.Clock - from
}

func testCart() []byte {
	b := make([]byte, 0x200)
	copy(b, []byte{0x2E, 0, 0, 0xEA})
	b[0xB2] = 0x96
	copy(b[0xC0:], []byte{0xFE, 0xFF, 0xFF, 0xEA})
	return b
}

// The stand-in against the console's own program, for whoever has a copy:
// HOPPER_GBA_BIOS=its file.
func TestServicesMatch(t *testing.T) {
	bios, err := os.ReadFile(os.Getenv("HOPPER_GBA_BIOS"))
	if err != nil {
		t.Skip("no HOPPER_GBA_BIOS")
	}
	rnd := rand.New(rand.NewSource(1))
	const src, dst, how = 0x02000000, 0x02010000, 0x02030000
	num := func() uint32 { return uint32(int32(rnd.Uint32()) >> rnd.Intn(30)) }
	type service struct {
		n    byte
		name string
		set  func(b []byte) [4]uint32
		from int // registers compared: those below
	}
	head := func(b []byte, kind byte, n int) { le.PutUint32(b, uint32(kind)|uint32(n)<<8) }
	lz := func(b []byte) [4]uint32 {
		n := rnd.Intn(3000)&^3 + 4
		head(b, 0x10, n)
		at, out := 4, 0
		for out < n {
			flags := &b[at]
			*flags = byte(rnd.Uint32() & rnd.Uint32())
			if out == 0 { // nothing to copy yet
				*flags &= 0x1F
			}
			at++
			for i := 7; i >= 0 && out < n; i-- {
				if *flags>>i&1 != 0 {
					ln := rnd.Intn(16)
					back := rnd.Intn(min(out-1, 4000)) + 1 // at least 2 away
					b[at], b[at+1] = byte(ln<<4|back>>8), byte(back)
					at += 2
					out += ln + 3
				} else {
					b[at] = byte(rnd.Uint32())
					at++
					out++
				}
			}
		}
		return [4]uint32{src, dst, 0, 0x3333}
	}
	rl := func(b []byte) [4]uint32 {
		n := rnd.Intn(3000)&^3 + 4
		head(b, 0x30, n)
		at := 4
		for out := 0; out < n; {
			f := byte(rnd.Uint32())
			b[at] = f
			at++
			if f&0x80 != 0 {
				out += int(f&0x7F) + 3
				at++
			} else {
				out += int(f) + 1
				at += int(f) + 1
			}
		}
		return [4]uint32{src, dst, 0, 0x3333}
	}
	diff := func(b []byte) [4]uint32 {
		head(b, 0x81, rnd.Intn(3000)&^3+4)
		return [4]uint32{src, dst, 0, 0x3333}
	}
	huff := func(deep byte) func(b []byte) [4]uint32 {
		return func(b []byte) [4]uint32 {
			head(b, 0x20|deep, rnd.Intn(2000)&^3+4)
			// a full tree of 4 (2 levels): root, two nodes, four leaves
			b[4] = 3
			copy(b[5:], []byte{0x00, 0xC0, 0xC1, 1, 2, 3, 4})
			for i := 8; i < 12; i++ {
				b[i] = byte(rnd.Uint32()) & (1<<deep - 1)
			}
			return [4]uint32{src, dst, 0, 0x3333}
		}
	}
	list := []service{
		{6, "Div", func([]byte) [4]uint32 { return [4]uint32{num(), num() | 1} }, 4},
		{7, "DivArm", func([]byte) [4]uint32 { return [4]uint32{num() | 1, num()} }, 4},
		{8, "Sqrt", func([]byte) [4]uint32 { return [4]uint32{num()} }, 1},
		{9, "ArcTan", func([]byte) [4]uint32 { return [4]uint32{uint32(int32(rnd.Intn(0x8000) - 0x4000))} }, 1},
		{10, "ArcTan2", func([]byte) [4]uint32 {
			k := rnd.Intn(12)
			x, y := uint32(int32(int16(rnd.Uint32())))>>0, uint32(int32(int16(rnd.Uint32())))
			switch k {
			case 0:
				x = 0
			case 1:
				y = 0
			case 2:
				x = y
			case 3:
				x = -y
			}
			return [4]uint32{x, y}
		}, 1},
		{11, "CpuSet", func([]byte) [4]uint32 {
			return [4]uint32{src, dst, uint32(rnd.Intn(2000)) | uint32(rnd.Intn(2))<<24 | uint32(rnd.Intn(2))<<26}
		}, 0},
		{12, "CpuFastSet", func([]byte) [4]uint32 {
			return [4]uint32{src, dst, uint32(rnd.Intn(2000)) | uint32(rnd.Intn(2))<<24}
		}, 0},
		{13, "GetBiosChecksum", func([]byte) [4]uint32 { return [4]uint32{} }, 1},
		{14, "BgAffineSet", func(b []byte) [4]uint32 { return [4]uint32{src, dst, uint32(rnd.Intn(5) + 1)} }, 0},
		{15, "ObjAffineSet", func(b []byte) [4]uint32 {
			return [4]uint32{src, dst, uint32(rnd.Intn(20) + 1), uint32(rnd.Intn(4)*2 + 2)}
		}, 0},
		{16, "BitUnPack", func([]byte) [4]uint32 {
			p := []byte{0, 0, 1 << rnd.Intn(4), 1 << rnd.Intn(4), byte(rnd.Intn(3)), 0, 0, byte(rnd.Intn(2) << 7)}
			if p[3] < p[2] {
				p[3] = p[2]
			}
			le.PutUint16(p, uint16(rnd.Intn(500))*4)
			return [4]uint32{src, dst, how, le.Uint32(p)}
		}, 0},
		{17, "LZ77 bytes", lz, 0}, {18, "LZ77 halfwords", lz, 0},
		{19, "Huffman 4", huff(4), 0}, {19, "Huffman 8", huff(8), 0},
		{20, "RL bytes", rl, 0}, {21, "RL halfwords", rl, 0},
		{22, "Diff bytes", diff, 0}, {23, "Diff halfwords", diff, 0}, {24, "Diff 16", diff, 0},
		{31, "MidiKey2Freq", func([]byte) [4]uint32 { return [4]uint32{src, uint32(rnd.Intn(180)), uint32(rnd.Intn(256))} }, 1},
	}
	for _, s := range list {
		t.Run(s.name, func(t *testing.T) {
			var took [2]uint64
			for try := 0; try < 60; try++ {
				var mem [0x40000]byte
				for i := range mem[:0x8000] {
					mem[i] = byte(rnd.Uint32())
				}
				r := s.set(mem[:])
				if try >= 20 && (s.n == 16 || s.n >= 20 && s.n < 31) {
					k := rnd.Intn(4)
					if s.n >= 16 {
						copy(mem[4+k:0x8000], append([]byte(nil), mem[4:0x7000]...))
					}
					r[0] += uint32(k)
				}
				if try >= 40 { // games do hand over odd addresses
					switch s.n {
					case 11, 12:
						r[0] += uint32(rnd.Intn(4))
						fallthrough
					case 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24:
						r[1] += uint32(rnd.Intn(4))
					}
				}
				if s.n == 16 {
					copy(mem[0x30000:], []byte{0, 0, 0, 0})
				}
				var ms [2]*Machine
				for i := range ms {
					m, _ := New(testCart())
					if i == 1 {
						m.UseBIOS(bios)
						m.Reset()
					}
					m.EWRAM = mem
					if s.n == 16 {
						w := byte(1 << (try & 3))
						d := byte(1 << (try >> 2 & 3))
						if d < w {
							d = w
						}
						copy(m.EWRAM[0x30000:], []byte{byte(try*4 + 4), byte(try & 3), w, d, byte(try % 3), 0, 0, byte(try&1) << 7})
						r[3] = 0x3333
					}
					for k := 4; k < 13; k++ {
						m.R[k] = uint32(k) * 0x01234567
					}
					m.N, m.Z, m.C, m.V = try&1 != 0, try&2 != 0, try&4 != 0, try&8 != 0
					took[i] += call(t, m, s.n, r)
					ms[i] = m
				}
				for i := 0; i < s.from; i++ {
					if ms[0].R[i] != ms[1].R[i] {
						t.Errorf("try %d, given %x: r%d is %x, should be %x", try, r, i, ms[0].R[i], ms[1].R[i])
					}
				}
				for i := range ms[0].R { // the rest is the caller's to keep
					if i != 0 && i != 15 && ms[0].R[i] != ms[1].R[i] {
						t.Errorf("try %d, given %x: r%d is %x, should be %x", try, r, i, ms[0].R[i], ms[1].R[i])
					}
				}
				if a, b := ms[0], ms[1]; a.N != b.N || a.Z != b.Z || a.C != b.C || a.V != b.V {
					t.Fatalf("try %d, given %x: flags differ", try, r)
				}
				for i := range ms[0].EWRAM {
					if ms[0].EWRAM[i] != ms[1].EWRAM[i] {
						t.Fatalf("try %d, given %x: %x holds %x, should be %x", try, r, 0x02000000+i, ms[0].EWRAM[i], ms[1].EWRAM[i])
					}
				}
				if try < 3 {
					t.Logf("registers %x and %x", ms[0].R[:4], ms[1].R[:4])
				}
			}
			t.Logf("takes %d clocks, theirs %d: %.3f", took[0]/60, took[1]/60, float64(took[0])/float64(took[1]))
		})
	}
}

// The sound driver against the console's own: a game's worth of calls.
func TestSoundDriverMatches(t *testing.T) {
	bios, err := os.ReadFile(os.Getenv("HOPPER_GBA_BIOS"))
	if err != nil {
		t.Skip("no HOPPER_GBA_BIOS")
	}
	const area, wave = 0x02000000, 0x02020000
	for seed := int64(1); seed < 20; seed++ {
		var ms [2]*Machine
		var took [2]uint64
		for i := range ms {
			ms[i], _ = New(testCart())
		}
		ms[1].UseBIOS(bios)
		ms[1].Reset()
		same := func(step string) {
			t.Helper()
			for i := 0; i < 0xFB0; i++ {
				if i >= 0x20 && i < 0x40 { // addresses in the program
					continue
				}
				if a, b := ms[0].EWRAM[i], ms[1].EWRAM[i]; a != b {
					t.Fatalf("seed %d, %s: %#x of the work area holds %x, should be %x", seed, step, i, a, b)
				}
			}
			for _, r := range []int{0x82, 0x84, 0x88, 0x100, 0x102} {
				if a, b := ms[0].readIO(0x04000000+uint32(r)), ms[1].readIO(0x04000000+uint32(r)); a != b && r != 0x100 {
					t.Fatalf("seed %d, %s: register %#x is %x, should be %x", seed, step, r, a, b)
				}
			}
			for n := 1; n < 3; n++ {
				if a, b := ms[0].DMA[n].Ctl, ms[1].DMA[n].Ctl; a != b {
					t.Fatalf("seed %d, %s: DMA %d is %x, should be %x", seed, step, n, a, b)
				}
			}
		}
		do := func(name string, n byte, r uint32) {
			t.Helper()
			for i := range ms {
				took[i] = call(t, ms[i], n, [4]uint32{r})
			}
			same(name)
		}
		rnd := rand.New(rand.NewSource(seed))
		for i := 0; i < 0x4000; i++ {
			v := byte(rnd.Uint32())
			ms[0].EWRAM[0x20000+i], ms[1].EWRAM[0x20000+i] = v, v
		}
		do("init", 0x1A, area)
		mode := uint32(rnd.Intn(12)+1)<<8 | uint32(rnd.Intn(15)+1)<<12 | uint32(rnd.Intn(12)+1)<<16 | uint32(8+rnd.Intn(4))<<20
		if seed&1 == 0 {
			mode |= 0x80 | uint32(rnd.Intn(128))
		}
		do("mode", 0x1B, mode)
		var a, b uint64
		for f := 0; f < 60; f++ {
			for _, m := range ms {
				r := rand.New(rand.NewSource(seed*1000 + int64(f)))
				for v := 0; v < 12; v++ {
					c := m.EWRAM[0x50+v*0x40:]
					switch r.Intn(12) {
					case 0: // a new note
						w := uint32(wave + r.Intn(3)*0x1000)
						h := m.EWRAM[w&0x3FFFF:]
						size := uint32(200 + int(w>>12&3)*700)
						le.PutUint32(h[0:], uint32(w>>12&1)<<30)
						le.PutUint32(h[8:], size/3)
						le.PutUint32(h[12:], size)
						for i := 2; i < 8; i++ {
							c[i] = byte(r.Uint32())
						}
						c[1] = byte(r.Intn(2) * 8)
						c[12], c[13] = byte(r.Intn(3)*20), byte(r.Intn(6))
						le.PutUint32(c[0x20:], uint32(r.Intn(40000)+500))
						le.PutUint32(c[0x24:], w)
						c[0] = 0x80
					case 1:
						c[0] |= 0x40
					}
				}
			}
			do("main", 0x1C, 0)
			a, b = a+took[0], b+took[1]
			do("vsync", 0x1D, 0)
		}
		do("off", 0x28, 0)
		do("on", 0x29, 0)
		do("clear", 0x1E, 0)
		t.Logf("seed %d mode %x: takes %d clocks a picture, theirs %d", seed, mode, a/60, b/60)
	}
}

// The services take no more of the caller's stack than the console's own:
// some games clear memory right up to it.
func TestStackKept(t *testing.T) {
	bios, err := os.ReadFile(os.Getenv("HOPPER_GBA_BIOS"))
	if err != nil {
		t.Skip("no HOPPER_GBA_BIOS")
	}
	for _, n := range []byte{1, 6, 7, 9, 11, 12, 14, 15, 17, 18, 19, 20, 21, 22, 23, 24, 0x1A, 0x1B, 0x1C, 0x1D, 0x1E, 0x28, 0x29} {
		var deep [2]int
		for i := range deep {
			m, _ := New(testCart())
			if i == 1 {
				m.UseBIOS(bios)
				m.Reset()
			}
			m.R[13] = 0x03007000
			call(t, m, 0x1A, [4]uint32{0x03001000})
			if n == 0x1C {
				call(t, m, 0x1B, [4]uint32{0x8BB1DF})
				m.IWRAM[0x1050] = 0x80 // a voice
			}
			for j := 0x6000; j < 0x7000; j++ {
				m.IWRAM[j] = 0xA5
			}
			r := [4]uint32{0x02000000, 0x02010000, 0x100, 2}
			switch n {
			case 1:
				r[0] = 0
			case 0x1A:
				r[0] = 0x03001000
			case 0x1B:
				r[0] = 0x9AB1DF
			case 0x13:
				copy(m.EWRAM[:], []byte{0x24, 0x20, 0, 0, 1, 0xC0})
			default:
				if n > 0x10 && n < 0x19 {
					m.EWRAM[1] = 0x20
				}
			}
			call(t, m, n, r)
			for deep[i] = 0x1000; m.IWRAM[0x7000-deep[i]] == 0xA5; deep[i]-- {
			}
		}
		if deep[0] > deep[1] {
			t.Errorf("service %#x takes %d bytes of the stack, should be no more than %d", n, deep[0], deep[1])
		}
	}
}
