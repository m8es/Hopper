package emu

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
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
	m       *w55va91.Machine
	pix     []byte // last frame, RGBA
	px      []uint32
	frames  uint64
	live    *os.File // Storage\VReader\card.bin, written back piece by piece
	last    time.Time
	touched bool
}

// vrFastStart is how much of start-up runs unpaced: the menu's first picture
// comes about 31 s after power-on.
const vrFastStart = 29e9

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

// StartVReader turns on a V.Reader with the update card in fwDir; its own
// copy of the card lives in storageDir.
func StartVReader(fwDir, storageDir string) (*Session, error) {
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
	m := w55va91.New()
	m.InsertSD(img)
	m.SetUniqueKey(w55va91.CardFile(img, "LOADER/UNIQUE_KEY.BIN"))
	kernel := w55va91.CardFile(img, "NAND1-1/LINUX_KERNEL.BIN")
	initrd := w55va91.Overlay(map[string]string{"etc/profile": w55va91.BootProfile})
	if err := m.LoadKernelInitrd(kernel, "", initrd); err != nil {
		live.Close()
		return nil, err
	}
	c := &vreaderCore{m: m, live: live, last: time.Now(),
		pix: make([]byte, w55va91.ScreenW*w55va91.ScreenH*4), px: make([]uint32, w55va91.ScreenW*w55va91.ScreenH)}
	for i := 3; i < len(c.pix); i += 4 {
		c.pix[i] = 255
	}
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: w55va91.ScreenW, nativeH: w55va91.ScreenH}
	s.vr = c
	go s.vreaderLoop()
	return s, nil
}

// save writes the pieces of the card the console changed back to its copy.
func (c *vreaderCore) save() {
	img := c.m.SDImage()
	for _, k := range c.m.TakeSDChanges() {
		off := k << w55va91.SDChunkBits
		end := min(off+1<<w55va91.SDChunkBits, len(img))
		c.live.WriteAt(img[off:end], int64(off))
	}
	c.live.Sync()
	c.last = time.Now()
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
		s.mu.Lock()
		paused, turbo := s.paused, s.turbo
		c := s.vr
		// Start-up (about 30 s of the console's own time, mostly waiting)
		// runs as fast as the PC allows, until the menu is about to show or
		// the screen is touched.
		if !c.touched && c.m.NowNS < vrFastStart {
			turbo = true
		}
		if !paused && !s.off {
			m := c.m
			i0 := m.CPU.Insns
			t0 := time.Now()
			m.Run(uint64(frame))
			if d := time.Since(t0); d > 0 && m.CPU.Insns > i0 {
				s.hostMIPS = s.hostMIPS*0.95 + float64(m.CPU.Insns-i0)/d.Seconds()/1e6*0.05
			}
			if m.PoweredOff() {
				s.off = true
				c.save()
			}
			s.fmu.Lock()
			if m.Screen(c.px) {
				for i, v := range c.px {
					c.pix[4*i], c.pix[4*i+1], c.pix[4*i+2] = byte(v>>16), byte(v>>8), byte(v)
				}
			}
			c.frames++
			s.fmu.Unlock()
			if time.Since(c.last) > 30*time.Second {
				c.save()
			}
			s.vsyncs.Add(1)
			select {
			case s.frameCh <- struct{}{}:
			default:
			}
		}
		s.mu.Unlock()
		if paused || s.off {
			time.Sleep(20 * time.Millisecond)
			next = time.Now()
			winStart, winFrames = time.Now(), 0
			continue
		}
		winFrames++
		next = next.Add(frame)
		now := time.Now()
		if turbo {
			next = now
		} else if d := next.Sub(now); d > 0 {
			time.Sleep(d)
		} else if d < -200*time.Millisecond {
			next = now
		}
		if el := time.Since(winStart); el >= time.Second {
			s.mu.Lock()
			s.speed = float64(winFrames) * float64(frame) / float64(el)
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
	if s.fseq != c.frames || s.fgen == 0 {
		copy(s.frame, c.pix)
		s.fseq = c.frames
		s.fgen = c.frames<<1 | 1
	}
	return s.frame, w55va91.ScreenW, w55va91.ScreenH, true, s.fgen
}

// IsVReader reports whether this session is a V.Reader.
func (s *Session) IsVReader() bool { return s.vr != nil }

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
