package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// The library cache keeps what the Games page learnt about each file (its
// name, version, icon, whether it plays, or that it is not a game) in
// Storage\library-cache.json, so the next start lists everything without
// opening the files again; a file whose size or time changes is read anew.

type libCacheEnt struct {
	Size      int64  `json:"s"`
	Mod       int64  `json:"m"` // the file's modification time, Unix nanoseconds
	Skip      bool   `json:"x,omitempty"`
	Title     string `json:"t,omitempty"`
	Version   string `json:"v,omitempty"`
	Readable  bool   `json:"r,omitempty"`
	Status    string `json:"st,omitempty"`
	Lightning bool   `json:"l,omitempty"`
	Icon      []byte `json:"i,omitempty"` // PNG or JPEG as the file has it
}

func (e libCacheEnt) stamped(fi os.FileInfo) libCacheEnt {
	e.Size, e.Mod = fi.Size(), fi.ModTime().UnixNano()
	return e
}

type libCache struct {
	mu sync.Mutex
	m  map[string]libCacheEnt // console ID|path
}

func newLibCache() *libCache { return &libCache{m: map[string]libCacheEnt{}} }

func (c *libCache) get(key string, fi os.FileInfo) (libCacheEnt, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[key]
	if !ok || e.Size != fi.Size() || e.Mod != fi.ModTime().UnixNano() {
		return libCacheEnt{}, false
	}
	return e, true
}

func (c *libCache) put(key string, e libCacheEnt) {
	c.mu.Lock()
	c.m[key] = e
	c.mu.Unlock()
}

// libCachePath: version 1 of the file's layout.
func (a *App) libCachePath() string {
	return filepath.Join(a.Dir, "Storage", "library-cache.json")
}

var libCacheMu sync.Mutex // the App's cache and its file

// libCache is the cache as last kept (read from the file the first time).
func (a *App) libCache() *libCache {
	libCacheMu.Lock()
	defer libCacheMu.Unlock()
	if a.libc == nil {
		a.libc = newLibCache()
		if b, err := os.ReadFile(a.libCachePath()); err == nil {
			var f struct {
				Version int                    `json:"version"`
				Files   map[string]libCacheEnt `json:"files"`
			}
			if json.Unmarshal(b, &f) == nil && f.Version == 1 && f.Files != nil {
				a.libc.m = f.Files
			}
		}
	}
	return a.libc
}

// keepLibCache makes the entries seen by a scan the cache, writing the file
// when anything changed (files gone are dropped).
func (a *App) keepLibCache(old, fresh *libCache) {
	libCacheMu.Lock()
	defer libCacheMu.Unlock()
	old.mu.Lock()
	fresh.mu.Lock()
	same := len(old.m) == len(fresh.m)
	if same {
		for k, e := range fresh.m {
			o, ok := old.m[k]
			if !ok || o.Size != e.Size || o.Mod != e.Mod || o.Skip != e.Skip || o.Title != e.Title || o.Status != e.Status || o.Readable != e.Readable {
				same = false
				break
			}
		}
	}
	files := fresh.m
	fresh.mu.Unlock()
	old.mu.Unlock()
	a.libc = fresh
	if same {
		return
	}
	b, err := json.Marshal(struct {
		Version int                    `json:"version"`
		Files   map[string]libCacheEnt `json:"files"`
	}{1, files})
	if err != nil {
		return
	}
	p := a.libCachePath()
	os.MkdirAll(filepath.Dir(p), 0o755)
	// through a temporary file, so a crash never leaves it half-written
	if os.WriteFile(p+".tmp", b, 0o644) == nil {
		os.Rename(p+".tmp", p)
	}
}
