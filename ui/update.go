package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Updates come from the releases of a GitHub repository. A release has:
//   - Hopper.exe          the program
//   - Hopper.exe.sha256   its SHA-256 checksum (hex), checked before anything is replaced
//   - HopperSetup.exe     the installer, for new installs (not used here)
//
// Only the program is replaced; firmware, games, storage, save states and
// settings live in the data folder and are never touched.

// UpdateRepo is the GitHub repository ("owner/name") releases come from.
// A build can change it: -ldflags "-X leapemu/ui.UpdateRepo=owner/name".
var UpdateRepo = "m8es/Hopper"

// updateAPI is GitHub's API address (tests point it elsewhere).
var updateAPI = "https://api.github.com"

type release struct {
	Tag    string `json:"tag_name"`
	Name   string `json:"name"`
	Body   string `json:"body"`
	Draft  bool   `json:"draft"`
	Pre    bool   `json:"prerelease"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

type updater struct {
	mu       sync.Mutex
	busy     bool
	checked  time.Time
	latest   string // newest version offered, "" if none newer
	exeURL   string
	sumURL   string
	notes    string
	status   string
	failed   bool
	ready    string // downloaded and checked program, waiting to be swapped in
	progress int64
	total    int64
}

func (u *updater) snap() updater {
	u.mu.Lock()
	defer u.mu.Unlock()
	return updater{busy: u.busy, checked: u.checked, latest: u.latest, notes: u.notes, status: u.status, failed: u.failed, ready: u.ready, progress: u.progress, total: u.total}
}

// versionLess compares dotted version numbers ("0.13.0" < "0.14.0"); a
// leading "v" is ignored.
func versionLess(a, b string) bool {
	pa := strings.Split(strings.TrimPrefix(a, "v"), ".")
	pb := strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}

var httpClient = &http.Client{Timeout: 60 * time.Second}

func getJSON(url string, v any) error {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", AppName+"/"+Version)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return errors.New("no releases have been published yet")
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("GitHub answered %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(v)
}

// CheckUpdate asks GitHub for the latest release, on another thread.
func (a *App) CheckUpdate(quiet bool) {
	u := &a.upd
	u.mu.Lock()
	if u.busy || UpdateRepo == "" {
		if UpdateRepo == "" && !quiet {
			u.status, u.failed = "This copy of Hopper has no update source set.", true
		}
		u.mu.Unlock()
		return
	}
	u.busy, u.status, u.failed = true, "Checking for updates…", false
	u.mu.Unlock()
	go func() {
		var r release
		err := getJSON(updateAPI+"/repos/"+UpdateRepo+"/releases/latest", &r)
		u.mu.Lock()
		defer u.mu.Unlock()
		u.busy, u.checked = false, time.Now()
		if err != nil {
			u.status, u.failed = "Could not check for updates: "+err.Error(), true
			if quiet {
				u.status = ""
			}
			return
		}
		u.latest, u.exeURL, u.sumURL = "", "", ""
		for _, as := range r.Assets {
			switch as.Name {
			case AppName + ".exe":
				u.exeURL, u.total = as.URL, as.Size
			case AppName + ".exe.sha256":
				u.sumURL = as.URL
			}
		}
		switch {
		case r.Draft || r.Pre || !versionLess(Version, r.Tag):
			u.status = "Hopper is up to date (version " + Version + ")."
		case u.exeURL == "" || u.sumURL == "":
			u.status, u.failed = "Version "+strings.TrimPrefix(r.Tag, "v")+" is out, but its files are incomplete; try again later.", true
		default:
			u.latest, u.notes = strings.TrimPrefix(r.Tag, "v"), r.Body
			u.status = "Version " + u.latest + " is available."
		}
	}()
}

// DownloadUpdate fetches and checks the new program, then hands it to the
// platform to swap in (InstallUpdate).
func (a *App) DownloadUpdate() {
	u := &a.upd
	u.mu.Lock()
	if u.busy || u.exeURL == "" {
		u.mu.Unlock()
		return
	}
	u.busy, u.status, u.failed, u.progress = true, "Downloading version "+u.latest+"…", false, 0
	exeURL, sumURL, latest := u.exeURL, u.sumURL, u.latest
	u.mu.Unlock()
	go func() {
		path, err := a.download(exeURL, sumURL)
		u.mu.Lock()
		u.busy = false
		if err != nil {
			u.status, u.failed = "The update could not be downloaded: "+err.Error(), true
			u.mu.Unlock()
			return
		}
		u.ready, u.status = path, "Version "+latest+" is ready. Hopper restarts to finish."
		u.mu.Unlock()
	}()
}

func (a *App) download(exeURL, sumURL string) (string, error) {
	// the expected checksum first
	req, _ := http.NewRequest("GET", sumURL, nil)
	req.Header.Set("User-Agent", AppName+"/"+Version)
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	sumText, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	fields := strings.Fields(string(sumText))
	if len(fields) == 0 || len(fields[0]) != 64 {
		return "", errors.New("the release's checksum file is not valid")
	}
	want := strings.ToLower(fields[0])

	dir := a.ProgramDir
	if dir == "" {
		return "", errors.New("the program folder is not known")
	}
	tmp := filepath.Join(dir, AppName+".download")
	out, err := os.Create(tmp)
	if err != nil {
		return "", fmt.Errorf("cannot write to %s: %v", dir, err)
	}
	dl := &http.Client{Timeout: 30 * time.Minute}
	req, _ = http.NewRequest("GET", exeURL, nil)
	req.Header.Set("User-Agent", AppName+"/"+Version)
	resp, err = dl.Do(req)
	if err != nil {
		out.Close()
		os.Remove(tmp)
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		out.Close()
		os.Remove(tmp)
		return "", fmt.Errorf("GitHub answered %s", resp.Status)
	}
	h := sha256.New()
	buf := make([]byte, 256<<10)
	var n int64
	for {
		k, rerr := resp.Body.Read(buf)
		if k > 0 {
			out.Write(buf[:k])
			h.Write(buf[:k])
			n += int64(k)
			a.upd.mu.Lock()
			a.upd.progress = n
			a.upd.mu.Unlock()
			if n > 512<<20 {
				rerr = errors.New("the download is far too large")
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			os.Remove(tmp)
			return "", rerr
		}
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		os.Remove(tmp)
		return "", errors.New("the downloaded file does not match the release's checksum, so it was not used")
	}
	return tmp, nil
}

// maybeAutoCheck checks once a day when automatic checks are on.
func (a *App) maybeAutoCheck() {
	if a.Set.NoUpdateCheck || UpdateRepo == "" {
		return
	}
	if time.Since(a.Set.LastUpdateCheck) < 20*time.Hour {
		return
	}
	a.Set.LastUpdateCheck = time.Now()
	a.save()
	a.CheckUpdate(true)
}

func (a *App) updStamp() uint64 {
	s := a.upd.snap()
	h := uint64(len(s.status))<<32 ^ uint64(s.progress>>16)
	if s.busy {
		h ^= 1
	}
	if s.ready != "" {
		h ^= 2
	}
	if s.latest != "" {
		h ^= 4
	}
	return h
}

// drawUpdates is the Updates card on the Set up page. It returns the new y.
func (a *App) drawUpdates(c *Canvas, x, y, w int) int {
	s := a.upd.snap()
	h := a.px(124)
	c.Outline(x, y, w, h, a.px(12), 1, cLine, cCard)
	c.Text(a.F.Strong, x+a.px(20), y+a.px(16), "Updates", cInk)
	c.Text(a.F.Small, x+a.px(20)+a.F.Strong.Width("Updates")+a.px(14), y+a.px(19), "version "+Version, cMuted)
	msg := s.status
	switch {
	case UpdateRepo == "":
		msg = "This copy of Hopper has no update source set, so it cannot check for updates."
	case msg == "" && !s.checked.IsZero():
		msg = "Hopper is up to date."
	case msg == "":
		msg = "Hopper looks for a new version once a day and asks before installing it. Your games, saves and settings are kept."
	}
	if s.busy && s.total > 0 && s.progress > 0 {
		msg += fmt.Sprintf(" %d%%", s.progress*100/s.total)
	}
	col := Color(cMuted)
	if s.failed {
		col = cClay
	}
	a.wrap(c, a.F.Small, x+a.px(20), y+a.px(46), w-a.px(40), msg, col)
	bx, by := x+a.px(20), y+h-a.px(38)-a.px(16)
	noop := func() {}
	switch {
	case s.ready != "":
		bx += a.button(c, bx, by, 0, "Restart and update", true, func() {
			if a.InstallUpdate != nil {
				if err := a.InstallUpdate(s.ready); err != nil {
					a.upd.mu.Lock()
					a.upd.status, a.upd.failed = "The update could not be installed: "+err.Error(), true
					a.upd.mu.Unlock()
				}
			}
		}) + a.px(12)
	case s.latest != "":
		fn := a.DownloadUpdate
		if s.busy {
			fn = noop
		}
		bx += a.button(c, bx, by, 0, "Download version "+s.latest, true, fn) + a.px(12)
	default:
		fn := func() { a.CheckUpdate(false) }
		if s.busy || UpdateRepo == "" {
			fn = noop
		}
		bx += a.button(c, bx, by, 0, "Check now", false, fn) + a.px(12)
	}
	on := !a.Set.NoUpdateCheck
	label := "Automatic checks: on"
	if !on {
		label = "Automatic checks: off"
	}
	a.button(c, bx, by, 0, label, false, func() { a.Set.NoUpdateCheck = !a.Set.NoUpdateCheck; a.save() })
	return y + h + a.px(16)
}
