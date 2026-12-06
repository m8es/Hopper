package emu

import (
	"context"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"math"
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

// Whisper hears sound 30 seconds at a time, padding what is shorter, and
// the cartridges' lines are mostly a second or two, so lines are joined,
// with silence between them, into clips; each clip is heard once and the
// English sorted back to its lines by the times Whisper gives. A clip with
// the line being spoken now is kept short, so its English comes quickly;
// the others are long, so the model is loaded fewer times.
const (
	subRate     = 16000
	subClipNow  = 28.0 // seconds of sound in a clip with the line being spoken
	subClip     = 85.0 // in the others
	subGap      = 1.0  // seconds of silence after each line
	subGapShort = 1.6  // after a very short line, so Whisper keeps it apart
	subLines    = 40   // lines in one clip at most
)

// subSrc is where subtitles are made from and go to: a running game, or a
// cartridge on its own (making all games' subtitles in the background).
type subSrc interface {
	lines() int
	now() int // the line being spoken, or -1
	data(i int) []byte
	done(i int) bool
	add(nums []int, texts []string)
}

// sessionSubs is a running Beena game as a subSrc (taking s.mu as needed).
type sessionSubs struct{ s *Session }

func (q sessionSubs) lines() int {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	return len(q.s.bn.m.Voices())
}

func (q sessionSubs) now() int {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	return q.s.bn.m.VoiceNow
}

func (q sessionSubs) data(i int) []byte {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	return q.s.bn.m.VoiceData(i)
}

func (q sessionSubs) done(i int) bool {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	return q.s.bn.subsDone[i]
}

func (q sessionSubs) add(nums []int, texts []string) {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	q.s.bn.addSubs(nums, texts)
}

func (s *Session) makeSubs(ctx context.Context, j *subJob, ffmpeg, cli, model string) error {
	threads := runtime.NumCPU() - 1
	if threads < 2 {
		threads = 2
	}
	if threads > 16 {
		threads = 16
	}
	return makeSubsFrom(ctx, sessionSubs{s}, j, ffmpeg, cli, model, threads)
}

// makeSubsFrom has Whisper write the English of src's lines that have none
// yet, the line being spoken first, in clips of many lines; j follows the
// progress.
func makeSubsFrom(ctx context.Context, src subSrc, j *subJob, ffmpeg, cli, model string, threads int) error {
	tmp, err := os.MkdirTemp("", "hopper-subs-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	pcmOf := func(n int, data []byte) []byte {
		spx := filepath.Join(tmp, fmt.Sprintf("%04d.spx", n))
		raw := filepath.Join(tmp, fmt.Sprintf("%04d.raw", n))
		defer os.Remove(spx)
		defer os.Remove(raw)
		if os.WriteFile(spx, data, 0o644) != nil {
			return nil
		}
		cmd := exec.CommandContext(ctx, ffmpeg, "-y", "-loglevel", "error", "-i", spx, "-f", "s16le", "-ar", strconv.Itoa(subRate), "-ac", "1", raw)
		hideWindow(cmd)
		if cmd.Run() != nil {
			return nil
		}
		b, _ := os.ReadFile(raw)
		return b
	}
	total := src.lines()
	tried := map[int]bool{} // lines already in a clip this run
	for ctx.Err() == nil {
		// the lines for the next clip: the one playing now, if it has no
		// English yet, then the lowest numbers still missing
		var order []int
		limit := subClip
		if v := src.now(); v >= 0 && v < total && !src.done(v) && !tried[v] {
			order = append(order, v)
			limit = subClipNow
		}
		for i := 0; i < total && len(order) < subLines; i++ {
			if !src.done(i) && !tried[i] && (len(order) == 0 || order[0] != i) {
				order = append(order, i)
			}
		}
		if len(order) == 0 {
			return nil
		}
		// join them
		var clip []byte
		var nums []int
		var spans [][2]float64 // each line's place in the clip, in seconds
		gap := make([]byte, int(subGap*subRate)*2)
		gapShort := make([]byte, int(subGapShort*subRate)*2)
		for _, v := range order {
			pcm := pcmOf(v, src.data(v))
			if ctx.Err() != nil {
				return nil
			}
			secs := float64(len(pcm)) / 2 / subRate
			if len(nums) > 0 && float64(len(clip))/2/subRate+secs > limit {
				break // the rest wait for the next clip
			}
			tried[v] = true
			if len(pcm) == 0 {
				src.add([]int{v}, []string{""}) // a line ffmpeg cannot read
				continue
			}
			start := float64(len(clip)) / 2 / subRate
			clip = append(clip, pcm...)
			if secs < 0.6 {
				clip = append(clip, gapShort...)
			} else {
				clip = append(clip, gap...)
			}
			nums = append(nums, v)
			spans = append(spans, [2]float64{start, start + secs})
		}
		if len(nums) > 0 {
			texts, err := whisperClip(ctx, cli, model, threads, tmp, clip, spans)
			if ctx.Err() != nil {
				return nil
			}
			if err != nil {
				return err
			}
			src.add(nums, texts)
		}
		n := 0
		for i := 0; i < total; i++ {
			if src.done(i) {
				n++
			}
		}
		j.mu.Lock()
		j.done = n
		j.mu.Unlock()
	}
	return nil
}

// whisperClip has Whisper hear one clip of 16 kHz mono samples and gives
// the English of each span of it: each piece Whisper writes goes to the
// span its middle falls in (or the nearest).
func whisperClip(ctx context.Context, cli, model string, threads int, tmp string, pcm []byte, spans [][2]float64) ([]string, error) {
	wav := filepath.Join(tmp, "clip.wav")
	if err := os.WriteFile(wav, wavFile(pcm, subRate), 0o644); err != nil {
		return nil, err
	}
	base := filepath.Join(tmp, "clip")
	defer os.Remove(wav)
	defer os.Remove(base + ".csv")
	cmd := exec.CommandContext(ctx, cli, "-m", model, "-l", "ja", "-tr", "-np", "-t", strconv.Itoa(threads), "-ocsv", "-of", base, "-f", wav)
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if i := strings.LastIndex(msg, "\n"); i >= 0 {
			msg = msg[i+1:]
		}
		return nil, fmt.Errorf("Whisper could not make the subtitles: %v %s", err, msg)
	}
	f, err := os.Open(base + ".csv")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	rows, _ := r.ReadAll()
	parts := make([][]string, len(spans))
	for _, row := range rows {
		if len(row) < 3 {
			continue
		}
		t0, e0 := strconv.ParseFloat(strings.TrimSpace(row[0]), 64)
		t1, e1 := strconv.ParseFloat(strings.TrimSpace(row[1]), 64)
		if e0 != nil || e1 != nil {
			continue // the header
		}
		mid := (t0 + t1) / 2 / 1000
		best, bd := 0, math.Inf(1)
		for k, sp := range spans {
			d := 0.0
			if mid < sp[0] {
				d = sp[0] - mid
			} else if mid > sp[1] {
				d = mid - sp[1]
			}
			if d < bd {
				best, bd = k, d
			}
		}
		parts[best] = append(parts[best], strings.Join(row[2:], ","))
	}
	texts := make([]string, len(spans))
	for k := range parts {
		texts[k] = cleanWhisper(strings.Join(parts[k], " "))
	}
	return texts, nil
}

// wavFile wraps 16-bit mono samples in a WAV header.
func wavFile(pcm []byte, rate int) []byte {
	h := make([]byte, 44, 44+len(pcm))
	copy(h, "RIFF")
	binary.LittleEndian.PutUint32(h[4:], uint32(36+len(pcm)))
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	binary.LittleEndian.PutUint16(h[20:], 1)
	binary.LittleEndian.PutUint16(h[22:], 1)
	binary.LittleEndian.PutUint32(h[24:], uint32(rate))
	binary.LittleEndian.PutUint32(h[28:], uint32(rate*2))
	binary.LittleEndian.PutUint16(h[32:], 2)
	binary.LittleEndian.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], uint32(len(pcm)))
	return append(h, pcm...)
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
