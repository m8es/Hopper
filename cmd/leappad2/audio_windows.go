package main

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"leapemu/emu"
)

// Sound output through the Windows waveOut API: a small pool of buffers is
// refilled from the emulator's sound queue and handed to the device.

var (
	winmm                 = syscall.NewLazyDLL("winmm.dll")
	pWaveOutOpen          = winmm.NewProc("waveOutOpen")
	pWaveOutPrepareHeader = winmm.NewProc("waveOutPrepareHeader")
	pWaveOutWrite         = winmm.NewProc("waveOutWrite")
)

type waveFormat struct {
	formatTag      uint16
	channels       uint16
	samplesPerSec  uint32
	avgBytesPerSec uint32
	blockAlign     uint16
	bitsPerSample  uint16
	cbSize         uint16
}

type waveHdr struct {
	data          uintptr
	bufferLength  uint32
	bytesRecorded uint32
	user          uintptr
	flags         uint32
	loops         uint32
	next          uintptr
	reserved      uintptr
}

const (
	whdrDone     = 1
	whdrPrepared = 2
	whdrInQueue  = 0x10

	audioChunk  = emu.AudioRate * 4 / 50 // 20 ms
	audioChunks = 10
	audioTarget = 6 * audioChunk // the sound kept queued (see the start-up wait)
)

// soundStats is what the sound output did since hopper-gpu.log last asked
// (emu.SoundInfo): how often the card's queue ran dry while playing, and
// the least sound queued.
var soundStats struct {
	sync.Mutex
	dry      int
	minQueue int // bytes queued at the card and waiting, least seen; -1: none
	playing  bool
}

func init() {
	soundStats.minQueue = -1
	emu.SoundInfo = func() string {
		st := &soundStats
		st.Lock()
		defer st.Unlock()
		s := "sound: not playing"
		if st.minQueue >= 0 {
			s = fmt.Sprintf("sound: ran dry %d times, least queued %d ms", st.dry, st.minQueue*1000/(emu.AudioRate*4))
		}
		st.dry, st.minQueue = 0, -1
		return s
	}
}

// Kept in package variables so the memory Windows holds on to stays alive.
var (
	audioHdrs [audioChunks]waveHdr
	audioBufs [audioChunks][]byte
)

// startAudio opens the default sound device and plays the tablet's sound
// until the program exits. Without a sound device it quietly does nothing.
func startAudio() {
	go func() {
		runtime.LockOSThread()
		wf := waveFormat{formatTag: 1, channels: 2, samplesPerSec: emu.AudioRate, avgBytesPerSec: emu.AudioRate * 4, blockAlign: 4, bitsPerSample: 16}
		var h uintptr
		const waveMapper = 0xFFFFFFFF
		if r, _, _ := pWaveOutOpen.Call(uintptr(unsafe.Pointer(&h)), waveMapper, uintptr(unsafe.Pointer(&wf)), 0, 0, 0); r != 0 || h == 0 {
			return
		}
		for i := range audioBufs {
			audioBufs[i] = make([]byte, audioChunk)
			audioHdrs[i].data = uintptr(unsafe.Pointer(&audioBufs[i][0]))
			audioHdrs[i].bufferLength = audioChunk
			pWaveOutPrepareHeader.Call(h, uintptr(unsafe.Pointer(&audioHdrs[i])), unsafe.Sizeof(audioHdrs[i]))
		}
		playing := false
		fill := float64(audioTarget) // sound queued, averaged
		for {
			time.Sleep(5 * time.Millisecond)
			if app == nil {
				continue
			}
			queued, queuedBytes := 0, 0
			for i := range audioHdrs {
				if audioHdrs[i].flags&whdrInQueue != 0 {
					queued++
					queuedBytes += int(audioHdrs[i].bufferLength)
				}
			}
			soundStats.Lock()
			if playing {
				if queued == 0 {
					soundStats.dry++
				}
				if q := queuedBytes + app.AudioBuffered(); soundStats.minQueue < 0 || q < soundStats.minQueue {
					soundStats.minQueue = q
				}
			}
			soundStats.Unlock()
			if queued == 0 {
				playing = false
			}
			fill += (float64(queuedBytes+app.AudioBuffered()) - fill) * 0.02
			// After silence, let 120 ms collect before starting: that is how
			// much is then kept queued at the sound card, so a console frame
			// that takes longer than its time (a page being drawn, a book
			// opening) does not run the sound dry and stutter.
			if !playing && app.AudioBuffered() < 6*audioChunk {
				continue
			}
			for i := range audioHdrs {
				hd := &audioHdrs[i]
				if hd.flags&whdrInQueue != 0 {
					continue
				}
				// whole blocks only: scraps of a frame's sound with gaps
				// between them are heard as crackle when the console runs
				// a little slow; running dry instead rebuffers cleanly
				if app.AudioBuffered() < audioChunk+audioChunk/64+8 {
					break
				}
				n := app.PullAudioStretched(audioBufs[i], audioRatio(fill))
				if n == 0 {
					break
				}
				hd.bufferLength = uint32(n)
				hd.flags &^= whdrDone
				if r, _, _ := pWaveOutWrite.Call(h, uintptr(unsafe.Pointer(hd)), unsafe.Sizeof(*hd)); r != 0 {
					break
				}
				playing = true
			}
		}
	}()
}

// audioRatio is how much faster than it plays the console's sound is
// taken, from how much is queued (averaged): up to half a percent either
// way, so the queue stays near audioTarget however the console's frames
// and the sound card's clock differ (frames locked to a 59.94 Hz monitor
// run 0.1% slow). Too little to hear as pitch.
func audioRatio(fill float64) float64 {
	off := (fill - audioTarget) / audioTarget
	return 1 + 0.005*min(max(off, -1), 1)
}
