package emu

import (
	"bufio"
	"fmt"
	"math/bits"
	"os"
	"strconv"
	"strings"

	"leapemu/emu/overlayfont"
)

// Translation packs put English over a game's own text, for consoles whose
// games draw their words as pictures (the Beena). A pack is a text file
// beside the cartridge, named like it with ".en.txt" (Tomica.bin ->
// Tomica.en.txt):
//
//	# a comment
//	[screen 3c3c7e7e00ff1818 8]            a whole picture's fingerprint
//	                                       (and how many of its 64 bits may differ)
//	[region 120 40 460 90 0f0f00ff11223344 6]   only part of the picture
//	[text 120 40 460 90 <64 hex digits> 4]    words: a finer, 256-bit fingerprint
//	120 40 460 90 Let's play with Tomica!  a box (x y w h on the 704 x 480
//	                                       picture) and its English; \n breaks a line
//
// Each box after a [screen] or [region] line is drawn while the picture
// matches it. Fingerprints are difference hashes: the area shrunk to 9 x 8
// greys, one bit for each pair of neighbours (left brighter than right).

type transBox struct {
	x, y, w, h int
	text       string
}

type transRule struct {
	region     bool
	text       bool // a [text] rule: thash, finer, for words
	x, y, w, h int
	hash       uint64
	th         [4]uint64
	tol        int
	boxes      []transBox
}

type transPack struct {
	rules []transRule
}

// loadTransPack reads a pack; nil if there is none.
func loadTransPack(path string) (*transPack, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil
	}
	return parseTransPack(path, string(b))
}

// parseTransPack reads a pack's text (path names it in errors).
func parseTransPack(path, text string) (*transPack, error) {
	var err error
	p := &transPack{}
	sc := bufio.NewScanner(strings.NewReader(text))
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '[' {
			f := strings.Fields(strings.Trim(line, "[]"))
			var r transRule
			r.tol = 6
			switch {
			case len(f) >= 2 && f[0] == "screen":
				r.hash, err = strconv.ParseUint(f[1], 16, 64)
				if len(f) >= 3 {
					r.tol, _ = strconv.Atoi(f[2])
				}
			case len(f) >= 6 && f[0] == "text" && len(f[5]) == 64:
				r.text, r.tol = true, 4
				r.x, _ = strconv.Atoi(f[1])
				r.y, _ = strconv.Atoi(f[2])
				r.w, _ = strconv.Atoi(f[3])
				r.h, _ = strconv.Atoi(f[4])
				for k := 0; k < 4 && err == nil; k++ {
					r.th[k], err = strconv.ParseUint(f[5][k*16:k*16+16], 16, 64)
				}
				if len(f) >= 7 {
					r.tol, _ = strconv.Atoi(f[6])
				}
			case len(f) >= 6 && f[0] == "region":
				r.region = true
				r.x, _ = strconv.Atoi(f[1])
				r.y, _ = strconv.Atoi(f[2])
				r.w, _ = strconv.Atoi(f[3])
				r.h, _ = strconv.Atoi(f[4])
				r.hash, err = strconv.ParseUint(f[5], 16, 64)
				if len(f) >= 7 {
					r.tol, _ = strconv.Atoi(f[6])
				}
			default:
				err = fmt.Errorf("line %d: expected [screen hash] or [region x y w h hash]", n)
			}
			if err != nil {
				return nil, fmt.Errorf("%s line %d: %v", path, n, err)
			}
			p.rules = append(p.rules, r)
			continue
		}
		var b transBox
		k, _ := fmt.Sscanf(line, "%d %d %d %d", &b.x, &b.y, &b.w, &b.h)
		if k != 4 || len(p.rules) == 0 {
			return nil, fmt.Errorf("%s line %d: expected x y w h text after a [screen] or [region] line", path, n)
		}
		fs := strings.Fields(line)
		b.text = strings.Join(fs[4:], " ")
		r := &p.rules[len(p.rules)-1]
		r.boxes = append(r.boxes, b)
	}
	return p, sc.Err()
}

// dhash fingerprints the area (x, y, w, h) of an RGBA picture pw wide.
func dhash(pix []byte, pw, ph, x, y, w, h int) uint64 {
	var g [8][9]int
	for gy := 0; gy < 8; gy++ {
		for gx := 0; gx < 9; gx++ {
			// average a few samples of the cell
			sum, n := 0, 0
			for sy := 0; sy < 3; sy++ {
				for sx := 0; sx < 3; sx++ {
					px := x + (gx*3+sx)*w/27
					py := y + (gy*3+sy)*h/24
					if px < 0 || py < 0 || px >= pw || py >= ph {
						continue
					}
					o := (py*pw + px) * 4
					sum += int(pix[o])*30 + int(pix[o+1])*59 + int(pix[o+2])*11
					n++
				}
			}
			if n > 0 {
				g[gy][gx] = sum / n
			}
		}
	}
	var hsh uint64
	for gy := 0; gy < 8; gy++ {
		for gx := 0; gx < 8; gx++ {
			hsh <<= 1
			if g[gy][gx] > g[gy][gx+1] {
				hsh |= 1
			}
		}
	}
	return hsh
}

