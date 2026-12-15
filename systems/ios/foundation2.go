package ios

import (
	"fmt"
	"math"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

// More of Foundation: dates, URLs, bundles, files, defaults, notifications,
// timers, run loops, threads and the process.

var appleEpoch = time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)

type nsDate struct{ t time.Time }

func (o *objcRuntime) newDate(t time.Time) uint32 {
	p := o.alloc(o.hosts["NSDate"].cls)
	o.state[p] = &nsDate{t}
	return p
}

func (o *objcRuntime) date(obj uint32) time.Time {
	if d, ok := o.state[obj].(*nsDate); ok {
		return d.t
	}
	return time.Time{}
}

type nsURL struct {
	s    string
	file bool
}

func (o *objcRuntime) newURL(s string, file bool) uint32 {
	p := o.alloc(o.hosts["NSURL"].cls)
	o.state[p] = &nsURL{s: s, file: file}
	return p
}

// urlPath is a URL's path (for file URLs, the file).
func (o *objcRuntime) urlPath(obj uint32) string {
	u, ok := o.state[obj].(*nsURL)
	if !ok {
		if o.isKindName(obj, "NSString") {
			return o.str(obj)
		}
		return ""
	}
	if u.file {
		return u.s
	}
	if pu, err := url.Parse(u.s); err == nil {
		return pu.Path
	}
	return u.s
}

type sortDesc struct {
	key       string
	ascending bool
	sel       string
}

func (o *objcRuntime) compareWithDescriptor(d, a, b uint32) int {
	sd, ok := o.state[d].(*sortDesc)
	if !ok {
		return 0
	}
	va, vb := a, b
	if sd.key != "" {
		va, _ = o.msgSend(a, "valueForKey:", o.autorelease(o.newString(sd.key)))
		vb, _ = o.msgSend(b, "valueForKey:", o.autorelease(o.newString(sd.key)))
	}
	sel := sd.sel
	if sel == "" {
		sel = "compare:"
	}
	r, _ := o.msgSend(va, sel, vb)
	res := int(int32(r))
	if !sd.ascending {
		res = -res
	}
	return res
}

type notifObserver struct {
	obs, sel, name, object uint32
	nameStr                string
}

type nsTimer struct {
	interval float64
	target   uint32
	sel      string
	userInfo uint32
	repeats  bool
	fire     float64 // seconds since start
	valid    bool
}

