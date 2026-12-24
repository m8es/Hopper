package ios

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"leapemu/core/arm"
)

// The Android app runner: an Android app's ARM libraries (a Unity game's
// libmain, libmono and libunity) on the same machine as iOS apps. Android's
// own libraries are host functions: the C library ones are shared with iOS
// (registered with Darwin's leading "_"), the Android-only ones are in
// android_*.go. Java is a small Go stand-in (jni.go).

// AndroidApp is an app from an .apk, or an .xapk (an .apk with its OBB
// expansion files, as APK sites ship them).
type AndroidApp struct {
	Path    string
	Package string
	Name    string
	Version string
	// VersionCode is the build number (the OBB's name has it)
	VersionCode int
	apk         *zip.Reader
	apkData     []byte            // the .apk's bytes
	obbs        map[string][]byte // guest path -> OBB bytes
	dirs        map[string]bool   // folders inside the .apk
	f           *os.File
	icon        []byte
}

// OpenAndroidApp opens an .apk or .xapk.
func OpenAndroidApp(p string) (*AndroidApp, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	outer, err := zip.NewReader(f, fi.Size())
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("%s is not an Android app (%v)", path.Base(p), err)
	}
	a := &AndroidApp{Path: p, f: f, obbs: map[string][]byte{}}
	var xapkIcon []byte
	read := func(zf *zip.File) ([]byte, error) {
		r, err := zf.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(r)
	}
	var apkFile *zip.File
	for _, zf := range outer.File {
		switch {
		case zf.Name == "AndroidManifest.xml":
			apkFile = nil // a plain .apk
			a.apkData, err = os.ReadFile(p)
			if err != nil {
				return nil, err
			}
		case strings.HasSuffix(zf.Name, ".apk") && apkFile == nil && a.apkData == nil:
			apkFile = zf
		case zf.Name == "icon.png":
			xapkIcon, _ = read(zf)
		case zf.Name == "manifest.json":
			var man struct {
				Package string `json:"package_name"`
				Name    string `json:"name"`
				Version string `json:"version_name"`
				Code    string `json:"version_code"`
			}
			if b, err := read(zf); err == nil && json.Unmarshal(b, &man) == nil {
				a.Package, a.Name, a.Version = man.Package, man.Name, man.Version
				fmt.Sscan(man.Code, &a.VersionCode)
			}
		case strings.HasSuffix(zf.Name, ".obb"):
			b, err := read(zf)
			if err != nil {
				return nil, err
			}
			a.obbs["/sdcard/"+strings.TrimPrefix(zf.Name, "/")] = b
		}
	}
	if a.apkData == nil {
		if apkFile == nil {
			return nil, errors.New(path.Base(p) + " holds no Android app")
		}
		if a.apkData, err = read(apkFile); err != nil {
			return nil, err
		}
		if a.Package == "" {
			a.Package = strings.TrimSuffix(path.Base(apkFile.Name), ".apk")
		}
	}
	if pkg, ver, code := manifestInfoOf(a.apkData); pkg != "" {
		if a.Package == "" || a.Package == strings.TrimSuffix(path.Base(p), path.Ext(p)) {
			a.Package = pkg
		}
		if a.Version == "" {
			a.Version = ver
		}
		if a.VersionCode == 0 {
			a.VersionCode = code
		}
	}
	if len(a.obbs) == 0 && a.Package != "" {
		// a plain .apk: its OBB (the game's files) may sit beside it
		for _, o := range siblingOBBs(p, a.Package) {
			b, err := os.ReadFile(o)
			if err != nil {
				return nil, err
			}
			name := path.Base(filepath.ToSlash(o))
			if !strings.HasPrefix(name, "main.") && !strings.HasPrefix(name, "patch.") {
				code := a.VersionCode
				if code == 0 {
					code = 1
				}
				name = "main." + itoa32(uint32(code)) + "." + a.Package + ".obb"
			}
			a.obbs["/sdcard/Android/obb/"+a.Package+"/"+name] = b
		}
	}
	if len(a.obbs) > 0 {
		// Unity finds a split game's files in its .apk: give it one that
		// holds the OBBs' files too
		parts := [][]byte{a.apkData}
		for _, b := range a.obbs {
			parts = append(parts, b)
		}
		if merged, err := mergeZips(parts...); err == nil {
			a.apkData = merged // (the OBBs stay where the game looks for them)
		}
	}
	a.apk, err = zip.NewReader(bytes.NewReader(a.apkData), int64(len(a.apkData)))
	if err != nil {
		return nil, fmt.Errorf("the app inside %s is damaged (%v)", path.Base(p), err)
	}
	if unityReadsStored(a.apk) {
		if st, err := storeUnityData(a.apk); err == nil {
			a.apkData = st
			a.apk, _ = zip.NewReader(bytes.NewReader(st), int64(len(st)))
		}
	}
	if a.Package == "" {
		a.Package = strings.TrimSuffix(path.Base(p), path.Ext(p))
	}
	if a.Name == "" {
		a.Name = a.Package
	}
	a.icon = xapkIcon
	return a, nil
}

