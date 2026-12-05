package ios

import (
	"encoding/base64"
	"fmt"
	"html"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Property lists as Foundation objects.

// plistObject loads a plist file as objects (retained), or 0.
func (m *Machine) plistObject(p string, mutable bool) uint32 {
	b, err := m.readGuestFile(p)
	if err != nil {
		return 0
	}
	v, err := ParsePlist(b)
	if err != nil {
		m.Log("ios: %s: %v", p, err)
		return 0
	}
	return m.objc.fromGo(v, mutable)
}

// fromGo turns plist values into retained objects.
func (o *objcRuntime) fromGo(v any, mutable bool) uint32 {
	switch v := v.(type) {
	case map[string]any:
		p, d := o.newDict(mutable)
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			ko := o.newString(k)
			vo := o.fromGo(v[k], mutable)
			o.dictSet(d, ko, vo)
			o.release(ko)
			o.release(vo)
		}
		return p
	case []any:
		items := make([]uint32, len(v))
		for i, x := range v {
			items[i] = o.fromGo(x, mutable)
		}
		p := o.newArray(items, mutable)
		for _, it := range items {
			o.release(it)
		}
		return p
	case string:
		return o.newString(v)
	case int64:
		return o.newNumber(nsNumber{kind: 'i', i: v})
	case float64:
		return o.newNumber(nsNumber{kind: 'f', f: v})
	case bool:
		return o.newNumber(nsNumber{kind: 'b', i: int64(b2w(v))})
	case []byte:
		return o.newData(v, mutable)
	case time.Time:
		return o.newDate(v)
	}
	return 0
}

// toGo turns objects into plist values.
func (o *objcRuntime) toGo(obj uint32) any {
	switch {
	case obj == 0:
		return nil
	case o.isKindName(obj, "NSString"):
		return o.str(obj)
	case o.isKindName(obj, "NSNumber"):
		n := o.number(obj)
		switch n.kind {
		case 'b':
			return n.i != 0
		case 'f':
			return n.f
		}
		return n.i
	case o.isKindName(obj, "NSArray"), o.isKindName(obj, "NSSet"):
		var out []any
		for _, it := range o.array(obj).items {
			out = append(out, o.toGo(it))
		}
		return out
	case o.isKindName(obj, "NSDictionary"):
		d := o.dict(obj)
		out := map[string]any{}
		for _, k := range d.keys {
			out[o.describe(k)] = o.toGo(d.vals[o.keyOf(k)])
		}
		return out
	case o.isKindName(obj, "NSData"):
		return append([]byte(nil), o.dataBytes(obj)...)
	case o.isKindName(obj, "NSDate"):
		return o.date(obj)
	}
	return o.describe(obj)
}

// encodePlist writes an object as an XML property list.
func (m *Machine) encodePlist(obj uint32) []byte {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n" +
		`<plist version="1.0">` + "\n")
	writePlistXML(&sb, m.objc.toGo(obj), 0)
	sb.WriteString("</plist>\n")
	return []byte(sb.String())
}

func writePlistXML(sb *strings.Builder, v any, depth int) {
	ind := strings.Repeat("\t", depth)
	switch v := v.(type) {
	case map[string]any:
		sb.WriteString(ind + "<dict>\n")
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			sb.WriteString(ind + "\t<key>" + html.EscapeString(k) + "</key>\n")
			writePlistXML(sb, v[k], depth+1)
		}
		sb.WriteString(ind + "</dict>\n")
	case []any:
		sb.WriteString(ind + "<array>\n")
		for _, x := range v {
			writePlistXML(sb, x, depth+1)
		}
		sb.WriteString(ind + "</array>\n")
	case string:
		sb.WriteString(ind + "<string>" + html.EscapeString(v) + "</string>\n")
	case int64:
		sb.WriteString(ind + "<integer>" + strconv.FormatInt(v, 10) + "</integer>\n")
	case float64:
		if v == math.Trunc(v) && math.Abs(v) < 1e15 {
			sb.WriteString(fmt.Sprintf("%s<real>%.0f</real>\n", ind, v))
		} else {
			sb.WriteString(ind + "<real>" + strconv.FormatFloat(v, 'g', -1, 64) + "</real>\n")
		}
	case bool:
		if v {
			sb.WriteString(ind + "<true/>\n")
		} else {
			sb.WriteString(ind + "<false/>\n")
		}
	case []byte:
		sb.WriteString(ind + "<data>" + base64.StdEncoding.EncodeToString(v) + "</data>\n")
	case time.Time:
		sb.WriteString(ind + "<date>" + v.UTC().Format(time.RFC3339) + "</date>\n")
	case nil:
	}
}
