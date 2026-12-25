package ui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"leapemu/emu"
	"leapemu/firmware"
)

// The Set up page: getting each console's system software and the games
// into Hopper. Hopper comes with none of LeapFrog's software; each person
// supplies their own. For the LeapPad2 the easiest source is LeapFrog's own
// program, LeapFrog Connect, which downloads the tablet's system software
// when a tablet is connected and keeps the packages in a cache folder.

// LeapFrogSupport is LeapFrog's own LeapPad2 page, where LeapFrog Connect is offered.
const LeapFrogSupport = "https://www.leapfrog.com/en-us/support/products/leappad2"

type job struct {
	mu      sync.Mutex
	running bool
	gen     int    // counts finished jobs
	what    string // what is happening now
	result  string // what came of it
	failed  bool
}

func (j *job) set(f func(*job)) { j.mu.Lock(); f(j); j.mu.Unlock() }
func (j *job) get() (running bool, what, result string, failed bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.running, j.what, j.result, j.failed
}

// run does slow work on another thread; the page shows its progress.
func (a *App) run(title string, fn func(say func(string)) (string, error)) {
	if r, _, _, _ := a.work.get(); r {
		return
	}
	a.work.set(func(j *job) { j.running, j.what, j.result, j.failed = true, title, "", false })
	go func() {
		defer func() {
			if r := recover(); r != nil {
				a.work.set(func(j *job) {
					j.running, j.result, j.failed = false, fmt.Sprint("Something went wrong: ", r), true
					a.logProblem(title, fmt.Sprint("internal error: ", r))
					j.gen++
				})
			}
		}()
		res, err := fn(func(s string) { a.work.set(func(j *job) { j.what = s }) })
		a.work.set(func(j *job) {
			j.running = false
			j.gen++
			if err != nil {
				j.result, j.failed = err.Error(), true
				a.logProblem(title, err.Error())
			} else {
				j.result = res
			}
		})
	}()
}

// pickFile and pickFolder show the platform's dialogs; the message of the
// last job goes first, so an old error is not taken for this choice's.
func (a *App) pickFile(title string, filters []string) string {
	if a.PickFile == nil {
		return ""
	}
	a.clearJobNote()
	return a.PickFile(title, filters)
}

func (a *App) pickFolder(title string) string {
	if a.PickFolder == nil {
		return ""
	}
	a.clearJobNote()
	return a.PickFolder(title)
}

func (a *App) clearJobNote() {
	if r, _, _, _ := a.work.get(); !r {
		a.work.set(func(j *job) { j.result, j.failed = "", false; j.gen++ })
	}
	a.fwErr = ""
}

// syncWork refreshes what the page shows after a job finished. Called on
// the window thread.
func (a *App) syncWork() {
	a.work.mu.Lock()
	gen := a.work.gen
	a.work.mu.Unlock()
	if gen != a.workSeen {
		a.workSeen = gen
		a.checkFirmware()
		a.clickFwAt = time.Time{}
		a.scanGames(true)
		a.drainDrops()
	}
}

func (a *App) workStamp() uint64 {
	r, what, res, _ := a.work.get()
	h := uint64(len(what))<<20 ^ uint64(len(res))<<4
	for _, c := range what {
		h = h*31 + uint64(c)
	}
	if r {
		h ^= 1
	}
	return h
}

// connectRoots are the folders searched for LeapFrog Connect's packages.
func connectRoots() []string {
	var roots []string
	add := func(p ...string) {
		if p[0] == "" {
			return
		}
		roots = append(roots, filepath.Join(p...))
	}
	if runtime.GOOS == "windows" {
		for _, env := range []string{"ProgramData", "LOCALAPPDATA", "APPDATA", "ProgramFiles", "ProgramFiles(x86)"} {
			if v := os.Getenv(env); v != "" {
				add(v, "LeapFrog")
			}
		}
		if home := os.Getenv("USERPROFILE"); home != "" {
			add(home, "Documents")
			add(home, "Downloads")
			add(home, "Desktop")
		}
	} else if home, _ := os.UserHomeDir(); home != "" {
		add(home)
	}
	return roots
}

func (a *App) findConnect() {
	a.run("Looking for LeapFrog Connect's downloads…", func(say func(string)) (string, error) {
		dirs := firmware.FindConnectCaches(connectRoots(), 4)
		if len(dirs) == 0 {
			return "", fmt.Errorf("LeapFrog Connect's downloads were not found on this PC. Install LeapFrog Connect from LeapFrog's site and update a LeapPad2 with it, or choose the folder yourself")
		}
		return a.importLeapPad(dirs[0], say)
	})
}

func (a *App) chooseLeapPadFolder() {
	if a.PickFolder == nil {
		return
	}
	if p := a.pickFolder("Choose a folder of LeapFrog packages, or a Hopper firmware folder"); p != "" {
		a.run("Reading the folder…", func(say func(string)) (string, error) { return a.importLeapPad(p, say) })
	}
}

