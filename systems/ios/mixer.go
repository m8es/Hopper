package ios

import (
	"encoding/binary"
	"math"
	"strings"
)

// Sound output: AVAudioPlayer and OpenAL voices are mixed into 32 kHz
// stereo as emulated time passes (one frame's worth per RunFrame), for the
// host to take with TakeAudio. Sounds are decoded whole when first played:
// CAF and WAV files holding linear PCM or IMA ADPCM (Apple's IMA4 and
// Microsoft's). Other formats (AAC, MP3) go to HostDecoder when the host
// program provides one (the Windows build uses Media Foundation); without
// it they keep time but are silent.

// HostDecoder, when set, decodes sound formats Hopper has no decoder for,
// returning interleaved float samples. ext is the file's extension.
var HostDecoder func(data []byte, ext string) (pcm []float32, channels int, rate float64)

// AudioRate is the output rate of TakeAudio (16-bit stereo).
const AudioRate = 32000

type sound struct {
	pcm  []float32 // interleaved stereo
	rate float64
}

func (s *sound) frames() int { return len(s.pcm) / 2 }

type mixVoice struct {
	snd     *sound
	pos     float64 // in frames of the sound
	vol     float32
	pan     float32 // -1 left .. 1 right
	loops   int     // more times to play after this one; -1 for ever
	playing bool
}

type mixer struct {
	voices map[uint32]*mixVoice
	done   int    // output frames made
	out    []byte // waiting for TakeAudio
	cache  map[string]*sound
	pulls  []mixPull // sources that render on demand (audio units)
}

type mixPull struct {
	id uint32
	fn func(n int, buf []float32)
}

func (x *mixer) addPull(id uint32, fn func(n int, buf []float32)) {
	x.removePull(id)
	x.pulls = append(x.pulls, mixPull{id, fn})
}

func (x *mixer) removePull(id uint32) {
	for i, p := range x.pulls {
		if p.id == id {
			x.pulls = append(x.pulls[:i], x.pulls[i+1:]...)
			return
		}
	}
}

func (m *Machine) mix() *mixer {
	if m.mixr == nil {
		m.mixr = &mixer{voices: map[uint32]*mixVoice{}, cache: map[string]*sound{}}
	}
	return m.mixr
}

// mixFrame makes the output for emulated time up to the current frame.
func (m *Machine) mixFrame() {
	m.slPump() // what the last frame's sound did, to the players' callbacks
	x := m.mix()
	want := int(m.ticks * AudioRate / tickRate)
	n := want - x.done
	if n <= 0 {
		return
	}
	if n > AudioRate/5 {
		n = AudioRate / 5 // after a long stall, don't make a backlog
	}
	x.done = want
	if len(x.voices) == 0 && len(x.pulls) == 0 {
		// silence, unless nobody takes it
		if len(x.out) < AudioRate*4 {
			x.out = append(x.out, make([]byte, 4*n)...)
		}
		return
	}
	buf := make([]float32, 2*n)
	for id, v := range x.voices {
		if !v.playing || v.snd == nil || v.snd.frames() == 0 {
			continue
		}
		step := v.snd.rate / AudioRate
		lg, rg := v.vol, v.vol
		if v.pan > 0 {
			lg *= 1 - v.pan
		} else if v.pan < 0 {
			rg *= 1 + v.pan
		}
		nf := v.snd.frames()
		pcm := v.snd.pcm
		for i := 0; i < n; i++ {
			p := int(v.pos)
			if p >= nf {
				if v.loops != 0 {
					if v.loops > 0 {
						v.loops--
					}
					v.pos -= float64(nf)
					p = int(v.pos)
				} else {
					v.playing = false
					break
				}
			}
			f := float32(v.pos - float64(p))
			q := p + 1
			if q >= nf {
				q = p
			}
			l := pcm[2*p] + (pcm[2*q]-pcm[2*p])*f
			r := pcm[2*p+1] + (pcm[2*q+1]-pcm[2*p+1])*f
			buf[2*i] += l * lg
			buf[2*i+1] += r * rg
			v.pos += step
		}
		_ = id
	}
	for _, p := range append([]mixPull(nil), x.pulls...) {
		p.fn(n, buf)
	}
	out := make([]byte, 4*n)
	for i, s := range buf {
		v := int32(s * 32767)
		v = max(-32768, min(32767, v))
		binary.LittleEndian.PutUint16(out[2*i:], uint16(int16(v)))
	}
	if len(x.out) < AudioRate*4 {
		x.out = append(x.out, out...)
	}
}

// TakeAudio returns the sound made since the last call: 16-bit stereo at
// AudioRate.
func (m *Machine) TakeAudio() []byte {
	x := m.mix()
	b := x.out
	x.out = nil
	return b
}

// soundFor decodes the sound file at a guest path (cached).
func (m *Machine) soundFor(path string) *sound {
	x := m.mix()
	if s, ok := x.cache[path]; ok {
		return s
	}
	var s *sound
	if b, err := m.readGuestFile(path); err == nil {
		s = decodeSound(b)
		if s == nil && HostDecoder != nil {
			s = hostSound(b, path)
		}
	}
	x.cache[path] = s
	return s
}

