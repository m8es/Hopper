// Package emu runs an emulated system on its own goroutine and exposes a
// thread-safe view of it to the interface.
package emu

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"leapemu/systems/lf1000"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"leapemu/firmware"
	"leapemu/guest"
	"leapemu/systems/gpl16250"
	"leapemu/systems/lf2000"
	"leapemu/systems/spg2xx"
	"leapemu/systems/vflash"
	"leapemu/systems/w55va91"
)

type Options struct {
	StoragePath string // file holding the tablet's internal storage
	// LaunchCart starts the cartridge game by itself once the tablet reaches
	// its home screen (see autolaunch.go).
	LaunchCart bool
	// SignInColumn is the sign-in screen column (0-3) to tap when launching
	// a cartridge, or -1 to wait for the person.
	SignInColumn int
	// CloseConnectNag closes the "Connect now" reminder automatically.
	CloseConnectNag bool
	// OnSignIn is told which column the person tapped on the sign-in screen.
	// It is called on the caller's thread of Touch, without locks held.
	OnSignIn func(column int)
}

// Setup stages, reported while the internal storage is prepared on first use.
const (
	StageNone = iota
	StageBoot
	StageFormat
	StageCopy
	StageBulk
	StageContent
	StagePatch // installing an emulator system update into existing storage
	StageFailed
)

// storeStatus remembers whether the last write of a console's own storage
// (its flash, card or memory file in the Storage folder) failed.
type storeStatus struct{ v atomic.Value }

func (st *storeStatus) note(err error) {
	if err != nil {
		st.v.Store(err.Error())
	} else {
		st.v.Store("")
	}
}

// StorageProblem is why the console's storage could not be saved the last
// time it was tried (a full or read-only disk, say), or "" when it saved.
func (s *Session) StorageProblem() string {
	v, _ := s.store.v.Load().(string)
	return v
}

// guard runs part of the console's work (with s.mu held). If Hopper's own
// code fails in it (a bug, not the console's program), the console is
// stopped and the reason kept, instead of the whole app closing; storage
// already saved is untouched. After that it runs nothing.
func (s *Session) guard(f func()) (ok bool) {
	if s.crash != "" {
		return false
	}
	defer func() {
		if r := recover(); r != nil {
			s.crash = fmt.Sprintf("%v\n%s", r, debug.Stack())
			s.setOff(true)
			s.offWhy = fmt.Sprintf("Hopper hit an internal error while running the console (%v), and stopped the console so the app would not close. Progress saved before this is kept. The details are on the Problems page.", r)
			ok = false
		}
	}()
	if s.io != nil {
		// with a second processor (Smart Cycle, cores.go there), the
		// Machine is taken while the emulator works with it
		s.io.m.MainEnter()
		defer s.io.m.MainLeave()
	}
	f()
	return true
}

// Crash is the internal error that stopped the console, with where it
// happened, or "".
func (s *Session) Crash() string { s.mu.Lock(); defer s.mu.Unlock(); return s.crash }

type Session struct {
	store    storeStatus // see StorageProblem
	crash    string      // see guard
	mu       sync.Mutex
	cs       *clickCore    // set when the session is a ClickStart rather than a LeapPad2
	mg       *mobigoCore   // set when the session is a MobiGo
	vr       *vreaderCore  // set when the session is a V.Reader
	it       *innotabCore  // set when the session is an InnoTab 2
	io       *iosCore      // set when the session is an iOS app
	lp       *padCore      // set when the session is an original LeapPad
	dj       *didjCore     // set when the session is a Didj
	bn       *beenaCore    // set when the session is an Advanced Pico Beena
	px       *pixterCore   // set when the session is a Pixter
	vf       *vflashCore   // set when the session is a V.Flash
	core     *frameCoreRun // set when the session runs a FrameCore (console.go)
	cdisp    consoleDisp   // how evenly the pictures reach the screen (display.go)
	iq       *iquestCore   // set when the session is an iQuest
	n64      *n64Core      // set when the session is a Nintendo 64
	nes      *nesCore      // set when the session is an NES
	fl       *flashCore    // set when the session is a Flash game
	snes     *snesCore     // set when the session is a Super Nintendo
	gbc      *gbcCore      // set when the session is a Game Boy Color
	gba      *gbaCore      // set when the session is a Game Boy Advance
	arcade   *arcadeCore   // set when the session is an arcade board
	pico     *picoCore     // set when the session is a Sega Pico
	lst      *leapsterCore // set when the session is a Leapster
	zp       *zippityCore  // set when the session is a Zippity
	offWhy   string        // why the console stopped by itself, when it says more than "switched itself off"
	offFine  bool          // and that stop was a normal one (a game that closed itself): not a problem
	m        *lf2000.Machine
	fw       *firmware.Set
	opt      Options
	stop     chan struct{}
	done     chan struct{}
	paused   bool
	turbo    bool
	slow     atomic.Int32 // 2 or 4: run at a half or a quarter of real speed
	stepLeft int          // frames to run before pausing again (frame by frame)
	pace     pacing
	quick    struct {
		paused, off atomic.Bool
		speed       atomic.Uint64
	} // copies the windows read without waiting
	rw        rewinder
	rwOn      bool // copies for rewinding are being kept
	rewinding bool
	rwPhase   int
	conMu     sync.Mutex
	lines     []string
	cur       strings.Builder
	speed     float64
	started   time.Time
	frame     []byte
	stage     int
	stageAt   time.Time
	setupOK   bool
	off       bool
	lastSave  time.Time
	nor       *lf2000.SPINor
	parts     [][]byte // content pieces still to install
	partN     int
	patchOK   bool
	cart      *lf2000.NAND // cartridge in the slot (survives guest restarts)
	cartName  string
	amu       sync.Mutex
	mic       mic
	abuf      []byte     // sound waiting to be played: 32 kHz 16-bit stereo
	aphase    float64    // PullAudioStretched: how far into the next sample it is
	mips      float64    // emulated processor speed now in force
	hd        int        // internal 3D resolution multiplier asked for
	tiltWant  [2]float64 // lean asked for (right, toward), as sines
	tilt      [2]float64 // lean in force, eased toward tiltWant
	nativeW   int
	exWin     [4]int                          // the Leapster Explorer game's window on a LeapPad2 (x, y, w, h), w 0 when none; under fmu
	exHeld    map[string]bool                 // the Explorer buttons ExplorerButton is holding down; under fmu
	exQueue   []*exPress                      // Explorer button presses waiting or being touched (exPump); under mu
	exCur     *exPress                        // the one touching the panel now
	exSince   uint64                          // the tablet's time (ns) the panel was last touched or let go
	exDpad    map[lf2000.Button]lf2000.Button // d-pad buttons pressed while an Explorer game showed, and the pin pressed for each; under fmu
	nativeH   int
	frameOwn  bool      // s.frame is our own buffer (not the 3D renderer's)
	ring      [3][]byte // pictures composed at the tablet's vertical syncs
	ringAt    int
	hostMIPS  float64    // smoothed estimate of what this PC can execute
	saveMu    sync.Mutex // one storage write at a time
	fmu       sync.Mutex // guards the composed picture below
	fseq      uint64     // display frame number the picture was composed for
	picAt     time.Time  // (LeapPad2) when composeFrame last ran
	fgen      uint64
	fw2, fh2  int
	fon       bool
	vsyncs    atomic.Uint64
	frameCh   chan struct{}
	// the monitor's refreshes as the window sees them (Vblank): how many,
	// when the last was, the time between them (smoothed), and a signal
	vb      vblank
	chunkOK bool
	// recovered: the newest storage was damaged or missing and the copy
	// before it was used (Recovered reports it once)
	recovered bool

	// starting a cartridge straight from its card (autolaunch.go)
	appPath       string // program the firmware last started (LoadNewApp)
	launchPending bool
	inSignIn      bool
	userTouching  bool
	taps          []tap
	tapUp         uint64
	tapX, tapY    int
}

type conWriter struct{ s *Session }

func (w conWriter) Write(p []byte) (int, error) {
	s := w.s
	s.conMu.Lock()
	for _, b := range p {
		switch {
		case b == '\n':
			s.watch(s.cur.String())
			s.lines = append(s.lines, s.cur.String())
			s.cur.Reset()
			if len(s.lines) > 2000 {
				s.lines = append(s.lines[:0], s.lines[500:]...)
			}
		case b == '\r' || b == 7:
		case b == 8:
			if t := s.cur.String(); len(t) > 0 {
				s.cur.Reset()
				s.cur.WriteString(t[:len(t)-1])
			}
		case b == '\t':
			s.cur.WriteString("    ")
		case b >= 32 && b < 127:
			s.cur.WriteByte(b)
		}
	}
	s.conMu.Unlock()
	return len(p), nil
}

