package dump

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Copying a MobiGo 2 cartridge, the steps Hopper takes over USB:
//
//  1. Install: the console's first built-in game (the file in A:\BUNDLE\G1,
//     an MBA) is saved in Hopper's Dump folder and replaced by the copier;
//     an empty A:\CARTDUMP.BIN is made for the copier to fill.
//  2. The owner unplugs the MobiGo, puts the cartridge in and starts that
//     game: the copier fills A:\CARTDUMP.BIN (16 MB) and the menu returns.
//  3. Fetch: Hopper reads A:\CARTDUMP.BIN into the games folder, deletes it
//     and puts the saved game back.

const (
	mgG1Dir      = `A:\BUNDLE\G1`
	mgDumpFile   = `A:\CARTDUMP.BIN`
	mgCartBytes  = 16 << 20
	mgCopierMark = "HOPPER MOBIGO COPIER 1"
)

// isCopier reports whether an MBA is Hopper's copier.
func isCopier(mba []byte) bool {
	return len(mba) > 0x1000+len(mgCopierMark) && string(mba[0x1000:0x1000+len(mgCopierMark)]) == mgCopierMark
}

func (l *MobiGoLink) g1Path() (string, error) {
	ents, err := l.List(mgG1Dir)
	if err != nil {
		return "", err
	}
	for _, e := range ents {
		if !e.Dir && strings.HasSuffix(strings.ToUpper(e.Name), "G1.MBA") {
			return mgG1Dir + `\` + e.Name, nil
		}
	}
	return "", errors.New("this MobiGo has no first built-in game (A:\\BUNDLE\\G1); it is not a MobiGo 2 Hopper knows")
}

func backupPath(stateDir, g1 string) string {
	return filepath.Join(stateDir, "MobiGo 2 game backup - "+filepath.Base(strings.ReplaceAll(g1, `\`, "/")))
}

// mobiGoInstall puts the copier on the console.
func mobiGoInstall(l *MobiGoLink, stateDir string, say func(string)) (string, error) {
	g1, err := l.g1Path()
	if err != nil {
		return "", err
	}
	say("Saving the MobiGo's own game first…")
	orig, err := l.ReadFile(g1, func(d, t int) { say(fmt.Sprintf("Saving the MobiGo's own game: %d%%", d*100/t)) })
	if err != nil {
		return "", err
	}
	bk := backupPath(stateDir, g1)
	if isCopier(orig) {
		if _, err := os.Stat(bk); err != nil {
			return "", errors.New("the copier is already on this MobiGo, but Hopper's copy of the game it replaced is missing")
		}
	} else {
		if len(orig) < 0x1000 || string(orig[:8]) != "bM_gbMQa" {
			return "", errors.New("the MobiGo's first game is not a program Hopper knows; nothing was changed")
		}
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(bk+".tmp", orig, 0o644); err != nil {
			return "", err
		}
		if b, err := os.ReadFile(bk + ".tmp"); err != nil || !bytes.Equal(b, orig) {
			return "", errors.New("could not keep a safe copy of the MobiGo's game; nothing was changed")
		}
		os.Remove(bk)
		if err := os.Rename(bk+".tmp", bk); err != nil {
			return "", err
		}
	}
	copier, err := MobiGoCopierMBA()
	if err != nil {
		return "", err
	}
	say("Making room for the copy…")
	if err := l.WriteFile(mgDumpFile, []byte{0, 0}, nil); err != nil {
		return "", err
	}
	say("Putting the copier on the MobiGo…")
	if err := l.WriteFile(g1, copier, func(d, t int) { say(fmt.Sprintf("Putting the copier on the MobiGo: %d%%", d*100/t)) }); err != nil {
		// put the game back so the console is as it was
		l.WriteFile(g1, orig, nil)
		return "", err
	}
	return "The copier is on the MobiGo, in place of the game behind Hamster Highway. Unplug the USB cable, put the cartridge in, start Hamster Highway from the menu and choose Easy (its title screen is the usual one; the game itself is the copier). The screen stays as it is for a minute or two while it copies, then the menu comes back. Then plug the MobiGo in again and press \"Bring in the cartridge\".", nil
}

// mobiGoFetch brings the copy in and puts the game back.
func mobiGoFetch(l *MobiGoLink, stateDir, cartDir string, say func(string)) (string, error) {
	g1, err := l.g1Path()
	if err != nil {
		return "", err
	}
	size, ok, err := l.Size(mgDumpFile)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("there is no copy on the MobiGo (A:\\CARTDUMP.BIN): put the copier on it first")
	}
	if size != mgCartBytes {
		return "", fmt.Errorf("the copy on the MobiGo is not finished (%d of %d bytes). Start Hamster Highway with the cartridge in, choose Easy and wait until the menu comes back; the MobiGo may also be out of room", size, mgCartBytes)
	}
	data, err := l.ReadFile(mgDumpFile, func(d, t int) { say(fmt.Sprintf("Bringing in the cartridge: %d of %d MB", d>>20, t>>20)) })
	if err != nil {
		return "", err
	}
	if blank(data) {
		return "", errors.New("the copy is empty: the cartridge was not in when the copier ran (or not seated). Put it in firmly and start the game again")
	}
	if err := os.MkdirAll(cartDir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(cartDir, "MobiGo cartridge "+time.Now().Format("2006-01-02 150405")+".bin")
	if err := os.WriteFile(path+".tmp", data, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return "", err
	}
	say("Tidying up the MobiGo…")
	l.Delete(mgDumpFile)
	if err := mobiGoRestore(l, stateDir, g1, say); err != nil {
		return path, fmt.Errorf("the cartridge was brought in (%s), but putting the MobiGo's game back failed: %v. Press \"Put the MobiGo back as it was\" to try again", filepath.Base(path), err)
	}
	return path, nil
}

func blank(b []byte) bool {
	for _, v := range [2]byte{0x00, 0xff} {
		n, k := 0, 0
		for i := 0; i < len(b); i += 4096 {
			if b[i+(k*37)%4096%(len(b)-i)] == v {
				n++
			}
			k++
		}
		if n > k*9/10 {
			return true
		}
	}
	return false
}

func mobiGoRestore(l *MobiGoLink, stateDir, g1 string, say func(string)) error {
	bk := backupPath(stateDir, g1)
	orig, err := os.ReadFile(bk)
	if err != nil {
		return fmt.Errorf("Hopper's copy of the MobiGo's game is missing (%s)", filepath.Base(bk))
	}
	say("Putting the MobiGo's own game back…")
	if err := l.WriteFile(g1, orig, func(d, t int) { say(fmt.Sprintf("Putting the MobiGo's own game back: %d%%", d*100/t)) }); err != nil {
		return err
	}
	return nil
}

// MobiGoAction is what the Dump page asks for.
type MobiGoAction string

const (
	MobiGoInstall MobiGoAction = "install"
	MobiGoFetch   MobiGoAction = "fetch"
	MobiGoRestore MobiGoAction = "restore"
)

func mobiGoDo(action MobiGoAction, stateDir, cartDir string, say func(string)) (string, error) {
	l, done, err := openMobiGo()
	if err != nil {
		return "", err
	}
	defer done()
	switch action {
	case MobiGoInstall:
		return mobiGoInstall(l, stateDir, say)
	case MobiGoFetch:
		return mobiGoFetch(l, stateDir, cartDir, say)
	case MobiGoRestore:
		g1, err := l.g1Path()
		if err != nil {
			return "", err
		}
		cur, err := l.ReadFile(g1, nil)
		if err == nil && !isCopier(cur) {
			return "The MobiGo already has its own game; nothing to put back.", nil
		}
		l.Delete(mgDumpFile)
		if err := mobiGoRestore(l, stateDir, g1, say); err != nil {
			return "", err
		}
		return "The MobiGo is as it was.", nil
	}
	return "", errors.New("unknown action")
}

type mgResult struct {
	Msg, Err string
}

// MobiGoUSB runs an action, as administrator if Windows wants that (the
// owner is asked). For install it returns the instructions, for fetch the
// path of the cartridge file.
func MobiGoUSB(action MobiGoAction, stateDir, cartDir string, say func(string)) (string, error) {
	msg, err := mobiGoDo(action, stateDir, cartDir, say)
	if !errors.Is(err, ErrNeedAdmin) {
		return msg, err
	}
	say("Windows asks whether Hopper may use the MobiGo's drive: answer Yes. Working…")
	res := filepath.Join(os.TempDir(), fmt.Sprintf("hopper-mobigo-%d.json", time.Now().UnixNano()))
	defer os.Remove(res)
	if _, err := runElevated([]string{"--mobigo-usb", string(action), stateDir, cartDir, res}); err != nil {
		return "", err
	}
	b, err := os.ReadFile(res)
	if err != nil {
		return "", errors.New("the administrator step did not finish (was the question answered No?)")
	}
	var r mgResult
	if err := json.Unmarshal(b, &r); err != nil {
		return "", err
	}
	if r.Err != "" {
		return r.Msg, errors.New(r.Err)
	}
	return r.Msg, nil
}

// MobiGoHelperMain is Hopper run as administrator for one MobiGo action
// (arguments: action, state folder, cartridge folder, result file).
func MobiGoHelperMain(args []string) int {
	if len(args) != 4 {
		return 2
	}
	msg, err := mobiGoDo(MobiGoAction(args[0]), args[1], args[2], func(string) {})
	r := mgResult{Msg: msg}
	if err != nil {
		r.Err = err.Error()
	}
	b, _ := json.Marshal(r)
	os.WriteFile(args[3], b, 0o644)
	if err != nil {
		return 1
	}
	return 0
}