func (a *AndroidApp) Close() error { return a.f.Close() }

// HasUnity reports whether the app is a Unity game for 32-bit ARM.
func (a *AndroidApp) HasUnity() bool {
	_, err := a.apk.Open("lib/armeabi-v7a/libunity.so")
	return err == nil
}

// Icon is the app's launcher icon (PNG), the biggest one there is.
func (a *AndroidApp) Icon() []byte {
	if a.icon != nil {
		return a.icon
	}
	var best *zip.File
	for _, f := range a.apk.File {
		n := strings.ToLower(f.Name)
		if !strings.HasPrefix(n, "res/") || !strings.HasSuffix(n, ".png") {
			continue
		}
		b := path.Base(n)
		if b != "app_icon.png" && b != "ic_launcher.png" {
			continue
		}
		if best == nil || f.UncompressedSize64 > best.UncompressedSize64 {
			best = f
		}
	}
	if best != nil {
		if r, err := best.Open(); err == nil {
			a.icon, _ = io.ReadAll(r)
			r.Close()
		}
	}
	return a.icon
}

// manifestInfoOf reads the package and version from an .apk's manifest.
func manifestInfoOf(apk []byte) (string, string, int) {
	z, err := zip.NewReader(bytes.NewReader(apk), int64(len(apk)))
	if err != nil {
		return "", "", 0
	}
	f, err := z.Open("AndroidManifest.xml")
	if err != nil {
		return "", "", 0
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return "", "", 0
	}
	return manifestInfo(b)
}