const setupScript1 = ". /etc/profile; mount -a; mdev -s; ubimkvol /dev/ubi0 -N RFS -m && mount -t ubifs ubi0:RFS /mnt && echo MOUNTED\n"
const contentScript = ". /etc/profile; mount -a; mdev -s; ubiattach -m 6 && mdev -s && mount -t ubifs ubi0:ubi_bulk /mnt && rm -f /mnt/doom /mnt/*/doom /mnt/*/*/doom; cp -a /bulk/. /mnt/ && { B=/mnt; " + appsForEveryone + "; true; } && sync && umount /mnt && ubidetach -m 6 && echo CHUNKDONE || echo SETUPFAILED\n"
const setupScript2 = "cd / && cp -a bin etc lib sbin usr var LF Firmware flags linuxrc erootfs.md5 /mnt/ && mkdir /mnt/proc /mnt/sys /mnt/dev /mnt/tmp /mnt/mnt && mknod /mnt/dev/console c 5 1 && mknod /mnt/dev/null c 1 3 && touch /mnt/flags/console_out && echo '" + guest.PointerCal + "' > /mnt/flags/pointercal && sync && umount /mnt && echo RFSDONE && ubiattach -m 6 && mdev -s && ubimkvol /dev/ubi1 -N ubi_bulk -m && mount -t ubifs ubi1:ubi_bulk /mnt && sync && umount /mnt && ubidetach -m 6 && ubidetach -m 5 && { mfgdata set locale en-us; mfgdata set locale en-us; echo ALLDONE; } || echo SETUPFAILED\n"

// watch follows the first-use storage setup through the serial console.
// Called with s.mu held (from inside Machine.Run).
// patchScript brings storage made by an older emulator version up to date.
var patchScript = ". /etc/profile; mount -a; mdev -s; mount -t ubifs ubi0:RFS /mnt && echo '" + guest.PointerCal + "' > /mnt/flags/pointercal" + patchCopy() + " && " + appAccessPatch + " && sync && umount /mnt && ubidetach -m 5 && echo PATCHDONE || echo SETUPFAILED\n"

// appsForEveryone makes the built-in apps visible to every player profile.
// The home screen lists an app only if its meta.inf grants access, to all
// profiles (DeviceAccess=1, as My Books has) or to chosen ones; the built-in
// Pet Pad, Camera, Gallery and Music Player say nothing, so no profile saw
// them. $B is where the content partition is mounted.
const appsForEveryone = "for f in $B/ProgramFiles/*/meta.inf; do grep -q Access $f || { echo >> $f; echo DeviceAccess=1 >> $f; }; done"

// appAccessPatch applies appsForEveryone to existing storage. It never fails
// the update: a tablet without the content is left as it is.
const appAccessPatch = "{ ubiattach -m 6 && mdev -s && mkdir -p /b && mount -t ubifs ubi1:ubi_bulk /b && B=/b && " + appsForEveryone + "; sync; umount /b; ubidetach -m 6; true; }"

func patchCopy() string {
	out := ""
	for name := range guest.Files {
		out += " && cp /" + name + " /mnt/" + name
	}
	return out
}

func (s *Session) watch(line string) {
	if s.dj != nil && s.dj.explorer && strings.TrimSpace(line) == "HOPPER-SETUP-42" {
		s.dj.setupSeen = true
	}
	if s.stage == StageFailed || s.dj != nil {
		return
	}
	t := strings.TrimSpace(line)
	if i := strings.Index(t, "] "); i >= 0 && strings.HasPrefix(t, "[") {
		t = t[i+2:]
	}
	if s.stage == StageNone {
		s.autoWatch(t)
		return
	}
	switch {
	case s.stage == StageContent && strings.HasPrefix(t, "Freeing init memory"):
		s.m.ConsoleInput([]byte(contentScript))
	case s.stage == StagePatch && strings.HasPrefix(t, "Freeing init memory"):
		s.m.ConsoleInput([]byte(patchScript))
	case t == "PATCHDONE":
		s.patchOK = true
	case t == "CHUNKDONE":
		s.chunkOK = true
	case s.stage == StageBoot && strings.HasPrefix(t, "Freeing init memory"):
		s.m.ConsoleInput([]byte(setupScript1 + setupScript2))
		s.stage = StageFormat
	case t == "MOUNTED":
		s.stage = StageCopy
	case t == "RFSDONE":
		s.stage = StageBulk
	case t == "ALLDONE":
		s.setupOK = true
	case t == "SETUPFAILED":
		s.stage = StageFailed
	}
}

// Start powers on a LeapPad 2 with the given firmware. If the internal
// storage file does not exist yet, the session first builds it using the
// firmware's own tools and then restarts into a normal boot.
func Start(fw *firmware.Set, o Options) (*Session, error) {
	s := &Session{frameCh: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), fw: fw, opt: o}
	flash := lf2000.NewNAND1G()
	have := false
	if o.StoragePath != "" {
		if f, err := os.Open(o.StoragePath); err == nil {
			err = flash.Load(f)
			f.Close()
			if err != nil {
				// The newest copy is damaged: use the one before it.
				bak := o.StoragePath + ".bak"
				if b, berr := os.Open(bak); berr == nil {
					flash = lf2000.NewNAND1G()
					berr = flash.Load(b)
					b.Close()
					if berr == nil {
						os.Rename(o.StoragePath, o.StoragePath+".damaged")
						copyErr := copyFileSynced(bak, o.StoragePath)
						if copyErr == nil {
							err = nil
							s.recovered = true
						}
					}
				}
			}
			if err != nil {
				return nil, fmt.Errorf("the storage file could not be read (%v). Move or delete %s to start with fresh storage", err, o.StoragePath)
			}
			have = true
		} else if b, berr := os.Open(o.StoragePath + ".bak"); berr == nil {
			// Only the previous copy exists (Hopper stopped between the two
			// renames of a save): carry on from it.
			berr = flash.Load(b)
			b.Close()
			if berr == nil && copyFileSynced(o.StoragePath+".bak", o.StoragePath) == nil {
				have, s.recovered = true, true
			} else {
				flash = lf2000.NewNAND1G()
			}
		}
	}
	s.nor = lf2000.NewSPINor()
	if b, err := os.ReadFile(s.norPath()); err == nil && len(b) == len(s.nor.Data) {
		copy(s.nor.Data, b)
	}
	mode := modeNormal
	if !have {
		mode = modeSetup
	} else if s.patchPending() {
		mode = modePatch
	} else if s.contentPending() {
		mode = modeContent
	}
	if err := s.boot(flash, mode, nil); err != nil {
		return nil, err
	}
	go s.loop()
	return s, nil
}

// boot creates a fresh machine around the given flash chip.
const (
	modeNormal = iota
	modeSetup
	modeContent
	modePatch
)

func (s *Session) patchMarker() string { return s.opt.StoragePath + ".system-version" }

// patchPending reports whether the storage was prepared by an older version
// of the emulator and still needs the current guest libraries.
func (s *Session) patchPending() bool {
	if s.opt.StoragePath == "" || len(s.fw.RootFS) == 0 {
		return false
	}
	b, _ := os.ReadFile(s.patchMarker())
	return strings.TrimSpace(string(b)) != guest.Version
}

func (s *Session) next() int {
	switch {
	case s.patchPending():
		return modePatch
	case s.contentPending():
		return modeContent
	}
	return modeNormal
}

func (s *Session) markerPath() string { return s.opt.StoragePath + ".content-installed" }

// contentPending reports whether the factory content still has to be copied
// into the storage partition, preparing the pieces on first call.
func (s *Session) contentPending() bool {
	if len(s.parts) > 0 {
		return true
	}
	if len(s.fw.Bulk) == 0 || s.opt.StoragePath == "" {
		return false
	}
	if _, err := os.Stat(s.markerPath()); err == nil {
		return false
	}
	parts, err := firmware.SplitBulk(s.fw.Bulk, 90<<20)
	if err != nil || len(parts) == 0 {
		return false
	}
	s.parts, s.partN = parts, len(parts)
	return true
}

func (s *Session) boot(flash *lf2000.NAND, mode int, alive map[uint32]uint32) error {
	setup := mode == modeSetup
	m := lf2000.New()
	if mmuTranslator() && m.CPU.EnableJITMMU() && testJITVerify != nil {
		m.CPU.JITVerify(testJITVerify)
	}
	m.Flash = flash
	m.NOR = s.nor
	m.Console = conWriter{s}
	if s.mips == 0 {
		s.mips = 150
	}
	m.SetSpeed(int(s.mips))
	if err := m.LoadKernel(s.fw.Kernel); err != nil {
		return err
	}
	if alive != nil {
		m.SetAliveRegs(alive)
	}
	if setup || mode == modePatch {
		rd, err := firmware.BuildInitramfs(s.fw.RootFS)
		if err != nil {
			return err
		}
		m.SetSpeed(300)
		m.Cmdline = "console=ttyS0,115200n8 mem=70M@0x80200000 mem=240M@0x88000000 ubi.mtd=RFS rdinit=/bin/sh"
		m.Boot(rd)
		s.stage, s.stageAt = StageBoot, time.Now()
		if mode == modePatch {
			s.stage = StagePatch
		}
	} else if mode == modeContent {
		rd, err := firmware.BuildContentInitramfs(s.fw.RootFS, s.parts[0])
		if err != nil {
			return err
		}
		m.SetSpeed(300)
		m.Cmdline = "console=ttyS0,115200n8 mem=70M@0x80200000 mem=240M@0x88000000 rdinit=/bin/sh"
		m.Boot(rd)
		if s.stage != StageContent {
			s.stageAt = time.Now()
		}
		s.stage = StageContent
	} else {
		m.Boot(nil) // stock boot: the kernel's own command line, root on flash
		s.stage = StageNone
		m.AudioOut = s.audioIn
		m.AudioIn = s.micRead
		if s.hd > 1 {
			m.GL.SetScale(s.hd)
		}
		if s.cart != nil {
			m.InsertCart(s.cart)
		}
	}
	if s.m != nil && s.m.GL != nil {
		s.m.GL.SetAsync(false) // the old tablet's drawing helper
	}
	s.m = m
	return nil
}

