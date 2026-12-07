package ios

// Audio File Services opened through the app's own read callbacks, and
// Audio Queue Services: playback through the mixer, and offline rendering
// (AudioQueueSetOfflineRenderFormat + AudioQueueOfflineRender), which
// Unity's sound engine uses to turn compressed sounds into PCM.
//
// A file is read whole when it is opened and decoded with the mixer's
// decoders (or the host's: MP3 and AAC on Windows). Its packets are still
// described as the file has them (MP3 frames, or PCM frames), because the
// app reads them and hands them back to a queue. The queue only counts the
// packets it is given and plays the decoded sound in step with them. A
// sound that cannot be decoded keeps time in silence.

import (
	"encoding/binary"
	"fmt"
	"math"
)

const (
	afDataFormat     = 0x64666d74 // 'dfmt'
	afPacketCount    = 0x70636e74 // 'pcnt'
	afByteCount      = 0x62636e74 // 'bcnt'
	afMaxPacketSize  = 0x7073697a // 'psze'
	afPacketUpper    = 0x706b7562 // 'pkub'
	afMagicCookie    = 0x6d676963 // 'mgic'
	afChannelLayout  = 0x636d6170 // 'cmap'
	afFileFormat     = 0x66666d74 // 'ffmt'
	afDuration       = 0x65647572 // 'edur'
	afBitRate        = 0x62726174 // 'brat'
	afPacketTable    = 0x706e666f // 'pnfo'
	afDataOffset     = 0x646f6666 // 'doff'
	afFormatList     = 0x666c7374 // 'flst'
	afErrUnsupported = 0x70747923 // 'pty?' (kAudioFileUnsupportedPropertyError)
	afErrBadFile     = 0x64746121 // 'dta!'
)

// aFile is an open audio file: its bytes, its packets and its sound.
type aFile struct {
	data    []byte
	format  uint32 // 'lpcm', '.mp3', ...
	rate    float64
	ch      int
	fpp     int      // frames per packet
	bpp     int      // bytes per packet (0 = variable)
	bpf     int      // bytes per frame (PCM)
	bits    int      // PCM bits per channel
	pflags  uint32   // PCM format flags
	pkts    [][2]int // offset, size (variable-size packets)
	dataOff int      // PCM: where the samples start
	dataLen int
	snd     *sound
}

func (f *aFile) packetCount() int {
	if f.bpp > 0 {
		return f.dataLen / f.bpp
	}
	return len(f.pkts)
}

func (f *aFile) frames() int { return f.packetCount() * f.fpp }

func (f *aFile) maxPacket() int {
	if f.bpp > 0 {
		return f.bpp
	}
	n := 0
	for _, p := range f.pkts {
		n = max(n, p[1])
	}
	return n
}

// openAudioBytes works out a file's packets and decodes its sound.
func openAudioBytes(b []byte, hint uint32) *aFile {
	f := &aFile{data: b}
	switch {
	case len(b) > 12 && string(b[:4]) == "caff", len(b) > 44 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WAVE":
		f.snd = decodeSound(b)
		if f.snd == nil {
			return nil
		}
		// offered as 16-bit stereo PCM, which is what the sound holds
		f.format, f.rate, f.ch, f.fpp, f.bits = 0x6c70636d, f.snd.rate, 2, 1, 16
		f.bpf, f.bpp, f.pflags = 4, 4, 0xc
		f.data = make([]byte, f.snd.frames()*4)
		for i, v := range f.snd.pcm {
			binary.LittleEndian.PutUint16(f.data[2*i:], uint16(int16(clampF(v)*32767)))
		}
		f.dataLen = len(f.data)
		return f
	}
	if mp3Packets(f, b) {
		if HostDecoder != nil {
			f.snd = hostSound(b, "a.mp3")
		}
		return f
	}
	return nil
}

func clampF(v float32) float32 {
	if v > 1 {
		return 1
	}
	if v < -1 {
		return -1
	}
	return v
}

