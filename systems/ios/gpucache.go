package ios

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unsafe"
)

// ShaderCacheDir, when set before a game starts on the graphics card, is
// where the card's finished shader programs are kept between runs. A game
// builds dozens or hundreds of programs as a level loads (a frame of more
// than half a second in SpongeBob); kept, each comes back from the card's
// own binary form at once on the next run (glProgramBinary), and the
// shaders behind it are never compiled at all.
var ShaderCacheDir string

// progCache keeps programs as the card's binaries, keyed by the card and
// driver, the shaders' sources and the attribute places asked for.
type progCache struct {
	dir    string
	driver string
	good   map[string]bool // shaders known to compile (by source hash)
	shader map[uint32]*cacheShader
	prog   map[uint32]*cacheProg
	hits   int
	misses int
}

type cacheShader struct {
	src     string
	pending bool // not compiled yet: the program may come from the cache
}

type cacheProg struct {
	shaders []uint32
	binds   []string
}

func hashStr(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		var n [8]byte
		binary.LittleEndian.PutUint64(n[:], uint64(len(p)))
		h.Write(n[:])
		h.Write([]byte(p))
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// newProgCache opens (making) the cache folder for this card and driver;
// nil when there is none or the card can't hand programs back.
func (s *gpuState) newProgCache(driver string) *progCache {
	if ShaderCacheDir == "" || os.Getenv("HOPPER_SHADERCACHE") == "0" ||
		s.proc("glGetProgramBinary") == 0 || s.proc("glProgramBinary") == 0 {
		return nil
	}
	var n int32
	s.call("glGetIntegerv", "ip", 0x87FE, uintptr(unsafe.Pointer(&n))) // NUM_PROGRAM_BINARY_FORMATS
	if n <= 0 {
		return nil
	}
	dir := filepath.Join(ShaderCacheDir, hashStr(driver)[:12])
	if os.MkdirAll(dir, 0o755) != nil {
		return nil
	}
	c := &progCache{dir: dir, driver: driver, good: map[string]bool{}, shader: map[uint32]*cacheShader{}, prog: map[uint32]*cacheProg{}}
	if b, err := os.ReadFile(filepath.Join(dir, "compiled.txt")); err == nil {
		for _, l := range strings.Fields(string(b)) {
			c.good[l] = true
		}
	}
	return c
}

func (c *progCache) markGood(src string) {
	k := hashStr(src)
	if c.good[k] {
		return
	}
	c.good[k] = true
	// opened for each line and closed again: a file left open keeps
	// Windows from moving the app's folder (Reset progress said "Access is
	// denied" after a game had run)
	if f, err := os.OpenFile(filepath.Join(c.dir, "compiled.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		f.WriteString(k + "\n")
		f.Close()
	}
}

// registerProgCache puts the cache in front of the calls it has to see.
func (m *Machine) registerProgCache(reg func(string, HostFunc)) {
	s := m.gpu
	c := s.cache
	if c == nil {
		return
	}
	compile := func(sh uint32) bool {
		s.call("glCompileShader", "i", uintptr(sh))
		var st int32
		s.call("glGetShaderiv", "iip", uintptr(sh), 0x8B81, uintptr(unsafe.Pointer(&st)))
		if cs := c.shader[sh]; cs != nil {
			cs.pending = false
			if st != 0 {
				c.markGood(cs.src)
			}
		}
		return st != 0
	}
	reg("glCompileShader", func(m *Machine) {
		sh := m.Arg(0)
		if cs := c.shader[sh]; cs != nil && c.good[hashStr(cs.src)] {
			cs.pending = true // compiled when (if ever) a program needs it
			return
		}
		if !compile(sh) && s.errs["compile"] < 8 {
			s.errs["compile"]++
			s.log("gpu: a shader didn't compile:\n%s", s.src[sh])
		}
	})
	// a shader not compiled yet answers as the compiled one did
	reg("glGetShaderiv", func(m *Machine) {
		sh, pname, out := m.Arg(0), m.Arg(1), m.Arg(2)
		if cs := c.shader[sh]; cs != nil && cs.pending {
			switch pname {
			case 0x8B81: // COMPILE_STATUS
				m.w32(out, 1)
				return
			case 0x8B84: // INFO_LOG_LENGTH
				m.w32(out, 0)
				return
			}
		}
		s.call("glGetShaderiv", "iip", uintptr(sh), uintptr(pname), m.hostPtr(out))
	})
	reg("glGetShaderInfoLog", func(m *Machine) {
		sh := m.Arg(0)
		if cs := c.shader[sh]; cs != nil && cs.pending {
			if m.Arg(2) != 0 {
				m.w32(m.Arg(2), 0)
			}
			if m.Arg(3) != 0 && m.Arg(1) > 0 {
				m.w8(m.Arg(3), 0)
			}
			return
		}
		s.call("glGetShaderInfoLog", "iipp", uintptr(sh), uintptr(m.Arg(1)), m.hostPtr(m.Arg(2)), m.hostPtr(m.Arg(3)))
	})
	reg("glAttachShader", func(m *Machine) {
		p, sh := m.Arg(0), m.Arg(1)
		cp := c.prog[p]
		if cp == nil {
			cp = &cacheProg{}
			c.prog[p] = cp
		}
		cp.shaders = append(cp.shaders, sh)
		s.call("glAttachShader", "ii", uintptr(p), uintptr(sh))
	})
	reg("glDetachShader", func(m *Machine) {
		p, sh := m.Arg(0), m.Arg(1)
		if cp := c.prog[p]; cp != nil {
			for i, x := range cp.shaders {
				if x == sh {
					cp.shaders = append(cp.shaders[:i], cp.shaders[i+1:]...)
					break
				}
			}
		}
		s.call("glDetachShader", "ii", uintptr(p), uintptr(sh))
	})
	reg("glBindAttribLocation", func(m *Machine) {
		p, i, name := m.Arg(0), m.Arg(1), m.Arg(2)
		cp := c.prog[p]
		if cp == nil {
			cp = &cacheProg{}
			c.prog[p] = cp
		}
		cp.binds = append(cp.binds, m.cstring(name)+"="+strconv.Itoa(int(i)))
		s.call("glBindAttribLocation", "iip", uintptr(p), uintptr(i), m.hostPtr(name))
	})
	reg("glDeleteProgram", func(m *Machine) {
		delete(c.prog, m.Arg(0))
		s.call("glDeleteProgram", "i", uintptr(m.Arg(0)))
	})
	reg("glLinkProgram", func(m *Machine) {
		p := m.Arg(0)
		delete(s.nudgeLoc, p)
		cp := c.prog[p]
		var key string
		if cp != nil {
			parts := []string{c.driver}
			for _, sh := range cp.shaders {
				if cs := c.shader[sh]; cs != nil {
					parts = append(parts, cs.src)
				} else {
					parts = append(parts, "?") // a source not seen: no caching
					cp = nil
					break
				}
			}
			if cp != nil {
				parts = append(parts, strings.Join(cp.binds, ";"))
				key = hashStr(parts...)
			}
		}
		file := ""
		if key != "" {
			file = filepath.Join(c.dir, key+".bin")
			if b, err := os.ReadFile(file); err == nil && len(b) > 4 {
				format := binary.LittleEndian.Uint32(b)
				s.call("glProgramBinary", "iipi", uintptr(p), uintptr(format), uintptr(unsafe.Pointer(&b[4])), uintptr(len(b)-4))
				var st int32
				s.call("glGetProgramiv", "iip", uintptr(p), 0x8B82, uintptr(unsafe.Pointer(&st)))
				if st != 0 {
					c.hits++
					return
				}
				os.Remove(file) // the driver no longer takes it
			}
		}
		c.misses++
		// the real thing: the shaders compiled now if they were put off
		if cp != nil {
			for _, sh := range cp.shaders {
				if cs := c.shader[sh]; cs != nil && cs.pending {
					compile(sh)
				}
			}
		}
		if s.es || s.proc("glProgramParameteri") != 0 {
			s.call("glProgramParameteri", "iii", uintptr(p), 0x8257, 1) // PROGRAM_BINARY_RETRIEVABLE_HINT
		}
		s.call("glLinkProgram", "i", uintptr(p))
		var st int32
		s.call("glGetProgramiv", "iip", uintptr(p), 0x8B82, uintptr(unsafe.Pointer(&st)))
		if st == 0 {
			if ok, why := s.progLog(p); !ok && s.errs["link"] < 8 {
				s.errs["link"]++
				s.log("gpu: a program didn't link: %s", why)
			}
			return
		}
		if file == "" {
			return
		}
		var n int32
		s.call("glGetProgramiv", "iip", uintptr(p), 0x8741, uintptr(unsafe.Pointer(&n))) // PROGRAM_BINARY_LENGTH
		if n <= 0 || n > 64<<20 {
			return
		}
		buf := make([]byte, 4+int(n))
		var got int32
		var format uint32
		s.call("glGetProgramBinary", "iippp", uintptr(p), uintptr(n), uintptr(unsafe.Pointer(&got)), uintptr(unsafe.Pointer(&format)), uintptr(unsafe.Pointer(&buf[4])))
		if got <= 0 || got > n {
			return
		}
		binary.LittleEndian.PutUint32(buf, format)
		buf = buf[:4+int(got)]
		go func() { // written beside, then put in place whole
			if os.WriteFile(file+".tmp", buf, 0o644) == nil {
				os.Rename(file+".tmp", file)
			}
		}()
	})
}

// progLog is a program's link status and log.
func (s *gpuState) progLog(p uint32) (bool, string) {
	var st int32
	s.call("glGetProgramiv", "iip", uintptr(p), 0x8B82, uintptr(unsafe.Pointer(&st)))
	if st != 0 {
		return true, ""
	}
	buf := make([]byte, 2048)
	var n int32
	s.call("glGetProgramInfoLog", "iipp", uintptr(p), uintptr(len(buf)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0])))
	return false, string(buf[:max(0, min(int(n), len(buf)))])
}
