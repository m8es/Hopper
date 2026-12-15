package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/dump"
	"leapemu/emu"
)

// The Dump page: copying games and system software from the owner's own
// consoles over USB. Each console says how in emu.Systems (Dump); the
// consoles that can be read have their buttons here.

func (a *App) dumpActions(sys emu.System) []struct {
	label string
	fn    func()
} {
	type act = struct {
		label string
		fn    func()
	}
	switch sys.ID {
	case "leappad2":
		return []act{{"Copy the cartridge", a.dumpLeapPadCart}, {"Copy the system software", a.dumpLeapPadFirmware}}
	case "mobigo2":
		return []act{{"Put the copier on the MobiGo", a.mobiGoCopier(dump.MobiGoInstall)}, {"Bring in the cartridge", a.mobiGoCopier(dump.MobiGoFetch)}, {"Put the MobiGo back as it was", a.mobiGoCopier(dump.MobiGoRestore)}}
	case "vreader":
		// Over USB the V.Reader offers only its own memory, never the
		// cartridge. Hopper's dumper card (built from the owner's own update
		// card, run by the console from the SD card at power-on) copies
		// books onto the card and installs nothing.
		// vrdump (1Cadio's, downloaded by the owner) boots the same way and
		// is known to work on a real V.Reader: offered as the other way.
		// The card image (VTech's loaders kept at its start) is started
		// from by the boot ROM itself; the files alone only by consoles
		// whose own loader looks at the card (the owner's did not).
		return []act{{"Make the dumper card image", a.makeVReaderDumperImage}, {"Bring in books from the SD card", a.importVReaderCopies}, {"Put the dumper files on an SD card", a.makeVReaderDumperCard}, {"Put vrdump on the SD card", a.makeVrdumpCard}}
	}
	return nil
}

func (a *App) dumpLeapPadCart() {
	sys, _ := emu.SystemByID("leappad2")
	dir := a.cartDirOf(sys)
	a.run("Looking for the tablet…", func(say func(string)) (string, error) {
		path, err := dump.DumpTabletCartridge(dir, say)
		if err != nil {
			return "", err
		}
		name := filepath.Base(path)
		if info, err := emu.ReadCartInfo(path); err == nil && info.Title != "" {
			if p := uniquePath(dir, safeFileName(info.Title), ".bin"); os.Rename(path, p) == nil {
				name = filepath.Base(p)
			}
		}
		return "Cartridge copied: " + name + " is in your games.", nil
	})
}

