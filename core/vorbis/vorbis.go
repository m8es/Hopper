// Package vorbis decodes Ogg Vorbis audio (Vorbis I, as libvorbis makes
// it): the sound of LeapFrog's Android apps and other games that keep
// their sound as .ogg files. It decodes a whole file at once.
package vorbis

import (
	"errors"
	"math"
	"sort"
)

// Sound is a decoded file: samples interleaved by channel, -1 to 1.
type Sound struct {
	Rate     int
	Channels int
	Samples  []float32
}

// Frames is how many samples each channel has.
func (s *Sound) Frames() int {
	if s.Channels == 0 {
		return 0
	}
	return len(s.Samples) / s.Channels
}

var errFormat = errors.New("not an Ogg Vorbis file")

// Decode decodes an Ogg Vorbis file.
func Decode(data []byte) (*Sound, error) {
	packets, lastGranule, err := oggPackets(data)
	if err != nil {
		return nil, err
	}
	if len(packets) < 3 {
		return nil, errFormat
	}
	d := &decoder{}
	if err := d.ident(packets[0]); err != nil {
		return nil, err
	}
	if err := d.setup(packets[2]); err != nil {
		return nil, err
	}
	s := &Sound{Rate: d.rate, Channels: d.channels}
	for _, p := range packets[3:] {
		d.audio(p, s)
	}
	if lastGranule > 0 {
		if n := int(lastGranule) * d.channels; n < len(s.Samples) {
			s.Samples = s.Samples[:n]
		}
	}
	return s, nil
}

// oggPackets joins an Ogg file's pages into the first stream's packets,
// with the stream's last granule position (its length in samples).
func oggPackets(b []byte) ([][]byte, int64, error) {
	var packets [][]byte
	var cur []byte
	var serial uint32
	first := true
	var granule int64
	for p := 0; p+27 <= len(b); {
		if string(b[p:p+4]) != "OggS" {
			if first {
				return nil, 0, errFormat
			}
			break
		}
		g := int64(le64(b[p+6:]))
		sn := le32(b[p+14:])
		nseg := int(b[p+26])
		if p+27+nseg > len(b) {
			break
		}
		lace := b[p+27 : p+27+nseg]
		q := p + 27 + nseg
		if first {
			serial, first = sn, false
		}
		mine := sn == serial
		for _, l := range lace {
			if q+int(l) > len(b) {
				break
			}
			if mine {
				cur = append(cur, b[q:q+int(l)]...)
				if l < 255 {
					packets = append(packets, cur)
					cur = nil
				}
			}
			q += int(l)
		}
		if mine && g != -1 {
			granule = g
		}
		p = q
	}
	return packets, granule, nil
}

func le32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}
func le64(b []byte) uint64 { return uint64(le32(b)) | uint64(le32(b[4:]))<<32 }

// ---- bits ----

type bits struct {
	b   []byte
	pos int // bit position
	eop bool
}

func (r *bits) read(n int) uint32 {
	var v uint32
	for i := 0; i < n; i++ {
		byteI := r.pos >> 3
		if byteI >= len(r.b) {
			r.eop = true
			return 0
		}
		v |= uint32(r.b[byteI]>>(r.pos&7)&1) << i
		r.pos++
	}
	return v
}

func (r *bits) bit() bool { return r.read(1) != 0 }

func ilog(v uint32) int {
	n := 0
	for v > 0 {
		n++
		v >>= 1
	}
	return n
}

func float32Unpack(x uint32) float32 {
	mant := float64(x & 0x1fffff)
	if x&0x80000000 != 0 {
		mant = -mant
	}
	exp := int((x & 0x7fe00000) >> 21)
	return float32(math.Ldexp(mant, exp-788))
}

// ---- set-up ----

type codebook struct {
	dims, entries int
	lengths       []uint8
	tree          [][2]int32 // node children: >= 0 a node, < 0 an entry (-1-entry)
	single        int        // the only entry, for a book with one
	vectors       []float32  // entries*dims, for a book with a lookup
}

