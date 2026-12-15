package ios

import (
	"encoding/binary"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The fast path for the common case of 2D drawing: affine (no perspective)
// triangles with one flat colour, at most one texture modulated or
// replacing, ordinary alpha blending or none, simple alpha tests, any depth
// test and all colour channels written. Integer arithmetic, no calls per
// pixel.

func (d *drawState) fastOK() bool {
	if d.cMask != [4]bool{true, true, true, true} || d.depthTest && d.dep == nil || d.stOn || d.premul {
		return false
	}
	if d.alphaTest {
		switch d.aFunc {
		case 0x0204, 0x0206, 0x0205, 0x0207: // GREATER, GEQUAL, NOTEQUAL, ALWAYS
		default:
			return false
		}
	}
	if d.blend {
		ok := (d.bs == 0x0302 || d.bs == 1) && d.bd == 0x0303 && d.bsa == d.bs && d.bda == d.bd
		ok = ok || d.bs == 1 && d.bd == 0 && d.bsa == 1 && d.bda == 0
		// additive: (ONE, ONE) and (SRC_ALPHA, ONE)
		ok = ok || (d.bs == 1 || d.bs == 0x0302) && d.bd == 1 && d.bsa == d.bs && d.bda == 1
		if !ok {
			return false
		}
	}
	if len(d.units) == 1 {
		u := &d.units[0]
		switch u.env.mode {
		case 0x2100: // MODULATE
		case 0x1E01: // REPLACE
			if u.t.format == 0x1906 { // alpha-only textures keep the vertex colour
				return false
			}
		default:
			return false
		}
		if u.t.w <= 0 || u.t.h <= 0 {
			return false
		}
	}
	return true
}

func (d *drawState) rasterFast(minx, miny, maxx, maxy int, ex, ey, ec [3]float32, tl [3]bool, inv float32,
	col [4]float32, st [2][3]float32, textured bool, sz [3]float32) {
	depth := d.depthTest
	flatZ := sz[0] == sz[1] && sz[1] == sz[2]
	dFunc, dWrite, dep := d.dFunc, d.dMask, d.dep
	cw := d.col.w
	pix := d.col.pix
	ci := [4]int32{}
	for k := 0; k < 4; k++ {
		v := col[k]
		top := float32(1)
		if d.overOne {
			top = 4 // a shader may brighten (colour × 1.18); products are clamped below
		}
		if v < 0 {
			v = 0
		} else if v > top {
			v = top
		}
		ci[k] = int32(v*256 + 0.5)
	}
	var u *drawUnit
	var tw, th int32
	var tpix []byte
	replace := false
	var wrapS, wrapT uint32
	near := true
	if textured {
		u = &d.units[0]
		tw, th, tpix = int32(u.t.w), int32(u.t.h), u.t.pix
		replace = u.env.mode == 0x1E01
		wrapS, wrapT = u.t.wrapS, u.t.wrapT
		near = u.near
	}
	// texture coordinates are linear in screen space: s = as*x + bs*y + cs
	var as, bs, cs, at, bt, ct float32
	if textured {
		// barycentric weights b_i = e_i*inv; s = sum b_i * s_i
		as = (ex[0]*st[0][0] + ex[1]*st[0][1] + ex[2]*st[0][2]) * inv
		bs = (ey[0]*st[0][0] + ey[1]*st[0][1] + ey[2]*st[0][2]) * inv
		cs = (ec[0]*st[0][0] + ec[1]*st[0][1] + ec[2]*st[0][2]) * inv
		at = (ex[0]*st[1][0] + ex[1]*st[1][1] + ex[2]*st[1][2]) * inv
		bt = (ey[0]*st[1][0] + ey[1]*st[1][1] + ey[2]*st[1][2]) * inv
		ct = (ec[0]*st[1][0] + ec[1]*st[1][1] + ec[2]*st[1][2]) * inv
		// to texel units (16.16 fixed point), sample centres at +0.5
		as, bs, cs = as*float32(tw), bs*float32(tw), cs*float32(tw)
		at, bt, ct = at*float32(th), bt*float32(th), ct*float32(th)
	}
	pow2 := func(n int32) bool { return n&(n-1) == 0 }
	wrap := func(i, n int32, mode uint32, p2 bool) int32 {
		switch mode {
		case 0x812F:
			if i < 0 {
				return 0
			}
			if i >= n {
				return n - 1
			}
			return i
		case 0x8370:
			p := i % (2 * n)
			if p < 0 {
				p += 2 * n
			}
			if p >= n {
				p = 2*n - 1 - p
			}
			return p
		}
		if p2 {
			return i & (n - 1)
		}
		i %= n
		if i < 0 {
			i += n
		}
		return i
	}
	p2w, p2h := pow2(tw), pow2(th)
	clampS, clampT := wrapS == 0x812F, wrapT == 0x812F
	aRef := int32(d.aRef*255 + 0.5)
	white := ci == [4]int32{256, 256, 256, 256}
	flat := uint32(min(ci[0]*255>>8, 255)) | uint32(min(ci[1]*255>>8, 255))<<8 | uint32(min(ci[2]*255>>8, 255))<<16 | uint32(min(ci[3]*255>>8, 255))<<24
	blendMode := 0 // 0 none, 1 src-alpha, 2 premultiplied (ONE, 1-SA), 3 (ONE, ONE), 4 (SRC_ALPHA, ONE)
	if d.blend && d.bd == 1 {
		blendMode = 3
		if d.bs == 0x0302 {
			blendMode = 4
		}
	} else if d.blend && d.bd == 0x0303 {
		if d.bs == 0x0302 {
			blendMode = 1
		} else {
			blendMode = 2
		}
	}
	// pixel-aligned 1:1 sprites: sample exactly, as bilinear would
	// (flipped too), and exact halvings (a 2x texture drawn at half size,
	// with every sample midway between four texels: their average)
	half := false
	if textured && !near {
		ds, dt := as*65536, at*65536
		ds2, dt2 := bs*65536, bt*65536
		unit := func(v, k float32) bool { return v > k*65536-1 && v < k*65536+1 || v < -k*65536+1 && v > -k*65536-1 }
		if dt > -1 && dt < 1 && ds2 > -1 && ds2 < 1 {
			fs := as*(float32(minx)+0.5) + bs*(float32(miny)+0.5) + cs
			ft := at*(float32(minx)+0.5) + bt*(float32(miny)+0.5) + ct
			fx, fy := fs-float32(math.Floor(float64(fs))), ft-float32(math.Floor(float64(ft)))
			if unit(ds, 1) && unit(dt2, 1) && fx > 0.49 && fx < 0.51 && fy > 0.49 && fy < 0.51 {
				near = true
			}
			if unit(ds, 2) && unit(dt2, 2) && (fx < 0.01 || fx > 0.99) && (fy < 0.01 || fy > 0.99) {
				half = true
			}
		}
	}
	// sample is a bilinear fetch at texel position s, t (16.16, centres at
	// whole numbers), with the texture's wrap modes
	sample := func(s, t int32) uint32 {
		x0, y0 := s>>16, t>>16
		fx, fy := uint32((s>>8)&255), uint32((t>>8)&255)
		var x1, y1 int32
		if clampS || !p2w || wrapS == 0x8370 {
			x1 = wrap(x0+1, tw, wrapS, p2w)
			x0 = wrap(x0, tw, wrapS, p2w)
		} else {
			x1 = (x0 + 1) & (tw - 1)
			x0 &= tw - 1
		}
		if clampT || !p2h || wrapT == 0x8370 {
			y1 = wrap(y0+1, th, wrapT, p2h)
			y0 = wrap(y0, th, wrapT, p2h)
		} else {
			y1 = (y0 + 1) & (th - 1)
			y0 &= th - 1
		}
		r0, r1 := y0*tw*4, y1*tw*4
		c00 := binary.LittleEndian.Uint32(tpix[r0+x0*4:])
		c10 := binary.LittleEndian.Uint32(tpix[r0+x1*4:])
		c01 := binary.LittleEndian.Uint32(tpix[r1+x0*4:])
		c11 := binary.LittleEndian.Uint32(tpix[r1+x1*4:])
		if half {
			return avg32(avg32(c00, c10), avg32(c01, c11))
		}
		return lerp32(lerp32(c00, c10, fx), lerp32(c01, c11, fx), fy)
	}
	// the common case gets a loop of its own: filtered texture, white,
	// no alpha test, depth (if any) flat
	tight := textured && !near && !replace && !d.alphaTest && (!depth || flatZ)
	rows := func(ya, yb int) {
		for y := ya; y < yb; y++ {
			py := float32(y) + 0.5
			// the covered span, from the three edge functions
			lo, hi := float32(minx), float32(maxx)
			for i := 0; i < 3; i++ {
				c := ey[i]*py + ec[i]
				switch {
				case ex[i] > 0:
					lo = max(lo, -c/ex[i]-0.5)
				case ex[i] < 0:
					hi = min(hi, -c/ex[i]-0.5)
				default:
					if c < 0 {
						hi = lo - 1
					}
				}
			}
			x := max(minx, int(lo)-1)
			xe := min(maxx, int(hi)+2)
			if x >= xe {
				continue
			}
			px := float32(x) + 0.5
			e0 := ex[0]*px + ey[0]*py + ec[0]
			e1 := ex[1]*px + ey[1]*py + ec[1]
			e2 := ex[2]*px + ey[2]*py + ec[2]
			fs := as*px + bs*py + cs
			ft := at*px + bt*py + ct
			s := int32(fs*65536) - 32768
			t := int32(ft*65536) - 32768
			ds, dt := int32(as*65536), int32(at*65536)
			row := y * cw
			if tight {
				// the covered pixels of a row are contiguous: find them,
				// then run without per-pixel edge tests
				in := func(e0, e1, e2 float32) bool {
					return (e0 > 0 || e0 == 0 && tl[0]) && (e1 > 0 || e1 == 0 && tl[1]) && (e2 > 0 || e2 == 0 && tl[2])
				}
				for x < xe && !in(e0, e1, e2) {
					x, e0, e1, e2, s, t = x+1, e0+ex[0], e1+ex[1], e2+ex[2], s+ds, t+dt
				}
				end := x
				for k := xe - 1; k > x; k-- {
					dk := float32(k - x)
					if in(e0+ex[0]*dk, e1+ex[1]*dk, e2+ex[2]*dk) {
						end = k + 1
						break
					}
				}
				if end == x && x < xe {
					end = x + 1 // just the first
				}
				if x < end {
					var drow []float32
					if depth {
						drow = dep[row+x : row+end]
					}
					spanBilinear(pix[(row+x)*4:(row+end)*4], drow, tpix, tw, th, s, t, ds, dt, blendMode, depth, dFunc, dWrite, sz[0], half, white, ci, sample)
				}
				continue
			}
			for ; x < xe; x, e0, e1, e2, s, t = x+1, e0+ex[0], e1+ex[1], e2+ex[2], s+ds, t+dt {
				if !((e0 > 0 || e0 == 0 && tl[0]) && (e1 > 0 || e1 == 0 && tl[1]) && (e2 > 0 || e2 == 0 && tl[2])) {
					continue
				}
				var z float32
				if depth {
					// the same sum as the general path, so equal depths compare equal
					if flatZ {
						z = sz[0]
					} else {
						z = sz[0] + e1*inv*(sz[1]-sz[0]) + e2*inv*(sz[2]-sz[0])
					}
					if !depthPass(dFunc, z, dep[row+x]) {
						continue
					}
				}
				var px uint32 // the fragment, RGBA little-endian
				if textured {
					if near {
						ix := wrap((s+32768)>>16, tw, wrapS, p2w)
						iy := wrap((t+32768)>>16, th, wrapT, p2h)
						px = binary.LittleEndian.Uint32(tpix[(iy*tw+ix)*4:])
					} else {
						px = sample(s, t)
					}
					if replace {
						if u.t.format == 0x1907 || u.t.format == 0x1909 {
							px = px&0x00ffffff | uint32(min(ci[3]*255>>8, 255))<<24
						}
					} else if !white {
						r := min((int32(px&255)*ci[0])>>8, 255)
						g := min((int32(px>>8&255)*ci[1])>>8, 255)
						b := min((int32(px>>16&255)*ci[2])>>8, 255)
						a := min((int32(px>>24)*ci[3])>>8, 255)
						px = uint32(r) | uint32(g)<<8 | uint32(b)<<16 | uint32(a)<<24
					}
				} else {
					px = flat
				}
				a := int32(px >> 24)
				if d.alphaTest {
					switch d.aFunc {
					case 0x0204:
						if a <= aRef {
							continue
						}
					case 0x0206:
						if a < aRef {
							continue
						}
					case 0x0205:
						if a == aRef {
							continue
						}
					}
				}
				if depth && dWrite {
					dep[row+x] = z
				}
				o := (row + x) * 4
				switch blendMode {
				case 1:
					if a == 0 {
						continue
					}
					if a < 255 {
						px = lerp32(binary.LittleEndian.Uint32(pix[o:]), px, uint32(a+a>>7))
					}
				case 2:
					if a == 0 && px == 0 {
						continue
					}
					if a < 255 {
						px = addSat32(px, scale32(binary.LittleEndian.Uint32(pix[o:]), uint32(256-(a+a>>7))))
					}
				case 3:
					if px == 0 {
						continue
					}
					px = addSat32(px, binary.LittleEndian.Uint32(pix[o:]))
				case 4:
					if a == 0 {
						continue
					}
					px = addSat32(scale32(px, uint32(a+a>>7)), binary.LittleEndian.Uint32(pix[o:]))
				}
				binary.LittleEndian.PutUint32(pix[o:], px)
			}
		}
	}
	// queued like every other triangle: drawn at once, a sprite would land
	// under triangles drawn before it that are still waiting in the queue
	// (Finding Nemo's menu vanished under its background)
	d.emit(miny, maxy, (maxx-minx)*(maxy-miny), rows)
}

// A frame's triangles are not drawn as each draw call comes but queued
// (rasterQueue), and the queue is drawn when the app next does anything
// but draw and set state: every CPU then takes its share of bands of
// rows through all the queued triangles in order, so small triangles
// (most of a 3D scene) are shared out too, and each pixel still sees its
// triangles in the order they were drawn. A job keeps everything it needs
// (its draw's state, vertices and shader frame); only textures and the
// pixels themselves are read when it runs, and anything that changes
// those empties the queue first (wrapGLFlush).
type rasterQueue struct {
	jobs []rasterJob
	area int
	// async: CPUs start on the triangles while the app goes on (the
	// Android runner; see rasterWorkers)
	async bool
	rw    *rasterWorkers
	// after is run once every worker has drawn afterSeq triangles (a
	// swap's picture is then whole)
	after    func()
	afterSeq int64
}

// poll runs after when its triangles are drawn.
func (q *rasterQueue) poll() {
	if q.after == nil || q.rw == nil {
		return
	}
	for i := range q.rw.done {
		if q.rw.done[i].n.Load() < q.afterSeq {
			return
		}
	}
	f := q.after
	q.after = nil
	f()
}

type rasterJob struct {
	y0, y1 int
	rows   func(a, b int)
}

// emit draws rows [y0, y1) of a triangle with rows, now or queued.
func (d *drawState) emit(y0, y1, area int, rows func(a, b int)) {
	q := d.q
	if q == nil || noRasterQueue {
		parallelRows(y0, y1, area, rows)
		return
	}
	if q.async && !noAsyncRaster && q.startWorkers() {
		q.rw.add(rasterJob{y0, y1, rows}, area)
		return
	}
	q.jobs = append(q.jobs, rasterJob{y0, y1, rows})
	q.area += area
	if len(q.jobs) >= 1<<13 {
		q.flush()
	}
}

// glNoFlush are the GL calls that leave the queued triangles waiting:
// draws, and state that a queued triangle has already taken what it needs
// from. Every other GL or EGL call (a clear, a texture upload, reading
// pixels, a framebuffer change, a swap) draws the queue first.
var glNoFlush = map[string]bool{}

func init() {
	for _, n := range strings.Fields(`DrawArrays DrawElements
		Uniform1f Uniform2f Uniform3f Uniform4f Uniform1i Uniform2i Uniform3i Uniform4i
		Uniform1fv Uniform2fv Uniform3fv Uniform4fv Uniform1iv Uniform2iv Uniform3iv Uniform4iv
		UniformMatrix2fv UniformMatrix3fv UniformMatrix4fv
		UseProgram BindBuffer BufferData BufferSubData VertexAttribPointer
		EnableVertexAttribArray DisableVertexAttribArray VertexAttrib1f VertexAttrib2f
		VertexAttrib3f VertexAttrib4f VertexAttrib4fv BindVertexArray BindVertexArrayOES
		BindTexture ActiveTexture Enable Disable BlendFunc BlendFuncSeparate
		BlendEquation BlendEquationSeparate BlendColor DepthFunc DepthMask DepthRangef
		ColorMask CullFace FrontFace Viewport Scissor PolygonOffset LineWidth
		StencilFunc StencilFuncSeparate StencilOp StencilOpSeparate StencilMask StencilMaskSeparate
		GetError GetUniformLocation GetAttribLocation IsEnabled GetIntegerv GetFloatv GetBooleanv
		MatrixMode LoadIdentity PushMatrix PopMatrix Translatef Rotatef Scalef MultMatrixf
		LoadMatrixf Orthof Frustumf Color4f Color4ub VertexPointer TexCoordPointer ColorPointer
		NormalPointer EnableClientState DisableClientState ClientActiveTexture TexEnvi TexEnvf
		TexEnvfv TexEnviv AlphaFunc ShadeModel PointSize Hint PixelStorei Clear
		TexParameteri TexParameterf TexParameterx
		ClearColor ClearDepthf ClearStencil GenBuffers GenTextures GenFramebuffers
		GenRenderbuffers GetString BindFramebuffer`) {
		glNoFlush["_gl"+n] = true
	}
	glNoFlush["_eglSwapBuffers"] = true // waits itself (or leaves it for later)
	for _, n := range strings.Fields("GetCurrentSurface GetCurrentContext GetCurrentDisplay GetError QuerySurface GetDisplay") {
		glNoFlush["_egl"+n] = true
	}
}

// wrapGLFlush makes every GL and EGL call not in glNoFlush draw the queue
// first, those registered from now on too (Register).
func wrapGLFlush(m *Machine) {
	m.glWrap = true
	for i := range m.imports {
		im := &m.imports[i]
		im.fn = glFlushFirst(im.name, im.fn)
	}
}

// glFlushFirst is fn drawing the queue first, when name is such a call.
func glFlushFirst(name string, fn HostFunc) HostFunc {
	if fn == nil || !strings.HasPrefix(name, "_gl") && !strings.HasPrefix(name, "_egl") ||
		glNoFlush[name] || glNoFlush[strings.TrimSuffix(name, "OES")] {
		return fn
	}
	return func(m *Machine) {
		if m.rq != nil {
			m.rq.flush()
		}
		fn(m)
	}
}

// noRasterQueue draws each triangle as it comes (tests compare).
var noRasterQueue bool

// rasterBand is the height of the bands of rows the CPUs take in turn.
const rasterBand = 16

// flush draws the queued triangles.
func (q *rasterQueue) flush() {
	if q == nil {
		return
	}
	if q.rw != nil {
		q.rw.wait()
		if f := q.after; f != nil {
			q.after = nil
			f()
		}
	}
	if len(q.jobs) == 0 {
		return
	}
	jobs := q.jobs
	defer func() {
		clear(jobs)
		q.jobs, q.area = jobs[:0], 0
	}()
	n := min(runtime.NumCPU(), 8)
	if n < 2 || q.area < 1<<14 {
		for _, j := range jobs {
			j.rows(j.y0, j.y1)
		}
		return
	}
	var wg sync.WaitGroup
	for w := 0; w < n; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for _, j := range jobs {
				for c := j.y0 / rasterBand; c*rasterBand < j.y1; c++ {
					if c%n != w {
						continue
					}
					a, b := max(j.y0, c*rasterBand), min(j.y1, (c+1)*rasterBand)
					j.rows(a, b)
				}
			}
		}(w)
	}
	wg.Wait()
}

