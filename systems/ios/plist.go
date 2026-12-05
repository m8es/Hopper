// Package ios runs 32-bit iPhone and iPad apps (armv7) at a high level:
// the app's own code runs on Hopper's ARM core, and the system libraries it
// calls (Foundation, UIKit, OpenGL ES and the rest) are written here in Go.
// No Apple software is needed or included. Only apps on the compatibility
// list (compat.go) are expected to work.
package ios

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// ParsePlist reads a property list, binary ("bplist00") or XML. Values come
// back as map[string]any, []any, string, int64, float64, bool, []byte and
// time.Time.
func ParsePlist(b []byte) (any, error) {
	if bytes.HasPrefix(b, []byte("bplist00")) {
		return parseBinaryPlist(b)
	}
	return parseXMLPlist(b)
}

func parseBinaryPlist(b []byte) (any, error) {
	if len(b) < 40 {
		return nil, errors.New("plist too short")
	}
	tr := b[len(b)-32:]
	offSize, refSize := int(tr[6]), int(tr[7])
	nObj := binary.BigEndian.Uint64(tr[8:])
	top := binary.BigEndian.Uint64(tr[16:])
	tableOff := binary.BigEndian.Uint64(tr[24:])
	if offSize < 1 || offSize > 8 || refSize < 1 || refSize > 8 || nObj > uint64(len(b)) || tableOff+nObj*uint64(offSize) > uint64(len(b)) {
		return nil, errors.New("bad plist trailer")
	}
	uint := func(p []byte) uint64 {
		var v uint64
		for _, c := range p {
			v = v<<8 | uint64(c)
		}
		return v
	}
	offsets := make([]uint64, nObj)
	for i := range offsets {
		p := tableOff + uint64(i)*uint64(offSize)
		offsets[i] = uint(b[p : p+uint64(offSize)])
	}
	var obj func(ref uint64, depth int) (any, error)
	obj = func(ref uint64, depth int) (any, error) {
		if ref >= nObj || depth > 64 {
			return nil, errors.New("bad plist reference")
		}
		p := offsets[ref]
		if p >= uint64(len(b)) {
			return nil, errors.New("bad plist offset")
		}
		marker := b[p]
		kind, info := marker>>4, uint64(marker&15)
		p++
		// lengths of 15 are followed by an int object with the real length
		length := func() (uint64, error) {
			if info != 15 {
				return info, nil
			}
			if p >= uint64(len(b)) || b[p]>>4 != 1 {
				return 0, errors.New("bad plist length")
			}
			n := uint64(1) << (b[p] & 15)
			v := uint(b[p+1 : p+1+n])
			p += 1 + n
			return v, nil
		}
		need := func(n uint64) error {
			if p+n > uint64(len(b)) {
				return errors.New("plist object runs past the end")
			}
			return nil
		}
		switch kind {
		case 0:
			switch info {
			case 8:
				return false, nil
			case 9:
				return true, nil
			}
			return nil, nil
		case 1:
			n := uint64(1) << info
			if err := need(n); err != nil {
				return nil, err
			}
			v := uint(b[p : p+n])
			if n == 8 {
				return int64(v), nil
			}
			return int64(v), nil
		case 2:
			n := uint64(1) << info
			if err := need(n); err != nil {
				return nil, err
			}
			if n == 4 {
				return float64(math.Float32frombits(uint32(uint(b[p : p+4])))), nil
			}
			return math.Float64frombits(uint(b[p : p+8])), nil
		case 3:
			if err := need(8); err != nil {
				return nil, err
			}
			s := math.Float64frombits(uint(b[p : p+8]))
			return time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(s * float64(time.Second))), nil
		case 4, 5, 6:
			n, err := length()
			if err != nil {
				return nil, err
			}
			if kind == 6 {
				n *= 2
			}
			if err := need(n); err != nil {
				return nil, err
			}
			d := b[p : p+n]
			switch kind {
			case 4:
				return append([]byte(nil), d...), nil
			case 5:
				return string(d), nil
			}
			u := make([]uint16, n/2)
			for i := range u {
				u[i] = binary.BigEndian.Uint16(d[2*i:])
			}
			return string(utf16.Decode(u)), nil
		case 8: // UID (keyed archives)
			return int64(uint(b[p : p+info+1])), nil
		case 0xA, 0xC, 0xD:
			n, err := length()
			if err != nil {
				return nil, err
			}
			cnt := n
			if kind == 0xD {
				cnt *= 2
			}
			if err := need(cnt * uint64(refSize)); err != nil {
				return nil, err
			}
			refs := make([]uint64, cnt)
			for i := range refs {
				q := p + uint64(i)*uint64(refSize)
				refs[i] = uint(b[q : q+uint64(refSize)])
			}
			if kind != 0xD {
				arr := make([]any, n)
				for i, r := range refs {
					v, err := obj(r, depth+1)
					if err != nil {
						return nil, err
					}
					arr[i] = v
				}
				return arr, nil
			}
			m := make(map[string]any, n)
			for i := uint64(0); i < n; i++ {
				k, err := obj(refs[i], depth+1)
				if err != nil {
					return nil, err
				}
				v, err := obj(refs[n+i], depth+1)
				if err != nil {
					return nil, err
				}
				m[fmt.Sprint(k)] = v
			}
			return m, nil
		}
		return nil, fmt.Errorf("plist object type %x not supported", kind)
	}
	return obj(top, 0)
}

func parseXMLPlist(b []byte) (any, error) {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	var value func(start xml.StartElement) (any, error)
	text := func() (string, error) {
		var sb strings.Builder
		for {
			t, err := d.Token()
			if err != nil {
				return "", err
			}
			switch t := t.(type) {
			case xml.CharData:
				sb.Write(t)
			case xml.EndElement:
				return sb.String(), nil
			}
		}
	}
	// next returns the next element's start, or nil at the parent's end
	next := func() (*xml.StartElement, error) {
		for {
			t, err := d.Token()
			if err != nil {
				return nil, err
			}
			switch t := t.(type) {
			case xml.StartElement:
				return &t, nil
			case xml.EndElement:
				return nil, nil
			}
		}
	}
	value = func(start xml.StartElement) (any, error) {
		switch start.Name.Local {
		case "dict":
			m := map[string]any{}
			for {
				k, err := next()
				if err != nil || k == nil {
					return m, err
				}
				key, err := text()
				if err != nil {
					return nil, err
				}
				v, err := next()
				if err != nil {
					return nil, err
				}
				if v == nil {
					return m, nil
				}
				val, err := value(*v)
				if err != nil {
					return nil, err
				}
				m[key] = val
			}
		case "array":
			var a []any
			for {
				e, err := next()
				if err != nil || e == nil {
					return a, err
				}
				v, err := value(*e)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
		case "true", "false":
			d.Skip()
			return start.Name.Local == "true", nil
		}
		s, err := text()
		if err != nil {
			return nil, err
		}
		switch start.Name.Local {
		case "integer":
			return strconv.ParseInt(strings.TrimSpace(s), 0, 64)
		case "real":
			return strconv.ParseFloat(strings.TrimSpace(s), 64)
		case "data":
			return base64.StdEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
		case "date":
			return time.Parse(time.RFC3339, strings.TrimSpace(s))
		}
		return s, nil
	}
	for {
		e, err := next()
		if err != nil {
			return nil, err
		}
		if e == nil {
			return nil, errors.New("empty plist")
		}
		if e.Name.Local == "plist" {
			continue
		}
		return value(*e)
	}
}
