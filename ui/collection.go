package ui

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// A collection is one .zip with a console's many games in it, each a
// cartridge image or a .zip of its own, named as the usual lists name them:
// "Tetris (World) (Rev 1)". Dropped on Hopper, its official USA games are
// added, one of each; anything else in it can be dropped by itself.

// cartFolders are the Cartridges folders by the images' extensions, for the
// consoles whose collections are known.
var cartFolders = map[string]string{".gb": "GB", ".gbc": "GBC", ".gba": "GBA", ".nes": "NES"}

const mostCart = 32<<20 + 1<<16 // no cartridge of those is bigger

// cartIn returns the cartridge folder an entry of a collection belongs in,
// or "".
func cartIn(f *zip.File) string {
	ext := strings.ToLower(path.Ext(f.Name))
	if d := cartFolders[ext]; d != "" {
		return d
	}
	if ext != ".zip" || f.UncompressedSize64 > mostCart {
		return ""
	}
	b, err := readEntry(f)
	if err != nil {
		return ""
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return ""
	}
	for _, in := range z.File {
		if d := cartFolders[strings.ToLower(path.Ext(in.Name))]; d != "" {
			return d
		}
	}
	return ""
}

func readEntry(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > mostCart {
		return nil, fmt.Errorf("%s is too big for a cartridge", path.Base(f.Name))
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, mostCart+1))
}

// isCollection reports whether a zip's files are games, more than one.
func isCollection(files []*zip.File) bool {
	n := 0
	for _, f := range files {
		switch ext := strings.ToLower(path.Ext(f.Name)); {
		case cartFolders[ext] != "":
			n++
		case ext == ".zip":
			if n == 0 && cartIn(f) == "" {
				return false
			}
			n++
		}
		if n > 1 {
			return true
		}
	}
	return false
}

var (
	nameTag = regexp.MustCompile(`\(([^)]*)\)`)
	// what an official cartridge isn't: unfinished, unofficial, not a game
	notReleased = regexp.MustCompile(`(?i)\((possible )?(beta|proto|demo|sample|unl|aftermarket|pirate|hack|kiosk|promo|program|test program|multicart rip)\b[^)]*\)|\[(bios|b)\]`)
	// a later program for other machines with the old game inside
	reissue = regexp.MustCompile(`(?i)\([^)]*(collection|virtual console|switch online|evercade|steam|wii|gamecube|3ds|limited run|retro-bit|iam8bit|strictly limited|anthology|archives)[^)]*\)`)
	revTag  = regexp.MustCompile(`(?i)\((?:rev|v) ?([0-9a-z.]+)\)`)
)

// officialUSA picks a collection's official USA games by their names, the
// newest version of each. A game sold unchanged all over the world counts.
func officialUSA(names []string) []string {
	best := map[string]string{}
	for _, n := range names {
		base := strings.TrimSuffix(n, path.Ext(n))
		tag := nameTag.FindStringSubmatch(base)
		if tag == nil || notReleased.MatchString(base) || reissue.MatchString(base) {
			continue
		}
		if reg := strings.Split(tag[1], ", "); !slices.Contains(reg, "USA") && !slices.Contains(reg, "World") {
			continue
		}
		title := strings.ToLower(base[:strings.Index(base, " (")+1])
		if b, ok := best[title]; !ok || newerVersion(base, strings.TrimSuffix(b, path.Ext(b))) {
			best[title] = n
		}
	}
	out := make([]string, 0, len(best))
	for _, n := range best {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// newerVersion reports whether a is to be had rather than b, two names of
// one title: the later revision, then the one named for the USA first.
func newerVersion(a, b string) bool {
	rev := func(s string) string {
		if m := revTag.FindStringSubmatch(s); m != nil {
			return fmt.Sprintf("%8s", strings.ToLower(m[1]))
		}
		return ""
	}
	if ra, rb := rev(a), rev(b); ra != rb {
		return ra > rb
	}
	if ua, ub := strings.Contains(a, "(USA"), strings.Contains(b, "(USA"); ua != ub {
		return ua
	}
	return a < b
}

// addCollection adds a collection's games.
func (a *App) addCollection(p string, say func(string)) (string, error) {
	z, err := zip.OpenReader(p)
	if err != nil {
		return "", fmt.Errorf("%s is not a zip Hopper can read", filepath.Base(p))
	}
	defer z.Close()
	files := map[string]*zip.File{}
	var names []string
	for _, f := range z.File {
		n := path.Base(strings.ReplaceAll(f.Name, "\\", "/"))
		ext := strings.ToLower(path.Ext(n))
		if f.FileInfo().IsDir() || ext != ".zip" && cartFolders[ext] == "" || files[n] != nil {
			continue
		}
		files[n] = f
		names = append(names, n)
	}
	pick := officialUSA(names)
	all := len(pick) == 0 // not named by the lists, or another country's: take it as it is
	if all {
		pick = names
	}
	added, had, bad := 0, 0, 0
	for i, n := range pick {
		if i%20 == 0 {
			say(fmt.Sprintf("Adding %s: %d of %d games…", filepath.Base(p), i, len(pick)))
		}
		f := files[n]
		dir := cartIn(f)
		if dir == "" || !filepath.IsLocal(n) {
			bad++
			continue
		}
		dst := filepath.Join(a.Dir, "Cartridges", dir, n)
		if _, err := os.Stat(dst); err == nil {
			had++
			continue
		}
		b, err := readEntry(f)
		if err != nil {
			bad++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(dst+".part", b, 0o644); err != nil {
			os.Remove(dst + ".part")
			return "", err
		}
		if err := os.Rename(dst+".part", dst); err != nil {
			return "", err
		}
		added++
	}
	if added+had == 0 {
		return "", fmt.Errorf("nothing in %s could be read as a game", filepath.Base(p))
	}
	msg := fmt.Sprintf("Added %d game(s) from %s", added, filepath.Base(p))
	if !all {
		msg += ": its official USA games, one of each"
	}
	msg += "."
	if had > 0 {
		msg += fmt.Sprintf(" %d were there already.", had)
	}
	if bad > 0 {
		msg += fmt.Sprintf(" %d could not be read.", bad)
	}
	if rest := len(names) - len(pick); rest > 0 {
		msg += fmt.Sprintf(" The other %d (other countries, older versions, unfinished or unofficial ones) were left out; to add one, drop it by itself.", rest)
	}
	return msg, nil
}
