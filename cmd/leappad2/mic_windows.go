package main

import (
	"runtime"
	"time"
	"unsafe"

	"leapemu/emu"
)

// The PC's microphone, through the Windows waveIn API. It is opened only
// while the console is recording (a LeapPad2 recording widget) and closed a
// moment after it stops, so Windows shows the microphone in use only then.

var (
	pWaveInOpen          = winmm.NewProc("waveInOpen")
	pWaveInClose         = winmm.NewProc("waveInClose")
	pWaveInPrepareHeader = winmm.NewProc("waveInPrepareHeader")
	pWaveInUnprepare     = winmm.NewProc("waveInUnprepareHeader")
	pWaveInAddBuffer     = winmm.NewProc("waveInAddBuffer")
	pWaveInStart         = winmm.NewProc("waveInStart")
	pWaveInReset         = winmm.NewProc("waveInReset")
)

const micChunks = 6

var (
	micHdrs [micChunks]waveHdr
	micBufs [micChunks][]byte
)

func startMic() {
	go func() {
		runtime.LockOSThread()
		var h uintptr
		for {
			time.Sleep(10 * time.Millisecond)
			var s *emu.Session
			if app != nil {
				s = app.Sess
			}
			want := s != nil && s.MicWanted() && !app.Set.NoMic
			switch {
			case want && h == 0:
				h = micOpen()
				if h == 0 {
					time.Sleep(2 * time.Second) // no microphone: do not keep trying at once
				}
			case !want && h != 0:
				micClose(h)
				h = 0
			case h != 0:
				for i := range micHdrs {
					hd := &micHdrs[i]
					if hd.flags&whdrDone == 0 {
						continue
					}
					if n := hd.bytesRecorded; n > 0 {
						s.PushMic(micBufs[i][:n&^3])
					}
					hd.flags &^= whdrDone
					hd.bytesRecorded = 0
					pWaveInAddBuffer.Call(h, uintptr(unsafe.Pointer(hd)), unsafe.Sizeof(*hd))
				}
			}
		}
	}()
}

// micOpen opens the default recording device in the console's format and
// starts it; 0 if there is none.
func micOpen() uintptr {
	wf := waveFormat{formatTag: 1, channels: 2, samplesPerSec: emu.AudioRate, avgBytesPerSec: emu.AudioRate * 4, blockAlign: 4, bitsPerSample: 16}
	var h uintptr
	const waveMapper = 0xFFFFFFFF
	if r, _, _ := pWaveInOpen.Call(uintptr(unsafe.Pointer(&h)), waveMapper, uintptr(unsafe.Pointer(&wf)), 0, 0, 0); r != 0 || h == 0 {
		return 0
	}
	for i := range micBufs {
		if micBufs[i] == nil {
			micBufs[i] = make([]byte, audioChunk)
		}
		micHdrs[i] = waveHdr{data: uintptr(unsafe.Pointer(&micBufs[i][0])), bufferLength: audioChunk}
		pWaveInPrepareHeader.Call(h, uintptr(unsafe.Pointer(&micHdrs[i])), unsafe.Sizeof(micHdrs[i]))
		pWaveInAddBuffer.Call(h, uintptr(unsafe.Pointer(&micHdrs[i])), unsafe.Sizeof(micHdrs[i]))
	}
	pWaveInStart.Call(h)
	return h
}

func micClose(h uintptr) {
	pWaveInReset.Call(h)
	for i := range micHdrs {
		pWaveInUnprepare.Call(h, uintptr(unsafe.Pointer(&micHdrs[i])), unsafe.Sizeof(micHdrs[i]))
	}
	pWaveInClose.Call(h)
}
