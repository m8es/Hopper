package vflash

// The graphics processor's 3D part, as far as it is understood (worked out
// from Scooby-Doo's, Shrek's, Bratz's and Wacky Race's scenes, 16-17 Dec
// 2026):
//
//   - Numbers are 16-bit floats with a sign, 6 exponent bits (bias 31) and
//     9 mantissa bits (f16): the format of the number converter at
//     0xA4000000. Bratz's turning models check it: their rotation rows
//     (0x3DD6, 0x3A40 → 0.959, 0.281) are of length 1 only read this way.
//   - 0x20 rr nnnn writes n of them to registers rr on: 0x3C the model's
//     scale (3), 0x40 its 3×3 matrix (rows) and 0x4C its translation,
//     which together take a vertex straight to the camera's space. 0x50
//     and 0x5C are a second matrix and translation that are not applied:
//     Shrek never writes them, Bratz writes the same values as 0x40/0x4C
//     and Scooby changes them between objects (perhaps the lighting's).
//   - 0x0A addr points at a vertex buffer. 0x40 ff nnnn draws a strip,
//     0x44 ff nnnn a list of triangles: with bit 6 of ff (0x78) n
//     halfword indices follow (word offsets into the buffer, 5 words a
//     vertex), else (0x38) n vertices inline.
//   - A vertex is 10 halfwords: position (3), normal (3, of length 1),
//     texture u and v (0..1 of the texture), a BGR555 colour (lighting)
//     and 0x7FFF.
//   - The texture is the one 0x87/0x86/0x8F name, as for sprites; 0x86's
//     bits 0-2 and 3-5 are its width and height as 8 << n, and bits 17-18
//     its depth (texel3D).
//   - The camera looks down -z with y up: screen x = 256 + 512·x/−z and
//     y = 120 − 320·y/−z, a 4:3 picture on 512×240 pixels. (Measured from
//     Scooby's title panel, which fills the screen; the projection
//     registers, 0x78 on, are not decoded.)
//
// Render modes (0x1C, 0x1D, 0x1E: blending, culling, depth) are not
// decoded: every triangle is drawn opaque with a depth test.
//
// Scenery comes from vertex buffers on the disc and draws. Animated models
// (the characters, drawn as indexed strips) index buffers that the DSP
// fills each frame; with no DSP they hold their 0xB2B2 fill and are
// skipped (vertex).

type gpu3D struct {
	vb            uint32
	model, view   [9]float32
	mt, vt, scale [3]float32
	work          int // pixels touched since the processor was last asked how long a list took
	// a 0xD3 fill held back until the next drawing (gpu.applyFill), and the
	// last frame finished without sprites, as it was before that fill
	pend       [3]uint32
	havePend   bool
	plainShot  []uint16
	depth      [ScreenW * ScreenH]float32
	depthClear bool
}

var proj3D float32 = 512 // across; up and down it is 5/8 of this (projY)

// projY is the vertical scale: the picture is 4:3 on 512×240 pixels.
func projY() float32 { return proj3D * 5 / 8 }

func (g *gpu) d3() *gpu3D {
	if g.g3 == nil {
		g.g3 = &gpu3D{model: ident3, view: ident3, scale: [3]float32{1, 1, 1}}
		g.g3.clearDepth()
	}
	return g.g3
}

var ident3 = [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}

func (d *gpu3D) clearDepth() {
	for i := range d.depth {
		d.depth[i] = 1e30
	}
}

// f16 decodes the graphics processor's 16-bit float: sign, 6 exponent
// bits (bias 31) and 9 mantissa bits with a hidden bit, the format the
// number converter at 0xA4000000 makes (halfToFix). An exponent of 0 is 0.
func f16(h uint16) float32 {
	e := int(h >> 9 & 63)
	if e == 0 {
		return 0
	}
	v := 1 + float32(h&0x1ff)/512
	for e -= 31; e > 0; e-- {
		v *= 2
	}
	for ; e < 0; e++ {
		v /= 2
	}
	if h&0x8000 != 0 {
		return -v
	}
	return v
}

func (g *gpu) half(a, k uint32) uint16 {
	return uint16(g.rd(a+(k/2)*4) >> (16 * (k & 1)))
}

