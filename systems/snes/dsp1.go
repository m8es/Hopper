package snes

import "math"

// The DSP-1 (Super Mario Kart, Pilotwings, Suzuka 8 Hours and others) is
// a NEC uPD77C25 running Nintendo's maths program. Hopper does not have
// that program; it does the chip's commands itself, from what each one is
// documented to compute (the commands, their parameters and their order
// are public; the arithmetic here is ordinary floating point, so results
// can differ from the chip's in the last bits).
//
// The game writes a command byte to the data register, then the command's
// 16-bit parameters (low byte first), then reads the results the same
// way. The status register always says the chip is ready.
//
// Raster (0Ah) runs until the game stops it. Games stop it either by
// writing a new command, or (Super Mario Kart) by writing the word 8000h
// a few times; those words are swallowed, and the next byte that is not
// part of one is a command.

type dsp1 struct {
	cmd    byte
	in     []int16 // parameters received
	need   int     // parameters the command takes
	out    []uint16
	outAt  int
	lowIn  bool // the low byte of a parameter is in inByte
	inB    byte
	lowOut bool // the low byte of a result has been read

	busy bool // a command is collecting parameters

	ending bool // Raster was ended by 8000h words; more may follow
	endLow bool // a 00h byte arrived that may start another 8000h

	// the projection set by Parameter (02h)
	eye, fwd, right, down [3]float64
	les                   float64
	cx, cy                float64
	vs                    int16 // Raster's next line

	matrix [3][3][3]float64 // attitudes A, B and C
}

var dsp1In = map[byte]int{
	0x00: 2, 0x20: 2, 0x10: 2, 0x04: 2, 0x08: 3, 0x18: 4, 0x38: 4, 0x28: 3,
	0x0C: 3, 0x1C: 6, 0x02: 7, 0x0A: 1, 0x06: 3, 0x0E: 2,
	0x01: 4, 0x11: 4, 0x21: 4, 0x0D: 3, 0x1D: 3, 0x2D: 3, 0x03: 3, 0x13: 3, 0x23: 3,
	0x0B: 3, 0x1B: 3, 0x2B: 3, 0x14: 6, 0x0F: 1, 0x1F: 1, 0x2F: 1,
}

func (d *dsp1) readSR() byte { return 0x80 }

func (d *dsp1) writeDR(v byte) {
	if d.ending || d.busy && d.cmd == 0x0A && len(d.in) >= d.need {
		if d.endLow {
			d.endLow = false
			if v == 0x80 { // 8000h: Raster ends here
				d.ending, d.busy = true, false
				d.out, d.outAt, d.lowOut = d.out[:0], 0, false
				return
			}
			// the 00h was a command (Multiply), and v its first byte
			d.ending, d.busy = false, false
			d.writeDR(0x00)
			d.writeDR(v)
			return
		}
		if v == 0x00 {
			d.endLow = true
			return
		}
		d.ending, d.busy = false, false
	}
	if !d.busy || len(d.in) >= d.need {
		// a command (one written while results are still to be read
		// cuts them short, as games end Raster's endless lines)
		n, ok := dsp1In[v]
		if !ok {
			d.busy = false
			return
		}
		d.cmd, d.need, d.in, d.out, d.outAt, d.lowOut, d.lowIn = v, n, d.in[:0], d.out[:0], 0, false, false
		d.busy = true
		return
	}
	if !d.lowIn {
		d.inB, d.lowIn = v, true
		return
	}
	d.lowIn = false
	d.in = append(d.in, int16(uint16(d.inB)|uint16(v)<<8))
	if len(d.in) == d.need {
		d.run()
		d.busy = len(d.out) > 0 || d.cmd == 0x0A
	}
}

func (d *dsp1) readDR() byte {
	if d.outAt >= len(d.out) {
		if d.cmd == 0x0A && d.busy && len(d.in) >= d.need {
			// Raster goes on to the next line by itself
			d.vs++
			d.raster()
		} else {
			return 0x80
		}
	}
	w := d.out[d.outAt]
	if !d.lowOut {
		d.lowOut = true
		return byte(w)
	}
	d.lowOut = false
	d.outAt++
	if d.outAt >= len(d.out) && d.cmd != 0x0A {
		d.busy = false
	}
	return byte(w >> 8)
}

func s16(v float64) uint16 {
	v = math.Round(v)
	if v > 32767 {
		v = 32767
	}
	if v < -32768 {
		v = -32768
	}
	return uint16(int16(v))
}

func angle(a int16) float64 { return float64(a) * math.Pi / 32768 }