// div255 divides a product of two bytes by 255, rounded.
func div255(x int32) int32 { return (x + 128 + (x+128)>>8) >> 8 }

// parallelRows runs rows over [y0, y1), split across the CPUs when the
// area is big enough to be worth it. Rows write disjoint pixels.
func parallelRows(y0, y1, area int, rows func(a, b int)) {
	n := runtime.NumCPU()
	if n < 2 || area < 1<<15 || y1-y0 < 16 {
		rows(y0, y1)
		return
	}
	n = min(n, 8)
	chunk := (y1 - y0 + n - 1) / n
	var wg sync.WaitGroup
	for a := y0; a < y1; a += chunk {
		b := min(a+chunk, y1)
		wg.Add(1)
		go func(a, b int) {
			defer wg.Done()
			rows(a, b)
		}(a, b)
	}
	wg.Wait()
}

// lerp32 mixes two RGBA pixels: f in 0..256 is how much of b.
func lerp32(a, b, f uint32) uint32 {
	g := 256 - f
	rb := ((a&0x00ff00ff)*g + (b&0x00ff00ff)*f) >> 8 & 0x00ff00ff
	ga := ((a>>8&0x00ff00ff)*g + (b>>8&0x00ff00ff)*f) & 0xff00ff00
	return rb | ga
}