// siblingOBBs finds the OBB files next to an .apk that belong to package
// pkg: named for it (main.<version>.<package>.obb, or with the package's
// dots as underscores, as download sites rename them), or sharing the
// .apk's own name.
func siblingOBBs(apkPath, pkg string) []string {
	dir := filepath.Dir(apkPath)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(apkPath), filepath.Ext(apkPath)))
	keys := []string{strings.ToLower(pkg), strings.ToLower(strings.ReplaceAll(pkg, ".", "_"))}
	var out []string
	for _, e := range ents {
		n := strings.ToLower(e.Name())
		if e.IsDir() || !strings.HasSuffix(n, ".obb") {
			continue
		}
		stem := strings.TrimSuffix(n, ".obb")
		ok := stem == base
		for _, k := range keys {
			ok = ok || strings.Contains(n, k)
		}
		if ok {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// ReadFile reads a file from the .apk.
func (a *AndroidApp) ReadFile(name string) ([]byte, error) {
	f, err := a.apk.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// Libraries lists the app's ARM libraries, in the order they load:
// what others need comes first.
func (a *AndroidApp) Libraries() []string {
	var libs []string
	for _, f := range a.apk.File {
		if strings.HasPrefix(f.Name, "lib/armeabi-v7a/") && strings.HasSuffix(f.Name, ".so") {
			libs = append(libs, path.Base(f.Name))
		}
	}
	rank := func(n string) int {
		switch n {
		case "libmain.so":
			return 0
		case "libmono.so":
			return 1
		case "libunity.so":
			return 3
		}
		return 2
	}
	sort.SliceStable(libs, func(i, j int) bool { return rank(libs[i]) < rank(libs[j]) })
	return libs
}

// The Android file system as the app sees it.
func (a *AndroidApp) apkPath() string  { return "/data/app/" + a.Package + "-1/base.apk" }
func (a *AndroidApp) dataDir() string  { return "/data/data/" + a.Package }
func (a *AndroidApp) libDir() string   { return "/data/app/" + a.Package + "-1/lib/arm" }
func (a *AndroidApp) obbDir() string   { return "/sdcard/Android/obb/" + a.Package }
func (a *AndroidApp) extDir() string   { return "/sdcard/Android/data/" + a.Package }
func (a *AndroidApp) cacheDir() string { return a.dataDir() + "/cache" }

// androidFile gives the bytes behind a read-only guest path: the .apk and
// the OBBs.
func (m *Machine) androidFile(p string) ([]byte, bool) {
	a := m.Android
	if a == nil {
		return nil, false
	}
	p = path.Clean(p)
	if p == a.apkPath() {
		return a.apkData, true
	}
	if b := m.cpuFile(p); b != "" {
		return []byte(b), true
	}
	if b := androidProc[p]; b != "" {
		return []byte(b), true
	}
	switch strings.Replace(p, "/proc/"+itoa32(androidPID)+"/", "/proc/self/", 1) {
	case "/proc/self/maps":
		var b strings.Builder
		for _, l := range m.libs {
			fmt.Fprintf(&b, "%08x-%08x r-xp 00000000 b3:19 %d %s/%s\n", l.Base, l.Base+l.Size, 1000+l.Base>>16, a.libDir(), l.Name)
		}
		fmt.Fprintf(&b, "%08x-%08x rw-p 00000000 00:00 0          [heap]\n", androidHeapBase, androidRAM)
		fmt.Fprintf(&b, "%08x-%08x rw-p 00000000 00:00 0          [stack]\n", stackTop-stackSize, stackTop)
		return []byte(b.String()), true
	case "/proc/self/stat":
		return []byte(itoa32(androidPID) + " (" + a.Package + ") R 1 1 0 0 -1 4194624 0 0 0 0 0 0 0 0 20 0 2 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0\n"), true
	case "/proc/self/status":
		return []byte("Name:\t" + a.Package + "\nState:\tR (running)\nPid:\t" + itoa32(androidPID) + "\nPPid:\t1\nUid:\t10123\t10123\t10123\t10123\nThreads:\t2\nVmRSS:\t100000 kB\n"), true
	case "/proc/self/cmdline":
		return []byte(a.Package + "\x00"), true
	}
	for k, b := range a.obbs {
		if p == k || p == strings.Replace(k, "/sdcard/", "/storage/emulated/0/", 1) {
			return b, true
		}
	}
	if b, ok := m.lfAsset(p); ok {
		return b, true
	}
	return nil, false
}

// androidHostPath maps the app's own writable folders to storage.
func (m *Machine) androidHostPath(p string) (string, bool) {
	a := m.Android
	if a == nil || m.StorageDir == "" {
		return "", false
	}
	p = path.Clean(strings.Replace(p, "/storage/emulated/0/", "/sdcard/", 1))
	for _, root := range []string{a.dataDir(), a.extDir()} {
		if p == root || strings.HasPrefix(p, root+"/") {
			rel := strings.TrimPrefix(strings.TrimPrefix(p, root), "/")
			sub := "data"
			if root == a.extDir() {
				sub = "external"
			}
			return path.Join(m.StorageDir, sub, rel), true
		}
	}
	if a.IsLeapFrogApp() {
		// LeapFrog's engine keeps the tablet's own folders: /LF (settings,
		// the system's files) and /Local (each player's saves), on the
		// tablet under /sdcard, where the engine works (its relative
		// paths start there)
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		p = strings.TrimPrefix(p, "/sdcard")
		for _, root := range []string{"/LF", "/Local"} {
			if p == root || strings.HasPrefix(p, root+"/") {
				return path.Join(m.StorageDir, "LeapFrog", p), true
			}
		}
	}
	if a.IsInnoTabApp() {
		// VTech's InnoTab layer keeps each player's data in /user.<id>
		// (user.-1 when no one is signed in): the tablet's own folders
		if strings.HasPrefix(p, "/user.") {
			return path.Join(m.StorageDir, "InnoTab", p), true
		}
	}
	return "", false
}

// androidPID is the app's process id.
const androidPID = 100 // what getpid answers

// android memory layout: the libraries above the iOS layout's stack
const (
	androidLibBase  = 0x10000000
	androidHeapBase = 0x14000000 // the libraries must end below it
	androidRAM      = 0x30000000
)

// NewAndroidMachine loads an Android app's libraries, binds their imports
// and runs their initialisers. storage is where the app's own files go.
func NewAndroidMachine(app *AndroidApp, storage string) (*Machine, error) {
	m := &Machine{Android: app, RAM: make([]byte, androidRAM), importIdx: map[string]int{}, StorageDir: storage,
		missing: map[string]int{}, Log: func(string, ...any) {}, App: &App{byName: map[string]*zip.File{}}}
	m.start = time.Now()
	dropDoubledCopies(storage)
	m.codesAt = m.heap.initInRAM(androidHeapBase, androidRAM, m.RAM)
	m.initCPU()
	m.objc = newObjC(m)
	registerAll(m)
	registerAndroid(m)
	registerEGL(m)
	m.rq.async = true
	m.newJNI()
	base := uint32(androidLibBase)
	for _, n := range app.Libraries() {
		b, err := app.ReadFile("lib/armeabi-v7a/" + n)
		if err != nil {
			return nil, err
		}
		l, err := ParseELF(n, b, base)
		if err != nil {
			return nil, err
		}
		if l.Base+l.Size > androidHeapBase {
			return nil, fmt.Errorf("the app's libraries are too large (%s ends at %#x)", n, l.Base+l.Size)
		}
		if err := l.Load(m.RAM); err != nil {
			return nil, err
		}
		m.libs = append(m.libs, l)
		base += l.Size + 0x10000
	}
	for _, l := range m.libs {
		scope := m.libScope(l)
		l.Relocate(m.RAM, func(name string) uint32 {
			// first the library itself and the ones it needs: a library
			// does not see an unrelated one's symbols (several of an
			// InnoTab title's stage libraries export android_main, and
			// libInnoTabApp's glue must call its own)
			for _, d := range scope {
				if v, ok := d.Exports[name]; ok {
					return v
				}
			}
			return m.androidResolve(name)
		})
	}
	m.installGuestHLE()
	return m, nil
}

// libScope is a library and the app libraries it needs, directly or not,
// in load order.
func (m *Machine) libScope(l *ELFLib) []*ELFLib {
	byName := map[string]*ELFLib{}
	for _, x := range m.libs {
		byName[x.Name] = x
	}
	in := map[*ELFLib]bool{l: true}
	queue := []*ELFLib{l}
	for len(queue) > 0 {
		x := queue[0]
		queue = queue[1:]
		for _, n := range x.Needed {
			if d := byName[n]; d != nil && !in[d] {
				in[d] = true
				queue = append(queue, d)
			}
		}
	}
	var scope []*ELFLib
	for _, x := range m.libs {
		if in[x] {
			scope = append(scope, x)
		}
	}
	return scope
}

// androidResolve finds a symbol: in the app's libraries (in load order),
// then Android's data symbols, then a host function.
func (m *Machine) androidResolve(name string) uint32 {
	for _, l := range m.libs {
		if v, ok := l.Exports[name]; ok {
			return v
		}
	}
	if f := androidData[name]; f != nil {
		return f(m)
	}
	return m.stubFor("_" + name)
}

// RunInitialisers runs the libraries' constructors, as the dynamic linker
// does when they are loaded.
func (m *Machine) RunInitialisers() {
	for _, l := range m.libs {
		for _, f := range l.Init {
			if m.Halt != "" {
				return
			}
			m.Call(f)
		}
	}
}

// LibSymbol is a symbol of one of the app's libraries (0 if none).
func (m *Machine) LibSymbol(name string) uint32 {
	for _, l := range m.libs {
		if v, ok := l.Exports[name]; ok {
			return v
		}
	}
	return 0
}

// initCPU sets up the processor as both kinds of app expect it.
func (m *Machine) initCPU() {
	c := arm.New(m.RAM, 0, nullBus{})
	c.Reset()
	c.SetCPSR(arm.ModeUSR, 0x1f)
	c.CPACR = 0xf << 20 // VFP on
	c.FPEXC = 1 << 30
	c.SetSVCHook(m.svc)
	c.OnUndef = func(c *arm.CPU, pc, insn uint32) bool {
		if lim := m.stubLimit(); pc >= lim-8 && pc < lim {
			// the return trap reached in Thumb state (a function that
			// returned with "mov pc, lr"): the call has returned all the same
			if m.Trace {
				m.Log("android: Thumb return trap, lr %#x sp %#x", c.R[14], c.R[13])
			}
			m.svc(c, svcReturn)
			return true
		}
		m.stop(fmt.Sprintf("unknown instruction %08x at %#x (lr %#x)", insn, pc, c.R[14]))
		return true
	}
	m.CPU = c
	m.w32(m.stubLimit()-8, 0xef000000|svcReturn) // the return trap: svc #svcReturn
	m.w32(m.stubLimit()-4, 0xe12fff1e)           // bx lr
	m.CPU.R[13] = stackTop - 64
}

// androidProc are the system files apps read to learn about the device.
var androidProc = map[string]string{
	"/proc/cpuinfo": "Processor\t: ARMv7 Processor rev 0 (v7l)\nprocessor\t: 0\nBogoMIPS\t: 13.53\n\n" +
		"processor\t: 1\nBogoMIPS\t: 13.53\n\nFeatures\t: swp half thumb fastmult vfp edsp neon vfpv3 tls vfpv4 idiva idivt\n" +
		"CPU implementer\t: 0x51\nCPU architecture: 7\nCPU variant\t: 0x1\nCPU part\t: 0x06f\nCPU revision\t: 0\n\n" +
		"Hardware\t: QCT APQ8064 FLO\nRevision\t: 0000\nSerial\t\t: 0000000000000000\n",
	"/sys/devices/system/cpu/present":  "0-1\n",
	"/sys/devices/system/cpu/possible": "0-1\n",
	"/proc/meminfo":                    "MemTotal:        1856000 kB\nMemFree:          600000 kB\nBuffers:           20000 kB\nCached:           300000 kB\n",
	"/proc/stat":                       "cpu  1000 0 1000 100000 0 0 0 0 0 0\ncpu0 500 0 500 50000 0 0 0 0 0 0\ncpu1 500 0 500 50000 0 0 0 0 0 0\n",
	"/proc/version":                    "Linux version 3.4.0 (android-build) #1 SMP PREEMPT\n",
}

// androidData are Android's variables that libraries import.
var androidData = map[string]func(m *Machine) uint32{}

// androidDirExists: the folders above the app's files, which always exist.
func (m *Machine) androidDirExists(p string) bool {
	a := m.Android
	p = path.Clean(strings.Replace(p, "/storage/emulated/0/", "/sdcard/", 1))
	switch p {
	case "/proc", "/proc/self", "/proc/self/task", "/proc/" + itoa32(androidPID), "/sdcard", "/data", "/data/app":
		return true
	}
	// folders inside the .apk (Unity's own file system looks there)
	if rel, ok := strings.CutPrefix(p, a.apkPath()+"/"); ok {
		if a.dirs == nil {
			a.dirs = map[string]bool{}
			for _, f := range a.apk.File {
				for d := path.Dir(f.Name); d != "." && d != "/" && !a.dirs[d]; d = path.Dir(d) {
					a.dirs[d] = true
				}
			}
		}
		return a.dirs[rel]
	}
	for _, d := range []string{a.apkPath(), a.libDir(), a.obbDir(), a.dataDir() + "/files", a.cacheDir(), a.extDir() + "/files"} {
		if d == p || strings.HasPrefix(d, p+"/") {
			return true
		}
	}
	return false
}

// linuxSyscall answers the system calls Android code makes itself (svc #0,
// the call's number in r7): Mono flushes the processor's cache after it
// writes code.
func (m *Machine) linuxSyscall(c *arm.CPU) {
	switch c.R[7] {
	case 0xf0002: // cacheflush: new code was written (the translator forgets the old)
		m.codeWritten(c.R[0], c.R[1])
		c.R[0] = 0
	case 224: // gettid
		c.R[0] = tidBase + m.curThreadID()
	case 20: // getpid
		c.R[0] = androidPID
	default:
		m.logOnce(fmt.Sprintf("android: system call %d is not written", c.R[7]))
		c.R[0] = uint32(0xffffffda) // -ENOSYS
	}
}

// AndroidStart starts a Unity app as Android's Java side does: the
// libraries' constructors and JNI_OnLoad, Unity's NativeLoader and
// UnityPlayer.initJni, its Java helpers (WWW), the game's data file, and a
// window to draw in. Then AndroidStep runs it frame by frame.
func (m *Machine) AndroidStart() error {
	if m.UseGPU {
		if err := m.StartGPU(); err != nil && m.GPULog != nil {
			m.GPULog("gpu: not used: " + err.Error())
		}
	}
	m.RunInitialisers()
	for _, l := range m.libs {
		if f, ok := l.Exports["JNI_OnLoad"]; ok && m.Halt == "" {
			m.Call(f, m.jni.vm, 0)
			break // libmain's loads Unity's own
		}
	}
	up := func(k string, args ...uint32) {
		if m.Halt == "" {
			m.CallNative("com/unity3d/player/UnityPlayer."+k, 0, args...)
		}
	}
	if m.Halt == "" {
		m.CallNative("com/unity3d/player/NativeLoader.load(Ljava/lang/String;)Z", 0, m.jni.newString(m.Android.libDir()))
	}
	up("initJni(Landroid/content/Context;)V", m.Activity())
	// Unity's Java player hands over the classes its WWW and web requests
	// run on; without them a download never starts
	up("nativeInitWWW(Ljava/lang/Class;)V", m.jni.class("com/unity3d/player/WWW"))
	up("nativeInitWebRequest(Ljava/lang/Class;)V", m.jni.class("com/unity3d/player/UnityWebRequest"))
	up("nativeFile(Ljava/lang/String;)V", m.jni.newString(m.Android.apkPath()))
	up("nativeRecreateGfxState(ILandroid/view/Surface;)V", 0, m.jni.ref(&jobj{cls: "android/view/Surface"}))
	up("nativeResume()V")
	up("nativeFocusChanged(Z)V", 1)
	if m.Halt != "" {
		return errors.New(m.Halt)
	}
	return nil
}

// AndroidFrame runs one frame of the app: a sixtieth of a second passes,
// the Choreographer's callbacks run, Unity renders, and the other threads
// get their turn. It reports whether the app is still running.
func (m *Machine) AndroidStep() bool { return m.AndroidStepFor(time.Second / 60) }

// AndroidStepFor runs a frame that stands for dt of the app's time (held
// between 1/240 and 1/15 s), as RunFrameFor does for iOS apps.
func (m *Machine) AndroidStepFor(dt time.Duration) bool {
	if m.Halt != "" {
		return false
	}
	m.advance(min(max(int64(dt.Seconds()*tickRate+0.5), tickRate/240), tickRate/15))
	m.AndroidVsync()
	m.runJavaQueue()
	t0 := time.Now()
	m.CallNative("com/unity3d/player/UnityPlayer.nativeRender()Z", 0)
	tMain := time.Since(t0)
	m.runThreads(300000)
	// what is left of the frame's time goes to the other threads; when the
	// frame took longer than that, as long again (a level loading on a
	// worker thread would otherwise get a sliver a frame: on a phone it
	// has a core of its own)
	// (of a 60th of a second, not of dt: a slow frame's dt gave the
	// threads three quarters of it again, and so a slower one after)
	m.runThreadsFor(t0, max(min(dt, time.Second/60)*3/4, time.Since(t0)*2))
	if s := m.gpu; s != nil {
		s.stat(m, tMain, time.Since(t0))
	}
	if m.rq.rw == nil {
		m.rq.flush()
	} else { // with workers, the frame is shown when they have drawn it
		m.rq.poll()
	}
	m.mixFrame()
	return m.Halt == ""
}

// mergeZips joins zip archives into one whose central directory lists the
// entries of all of them (the first one's when names repeat). Unity reads a
// game's files from its .apk; a game split into an .apk and an OBB is given
// both in one, as if it had not been split.
func mergeZips(parts ...[]byte) ([]byte, error) {
	var out bytes.Buffer
	var cd bytes.Buffer
	seen := map[string]bool{}
	n := 0
	for _, z := range parts {
		base := uint32(out.Len())
		eocd := bytes.LastIndex(z, []byte("PK\x05\x06"))
		if eocd < 0 || eocd+22 > len(z) {
			return nil, errors.New("not a zip archive")
		}
		cdSize := binary.LittleEndian.Uint32(z[eocd+12:])
		cdOff := binary.LittleEndian.Uint32(z[eocd+16:])
		if uint64(cdOff)+uint64(cdSize) > uint64(len(z)) {
			return nil, errors.New("damaged zip archive")
		}
		out.Write(z[:cdOff]) // the entries' data
		for p := cdOff; p+46 <= cdOff+cdSize; {
			if string(z[p:p+4]) != "PK\x01\x02" {
				return nil, errors.New("damaged zip directory")
			}
			nl := uint32(binary.LittleEndian.Uint16(z[p+28:]))
			el := uint32(binary.LittleEndian.Uint16(z[p+30:]))
			ml := uint32(binary.LittleEndian.Uint16(z[p+32:]))
			end := p + 46 + nl + el + ml
			name := string(z[p+46 : p+46+nl])
			if !seen[name] {
				seen[name] = true
				rec := append([]byte(nil), z[p:end]...)
				binary.LittleEndian.PutUint32(rec[42:], binary.LittleEndian.Uint32(rec[42:])+base)
				cd.Write(rec)
				n++
			}
			p = end
		}
	}
	if n > 0xffff || out.Len()+cd.Len() > 0xffffffff {
		return nil, errors.New("the archives are too large to join")
	}
	off := uint32(out.Len())
	out.Write(cd.Bytes())
	var e [22]byte
	copy(e[:], "PK\x05\x06")
	binary.LittleEndian.PutUint16(e[8:], uint16(n))
	binary.LittleEndian.PutUint16(e[10:], uint16(n))
	binary.LittleEndian.PutUint32(e[12:], uint32(cd.Len()))
	binary.LittleEndian.PutUint32(e[16:], off)
	out.Write(e[:])
	return out.Bytes(), nil
}

// unityVersion is the Unity version libunity.so names (as "5.6.1p1 (hash)").
var unityVersion = regexp.MustCompile(`\b(\d+)\.(\d+)\.\d+[abfp]\d+ \([0-9a-f]{12}\)`)

// unityReadsStored reports whether the game's Unity (5.6 and later) reads
// its data files straight from the .apk, which it can only do for files
// stored uncompressed: as Android packages them, but not as some
// repackaged downloads (.xapk) do.
func unityReadsStored(z *zip.Reader) bool {
	for _, f := range z.File {
		if !strings.HasSuffix(f.Name, "/libunity.so") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return false
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		v := unityVersion.FindSubmatch(b)
		if v == nil {
			return false
		}
		major, _ := strconv.Atoi(string(v[1]))
		minor, _ := strconv.Atoi(string(v[2]))
		return major > 5 || major == 5 && minor >= 6
	}
	return false
}

// storeUnityData rewrites an archive with the files under assets/ stored
// uncompressed (each one's data at a 16-byte boundary), the rest as they
// are.
func storeUnityData(z *zip.Reader) ([]byte, error) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range z.File {
		if !strings.HasPrefix(f.Name, "assets/") || f.Method == zip.Store {
			if err := w.Copy(f); err != nil {
				return nil, err
			}
			continue
		}
		w.Flush()
		h := f.FileHeader
		h.Method = zip.Store
		h.Flags &^= 0x8 // no data descriptor
		// pad the extra field so that the data starts on 16 bytes
		at := buf.Len() + 30 + len(h.Name)
		h.Extra = nil
		{
			pad := (16 - (at+4)%16) % 16
			h.Extra = make([]byte, 4+pad)
			binary.LittleEndian.PutUint16(h.Extra, 0xd935) // Android's zipalign id
			binary.LittleEndian.PutUint16(h.Extra[2:], uint16(pad))
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
		h.CRC32 = crc32.ChecksumIEEE(data)
		h.CompressedSize64, h.UncompressedSize64 = uint64(len(data)), uint64(len(data))
		dst, err := w.CreateRaw(&h)
		if err != nil {
			return nil, err
		}
		if _, err := dst.Write(data); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// dropDoubledCopies removes the XML files a game copied out of its own
// assets with their contents twice over (an earlier Hopper gave Unity's
// WWW each file's bytes twice); the game copies them afresh, and reads
// them, where with the doubled one its licence screen never finished.
func dropDoubledCopies(storage string) {
	if storage == "" {
		return
	}
	filepath.WalkDir(filepath.Join(storage, "data", "files"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(p), ".xml") {
			return nil
		}
		b, err := os.ReadFile(p)
		if n := len(b); err == nil && n > 0 && n%2 == 0 && bytes.Equal(b[:n/2], b[n/2:]) && bytes.Contains(b[:min(n/2, 64)], []byte("<?xml")) {
			os.Remove(p)
		}
		return nil
	})
}

// cpus is how many processors an Android app is told the device has
// (AndroidCPUs; 2 when unset). Unity makes one job worker fewer.
func (m *Machine) cpus() int {
	if m.AndroidCPUs > 0 {
		return m.AndroidCPUs
	}
	return 2
}

// cpuFile is the text of a system file that tells of the processors, or "".
func (m *Machine) cpuFile(p string) string {
	n := m.cpus()
	switch p {
	case "/sys/devices/system/cpu/present", "/sys/devices/system/cpu/possible":
		return fmt.Sprintf("0-%d\n", n-1)
	case "/proc/cpuinfo":
		var b strings.Builder
		b.WriteString("Processor\t: ARMv7 Processor rev 0 (v7l)\n")
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, "processor\t: %d\nBogoMIPS\t: 13.53\n\n", i)
		}
		b.WriteString("Features\t: swp half thumb fastmult vfp edsp neon vfpv3 tls vfpv4 idiva idivt\n" +
			"CPU implementer\t: 0x51\nCPU architecture: 7\nCPU variant\t: 0x1\nCPU part\t: 0x06f\nCPU revision\t: 0\n\n" +
			"Hardware\t: QCT APQ8064 FLO\nRevision\t: 0000\nSerial\t\t: 0000000000000000\n")
		return b.String()
	case "/proc/stat":
		var b strings.Builder
		fmt.Fprintf(&b, "cpu  %d 0 %d %d 0 0 0 0 0 0\n", 500*n, 500*n, 50000*n)
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, "cpu%d 500 0 500 50000 0 0 0 0 0 0\n", i)
		}
		return b.String()
	}
	return ""
}