// mp3Packets finds the MPEG audio frames in b (after any ID3v2 tag).
func mp3Packets(f *aFile, b []byte) bool {
	p := 0
	if len(b) > 10 && string(b[:3]) == "ID3" {
		p = 10 + int(b[6]&0x7f)<<21 | int(b[7]&0x7f)<<14 | int(b[8]&0x7f)<<7 | int(b[9]&0x7f)
	}
	brTab := [2][16]int{
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}, // MPEG-1 layer III
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0},     // MPEG-2/2.5 layer III
	}
	srTab := [4][3]int{{11025, 12000, 8000}, {0, 0, 0}, {22050, 24000, 16000}, {44100, 48000, 32000}}
	bad := 0
	for p+4 <= len(b) {
		h := binary.BigEndian.Uint32(b[p:])
		ver := int(h>>19) & 3 // 3 = MPEG-1, 2 = MPEG-2, 0 = MPEG-2.5
		layer := int(h>>17) & 3
		bri := int(h>>12) & 15
		sri := int(h>>10) & 3
		if h>>21 != 0x7ff || ver == 1 || layer != 1 || bri == 0 || bri == 15 || sri == 3 {
			// not a layer III frame header: resynchronise (a few bytes of junk)
			p++
			if bad++; bad > 4096 && len(f.pkts) == 0 {
				return false
			}
			continue
		}
		v1 := ver == 3
		k := 1
		spf := 576
		if v1 {
			k, spf = 0, 1152
		}
		sr := srTab[ver][sri]
		br := brTab[k][bri] * 1000
		size := spf/8*br/sr + int(h>>9)&1
		if size < 4 || p+size > len(b)+size/2 {
			break
		}
		if len(f.pkts) == 0 {
			f.rate, f.fpp = float64(sr), spf
			f.ch = 2
			if h>>6&3 == 3 {
				f.ch = 1
			}
		}
		f.pkts = append(f.pkts, [2]int{p, min(size, len(b)-p)})
		p += size
	}
	if len(f.pkts) < 2 {
		return false
	}
	f.format = 0x2e6d7033 // '.mp3'
	return true
}

// writeASBDle writes an AudioStreamBasicDescription (little-endian, as
// on the device).
func (m *Machine) writeASBDle(a uint32, rate float64, format, flags, bpp, fpp, bpf, ch, bits uint32) {
	m.w32(a, uint32(math.Float64bits(rate)))
	m.w32(a+4, uint32(math.Float64bits(rate)>>32))
	for i, v := range []uint32{format, flags, bpp, fpp, bpf, ch, bits, 0} {
		m.w32(a+8+uint32(4*i), v)
	}
}

func (m *Machine) fileASBD(a uint32, f *aFile) {
	if f.format == 0x6c70636d {
		m.writeASBDle(a, f.rate, f.format, f.pflags, uint32(f.bpp), 1, uint32(f.bpf), uint32(f.ch), uint32(f.bits))
		return
	}
	m.writeASBDle(a, f.rate, f.format, 0, 0, uint32(f.fpp), 0, uint32(f.ch), 0)
}

// aQueue is an audio queue.
type aQueue struct {
	src      [10]uint32 // the source format, as the app gave it
	srcRate  float64
	fpp      int // source frames per packet (1 for PCM)
	bpf      int // source bytes per frame (PCM)
	cb, ud   uint32
	file     *aFile // the file the app is reading from (matched on first enqueue)
	queued   []aqBuf
	have     int // source frames given to the queue
	used     float64
	running  bool
	offline  bool
	outRate  float64
	outCh    int
	outBits  int
	outFloat bool
	pcm      []float32 // PCM the app gave (a PCM source), interleaved stereo
	base     int       // source frames dropped from the front of pcm
}

type aqBuf struct {
	buf uint32
	end int // the source frame where this buffer's data ends
}

func init() { extraRegistrations = append(extraRegistrations, registerAudioQueue) }

