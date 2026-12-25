package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"leapemu/emu"
	"leapemu/firmware"
	"leapemu/systems/flash"
)

const Version = "0.39.0"

// AppName is what the emulator is called everywhere a person sees it.
const AppName = "Hopper"

// Colours: a pond at dusk. Deep blue-green water, lily-pad green for the
// things you press, a low sun for highlights. They are variables so that a
// theme can change them (ui/theme.go); these are the "Pond" values.
var (
	cPine   Color = 0x0A1C25 // side rail
	cPine2  Color = 0x163645 // selected rail item
	cLeaf   Color = 0x4FB85C
	cLeafDk Color = 0x3C9A49
	cPaper  Color = 0x0F2732 // page background
	cCard   Color = 0x173543
	cInk    Color = 0xEEF4F1
	cMuted  Color = 0x95B0B4
	cLine   Color = 0x2A4C5C
	cSun    Color = 0xF6C945
	cClay   Color = 0xF08A6B
	cShell  Color = 0x49B05A
	cShell2 Color = 0xE9F0E7
	cHover  Color = 0x21475A // hovered button, neutral pill
	cRule   Color = 0x23424F // row separators
	cWarnBg Color = 0x4A3F14
	cWarnFg Color = 0xF6D873
	cOkBg   Color = 0x1D4A2E
	cOkFg   Color = 0x8FE39B
	cPick   Color = 0x1E4A33 // cell waiting for input
	cToast  Color = 0x05131A
	cDeep   Color = 0x0B1E28 // art wells, picture surround
)

type Settings struct {
	Fill bool `json:"fillWindow"`
	// StartFullscreen opens the play window in full screen
	StartFullscreen bool `json:"startFullscreen"`
	Filter          int  `json:"filter"`
	Effect          int  `json:"effect"` // screen effect: off, LCD grid, scanlines
	Rotate          int  `json:"rotate"` // quarter turns clockwise for the tablet's menus
	// Games are drawn the other way up from the tablet's menus; this is the
	// turn used while one runs (see viewRot).
	GameRotate int `json:"rotateGames"`
	IXLRotate  int `json:"turnIXL"` // the iXL's picture, on top of the turns it makes by itself
	// the InnoTab 2's picture, as quarter turns from upright: it draws its
	// portrait menus sideways, so 0 here is a quarter turn clockwise
	InnoTabRotate int  `json:"rotateInnoTab"`
	OneRotate     bool `json:"sameRotationForGames"`
	Shell         bool `json:"deviceShell"`
	Turbo         bool `json:"fastForward"`
	NoRewind      bool `json:"rewindOff"`
	NoMic         bool `json:"micOff"`
	Theme         int  `json:"theme"`       // 0 Pond, 1 Midnight, 2 Plum
	TextSize      int  `json:"textSize"`    // 0 normal, 1 large, 2 largest
	NoResume      bool `json:"continueOff"` // do not save where a game was left when it is closed
	AutoStart     bool `json:"powerOnAtLaunch"`
	Mute          bool `json:"mute"`
	Volume        int  `json:"volume"` // every console's sound, in percent (0: 100)
	// each console's own volume on top, in percent, set from the play
	// window's bar (missing: 100)
	Volumes   map[string]int `json:"consoleVolumes"`
	HD        int            `json:"hdScale"` // internal 3D resolution multiplier, 1-4
	TiltFlipX bool           `json:"tiltFlipLeftRight"`
	TiltFlipY bool           `json:"tiltFlipUpDown"`
	Cart      string         `json:"cartridge"` // file name of the cartridge left in the slot
	// Starting a game from its card: sign in, close the "Connect now"
	// reminder and tap the cartridge icon automatically.
	NoAutoGame bool `json:"dontStartCartridgeGames"`
	KeepNag    bool `json:"keepConnectReminder"`
	// Beena games listed by their original (romanised Japanese) titles
	BeenaJapanese bool `json:"beenaJapaneseTitles"`
	// AllVersions lists every dump of a game (revisions, alternative
	// dumps); otherwise the V.Smile family shows one card per title.
	AllVersions bool `json:"showAllVersions"`
	GBGreen     bool `json:"gbGreen"` // the Game Boy's screen in its own green
	// Beena: English subtitles for spoken lines, kept on between games
	BeenaSubs bool `json:"beenaSubtitles"`
	// BeenaVoice reads the subtitles aloud in English in place of the
	// Japanese speech.
	BeenaVoice bool `json:"beenaEnglishVoice"`
	// BeenaSubsAll makes every Beena game's subtitles in the background
	BeenaSubsAll bool `json:"beenaSubtitlesAll"`
	// N64Rumble puts a Rumble Pak in the Nintendo 64's first controller
	// in place of its Controller Pak (memory card).
	N64Rumble  bool `json:"n64RumblePak"`
	SignInSlot int  `json:"signInProfile"` // 1-4: sign-in column last chosen; 0 = not yet
	// LeapPad without its base ROM: play the books' speech with Hopper's
	// stand-in codebook (0 off, 1 on)
	PadVoice int `json:"leappadVoice"`
	// Smart Cycle: pictures held back so a slow frame is made up before
	// it shows (0-2; emu.SmoothFrames)
	SmartSmooth int `json:"smartCycleSmoothFrames"`
	// RefreshRate is refreshRates' index: the monitor's refresh rate that
	// Smart Cycle games keep step with (0 measured, the last off)
	RefreshRate int `json:"refreshRate"`
	// RefreshPicked: the player has chosen RefreshRate. Until then it is
	// Off (the owner's choice, 17 Dec), whatever an older Hopper saved as
	// its default (0, Auto)
	RefreshPicked bool `json:"refreshPicked"`
	// NoGPUPresent draws the play window with GDI instead of the graphics card
	NoGPUPresent bool `json:"gpuPresentOff"`
	// NoFastMode runs the LeapPad2, Didj and Leapster Explorer one
	// instruction at a time instead of through the translator
	NoFastMode bool `json:"fastModeOff"`
	// GLThread fills the LeapPad2's, Didj's and Explorer's 3D graphics on a
	// second core
	GLThread bool `json:"drawOnSecondCore"`
	// Updates
	NoUpdateCheck   bool              `json:"noUpdateCheck"`
	LastUpdateCheck time.Time         `json:"lastUpdateCheck"`
	Keys            map[string]uint32 `json:"keys,omitempty"`       // action -> Windows virtual-key code (0 = none); absent = default
	Pad             map[string]int    `json:"controller,omitempty"` // action -> controller input (-1 = none); absent = default
}

type hit struct {
	x, y, w, h int
	fn         func()
}

// App is the whole interface: state, drawing and input handling.
type App struct {
	Dir    string // application folder (holds Firmware, Screenshots, settings)
	Scale  float64
	F      *FontSet
	Set    Settings
	Sess   *emu.Session
	page   int
	hits   []hit
	mx, my int
	note   string
	noteAt time.Time
	fwErr  string
	fwOK   bool
	fwVer  string
	// PickFile shows the platform's open-file dialog (filters: pairs of
	// description and pattern); PickFolder its folder dialog. "" = cancelled.
	PickFile   func(title string, filters []string) string
	PickFolder func(title string) string
	OpenURL    func(url string) // open a web page in the browser
	Quit       func()
	// Fullscreen is set by the platform layer; ToggleFullscreen asks it to switch.
	Fullscreen       bool
	ToggleFullscreen func()
	sc               scaler
	fsHintAt         time.Time
	fsSize           [2]int // the full-screen canvas the bars were last filled on
	// Platform hooks for the second window and the desktop.
	OpenPlay       func(title string) // open (or bring forward) the play window
	ClosePlay      func()
	ShowMain       func()            // bring the library window forward
	OpenFolder     func(path string) // show a folder in the file manager
	PlayOpen       bool              // the play window exists (set by the platform)
	phits          []hit             // click targets in the play window
	pmx, pmy       int
	sysTab         string // console tab shown in the library ("" = all)
	games          []*game
	eraseArmed     eraseArm          // an erase button clicked once (see erase.go)
	ctrlHeld       bool              // a Ctrl key is down (Ctrl+R restarts the game)
	keyHeldAs      map[uint32]string // console key each held PC key was pressed as (Shift+8 is *)
	gamesAt        time.Time
	gamesReady     bool                // a scan of the cartridge folders has been shown
	scan           gameScanner         // the background scan (library.go)
	libc           *libCache           // what is known of the cartridge files (libcache.go)
	unknownFiles   map[string][]string // per console: files in its folder that are not its games
	sel            string              // selected card
	selAt          time.Time
	libScroll      int
	libMax         int
	tabScroll      int    // how far the console tabs are scrolled sideways
	tabMax         int    // their furthest scroll
	tabArea        [4]int // where the tabs are drawn: x, y, w, h
	playTitle      string
	tiltKeys       [4]bool // up right down left, as seen on screen
	tiltStick      [2]float64
	tiltMod        bool
	tickGen        uint64
	padMu          sync.Mutex // guards everything the controller thread touches, and the binding maps
	padAt          time.Time
	padOn          bool
	padBits        uint32
	padStick       [4]bool
	padDirty       bool
	capKey, capPad string // action waiting for a new key / controller button
	queue          []string
	ptrX, ptrY     float64
	ptrDown        bool
	ptrSeen        time.Time
	saving         bool
	saveDone       *saveResult
	slots          [stateSlots]*slotInfo
	slotPage       int
	speedAt        time.Time
	shownGen       uint64        // the console picture last drawn in the play window
	shownN         int           // new pictures drawn since shownAt
	shownCost      time.Duration // and the time spent drawing them
	shownAt        time.Time
	shownFPS       int // new pictures shown per second, over the last second
	shownMS        int // milliseconds to draw one
	worstMS        int // the console's longest frame in the last second (a frame should take under 17 ms)
	slowSince      time.Time
	slowHinted     bool
	speedPct       int
	cpuPct         int
	navCards       []navCard // the Games page's cards, for the controller
	navKey         string    // the card the controller has highlighted
	navView        int
	cardRects      []cardRect // where the game tiles were drawn
	navBits        uint16
	navRepeat      time.Time
	shared         *ownSet // the every-game settings, put aside while a game with its own runs
	baseScale      float64 // the screen's own scale, before the text-size setting
	pgScroll       [16]int // how far each page is scrolled
	test           testState
	touchSent      bool // the last touch passed on was a press
	tiltLogged     [2]int
	ixlName        nameEdit
	tabStrip       *Canvas // the console tabs are drawn here, then the part in view copied
	tall           *Canvas // scrap canvas pages are drawn on before the part in view is shown
	tallNeed       int     // how tall it must be for the longest page seen
	fxCols         []int32 // the LCD effect's dot edges (reused)
	storeProblem   string  // the console's storage-save failure last reported
	crashShown     string  // the session's internal error, once on the Problems page
	sb             scrollBar
	recs           map[string]*gameRec                                   // per-game records (games.json)
	recGen         uint64                                                // changes when the records or what is running change
	playSince      time.Time                                             // play time is counted from here
	playBegan      time.Time                                             // when the running game was started
	bg             pending                                               // writes that must finish before Hopper exits
	scr            struct{ x, y, w, h, rot, sw, sh, cx, cy, cw, ch int } // where the tablet screen was last drawn; cw > 0: only the part cx, cy, cw, ch of the panel (native pixels) is shown
	exBuf          []byte                                                // the Explorer game's window cut out of the picture (full screen)
	// GPUScale (set by the window when the graphics card shows the play
	// window) lets a full-screen picture be enlarged by the card: drawing
	// leaves it out of the canvas and says in GPUPic what goes where
	GPUScale     bool
	GPUPic       GPUPicture
	gpuOK        bool // this drawing may hand the picture to the card
	clickFwOK    bool
	clickFwAt    time.Time
	work         job       // slow setup work running on another thread
	drops        dropQueue // dropped files waiting to be added
	workSeen     int
	upd          updater
	tools        toolFetch         // the Beena subtitle tools being fetched
	subsErrShown string            // the last subtitle error shown
	subsAll      *emu.BeenaSubsAll // making all Beena games' subtitles
	subsAllAt    time.Time
	vrShift      bool            // Shift is held (Shift+8 is the V.Reader's * key)
	bookChecks   []emu.BookCheck // the working LeapPad books, as found in the folder
	booksAt      time.Time
	bookArts     map[string]*bookArt
	autoChecked  bool
	// ProgramDir is the folder holding the program (updates are written
	// there); InstallUpdate swaps a downloaded program in and restarts.
	ProgramDir    string
	InstallUpdate func(newProgram string) error
	// Uninstall removes Hopper from this PC (and its data folder with
	// deleteData) and closes it; nil where Hopper cannot do that itself.
	Uninstall   func(deleteData bool) error
	runSys      string                // system the running session belongs to
	volShownAt  time.Time             // when the play window's volume last changed
	cover       coverCapture          // the running game's picture being chosen (covers.go)
	tiltPad     struct{ x, y, r int } // the tilt pad's place in the play window
	tiltPadV    [2]float64            // where its dot is pulled: right, down the screen
	tiltDrag    bool
	mgTilt      [4]bool // MobiGo tilt keys held: left right up down
	mgTiltSent  [4]bool
	libQuery    string // what is typed on the Games page: only matching games show
	probMu      sync.Mutex
	dumpMu      sync.Mutex
	dumps       map[string]dumpCheck // what each MobiGo cartridge file's check found, by path
	dumpBusy    bool                 // a check is running
	probAt      time.Time
	probList    []string
	tip         tip                  // the note that is open
	tipSeen     bool                 // its mark was drawn this frame
	tipSet      bool                 // a mark was clicked in this click
	mgFwOK      map[string]bool      // MobiGo firmware present, by system
	mgFwAt      map[string]time.Time // when that was last looked up
	exLight     bool                 // the Didj's Lightning libraries are there for the Explorer
	exLightAt   time.Time            // when that was last looked up
	runCart     string               // cartridge file it was started with
	clickArrows byte
	clickHeld   []byte // ClickStart keyboard keys held, oldest first
	touching    bool
}

