package main

import (
	"runtime"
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
)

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
		for {
			time.Sleep(5 * time.Millisecond)
			if app == nil {
				continue
			}
			queued := 0
			for i := range audioHdrs {
				if audioHdrs[i].flags&whdrInQueue != 0 {
					queued++
				}
			}
			if queued == 0 {
				playing = false
			}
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
				if app.AudioBuffered() < audioChunk {
					break
				}
				n := app.PullAudio(audioBufs[i])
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