type floor1 struct {
	partClass  []int
	classDim   []int
	classSub   []int
	classMain  []int
	subBooks   [][]int
	multiplier int
	x          []int
	sorted     []int // indexes of x in ascending order
	low, high  []int // neighbours
}

type residue struct {
	typ             int
	begin, end      int
	partSize        int
	classifications int
	classBook       int
	books           [][8]int
}

type mapping struct {
	mag, ang []int
	mux      []int
	floors   []int
	residues []int
}

type mode struct {
	blockflag bool
	mapping   int
}

type decoder struct {
	channels, rate int
	bs             [2]int
	books          []codebook
	floors         []*floor1
	residues       []residue
	mappings       []mapping
	modes          []mode
	prev           [][]float32 // the previous block, windowed
	prevN          int
	windows        map[[3]int][]float32
	fft            map[int]*fftPlan
}

func (d *decoder) ident(p []byte) error {
	if len(p) < 30 || p[0] != 1 || string(p[1:7]) != "vorbis" {
		return errFormat
	}
	d.channels = int(p[11])
	d.rate = int(le32(p[12:]))
	d.bs[0] = 1 << (p[28] & 15)
	d.bs[1] = 1 << (p[28] >> 4)
	if d.channels == 0 || d.rate == 0 || d.bs[0] < 64 || d.bs[1] < d.bs[0] || d.bs[1] > 8192 {
		return errFormat
	}
	return nil
}

func (d *decoder) setup(p []byte) error {
	if len(p) < 7 || p[0] != 5 || string(p[1:7]) != "vorbis" {
		return errFormat
	}
	r := &bits{b: p[7:]}
	bad := errors.New("bad Vorbis set-up")
	// codebooks
	n := int(r.read(8)) + 1
	d.books = make([]codebook, n)
	for i := range d.books {
		if err := d.books[i].read(r); err != nil {
			return err
		}
	}
	// time domain transforms: placeholders
	for n := int(r.read(6)) + 1; n > 0; n-- {
		if r.read(16) != 0 {
			return bad
		}
	}
	// floors
	n = int(r.read(6)) + 1
	for ; n > 0; n-- {
		if r.read(16) != 1 {
			return errors.New("Vorbis floor 0 is not supported")
		}
		f, err := d.readFloor1(r)
		if err != nil {
			return err
		}
		d.floors = append(d.floors, f)
	}
	// residues
	n = int(r.read(6)) + 1
	for ; n > 0; n-- {
		var rs residue
		rs.typ = int(r.read(16))
		if rs.typ > 2 {
			return bad
		}
		rs.begin, rs.end = int(r.read(24)), int(r.read(24))
		rs.partSize = int(r.read(24)) + 1
		rs.classifications = int(r.read(6)) + 1
		rs.classBook = int(r.read(8))
		if rs.classBook >= len(d.books) {
			return bad
		}
		casc := make([]uint32, rs.classifications)
		for i := range casc {
			low := r.read(3)
			high := uint32(0)
			if r.bit() {
				high = r.read(5)
			}
			casc[i] = high<<3 | low
		}
		rs.books = make([][8]int, rs.classifications)
		for i := range casc {
			for j := 0; j < 8; j++ {
				rs.books[i][j] = -1
				if casc[i]&(1<<j) != 0 {
					rs.books[i][j] = int(r.read(8))
					if rs.books[i][j] >= len(d.books) {
						return bad
					}
				}
			}
		}
		d.residues = append(d.residues, rs)
	}
	// mappings
	n = int(r.read(6)) + 1
	for ; n > 0; n-- {
		if r.read(16) != 0 {
			return bad
		}
		var mp mapping
		subs := 1
		if r.bit() {
			subs = int(r.read(4)) + 1
		}
		if r.bit() {
			steps := int(r.read(8)) + 1
			w := ilog(uint32(d.channels - 1))
			for ; steps > 0; steps-- {
				a, b := int(r.read(w)), int(r.read(w))
				if a == b || a >= d.channels || b >= d.channels {
					return bad
				}
				mp.mag = append(mp.mag, a)
				mp.ang = append(mp.ang, b)
			}
		}
		if r.read(2) != 0 {
			return bad
		}
		mp.mux = make([]int, d.channels)
		if subs > 1 {
			for c := range mp.mux {
				mp.mux[c] = int(r.read(4))
				if mp.mux[c] >= subs {
					return bad
				}
			}
		}
		for s := 0; s < subs; s++ {
			r.read(8)
			fl, rs := int(r.read(8)), int(r.read(8))
			if fl >= len(d.floors) || rs >= len(d.residues) {
				return bad
			}
			mp.floors = append(mp.floors, fl)
			mp.residues = append(mp.residues, rs)
		}
		d.mappings = append(d.mappings, mp)
	}
	// modes
	n = int(r.read(6)) + 1
	for ; n > 0; n-- {
		var md mode
		md.blockflag = r.bit()
		r.read(16)
		r.read(16)
		md.mapping = int(r.read(8))
		if md.mapping >= len(d.mappings) {
			return bad
		}
		d.modes = append(d.modes, md)
	}
	if !r.bit() || r.eop {
		return bad
	}
	d.windows = map[[3]int][]float32{}
	d.fft = map[int]*fftPlan{}
	return nil
}