func (a *App) chooseLeapPadFile() {
	if a.PickFile == nil {
		return
	}
	p := a.pickFile("Choose LeapFrog's Firmware-Base package, or a Hopper firmware zip", []string{"LeapFrog package or zip", "*.lfp;*.zip", "All files", "*.*"})
	if p != "" {
		a.run("Reading the file…", func(say func(string)) (string, error) { return a.importLeapPad(p, say) })
	}
}

// importLeapPad builds the LeapPad2 firmware folder from whatever the
// person pointed at.
func (a *App) importLeapPad(src string, say func(string)) (string, error) {
	if a.Sess != nil && !a.Sess.Upright() {
		return "", fmt.Errorf("turn the LeapPad2 off first")
	}
	st, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	dst := a.fwDir()
	switch {
	case st.IsDir() && firmware.IsHopperFirmware(src):
		say("Copying the firmware…")
		if err := firmware.CopyHopperFirmware(src, dst); err != nil {
			return "", err
		}
		return "LeapPad2 firmware copied.", nil
	case st.IsDir():
		rep, err := firmware.ImportConnectFolder(src, dst, say)
		if err != nil {
			return "", err
		}
		return "LeapPad2 firmware built from LeapFrog's packages. Built-in content: " + rep.String() + ".", nil
	case strings.EqualFold(filepath.Ext(src), ".lfp"):
		if !firmware.IsFirmwareBase(src) {
			return "", fmt.Errorf("this package is not LeapFrog's Firmware-Base. Choose the folder it is in instead, and Hopper finds the right one")
		}
		if err := firmware.ImportFirmwareBase(src, dst, say); err != nil {
			return "", err
		}
		return "LeapPad2 system software built. For the built-in apps, choose the whole folder of packages.", nil
	default:
		say("Reading the zip…")
		if err := firmware.ImportZip(src, dst); err != nil {
			return "", err
		}
		return "LeapPad2 firmware imported.", nil
	}
}

func (a *App) chooseClickBIOS() {
	if a.PickFile == nil {
		return
	}
	p := a.pickFile("Choose your ClickStart BIOS (an 8 MB .bin, or a .zip holding it)", []string{"ClickStart BIOS", "*.bin;*.zip", "All files", "*.*"})
	if p != "" {
		a.run("Checking the BIOS…", func(say func(string)) (string, error) { return a.addClickBIOS(p, say) })
	}
}

// addClickBIOS checks a ClickStart BIOS (a .bin or a zip) and copies it to
// Firmware\ClickStart.
func (a *App) addClickBIOS(p string, say func(string)) (string, error) {
	dir := filepath.Join(a.Dir, "Firmware", "ClickStart")
	tmp := filepath.Join(dir, ".check")
	os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	name := filepath.Base(p)
	if err := copyFile(p, filepath.Join(tmp, name)); err != nil {
		return "", err
	}
	if _, err := emu.FindClickBIOS(tmp); err != nil {
		return "", fmt.Errorf("%s is not a ClickStart BIOS Hopper can read", name)
	}
	if err := copyFile(p, filepath.Join(dir, name)); err != nil {
		return "", err
	}
	return "ClickStart BIOS added.", nil
}

// chooseVSmileROM adds a V.Smile (or, with motion, V.Smile Motion) system
// ROM: a 2 MB .bin or a zip holding it.
func (a *App) chooseVSmileROM(model int) {
	what, folder, mb, find := "V.Smile", "VSmile", 2, emu.FindVSmileBIOS
	switch model {
	case emu.VSmileMotion:
		what, folder = "V.Smile Motion", "VSmileMotion"
	case emu.VSmileBaby:
		what, folder, mb, find = "V.Smile Baby", "VSmileBaby", 8, emu.FindVSmileBabyBIOS
	}
	p := a.pickFile(fmt.Sprintf("Choose your %s system ROM (a %d MB .bin, or a .zip holding it)", what, mb), []string{what + " system ROM", "*.bin;*.zip", "All files", "*.*"})
	if p == "" {
		return
	}
	a.run("Checking the system ROM…", func(say func(string)) (string, error) {
		dir := filepath.Join(a.Dir, "Firmware", folder)
		tmp := filepath.Join(dir, ".check")
		os.RemoveAll(tmp)
		if err := os.MkdirAll(tmp, 0o755); err != nil {
			return "", err
		}
		defer os.RemoveAll(tmp)
		name := filepath.Base(p)
		if err := copyFile(p, filepath.Join(tmp, name)); err != nil {
			return "", err
		}
		if _, err := find(tmp); err != nil {
			return "", fmt.Errorf("%s is not a %s system ROM Hopper can read", name, what)
		}
		if err := copyFile(p, filepath.Join(dir, name)); err != nil {
			return "", err
		}
		return what + " system ROM added.", nil
	})
}

