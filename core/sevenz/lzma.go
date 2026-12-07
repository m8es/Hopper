// Package sevenz reads 7-Zip archives: the container and its LZMA and LZMA2
// coders (what 7-Zip uses by default), enough to unpack game and disc
// images. Written from the LZMA specification in the public-domain LZMA SDK.
package sevenz

import (
	"errors"
	"io"
)

var errData = errors.New("7z: damaged data")

// rangeDecoder is LZMA's binary arithmetic decoder.
type rangeDecoder struct {
	in    []byte
	pos   int
	rng   uint32
	code  uint32
	extra int // bytes read past the end (a sign of damage)
}

func (r *rangeDecoder) init(in []byte) error {
	r.in, r.pos, r.rng, r.code, r.extra = in, 0, 0xFFFFFFFF, 0, 0
	if len(in) < 5 || in[0] != 0 {
		return errData
	}
	for i := 1; i < 5; i++ {
		r.code = r.code<<8 | uint32(in[i])
	}
	r.pos = 5
	if r.code == r.rng {
		return errData
	}
	return nil
}

func (r *rangeDecoder) next() byte {
	if r.pos < len(r.in) {
		b := r.in[r.pos]
		r.pos++
		return b
	}
	r.extra++
	return 0
}

const (
	kTopValue      = 1 << 24
	kNumBitModel   = 11
	kBitModelTotal = 1 << kNumBitModel
	kNumMoveBits   = 5
)

type prob = uint16

func (r *rangeDecoder) bit(p *prob) uint32 {
	bound := (r.rng >> kNumBitModel) * uint32(*p)
	var b uint32
	if r.code < bound {
		*p += (kBitModelTotal - *p) >> kNumMoveBits
		r.rng = bound
	} else {
		*p -= *p >> kNumMoveBits
		r.code -= bound
		r.rng -= bound
		b = 1
	}
	if r.rng < kTopValue {
		r.rng <<= 8
		r.code = r.code<<8 | uint32(r.next())
	}
	return b
}

func (r *rangeDecoder) direct(n int) uint32 {
	var res uint32
	for ; n > 0; n-- {
		r.rng >>= 1
		r.code -= r.rng
		t := 0 - (r.code >> 31)
		r.code += r.rng & t
		res = res<<1 + t + 1
		if r.rng < kTopValue {
			r.rng <<= 8
			r.code = r.code<<8 | uint32(r.next())
		}
	}
	return res
}

func bitTree(r *rangeDecoder, probs []prob, numBits int) uint32 {
	m := uint32(1)
	for i := 0; i < numBits; i++ {
		m = m<<1 + r.bit(&probs[m])
	}
	return m - (uint32(1) << numBits)
}

func bitTreeReverse(r *rangeDecoder, probs []prob, numBits int) uint32 {
	m, sym := uint32(1), uint32(0)
	for i := 0; i < numBits; i++ {
		b := r.bit(&probs[m])
		m = m<<1 + b
		sym |= b << i
	}
	return sym
}

func initProbs(p []prob) {
	for i := range p {
		p[i] = kBitModelTotal / 2
	}
}

// window is the sliding dictionary, which also streams the output.
type window struct {
	buf     []byte
	pos     int  // next write position in buf
	full    bool // buf has wrapped at least once
	total   int64
	out     io.Writer
	flushed int // buf[flushed:pos] not yet written to out
	err     error
}

func newWindow(size int, out io.Writer) *window {
	if size < 4096 {
		size = 4096
	}
	return &window{buf: make([]byte, size), out: out}
}

func (w *window) flush() {
	if w.err == nil && w.pos > w.flushed {
		_, w.err = w.out.Write(w.buf[w.flushed:w.pos])
	}
	w.flushed = w.pos
	if w.pos == len(w.buf) {
		w.pos, w.flushed, w.full = 0, 0, true
	}
}

func (w *window) put(b byte) {
	w.buf[w.pos] = b
	w.pos++
	w.total++
	if w.pos == len(w.buf) {
		w.flush()
	}
}

func (w *window) get(dist int) byte { // dist 1 = the last byte
	i := w.pos - dist
	if i < 0 {
		i += len(w.buf)
	}
	return w.buf[i]
}

func (w *window) ok(dist int) bool { return dist <= w.pos || w.full && dist <= len(w.buf) }

func (w *window) copyMatch(dist, n int) {
	for ; n > 0; n-- {
		w.put(w.get(dist))
	}
}

