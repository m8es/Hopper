package ios

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// stdio on the app's files; FILE* values are small guest blocks whose
// first word indexes m.files.

func (m *Machine) fileOf(p uint32) *cFile {
	if p == 0 {
		return nil
	}
	return m.files[m.r32(p)]
}

func registerStdio(m *Machine) {
	o := m.objc
	m.files = map[uint32]*cFile{}
	newFile := func(f *cFile) uint32 {
		m.nextFile++
		id := m.nextFile
		m.files[id] = f
		p := m.malloc(88) // sizeof(FILE)
		m.w32(p, id)
		return p
	}
	stdout := newFile(&cFile{std: 1})
	stderr := newFile(&cFile{std: 2})
	stdin := newFile(&cFile{})
	ptrVar := func(v uint32) func(m *Machine) uint32 {
		return func(m *Machine) uint32 {
			p := m.malloc(4)
			m.w32(p, v)
			return p
		}
	}
	dataSymbols["___stdoutp"] = ptrVar(stdout)
	dataSymbols["___stderrp"] = ptrVar(stderr)
	dataSymbols["___stdinp"] = ptrVar(stdin)
	var line [3]strings.Builder
	out := func(f *cFile, s string) {
		if f.std != 0 {
			line[f.std].WriteString(s)
			for {
				str := line[f.std].String()
				i := strings.IndexByte(str, '\n')
				if i < 0 {
					break
				}
				m.Log("ios: %s: %s", map[int]string{1: "stdout", 2: "stderr"}[f.std], str[:i])
				line[f.std].Reset()
				line[f.std].WriteString(str[i+1:])
			}
			return
		}
		if f.write == "" {
			f.err = true
			return
		}
		b := []byte(s)
		for len(f.data) < f.pos {
			f.data = append(f.data, 0)
		}
		n := copy(f.data[f.pos:], b)
		f.data = append(f.data, b[n:]...)
		f.pos += len(b)
	}
	reg := m.Register
	reg("_fopen", func(m *Machine) {
		p, mode := m.cstring(m.Arg(0)), m.cstring(m.Arg(1))
		f := &cFile{}
		if strings.ContainsAny(mode, "wa+") {
			hp, ok := m.hostPath(p)
			if !ok {
				m.Ret(0)
				return
			}
			f.write = hp
			if !strings.Contains(mode, "w") {
				f.data, _ = os.ReadFile(hp)
			}
			if strings.Contains(mode, "a") {
				f.pos = len(f.data)
			}
			os.MkdirAll(filepath.Dir(hp), 0o755)
		} else {
			b, err := m.readGuestFile(p)
			if err != nil {
				m.Ret(0)
				return
			}
			f.data = b
		}
		m.Ret(newFile(f))
	})
	reg("_fclose", func(m *Machine) {
		if m.Arg(0) == 0 {
			m.Ret(0xffffffff) // EOF, as Libc does for NULL
			return
		}
		f := m.fileOf(m.Arg(0))
		if f != nil && f.write != "" {
			os.WriteFile(f.write, f.data, 0o644)
		}
		delete(m.files, m.r32(m.Arg(0)))
		m.free(m.Arg(0))
		m.Ret(0)
	})
	reg("_fflush", func(m *Machine) {
		if f := m.fileOf(m.Arg(0)); f != nil && f.write != "" {
			os.WriteFile(f.write, f.data, 0o644)
		}
		m.Ret(0)
	})
	reg("_fread", func(m *Machine) {
		buf, size, n, f := m.Arg(0), m.Arg(1), m.Arg(2), m.fileOf(m.Arg(3))
		if f == nil || size == 0 {
			m.Ret(0)
			return
		}
		want := int(size * n)
		avail := len(f.data) - f.pos
		if avail < 0 {
			avail = 0
		}
		if want > avail {
			want = avail - avail%int(size)
			f.eof = true
		}
		copy(m.bytes(buf, uint32(want)), f.data[f.pos:f.pos+want])
		f.pos += want
		m.Ret(uint32(want) / size)
	})
	reg("_fwrite", func(m *Machine) {
		buf, size, n, f := m.Arg(0), m.Arg(1), m.Arg(2), m.fileOf(m.Arg(3))
		if f == nil {
			m.Ret(0)
			return
		}
		out(f, string(m.bytes(buf, size*n)))
		m.Ret(n)
	})
	reg("_fseek", func(m *Machine) {
		f := m.fileOf(m.Arg(0))
		if f == nil {
			m.Ret(0xffffffff)
			return
		}
		off := int(int32(m.Arg(1)))
		switch m.Arg(2) {
		case 0:
			f.pos = off
		case 1:
			f.pos += off
		case 2:
			f.pos = len(f.data) + off
		}
		if f.pos < 0 {
			f.pos = 0
		}
		f.eof = false
		m.Ret(0)
	})
	reg("_fseeko", m.importFn("_fseek"))
	reg("_ftell", func(m *Machine) {
		if f := m.fileOf(m.Arg(0)); f != nil {
			m.Ret(uint32(f.pos))
			return
		}
		m.Ret(0xffffffff)
	})
	reg("_ftello", m.importFn("_ftell"))
	reg("_rewind", func(m *Machine) {
		if f := m.fileOf(m.Arg(0)); f != nil {
			f.pos, f.eof = 0, false
		}
	})
	reg("_feof", func(m *Machine) {
		f := m.fileOf(m.Arg(0))
		m.Ret(b2w(f != nil && (f.eof || f.pos >= len(f.data) && f.std == 0 && f.write == "")))
	})
	reg("_ferror", func(m *Machine) { f := m.fileOf(m.Arg(0)); m.Ret(b2w(f != nil && f.err)) })
	reg("_clearerr", func(m *Machine) {
		if f := m.fileOf(m.Arg(0)); f != nil {
			f.eof, f.err = false, false
		}
	})
	reg("_fileno", func(m *Machine) { m.Ret(m.r32(m.Arg(0)) + 2) })
	getc := func(m *Machine) {
		f := m.fileOf(m.Arg(0))
		if f == nil || f.pos >= len(f.data) {
			if f != nil {
				f.eof = true
			}
			m.Ret(0xffffffff)
			return
		}
		m.Ret(uint32(f.data[f.pos]))
		f.pos++
	}
	reg("_fgetc", getc)
	reg("_getc", getc)
	reg("_ungetc", func(m *Machine) {
		if f := m.fileOf(m.Arg(1)); f != nil && f.pos > 0 {
			f.pos--
			f.eof = false
		}
		m.Ret(m.Arg(0))
	})
	reg("_fgets", func(m *Machine) {
		buf, n, f := m.Arg(0), int(m.Arg(1)), m.fileOf(m.Arg(2))
		if f == nil || f.pos >= len(f.data) || n <= 1 {
			if f != nil {
				f.eof = true
			}
			m.Ret(0)
			return
		}
		end := f.pos
		for end < len(f.data) && end-f.pos < n-1 {
			end++
			if f.data[end-1] == '\n' {
				break
			}
		}
		s := f.data[f.pos:end]
		f.pos = end
		b := m.bytes(buf, uint32(len(s))+1)
		copy(b, s)
		b[len(s)] = 0
		m.Ret(buf)
	})
	reg("_fputc", func(m *Machine) {
		if f := m.fileOf(m.Arg(1)); f != nil {
			out(f, string([]byte{byte(m.Arg(0))}))
		}
		m.Ret(m.Arg(0) & 0xff)
	})
	reg("_putc", m.importFn("_fputc"))
	reg("_fputs", func(m *Machine) {
		if f := m.fileOf(m.Arg(1)); f != nil {
			out(f, m.cstring(m.Arg(0)))
		}
		m.Ret(0)
	})
	reg("_puts", func(m *Machine) { out(m.files[1], m.cstring(m.Arg(0))+"\n"); m.Ret(0) })
	reg("_putchar", func(m *Machine) { out(m.files[1], string([]byte{byte(m.Arg(0))})); m.Ret(m.Arg(0)) })
	reg("_printf", func(m *Machine) {
		s := m.cformat(m.cstring(m.Arg(0)), &varargs{m: m, idx: 1}, false)
		out(m.files[1], s)
		m.Ret(uint32(len(s)))
	})
	reg("_fprintf", func(m *Machine) {
		s := m.cformat(m.cstring(m.Arg(1)), &varargs{m: m, idx: 2}, false)
		if f := m.fileOf(m.Arg(0)); f != nil {
			out(f, s)
		}
		m.Ret(uint32(len(s)))
	})
	reg("_vfprintf", func(m *Machine) {
		s := m.cformat(m.cstring(m.Arg(1)), &varargs{m: m, va: m.Arg(2)}, false)
		if f := m.fileOf(m.Arg(0)); f != nil {
			out(f, s)
		}
		m.Ret(uint32(len(s)))
	})
	reg("_vprintf", func(m *Machine) {
		s := m.cformat(m.cstring(m.Arg(0)), &varargs{m: m, va: m.Arg(1)}, false)
		out(m.files[1], s)
		m.Ret(uint32(len(s)))
	})
	put := func(buf, max uint32, s string) {
		if max == 0 {
			return
		}
		if uint32(len(s)) >= max {
			s = s[:max-1]
		}
		b := m.bytes(buf, uint32(len(s))+1)
		copy(b, s)
		b[len(s)] = 0
	}
	reg("_sprintf", func(m *Machine) {
		s := m.cformat(m.cstring(m.Arg(1)), &varargs{m: m, idx: 2}, false)
		put(m.Arg(0), uint32(len(s))+1, s)
		m.Ret(uint32(len(s)))
	})
	reg("___sprintf_chk", func(m *Machine) {
		s := m.cformat(m.cstring(m.Arg(3)), &varargs{m: m, idx: 4}, false)
		put(m.Arg(0), uint32(len(s))+1, s)
		m.Ret(uint32(len(s)))
	})
	reg("_snprintf", func(m *Machine) {
		s := m.cformat(m.cstring(m.Arg(2)), &varargs{m: m, idx: 3}, false)
		put(m.Arg(0), m.Arg(1), s)
		m.Ret(uint32(len(s)))
	})
	reg("___snprintf_chk", func(m *Machine) {
		s := m.cformat(m.cstring(m.Arg(4)), &varargs{m: m, idx: 5}, false)
		put(m.Arg(0), m.Arg(1), s)
		m.Ret(uint32(len(s)))
	})
	reg("_vsnprintf", func(m *Machine) {
		s := m.cformat(m.cstring(m.Arg(2)), &varargs{m: m, va: m.Arg(3)}, false)
		put(m.Arg(0), m.Arg(1), s)
		m.Ret(uint32(len(s)))
	})
	reg("_vsprintf", func(m *Machine) {
		s := m.cformat(m.cstring(m.Arg(1)), &varargs{m: m, va: m.Arg(2)}, false)
		put(m.Arg(0), uint32(len(s))+1, s)
		m.Ret(uint32(len(s)))
	})
	reg("_sscanf", func(m *Machine) { m.Ret(uint32(m.scanf(m.cstring(m.Arg(0)), m.cstring(m.Arg(1)), 2))) })
	reg("_fscanf", func(m *Machine) {
		f := m.fileOf(m.Arg(0))
		if f == nil {
			m.Ret(0xffffffff)
			return
		}
		rest := string(f.data[min(f.pos, len(f.data)):])
		n, used := m.scanfN(rest, m.cstring(m.Arg(1)), 2)
		f.pos += used
		m.Ret(uint32(n))
	})
	reg("_setvbuf", func(m *Machine) { m.Ret(0) })
	reg("_freopen", func(m *Machine) { m.Ret(m.Arg(2)) })
	reg("_tmpfile", func(m *Machine) {
		m.nextFile++
		m.Ret(newFile(&cFile{write: filepath.Join(m.StorageDir, "tmp", fmt.Sprintf("tmpfile%d", m.nextFile))}))
	})
	reg("_tmpnam", func(m *Machine) {
		m.nextFile++
		m.Ret(o.constCString(fmt.Sprintf("%s/tmp/tmp%d", appHome, m.nextFile)))
	})
	reg("_remove", func(m *Machine) {
		if m.removePath(m.cstring(m.Arg(0))) != nil {
			m.Ret(0xffffffff)
			return
		}
		m.Ret(0)
	})
	reg("_unlink", m.importFn("_remove"))
	reg("_rename", func(m *Machine) {
		a, okA := m.hostPath(m.cstring(m.Arg(0)))
		b, okB := m.hostPath(m.cstring(m.Arg(1)))
		if !okA || !okB || os.Rename(a, b) != nil {
			m.Ret(0xffffffff)
			return
		}
		m.Ret(0)
	})
	reg("_mkdir", func(m *Machine) {
		if m.mkdir(m.cstring(m.Arg(0))) != nil {
			m.Ret(0xffffffff)
			return
		}
		m.Ret(0)
	})
	reg("_chdir", func(m *Machine) { m.Ret(0) })
	reg("_access", func(m *Machine) {
		ok, _, _, _ := m.stat(m.cstring(m.Arg(0)))
		if ok {
			m.Ret(0)
		} else {
			m.Ret(0xffffffff)
		}
	})
	reg("_stat", func(m *Machine) {
		ok, dir, size, mod := m.stat(m.cstring(m.Arg(0)))
		if !ok {
			m.Ret(0xffffffff)
			return
		}
		st := m.Arg(1) // struct stat (iOS, 32-bit): st_mode at 8, st_size at 48 (64-bit)
		clear(m.bytes(st, 96))
		mode := uint32(0o100644)
		if dir {
			mode = 0o40755
		}
		m.w16(st+4, uint16(mode))
		m.w64(st+48, uint64(size))
		m.w32(st+24, uint32(mod.Unix()))
		m.Ret(0)
	})
	reg("_lstat", m.importFn("_stat"))
	reg("_utime", func(m *Machine) { m.Ret(0) })
	reg("_setxattr", func(m *Machine) { m.Ret(0) })
	reg("_close", func(m *Machine) { m.Ret(0) })
	reg("_fcntl", func(m *Machine) { m.Ret(0) })
}