func (s *Session) norPath() string {
	return filepath.Join(filepath.Dir(s.opt.StoragePath), "factory-data.nor")
}

// save writes the internal storage to disk. Called with s.mu held.
func (s *Session) save() error {
	if s.opt.StoragePath == "" || s.stage != StageNone && !s.setupOK {
		return nil
	}
	s.m.Flash.Dirty, s.nor.Dirty = false, false
	s.lastSave = time.Now()
	err := s.writeStorage(s.m.Flash, s.nor.Data)
	s.store.note(err)
	return err
}

// saveAsync writes storage from a snapshot on another thread, so a long play
// session is saved now and then without the tablet pausing.
func (s *Session) saveAsync() {
	if s.opt.StoragePath == "" {
		return
	}
	snap := s.m.Flash.Snapshot()
	nor := append([]byte(nil), s.nor.Data...)
	s.m.Flash.Dirty, s.nor.Dirty = false, false
	s.lastSave = time.Now()
	go func() { s.store.note(s.writeStorage(snap, nor)) }()
}

func (s *Session) writeStorage(flash *lf2000.NAND, nor []byte) error {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	os.MkdirAll(filepath.Dir(s.opt.StoragePath), 0o755)
	tmp := s.opt.StoragePath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := flash.Save(f); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	// On the disk for certain before it replaces anything: a power cut
	// must leave either the old storage or the new, never half of one.
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	// The previous storage is kept as .bak, to fall back on if the newest
	// is ever found damaged.
	bak := s.opt.StoragePath + ".bak"
	if _, err := os.Stat(s.opt.StoragePath); err == nil {
		os.Remove(bak)
		if err := os.Rename(s.opt.StoragePath, bak); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp, s.opt.StoragePath); err != nil {
		os.Rename(bak, s.opt.StoragePath)
		return err
	}
	return writeSynced(s.norPath(), nor)
}

// writeSynced writes a file through a temporary name, flushed to disk.
func writeSynced(name string, data []byte) error {
	tmp := name + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, name)
}

// housekeeping runs between slices with s.mu held.
func (s *Session) housekeeping() {
	switch {
	case s.setupOK, s.patchOK:
		s.setupOK = true // allow save() during setup
		s.save()
		s.setupOK, s.patchOK = false, false
		if s.opt.StoragePath != "" {
			os.WriteFile(s.patchMarker(), []byte(guest.Version+"\n"), 0o644)
		}
		s.boot(s.m.Flash, s.next(), nil)
	case s.chunkOK:
		s.chunkOK = false
		s.parts = s.parts[1:]
		s.setupOK = true // allow save() during setup
		s.save()
		s.setupOK = false
		if len(s.parts) > 0 {
			s.boot(s.m.Flash, modeContent, nil)
		} else {
			os.WriteFile(s.markerPath(), []byte("factory content installed\n"), 0o644)
			s.boot(s.m.Flash, modeNormal, nil)
		}
	case s.m.ResetRequested:
		if s.stage == StageNone {
			s.boot(s.m.Flash, modeNormal, s.m.AliveRegs())
		}
	case s.m.PowerOffRequested:
		s.save()
		s.setOff(true)
	case s.stage == StageNone && s.m.Flash.Dirty && time.Since(s.lastSave) > 2*time.Minute:
		s.saveAsync()
	}
}

// Setup reports first-use storage preparation: the stage and how long it has run.
func (s *Session) Setup() (stage int, elapsed time.Duration) {
	if s.small() {
		return StageNone, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stage, time.Since(s.stageAt)
}

// SetupPart reports which content piece is being installed (1-based) and how many there are.
func (s *Session) SetupPart() (i, n int) {
	if s.small() {
		return 0, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.partN - len(s.parts) + 1, s.partN
}

// OffReason says why the console stopped by itself ("" for a plain power-off).
func (s *Session) OffReason() string { s.mu.Lock(); defer s.mu.Unlock(); return s.offWhy }

// OffNormal says the console's stop was a normal one (a game that closed
// itself), not one for the Problems page.
func (s *Session) OffNormal() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.offFine }

// PoweredOff is true once the tablet has switched itself off.
func (s *Session) PoweredOff() bool { return s.quick.off.Load() }

func (s *Session) loop() {
	defer close(s.done)
	const slice = 4 * time.Millisecond
	next := time.Now()
	winStart, winVirt := time.Now(), time.Duration(0)
	// In step with the monitor: the tablet's display interrupt comes every
	// 1/60 s of its time, whatever it is doing, so when the monitor's
	// refreshes fit (60, 120, 240 Hz) the slices of a frame run back to
	// back and the loop waits for the refresh its picture is due on;
	// otherwise each slice keeps time by the clock.
	locked, lockTick := false, uint64(0)
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		frameNow := false
		s.mu.Lock()
		paused, turbo := s.paused || s.off, s.turbo || s.stage != StageNone && s.stage != StageFailed
		if !paused {
			i0, v0, t0 := s.m.CPU.Insns, s.m.Vsyncs, time.Now()
			if !s.guard(func() { s.m.Run(uint64(slice)) }) {
				s.mu.Unlock()
				continue
			}
			if s.stage == StageNone {
				s.adapt(s.m.CPU.Insns-i0, time.Since(t0), slice)
				if s.tilt != s.tiltWant {
					// Ease toward the asked-for lean: a hand does not snap.
					for i := range s.tilt {
						d := s.tiltWant[i] - s.tilt[i]
						if d > 0.04 {
							d = 0.04
						} else if d < -0.04 {
							d = -0.04
						}
						s.tilt[i] += d
					}
					s.m.SetTilt(s.tilt[0], s.tilt[1])
				}
			}
			if s.m.Vsyncs != v0 {
				frameNow = true
				s.frameDone()
				compose := !turbo || time.Since(s.picAt) >= turboComposeGap
				if !compose {
					// Faster than the window can show: the last picture
					// stands for this frame too (so the window doesn't
					// compose one itself, mid-frame).
					s.fmu.Lock()
					if compose = s.frame == nil; !compose {
						s.fseq = s.vsyncs.Load() + 1
					}
					s.fmu.Unlock()
				}
				if compose {
					s.composeFrame()
					s.picAt = time.Now()
				}
				select {
				case s.frameCh <- struct{}{}:
				default:
				}
			}
			s.runTaps()
			s.exPump()
			s.housekeeping()
		}
		s.mu.Unlock()
		if paused {
			time.Sleep(20 * time.Millisecond)
			next = time.Now()
			winStart, winVirt = time.Now(), 0
			locked, lockTick = false, 0
			continue
		}
		winVirt += slice
		if !turbo && s.slowBy() == 1 && (frameNow || locked) {
			if !frameNow {
				next = time.Now() // between pictures: on with the next slice
				goto timed
			}
			if n, ok := s.refreshesPerFrame(time.Second / 60); ok {
				cur := s.vb.tick.Load()
				if lockTick == 0 {
					lockTick = cur
				}
				lockTick += uint64(n)
				if cur > lockTick+uint64(2*n) {
					lockTick = cur + uint64(n)
				}
				if s.waitVblanks(lockTick) {
					locked, next = true, time.Now()
					goto timed
				}
			}
			locked, lockTick = false, 0
		}
		next = next.Add(slice * s.slowBy())
		if now := time.Now(); turbo {
			next = now
		} else if d := next.Sub(now); d > 0 {
			s.sleepUntil(next)
		} else if d < -200*time.Millisecond {
			next = now // too slow to keep up; don't try to catch up
		}
	timed:
		if el := time.Since(winStart); el >= time.Second {
			s.mu.Lock()
			s.setSpeed(float64(winVirt) / float64(el))
			s.mu.Unlock()
			winStart, winVirt = time.Now(), 0
		}
	}
}

func (s *Session) Stop() {
	if s.dj != nil {
		s.didjStop()
		return
	}
	if s.vr != nil {
		s.vreaderStop()
		return
	}
	if s.io != nil {
		s.iosStop()
		return
	}
	if s.core != nil {
		s.coreStop()
		return
	}
	if s.vf != nil {
		s.vflashStop()
		return
	}
	if s.lp != nil {
		s.padStop()
		return
	}
	if s.it != nil {
		s.innotabStop()
		return
	}
	if s.mg != nil {
		s.mobigoStop()
		return
	}
	if s.cs != nil {
		close(s.stop)
		<-s.done
		s.cs.saveMem()
		return
	}
	close(s.stop)
	<-s.done
	if s.m != nil && s.m.GL != nil {
		s.m.GL.SetAsync(false)
	}
	s.mu.Lock()
	if s.m.Flash.Dirty || s.nor.Dirty {
		s.save()
	}
	s.mu.Unlock()
	s.saveMu.Lock() // let a background save finish before the program may exit
	s.saveMu.Unlock()
}

func (s *Session) SetPaused(p bool) { s.mu.Lock(); s.setPaused(p); s.mu.Unlock() }
func (s *Session) Paused() bool     { return s.quick.paused.Load() }
func (s *Session) SetTurbo(t bool)  { s.mu.Lock(); s.turbo = t; s.mu.Unlock() }

// Speed is emulated time divided by real time over the last second (1 = full speed).
func (s *Session) Speed() float64 { return math.Float64frombits(s.quick.speed.Load()) }

