package ui

import (
	"fmt"
	"leapemu/emu"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Problems: Hopper notes every error it meets in problems.log (in its data
// folder), and the Problems page shows them and helps send a report. Nothing
// is sent by itself: "Report on GitHub" opens a filled-in report in the web
// browser, where the person can read it, add to it and send it. Reports
// arrive as issues at ReportURL, where the project's owner sees them all.

// ReportURL is where reports go.
const ReportURL = "https://github.com/m8es/Hopper/issues"

func (a *App) problemsPath() string { return filepath.Join(a.Dir, "problems.log") }

// logProblem notes an error. where says what was being done.
// scrub takes the places on this PC out of a message, so a report does not
// carry the account name or where Hopper is kept.
func (a *App) scrub(msg string) string {
	cut := func(dir, with string) {
		if len(dir) < 4 {
			return
		}
		for _, d := range []string{dir, strings.ReplaceAll(dir, `\`, "/"), strings.ReplaceAll(dir, "/", `\`)} {
			msg = strings.ReplaceAll(msg, d, with)
		}
	}
	cut(a.Dir, "(Hopper folder)")
	if h, err := os.UserHomeDir(); err == nil {
		cut(h, "(home)")
	}
	return msg
}

func (a *App) logProblem(where, msg string) {
	msg = strings.Join(strings.Fields(a.scrub(msg)), " ")
	if msg == "" {
		return
	}
	con := "no console running"
	if a.Sess != nil {
		con = a.runSys
		if a.runCart != "" {
			con += ", " + a.runCart
		}
	}
	line := fmt.Sprintf("%s | %s %s | %s | %s | %s\n", time.Now().Format("2006-01-02 15:04:05"), AppName, Version, con, where, msg)
	a.probMu.Lock()
	defer a.probMu.Unlock()
	// keep the file small: start over past 256 KB, keeping the newer half
	if fi, err := os.Stat(a.problemsPath()); err == nil && fi.Size() > 256<<10 {
		if b, err := os.ReadFile(a.problemsPath()); err == nil {
			b = b[len(b)/2:]
			if i := strings.IndexByte(string(b), '\n'); i >= 0 {
				b = b[i+1:]
			}
			os.WriteFile(a.problemsPath(), b, 0o644)
		}
	}
	if f, err := os.OpenFile(a.problemsPath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		f.WriteString(line)
		f.Close()
	}
	a.probAt = time.Time{} // read again
}

// fail shows a message and notes it as a problem.
func (a *App) fail(where, msg string) {
	a.toast(msg)
	a.logProblem(where, msg)
}

// problems returns the newest problems first (read at most once a second).
func (a *App) problems() []string {
	if time.Since(a.probAt) < time.Second {
		return a.probList
	}
	a.probAt = time.Now()
	a.probList = a.probList[:0]
	a.probMu.Lock()
	b, _ := os.ReadFile(a.problemsPath())
	a.probMu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	for i := len(lines) - 1; i >= 0 && len(a.probList) < 200; i-- {
		if lines[i] != "" {
			a.probList = append(a.probList, lines[i])
		}
	}
	return a.probList
}

// crashNote is the start of crash.log, if Hopper has ever had to close.
func (a *App) crashNote() string {
	b, err := os.ReadFile(filepath.Join(a.Dir, "crash.log"))
	if err != nil {
		return ""
	}
	if len(b) > 1500 {
		b = b[:1500]
	}
	return string(b)
}

// reportText is the report: what Hopper and the PC are, and the latest
// problems. No names, folders or files other than the game's file name.
func (a *App) reportText(max int) string {
	return "**What happened?** (please describe what you did and what went wrong)\n\n\n\n---\n" + a.problemsText(max)
}

// problemsText is Hopper's version and the PC's system, the latest problems
// and the last crash.
func (a *App) problemsText(max int) string {
	var s strings.Builder
	fmt.Fprintf(&s, "%s %s, %s/%s\n", AppName, Version, runtime.GOOS, runtime.GOARCH)
	ps := a.problems()
	if len(ps) == 0 {
		s.WriteString("No problems noted by Hopper.\n")
	} else {
		s.WriteString("Latest problems Hopper noted (newest first):\n```\n")
		for i, p := range ps {
			if i == max {
				break
			}
			s.WriteString(p + "\n")
		}
		s.WriteString("```\n")
	}
	if cr := a.crashNote(); cr != "" {
		s.WriteString("Last crash:\n```\n" + cr + "\n```\n")
	}
	return s.String()
}

func (a *App) reportLink() string {
	body := a.reportText(12)
	for n := 12; len(url.QueryEscape(body)) > 6000 && n > 0; n-- { // browsers and GitHub limit a link's length
		body = a.reportText(n - 1)
	}
	if len(url.QueryEscape(body)) > 6000 {
		body = body[:1500]
	}
	title := "Problem report"
	if ps := a.problems(); len(ps) > 0 {
		if f := strings.Split(ps[0], " | "); len(f) >= 5 {
			title = f[3] + ": " + f[4]
			if len(title) > 90 {
				title = title[:90]
			}
		}
	}
	return ReportURL + "/new?title=" + url.QueryEscape(title) + "&body=" + url.QueryEscape(body)
}

func (a *App) drawProblems(c *Canvas, x, y, w, h int) {
	y = a.heading(c, x, y, w, "Problems", "Something not working? Hopper keeps a note of every error it meets. Send a report and it can be looked into.")
	w = min(w, a.px(860))
	bx := x
	if a.Sess != nil {
		bx += a.button(c, bx, y, 0, "Report the game running", true, a.reportGame) + a.px(10)
	}
	bx += a.button(c, bx, y, 0, "Report on GitHub", a.Sess == nil, func() {
		if a.OpenURL != nil {
			a.OpenURL(a.reportLink())
		}
	}) + a.px(10)
	bx += a.button(c, bx, y, 0, "Open the notes file", false, func() {
		if _, err := os.Stat(a.problemsPath()); err != nil {
			a.toast("No problems have been noted")
			return
		}
		if a.OpenFolder != nil {
			a.OpenFolder(a.Dir)
		}
	}) + a.px(10)
	a.button(c, bx, y, 0, "Clear the list", false, func() {
		a.probMu.Lock()
		os.Remove(a.problemsPath())
		a.probMu.Unlock()
		a.probAt = time.Time{}
		a.toast("Problems list cleared")
	})
	y += a.px(38) + a.px(18)
	ps := a.problems()
	if len(ps) == 0 {
		c.Text(a.F.Body, x, y, "No problems noted. That is how it should be.", cMuted)
		return
	}
	lh := a.F.Small.Height() + a.px(3)
	for _, p := range ps {
		f := strings.SplitN(p, " | ", 5)
		if len(f) < 5 {
			continue
		}
		lines := a.measure(a.F.Small, w-a.px(40), f[4])
		ch := a.px(40) + lines*lh + a.px(12)
		if y+ch > h-a.px(8) {
			break
		}
		c.Outline(x, y, w, ch, a.px(10), 1, cLine, cCard)
		c.Text(a.F.Strong, x+a.px(20), y+a.px(12), f[3], cInk)
		c.Text(a.F.Small, x+a.px(20)+a.F.Strong.Width(f[3])+a.px(12), y+a.px(15), f[0]+"   "+f[2], cMuted)
		a.wrap(c, a.F.Small, x+a.px(20), y+a.px(40), w-a.px(40), f[4], cClay)
		y += ch + a.px(8)
	}
}

// gameReportText describes the running game and the settings that bear on
// how it plays and sounds, for a report about it. No names or folders.
func (a *App) gameReportText(console string) string {
	var s strings.Builder
	title := a.playTitle
	if title == "" {
		title = a.runCart
	}
	fmt.Fprintf(&s, "Console: %s\nGame: %s\n", console, title)
	if a.runCart != "" && a.runCart != title {
		fmt.Fprintf(&s, "File: %s\n", a.runCart)
	}
	if a.Sess != nil {
		fmt.Fprintf(&s, "Running for %s, at %.2f times real time\n", a.Sess.Uptime().Round(time.Second), a.Sess.Speed())
	}
	rate := refreshNames[max(0, min(a.Set.RefreshRate, len(refreshNames)-1))]
	fmt.Fprintf(&s, "Settings: fast mode %s, 3D on a second core %s, refresh rate %s, full screen %s, volume %d%%, graphics card %s, upscaling %d, screen effect %d\n",
		onOff(!a.Set.NoFastMode), onOff(a.Set.GLThread), rate, onOff(a.Fullscreen), a.masterVolume(), onOff(!a.Set.NoGPUPresent), a.Set.Filter, a.Set.Effect)
	monitor := "not known"
	if hz := emu.MonitorHz(); hz > 0 {
		monitor = fmt.Sprintf("%.0f Hz", hz)
	}
	fmt.Fprintf(&s, "PC: %d processor threads, monitor %s\n", runtime.NumCPU(), monitor)
	return s.String()
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// reportGame is "Report a problem" with a game running: it keeps a picture
// of the screen and the details in a folder of its own (Reports, in
// Hopper's folder), opens that folder, and opens a report on GitHub filled
// in with the details, for the person to describe what went wrong and add
// the picture. Nothing is sent by itself.
func (a *App) reportGame() {
	if a.Sess == nil {
		a.toast("Start the game with the problem, then press Report while it shows")
		return
	}
	png, console := a.screenshotPNG()
	details := a.gameReportText(console)
	title := a.playTitle
	if title == "" {
		title = a.runCart
	}
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return -1
		}
		return r
	}, console+" "+title)
	if len(name) > 60 {
		name = name[:60]
	}
	dir := filepath.Join(a.Dir, "Reports", time.Now().Format("2006-01-02 15.04.05")+" "+strings.TrimSpace(name))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.fail("making a report", "The report could not be saved: "+err.Error())
		return
	}
	os.WriteFile(filepath.Join(dir, "screen.png"), png, 0o644)
	full := details + "\n" + a.problemsText(40)
	if exe, err := os.Executable(); err == nil {
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "hopper-gpu.log")); err == nil {
			if len(b) > 8000 {
				b = b[len(b)-8000:]
			}
			full += "\nEnd of hopper-gpu.log:\n" + a.scrub(string(b))
		}
	}
	os.WriteFile(filepath.Join(dir, "report.txt"), []byte(full), 0o644)
	if a.OpenFolder != nil {
		a.OpenFolder(dir)
	}
	if a.OpenURL != nil {
		body := "**What happened?** (please describe what you did and what went wrong, and drag screen.png from the folder Hopper just opened into this box)\n\n\n\n---\n" + details + "\n" + a.problemsText(8)
		for len(url.QueryEscape(body)) > 6000 && len(body) > 1500 {
			body = body[:len(body)*3/4]
		}
		a.OpenURL(ReportURL + "/new?title=" + url.QueryEscape(console+": "+title+": ") + "&body=" + url.QueryEscape(body))
	}
	a.toast("Report kept in Reports. Describe the problem on the page that opened, and add the picture screen.png")
}
