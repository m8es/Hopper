// HopperSetup installs Hopper for the current Windows user: no administrator
// rights, nothing outside the user's own folders. The program goes in
// %LOCALAPPDATA%\Programs\Hopper with Start menu and Desktop shortcuts and an
// entry in Windows' list of installed apps. Firmware, games and saves are
// not part of it: Hopper keeps them in Documents\Hopper and asks for them on
// its Set up page.
//
// "HopperSetup.exe /uninstall" (what Windows' app list runs) removes the
// program, shortcuts and app-list entry, and deletes Documents\Hopper too only
// when a second question (No by default) is answered Yes.
package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"leapemu/ui"
)

//go:embed payload/Hopper.exe
var program []byte

var (
	user32        = syscall.NewLazyDLL("user32.dll")
	shell32       = syscall.NewLazyDLL("shell32.dll")
	pMessageBoxW  = user32.NewProc("MessageBoxW")
	pShellExecute = shell32.NewProc("ShellExecuteW")
	pFolderPath   = shell32.NewProc("SHGetFolderPathW")
)

// askNo is ask with No as the button Enter presses.
func askNo(text string) bool {
	r, _, _ := pMessageBoxW.Call(0, u16(text), u16(title), 0x134) // YESNO | ICONWARNING | DEFBUTTON2
	return r == 6
}

// dataDir is Documents\Hopper, where an installed Hopper keeps its data.
func dataDir() string {
	buf := make([]uint16, 260)
	docs := ""
	if r, _, _ := pFolderPath.Call(0, 5, 0, 0, uintptr(unsafe.Pointer(&buf[0]))); r == 0 { // CSIDL_PERSONAL
		docs = syscall.UTF16ToString(buf)
	}
	if docs == "" {
		docs = filepath.Join(os.Getenv("USERPROFILE"), "Documents")
	}
	return filepath.Join(docs, ui.AppName)
}

const title = "Hopper Setup"

func u16(s string) uintptr { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }

func ask(text string) bool {
	r, _, _ := pMessageBoxW.Call(0, u16(text), u16(title), 0x24) // YESNO | ICONQUESTION
	return r == 6
}

func tell(text string, bad bool) {
	icon := uintptr(0x40)
	if bad {
		icon = 0x10
	}
	pMessageBoxW.Call(0, u16(text), u16(title), icon)
}

func hidden(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c.Run()
}

func installDir() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", ui.AppName)
}

