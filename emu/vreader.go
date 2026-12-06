package emu

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"leapemu/systems/w55va91"
)

// The VTech V.Reader runs behind the same Session as the other consoles: a
// Session with vr set runs the W55VA91 (ARM926) machine.
//
// Its firmware is the V.Reader update card: an SD card image holding the
// boot loaders, the unique-key block, the Linux kernel and the system's
// files (NAND1-1 and NAND1-2). Hopper boots the kernel from the card and
// keeps a copy of the card in Storage\VReader as the console's own memory,
// so names and settings stay between sessions.

type vreaderCore struct {
	store   *storeStatus
	m       *w55va91.Machine
	fwCard  string // the update card the console started from (the base of states)
	pix     []byte // last frame, RGBA
	px      []uint32
	frames  uint64
	picGen  uint64 // changes only when the picture does
	picHash uint64
	live    *os.File // Storage\VReader\card.bin, written back piece by piece
	last    time.Time
	saveMu  sync.Mutex // one write to the card file at a time
	touched bool
	ixl     bool // a Fisher-Price iXL, not a V.Reader
	// a title started from Hopper: its menu opens on the built-in title
	// with this one listed next, so Hopper taps the menu's up arrow once
	// when the menu first shows (see ixlOpenTitle)
	ixlPick ixlPicker
	// the sound, resampled to AudioRate
	rsPos  float64
	rsPrev [2]int16
	pcm    []byte
}

// resample turns the machine's stereo samples at rate into AudioRate bytes.
func (c *vreaderCore) resample(in []int16, rate int) []byte {
	out := c.pcm[:0]
	step := float64(rate) / float64(AudioRate)
	for i := 0; i+1 < len(in); i += 2 {
		cur := [2]int16{in[i], in[i+1]}
		for c.rsPos < 1 {
			f := c.rsPos
			for ch := 0; ch < 2; ch++ {
				v := int16(float64(c.rsPrev[ch])*(1-f) + float64(cur[ch])*f)
				out = append(out, byte(v), byte(v>>8))
			}
			c.rsPos += step
		}
		c.rsPos--
		c.rsPrev = cur
	}
	c.pcm = out
	return out
}

// vrFastStart is how much of start-up runs unpaced: the menu's first picture
// comes about 8 s after power-on (the loading circle runs until then).
const vrFastStart = 7e9

const vrMinCard = 32 << 20

// VReaderFirmware finds the update-card image in dir: the largest file of
// at least 32 MB that starts with a partition table.
func VReaderFirmware(dir string) (string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("the folder %s does not exist yet", dir)
	}
	type cand struct {
		path string
		size int64
	}
	var list []cand
	for _, e := range ents {
		p := filepath.Join(dir, e.Name())
		fi, err := os.Stat(p)
		if err != nil || fi.IsDir() || fi.Size() < vrMinCard || fi.Size()%512 != 0 {
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		var mbr [512]byte
		_, err = io.ReadFull(f, mbr[:])
		f.Close()
		if err == nil && mbr[510] == 0x55 && mbr[511] == 0xaa {
			list = append(list, cand{p, fi.Size()})
		}
	}
	if len(list) == 0 {
		return "", errors.New("no V.Reader update card image (an SD card image of 32 MB or more) was found")
	}
	sort.Slice(list, func(i, j int) bool { return list[i].size > list[j].size })
	return list[0].path, nil
}

// VReaderCardCheck says what is wrong with an update-card image, or nil.
func VReaderCardCheck(img []byte) error {
	if w55va91.CardFile(img, "NAND1-1/LINUX_KERNEL.BIN") == nil {
		return errors.New("this card image has no NAND1-1\\linux_kernel.bin; it does not look like a V.Reader update card")
	}
	if w55va91.CardFile(img, "LOADER/UNIQUE_KEY.BIN") == nil {
		return errors.New("this card image has no LOADER\\unique_key.bin, which the V.Reader needs to open its menu")
	}
	return nil
}