func registerFoundation2(m *Machine) {
	o := m.objc
	auto := o.autorelease
	// ---- NSDate ----
	date := o.defineHost("NSDate", "NSObject", 4)
	since := func(t time.Time) float64 { return t.Sub(appleEpoch).Seconds() }
	date.class["date"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newDate(m.Now()))) }
	date.class["dateWithTimeIntervalSinceNow:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newDate(m.Now().Add(time.Duration(m.ArgD(2) * float64(time.Second))))))
	}
	date.class["dateWithTimeIntervalSince1970:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newDate(time.Unix(0, int64(m.ArgD(2)*1e9)))))
	}
	date.class["dateWithTimeIntervalSinceReferenceDate:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newDate(appleEpoch.Add(time.Duration(m.ArgD(2) * float64(time.Second))))))
	}
	date.class["distantFuture"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newDate(appleEpoch.AddDate(3000, 0, 0)))) }
	date.class["distantPast"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newDate(appleEpoch.AddDate(-3000, 0, 0)))) }
	date.class["timeIntervalSinceReferenceDate"] = func(m *Machine, self, sel uint32) { m.RetD(since(m.Now())) }
	date.inst["init"] = func(m *Machine, self, sel uint32) { o.state[self] = &nsDate{m.Now()}; m.Ret(self) }
	date.inst["initWithTimeIntervalSinceNow:"] = func(m *Machine, self, sel uint32) {
		o.state[self] = &nsDate{m.Now().Add(time.Duration(m.ArgD(2) * float64(time.Second)))}
		m.Ret(self)
	}
	date.inst["timeIntervalSinceReferenceDate"] = func(m *Machine, self, sel uint32) { m.RetD(since(o.date(self))) }
	date.inst["timeIntervalSince1970"] = func(m *Machine, self, sel uint32) {
		m.RetD(float64(o.date(self).UnixNano()) / 1e9)
	}
	date.inst["timeIntervalSinceNow"] = func(m *Machine, self, sel uint32) { m.RetD(o.date(self).Sub(m.Now()).Seconds()) }
	date.inst["timeIntervalSinceDate:"] = func(m *Machine, self, sel uint32) {
		m.RetD(o.date(self).Sub(o.date(m.Arg(2))).Seconds())
	}
	date.inst["dateByAddingTimeInterval:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newDate(o.date(self).Add(time.Duration(m.ArgD(2) * float64(time.Second))))))
	}
	date.inst["addTimeInterval:"] = date.inst["dateByAddingTimeInterval:"]
	date.inst["compare:"] = func(m *Machine, self, sel uint32) {
		a, b := o.date(self), o.date(m.Arg(2))
		switch {
		case a.Before(b):
			m.Ret(0xffffffff)
		case a.After(b):
			m.Ret(1)
		default:
			m.Ret(0)
		}
	}
	date.inst["earlierDate:"] = func(m *Machine, self, sel uint32) {
		if o.date(self).Before(o.date(m.Arg(2))) {
			m.Ret(self)
		} else {
			m.Ret(m.Arg(2))
		}
	}
	date.inst["laterDate:"] = func(m *Machine, self, sel uint32) {
		if o.date(self).After(o.date(m.Arg(2))) {
			m.Ret(self)
		} else {
			m.Ret(m.Arg(2))
		}
	}
	date.inst["isEqualToDate:"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(o.date(self).Equal(o.date(m.Arg(2))))) }
	date.inst["description"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newString(o.date(self).UTC().Format("2006-01-02 15:04:05 +0000"))))
	}
	date.inst["copyWithZone:"] = func(m *Machine, self, sel uint32) { m.Ret(o.retain(self)) }

	// ---- NSURL ----
	u := o.defineHost("NSURL", "NSObject", 4)
	u.class["fileURLWithPath:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newURL(o.str(m.Arg(2)), true))) }
	u.class["fileURLWithPath:isDirectory:"] = u.class["fileURLWithPath:"]
	u.class["URLWithString:"] = func(m *Machine, self, sel uint32) {
		s := o.str(m.Arg(2))
		if strings.HasPrefix(s, "file://") {
			m.Ret(auto(o.newURL(strings.TrimPrefix(s, "file://"), true)))
			return
		}
		m.Ret(auto(o.newURL(s, false)))
	}
	u.inst["initFileURLWithPath:"] = func(m *Machine, self, sel uint32) {
		o.state[self] = &nsURL{s: o.str(m.Arg(2)), file: true}
		m.Ret(self)
	}
	u.inst["initWithString:"] = func(m *Machine, self, sel uint32) {
		s := o.str(m.Arg(2))
		o.state[self] = &nsURL{s: strings.TrimPrefix(s, "file://"), file: strings.HasPrefix(s, "file://")}
		m.Ret(self)
	}
	u.inst["path"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newString(o.urlPath(self)))) }
	u.inst["isFileURL"] = func(m *Machine, self, sel uint32) {
		x, _ := o.state[self].(*nsURL)
		m.Ret(b2w(x != nil && x.file))
	}
	u.inst["absoluteString"] = func(m *Machine, self, sel uint32) {
		x, _ := o.state[self].(*nsURL)
		if x == nil {
			m.Ret(0)
			return
		}
		s := x.s
		if x.file {
			s = "file://" + s
		}
		m.Ret(auto(o.newString(s)))
	}
	u.inst["description"] = u.inst["absoluteString"]
	u.inst["relativeString"] = u.inst["absoluteString"]
	u.inst["lastPathComponent"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newString(path.Base(o.urlPath(self))))) }
	u.inst["pathExtension"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newString(strings.TrimPrefix(path.Ext(o.urlPath(self)), "."))))
	}
	u.inst["scheme"] = func(m *Machine, self, sel uint32) {
		x, _ := o.state[self].(*nsURL)
		if x == nil {
			m.Ret(0)
		} else if x.file {
			m.Ret(auto(o.newString("file")))
		} else if pu, err := url.Parse(x.s); err == nil {
			m.Ret(auto(o.newString(pu.Scheme)))
		} else {
			m.Ret(0)
		}
	}
	for _, k := range []string{"user", "password", "port", "fragment", "parameterString"} {
		if _, ok := u.inst[k]; !ok {
			u.inst[k] = func(m *Machine, self, sel uint32) { m.Ret(0) } // none in the URLs apps open here
		}
	}
	u.inst["host"] = func(m *Machine, self, sel uint32) {
		x, _ := o.state[self].(*nsURL)
		if x != nil {
			if pu, err := url.Parse(x.s); err == nil {
				m.Ret(auto(o.newString(pu.Host)))
				return
			}
		}
		m.Ret(0)
	}
	u.inst["URLByAppendingPathComponent:"] = func(m *Machine, self, sel uint32) {
		x, _ := o.state[self].(*nsURL)
		if x == nil {
			m.Ret(0)
			return
		}
		m.Ret(auto(o.newURL(strings.TrimSuffix(x.s, "/")+"/"+o.str(m.Arg(2)), x.file)))
	}
	u.inst["copyWithZone:"] = func(m *Machine, self, sel uint32) { m.Ret(o.retain(self)) }
	u.inst["isEqual:"] = func(m *Machine, self, sel uint32) {
		a, _ := o.state[self].(*nsURL)
		b, _ := o.state[m.Arg(2)].(*nsURL)
		m.Ret(b2w(a != nil && b != nil && *a == *b))
	}

	// ---- NSSortDescriptor ----
	sd := o.defineHost("NSSortDescriptor", "NSObject", 4)
	sd.inst["initWithKey:ascending:"] = func(m *Machine, self, sel uint32) {
		o.state[self] = &sortDesc{key: o.str(m.Arg(2)), ascending: m.Arg(3)&0xff != 0}
		m.Ret(self)
	}
	sd.inst["initWithKey:ascending:selector:"] = func(m *Machine, self, sel uint32) {
		o.state[self] = &sortDesc{key: o.str(m.Arg(2)), ascending: m.Arg(3)&0xff != 0, sel: o.selName(m.Arg(4))}
		m.Ret(self)
	}
	sd.class["sortDescriptorWithKey:ascending:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(sd.cls)
		o.state[p] = &sortDesc{key: o.str(m.Arg(2)), ascending: m.Arg(3)&0xff != 0}
		m.Ret(auto(p))
	}

	// ---- NSAutoreleasePool ----
	pool := o.defineHost("NSAutoreleasePool", "NSObject", 4)
	pool.inst["init"] = func(m *Machine, self, sel uint32) {
		o.state[self] = o.pushPool()
		m.Ret(self)
	}
	drain := func(m *Machine, self, sel uint32) {
		if t, ok := o.state[self].(uint32); ok {
			o.popPool(t)
		}
		delete(o.state, self)
		m.free(self)
	}
	pool.inst["drain"] = drain
	pool.inst["release"] = drain
	pool.class["addObject:"] = func(m *Machine, self, sel uint32) { o.autorelease(m.Arg(2)) }

	// ---- NSBundle ----
	bundle := o.defineHost("NSBundle", "NSObject", 4)
	var mainBundle uint32
	bundle.class["mainBundle"] = func(m *Machine, self, sel uint32) {
		if mainBundle == 0 {
			mainBundle = o.alloc(bundle.cls)
			o.refs[mainBundle] = 1 << 30
		}
		m.Ret(mainBundle)
	}
	// bundleWithPath: gives a bundle for a folder (a .bundle inside the
	// app); every other bundle is the app's own
	paths := map[uint32]string{}
	pathOf := func(self uint32) string {
		if p := paths[self]; p != "" {
			return p
		}
		return m.bundlePath()
	}
	bundle.class["bundleWithPath:"] = func(m *Machine, self, sel uint32) {
		p := strings.TrimSuffix(o.str(m.Arg(2)), "/")
		if ok, dir, _, _ := m.stat(p); !ok || !dir {
			m.Ret(0) // nil, as for a folder that isn't there
			return
		}
		if p == m.bundlePath() {
			r, _ := o.msgSend(self, "mainBundle")
			m.Ret(r)
			return
		}
		b := o.alloc(bundle.cls)
		paths[b] = p
		m.Ret(auto(b))
	}
	bundle.inst["bundlePath"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newString(pathOf(self)))) }
	bundle.inst["resourcePath"] = bundle.inst["bundlePath"]
	bundle.inst["executablePath"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newString(m.bundlePath() + "/" + m.App.Executable)))
	}
	bundle.inst["bundleIdentifier"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newString(m.App.BundleID))) }
	bundle.inst["bundleURL"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newURL(pathOf(self), true))) }
	var infoDict uint32
	bundle.inst["infoDictionary"] = func(m *Machine, self, sel uint32) {
		if infoDict == 0 {
			infoDict = o.fromGo(m.App.Info, false)
			o.refs[infoDict] = 1 << 30
		}
		m.Ret(infoDict)
	}
	bundle.inst["localizedInfoDictionary"] = bundle.inst["infoDictionary"]
	bundle.inst["objectForInfoDictionaryKey:"] = func(m *Machine, self, sel uint32) {
		d, _ := o.msgSend(self, "infoDictionary")
		m.Ret(o.dictGet(d, m.Arg(2)))
	}
	findRes := func(self uint32, name, ext, dir string) string {
		if ext != "" && !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		file := name + ext
		cands := []string{}
		if dir != "" {
			cands = append(cands, path.Join(dir, file))
		} else {
			cands = append(cands, file)
		}
		for _, lang := range []string{"en.lproj", "English.lproj", "Base.lproj"} {
			if dir != "" {
				cands = append(cands, path.Join(dir, lang, file))
			} else {
				cands = append(cands, path.Join(lang, file))
			}
		}
		for _, c := range cands {
			if ok, _, _, _ := m.stat(pathOf(self) + "/" + c); ok {
				return pathOf(self) + "/" + c
			}
		}
		return ""
	}
	bundle.inst["pathForResource:ofType:"] = func(m *Machine, self, sel uint32) {
		if p := findRes(self, o.str(m.Arg(2)), o.str(m.Arg(3)), ""); p != "" {
			m.Ret(auto(o.newString(p)))
			return
		}
		m.Ret(0)
	}
	bundle.inst["pathForResource:ofType:inDirectory:"] = func(m *Machine, self, sel uint32) {
		if p := findRes(self, o.str(m.Arg(2)), o.str(m.Arg(3)), o.str(m.Arg(4))); p != "" {
			m.Ret(auto(o.newString(p)))
			return
		}
		m.Ret(0)
	}
	bundle.inst["URLForResource:withExtension:"] = func(m *Machine, self, sel uint32) {
		if p := findRes(self, o.str(m.Arg(2)), o.str(m.Arg(3)), ""); p != "" {
			m.Ret(auto(o.newURL(p, true)))
			return
		}
		m.Ret(0)
	}
	bundle.inst["pathsForResourcesOfType:inDirectory:"] = func(m *Machine, self, sel uint32) {
		ext, dir := o.str(m.Arg(2)), o.str(m.Arg(3))
		base := pathOf(self)
		if dir != "" {
			base += "/" + dir
		}
		var items []uint32
		for _, n := range m.listDir(base) {
			if ext == "" || strings.HasSuffix(n, "."+strings.TrimPrefix(ext, ".")) {
				items = append(items, auto(o.newString(base+"/"+n)))
			}
		}
		m.Ret(auto(o.newArray(items, false)))
	}
	var stringsTables = map[string]map[string]any{}
	bundle.inst["localizedStringForKey:value:table:"] = func(m *Machine, self, sel uint32) {
		key, def, table := m.Arg(2), m.Arg(3), o.str(m.Arg(4))
		if table == "" {
			table = "Localizable"
		}
		t, ok := stringsTables[pathOf(self)+"|"+table]
		if !ok {
			t = map[string]any{}
			if p := findRes(self, table, "strings", ""); p != "" {
				if b, err := m.readGuestFile(p); err == nil {
					if v, err := parseStringsFile(b); err == nil {
						t = v
					}
				}
			}
			stringsTables[pathOf(self)+"|"+table] = t
		}
		if s, ok := t[o.str(key)].(string); ok {
			m.Ret(auto(o.newString(s)))
			return
		}
		if def != 0 && o.str(def) != "" {
			m.Ret(def)
			return
		}
		m.Ret(key)
	}
	bundle.inst["preferredLocalizations"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newArray([]uint32{auto(o.newString("en"))}, false)))
	}
	bundle.inst["loadNibNamed:owner:options:"] = func(m *Machine, self, sel uint32) {
		m.stop("loading an Interface Builder file (" + o.str(m.Arg(2)) + ") is not supported yet")
	}

	// ---- NSFileManager ----
	fm := o.defineHost("NSFileManager", "NSObject", 4)
	var defMgr uint32
	fm.class["defaultManager"] = func(m *Machine, self, sel uint32) {
		if defMgr == 0 {
			defMgr = o.alloc(fm.cls)
			o.refs[defMgr] = 1 << 30
		}
		m.Ret(defMgr)
	}
	fm.inst["fileExistsAtPath:"] = func(m *Machine, self, sel uint32) {
		ok, _, _, _ := m.stat(o.str(m.Arg(2)))
		m.Ret(b2w(ok))
	}
	fm.inst["fileExistsAtPath:isDirectory:"] = func(m *Machine, self, sel uint32) {
		ok, dir, _, _ := m.stat(o.str(m.Arg(2)))
		if m.Arg(3) != 0 {
			m.w8(m.Arg(3), byte(b2w(dir)))
		}
		m.Ret(b2w(ok))
	}
	fm.inst["isReadableFileAtPath:"] = fm.inst["fileExistsAtPath:"]
	fm.inst["isWritableFileAtPath:"] = func(m *Machine, self, sel uint32) {
		_, ok := m.hostPath(o.str(m.Arg(2)))
		m.Ret(b2w(ok))
	}
	fm.inst["createDirectoryAtPath:withIntermediateDirectories:attributes:error:"] = func(m *Machine, self, sel uint32) {
		m.Ret(b2w(m.mkdir(o.str(m.Arg(2))) == nil))
	}
	fm.inst["createSymbolicLinkAtPath:withDestinationPath:error:"] = func(m *Machine, self, sel uint32) {
		// no links: copy what it points at
		r, _ := o.msgSend(self, "copyItemAtPath:toPath:error:", m.Arg(3), m.Arg(2), m.Arg(4))
		m.Ret(r)
	}
	fm.inst["createDirectoryAtPath:attributes:"] = fm.inst["createDirectoryAtPath:withIntermediateDirectories:attributes:error:"]
	fm.inst["createFileAtPath:contents:attributes:"] = func(m *Machine, self, sel uint32) {
		m.Ret(b2w(m.writeGuestFile(o.str(m.Arg(2)), o.dataBytes(m.Arg(3))) == nil))
	}
	fm.inst["removeItemAtPath:error:"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(m.removePath(o.str(m.Arg(2))) == nil)) }
	fm.inst["contentsAtPath:"] = func(m *Machine, self, sel uint32) {
		b, err := m.readGuestFile(o.str(m.Arg(2)))
		if err != nil {
			m.Ret(0)
			return
		}
		m.Ret(auto(o.newData(b, false)))
	}
	fm.inst["copyItemAtPath:toPath:error:"] = func(m *Machine, self, sel uint32) {
		b, err := m.readGuestFile(o.str(m.Arg(2)))
		if err == nil {
			err = m.writeGuestFile(o.str(m.Arg(3)), b)
		}
		m.Ret(b2w(err == nil))
	}
	fm.inst["moveItemAtPath:toPath:error:"] = func(m *Machine, self, sel uint32) {
		b, err := m.readGuestFile(o.str(m.Arg(2)))
		if err == nil {
			err = m.writeGuestFile(o.str(m.Arg(3)), b)
		}
		if err == nil {
			m.removePath(o.str(m.Arg(2)))
		}
		m.Ret(b2w(err == nil))
	}
	fm.inst["contentsOfDirectoryAtPath:error:"] = func(m *Machine, self, sel uint32) {
		var items []uint32
		for _, n := range m.listDir(o.str(m.Arg(2))) {
			items = append(items, auto(o.newString(n)))
		}
		m.Ret(auto(o.newArray(items, false)))
	}
	fm.inst["directoryContentsAtPath:"] = fm.inst["contentsOfDirectoryAtPath:error:"]
	fm.inst["attributesOfItemAtPath:error:"] = func(m *Machine, self, sel uint32) {
		ok, dir, size, mod := m.stat(o.str(m.Arg(2)))
		if !ok {
			m.Ret(0)
			return
		}
		p, d := o.newDict(false)
		set := func(k string, v uint32) {
			ko := o.newString(k)
			o.dictSet(d, ko, v)
			o.release(ko)
			o.release(v)
		}
		set("NSFileSize", o.newNumber(nsNumber{kind: 'i', i: size}))
		set("NSFileModificationDate", o.newDate(mod))
		typ := "NSFileTypeRegular"
		if dir {
			typ = "NSFileTypeDirectory"
		}
		set("NSFileType", o.newString(typ))
		m.Ret(auto(p))
	}
	fm.inst["fileAttributesAtPath:traverseLink:"] = fm.inst["attributesOfItemAtPath:error:"]
	fm.inst["attributesOfFileSystemForPath:error:"] = func(m *Machine, self, sel uint32) {
		p, d := o.newDict(false)
		k := o.newString("NSFileSystemFreeSize")
		v := o.newNumber(nsNumber{kind: 'i', i: 8 << 30})
		o.dictSet(d, k, v)
		k2 := o.newString("NSFileSystemSize")
		v2 := o.newNumber(nsNumber{kind: 'i', i: 16 << 30})
		o.dictSet(d, k2, v2)
		for _, x := range []uint32{k, v, k2, v2} {
			o.release(x)
		}
		m.Ret(auto(p))
	}
	fm.inst["URLsForDirectory:inDomains:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newArray([]uint32{auto(o.newURL(searchPath(m.Arg(2)), true))}, false)))
	}
	fm.inst["setDelegate:"] = func(m *Machine, self, sel uint32) {}

	m.Register("_NSHomeDirectory", func(m *Machine) { m.Ret(auto(o.newString(appHome))) })
	m.Register("_NSTemporaryDirectory", func(m *Machine) { m.Ret(auto(o.newString(appHome + "/tmp/"))) })
	m.Register("_NSSearchPathForDirectoriesInDomains", func(m *Machine) {
		m.Ret(auto(o.newArray([]uint32{auto(o.newString(searchPath(m.Arg(0))))}, false)))
	})
	m.Register("_NSLog", func(m *Machine) {
		m.Log("ios: NSLog: %s", m.cformat(o.str(m.Arg(0)), &varargs{m: m, idx: 1}, true))
	})
	m.Register("_NSLogv", func(m *Machine) {
		m.Log("ios: NSLog: %s", m.cformat(o.str(m.Arg(0)), &varargs{m: m, va: m.Arg(1)}, true))
	})
	m.Register("_NSStringFromCGPoint", func(m *Machine) {
		m.Ret(auto(o.newString(fmt.Sprintf("{%g, %g}", m.ArgF(0), m.ArgF(1)))))
	})
	m.Register("_NSStringFromCGSize", m.importFn("_NSStringFromCGPoint"))
	// CGPointFromString and friends: the numbers in "{x, y}" or
	// "{{x, y}, {w, h}}", returned through r0's buffer
	nums := func(s string) []float32 {
		var out []float32
		for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == '{' || r == '}' || r == ',' || r == ' ' }) {
			v, _ := strconv.ParseFloat(f, 32)
			out = append(out, float32(v))
		}
		return out
	}
	fromStr := func(n int) HostFunc {
		return func(m *Machine) {
			v := nums(o.str(m.Arg(1)))
			for i := 0; i < n; i++ {
				f := float32(0)
				if i < len(v) {
					f = v[i]
				}
				m.setF32(m.Arg(0)+uint32(4*i), f)
			}
		}
	}
	m.Register("_CGPointFromString", fromStr(2))
	m.Register("_CGSizeFromString", fromStr(2))
	m.Register("_CGRectFromString", fromStr(4))
	m.Register("_NSStringFromCGRect", func(m *Machine) {
		m.Ret(auto(o.newString(fmt.Sprintf("{{%g, %g}, {%g, %g}}", m.ArgF(0), m.ArgF(1), m.ArgF(2), m.ArgF(3)))))
	})
	m.Register("_NSIntersectionRange", func(m *Machine) {
		// two NSRanges by value (r0:r1, r2:r3); 8-byte struct result via r0? no: sret
		// on iOS armv7 an 8-byte struct comes back through a buffer in r0
		buf := m.Arg(0)
		al, an, bl, bn := m.Arg(1), m.Arg(2), m.Arg(3), m.Arg(4)
		lo, hi := max(al, bl), min(al+an, bl+bn)
		if hi < lo {
			lo, hi = 0, 0
		}
		m.w32(buf, lo)
		m.w32(buf+4, hi-lo)
	})
	m.Register("_NSSetUncaughtExceptionHandler", func(m *Machine) {})
	m.Register("_NSGetUncaughtExceptionHandler", func(m *Machine) { m.Ret(0) })

	// ---- NSUserDefaults (kept in storage as a plist) ----
	ud := o.defineHost("NSUserDefaults", "NSObject", 4)
	var std uint32
	ud.class["standardUserDefaults"] = func(m *Machine, self, sel uint32) {
		if std == 0 {
			std = o.alloc(ud.cls)
			o.refs[std] = 1 << 30
			p := appHome + "/Library/Preferences/" + m.App.BundleID + ".plist"
			d := m.plistObject(p, true)
			if d == 0 {
				d, _ = o.newDict(true)
			}
			o.state[std] = d
		}
		m.Ret(std)
	}
	store := func(self uint32) uint32 { d, _ := o.state[self].(uint32); return d }
	// the global domain, which every app also sees: the language and region
	var globals map[string]uint32
	global := func(key string) uint32 {
		if globals == nil {
			en := o.newString("en")
			o.refs[en] = 1 << 30
			langs := o.newArray([]uint32{en}, false)
			o.refs[langs] = 1 << 30
			loc := o.newString("en_US")
			o.refs[loc] = 1 << 30
			globals = map[string]uint32{"AppleLanguages": langs, "AppleLocale": loc}
		}
		return globals[key]
	}
	ud.inst["objectForKey:"] = func(m *Machine, self, sel uint32) {
		v := o.dictGet(store(self), m.Arg(2))
		if v == 0 && m.Arg(2) != 0 {
			v = global(o.str(m.Arg(2)))
		}
		m.Ret(v)
	}
	ud.inst["stringForKey:"] = ud.inst["objectForKey:"]
	ud.inst["arrayForKey:"] = ud.inst["objectForKey:"]
	ud.inst["dictionaryForKey:"] = ud.inst["objectForKey:"]
	ud.inst["dataForKey:"] = ud.inst["objectForKey:"]
	ud.inst["setObject:forKey:"] = func(m *Machine, self, sel uint32) {
		if m.Arg(2) == 0 {
			o.dictRemove(o.dict(store(self)), m.Arg(3))
			return
		}
		o.dictSet(o.dict(store(self)), m.Arg(3), m.Arg(2))
	}
	ud.inst["setValue:forKey:"] = ud.inst["setObject:forKey:"]
	ud.inst["removeObjectForKey:"] = func(m *Machine, self, sel uint32) { o.dictRemove(o.dict(store(self)), m.Arg(2)) }
	getNum := func(self, key uint32) *nsNumber {
		v := o.dictGet(store(self), key)
		if v == 0 {
			return &nsNumber{kind: 'i'}
		}
		return o.number(v)
	}
	setNum := func(self, key uint32, n nsNumber) {
		v := o.newNumber(n)
		o.dictSet(o.dict(store(self)), key, v)
		o.release(v)
	}
	ud.inst["boolForKey:"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(getNum(self, m.Arg(2)).float() != 0)) }
	ud.inst["integerForKey:"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(getNum(self, m.Arg(2)).int())) }
	ud.inst["floatForKey:"] = func(m *Machine, self, sel uint32) { m.RetF(float32(getNum(self, m.Arg(2)).float())) }
	ud.inst["doubleForKey:"] = func(m *Machine, self, sel uint32) { m.RetD(getNum(self, m.Arg(2)).float()) }
	ud.inst["setBool:forKey:"] = func(m *Machine, self, sel uint32) {
		setNum(self, m.Arg(3), nsNumber{kind: 'b', i: int64(b2w(m.Arg(2)&0xff != 0))})
	}
	ud.inst["setInteger:forKey:"] = func(m *Machine, self, sel uint32) {
		setNum(self, m.Arg(3), nsNumber{kind: 'i', i: int64(int32(m.Arg(2)))})
	}
	ud.inst["setFloat:forKey:"] = func(m *Machine, self, sel uint32) {
		setNum(self, m.Arg(3), nsNumber{kind: 'f', f: float64(m.ArgF(2))})
	}
	ud.inst["setDouble:forKey:"] = func(m *Machine, self, sel uint32) {
		// (self, _cmd, double in r2:r3, key on the stack)
		setNum(self, m.Arg(4), nsNumber{kind: 'f', f: m.ArgD(2)})
	}
	ud.inst["registerDefaults:"] = func(m *Machine, self, sel uint32) {
		d := o.dict(store(self))
		src := o.dict(m.Arg(2))
		for _, k := range src.keys {
			if _, ok := d.vals[o.keyOf(k)]; !ok {
				o.dictSet(d, k, src.vals[o.keyOf(k)])
			}
		}
	}
	ud.inst["synchronize"] = func(m *Machine, self, sel uint32) {
		p := appHome + "/Library/Preferences/" + m.App.BundleID + ".plist"
		m.Ret(b2w(m.writeGuestFile(p, m.encodePlist(store(self))) == nil))
	}
	ud.inst["dictionaryRepresentation"] = func(m *Machine, self, sel uint32) { m.Ret(store(self)) }

	// ---- NSNotificationCenter ----
	nc := o.defineHost("NSNotificationCenter", "NSObject", 4)
	notif := o.defineHost("NSNotification", "NSObject", 4)
	// One default center per class: an app's subclass that doesn't
	// override +defaultCenter (Brave's PlanetNotificationCenter) gets an
	// instance of itself, as on iOS. Observers are shared by them all.
	defCenter := map[uint32]uint32{}
	var observers []notifObserver
	nc.class["defaultCenter"] = func(m *Machine, self, sel uint32) {
		if !o.isClassKind(self, nc.cls) {
			self = nc.cls
		}
		c := defCenter[self]
		if c == 0 {
			c = o.alloc(self)
			o.refs[c] = 1 << 30
			defCenter[self] = c
		}
		m.Ret(c)
	}
	nc.inst["addObserver:selector:name:object:"] = func(m *Machine, self, sel uint32) {
		observers = append(observers, notifObserver{obs: m.Arg(2), sel: m.Arg(3), name: m.Arg(4), object: m.Arg(5), nameStr: o.str(m.Arg(4))})
	}
	nc.inst["removeObserver:"] = func(m *Machine, self, sel uint32) {
		keep := observers[:0]
		for _, ob := range observers {
			if ob.obs != m.Arg(2) {
				keep = append(keep, ob)
			}
		}
		observers = keep
	}
	nc.inst["removeObserver:name:object:"] = func(m *Machine, self, sel uint32) {
		name := o.str(m.Arg(3))
		keep := observers[:0]
		for _, ob := range observers {
			if ob.obs == m.Arg(2) && (m.Arg(3) == 0 || ob.nameStr == name) {
				continue
			}
			keep = append(keep, ob)
		}
		observers = keep
	}
	type nsNotif struct{ name, object, userInfo uint32 }
	post := func(n uint32) {
		st := o.state[n].(*nsNotif)
		name := o.str(st.name)
		for _, ob := range append([]notifObserver(nil), observers...) {
			if (ob.name == 0 || ob.nameStr == name) && (ob.object == 0 || ob.object == st.object) {
				o.msgSend(ob.obs, o.selName(ob.sel), n)
			}
		}
	}
	mkNotif := func(name, object, info uint32) uint32 {
		p := o.alloc(notif.cls)
		o.retain(name)
		o.retain(info)
		o.state[p] = &nsNotif{name, object, info}
		return p
	}
	m.postNotification = func(name string, object uint32) {
		n := mkNotif(o.newString(name), object, 0)
		post(n)
		o.release(n)
	}
	nc.inst["postNotificationName:object:"] = func(m *Machine, self, sel uint32) {
		n := mkNotif(m.Arg(2), m.Arg(3), 0)
		post(n)
		o.release(n)
	}
	nc.inst["postNotificationName:object:userInfo:"] = func(m *Machine, self, sel uint32) {
		n := mkNotif(m.Arg(2), m.Arg(3), m.Arg(4))
		post(n)
		o.release(n)
	}
	nc.inst["postNotification:"] = func(m *Machine, self, sel uint32) { post(m.Arg(2)) }
	notif.class["notificationWithName:object:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(mkNotif(m.Arg(2), m.Arg(3), 0))) }
	notif.class["notificationWithName:object:userInfo:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(mkNotif(m.Arg(2), m.Arg(3), m.Arg(4))))
	}
	notif.inst["name"] = func(m *Machine, self, sel uint32) { m.Ret(o.state[self].(*nsNotif).name) }
	notif.inst["object"] = func(m *Machine, self, sel uint32) { m.Ret(o.state[self].(*nsNotif).object) }
	notif.inst["userInfo"] = func(m *Machine, self, sel uint32) { m.Ret(o.state[self].(*nsNotif).userInfo) }

	// ---- NSTimer ----
	timer := o.defineHost("NSTimer", "NSObject", 4)
	mkTimer := func(m *Machine, interval float64, target, sel, info uint32, repeats bool) uint32 {
		p := o.alloc(timer.cls)
		o.retain(target)
		o.retain(info)
		t := &nsTimer{interval: math.Max(interval, 0.001), target: target, sel: o.selName(sel), userInfo: info, repeats: repeats,
			fire: m.clock() + math.Max(interval, 0.001), valid: true}
		o.state[p] = t
		return p
	}
	sched := func(m *Machine, self, sel uint32) {
		// (interval: double r2:r3, target, selector, userInfo, repeats)
		p := mkTimer(m, m.ArgD(2), m.Arg(4), m.Arg(5), m.Arg(6), m.Arg(7)&0xff != 0)
		o.retain(p) // the run loop holds it
		m.timers = append(m.timers, p)
		m.Ret(auto(p))
	}
	timer.class["scheduledTimerWithTimeInterval:target:selector:userInfo:repeats:"] = sched
	timer.class["timerWithTimeInterval:target:selector:userInfo:repeats:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(mkTimer(m, m.ArgD(2), m.Arg(4), m.Arg(5), m.Arg(6), m.Arg(7)&0xff != 0)))
	}
	timer.inst["invalidate"] = func(m *Machine, self, sel uint32) {
		if t, ok := o.state[self].(*nsTimer); ok {
			t.valid = false
		}
	}
	timer.inst["isValid"] = func(m *Machine, self, sel uint32) {
		t, ok := o.state[self].(*nsTimer)
		m.Ret(b2w(ok && t.valid))
	}
	timer.inst["userInfo"] = func(m *Machine, self, sel uint32) { m.Ret(o.state[self].(*nsTimer).userInfo) }
	timer.inst["fire"] = func(m *Machine, self, sel uint32) {
		t := o.state[self].(*nsTimer)
		o.msgSend(t.target, t.sel, self)
	}
	timer.inst["timeInterval"] = func(m *Machine, self, sel uint32) { m.RetD(o.state[self].(*nsTimer).interval) }
	timer.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if t, ok := o.state[self].(*nsTimer); ok {
			o.release(t.target)
			o.release(t.userInfo)
		}
		delete(o.state, self)
		m.free(self)
	}

	// ---- NSRunLoop ----
	rl := o.defineHost("NSRunLoop", "NSObject", 4)
	var mainLoop uint32
	rl.class["currentRunLoop"] = func(m *Machine, self, sel uint32) {
		if mainLoop == 0 {
			mainLoop = o.alloc(rl.cls)
			o.refs[mainLoop] = 1 << 30
		}
		m.Ret(mainLoop)
	}
	rl.class["mainRunLoop"] = rl.class["currentRunLoop"]
	rl.inst["addTimer:forMode:"] = func(m *Machine, self, sel uint32) {
		for _, t := range m.timers {
			if t == m.Arg(2) {
				return
			}
		}
		m.timers = append(m.timers, o.retain(m.Arg(2)))
	}
	// a run loop spun from inside the app (waiting for a callback) lets
	// emulated time pass up to the next timer or delayed message, so what
	// it waits for arrives
	var spinUntil func(m *Machine, limit float64)
	spin := func(m *Machine, until uint32) {
		limit := math.Inf(1)
		if until != 0 {
			limit = o.date(until).Sub(m.start).Seconds()
		}
		spinUntil(m, limit)
	}
	// CFRunLoopRunInMode(mode, seconds, returnAfterSourceHandled)
	m.Register("_CFRunLoopRunInMode", func(m *Machine) {
		secs := math.Float64frombits(uint64(m.Arg(1)) | uint64(m.Arg(2))<<32)
		spinUntil(m, m.clock()+math.Max(secs, 0))
		m.Ret(3) // kCFRunLoopRunTimedOut
	})
	spinUntil = func(m *Machine, limit float64) {
		if m.curThread != nil {
			m.block(1.0 / 60) // a worker's run loop: let the others run
			return
		}
		now := m.clock()
		next := now + 1.0/60
		for _, d := range m.later {
			next = min(next, d.at)
		}
		for _, t := range m.timers {
			if ts, ok := o.state[t].(*nsTimer); ok && ts.valid {
				next = min(next, ts.fire)
			}
		}
		for _, e := range m.audioEnds {
			next = min(next, e.at)
		}
		next = min(next, limit)
		if next > now {
			m.skew += next - now
		}
		m.runTimers()
		m.runThreads(100000)
	}
	rl.inst["runUntilDate:"] = func(m *Machine, self, sel uint32) { spin(m, m.Arg(2)) }
	rl.inst["runMode:beforeDate:"] = func(m *Machine, self, sel uint32) { spin(m, m.Arg(3)); m.Ret(1) }
	rl.inst["run"] = func(m *Machine, self, sel uint32) {
		if m.curThread != nil {
			m.block(1e9) // a worker parks in its run loop; its timers fire from the main one
			return
		}
		m.stop("[NSRunLoop run] on the main thread")
	}

	// ---- NSThread ----
	th := o.defineHost("NSThread", "NSObject", 4)
	th.inst["isMainThread"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(m.curThread == nil)) }
	th.class["isMultiThreaded"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	var mainThread uint32
	th.class["currentThread"] = func(m *Machine, self, sel uint32) {
		if mainThread == 0 {
			mainThread = o.alloc(th.cls)
			o.refs[mainThread] = 1 << 30
		}
		m.Ret(mainThread)
	}
	th.class["mainThread"] = th.class["currentThread"]
	// detachNewThreadSelector: and the rest of threads are in threads.go
	th.inst["threadDictionary"] = func(m *Machine, self, sel uint32) {
		d, ok := o.assoc[self][0]
		if !ok || d == 0 {
			d, _ = o.newDict(true)
			if o.assoc[self] == nil {
				o.assoc[self] = map[uint32]uint32{}
			}
			o.assoc[self][0] = d
		}
		m.Ret(d)
	}
	obj := o.hosts["NSObject"]
	performLater := func(m *Machine, self, sel uint32) {
		// performSelector:withObject:afterDelay: (delay double on the stack)
		target, s, arg := self, m.Arg(2), m.Arg(3)
		delay := m.ArgD(4)
		o.retain(target)
		o.retain(arg)
		m.later = append(m.later, delayed{at: m.clock() + delay, target: target, sel: o.selName(s), arg: arg})
	}
	obj.inst["performSelector:withObject:afterDelay:"] = performLater
	obj.inst["performSelector:withObject:afterDelay:inModes:"] = performLater
	onMain := func(m *Machine, self, sel uint32) {
		wait := m.Arg(4)&0xff != 0
		if wait {
			o.msgSend(self, o.selName(m.Arg(2)), m.Arg(3))
			return
		}
		o.retain(self)
		o.retain(m.Arg(3))
		m.later = append(m.later, delayed{at: 0, target: self, sel: o.selName(m.Arg(2)), arg: m.Arg(3)})
	}
	obj.inst["performSelectorOnMainThread:withObject:waitUntilDone:"] = onMain
	obj.inst["performSelectorInBackground:withObject:"] = func(m *Machine, self, sel uint32) {
		o.retain(self)
		o.retain(m.Arg(3))
		m.later = append(m.later, delayed{at: 0, target: self, sel: o.selName(m.Arg(2)), arg: m.Arg(3)})
	}
	obj.class["cancelPreviousPerformRequestsWithTarget:"] = func(m *Machine, self, sel uint32) {
		keep := m.later[:0]
		for _, d := range m.later {
			if d.target == m.Arg(2) {
				o.release(d.target)
				o.release(d.arg)
				continue
			}
			keep = append(keep, d)
		}
		m.later = keep
	}
	obj.class["cancelPreviousPerformRequestsWithTarget:selector:object:"] = func(m *Machine, self, sel uint32) {
		name := o.selName(m.Arg(3))
		keep := m.later[:0]
		for _, d := range m.later {
			if d.target == m.Arg(2) && d.sel == name {
				o.release(d.target)
				o.release(d.arg)
				continue
			}
			keep = append(keep, d)
		}
		m.later = keep
	}

	// ---- NSProcessInfo ----
	pi := o.defineHost("NSProcessInfo", "NSObject", 4)
	var proc uint32
	pi.class["processInfo"] = func(m *Machine, self, sel uint32) {
		if proc == 0 {
			proc = o.alloc(pi.cls)
			o.refs[proc] = 1 << 30
		}
		m.Ret(proc)
	}
	pi.inst["processIdentifier"] = func(m *Machine, self, sel uint32) { m.Ret(100) } // as getpid
	pi.inst["processName"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newString(m.App.Executable))) }
	pi.inst["globallyUniqueString"] = func(m *Machine, self, sel uint32) {
		m.uniq++
		m.Ret(auto(o.newString(fmt.Sprintf("HOPPER-%08X-%d", m.uniq, m.uniq))))
	}
	pi.inst["systemUptime"] = func(m *Machine, self, sel uint32) { m.RetD(m.clock()) }
	pi.inst["physicalMemory"] = func(m *Machine, self, sel uint32) { m.Ret64(512 << 20) }
	pi.inst["processorCount"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	pi.inst["environment"] = func(m *Machine, self, sel uint32) {
		p, _ := o.newDict(false)
		m.Ret(auto(p))
	}
	pi.inst["arguments"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newArray([]uint32{auto(o.newString(m.bundlePath() + "/" + m.App.Executable))}, false)))
	}
	pi.inst["operatingSystemVersionString"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newString("Version 6.1 (Build 10B141)"))) }

	// ---- NSLocale (English, US) ----
	loc := o.defineHost("NSLocale", "NSObject", 4)
	var curLoc uint32
	loc.class["currentLocale"] = func(m *Machine, self, sel uint32) {
		if curLoc == 0 {
			curLoc = o.alloc(loc.cls)
			o.refs[curLoc] = 1 << 30
		}
		m.Ret(curLoc)
	}
	loc.class["systemLocale"] = loc.class["currentLocale"]
	loc.class["autoupdatingCurrentLocale"] = loc.class["currentLocale"]
	loc.class["preferredLanguages"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newArray([]uint32{auto(o.newString("en"))}, false)))
	}
	loc.inst["localeIdentifier"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newString("en_US"))) }
	loc.inst["objectForKey:"] = func(m *Machine, self, sel uint32) {
		switch o.str(m.Arg(2)) {
		case "NSLocaleLanguageCode", "kCFLocaleLanguageCodeKey":
			m.Ret(auto(o.newString("en")))
		case "NSLocaleCountryCode", "kCFLocaleCountryCodeKey":
			m.Ret(auto(o.newString("US")))
		case "NSLocaleIdentifier":
			m.Ret(auto(o.newString("en_US")))
		default:
			m.Ret(0)
		}
	}
	loc.inst["initWithLocaleIdentifier:"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	constants["_NSLocaleLanguageCode"] = func(m *Machine) uint32 { return m.nsStringVar("NSLocaleLanguageCode") }
	constants["_NSLocaleIdentifier"] = func(m *Machine) uint32 { return m.nsStringVar("NSLocaleIdentifier") }

	// ---- NSError / NSException (enough to create and describe them) ----
	nserr := o.defineHost("NSError", "NSObject", 4)
	type errState struct {
		domain, info uint32
		code         int32
	}
	nserr.class["errorWithDomain:code:userInfo:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(nserr.cls)
		o.retain(m.Arg(2))
		o.retain(m.Arg(4))
		o.state[p] = &errState{m.Arg(2), m.Arg(4), int32(m.Arg(3))}
		m.Ret(auto(p))
	}
	nserr.inst["initWithDomain:code:userInfo:"] = func(m *Machine, self, sel uint32) {
		o.retain(m.Arg(2))
		o.retain(m.Arg(4))
		o.state[self] = &errState{m.Arg(2), m.Arg(4), int32(m.Arg(3))}
		m.Ret(self)
	}
	nserr.inst["code"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(o.state[self].(*errState).code)) }
	nserr.inst["domain"] = func(m *Machine, self, sel uint32) { m.Ret(o.state[self].(*errState).domain) }
	nserr.inst["userInfo"] = func(m *Machine, self, sel uint32) { m.Ret(o.state[self].(*errState).info) }
	nserr.inst["localizedDescription"] = func(m *Machine, self, sel uint32) {
		e := o.state[self].(*errState)
		m.Ret(auto(o.newString(fmt.Sprintf("%s error %d", o.str(e.domain), e.code))))
	}
	nserr.inst["description"] = nserr.inst["localizedDescription"]
	exc := o.defineHost("NSException", "NSObject", 4)
	type excState struct{ name, reason, info uint32 }
	exc.class["exceptionWithName:reason:userInfo:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(exc.cls)
		o.state[p] = &excState{o.retain(m.Arg(2)), o.retain(m.Arg(3)), o.retain(m.Arg(4))}
		m.Ret(auto(p))
	}
	exc.inst["initWithName:reason:userInfo:"] = func(m *Machine, self, sel uint32) {
		o.state[self] = &excState{o.retain(m.Arg(2)), o.retain(m.Arg(3)), o.retain(m.Arg(4))}
		m.Ret(self)
	}
	exc.class["raise:format:"] = func(m *Machine, self, sel uint32) {
		m.stop("the app raised " + o.str(m.Arg(2)) + ": " + m.cformat(o.str(m.Arg(3)), &varargs{m: m, idx: 4}, true))
	}
	exc.inst["raise"] = func(m *Machine, self, sel uint32) {
		e, _ := o.state[self].(*excState)
		if e != nil {
			m.stop("the app raised " + o.str(e.name) + ": " + o.str(e.reason))
			return
		}
		m.stop("the app raised an exception")
	}
	exc.inst["name"] = func(m *Machine, self, sel uint32) { m.Ret(o.state[self].(*excState).name) }
	exc.inst["reason"] = func(m *Machine, self, sel uint32) { m.Ret(o.state[self].(*excState).reason) }
	exc.inst["description"] = exc.inst["reason"]
	ah := o.defineHost("NSAssertionHandler", "NSObject", 4)
	ah.class["currentHandler"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(ah.cls)
		m.Ret(auto(p))
	}
	ah.inst["handleFailureInMethod:object:file:lineNumber:description:"] = func(m *Machine, self, sel uint32) {
		m.stop("an assertion in the app failed: " + m.cformat(o.str(m.Arg(6)), &varargs{m: m, idx: 7}, true))
	}
	ah.inst["handleFailureInFunction:file:lineNumber:description:"] = func(m *Machine, self, sel uint32) {
		m.stop("an assertion in the app failed: " + m.cformat(o.str(m.Arg(5)), &varargs{m: m, idx: 6}, true))
	}
}