func shortcuts() []string {
	start := filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`, ui.AppName+".lnk")
	desk := filepath.Join(os.Getenv("USERPROFILE"), "Desktop", ui.AppName+".lnk")
	return []string{start, desk}
}

const uninstallKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\` + ui.AppName

func main() {
	for _, a := range os.Args[1:] {
		if strings.EqualFold(a, "/uninstall") || a == "--uninstall" {
			uninstall()
			return
		}
	}
	install(len(os.Args) > 1 && (os.Args[1] == "/quiet" || os.Args[1] == "--quiet"))
}

func install(quiet bool) {
	dir := installDir()
	if !quiet && !ask(fmt.Sprintf("Install %s %s?\n\nThe program goes in:\n%s\n\nYour firmware, games and saves are kept in Documents\\%s and are never touched by updates or by uninstalling.", ui.AppName, ui.Version, dir, ui.AppName)) {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		tell("The program folder could not be made: "+err.Error(), true)
		return
	}
	exe := filepath.Join(dir, ui.AppName+".exe")
	// A running Hopper can be renamed but not overwritten.
	old := filepath.Join(dir, ui.AppName+".old.exe")
	os.Remove(old)
	if _, err := os.Stat(exe); err == nil {
		if err := os.Rename(exe, old); err != nil {
			tell("Close Hopper and run Setup again.", true)
			return
		}
	}
	if err := os.WriteFile(exe+".part", program, 0o755); err != nil || os.Rename(exe+".part", exe) != nil {
		os.Rename(old, exe)
		tell("Hopper could not be copied into its folder.", true)
		return
	}
	// The installer stays as the uninstaller.
	if self, err := os.Executable(); err == nil {
		if b, err := os.ReadFile(self); err == nil {
			os.WriteFile(filepath.Join(dir, "Uninstall "+ui.AppName+".exe"), b, 0o755)
		}
	}
	ico := filepath.Join(dir, ui.AppName+".ico")
	writeIco(ico)
	for _, lnk := range shortcuts() {
		ps := fmt.Sprintf(`$s=(New-Object -ComObject WScript.Shell).CreateShortcut('%s');$s.TargetPath='%s';$s.WorkingDirectory='%s';$s.IconLocation='%s';$s.Description='LeapFrog console emulator';$s.Save()`,
			psq(lnk), psq(exe), psq(dir), psq(ico))
		hidden("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", ps)
	}
	un := filepath.Join(dir, "Uninstall "+ui.AppName+".exe")
	size := (len(program)*2 + 1023) / 1024
	for _, v := range [][3]string{
		{"DisplayName", "REG_SZ", ui.AppName},
		{"DisplayVersion", "REG_SZ", ui.Version},
		{"Publisher", "REG_SZ", ui.AppName},
		{"DisplayIcon", "REG_SZ", ico},
		{"InstallLocation", "REG_SZ", dir},
		{"UninstallString", "REG_SZ", `"` + un + `" /uninstall`},
		{"NoModify", "REG_DWORD", "1"},
		{"NoRepair", "REG_DWORD", "1"},
		{"EstimatedSize", "REG_DWORD", fmt.Sprint(size)},
		{"InstallDate", "REG_SZ", time.Now().Format("20060102")},
	} {
		hidden("reg.exe", "add", uninstallKey, "/v", v[0], "/t", v[1], "/d", v[2], "/f")
	}
	pShellExecute.Call(0, u16("open"), u16(exe), 0, u16(dir), 1)
}

func uninstall() {
	dir := installDir()
	if !ask(fmt.Sprintf("Remove %s from this PC?", ui.AppName)) {
		return
	}
	data := dataDir()
	var dropData []string
	if _, err := os.Stat(data); err == nil {
		home := os.Getenv("USERPROFILE")
		homes := []string{home, filepath.Join(home, "Documents"), filepath.Join(home, "Desktop"), filepath.Dir(data)}
		if whole, _, err := ui.UninstallPlan(dir, data, true, homes); err == nil &&
			askNo(fmt.Sprintf("Also delete %s?\n\nIt holds your firmware, games, saves and settings. This cannot be undone. Choose No to keep them.", data)) {
			dropData = whole
		}
	}
	for _, lnk := range shortcuts() {
		os.Remove(lnk)
	}
	hidden("reg.exe", "delete", uninstallKey, "/f")
	for _, n := range []string{ui.AppName + ".exe", ui.AppName + ".old.exe", ui.AppName + ".ico", ui.AppName + ".download"} {
		os.Remove(filepath.Join(dir, n))
	}
	// The uninstaller cannot delete itself while it runs: a short-lived
	// command does it a moment later, with the folder if it is then empty.
	self, _ := os.Executable()
	for _, d := range dropData {
		if d != dir {
			os.RemoveAll(d)
		}
	}
	c := exec.Command("cmd.exe", "/c", fmt.Sprintf(`ping -n 3 127.0.0.1 >nul & del /f /q "%s" & rmdir "%s"`, self, dir))
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	c.Start()
	tell(ui.AppName+" was removed.", false)
}

// psq quotes a string for a single-quoted PowerShell string.
func psq(s string) string { return strings.ReplaceAll(s, "'", "''") }

func writeIco(path string) {
	png := ui.IconPNG(256)
	if len(png) == 0 {
		return
	}
	hdr := []byte{0, 0, 1, 0, 1, 0, 0, 0, 0, 0, 1, 0, 32, 0,
		byte(len(png)), byte(len(png) >> 8), byte(len(png) >> 16), byte(len(png) >> 24), 22, 0, 0, 0}
	os.WriteFile(path, append(hdr, png...), 0o644)
}