// thash fingerprints words: the area shrunk to 32 x 8 greys, one bit each
// for brighter than the area's average (256 bits).
func thash(pix []byte, pw, ph, x, y, w, h int) [4]uint64 {
	var g [8][32]int
	sum := 0
	for gy := 0; gy < 8; gy++ {
		for gx := 0; gx < 32; gx++ {
			t, n := 0, 0
			for sy := 0; sy < 3; sy++ {
				for sx := 0; sx < 3; sx++ {
					px := x + (gx*3+sx)*w/96
					py := y + (gy*3+sy)*h/24
					if px < 0 || py < 0 || px >= pw || py >= ph {
						continue
					}
					o := (py*pw + px) * 4
					t += int(pix[o])*30 + int(pix[o+1])*59 + int(pix[o+2])*11
					n++
				}
			}
			if n > 0 {
				g[gy][gx] = t / n
			}
			sum += g[gy][gx]
		}
	}
	avg := sum / 256
	var out [4]uint64
	for i := 0; i < 256; i++ {
		if g[i/32][i%32] > avg {
			out[i/64] |= 1 << (63 - uint(i%64))
		}
	}
	return out
}

// apply draws the English of every rule the picture matches; it reports
// whether any did.
func (p *transPack) apply(pix []byte, w, h int) bool {
	full := dhash(pix, w, h, 0, 0, w, h)
	any := false
	for i := range p.rules {
		r := &p.rules[i]
		if r.text {
			th := thash(pix, w, h, r.x, r.y, r.w, r.h)
			d := 0
			for k := range th {
				d += bits.OnesCount64(th[k] ^ r.th[k])
			}
			if d > r.tol {
				continue
			}
		} else {
			hs := full
			if r.region {
				hs = dhash(pix, w, h, r.x, r.y, r.w, r.h)
			}
			if bits.OnesCount64(hs^r.hash) > r.tol {
				continue
			}
		}
		any = true
		for _, b := range r.boxes {
			drawTransBox(pix, w, h, b)
		}
	}
	return any
}

func drawTransBox(pix []byte, w, h int, b transBox) {
	// a dark, slightly see-through panel over the Japanese
	for y := max(b.y, 0); y < min(b.y+b.h, h); y++ {
		for x := max(b.x, 0); x < min(b.x+b.w, w); x++ {
			o := (y*w + x) * 4
			pix[o] = byte(int(pix[o]) / 10)
			pix[o+1] = byte(int(pix[o+1]) / 10)
			pix[o+2] = byte(int(pix[o+2])/10 + 24)
		}
	}
	face := overlayfont.Big
	lines := face.Wrap(b.text, b.w-8)
	if !fits(face, lines, b) {
		face = overlayfont.Small
		lines = face.Wrap(b.text, b.w-6)
	}
	lh := face.LineHeight()
	ty := b.y + (b.h-lh*len(lines))/2
	for _, l := range lines {
		tx := b.x + (b.w-face.Width(l))/2
		face.Draw(pix, w, h, tx+1, ty+1, l, 0, 0, 0)
		face.Draw(pix, w, h, tx, ty, l, 255, 250, 200)
		ty += lh
	}
}

// drawSubtitleBox draws a subtitle along the bottom of the picture: the big
// face with room round it, the panel growing upward to three lines, and
// the small face only for longer ones.
func drawSubtitleBox(pix []byte, w, h int, text string) {
	const margin, pad = 20, 22
	face := overlayfont.Big
	lines := face.Wrap(text, w-2*margin-2*pad)
	if len(lines) > 3 {
		face = overlayfont.Small
		lines = face.Wrap(text, w-2*margin-2*pad)
	}
	lh := face.LineHeight()
	bh := max(84, len(lines)*lh+24)
	b := transBox{x: margin, y: h - 12 - bh, w: w - 2*margin, h: bh}
	for y := max(b.y, 0); y < min(b.y+b.h, h); y++ {
		for x := b.x; x < b.x+b.w; x++ {
			o := (y*w + x) * 4
			pix[o] = byte(int(pix[o]) / 10)
			pix[o+1] = byte(int(pix[o+1]) / 10)
			pix[o+2] = byte(int(pix[o+2])/10 + 24)
		}
	}
	ty := b.y + (b.h-lh*len(lines))/2
	for _, l := range lines {
		tx := b.x + (b.w-face.Width(l))/2
		face.Draw(pix, w, h, tx+1, ty+1, l, 0, 0, 0)
		face.Draw(pix, w, h, tx, ty, l, 255, 250, 200)
		ty += lh
	}
}

// fits reports whether lines of face fit in the box.
func fits(f *overlayfont.Face, lines []string, b transBox) bool {
	if len(lines)*f.LineHeight() > b.h+6 {
		return false
	}
	for _, l := range lines {
		if f.Width(l) > b.w {
			return false
		}
	}
	return true
}

// ScreenHash is the current picture's whole-screen fingerprint, for writing
// translation packs.
func (s *Session) ScreenHash() string {
	pix, w, h, on, _ := s.Frame()
	if !on || pix == nil {
		return ""
	}
	return fmt.Sprintf("%016x", dhash(pix, w, h, 0, 0, w, h))
}
