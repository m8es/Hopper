package emu

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// WhisperDir is where the optional subtitle tools are (ffmpeg.exe,
// whisper-cli.exe and a ggml-*.bin model); the interface sets it.
var WhisperDir string

// whisperTools finds the tools, preferring the largest model there.
func whisperTools() (ffmpeg, cli, model string, ok bool) {
	if WhisperDir == "" {
		return "", "", "", false
	}
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	ffmpeg = filepath.Join(WhisperDir, "ffmpeg"+exe)
	cli = filepath.Join(WhisperDir, "whisper-cli"+exe)
	if !exists(ffmpeg) || !exists(cli) {
		return "", "", "", false
	}
	for _, m := range []string{"ggml-large-v3-q5_0.bin", "ggml-large-v3.bin", "ggml-medium.bin", "ggml-small.bin"} {
		if p := filepath.Join(WhisperDir, m); exists(p) {
			return ffmpeg, cli, p, true
		}
	}
	if ms, _ := filepath.Glob(filepath.Join(WhisperDir, "ggml-*.bin")); len(ms) > 0 {
		return ffmpeg, cli, ms[len(ms)-1], true
	}
	return "", "", "", false
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// subJob makes a cartridge's subtitles in the background: it has Whisper
// listen to each spoken line and write it in English, the line being
// played first, and adds each to the subtitles file as it is done.
type subJob struct {
	mu          sync.Mutex
	done, total int
	err         string
	running     bool
}

// subsProgress reports the background subtitle making: lines done, lines
// in all, and whether it is still working.
func (c *beenaCore) subsProgress() (done, total int, running bool, err string) {
	j := c.job
	if j == nil {
		return 0, 0, false, ""
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.done, j.total, j.running, j.err
}

// startSubs starts making the missing subtitles, if the tools are there and
// it is not already running (s.mu held).
func (s *Session) startSubs() bool {
	c := s.bn
	if c == nil || c.packPath == "" {
		return false
	}
	if c.job != nil {
		c.job.mu.Lock()
		r := c.job.running
		c.job.mu.Unlock()
		if r {
			return true
		}
	}
	ffmpeg, cli, model, ok := whisperTools()
	if !ok {
		return false
	}
	n := len(c.m.Voices())
	if n == 0 {
		return false
	}
	j := &subJob{total: n, running: true}
	for k := range c.subsDone {
		if k < n {
			j.done++
		}
	}
	c.job = j
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		select {
		case <-s.stop:
		case <-ctx.Done():
		}
		cancel()
	}()
	go func() {
		defer cancel()
		err := s.makeSubs(ctx, j, ffmpeg, cli, model)
		j.mu.Lock()
		j.running = false
		if err != nil && ctx.Err() == nil {
			j.err = err.Error()
		}
		j.mu.Unlock()
	}()
	return true
}

func (s *Session) makeSubs(ctx context.Context, j *subJob, ffmpeg, cli, model string) error {
	tmp, err := os.MkdirTemp("", "hopper-subs-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	threads := runtime.NumCPU() / 2
	if threads < 2 {
		threads = 2
	}
	if threads > 8 {
		threads = 8
	}
	for ctx.Err() == nil {
		// the next lines to do: the one playing now, if it has none yet,
		// then the lowest numbers still missing
		s.mu.Lock()
		c := s.bn
		var batch []int
		if v := c.m.VoiceNow; v >= 0 && !c.subsDone[v] {
			batch = append(batch, v)
		}
		for i := 0; i < j.total && len(batch) < 6; i++ {
			if !c.subsDone[i] && (len(batch) == 0 || batch[0] != i) {
				batch = append(batch, i)
			}
		}
		data := make([][]byte, len(batch))
		for k, v := range batch {
			data[k] = c.m.VoiceData(v)
		}
		s.mu.Unlock()
		if len(batch) == 0 {
			return nil
		}
		args := []string{"-m", model, "-l", "ja", "-tr", "-nt", "-np", "-otxt", "-t", strconv.Itoa(threads)}
		var wavs []string
		for k, v := range batch {
			spx := filepath.Join(tmp, fmt.Sprintf("%04d.spx", v))
			wav := filepath.Join(tmp, fmt.Sprintf("%04d.wav", v))
			if err := os.WriteFile(spx, data[k], 0o644); err != nil {
				return err
			}
			cmd := exec.CommandContext(ctx, ffmpeg, "-y", "-loglevel", "error", "-i", spx, "-ar", "16000", "-ac", "1", wav)
			hideWindow(cmd)
			if err := cmd.Run(); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				wav = "" // a line ffmpeg cannot read: counted as done, silent
			}
			wavs = append(wavs, wav)
			if wav != "" {
				args = append(args, "-f", wav)
			}
		}
		if len(args) > 11 {
			cmd := exec.CommandContext(ctx, cli, args...)
			hideWindow(cmd)
			if out, err := cmd.CombinedOutput(); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				msg := strings.TrimSpace(string(out))
				if i := strings.LastIndex(msg, "\n"); i >= 0 {
					msg = msg[i+1:]
				}
				return fmt.Errorf("Whisper could not make the subtitles: %v %s", err, msg)
			}
		}
		texts := make([]string, len(batch))
		for k, w := range wavs {
			if w == "" {
				continue
			}
			b, _ := os.ReadFile(w + ".txt")
			texts[k] = cleanWhisper(string(b))
			os.Remove(w + ".txt")
			os.Remove(w)
		}
		s.mu.Lock()
		s.bn.addSubs(batch, texts)
		s.mu.Unlock()
		j.mu.Lock()
		j.done = 0
		for k := range s.bn.subsDone {
			if k < j.total {
				j.done++
			}
		}
		j.mu.Unlock()
	}
	return nil
}

// cleanWhisper turns Whisper's text into one subtitle line; sounds it
// writes in brackets ("[Music]", "(laughs)") are left out.
func cleanWhisper(t string) string {
	t = strings.Join(strings.Fields(t), " ")
	var b strings.Builder
	depth := 0
	for _, r := range t {
		switch r {
		case '[', '(':
			depth++
			continue
		case ']', ')':
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth == 0 {
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// addSubs records finished lines (empty text: a line with no words) and
// adds them to the subtitles file (s.mu held).
func (c *beenaCore) addSubs(nums []int, texts []string) {
	if c.subs == nil {
		c.subs = map[int]string{}
	}
	if c.subsDone == nil {
		c.subsDone = map[int]bool{}
	}
	var add strings.Builder
	for k, n := range nums {
		if c.subsDone[n] {
			continue
		}
		c.subsDone[n] = true
		if texts[k] != "" {
			c.subs[n] = texts[k]
		}
		fmt.Fprintf(&add, "%d\t%s\r\n", n, texts[k])
	}
	p := c.subsPath()
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	f.WriteString(add.String())
	f.Close()
	if fi, err := os.Stat(p); err == nil {
		c.subsMod = fi.ModTime() // already read
	}
}