func (a *App) dumpLeapPadFirmware() {
	if a.Sess != nil && a.runSys == "leappad2" {
		a.toast("Turn the emulated LeapPad2 off first")
		return
	}
	dir := a.fwDir()
	a.run("Looking for the tablet…", func(say func(string)) (string, error) {
		// into a folder of its own first, so a failed copy leaves the
		// firmware in use untouched
		tmp := dir + ".dump"
		os.RemoveAll(tmp)
		res, err := dump.DumpTabletFirmware(tmp, say)
		if err != nil {
			os.RemoveAll(tmp)
			return "", err
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		for _, n := range []string{"kernel.uImage", "rootfs.tar.gz", "bulk-content.tar.gz"} {
			if _, err := os.Stat(filepath.Join(tmp, n)); err == nil {
				os.Remove(filepath.Join(dir, n))
				if err := os.Rename(filepath.Join(tmp, n), filepath.Join(dir, n)); err != nil {
					return "", err
				}
			}
		}
		os.RemoveAll(tmp)
		return res, nil
	})
}

func (a *App) makeVReaderHelperCard() {
	sys, _ := emu.SystemByID("vreader")
	src, err := emu.VReaderFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
	if err != nil {
		a.fail("making the V.Reader helper card", "Set up the V.Reader first (Set up page): Hopper makes the helper card from VTech's update card image. "+err.Error())
		return
	}
	outDir := filepath.Join(a.Dir, "Dump")
	a.run("Making the helper card…", func(say func(string)) (string, error) {
		img, err := os.ReadFile(src)
		if err != nil {
			return "", err
		}
		if err := emu.BuildVReaderHelperCard(img); err != nil {
			return "", err
		}
		os.MkdirAll(outDir, 0o755)
		out := filepath.Join(outDir, "V.Reader helper card.img")
		if err := os.WriteFile(out+".tmp", img, 0o644); err != nil {
			return "", err
		}
		if err := os.Rename(out+".tmp", out); err != nil {
			return "", err
		}
		if a.OpenFolder != nil {
			a.OpenFolder(outDir)
		}
		return "Made \"V.Reader helper card.img\" in Hopper's Dump folder (now open). Write it onto an SD card with a disk-image writer, then follow the steps in the note (i) next to V.Reader.", nil
	})
}

// makeVReaderDumperImage makes "V.Reader dumper card.img" in the Dump
// folder, for a disk-image writer to put on an SD card.
func (a *App) makeVReaderDumperImage() {
	sys, _ := emu.SystemByID("vreader")
	src, err := emu.VReaderFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
	if err != nil {
		a.fail("making the V.Reader dumper card image", "Set up the V.Reader first (Set up page): Hopper makes the dumper from VTech's update card image. "+err.Error())
		return
	}
	outDir := filepath.Join(a.Dir, "Dump")
	a.run("Making the dumper card image…", func(say func(string)) (string, error) {
		card, err := os.ReadFile(src)
		if err != nil {
			return "", err
		}
		img, err := emu.VReaderDumperCardImage(card)
		if err != nil {
			return "", err
		}
		os.MkdirAll(outDir, 0o755)
		out := filepath.Join(outDir, "V.Reader dumper card.img")
		if err := os.WriteFile(out+".tmp", img, 0o644); err != nil {
			return "", err
		}
		if err := os.Rename(out+".tmp", out); err != nil {
			return "", err
		}
		if a.OpenFolder != nil {
			a.OpenFolder(outDir)
		}
		return "Made \"V.Reader dumper card.img\" (256 MB) in Hopper's Dump folder (now open). Take the SD card out of the V.Reader, put it in a card reader on the PC and write the image onto it with balenaEtcher or Rufus (this erases the card; never pick a drive named \"vtech\", and never write it while the card is in the V.Reader), then: V.Reader off and unplugged, card in, switch on; \"HOPPER DUMPER READY\" shows at the top. Put a book in and wait for DONE. Then put the card in the PC and press \"Bring in books from the SD card\". The note (i) has the details.", nil
	})
}

// makeVrdumpCard copies the owner's vrdump download onto an SD card.
// Hopper does not carry vrdump (its SDBoot.bin holds VTech's kernel).
func (a *App) makeVrdumpCard() {
	src := a.pickFile("Choose the vrdump download (vrdump-main.zip from github.com/1Cadio/vrdump)", []string{"vrdump download (*.zip, SDBoot.bin, override)", "*.zip;*.bin;override", "All files", "*.*"})
	if src == "" {
		return
	}
	files, err := dump.ReadVrdump(src)
	if err != nil {
		a.fail("reading vrdump", err.Error())
		return
	}
	card := a.pickFolder("Choose the SD card (FAT or FAT32) to put vrdump on")
	if card == "" {
		return
	}
	a.run("Putting vrdump on the SD card…", func(say func(string)) (string, error) {
		if err := dump.WriteVrdumpCard(files, card); err != nil {
			return "", err
		}
		v := files.Version()
		if v == "" {
			v = "?"
		}
		return fmt.Sprintf("vrdump %s is on %s. Eject the card, then: V.Reader off, card in, switch on, wait for \"VRDUMP %s READY\" at the top, put a book in and wait for DONE. Then bring the copies in here. Read the note (i) for the details.", v, card, v), nil
	})
}

// mobiGoCopier runs one step of the MobiGo 2 cartridge copier over USB.
func (a *App) mobiGoCopier(action dump.MobiGoAction) func() {
	return func() {
		sys, _ := emu.SystemByID("mobigo2")
		cartDir := a.cartDirOf(sys)
		stateDir := filepath.Join(a.Dir, "Dump", "MobiGo2")
		title := map[dump.MobiGoAction]string{dump.MobiGoInstall: "Looking for the MobiGo…", dump.MobiGoFetch: "Looking for the MobiGo…", dump.MobiGoRestore: "Looking for the MobiGo…"}[action]
		a.run(title, func(say func(string)) (string, error) {
			msg, err := dump.MobiGoUSB(action, stateDir, cartDir, say)
			if err != nil {
				return "", err
			}
			if action == dump.MobiGoFetch {
				a.gamesAt = time.Time{}
				return "The cartridge is in your games (" + filepath.Base(msg) + ") and the MobiGo has its own game back. Rename the file to the game's title if you like.", nil
			}
			return msg, nil
		})
	}
}

// makeVReaderDumperCard builds the dumper from the V.Reader update card
// image (Set up page) and puts it on the SD card in the PC.
func (a *App) makeVReaderDumperCard() {
	sys, _ := emu.SystemByID("vreader")
	src, err := emu.VReaderFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
	if err != nil {
		a.fail("making the V.Reader dumper card", "Set up the V.Reader first (Set up page): Hopper makes the dumper from VTech's update card image. "+err.Error())
		return
	}
	cards, err := dump.SDCards()
	if err != nil {
		a.fail("making the V.Reader dumper card", err.Error())
		return
	}
	var card string
	switch len(cards) {
	case 0:
		a.fail("making the V.Reader dumper card", "Put an SD card in the PC first (FAT or FAT32, a few hundred MB free). Nothing on it is erased.")
		return
	case 1:
		card = cards[0]
	default:
		if card = a.pickFolder("Choose the SD card for the V.Reader dumper"); card == "" {
			return
		}
	}
	a.run("Making the dumper card on "+card+"…", func(say func(string)) (string, error) {
		img, err := os.ReadFile(src)
		if err != nil {
			return "", err
		}
		boot, err := emu.VReaderDumperBoot(img)
		if err != nil {
			return "", err
		}
		if err := dump.WriteVReaderDumperCard(boot, card); err != nil {
			return "", err
		}
		return "The dumper card is ready (" + card + "). Eject it, then: V.Reader off, card in, switch on. \"HOPPER DUMPER READY\" shows at the top of the screen. Put a book in and wait for DONE; swap books for more. Then put the card back in the PC and press \"Bring in books from the SD card\".", nil
	})
}

func (a *App) importVReaderCopies() {
	dump.VReaderBookName = emu.VReaderCartTitle
	sys, _ := emu.SystemByID("vreader")
	dir := a.cartDirOf(sys)
	a.run("Looking for the SD card…", func(say func(string)) (string, error) {
		made, notes, err := dump.ImportVReaderCopies(dir, say)
		if err != nil {
			return "", err
		}
		a.gamesAt = time.Time{}
		var msg string
		if len(made) == 1 {
			msg = "Brought in " + strings.TrimSuffix(filepath.Base(made[0]), ".bin") + ": it is in your games."
		} else {
			msg = fmt.Sprintf("Brought in %d books: they are in your games.", len(made))
		}
		if len(notes) > 0 {
			msg += " Note: " + strings.Join(notes, "; ") + "."
		}
		return msg, nil
	})
}

// vflashDiscText describes copying V.Flash and V.Smile Pro discs.
const vflashDiscText = "V.Flash and V.Smile Pro games are CDs, and any PC CD or DVD drive reads them: put the disc in the drive and click \"Copy the disc\". Hopper makes a BIN/CUE copy (the same file a raw-reading disc tool makes) in Cartridges\\VFlash. Then start it from the games."

// copyVFlashDisc copies the V.Flash disc in the first CD drive that holds
// one.
func (a *App) copyVFlashDisc() {
	dir := filepath.Join(a.Dir, "Cartridges", "VFlash")
	a.run("Looking for a disc…", func(say func(string)) (string, error) {
		drives, err := dump.CDDrives()
		if err != nil {
			return "", err
		}
		if len(drives) == 0 {
			return "", fmt.Errorf("this PC has no CD or DVD drive. A USB CD drive works too")
		}
		var why []string
		for _, dr := range drives {
			d, err := dump.OpenDisc(dr.Path)
			if err != nil {
				why = append(why, dr.Name+" "+err.Error())
				continue
			}
			info, err := dump.ReadDiscInfo(d, d.Sectors)
			if err != nil {
				d.Close()
				why = append(why, dr.Name+" "+err.Error())
				continue
			}
			if !info.VFlash {
				d.Close()
				why = append(why, dr.Name+" holds a data disc that is not a V.Flash or V.Smile Pro disc")
				continue
			}
			name := "V.Flash disc"
			if v := safeFileName(info.Volume); v != "Cartridge" && v != "" {
				name += " " + v
			}
			name = strings.TrimSuffix(filepath.Base(uniquePath(dir, name, ".bin")), ".bin")
			start := time.Now()
			bin, err := dump.WriteDiscImage(d, d.Sectors, dir, name, func(done, total int64) {
				left := ""
				if el := time.Since(start); done > 0 && el > 3*time.Second {
					rest := time.Duration(float64(el) * float64(total-done) / float64(done))
					left = fmt.Sprintf(", about %d min left", int(rest.Minutes())+1)
				}
				say(fmt.Sprintf("Copying the disc in %s: %d%%%s…", dr.Name, done*100/total, left))
			})
			d.Close()
			if err != nil {
				return "", err
			}
			msg := "Disc copied: " + filepath.Base(bin) + " (with its .cue) is in Cartridges\\VFlash. Rename both files to the game's title if you like (and the file name inside the .cue)."
			if d.Tracks > 1 {
				msg += fmt.Sprintf(" Note: the disc has %d tracks and only the first (the game's data) was copied.", d.Tracks)
			}
			return msg, nil
		}
		return "", fmt.Errorf("no V.Flash disc found: %s", strings.Join(why, "; "))
	})
}

func (a *App) dumpVReaderCart() {
	sys, _ := emu.SystemByID("vreader")
	dir := a.cartDirOf(sys)
	a.run("Looking for the V.Reader's cartridge drive…", func(say func(string)) (string, error) {
		path, err := dump.DumpVReaderCartridge(dir, say)
		if err != nil {
			return "", err
		}
		return "Cartridge copied: " + filepath.Base(path) + " is in your games. Rename the file to the book's title if you like.", nil
	})
}

// safeFileName drops the characters Windows does not allow in file names.
func safeFileName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return -1
		}
		return r
	}, s)
	s = strings.TrimRight(strings.TrimSpace(s), ". ")
	if s == "" {
		s = "Cartridge"
	}
	return s
}

