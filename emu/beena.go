package emu

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"leapemu/systems/beena"
	"leapemu/systems/lf2000"
)

// beenaCore is a running Advanced Pico Beena.
type beenaCore struct {
	m       *beena.Machine
	frames  uint64
	pix     []byte // RGBA of the last picture
	picGen  uint64
	pcmAt   int // output samples already passed on
	resamp  float64
	bookPen bool // the mouse points at the Storyware book's page, not the TV

	packPath     string     // the cartridge's English translation pack
	pack         *transPack // as last read
	packMod      time.Time
	packErr      string
	english      bool // draw the pack's English
	builtinTried bool

	subs     map[int]string // spoken lines' English, by voice number
	subsDone map[int]bool   // the lines the subtitles file covers (some have no words)
	subsMod  time.Time
	subsOn   bool       // show them (off until switched on)
	job      *subJob    // making the missing ones in the background
	voice    beenaVoice // the English voice, read from the subtitles

	sdPath string // the SD card's image file ("" none)
}

const beenaBIOSCRC = 0x5471aaf8

const beenaWaveCRC = 0xed336d29 // 9h0-0008.midipcm, the MIDI synthesizer's wave ROM

// BeenaWaveROM finds the Beena's MIDI wave ROM (32 KB) in dir; nil when it
// is not there (the music then uses Hopper's stand-in voices).
func BeenaWaveROM(dir string) []byte {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var any []byte
	for _, e := range ents {
		if fi, err := e.Info(); err != nil || e.IsDir() || fi.Size() != 0x8000 {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		if crc32.ChecksumIEEE(b) == beenaWaveCRC {
			return b
		}
		if strings.Contains(strings.ToLower(e.Name()), "midipcm") {
			any = b
		}
	}
	return any
}

// BeenaFirmware finds the Beena's BIOS (9h0-0008.bios.ic1, 128 KB) in dir.
func BeenaFirmware(dir string) ([]byte, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, errors.New("the folder " + dir + " does not exist yet: put the Beena's 9h0-0008.bios.ic1 in it")
	}
	var any []byte
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		if fi, err := e.Info(); err != nil || fi.Size() != 0x20000 {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		if crc32.ChecksumIEEE(b) == beenaBIOSCRC {
			return b, nil
		}
		if strings.Contains(strings.ToLower(e.Name()), "bios") && b[0] == 0xe5 {
			any = b
		}
	}
	if any != nil {
		return any, nil
	}
	return nil, errors.New("no Beena BIOS (9h0-0008.bios.ic1, 128 KB) was found in " + dir)
}

// BeenaCartOK checks that a file looks like a Beena cartridge dump: the
// chip's "edinburgh" in its (byte-swapped) header.
func BeenaCartOK(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var b [0x40]byte
	if _, err := f.Read(b[:]); err != nil {
		return false
	}
	return string(b[0x20:0x28]) == "deniubgr" || string(b[0x20:0x28]) == "edinburg"
}

// StartBeena turns on a Beena with the BIOS in fwDir and the cartridge at
// cart (or none).
func StartBeena(fwDir, cart string) (*Session, error) {
	bios, err := BeenaFirmware(fwDir)
	if err != nil {
		return nil, err
	}
	var c []byte
	if cart != "" {
		if !BeenaCartOK(cart) {
			return nil, errors.New(filepath.Base(cart) + " is not an Advanced Pico Beena cartridge dump")
		}
		if c, err = os.ReadFile(cart); err != nil {
			return nil, err
		}
	}
	bc := &beenaCore{m: beena.New(bios, c)}
	bc.m.Music.SetWaveROM(beena.ParseWaveROM(BeenaWaveROM(fwDir)))
	bc.m.SD, bc.sdPath = openBeenaSD(beenaStorageDir(fwDir))
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: beena.ScreenW, nativeH: beena.ScreenH}
	s.bn = bc
	if cart != "" {
		s.cartName = filepath.Base(cart)
		bc.packPath = strings.TrimSuffix(cart, filepath.Ext(cart)) + ".en.txt"
		setActiveBeena(cart) // the background maker of all games' subtitles leaves it to this one
		bc.english = true
		bc.reloadPack()
		bc.reloadSubs()
	}
	go s.beenaLoop()
	return s, nil
}