var pages = []string{"Games", "Save states", "Controls", "Settings", "Set up", "Dump", "Console", "Status", "Test", "Problems"}

func NewApp(dir string, scale float64) *App {
	a := &App{Dir: dir, Scale: scale, F: Fonts(scale)}
	a.Set = Settings{Shell: true, Rotate: 3} // the tablet's interface is drawn for portrait use
	if b, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil {
		json.Unmarshal(b, &a.Set)
	}
	a.Set.Rotate &= 3
	if a.Set.Filter < 0 || a.Set.Filter > 3 {
		a.Set.Filter = 0
	}
	if a.Set.Effect < 0 || a.Set.Effect > EffectScanlines {
		a.Set.Effect = 0
	}
	if a.Set.HD < 1 || a.Set.HD > 4 {
		a.Set.HD = 1
	}
	a.Set.SmartSmooth = max(0, min(a.Set.SmartSmooth, 2))
	emu.SmoothFrames = strconv.Itoa(a.Set.SmartSmooth)
	emu.MMUTranslator = !a.Set.NoFastMode
	emu.SetGLThread(a.Set.GLThread)
	if !a.Set.RefreshPicked && a.Set.RefreshRate == 0 {
		a.Set.RefreshRate = refreshOff // the default
	}
	a.applyRefresh()
	a.baseScale = scale
	a.applyLook()
	for _, sys := range emu.Systems {
		dir := filepath.Join(a.Dir, "Cartridges", sys.CartFolder())
		os.MkdirAll(dir, 0o755)
		if note := filepath.Join(dir, "Put cartridge files here.txt"); sys.ID == "ixl" {
			for _, f := range emu.IXLMediaFolders {
				os.MkdirAll(filepath.Join(dir, f), 0o755)
			}
			os.WriteFile(note, []byte("Put iXL PC discs (.iso or .bin images) in this folder; they appear in "+AppName+"'s Games list, and starting one puts its title on the iXL.\r\n"+
				"Pictures (JPEG, PNG or GIF) in the Photos folder and MP3 songs in the Music folder are copied onto the iXL the next time it starts, for its photo album and music player.\r\n"), 0o644)
		} else if sys.Supported {
			os.WriteFile(note, []byte("Put "+sys.Name+" cartridge files in this folder; they appear in "+AppName+"'s Games list.\r\nBox art: put a picture with the same name next to a cartridge file (for example \"My Game.bin\" and \"My Game.png\").\r\n"), 0o644)
		}
	}
	a.checkFirmware()
	if _, err := emu.FindClickBIOS(filepath.Join(dir, "Firmware", "ClickStart")); !a.fwOK && err != nil {
		a.page = pgFirmware // nothing set up yet: start on Set up
	}
	return a
}

func (a *App) save() {
	set := a.Set
	if sh := a.shared; sh != nil {
		// a game's own settings are in force: the file keeps everyone else's
		set.Filter, set.Effect, set.Rotate, set.GameRotate, set.HD, set.Keys, set.Pad = sh.Filter, sh.Effect, sh.Rotate, sh.GameRotate, sh.HD, sh.Keys, sh.Pad
	}
	b, _ := json.MarshalIndent(set, "", "  ")
	// through a temporary file, so a crash never leaves settings half-written
	name := filepath.Join(a.Dir, "settings.json")
	if os.WriteFile(name+".tmp", b, 0o644) == nil {
		os.Rename(name+".tmp", name)
	}
}

func (a *App) fwDir() string   { return filepath.Join(a.Dir, "Firmware", "LeapPad2") }
func (a *App) cartDir() string { return filepath.Join(a.Dir, "Cartridges", "LeapPad2") }

func (a *App) checkFirmware() {
	_, e1 := os.Stat(filepath.Join(a.fwDir(), "kernel.uImage"))
	_, e2 := os.Stat(filepath.Join(a.fwDir(), "rootfs.tar.gz"))
	a.fwOK = e1 == nil && e2 == nil
}

// PullAudio hands the Windows layer the tablet's sound (32 kHz 16-bit stereo).
// It returns 0 when there is nothing to play or sound is off.
func (a *App) PullAudio(dst []byte) int { return a.PullAudioStretched(dst, 1) }

// PullAudioStretched is PullAudio taking ratio times as much of the
// console's sound as it gives (see emu.Session.PullAudioStretched): the
// sound loop's way of keeping its queue steady.
func (a *App) PullAudioStretched(dst []byte, ratio float64) int {
	s := a.Sess
	if n, ok := a.pullTone(dst); ok { // the Test page's beep takes the speakers
		if s != nil {
			s.PullAudio(make([]byte, n)) // keep the console's sound in step
		}
		if a.Set.Mute {
			return 0
		}
		return n
	}
	if s == nil {
		return 0
	}
	n := s.PullAudioStretched(dst, ratio)
	if a.Set.Mute || a.Set.Turbo || s.Paused() {
		return 0 // discard, so stale sound does not play later
	}
	applyGain(dst[:n], a.gain())
	return n
}

// AudioBuffered reports how much sound is waiting, in bytes.
func (a *App) AudioBuffered() int {
	if n := a.toneLeft(); n > 0 {
		return n
	}
	if s := a.Sess; s != nil {
		return s.AudioBuffered()
	}
	return 0
}

func (a *App) toast(s string) { a.note, a.noteAt = s, time.Now() }

func (a *App) PowerOn() {
	if a.Sess != nil {
		return
	}
	fw, err := firmware.LoadDir(a.fwDir())
	if err != nil {
		a.fwErr = err.Error()
		a.page = pgFirmware
		if a.ShowMain != nil {
			a.ShowMain()
		}
		return
	}
	s, err := emu.Start(fw, emu.Options{
		StoragePath:     filepath.Join(a.Dir, "Storage", "LeapPad2", "internal-storage.nand"),
		LaunchCart:      !a.Set.NoAutoGame,
		SignInColumn:    a.Set.SignInSlot - 1,
		CloseConnectNag: !a.Set.KeepNag,
		OnSignIn: func(col int) {
			if a.Set.SignInSlot != col+1 {
				a.Set.SignInSlot = col + 1
				a.save()
			}
		},
	})
	if err != nil {
		a.fwErr = "The firmware could not be started: " + err.Error()
		a.page = pgFirmware
		return
	}
	s.SetTurbo(a.Set.Turbo)
	s.SetRewindEnabled(!a.Set.NoRewind)
	a.connectCamera(s)
	s.SetHD(a.Set.HD)
	a.Sess = s
	if s.Recovered() {
		a.toast("The tablet's storage was damaged; its previous copy was used")
	}
	a.fwErr = ""
	if a.Set.Cart != "" {
		if err := s.InsertCart(filepath.Join(a.cartDir(), a.Set.Cart)); err != nil {
			a.Set.Cart = ""
			a.save()
		}
	}
}

func (a *App) PowerOff() {
	a.endSession()
	if a.PlayOpen && a.ClosePlay != nil {
		a.ClosePlay()
	}
	a.bg.wait() // the "continue" state is on disk before Hopper may exit
}

// PlayClosed is called by the platform when the person closes the play
// window: the tablet is switched off and its storage saved.
func (a *App) PlayClosed() {
	a.PlayOpen = false
	a.endSession()
}

// PlayOpened is called by the platform when it has made a new play window
// (not when it brings an open one forward): it goes to full screen if the
// player wants games to start there.
func (a *App) PlayOpened() {
	a.PlayOpen = true
	if !a.Set.StartFullscreen || a.Fullscreen {
		return
	}
	a.toggleFS()
	if a.Fullscreen && a.noteLive() {
		// the console's keys are in the toast: the hint stays as long, and
		// DrawPlay shows both
		if end := a.noteAt.Add(a.noteTime() - 3*time.Second); end.After(a.fsHintAt) {
			a.fsHintAt = end
		}
	}
}

