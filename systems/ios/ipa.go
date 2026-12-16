package ios

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

// App is an iOS app package (.ipa): a zip with the app bundle under
// Payload/Name.app/.
type App struct {
	Path       string
	Info       map[string]any
	BundleID   string
	Name       string // the name shown under its icon
	Version    string
	MinOS      string
	Executable string // file name inside the bundle
	iPad       bool   // made for the iPad (1024 x 768)
	iPhone     bool

	zr     *zip.ReadCloser
	dir    string // "Payload/Name.app/"
	byName map[string]*zip.File
}

// OpenIPA reads an .ipa's Info.plist and file list. Close it when done.
func OpenIPA(p string) (*App, error) {
	zr, err := zip.OpenReader(p)
	if err != nil {
		return nil, err
	}
	a := &App{Path: p, zr: zr, byName: map[string]*zip.File{}}
	for _, f := range zr.File {
		a.byName[f.Name] = f
		if a.dir == "" && strings.HasPrefix(f.Name, "Payload/") {
			rest := f.Name[len("Payload/"):]
			if i := strings.Index(rest, ".app/"); i > 0 && !strings.Contains(rest[:i], "/") {
				a.dir = "Payload/" + rest[:i+5]
			}
		}
	}
	if a.dir == "" {
		zr.Close()
		return nil, errors.New("not an iOS app: no Payload/*.app folder")
	}
	b, err := a.ReadFile("Info.plist")
	if err != nil {
		zr.Close()
		return nil, fmt.Errorf("no Info.plist: %w", err)
	}
	v, err := ParsePlist(b)
	if err != nil {
		zr.Close()
		return nil, fmt.Errorf("Info.plist: %w", err)
	}
	info, _ := v.(map[string]any)
	if info == nil {
		zr.Close()
		return nil, errors.New("Info.plist is not a dictionary")
	}
	a.Info = info
	str := func(k string) string { s, _ := info[k].(string); return s }
	a.BundleID = str("CFBundleIdentifier")
	a.Name = str("CFBundleDisplayName")
	if a.Name == "" {
		a.Name = str("CFBundleName")
	}
	if a.Name == "" {
		a.Name = strings.TrimSuffix(path.Base(a.dir), ".app")
	}
	a.Version = str("CFBundleShortVersionString")
	if a.Version == "" {
		a.Version = str("CFBundleVersion")
	}
	a.MinOS = str("MinimumOSVersion")
	a.Executable = str("CFBundleExecutable")
	if fam, ok := info["UIDeviceFamily"].([]any); ok {
		for _, f := range fam {
			switch fmt.Sprint(f) {
			case "1":
				a.iPhone = true
			case "2":
				a.iPad = true
			}
		}
	} else {
		a.iPhone = true
	}
	return a, nil
}

// Close releases the package file.
func (a *App) Close() error { return a.zr.Close() }

// BundleDir is the bundle's folder inside the package ("Payload/X.app/").
func (a *App) BundleDir() string { return a.dir }

// IPad reports whether the app is made for the iPad only.
func (a *App) IPad() bool { return a.iPad && !a.iPhone }

// ReadFile reads a file from the app bundle, by its path inside the bundle.
func (a *App) ReadFile(name string) ([]byte, error) {
	f := a.byName[a.dir+strings.TrimPrefix(name, "/")]
	if f == nil {
		return nil, fmt.Errorf("%s: not in the app", name)
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if n := f.UncompressedSize64; n > 0 && n < 1<<30 {
		// the whole file in one go (ReadAll grows its buffer step by step)
		b := make([]byte, n)
		if _, err := io.ReadFull(r, b); err != nil {
			return nil, err
		}
		return b, nil
	}
	return io.ReadAll(r)
}

// HasFile reports whether the bundle has a file (or folder) by that path.
func (a *App) HasFile(name string) bool {
	name = a.dir + strings.Trim(name, "/")
	if a.byName[name] != nil || a.byName[name+"/"] != nil {
		return true
	}
	for n := range a.byName {
		if strings.HasPrefix(n, name+"/") {
			return true
		}
	}
	return false
}

// Files lists the bundle's files, as paths inside the bundle.
func (a *App) Files() []string {
	var out []string
	for _, f := range a.zr.File {
		if strings.HasPrefix(f.Name, a.dir) && !strings.HasSuffix(f.Name, "/") {
			out = append(out, f.Name[len(a.dir):])
		}
	}
	return out
}

// Icon returns the app's largest PNG icon (still in Apple's iPhone PNG form
// for most apps), or nil.
func (a *App) Icon() []byte {
	var names []string
	add := func(v any) {
		switch v := v.(type) {
		case string:
			names = append(names, v)
		case []any:
			for _, x := range v {
				if s, ok := x.(string); ok {
					names = append(names, s)
				}
			}
		}
	}
	add(a.Info["CFBundleIconFile"])
	add(a.Info["CFBundleIconFiles"])
	if icons, ok := a.Info["CFBundleIcons"].(map[string]any); ok {
		if p, ok := icons["CFBundlePrimaryIcon"].(map[string]any); ok {
			add(p["CFBundleIconFiles"])
		}
	}
	names = append(names, "Icon-72@2x.png", "Icon@2x.png", "Icon-72.png", "Icon.png")
	var best []byte
	for _, n := range names {
		for _, try := range []string{n, n + ".png"} {
			if b, err := a.ReadFile(try); err == nil && len(b) > len(best) {
				best = b
			}
		}
	}
	return best
}