func (d *dsp1) run() {
	p := func(i int) float64 { return float64(d.in[i]) }
	d.out, d.outAt, d.lowOut = d.out[:0], 0, false
	put := func(v ...float64) {
		for _, x := range v {
			d.out = append(d.out, s16(x))
		}
	}
	switch d.cmd {
	case 0x00, 0x20: // Multiply
		r := p(0) * p(1) / 32768
		if d.cmd == 0x20 {
			r = (p(0)*p(1) + 16384) / 32768
		}
		put(r)
	case 0x10: // Inverse: a coefficient and an exponent
		c, e := p(0), p(1)
		if c == 0 {
			put(0x7FFF, 0x002F)
			break
		}
		// 1/(c/32768 * 2^e) as a fraction in [0.5, 1) and an exponent
		f, ex := math.Frexp(32768 / c)
		ex -= int(e)
		if ex > 0x2F || f == 0 {
			put(math.Copysign(0x7FFF, c), 0x002F)
			break
		}
		if ex < -0x30 {
			put(0, 0)
			break
		}
		v := f
		put(v*32768, float64(ex))
	case 0x04: // Triangle
		a, r := angle(d.in[0]), p(1)
		put(r*math.Sin(a), r*math.Cos(a))
	case 0x08: // Radius: x²+y²+z², 32 bits
		v := int64(d.in[0])*int64(d.in[0]) + int64(d.in[1])*int64(d.in[1]) + int64(d.in[2])*int64(d.in[2])
		v <<= 1
		d.out = append(d.out, uint16(v), uint16(v>>16))
	case 0x18, 0x38: // Range
		v := (p(0)*p(0) + p(1)*p(1) + p(2)*p(2) - p(3)*p(3)) / 32768
		put(v)
	case 0x28: // Distance
		put(math.Sqrt(p(0)*p(0) + p(1)*p(1) + p(2)*p(2)))
	case 0x0C: // Rotate (2D)
		a := angle(d.in[0])
		x, y := p(1), p(2)
		put(y*math.Sin(a)+x*math.Cos(a), y*math.Cos(a)-x*math.Sin(a))
	case 0x1C: // Polar (3D rotation): z, then y, then x
		az, ay, ax := angle(d.in[0]), angle(d.in[1]), angle(d.in[2])
		x, y, z := p(3), p(4), p(5)
		x, y = y*math.Sin(az)+x*math.Cos(az), y*math.Cos(az)-x*math.Sin(az)
		x, z = x*math.Cos(ay)-z*math.Sin(ay), x*math.Sin(ay)+z*math.Cos(ay)
		y, z = z*math.Sin(ax)+y*math.Cos(ax), z*math.Cos(ax)-y*math.Sin(ax)
		put(x, y, z)
	case 0x01, 0x11, 0x21: // Attitude
		m := p(0) / 32768
		az, ay, ax := angle(d.in[1]), angle(d.in[2]), angle(d.in[3])
		sz, cz := math.Sincos(az)
		sy, cy := math.Sincos(ay)
		sx, cx := math.Sincos(ax)
		k := &d.matrix[d.cmd>>4]
		k[0] = [3]float64{m * cz * cy, m * (sz*cx + cz*sy*sx), m * (sz*sx - cz*sy*cx)}
		k[1] = [3]float64{-m * sz * cy, m * (cz*cx - sz*sy*sx), m * (cz*sx + sz*sy*cx)}
		k[2] = [3]float64{m * sy, -m * cy * sx, m * cy * cx}
	case 0x0D, 0x1D, 0x2D: // Objective: global to object
		k := &d.matrix[d.cmd>>4]
		x, y, z := p(0), p(1), p(2)
		put(k[0][0]*x+k[0][1]*y+k[0][2]*z, k[1][0]*x+k[1][1]*y+k[1][2]*z, k[2][0]*x+k[2][1]*y+k[2][2]*z)
	case 0x03, 0x13, 0x23: // Subjective: object to global
		k := &d.matrix[d.cmd>>4]
		f, l, u := p(0), p(1), p(2)
		put(k[0][0]*f+k[1][0]*l+k[2][0]*u, k[0][1]*f+k[1][1]*l+k[2][1]*u, k[0][2]*f+k[1][2]*l+k[2][2]*u)
	case 0x0B, 0x1B, 0x2B: // Scalar: the inner product with the first row
		k := &d.matrix[d.cmd>>4]
		put(k[0][0]*p(0) + k[0][1]*p(1) + k[0][2]*p(2))
	case 0x14: // Gyrate
		az, ax, ay := angle(d.in[0]), angle(d.in[1]), angle(d.in[2])
		u, f, l := p(3)/32768*math.Pi, p(4)/32768*math.Pi, p(5)/32768*math.Pi
		cs := math.Cos(ax)
		if math.Abs(cs) < 1e-6 {
			cs = 1e-6
		}
		rz := az + (u*math.Cos(ay)-f*math.Sin(ay))/cs
		rx := ax + (u*math.Sin(ay) + f*math.Cos(ay))
		ry := ay - (u*math.Cos(ay)-f*math.Sin(ay))/cs*math.Sin(ax) + l
		put(rz*32768/math.Pi, rx*32768/math.Pi, ry*32768/math.Pi)
	case 0x02:
		d.parameter()
	case 0x0A:
		d.vs = d.in[0]
		d.raster()
	case 0x06:
		d.project()
	case 0x0E:
		d.target()
	case 0x0F: // memory test: passed
		put(0)
	case 0x1F: // data ROM dump: Hopper has no ROM to give
		d.out = append(d.out, make([]uint16, 1024)...)
	case 0x2F: // ROM version
		d.out = append(d.out, 0x0100)
	}
}