// scanf parses s with a C format, storing through pointer arguments that
// start at argument index first. It returns the count assigned.
func (m *Machine) scanf(s, f string, first int) int {
	n, _ := m.scanfN(s, f, first)
	return n
}

func (m *Machine) scanfN(s, f string, first int) (int, int) {
	v := &varargs{m: m, idx: first}
	si, n := 0, 0
	skip := func() {
		for si < len(s) && strings.IndexByte(" \t\n\r", s[si]) >= 0 {
			si++
		}
	}
	for fi := 0; fi < len(f); fi++ {
		c := f[fi]
		if c == ' ' || c == '\t' || c == '\n' {
			skip()
			continue
		}
		if c != '%' {
			if si >= len(s) || s[si] != c {
				return n, si
			}
			si++
			continue
		}
		fi++
		suppress := false
		if fi < len(f) && f[fi] == '*' {
			suppress = true
			fi++
		}
		width := 0
		for fi < len(f) && f[fi] >= '0' && f[fi] <= '9' {
			width = width*10 + int(f[fi]-'0')
			fi++
		}
		long := 0
		for fi < len(f) && strings.IndexByte("hlLq", f[fi]) >= 0 {
			if f[fi] == 'l' {
				long++
			}
			fi++
		}
		if fi >= len(f) {
			break
		}
		conv := f[fi]
		if conv != 'c' && conv != '[' {
			skip()
		}
		if si >= len(s) && conv != '%' {
			if n == 0 {
				return -1, si
			}
			return n, si
		}
		limit := len(s)
		if width > 0 && si+width < limit {
			limit = si + width
		}
		switch conv {
		case 'd', 'i', 'u', 'x', 'X', 'o':
			base := map[byte]int{'d': 10, 'i': 0, 'u': 10, 'x': 16, 'X': 16, 'o': 8}[conv]
			val, used := parseCInt(s[si:limit], base)
			if used == 0 {
				return n, si
			}
			si += used
			if !suppress {
				p := v.word()
				m.w32(p, uint32(val))
				n++
			}
		case 'f', 'e', 'g', 'E', 'G':
			val, used := parseCFloat(s[si:limit])
			if used == 0 {
				return n, si
			}
			si += used
			if !suppress {
				p := v.word()
				if long > 0 {
					m.w64(p, mathFloat64bits(val))
				} else {
					m.w32(p, mathFloat32bits(float32(val)))
				}
				n++
			}
		case 's':
			e := si
			for e < limit && strings.IndexByte(" \t\n\r", s[e]) < 0 {
				e++
			}
			if !suppress {
				p := v.word()
				b := m.bytes(p, uint32(e-si)+1)
				copy(b, s[si:e])
				b[e-si] = 0
				n++
			}
			si = e
		case 'c':
			w := max(width, 1)
			if si+w > len(s) {
				return n, si
			}
			if !suppress {
				copy(m.bytes(v.word(), uint32(w)), s[si:si+w])
				n++
			}
			si += w
		case '[':
			fi++
			neg := false
			if fi < len(f) && f[fi] == '^' {
				neg = true
				fi++
			}
			set := ""
			for fi < len(f) && (f[fi] != ']' || set == "") {
				set += string(f[fi])
				fi++
			}
			e := si
			for e < limit && (strings.IndexByte(set, s[e]) >= 0) != neg {
				e++
			}
			if e == si {
				return n, si
			}
			if !suppress {
				p := v.word()
				b := m.bytes(p, uint32(e-si)+1)
				copy(b, s[si:e])
				b[e-si] = 0
				n++
			}
			si = e
		case '%':
			if s[si] != '%' {
				return n, si
			}
			si++
		case 'n':
			if !suppress {
				m.w32(v.word(), uint32(si))
			}
		}
	}
	return n, si
}
