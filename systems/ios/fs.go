package ios

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The app's view of the file system: its bundle (read from the .ipa) and
// its home folder's Documents, Library and tmp (kept in Hopper's storage).
const appHome = "/var/mobile/Applications/00000000-0000-0000-0000-000000000000"

func (m *Machine) homeDir() string { return appHome }

// BundlePath is where the app thinks its bundle is.
func (m *Machine) bundlePath() string {
	return appHome + "/" + strings.TrimSuffix(path.Base(strings.TrimSuffix(m.App.dir, "/")), "/")
}

// hostPath maps a guest path in the app's home (outside the bundle) to a
// file in storage; ok is false for paths elsewhere.
func (m *Machine) hostPath(p string) (string, bool) {
	if m.Android != nil {
		return m.androidHostPath(p)
	}
	p = path.Clean(p)
	if m.StorageDir == "" || !strings.HasPrefix(p, appHome+"/") {
		return "", false
	}
	rel := strings.TrimPrefix(p, appHome+"/")
	if rel == path.Base(m.bundlePath()) || strings.HasPrefix(rel, path.Base(m.bundlePath())+"/") {
		return "", false
	}
	return filepath.Join(m.StorageDir, filepath.FromSlash(rel)), true
}

// bundleRel gives a path's place inside the bundle, if it is in it.
func (m *Machine) bundleRel(p string) (string, bool) {
	if m.Android != nil {
		return "", false
	}
	p = path.Clean(p)
	b := m.bundlePath()
	if p == b {
		return "", true
	}
	if strings.HasPrefix(p, b+"/") {
		return strings.TrimPrefix(p, b+"/"), true
	}
	return "", false
}

func (m *Machine) readGuestFile(p string) ([]byte, error) {
	if b, ok := m.androidFile(p); ok {
		return b, nil
	}
	if b, ok := m.systemFont(p); ok {
		return b, nil
	}
	if rel, ok := m.bundleRel(p); ok {
		// the bundle doesn't change: keep what was read (callers don't
		// modify it), up to a budget, dropping what was used longest ago
		// (Unity apps open their big asset files more than once: Planes
		// Storybook reads its 350 MB resources.assets twice)
		if b, ok := m.bundleCache[rel]; ok {
			m.bundleUse(rel)
			return b, nil
		}
		b, err := m.App.ReadFile(rel)
		if err == nil && len(b) <= bundleCacheMax {
			if m.bundleCache == nil {
				m.bundleCache = map[string][]byte{}
			}
			for m.bundleCacheSize+len(b) > bundleCacheMax && len(m.bundleOrder) > 0 {
				old := m.bundleOrder[0]
				m.bundleOrder = m.bundleOrder[1:]
				m.bundleCacheSize -= len(m.bundleCache[old])
				delete(m.bundleCache, old)
			}
			m.bundleCache[rel] = b
			m.bundleCacheSize += len(b)
			m.bundleOrder = append(m.bundleOrder, rel)
		}
		return b, err
	}
	if hp, ok := m.hostPath(p); ok {
		return os.ReadFile(hp)
	}
	return nil, errors.New("no such file")
}

func (m *Machine) writeGuestFile(p string, b []byte) error {
	hp, ok := m.hostPath(p)
	if !ok {
		return errors.New("read-only")
	}
	if err := os.MkdirAll(filepath.Dir(hp), 0o755); err != nil {
		return err
	}
	return os.WriteFile(hp, b, 0o644)
}

// stat reports whether a guest path exists and is a folder.
func (m *Machine) stat(p string) (exists, dir bool, size int64, mod time.Time) {
	if b, ok := m.androidFile(p); ok {
		return true, false, int64(len(b)), time.Time{}
	}
	if b, ok := m.systemFont(p); ok {
		return true, false, int64(len(b)), time.Time{}
	}
	if m.Android != nil && m.androidDirExists(p) {
		return true, true, 0, time.Time{}
	}
	if rel, ok := m.bundleRel(p); ok {
		if rel == "" {
			return true, true, 0, time.Time{}
		}
		if f := m.App.byName[m.App.dir+rel]; f != nil && !strings.HasSuffix(f.Name, "/") {
			return true, false, int64(f.UncompressedSize64), f.Modified
		}
		if m.App.HasFile(rel) {
			return true, true, 0, time.Time{}
		}
		return false, false, 0, time.Time{}
	}
	// the home folder and the standard folders always exist (in the app's
	// storage folder they are made only when something is saved there)
	standard := false
	switch path.Clean(p) {
	case appHome, appHome + "/Documents", appHome + "/Library", appHome + "/Library/Caches", appHome + "/Library/Preferences", appHome + "/tmp", "/", "/var", "/var/mobile", "/var/mobile/Applications":
		standard = true
	}
	if hp, ok := m.hostPath(p); ok {
		fi, err := os.Stat(hp)
		if err != nil {
			return standard, standard, 0, time.Time{}
		}
		return true, fi.IsDir(), fi.Size(), fi.ModTime()
	}
	if standard {
		return true, true, 0, time.Time{}
	}
	return false, false, 0, time.Time{}
}

// listDir lists a guest folder's entries.
func (m *Machine) listDir(p string) []string {
	if rel, ok := m.bundleRel(p); ok {
		prefix := rel
		if prefix != "" {
			prefix += "/"
		}
		seen := map[string]bool{}
		for _, f := range m.App.Files() {
			if strings.HasPrefix(f, prefix) {
				rest := strings.TrimPrefix(f, prefix)
				if i := strings.IndexByte(rest, '/'); i >= 0 {
					rest = rest[:i]
				}
				if rest != "" {
					seen[rest] = true
				}
			}
		}
		var out []string
		for k := range seen {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	if hp, ok := m.hostPath(p); ok {
		es, _ := os.ReadDir(hp)
		var out []string
		for _, e := range es {
			out = append(out, e.Name())
		}
		return out
	}
	return nil
}

func (m *Machine) mkdir(p string) error {
	hp, ok := m.hostPath(p)
	if !ok {
		return errors.New("read-only")
	}
	return os.MkdirAll(hp, 0o755)
}

func (m *Machine) removePath(p string) error {
	hp, ok := m.hostPath(p)
	if !ok {
		return errors.New("read-only")
	}
	return os.RemoveAll(hp)
}

// bundleCacheMax is how much of the bundle's files readGuestFile keeps.
const bundleCacheMax = 512 << 20

// bundleUse moves rel to the most recently used end of bundleOrder.
func (m *Machine) bundleUse(rel string) {
	for i, n := range m.bundleOrder {
		if n == rel {
			copy(m.bundleOrder[i:], m.bundleOrder[i+1:])
			m.bundleOrder[len(m.bundleOrder)-1] = rel
			return
		}
	}
}