func (s *Session) beenaLoop() {
	defer close(s.done)
	const frame = time.Second / 60
	next := time.Now()
	winStart, winFrames := time.Now(), 0
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		iterAt := time.Now()
		s.mu.Lock()
		paused, turbo := s.paused, s.turbo
		c := s.bn
		if !paused && !s.off {
			if s.guard(func() { c.m.RunFrame() }) {
				c.frames++
				if c.packPath != "" && c.frames%120 == 0 {
					c.reloadPack()
					c.reloadSubs()
				}
				if c.frames%120 == 60 {
					c.saveSD()
				}
				if pcm := c.audio(); len(pcm) > 0 && !turbo {
					s.audioIn(pcm)
				}
				s.fmu.Lock()
				c.draw()
				s.fmu.Unlock()
				s.frameDone()
				select {
				case s.frameCh <- struct{}{}:
				default:
				}
			}
		}
		s.mu.Unlock()
		s.pace.busy(time.Since(iterAt))
		if paused || s.off || s.crash != "" {
			time.Sleep(20 * time.Millisecond)
			next = time.Now()
			winStart, winFrames = time.Now(), 0
			continue
		}
		winFrames++
		next = next.Add(frame * s.slowBy())
		now := time.Now()
		if turbo {
			next = now
		} else if d := next.Sub(now); d > 0 {
			s.sleepUntil(next)
		} else if d < -200*time.Millisecond {
			next = now
		}
		if el := time.Since(winStart); el >= time.Second {
			s.mu.Lock()
			s.setSpeed(float64(winFrames) * float64(frame) / float64(el))
			s.mu.Unlock()
			winStart, winFrames = time.Now(), 0
		}
	}
}

// audio turns the Beena's new mono samples into the session's 16-bit
// stereo at AudioRate.
func (c *beenaCore) audio() []byte {
	in := c.m.PCM.Out
	c.m.PCM.Out = in[:0]
	if len(in) == 0 {
		return nil
	}
	step := float64(beena.OutRate) / float64(lf2000.AudioRate)
	out := make([]byte, 0, int(float64(len(in))/step+2)*4)
	for ; c.resamp < float64(len(in)); c.resamp += step {
		v := in[int(c.resamp)]
		out = append(out, byte(v), byte(v>>8), byte(v), byte(v>>8))
	}
	c.resamp -= float64(len(in))
	return out
}

func (c *beenaCore) draw() {
	if len(c.pix) != beena.ScreenW*beena.ScreenH*4 {
		c.pix = make([]byte, beena.ScreenW*beena.ScreenH*4)
	}
	for i, p := range c.m.Frame {
		c.pix[i*4], c.pix[i*4+1], c.pix[i*4+2], c.pix[i*4+3] = byte(p>>16), byte(p>>8), byte(p), 255
	}
	if c.english && c.pack != nil {
		c.pack.apply(c.pix, beena.ScreenW, beena.ScreenH)
	}
	c.drawSubtitle()
	c.picGen++
}

func (s *Session) beenaFrame() (pix []byte, w, h int, on bool, gen uint64) {
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.bn
	if c.pix == nil {
		return nil, beena.ScreenW, beena.ScreenH, false, 0
	}
	if len(s.frame) != len(c.pix) {
		s.frame = make([]byte, len(c.pix))
	}
	if s.fseq != c.picGen || s.fgen == 0 {
		copy(s.frame, c.pix)
		s.fseq = c.picGen
		s.fgen = c.picGen<<1 | 1
	}
	return s.frame, beena.ScreenW, beena.ScreenH, true, s.fgen
}

// beenaTouch points the pen at (x, y) of the TV picture.
func (s *Session) beenaTouch(x, y int, down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.bn.m
	m.PenOnBook = s.bn.bookPen
	m.PenX = clamp01(float64(x) / beena.ScreenW)
	m.PenY = clamp01(float64(y) / beena.ScreenH)
	m.PenDown = down
}

func (s *Session) beenaStop() {
	close(s.stop)
	<-s.done
	setActiveBeena("")
	if s.bn != nil && s.bn.voice.gen != nil {
		s.bn.voice.gen.stop()
	}
	s.mu.Lock()
	s.bn.saveSD()
	s.bn.m.CPU.Release()
	s.mu.Unlock()
}

func (s *Session) beenaUptime() time.Duration { return time.Duration(s.bn.frames) * time.Second / 60 }