func (c *codebook) read(r *bits) error {
	bad := errors.New("bad Vorbis codebook")
	if r.read(24) != 0x564342 {
		return bad
	}
	c.dims = int(r.read(16))
	c.entries = int(r.read(24))
	c.lengths = make([]uint8, c.entries)
	if !r.bit() { // not ordered
		sparse := r.bit()
		for i := range c.lengths {
			if !sparse || r.bit() {
				c.lengths[i] = uint8(r.read(5) + 1)
			}
		}
	} else {
		cur := int(r.read(5)) + 1
		for i := 0; i < c.entries; {
			num := int(r.read(ilog(uint32(c.entries - i))))
			if i+num > c.entries {
				return bad
			}
			for j := 0; j < num; j++ {
				c.lengths[i+j] = uint8(cur)
			}
			i += num
			cur++
		}
	}
	if r.eop {
		return bad
	}
	c.buildTree()
	lt := r.read(4)
	switch lt {
	case 0:
	case 1, 2:
		min := float32Unpack(r.read(32))
		delta := float32Unpack(r.read(32))
		vbits := int(r.read(4)) + 1
		seq := r.bit()
		var nv int
		if lt == 1 {
			nv = lookup1Values(c.entries, c.dims)
		} else {
			nv = c.entries * c.dims
		}
		mult := make([]uint32, nv)
		for i := range mult {
			mult[i] = r.read(vbits)
		}
		if r.eop {
			return bad
		}
		c.vectors = make([]float32, c.entries*c.dims)
		for e := 0; e < c.entries; e++ {
			last := float32(0)
			div := 1
			for i := 0; i < c.dims; i++ {
				var off int
				if lt == 1 {
					off = (e / div) % nv
					div *= nv
				} else {
					off = e*c.dims + i
				}
				v := float32(mult[off])*delta + min + last
				if seq {
					last = v
				}
				c.vectors[e*c.dims+i] = v
			}
		}
	default:
		return bad
	}
	return nil
}

func lookup1Values(entries, dims int) int {
	r := int(math.Floor(math.Pow(float64(entries), 1/float64(dims))))
	for pow(r+1, dims) <= entries {
		r++
	}
	for r > 0 && pow(r, dims) > entries {
		r--
	}
	return r
}

func pow(b, e int) int {
	v := 1
	for ; e > 0; e-- {
		v *= b
		if v > 1<<30 {
			return v
		}
	}
	return v
}

