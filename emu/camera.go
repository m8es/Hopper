package emu

import (
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// camera feeds an emulated camera from a folder of pictures: the newest
// picture there (JPEG, PNG or GIF) is what the lens sees. With none, the
// console shows its own test card.
type camera struct {
	dir string

	mu       sync.Mutex
	checked  time.Time
	path     string
	modTime  time.Time
	img      image.Image
	scaled   []uint32
	sw, sh   int
	scaledOf image.Image
}

func newCamera(dir string) *camera { return &camera{dir: dir} }

// pictureExts are the files the camera folder is searched for.
var pictureExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true}

// refresh looks for the newest picture, at most every two seconds.
func (c *camera) refresh() {
	if time.Since(c.checked) < 2*time.Second && !c.checked.IsZero() {
		return
	}
	c.checked = time.Now()
	ents, err := os.ReadDir(c.dir)
	if err != nil {
		c.img, c.path = nil, ""
		return
	}
	type cand struct {
		path string
		mod  time.Time
	}
	var cs []cand
	for _, e := range ents {
		if e.IsDir() || !pictureExts[strings.ToLower(filepath.Ext(e.Name()))] {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		cs = append(cs, cand{filepath.Join(c.dir, e.Name()), fi.ModTime()})
	}
	if len(cs) == 0 {
		c.img, c.path = nil, ""
		return
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].mod.After(cs[j].mod) })
	if cs[0].path == c.path && cs[0].mod.Equal(c.modTime) {
		return
	}
	f, err := os.Open(cs[0].path)
	if err != nil {
		return
	}
	img, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		return
	}
	c.img, c.path, c.modTime = img, cs[0].path, cs[0].mod
}

// frame fills pix (w x h, 0xRRGGBB) with the picture, scaled to cover the
// frame and centred. It reports false when there is no picture.
func (c *camera) frame(w, h int, pix []uint32) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refresh()
	if c.img == nil || w <= 0 || h <= 0 || len(pix) < w*h {
		return false
	}
	if c.scaledOf != c.img || c.sw != w || c.sh != h {
		c.scaled = coverScale(c.img, w, h)
		c.scaledOf, c.sw, c.sh = c.img, w, h
	}
	copy(pix, c.scaled)
	return true
}

// coverScale scales img to fill w x h, cutting off what does not fit, by
// averaging the source pixels behind each output pixel.
func coverScale(img image.Image, w, h int) []uint32 {
	b := img.Bounds()
	iw, ih := b.Dx(), b.Dy()
	out := make([]uint32, w*h)
	if iw == 0 || ih == 0 {
		return out
	}
	// the part of the picture shown: the largest with the frame's shape
	cw, ch := iw, iw*h/w
	if ch > ih {
		cw, ch = ih*w/h, ih
	}
	x0, y0 := b.Min.X+(iw-cw)/2, b.Min.Y+(ih-ch)/2
	for y := 0; y < h; y++ {
		sy0, sy1 := y0+y*ch/h, y0+(y+1)*ch/h
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		for x := 0; x < w; x++ {
			sx0, sx1 := x0+x*cw/w, x0+(x+1)*cw/w
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			// at most 4 x 4 samples per output pixel: enough for a viewfinder
			stx, sty := max(1, (sx1-sx0)/4), max(1, (sy1-sy0)/4)
			var r, g, bl, n uint32
			for sy := sy0; sy < sy1; sy += sty {
				for sx := sx0; sx < sx1; sx += stx {
					cr, cg, cb, _ := img.At(sx, sy).RGBA()
					r, g, bl, n = r+cr>>8, g+cg>>8, bl+cb>>8, n+1
				}
			}
			out[y*w+x] = (r/n)<<16 | (g/n)<<8 | bl/n
		}
	}
	return out
}

// SetCameraFolder points the console's camera (the InnoTab 2's, the
// LeapPad2's or the Game Boy Camera) at a folder: the newest picture in it is what the camera sees.
func (s *Session) SetCameraFolder(dir string) {
	cam := newCamera(dir)
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.it != nil:
		s.it.m.Camera = cam.frame
	case s.m != nil:
		s.m.Camera = cam.frame
	case s.gbc != nil:
		s.gbc.m.Camera = cam.frame
	}
}