// mobigoBusy refuses firmware changes while a MobiGo runs.
func (a *App) mobigoBusy() error {
	if a.Sess != nil && a.Sess.IsMobiGo() {
		return fmt.Errorf("turn the MobiGo off first")
	}
	return nil
}

// chooseVReaderCard imports the V.Reader update card: an image of the SD
// card VTech's updater makes (it holds the kernel, the system's files and
// the key block the menu needs).
func (a *App) chooseVReaderCard() {
	p := a.pickFile("Choose your V.Reader update card image", []string{"Card images", "*.bin;*.img;*.raw", "All files", "*.*"})
	if p != "" {
		a.run("Checking the V.Reader card…", func(say func(string)) (string, error) { return a.addVReaderCard(p, say) })
	}
}

// addVReaderCard checks a V.Reader update card image and copies it to
// Firmware\VReader.
func (a *App) addVReaderCard(p string, say func(string)) (string, error) {
	if a.Sess != nil && a.Sess.IsVReader() {
		return "", fmt.Errorf("turn the V.Reader off first")
	}
	img, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	if len(img) < 32<<20 || len(img)%512 != 0 {
		for d := filepath.Dir(p); len(d) > 3; d = filepath.Dir(d) {
			if _, err := emu.IXLFirmware(d); err == nil {
				return "", fmt.Errorf("that file is part of the iXL's DeviceFiles: use \"Choose DeviceFiles folder…\" on the iXL card and choose the DeviceFiles folder")
			}
			if filepath.Dir(d) == d {
				break
			}
		}
		return "", fmt.Errorf("that file is %d bytes; a V.Reader card image is a whole SD card (32 MB or more)", len(img))
	}
	if err := emu.VReaderCardCheck(img); err != nil {
		return "", err
	}
	dst := filepath.Join(a.Dir, "Firmware", "VReader")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return "", err
	}
	say("Copying the card…")
	out := filepath.Join(dst, "vreader_card.img")
	if err := os.WriteFile(out+".tmp", img, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(out+".tmp", out); err != nil {
		return "", err
	}
	return "V.Reader card added.", nil
}

// chooseDidjDump imports the Didj's flash dump: the whole 256 MB chip with
// its spare bytes, as a NAND programmer reads it.
func (a *App) chooseDidjDump() {
	p := a.pickFile("Choose your Didj flash dump", []string{"Flash dumps", "*.bin;*.img;*.raw;*.nand", "All files", "*.*"})
	if p != "" {
		a.run("Checking the Didj flash dump…", func(say func(string)) (string, error) { return a.addDidjDump(p, say) })
	}
}

// addDidjDump checks a Didj flash dump and copies it to Firmware\Didj.
func (a *App) addDidjDump(p string, say func(string)) (string, error) {
	if a.Sess != nil && a.Sess.IsDidj() {
		return "", fmt.Errorf("turn the Didj off first")
	}
	fi, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if fi.Size() != 131072*2112 {
		return "", fmt.Errorf("that file is %d bytes; a Didj flash dump is 276,824,064 bytes (256 MB with the spare bytes)", fi.Size())
	}
	dst := filepath.Join(a.Dir, "Firmware", "Didj")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return "", err
	}
	say("Copying the dump…")
	img, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	out := filepath.Join(dst, filepath.Base(p))
	if err := os.WriteFile(out+".tmp", img, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(out+".tmp", out); err != nil {
		return "", err
	}
	return "Didj flash dump added.", nil
}

// chooseIXLFolder imports the iXL's DeviceFiles package (the folder with
// InitFirmware, InitNand1 and InitNand2), copying it to Firmware\iXL.
func (a *App) chooseIXLFolder() {
	if a.PickFolder == nil {
		return
	}
	p := a.pickFolder("Choose your iXL DeviceFiles folder (with InitFirmware, InitNand1 and InitNand2)")
	if p == "" {
		return
	}
	a.importIXL(p)
}

func (a *App) importIXL(p string) {
	a.run("Checking the iXL files…", func(say func(string)) (string, error) { return a.addIXL(p, say) })
}