// maxZenith is the largest zenith angle Parameter uses (about 79°).
const maxZenith = 0x38C0

// parameter sets up the projection: the point the viewer looks at (F),
// the viewer's distance from it (Lfe) and from the screen (Les), and the
// view's azimuth (Aas, round the vertical) and zenith angle (Azs, from
// straight down). Results: Vof (the screen line where the ground's
// raster starts), Vva (the horizon's line) and the ground point at the
// screen's centre (Cx, Cy).
func (d *dsp1) parameter() {
	fx, fy, fz := float64(d.in[0]), float64(d.in[1]), float64(d.in[2])
	lfe, les := float64(d.in[3]), float64(d.in[4])
	// The chip will not look up past a little below the horizon: a larger
	// zenith angle is held at its limit (Pilotwings asks for 112.5°, a
	// chase view above the plane, and gets the ground below it).
	z := d.in[6]
	if z > maxZenith {
		z = maxZenith
	}
	aas, azs := angle(d.in[5]), angle(z)
	sa, ca := math.Sincos(aas)
	sz, cz := math.Sincos(azs)
	// looking along fwd: azimuth 0 faces -y (up the map), zenith 0 is
	// straight down
	d.fwd = [3]float64{sz * sa, -sz * ca, -cz}
	d.right = [3]float64{ca, sa, 0}
	// down the screen: right x fwd
	r, f := d.right, d.fwd
	d.down = [3]float64{r[1]*f[2] - r[2]*f[1], r[2]*f[0] - r[0]*f[2], r[0]*f[1] - r[1]*f[0]}
	d.eye = [3]float64{fx - f[0]*lfe, fy - f[1]*lfe, fz - f[2]*lfe}
	d.les = les
	// the ground point at the screen's centre
	gx, gy, ok := d.ground(0, 0)
	if !ok {
		gx, gy = fx, fy
	}
	d.cx, d.cy = gx, gy
	// the horizon: the line where a ray runs parallel to the ground
	vva := -32768.0
	if dz := d.down[2]; math.Abs(dz) > 1e-9 {
		vva = -f[2] * les / dz
	}
	put := func(v ...float64) {
		for _, x := range v {
			d.out = append(d.out, s16(x))
		}
	}
	put(0, vva, gx, gy)
}

// ground is the ground (z = 0) point seen at screen offset (sx, sy) from
// the centre.
func (d *dsp1) ground(sx, sy float64) (float64, float64, bool) {
	var dir [3]float64
	for i := range dir {
		dir[i] = d.fwd[i]*d.les + d.right[i]*sx + d.down[i]*sy
	}
	if dir[2] >= -1e-9 {
		return 0, 0, false
	}
	t := -d.eye[2] / dir[2]
	return d.eye[0] + t*dir[0], d.eye[1] + t*dir[1], true
}

// raster gives the Mode 7 matrix for screen line Vs (from the centre):
// A and C step across the line, B and D (times Vs) take the centre's
// ground point (Cx, Cy) to the line's.
func (d *dsp1) raster() {
	vs := float64(d.vs)
	x0, y0, ok := d.ground(0, vs)
	x1, y1, _ := d.ground(1, vs)
	var a, b, c, dd float64
	if ok {
		a, c = x1-x0, y1-y0
		if vs != 0 {
			b, dd = (x0-d.cx)/vs, (y0-d.cy)/vs
		}
	}
	d.out = append(d.out[:0], s16(a*256), s16(b*256), s16(c*256), s16(dd*256))
	d.outAt, d.lowOut = 0, false
}

// project puts a point (X, Y, Z) on the screen: H and V from the centre
// and M, its scale (256: the size at the screen's distance).
func (d *dsp1) project() {
	p := [3]float64{float64(d.in[0]) - d.eye[0], float64(d.in[1]) - d.eye[1], float64(d.in[2]) - d.eye[2]}
	dot := func(a [3]float64) float64 { return a[0]*p[0] + a[1]*p[1] + a[2]*p[2] }
	depth := dot(d.fwd)
	if depth < 1 {
		depth = 1
	}
	k := d.les / depth
	put := func(v ...float64) {
		for _, x := range v {
			d.out = append(d.out, s16(x))
		}
	}
	put(dot(d.right)*k, dot(d.down)*k, k*256)
}

// target is the ground point seen at screen offset (H, V).
func (d *dsp1) target() {
	x, y, ok := d.ground(float64(d.in[0]), float64(d.in[1]))
	if !ok {
		x, y = 0, 0
	}
	d.out = append(d.out, s16(x), s16(y))
}
