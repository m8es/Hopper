package ui

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"leapemu/emu"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Subtitle tools: for the Beena's optional spoken-line subtitles, Hopper
// can fetch whisper.cpp (MIT), an LGPL build of ffmpeg and a Whisper model
// (MIT) from their own release pages into Tools\whisper, only when asked.

type toolFetch struct {
	mu      sync.Mutex
	busy    bool
	what    string // what is being fetched
	got     int64
	total   int64
	done    string // message to show when finished (taken once)
	started time.Time
	model   string // the Whisper model chosen
	choose  bool   // the play bar offers the model sizes
}

// whisperModels are the model sizes offered: label and file.
var whisperModels = []struct{ Label, File string }{
	{"Small: fastest (0.5 GB)", "ggml-small.bin"},
	{"Medium (1.5 GB)", "ggml-medium.bin"},
	{"Large: best English (1.1 GB)", "ggml-large-v3-q5_0.bin"},
}

func (a *App) whisperDir() string { return filepath.Join(a.Dir, "Tools", "whisper") }

// subtitleToolsReady reports whether Tools\whisper has all three parts.
func (a *App) subtitleToolsReady() bool {
	d := a.whisperDir()
	ms, _ := filepath.Glob(filepath.Join(d, "ggml-*.bin"))
	_, e1 := os.Stat(filepath.Join(d, "ffmpeg.exe"))
	return e1 == nil && whisperCLIReady(d) && len(ms) > 0
}

// whisperCLIReady reports whether whisper.cpp's program and the libraries
// it needs are all in d (an unpacking cut short leaves some out).
func whisperCLIReady(d string) bool {
	for _, f := range []string{"whisper-cli.exe", "whisper.dll", "ggml.dll", "ggml-base.dll"} {
		if _, err := os.Stat(filepath.Join(d, f)); err != nil {
			return false
		}
	}
	return true
}

// subtitleToolsLabel is the play bar's label for the fetch, and shows the
// finished message once.
func (a *App) subtitleToolsLabel() string {
	f := &a.tools
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.done != "" {
		a.toast(f.done)
		f.done = ""
		if a.Sess != nil {
			emu.WhisperDir = a.whisperDir()
			go a.Sess.BeenaStartSubs()
		}
	}
	if f.busy {
		if f.total > 0 {
			return fmt.Sprintf("%s %d%%", f.what, f.got*100/f.total)
		}
		return f.what + "..."
	}
	return "Get subtitle tools"
}

func (a *App) getSubtitleTools(model string) {
	f := &a.tools
	f.mu.Lock()
	if f.busy {
		f.mu.Unlock()
		return
	}
	f.busy, f.started, f.model, f.choose = true, time.Now(), model, false
	f.mu.Unlock()
	go func() {
		err := a.fetchSubtitleTools()
		f.mu.Lock()
		f.busy = false
		if err != nil {
			f.done = "Could not get the subtitle tools: " + err.Error()
		} else {
			f.done = "Subtitle tools are ready. In a Beena game: F7 copies its spoken lines out, then run \"Make English subtitles.cmd\" in that folder; S shows the subtitles"
		}
		f.mu.Unlock()
	}()
}

func (a *App) fetchSubtitleTools() error {
	d := a.whisperDir()
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	if !whisperCLIReady(d) {
		u, err := releaseAsset("ggml-org/whisper.cpp", func(n string) bool { return n == "whisper-bin-x64.zip" })
		if err != nil {
			return err
		}
		if err := a.fetchZip("whisper.cpp", u, d, func(n string) bool {
			b := filepath.Base(n)
			return strings.HasSuffix(b, ".dll") || b == "whisper-cli.exe"
		}); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(d, "ffmpeg.exe")); err != nil {
		u, err := releaseAsset("BtbN/FFmpeg-Builds", func(n string) bool {
			return strings.HasPrefix(n, "ffmpeg-n") && strings.Contains(n, "-win64-lgpl-") && !strings.Contains(n, "shared") && strings.HasSuffix(n, ".zip")
		})
		if err != nil {
			return err
		}
		if err := a.fetchZip("ffmpeg", u, d, func(n string) bool { return strings.HasSuffix(n, "/bin/ffmpeg.exe") }); err != nil {
			return err
		}
	}
	if ms, _ := filepath.Glob(filepath.Join(d, "ggml-*.bin")); len(ms) == 0 {
		a.tools.mu.Lock()
		model := a.tools.model
		a.tools.mu.Unlock()
		u := "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/" + model
		if err := a.fetchFile("Whisper model", u, filepath.Join(d, model)); err != nil {
			return err
		}
	}
	return nil
}

