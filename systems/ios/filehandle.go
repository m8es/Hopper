package ios

import (
	"encoding/binary"
	"math"
)

// NSFileHandle (reading) and AVAudioRecorder.

type fileHandle struct {
	b   []byte
	off int
}

type audioRecorder struct {
	path      string
	recording bool
	started   float64
	elapsed   float64
	metering  bool
}

func init() { extraRegistrations = append(extraRegistrations, registerFileHandle) }

func registerFileHandle(m *Machine) {
	o := m.objc
	auto := o.autorelease

	// NSFileHandle for reading: the whole file is read when it is opened
	// (Disney Classics reads its book files this way)
	fh := o.defineHost("NSFileHandle", "NSObject", 4)
	open := func(m *Machine, path string) uint32 {
		b, err := m.readGuestFile(path)
		if err != nil {
			return 0
		}
		p := o.alloc(fh.cls)
		o.state[p] = &fileHandle{b: b}
		return p
	}
	fh.class["fileHandleForReadingAtPath:"] = func(m *Machine, self, sel uint32) {
		if p := open(m, o.str(m.Arg(2))); p != 0 {
			m.Ret(auto(p))
			return
		}
		m.Ret(0)
	}
	fh.class["fileHandleForReadingFromURL:error:"] = func(m *Machine, self, sel uint32) {
		if p := open(m, o.urlPath(m.Arg(2))); p != 0 {
			m.Ret(auto(p))
			return
		}
		if e := m.Arg(3); e != 0 {
			m.w32(e, 0)
		}
		m.Ret(0)
	}
	hs := func(self uint32) *fileHandle {
		if h, ok := o.state[self].(*fileHandle); ok {
			return h
		}
		return &fileHandle{}
	}
	read := func(h *fileHandle, n int) []byte {
		n = max(0, min(n, len(h.b)-h.off))
		r := h.b[h.off : h.off+n]
		h.off += n
		return r
	}
	fh.inst["readDataToEndOfFile"] = func(m *Machine, self, sel uint32) {
		h := hs(self)
		m.Ret(auto(o.newData(read(h, len(h.b)), false)))
	}
	fh.inst["availableData"] = fh.inst["readDataToEndOfFile"]
	fh.inst["readDataOfLength:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newData(read(hs(self), int(m.Arg(2))), false)))
	}
	fh.inst["offsetInFile"] = func(m *Machine, self, sel uint32) {
		m.CPU.R[1] = 0
		m.Ret(uint32(hs(self).off))
		m.CPU.R[1] = 0
	}
	fh.inst["seekToFileOffset:"] = func(m *Machine, self, sel uint32) {
		// an unsigned long long: r2 (low), r3 (high) on Apple's ABI
		h := hs(self)
		off := uint64(m.Arg(2)) | uint64(m.Arg(3))<<32
		h.off = int(min(off, uint64(len(h.b))))
	}
	fh.inst["seekToEndOfFile"] = func(m *Machine, self, sel uint32) {
		h := hs(self)
		h.off = len(h.b)
		m.Ret(uint32(h.off))
		m.CPU.R[1] = 0
	}
	fh.inst["closeFile"] = func(m *Machine, self, sel uint32) { hs(self).b = nil }
	fh.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		delete(o.state, self)
		o.free(self)
	}

	// AVAudioRecorder: there is no microphone, so a recording is silence
	// as long as the recording lasted, written to its file (a WAV file,
	// which Hopper's players read whatever the file's name) when it stops.
	// Frozen Story Theater records the child's voice for its puppet shows.
	ar := o.defineHost("AVAudioRecorder", "NSObject", 4)
	rs := func(self uint32) *audioRecorder {
		if r, ok := o.state[self].(*audioRecorder); ok {
			return r
		}
		r := &audioRecorder{}
		o.state[self] = r
		return r
	}
	ar.inst["initWithURL:settings:error:"] = func(m *Machine, self, sel uint32) {
		url, errp := m.Arg(2), m.Arg(4)
		rs(self).path = o.urlPath(url)
		if errp != 0 {
			m.w32(errp, 0)
		}
		m.Ret(self)
	}
	ar.inst["prepareToRecord"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	elapsed := func(m *Machine, r *audioRecorder) float64 {
		if r.recording {
			return r.elapsed + m.clock() - r.started
		}
		return r.elapsed
	}
	ar.inst["record"] = func(m *Machine, self, sel uint32) {
		r := rs(self)
		if !r.recording {
			r.recording, r.started = true, m.clock()
		}
		m.Ret(1)
	}
	ar.inst["recordForDuration:"] = ar.inst["record"]
	ar.inst["pause"] = func(m *Machine, self, sel uint32) {
		r := rs(self)
		r.elapsed, r.recording = elapsed(m, r), false
	}
	ar.inst["stop"] = func(m *Machine, self, sel uint32) {
		r := rs(self)
		r.elapsed, r.recording = elapsed(m, r), false
		if r.path != "" {
			_ = m.writeGuestFile(r.path, silentWAV(min(r.elapsed, 120)))
		}
		r.elapsed = 0
	}
	ar.inst["deleteRecording"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	ar.inst["isRecording"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(rs(self).recording)) }
	ar.inst["currentTime"] = func(m *Machine, self, sel uint32) {
		t := math.Float64bits(elapsed(m, rs(self)))
		m.Ret(uint32(t))
		m.CPU.R[1] = uint32(t >> 32)
	}
	ar.inst["url"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newURL(rs(self).path, true))) }
	ar.inst["setMeteringEnabled:"] = func(m *Machine, self, sel uint32) { rs(self).metering = m.Arg(2) != 0 }
	ar.inst["isMeteringEnabled"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(rs(self).metering)) }
	ar.inst["updateMeters"] = func(m *Machine, self, sel uint32) {}
	// silence: -160 dB, the bottom of the meter
	ar.inst["averagePowerForChannel:"] = func(m *Machine, self, sel uint32) { m.RetF(-160) }
	ar.inst["peakPowerForChannel:"] = ar.inst["averagePowerForChannel:"]
	ar.inst["setDelegate:"] = func(m *Machine, self, sel uint32) {}
	ar.inst["delegate"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	ar.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		delete(o.state, self)
		o.free(self)
	}
}

// silentWAV is a mono 16-bit 22050 Hz WAV file of secs seconds of silence.
func silentWAV(secs float64) []byte {
	const rate = 22050
	n := int(max(secs, 0)*rate) * 2
	b := make([]byte, 44+n)
	le := binary.LittleEndian
	copy(b, "RIFF")
	le.PutUint32(b[4:], uint32(36+n))
	copy(b[8:], "WAVEfmt ")
	le.PutUint32(b[16:], 16)
	le.PutUint16(b[20:], 1) // PCM
	le.PutUint16(b[22:], 1) // mono
	le.PutUint32(b[24:], rate)
	le.PutUint32(b[28:], rate*2)
	le.PutUint16(b[32:], 2)
	le.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	le.PutUint32(b[40:], uint32(n))
	return b
}