// Uptime is how long the emulated system has been running, in its own time.
func (s *Session) Uptime() time.Duration {
	if s.dj != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.didjUptime()
	}
	if s.vr != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.vreaderUptime()
	}
	if s.io != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.iosUptime()
	}
	if s.core != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.coreUptime()
	}
	if s.vf != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.vflashUptime()
	}
	if s.lp != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.padUptime()
	}
	if s.it != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.innotabUptime()
	}
	if s.mg != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return time.Duration(s.mg.frames) * time.Second / 60
	}
	if s.cs != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return time.Duration(s.cs.m.Frames) * time.Second / 60
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Duration(s.m.NowNS)
}

// Frame returns the current screen as RGBA. The slice is reused between calls.
// gen changes whenever the picture changes, so callers can skip rescaling.
func (s *Session) Frame() (pix []byte, w, h int, on bool, gen uint64) {
	if s.cs != nil {
		return s.clickFrame()
	}
	if s.mg != nil {
		return s.mobigoFrame()
	}
	if s.vr != nil {
		return s.vreaderFrame()
	}
	if s.io != nil {
		return s.iosFrame()
	}
	if s.core != nil {
		return s.coreFrame()
	}
	if s.vf != nil {
		return s.vflashFrame()
	}
	if s.lp != nil {
		return s.padFrame()
	}
	if s.it != nil {
		return s.innotabFrame()
	}
	if s.dj != nil {
		return s.didjFrame()
	}
	s.fmu.Lock()
	seq := s.vsyncs.Load() + 1
	if seq == s.fseq && s.frame != nil {
		defer s.fmu.Unlock()
		return s.frame, s.fw2, s.fh2, s.fon, s.fgen
	}
	s.fmu.Unlock()
	// No picture for this frame yet (the tablet's loop composes one at each
	// vertical sync; this is for the moments it has not: just started,
	// paused after a state was loaded). The tablet's lock is never taken
	// while holding the picture's: the loop takes them the other way round.
	s.mu.Lock()
	ds := s.m.DisplayState()
	s.mu.Unlock()
	s.fmu.Lock()
	defer s.fmu.Unlock()
	s.nativeW, s.nativeH = ds.Size()
	s.noteExplorerWindow(&ds)
	if pix, hw, hh, n, ok := ds.HD(); ok {
		// The 3D renderer's full-size frame is the whole picture: show it
		// as it is. Its frame counter says when it changes.
		s.frame, s.frameOwn = pix, false
		s.fseq, s.fw2, s.fh2, s.fon, s.fgen = seq, hw, hh, true, n<<8|0x81
		return pix, hw, hh, true, s.fgen
	}
	w, h = s.nativeW, s.nativeH
	if len(s.frame) != w*h*4 || !s.frameOwn {
		s.frame, s.frameOwn = make([]byte, w*h*4), true
	}
	on = ds.Render(s.frame, w, h)
	hsh := uint64(1469598103934665603)
	for i := 0; i+8 <= len(s.frame); i += 8 {
		hsh = (hsh ^ binary.LittleEndian.Uint64(s.frame[i:])) * 1099511628211
	}
	if on {
		hsh |= 1
	} else {
		hsh &^= 1
	}
	s.fseq, s.fw2, s.fh2, s.fon, s.fgen = seq, w, h, on, hsh
	return s.frame, w, h, on, hsh
}

// turboComposeGap: in turbo the LeapPad2 composes a picture at most this
// often (wall time); a window can't show them faster, and putting each one
// together cost about a tenth of a fast start.
const turboComposeGap = 8 * time.Millisecond

// composeFrame builds the picture for the display frame that has just
// begun. It is called by the tablet's own loop at each of the tablet's
// vertical syncs, with the tablet stopped between two slices: that is the
// moment the real display starts sending the frame buffer to the panel, and
// games time their drawing by it. (Composing later, from the window's
// thread while the tablet ran on, could catch a game in the middle of
// clearing and redrawing its buffer: a black or half-drawn picture.)
func (s *Session) composeFrame() {
	ds := s.m.DisplayState()
	s.fmu.Lock()
	defer s.fmu.Unlock()
	seq := s.vsyncs.Load() + 1
	s.nativeW, s.nativeH = ds.Size()
	s.noteExplorerWindow(&ds)
	if pix, hw, hh, n, ok := ds.HD(); ok {
		s.frame, s.frameOwn = pix, false
		s.fseq, s.fw2, s.fh2, s.fon, s.fgen = seq, hw, hh, true, n<<8|0x81
		return
	}
	w, h := s.nativeW, s.nativeH
	// three buffers in turn, so the window can still be reading the last
	// picture (or the one before) while this one is drawn
	s.ringAt = (s.ringAt + 1) % len(s.ring)
	buf := s.ring[s.ringAt]
	if len(buf) != w*h*4 {
		buf = make([]byte, w*h*4)
		s.ring[s.ringAt] = buf
	}
	on := ds.Render(buf, w, h)
	hsh := uint64(1469598103934665603)
	for i := 0; i+8 <= len(buf); i += 8 {
		hsh = (hsh ^ binary.LittleEndian.Uint64(buf[i:])) * 1099511628211
	}
	if on {
		hsh |= 1
	} else {
		hsh &^= 1
	}
	s.frame, s.frameOwn = buf, false
	s.fseq, s.fw2, s.fh2, s.fon, s.fgen = seq, w, h, on, hsh
}

// FrameTick blocks until the tablet starts a new display frame (60 per
// second of tablet time) or the timeout passes, and reports which.
// FrameSignal is the channel FrameTick waits on.
func (s *Session) FrameSignal() <-chan struct{} { return s.frameCh }

// vblank follows the monitor's refreshes.
type vblank struct {
	tick   atomic.Uint64
	last   atomic.Int64 // UnixNano of the latest
	period atomic.Int64 // ns between refreshes, smoothed; 0 until known
	// (only the window's refresh thread uses these)
	est      int64  // when the latest refresh should have come
	dwmCount uint64 // the compositor's refresh number last told
	ch       chan struct{}
	once     sync.Once
}

func (v *vblank) signal() chan struct{} {
	v.once.Do(func() { v.ch = make(chan struct{}, 1) })
	return v.ch
}

// Vblank tells the session the monitor has just begun a refresh (the
// window calls it on each one it waits for). Smart Cycle games can then
// run in step with the monitor (VsyncLock).
func (s *Session) Vblank(t time.Time) {
	v := &s.vb
	now := t.UnixNano()
	ticks := int64(1)
	if prev := v.last.Load(); prev != 0 {
		// refreshes between 2.5 and 40 ms apart (400 to 25 Hz) count;
		// longer gaps (the window hidden, a stall) start afresh. The time
		// is counted from the refresh as it should have come (est), so a
		// late wake-up counts the refreshes it missed, and the early one
		// after it doesn't count twice. The period is learnt from single
		// gaps alone (never from the count, which it decides).
		d := now - prev
		p := v.period.Load()
		switch {
		case d < 0 || d > 40_000_000:
			v.est = now
		case p == 0:
			if d >= 2_500_000 {
				v.period.Store(d)
			}
			v.est = now
		default:
			k := (now - v.est + p/4) / p
			if k <= 0 {
				return // the same refresh again
			}
			ticks = min(k, 8)
			v.est += k * p
			v.est += (now - v.est) / 16 // keep to the refreshes' phase
			if d > p*3/4 && d < p*5/4 || v.tick.Load() < 16 && d >= 2_500_000 {
				v.period.Store(p + (d-p)/32)
			}
		}
	} else {
		v.est = now
	}
	v.last.Store(now)
	v.tick.Add(uint64(ticks))
	select {
	case v.signal() <- struct{}{}:
	default:
	}
}

// VblankCount is Vblank told by the desktop compositor the number of the
// monitor's refresh (count, ever rising) and the monitor's rate: exact,
// with nothing to estimate.
func (s *Session) VblankCount(count uint64, hz float64, t time.Time) {
	v := &s.vb
	if hz < 25 || hz > 1000 {
		s.Vblank(t)
		return
	}
	v.period.Store(int64(float64(time.Second) / hz))
	v.est = t.UnixNano()
	// the refreshes counted so far go on from where they are, by the
	// compositor's count (a first count, or one that went back, only sets
	// where counting starts)
	c := v.dwmCount
	if c != 0 && count > c && count-c <= 64 {
		v.tick.Add(count - c)
	} else if c == 0 || count != c {
		v.tick.Add(1)
	}
	v.dwmCount = count
	if c != 0 && count == c {
		// The same refresh again: the compositor isn't composing (a
		// borderless full-screen window can bypass it), so its count
		// stands still. Not a refresh: last stays at the latest real one,
		// and the frames go by the clock from there (waitVblanks).
		return
	}
	v.last.Store(t.UnixNano())
	select {
	case v.signal() <- struct{}{}:
	default:
	}
}

// VsyncLock (HOPPER_VSYNC=0 turns it off) has Smart Cycle games run a
// frame every few of the monitor's refreshes rather than on a 60 Hz
// clock of their own: the most frames a second up to 75 that divide the
// refresh rate evenly (60 on a 60 Hz or 120 Hz monitor, 55 on 165 Hz, 72
// on 144 Hz), each covering exactly the time it is on the screen. Unity
// games run right at any frame rate, so every picture stays up for the
// same number of refreshes, with no 3-3-3-2 pattern and no drift.
var VsyncLock = true