// IsBeena reports whether this session is an Advanced Pico Beena.
func (s *Session) IsBeena() bool { return s.bn != nil }

// BeenaPage opens the Storyware book at page p (0 closed, 1-6).
func (s *Session) BeenaPage(p int) {
	if s.bn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if p < 0 {
		p = 0
	}
	if p > 6 {
		p = 6
	}
	s.bn.m.Page = p
}

// BeenaPageNow is the page the book is open at.
func (s *Session) BeenaPageNow() int {
	if s.bn == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bn.m.Page
}

// BeenaPad presses or releases a button of the left (right false) or right
// pad: "up", "down", "left", "right", "red".
func (s *Session) BeenaPad(right bool, name string, down bool) {
	if s.bn == nil {
		return
	}
	bit := map[string]uint32{"up": 1, "down": 2, "left": 4, "right": 8, "red": 16}[name]
	s.mu.Lock()
	defer s.mu.Unlock()
	p := &s.bn.m.PadLeft
	if right {
		p = &s.bn.m.PadRight
	}
	if down {
		*p |= bit
	} else {
		*p &^= bit
	}
}

// BeenaReset presses the Beena's reset (power off and on).
func (s *Session) BeenaReset() {
	if s.bn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bn.m.Reset()
}

func (s *Session) beenaSave(path, version string, done func(error)) bool {
	s.mu.Lock()
	if s.off {
		s.mu.Unlock()
		return false
	}
	c := s.bn
	st := c.m.CaptureState()
	info := StateInfo{Version: version, Cart: s.cartName, Saved: time.Now(), Uptime: c.beenaSeconds()}
	s.mu.Unlock()
	st.Meta, _ = json.Marshal(info)
	go func() {
		err := func() error {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			f, err := os.Create(path + ".tmp")
			if err != nil {
				return err
			}
			if _, err := st.WriteTo(f); err != nil {
				f.Close()
				os.Remove(path + ".tmp")
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
			return os.Rename(path+".tmp", path)
		}()
		if done != nil {
			done(err)
		}
	}()
	return true
}

func (c *beenaCore) beenaSeconds() float64 { return float64(c.frames) / 60 }

func (s *Session) beenaLoad(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := beena.ReadState(f, false)
	if err != nil {
		return "", err
	}
	var info StateInfo
	json.Unmarshal(st.Meta, &info)
	s.mu.Lock()
	defer s.mu.Unlock()
	if info.Cart != s.cartName {
		if info.Cart == "" {
			return "", errors.New("this state was saved with no cartridge in")
		}
		return "", fmt.Errorf("this state belongs to %s; start that cartridge first", info.Cart)
	}
	if err := s.bn.m.RestoreState(st); err != nil {
		return "", err
	}
	s.fmu.Lock()
	s.bn.draw()
	s.fmu.Unlock()
	s.setOff(false)
	s.amu.Lock()
	s.abuf = s.abuf[:0]
	s.amu.Unlock()
	return info.Cart, nil
}

// readBeenaStateInfo reads a Beena save state's description and thumbnail.
func readBeenaStateInfo(f *os.File) (*StateInfo, bool) {
	st, err := beena.ReadState(f, true)
	if err != nil {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(st.Meta, info)
	info.ThumbW, info.ThumbH, info.Thumb = st.ThumbW, st.ThumbH, st.Thumb
	return info, true
}

// BeenaBookPen makes the mouse point at the open Storyware page (the whole
// picture standing for the page) instead of the TV picture; it reports the
// new setting.
func (s *Session) BeenaBookPen(toggle bool) bool {
	if s.bn == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if toggle {
		s.bn.bookPen = !s.bn.bookPen
	}
	return s.bn.bookPen
}

//go:embed beenapacks/*.en.txt
var builtinPacks embed.FS

// reloadPack reads the translation pack again if it has changed. A pack
// beside the cartridge wins; otherwise Hopper's own for that cartridge is
// used.
func (c *beenaCore) reloadPack() {
	fi, err := os.Stat(c.packPath)
	if err != nil {
		if c.pack == nil && !c.builtinTried {
			c.builtinTried = true
			if b, err := builtinPacks.ReadFile("beenapacks/" + filepath.Base(c.packPath)); err == nil {
				if p, err := parseTransPack(c.packPath, string(b)); err == nil {
					c.pack = p
				}
			}
		}
		return
	}
	if fi.ModTime().Equal(c.packMod) {
		return
	}
	c.packMod = fi.ModTime()
	p, err := loadTransPack(c.packPath)
	if err != nil {
		c.packErr = err.Error()
		return
	}
	c.pack, c.packErr = p, ""
}

// BeenaEnglish switches the translation pack's English on or off (when
// toggle) and reports whether it is on and whether the cartridge has a pack.
func (s *Session) BeenaEnglish(toggle bool) (on, have bool) {
	if s.bn == nil {
		return false, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if toggle {
		s.bn.english = !s.bn.english
	}
	return s.bn.english, s.bn.pack != nil
}

// BeenaCapture saves the picture without English, with its fingerprint in
// the name, in a folder beside the cartridge, for writing a translation
// pack; it returns the file written.
func (s *Session) BeenaCapture() (string, error) {
	if s.bn == nil || s.bn.packPath == "" {
		return "", errors.New("no cartridge")
	}
	s.mu.Lock()
	m := s.bn.m
	pix := make([]byte, beena.ScreenW*beena.ScreenH*4)
	for i, p := range m.Frame {
		pix[i*4], pix[i*4+1], pix[i*4+2], pix[i*4+3] = byte(p>>16), byte(p>>8), byte(p), 255
	}
	dir := strings.TrimSuffix(s.bn.packPath, ".en.txt") + " captures"
	n := s.bn.frames
	s.mu.Unlock()
	h := dhash(pix, beena.ScreenW, beena.ScreenH, 0, 0, beena.ScreenW, beena.ScreenH)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := filepath.Join(dir, fmt.Sprintf("%08d screen %016x.png", n, h))
	f, err := os.Create(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	img := &image.RGBA{Pix: pix, Stride: beena.ScreenW * 4, Rect: image.Rect(0, 0, beena.ScreenW, beena.ScreenH)}
	return name, png.Encode(f, img)
}

// Voice subtitles: a cartridge's speech lines, copied out with
// BeenaExportVoices and transcribed (by the script written beside them),
// come back as "<cartridge>.subs.txt" beside the cartridge: one line per
// voice, its number, a tab and the English. Shown only when switched on.

func (c *beenaCore) subsPath() string {
	return strings.TrimSuffix(c.packPath, ".en.txt") + ".subs.txt"
}

func (c *beenaCore) reloadSubs() {
	p := c.subsPath()
	fi, err := os.Stat(p)
	if err != nil {
		c.subs, c.subsDone = nil, nil
		return
	}
	if fi.ModTime().Equal(c.subsMod) {
		return
	}
	c.subsMod = fi.ModTime()
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	subs, done := map[int]string{}, map[int]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimRight(l, "\r")
		k, v, ok := strings.Cut(l, "\t")
		if !ok {
			continue
		}
		if n, err := strconv.Atoi(strings.TrimSpace(k)); err == nil {
			done[n] = true
			if strings.TrimSpace(v) != "" {
				subs[n] = strings.TrimSpace(v)
			}
		}
	}
	c.subs, c.subsDone = subs, done
}

// subtitle is the line to show now, or "".
func (c *beenaCore) subtitle() string {
	m := c.m
	if !c.subsOn || c.subs == nil || m.VoiceNow < 0 || m.Frames-m.VoiceFrame > 45 {
		return ""
	}
	return c.subs[m.VoiceNow]
}

func (c *beenaCore) drawSubtitle() {
	t := c.subtitle()
	if t == "" {
		return
	}
	drawSubtitleBox(c.pix, beena.ScreenW, beena.ScreenH, t)
}

// BeenaSubtitles switches the spoken-line subtitles on or off (when toggle)
// and reports whether they are on and whether the cartridge has any.
func (s *Session) BeenaSubtitles(toggle bool) (on, have bool) {
	if s.bn == nil {
		return false, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if toggle {
		s.bn.subsOn = !s.bn.subsOn
		if s.bn.subsOn {
			s.startSubs()
		}
	}
	return s.bn.subsOn, s.bn.subs != nil
}

// BeenaStartSubs starts making the missing subtitles in the background if
// they are switched on (as when the subtitle tools have just arrived).
func (s *Session) BeenaStartSubs() {
	if s.bn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.bn.subsOn {
		s.startSubs()
	}
}

// BeenaSubsProgress reports the background subtitle making: lines done,
// lines in all, whether it is working, and why it stopped if it failed.
func (s *Session) BeenaSubsProgress() (done, total int, running bool, err string) {
	if s.bn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bn.subsProgress()
}

// SubtitleToolsReady reports whether the subtitle tools are in WhisperDir.
func SubtitleToolsReady() bool { _, _, _, ok := whisperTools(); return ok }

// BeenaExportVoices copies every speech line out of the cartridge, as
// numbered Ogg Speex files in a folder beside it, with a script that
// transcribes and translates them into the subtitles file. It returns the
// folder and how many lines were written.
func (s *Session) BeenaExportVoices() (string, int, error) {
	if s.bn == nil || s.bn.packPath == "" {
		return "", 0, errors.New("no cartridge")
	}
	s.mu.Lock()
	m := s.bn.m
	n := len(m.Voices())
	data := make([][]byte, n)
	for i := range data {
		data[i] = m.VoiceData(i)
	}
	base := strings.TrimSuffix(s.bn.packPath, ".en.txt")
	s.mu.Unlock()
	if n == 0 {
		return "", 0, errors.New("this cartridge has no speech lines Hopper can find")
	}
	dir := base + " voices"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", 0, err
	}
	for i, d := range data {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%04d.spx", i)), d, 0o644); err != nil {
			return dir, i, err
		}
	}
	script := strings.ReplaceAll(voiceScript, "\n", "\r\n")
	script = strings.ReplaceAll(script, "SUBSNAME", filepath.Base(base)+".subs.txt")
	if err := os.WriteFile(filepath.Join(dir, "Make English subtitles.cmd"), []byte(script), 0o644); err != nil {
		return dir, n, err
	}
	readme := strings.ReplaceAll(voiceReadme, "\n", "\r\n")
	os.WriteFile(filepath.Join(dir, "README.txt"), []byte(readme), 0o644)
	return dir, n, nil
}

const voiceReadme = `These are the cartridge's spoken lines (Ogg Speex files, numbered).

To make English subtitles for them:

1. Get the tools: "Get subtitle tools" on Hopper's play bar (while a
   Beena game runs) fetches them into Tools\whisper. Or put them there
   yourself: ffmpeg.exe, whisper-cli.exe (from whisper.cpp) and a Whisper
   model such as ggml-large-v3-q5_0.bin.
2. Double-click "Make English subtitles.cmd" here. It turns each line into
   a WAV file, has Whisper listen to the Japanese and write it in English,
   and saves the subtitles file beside the cartridge.
3. In Hopper, press S while the Beena runs to switch subtitles on or off.

You can also edit the subtitles file in Notepad: one line per voice, its
number, a tab, and the English.
`

const voiceScript = `@echo off
setlocal enabledelayedexpansion
rem Transcribes and translates the spoken lines into English subtitles.
set HERE=%~dp0
set TOOLS=%HERE%..\..\..\Tools\whisper
if not exist "%TOOLS%\ffmpeg.exe" (echo Put ffmpeg.exe in %TOOLS% first. & pause & exit /b 1)
if not exist "%TOOLS%\whisper-cli.exe" (echo Put whisper-cli.exe from whisper.cpp in %TOOLS% first. & pause & exit /b 1)
set MODEL=
for %%m in ("%TOOLS%\ggml-*.bin") do set MODEL=%%m
if "%MODEL%"=="" (echo Put a Whisper model, such as ggml-small.bin, in %TOOLS% first. & pause & exit /b 1)
set OUT=%HERE%..\SUBSNAME
if exist "%OUT%" copy /y "%OUT%" "%OUT%.bak" >nul
type nul > "%OUT%"
for %%f in ("%HERE%*.spx") do (
  set N=%%~nf
  echo Line !N!...
  "%TOOLS%\ffmpeg.exe" -y -loglevel error -i "%%f" -ar 16000 -ac 1 "%HERE%!N!.wav"
  "%TOOLS%\whisper-cli.exe" -m "%MODEL%" -l ja -tr -nt -np -f "%HERE%!N!.wav" -otxt -of "%HERE%!N!" >nul 2>nul
  set T=
  if exist "%HERE%!N!.txt" for /f "usebackq delims=" %%l in ("%HERE%!N!.txt") do set T=!T! %%l
  if not "!T!"=="" (echo !N!	!T!>> "%OUT%")
  del "%HERE%!N!.wav" 2>nul
)
echo Done: %OUT%
pause
`