// releaseAsset finds the download address of the newest release asset of
// a GitHub project that pick accepts (looking back a few releases, as some
// carry no files).
func releaseAsset(repo string, pick func(string) bool) (string, error) {
	req, _ := http.NewRequest("GET", "https://api.github.com/repos/"+repo+"/releases?per_page=8", nil)
	req.Header.Set("User-Agent", AppName+"/"+Version)
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("GitHub answered %s for %s", resp.Status, repo)
	}
	var rels []struct {
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rels); err != nil {
		return "", err
	}
	for _, r := range rels {
		for _, as := range r.Assets {
			if pick(as.Name) {
				return as.URL, nil
			}
		}
	}
	return "", errors.New("no suitable download found for " + repo)
}

func (a *App) fetchFile(what, url, dst string) error {
	f := &a.tools
	f.mu.Lock()
	f.what, f.got, f.total = what, 0, 0
	f.mu.Unlock()
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", AppName+"/"+Version)
	resp, err := (&http.Client{Timeout: 2 * time.Hour}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s: the server answered %s", what, resp.Status)
	}
	f.mu.Lock()
	f.total = resp.ContentLength
	f.mu.Unlock()
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	buf := make([]byte, 256<<10)
	for {
		k, rerr := resp.Body.Read(buf)
		if k > 0 {
			if _, err := out.Write(buf[:k]); err != nil {
				out.Close()
				os.Remove(tmp)
				return err
			}
			f.mu.Lock()
			f.got += int64(k)
			f.mu.Unlock()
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
		return err
	}
	return os.Rename(tmp, dst)
}

// fetchZip downloads a zip and puts the files keep accepts into dir (by
// their base names).
func (a *App) fetchZip(what, url, dir string, keep func(string) bool) error {
	tmp := filepath.Join(dir, what+".zip")
	if err := a.fetchFile(what, url, tmp); err != nil {
		return err
	}
	defer os.Remove(tmp)
	z, err := zip.OpenReader(tmp)
	if err != nil {
		return err
	}
	defer z.Close()
	n := 0
	for _, e := range z.File {
		if e.FileInfo().IsDir() || !keep(e.Name) {
			continue
		}
		r, err := e.Open()
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, filepath.Base(e.Name))
		out, err := os.Create(dst + ".part")
		if err != nil {
			r.Close()
			return err
		}
		_, err = io.Copy(out, r)
		r.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = os.Rename(dst+".part", dst) // whole files only
		}
		if err != nil {
			os.Remove(dst + ".part")
			return err
		}
		n++
	}
	if n == 0 {
		return errors.New(what + ": the download did not hold the expected files")
	}
	return nil
}

// subtitleChoosing reports whether the play bar should offer the sizes.
func (a *App) subtitleChoosing() bool {
	a.tools.mu.Lock()
	defer a.tools.mu.Unlock()
	return a.tools.choose && !a.tools.busy
}

func (a *App) subtitleChoose(on bool) {
	a.tools.mu.Lock()
	a.tools.choose = on
	a.tools.mu.Unlock()
}

