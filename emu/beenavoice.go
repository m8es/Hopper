package emu

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"leapemu/systems/beena"
)

// English voice: each spoken line's subtitle, read aloud by Windows' own
// English text-to-speech voice into "<cartridge> voice\<n>.wav" beside the
// cartridge. While it is on, a line that has its English recording plays
// that in place of the Japanese (which is silenced until the next line);
// a line without one is left in Japanese.

// beenaVoice is a session's English voice state (kept in beenaCore).
type beenaVoice struct {
	on    bool
	dir   string
	clips map[int][]int16 // loaded recordings, nil for "none yet"
	miss  map[int]time.Time
	gen   *voiceGen
}

func (c *beenaCore) voiceDir() string {
	return strings.TrimSuffix(c.subsPath(), ".subs.txt") + " voice"
}

// setVoice switches the English voice on or off.
func (c *beenaCore) setVoice(on bool) {
	v := &c.voice
	v.on = on
	if !on {
		c.m.OnVoice = nil
		c.m.SpeechMute = false
		c.m.PlayDub(nil)
		if v.gen != nil {
			v.gen.stop()
			v.gen = nil
		}
		return
	}
	v.dir = c.voiceDir()
	if v.clips == nil {
		v.clips, v.miss = map[int][]int16{}, map[int]time.Time{}
	}
	c.m.OnVoice = c.lineStarts
	if v.gen == nil {
		v.gen = startVoiceGen(c.subsPath(), v.dir)
	}
}

// lineStarts runs (inside the machine's frame) as spoken line i starts.
func (c *beenaCore) lineStarts(i int) {
	v := &c.voice
	clip := v.clips[i]
	if clip == nil {
		if t, ok := v.miss[i]; !ok || time.Since(t) > 5*time.Second {
			if s, err := readWav(filepath.Join(v.dir, fmt.Sprintf("%d.wav", i)), beena.OutRate); err == nil && len(s) > 0 {
				clip, v.clips[i] = s, s
				delete(v.miss, i)
			} else {
				v.miss[i] = time.Now()
			}
		}
	}
	c.m.SpeechMute = clip != nil
	c.m.PlayDub(clip)
}

// voiceProgress reports the English recordings made and the lines with
// English to make them from.
func (c *beenaCore) voiceProgress() (done, total int, running bool, err string) {
	g := c.voice.gen
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.done, g.total, g.running, g.err
}

// voiceGen makes the missing recordings in the background, looking again
// as new subtitles arrive.
type voiceGen struct {
	cancel  context.CancelFunc
	mu      sync.Mutex
	done    int
	total   int
	running bool
	err     string
}

func (g *voiceGen) stop() { g.cancel() }

func startVoiceGen(subs, dir string) *voiceGen {
	ctx, cancel := context.WithCancel(context.Background())
	g := &voiceGen{cancel: cancel}
	go func() {
		for {
			g.pass(ctx, subs, dir)
			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Second):
			}
		}
	}()
	return g
}

// speakable is a subtitle worth reading aloud: not empty, not a sound
// description such as "[music]".
func speakable(t string) bool {
	t = strings.TrimSpace(t)
	if t == "" {
		return false
	}
	if (t[0] == '[' || t[0] == '(') && strings.IndexAny(t, "])") == len(t)-1 {
		return false
	}
	return true
}

func (g *voiceGen) pass(ctx context.Context, subs, dir string) {
	b, err := os.ReadFile(subs)
	if err != nil {
		return
	}
	lines := map[int]string{}
	for _, l := range strings.Split(string(b), "\n") {
		k, t, ok := strings.Cut(strings.TrimRight(l, "\r"), "\t")
		var n int
		if !ok || !speakable(t) {
			continue
		}
		if _, err := fmt.Sscan(strings.TrimSpace(k), &n); err == nil {
			lines[n] = strings.TrimSpace(t)
		}
	}
	var todo []int
	for n := range lines {
		if _, err := os.Stat(filepath.Join(dir, fmt.Sprintf("%d.wav", n))); err != nil {
			todo = append(todo, n)
		}
	}
	sort.Ints(todo)
	g.mu.Lock()
	g.total, g.done = len(lines), len(lines)-len(todo)
	g.mu.Unlock()
	if len(todo) == 0 || runtime.GOOS != "windows" {
		if len(todo) > 0 {
			g.mu.Lock()
			g.err = "The English voice is made with Windows' speech voices, so it needs Windows"
			g.mu.Unlock()
		}
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	var list strings.Builder
	for _, n := range todo {
		fmt.Fprintf(&list, "%d\t%s\n", n, strings.ReplaceAll(lines[n], "\t", " "))
	}
	listPath := filepath.Join(dir, "lines.txt")
	scriptPath := filepath.Join(dir, "speak.ps1")
	if os.WriteFile(listPath, []byte("\uFEFF"+list.String()), 0o644) != nil || os.WriteFile(scriptPath, []byte(speakScript), 0o644) != nil {
		return
	}
	g.mu.Lock()
	g.running, g.err = true, ""
	g.mu.Unlock()
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-File", scriptPath, "-List", listPath, "-Dir", dir)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	g.mu.Lock()
	g.running = false
	if err != nil && ctx.Err() == nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 160 {
			msg = msg[:160]
		}
		g.err = "Windows couldn't make the English voice: " + msg
	}
	g.mu.Unlock()
	os.Remove(listPath)
}