// buildTree gives each entry its codeword (the shortest free one of its
// length, in order: libvorbis's way) and makes the tree read bit by bit.
func (c *codebook) buildTree() {
	var marker [33]uint32
	c.tree = [][2]int32{{0, 0}}
	used := 0
	for i, l := range c.lengths {
		if l == 0 {
			continue
		}
		used++
		c.single = i
		length := int(l)
		entry := marker[length]
		code := entry // the codeword, read from its top bit down
		if length < 32 && entry>>length != 0 {
			return // over-specified: the rest can't be read
		}
		for j := length; j > 0; j-- {
			if marker[j]&1 != 0 {
				if j == 1 {
					marker[1]++
				} else {
					marker[j] = marker[j-1] << 1
				}
				break
			}
			marker[j]++
		}
		for j := length + 1; j < 33; j++ {
			if marker[j]>>1 == entry {
				entry = marker[j]
				marker[j] = marker[j-1] << 1
			} else {
				break
			}
		}
		node := int32(0)
		for b := length - 1; b >= 0; b-- {
			bit := (code >> b) & 1
			if b == 0 {
				c.tree[node][bit] = -1 - int32(i)
				break
			}
			next := c.tree[node][bit]
			if next <= 0 {
				c.tree = append(c.tree, [2]int32{0, 0})
				next = int32(len(c.tree) - 1)
				c.tree[node][bit] = next
			}
			node = next
		}
	}
	if used != 1 {
		c.single = -1
	}
}

// decode reads one entry, or -1 at the end of the packet.
func (c *codebook) decode(r *bits) int {
	if c.single >= 0 {
		r.read(int(c.lengths[c.single]))
		if r.eop {
			return -1
		}
		return c.single
	}
	node := int32(0)
	for {
		b := r.read(1)
		if r.eop {
			return -1
		}
		next := c.tree[node][b]
		if next < 0 {
			return int(-1 - next)
		}
		if next == 0 {
			return -1 // a codeword no entry has
		}
		node = next
	}
}

func (d *decoder) readFloor1(r *bits) (*floor1, error) {
	bad := errors.New("bad Vorbis floor")
	f := &floor1{}
	parts := int(r.read(5))
	maxClass := -1
	f.partClass = make([]int, parts)
	for i := range f.partClass {
		f.partClass[i] = int(r.read(4))
		maxClass = max(maxClass, f.partClass[i])
	}
	nc := maxClass + 1
	f.classDim = make([]int, nc)
	f.classSub = make([]int, nc)
	f.classMain = make([]int, nc)
	f.subBooks = make([][]int, nc)
	for i := 0; i < nc; i++ {
		f.classDim[i] = int(r.read(3)) + 1
		f.classSub[i] = int(r.read(2))
		if f.classSub[i] != 0 {
			f.classMain[i] = int(r.read(8))
			if f.classMain[i] >= len(d.books) {
				return nil, bad
			}
		}
		f.subBooks[i] = make([]int, 1<<f.classSub[i])
		for j := range f.subBooks[i] {
			f.subBooks[i][j] = int(r.read(8)) - 1
			if f.subBooks[i][j] >= len(d.books) {
				return nil, bad
			}
		}
	}
	f.multiplier = int(r.read(2)) + 1
	rb := int(r.read(4))
	f.x = []int{0, 1 << rb}
	for _, c := range f.partClass {
		for j := 0; j < f.classDim[c]; j++ {
			f.x = append(f.x, int(r.read(rb)))
		}
	}
	if r.eop || len(f.x) > 65 {
		return nil, bad
	}
	f.sorted = make([]int, len(f.x))
	for i := range f.sorted {
		f.sorted[i] = i
	}
	sort.SliceStable(f.sorted, func(a, b int) bool { return f.x[f.sorted[a]] < f.x[f.sorted[b]] })
	f.low = make([]int, len(f.x))
	f.high = make([]int, len(f.x))
	for i := 2; i < len(f.x); i++ {
		lo, hi := 0, 1
		lx, hx := -1, 1<<30
		for j := 0; j < i; j++ {
			if x := f.x[j]; x < f.x[i] && x > lx {
				lx, lo = x, j
			}
			if x := f.x[j]; x > f.x[i] && x < hx {
				hx, hi = x, j
			}
		}
		f.low[i], f.high[i] = lo, hi
	}
	return f, nil
}

