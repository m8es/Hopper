package emu

import "encoding/binary"

// Rewinding (ClickStart and MobiGo): while the console runs, a copy of the
// machine is taken twice a second. Only the newest copy is kept whole; each
// older one is kept as what differs from the one after it, which is small.
// Holding the rewind key walks back through them.

const (
	rewindEvery   = 30       // frames between copies (the MobiGo, 36 MB a copy, takes one a second)
	rewindStep    = 6        // frames a half-second copy is shown for while rewinding (so 5x backwards)
	rewindMaxN    = 240      // two minutes of half seconds
	rewindMaxSize = 64 << 20 // bytes of differences kept
)

type rewinder struct {
	cur   []byte   // newest copy
	spare []byte   // buffer for the next one
	hist  [][]byte // hist[i] turns copy i+1 (or cur, for the last) back into copy i
	size  int
	every int  // frames between copies (0: rewindEvery)
	since int  // frames since the newest copy
	atCur bool // the machine is at cur (nothing has run since)
	// A copy's difference from the one before is worked out off the
	// emulation's thread (it took a whole frame's time on the MobiGo, a
	// stutter once a second): while it is, next holds the new copy and
	// done brings the difference.
	next []byte
	done chan []byte
}

// settle waits for a difference being worked out and files it.
func (r *rewinder) settle() {
	if r.done != nil {
		r.commit(<-r.done)
	}
}

// collect files a finished difference, if one is ready, without waiting.
func (r *rewinder) collect() {
	if r.done == nil {
		return
	}
	select {
	case d := <-r.done:
		r.commit(d)
	default:
	}
}

func (r *rewinder) commit(d []byte) {
	r.done = nil
	r.hist = append(r.hist, d)
	r.size += len(d)
	for len(r.hist) > rewindMaxN || r.size > rewindMaxSize {
		r.size -= len(r.hist[0])
		r.hist[0] = nil
		r.hist = r.hist[1:]
	}
	r.cur, r.spare, r.next = r.next, r.cur, nil
}

func (r *rewinder) gap() int {
	if r.every > 0 {
		return r.every
	}
	return rewindEvery
}

// step is how many frames each copy is shown for while going backwards.
func (r *rewinder) step() int { return rewindStep * r.gap() / rewindEvery }

func (r *rewinder) reset() {
	r.settle()
	r.hist, r.size, r.cur, r.since, r.atCur = nil, 0, r.cur[:0], 0, false
}

// seconds is how far back the copies reach.
func (r *rewinder) seconds() float64 {
	if len(r.cur) == 0 {
		return 0
	}
	return float64(len(r.hist)*r.gap()+r.since) / 60
}

// tick is called after each frame the console runs.
func (r *rewinder) tick(capture func(dst []byte) []byte) {
	r.atCur = false
	r.collect()
	if r.since++; r.since < r.gap() && len(r.cur) != 0 {
		return
	}
	r.settle() // (done long before, in practice: a copy is due a second later)
	r.since = 0
	next := capture(r.spare[:0])
	r.spare = nil
	if len(r.cur) == 0 {
		r.cur = next
		r.atCur = true
		return
	}
	r.next = next
	r.done = make(chan []byte, 1)
	go func(prev, cur []byte, done chan<- []byte) { done <- deltaEncode(prev, cur) }(r.cur, next, r.done)
	r.atCur = true
}

// back returns the copy before the moment the machine is at, or nil when
// there is none.
func (r *rewinder) back() []byte {
	r.settle()
	if len(r.cur) == 0 {
		return nil
	}
	r.since = 0
	if !r.atCur {
		r.atCur = true
		return r.cur
	}
	if len(r.hist) == 0 {
		return nil
	}
	d := r.hist[len(r.hist)-1]
	r.hist[len(r.hist)-1] = nil
	r.hist = r.hist[:len(r.hist)-1]
	r.size -= len(d)
	prev := deltaApply(r.cur, d, r.spare[:0])
	r.cur, r.spare = prev, r.cur
	return r.cur
}

// deltaEncode describes prev by what differs from cur: runs of eight-byte
// words that are the same are counted, the others stored XORed.
func deltaEncode(prev, cur []byte) []byte {
	n := min(len(prev), len(cur)) &^ 7
	out := binary.AppendUvarint(make([]byte, 0, 4096), uint64(len(prev)))
	out = binary.AppendUvarint(out, uint64(n))
	i := 0
	for i < n {
		j := i
		for j < n && binary.LittleEndian.Uint64(prev[j:]) == binary.LittleEndian.Uint64(cur[j:]) {
			j += 8
		}
		k := j
		for k < n && binary.LittleEndian.Uint64(prev[k:]) != binary.LittleEndian.Uint64(cur[k:]) {
			k += 8
		}
		out = binary.AppendUvarint(out, uint64(j-i)/8)
		out = binary.AppendUvarint(out, uint64(k-j)/8)
		for ; j < k; j += 8 {
			out = binary.LittleEndian.AppendUint64(out, binary.LittleEndian.Uint64(prev[j:])^binary.LittleEndian.Uint64(cur[j:]))
		}
		i = k
	}
	return append(out, prev[n:]...)
}

// deltaApply rebuilds prev from cur and deltaEncode's output, into dst.
func deltaApply(cur, d, dst []byte) []byte {
	size, a := binary.Uvarint(d)
	d = d[a:]
	n64, a := binary.Uvarint(d)
	d = d[a:]
	n := int(n64)
	if cap(dst) < int(size) {
		dst = make([]byte, size)
	}
	dst = dst[:size]
	copy(dst, cur[:n])
	for i := 0; i < n; {
		skip, a := binary.Uvarint(d)
		d = d[a:]
		lit, a := binary.Uvarint(d)
		d = d[a:]
		i += int(skip) * 8
		for ; lit > 0; lit-- {
			binary.LittleEndian.PutUint64(dst[i:], binary.LittleEndian.Uint64(cur[i:])^binary.LittleEndian.Uint64(d))
			d = d[8:]
			i += 8
		}
	}
	copy(dst[n:], d)
	return dst
}

// CanRewind reports whether this console can be rewound (the ClickStart and
// the MobiGos; the LeapPad2 and V.Reader are too large to copy twice a
// second).
func (s *Session) CanRewind() bool { return s.cs != nil || s.mg != nil }

// SetRewindEnabled turns the keeping of copies on or off.
func (s *Session) SetRewindEnabled(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rwOn = on; !on {
		s.rw.reset()
		s.rewinding = false
	}
}

// SetRewind starts or stops going backwards (the rewind key held or let go).
func (s *Session) SetRewind(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	on = on && s.rwOn && s.CanRewind()
	if s.rewinding && !on {
		// carry on from here in silence, not with sound queued before
		s.amu.Lock()
		s.abuf = s.abuf[:0]
		s.amu.Unlock()
	}
	s.rewinding, s.rwPhase = on, 0
}

// RewindLeft is how many seconds can still be gone back, and whether the
// console is going backwards now.
func (s *Session) RewindLeft() (float64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rw.seconds(), s.rewinding
}