func registerAudioQueue(m *Machine) {
	reg := m.Register
	files := map[uint32]*aFile{}
	queues := map[uint32]*aQueue{}
	var nextFile uint32 = 0xAF000000
	var nextQueue uint32 = 0xA0000000
	var lastFile *aFile

	// AudioFileOpenWithCallbacks(client, read, write, getSize, setSize, hint, outFile)
	reg("_AudioFileOpenWithCallbacks", func(m *Machine) {
		client, readFn, getSize := m.Arg(0), m.Arg(1), m.Arg(3)
		st := m.stackArgs(3)
		hint, out := st[1], st[2]
		lo, hi := m.Call(getSize, client)
		size := int64(uint64(hi)<<32 | uint64(lo))
		if size <= 0 || size > 256<<20 {
			m.Ret(afErrBadFile)
			return
		}
		b := make([]byte, size)
		buf := m.malloc(64 << 10)
		got := m.malloc(4)
		for pos := int64(0); pos < size; {
			n := min(size-pos, 64<<10)
			m.w32(got, 0)
			m.Call(readFn, client, 0, uint32(pos), uint32(pos>>32), uint32(n), buf, got)
			k := int64(m.r32(got))
			if k <= 0 {
				b = b[:pos]
				break
			}
			copy(b[pos:], m.RAM[buf:buf+uint32(k)])
			pos += k
		}
		m.free(buf)
		m.free(got)
		f := openAudioBytes(b, hint)
		if f == nil {
			if len(b) >= 16 {
				m.logOnce(fmt.Sprintf("AudioFileOpenWithCallbacks: unknown sound data % x", b[:16]))
			}
			m.Ret(afErrBadFile)
			return
		}
		nextFile++
		files[nextFile] = f
		lastFile = f
		if out != 0 {
			m.w32(out, nextFile)
		}
		m.Ret(0)
	})
	reg("_AudioFileOpenURL", func(m *Machine) {
		p, _ := m.objc.msgSend(m.Arg(0), "path")
		b, err := m.readGuestFile(m.objc.str(p))
		if err != nil {
			m.Ret(afErrBadFile)
			return
		}
		f := openAudioBytes(b, m.Arg(2))
		if f == nil {
			m.Ret(afErrBadFile)
			return
		}
		nextFile++
		files[nextFile] = f
		lastFile = f
		if m.Arg(3) != 0 {
			m.w32(m.Arg(3), nextFile)
		}
		m.Ret(0)
	})
	reg("_AudioFileClose", func(m *Machine) { delete(files, m.Arg(0)); m.Ret(0) })
	propSize := func(id uint32, f *aFile) (uint32, bool) {
		switch id {
		case afDataFormat:
			return 40, true
		case afPacketCount, afByteCount, afDataOffset:
			return 8, true
		case afMaxPacketSize, afPacketUpper, afFileFormat, afBitRate:
			return 4, true
		case afDuration:
			return 8, true
		case afPacketTable:
			return 16, true
		case afFormatList:
			return 48, true
		}
		return 0, false
	}
	reg("_AudioFileGetPropertyInfo", func(m *Machine) {
		f := files[m.Arg(0)]
		n, ok := propSize(m.Arg(1), f)
		if f == nil || !ok {
			m.Ret(afErrUnsupported)
			return
		}
		if m.Arg(2) != 0 {
			m.w32(m.Arg(2), n)
		}
		if m.Arg(3) != 0 {
			m.w32(m.Arg(3), 0)
		}
		m.Ret(0)
	})
	reg("_AudioFileGetProperty", func(m *Machine) {
		f := files[m.Arg(0)]
		id, ioSize, out := m.Arg(1), m.Arg(2), m.Arg(3)
		n, ok := propSize(id, f)
		if f == nil || !ok {
			m.logOnce(fmt.Sprintf("AudioFileGetProperty %08x: not supported", id))
			m.Ret(afErrUnsupported)
			return
		}
		w64 := func(v uint64) { m.w32(out, uint32(v)); m.w32(out+4, uint32(v>>32)) }
		switch id {
		case afDataFormat:
			m.fileASBD(out, f)
		case afFormatList: // AudioFormatListItem: the ASBD and a channel layout tag
			m.fileASBD(out, f)
			m.w32(out+40, 0x00650000|uint32(f.ch)) // kAudioChannelLayoutTag_DiscreteInOrder | n
		case afPacketCount:
			w64(uint64(f.packetCount()))
		case afByteCount:
			if f.bpp > 0 {
				w64(uint64(f.dataLen))
			} else {
				w64(uint64(len(f.data)))
			}
		case afDataOffset:
			w64(uint64(f.dataOff))
		case afMaxPacketSize, afPacketUpper:
			m.w32(out, uint32(f.maxPacket()))
		case afFileFormat:
			m.w32(out, 0x4d504733) // 'MPG3'
			if f.format == 0x6c70636d {
				m.w32(out, 0x63616666) // 'caff'
			}
		case afBitRate:
			if d := float64(f.frames()) / f.rate; d > 0 {
				m.w32(out, uint32(float64(len(f.data))*8/d))
			}
		case afDuration:
			d := float64(f.frames()) / f.rate
			w64(math.Float64bits(d))
		case afPacketTable: // valid frames, priming, remainder
			w64(uint64(f.frames()))
			m.w32(out+8, 0)
			m.w32(out+12, 0)
		}
		if ioSize != 0 {
			m.w32(ioSize, n)
		}
		m.Ret(0)
	})
	// AudioFileReadPacketData(file, useCache, ioNumBytes, outDescs, startPacket(64), ioNumPackets, outBuffer)
	// and AudioFileReadPackets(file, useCache, outNumBytes, outDescs, startPacket(64), ioNumPackets, outBuffer)
	readPackets := func(m *Machine, limitBytes bool) {
		f := files[m.Arg(0)]
		ioBytes, descs := m.Arg(2), m.Arg(3)
		st := m.stackArgs(4)
		start := int(uint64(st[1])<<32 | uint64(st[0]))
		ioPkts, out := st[2], st[3]
		if f == nil || ioPkts == 0 {
			m.Ret(afErrBadFile)
			return
		}
		want := int(m.r32(ioPkts))
		room := math.MaxInt32
		if limitBytes && ioBytes != 0 {
			room = int(m.r32(ioBytes))
		}
		total := f.packetCount()
		done, bytes := 0, 0
		for i := start; i < total && done < want; i++ {
			var off, size int
			if f.bpp > 0 {
				off, size = f.dataOff+i*f.bpp, f.bpp
			} else {
				off, size = f.pkts[i][0], f.pkts[i][1]
			}
			if bytes+size > room {
				break
			}
			copy(m.RAM[out+uint32(bytes):], f.data[off:off+size])
			if descs != 0 {
				d := descs + uint32(16*done)
				m.w32(d, uint32(bytes))
				m.w32(d+4, 0)
				m.w32(d+8, 0)
				m.w32(d+12, uint32(size))
			}
			bytes += size
			done++
		}
		m.w32(ioPkts, uint32(done))
		if ioBytes != 0 {
			m.w32(ioBytes, uint32(bytes))
		}
		m.Ret(0)
	}
	reg("_AudioFileReadPacketData", func(m *Machine) { readPackets(m, true) })
	reg("_AudioFileReadPackets", func(m *Machine) { readPackets(m, false) })
	// AudioFileReadBytes(file, useCache, startingByte(64), ioNumBytes, outBuffer)
	reg("_AudioFileReadBytes", func(m *Machine) {
		f := files[m.Arg(0)]
		st := m.stackArgs(2)
		start := int(uint64(m.Arg(3))<<32 | uint64(m.Arg(2)))
		ioN, out := st[0], st[1]
		if f == nil || ioN == 0 {
			m.Ret(afErrBadFile)
			return
		}
		src := f.data
		if f.bpp > 0 {
			src = f.data[f.dataOff : f.dataOff+f.dataLen]
		}
		n := 0
		if start < len(src) {
			n = copy(m.RAM[out:out+m.r32(ioN)], src[start:])
		}
		m.w32(ioN, uint32(n))
		if n == 0 {
			m.Ret(0x656f6620) // 'eof '
			return
		}
		m.Ret(0)
	})

	// ---- queues ----
	// AudioQueueNewOutput(format, callback, userData, runLoop, mode, flags, outAQ)
	reg("_AudioQueueNewOutput", func(m *Machine) {
		fa := m.Arg(0)
		st := m.stackArgs(3)
		q := &aQueue{cb: m.Arg(1), ud: m.Arg(2)}
		for i := range q.src {
			q.src[i] = m.r32(fa + uint32(4*i))
		}
		q.srcRate = math.Float64frombits(uint64(q.src[1])<<32 | uint64(q.src[0]))
		q.fpp = int(q.src[5])
		q.bpf = int(q.src[6])
		if q.fpp <= 0 {
			q.fpp = 1
		}
		if q.src[2] != 0x6c70636d {
			q.file = lastFile
		}
		nextQueue++
		queues[nextQueue] = q
		if st[2] != 0 {
			m.w32(st[2], nextQueue)
		}
		m.Ret(0)
	})
	alloc := func(m *Machine, capacity, descs, out uint32) {
		b := m.malloc(28)
		data := m.malloc(max(capacity, 4))
		m.w32(b, capacity)
		m.w32(b+4, data)
		m.w32(b+8, 0)
		m.w32(b+12, 0)
		m.w32(b+16, descs)
		var d uint32
		if descs > 0 {
			d = m.malloc(16 * descs)
		}
		m.w32(b+20, d)
		m.w32(b+24, 0)
		if out != 0 {
			m.w32(out, b)
		}
		m.Ret(0)
	}
	reg("_AudioQueueAllocateBuffer", func(m *Machine) { alloc(m, m.Arg(1), 0, m.Arg(2)) })
	reg("_AudioQueueAllocateBufferWithPacketDescriptions", func(m *Machine) {
		alloc(m, m.Arg(1), m.Arg(2), m.Arg(3))
	})
	reg("_AudioQueueFreeBuffer", func(m *Machine) {
		b := m.Arg(1)
		if b != 0 {
			m.free(m.r32(b + 4))
			if d := m.r32(b + 20); d != 0 {
				m.free(d)
			}
			m.free(b)
		}
		m.Ret(0)
	})
	// AudioQueueEnqueueBuffer(aq, buf, numDescs, descs)
	reg("_AudioQueueEnqueueBuffer", func(m *Machine) {
		q := queues[m.Arg(0)]
		b := m.Arg(1)
		if q == nil || b == 0 {
			m.Ret(0x2d363636) // kAudioQueueErr_InvalidQueue-ish
			return
		}
		bytes := int(m.r32(b + 8))
		pk := int(m.Arg(2))
		if pk == 0 {
			pk = int(m.r32(b + 24))
		}
		if q.file == nil && q.src[2] != 0x6c70636d {
			q.file = lastFile
		}
		var frames int
		if q.src[2] == 0x6c70636d {
			if q.bpf > 0 {
				frames = bytes / q.bpf
			}
			q.pcm = append(q.pcm, pcmToStereo(m.RAM[m.r32(b+4):m.r32(b+4)+uint32(bytes)], q.src)...)
		} else {
			frames = pk * q.fpp
		}
		q.have += frames
		q.queued = append(q.queued, aqBuf{buf: b, end: q.have})
		m.Ret(0)
	})
	reg("_AudioQueueSetOfflineRenderFormat", func(m *Machine) {
		q := queues[m.Arg(0)]
		fa := m.Arg(1)
		if q == nil {
			m.Ret(0)
			return
		}
		if fa == 0 {
			q.offline = false
			m.Ret(0)
			return
		}
		q.offline = true
		q.outRate = math.Float64frombits(uint64(m.r32(fa+4))<<32 | uint64(m.r32(fa)))
		q.outCh = int(m.r32(fa + 28))
		q.outBits = int(m.r32(fa + 32))
		q.outFloat = m.r32(fa+12)&1 != 0
		m.Ret(0)
	})
	srcSample := func(q *aQueue, frame int) (float32, float32) {
		var pcm []float32
		if q.src[2] == 0x6c70636d {
			pcm = q.pcm
		} else if q.file != nil && q.file.snd != nil {
			pcm = q.file.snd.pcm
		}
		if q.src[2] == 0x6c70636d {
			frame -= q.base
		}
		if frame < 0 || 2*frame+1 >= len(pcm) {
			return 0, 0
		}
		return pcm[2*frame], pcm[2*frame+1]
	}
	srcRateOf := func(q *aQueue) float64 {
		if q.src[2] != 0x6c70636d && q.file != nil && q.file.snd != nil && q.file.snd.rate > 0 {
			return q.file.snd.rate
		}
		if q.srcRate > 0 {
			return q.srcRate
		}
		return 44100
	}
	// returnBuffers hands back the buffers the queue has played through.
	returnBuffers := func(m *Machine, id uint32, q *aQueue) {
		for len(q.queued) > 0 && float64(q.queued[0].end) <= q.used+0.5 {
			b := q.queued[0].buf
			q.queued = q.queued[1:]
			if q.cb != 0 {
				m.Call(q.cb, q.ud, id, b)
			}
		}
		// drop PCM already played
		if k := int(q.used) - q.base - 4; k > 1<<16 && 2*k <= len(q.pcm) {
			q.pcm = append(q.pcm[:0:0], q.pcm[2*k:]...)
			q.base += k
		}
	}
	reg("_AudioQueueStart", func(m *Machine) {
		id := m.Arg(0)
		q := queues[id]
		if q == nil {
			m.Ret(0)
			return
		}
		q.running = true
		if !q.offline {
			m.mix().addPull(id, func(n int, buf []float32) {
				if !q.running || m.Halt != "" {
					return
				}
				step := srcRateOf(q) / AudioRate
				for i := 0; i < n && q.used < float64(q.have); i++ {
					l, r := srcSample(q, int(q.used))
					buf[2*i] += l
					buf[2*i+1] += r
					q.used += step
				}
				returnBuffers(m, id, q)
			})
		}
		m.Ret(0)
	})
	stop := func(m *Machine) {
		if q := queues[m.Arg(0)]; q != nil {
			q.running = false
			m.mix().removePull(m.Arg(0))
		}
		m.Ret(0)
	}
	reg("_AudioQueueStop", stop)
	reg("_AudioQueuePause", stop)
	reg("_AudioQueueFlush", func(m *Machine) { m.Ret(0) })
	reg("_AudioQueueReset", func(m *Machine) {
		if q := queues[m.Arg(0)]; q != nil {
			q.queued = nil
			q.used = float64(q.have)
		}
		m.Ret(0)
	})
	reg("_AudioQueueDispose", func(m *Machine) {
		m.mix().removePull(m.Arg(0))
		delete(queues, m.Arg(0))
		m.Ret(0)
	})
	reg("_AudioQueuePrime", func(m *Machine) {
		if m.Arg(2) != 0 {
			m.w32(m.Arg(2), 0)
		}
		m.Ret(0)
	})
	reg("_AudioQueueSetParameter", func(m *Machine) { m.Ret(0) })
	reg("_AudioQueueGetParameter", func(m *Machine) {
		if m.Arg(2) != 0 {
			m.w32(m.Arg(2), math.Float32bits(1))
		}
		m.Ret(0)
	})
	reg("_AudioQueueSetProperty", func(m *Machine) { m.Ret(0) })
	reg("_AudioQueueAddPropertyListener", func(m *Machine) { m.Ret(0) })
	reg("_AudioQueueRemovePropertyListener", func(m *Machine) { m.Ret(0) })
	reg("_AudioQueueGetProperty", func(m *Machine) {
		q := queues[m.Arg(0)]
		out := m.Arg(2)
		if q != nil && out != 0 && m.Arg(1) == 0x6171726e { // 'aqrn' is running
			m.w32(out, uint32(b2w(q.running)))
		} else if out != 0 && m.Arg(3) != 0 {
			for i := uint32(0); i < m.r32(m.Arg(3)) && i < 64; i++ {
				m.w8(out+i, 0)
			}
		}
		m.Ret(0)
	})
	reg("_AudioQueueGetCurrentTime", func(m *Machine) {
		q := queues[m.Arg(0)]
		if t := m.Arg(2); t != 0 && q != nil {
			// AudioTimeStamp: mSampleTime (Float64) first, flags at +56
			v := math.Float64bits(q.used)
			m.w32(t, uint32(v))
			m.w32(t+4, uint32(v>>32))
			m.w32(t+56, 1)
		}
		m.Ret(0)
	})
	// AudioQueueOfflineRender(aq, timestamp, buffer, numFrames)
	reg("_AudioQueueOfflineRender", func(m *Machine) {
		id := m.Arg(0)
		q := queues[id]
		b, n := m.Arg(2), int(m.Arg(3))
		if q == nil || b == 0 {
			m.Ret(0x2d363636)
			return
		}
		outCh := max(q.outCh, 1)
		bytesPer := max(q.outBits/8, 1)
		capFrames := int(m.r32(b)) / (outCh * bytesPer)
		n = min(n, capFrames)
		data := m.r32(b + 4)
		step := srcRateOf(q) / q.outRate
		if q.outRate <= 0 {
			step = 1
		}
		done := 0
		for ; done < n; done++ {
			if q.used >= float64(q.have) {
				// ask for more: hand back what has been played
				returnBuffers(m, id, q)
				if q.used >= float64(q.have) {
					break
				}
			}
			l, r := srcSample(q, int(q.used))
			for c := 0; c < outCh; c++ {
				v := l
				if c == 1 {
					v = r
				} else if outCh == 1 {
					v = (l + r) / 2
				}
				o := data + uint32((done*outCh+c)*bytesPer)
				switch {
				case q.outFloat && bytesPer == 4:
					m.w32(o, math.Float32bits(v))
				case bytesPer == 2:
					s := uint16(int16(clampF(v) * 32767))
					m.w8(o, byte(s))
					m.w8(o+1, byte(s>>8))
				case bytesPer == 4:
					m.w32(o, uint32(int32(clampF(v)*2147483647)))
				}
			}
			q.used += step
		}
		m.w32(b+8, uint32(done*outCh*bytesPer))
		returnBuffers(m, id, q)
		m.Ret(0)
	})
}

// pcmToStereo turns PCM in the given ASBD (as words) into float stereo.
func pcmToStereo(b []byte, asbd [10]uint32) []float32 {
	flags, bpf, ch, bits := asbd[3], int(asbd[6]), int(asbd[7]), int(asbd[8])
	if bpf <= 0 || ch <= 0 {
		return nil
	}
	n := len(b) / bpf
	out := make([]float32, 2*n)
	bps := bits / 8
	for i := 0; i < n; i++ {
		var s [2]float32
		for c := 0; c < min(ch, 2); c++ {
			o := i*bpf + c*bps
			if o+bps > len(b) {
				break
			}
			switch {
			case flags&1 != 0 && bps == 4:
				s[c] = math.Float32frombits(binary.LittleEndian.Uint32(b[o:]))
			case bps == 2:
				s[c] = float32(int16(binary.LittleEndian.Uint16(b[o:]))) / 32768
			case bps == 4:
				s[c] = float32(int32(binary.LittleEndian.Uint32(b[o:]))) / 2147483648
			case bps == 1:
				s[c] = (float32(b[o]) - 128) / 128
			}
		}
		if ch == 1 {
			s[1] = s[0]
		}
		out[2*i], out[2*i+1] = s[0], s[1]
	}
	return out
}