// Launch turns a system on in the play window, with the named cartridge
// file in its slot ("" for none).
func (a *App) Launch(sysID, cart, title string) {
	sys, ok := emu.SystemByID(sysID)
	if !ok || !sys.Supported {
		a.toast(sys.Name + " cannot be played yet")
		return
	}
	if a.Sess != nil && a.runSys == sysID && a.runCart == cart {
		if a.OpenPlay != nil {
			a.OpenPlay(a.playTitle) // already running: just show it
		}
		return
	}
	if a.Sess != nil && (sysID == "vreader" && a.Sess.IsVReader() || sysID == "innotab2" && a.Sess.IsInnoTab()) && a.runSys == sysID {
		// a running V.Reader or InnoTab takes the new cartridge without restarting
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		if err := a.Sess.InsertCart(path); err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			return
		}
		a.notePlay() // the book that was in
		a.runCart, a.playTitle = cart, title
		a.playSince, a.playBegan = time.Now(), time.Now()
		a.recFor(sysID, cart).Last = time.Now()
		a.saveRecs()
		if a.OpenPlay != nil {
			a.OpenPlay(title)
		}
		return
	}
	a.endSessionFor(sysID)
	a.dropOtherResumes(sysID, cart)
	a.clickHeld, a.clickArrows = nil, 0
	a.mgTilt, a.mgTiltSent, a.tiltPadV, a.tiltDrag = [4]bool{}, [4]bool{}, [2]float64{}, false
	switch sysID {
	case "clickstart":
		dir := filepath.Join(a.Dir, "Firmware", sys.Folder)
		bios, err := emu.FindClickBIOS(dir)
		if err == nil {
			path := ""
			if cart != "" {
				path = filepath.Join(a.cartDirOf(sys), cart)
			}
			var s *emu.Session
			if s, err = emu.StartClick(bios, path, filepath.Join(a.Dir, "Storage", sys.Folder, "profiles.bin")); err == nil {
				s.SetTurbo(a.Set.Turbo)
				s.SetRewindEnabled(!a.Set.NoRewind)
				a.Sess = s
			}
		}
		if err != nil {
			a.fail("starting the ClickStart", "ClickStart: "+err.Error())
			return
		}
	case "vsmile", "vsmilemotion", "vsmilebaby":
		find, model := emu.FindVSmileBIOS, map[string]int{"vsmile": emu.VSmile, "vsmilemotion": emu.VSmileMotion, "vsmilebaby": emu.VSmileBaby}[sysID]
		if sysID == "vsmilebaby" {
			find = emu.FindVSmileBabyBIOS
		}
		bios, err := find(filepath.Join(a.Dir, "Firmware", sys.Folder))
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			a.page = pgFirmware
			return
		}
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		s, err := emu.StartVSmile(bios, path, model)
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		s.SetRewindEnabled(!a.Set.NoRewind)
		a.Sess = s
		if model == emu.VSmileBaby {
			a.toast("V.Smile Baby: Z X C V B are yellow, blue, orange, green, red; N is the cloud, Space the ball, Esc Exit; 1 2 3 the mode switch")
		} else {
			a.toast(sys.Name + ": arrows are the joystick, Enter is OK, Z X C V are red, yellow, green, blue, H is Help, Esc is Quit, A is ABC. On a controller: A OK, B Quit, X Y and the bumpers red, yellow, green, blue, left trigger Help, Start ABC")
		}
	case "telestory":
		if cart == "" {
			a.toast("Choose a book: each Telestory book holds its own software")
			return
		}
		s, err := emu.StartTelestory(filepath.Join(a.cartDirOf(sys), cart))
		if err != nil {
			a.fail("starting the book", "Telestory: "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		s.SetRewindEnabled(!a.Set.NoRewind)
		a.Sess = s
		a.toast("Telestory: on the headphones screen press red (Z, or A on a controller) for TV pictures; green (No TV) only reads aloud, with a blank screen (Ctrl+R or Restart to choose again). Left/Right turn the page, Z X C V are red, blue, yellow, green, R Read To Me, Enter Menu")
	case "plugnplay":
		if cart == "" {
			a.toast("Choose a game: each Plug & Play game is its own console")
			return
		}
		s, err := emu.StartPlugNPlay(filepath.Join(a.cartDirOf(sys), cart),
			filepath.Join(a.Dir, "Storage", sys.Folder, strings.TrimSuffix(cart, filepath.Ext(cart))+".eeprom"),
			filepath.Join(a.Dir, "Firmware", sys.Folder))
		if err != nil {
			a.fail("starting the game", "Plug & Play: "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		s.SetRewindEnabled(!a.Set.NoRewind)
		a.Sess = s
		a.toast("Plug & Play: the arrows are the joystick, Z is A, X is B, C is C, Enter is Menu (pause)")
	case "smartv":
		if cart == "" {
			a.toast("Choose a cartridge: each SmarTV Adventures cartridge holds its own software")
			return
		}
		s, err := emu.StartSmarTV(filepath.Join(a.cartDirOf(sys), cart))
		if err != nil {
			a.fail("starting the game", "SmarTV Adventures: "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		s.SetRewindEnabled(!a.Set.NoRewind)
		a.Sess = s
		a.toast("SmarTV Adventures: the arrows move, Space or Z is OK, Enter or Esc pauses, X C D the other buttons")
	case "mobigo2", "mobigo":
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		s, err := emu.StartMobiGo(sysID == "mobigo2", filepath.Join(a.Dir, "Firmware", sys.Folder), path,
			filepath.Join(a.Dir, "Storage", sys.Folder))
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			a.page = pgFirmware
			return
		}
		s.SetTurbo(a.Set.Turbo)
		s.SetRewindEnabled(!a.Set.NoRewind)
		a.Sess = s
		if path != "" {
			if why := emu.FileDumpProblem(path); why != "" {
				defer a.toast(why) // after the launch's own messages
			}
		}
	case "didj":
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		s, err := emu.StartDidj(filepath.Join(a.Dir, "Firmware", sys.Folder), filepath.Join(a.Dir, "Storage", sys.Folder), path)
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			a.page = pgFirmware
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
	case "smartcycle":
		if cart == "" {
			a.toast("Choose a game from the Smart Cycle list (put .xapk files, or .apk files with their .obb, in Cartridges\\SmartCycle)")
			return
		}
		s, err := emu.StartSmartCycle(filepath.Join(a.cartDirOf(sys), cart), filepath.Join(a.Dir, "Storage", sys.Folder))
		if err != nil {
			a.fail("starting the game", "Smart Cycle: "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("Smart Cycle: Up pedals (Shift harder, Down backwards), Left and Right steer, Z and X are the handlebar buttons (Z moves the menus on), W A S D the joystick, Enter its button, Backspace Back. On a controller: the right trigger pedals, the stick steers, the direction pad is the joystick, the bumpers are the handlebar buttons.")
	case "leapfrogapps":
		if cart == "" {
			a.toast("Choose a game or e-book from the list (put LeapFrog .apk files in Cartridges\\LeapFrogApps)")
			return
		}
		s, err := emu.StartLeapFrogApp(filepath.Join(a.cartDirOf(sys), cart), filepath.Join(a.Dir, "Storage", sys.Folder))
		if err != nil {
			a.fail("starting the app", "LeapFrog app: "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("LeapFrog app: the mouse is your finger. Arrows are the joystick, Z and X the A and B buttons, H Hint, P Pause, Backspace Back.")
	case "innotabapps":
		if cart == "" {
			a.toast("Choose a game or e-book from the list (put InnoTab .apk files in Cartridges\\InnoTabApps)")
			return
		}
		s, err := emu.StartLeapFrogApp(filepath.Join(a.cartDirOf(sys), cart), filepath.Join(a.Dir, "Storage", sys.Folder))
		if err != nil {
			a.fail("starting the app", "InnoTab app: "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("InnoTab app: the mouse is your finger. Arrows are the direction pad, Z the OK button, Backspace Back.")
	case "ios":
		if cart == "" {
			a.toast("Choose an app from the iOS list (put .ipa files in Cartridges\\iOS)")
			return
		}
		s, err := emu.StartIOS(filepath.Join(a.cartDirOf(sys), cart), filepath.Join(a.Dir, "Storage", sys.Folder))
		if err != nil {
			a.fail("starting the app", "iOS: "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
	case "leappad1", "ltleappad":
		if cart == "" {
			a.toast("Choose a book from the " + sys.Name + " list (put cartridge .bin files in Cartridges\\" + sys.Folder + ")")
			return
		}
		cp := filepath.Join(a.cartDirOf(sys), cart)
		s, err := emu.StartLeapPad(cp, filepath.Join(a.Dir, "Storage", sys.Folder), filepath.Join(a.Dir, "Firmware", sys.Folder))
		if err != nil {
			a.fail("starting the book", sys.Name+": "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		s.PadVoiceGuess(a.Set.PadVoice)
		a.Sess = s
		if _, _, n, dir := s.PageInfo(); n == 0 {
			a.toast("No page pictures yet: put them in " + dir)
		} else if !s.PadRealVoice() {
			a.toast("For the book's real voice, put your LeapPad base unit ROM dump in Firmware\\LeapPad. Turn pages with Page or the arrow keys, then touch GO")
		} else {
			a.toast("Turn pages with the Page buttons or the arrow keys, then touch GO")
		}
	case "explorer":
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		s, err := emu.StartExplorer(filepath.Join(a.Dir, "Firmware", sys.Folder), filepath.Join(a.Dir, "Storage", sys.Folder), path)
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			a.page = pgFirmware
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
	case "ixl":
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		s, err := emu.StartIXL(filepath.Join(a.Dir, "Firmware", sys.Folder), filepath.Join(a.Dir, "Storage", sys.Folder), path, a.cartDirOf(sys))
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			if cart == "" {
				a.page = pgFirmware
			}
			return
		}
		s.SetTurbo(a.Set.Turbo)
		s.SetRewindEnabled(!a.Set.NoRewind)
		a.Sess = s
	case "innotab2":
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		s, err := emu.StartInnoTab(filepath.Join(a.Dir, "Firmware", sys.Folder), filepath.Join(a.Dir, "Storage", sys.Folder), path)
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			a.page = pgFirmware
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.connectCamera(s)
		a.Sess = s
	case "beena":
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		s, err := emu.StartBeena(filepath.Join(a.Dir, "Firmware", sys.Folder), path)
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			a.page = pgFirmware
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		if a.Set.BeenaSubs { // subtitles stay on (and carry on being made)
			emu.WhisperDir = a.whisperDir()
			s.BeenaSubtitles(true)
		}
		if a.Set.BeenaVoice {
			s.BeenaVoice(true)
		}
		a.toast("Beena: the mouse is the pen (B: on the book's page instead of the TV), keys 1-6 open the book at that page (0 closes it), arrows and Space are the left pad")
	case "vflash":
		if cart == "" {
			a.toast("Choose a disc: each V.Flash game is on its own disc")
			return
		}
		path := filepath.Join(a.cartDirOf(sys), cart)
		if strings.EqualFold(filepath.Ext(cart), ".7z") {
			a.unpackVFlash(path)
			return
		}
		s, err := emu.StartVFlash(filepath.Join(a.Dir, "Firmware", sys.Folder), path)
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			a.page = pgFirmware
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("V.Flash: the disc takes about half a minute to load. Arrows are the joystick, Enter is Enter, Z X C V the coloured buttons, Esc Exit. Music and speech that the console's DSP decodes are still silent.")
	case "pixtermulti":
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		s, err := emu.StartPixterMulti(filepath.Join(a.Dir, "Firmware", sys.Folder), filepath.Join(a.Dir, "Storage", sys.Folder), path)
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			a.page = pgFirmware
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("Pixter Multimedia: the mouse is the stylus, the arrows are the pad, Space is A and Backspace is B")
	case "pixterclassic":
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		s, err := emu.StartPixterClassic(filepath.Join(a.Dir, "Firmware", sys.Folder), filepath.Join(a.Dir, "Storage", sys.Folder), path)
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			a.page = pgFirmware
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("Pixter: the mouse is the stylus; the dark strip under the screen is the row of printed buttons. The first time, touch the two crosshairs to calibrate")
	case "pixter":
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		s, err := emu.StartPixter(filepath.Join(a.Dir, "Firmware", sys.Folder), filepath.Join(a.Dir, "Storage", sys.Folder), path)
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			a.page = pgFirmware
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("Pixter: the mouse is the stylus; the dark strip under the screen is the row of printed buttons")
	case "pico":
		s, err := emu.StartPico(filepath.Join(a.cartDirOf(sys), cart))
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("Sega Pico: the mouse is the pen (hold Shift for the book's page), Page Up/Down turn pages, arrows and X the buttons")
	case "leapster":
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		s, err := emu.StartLeapster(filepath.Join(a.Dir, "Firmware", sys.Folder), filepath.Join(a.Dir, "Storage", sys.Folder), path)
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			a.page = pgFirmware
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("Leapster: arrows the d-pad, X or Enter A, Z B, H Hint, Esc Home, P Pause; the mouse is the stylus")
	case "arcade":
		s, err := emu.StartArcade(filepath.Join(a.Dir, "Storage", sys.Folder), filepath.Join(a.cartDirOf(sys), cart))
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("Arcade: 5 or Backspace a coin, 1 or Enter Start, arrows the joystick, Z X C A S D the buttons")
	case "nes":
		s, err := emu.StartNES(filepath.Join(a.Dir, "Storage", sys.Folder), filepath.Join(a.cartDirOf(sys), cart))
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("NES: arrows the d-pad, X A, Z B, Enter Start, Shift Select; a controller plays as an NES pad")
	case "flash":
		s, err := emu.StartFlash(filepath.Join(a.Dir, "Storage", sys.Folder), filepath.Join(a.cartDirOf(sys), cart), float64(a.Set.HD))
		if err != nil {
			a.fail("starting the game", sys.Name+": "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("Flash: the mouse and the keyboard are the game's own; Ctrl+R starts it again")
	case "snes":
		s, err := emu.StartSNES(filepath.Join(a.Dir, "Storage", sys.Folder), filepath.Join(a.cartDirOf(sys), cart))
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("Super Nintendo: arrows the d-pad, X A, Z B, S X, A Y, Q L, W R, Enter Start, Shift Select; a controller plays as a Super Nintendo pad")
	case "gb":
		s, err := emu.StartGB(filepath.Join(a.Dir, "Storage", sys.Folder), filepath.Join(a.cartDirOf(sys), cart))
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		s.GBGreen(a.Set.GBGreen)
		a.connectCamera(s)
		a.Sess = s
		a.toast("Game Boy: arrows the d-pad, X A, Z B, Enter Start, Shift Select; a controller plays as well")
	case "gba":
		s, err := emu.StartGBA(filepath.Join(a.Dir, "Storage", sys.Folder), filepath.Join(a.cartDirOf(sys), cart))
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("Game Boy Advance: arrows the d-pad, X A, Z B, Q L, W R, Enter Start, Shift Select; a controller plays as well")
	case "gbc":
		s, err := emu.StartGBC(filepath.Join(a.Dir, "Storage", sys.Folder), filepath.Join(a.cartDirOf(sys), cart))
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("Game Boy Color: arrows the d-pad, X A, Z B, Enter Start, Shift Select; a controller plays as well")
	case "n64":
		s, err := emu.StartN64(filepath.Join(a.Dir, "Storage", sys.Folder), filepath.Join(a.cartDirOf(sys), cart))
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			return
		}
		s.SetTurbo(a.Set.Turbo)
		s.N64RumblePak(true, a.Set.N64Rumble)
		a.Sess = s
		a.toast("Nintendo 64: arrows are the stick, X A, C B, Z Z, Enter Start, Q L, E R, I J K L the C buttons; a controller plays as an N64 pad")
	case "iquest":
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		s, err := emu.StartIQuest(filepath.Join(a.Dir, "Firmware", sys.Folder), filepath.Join(a.Dir, "Storage", sys.Folder), path)
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			a.page = pgFirmware
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("iQuest: the PC keyboard is its keyboard; Backspace is Del and Esc is Menu. When it switches itself off, any key turns it on again")
	case "zippity":
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		s, err := emu.StartZippity(filepath.Join(a.Dir, "Firmware", sys.Folder), filepath.Join(a.Dir, "Storage", sys.Folder), path)
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			a.page = pgFirmware
			return
		}
		s.SetTurbo(a.Set.Turbo)
		a.Sess = s
		a.toast("Zippity: early work. The arrow keys and Home are the remote's buttons; a cartridge takes about 45 seconds to start")
	case "vreader":
		path := ""
		if cart != "" {
			path = filepath.Join(a.cartDirOf(sys), cart)
		}
		s, err := emu.StartVReader(filepath.Join(a.Dir, "Firmware", sys.Folder), filepath.Join(a.Dir, "Storage", sys.Folder), path)
		if err != nil {
			a.fail("starting the "+sys.Name, sys.Name+": "+err.Error())
			a.page = pgFirmware
			return
		}
		s.SetTurbo(a.Set.Turbo)
		s.SetRewindEnabled(!a.Set.NoRewind)
		a.Sess = s
	default:
		a.Set.Cart = cart
		a.save()
		a.PowerOn()
		if a.Sess == nil {
			return // PowerOn has switched to the Firmware page with the reason
		}
	}
	a.runSys, a.runCart = sysID, cart
	a.playTitle = title
	a.playSince, a.playBegan = time.Now(), time.Now()
	a.recFor(sysID, cart).Last = time.Now()
	a.saveRecs()
	a.ownBegin()
	a.slowHinted, a.slowSince = false, time.Time{}
	if a.OpenPlay != nil {
		a.OpenPlay(title)
	}
}

func (a *App) Screenshot() {
	if a.Sess == nil {
		a.toast("Power on first to take a screenshot")
		return
	}
	png, console := a.screenshotPNG()
	dir := filepath.Join(a.Dir, "Screenshots")
	os.MkdirAll(dir, 0o755)
	name := console + time.Now().Format(" 2006-01-02 15.04.05") + ".png"
	if err := os.WriteFile(filepath.Join(dir, name), png, 0o644); err != nil {
		a.fail("saving a screenshot", "Screenshot could not be saved: "+err.Error())
		return
	}
	a.toast("Screenshot saved to Screenshots\\" + name)
}

// screenshotPNG is the running game's picture as a PNG, the way it is
// shown (rotated, and enlarged when Enhanced is on), and the console's name.
func (a *App) screenshotPNG() ([]byte, string) {
	pix, w, h, _, gen := a.Sess.Frame()
	// saved the way it is shown: rotated, and enlarged when Enhanced is on
	var one scaler
	rw, rh := w, h
	if a.viewRot()&1 != 0 {
		rw, rh = h, w
	}
	k := 1
	if a.Set.Filter == FilterEnhanced {
		k = 8
	}
	img := one.render(pix, w, h, gen, a.viewRot(), a.Set.Filter, rw*k, rh*k)
	c := NewCanvas(rw*k, rh*k)
	c.blit32(img, rw*k, rh*k, 0, 0)
	console := "LeapPad2"
	if sys, ok := emu.SystemByID(a.runSys); ok && a.Sess.Upright() {
		console = sys.Name
	}
	return c.PNG(), console
}

// ---- input ----

// sendTouch converts a window position to a panel pixel, undoing scaling and rotation.
func (a *App) sendTouch(x, y int, down bool) {
	if a.Sess == nil || a.scr.w == 0 {
		return
	}
	rw, rh := a.scr.sw, a.scr.sh
	if a.scr.rot&1 != 0 {
		rw, rh = rh, rw
	}
	rx := (x - a.scr.x) * rw / a.scr.w
	ry := (y - a.scr.y) * rh / a.scr.h
	if rx < 0 {
		rx = 0
	} else if rx >= rw {
		rx = rw - 1
	}
	if ry < 0 {
		ry = 0
	} else if ry >= rh {
		ry = rh - 1
	}
	var px, py int
	switch a.scr.rot {
	case 0:
		px, py = rx, ry
	case 1:
		px, py = ry, a.scr.sh-1-rx
	case 2:
		px, py = a.scr.sw-1-rx, a.scr.sh-1-ry
	default:
		px, py = a.scr.sw-1-ry, rx
	}
	// The picture can be an HD frame; the touch panel is always native size.
	nw, nh := a.Sess.NativeSize()
	tx, ty := px*nw/a.scr.sw, py*nh/a.scr.sh
	if a.scr.cw > 0 { // only part of the panel is shown
		tx, ty = a.scr.cx+px*a.scr.cw/a.scr.sw, a.scr.cy+py*a.scr.ch/a.scr.sh
	}
	if down != a.touchSent {
		a.touchSent = down
		if down {
			a.testSent("Touch at %d, %d (of %d x %d)", tx, ty, nw, nh)
		} else {
			a.testSent("Touch released at %d, %d", tx, ty)
		}
	}
	a.Sess.Touch(tx, ty, down)
}

// ScreenRect reports where the tablet screen was last drawn (for tests).
func (a *App) ScreenRect() (x, y, w, h int) { return a.scr.x, a.scr.y, a.scr.w, a.scr.h }

// MouseDown starts a touch if the pointer is on the tablet's screen; otherwise it is a click.
// Mouse in the library window.
func (a *App) MouseDown(x, y int) {
	if a.testMouse(x, y, true, false) {
		a.mx, a.my = x, y
		return
	}
	if a.scrollDown(x, y) {
		a.mx, a.my = x, y
		return
	}
	a.Click(x, y)
}

func (a *App) MouseUp(x, y int) {
	a.sb.drag = false
	a.testMouse(x, y, false, false)
}

func (a *App) MouseMove(x, y int) {
	a.mx, a.my = x, y
	a.testMouse(x, y, false, true)
	a.scrollMove(y)
}

// Wheel scrolls the games list; delta is positive when rolled away.
func (a *App) Wheel(delta int) {
	if t := a.tabArea; a.page == pgLibrary && a.mx >= t[0] && a.mx < t[0]+t[2] && a.my >= t[1] && a.my < t[1]+t[3] {
		// over the console tabs: they scroll sideways
		a.tabScroll = max(0, min(a.tabMax, a.tabScroll-delta*a.px(90)/120))
		return
	}
	if a.page != pgLibrary {
		// the other pages: drawScrolled keeps the position within the page
		a.pgScroll[a.page] = max(0, a.pgScroll[a.page]-delta*a.px(90)/120)
		return
	}
	a.libScroll -= delta * a.px(90) / 120
	if a.libScroll > a.libMax {
		a.libScroll = a.libMax
	}
	if a.libScroll < 0 {
		a.libScroll = 0
	}
}

// Mouse in the play window: on the picture it is a finger on the screen.
func (a *App) PlayMouseDown(x, y int) {
	a.pmx, a.pmy = x, y
	if r := a.tiltPad.r; r > 0 && a.canTilt() && !a.Fullscreen && (x-a.tiltPad.x)*(x-a.tiltPad.x)+(y-a.tiltPad.y)*(y-a.tiltPad.y) <= (r+a.px(4))*(r+a.px(4)) {
		a.tiltDrag = true
		a.tiltPadAt(x, y)
		return
	}
	if a.Sess != nil && x >= a.scr.x && y >= a.scr.y && x < a.scr.x+a.scr.w && y < a.scr.y+a.scr.h {
		a.touching = true
		a.sendTouch(x, y, true)
		return
	}
	for i := len(a.phits) - 1; i >= 0; i-- {
		h := a.phits[i]
		if x >= h.x && y >= h.y && x < h.x+h.w && y < h.y+h.h {
			h.fn()
			return
		}
	}
}

// PlayRight is the right mouse button in the play window, which only Flash
// games have a use for.
func (a *App) PlayRight(x, y int, down bool) {
	if a.Sess == nil || !a.Sess.IsFlash() || down && !a.onPicture(x, y) {
		return
	}
	kind := emu.FlashUp
	if down {
		kind = emu.FlashDown
	}
	a.Sess.FlashInput(emu.FlashEvent{Kind: kind, Code: flash.Right})
}

// PlayWheel is the mouse wheel there; delta is positive when rolled away.
func (a *App) PlayWheel(delta int) {
	if a.Sess != nil && a.Sess.IsFlash() {
		a.Sess.FlashInput(emu.FlashEvent{Kind: emu.FlashWheel, Y: 3 * float64(delta) / 120})
	}
}

// PlayPointer is what the mouse pointer should be at x, y in the play window.
func (a *App) PlayPointer(x, y int) flash.Pointer {
	if a.Sess != nil && a.onPicture(x, y) {
		if p, ok := a.Sess.FlashPointer(); ok {
			return p
		}
	}
	return flash.PointerArrow
}

func (a *App) onPicture(x, y int) bool {
	return x >= a.scr.x && y >= a.scr.y && x < a.scr.x+a.scr.w && y < a.scr.y+a.scr.h
}

func (a *App) PlayMouseUp(x, y int) {
	if a.tiltDrag {
		a.tiltPadRelease()
	}
	if a.touching {
		a.touching = false
		a.sendTouch(x, y, false)
	}
}

func (a *App) PlayMouseMove(x, y int) {
	a.pmx, a.pmy = x, y
	if a.tiltDrag {
		a.tiltPadAt(x, y)
		return
	}
	if a.touching {
		a.sendTouch(x, y, true)
	} else if a.Sess != nil && (a.Sess.IsClick() || a.Sess.WantsPointer() || a.Sess.IsFlash()) && x >= a.scr.x && y >= a.scr.y && x < a.scr.x+a.scr.w && y < a.scr.y+a.scr.h {
		a.sendTouch(x, y, false) // a mouse, not a finger: the pointer follows without a press
	}
}

func (a *App) Click(x, y int) {
	a.mx, a.my = x, y
	a.tipSet = false
	defer func() {
		if !a.tipSet { // any click that is not on a note's mark closes the note
			a.tip.id = ""
		}
	}()
	for i := len(a.hits) - 1; i >= 0; i-- {
		h := a.hits[i]
		if x >= h.x && y >= h.y && x < h.x+h.w && y < h.y+h.h {
			h.fn()
			return
		}
	}
}

// PlayChar receives the characters typed in the game's window: they are
// the game's (an iOS app's text field), never the library's search, its
// iXL name or the Console page's.
func (a *App) PlayChar(r rune) {
	if a.Sess != nil && a.PlayOpen && a.Sess.IOSEditing() {
		a.Sess.IOSType(r)
	}
	if a.Sess != nil && a.PlayOpen && a.Sess.IsFlash() && r >= ' ' && r != 0x7f && !a.ctrlHeld {
		a.Sess.FlashInput(emu.FlashEvent{Kind: emu.FlashText, Code: int(r)})
	}
}

// Char receives typed characters (Console page forwards them to the system).
func (a *App) Char(r rune) {
	if a.ixlNameKey(r) {
		return
	}
	if a.Sess != nil && a.PlayOpen && a.Sess.IOSEditing() {
		a.Sess.IOSType(r) // the app's text field has the keyboard
		return
	}
	if a.page == pgLibrary {
		switch {
		case r == 8: // backspace
			if q := []rune(a.libQuery); len(q) > 0 {
				a.libQuery = string(q[:len(q)-1])
			}
		case r == 27:
			a.libQuery = ""
		case a.Sess != nil && a.libQuery == "":
			// a game is running: the keys are its buttons
			return
		case r >= 32 && len(a.libQuery) < 40:
			a.libQuery += string(r)
		}
		a.libScroll = 0
		return
	}
	if a.page == pgConsole && a.Sess != nil && r < 128 {
		if r == '\r' {
			r = '\n'
		}
		a.Sess.Type([]byte{byte(r)})
	}
}

// ---- drawing ----

func (a *App) px(v float64) int { return int(v*a.Scale + 0.5) }

func (a *App) hover(x, y, w, h int) bool {
	return a.mx >= x && a.my >= y && a.mx < x+w && a.my < y+h
}

func (a *App) button(c *Canvas, x, y, w int, label string, primary bool, fn func()) int {
	h := a.px(38)
	if w == 0 {
		w = a.F.Strong.Width(label) + a.px(36)
	}
	bg, fg := cCard, cInk
	if primary {
		bg, fg = cLeaf, 0xFFFFFF
	}
	if a.hover(x, y, w, h) {
		if primary {
			bg = cLeafDk
		} else {
			bg = cHover
		}
	}
	if primary {
		c.RoundRect(x, y, w, h, a.px(10), bg)
	} else {
		c.Outline(x, y, w, h, a.px(10), a.px(1)+0, cLine, bg)
	}
	c.Text(a.F.Strong, x+(w-a.F.Strong.Width(label))/2, y+(h-a.F.Strong.Height())/2, label, fg)
	a.hits = append(a.hits, hit{x, y, w, h, fn})
	return w
}

// switchButton is a play bar button that switches something on and off:
// green while on, grey while off.
func (a *App) switchButton(c *Canvas, x, y, w int, label string, on bool, fn func()) int {
	if on {
		return a.button(c, x, y, w, label, true, fn)
	}
	h := a.px(38)
	bg := Color(0xC9CFCB)
	if a.hover(x, y, w, h) {
		bg = 0xB8BFBA
	}
	c.RoundRect(x, y, w, h, a.px(10), bg)
	c.Text(a.F.Strong, x+(w-a.F.Strong.Width(label))/2, y+(h-a.F.Strong.Height())/2, label, 0x4A524D)
	a.hits = append(a.hits, hit{x, y, w, h, fn})
	return w
}

func (a *App) toggle(c *Canvas, x, y, w int, title, desc string, on bool, fn func()) int {
	h := a.px(72)
	c.Outline(x, y, w, h, a.px(12), 1, cLine, cCard)
	c.Text(a.F.Strong, x+a.px(20), y+a.px(14), title, cInk)
	c.Text(a.F.Small, x+a.px(20), y+a.px(40), desc, cMuted)
	tw, th := a.px(46), a.px(26)
	tx, ty := x+w-tw-a.px(20), y+(h-th)/2
	track := Color(0xC3CDC6)
	if on {
		track = cLeaf
	}
	c.RoundRect(tx, ty, tw, th, th/2, track)
	k := th - a.px(6)
	kx := tx + a.px(3)
	if on {
		kx = tx + tw - k - a.px(3)
	}
	c.RoundRect(kx, ty+a.px(3), k, k, k/2, 0xFFFFFF)
	a.hits = append(a.hits, hit{x, y, w, h, fn})
	a.info(c, x+a.px(20)+a.F.Strong.Width(title)+a.px(10), y+a.px(14), "set:"+title)
	return h + a.px(12)
}

func (a *App) wrap(c *Canvas, f *Font, x, y, w int, s string, col Color) int {
	line := ""
	lh := f.Height() + a.px(3)
	flush := func() {
		c.Text(f, x, y, line, col)
		y += lh
		line = ""
	}
	word := ""
	for _, r := range s + " " {
		if r == ' ' || r == '\n' {
			t := line
			if t != "" {
				t += " "
			}
			if f.Width(t+word) > w && line != "" {
				flush()
				line = word
			} else {
				line = t + word
			}
			word = ""
			if r == '\n' {
				flush()
			}
			continue
		}
		word += string(r)
	}
	if line != "" {
		flush()
	}
	return y
}

const (
	pgLibrary = iota
	pgStates
	pgControls
	pgEnh
	pgFirmware
	pgDump
	pgConsole
	pgStatus
	pgTest
	pgProblems
	pgBooks // the working LeapPad books (from the Games page)
)

func (a *App) toggleFS() {
	if a.ToggleFullscreen != nil {
		a.ToggleFullscreen()
		if a.Fullscreen {
			a.fsHintAt = time.Now()
		}
	}
}

// Shake shakes the tablet (for games with a shake move).
func (a *App) Shake() {
	if a.Sess != nil {
		a.Sess.Shake()
	}
}

// tapHome presses and releases the Home button.
func (a *App) tapHome() {
	s := a.Sess
	if s == nil {
		return
	}
	s.Button(emu.BtnHome, true)
	go func() {
		time.Sleep(150 * time.Millisecond)
		s.Button(emu.BtnHome, false)
	}()
}

// viewRot is the quarter turns applied to the picture: the setting for the
// LeapPad2, none for consoles whose picture is always upright.
func (a *App) viewRot() int {
	if a.Sess != nil && a.Sess.IsIXL() {
		return (a.Set.IXLRotate + a.Sess.IXLTurns()) & 3
	}
	if a.Sess != nil && a.Sess.IsInnoTab() {
		return (a.Set.InnoTabRotate + 1) & 3
	}
	if a.Sess != nil && a.Sess.Upright() {
		return 0
	}
	turns := 0 // an app drawn for holding the tablet upright
	if a.Sess != nil {
		turns = a.Sess.AppTurns()
	}
	if a.gameView() {
		return (a.Set.GameRotate + turns) & 3
	}
	return (a.Set.Rotate + turns) & 3
}

// gameView reports whether the game rotation is in force: a game is running
// (a Smart Cycle game or an app is one from the start, with no menus before
// it) and the person has not asked for one rotation for everything.
func (a *App) gameView() bool {
	return !a.Set.OneRotate && a.Sess != nil && (a.Sess.InGame() || a.Sess.IsApp())
}

// rotate turns whichever picture is showing, the menus or a game; each is
// remembered.
func (a *App) rotate() {
	if a.Sess != nil && a.Sess.IsIXL() {
		a.Set.IXLRotate = (a.Set.IXLRotate + 1) & 3
	} else if a.Sess != nil && a.Sess.IsInnoTab() {
		a.Set.InnoTabRotate = (a.Set.InnoTabRotate + 1) & 3
	} else if a.gameView() {
		a.Set.GameRotate = (a.Set.GameRotate + 1) & 3
	} else {
		a.Set.Rotate = (a.Set.Rotate + 1) & 3
	}
	a.save()
}

// notePicture counts the pictures the play window really shows and what
// drawing them costs. Called at the end of each DrawPlay.
func (a *App) notePicture(t0 time.Time) {
	if a.Sess == nil {
		return
	}
	if _, _, _, _, gen := a.Sess.Frame(); gen != a.shownGen {
		a.shownGen = gen
		a.shownN++
		a.shownCost += time.Since(t0)
	}
	if el := time.Since(a.shownAt); el >= time.Second {
		a.shownFPS = int(float64(a.shownN)/el.Seconds() + 0.5)
		a.shownMS = 0
		if a.shownN > 0 {
			a.shownMS = int(a.shownCost.Milliseconds()) / a.shownN
		}
		a.shownAt, a.shownN, a.shownCost = time.Now(), 0, 0
	}
}

// slowHint suggests, once per game, a lower HD setting when the LeapPad2
// cannot keep up and HD vectors are on: drawing the 3D at 4x is sixteen
// times the work and is done on the console's own thread.
func (a *App) slowHint(speed int) {
	if a.Sess == nil || a.Sess.Upright() || a.Set.HD <= 1 || a.slowHinted || !a.Sess.InGame() {
		a.slowSince = time.Time{}
		return
	}
	if speed >= 90 {
		a.slowSince = time.Time{}
		return
	}
	if a.slowSince.IsZero() {
		a.slowSince = time.Now()
		return
	}
	if time.Since(a.slowSince) > 6*time.Second {
		a.slowHinted = true
		a.toast(fmt.Sprintf("This game runs slow at HD %dx. Settings, HD vectors: try %dx or Off.", a.Set.HD, max(1, a.Set.HD/2)))
	}
}

// speeds are the running console's speed and processor percentages as shown
// in the rail. They are read at most every two seconds: the figures flicker
// by a percent all the time, and each change repaints this whole window on
// the thread that also has to show the game's pictures.
func (a *App) speeds() (speed, cpu int) {
	if a.Sess == nil {
		return 0, 0
	}
	if time.Since(a.speedAt) > 2*time.Second {
		a.speedAt = time.Now()
		busy, _ := a.Sess.Pacing()
		a.worstMS = int(busy.Milliseconds())
		sp, cpu := int(a.Sess.Speed()*100+0.5), int(a.Sess.CPUSpeed()*100+0.5)
		if d := sp - a.speedPct; d >= 2 || d <= -2 || sp == 100 {
			a.speedPct = sp
		}
		a.slowHint(sp)
		if d := cpu - a.cpuPct; d >= 3 || d <= -3 || cpu == 100 {
			a.cpuPct = cpu
		}
	}
	return a.speedPct, a.cpuPct
}

// Stamp summarises everything that affects the library window; when it is
// unchanged the window does not need repainting.
func (a *App) Stamp() uint64 {
	a.Tick()
	h := uint64(a.page)<<56 ^ uint64(a.mx)<<28 ^ uint64(a.my)<<8 ^ uint64(a.viewRot())<<4 ^ uint64(a.Set.Filter)
	mix := func(v uint64) { h = (h ^ v) * 1099511628211 }
	mix(uint64(a.tallNeed))
	a.takeScan() // a background scan of the cartridge folders finished: show it
	mix(a.scan.gen)
	if a.Sess != nil {
		sp, cpu := a.speeds()
		mix(uint64(sp)<<8 | uint64(cpu))
		mix(uint64(a.shownFPS)<<16 | uint64(a.shownMS) | uint64(a.worstMS)<<32)
		if a.page == pgConsole {
			mix(uint64(a.Sess.ConsoleCount()))
		}
		if a.Sess.Paused() {
			mix(7)
		}
		st, el := a.Sess.Setup()
		mix(uint64(st)<<32 | uint64(el/time.Second))
		if a.Sess.PoweredOff() {
			mix(11)
		}
	}
	for _, b := range []bool{a.Sess != nil, a.Set.Fill, a.Set.StartFullscreen, a.Set.Shell, a.Set.Turbo, a.Set.Mute, a.Set.TiltFlipX, a.Set.TiltFlipY, a.fwOK, a.Set.NoAutoGame, a.Set.KeepNag, a.Set.OneRotate, a.gameView(),
		a.noteLive()} {
		h <<= 1
		if b {
			h |= 1
		}
	}
	mix(uint64(len(a.fwErr)))
	mix(a.testStamp())
	if a.ixlName.on {
		if a.ixlName.mobigo {
			mix(2)
		}
		for _, r := range "\x01" + a.ixlName.draft {
			mix(uint64(r))
		}
	}
	mix(a.workStamp())
	mix(a.updStamp())
	mix(uint64(len(a.games))<<8 | uint64(a.Set.HD))
	mix(uint64(a.libScroll)<<16 | uint64(len(a.sysTab)))
	mix(uint64(a.pgScroll[a.page])<<1 | uint64(b2i(a.sb.drag)))
	mix(uint64(len(a.sel)) ^ uint64(a.gamesAt.UnixNano()))
	mix(uint64(len(a.Set.Cart)))
	mix(a.recGen)
	mix(uint64(a.Set.Theme)<<4 | uint64(a.Set.TextSize))
	mix(uint64(len(a.capKey))<<8 | uint64(len(a.capPad)))
	a.padMu.Lock()
	if a.padOn {
		mix(5)
	}
	if a.saveDone != nil || a.padDirty {
		mix(uint64(time.Now().UnixNano()))
	}
	a.padMu.Unlock()
	return h
}

// PlayStamp does the same for the play window.
func (a *App) PlayStamp() uint64 {
	h := uint64(a.pmx)<<28 ^ uint64(a.pmy)<<8 ^ uint64(a.viewRot())<<4 ^ uint64(a.Set.Filter)
	mix := func(v uint64) { h = (h ^ v) * 1099511628211 }
	if a.Sess != nil {
		_, _, _, _, gen := a.Sess.Frame()
		mix(gen)
		if a.Sess.Paused() {
			mix(7)
		}
		st, el := a.Sess.Setup()
		mix(uint64(st)<<32 | uint64(el/time.Second))
	}
	for _, b := range []bool{a.Fullscreen, a.Set.Fill, a.Set.Shell, a.noteLive(), time.Since(a.fsHintAt) < 3*time.Second} {
		h <<= 1
		if b {
			h |= 1
		}
	}
	px, py, show, pdown := a.pointer()
	if show {
		mix(uint64(px)<<20 | uint64(py)<<4 | 2)
		if pdown {
			mix(3)
		}
	}
	return h
}

// Draw renders the whole window.
func (a *App) Draw(c *Canvas) {
	a.keepSubsAll()
	a.hits = a.hits[:0]
	a.tipSeen = false
	a.syncWork()
	if !a.autoChecked {
		a.autoChecked = true
		a.maybeAutoCheck()
	}
	if a.Sess != nil && a.Sess.PoweredOff() {
		why := a.Sess.OffReason()
		if why == "" {
			why = "The tablet switched itself off"
			if sys, ok := emu.SystemByID(a.runSys); ok && sys.ID != "leappad2" {
				why = "The " + sys.Name + " switched itself off"
			}
			why += ", as it does when left alone for a while. Turn it on again from Games."
		}
		if a.Sess.OffReason() != "" && !a.Sess.OffNormal() {
			a.logProblem("while running", why)
		}
		a.PowerOff()
		a.toast(why)
	}
	c.Fill(0, 0, c.W, c.H, cPaper)
	rail := a.px(208)
	c.Fill(0, 0, rail, c.H, cPine)
	drawFrog(c, a.px(20), a.px(18), a.px(46))
	c.Text(a.F.Title, a.px(76), a.px(22), AppName, 0xFFFFFF)
	c.Text(a.F.Small, a.px(78), a.px(56), "version "+Version, 0x7FA0A6)
	c.Text(a.F.Small, a.px(78), a.px(73), "Hello Aaluu", 0x4F7078)
	y := a.px(92)
	// the page list shrinks its rows when the window is short, so it never
	// runs into the footer below it
	footTop := c.H - a.px(44) - a.px(10)
	if a.Sess != nil {
		footTop -= a.px(102)
	}
	heads := 4 * (a.F.Small.Height() + a.px(14))
	ih := min(a.px(40), max(a.px(20), (footTop-y-heads)/len(pages)-a.px(2)))
	for i, name := range pages {
		x := a.px(12)
		w := rail - a.px(24)
		// the pages come in three groups
		if g := map[int]string{pgLibrary: "Play", pgFirmware: "Your consoles", pgConsole: "For the curious", pgTest: "Help"}[i]; g != "" {
			if i != 0 {
				y += a.px(8)
			}
			c.Text(a.F.Small, x+a.px(18), y, g, 0x5E7C84)
			y += a.F.Small.Height() + a.px(6)
		}
		if i == a.page {
			c.RoundRect(x, y, w, ih, a.px(10), cPine2)
			c.RoundRect(x, y+a.px(10), a.px(4), ih-a.px(20), a.px(2), cSun)
			c.Text(a.F.Strong, x+a.px(18), y+(ih-a.F.Strong.Height())/2, name, 0xFFFFFF)
		} else {
			col := Color(0xA9C3C7)
			if a.hover(x, y, w, ih) {
				col = 0xFFFFFF
			}
			c.Text(a.F.Body, x+a.px(18), y+(ih-a.F.Body.Height())/2, name, col)
		}
		idx := i
		a.hits = append(a.hits, hit{x, y, w, ih, func() { a.page = idx }})
		y += ih + a.px(2)
	}
	// What is running, in the rail footer. Clicking it brings the game forward.
	state, dot := "Nothing running", Color(0x5E7C84)
	if a.Sess != nil {
		state, dot = "Running", cLeaf
		if a.Sess.Paused() {
			state, dot = "Paused", cSun
		}
	}
	fy := c.H - a.px(44)
	if a.Sess != nil {
		fy -= a.px(102)
		title := a.playTitle
		for a.F.Small.Width(title) > rail-a.px(60) && len(title) > 4 {
			title = title[:len(title)-2]
		}
		if title != a.playTitle {
			title += "…"
		}
		c.Text(a.F.Small, a.px(46), fy+a.px(26), title, 0xDCE8E0)
		sp, cpu := a.speeds()
		c.Text(a.F.Small, a.px(46), fy+a.px(48), fmt.Sprintf("Speed %d%%", sp), 0x8FAAB0)
		c.Text(a.F.Small, a.px(46), fy+a.px(68), fmt.Sprintf("Processor %d%%", cpu), 0x8FAAB0)
		c.Text(a.F.Small, a.px(46), fy+a.px(88), fmt.Sprintf("Pictures %d/s, %d ms", a.shownFPS, a.shownMS), 0x8FAAB0)
		c.Text(a.F.Small, a.px(46), fy+a.px(108), fmt.Sprintf("Slowest frame %d ms", a.worstMS), 0x8FAAB0)
		a.hits = append(a.hits, hit{0, fy, rail, a.px(90), func() {
			if a.OpenPlay != nil {
				a.OpenPlay(a.playTitle)
			}
		}})
	}
	c.RoundRect(a.px(26), fy+a.px(5), a.px(10), a.px(10), a.px(5), dot)
	c.Text(a.F.Body, a.px(46), fy, state, 0xDCE8E0)

	x0, y0 := rail+a.px(32), a.px(28)
	w0, h0 := c.W-rail-a.px(64), c.H-a.px(56)
	switch a.page {
	case pgLibrary:
		a.drawLibrary(c, x0, y0, w0, c.H)
	case pgStates:
		a.drawScrolled(c, rail, &a.pgScroll[a.page], func(pc *Canvas) { a.drawStates(pc, x0, y0, w0) })
	case pgControls:
		a.drawScrolled(c, rail, &a.pgScroll[a.page], func(pc *Canvas) { a.drawControls(pc, x0, y0, w0) })
	case pgEnh:
		a.drawScrolled(c, rail, &a.pgScroll[a.page], func(pc *Canvas) { a.drawEnh(pc, x0, y0, w0) })
	case pgFirmware:
		a.drawScrolled(c, rail, &a.pgScroll[a.page], func(pc *Canvas) { a.drawSetup(pc, x0, y0, w0) })
	case pgDump:
		a.drawScrolled(c, rail, &a.pgScroll[a.page], func(pc *Canvas) { a.drawDump(pc, x0, y0, w0) })
	case pgConsole:
		a.sb.shown = false
		a.drawConsole(c, x0, y0, w0, h0)
	case pgStatus:
		a.drawScrolled(c, rail, &a.pgScroll[a.page], func(pc *Canvas) { a.drawStatus(pc, x0, y0, w0) })
	case pgTest:
		a.drawScrolled(c, rail, &a.pgScroll[a.page], func(pc *Canvas) { a.drawTest(pc, x0, y0, w0) })
	case pgProblems:
		a.sb.shown = false
		a.drawProblems(c, x0, y0, w0, h0)
	case pgBooks:
		a.drawScrolled(c, rail, &a.pgScroll[a.page], func(pc *Canvas) { a.drawBooks(pc, x0, y0, w0) })
	}
	a.drawTip(c, rail)
	a.drawToast(c, rail, 0)
}

// drawToast draws the toast right of left, lift above its usual place.
func (a *App) drawToast(c *Canvas, left, lift int) {
	if !a.noteLive() {
		return
	}
	// one line when it fits; otherwise wrapped to most of the window
	maxW := min(c.W-left-a.px(80), a.px(640))
	lines := toastLines(a.F.Body, a.note, maxW)
	tw := 0
	for _, l := range lines {
		tw = max(tw, a.F.Body.Width(l))
	}
	tw += a.px(40)
	lh := a.F.Body.Height() + a.px(3)
	th := a.px(40) - a.F.Body.Height() + lh*len(lines) - a.px(3)
	tx := left + (c.W-left-tw)/2
	ty := c.H - a.px(24) - th - lift
	c.Outline(tx, ty, tw, th, min(a.px(20), th/2), 1, cLine, cToast)
	for i, l := range lines {
		c.Text(a.F.Body, tx+a.px(20), ty+(a.px(40)-a.F.Body.Height())/2+i*lh, l, 0xFFFFFF)
	}
}

// noteTime is how long the toast shows: four seconds, and longer for a long
// message so that it can be read.
func (a *App) noteTime() time.Duration {
	d := 4 * time.Second
	if long := time.Duration(len(a.note)) * 60 * time.Millisecond; long > d {
		d = long
	}
	return d
}

// noteLive reports whether the toast is still showing.
func (a *App) noteLive() bool {
	return a.note != "" && time.Since(a.noteAt) < a.noteTime()
}

// DrawPlay draws the play window: the tablet's picture and its control bar,
// or only the picture in full screen.
func (a *App) DrawPlay(c *Canvas) {
	t0 := time.Now()
	defer a.notePicture(t0)
	a.captureTick()
	mh, mx, my := a.hits, a.mx, a.my
	a.hits, a.mx, a.my = a.phits[:0], a.pmx, a.pmy
	defer func() { a.phits, a.hits, a.mx, a.my = a.hits, mh, mx, my }()
	a.GPUPic.Valid = false
	if a.Fullscreen {
		a.gpuOK = a.GPUScale && time.Since(a.fsHintAt) >= 4*time.Second
		defer func() { a.gpuOK = false }()
		// only the black bars are filled while the picture keeps its place
		// (a whole 4K screen filled for each picture costs milliseconds)
		prev, size := a.scr, [2]int{c.W, c.H}
		if size != a.fsSize || time.Since(a.fsHintAt) < 4*time.Second {
			c.Fill(0, 0, c.W, c.H, 0x000000)
		} else {
			fillAround(c, prev.x, prev.y, prev.w, prev.h)
		}
		a.drawScreen(c, 0, 0, c.W, c.H, true)
		if a.scr.x != prev.x || a.scr.y != prev.y || a.scr.w != prev.w || a.scr.h != prev.h {
			c.Fill(0, 0, c.W, c.H, 0x000000) // the picture moved: all of it again
			a.drawScreen(c, 0, 0, c.W, c.H, true)
		}
		a.fsSize = size
		if time.Since(a.fsHintAt) < 3*time.Second {
			msg := "Esc or " + keyName(a.keyFor("fullscreen")) + " leaves full screen.  " + keyName(a.keyFor("controls")) + " shows the controls."
			tw := a.F.Body.Width(msg) + a.px(40)
			c.RoundRect((c.W-tw)/2, c.H-a.px(72), tw, a.px(40), a.px(20), cToast)
			c.Text(a.F.Body, (c.W-tw)/2+a.px(20), c.H-a.px(72)+(a.px(40)-a.F.Body.Height())/2, msg, 0xFFFFFF)
			a.drawToast(c, 0, a.px(60))
		}
		return
	}
	c.Fill(0, 0, c.W, c.H, cPaper)
	a.drawPlay(c, 0, 0, c.W, c.H)
	a.drawToast(c, 0, 0)
}

func (a *App) heading(c *Canvas, x, y, w int, title, sub string) int {
	c.Text(a.F.Title, x, y, title, cInk)
	a.info(c, x+a.F.Title.Width(title)+a.px(12), y+(a.F.Title.Height()-a.px(18))/2+a.px(2), "page:"+title)
	y += a.F.Title.Height() + a.px(4)
	if sub != "" {
		y = a.wrap(c, a.F.Body, x, y, min(w, a.px(640)), sub, cMuted)
	}
	return y + a.px(18)
}

// drawScreen draws the tablet's screen (and optionally its shell) centred in
// the given area. immersive = nothing but the picture, as large as possible.
func (a *App) drawScreen(c *Canvas, x, y, w, h int, immersive bool) {
	defer a.drawPointer(c)
	sw, sh := 480, 272
	var pix []byte
	var gen uint64
	on := false
	if a.Sess != nil {
		pix, sw, sh, on, gen = a.Sess.Frame()
	}
	// full screen: a Leapster Explorer game on the LeapPad2 is shown
	// without the buttons the tablet draws beside it (the keyboard and
	// controller press those)
	crop := [4]int{}
	if immersive && on && a.Sess != nil {
		if ex, ey, ew, eh, ok := a.Sess.ExplorerWindow(); ok {
			if nw, _ := a.Sess.NativeSize(); nw > 0 && sw%nw == 0 {
				f := sw / nw
				cw, ch := ew*f, eh*f
				if len(a.exBuf) != cw*ch*4 {
					a.exBuf = make([]byte, cw*ch*4)
				}
				for y := 0; y < ch; y++ {
					o := ((ey*f+y)*sw + ex*f) * 4
					copy(a.exBuf[y*cw*4:(y+1)*cw*4], pix[o:o+cw*4])
				}
				pix, sw, sh, gen = a.exBuf, cw, ch, gen^0x5a5a<<48
				crop = [4]int{ex, ey, ew, eh}
			}
		}
	}
	rot := a.viewRot()
	rw, rh := sw, sh
	if rot&1 != 0 {
		rw, rh = sh, sw
	}
	fill := immersive || a.Set.Fill
	shell := a.Set.Shell && !fill && !(a.Sess != nil && a.Sess.Upright()) // the shell is a LeapPad2: not for the other consoles
	// shell padding: controls sit at the two ends of the tablet's long side
	endPad, sidePad := 0, 0
	if shell {
		endPad, sidePad = a.px(120), a.px(36)
	}
	padX, padY := endPad, sidePad
	if rot&1 != 0 {
		padX, padY = sidePad, endPad
	}
	availW, availH := w, h
	if !immersive {
		availW, availH = w-a.px(48), h-a.px(40)
	}
	kx := float64(availW-2*padX) / float64(rw)
	ky := float64(availH-2*padY) / float64(rh)
	k := kx
	if ky < k {
		k = ky
	}
	if (!fill || a.Set.Filter == FilterPixel) && k >= 1 {
		k = float64(int(k)) // whole-number enlargement (always, when pixel perfect)
	}
	if k < 0.25 {
		k = 0.25
	}
	dw, dh := int(float64(rw)*k+0.5), int(float64(rh)*k+0.5)
	bw, bh := dw+2*padX, dh+2*padY
	bx, by := x+(w-bw)/2, y+(h-bh)/2
	sx, sy := bx+padX, by+padY
	a.scr.x, a.scr.y, a.scr.w, a.scr.h, a.scr.rot, a.scr.sw, a.scr.sh = sx, sy, dw, dh, rot, sw, sh
	a.scr.cx, a.scr.cy, a.scr.cw, a.scr.ch = crop[0], crop[1], crop[2], crop[3]
	if shell {
		c.RoundRect(bx, by, bw, bh, a.px(44), cShell)
		c.RoundRect(bx+a.px(10), by+a.px(10), bw-a.px(20), bh-a.px(20), a.px(36), cShell2)
		c.RoundRect(sx-a.px(10), sy-a.px(10), dw+a.px(20), dh+a.px(20), a.px(10), 0x1E2A24)
		// centres of the two ends in tablet terms (direction pad end, home button end)
		var px, py, hx, hy int
		switch rot {
		case 0:
			px, py, hx, hy = bx+endPad/2+a.px(4), by+bh/2, bx+bw-endPad/2-a.px(4), by+bh/2
		case 1:
			px, py, hx, hy = bx+bw/2, by+endPad/2+a.px(4), bx+bw/2, by+bh-endPad/2-a.px(4)
		case 2:
			px, py, hx, hy = bx+bw-endPad/2-a.px(4), by+bh/2, bx+endPad/2+a.px(4), by+bh/2
		default:
			px, py, hx, hy = bx+bw/2, by+bh-endPad/2-a.px(4), bx+bw/2, by+endPad/2+a.px(4)
		}
		d := a.px(64)
		c.RoundRect(px-d/2, py-d/2, d, d, d/2, cShell)
		t := a.px(14)
		c.RoundRect(px-t/2, py-d/2+a.px(12), t, d-a.px(24), a.px(4), cShell2)
		c.RoundRect(px-d/2+a.px(12), py-t/2, d-a.px(24), t, a.px(4), cShell2)
		hb := a.px(40)
		c.RoundRect(hx-hb/2, hy-hb/2, hb, hb, hb/2, cShell)
		c.RoundRect(hx-hb/2+a.px(11), hy-hb/2+a.px(11), hb-a.px(22), hb-a.px(22), a.px(4), cShell2)
	} else if !immersive {
		c.Fill(sx-2, sy-2, dw+4, dh+4, 0x1E2A24)
	}
	stage, el := emu.StageNone, time.Duration(0)
	if a.Sess != nil {
		stage, el = a.Sess.Setup()
	}
	if stage != emu.StageNone {
		c.Fill(sx, sy, dw, dh, 0x0B0F0D)
		lines := []string{"Setting up the tablet's storage", "", "This happens once and takes a few minutes."}
		switch stage {
		case emu.StageBoot, emu.StageFormat:
			lines[1] = "Step 1 of 3: preparing the flash chip"
		case emu.StageCopy:
			lines[1] = "Step 2 of 3: installing the system software"
		case emu.StageBulk:
			lines[1] = "Step 3 of 3: creating the storage partition"
		case emu.StageContent:
			i, n := a.Sess.SetupPart()
			lines[0] = "Installing built-in apps and the language pack"
			lines[1] = fmt.Sprintf("Part %d of %d", i, n)
		case emu.StagePatch:
			lines = []string{"Updating the tablet's system software", "", "This happens once after an emulator update and takes under a minute."}
		case emu.StageFailed:
			lines = []string{"Storage setup did not finish", "The Console page shows what went wrong.", ""}
		}
		if stage != emu.StageFailed {
			lines[1] += fmt.Sprintf("  (%d:%02d)", int(el.Minutes()), int(el.Seconds())%60)
		}
		ty := sy + dh/2 - a.px(40)
		for i, l := range lines {
			f, col := a.F.Small, Color(0x8FA297)
			if i == 0 {
				f, col = a.F.Strong, 0xFFFFFF
			}
			if f.Width(l) < dw {
				c.Text(f, sx+(dw-f.Width(l))/2, ty, l, col)
			}
			ty += a.px(28)
		}
	} else if on && a.gpuOK && immersive && rot == 0 && a.Set.Effect == EffectOff && a.Set.Filter != FilterEnhanced && !a.pointerShown() {
		// the card enlarges it (GPUPic); the canvas there is not used
		a.GPUPic = GPUPicture{Valid: true, Pix: pix, W: sw, H: sh, X: sx, Y: sy, DW: dw, DH: dh, Filter: a.Set.Filter}
	} else if on {
		img := a.sc.render(pix, sw, sh, gen, rot, a.Set.Filter, dw, dh)
		c.blit32(img, dw, dh, sx, sy)
		if rot&1 == 1 {
			a.screenEffect(c, sx, sy, dw, dh, sh, sw)
		} else {
			a.screenEffect(c, sx, sy, dw, dh, sw, sh)
		}
	} else {
		c.Fill(sx, sy, dw, dh, 0x0B0F0D)
		msg := "Press Power on to start the LeapPad2"
		if a.Sess != nil {
			msg = "Starting…"
		} else if !a.fwOK {
			msg = "No firmware yet. Open Set up to add your files."
		}
		if a.F.Body.Width(msg) < dw {
			c.Text(a.F.Body, sx+(dw-a.F.Body.Width(msg))/2, sy+dh/2-a.F.Body.Height()/2, msg, 0x8FA297)
		}
	}
}

// barButton is a button under the play picture.
type barButton struct {
	label string
	fn    func()
}

func (a *App) drawPlay(c *Canvas, x, y, w, h int) {
	barH := a.px(62)
	a.drawScreen(c, x, y, w, h-barH, false)
	ty := y + h - barH + a.px(12)
	c.Fill(x, y+h-barH, w, 1, cLine)
	if a.Sess == nil {
		return
	}
	bxn := x + a.px(16)
	lbl := "Pause"
	if a.Sess.Paused() {
		lbl = "Resume"
	}
	switches := map[string]bool{} // buttons that switch something: green on, grey off
	bar := []barButton{{"Home", a.tapHome}, {"Shake", a.Shake}, {"Rotate", a.rotate}, {lbl, func() { a.Sess.SetPaused(!a.Sess.Paused()) }},
		{"Save", func() { a.SaveSlot(0) }}, {"Load", func() { a.LoadSlot(0) }}, {"Full screen", a.toggleFS}, {"Controls", a.showControls}}
	if a.Sess.IsSmartCycle() {
		// a bike, not a tablet: its Back button and the handlebar button
		// that moves most of the games' menus on (no save states here: the
		// games keep their own progress)
		sess := a.Sess
		tap := func(name string) func() {
			return func() {
				sess.SmartCycleButton(name, true)
				time.AfterFunc(150*time.Millisecond, func() { sess.SmartCycleButton(name, false) })
			}
		}
		bar = []barButton{{"Back", tap("cancel")}, {"Bike button", tap("hleft")}, {lbl, func() { a.Sess.SetPaused(!a.Sess.Paused()) }},
			{"Full screen", a.toggleFS}, {"Controls", a.showControls}}
	}
	if a.Sess.IsLeapFrogApp() {
		// the tablet's own on-screen buttons, and no save states (the
		// apps keep their own progress)
		sess := a.Sess
		tap := func(name string) func() {
			return func() {
				sess.LeapFrogButton(name, true)
				time.AfterFunc(150*time.Millisecond, func() { sess.LeapFrogButton(name, false) })
			}
		}
		bar = []barButton{{"Back", tap("back")}, {"Hint", tap("hint")}, {"A", tap("a")}, {"B", tap("b")}, {lbl, func() { a.Sess.SetPaused(!a.Sess.Paused()) }},
			{"Full screen", a.toggleFS}, {"Controls", a.showControls}}
	}
	if a.Sess.Upright() { // no tablet buttons, no accelerometer, picture always upright
		bar = []barButton{{lbl, func() { a.Sess.SetPaused(!a.Sess.Paused()) }}, {"Save", func() { a.SaveSlot(0) }}, {"Load", func() { a.LoadSlot(0) }}, {"Full screen", a.toggleFS}, {"Controls", a.showControls}}
		if arcadeExtraBar != nil {
			bar = append(bar, arcadeExtraBar(a)...)
		}
		if a.Sess.IsN64() { // the first controller's pak: memory card or rumble
			pak := "Pak: memory"
			if a.Sess.N64RumblePak(false, false) {
				pak = "Pak: rumble"
			}
			bar = append(bar, barButton{pak, func() {
				on := !a.Sess.N64RumblePak(false, false)
				a.Sess.N64RumblePak(true, on)
				a.Set.N64Rumble = on
				a.save()
				if on {
					a.toast("Controller 1 now has a Rumble Pak (a PC controller shakes with it); games look for it when they start or ask for it")
				} else {
					a.toast("Controller 1 now has its Controller Pak (memory card) again")
				}
			}})
		}
		if a.runSys == "gb" {
			look := "Screen: grey"
			if a.Set.GBGreen {
				look = "Screen: green"
			}
			bar = append(bar, barButton{look, func() {
				a.Set.GBGreen = !a.Set.GBGreen
				a.Sess.GBGreen(a.Set.GBGreen)
				a.save()
			}})
		}
		if sun, has := a.Sess.GBASun(); has {
			bar = append(bar, barButton{"Sunlight: " + [emu.GBASuns]string{"none", "weak", "good", "strong"}[sun], func() {
				a.Sess.SetGBASun((sun + 1) % emu.GBASuns)
			}})
		}
		if a.Sess.IsMobiGo() { // back to the console's menu: it starts again, the cartridge still in
			sess := a.Sess
			exit := func() { // the console's Exit key: out of an activity, back to the game's menu
				sess.MobiGoKey("exit", true)
				time.AfterFunc(300*time.Millisecond, func() { sess.MobiGoKey("exit", false) })
			}
			bar = append([]barButton{{"Exit", exit}, {"Main menu", a.mobigoMenu}}, bar...)
		}
		if a.Sess.IsIXL() { // the picture turns by itself; Rotate is for one that should be another way up
			bar = append([]barButton{{"Home", a.tapHome}, {"Rotate", a.rotate}}, bar...)
		}
		if a.Sess.IsLeapPad() { // turning pages is the book's own
			voice := "Voice: off"
			if a.Set.PadVoice > 0 {
				voice = "Voice: guess"
			}
			areas := "Show touch areas"
			if a.Sess.PadAreasShown() {
				areas = "Hide touch areas"
			}
			bar = []barButton{{"< Page", func() { a.Sess.TurnPage(-1) }}, {"Page >", func() { a.Sess.TurnPage(1) }},
				{"GO", a.Sess.PadGo}, {"Power", a.Sess.PadPower}, {lbl, func() { a.Sess.SetPaused(!a.Sess.Paused()) }},
				{"Save", func() { a.SaveSlot(0) }}, {"Load", func() { a.LoadSlot(0) }}, {areas, func() {
					on := !a.Sess.PadAreasShown()
					a.Sess.PadShowAreas(on)
					if on {
						a.toast("Red boxes are words and buttons, green outlines pictures. Touch GO on a page to see its areas.")
					}
				}},
				{"Full screen", a.toggleFS}, {"Controls", a.showControls}}
			if !a.Sess.PadRealVoice() { // the voice guess, before Full screen and Controls
				vb := barButton{voice, func() {
					a.Set.PadVoice = 1 - min(1, a.Set.PadVoice)
					a.Sess.PadVoiceGuess(a.Set.PadVoice)
					a.save()
					if a.Set.PadVoice > 0 {
						a.toast("Speech plays through Hopper's stand-in codebook: right timing, blurred sound. Your LeapPad base ROM in Firmware\\LeapPad gives the real voice")
					}
				}}
				bar = append(bar[:len(bar)-2], vb, bar[len(bar)-2], bar[len(bar)-1])
			}
		}
	}
	if a.Sess.IsVReader() { // out of an activity, or back to the console's menu
		sess := a.Sess
		exit := func() { // the V.Reader's Exit key: back a step, to the game's menu
			sess.VReaderKey("exit", true)
			time.AfterFunc(150*time.Millisecond, func() { sess.VReaderKey("exit", false) })
		}
		bar = append([]barButton{{"Exit", exit}, {"Main menu", a.mobigoMenu}}, bar...)
	}
	if a.Sess.IsBeena() {
		engOn, engHave := a.Sess.BeenaEnglish(false)
		engOn = engOn && engHave // green only when there is English to show
		subOn, _ := a.Sess.BeenaSubtitles(false)
		sub := "Subtitles"
		done, total, running, serr := a.Sess.BeenaSubsProgress()
		if running && total > 0 {
			sub = fmt.Sprintf("Subtitles %d/%d", done, total)
		}
		if serr != "" && serr != a.subsErrShown { // say once why they stopped
			a.subsErrShown = serr
			a.toast(serr)
		}
		voice := "Voice: Japanese"
		if a.Sess.BeenaVoice(false) {
			voice = "Voice: English"
			if vd, vt, vr, verr := a.Sess.BeenaVoiceProgress(); vr && vt > 0 {
				voice = fmt.Sprintf("English voice %d/%d", vd, vt)
			} else if verr != "" && verr != a.subsErrShown {
				a.subsErrShown = verr
				a.toast(verr)
			}
		}
		pen := "Pen: TV"
		if a.Sess.BeenaBookPen(false) {
			pen = "Pen: book"
		}
		page := fmt.Sprintf("Page %d", a.Sess.BeenaPageNow())
		if a.Sess.BeenaPageNow() == 0 {
			page = "Book closed"
		}
		bar = []barButton{{"< Page", func() { a.Sess.BeenaPage(a.Sess.BeenaPageNow() - 1) }}, {page, func() {}}, {"Page >", func() { a.Sess.BeenaPage(a.Sess.BeenaPageNow() + 1) }},
			{pen, func() { a.Sess.BeenaBookPen(true) }}, {"English", func() {
				if _, have := a.Sess.BeenaEnglish(true); !have {
					a.toast("This cartridge has no English translation pack yet")
				}
			}}, {sub, a.toggleBeenaSubs}, {voice, a.toggleBeenaVoice}}
		switches["English"], switches[sub] = engOn, subOn
		bar = append(bar, barButton{lbl, func() { a.Sess.SetPaused(!a.Sess.Paused()) }}, barButton{"Save", func() { a.SaveSlot(0) }},
			barButton{"Load", func() { a.LoadSlot(0) }}, barButton{"Full screen", a.toggleFS}, barButton{"Controls", a.showControls})
		if !a.subtitleToolsReady() {
			if a.subtitleChoosing() {
				// the model sizes come first, so a narrow window still shows them
				var pick []barButton
				for _, wm := range whisperModels {
					wm := wm
					pick = append(pick, barButton{label: wm.Label, fn: func() {
						a.toast("Fetching whisper.cpp, ffmpeg and the " + strings.SplitN(wm.Label, ":", 2)[0] + " Whisper model into Tools\\whisper, for the optional subtitles")
						a.getSubtitleTools(wm.File)
					}})
				}
				pick = append(pick, barButton{label: "Cancel", fn: func() { a.subtitleChoose(false) }})
				bar = pick
			} else {
				bar = append(bar, barButton{label: a.subtitleToolsLabel(), fn: func() {
					a.toast("Choose a model size: Small is quickest, Large gives the best English (it takes longer to make the subtitles)")
					a.subtitleChoose(true)
				}})
			}
		} else {
			a.subtitleToolsLabel()
		}
	}
	if len(bar) > 0 && bar[0].label != "Cancel" {
		bar = append(bar, barButton{"Report", a.reportGame})
	}
	if a.runCart != "" && len(bar) > 0 && bar[0].label != "Cancel" {
		lbl := "Reset progress"
		if a.eraseArmedFor("play:" + a.runSys + ":" + a.runCart) {
			lbl = "Reset progress: sure?"
		}
		bar = append(bar, barButton{lbl, a.eraseRunningSaves})
	}
	barEnd := x + w - a.px(8)
	a.tiltPad.r = 0
	if a.canTilt() && w > a.px(420) { // the tilt pad, at the bar's right end
		r := a.px(19)
		a.drawTiltPad(c, x+w-a.px(16)-r, ty+a.px(19), r)
		c.Text(a.F.Small, x+w-a.px(16)-2*r-a.px(8)-a.F.Small.Width("Tilt"), ty+a.px(19)-a.F.Small.Height()/2, "Tilt", cMuted)
		barEnd = x + w - a.px(16) - 2*r - a.px(16) - a.F.Small.Width("Tilt")
	}
	if w > a.px(520) && a.runSys != "" { // the volume, at the right end before the tilt pad
		barEnd -= a.drawVolume(c, barEnd, ty) + a.px(8)
	}
	for _, b := range bar {
		bw := a.F.Strong.Width(b.label) + a.px(28)
		if bxn+bw > barEnd {
			break // narrow window: the rest are on the keyboard
		}
		if on, ok := switches[b.label]; ok {
			bxn += a.switchButton(c, bxn, ty, bw, b.label, on, b.fn) + a.px(8)
			continue
		}
		bxn += a.button(c, bxn, ty, bw, b.label, false, b.fn) + a.px(8)
	}
}

// mobigoMenu (also the V.Reader's) takes a MobiGo back to its main menu the way the console's
// owner would: it is switched off and on again, the cartridge still in.
// (Esc, the console's Exit key, leaves a game's activities for its menu.)
func (a *App) mobigoMenu() {
	sys, cart, title := a.runSys, a.runCart, a.playTitle
	a.endSessionFor(sys) // the same console: no moment kept to continue
	a.Launch(sys, cart, title)
	switch sys {
	case "mobigo2":
		a.toast("MobiGo 2 restarted at its main menu: tap Cartridge to play the game again")
	case "vreader":
		a.toast("V.Reader restarted with the cartridge in: it starts up again at its menu")
	default:
		a.toast("MobiGo restarted (the first MobiGo goes straight into its cartridge)")
	}
}

// showControls brings the library window forward on the Controls page.
func (a *App) showControls() {
	a.page = pgControls
	if a.ShowMain != nil {
		a.ShowMain()
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (a *App) choice(c *Canvas, x, y, w int, title, desc string, opts []string, cur int, fn func(int)) int {
	h := a.px(72)
	c.Outline(x, y, w, h, a.px(12), 1, cLine, cCard)
	c.Text(a.F.Strong, x+a.px(20), y+a.px(14), title, cInk)
	a.info(c, x+a.px(20)+a.F.Strong.Width(title)+a.px(10), y+a.px(14), "set:"+title)
	c.Text(a.F.Small, x+a.px(20), y+a.px(40), desc, cMuted)
	sw := 0
	for _, o := range opts {
		sw += a.F.Small.Width(o) + a.px(24)
	}
	sx, sy, sh := x+w-sw-a.px(20), y+(h-a.px(32))/2, a.px(32)
	c.RoundRect(sx-a.px(3), sy-a.px(3), sw+a.px(6), sh+a.px(6), a.px(11), cHover)
	for i, o := range opts {
		ow := a.F.Small.Width(o) + a.px(24)
		col := cMuted
		if i == cur {
			c.RoundRect(sx, sy, ow, sh, a.px(8), cLeaf)
			col = 0xFFFFFF
		}
		c.Text(a.F.Small, sx+a.px(12), sy+(sh-a.F.Small.Height())/2, o, col)
		idx := i
		a.hits = append(a.hits, hit{sx, sy, ow, sh, func() { fn(idx) }})
		sx += ow
	}
	return h + a.px(12)
}

func (a *App) drawEnh(c *Canvas, x, y, w int) {
	y = a.heading(c, x, y, w, "Settings", "")
	w = min(w, a.px(860))
	y -= a.px(10)
	if bh := a.ownBanner(c, x, y, w, "HD, screen effect, upscaling and rotation"); bh > 0 {
		y += bh
	}
	a.choice(c, x, y, (w-a.px(24))/2, "HD vectors", "Sharper 3D games.", []string{"Off", "2x", "3x", "4x"}, a.Set.HD-1, func(i int) {
		a.Set.HD = i + 1
		a.save()
		if a.Sess != nil {
			a.Sess.SetHD(a.Set.HD)
		}
	})
	y += a.choice(c, x+(w-a.px(24))/2+a.px(24), y, (w-a.px(24))/2, "Screen effect", "A screen-like look.", []string{"Off", "LCD grid", "Scanlines"}, a.Set.Effect, func(i int) { a.Set.Effect = i; a.save() })
	y += a.choice(c, x, y, w, "Upscaling", "How the picture is enlarged to fit the window.", []string{"Sharp", "Smooth", "Enhanced 4K", "Pixel perfect"}, a.Set.Filter, func(i int) { a.Set.Filter = i; a.save() })
	half := (w - a.px(24)) / 2
	x2 := x + half + a.px(24)
	a.choice(c, x, y, half, "Turn menus", "Sign-in and home screens.", []string{"0°", "90°", "180°", "270°"}, a.Set.Rotate, func(i int) { a.Set.Rotate = i; a.save() })
	y += a.choice(c, x2, y, half, "Turn games", "Hopper switches by itself.", []string{"0°", "90°", "180°", "270°"}, a.Set.GameRotate, func(i int) { a.Set.GameRotate = i; a.save() })
	y += a.toggle(c, x, y, w, "Start in Fullscreen", "Games open in full screen. Esc goes back to a window.", a.Set.StartFullscreen, func() { a.Set.StartFullscreen = !a.Set.StartFullscreen; a.save() })
	y0 := y
	y += a.toggle(c, x, y, half, "Fill the window", "Make the picture as large as the window allows.", a.Set.Fill, func() { a.Set.Fill = !a.Set.Fill; a.save() })
	y += a.toggle(c, x, y, half, "Show the tablet's shell", "Draw the tablet's body around the picture.", a.Set.Shell, func() { a.Set.Shell = !a.Set.Shell; a.save() })
	y += a.toggle(c, x, y, half, "Mute sound", "Sound is also off while fast-forward is on.", a.Set.Mute, func() { a.Set.Mute = !a.Set.Mute; a.save() })
	y = y0
	y += a.toggle(c, x2, y, half, "Fast-forward", "Run as fast as this PC allows.", a.Set.Turbo, func() {
		a.Set.Turbo = !a.Set.Turbo
		a.save()
		if a.Sess != nil {
			a.Sess.SetTurbo(a.Set.Turbo)
		}
	})
	y += a.toggle(c, x2, y, half, "Reverse tilt left / right", "If a game leans the wrong way sideways.", a.Set.TiltFlipX, func() { a.Set.TiltFlipX = !a.Set.TiltFlipX; a.save(); a.applyTilt() })
	y += a.toggle(c, x2, y, half, "Reverse tilt up / down", "If a game leans the wrong way front to back.", a.Set.TiltFlipY, func() { a.Set.TiltFlipY = !a.Set.TiltFlipY; a.save(); a.applyTilt() })
	y = max(y, y0)
	y0 = y
	a.toggle(c, x, y, half, "Start games from their card", "Signs in and opens the game by itself.", !a.Set.NoAutoGame, func() { a.Set.NoAutoGame = !a.Set.NoAutoGame; a.save() })
	y = y0 + a.toggle(c, x2, y0, half, "Close \"Connect now\" reminders", "The tablet's reminder to plug into a PC.", !a.Set.KeepNag, func() { a.Set.KeepNag = !a.Set.KeepNag; a.save() })
	a.choice(c, x, y, half, "Colours", "Hopper's own look.", themeNames, a.Set.Theme, func(i int) { a.Set.Theme = i; a.save(); a.applyLook() })
	y += a.choice(c, x2, y, half, "Size", "Text and buttons.", []string{"Normal", "Large", "Largest"}, a.Set.TextSize, func(i int) { a.Set.TextSize = i; a.save(); a.applyLook() })
	a.toggle(c, x, y, half, "Keep my place", "Closing a game saves the moment for \"Continue\".", !a.Set.NoResume, func() { a.Set.NoResume = !a.Set.NoResume; a.save() })
	y += a.toggle(c, x2, y, half, "Use the PC's microphone", "Only while the LeapPad2 records your voice.", !a.Set.NoMic, func() { a.Set.NoMic = !a.Set.NoMic; a.save() })
	y += a.choice(c, x, y, w, "Smart Cycle smoothness", "Hides stutters; adds a little delay to the controls. From the next game.", []string{"Off", "1 frame", "2 frames"}, a.Set.SmartSmooth, func(i int) {
		a.Set.SmartSmooth = i
		emu.SmoothFrames = strconv.Itoa(i)
		a.save()
	})
	rates := refreshNames
	if hz := emu.MonitorHz(); hz > 0 {
		// Auto says what it found
		rates = append([]string{fmt.Sprintf("Auto (%d Hz)", int(hz+0.5))}, refreshNames[1:]...)
	}
	y += a.choice(c, x, y, w, "Monitor refresh rate", "Smart Cycle games keep step with it.", rates, a.Set.RefreshRate, func(i int) {
		a.Set.RefreshRate, a.Set.RefreshPicked = i, true
		a.applyRefresh()
		a.save()
	})
	y += a.toggle(c, x, y, w, "Fast mode", "LeapPad2, Didj and Leapster Explorer games run about twice as fast. Turn off if one misbehaves. From the next game.", !a.Set.NoFastMode, func() {
		a.Set.NoFastMode = !a.Set.NoFastMode
		emu.MMUTranslator = !a.Set.NoFastMode
		a.save()
	})
	y += a.toggle(c, x, y, w, "Draw 3D on a second core", "LeapPad2, Didj and Leapster Explorer games hand their 3D drawing to another core of the PC, so a slower PC keeps up. The picture is the same. From the next game.", a.Set.GLThread, func() {
		a.Set.GLThread = !a.Set.GLThread
		emu.SetGLThread(a.Set.GLThread)
		a.save()
	})
	y += a.toggle(c, x, y, w, "Show games with the graphics card", "Puts each picture on the screen in step with the monitor. Turn off if the play window stays black.", !a.Set.NoGPUPresent, func() {
		a.Set.NoGPUPresent = !a.Set.NoGPUPresent
		a.save()
	})
	y += a.choice(c, x, y, w, "Volume", "Every console's sound. Each console's own volume is on the play window's bar.", volumeNames(), volumeIndex(a.masterVolume()), func(i int) {
		a.Set.Volume = volumeSteps[i]
		a.save()
	})
	y += a.toggle(c, x, y, w, "Make Beena subtitles for all games", a.subsAllNote(), a.Set.BeenaSubsAll, a.toggleSubsAll)
	a.drawUninstall(c, x, y, w)
}

func (a *App) drawConsole(c *Canvas, x, y, w, h int) {
	y1 := a.heading(c, x, y, w, "Console", "The tablet's serial port. Click here and type to use its built-in Linux shell once startup has finished.")
	bh := y + h - y1
	c.RoundRect(x, y1, w, bh, a.px(12), 0x10201A)
	lh := a.F.Mono.Height() + a.px(2)
	rows := (bh - a.px(24)) / lh
	if a.Sess == nil {
		c.Text(a.F.Mono, x+a.px(16), y1+a.px(12), "Nothing is running. Turn on a console to see what it prints here.", 0x7F9A8C)
		return
	}
	lines := a.Sess.Console(rows)
	maxw := w - a.px(32)
	for i, l := range lines {
		for len(l) > 0 && a.F.Mono.Width(l) > maxw {
			l = l[:len(l)-1]
		}
		if i == len(lines)-1 {
			l += "_"
		}
		c.Text(a.F.Mono, x+a.px(16), y1+a.px(12)+i*lh, l, 0xCFE6D8)
	}
}

type hwRow struct {
	name  string
	state int // 2 working, 1 partial, 0 not yet
	note  string
}

var hardware = []hwRow{
	{"Processor, memory, Linux kernel", 2, "The tablet's stock software boots unmodified."},
	{"Screen and movies", 2, "Both picture layers and the video overlay."},
	{"Internal storage and built-in content", 2, "Built on first start; saved between sessions."},
	{"Touch screen", 2, "Mouse, or a controller's pointer."},
	{"Home screen and profiles", 2, "First-run screens, sign in, home."},
	{"Sound", 2, "Through Windows at the tablet's own 32 kHz."},
	{"Buttons", 2, "Keyboard or controller; see Controls."},
	{"Save states", 2, "Twelve slots; memory, storage and picture come back exactly. Rewind on the ClickStart and MobiGos."},
	{"Speed", 2, "Processor speed follows what this PC can do while keeping real time."},
	{"Cartridges", 2, "Started from the Games page or the home screen; all 80 tried show their game."},
	{"3D graphics and HD", 1, "Drawn in software, optionally at 2x to 4x. Covers what the tested game uses."},
	{"Shake and tilt", 1, "Works at the sensor; not yet tried in a game that uses it, so tilt directions may need reversing in Settings."},
	{"Controller", 1, "Xbox-style controllers; not yet tried with a real one."},
	{"Cameras and microphone", 2, "The cameras see your newest picture in the Camera folder; recording uses the PC's microphone."},
	{"USB link", 0, "Hopper copies cartridges from a real tablet over USB (Dump page); the emulated tablet has no USB port."},
	{"Other consoles", 0, "LeapsterGS and LeapPad Ultra are listed on the Games page and planned."},
}

func (a *App) drawStatus(c *Canvas, x, y, w int) {
	y = a.heading(c, x, y, w, "Status", "What the emulated LeapPad2 can do today, part by part.")
	w = min(w, a.px(860))
	rh := a.px(39)
	c.Outline(x, y, w, rh*len(hardware)+2, a.px(12), 1, cLine, cCard)
	for i, r := range hardware {
		ry := y + 1 + i*rh
		if i > 0 {
			c.Fill(x+a.px(16), ry, w-a.px(32), 1, cRule)
		}
		lbl, pc, tc := "Not yet", Color(cHover), cMuted
		if r.state == 2 {
			lbl, pc, tc = "Working", cOkBg, cOkFg
		} else if r.state == 1 {
			lbl, pc, tc = "Partly", cWarnBg, cWarnFg
		}
		pw := a.px(76)
		c.RoundRect(x+a.px(16), ry+(rh-a.px(24))/2, pw, a.px(24), a.px(12), pc)
		c.Text(a.F.Small, x+a.px(16)+(pw-a.F.Small.Width(lbl))/2, ry+(rh-a.F.Small.Height())/2, lbl, tc)
		tx := x + a.px(108)
		if r.note == "" {
			c.Text(a.F.Body, tx, ry+(rh-a.F.Body.Height())/2, r.name, cInk)
		} else {
			c.Text(a.F.Body, tx, ry+a.px(2), r.name, cInk)
			c.Text(a.F.Small, tx, ry+a.px(21), r.note, cMuted)
		}
	}
}

// FrameTick waits for the tablet's next display frame (or the timeout) and
// reports whether the window needs repainting because the picture changed.
// It is called from a helper thread, not the window thread.
// NewFrame reports, without waiting, whether the tablet has a picture the
// play window has not been asked to show yet.
func (a *App) NewFrame() bool { return a.NewFrameCounted(0, 0) }

// NewFrameCounted is NewFrame told by the desktop compositor which of the
// monitor's refreshes this is (count) and its rate (hz); 0 when it can't
// say, and the refreshes are counted by time instead.
func (a *App) NewFrameCounted(count uint64, hz float64) bool {
	s := a.Sess
	if s == nil {
		return false
	}
	select { // keep the tablet's frame signal from piling up
	case <-s.FrameSignal():
	default:
	}
	if count > 0 && hz > 0 {
		s.VblankCount(count, hz, time.Now())
	} else {
		s.Vblank(time.Now())
	}
	_, _, _, _, gen := s.Frame()
	if gen == a.tickGen {
		return false
	}
	a.tickGen = gen
	return true
}

func (a *App) FrameTick(timeout time.Duration) bool {
	s := a.Sess
	if s == nil {
		time.Sleep(timeout)
		return false
	}
	if !s.FrameTick(timeout) {
		return false
	}
	_, _, _, _, gen := s.Frame()
	if gen == a.tickGen {
		return false
	}
	a.tickGen = gen
	return true
}

// SetPage shows a page by its place in the rail (previews and tests).
func (a *App) SetPage(i int) {
	if i >= 0 && i < len(pages) {
		a.page = i
	}
}

// connectCamera makes the console's camera see the newest picture in the
// Camera folder.
func (a *App) connectCamera(s *emu.Session) {
	cam := filepath.Join(a.Dir, "Camera")
	os.MkdirAll(cam, 0o755)
	s.SetCameraFolder(cam)
}

// refreshNames and refreshHz are the monitor refresh rates offered: Auto
// (the play window's monitor's rate as the system reports it, else as
// measured), a rate, or Off (games keep Hopper's own 60 Hz clock).
var (
	refreshNames = []string{"Auto", "60 Hz", "75 Hz", "120 Hz", "144 Hz", "165 Hz", "240 Hz", "360 Hz", "Off"}
	refreshHz    = []float64{0, 60, 75, 120, 144, 165, 240, 360, -1}
)

// refreshOff is Off's index, the default.
var refreshOff = len(refreshHz) - 1

func (a *App) applyRefresh() {
	a.Set.RefreshRate = max(0, min(a.Set.RefreshRate, len(refreshHz)-1))
	hz := refreshHz[a.Set.RefreshRate]
	emu.VsyncLock = hz >= 0
	emu.RefreshHz = max(hz, 0)
}

// GPUPresent reports whether the play window's pictures go to the screen
// through the graphics card (Settings).
func (a *App) GPUPresent() bool { return !a.Set.NoGPUPresent }

// fillAround fills the canvas black outside the rectangle.
func fillAround(c *Canvas, x, y, w, h int) {
	x0, y0 := max(0, min(x, c.W)), max(0, min(y, c.H))
	x1, y1 := max(x0, min(x+w, c.W)), max(y0, min(y+h, c.H))
	c.Fill(0, 0, c.W, y0, 0x000000)
	c.Fill(0, y1, c.W, c.H-y1, 0x000000)
	c.Fill(0, y0, x0, y1-y0, 0x000000)
	c.Fill(x1, y0, c.W-x1, y1-y0, 0x000000)
}

// GPUPicture is the tablet's picture for the graphics card to enlarge into
// the full-screen canvas: its pixels (RGBA, W x H), the rectangle it fills
// and the enlargement filter (FilterSharp, FilterSmooth, FilterPixel).
type GPUPicture struct {
	Valid        bool
	Pix          []byte
	W, H         int
	X, Y, DW, DH int
	Filter       int
}

func (a *App) pointerShown() bool {
	_, _, show, _ := a.pointer()
	return show
}