// addIXL copies the iXL's DeviceFiles package to Firmware\iXL.
func (a *App) addIXL(p string, say func(string)) (string, error) {
	if a.Sess != nil && a.Sess.IsIXL() {
		return "", fmt.Errorf("turn the iXL off first")
	}
	src, err := emu.IXLFirmware(p)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(a.Dir, "Firmware", "iXL", "DeviceFiles")
	say("Copying the iXL files…")
	err = filepath.Walk(src, func(f string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, f)
		out := filepath.Join(dst, rel)
		if fi.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		if n := strings.ToLower(fi.Name()); n == "thumbs.db" || n == "desktop.ini" {
			return nil // Windows' own files, not the iXL's
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return fmt.Errorf("could not read %s: %w", rel, err)
		}
		if err := os.WriteFile(out, b, 0o644); err != nil {
			return fmt.Errorf("could not copy %s: %w", rel, err)
		}
		if got, err := os.Stat(out); err != nil || got.Size() != fi.Size() {
			return fmt.Errorf("%s did not copy whole; try again", rel)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return "iXL files added. Its titles come from the iXL PC discs: put their .iso or .bin images in Cartridges\\iXL.", nil
}

func (a *App) chooseMobiGo2Folder() {
	if a.PickFolder == nil {
		return
	}
	if p := a.pickFolder("Choose the folder with your MobiGo 2 firmware"); p != "" {
		a.importMobiGo2(p)
	}
}

func (a *App) chooseMobiGo2Zip() {
	if a.PickFile == nil {
		return
	}
	if p := a.pickFile("Choose a zip with your MobiGo 2 firmware", []string{"Zip files", "*.zip", "All files", "*.*"}); p != "" {
		a.importMobiGo2(p)
	}
}

func (a *App) importMobiGo2(src string) {
	a.run("Looking for the MobiGo 2 firmware…", func(say func(string)) (string, error) { return a.addMobiGo2(src, say) })
}

// addMobiGo2 copies the MobiGo 2's dumps (from a folder or zip).
func (a *App) addMobiGo2(src string, say func(string)) (string, error) {
	if err := a.mobigoBusy(); err != nil {
		return "", err
	}
	dst := filepath.Join(a.Dir, "Firmware", "MobiGo2")
	if err := firmware.ImportMobiGo2(src, dst, say); err != nil {
		return "", err
	}
	return "MobiGo 2 firmware added.", nil
}

func (a *App) chooseMobiGo1() {
	if a.PickFile == nil {
		return
	}
	p := a.pickFile("Choose your MobiGo system ROM (an 8 MB .bin, or a .zip holding it)", []string{"MobiGo ROM", "*.bin;*.zip", "All files", "*.*"})
	if p != "" {
		a.run("Checking the ROM…", func(say func(string)) (string, error) { return a.addMobiGo1(p, say) })
	}
}

// addMobiGo1 copies the MobiGo's system ROM.
func (a *App) addMobiGo1(p string, say func(string)) (string, error) {
	if err := a.mobigoBusy(); err != nil {
		return "", err
	}
	if err := firmware.ImportMobiGo1(p, filepath.Join(a.Dir, "Firmware", "MobiGo")); err != nil {
		return "", err
	}
	return "MobiGo ROM added.", nil
}

func (a *App) chooseGames() {
	if a.PickFolder == nil {
		return
	}
	p := a.pickFolder("Choose a folder with your cartridge files")
	if p == "" {
		return
	}
	a.run("Looking for cartridge files…", func(say func(string)) (string, error) {
		n := map[string]int{}
		var walk func(dir string, depth int) error
		walk = func(dir string, depth int) error {
			ents, err := os.ReadDir(dir)
			if err != nil {
				return err
			}
			for _, e := range ents {
				full := filepath.Join(dir, e.Name())
				if e.IsDir() {
					if depth < 3 {
						walk(full, depth+1)
					}
					continue
				}
				sys := cartSystem(full)
				if sys == "" {
					continue
				}
				dst := filepath.Join(a.Dir, "Cartridges", sys, e.Name())
				if _, err := os.Stat(dst); err == nil {
					continue // already there
				}
				say("Copying " + e.Name())
				if err := copyFile(full, dst); err != nil {
					return err
				}
				n[sys]++
				// box art with the same name comes along
				base := strings.TrimSuffix(full, filepath.Ext(full))
				for _, ext := range []string{".png", ".jpg", ".jpeg"} {
					if _, err := os.Stat(base + ext); err == nil {
						copyFile(base+ext, strings.TrimSuffix(dst, filepath.Ext(dst))+ext)
					}
				}
			}
			return nil
		}
		if err := walk(p, 0); err != nil {
			return "", err
		}
		if n["LeapPad2"]+n["ClickStart"]+n["MobiGo"]+n["VReader"] == 0 {
			return "No new cartridge files were found there.", nil
		}
		return fmt.Sprintf("Added %d LeapPad2, %d ClickStart, %d MobiGo and %d V.Reader cartridge files.", n["LeapPad2"], n["ClickStart"], n["MobiGo"], n["VReader"]), nil
	})
}

// cartSystem tells which console a cartridge file is for, or "".
func cartSystem(p string) string {
	ext := strings.ToLower(filepath.Ext(p))
	switch emu.GameBoyKind(p) {
	case ".gb":
		return "GB"
	case ".gbc":
		return "GBC"
	}
	if emu.GBACartOK(p) {
		return "GBA"
	}
	if emu.FlashOK(p) {
		return "Flash"
	}
	if ext != ".bin" && ext != ".zip" {
		return ""
	}
	if ext == ".bin" && emu.InnoTabCartOK(p) {
		return "InnoTab"
	}
	if ext == ".bin" && emu.VReaderCartLooksRight(p) {
		return "VReader"
	}
	if ext == ".bin" {
		if _, err := emu.ReadCartInfo(p); err == nil {
			return "LeapPad2"
		}
	}
	st, err := os.Stat(p)
	if err != nil || st.Size() > 16<<20 || st.Size() < 64<<10 {
		return ""
	}
	if ext == ".bin" && smartvHeader(p) {
		return "SmarTV"
	}
	if _, err := emu.ClickCartTitle(p); err == nil {
		return "ClickStart"
	}
	if ext == ".bin" && emu.MobiGoCartOK(p) {
		return "MobiGo"
	}
	return "ClickStart"
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// drawSetup is the Set up page.
func (a *App) drawSetup(c *Canvas, x, y, w int) {
	sub := "Hopper runs each console's own system software and your own cartridges. It comes with none of LeapFrog's or VTech's software: you add it once."
	if cs, _ := emu.SystemByID("clickstart"); !a.fwOK && !a.systemReady(cs) {
		sub = "Welcome! " + sub
	}
	top := y
	y = a.heading(c, x, y, w, "Set up", sub)
	w = min(w, a.px(860))
	running, what, result, failed := a.work.get()
	// Games: two buttons at the top right, beside the title.
	{
		l1, l2 := "Add games from a folder…", "Open games folder"
		w1, w2 := a.F.Strong.Width(l1)+a.px(36), a.F.Strong.Width(l2)+a.px(36)
		bx := x + w - w1 - w2 - a.px(10)
		add := a.chooseGames
		if running {
			add = func() {}
		}
		a.button(c, bx, top, w1, l1, false, add)
		a.button(c, bx+w1+a.px(10), top, w2, l2, false, func() {
			if a.OpenFolder != nil {
				a.OpenFolder(filepath.Join(a.Dir, "Cartridges"))
			}
		})
	}
	type btn = struct {
		label string
		fn    func()
	}
	// card draws one card at (cx, y) and returns its height; minH evens up
	// cards side by side.
	// buttonRows splits a card's buttons into the rows that fit its width.
	buttonRows := func(cw int, buttons []btn) [][]btn {
		var rows [][]btn
		used := 0
		for _, b := range buttons {
			bw := a.F.Strong.Width(b.label) + a.px(36)
			if len(rows) == 0 || used+bw > cw-a.px(40) {
				rows = append(rows, nil)
				used = 0
			}
			rows[len(rows)-1] = append(rows[len(rows)-1], b)
			used += bw + a.px(10)
		}
		return rows
	}
	rowsH := func(cw int, buttons []btn) int {
		return max(0, len(buttonRows(cw, buttons))-1) * a.px(48)
	}
	card := func(cx, cw, minH int, title string, ok bool, status, body string, buttons []btn) int {
		textW := cw - a.px(40)
		lines := a.measure(a.F.Small, textW, body)
		extra := rowsH(cw, buttons)
		h := max(minH, a.px(50)+lines*(a.F.Small.Height()+a.px(3))+a.px(12)+a.px(38)+a.px(18)+extra)
		c.Outline(cx, y, cw, h, a.px(12), 1, cLine, cCard)
		dot := cClay
		if ok {
			dot = cLeaf
		}
		c.RoundRect(cx+a.px(20), y+a.px(22), a.px(10), a.px(10), a.px(5), dot)
		c.Text(a.F.Strong, cx+a.px(40), y+a.px(16), title, cInk)
		sx := cx + a.px(40) + a.F.Strong.Width(title) + a.px(14)
		c.Text(a.F.Small, sx, y+a.px(19), status, cMuted)
		a.info(c, sx+a.F.Small.Width(status)+a.px(10), y+a.px(16), "setup:"+title)
		a.wrap(c, a.F.Small, cx+a.px(20), y+a.px(48), textW, body, cMuted)
		by := y + h - a.px(38) - a.px(18) - extra
		i := 0
		for _, row := range buttonRows(cw, buttons) {
			bx := cx + a.px(20)
			for _, b := range row {
				fn := b.fn
				if running {
					fn = func() {}
				}
				bx += a.button(c, bx, by, 0, b.label, i == 0 && !ok, fn) + a.px(10)
				i++
			}
			by += a.px(48)
		}
		return h
	}
	measureCard := func(cw int, body string, buttons []btn) int {
		return a.px(50) + a.measure(a.F.Small, cw-a.px(40), body)*(a.F.Small.Height()+a.px(3)) + a.px(12) + a.px(38) + a.px(18) + rowsH(cw, buttons)
	}

	y += a.drawDropArea(c, x, y, w, running) + a.px(14)

	lpStatus, lpOK := "not set up yet", a.fwOK
	if a.fwOK {
		lpStatus = "ready"
		if _, err := os.Stat(filepath.Join(a.fwDir(), "bulk-content.tar.gz")); err != nil {
			// without the language pack and built-in apps a new tablet
			// stops at its "Download LeapFrog Connect" screen
			lpStatus, lpOK = "system only: add Connect's downloads", false
		}
	}
	y += card(x, w, 0, "LeapPad2", lpOK, lpStatus,
		"LeapFrog Connect, LeapFrog's own program for the tablet, downloads the LeapPad2's system software when a tablet is plugged in. "+
			"Hopper builds its firmware from those downloads: install LeapFrog Connect, update a LeapPad2 with it, then press Find. "+
			"A firmware folder or zip from an earlier Hopper works too.",
		[]btn{{"Find Connect's downloads", a.findConnect}, {"Choose folder…", a.chooseLeapPadFolder}, {"Choose file…", a.chooseLeapPadFile},
			{"Get LeapFrog Connect", func() {
				if a.OpenURL != nil {
					a.OpenURL(LeapFrogSupport)
				}
			}}}) + a.px(14)

	gap := a.px(14)
	third := (w - 2*gap) / 3
	st := func(ok bool) string {
		if ok {
			return "ready"
		}
		return "not set up yet"
	}
	sysOK := func(id string) bool { sys, _ := emu.SystemByID(id); return a.systemReady(sys) }
	csOK, m2OK, m1OK := sysOK("clickstart"), sysOK("mobigo2"), sysOK("mobigo")
	csBody := "Its built-in software (BIOS) comes from the console itself; LeapFrog offers no download. Choose your dump: an 8 MB .bin or a .zip holding it."
	m2Body := "Needs your MobiGo 2's 128 KB internal ROM, 2 MB SPI flash and 132 MB NAND flash. Choose a folder or zip holding them; Hopper finds each by its size."
	m1Body := "Needs your MobiGo's 8 MB system ROM: a .bin, or a .zip holding it. Cartridges are shared with the MobiGo 2."
	csBtns := []btn{{"Choose BIOS file…", a.chooseClickBIOS}}
	m2Btns := []btn{{"Folder…", a.chooseMobiGo2Folder}, {"Zip…", a.chooseMobiGo2Zip}, {"Child's name…", a.editMobiGoName}}
	hh := max(measureCard(third, csBody, csBtns), measureCard(third, m2Body, m2Btns), measureCard(third, m1Body, nil))
	card(x, third, hh, "ClickStart", csOK, st(csOK), csBody, csBtns)
	card(x+third+gap, third, hh, "MobiGo 2", m2OK, st(m2OK), m2Body, m2Btns)
	card(x+2*(third+gap), third, hh, "MobiGo", m1OK, st(m1OK), m1Body, []btn{{"Choose ROM file…", a.chooseMobiGo1}})
	y += hh + gap
	vrSys, _ := emu.SystemByID("vreader")
	vrOK := a.systemReady(vrSys)
	y += card(x, w, 0, "V.Reader", vrOK, st(vrOK),
		"Needs an image of your V.Reader update card (the SD card VTech's updater writes). Hopper starts the console from it and keeps its own copy in Storage\\VReader, so your names and settings stay.",
		[]btn{{"Choose card image…", a.chooseVReaderCard}}) + gap
	djSys, _ := emu.SystemByID("didj")
	djOK := a.systemReady(djSys)
	y += card(x, w, 0, "Didj", djOK, st(djOK),
		"Needs a dump of your Didj's flash chip (256 MB with spare bytes: 276,824,064 bytes). Hopper starts LeapFrog's own system from it and keeps its own copy in Storage\\Didj, so profiles and progress stay.",
		[]btn{{"Choose flash dump…", a.chooseDidjDump}}) + gap
	exSys, _ := emu.SystemByID("explorer")
	exOK := a.systemReady(exSys)
	exSt := st(exOK)
	if exOK {
		if a.explorerLightning() {
			exSt = "ready, with Lightning"
		} else {
			exSt = "ready, without Lightning"
		}
	}
	y += card(x, w, 0, "Leapster Explorer", exOK, exSt,
		"Needs the packages LeapFrog Connect downloads for the Leapster Explorer: Firmware Base.lfp, Firmware Bulk Empty.lfp and the language packs (Language Pack.lf2 and Language Pack EN.lf2). Choose the folder that holds them. Hopper builds the console's memory from them on first start and keeps it in Storage\\LeapsterExplorer. "+
			"Many games also need LeapFrog's Lightning libraries: the Didj's package of them (DIDJ-0x000E000B, from the Didj's LeapFrog Connect downloads) works. Put it with the others or in Firmware\\Didj, or drop it on Hopper.",
		[]btn{{"Choose folder…", a.chooseExplorerFolder}}) + gap
	ixSys, _ := emu.SystemByID("ixl")
	ixOK := a.systemReady(ixSys)
	y += card(x, w, 0, "iXL", ixOK, st(ixOK),
		"Needs Fisher-Price's iXL DeviceFiles package (the folder with InitFirmware, InitNand1 and InitNand2). Hopper keeps the console's memory in Storage\\iXL. Titles install from the iXL PC discs in Cartridges\\iXL the first time you start one; pictures and MP3s in its Photos and Music folders join the photo album and music player.",
		[]btn{{"Choose DeviceFiles folder…", a.chooseIXLFolder}, {"Child's name…", a.editIXLName}}) + gap
	vsSys, _ := emu.SystemByID("vsmile")
	vmSys, _ := emu.SystemByID("vsmilemotion")
	vbSys, _ := emu.SystemByID("vsmilebaby")
	vsOK, vmOK, vbOK := a.systemReady(vsSys), a.systemReady(vmSys), a.systemReady(vbSys)
	vsSt := "V.Smile " + st(vsOK) + ", Motion " + st(vmOK) + ", Baby " + st(vbOK)
	y += card(x, w, 0, "V.Smile, V.Smile Motion and V.Smile Baby", vsOK || vmOK || vbOK, vsSt,
		"Each needs its own system ROM, read from the console's chip: a .bin, or a .zip holding it (2 MB for the V.Smile and V.Smile Motion, which share Cartridges\\VSmile; 8 MB for the V.Smile Baby, whose cartridges go in Cartridges\\VSmileBaby).",
		[]btn{{"V.Smile ROM…", func() { a.chooseVSmileROM(emu.VSmile) }}, {"V.Smile Motion ROM…", func() { a.chooseVSmileROM(emu.VSmileMotion) }},
			{"V.Smile Baby ROM…", func() { a.chooseVSmileROM(emu.VSmileBaby) }}}) + gap
	itSys, _ := emu.SystemByID("innotab2")
	itOK := a.systemReady(itSys)
	y += card(x, w, 0, "InnoTab 2", itOK, st(itOK),
		"Needs a dump of your InnoTab 2's built-in memory (userdata.bin, about 2 GB), and the chip's registers (ecsd_csd.bin) if you have them. Hopper never changes the dump: what the tablet writes (profiles, settings) is kept in Storage\\InnoTab2.",
		[]btn{{"Choose dump…", a.chooseInnoTab}}) + gap
	if a.ixlName.on {
		y += a.drawIXLName(c, x, y, w) + gap
	}

	// what the last job did, between the cards and Updates
	msg, col := "", Color(cInk)
	switch {
	case running:
		msg = what
	case result != "":
		msg = result
		if failed {
			col = cClay
		}
	case a.fwErr != "":
		msg, col = a.fwErr, cClay
	}
	if msg != "" {
		y = a.wrap(c, a.F.Body, x, y, w, msg, col) + a.px(10)
	}
	a.drawUpdates(c, x, y, w)
}

// measure counts the lines wrap would use.
func (a *App) measure(f *Font, w int, s string) int {
	n, line := 0, ""
	for _, word := range strings.Fields(s) {
		try := word
		if line != "" {
			try = line + " " + word
		}
		if f.Width(try) > w && line != "" {
			n++
			line = word
		} else {
			line = try
		}
	}
	if line != "" {
		n++
	}
	return n
}

// dropSetup takes a file or folder dropped on Hopper: firmware or a game
// is added for the console it belongs to, and Set up shows the outcome. It
// reports false for pictures, which belong to the Games page.
func (a *App) dropSetup(path string) bool {
	if isPicture(path) {
		return false
	}
	a.dropAdd(path)
	a.SetPage(pgFirmware)
	return true
}

func isPicture(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".png", ".jpg", ".jpeg":
		return true
	}
	return false
}

// drawDropArea is the box at the top of Set up that takes dropped firmware
// and games; its buttons choose a file or folder the same way.
func (a *App) drawDropArea(c *Canvas, x, y, w int, running bool) int {
	body := "Drop a file or folder here, or anywhere in Hopper, and it works out which console it is for: " +
		"LeapFrog Connect's packages, a ClickStart BIOS, MobiGo and MobiGo 2 dumps, a V.Reader card image, a Didj flash dump, the iXL's DeviceFiles or an InnoTab 2 memory dump. " +
		"Cartridge files, iXL discs and V.Flash disc images go to the console's games; a .7z archive is unpacked first."
	textW := w - a.px(40)
	lines := a.measure(a.F.Small, textW, body)
	h := a.px(48) + lines*(a.F.Small.Height()+a.px(3)) + a.px(12) + a.px(38) + a.px(18)
	c.RoundRect(x, y, w, h, a.px(12), cDeep)
	// a dashed edge says "drop here"
	t, dash, gap := max(1, a.px(2)), a.px(9), a.px(6)
	r := a.px(12)
	for dx := x + r; dx < x+w-r; dx += dash + gap {
		l := min(dash, x+w-r-dx)
		c.Fill(dx, y, l, t, cMuted)
		c.Fill(dx, y+h-t, l, t, cMuted)
	}
	for dy := y + r; dy < y+h-r; dy += dash + gap {
		l := min(dash, y+h-r-dy)
		c.Fill(x, dy, t, l, cMuted)
		c.Fill(x+w-t, dy, t, l, cMuted)
	}
	c.Text(a.F.Strong, x+a.px(20), y+a.px(16), "Drop firmware or games here", cInk)
	a.wrap(c, a.F.Small, x+a.px(20), y+a.px(46), textW, body, cMuted)
	bx, by := x+a.px(20), y+h-a.px(38)-a.px(18)
	pickFile := func() {
		if p := a.pickFile("Choose firmware or a game file", []string{"All files", "*.*"}); p != "" {
			a.dropAdd(p)
		}
	}
	pickFolder := func() {
		if p := a.pickFolder("Choose a folder with firmware or games"); p != "" {
			a.dropAdd(p)
		}
	}
	if running || a.PickFile == nil {
		pickFile = func() {}
	}
	if running || a.PickFolder == nil {
		pickFolder = func() {}
	}
	bx += a.button(c, bx, by, 0, "Choose file…", false, pickFile) + a.px(10)
	a.button(c, bx, by, 0, "Choose folder…", false, pickFolder)
	return h
}

// chooseInnoTab imports the InnoTab 2's memory dump (userdata.bin, about
// 2 GB), with the chip's registers (ecsd_csd.bin) when they are beside it.
func (a *App) chooseInnoTab() {
	p := a.pickFile("Choose your InnoTab 2 memory dump (userdata.bin)", []string{"Memory dumps", "*.bin;*.img", "All files", "*.*"})
	if p != "" {
		a.run("Checking the InnoTab dump…", func(say func(string)) (string, error) { return a.addInnoTab(p, say) })
	}
}

// addInnoTab copies an InnoTab 2 memory dump (a file, or the folder it is
// in) to Firmware\InnoTab2, with ecsd_csd.bin from beside it.
func (a *App) addInnoTab(p string, say func(string)) (string, error) {
	if a.Sess != nil && a.Sess.IsInnoTab() {
		return "", fmt.Errorf("turn the InnoTab 2 off first")
	}
	src := p
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		src = ""
		walkFiles(p, 2, func(f string, size int64) {
			if src == "" && size >= 256<<20 && emu.InnoTabDumpOK(f) {
				src = f
			}
		})
		if src == "" {
			return "", fmt.Errorf("no InnoTab 2 memory dump in %s", filepath.Base(p))
		}
	}
	if !emu.InnoTabDumpOK(src) {
		return "", fmt.Errorf("%s is not an InnoTab 2 memory dump (it starts with a partition table and VTech's SDMM header)", filepath.Base(src))
	}
	dst := filepath.Join(a.Dir, "Firmware", "InnoTab2")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return "", err
	}
	// one dump at a time: an older one goes
	if old, _, err := emu.InnoTabFirmware(dst); err == nil && filepath.Base(old) != "userdata.bin" {
		os.Remove(old)
	}
	if err := copyWithProgress(src, filepath.Join(dst, "userdata.bin"), "Copying the InnoTab dump", say); err != nil {
		return "", err
	}
	msg := "InnoTab 2 dump added."
	if regs := filepath.Join(filepath.Dir(src), "ecsd_csd.bin"); fileSize(regs) == 544 {
		if err := copyFile(regs, filepath.Join(dst, "ecsd_csd.bin")); err == nil {
			msg = "InnoTab 2 dump and chip registers added."
		}
	}
	return msg, nil
}

