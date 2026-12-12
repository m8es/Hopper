package ios

// Android's compiled XML (AndroidManifest.xml inside an .apk): just enough
// to read the manifest's package name and version.

import (
	"encoding/binary"
	"unicode/utf16"
)

// manifestInfo reads the package, versionName and versionCode attributes
// of a compiled AndroidManifest.xml.
func manifestInfo(b []byte) (pkg, version string, code int) {
	le := binary.LittleEndian
	if len(b) < 8 || le.Uint16(b) != 0x0003 {
		return
	}
	var strs []string
	str := func(i uint32) string {
		if int(i) < len(strs) {
			return strs[i]
		}
		return ""
	}
	p := int(le.Uint16(b[2:]))
	for p+8 <= len(b) {
		typ, hdr, size := le.Uint16(b[p:]), int(le.Uint16(b[p+2:])), int(le.Uint32(b[p+4:]))
		if size < 8 || p+size > len(b) {
			return
		}
		c := b[p : p+size]
		switch typ {
		case 0x0001: // string pool
			n := int(le.Uint32(c[8:]))
			flags := le.Uint32(c[16:])
			start := int(le.Uint32(c[20:]))
			utf8 := flags&(1<<8) != 0
			for i := 0; i < n && 28+4*i+4 <= len(c); i++ {
				o := start + int(le.Uint32(c[28+4*i:]))
				strs = append(strs, poolString(c, o, utf8))
			}
		case 0x0102: // start element
			if hdr+20 > len(c) {
				break
			}
			e := c[hdr:]
			if str(le.Uint32(e[4:])) != "manifest" {
				break
			}
			attrStart, attrSize, count := int(le.Uint16(e[8:])), int(le.Uint16(e[10:])), int(le.Uint16(e[12:]))
			for i := 0; i < count; i++ {
				a := attrStart + i*attrSize
				if a+20 > len(e) {
					break
				}
				name := str(le.Uint32(e[a+4:]))
				raw := le.Uint32(e[a+8:])
				dtype := e[a+15]
				data := le.Uint32(e[a+16:])
				val := ""
				if raw != 0xffffffff {
					val = str(raw)
				} else if dtype == 0x03 {
					val = str(data)
				}
				switch name {
				case "package":
					pkg = val
				case "versionName":
					version = val
				case "versionCode":
					if dtype == 0x10 || dtype == 0x11 {
						code = int(data)
					}
				}
			}
			return
		}
		p += size
	}
	return
}

// poolString reads string o of a string pool chunk.
func poolString(c []byte, o int, utf8 bool) string {
	if o < 0 || o >= len(c) {
		return ""
	}
	if utf8 {
		// two lengths (UTF-16 units, then bytes), each 1 or 2 bytes
		skip := func() int {
			if o >= len(c) {
				return 0
			}
			n := int(c[o])
			if n&0x80 != 0 && o+1 < len(c) {
				n = (n&0x7f)<<8 | int(c[o+1])
				o += 2
			} else {
				o++
			}
			return n
		}
		skip()
		n := skip()
		if o+n > len(c) {
			return ""
		}
		return string(c[o : o+n])
	}
	if o+2 > len(c) {
		return ""
	}
	n := int(binary.LittleEndian.Uint16(c[o:]))
	o += 2
	if n&0x8000 != 0 && o+2 <= len(c) {
		n = (n&0x7fff)<<16 | int(binary.LittleEndian.Uint16(c[o:]))
		o += 2
	}
	if o+2*n > len(c) {
		return ""
	}
	u := make([]uint16, n)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(c[o+2*i:])
	}
	return string(utf16.Decode(u))
}

// axmlElements calls fn with each element of a compiled XML file: its tag
// and its attributes (string values; others as "").
func axmlElements(b []byte, fn func(tag string, attrs map[string]string)) {
	le := binary.LittleEndian
	if len(b) < 8 || le.Uint16(b) != 0x0003 {
		return
	}
	var strs []string
	str := func(i uint32) string {
		if int(i) < len(strs) {
			return strs[i]
		}
		return ""
	}
	p := int(le.Uint16(b[2:]))
	for p+8 <= len(b) {
		typ, hdr, size := le.Uint16(b[p:]), int(le.Uint16(b[p+2:])), int(le.Uint32(b[p+4:]))
		if size < 8 || p+size > len(b) {
			return
		}
		c := b[p : p+size]
		switch typ {
		case 0x0001: // string pool
			n := int(le.Uint32(c[8:]))
			flags := le.Uint32(c[16:])
			start := int(le.Uint32(c[20:]))
			utf8 := flags&(1<<8) != 0
			for i := 0; i < n && 28+4*i+4 <= len(c); i++ {
				strs = append(strs, poolString(c, start+int(le.Uint32(c[28+4*i:])), utf8))
			}
		case 0x0102: // start element
			if hdr+20 > len(c) {
				break
			}
			e := c[hdr:]
			attrs := map[string]string{}
			attrStart, attrSize, count := int(le.Uint16(e[8:])), int(le.Uint16(e[10:])), int(le.Uint16(e[12:]))
			for i := 0; i < count; i++ {
				a := attrStart + i*attrSize
				if a+20 > len(e) {
					break
				}
				raw := le.Uint32(e[a+8:])
				val := ""
				if raw != 0xffffffff {
					val = str(raw)
				} else if e[a+15] == 0x03 {
					val = str(le.Uint32(e[a+16:]))
				}
				attrs[str(le.Uint32(e[a+4:]))] = val
			}
			fn(str(le.Uint32(e[4:])), attrs)
		}
		p += size
	}
}