// avg32 is lerp32(a, b, 128): each channel's average, rounded down.
func avg32(a, b uint32) uint32 { return a&b + (a^b)&0xfefefefe>>1 }

// scale32 multiplies every channel by f/256.
func scale32(a, f uint32) uint32 {
	rb := (a & 0x00ff00ff) * f >> 8 & 0x00ff00ff
	ga := (a >> 8 & 0x00ff00ff) * f & 0xff00ff00
	return rb | ga
}

// addSat32 adds two RGBA pixels channel by channel, saturating.
func addSat32(a, b uint32) uint32 {
	var out uint32
	for sh := uint32(0); sh < 32; sh += 8 {
		v := (a>>sh)&255 + (b>>sh)&255
		if v > 255 {
			v = 255
		}
		out |= v << sh
	}
	return out
}

// spanBilinear draws a run of covered pixels with a filtered texture (see
// rasterFast's tight case): dst is the run's pixels, dep its depths when
// testing depth. Texels away from the texture's edges are read directly;
// the rest go through sample, which applies the wrap modes.
func spanBilinear(dst []byte, dep []float32, tpix []byte, tw, th, s, t, ds, dt int32, blendMode int,
	depth bool, dFunc uint32, dWrite bool, z float32, half, white bool, ci [4]int32, sample func(s, t int32) uint32) {
	n := len(dst) / 4
	for i := 0; i < n; i, s, t = i+1, s+ds, t+dt {
		if depth && !depthPass(dFunc, z, dep[i]) {
			continue
		}
		var px uint32
		x0, y0 := s>>16, t>>16
		if uint32(x0) < uint32(tw-1) && uint32(y0) < uint32(th-1) {
			o := (y0*tw + x0) * 4
			r := tpix[o : o+tw*4+8]
			c00 := binary.LittleEndian.Uint32(r)
			c10 := binary.LittleEndian.Uint32(r[4:])
			c01 := binary.LittleEndian.Uint32(r[tw*4:])
			c11 := binary.LittleEndian.Uint32(r[tw*4+4:])
			if half {
				px = avg32(avg32(c00, c10), avg32(c01, c11))
			} else {
				fx, fy := uint32((s>>8)&255), uint32((t>>8)&255)
				px = lerp32(lerp32(c00, c10, fx), lerp32(c01, c11, fx), fy)
			}
		} else {
			px = sample(s, t)
		}
		if !white { // modulated by the vertex colour
			r := min((int32(px&255)*ci[0])>>8, 255)
			g := min((int32(px>>8&255)*ci[1])>>8, 255)
			b := min((int32(px>>16&255)*ci[2])>>8, 255)
			a := min((int32(px>>24)*ci[3])>>8, 255)
			px = uint32(r) | uint32(g)<<8 | uint32(b)<<16 | uint32(a)<<24
		}
		if depth && dWrite {
			dep[i] = z
		}
		a := int32(px >> 24)
		o := i * 4
		switch blendMode {
		case 1:
			if a == 0 {
				continue
			}
			if a < 255 {
				px = lerp32(binary.LittleEndian.Uint32(dst[o:]), px, uint32(a+a>>7))
			}
		case 2:
			if a == 0 && px == 0 {
				continue
			}
			if a < 255 {
				px = addSat32(px, scale32(binary.LittleEndian.Uint32(dst[o:]), uint32(256-(a+a>>7))))
			}
		case 3:
			if px == 0 {
				continue
			}
			px = addSat32(px, binary.LittleEndian.Uint32(dst[o:]))
		case 4:
			if a == 0 {
				continue
			}
			px = addSat32(scale32(px, uint32(a+a>>7)), binary.LittleEndian.Uint32(dst[o:]))
		}
		binary.LittleEndian.PutUint32(dst[o:], px)
	}
}