// uniquePath is dir\name.ext, or with (2), (3)... if that exists.
func uniquePath(dir, name, ext string) string {
	p := filepath.Join(dir, name+ext)
	for i := 2; ; i++ {
		if _, err := os.Stat(p); err != nil {
			return p
		}
		p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", name, i, ext))
	}
}

func (a *App) drawDump(c *Canvas, x, y, w int) {
	y = a.heading(c, x, y, w, "Dump", "Copy your own cartridges, discs and consoles' software into Hopper. Nothing is taken apart: the console itself (or the PC's disc drive) does the reading.")
	w = min(w, a.px(860))
	running, what, result, failed := a.work.get()
	msg, col := "", Color(cInk)
	switch {
	case running:
		msg = what
	case result != "":
		msg = result
		if failed {
			col = cClay
		}
	}
	if msg != "" {
		y = a.wrap(c, a.F.Body, x, y, w, msg, col) + a.px(10)
	}
	// consoles that can be copied from first
	var order []emu.System
	for _, ready := range []bool{true, false} {
		for _, sys := range emu.Systems {
			if sys.Dump != "" && (len(a.dumpActions(sys)) != 0) == ready {
				order = append(order, sys)
			}
		}
	}
	// V.Flash discs: read by the PC's own drive, not through a console
	{
		pad := a.px(20)
		title := "V.Flash and V.Smile Pro discs"
		lines := a.measure(a.F.Small, w-2*pad, vflashDiscText)
		h := a.px(46) + lines*(a.F.Small.Height()+a.px(3)) + a.px(14) + a.px(46)
		c.Outline(x, y, w, h, a.px(12), 1, cLine, cCard)
		c.Text(a.F.Strong, x+pad, y+a.px(16), title, cInk)
		c.Text(a.F.Small, x+pad+a.F.Strong.Width(title)+a.px(14), y+a.px(19), "ready to try", cMuted)
		ty := a.wrap(c, a.F.Small, x+pad, y+a.px(46), w-2*pad, vflashDiscText, cMuted)
		fn := a.copyVFlashDisc
		if running {
			fn = func() {}
		}
		a.button(c, x+pad, ty+a.px(8), 0, "Copy the disc", true, fn)
		y += h + a.px(14)
	}
	for _, sys := range order {
		acts := a.dumpActions(sys)
		pad := a.px(20)
		lines := a.measure(a.F.Small, w-2*pad, sys.Dump)
		h := a.px(46) + lines*(a.F.Small.Height()+a.px(3)) + a.px(14)
		if len(acts) != 0 {
			h += a.px(46)
		}
		c.Outline(x, y, w, h, a.px(12), 1, cLine, cCard)
		c.Text(a.F.Strong, x+pad, y+a.px(16), sys.Name, cInk)
		state := "ready to try"
		if len(acts) == 0 {
			state = "not possible yet"
		}
		if sys.ID == "ios" {
			state = "nothing to copy"
		}
		if sys.ID == "leappad1" || sys.ID == "ltleappad" {
			state = "no USB link"
		}
		sx := x + pad + a.F.Strong.Width(sys.Name) + a.px(14)
		c.Text(a.F.Small, sx, y+a.px(19), state, cMuted)
		a.info(c, sx+a.F.Small.Width(state)+a.px(10), y+a.px(16), "dump:"+sys.ID)
		ty := a.wrap(c, a.F.Small, x+pad, y+a.px(46), w-2*pad, sys.Dump, cMuted)
		bx := x + pad
		for i, b := range acts {
			fn := b.fn
			if running {
				fn = func() {}
			}
			bx += a.button(c, bx, ty+a.px(8), 0, b.label, i == 0, fn) + a.px(10)
		}
		y += h + a.px(14)
	}
}
