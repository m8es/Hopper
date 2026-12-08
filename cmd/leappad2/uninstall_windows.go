package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"leapemu/ui"
)

// uninstall removes Hopper from this PC as the Settings page asks: the
// shortcuts and the app-list entry now, then, once this program has closed
// (Windows keeps a running program's file), its files and, with deleteData,
// its data folder. The tablet's storage is saved first so that "keep my
// files" keeps everything.
func uninstall(deleteData bool) error {
	home := os.Getenv("USERPROFILE")
	homes := []string{home, filepath.Join(home, "Documents"), filepath.Join(home, "Desktop"),
		filepath.Join(home, "Downloads"), filepath.Join(home, "OneDrive"), os.Getenv("LOCALAPPDATA"),
		os.Getenv("APPDATA"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")}
	whole, files, err := ui.UninstallPlan(appDir(), app.Dir, deleteData, homes)
	if err != nil {
		return err
	}
	app.PowerOff() // saves the tablet's storage
	for _, lnk := range []string{
		filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`, ui.AppName+".lnk"),
		filepath.Join(home, "Desktop", ui.AppName+".lnk"),
	} {
		os.Remove(lnk)
	}
	reg := exec.Command("reg.exe", "delete", `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\`+ui.AppName, "/f")
	reg.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	reg.Run()
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	var script strings.Builder
	fmt.Fprintf(&script, "Wait-Process -Id %d -ErrorAction SilentlyContinue; Start-Sleep -Milliseconds 500;", os.Getpid())
	for _, f := range files {
		fmt.Fprintf(&script, "Remove-Item -LiteralPath %s -Force -ErrorAction SilentlyContinue;", q(f))
	}
	for _, d := range whole {
		fmt.Fprintf(&script, "Remove-Item -LiteralPath %s -Recurse -Force -ErrorAction SilentlyContinue;", q(d))
	}
	ps := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script.String())
	ps.Dir = os.Getenv("TEMP") // not a folder being deleted
	ps.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := ps.Start(); err != nil {
		return err
	}
	what := "Hopper was uninstalled."
	if deleteData {
		what = "Hopper and its folder " + app.Dir + " are being deleted."
	}
	messageBox(what + " Thank you for playing!")
	os.Exit(0)
	return nil
}