// rasterWorkers draw a queue's triangles while the app goes on running:
// a frame's time is then the longer of the app's work and the drawing,
// not their sum. Each worker has its share of the bands of rows and goes
// through the triangles in the order they came, as far as they have been
// given out (pub); flush waits for all of them. Triangles sit in a ring,
// and no more wait than it holds.
//
// What a queued triangle reads is as before: its own state, textures and
// the pixels, and whatever changes those waits for the workers first.
type rasterWorkers struct {
	ring     [rasterRing]rasterJob
	n        int64 // triangles added (the app's goroutine only)
	base     int64 // n at the last wait
	low      int64 // every worker has drawn at least this many
	pending  int   // area added since pub moved
	pub      atomic.Int64
	done     []rasterDone
	mu       sync.Mutex
	work     *sync.Cond // pub moved
	idle     *sync.Cond // a worker caught up
	sleeping atomic.Int32
	waiting  atomic.Bool
	quit     atomic.Bool
}

type rasterDone struct {
	n atomic.Int64
	_ [56]byte // a cache line each
}

const rasterRing = 1 << 13

// startWorkers starts the workers the first time; false on one CPU.
func (q *rasterQueue) startWorkers() bool {
	if q.rw != nil {
		return true
	}
	if runtime.NumCPU() < 2 {
		q.async = false
		return false
	}
	// a CPU is left for the app itself, which is what a frame waits on
	n := min(runtime.NumCPU()-1, 8)
	rw := &rasterWorkers{done: make([]rasterDone, n)}
	rw.work, rw.idle = sync.NewCond(&rw.mu), sync.NewCond(&rw.mu)
	q.rw = rw
	for w := 0; w < n; w++ {
		go rw.run(w, n)
	}
	return true
}