// hostSound decodes through HostDecoder, into stereo.
func hostSound(b []byte, path string) *sound {
	ext := ""
	if i := strings.LastIndexByte(path, '.'); i >= 0 && !strings.ContainsRune(path[i:], '/') {
		ext = strings.ToLower(path[i:])
	}
	pcm, ch, rate := HostDecoder(b, ext)
	if len(pcm) == 0 || ch <= 0 || rate <= 0 {
		return nil
	}
	n := len(pcm) / ch
	out := make([]float32, 2*n)
	for i := 0; i < n; i++ {
		l := pcm[i*ch]
		r := l
		if ch > 1 {
			r = pcm[i*ch+1]
		}
		out[2*i], out[2*i+1] = l, r
	}
	return &sound{pcm: out, rate: rate}
}

// decodeSound decodes a CAF or WAV file, or returns nil.
func decodeSound(b []byte) *sound {
	switch {
	case len(b) > 12 && string(b[:4]) == "caff":
		return decodeCAF(b)
	case len(b) > 44 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WAVE":
		return decodeWAV(b)
	}
	return nil
}

func decodeCAF(b []byte) *sound {
	var rate float64
	var format string
	var flags, bpp, fpp, ch, bits uint32
	var data []byte
	for p := 8; p+12 <= len(b); {
		typ := string(b[p : p+4])
		size := int64(binary.BigEndian.Uint64(b[p+4:]))
		body := p + 12
		end := body + int(size)
		if size < 0 || end > len(b) {
			end = len(b)
		}
		switch typ {
		case "desc":
			if body+32 <= len(b) {
				rate = math.Float64frombits(binary.BigEndian.Uint64(b[body:]))
				format = string(b[body+8 : body+12])
				flags = binary.BigEndian.Uint32(b[body+12:])
				bpp = binary.BigEndian.Uint32(b[body+16:])
				fpp = binary.BigEndian.Uint32(b[body+20:])
				ch = binary.BigEndian.Uint32(b[body+24:])
				bits = binary.BigEndian.Uint32(b[body+28:])
			}
		case "data":
			if body+4 <= end {
				data = b[body+4 : end] // after the edit count
			}
		}
		if end <= p {
			break
		}
		p = end
	}
	if rate <= 0 || ch == 0 || ch > 2 || data == nil {
		return nil
	}
	switch format {
	case "lpcm":
		return pcmSound(data, rate, int(ch), int(bits), flags&2 != 0, flags&1 != 0, int(bpp))
	case "ima4":
		return ima4Sound(data, rate, int(ch))
	}
	_ = fpp
	return nil
}

// pcmSound converts interleaved linear PCM.
func pcmSound(data []byte, rate float64, ch, bits int, little, float bool, bpp int) *sound {
	bps := bits / 8
	if bps == 0 || (float && bps != 4 && bps != 8) {
		return nil
	}
	if bpp == 0 {
		bpp = bps * ch
	}
	n := len(data) / bpp
	s := &sound{pcm: make([]float32, 2*n), rate: rate}
	read := func(o int) float32 {
		switch {
		case float && bps == 4:
			var u uint32
			if little {
				u = binary.LittleEndian.Uint32(data[o:])
			} else {
				u = binary.BigEndian.Uint32(data[o:])
			}
			return math.Float32frombits(u)
		case float && bps == 8:
			var u uint64
			if little {
				u = binary.LittleEndian.Uint64(data[o:])
			} else {
				u = binary.BigEndian.Uint64(data[o:])
			}
			return float32(math.Float64frombits(u))
		case bps == 1:
			return float32(int8(data[o])) / 128 // CAF 8-bit is signed
		case bps == 2:
			if little {
				return float32(int16(binary.LittleEndian.Uint16(data[o:]))) / 32768
			}
			return float32(int16(binary.BigEndian.Uint16(data[o:]))) / 32768
		case bps == 3:
			var v int32
			if little {
				v = int32(data[o]) | int32(data[o+1])<<8 | int32(int8(data[o+2]))<<16
			} else {
				v = int32(data[o+2]) | int32(data[o+1])<<8 | int32(int8(data[o]))<<16
			}
			return float32(v) / (1 << 23)
		case bps == 4:
			if little {
				return float32(int32(binary.LittleEndian.Uint32(data[o:]))) / (1 << 31)
			}
			return float32(int32(binary.BigEndian.Uint32(data[o:]))) / (1 << 31)
		}
		return 0
	}
	for i := 0; i < n; i++ {
		l := read(i * bpp)
		r := l
		if ch == 2 {
			r = read(i*bpp + bps)
		}
		s.pcm[2*i], s.pcm[2*i+1] = l, r
	}
	return s
}

