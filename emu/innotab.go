package emu

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"leapemu/systems/gpl32900"
)

// The VTech InnoTab 2 runs behind the same Session as the other consoles: a
// Session with it set runs the GPL32900 (ARM1176) machine.
//
// Its firmware is a dump of the tablet's built-in memory (the eMMC chip,
// "userdata.bin", about 2 GB), which holds the boot package, the system and
// the family's profiles; optionally the chip's own registers beside it
// ("ecsd_csd.bin", 544 bytes). Hopper never changes the dump: what the
// console writes is kept in Storage\InnoTab2\changes.bin, in 64 KB pieces,
// and laid over the dump at the next start.

type innotabCore struct {
	store   *storeStatus
	m       *gpl32900.Machine
	disk    *gpl32900.Disk
	dump    *os.File
	cart    *os.File // the cartridge in the slot, or nil
	pix     []byte   // last frame, RGBA
	px      []uint32
	frames  uint64
	picGen  uint64
	picHash uint64
	changes *chunkStore
	last    time.Time
	touched bool
	// the sound, resampled to AudioRate
	rsPos  float64
	rsPrev [2]int16
	pcm    []byte
}

// itFastStart is how much of start-up runs unpaced: the profile screen
// comes about 35 s after power-on.
const itFastStart = 33e9

const itMinDump = 256 << 20

// InnoTabFirmware finds the memory dump in dir (the largest file of at
// least 256 MB with the InnoTab's partition table and "SDMM" header) and
// the chip's registers beside it ("" when there are none).
func InnoTabFirmware(dir string) (dump, regs string, err error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		// A dump kept under another spelling of the folder ("InnoTab",
		// "Innotab 2") is still found.
		if alt := innotabAltDir(dir); alt != "" {
			return InnoTabFirmware(alt)
		}
		return "", "", fmt.Errorf("the folder %s does not exist yet: put the tablet's userdata.bin (and ecsd_csd.bin) in it", dir)
	}
	type cand struct {
		path string
		size int64
	}
	var list []cand
	for _, e := range ents {
		p := filepath.Join(dir, e.Name())
		fi, err := e.Info()
		if err != nil || e.IsDir() {
			continue
		}
		switch {
		case fi.Size() == 544:
			regs = p
		case fi.Size() >= itMinDump && fi.Size()%512 == 0 && InnoTabDumpOK(p):
			list = append(list, cand{p, fi.Size()})
		}
	}
	if len(list) == 0 {
		return "", "", errors.New("no InnoTab 2 memory dump (userdata.bin, about 2 GB) was found")
	}
	sort.Slice(list, func(i, j int) bool { return list[i].size > list[j].size })
	return list[0].path, regs, nil
}

// InnoTabDumpOK checks the start of a file: a partition table, then
// VTech's "SDMM" header in the next sector.
func InnoTabDumpOK(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var b [1024]byte
	if _, err := io.ReadFull(f, b[:]); err != nil {
		return false
	}
	return b[510] == 0x55 && b[511] == 0xaa && bytes.Contains(b[512:], []byte("SDMM"))
}

// StartInnoTab turns on an InnoTab 2 with the dump in fwDir; what it
// writes is kept in storageDir.
func StartInnoTab(fwDir, storageDir, cart string) (*Session, error) {
	dumpPath, regsPath, err := InnoTabFirmware(fwDir)
	if err != nil {
		return nil, err
	}
	var regs []byte
	if regsPath != "" {
		regs, _ = os.ReadFile(regsPath)
	}
	f, err := os.Open(dumpPath)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	disk := gpl32900.NewDisk(f, fi.Size())
	if err := os.MkdirAll(storageDir, 0o755); err != nil {
		f.Close()
		return nil, err
	}
	cs, err := openChunkStore(filepath.Join(storageDir, "changes.bin"), fi.Size())
	if err != nil {
		f.Close()
		return nil, err
	}
	if err := cs.load(disk); err != nil {
		cs.close()
		f.Close()
		return nil, err
	}
	m := gpl32900.New()
	if err := m.LoadFromDisk(disk, regs); err != nil {
		cs.close()
		f.Close()
		return nil, fmt.Errorf("the memory dump does not start: %v", err)
	}
	c := &innotabCore{m: m, disk: disk, dump: f, changes: cs, last: time.Now(),
		pix: make([]byte, gpl32900.ScreenW*gpl32900.ScreenH*4), px: make([]uint32, gpl32900.ScreenW*gpl32900.ScreenH)}
	for i := 3; i < len(c.pix); i += 4 {
		c.pix[i] = 255
	}
	if cart != "" {
		if err := c.insert(cart); err != nil {
			cs.close()
			f.Close()
			return nil, err
		}
	}
	m.Boot()
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: gpl32900.ScreenW, nativeH: gpl32900.ScreenH}
	c.store = &s.store
	s.it = c
	if cart != "" {
		s.cartName = filepath.Base(cart)
	}
	go s.innotabLoop()
	return s, nil
}