func (rw *rasterWorkers) add(j rasterJob, area int) {
	if rw.n-rw.low >= rasterRing {
		// the ring is full: on when the slowest worker is half through it
		rw.publish()
		for i := 0; ; i++ {
			rw.low = rw.n
			for k := range rw.done {
				rw.low = min(rw.low, rw.done[k].n.Load())
			}
			if rw.n-rw.low <= rasterRing/2 {
				break
			}
			if i < 100 {
				runtime.Gosched()
			} else {
				time.Sleep(50 * time.Microsecond)
			}
		}
	}
	rw.ring[rw.n&(rasterRing-1)] = j
	rw.n++
	rw.pending += area
	if rw.pending >= 1<<12 || rw.n-rw.pub.Load() >= 64 {
		rw.publish()
	}
}

func (rw *rasterWorkers) publish() {
	rw.pending = 0
	if rw.pub.Load() == rw.n {
		return
	}
	rw.pub.Store(rw.n)
	if rw.sleeping.Load() > 0 {
		rw.mu.Lock()
		rw.work.Broadcast()
		rw.mu.Unlock()
	}
}

func (rw *rasterWorkers) caughtUp() bool {
	for i := range rw.done {
		if rw.done[i].n.Load() != rw.n {
			return false
		}
	}
	return true
}