var imaSteps = [89]int32{7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45, 50, 55, 60, 66,
	73, 80, 88, 97, 107, 118, 130, 143, 157, 173, 190, 209, 230, 253, 279, 307, 337, 371, 408, 449, 494, 544, 598, 658,
	724, 796, 876, 963, 1060, 1166, 1282, 1411, 1552, 1707, 1878, 2066, 2272, 2499, 2749, 3024, 3327, 3660, 4026, 4428,
	4871, 5358, 5894, 6484, 7132, 7845, 8630, 9493, 10442, 11487, 12635, 13899, 15289, 16818, 18500, 20350, 22385,
	24623, 27086, 29794, 32767}
var imaIndex = [16]int32{-1, -1, -1, -1, 2, 4, 6, 8, -1, -1, -1, -1, 2, 4, 6, 8}

type imaState struct{ pred, idx int32 }

func (st *imaState) nibble(nb byte) int32 {
	step := imaSteps[st.idx]
	diff := step >> 3
	if nb&1 != 0 {
		diff += step >> 2
	}
	if nb&2 != 0 {
		diff += step >> 1
	}
	if nb&4 != 0 {
		diff += step
	}
	if nb&8 != 0 {
		st.pred -= diff
	} else {
		st.pred += diff
	}
	st.pred = max(-32768, min(32767, st.pred))
	st.idx = max(0, min(88, st.idx+imaIndex[nb&15]))
	return st.pred
}

// ima4Sound decodes Apple IMA4: per channel, 34-byte packets of a 2-byte
// header (9-bit predictor, 7-bit step index) and 64 4-bit samples.
func ima4Sound(data []byte, rate float64, ch int) *sound {
	pk := 34 * ch
	n := len(data) / pk
	s := &sound{pcm: make([]float32, 2*64*n), rate: rate}
	var st [2]imaState
	for p := 0; p < n; p++ {
		for c := 0; c < ch; c++ {
			b := data[p*pk+34*c:]
			h := int32(int16(binary.BigEndian.Uint16(b)))
			st[c].pred = h &^ 0x7F
			st[c].idx = max(0, min(88, h&0x7F))
			for i := 0; i < 32; i++ {
				v := b[2+i]
				for k, nb := range [2]byte{v & 15, v >> 4} {
					f := p*64 + 2*i + k
					x := float32(st[c].nibble(nb)) / 32768
					s.pcm[2*f+c] = x
					if ch == 1 {
						s.pcm[2*f+1] = x
					}
				}
			}
		}
	}
	return s
}

func decodeWAV(b []byte) *sound {
	var format, ch, bits, align uint16
	var rate uint32
	var data []byte
	for p := 12; p+8 <= len(b); {
		id := string(b[p : p+4])
		size := int(binary.LittleEndian.Uint32(b[p+4:]))
		body := p + 8
		end := min(body+size, len(b))
		switch id {
		case "fmt ":
			if body+16 <= len(b) {
				format = binary.LittleEndian.Uint16(b[body:])
				ch = binary.LittleEndian.Uint16(b[body+2:])
				rate = binary.LittleEndian.Uint32(b[body+4:])
				align = binary.LittleEndian.Uint16(b[body+12:])
				bits = binary.LittleEndian.Uint16(b[body+14:])
			}
		case "data":
			data = b[body:end]
		}
		p = body + size + size&1
	}
	if rate == 0 || ch == 0 || ch > 2 || data == nil {
		return nil
	}
	switch format {
	case 1, 0xFFFE:
		if bits == 8 { // WAV 8-bit is unsigned
			conv := make([]byte, len(data))
			for i, v := range data {
				conv[i] = v ^ 0x80
			}
			data = conv
		}
		return pcmSound(data, float64(rate), int(ch), int(bits), true, false, int(align))
	case 3:
		return pcmSound(data, float64(rate), int(ch), int(bits), true, true, int(align))
	case 0x11: // IMA ADPCM blocks: per channel a 4-byte header, then 4-byte groups
		if align == 0 {
			return nil
		}
		c := int(ch)
		per := (int(align)-4*c)*2/c + 1 // samples per block per channel
		nb := len(data) / int(align)
		s := &sound{pcm: make([]float32, 2*per*nb), rate: float64(rate)}
		for k := 0; k < nb; k++ {
			blk := data[k*int(align) : (k+1)*int(align)]
			var st [2]imaState
			base := k * per
			for j := 0; j < c; j++ {
				st[j].pred = int32(int16(binary.LittleEndian.Uint16(blk[4*j:])))
				st[j].idx = max(0, min(88, int32(blk[4*j+2])))
				s.pcm[2*base+j] = float32(st[j].pred) / 32768
				if c == 1 {
					s.pcm[2*base+1] = s.pcm[2*base]
				}
			}
			pos := 4 * c
			for i := 1; i < per && pos < len(blk); {
				for j := 0; j < c; j++ {
					for g := 0; g < 4 && pos+g < len(blk); g++ {
						v := blk[pos+g]
						for h, nbl := range [2]byte{v & 15, v >> 4} {
							f := base + i + 2*g + h
							if f-base >= per {
								continue
							}
							x := float32(st[j].nibble(nbl)) / 32768
							s.pcm[2*f+j] = x
							if c == 1 {
								s.pcm[2*f+1] = x
							}
						}
					}
					pos += 4
				}
				i += 8
			}
		}
		return s
	}
	return nil
}