// RefreshHz, when not 0, is the monitor's refresh rate as the player set
// it (Settings), used in place of the measured one to choose how many
// refreshes a frame lasts (a compositor can run at another monitor's rate).
var RefreshHz float64

// monitorHz is the refresh rate of the monitor the play window is on, as
// the system reports it (math.Float64bits; 0: not known). With Auto, it
// chooses how many refreshes a frame lasts as a rate set in Settings
// would, so a window on a 144 Hz monitor beside a 60 Hz one is right.
var monitorHz atomic.Uint64

// SetMonitorHz notes the play window's monitor's refresh rate (0: unknown).
func SetMonitorHz(hz float64) { monitorHz.Store(math.Float64bits(max(hz, 0))) }

// MonitorHz is the play window's monitor's refresh rate, or 0.
func MonitorHz() float64 { return math.Float64frombits(monitorHz.Load()) }

// refreshesBelievable says whether refreshes measured period p apart can
// be the play window's monitor's: within 2% of the rate the system gives
// for it (when it gives one). In full screen the compositor can stop
// composing, and the refreshes it then reports come at another rate; a
// console kept in step with them runs fast or slow and its sound, kept
// up by stretching, is distorted (voices, as reported on 17 Dec). Then
// the console keeps its own clock instead.
func refreshesBelievable(p time.Duration) bool {
	hz := MonitorHz()
	if hz <= 0 || p <= 0 {
		return true
	}
	got := float64(time.Second) / float64(p)
	return math.Abs(got-hz) <= 0.02*hz
}

// vsyncStep is how many refreshes a frame lasts and how long that is, or
// 0 when the monitor's refreshes aren't known (no compositor, the window
// hidden, a stall).
func (s *Session) vsyncStep() (int, time.Duration) {
	if !VsyncLock || os.Getenv("HOPPER_VSYNC") == "0" {
		return 0, 0
	}
	p := time.Duration(s.vb.period.Load()) // the refreshes as measured
	if p <= 0 || time.Since(time.Unix(0, s.vb.last.Load())) > 100*time.Millisecond || !refreshesBelievable(p) {
		return 0, 0
	}
	choose := p
	if RefreshHz > 0 {
		choose = time.Duration(float64(time.Second) / RefreshHz)
	} else if hz := MonitorHz(); hz > 0 {
		choose = time.Duration(float64(time.Second) / hz)
	}
	n := 1
	for time.Second/(choose*time.Duration(n)) > 75 {
		n++
	}
	return n, p * time.Duration(n)
}

// waitVblanks waits for the monitor's refresh number tick; false if the
// refreshes stopped coming (then the caller keeps time itself).
//
// The refresh is also taken as come when the clock says it is due (half a
// refresh after its time, counted from the latest refresh told): the
// count can come late or in bursts (the compositor composing only now and
// then, as with a borderless full-screen window), and frames run off such
// a count come in bursts too, the sound between them running dry.
func (s *Session) waitVblanks(tick uint64) bool {
	v := &s.vb
	for {
		cur := v.tick.Load()
		if cur >= tick {
			return true
		}
		wait := 100 * time.Millisecond
		if p, last := v.period.Load(), v.last.Load(); p > 0 && last != 0 {
			due := time.Unix(0, last+int64(tick-cur)*p+p/2)
			if wait = time.Until(due); wait <= 0 {
				return true
			}
		}
		select {
		case <-v.signal():
		case <-s.stop:
			return true
		case <-time.After(wait):
			if v.period.Load() <= 0 {
				return false
			}
		}
	}
}

func (s *Session) FrameTick(timeout time.Duration) bool {
	select {
	case <-s.frameCh:
		return true
	case <-time.After(timeout):
		return false
	}
}

// Button presses or releases one of the tablet's buttons.
func (s *Session) Button(b lf2000.Button, down bool) {
	if s.IsTelestory() {
		if n := map[lf2000.Button]string{lf2000.BtnLeft: "prev", lf2000.BtnRight: "next", lf2000.BtnUp: "red", lf2000.BtnDown: "green", lf2000.BtnHome: "menu"}[b]; n != "" {
			s.TelestoryButton(n, down)
		}
		return
	}
	if s.IsVSmileBaby() {
		if n := map[lf2000.Button]string{lf2000.BtnUp: "yellow", lf2000.BtnRight: "blue", lf2000.BtnDown: "green", lf2000.BtnLeft: "orange", lf2000.BtnHome: "exit"}[b]; n != "" {
			s.VSmileButton(n, down)
		}
		return
	}
	if s.IsVSmile() {
		if n := map[lf2000.Button]string{lf2000.BtnUp: "up", lf2000.BtnDown: "down", lf2000.BtnLeft: "left", lf2000.BtnRight: "right", lf2000.BtnHome: "quit"}[b]; n != "" {
			s.VSmileButton(n, down)
		}
		return
	}
	if s.IsPlugNPlay() {
		s.PlugNPlayButton(map[lf2000.Button]string{lf2000.BtnUp: "up", lf2000.BtnDown: "down", lf2000.BtnLeft: "left", lf2000.BtnRight: "right"}[b], down)
		return
	}
	if s.dj != nil {
		switch b {
		case lf2000.BtnVolUp, lf2000.BtnVolDown:
			if s.dj.explorer { // the Explorer has volume buttons, not a wheel
				s.DidjButton(map[lf2000.Button]string{lf2000.BtnVolUp: "VolumeUp", lf2000.BtnVolDown: "VolumeDown"}[b], down)
				return
			}
			if down {
				s.DidjVolume(map[lf2000.Button]int{lf2000.BtnVolUp: 1, lf2000.BtnVolDown: -1}[b])
			}
		default:
			s.DidjButton(map[lf2000.Button]string{lf2000.BtnUp: "Up", lf2000.BtnDown: "Down", lf2000.BtnLeft: "Left",
				lf2000.BtnRight: "Right", lf2000.BtnHome: "Home"}[b], down)
		}
		return
	}
	if s.IsIXL() {
		s.IXLButton(map[lf2000.Button]string{lf2000.BtnHome: "home", lf2000.BtnVolUp: "volup", lf2000.BtnVolDown: "voldown"}[b], down)
		return
	}
	if s.core != nil {
		s.mu.Lock()
		s.core.c.Button(b, down)
		s.mu.Unlock()
		return
	}
	if s.vf != nil {
		if n := map[lf2000.Button]string{lf2000.BtnUp: "up", lf2000.BtnDown: "down", lf2000.BtnLeft: "left", lf2000.BtnRight: "right", lf2000.BtnHome: "exit"}[b]; n != "" {
			s.VFlashButton(n, down)
		}
		return
	}
	if s.io != nil || s.lp != nil {
		return
	}
	if s.it != nil {
		s.InnoTabButton(map[lf2000.Button]string{lf2000.BtnHome: "home", lf2000.BtnVolUp: "volup", lf2000.BtnVolDown: "voldown"}[b], down)
		return
	}
	if s.small() {
		return
	}
	b = s.explorerDpad(b, down)
	s.mu.Lock()
	s.m.SetButton(b, down)
	s.mu.Unlock()
}

// Shake shakes the tablet for most of a second.
func (s *Session) Shake() {
	if s.small() {
		return
	}
	s.mu.Lock()
	s.m.Shake(800e6)
	s.mu.Unlock()
}

// CPUSpeed is the emulated processor's current speed as a fraction of the
// real tablet's (see FullMIPS).
func (s *Session) CPUSpeed() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.small() {
		return 1
	}
	return s.mips / FullMIPS
}

// FullMIPS is the instruction rate taken to match the real tablet's 550 MHz
// Cortex-A8 on typical code. The emulated processor never runs faster than
// this, and slows down, without losing real time, when this PC cannot keep up.
const (
	FullMIPS = 400
	minMIPS  = 60
)

// ConsoleCount is the number of completed console lines (for change detection).
func (s *Session) ConsoleCount() int {
	s.conMu.Lock()
	defer s.conMu.Unlock()
	return len(s.lines)*4096 + s.cur.Len()
}