// speakScript reads each "n<tab>text" line of -List aloud, with the first
// English voice Windows has (a female one if there is one), into
// -Dir\n.wav at 32 kHz.
const speakScript = `param([string]$List, [string]$Dir)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Speech
$s = New-Object System.Speech.Synthesis.SpeechSynthesizer
$v = $s.GetInstalledVoices() | Where-Object { $_.Enabled -and $_.VoiceInfo.Culture.Name -like 'en-*' } |
	Sort-Object { if ($_.VoiceInfo.Gender -eq 'Female') { 0 } else { 1 } } | Select-Object -First 1
if (-not $v) { Write-Output 'no English voice is installed (Settings > Time & language > Speech)'; exit 2 }
$s.SelectVoice($v.VoiceInfo.Name)
$fmt = New-Object System.Speech.AudioFormat.SpeechAudioFormatInfo(32000, [System.Speech.AudioFormat.AudioBitsPerSample]::Sixteen, [System.Speech.AudioFormat.AudioChannel]::Mono)
foreach ($l in Get-Content -Encoding UTF8 -LiteralPath $List) {
	$p = $l -split "` + "`" + `t", 2
	if ($p.Count -lt 2) { continue }
	$tmp = Join-Path $Dir ($p[0] + '.tmp')
	$s.SetOutputToWaveFile($tmp, $fmt)
	$s.Speak($p[1])
	$s.SetOutputToNull()
	Move-Item -Force -LiteralPath $tmp -Destination (Join-Path $Dir ($p[0] + '.wav'))
}
`

// readWav reads a 16-bit PCM WAV file as mono samples at rate.
func readWav(path string, rate int) ([]int16, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil, fmt.Errorf("not a WAV file")
	}
	var ch, bits, sr int
	var data []byte
	for p := 12; p+8 <= len(b); {
		id, n := string(b[p:p+4]), int(binary.LittleEndian.Uint32(b[p+4:]))
		body := b[p+8 : min(len(b), p+8+n)]
		switch id {
		case "fmt ":
			if len(body) >= 16 {
				ch, sr, bits = int(binary.LittleEndian.Uint16(body[2:])), int(binary.LittleEndian.Uint32(body[4:])), int(binary.LittleEndian.Uint16(body[14:]))
			}
		case "data":
			data = body
		}
		p += 8 + n + n&1
	}
	if bits != 16 || ch < 1 || sr <= 0 || data == nil {
		return nil, fmt.Errorf("unsupported WAV")
	}
	frames := len(data) / (2 * ch)
	mono := make([]float64, frames)
	for i := range mono {
		var s int
		for c := 0; c < ch; c++ {
			s += int(int16(binary.LittleEndian.Uint16(data[(i*ch+c)*2:])))
		}
		mono[i] = float64(s) / float64(ch)
	}
	n := int(int64(frames) * int64(rate) / int64(sr))
	out := make([]int16, n)
	for i := range out {
		x := float64(i) * float64(sr) / float64(rate)
		j := int(x)
		f := x - float64(j)
		a := mono[min(j, frames-1)]
		bb := mono[min(j+1, frames-1)]
		out[i] = int16(a + (bb-a)*f)
	}
	return out, nil
}

// BeenaVoice switches the English voice on or off (when toggle) and
// reports whether it is on.
func (s *Session) BeenaVoice(toggle bool) bool {
	if s.bn == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if toggle {
		s.bn.setVoice(!s.bn.voice.on)
	}
	return s.bn.voice.on
}

// BeenaVoiceProgress reports the English recordings made, the lines there
// are to make, whether Windows is making them now, and why it failed.
func (s *Session) BeenaVoiceProgress() (done, total int, running bool, err string) {
	if s.bn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bn.voiceProgress()
}