// ---- audio ----

var floorRange = [4]int{256, 128, 86, 64}

// floor decodes a channel's floor curve into out (n values); false when
// the channel is unused in this packet.
func (d *decoder) floor(f *floor1, r *bits, out []float32) bool {
	if !r.bit() {
		return false
	}
	rng := floorRange[f.multiplier-1]
	y := make([]int, len(f.x))
	w := ilog(uint32(rng - 1))
	y[0], y[1] = int(r.read(w)), int(r.read(w))
	off := 2
	for _, c := range f.partClass {
		cdim, cbits := f.classDim[c], f.classSub[c]
		csub := (1 << cbits) - 1
		cval := 0
		if cbits > 0 {
			cval = d.books[f.classMain[c]].decode(r)
			if cval < 0 {
				return false
			}
		}
		for j := 0; j < cdim; j++ {
			book := f.subBooks[c][cval&csub]
			cval >>= cbits
			if book >= 0 {
				v := d.books[book].decode(r)
				if v < 0 {
					return false
				}
				y[off+j] = v
			}
		}
		off += cdim
	}
	if r.eop {
		return false
	}
	// the curve's points
	step := make([]bool, len(f.x))
	fy := make([]int, len(f.x))
	step[0], step[1] = true, true
	fy[0], fy[1] = y[0], y[1]
	for i := 2; i < len(f.x); i++ {
		lo, hi := f.low[i], f.high[i]
		pred := renderPoint(f.x[lo], fy[lo], f.x[hi], fy[hi], f.x[i])
		val := y[i]
		highroom, lowroom := rng-pred, pred
		room := lowroom * 2
		if highroom < lowroom {
			room = highroom * 2
		}
		if val != 0 {
			step[lo], step[hi], step[i] = true, true, true
			switch {
			case val >= room:
				if highroom > lowroom {
					fy[i] = val - lowroom + pred
				} else {
					fy[i] = pred - val + highroom - 1
				}
			case val&1 != 0:
				fy[i] = pred - (val+1)/2
			default:
				fy[i] = pred + val/2
			}
		} else {
			fy[i] = pred
		}
	}
	// lines between them
	n := len(out)
	lx, ly := 0, fy[0]*f.multiplier
	hx, hy := 0, ly
	for _, i := range f.sorted[1:] {
		if !step[i] {
			continue
		}
		hy = fy[i] * f.multiplier
		hx = f.x[i]
		renderLine(lx, ly, hx, hy, out)
		lx, ly = hx, hy
	}
	if hx < n {
		renderLine(hx, hy, n, hy, out)
	}
	return true
}

func renderPoint(x0, y0, x1, y1, x int) int {
	dy := y1 - y0
	adx := x1 - x0
	ady := dy
	if ady < 0 {
		ady = -ady
	}
	off := ady * (x - x0) / adx
	if dy < 0 {
		return y0 - off
	}
	return y0 + off
}

func renderLine(x0, y0, x1, y1 int, v []float32) {
	dy := y1 - y0
	adx := x1 - x0
	if adx <= 0 {
		return
	}
	ady := dy
	if ady < 0 {
		ady = -ady
	}
	base := dy / adx
	sy := base + 1
	if dy < 0 {
		sy = base - 1
	}
	ab := base
	if ab < 0 {
		ab = -ab
	}
	ady -= ab * adx
	x, y, err := x0, y0, 0
	if x < len(v) {
		v[x] = invDB(y)
	}
	for x = x0 + 1; x < x1 && x < len(v); x++ {
		err += ady
		if err >= adx {
			err -= adx
			y += sy
		} else {
			y += base
		}
		v[x] = invDB(y)
	}
}