// toggleBeenaSubs switches the Beena's English subtitles for spoken lines
// on or off. While on, Hopper makes the missing ones in the background
// (when the subtitle tools are there), the line being spoken first.
func (a *App) toggleBeenaSubs() {
	emu.WhisperDir = a.whisperDir()
	on, have := a.Sess.BeenaSubtitles(true)
	a.Set.BeenaSubs = on
	a.save()
	_, total, running, _ := a.Sess.BeenaSubsProgress()
	switch {
	case !on:
		a.toast("Subtitles off")
	case running:
		a.toast(fmt.Sprintf("Subtitles on. Hopper is writing English for the %d spoken lines in the background; each appears once it is done, and they are kept for next time", total))
	case have:
		a.toast("Subtitles on")
	case !a.subtitleToolsReady():
		a.toast("Subtitles on. To make them, Hopper needs the subtitle tools: Get subtitle tools on the play bar")
	default:
		a.toast("Subtitles on, but Hopper found no spoken lines in this cartridge")
	}
}

// keepSubsAll starts the background making of all Beena games' subtitles
// when it is switched on and the tools are there (checked every few
// seconds), and stops it when it is switched off.
func (a *App) keepSubsAll() {
	if !a.Set.BeenaSubsAll {
		if a.subsAll != nil {
			a.subsAll.Stop()
			a.subsAll = nil
		}
		return
	}
	if time.Now().Before(a.subsAllAt) {
		return
	}
	a.subsAllAt = time.Now().Add(5 * time.Second)
	if a.subsAll != nil {
		if _, _, _, _, _, running, err := a.subsAll.Progress(); running || err != "" {
			return
		}
	}
	if !a.subtitleToolsReady() {
		return
	}
	// (again after a finished run: for cartridges added since)
	emu.WhisperDir = a.whisperDir()
	sys, _ := emu.SystemByID("beena")
	a.subsAll = emu.StartBeenaSubsAll(a.cartDirOf(sys))
	a.subsAllAt = time.Now().Add(10 * time.Minute)
}

func (a *App) toggleSubsAll() {
	a.Set.BeenaSubsAll = !a.Set.BeenaSubsAll
	a.save()
	a.subsAllAt = time.Time{}
	switch {
	case !a.Set.BeenaSubsAll:
		a.toast("Stopped making subtitles in the background. What is done is kept")
	case !a.subtitleToolsReady():
		a.toast("Fetching the subtitle tools first (whisper.cpp, ffmpeg and the Large model) into Tools\\whisper")
		a.getSubtitleTools(whisperModels[2].File)
	default:
		a.toast("Making the subtitles of every Beena game while Hopper is open, one game after another")
	}
}

// subsAllNote says how the background subtitles are getting on.
func (a *App) subsAllNote() string {
	const what = "While Hopper is open, writes English subtitles for every Beena game, at low priority."
	if !a.Set.BeenaSubsAll || a.subsAll == nil {
		return what
	}
	done, all, game, lines, total, running, err := a.subsAll.Progress()
	switch {
	case err != "":
		return "Stopped: " + err
	case running && game != "":
		t := emu.BeenaCartTitle(game)
		return fmt.Sprintf("Now: %s, %d of %d lines. %d of %d games done.", t, lines, total, done, all)
	case running:
		return "Looking through the Beena games..."
	}
	return fmt.Sprintf("All %d Beena games have their subtitles.", all)
}

// toggleBeenaVoice switches the Beena's English voice: each spoken line
// with an English subtitle is read aloud by Windows' English voice in
// place of the Japanese. The recordings are made in the background from
// the subtitles (so the subtitles have to be made first).
func (a *App) toggleBeenaVoice() {
	on := a.Sess.BeenaVoice(true)
	a.Set.BeenaVoice = on
	a.save()
	if !on {
		a.toast("Japanese voice")
		return
	}
	if _, have := a.Sess.BeenaSubtitles(false); !have {
		a.toast("English voice on. It reads the subtitles aloud, so this game's subtitles need making first: switch Subtitles on")
		return
	}
	a.toast("English voice on. Windows reads each subtitle aloud in English; lines not recorded yet stay in Japanese")
}
