package main

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"leapemu/systems/ios"
)

// Compressed sound for emulated iOS apps (AAC in .m4a, MP3 and the like)
// is decoded by Windows itself through Media Foundation's source reader,
// which ships with Windows. Hopper carries no decoder of its own for
// these formats. Without Media Foundation (Windows N editions without the
// media pack) those sounds simply stay silent.

func init() { ios.HostDecoder = mfDecode }

var (
	pCoUninitialize              = ole32.NewProc("CoUninitialize")
	modMFPlat                    = syscall.NewLazyDLL("mfplat.dll")
	pMFStartup                   = modMFPlat.NewProc("MFStartup")
	pMFCreateMediaType           = modMFPlat.NewProc("MFCreateMediaType")
	modMFReadWrite               = syscall.NewLazyDLL("mfreadwrite.dll")
	pMFCreateSourceReaderFromURL = modMFReadWrite.NewProc("MFCreateSourceReaderFromURL")

	mfOnce sync.Once
	mfOK   bool
	mfMu   sync.Mutex
)

type guid struct {
	d1     uint32
	d2, d3 uint16
	d4     [8]byte
}

var (
	mfMTMajorType      = guid{0x48eba18e, 0xf8c9, 0x4687, [8]byte{0xbf, 0x11, 0x0a, 0x74, 0xc9, 0xf9, 0x6a, 0x8f}}
	mfMTSubtype        = guid{0xf7e34c9a, 0x42e8, 0x4714, [8]byte{0xb7, 0x4b, 0xcb, 0x29, 0xd7, 0x2c, 0x35, 0xe5}}
	mfMTAudioChannels  = guid{0x37e48bf5, 0x645e, 0x4c5b, [8]byte{0x89, 0xde, 0xad, 0xa9, 0xe2, 0x9b, 0x69, 0x6a}}
	mfMTAudioRate      = guid{0x5faeeae7, 0x0290, 0x4c31, [8]byte{0x9e, 0x8a, 0xc5, 0x34, 0xf6, 0x8d, 0x9d, 0xba}}
	mfMediaTypeAudio   = guid{0x73647561, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	mfAudioFormatFloat = guid{0x00000003, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
)

const (
	mfVersion          = 0x00020070
	firstAudioStream   = 0xfffffffd
	allStreams         = 0xfffffffe
	readerfError       = 1
	readerfEndOfStream = 2
)

// vtable method numbers (IUnknown is 0-2)
const (
	vRelease = 2
	// IMFAttributes (and IMFMediaType)
	vGetUINT32 = 7
	vSetGUID   = 24
	// IMFSourceReader
	vSetStreamSelection  = 4
	vGetCurrentMediaType = 6
	vSetCurrentMediaType = 7
	vReadSample          = 9
	// IMFSample
	vConvertToContiguousBuffer = 41
	// IMFMediaBuffer
	vLock   = 3
	vUnlock = 4
)

func comCall(obj uintptr, method int, args ...uintptr) uintptr {
	vt := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vt + uintptr(method)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

func failed(hr uintptr) bool { return int32(hr) < 0 }

func release(obj uintptr) {
	if obj != 0 {
		comCall(obj, vRelease)
	}
}

// mfDecode decodes a whole compressed sound file to interleaved float
// samples. ext is the file's extension (".m4a", ".mp3", ...), which helps
// Media Foundation pick the container.
func mfDecode(data []byte, ext string) (pcm []float32, channels int, rate float64) {
	if len(data) == 0 || modMFPlat.Load() != nil || modMFReadWrite.Load() != nil {
		return nil, 0, 0
	}
	mfMu.Lock()
	defer mfMu.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := pCoInitializeEx.Call(0, 0) // COINIT_MULTITHREADED
	if !failed(hr) {
		defer pCoUninitialize.Call()
	}
	mfOnce.Do(func() {
		r, _, _ := pMFStartup.Call(mfVersion, 0)
		mfOK = !failed(r)
	})
	if !mfOK {
		return nil, 0, 0
	}
	if ext == "" {
		ext = ".m4a"
	}
	f, err := os.CreateTemp("", "hopper-sound-*"+ext)
	if err != nil {
		return nil, 0, 0
	}
	name := f.Name()
	defer os.Remove(name)
	_, err = f.Write(data)
	f.Close()
	if err != nil {
		return nil, 0, 0
	}
	abs, _ := filepath.Abs(name)
	url, err := syscall.UTF16PtrFromString(abs)
	if err != nil {
		return nil, 0, 0
	}

	var reader uintptr
	if r, _, _ := pMFCreateSourceReaderFromURL.Call(uintptr(unsafe.Pointer(url)), 0, uintptr(unsafe.Pointer(&reader))); failed(r) || reader == 0 {
		return nil, 0, 0
	}
	defer release(reader)
	comCall(reader, vSetStreamSelection, allStreams, 0)
	if failed(comCall(reader, vSetStreamSelection, firstAudioStream, 1)) {
		return nil, 0, 0
	}

	var mt uintptr
	if r, _, _ := pMFCreateMediaType.Call(uintptr(unsafe.Pointer(&mt))); failed(r) || mt == 0 {
		return nil, 0, 0
	}
	comCall(mt, vSetGUID, uintptr(unsafe.Pointer(&mfMTMajorType)), uintptr(unsafe.Pointer(&mfMediaTypeAudio)))
	comCall(mt, vSetGUID, uintptr(unsafe.Pointer(&mfMTSubtype)), uintptr(unsafe.Pointer(&mfAudioFormatFloat)))
	hr = comCall(reader, vSetCurrentMediaType, firstAudioStream, 0, mt)
	release(mt)
	if failed(hr) {
		return nil, 0, 0
	}
	var cur uintptr
	if failed(comCall(reader, vGetCurrentMediaType, firstAudioStream, uintptr(unsafe.Pointer(&cur)))) || cur == 0 {
		return nil, 0, 0
	}
	var ch, sr uint32
	comCall(cur, vGetUINT32, uintptr(unsafe.Pointer(&mfMTAudioChannels)), uintptr(unsafe.Pointer(&ch)))
	comCall(cur, vGetUINT32, uintptr(unsafe.Pointer(&mfMTAudioRate)), uintptr(unsafe.Pointer(&sr)))
	release(cur)
	if ch == 0 || ch > 8 || sr == 0 {
		return nil, 0, 0
	}

	for len(pcm) < 1<<26 { // 64M samples at most
		var stream, flags uint32
		var ts int64
		var sample uintptr
		if failed(comCall(reader, vReadSample, firstAudioStream, 0,
			uintptr(unsafe.Pointer(&stream)), uintptr(unsafe.Pointer(&flags)),
			uintptr(unsafe.Pointer(&ts)), uintptr(unsafe.Pointer(&sample)))) {
			break
		}
		if sample != 0 {
			var buf uintptr
			if !failed(comCall(sample, vConvertToContiguousBuffer, uintptr(unsafe.Pointer(&buf)))) && buf != 0 {
				var p uintptr
				var max, n uint32
				if !failed(comCall(buf, vLock, uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&max)), uintptr(unsafe.Pointer(&n)))) {
					if p != 0 && n >= 4 {
						src := unsafe.Slice((*float32)(unsafe.Pointer(p)), n/4)
						pcm = append(pcm, src...)
					}
					comCall(buf, vUnlock)
				}
				release(buf)
			}
			release(sample)
		}
		if flags&(readerfEndOfStream|readerfError) != 0 {
			break
		}
	}
	if len(pcm) == 0 {
		return nil, 0, 0
	}
	return pcm, int(ch), float64(sr)
}