// wait gives out every triangle and returns when all are drawn.
func (rw *rasterWorkers) wait() {
	if rw.base == rw.n {
		return
	}
	rw.publish()
	if RasterWaited != nil {
		t0 := time.Now()
		defer func() { RasterWaited(time.Since(t0)) }()
	}
	for i := 0; i < 200 && !rw.caughtUp(); i++ {
		runtime.Gosched()
	}
	if !rw.caughtUp() {
		rw.mu.Lock()
		rw.waiting.Store(true)
		for !rw.caughtUp() {
			rw.idle.Wait()
		}
		rw.waiting.Store(false)
		rw.mu.Unlock()
	}
	// the drawn triangles' closures (their vertices and frames) can go
	for i := max(rw.base, rw.n-rasterRing); i < rw.n; i++ {
		rw.ring[i&(rasterRing-1)] = rasterJob{}
	}
	rw.base, rw.low = rw.n, rw.n
}

func (rw *rasterWorkers) run(w, n int) {
	d := &rw.done[w]
	at := int64(0)
	for {
		p := rw.pub.Load()
		if at == p {
			for i := 0; i < 100 && at == p; i++ {
				runtime.Gosched()
				p = rw.pub.Load()
			}
			if at == p {
				rw.mu.Lock()
				rw.sleeping.Add(1)
				for p = rw.pub.Load(); at == p && !rw.quit.Load(); p = rw.pub.Load() {
					rw.work.Wait()
				}
				rw.sleeping.Add(-1)
				rw.mu.Unlock()
				if rw.quit.Load() {
					return
				}
			}
		}
		for ; at < p; at++ {
			j := &rw.ring[at&(rasterRing-1)]
			for c := j.y0 / rasterBand; c*rasterBand < j.y1; c++ {
				if c%n != w {
					continue
				}
				j.rows(max(j.y0, c*rasterBand), min(j.y1, (c+1)*rasterBand))
			}
			d.n.Store(at + 1)
		}
		if rw.waiting.Load() {
			rw.mu.Lock()
			rw.idle.Broadcast()
			rw.mu.Unlock()
		}
	}
}

// StopRaster ends the queue's workers (the machine is done with).
func (m *Machine) StopRaster() {
	q := m.rq
	if q == nil || q.rw == nil {
		return
	}
	q.rw.wait()
	q.async = false
	q.rw.quit.Store(true)
	q.rw.mu.Lock()
	q.rw.work.Broadcast()
	q.rw.mu.Unlock()
	q.rw = nil
}

// noAsyncRaster keeps the queue's drawing to flush (tests compare).
var noAsyncRaster bool

// RasterWaited, when set (measuring), is told how long each wait for the
// workers took.
var RasterWaited func(time.Duration)

// AsyncRaster turns drawing alongside the app on or off (before the first
// frame; on is the Android runner's default).
func (m *Machine) AsyncRaster(on bool) { m.rq.async = on }
