package ios

import (
	"io"
	"path"
	"sort"
	"strings"
)

// libandroid's asset manager: the .apk's assets folder.

type aAsset struct {
	data []byte
	pos  int64
	off  int64 // where its bytes start in the .apk (stored files), or -1
}

func registerAssets(m *Machine) {
	reg := m.Register
	assets := map[uint32]*aAsset{}
	var next uint32 = 0x7800
	dirs := map[uint32][]string{}
	reg("_AAssetManager_fromJava", func(m *Machine) { m.Ret(0x7700) })
	reg("_AAssetManager_open", func(m *Machine) {
		a := m.Android
		name := strings.TrimPrefix(path.Clean(m.cstring(m.Arg(1))), "/")
		f, err := a.apk.Open("assets/" + name)
		if err != nil {
			m.Ret(0)
			return
		}
		b, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			m.Ret(0)
			return
		}
		off := int64(-1)
		for _, zf := range a.apk.File {
			if zf.Name == "assets/"+name && zf.Method == 0 {
				if o, err := zf.DataOffset(); err == nil {
					off = o
				}
			}
		}
		next++
		assets[next] = &aAsset{data: b, off: off}
		m.Ret(next)
	})
	get := func(m *Machine) *aAsset { return assets[m.Arg(0)] }
	// funopen(cookie, read, write, seek, close): a FILE over functions of
	// the app's. Apps use it to read an AAsset through stdio (LeapFrog's
	// engine opens every file of its own that way); with an asset as the
	// cookie the FILE reads the asset's bytes directly.
	reg("_funopen", func(m *Machine) {
		a := assets[m.Arg(0)]
		if a == nil || m.Arg(2) != 0 {
			m.Ret(0)
			return
		}
		id := m.fileID(&cFile{data: a.data[a.pos:]})
		p := m.malloc(88)         // sizeof(FILE)
		clear(m.bytes(p, 88))     // its flags word read by feof, among others
		m.w16(p+14, uint16(id+2)) // _file: its descriptor (fileno, as a macro, reads it)
		m.w32(p, id)
		m.Ret(p)
	})
	reg("_AAsset_close", func(m *Machine) { delete(assets, m.Arg(0)); m.Ret(0) })
	reg("_AAsset_read", func(m *Machine) {
		a := get(m)
		if a == nil {
			m.Ret(^uint32(0))
			return
		}
		n := min(int64(m.Arg(2)), int64(len(a.data))-a.pos)
		if n <= 0 {
			m.Ret(0)
			return
		}
		copy(m.bytes(m.Arg(1), uint32(n)), a.data[a.pos:a.pos+n])
		a.pos += n
		m.Ret(uint32(n))
	})
	seek := func(a *aAsset, off int64, whence uint32) int64 {
		switch whence {
		case 1:
			off += a.pos
		case 2:
			off += int64(len(a.data))
		}
		if off < 0 || off > int64(len(a.data)) {
			return -1
		}
		a.pos = off
		return off
	}
	reg("_AAsset_seek", func(m *Machine) {
		a := get(m)
		if a == nil {
			m.Ret(^uint32(0))
			return
		}
		m.Ret(uint32(seek(a, int64(int32(m.Arg(1))), m.Arg(2))))
	})
	reg("_AAsset_seek64", func(m *Machine) { // (asset, off64 in r2:r3, whence on the stack)
		a := get(m)
		if a == nil {
			m.Ret64(^uint64(0))
			return
		}
		m.Ret64(uint64(seek(a, int64(uint64(m.Arg(2))|uint64(m.Arg(3))<<32), m.Arg(4))))
	})
	reg("_AAsset_getLength", func(m *Machine) {
		if a := get(m); a != nil {
			m.Ret(uint32(len(a.data)))
			return
		}
		m.Ret(0)
	})
	reg("_AAsset_getLength64", func(m *Machine) {
		if a := get(m); a != nil {
			m.Ret64(uint64(len(a.data)))
			return
		}
		m.Ret64(0)
	})
	reg("_AAsset_getRemainingLength", func(m *Machine) {
		if a := get(m); a != nil {
			m.Ret(uint32(int64(len(a.data)) - a.pos))
			return
		}
		m.Ret(0)
	})
	reg("_AAsset_getRemainingLength64", func(m *Machine) {
		if a := get(m); a != nil {
			m.Ret64(uint64(int64(len(a.data)) - a.pos))
			return
		}
		m.Ret64(0)
	})
	reg("_AAsset_isAllocated", func(m *Machine) { m.Ret(1) })
	reg("_AAsset_getBuffer", func(m *Machine) {
		a := get(m)
		if a == nil {
			m.Ret(0)
			return
		}
		p := m.malloc(uint32(len(a.data)) + 1)
		copy(m.bytes(p, uint32(len(a.data))), a.data)
		m.Ret(p)
	})
	// a stored asset can be read from the .apk file itself, at an offset
	reg("_AAsset_openFileDescriptor", func(m *Machine) {
		a := get(m)
		if a == nil || a.off < 0 {
			m.Ret(^uint32(0))
			return
		}
		id := m.fileID(&cFile{data: m.Android.apkData})
		m.w32(m.Arg(1), uint32(a.off))
		m.w32(m.Arg(2), uint32(len(a.data)))
		m.Ret(id + 2) // descriptors are file ids + 2
	})
	reg("_AAssetManager_openDir", func(m *Machine) {
		dir := strings.Trim(path.Clean("assets/"+m.cstring(m.Arg(1))), "/") + "/"
		var names []string
		for _, f := range m.Android.apk.File {
			if rest, ok := strings.CutPrefix(f.Name, dir); ok && rest != "" && !strings.Contains(rest, "/") {
				names = append(names, rest)
			}
		}
		sort.Strings(names)
		next++
		dirs[next] = names
		m.Ret(next)
	})
	reg("_AAssetDir_getNextFileName", func(m *Machine) {
		d := dirs[m.Arg(0)]
		if len(d) == 0 {
			m.Ret(0)
			return
		}
		dirs[m.Arg(0)] = d[1:]
		m.Ret(m.newCString(d[0]))
	})
	reg("_AAssetDir_rewind", func(m *Machine) { m.Ret(0) })
	reg("_AAssetDir_close", func(m *Machine) { delete(dirs, m.Arg(0)); m.Ret(0) })
}