// Touch presses or releases the screen at panel pixel x, y.
func (s *Session) Touch(x, y int, down bool) {
	if s.vr != nil {
		s.vreaderTouch(x, y, down)
		return
	}
	if s.io != nil {
		s.iosTouch(x, y, down)
		return
	}
	if s.core != nil {
		s.mu.Lock()
		s.core.c.Touch(x, y, down)
		s.mu.Unlock()
		return
	}
	if s.iq != nil {
		return
	}
	if s.vf != nil {
		return
	}
	if s.lp != nil {
		s.padTouch(x, y, down)
		return
	}
	if s.it != nil {
		s.innotabTouch(x, y, down)
		return
	}
	if s.mg != nil {
		s.mobigoTouch(x, y, down)
		return
	}
	if s.dj != nil { // the Leapster Explorer has a touch screen, the Didj none
		s.mu.Lock()
		if s.dj.explorer {
			s.dj.m.SetTouch(x, y, down)
		}
		s.mu.Unlock()
		return
	}
	if s.cs != nil {
		s.mu.Lock()
		s.cs.wantX, s.cs.wantY, s.cs.button = x, y, down
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	col := -1
	if s.stage == StageNone {
		col = s.noteUserTouch(x, y, down)
		s.m.SetTouch(x, y, down)
	}
	cb := s.opt.OnSignIn
	if col >= 0 {
		s.opt.SignInColumn = col
	}
	s.mu.Unlock()
	if col >= 0 && cb != nil {
		cb(col)
	}
}

// Type sends keystrokes to the system's serial console.
func (s *Session) Type(b []byte) {
	if s.small() {
		return
	}
	s.mu.Lock()
	s.m.ConsoleInput(b)
	s.mu.Unlock()
}

// Console returns the last n lines of serial output plus the line in progress.
func (s *Session) Console(n int) []string {
	s.conMu.Lock()
	defer s.conMu.Unlock()
	start := len(s.lines) - n + 1
	if start < 0 {
		start = 0
	}
	out := append([]string{}, s.lines[start:]...)
	return append(out, s.cur.String())
}

// audioIn receives sound from the emulated tablet (emulation thread).
func (s *Session) audioIn(pcm []byte) {
	if s.slow.Load() > 1 {
		return // slowed sound would only stutter
	}
	s.amu.Lock()
	s.abuf = append(s.abuf, pcm...)
	// Never hold more than half a second: if the player is not keeping up
	// (or nobody is listening), drop the oldest sound.
	const maxBytes = lf2000.AudioRate * 4 / 2
	if len(s.abuf) > maxBytes {
		n := (len(s.abuf) - maxBytes/2) &^ 3
		s.abuf = append(s.abuf[:0], s.abuf[n:]...)
	}
	s.amu.Unlock()
}

// AudioBuffered reports how many bytes of sound are waiting.
func (s *Session) AudioBuffered() int { s.amu.Lock(); defer s.amu.Unlock(); return len(s.abuf) }

// PullAudio moves up to len(dst) bytes of waiting sound into dst.
func (s *Session) PullAudio(dst []byte) int { return s.PullAudioStretched(dst, 1) }

// PullAudioStretched is PullAudio taking ratio times as much of the
// console's sound as it gives (by linear interpolation): a ratio a little
// over 1 when sound is piling up, a little under when it runs short, so a
// console whose frames keep step with the monitor (a hair off its own
// rate) or with a clock a hair off the sound card's never runs dry or
// drops sound. Within half a percent the change of pitch can't be heard.
func (s *Session) PullAudioStretched(dst []byte, ratio float64) int {
	s.amu.Lock()
	defer s.amu.Unlock()
	if ratio == 1 && s.aphase == 0 {
		n := copy(dst, s.abuf) &^ 3
		s.abuf = append(s.abuf[:0], s.abuf[n:]...)
		return n
	}
	in := len(s.abuf) / 4 // stereo frames waiting
	out := len(dst) / 4
	// output frame i reads input frames j and j+1 at pos = phase + i*ratio
	if maxOut := int((float64(in-1) - s.aphase) / ratio); maxOut < out {
		out = max(maxOut, 0)
	}
	if out == 0 {
		return 0
	}
	sample := func(frame, ch int) float64 {
		o := frame*4 + ch*2
		return float64(int16(uint16(s.abuf[o]) | uint16(s.abuf[o+1])<<8))
	}
	for i := 0; i < out; i++ {
		pos := s.aphase + float64(i)*ratio
		j := int(pos)
		f := pos - float64(j)
		for ch := 0; ch < 2; ch++ {
			v := int16(math.Round(sample(j, ch)*(1-f) + sample(j+1, ch)*f))
			dst[i*4+ch*2], dst[i*4+ch*2+1] = byte(v), byte(uint16(v)>>8)
		}
	}
	end := s.aphase + float64(out)*ratio
	used := int(end)
	s.aphase = end - float64(used)
	if used > in {
		used, s.aphase = in, 0
	}
	s.abuf = append(s.abuf[:0], s.abuf[used*4:]...)
	return out * 4
}

// AudioRate is the sample rate of PullAudio's 16-bit stereo data.
const AudioRate = lf2000.AudioRate

// InsertCart puts the cartridge file at path into the slot, replacing any
// cartridge already there. The tablet notices within about a second.
func (s *Session) InsertCart(path string) error {
	if s.cs != nil {
		return errors.New("turn the ClickStart off to change its cartridge")
	}
	if s.mg != nil {
		return errors.New("turn the MobiGo off to change its cartridge")
	}
	if s.IsIXL() {
		return errors.New("turn the iXL off to put a different disc's title on it")
	}
	if s.vr != nil {
		return s.vreaderInsert(path)
	}
	if s.io != nil {
		return errors.New("an iOS app is started from the library, not swapped in while one runs")
	}
	if s.core != nil {
		return errors.New("this console's cartridges are started from the library, not swapped in while one runs")
	}
	if s.vf != nil {
		return errors.New("a V.Flash disc is started from the library, not swapped in while one runs")
	}
	if s.lp != nil {
		return errors.New("a LeapPad book is started from the library, not swapped in while one runs")
	}
	if s.it != nil {
		return s.innotabInsert(path)
	}
	if s.dj != nil {
		return s.didjInsert(path)
	}
	img, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	chip, err := lf2000.NewCartNAND(img)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.cart, s.cartName = chip, filepath.Base(path)
	if s.stage == StageNone {
		s.m.InsertCart(chip)
	}
	// Inserted as the tablet is switched on: start the game by itself.
	if s.opt.LaunchCart && (s.stage != StageNone || s.m.NowNS < 10e9) {
		s.launchPending = true
	}
	s.mu.Unlock()
	return nil
}

// EjectCart empties the slot.
func (s *Session) EjectCart() {
	if s.vr != nil {
		s.vreaderInsert("")
		return
	}
	if s.io != nil || s.lp != nil || s.bn != nil || s.vf != nil || s.iq != nil || s.core != nil {
		return
	}
	if s.it != nil {
		s.innotabInsert("")
		return
	}
	if s.dj != nil {
		s.didjInsert("")
		return
	}
	if s.small() {
		return
	}
	s.mu.Lock()
	s.cart, s.cartName = nil, ""
	s.m.InsertCart(nil)
	s.mu.Unlock()
}

// CartName is the file name of the inserted cartridge, or "".
func (s *Session) CartName() string { s.mu.Lock(); defer s.mu.Unlock(); return s.cartName }

// adapt sets the emulated processor's speed from how fast this PC actually
// executed the last slice: as close to the real tablet as possible while
// leaving headroom, so tablet time keeps pace with real time and sound and
// picture stay even.
func (s *Session) adapt(insns uint64, host time.Duration, slice time.Duration) {
	if insns < 20000 || host < 200*time.Microsecond {
		return // mostly idle: nothing to learn from this slice
	}
	rate := float64(insns) / host.Seconds() / 1e6
	if s.hostMIPS == 0 {
		s.hostMIPS = rate
	}
	// Follow drops quickly and recoveries slowly.
	k := 0.02
	if rate < s.hostMIPS {
		k = 0.15
	}
	s.hostMIPS += (rate - s.hostMIPS) * k
	want := s.hostMIPS * 0.8
	if want > FullMIPS {
		want = FullMIPS
	}
	if want < minMIPS {
		want = minMIPS
	}
	if d := want/s.mips - 1; d > 0.03 || d < -0.03 {
		s.mips = want
		s.m.SetSpeed(int(want))
	}
}

// Button names one of the tablet's physical buttons.
type Button = lf2000.Button

const (
	BtnUp      = lf2000.BtnUp
	BtnDown    = lf2000.BtnDown
	BtnLeft    = lf2000.BtnLeft
	BtnRight   = lf2000.BtnRight
	BtnHome    = lf2000.BtnHome
	BtnVolUp   = lf2000.BtnVolUp
	BtnVolDown = lf2000.BtnVolDown
)

// Stats is a snapshot of counters for measuring smoothness.
type Stats struct {
	Virtual  time.Duration // tablet time since power-on
	Frames3D uint64        // finished 3D frames
	MIPS     float64       // emulated processor speed in force
	HostMIPS float64       // what this PC has been managing
}

func (s *Session) Stats() Stats {
	if s.cs != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return Stats{time.Duration(s.cs.m.Frames) * time.Second / 60, 0, 0, s.hostMIPS}
	}
	if s.mg != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return Stats{time.Duration(s.mg.frames) * time.Second / 60, 0, 0, s.hostMIPS}
	}
	if s.vr != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return Stats{s.vreaderUptime(), 0, 0, s.hostMIPS}
	}
	if s.io != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return Stats{s.iosUptime(), 0, 0, s.hostMIPS}
	}
	if s.core != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return Stats{s.coreUptime(), 0, 0, s.hostMIPS}
	}
	if s.vf != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return Stats{s.vflashUptime(), 0, 0, s.hostMIPS}
	}
	if s.lp != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return Stats{s.padUptime(), 0, 0, s.hostMIPS}
	}
	if s.it != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return Stats{s.innotabUptime(), 0, 0, s.hostMIPS}
	}
	if s.dj != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return Stats{s.didjUptime(), s.dj.m.GL.Frames, 0, s.hostMIPS}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return Stats{time.Duration(s.m.NowNS), s.m.GL.Frames, s.mips, s.hostMIPS}
}

// StateInfo describes a save state file.
type StateInfo struct {
	Version string          `json:"version"`
	Cart    string          `json:"cartridge"` // file name of the cartridge that was in the slot, or ""
	Saved   time.Time       `json:"saved"`
	Uptime  float64         `json:"tabletSeconds"`
	App     string          `json:"app,omitempty"`  // program the tablet was running
	Base    string          `json:"base,omitempty"` // LeapPad2: name of the storage base file the state is a difference from; Explorer: the packages' fingerprint
	I2C     *lf1000.I2CSnap `json:"i2c,omitempty"`  // the Leapster Explorer's I2C buses
	ThumbW  int             `json:"-"`
	ThumbH  int             `json:"-"`
	Thumb   []byte          `json:"-"` // RGBA
}