// reg3D takes a 0x20 register write of n values at a.
func (g *gpu) reg3D(r, a, n uint32) {
	d := g.d3()
	set := func(dst []float32) {
		for k := range dst {
			if uint32(k) < n {
				dst[k] = f16(g.half(a, uint32(k)))
			}
		}
	}
	switch r {
	case 0x3c:
		set(d.scale[:])
	case 0x40:
		set(d.model[:])
	case 0x4c:
		set(d.mt[:])
	case 0x50:
		set(d.view[:])
	case 0x5c:
		set(d.vt[:])
	}
}

// a vertex in eye space (z: distance in front, −z of the view), with its
// texture coordinates and colour; and projected: screen x, y and u/z, v/z,
// 1/z for perspective-correct texturing
type vtx3 struct {
	ex, ey, z, u, v  float32
	x, y, uz, vz, iz float32
	col              uint16
	ok               bool
}

const near3D = 0.05

func mul3(m *[9]float32, x, y, z float32) (float32, float32, float32) {
	return m[0]*x + m[1]*y + m[2]*z, m[3]*x + m[4]*y + m[5]*z, m[6]*x + m[7]*y + m[8]*z
}

// vertex transforms the vertex of 10 halfwords at a into eye space.
func (g *gpu) vertex(a uint32) vtx3 {
	d := g.d3()
	px, py, pz := f16(g.half(a, 0))*d.scale[0], f16(g.half(a, 1))*d.scale[1], f16(g.half(a, 2))*d.scale[2]
	wx, wy, wz := mul3(&d.model, px, py, pz)
	wx, wy, wz = wx+d.mt[0], wy+d.mt[1], wz+d.mt[2]
	// 0x40/0x4C already take the vertex to eye space: Shrek never sets
	// 0x50/0x5C, Bratz sets them to the same values as 0x40/0x4C and
	// Scooby changes them between objects, so they are not a camera
	// (perhaps the lighting's frame); they are kept but not applied.
	ex, ey, ez := wx, wy, wz
	v := vtx3{ex: ex, ey: ey, z: -ez, u: f16(g.half(a, 6)), v: f16(g.half(a, 7)), col: g.half(a, 8)}
	v.ok = v.z == v.z && v.ex == v.ex && v.ey == v.ey && v.z < 1e6 && v.z > -1e6
	// A vertex's last halfword is 0 (in buffers) or 0xFFFF (inline).
	// Buffers the DSP fills (animated characters: the DSP is not
	// emulated) still hold their 0xB2B2 fill; drawing them would cover
	// the screen with junk.
	if e := g.half(a, 9); e != 0 && e != 0xffff {
		v.ok = false
	}
	return v
}

func (v *vtx3) project() {
	iz := 1 / v.z
	v.x, v.y = ScreenW/2+proj3D*v.ex*iz, ScreenH/2-projY()*v.ey*iz
	v.uz, v.vz, v.iz = v.u*iz, v.v*iz, iz
}

// lerp3 is the point a fraction t of the way from a to b (eye space).
func lerp3(a, b vtx3, t float32) vtx3 {
	l := func(x, y float32) float32 { return x + (y-x)*t }
	return vtx3{ex: l(a.ex, b.ex), ey: l(a.ey, b.ey), z: l(a.z, b.z), u: l(a.u, b.u), v: l(a.v, b.v), col: a.col, ok: true}
}

// indexed draws n indices at a (halfwords: word offsets into the vertex
// buffer) as a strip or a list of triangles.
func (g *gpu) indexed(a, n uint32, strip bool) {
	vb := g.d3().vb
	cache := map[uint16]vtx3{}
	g.prims(n, strip, func(k uint32) vtx3 {
		i := g.half(a, k)
		v, ok := cache[i]
		if !ok {
			v = g.vertex(vb + uint32(i)*4)
			cache[i] = v
		}
		return v
	})
}

// inline draws n vertices at a (5 words each) as a strip or a list.
func (g *gpu) inline(a, n uint32, strip bool) {
	g.prims(min(n, 4096), strip, func(k uint32) vtx3 { return g.vertex(a + 20*k) })
}

func (g *gpu) prims(n uint32, strip bool, get func(k uint32) vtx3) {
	if !strip {
		for k := uint32(0); k+2 < n; k += 3 {
			g.tri3(get(k), get(k+1), get(k+2))
		}
		return
	}
	var v [3]vtx3
	for k := uint32(0); k < n; k++ {
		v[k%3] = get(k)
		if k >= 2 {
			g.tri3(v[(k-2)%3], v[(k-1)%3], v[k%3])
		}
	}
}

