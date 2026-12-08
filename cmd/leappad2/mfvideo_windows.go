package main

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"leapemu/systems/ios"
)

// Movies in emulated iOS apps (H.264 in .mp4/.m4v/.mov) are decoded by
// Windows through Media Foundation's source reader, with its video
// processing turned on so that it hands back RGB32 frames. Hopper carries
// no video decoder of its own; without Media Foundation the movies stay a
// black view of the right length.

func init() { ios.HostVideo = mfOpenVideo }

var (
	pMFCreateAttributes = modMFPlat.NewProc("MFCreateAttributes")

	mfReaderEnableVideoProcessing = guid{0xfb394f3d, 0xccf1, 0x42ee, [8]byte{0xbb, 0xb3, 0xf9, 0xb8, 0x45, 0xd5, 0x68, 0x1d}}
	mfMediaTypeVideo              = guid{0x73646976, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	mfVideoFormatRGB32            = guid{0x00000016, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	mfMTFrameSize                 = guid{0x1652c33d, 0xd6b2, 0x4012, [8]byte{0xb8, 0x34, 0x72, 0x03, 0x08, 0x49, 0xa3, 0x7d}}
	mfMTDefaultStride             = guid{0x644b4e48, 0x1e02, 0x4516, [8]byte{0xb0, 0xeb, 0xc0, 0x1c, 0xa9, 0xd4, 0x9a, 0xc6}}
)

const (
	firstVideoStream = 0xfffffffc
	vGetUINT64       = 8
	vSetUINT32       = 21
)

type mfFrame struct {
	rgba []byte
	w, h int
	t    float64
}

// mfVideo decodes on its own locked OS thread (COM objects stay there) a
// couple of frames ahead of the player.
type mfVideo struct {
	frames chan mfFrame
	stop   chan struct{}
}

func (v *mfVideo) Next() ([]byte, int, int, float64, bool) {
	f, ok := <-v.frames
	if !ok {
		return nil, 0, 0, 0, false
	}
	return f.rgba, f.w, f.h, f.t, true
}

func (v *mfVideo) Close() {
	select {
	case <-v.stop:
	default:
		close(v.stop)
	}
	for range v.frames { // let the decoder finish
	}
}

func mfOpenVideo(data []byte, ext string) ios.VideoStream {
	if len(data) == 0 || modMFPlat.Load() != nil || modMFReadWrite.Load() != nil || pMFCreateAttributes.Find() != nil {
		return nil
	}
	if ext == "" {
		ext = ".mp4"
	}
	f, err := os.CreateTemp("", "hopper-movie-*"+ext)
	if err != nil {
		return nil
	}
	name := f.Name()
	_, err = f.Write(data)
	f.Close()
	if err != nil {
		os.Remove(name)
		return nil
	}
	v := &mfVideo{frames: make(chan mfFrame, 2), stop: make(chan struct{})}
	ready := make(chan bool, 1)
	go v.decode(name, ready)
	if !<-ready {
		return nil
	}
	return v
}

func (v *mfVideo) decode(name string, ready chan<- bool) {
	defer close(v.frames)
	defer os.Remove(name)
	started := false
	defer func() {
		if !started {
			ready <- false
		}
	}()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr, _, _ := pCoInitializeEx.Call(0, 0); !failed(hr) { // COINIT_MULTITHREADED
		defer pCoUninitialize.Call()
	}
	mfOnce.Do(func() {
		r, _, _ := pMFStartup.Call(mfVersion, 0)
		mfOK = !failed(r)
	})
	if !mfOK {
		return
	}
	abs, _ := filepath.Abs(name)
	url, err := syscall.UTF16PtrFromString(abs)
	if err != nil {
		return
	}
	var attr uintptr
	if r, _, _ := pMFCreateAttributes.Call(uintptr(unsafe.Pointer(&attr)), 1); failed(r) || attr == 0 {
		return
	}
	comCall(attr, vSetUINT32, uintptr(unsafe.Pointer(&mfReaderEnableVideoProcessing)), 1)
	var reader uintptr
	r, _, _ := pMFCreateSourceReaderFromURL.Call(uintptr(unsafe.Pointer(url)), attr, uintptr(unsafe.Pointer(&reader)))
	release(attr)
	if failed(r) || reader == 0 {
		return
	}
	defer release(reader)
	comCall(reader, vSetStreamSelection, allStreams, 0)
	if failed(comCall(reader, vSetStreamSelection, firstVideoStream, 1)) {
		return
	}
	var mt uintptr
	if r, _, _ := pMFCreateMediaType.Call(uintptr(unsafe.Pointer(&mt))); failed(r) || mt == 0 {
		return
	}
	comCall(mt, vSetGUID, uintptr(unsafe.Pointer(&mfMTMajorType)), uintptr(unsafe.Pointer(&mfMediaTypeVideo)))
	comCall(mt, vSetGUID, uintptr(unsafe.Pointer(&mfMTSubtype)), uintptr(unsafe.Pointer(&mfVideoFormatRGB32)))
	hr := comCall(reader, vSetCurrentMediaType, firstVideoStream, 0, mt)
	release(mt)
	if failed(hr) {
		return
	}
	var cur uintptr
	if failed(comCall(reader, vGetCurrentMediaType, firstVideoStream, uintptr(unsafe.Pointer(&cur)))) || cur == 0 {
		return
	}
	var size uint64
	var stride int32
	comCall(cur, vGetUINT64, uintptr(unsafe.Pointer(&mfMTFrameSize)), uintptr(unsafe.Pointer(&size)))
	haveStride := !failed(comCall(cur, vGetUINT32, uintptr(unsafe.Pointer(&mfMTDefaultStride)), uintptr(unsafe.Pointer(&stride))))
	release(cur)
	w, h := int(size>>32), int(uint32(size))
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return
	}
	started = true
	ready <- true

	for {
		select {
		case <-v.stop:
			return
		default:
		}
		var stream, flags uint32
		var ts int64
		var sample uintptr
		if failed(comCall(reader, vReadSample, firstVideoStream, 0,
			uintptr(unsafe.Pointer(&stream)), uintptr(unsafe.Pointer(&flags)),
			uintptr(unsafe.Pointer(&ts)), uintptr(unsafe.Pointer(&sample)))) {
			return
		}
		var frame []byte
		if sample != 0 {
			var buf uintptr
			if !failed(comCall(sample, vConvertToContiguousBuffer, uintptr(unsafe.Pointer(&buf)))) && buf != 0 {
				var p uintptr
				var max, n uint32
				if !failed(comCall(buf, vLock, uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&max)), uintptr(unsafe.Pointer(&n)))) {
					if p != 0 && int(n) >= w*h*4 {
						frame = bgrxToRGBA(unsafe.Slice((*byte)(unsafe.Pointer(p)), n), w, h, stride, haveStride)
					}
					comCall(buf, vUnlock)
				}
				release(buf)
			}
			release(sample)
		}
		if frame != nil {
			select {
			case v.frames <- mfFrame{rgba: frame, w: w, h: h, t: float64(ts) / 1e7}:
			case <-v.stop:
				return
			}
		}
		if flags&(readerfEndOfStream|readerfError) != 0 {
			return
		}
	}
}

// bgrxToRGBA turns Media Foundation's RGB32 (B, G, R, X bytes) into RGBA
// rows from the top. A negative stride, or none given (RGB's default), means
// the rows run from the bottom.
func bgrxToRGBA(src []byte, w, h int, stride int32, haveStride bool) []byte {
	pitch := len(src) / h
	bottomUp := !haveStride || stride < 0
	if haveStride {
		if s := int(stride); s < 0 {
			pitch = -s
		} else if s > 0 {
			pitch = s
		}
	}
	if pitch < w*4 || pitch*h > len(src) {
		return nil
	}
	out := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		sy := y
		if bottomUp {
			sy = h - 1 - y
		}
		row := src[sy*pitch : sy*pitch+w*4]
		o := out[y*w*4 : (y+1)*w*4]
		for x := 0; x < w; x++ {
			o[4*x], o[4*x+1], o[4*x+2], o[4*x+3] = row[4*x+2], row[4*x+1], row[4*x], 255
		}
	}
	return out
}