// SaveState captures the tablet as it is this instant and writes it to path
// in the background; done (if not nil) is called with the outcome. It
// reports false if the tablet is not in a state that can be saved (still
// being set up).
func (s *Session) SaveState(path, version string, done func(error)) bool {
	if s.cs != nil {
		return s.clickSave(path, version, done)
	}
	if s.mg != nil {
		return s.mobigoSave(path, version, done)
	}
	if s.vr != nil {
		return s.vreaderSave(path, version, done)
	}
	if s.io != nil {
		return false // not yet for iOS apps
	}
	if s.core != nil {
		return s.coreSave(path, version, done)
	}
	if s.vf != nil {
		return s.vflashSave(path, version, done)
	}
	if s.lp != nil {
		return s.padSave(path, version, done)
	}
	if s.it != nil {
		return s.innotabSave(path, version, done)
	}
	if s.dj != nil {
		return s.didjSave(path, version, done)
	}
	s.mu.Lock()
	if s.stage != StageNone || s.off {
		s.mu.Unlock()
		return false
	}
	st := s.m.CaptureState()
	info := StateInfo{Version: version, Cart: s.cartName, Saved: time.Now(), Uptime: float64(s.m.NowNS) / 1e9, App: s.appPath}
	s.mu.Unlock()
	st.Meta, _ = json.Marshal(info)
	go func() {
		err := func() error {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := writeLeapPadState(st, &info, path+".tmp"); err != nil {
				os.Remove(path + ".tmp")
				return err
			}
			if err := os.Rename(path+".tmp", path); err != nil {
				return err
			}
			tidyStateBases(filepath.Dir(path))
			return nil
		}()
		if done != nil {
			done(err)
		}
	}()
	return true
}

// LeapPad2 states and their storage base.
//
// The tablet's storage chip holds some 170 MB, nearly all of it the system
// software and built-in apps, which do not change from one state to the
// next. So the chip is written once, as a "base" file next to the states,
// and each state holds only the pages that differ from it. A state names its
// base; a base is deleted when no state names it any more.

// stateRebasePages is how far the storage may drift from the base (in pages
// of 2 KB) before a save starts a new base.
const stateRebasePages = 12000

var stateBaseMu sync.Mutex // one save at a time works on the base files

func writeLeapPadState(st *lf2000.State, info *StateInfo, tmp string) error {
	stateBaseMu.Lock()
	defer stateBaseMu.Unlock()
	dir := filepath.Dir(tmp)
	write := func(base string) (int, error) {
		info.Base = base
		st.Meta, _ = json.Marshal(info)
		b, err := os.Open(filepath.Join(dir, base))
		if err != nil {
			return 0, err
		}
		defer b.Close()
		f, err := os.Create(tmp)
		if err != nil {
			return 0, err
		}
		n, err := st.WriteDelta(f, bufio.NewReaderSize(b, 1<<20))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return n, err
	}
	newBase := func() (string, error) {
		name := fmt.Sprintf("base-%x.nand", time.Now().UnixNano())
		f, err := os.Create(filepath.Join(dir, name+".tmp"))
		if err != nil {
			return "", err
		}
		w := bufio.NewWriterSize(f, 1<<20)
		err = st.WriteFlash(w)
		if err == nil {
			err = w.Flush()
		}
		if err == nil {
			err = f.Sync()
		}
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(filepath.Join(dir, name+".tmp"))
			return "", err
		}
		return name, os.Rename(filepath.Join(dir, name+".tmp"), filepath.Join(dir, name))
	}
	if base := newestStateBase(dir); base != "" {
		if n, err := write(base); err == nil && n <= stateRebasePages {
			return nil
		}
		// The base is unreadable or the storage has moved far from it.
	}
	base, err := newBase()
	if err != nil {
		return err
	}
	_, err = write(base)
	return err
}

// newestStateBase is the name of the newest base file in dir, or "".
func newestStateBase(dir string) string {
	names, _ := filepath.Glob(filepath.Join(dir, "base-*.nand"))
	best, at := "", time.Time{}
	for _, n := range names {
		if fi, err := os.Stat(n); err == nil && (best == "" || fi.ModTime().After(at)) {
			best, at = filepath.Base(n), fi.ModTime()
		}
	}
	return best
}

// tidyStateBases deletes base files that no state in dir names. It leaves
// everything alone if any state cannot be read, and always keeps the newest.
func tidyStateBases(dir string) {
	stateBaseMu.Lock()
	defer stateBaseMu.Unlock()
	bases, _ := filepath.Glob(filepath.Join(dir, "base-*.nand"))
	if len(bases) < 2 {
		return
	}
	used := map[string]bool{newestStateBase(dir): true}
	states, _ := filepath.Glob(filepath.Join(dir, "*.state"))
	for _, p := range states {
		info, err := ReadStateInfo(p)
		if err != nil {
			return
		}
		used[info.Base] = true
	}
	for _, b := range bases {
		if !used[filepath.Base(b)] {
			os.Remove(b)
		}
	}
}

// ReadStateInfo reads a state file's description and picture (quick).
func ReadStateInfo(path string) (*StateInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, ok, err := readITStateHead(bufio.NewReader(f)); ok {
		return info, err // an InnoTab 2 state
	}
	f.Seek(0, 0)
	if info, ok, err := readZippityStateHead(bufio.NewReader(f)); ok {
		return info, err // a Zippity state
	}
	f.Seek(0, 0)
	if info, ok := readPadStateInfo(f); ok {
		return info, nil // an original LeapPad state
	}
	f.Seek(0, 0)
	if info, ok := readBeenaStateInfo(f); ok {
		return info, nil // a Beena state
	}
	f.Seek(0, 0)
	if info, ok := readPixterStateInfo(f); ok {
		return info, nil // a Pixter state
	}
	f.Seek(0, 0)
	if info, ok := readVFlashStateInfo(f); ok {
		return info, nil // a V.Flash state
	}
	f.Seek(0, 0)
	if info, ok := readIQuestStateInfo(f); ok {
		return info, nil // an iQuest state
	}
	f.Seek(0, 0)
	if info, ok := readN64StateInfo(f); ok {
		return info, nil // a Nintendo 64 state
	}
	f.Seek(0, 0)
	if info, ok := readNESStateInfo(f); ok {
		return info, nil // an NES state
	}
	f.Seek(0, 0)
	if info, ok := readFlashStateInfo(f); ok {
		return info, nil // a Flash state
	}
	f.Seek(0, 0)
	if info, ok := readSNESStateInfo(f); ok {
		return info, nil // a Super Nintendo state
	}
	f.Seek(0, 0)
	if info, ok := readGBCStateInfo(f); ok {
		return info, nil // a Game Boy Color state
	}
	f.Seek(0, 0)
	if info, ok := readGBAStateInfo(f); ok {
		return info, nil // a Game Boy Advance state
	}
	f.Seek(0, 0)
	if info, ok := readArcadeStateInfo(f); ok {
		return info, nil // an arcade state
	}
	f.Seek(0, 0)
	if info, ok := readPicoStateInfo(f); ok {
		return info, nil // a Sega Pico state
	}
	f.Seek(0, 0)
	if info, ok := readLeapsterStateInfo(f); ok {
		return info, nil // a Leapster state
	}
	f.Seek(0, 0)
	if dst, err := lf1000.ReadState(f, true); err == nil {
		info := &StateInfo{} // a Didj or Leapster Explorer state
		json.Unmarshal(dst.Meta, info)
		info.ThumbW, info.ThumbH, info.Thumb = dst.ThumbW, dst.ThumbH, dst.Thumb
		return info, nil
	}
	f.Seek(0, 0)
	st, err := lf2000.ReadState(f, true)
	if err != nil {
		// Not a LeapPad2 state: a ClickStart one?
		if _, e := f.Seek(0, 0); e != nil {
			return nil, err
		}
		cst, e := spg2xx.ReadState(f, true)
		if e != nil {
			// a MobiGo one?
			if _, e := f.Seek(0, 0); e != nil {
				return nil, err
			}
			mst, e := gpl16250.ReadState(f, true)
			if e != nil {
				// a V.Reader one?
				if _, e := f.Seek(0, 0); e != nil {
					return nil, err
				}
				vst, e := w55va91.ReadState(f, true)
				if e != nil {
					return nil, err
				}
				info := &StateInfo{}
				json.Unmarshal(vst.Meta, info)
				info.ThumbW, info.ThumbH, info.Thumb = vst.ThumbW, vst.ThumbH, vst.Thumb
				return info, nil
			}
			info := &StateInfo{}
			json.Unmarshal(mst.Meta, info)
			info.ThumbW, info.ThumbH, info.Thumb = mst.ThumbW, mst.ThumbH, mst.Thumb
			return info, nil
		}
		info := &StateInfo{}
		json.Unmarshal(cst.Meta, info)
		info.ThumbW, info.ThumbH, info.Thumb = cst.ThumbW, cst.ThumbH, cst.Thumb
		return info, nil
	}
	info := &StateInfo{}
	json.Unmarshal(st.Meta, info)
	info.ThumbW, info.ThumbH, info.Thumb = st.ThumbW, st.ThumbH, st.Thumb
	return info, nil
}