func edge(ax, ay, bx, by, px, py float32) float32 {
	return (bx-ax)*(py-ay) - (by-ay)*(px-ax)
}

// tri3 clips a triangle at the near plane and fills what is left.
func (g *gpu) tri3(a, b, c vtx3) {
	if !a.ok || !b.ok || !c.ok {
		return
	}
	in := [3]vtx3{a, b, c}
	var poly [4]vtx3
	n := 0
	for i := 0; i < 3; i++ {
		p, q := in[i], in[(i+1)%3]
		if p.z >= near3D {
			poly[n] = p
			n++
		}
		if (p.z >= near3D) != (q.z >= near3D) {
			poly[n] = lerp3(p, q, (near3D-p.z)/(q.z-p.z))
			n++
		}
	}
	if n < 3 {
		return
	}
	for i := 0; i < n; i++ {
		poly[i].project()
	}
	g.fillTri(poly[0], poly[1], poly[2])
	if n == 4 {
		g.fillTri(poly[0], poly[2], poly[3])
	}
}

// fillTri fills a projected triangle, textured and depth tested.
func (g *gpu) fillTri(a, b, c vtx3) {
	area := edge(a.x, a.y, b.x, b.y, c.x, c.y)
	if area == 0 || area != area {
		return
	}
	minX := max(0, int(min(a.x, b.x, c.x)))
	maxX := min(ScreenW-1, int(max(a.x, b.x, c.x)+1))
	minY := max(0, int(min(a.y, b.y, c.y)))
	maxY := min(ScreenH-1, int(max(a.y, b.y, c.y)+1))
	if minX > maxX || minY > maxY {
		return
	}
	d := g.d3()
	g.drawn++
	d.work += (maxX - minX + 1) * (maxY - minY + 1) / 2
	tw, th := float32(uint32(8)<<(g.texFmt&7)), float32(uint32(8)<<(g.texFmt>>3&7))
	inv := 1 / area
	for y := minY; y <= maxY; y++ {
		py := float32(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float32(x) + 0.5
			w0 := edge(b.x, b.y, c.x, c.y, px, py) * inv
			w1 := edge(c.x, c.y, a.x, a.y, px, py) * inv
			w2 := 1 - w0 - w1
			if w0 < 0 || w1 < 0 || w2 < 0 {
				continue
			}
			o := y*ScreenW + x
			iz := w0*a.iz + w1*b.iz + w2*c.iz
			z := 1 / iz
			if z >= d.depth[o] {
				continue
			}
			u := (w0*a.uz + w1*b.uz + w2*c.uz) * z * tw
			v := (w0*a.vz + w1*b.vz + w2*c.vz) * z * th
			tu, tv := wrapTex(u, tw), wrapTex(v, th)
			p, al := g.texel3D(tu, tv)
			if al == 0 {
				continue
			}
			p = modulate(p, a.col)
			d.depth[o] = z
			g.fb[o] = blend(g.fb[o], p, al)
		}
	}
}

func wrapTex(v, size float32) uint32 {
	n := int(v) % int(size)
	if n < 0 {
		n += int(size)
	}
	return uint32(n)
}

// modulate multiplies a BGR555 texel by a vertex colour (0x7FFF: as is).
func modulate(p, c uint16) uint16 {
	if c&0x7fff == 0x7fff {
		return p
	}
	var out uint16
	for sh := uint(0); sh < 15; sh += 5 {
		out |= uint16(int(p>>sh&31)*int(c>>sh&31)/31) << sh
	}
	return out
}

// texel3D is a texel of a 3D triangle's texture: 0x86 bits 17-18 give the
// depth here (3: 8 bits a pixel, 2: 4 bits, both through the CLUT; else 16
// bits); bit 8 means 4444 colours, as for sprites.
func (g *gpu) texel3D(u, v uint32) (uint16, int) {
	save := g.texFmt
	depth := uint32(0)
	switch g.texFmt >> 17 & 3 {
	case 3:
		depth = 1
	case 2:
		depth = 2
	}
	g.texFmt = g.texFmt&^(3<<9) | depth<<9
	p, a := g.texel(u, v)
	g.texFmt = save
	return p, a
}