// VReaderCartOK checks that a file can be a V.Reader cartridge dump: whole
// 528-byte NAND pages (512 bytes and 16 spare), 1 to 128 MB, or a plain
// image of the cartridge's FAT file system (512-byte sectors, no spare
// bytes), as some dumping tools save it.
func VReaderCartOK(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() < 1<<20 || fi.Size() > 140<<20 {
		return false
	}
	return fi.Size()%528 == 0 || vrPlainImage(path)
}

// vrPlainImage reports a file of whole 512-byte sectors that starts with a
// FAT boot sector and is not laid out in 528-byte pages.
func vrPlainImage(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.Size()%512 != 0 || fi.Size() > vrCartChip {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var b [512]byte
	if _, err := io.ReadFull(f, b[:]); err != nil {
		return false
	}
	return fatBoot(b[:])
}

func fatBoot(b []byte) bool {
	return b[510] == 0x55 && b[511] == 0xaa && (string(b[54:57]) == "FAT" || string(b[82:85]) == "FAT")
}

// vrCartChip is the cartridges' NAND chip: Macronix 64 MB, 512-byte pages.
const vrCartChip = 64 << 20

// VReaderCartLooksRight checks the start of a dump too: a FAT boot sector
// in the first page, followed by that page's 16 spare bytes, or a plain
// file-system image. (InnoTab cartridges are made the same way on a chip
// twice the size.)
func VReaderCartLooksRight(path string) bool {
	if !VReaderCartOK(path) || InnoTabCartOK(path) {
		return false
	}
	if vrPlainImage(path) {
		return true
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var b [528]byte
	if _, err := io.ReadFull(f, b[:]); err != nil {
		return false
	}
	return fatBoot(b[:512])
}

func readVReaderCart(path string) ([]byte, error) {
	if !VReaderCartOK(path) {
		return nil, fmt.Errorf("%s is not a V.Reader cartridge dump (whole 528-byte pages, or a FAT image of the cartridge, expected)", filepath.Base(path))
	}
	b, err := os.ReadFile(path)
	if err != nil || !vrPlainImage(path) {
		return b, err
	}
	return vrPages(b), nil
}

// vrPages lays a plain file-system image out as the cartridge chip holds
// it: each 512-byte sector followed by 16 spare bytes of 0xFF, and the
// rest of the 64 MB chip erased.
func vrPages(img []byte) []byte {
	const n = vrCartChip / 512
	out := make([]byte, n*528)
	for i := range out {
		out[i] = 0xff
	}
	for s := 0; s*512 < len(img) && s < n; s++ {
		copy(out[s*528:s*528+512], img[s*512:])
	}
	return out
}

// StartVReader turns on a V.Reader with the update card in fwDir and the
// cartridge at cart (or none); its own copy of the card lives in storageDir.
func StartVReader(fwDir, storageDir, cart string) (*Session, error) {
	var cartDump []byte
	if cart != "" {
		var err error
		if cartDump, err = readVReaderCart(cart); err != nil {
			return nil, err
		}
	}
	src, err := VReaderFirmware(fwDir)
	if err != nil {
		return nil, err
	}
	livePath := filepath.Join(storageDir, "card.bin")
	img, err := os.ReadFile(livePath)
	if err != nil || len(img) < vrMinCard || VReaderCardCheck(img) != nil {
		if img, err = os.ReadFile(src); err != nil {
			return nil, err
		}
		if err := VReaderCardCheck(img); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(storageDir, 0o755); err != nil {
			return nil, err
		}
		if err := writeSynced(livePath+".tmp", img); err != nil {
			return nil, err
		}
		if err := os.Rename(livePath+".tmp", livePath); err != nil {
			return nil, err
		}
	}
	live, err := os.OpenFile(livePath, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	setIXLMode(false, nil)
	m := w55va91.New()
	m.InsertSD(img)
	if cartDump != nil {
		m.InsertCartridge(cartDump)
	}
	m.SetUniqueKey(w55va91.CardFile(img, "LOADER/UNIQUE_KEY.BIN"))
	kernel := w55va91.CardFile(img, "NAND1-1/LINUX_KERNEL.BIN")
	initrd := w55va91.Overlay(map[string]string{"etc/profile": w55va91.BootProfile})
	if err := m.LoadKernelInitrd(kernel, "", initrd); err != nil {
		live.Close()
		return nil, err
	}
	c := &vreaderCore{m: m, live: live, last: time.Now(), fwCard: src,
		pix: make([]byte, w55va91.ScreenW*w55va91.ScreenH*4), px: make([]uint32, w55va91.ScreenW*w55va91.ScreenH)}
	for i := 3; i < len(c.pix); i += 4 {
		c.pix[i] = 255
	}
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: w55va91.ScreenW, nativeH: w55va91.ScreenH}
	c.store = &s.store
	s.vr = c
	if cart != "" {
		s.cartName = filepath.Base(cart)
	}
	go s.vreaderLoop()
	return s, nil
}

// save writes the pieces of the card the console changed back to its copy.
func (c *vreaderCore) save() { c.saveTo(true) }

// saveTo writes the card's changed pieces to Storage. The pieces are copied
// at once (the console may be held for that); writing them and waiting for
// the disk is done on another thread unless wait is set, so the console does
// not stop for it.
func (c *vreaderCore) saveTo(wait bool) {
	c.last = time.Now()
	img := c.m.SDImage()
	type piece struct {
		off  int
		data []byte
	}
	var pieces []piece
	for _, k := range c.m.TakeSDChanges() {
		off := k << w55va91.SDChunkBits
		end := min(off+1<<w55va91.SDChunkBits, len(img))
		pieces = append(pieces, piece{off, append([]byte(nil), img[off:end]...)})
	}
	if len(pieces) == 0 && !wait {
		return
	}
	write := func() {
		c.saveMu.Lock()
		defer c.saveMu.Unlock()
		var err error
		for _, p := range pieces {
			if _, e := c.live.WriteAt(p.data, int64(p.off)); e != nil && err == nil {
				err = e
			}
		}
		if e := c.live.Sync(); err == nil {
			err = e
		}
		if c.store != nil {
			c.store.note(err)
		}
	}
	if wait {
		write()
	} else {
		go write()
	}
}

func (s *Session) vreaderLoop() {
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
		c := s.vr
		// Start-up (about 30 s of the console's own time, mostly waiting)
		// runs as fast as the PC allows, until the menu is about to show or
		// the screen is touched.
		fast := uint64(vrFastStart)
		if c.ixl {
			fast = ixlFastStart
		}
		if !c.touched && c.m.NowNS < fast {
			turbo = true
		}
		if !paused && !s.off {
			m := c.m
			i0 := m.CPU.Insns
			t0 := time.Now()
			// in four pieces, letting go of the session between them, so
			// a touch or key (or the window asking whether it is paused)
			// never waits long for the console
			for k := 0; k < 4; k++ {
				if k > 0 {
					s.mu.Unlock()
					s.mu.Lock()
				}
				if !s.guard(func() { m.Run(uint64(frame / 4)) }) {
					break
				}
			}
			if s.crash != "" {
				s.mu.Unlock()
				continue
			}
			if d := time.Since(t0); d > 0 && m.CPU.Insns > i0 {
				s.hostMIPS = s.hostMIPS*0.95 + float64(m.CPU.Insns-i0)/d.Seconds()/1e6*0.05
			}
			if pcm, rate := m.TakeAudio(); len(pcm) != 0 && rate != 0 && !turbo {
				s.audioIn(c.resample(pcm, rate))
			}
			if m.PoweredOff() {
				s.setOff(true)
				c.save()
			}
			s.fmu.Lock()
			if m.Screen(c.px) {
				for i, v := range c.px {
					c.pix[4*i], c.pix[4*i+1], c.pix[4*i+2] = byte(v>>16), byte(v>>8), byte(v)
				}
			}
			c.frames++
			if c.ixl {
				c.ixlPick.step(m, c.px)
			}
			if picChange(c.pix, &c.picHash) {
				c.picGen++
			}
			s.fmu.Unlock()
			if time.Since(c.last) > 30*time.Second {
				c.saveTo(false)
			}
			s.frameDone()
			select {
			case s.frameCh <- struct{}{}:
			default:
			}
		}
		s.mu.Unlock()
		s.pace.busy(time.Since(iterAt))
		if paused || s.off {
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

func (s *Session) vreaderFrame() (pix []byte, w, h int, on bool, gen uint64) {
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.vr
	if len(s.frame) != len(c.pix) {
		s.frame = make([]byte, len(c.pix))
	}
	if s.fseq != c.picGen || s.fgen == 0 {
		copy(s.frame, c.pix)
		s.fseq = c.picGen
		s.fgen = c.picGen<<1 | 1
	}
	return s.frame, s.nativeW, s.nativeH, true, s.fgen
}

// IsVReader reports whether this session is a V.Reader.
func (s *Session) IsVReader() bool { return s.vr != nil && !s.vr.ixl }

// VReaderKeys are the V.Reader's keys by name, with their place in its key
// matrix (row, column). Letters and digits are also there by themselves
// ("a", "7"): the menu takes typing from a full keyboard matrix.
var VReaderKeys = func() map[string][2]int {
	k := map[string][2]int{
		"ok": {4, 0}, "left": {5, 3}, "right": {5, 2}, "exit": {0, 7}, "help": {0, 1},
		"volup": {5, 9}, "voldown": {5, 6}, "brightness": {5, 4}, "music": {0, 0},
		"backpack": {0, 2}, "game": {0, 6}, "previous": {0, 8}, "next": {5, 0},
		"backspace": {3, 0}, "delete": {0, 9}, "space": {5, 5}, "period": {4, 1}, "caps": {4, 9},
	}
	for r, row := range w55va91.KeyCodes {
		for c, code := range row {
			if code >= 'a' && code <= 'z' || code >= '0' && code <= '9' {
				k[string(rune(code))] = [2]int{r, c}
			}
		}
	}
	return k
}()

// VReaderKey presses or releases a key named as in VReaderKeys.
func (s *Session) VReaderKey(name string, down bool) {
	k, ok := VReaderKeys[name]
	if s.vr == nil || !ok {
		return
	}
	s.mu.Lock()
	s.vr.touched = true
	s.vr.m.Key(k[0], k[1], down)
	s.mu.Unlock()
}

// VReaderPower holds or releases the V.Reader's power button. Held for a
// few seconds, it switches the console off.
func (s *Session) VReaderPower(down bool) {
	if s.vr == nil {
		return
	}
	s.mu.Lock()
	s.vr.m.PowerButton(down)
	s.mu.Unlock()
}

func (s *Session) vreaderTouch(x, y int, down bool) {
	s.mu.Lock()
	s.vr.touched = true
	s.vr.m.Touch(x, y, down)
	s.mu.Unlock()
}

func (s *Session) vreaderStop() {
	close(s.stop)
	<-s.done
	s.vr.save()
	s.vr.live.Close()
}

// vreaderUptime is the emulated time since power-on.
func (s *Session) vreaderUptime() time.Duration {
	return time.Duration(s.vr.m.NowNS)
}

// vreaderInsert swaps the cartridge while the console runs (path "" takes it
// out); the V.Reader notices at once, as with a real cartridge.
func (s *Session) vreaderInsert(path string) error {
	var dump []byte
	if path != "" {
		var err error
		if dump, err = readVReaderCart(path); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vr.m.CartridgeIn() && dump != nil {
		// out first, so the console sees a change of cartridge
		s.vr.m.InsertCartridge(nil)
		s.vr.m.Run(300e6)
	}
	s.vr.m.InsertCartridge(dump)
	s.cartName = ""
	if path != "" {
		s.cartName = filepath.Base(path)
	}
	return nil
}

func (s *Session) vreaderSave(path, version string, done func(error)) bool {
	pristine, err := os.ReadFile(s.vr.fwCard)
	if err != nil {
		if done != nil {
			done(err)
		}
		return false
	}
	s.mu.Lock()
	if s.off {
		s.mu.Unlock()
		return false
	}
	st := s.vr.m.CaptureState(pristine)
	info := StateInfo{Version: version, Cart: s.cartName, Saved: time.Now(), Uptime: float64(s.vr.m.NowNS) / 1e9}
	if s.vr.ixl {
		info.Base = ixlBaseID(s.vr.fwCard)
	}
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

func (s *Session) vreaderLoad(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := w55va91.ReadState(f, false)
	if err != nil {
		return "", err
	}
	var info StateInfo
	json.Unmarshal(st.Meta, &info)
	if s.vr.ixl && info.Base != ixlBaseID(s.vr.fwCard) {
		return "", errors.New("this state was saved before a title was added to the iXL; it no longer fits")
	}
	pristine, err := os.ReadFile(s.vr.fwCard)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if info.Cart != s.cartName {
		what := "the console with no cartridge"
		if info.Cart != "" {
			what = info.Cart
		}
		return "", fmt.Errorf("this state belongs to %s; put that in first", what)
	}
	if err := s.vr.m.RestoreState(st, pristine); err != nil {
		return "", err
	}
	s.vr.touched = true
	s.setOff(false)
	s.amu.Lock()
	s.abuf = s.abuf[:0]
	s.amu.Unlock()
	return info.Cart, nil
}

// VReaderCartTitle makes a readable title from a dump's file name, dropping
// a "v.reader_" prefix and the chip and code suffixes dumps often carry
// ("..._n23512t_c276"): "v.reader_dora_and_the_3_little_pigs_n23512t_c276"
// becomes "Dora and the 3 Little Pigs".
func VReaderCartTitle(file string) string {
	base := strings.TrimSuffix(file, filepath.Ext(file))
	// VTech's own file names: "Title280000Shrek4_V18"
	if m := vtechTitleName.FindStringSubmatch(base); m != nil {
		if t := vtechTitles[m[1]]; t != "" {
			return t
		}
		base = splitCamel(m[2])
	}
	low := strings.ToLower(base)
	// a VTech part number in front ("80-230403-103 - Mickey Mouse")
	if i := strings.Index(base, " - "); i > 0 && strings.Trim(base[:i], "0123456789-") == "" {
		base = base[i+3:]
		low = strings.ToLower(base)
	}
	for _, p := range []string{"v.reader_", "v.reader ", "vreader_", "vreader ", "innotab_", "innotab "} {
		if strings.HasPrefix(low, p) {
			base = base[len(p):]
			break
		}
	}
	words := strings.FieldsFunc(base, func(r rune) bool { return r == '_' || r == ' ' })
	// trailing chip names and codes: a word of letters then digits, or c + digits
	for len(words) > 1 {
		w := strings.ToLower(words[len(words)-1])
		if isChipWord(w) {
			words = words[:len(words)-1]
			continue
		}
		break
	}
	small := map[string]bool{"a": true, "an": true, "and": true, "the": true, "of": true, "to": true,
		"in": true, "on": true, "for": true, "from": true, "with": true}
	for i, w := range words {
		switch {
		case i > 0 && small[strings.ToLower(w)]:
			words[i] = strings.ToLower(w)
		case w != "" && w == strings.ToLower(w):
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	if len(words) == 0 {
		return file
	}
	return strings.Join(words, " ")
}

func isChipWord(w string) bool {
	digits, letters := 0, 0
	for _, r := range w {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r >= 'a' && r <= 'z':
			letters++
		default:
			return false
		}
	}
	return digits >= 3 && letters >= 1
}

var vtechTitleName = regexp.MustCompile(`^Title(\d{6})([A-Za-z0-9]+?)(?:_V\d+(?:_\d+)?)?$`)

// vtechTitles names the cartridges VTech's own file names number.
var vtechTitles = map[string]string{
	"280000": "Shrek Forever After",
}

// splitCamel puts spaces into a run-together name ("Shrek4" -> "Shrek 4").
func splitCamel(s string) string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 {
			p := rune(s[i-1])
			if r >= 'A' && r <= 'Z' && p >= 'a' && p <= 'z' || r >= '0' && r <= '9' && !(p >= '0' && p <= '9') {
				b.WriteByte(' ')
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}