// searchPath gives the folder for NSSearchPathDirectory values.
func searchPath(dir uint32) string {
	switch dir {
	case 9: // NSDocumentDirectory
		return appHome + "/Documents"
	case 13: // NSCachesDirectory
		return appHome + "/Library/Caches"
	case 5, 14: // NSLibraryDirectory, NSApplicationSupportDirectory
		if dir == 14 {
			return appHome + "/Library/Application Support"
		}
		return appHome + "/Library"
	}
	return appHome + "/Documents"
}

// nsStringVar makes an imported NSString constant: a word holding a string
// object whose text is the constant's name.
func (m *Machine) nsStringVar(text string) uint32 {
	p := m.malloc(4)
	s := m.objc.newString(text)
	m.objc.refs[s] = 1 << 30
	m.w32(p, s)
	return p
}

// parseStringsFile reads a .strings file (old-style text or a binary plist).
func parseStringsFile(b []byte) (map[string]any, error) {
	if len(b) >= 8 && string(b[:8]) == "bplist00" {
		v, err := ParsePlist(b)
		if err != nil {
			return nil, err
		}
		mm, _ := v.(map[string]any)
		return mm, nil
	}
	// UTF-16 with a byte order mark
	if len(b) >= 2 && (b[0] == 0xff && b[1] == 0xfe || b[0] == 0xfe && b[1] == 0xff) {
		big := b[0] == 0xfe
		var r []rune
		for i := 2; i+1 < len(b); i += 2 {
			if big {
				r = append(r, rune(uint16(b[i])<<8|uint16(b[i+1])))
			} else {
				r = append(r, rune(uint16(b[i+1])<<8|uint16(b[i])))
			}
		}
		b = []byte(string(r))
	}
	out := map[string]any{}
	s := string(b)
	i := 0
	readStr := func() (string, bool) {
		for i < len(s) {
			switch {
			case s[i] == '"':
				i++
				var sb strings.Builder
				for i < len(s) && s[i] != '"' {
					if s[i] == '\\' && i+1 < len(s) {
						i++
						switch s[i] {
						case 'n':
							sb.WriteByte('\n')
						case 't':
							sb.WriteByte('\t')
						default:
							sb.WriteByte(s[i])
						}
					} else {
						sb.WriteByte(s[i])
					}
					i++
				}
				i++
				return sb.String(), true
			case strings.HasPrefix(s[i:], "/*"):
				e := strings.Index(s[i:], "*/")
				if e < 0 {
					return "", false
				}
				i += e + 2
			case strings.HasPrefix(s[i:], "//"):
				e := strings.IndexByte(s[i:], '\n')
				if e < 0 {
					return "", false
				}
				i += e
			default:
				i++
			}
		}
		return "", false
	}
	for {
		k, ok := readStr()
		if !ok {
			break
		}
		v, ok := readStr()
		if !ok {
			break
		}
		out[k] = v
	}
	return out, nil
}