var invDBTable = func() (t [256]float32) {
	// the spec's table runs from 1.0649863e-07 to 1.0 in equal ratios
	r := math.Pow(1/1.0649863e-07, 1.0/255)
	for i := range t {
		t[i] = float32(1.0649863e-07 * math.Pow(r, float64(i)))
	}
	t[255] = 1
	return
}()

func invDB(y int) float32 {
	return invDBTable[min(max(y, 0), 255)]
}

// residueDecode decodes residue rs into vectors vs (each n long); dnd
// marks vectors not to decode.
func (d *decoder) residueDecode(rs *residue, r *bits, vs [][]float32, dnd []bool) {
	n := 0
	if len(vs) > 0 {
		n = len(vs[0])
	}
	if rs.typ == 2 {
		any := false
		for _, x := range dnd {
			any = any || !x
		}
		if !any {
			return
		}
		ch := len(vs)
		inter := make([]float32, n*ch)
		d.residueVectors(rs, r, [][]float32{inter}, []bool{false}, 1)
		for i := 0; i < n; i++ {
			for j := 0; j < ch; j++ {
				vs[j][i] += inter[i*ch+j]
			}
		}
		return
	}
	d.residueVectors(rs, r, vs, dnd, rs.typ)
}

func (d *decoder) residueVectors(rs *residue, r *bits, vs [][]float32, dnd []bool, format int) {
	size := len(vs[0])
	begin, end := min(rs.begin, size), min(rs.end, size)
	cb := &d.books[rs.classBook]
	cpw := cb.dims
	toRead := end - begin
	parts := toRead / rs.partSize
	if parts <= 0 || cpw <= 0 {
		return
	}
	classes := make([][]int, len(vs))
	for j := range classes {
		classes[j] = make([]int, parts+cpw)
	}
	for pass := 0; pass < 8; pass++ {
		for pc := 0; pc < parts; {
			if pass == 0 {
				for j := range vs {
					if dnd[j] {
						continue
					}
					t := cb.decode(r)
					if t < 0 {
						return
					}
					for i := cpw - 1; i >= 0; i-- {
						classes[j][i+pc] = t % rs.classifications
						t /= rs.classifications
					}
				}
			}
			for i := 0; i < cpw && pc < parts; i++ {
				for j := range vs {
					if dnd[j] {
						continue
					}
					book := rs.books[classes[j][pc]][pass]
					if book < 0 {
						continue
					}
					bk := &d.books[book]
					if bk.vectors == nil || bk.dims == 0 {
						return
					}
					off := begin + pc*rs.partSize
					v := vs[j]
					if format == 0 {
						step := rs.partSize / bk.dims
						for k := 0; k < step; k++ {
							e := bk.decode(r)
							if e < 0 {
								return
							}
							vec := bk.vectors[e*bk.dims : (e+1)*bk.dims]
							for q, x := range vec {
								v[off+k+q*step] += x
							}
						}
					} else {
						for k := 0; k < rs.partSize; {
							e := bk.decode(r)
							if e < 0 {
								return
							}
							for _, x := range bk.vectors[e*bk.dims : (e+1)*bk.dims] {
								if k < rs.partSize {
									v[off+k] += x
								}
								k++
							}
						}
					}
				}
				pc++
			}
		}
	}
}

