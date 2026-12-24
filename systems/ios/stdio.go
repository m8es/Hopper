package ios

import (
	"crypto/rand"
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

// fileID files f under the lowest free id, as a descriptor is the lowest
// one free: a program that opens and closes many files keeps small
// descriptors (Mono refuses one past the table size it was told).
func (m *Machine) fileID(f *cFile) uint32 {
	id := uint32(1)
	for m.files[id] != nil {
		id++
	}
	m.files[id] = f
	return id
}

func registerStdio(m *Machine) {
	o := m.objc
	m.files = map[uint32]*cFile{}
	newFile := func(f *cFile) uint32 {
		id := m.fileID(f)
		p := m.malloc(88)         // sizeof(FILE)
		clear(m.bytes(p, 88))     // its flags word read by feof, among others
		m.w16(p+14, uint16(id+2)) // _file: its descriptor (fileno, as a macro, reads it)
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
	m.flushStd = func() {
		for k := 1; k <= 2; k++ {
			if line[k].Len() > 0 {
				m.Log("ios: %s: %s", map[int]string{1: "stdout", 2: "stderr"}[k], line[k].String())
				line[k].Reset()
			}
		}
	}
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
		if m.Trace {
			m.Log("ios:   fopen %q %q", p, mode)
		}
		f := &cFile{}
		if isRandomDevice(p) {
			m.Ret(newFile(&cFile{rand: true}))
			return
		}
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
			if _, err := os.Stat(hp); err != nil || strings.Contains(mode, "w") {
				os.WriteFile(hp, f.data, 0o644)
			}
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
		if f.rand {
			rand.Read(m.bytes(buf, uint32(want)))
			m.Ret(n)
			return
		}
		avail := len(f.data) - f.pos
		if avail < 0 {
			avail = 0
		}
		if want > avail {
			// a short read: the bytes there are still read, a part of an
			// element too (an app reading a 4-byte file as one 9-byte
			// record uses them), but only whole elements are counted
			want = avail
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
	seek := func(m *Machine, off int64, whence uint32) {
		f := m.fileOf(m.Arg(0))
		if f == nil {
			m.Ret(0xffffffff)
			return
		}
		switch whence {
		case 0:
			f.pos = int(off)
		case 1:
			f.pos += int(off)
		case 2:
			f.pos = len(f.data) + int(off)
		}
		if f.pos < 0 {
			f.pos = 0
		}
		f.eof = false
		m.Ret(0)
	}
	reg("_fseek", func(m *Machine) { seek(m, int64(int32(m.Arg(1))), m.Arg(2)) })
	// off_t is 64-bit. Apple's armv7 ABI doesn't align it to an even register
	// pair, so it takes r1:r2 and whence is in r3.
	// On Android (bionic, 32-bit ARM) off_t is 32-bit: fseeko is fseek,
	// and fseeko64 takes its 64-bit offset in the even pair r2:r3 (the
	// AAPCS aligns it), with whence on the stack.
	reg("_fseeko", func(m *Machine) {
		if m.Android != nil {
			seek(m, int64(int32(m.Arg(1))), m.Arg(2))
			return
		}
		seek(m, int64(uint64(m.Arg(1))|uint64(m.Arg(2))<<32), m.Arg(3))
	})
	reg("_fseeko64", func(m *Machine) { seek(m, int64(uint64(m.Arg(2))|uint64(m.Arg(3))<<32), m.Arg(4)) })
	reg("_ftell", func(m *Machine) {
		if f := m.fileOf(m.Arg(0)); f != nil {
			m.Ret(uint32(f.pos))
			return
		}
		m.Ret(0xffffffff)
	})
	reg("_ftello", func(m *Machine) {
		f := m.fileOf(m.Arg(0))
		if m.Android != nil { // a 32-bit off_t
			if f == nil {
				m.Ret(0xffffffff)
				return
			}
			m.Ret(uint32(f.pos))
			return
		}
		if f != nil {
			m.Ret64(uint64(f.pos))
			return
		}
		m.Ret64(^uint64(0))
	})
	reg("_ftello64", func(m *Machine) {
		if f := m.fileOf(m.Arg(0)); f != nil {
			m.Ret64(uint64(f.pos))
			return
		}
		m.Ret64(^uint64(0))
	})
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
	// bionic's getc and putc macros keep a count in the FILE (word 1) and
	// call these when it runs out; Hopper's FILEs keep it at 0, so every
	// character comes here
	reg("___srget", getc)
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
	reg("___swbuf", m.importFn("_fputc")) // bionic's putc when its count runs out
	reg("_fputs", func(m *Machine) {
		if f := m.fileOf(m.Arg(1)); f != nil {
			out(f, m.cstring(m.Arg(0)))
		}
		m.Ret(0)
	})
	reg("_puts", func(m *Machine) { out(m.files[1], m.cstring(m.Arg(0))+"\n"); m.Ret(0) })
	// perror(s): "s: <message for errno>" on stderr
	reg("_perror", func(m *Machine) {
		msg := "error"
		if m.errnoP != 0 {
			msg = fmt.Sprintf("error %d", m.r32(m.errnoP))
		}
		if s := m.cstring(m.Arg(0)); s != "" {
			msg = s + ": " + msg
		}
		out(m.files[2], msg+"\n")
	})
	// No network: sockets can be made (Unity's GetLocalIP aborts the app
	// when it cannot make one), but the device has only its loopback
	// interface, nothing can be reached and nothing arrives.
	setErrno := func(m *Machine, e uint32) {
		if m.errnoP != 0 {
			m.w32(m.errnoP, e)
		}
	}
	fail := func(e uint32) HostFunc {
		return func(m *Machine) { setErrno(m, e); m.Ret(0xffffffff) }
	}
	// No name resolves (there is no network): getaddrinfo says EAI_NONAME
	// (8 on both iOS and Android) and leaves *res null, gethostbyname
	// returns null. Unwritten, they returned 0 (success) with *res unset.
	reg("_getaddrinfo", func(m *Machine) {
		if res := m.Arg(3); res != 0 {
			m.w32(res, 0)
		}
		m.Ret(8)
	})
	reg("_freeaddrinfo", func(m *Machine) { m.Ret(0) })
	reg("_gai_strerror", func(m *Machine) { m.Ret(m.newCString("Name or service not known")) })
	reg("_gethostbyname", func(m *Machine) { m.Ret(0) })
	reg("_socket", func(m *Machine) {
		m.Ret(m.fileID(&cFile{udp: m.Arg(1) == 2}) + 2) // SOCK_DGRAM
	})
	// connecting a datagram socket sends nothing (Unity's GetLocalIP does it
	// to learn the local address); a stream socket reaches nobody
	reg("_connect", func(m *Machine) {
		if fd := m.Arg(0); fd > 2 && m.files[fd-2] != nil && m.files[fd-2].udp {
			m.Ret(0)
			return
		}
		setErrno(m, 51) // ENETUNREACH
		m.Ret(0xffffffff)
	})
	reg("_send", fail(57))     // ENOTCONN
	reg("_sendto", fail(51))   // ENETUNREACH
	reg("_recv", fail(35))     // EAGAIN: nothing has arrived
	reg("_recvfrom", fail(35)) // EAGAIN
	reg("_accept", fail(35))   // EAGAIN
	for _, n := range []string{"_bind", "_listen", "_setsockopt", "_shutdown"} {
		reg(n, func(m *Machine) { m.Ret(0) })
	}
	reg("_getsockopt", func(m *Machine) {
		if v, l := m.Arg(3), m.Arg(4); v != 0 && l != 0 {
			clear(m.bytes(v, min(m.r32(l), 64)))
		}
		m.Ret(0)
	})
	reg("_getsockname", func(m *Machine) {
		if a, l := m.Arg(1), m.Arg(2); a != 0 && l != 0 {
			clear(m.bytes(a, min(m.r32(l), 16)))
			m.w8(a, 16)
			m.w8(a+1, 2)           // AF_INET
			m.w32(a+4, 0x0100007f) // 127.0.0.1
		}
		m.Ret(0)
	})
	// getifaddrs: one interface, lo0 at 127.0.0.1. struct ifaddrs is next,
	// name, flags, addr, netmask, dstaddr, data; one block holds it all.
	reg("_getifaddrs", func(m *Machine) {
		p := m.malloc(28 + 4 + 16 + 16)
		clear(m.bytes(p, 64))
		name, addr, mask := p+28, p+32, p+48
		copy(m.bytes(name, 3), "lo0")
		for _, sa := range []uint32{addr, mask} {
			if m.Android != nil { // Linux's sockaddr: a 16-bit family
				m.w8(sa, 2)
				continue
			}
			m.w8(sa, 16) // Darwin's: length, then family
			m.w8(sa+1, 2)
		}
		if m.Android != nil {
			copy(m.bytes(name, 3), "lo\x00")
		}
		m.w32(addr+4, 0x0100007f)
		m.w32(mask+4, 0x000000ff)
		m.w32(p+4, name)
		m.w32(p+8, 0x49) // UP, LOOPBACK, RUNNING
		m.w32(p+12, addr)
		m.w32(p+16, mask)
		m.w32(m.Arg(0), p)
		m.Ret(0)
	})
	reg("_freeifaddrs", func(m *Machine) { m.free(m.Arg(0)) })
	reg("_inet_aton", func(m *Machine) {
		var a [4]int
		if n, _ := fmt.Sscanf(m.cstring(m.Arg(0)), "%d.%d.%d.%d", &a[0], &a[1], &a[2], &a[3]); n != 4 {
			m.Ret(0)
			return
		}
		if m.Arg(1) != 0 {
			m.w32(m.Arg(1), uint32(a[0]&255|(a[1]&255)<<8|(a[2]&255)<<16|(a[3]&255)<<24))
		}
		m.Ret(1)
	})
	var ntoaBuf uint32
	reg("_inet_ntoa", func(m *Machine) {
		a := m.Arg(0) // struct in_addr, passed by value: network order
		if ntoaBuf == 0 {
			ntoaBuf = m.malloc(16)
		}
		putStr := fmt.Sprintf("%d.%d.%d.%d", a&255, a>>8&255, a>>16&255, a>>24)
		clear(m.bytes(ntoaBuf, 16))
		copy(m.bytes(ntoaBuf, uint32(len(putStr))), putStr)
		m.Ret(ntoaBuf)
	})
	// interface requests: the loopback interface lo0, 127.0.0.1, up
	reg("_ioctl", func(m *Machine) {
		req, p := m.Arg(1), m.Arg(2)
		loop := func(sa uint32) {
			clear(m.bytes(sa, 16))
			m.w8(sa, 16)
			m.w8(sa+1, 2)
			m.w32(sa+4, 0x0100007f) // 127.0.0.1, network order
		}
		switch req {
		case 0xc0086924: // SIOCGIFCONF: struct ifconf { int len; char *buf }
			if p == 0 || m.r32(p) < 32 {
				m.w32(p, 0)
				m.Ret(0)
				return
			}
			buf := m.r32(p + 4)
			clear(m.bytes(buf, 32))
			copy(m.bytes(buf, 3), "lo0")
			loop(buf + 16)
			m.w32(p, 32)
		case 0xc0206921, 0xc0206923, 0xc0206925: // SIOCGIFADDR, SIOCGIFBRDADDR, SIOCGIFNETMASK
			loop(p + 16)
			if req == 0xc0206925 {
				m.w32(p+20, 0x000000ff) // 255.0.0.0
			}
		case 0xc0206911: // SIOCGIFFLAGS
			m.w16(p+16, 0x49) // UP, LOOPBACK, RUNNING
		}
		m.Ret(0)
	})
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
	reg("___vsnprintf_chk", func(m *Machine) { // (s, maxlen, flag, slen, fmt, va)
		s := m.cformat(m.cstring(m.Arg(4)), &varargs{m: m, va: m.Arg(5)}, false)
		put(m.Arg(0), m.Arg(1), s)
		m.Ret(uint32(len(s)))
	})
	reg("___vsprintf_chk", func(m *Machine) { // (s, flag, slen, fmt, va)
		s := m.cformat(m.cstring(m.Arg(3)), &varargs{m: m, va: m.Arg(4)}, false)
		put(m.Arg(0), uint32(len(s))+1, s)
		m.Ret(uint32(len(s)))
	})
	// POSIX file descriptors share the FILE table: fd = id + 2, as fileno gives
	reg("_open", func(m *Machine) {
		p, flags := m.cstring(m.Arg(0)), m.Arg(1)
		if p == "/dev/null" {
			m.Ret(m.fileID(&cFile{null: true}) + 2)
			return
		}
		if isRandomDevice(p) {
			m.Ret(m.fileID(&cFile{rand: true}) + 2)
			return
		}
		f := &cFile{}
		// (Darwin's flag bits: Android's open translates Linux's)
		const oCreat, oTrunc, oAppend = 0x200, 0x400, 8
		if flags&3 != 0 || flags&oCreat != 0 { // O_WRONLY/O_RDWR or O_CREAT
			hp, ok := m.hostPath(p)
			if !ok {
				m.failErrno(13) // EACCES: outside what the app may write
				return
			}
			f.write = hp
			if flags&oTrunc == 0 {
				f.data, _ = os.ReadFile(hp)
			}
			if flags&oAppend != 0 {
				f.pos = len(f.data)
			}
			os.MkdirAll(filepath.Dir(hp), 0o755)
			// the file is there from now on, as it is on a phone (its
			// contents are written back when it is closed)
			if _, err := os.Stat(hp); err != nil || flags&oTrunc != 0 {
				os.WriteFile(hp, f.data, 0o644)
			}
		} else {
			b, err := m.readGuestFile(p)
			if err != nil {
				m.failErrno(2) // ENOENT
				return
			}
			f.data = b
		}
		m.Ret(m.fileID(f) + 2)
	})
	fdFile := func(fd uint32) *cFile {
		if fd < 3 {
			return nil
		}
		return m.files[fd-2]
	}
	reg("_read", func(m *Machine) {
		f := fdFile(m.Arg(0))
		if f == nil {
			m.Ret(0)
			return
		}
		if pb := f.pipe; pb != nil {
			n := min(int(m.Arg(2)), len(pb.b))
			copy(m.bytes(m.Arg(1), uint32(n)), pb.b[:n])
			pb.b = pb.b[n:]
			m.Ret(uint32(n))
			return
		}
		if f.rand {
			rand.Read(m.bytes(m.Arg(1), m.Arg(2)))
			m.Ret(m.Arg(2))
			return
		}
		n := min(int(m.Arg(2)), max(0, len(f.data)-f.pos))
		copy(m.bytes(m.Arg(1), uint32(n)), f.data[f.pos:f.pos+n])
		f.pos += n
		m.Ret(uint32(n))
	})
	// writes go into the file's bytes, saved when it is closed
	fdWrite := func(f *cFile, pos int, b []byte) {
		if end := pos + len(b); end > len(f.data) {
			f.data = append(f.data, make([]byte, end-len(f.data))...)
		}
		copy(f.data[pos:], b)
	}
	reg("_write", func(m *Machine) {
		fd, p, n := m.Arg(0), m.Arg(1), m.Arg(2)
		if fd == 1 || fd == 2 {
			if fd == 2 {
				m.noteStderr(string(m.bytes(p, min(n, 512))))
			}
			if m.Trace {
				m.Log("ios: app wrote: %q", string(m.bytes(p, min(n, 512))))
			}
			m.Ret(n)
			return
		}
		f := fdFile(fd)
		if f != nil && f.null {
			m.Ret(n)
			return
		}
		if f != nil && f.pipe != nil {
			f.pipe.b = append(f.pipe.b, m.bytes(p, n)...)
			m.Ret(n)
			return
		}
		if f == nil || f.write == "" {
			m.Ret(0xffffffff)
			return
		}
		fdWrite(f, f.pos, m.bytes(p, n))
		f.pos += int(n)
		m.Ret(n)
	})
	reg("_pwrite", func(m *Machine) {
		f := fdFile(m.Arg(0))
		off := int(int64(uint64(m.Arg(3)) | uint64(m.Arg(4))<<32))
		if f == nil || f.write == "" || off < 0 {
			m.Ret(0xffffffff)
			return
		}
		fdWrite(f, off, m.bytes(m.Arg(1), m.Arg(2)))
		m.Ret(m.Arg(2))
	})
	reg("_ftruncate", func(m *Machine) {
		f := fdFile(m.Arg(0))
		if f == nil || f.write == "" {
			m.Ret(0xffffffff)
			return
		}
		n := int(m.Arg(1))
		if n < len(f.data) {
			f.data = f.data[:n]
		} else {
			fdWrite(f, n, nil)
		}
		m.Ret(0)
	})
	reg("_fsync", func(m *Machine) {
		if f := fdFile(m.Arg(0)); f != nil && f.write != "" {
			os.WriteFile(f.write, f.data, 0o644)
		}
		m.Ret(0)
	})
	reg("_pread", func(m *Machine) {
		f := fdFile(m.Arg(0))
		// off_t is 64-bit: r3 and the first stack word (Apple's ABI splits it)
		off := int(int64(uint64(m.Arg(3)) | uint64(m.Arg(4))<<32))
		if f == nil || off < 0 || off >= len(f.data) {
			m.Ret(0)
			return
		}
		n := min(int(m.Arg(2)), len(f.data)-off)
		copy(m.bytes(m.Arg(1), uint32(n)), f.data[off:off+n])
		m.Ret(uint32(n))
	})
	reg("_lseek", func(m *Machine) {
		f := fdFile(m.Arg(0))
		if f == nil {
			m.Ret(0xffffffff)
			m.CPU.R[1] = 0xffffffff
			return
		}
		// off_t is 64-bit, in r1:r2 (Apple's ABI doesn't skip to an even
		// register), and whence is in r3
		off := int64(uint64(m.Arg(1)) | uint64(m.Arg(2))<<32)
		whence := m.Arg(3)
		switch whence {
		case 1:
			off += int64(f.pos)
		case 2:
			off += int64(len(f.data))
		}
		if off < 0 {
			off = 0
		}
		f.pos = int(off)
		m.Ret(uint32(off))
		m.CPU.R[1] = uint32(off >> 32)
	})
	reg("_getdtablesize", func(m *Machine) { m.Ret(256) })
	reg("_sysconf", func(m *Machine) {
		switch m.Arg(0) {
		case 29: // _SC_PAGESIZE
			m.Ret(4096)
		case 58, 57: // _SC_NPROCESSORS_ONLN / CONF
			m.Ret(1)
		case 5: // _SC_OPEN_MAX
			m.Ret(256)
		case 2: // _SC_CLK_TCK
			m.Ret(100)
		default:
			m.Ret(0xffffffff)
		}
	})
	reg("_vasprintf", func(m *Machine) {
		s := m.cformat(m.cstring(m.Arg(1)), &varargs{m: m, va: m.Arg(2)}, false)
		p := m.newCString(s)
		if m.Arg(0) != 0 {
			m.w32(m.Arg(0), p)
		}
		m.Ret(uint32(len(s)))
	})
	reg("_asprintf", func(m *Machine) {
		s := m.cformat(m.cstring(m.Arg(1)), &varargs{m: m, idx: 2}, false)
		p := m.newCString(s)
		if m.Arg(0) != 0 {
			m.w32(m.Arg(0), p)
		}
		m.Ret(uint32(len(s)))
	})
	reg("_getcwd", func(m *Machine) {
		dir := m.bundlePath()
		buf, n := m.Arg(0), m.Arg(1)
		if buf == 0 {
			m.Ret(m.newCString(dir))
			return
		}
		if uint32(len(dir))+1 > n {
			m.Ret(0)
			return
		}
		put(buf, n, dir)
		m.Ret(buf)
	})
	reg("_readlink", func(m *Machine) { m.failErrno(22) }) // EINVAL: nothing is a link
	reg("_sigprocmask", func(m *Machine) {
		if m.Arg(2) != 0 {
			m.w32(m.Arg(2), 0)
		}
		m.Ret(0)
	})
	// (at most 4 KB of the input: a parser stepping through a big text
	// with sscanf would copy the rest of the text at every call)
	reg("_sscanf", func(m *Machine) { m.Ret(uint32(m.scanf(m.cstringMax(m.Arg(0), 4096), m.cstring(m.Arg(1)), 2))) })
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
			m.failErrno(2) // ENOENT
			return
		}
		m.Ret(0)
	})
	reg("_unlink", m.importFn("_remove"))
	reg("_rename", func(m *Machine) {
		a, okA := m.hostPath(m.cstring(m.Arg(0)))
		b, okB := m.hostPath(m.cstring(m.Arg(1)))
		if !okA || !okB {
			m.failErrno(13) // EACCES: outside what the app may write
			return
		}
		src, err := os.Stat(a)
		if err != nil {
			m.failErrno(2) // ENOENT
			return
		}
		// POSIX lets a folder replace an empty one (Windows doesn't)
		if dst, err := os.Stat(b); err == nil && src.IsDir() && dst.IsDir() {
			if names, _ := os.ReadDir(b); len(names) > 0 {
				m.failErrno(map[bool]uint32{true: 39, false: 66}[m.Android != nil]) // ENOTEMPTY
				return
			}
			os.Remove(b)
		}
		if os.Rename(a, b) != nil {
			m.failErrno(13)
			return
		}
		m.Ret(0)
	})
	reg("_mkdir", func(m *Machine) {
		if m.mkdir(m.cstring(m.Arg(0))) != nil {
			if ok, _, _, _ := m.stat(m.cstring(m.Arg(0))); ok {
				m.failErrno(17) // EEXIST
				return
			}
			m.failErrno(2) // ENOENT
			return
		}
		m.Ret(0)
	})
	reg("_chdir", func(m *Machine) { m.Ret(0) })
	// Directories. iOS uses the 64-bit-inode struct dirent: d_ino (8),
	// d_seekoff (8), d_reclen (2), d_namlen (2), d_type (1), d_name (1024).
	type dirStream struct {
		path  string
		names []string
		next  int
		ent   uint32 // the dirent readdir returns
	}
	dirs := map[uint32]*dirStream{}
	const direntSize = 1048
	// Android apps read bionic's smaller struct dirent (a readdir_r
	// buffer is only that big): the iOS layout put the names 2 bytes
	// off, so Unity read "." as "" and, moving a folder by hand when
	// rename failed, went down "dir/" forever (Smart Cycle Blaze's first
	// start ran out of stack).
	const bionicDirentSize = 280
	reg("_opendir", func(m *Machine) {
		p := m.cstring(m.Arg(0))
		ok, isDir, _, _ := m.stat(p)
		if !ok || !isDir {
			if m.errnoP != 0 {
				m.w32(m.errnoP, map[bool]uint32{false: 2, true: 20}[ok]) // ENOENT, ENOTDIR
			}
			m.Ret(0)
			return
		}
		h := m.malloc(32)
		dirs[h] = &dirStream{path: p, names: append([]string{".", ".."}, m.listDir(p)...)}
		m.Ret(h)
	})
	// fill writes the next entry into ent and reports whether there was one.
	fill := func(m *Machine, d *dirStream, ent uint32) bool {
		if d.next >= len(d.names) {
			return false
		}
		name := d.names[d.next]
		d.next++
		typ := byte(8) // DT_REG
		if name == "." || name == ".." {
			typ = 4
		} else if _, dir, _, _ := m.stat(strings.TrimSuffix(d.path, "/") + "/" + name); dir {
			typ = 4 // DT_DIR
		}
		if m.Android != nil {
			// bionic's: d_ino (8), d_off (8), d_reclen (2), d_type (1),
			// d_name (256); 280 bytes with padding
			if len(name) > 255 {
				name = name[:255]
			}
			clear(m.bytes(ent, bionicDirentSize))
			m.w32(ent, uint32(d.next))
			m.w32(ent+8, uint32(d.next))
			reclen := (19 + len(name) + 1 + 7) &^ 7
			m.RAM[ent+16], m.RAM[ent+17] = byte(reclen), byte(reclen>>8)
			m.RAM[ent+18] = typ
			copy(m.RAM[ent+19:], name)
			return true
		}
		if len(name) > 1023 {
			name = name[:1023]
		}
		clear(m.bytes(ent, direntSize))
		m.w32(ent, uint32(d.next)) // any non-zero inode number
		m.w32(ent+8, uint32(d.next))
		reclen := (21 + len(name) + 1 + 3) &^ 3
		m.RAM[ent+16], m.RAM[ent+17] = byte(reclen), byte(reclen>>8)
		m.RAM[ent+18], m.RAM[ent+19] = byte(len(name)), byte(len(name)>>8)
		m.RAM[ent+20] = typ
		copy(m.RAM[ent+21:], name)
		return true
	}
	reg("_readdir", func(m *Machine) {
		d := dirs[m.Arg(0)]
		if d == nil {
			m.Ret(0)
			return
		}
		if d.ent == 0 {
			d.ent = m.malloc(direntSize)
		}
		if !fill(m, d, d.ent) {
			m.Ret(0) // the end: errno unchanged
			return
		}
		m.Ret(d.ent)
	})
	reg("_readdir_r", func(m *Machine) {
		d, ent, res := dirs[m.Arg(0)], m.Arg(1), m.Arg(2)
		if d == nil {
			m.Ret(9) // EBADF
			return
		}
		if fill(m, d, ent) {
			m.w32(res, ent)
		} else {
			m.w32(res, 0)
		}
		m.Ret(0)
	})
	reg("_rewinddir", func(m *Machine) {
		if d := dirs[m.Arg(0)]; d != nil {
			d.next = 0
		}
	})
	reg("_closedir", func(m *Machine) {
		h := m.Arg(0)
		if d := dirs[h]; d != nil {
			if d.ent != 0 {
				m.free(d.ent)
			}
			delete(dirs, h)
			m.free(h)
			m.Ret(0)
			return
		}
		m.Ret(0xffffffff)
	})
	reg("_access", func(m *Machine) {
		ok, _, _, _ := m.stat(m.cstring(m.Arg(0)))
		if m.Trace {
			m.Log("ios:   access %q: %v", m.cstring(m.Arg(0)), ok)
		}
		if ok {
			m.Ret(0)
		} else {
			m.failErrno(2) // ENOENT
		}
	})
	reg("_stat", func(m *Machine) {
		ok, dir, size, mod := m.stat(m.cstring(m.Arg(0)))
		if !ok {
			m.failErrno(2) // ENOENT
			return
		}
		// struct stat on iOS (64-bit inodes): st_mode at 4, the four
		// timespecs from 28, st_size at 60, st_blocks at 68, st_blksize at 76
		st := m.Arg(1)
		clear(m.bytes(st, 108))
		mode := uint32(0o100644)
		if dir {
			mode = 0o40755
		}
		m.w16(st+4, uint16(mode))
		m.w16(st+6, 1)
		t := uint32(mod.Unix())
		for _, o := range []uint32{28, 36, 44, 52} {
			m.w32(st+o, t)
		}
		m.w64(st+60, uint64(size))
		m.w64(st+68, uint64(size+511)/512)
		m.w32(st+76, 4096)
		m.Ret(0)
	})
	reg("_lstat", m.importFn("_stat"))
	reg("_fstat", func(m *Machine) {
		st := m.Arg(1)
		clear(m.bytes(st, 108))
		mode := uint16(0o100644)
		if m.Arg(0) <= 2 {
			mode = 0o20620 // the console: a character device
		}
		if f := m.files[m.Arg(0)-2]; f != nil && m.Arg(0) > 2 {
			m.w64(st+60, uint64(len(f.data)))
			m.w32(st+76, 4096)
		}
		m.w16(st+4, mode)
		m.Ret(0)
	})
	reg("_utime", func(m *Machine) { m.Ret(0) })
	reg("_setxattr", func(m *Machine) { m.Ret(0) })
	reg("_close", func(m *Machine) {
		if fd := m.Arg(0); fd > 2 {
			if f := m.files[fd-2]; f != nil {
				if f.write != "" {
					os.WriteFile(f.write, f.data, 0o644)
				}
				delete(m.files, fd-2)
			}
		}
		m.Ret(0)
	})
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

// failErrno returns -1 with errno set to e, as a failed system call does
// (an app reading errno after a failure must not find a stale 0 there).
func (m *Machine) failErrno(e uint32) {
	if m.errnoP != 0 {
		m.w32(m.errnoP, e)
	}
	m.Ret(0xffffffff)
}

// isRandomDevice is whether p is one of the kernel's random-number
// devices. Mono's random number generator (Guid.NewGuid, Unity's
// analytics IDs on a first start) reads /dev/urandom, and without it
// raised an exception from inside the runtime that left Smart Cycle Blaze
// broken at its first start.
func isRandomDevice(p string) bool {
	return p == "/dev/urandom" || p == "/dev/random"
}