// resample turns the machine's stereo samples at rate into AudioRate bytes.
func (c *innotabCore) resample(in []int16, rate int) []byte {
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

// save writes the pieces the console changed to Storage: copied at once,
// written on another thread unless wait is set.
func (c *innotabCore) save(wait bool) {
	c.last = time.Now()
	ch := c.disk.TakeChanges()
	if len(ch) == 0 && !wait {
		return
	}
	write := func() {
		err := c.changes.write(ch)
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

func (s *Session) innotabLoop() {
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
		c := s.it
		if !c.touched && c.m.NowNS < itFastStart {
			turbo = true // start-up: mostly waiting, as fast as the PC allows
		}
		if !paused && !s.off {
			m := c.m
			i0 := m.CPU.Insns
			t0 := time.Now()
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
			if pcm, rate := m.TakeAudio(); len(pcm) != 0 && !turbo {
				s.audioIn(c.resample(pcm, rate))
			}
			s.fmu.Lock()
			m.Frame(c.px)
			for i, v := range c.px {
				c.pix[4*i], c.pix[4*i+1], c.pix[4*i+2] = byte(v>>16), byte(v>>8), byte(v)
			}
			c.frames++
			if picChange(c.pix, &c.picHash) {
				c.picGen++
			}
			s.fmu.Unlock()
			if time.Since(c.last) > 30*time.Second {
				c.save(false)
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

func (s *Session) innotabFrame() (pix []byte, w, h int, on bool, gen uint64) {
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.it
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

// IsInnoTab reports whether this session is an InnoTab 2.
func (s *Session) IsInnoTab() bool { return s.it != nil }

// InnoTabButtons are the InnoTab 2's buttons by name: Home (the console
// calls it Exit), Help, volume, brightness, the camera's shutter and power.
var InnoTabButtons = map[string]int{
	"home": gpl32900.BtnExit, "help": gpl32900.BtnHelp,
	"voldown": gpl32900.BtnVolDn, "volup": gpl32900.BtnVolUp,
	"brightdown": gpl32900.BtnBrightDn, "brightup": gpl32900.BtnBrightUp,
	"shutter": gpl32900.BtnShutter, "power": gpl32900.BtnPower,
}

// InnoTabButton presses or releases a button named as in InnoTabButtons.
func (s *Session) InnoTabButton(name string, down bool) {
	b, ok := InnoTabButtons[strings.ToLower(name)]
	if s.it == nil || !ok {
		return
	}
	s.mu.Lock()
	s.it.touched = true
	s.it.m.SetButton(b, down)
	s.mu.Unlock()
}

func (s *Session) innotabTouch(x, y int, down bool) {
	s.mu.Lock()
	s.it.touched = true
	s.it.m.Touch(down, x, y)
	s.mu.Unlock()
}

func (s *Session) innotabStop() {
	close(s.stop)
	<-s.done
	s.it.save(true)
	s.it.changes.close()
	s.it.dump.Close()
	if s.it.cart != nil {
		s.it.cart.Close()
	}
}

// insert puts the cartridge dump at path in the slot ("" empties it).
func (c *innotabCore) insert(path string) error {
	if path == "" {
		c.m.InsertCartridge(nil, 0)
		if c.cart != nil {
			c.cart.Close()
			c.cart = nil
		}
		return nil
	}
	if !InnoTabCartOK(path) {
		return fmt.Errorf("%s is not an InnoTab cartridge dump", filepath.Base(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	c.m.InsertCartridge(f, fi.Size())
	if c.cart != nil {
		c.cart.Close()
	}
	c.cart = f
	return nil
}

// innotabInsert swaps the cartridge while the tablet runs; it notices, as
// with a real one.
func (s *Session) innotabInsert(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.it.insert(path); err != nil {
		return err
	}
	s.cartName = filepath.Base(path)
	if path == "" {
		s.cartName = ""
	}
	return nil
}

func (s *Session) innotabUptime() time.Duration { return time.Duration(s.it.m.NowNS) }

// chunkStore is Storage\InnoTab2\changes.bin: a header, then records of
// (chunk number, 8 bytes; the chunk, 64 KB). A chunk written again is
// written over its record; a new one is added at the end.
type chunkStore struct {
	mu   sync.Mutex
	f    *os.File
	at   map[int64]int64 // chunk -> offset of its record
	end  int64
	size int64
}

const chunkMagic = "Hopper InnoTab2\x00"

func openChunkStore(path string, diskSize int64) (*chunkStore, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	cs := &chunkStore{f: f, at: map[int64]int64{}, size: diskSize}
	var h [24]byte
	n, _ := f.ReadAt(h[:], 0)
	if n == 0 { // new
		copy(h[:16], chunkMagic)
		binary.LittleEndian.PutUint64(h[16:], uint64(diskSize))
		if _, err := f.WriteAt(h[:], 0); err != nil {
			f.Close()
			return nil, err
		}
		cs.end = 24
		return cs, nil
	}
	if n < 24 || string(h[:16]) != chunkMagic {
		f.Close()
		return nil, fmt.Errorf("%s is not Hopper's InnoTab storage", path)
	}
	if int64(binary.LittleEndian.Uint64(h[16:])) != diskSize {
		f.Close()
		return nil, fmt.Errorf("%s was made with a different memory dump; move it aside to start from the dump as it is", path)
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	rec := int64(8 + gpl32900.DiskChunk)
	cs.end = 24 + (fi.Size()-24)/rec*rec // a record cut short (a crash) is dropped
	for off := int64(24); off < cs.end; off += rec {
		var k [8]byte
		if _, err := f.ReadAt(k[:], off); err != nil {
			break
		}
		cs.at[int64(binary.LittleEndian.Uint64(k[:]))] = off
	}
	return cs, nil
}

// load lays the saved chunks over the disk.
func (cs *chunkStore) load(d *gpl32900.Disk) error {
	buf := make([]byte, gpl32900.DiskChunk)
	for ci, off := range cs.at {
		if _, err := cs.f.ReadAt(buf, off+8); err != nil {
			return fmt.Errorf("reading the InnoTab's storage: %v", err)
		}
		d.PutChunk(ci, buf)
	}
	return nil
}

func (cs *chunkStore) write(ch map[int64][]byte) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	keys := make([]int64, 0, len(ch))
	for k := range ch {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	var first error
	for _, ci := range keys {
		off, ok := cs.at[ci]
		if !ok {
			off = cs.end
		}
		var k [8]byte
		binary.LittleEndian.PutUint64(k[:], uint64(ci))
		if _, err := cs.f.WriteAt(append(k[:], ch[ci]...), off); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		if !ok {
			cs.at[ci] = off
			cs.end += int64(8 + gpl32900.DiskChunk)
		}
	}
	if err := cs.f.Sync(); err != nil && first == nil {
		first = err
	}
	return first
}

func (cs *chunkStore) close() {
	cs.mu.Lock()
	cs.f.Close()
	cs.mu.Unlock()
}

// innotabCartSize is an InnoTab cartridge dump: a 1 Gbit NAND chip read
// with its spare bytes (262144 pages of 512 + 16 bytes).
const innotabCartSize = 262144 * 528

// InnoTabCartOK checks that a file is an InnoTab cartridge dump: the size
// of one, with a FAT boot sector in its first page. (A MobiGo 2's NAND
// dump has the same size but no FAT there; V.Reader books are made the
// same way on half-size chips.)
func InnoTabCartOK(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.Size() != innotabCartSize {
		return false
	}
	var b [528]byte
	if _, err := io.ReadFull(f, b[:]); err != nil {
		return false
	}
	return b[510] == 0x55 && b[511] == 0xaa && (string(b[54:57]) == "FAT" || string(b[82:85]) == "FAT")
}

// innotabAltDir looks beside dir for another folder named like the
// InnoTab's (any spelling starting "innotab") that holds a dump.
func innotabAltDir(dir string) string {
	parent := filepath.Dir(dir)
	ents, err := os.ReadDir(parent)
	if err != nil {
		return ""
	}
	for _, e := range ents {
		n := strings.ToLower(strings.ReplaceAll(e.Name(), " ", ""))
		p := filepath.Join(parent, e.Name())
		if !e.IsDir() || p == dir || !strings.HasPrefix(n, "innotab") {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			if d, _, err := InnoTabFirmware2(p); err == nil && d != "" {
				return p
			}
		}
	}
	return ""
}

// InnoTabFirmware2 is InnoTabFirmware without the folder fallback.
func InnoTabFirmware2(dir string) (string, string, error) {
	if _, err := os.ReadDir(dir); err != nil {
		return "", "", err
	}
	return InnoTabFirmware(dir)
}
