package ios

import (
	"path"
	"strings"
	"time"
)

// NSDateFormatter with Unicode date patterns, and NSFileManager's
// directory enumerator.

type dateFormatter struct {
	format string
	loc    *time.Location
	dStyle uint32
	tStyle uint32
}

func init() { extraRegistrations = append(extraRegistrations, registerDateFmt) }

// unicodeToGo turns a Unicode date pattern (yyyy-MM-dd HH:mm:ss) into a Go
// layout.
func unicodeToGo(f string) string {
	var b strings.Builder
	for i := 0; i < len(f); {
		c := f[i]
		if c == '\'' {
			j := strings.IndexByte(f[i+1:], '\'')
			if j < 0 {
				b.WriteString(f[i+1:])
				break
			}
			b.WriteString(f[i+1 : i+1+j])
			i += j + 2
			continue
		}
		n := 1
		for i+n < len(f) && f[i+n] == c {
			n++
		}
		i += n
		switch c {
		case 'y':
			if n == 2 {
				b.WriteString("06")
			} else {
				b.WriteString("2006")
			}
		case 'M', 'L':
			switch {
			case n >= 4:
				b.WriteString("January")
			case n == 3:
				b.WriteString("Jan")
			case n == 2:
				b.WriteString("01")
			default:
				b.WriteString("1")
			}
		case 'd':
			if n == 2 {
				b.WriteString("02")
			} else {
				b.WriteString("2")
			}
		case 'E':
			if n >= 4 {
				b.WriteString("Monday")
			} else {
				b.WriteString("Mon")
			}
		case 'H':
			if n == 2 {
				b.WriteString("15")
			} else {
				b.WriteString("15")
			}
		case 'h':
			if n == 2 {
				b.WriteString("03")
			} else {
				b.WriteString("3")
			}
		case 'm':
			if n == 2 {
				b.WriteString("04")
			} else {
				b.WriteString("4")
			}
		case 's':
			if n == 2 {
				b.WriteString("05")
			} else {
				b.WriteString("5")
			}
		case 'S':
			b.WriteString("." + strings.Repeat("0", n))
		case 'a':
			b.WriteString("PM")
		case 'Z', 'z', 'x', 'X':
			if c == 'z' {
				b.WriteString("MST")
			} else {
				b.WriteString("-0700")
			}
		default:
			b.WriteString(strings.Repeat(string(c), n))
		}
	}
	return b.String()
}

func registerDateFmt(m *Machine) {
	o := m.objc
	auto := o.autorelease
	df := o.defineHost("NSDateFormatter", "NSObject", 4)
	o.defineHost("NSFormatter", "NSObject", 4)
	st := func(self uint32) *dateFormatter {
		if f, ok := o.state[self].(*dateFormatter); ok {
			return f
		}
		f := &dateFormatter{loc: time.Local}
		o.state[self] = f
		return f
	}
	df.inst["init"] = func(m *Machine, self, sel uint32) { st(self); m.Ret(self) }
	df.inst["setDateFormat:"] = func(m *Machine, self, sel uint32) { st(self).format = o.str(m.Arg(2)) }
	df.inst["dateFormat"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newString(st(self).format))) }
	df.inst["setDateStyle:"] = func(m *Machine, self, sel uint32) { st(self).dStyle = m.Arg(2) }
	df.inst["setTimeStyle:"] = func(m *Machine, self, sel uint32) { st(self).tStyle = m.Arg(2) }
	df.inst["setTimeZone:"] = func(m *Machine, self, sel uint32) {
		if strings.Contains(o.str(m.Arg(2)), "GMT") || strings.Contains(o.str(m.Arg(2)), "UTC") {
			st(self).loc = time.UTC
		}
	}
	for _, s := range []string{"setLocale:", "setCalendar:", "setFormatterBehavior:", "setLenient:", "setDoesRelativeDateFormatting:"} {
		df.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	layout := func(f *dateFormatter) string {
		if f.format != "" {
			return unicodeToGo(f.format)
		}
		var parts []string
		switch f.dStyle {
		case 1:
			parts = append(parts, "1/2/06")
		case 2:
			parts = append(parts, "Jan 2, 2006")
		case 3:
			parts = append(parts, "January 2, 2006")
		case 4:
			parts = append(parts, "Monday, January 2, 2006")
		}
		switch f.tStyle {
		case 1:
			parts = append(parts, "3:04 PM")
		case 2, 3, 4:
			parts = append(parts, "3:04:05 PM")
		}
		return strings.Join(parts, " ")
	}
	df.inst["stringFromDate:"] = func(m *Machine, self, sel uint32) {
		f := st(self)
		m.Ret(auto(o.newString(o.date(m.Arg(2)).In(f.loc).Format(layout(f)))))
	}
	df.inst["dateFromString:"] = func(m *Machine, self, sel uint32) {
		f := st(self)
		t, err := time.ParseInLocation(layout(f), o.str(m.Arg(2)), f.loc)
		if err != nil {
			m.Ret(0)
			return
		}
		m.Ret(auto(o.newDate(t)))
	}
	df.class["localizedStringFromDate:dateStyle:timeStyle:"] = func(m *Machine, self, sel uint32) {
		f := &dateFormatter{loc: time.Local, dStyle: m.Arg(3), tStyle: m.Arg(4)}
		m.Ret(auto(o.newString(o.date(m.Arg(2)).Format(layout(f)))))
	}
	df.class["dateFormatFromTemplate:options:locale:"] = func(m *Machine, self, sel uint32) { m.Ret(m.Arg(2)) }

	// NSFileManager -enumeratorAtPath: lists everything below a folder,
	// relative to it
	fm := o.hosts["NSFileManager"]
	fm.inst["enumeratorAtPath:"] = func(m *Machine, self, sel uint32) {
		root := o.str(m.Arg(2))
		var items []uint32
		var walk func(rel string, depth int)
		walk = func(rel string, depth int) {
			if depth > 16 {
				return
			}
			for _, n := range m.listDir(path.Join(root, rel)) {
				r := path.Join(rel, n)
				items = append(items, auto(o.newString(r)))
				if _, dir, _, _ := m.stat(path.Join(root, r)); dir {
					walk(r, depth+1)
				}
			}
		}
		walk("", 0)
		m.Ret(auto(o.newEnumerator(items)))
	}
	fm.inst["subpathsAtPath:"] = func(m *Machine, self, sel uint32) {
		e, _ := o.msgSend(self, "enumeratorAtPath:", m.Arg(2))
		r, _ := o.msgSend(e, "allObjects")
		m.Ret(r)
	}
	fm.inst["subpathsOfDirectoryAtPath:error:"] = fm.inst["subpathsAtPath:"]
}
