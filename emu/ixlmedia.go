package emu

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"leapemu/fatfs"
)

// The iXL's photo album and music player show what XML/photoPlayList.xml
// and XML/audioPlayList.xml list, from NAND1-2/Photos and NAND1-2/Music (the
// desktop software copied a child's pictures and songs there). Hopper does
// the same with the pictures and MP3s put in the Photos and Music folders
// beside the iXL discs: each new one is copied onto the card once and added to
// the end of its list. Pictures are made 320 x 240 JPEGs, the album's own size.

// IXLMediaFolders are the folders, inside the iXL's cartridge folder, that
// Hopper takes pictures and songs from.
var IXLMediaFolders = []string{"Photos", "Music"}

type ixlMedia struct {
	list, tag, card string // playlist file, entry tag (photo/Song), card folder
	exts            []string
}

var ixlMediaKinds = []ixlMedia{
	{"NAND1-2/XML/photoPlayList.xml", "photo", "Photos", []string{".jpg", ".jpeg", ".png", ".gif"}},
	{"NAND1-2/XML/audioPlayList.xml", "Song", "Music", []string{".mp3"}},
}

// ixlMediaName is the file name a picture or song gets on the card: letters,
// digits and a few safe signs, so it is both a good FAT name and plain XML.
func ixlMediaName(path string, photo bool) string {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	var b strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', strings.ContainsRune(" -_()'", r):
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	name := strings.TrimSpace(b.String())
	if name == "" {
		name = "Untitled"
	}
	if len(name) > 60 {
		name = name[:60]
	}
	if photo {
		return name + ".jpg"
	}
	return name + ".mp3"
}

// ixlMediaWanted lists, per kind, the files in mediaDir's folders.
func ixlMediaWanted(mediaDir string) [][]string {
	out := make([][]string, len(ixlMediaKinds))
	if mediaDir == "" {
		return out
	}
	for k, kind := range ixlMediaKinds {
		ents, err := os.ReadDir(filepath.Join(mediaDir, kind.card))
		if err != nil {
			continue
		}
		for _, e := range ents {
			ext := strings.ToLower(filepath.Ext(e.Name()))
			for _, x := range kind.exts {
				if !e.IsDir() && ext == x {
					out[k] = append(out[k], filepath.Join(mediaDir, kind.card, e.Name()))
				}
			}
		}
		sort.Strings(out[k])
	}
	return out
}

// ixlMediaPending reports whether mediaDir holds a picture or song the card
// does not list yet.
func ixlMediaPending(card []byte, mediaDir string) bool {
	wanted := ixlMediaWanted(mediaDir)
	if len(wanted[0])+len(wanted[1]) == 0 {
		return false
	}
	f, err := fatfs.Open(card)
	if err != nil {
		return false
	}
	for k, kind := range ixlMediaKinds {
		list, _ := f.ReadFile(kind.list)
		for _, p := range wanted[k] {
			if bytes.Contains(list, []byte("/"+kind.card+"/"+ixlMediaName(p, k == 0)+"<")) {
				continue
			}
			if k == 0 && !ixlPictureOK(p) {
				continue // skipped when the card is made; not a reason to remake it
			}
			return true
		}
	}
	return false
}

var ixlEntryNum = regexp.MustCompile(`<(photo|Song)(\d+)>`)

// ixlAddMedia copies mediaDir's new pictures and songs into files and lists
// them. It returns what it could not use, one line each.
func ixlAddMedia(files map[string][]byte, mediaDir string) (problems []string) {
	wanted := ixlMediaWanted(mediaDir)
	for k, kind := range ixlMediaKinds {
		xml := string(files[kind.list])
		if xml == "" {
			xml = "\uFEFF<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<Contents>\n</Contents>"
		}
		n := 0
		for _, m := range ixlEntryNum.FindAllStringSubmatch(xml, -1) {
			if m[1] == kind.tag {
				if v, _ := strconv.Atoi(m[2]); v > n {
					n = v
				}
			}
		}
		for _, p := range wanted[k] {
			name := ixlMediaName(p, k == 0)
			target := "/mnt/nand1-2/" + kind.card + "/" + name
			if strings.Contains(xml, target+"<") {
				continue
			}
			data, err := os.ReadFile(p)
			if err == nil && k == 0 {
				data, err = ixlPhoto(data)
			}
			if err != nil {
				problems = append(problems, filepath.Base(p)+": "+err.Error())
				continue
			}
			files["NAND1-2/"+kind.card+"/"+name] = data
			n++
			entry := fmt.Sprintf("  <%s%d>%s</%s%d>\n", kind.tag, n, target, kind.tag, n)
			if i := strings.LastIndex(xml, "</Contents>"); i >= 0 {
				xml = xml[:i] + entry + xml[i:]
			}
		}
		files[kind.list] = []byte(xml)
	}
	return problems
}

// ixlPictureOK reports whether path is a picture ixlPhoto can read.
func ixlPictureOK(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	c, _, err := image.DecodeConfig(f)
	return err == nil && c.Width > 0 && c.Height > 0
}

// ixlPhoto makes a picture a 320 x 240 JPEG: scaled to fit, centred on black.
func ixlPhoto(data []byte) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("not a picture Hopper can read (JPEG, PNG or GIF)")
	}
	const W, H = 320, 240
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw == 0 || sh == 0 {
		return nil, fmt.Errorf("empty picture")
	}
	w, h := W, sh*W/sw
	if h > H {
		w, h = sw*H/sh, H
	}
	w, h = max(w, 1), max(h, 1)
	dst := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(dst, dst.Bounds(), image.Black, image.Point{}, draw.Src)
	ox, oy := (W-w)/2, (H-h)/2
	// each output pixel is the average of the source pixels it covers
	for y := 0; y < h; y++ {
		y0, y1 := sb.Min.Y+y*sh/h, sb.Min.Y+(y+1)*sh/h
		if y1 == y0 {
			y1++
		}
		for x := 0; x < w; x++ {
			x0, x1 := sb.Min.X+x*sw/w, sb.Min.X+(x+1)*sw/w
			if x1 == x0 {
				x1++
			}
			var r, g, b, n uint32
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					cr, cg, cb, _ := src.At(xx, yy).RGBA()
					r, g, b, n = r+cr, g+cg, b+cb, n+1
				}
			}
			o := dst.PixOffset(ox+x, oy+y)
			dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = byte(r/n>>8), byte(g/n>>8), byte(b/n>>8), 255
		}
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