// addInnoTabRegs copies the eMMC chip's registers (ecsd_csd.bin, 544 bytes).
func (a *App) addInnoTabRegs(p string) (string, error) {
	if err := copyFile(p, filepath.Join(a.Dir, "Firmware", "InnoTab2", "ecsd_csd.bin")); err != nil {
		return "", err
	}
	return "InnoTab 2 chip registers added.", nil
}

func fileSize(p string) int64 {
	fi, err := os.Stat(p)
	if err != nil {
		return -1
	}
	return fi.Size()
}

// copyWithProgress copies a large file, saying how far it has got.
func copyWithProgress(src, dst, what string, say func(string)) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	buf := make([]byte, 4<<20)
	var done int64
	for {
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				out.Close()
				os.Remove(tmp)
				return err
			}
			done += int64(n)
			if say != nil && fi.Size() > 0 {
				say(fmt.Sprintf("%s… %d%%", what, done*100/fi.Size()))
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			os.Remove(tmp)
			return rerr
		}
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// smartvHeader reports whether a ROM starts with the SmarTV Adventures
// build stamp (chksum:... body:"SPG288_FLASH").
func smartvHeader(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 96)
	n, _ := io.ReadFull(f, b)
	h := string(b[:n])
	return strings.HasPrefix(h, "chksum:") && strings.Contains(h, `body:"SPG28`)
}