// LoadState puts the tablet back exactly as it was when the state at path
// was saved, including everything in its storage. cartDir is where the
// cartridge named in the state is looked for. It returns the cartridge file
// name now in the slot.
func (s *Session) LoadState(path, version, cartDir string) (cart string, err error) {
	if s.cs != nil {
		return s.clickLoad(path, version)
	}
	if s.mg != nil {
		return s.mobigoLoad(path)
	}
	if s.vr != nil {
		return s.vreaderLoad(path)
	}
	if s.io != nil {
		return "", errors.New("save states are not available for iOS apps yet")
	}
	if s.core != nil {
		return s.coreLoad(path)
	}
	if s.vf != nil {
		return s.vflashLoad(path)
	}
	if s.lp != nil {
		return s.padLoad(path)
	}
	if s.it != nil {
		return s.innotabLoad(path, cartDir)
	}
	if s.dj != nil {
		return s.didjLoad(path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	st, err := lf2000.ReadState(f, false)
	f.Close()
	if err != nil {
		return "", err
	}
	var info StateInfo
	json.Unmarshal(st.Meta, &info)
	if st.NeedsBase() {
		if info.Base == "" || info.Base != filepath.Base(info.Base) {
			return "", errors.New("the save state file is damaged")
		}
		b, err := os.Open(filepath.Join(filepath.Dir(path), info.Base))
		if err != nil {
			return "", fmt.Errorf("this state needs the file %q that was next to it in the States folder", info.Base)
		}
		base, err := lf2000.ReadFlashBase(b)
		b.Close()
		if err == nil {
			err = st.SetBase(base)
		}
		if err != nil {
			return "", fmt.Errorf("the file %q this state depends on cannot be used: %v", info.Base, err)
		}
	}
	// A state loads in any version whose machine layout is the same; the
	// machine checks that and says so if not.
	_ = version
	var chip *lf2000.NAND
	if info.Cart != "" {
		img, err := os.ReadFile(filepath.Join(cartDir, info.Cart))
		if err != nil {
			return "", fmt.Errorf("this state needs the cartridge file %q in the Cartridges folder", info.Cart)
		}
		if chip, err = lf2000.NewCartNAND(img); err != nil {
			return "", err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stage != StageNone || s.off {
		return "", errors.New("the tablet is not running")
	}
	s.m.Cart = chip
	if err := s.m.RestoreState(st); err != nil {
		// Nothing has been changed except the slot; put the cartridge back.
		s.m.InsertCart(s.cart)
		return "", err
	}
	s.cart, s.cartName = s.m.Cart, info.Cart
	s.taps, s.tapUp, s.launchPending, s.inSignIn = nil, 0, false, false
	s.exQueue, s.exCur = nil, nil
	s.appPath = info.App
	s.m.SetSpeed(int(s.mips))
	if s.hd < 1 {
		s.hd = 1
	}
	s.m.GL.SetScale(s.hd)
	s.tilt = [2]float64{}
	s.m.SetTilt(0, 0)
	s.amu.Lock()
	s.abuf = s.abuf[:0]
	s.amu.Unlock()
	s.frameDone()
	return info.Cart, nil
}

// SetHD sets the internal resolution multiplier for 3D drawing (1 = the
// tablet's own 480 x 272, up to 4).
func (s *Session) SetHD(n int) {
	if s.small() {
		return
	}
	if n < 1 {
		n = 1
	}
	if n > 4 {
		n = 4
	}
	s.mu.Lock()
	s.hd = n
	if s.stage == StageNone {
		s.m.GL.SetScale(n)
	}
	s.mu.Unlock()
}

// SetTilt leans the tablet: right and toward run from -1 to 1 (full lean
// about 35 degrees) and are relative to the screen's own landscape edges.
func (s *Session) SetTilt(right, toward float64) {
	const full = 0.574 // sin 35 degrees
	if s.it != nil {   // the InnoTab's sensor
		s.mu.Lock()
		s.it.m.SetTilt(right*full, toward*full)
		s.mu.Unlock()
		return
	}
	if s.gba != nil { // the cartridge's
		s.gba.mu.Lock()
		s.gba.tilt = [2]float64{right, toward}
		s.gba.mu.Unlock()
		return
	}
	if s.small() {
		return
	}
	s.mu.Lock()
	s.tiltWant = [2]float64{right * full, toward * full}
	s.mu.Unlock()
}

// NativeSize is the tablet screen's own resolution (the picture returned by
// Frame can be larger when HD rendering is on).
func (s *Session) NativeSize() (w, h int) {
	if s.IsIXL() {
		return 320, 240
	}
	if s.io != nil {
		s.fmu.Lock()
		defer s.fmu.Unlock()
		return s.nativeW, s.nativeH
	}
	if s.bn != nil {
		return 704, 480
	}
	if s.core != nil {
		s.fmu.Lock()
		defer s.fmu.Unlock()
		return s.core.w, s.core.h
	}
	if s.vf != nil {
		return vflash.ScreenW, vflash.ScreenH
	}
	if s.lp != nil {
		return padW, padH
	}
	if s.vr != nil || s.it != nil {
		return 480, 272
	}
	if s.small() {
		return 320, 240
	}
	s.fmu.Lock()
	defer s.fmu.Unlock()
	if s.nativeW == 0 {
		return 480, 272
	}
	return s.nativeW, s.nativeH
}

func copyFileSynced(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return writeSynced(dst, b)
}

// Recovered reports, once, whether the tablet's storage had to be taken
// from the backup copy because the newest one was damaged.
func (s *Session) Recovered() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.recovered
	s.recovered = false
	return r
}

// small reports a console that does not run the LeapPad2 core.
func (s *Session) small() bool {
	return s.cs != nil || s.mg != nil || s.vr != nil || s.dj != nil || s.it != nil || s.lp != nil || s.bn != nil || s.vf != nil || s.iq != nil || s.core != nil
}

// frameDone is called by the console loops, with the session locked, each
// time a frame is finished.
func (s *Session) frameDone() {
	s.vsyncs.Add(1)
	s.consolePicture()
	if s.stepLeft > 0 {
		if s.stepLeft--; s.stepLeft == 0 {
			s.setPaused(true)
		}
	}
}

func (s *Session) slowBy() time.Duration {
	if n := s.slow.Load(); n > 1 {
		return time.Duration(n)
	}
	return 1
}

// SetSlow runs the console at 1/n of real speed (n = 1, 2 or 4). Sound is
// off while it is slowed.
func (s *Session) SetSlow(n int) {
	if n != 2 && n != 4 {
		n = 1
	}
	s.slow.Store(int32(n))
	s.amu.Lock()
	s.abuf = s.abuf[:0]
	s.amu.Unlock()
}

// Slow is the current slow-motion divisor (1 when running normally).
func (s *Session) Slow() int { return int(max(s.slow.Load(), 1)) }

// StepFrame advances a paused console by one frame; a running one is paused.
func (s *Session) StepFrame() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.paused {
		s.setPaused(true)
		return
	}
	s.stepLeft = 1
	s.setPaused(false)
}

// picChange tells whether pix differs from the picture last seen (whose
// fingerprint is *last), and remembers this one. The windows redraw, and
// enlarge, only pictures that changed: a console's screen often stands
// still while the console runs on at 60 frames a second.
func picChange(pix []byte, last *uint64) bool {
	h := uint64(1469598103934665603)
	for i := 0; i+8 <= len(pix); i += 8 {
		h = (h ^ binary.LittleEndian.Uint64(pix[i:])) * 1099511628211
	}
	if h == *last {
		return false
	}
	*last = h
	return true
}

// pacing records, for the last second, the longest time the console's loop
// spent on one frame (with the session locked) and how late its sleeps
// woke up. Uneven frames are what make a picture judder and sound stutter
// even when the average speed is right.
type pacing struct {
	mu                   sync.Mutex
	worstBusy, worstLate time.Duration
	at                   time.Time
	lastBusy, lastLate   time.Duration // the previous second's
}

func (p *pacing) roll() {
	if time.Since(p.at) >= time.Second {
		p.lastBusy, p.lastLate, p.worstBusy, p.worstLate, p.at = p.worstBusy, p.worstLate, 0, 0, time.Now()
	}
}

func (p *pacing) busy(d time.Duration) {
	p.mu.Lock()
	p.roll()
	p.worstBusy = max(p.worstBusy, d)
	p.mu.Unlock()
}

func (p *pacing) late(d time.Duration) {
	p.mu.Lock()
	p.roll()
	p.worstLate = max(p.worstLate, d)
	p.mu.Unlock()
}

// Pacing is the longest frame and the latest wake-up of the last second.
func (s *Session) Pacing() (busy, late time.Duration) {
	s.pace.mu.Lock()
	defer s.pace.mu.Unlock()
	s.pace.roll()
	return s.pace.lastBusy, s.pace.lastLate
}

// sleepUntil sleeps until t and notes how late it woke.
func (s *Session) sleepUntil(t time.Time) {
	time.Sleep(time.Until(t))
	if l := time.Since(t); l > 0 {
		s.pace.late(l)
	}
}

// setPaused and setOff change the session's state (locked) and the copies
// the windows read.
func (s *Session) setPaused(p bool) { s.paused = p; s.quick.paused.Store(p) }
func (s *Session) setOff(o bool)    { s.off = o; s.quick.off.Store(o) }
func (s *Session) setSpeed(v float64) {
	s.speed = v
	s.quick.speed.Store(math.Float64bits(v))
}