// audio decodes one audio packet and appends what it finishes to s.
func (d *decoder) audio(p []byte, s *Sound) {
	r := &bits{b: p}
	if r.bit() {
		return // not an audio packet
	}
	mi := int(r.read(ilog(uint32(len(d.modes) - 1))))
	if r.eop || mi >= len(d.modes) {
		return
	}
	md := d.modes[mi]
	bf := 0
	if md.blockflag {
		bf = 1
	}
	n := d.bs[bf]
	prevW, nextW := false, false
	if md.blockflag {
		prevW, nextW = r.bit(), r.bit()
	}
	mp := &d.mappings[md.mapping]
	half := n / 2
	ch := d.channels
	floors := make([][]float32, ch)
	used := make([]bool, ch)
	for c := 0; c < ch; c++ {
		floors[c] = make([]float32, half)
		used[c] = d.floor(d.floors[mp.floors[mp.mux[c]]], r, floors[c])
	}
	noRes := make([]bool, ch)
	for c := range noRes {
		noRes[c] = !used[c]
	}
	for i := range mp.mag {
		if !noRes[mp.mag[i]] || !noRes[mp.ang[i]] {
			noRes[mp.mag[i]], noRes[mp.ang[i]] = false, false
		}
	}
	res := make([][]float32, ch)
	for c := range res {
		res[c] = make([]float32, half)
	}
	for sm := range mp.floors {
		var vs [][]float32
		var dnd []bool
		for c := 0; c < ch; c++ {
			if mp.mux[c] == sm {
				vs = append(vs, res[c])
				dnd = append(dnd, noRes[c])
			}
		}
		if len(vs) > 0 {
			d.residueDecode(&d.residues[mp.residues[sm]], r, vs, dnd)
		}
	}
	for i := len(mp.mag) - 1; i >= 0; i-- {
		mv, av := res[mp.mag[i]], res[mp.ang[i]]
		for k := 0; k < half; k++ {
			M, A := mv[k], av[k]
			var nm, na float32
			if M > 0 {
				if A > 0 {
					nm, na = M, M-A
				} else {
					na, nm = M, M+A
				}
			} else {
				if A > 0 {
					nm, na = M, M+A
				} else {
					na, nm = M, M-A
				}
			}
			mv[k], av[k] = nm, na
		}
	}
	win := d.window(n, bf, prevW, nextW)
	cur := make([][]float32, ch)
	for c := 0; c < ch; c++ {
		if used[c] {
			for k := range res[c] {
				res[c][k] *= floors[c][k]
			}
		} else {
			for k := range res[c] {
				res[c][k] = 0
			}
		}
		out := make([]float32, n)
		d.imdct(res[c], out)
		for k := range out {
			out[k] *= win[k]
		}
		cur[c] = out
	}
	if d.prev != nil {
		pn := d.prevN
		off := pn/2 + pn/4 - n/4 // where the new block starts, in the previous one
		end := 3*pn/4 + n/4
		for pos := pn / 2; pos < end; pos++ {
			for c := 0; c < ch; c++ {
				var v float32
				if pos < pn {
					v = d.prev[c][pos]
				}
				if q := pos - off; q >= 0 && q < n {
					v += cur[c][q]
				}
				s.Samples = append(s.Samples, min(max(v, -1), 1))
			}
		}
	}
	d.prev, d.prevN = cur, n
}

// window is the Vorbis window for a block of n with its neighbours'
// sizes.
func (d *decoder) window(n, bf int, prevW, nextW bool) []float32 {
	key := [3]int{n, 0, 0}
	if bf == 1 && !prevW {
		key[1] = 1
	}
	if bf == 1 && !nextW {
		key[2] = 1
	}
	if w := d.windows[key]; w != nil {
		return w
	}
	w := make([]float32, n)
	bs0 := d.bs[0]
	ls, le, ln := 0, n/2, n/2
	if key[1] == 1 {
		ls, le, ln = n/4-bs0/4, n/4+bs0/4, bs0/2
	}
	rs, re, rn := n/2, n, n/2
	if key[2] == 1 {
		rs, re, rn = n*3/4-bs0/4, n*3/4+bs0/4, bs0/2
	}
	slope := func(i, start, size int, right bool) float32 {
		t := (float64(i-start) + 0.5) / float64(size) * math.Pi / 2
		if right {
			t += math.Pi / 2
		}
		s := math.Sin(t)
		return float32(math.Sin(math.Pi / 2 * s * s))
	}
	for i := range w {
		switch {
		case i < ls:
		case i < le:
			w[i] = slope(i, ls, ln, false)
		case i < rs:
			w[i] = 1
		case i < re:
			w[i] = slope(i, rs, rn, true)
		}
	}
	d.windows[key] = w
	return w
}