// lzmaState is the decoder's model: literal coders, length coders,
// distance coders and the state machine.
type lzmaState struct {
	lc, lp, pb uint
	literal    []prob
	posSlot    [4][1 << 6]prob
	posDecode  [1 + 128 - 14]prob
	align      [1 << 4]prob
	isMatch    [12 << 4]prob
	isRep      [12]prob
	isRepG0    [12]prob
	isRepG1    [12]prob
	isRepG2    [12]prob
	isRep0Long [12 << 4]prob
	lenDec     lenDecoder
	repLenDec  lenDecoder
	state      int
	rep        [4]uint32
}

type lenDecoder struct {
	choice, choice2 prob
	low             [16][1 << 3]prob
	mid             [16][1 << 3]prob
	high            [1 << 8]prob
}

func (l *lenDecoder) reset() {
	l.choice, l.choice2 = kBitModelTotal/2, kBitModelTotal/2
	for i := range l.low {
		initProbs(l.low[i][:])
		initProbs(l.mid[i][:])
	}
	initProbs(l.high[:])
}

func (l *lenDecoder) decode(r *rangeDecoder, posState uint32) uint32 {
	if r.bit(&l.choice) == 0 {
		return bitTree(r, l.low[posState][:], 3)
	}
	if r.bit(&l.choice2) == 0 {
		return 8 + bitTree(r, l.mid[posState][:], 3)
	}
	return 16 + bitTree(r, l.high[:], 8)
}

func (s *lzmaState) setProps(lc, lp, pb uint) {
	s.lc, s.lp, s.pb = lc, lp, pb
	n := 0x300 << (lc + lp)
	if len(s.literal) != n {
		s.literal = make([]prob, n)
	}
}

func (s *lzmaState) resetModel() {
	initProbs(s.literal)
	for i := range s.posSlot {
		initProbs(s.posSlot[i][:])
	}
	initProbs(s.posDecode[:])
	initProbs(s.align[:])
	initProbs(s.isMatch[:])
	initProbs(s.isRep[:])
	initProbs(s.isRepG0[:])
	initProbs(s.isRepG1[:])
	initProbs(s.isRepG2[:])
	initProbs(s.isRep0Long[:])
	s.lenDec.reset()
	s.repLenDec.reset()
	s.state = 0
	s.rep = [4]uint32{}
}

// decode runs until outLen more bytes are out (or, with outLen < 0, until
// the end marker or the input runs out).
func (s *lzmaState) decode(r *rangeDecoder, w *window, outLen int64) error {
	end := w.total + outLen
	pbMask := uint32(1)<<s.pb - 1
	lpMask := uint32(1)<<s.lp - 1
	for outLen < 0 || w.total < end {
		if w.err != nil {
			return w.err
		}
		if r.extra > 4 {
			return errData
		}
		if outLen < 0 && r.pos >= len(r.in) && r.extra > 0 {
			return nil
		}
		posState := uint32(w.total) & pbMask
		st := s.state
		if r.bit(&s.isMatch[st<<4+int(posState)]) == 0 {
			prev := uint32(0)
			if w.total > 0 {
				prev = uint32(w.get(1))
			}
			lit := 0x300 * int(((uint32(w.total)&lpMask)<<s.lc)+(prev>>(8-s.lc)))
			probs := s.literal[lit : lit+0x300]
			sym := uint32(1)
			if st >= 7 {
				matchByte := uint32(w.get(int(s.rep[0]) + 1))
				for sym < 0x100 {
					mb := (matchByte >> 7) & 1
					matchByte <<= 1
					b := r.bit(&probs[((1+mb)<<8)+sym])
					sym = sym<<1 | b
					if mb != b {
						break
					}
				}
			}
			for sym < 0x100 {
				sym = sym<<1 | r.bit(&probs[sym])
			}
			w.put(byte(sym))
			switch {
			case st < 4:
				s.state = 0
			case st < 10:
				s.state = st - 3
			default:
				s.state = st - 6
			}
			continue
		}
		var length uint32
		if r.bit(&s.isRep[st]) != 0 {
			if w.total == 0 {
				return errData
			}
			if r.bit(&s.isRepG0[st]) == 0 {
				if r.bit(&s.isRep0Long[st<<4+int(posState)]) == 0 {
					if st < 7 {
						s.state = 9
					} else {
						s.state = 11
					}
					w.put(w.get(int(s.rep[0]) + 1))
					continue
				}
			} else {
				var dist uint32
				if r.bit(&s.isRepG1[st]) == 0 {
					dist = s.rep[1]
				} else {
					if r.bit(&s.isRepG2[st]) == 0 {
						dist = s.rep[2]
					} else {
						dist = s.rep[3]
						s.rep[3] = s.rep[2]
					}
					s.rep[2] = s.rep[1]
				}
				s.rep[1] = s.rep[0]
				s.rep[0] = dist
			}
			length = s.repLenDec.decode(r, posState)
			if st < 7 {
				s.state = 8
			} else {
				s.state = 11
			}
		} else {
			s.rep[3], s.rep[2], s.rep[1] = s.rep[2], s.rep[1], s.rep[0]
			length = s.lenDec.decode(r, posState)
			if st < 7 {
				s.state = 7
			} else {
				s.state = 10
			}
			lenState := length
			if lenState > 3 {
				lenState = 3
			}
			slot := bitTree(r, s.posSlot[lenState][:], 6)
			if slot < 4 {
				s.rep[0] = slot
			} else {
				numDirect := int(slot>>1) - 1
				dist := (2 | slot&1) << numDirect
				if slot < 14 {
					dist += bitTreeReverse(r, s.posDecode[dist-slot:], numDirect)
				} else {
					dist += r.direct(numDirect-4) << 4
					dist += bitTreeReverse(r, s.align[:], 4)
				}
				if dist == 0xFFFFFFFF { // end marker
					return nil
				}
				s.rep[0] = dist
			}
			if !w.ok(int(s.rep[0]) + 1) {
				return errData
			}
		}
		n := int(length) + 2
		if outLen >= 0 && int64(n) > end-w.total {
			n = int(end - w.total)
		}
		w.copyMatch(int(s.rep[0])+1, n)
	}
	return nil
}

// lzmaProps reads the 5-byte LZMA1 properties: lc/lp/pb and the dictionary.
func lzmaProps(p []byte) (lc, lp, pb uint, dict uint32, err error) {
	if len(p) < 5 || p[0] >= 9*5*5 {
		return 0, 0, 0, 0, errors.New("7z: bad LZMA properties")
	}
	d := uint(p[0])
	lc, d = d%9, d/9
	lp, pb = d%5, d/5
	dict = uint32(p[1]) | uint32(p[2])<<8 | uint32(p[3])<<16 | uint32(p[4])<<24
	return
}

// DecodeLZMA unpacks a raw LZMA1 stream (7z's coder 030101) of outLen bytes
// into out.
func DecodeLZMA(props, in []byte, outLen int64, out io.Writer) error {
	lc, lp, pb, dict, err := lzmaProps(props)
	if err != nil {
		return err
	}
	var s lzmaState
	s.setProps(lc, lp, pb)
	s.resetModel()
	var r rangeDecoder
	if err := r.init(in); err != nil {
		return err
	}
	w := newWindow(int(min(int64(dict), max(outLen, 4096))), out)
	if err := s.decode(&r, w, outLen); err != nil {
		return err
	}
	w.flush()
	return w.err
}

// DecodeLZMA2 unpacks an LZMA2 stream (7z's coder 21) into out.
func DecodeLZMA2(props, in []byte, outLen int64, out io.Writer) error {
	if len(props) < 1 || props[0] > 40 {
		return errors.New("7z: bad LZMA2 properties")
	}
	var dict int64
	if props[0] == 40 {
		dict = 0xFFFFFFFF
	} else {
		dict = int64(2|props[0]&1) << (props[0]/2 + 11)
	}
	w := newWindow(int(min(dict, max(outLen, 4096))), out)
	var s lzmaState
	var r rangeDecoder
	pos := 0
	needProps := true
	for {
		if pos >= len(in) {
			return errData
		}
		c := in[pos]
		pos++
		if c == 0 {
			break
		}
		if c == 1 || c == 2 { // uncompressed chunk (1 resets the dictionary)
			if pos+2 > len(in) {
				return errData
			}
			n := int(in[pos])<<8 | int(in[pos+1]) + 1
			pos += 2
			if pos+n > len(in) {
				return errData
			}
			for _, b := range in[pos : pos+n] {
				w.put(b)
			}
			pos += n
			continue
		}
		if c < 0x80 {
			return errData
		}
		if pos+4 > len(in) {
			return errData
		}
		unpacked := int64(c&0x1F)<<16 | int64(in[pos])<<8 | int64(in[pos+1]) + 1
		packed := int(in[pos+2])<<8 | int(in[pos+3]) + 1
		pos += 4
		mode := (c >> 5) & 3
		if mode >= 2 {
			if pos >= len(in) {
				return errData
			}
			lc, lp, pb, _, err := lzmaProps([]byte{in[pos], 0, 0, 0, 0})
			if err != nil {
				return err
			}
			pos++
			s.setProps(lc, lp, pb)
			needProps = false
		}
		if needProps {
			return errData
		}
		if mode >= 1 {
			s.resetModel()
		}
		if pos+packed > len(in) {
			return errData
		}
		if err := r.init(in[pos : pos+packed]); err != nil {
			return err
		}
		if err := s.decode(&r, w, unpacked); err != nil {
			return err
		}
		pos += packed
	}
	w.flush()
	return w.err
}
