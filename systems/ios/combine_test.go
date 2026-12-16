package ios

import (
	"math/rand"
	"testing"
)

func (u *drawUnit) combineRef(prev, prim, tc [4]float32) [4]float32 {
	e := &u.env
	src := func(which uint32) [4]float32 {
		switch which {
		case 0x8576:
			return e.color
		case 0x8577:
			return prim
		case 0x8578:
			return prev
		}
		return tc
	}
	op := func(v [4]float32, o uint32, alpha bool) [3]float32 {
		switch o {
		case 0x0301:
			return [3]float32{1 - v[0], 1 - v[1], 1 - v[2]}
		case 0x0302:
			return [3]float32{v[3], v[3], v[3]}
		case 0x0303:
			return [3]float32{1 - v[3], 1 - v[3], 1 - v[3]}
		}
		if alpha {
			return [3]float32{v[3], v[3], v[3]}
		}
		return [3]float32{v[0], v[1], v[2]}
	}
	fn := func(f uint32, a, b, c [3]float32, n int) [3]float32 {
		var r [3]float32
		for k := 0; k < n; k++ {
			switch f {
			case 0x1E01:
				r[k] = a[k]
			case 0x0104:
				r[k] = a[k] + b[k]
			case 0x8574: // ADD_SIGNED
				r[k] = a[k] + b[k] - 0.5
			case 0x8575: // INTERPOLATE
				r[k] = a[k]*c[k] + b[k]*(1-c[k])
			case 0x84E7: // SUBTRACT
				r[k] = a[k] - b[k]
			case 0x86AE, 0x86AF: // DOT3
				d := 4 * ((a[0]-0.5)*(b[0]-0.5) + (a[1]-0.5)*(b[1]-0.5) + (a[2]-0.5)*(b[2]-0.5))
				r[k] = d
			default: // MODULATE
				r[k] = a[k] * b[k]
			}
		}
		return r
	}
	var rgbArgs, aArgs [3][3]float32
	for i := 0; i < 3; i++ {
		rgbArgs[i] = op(src(e.srcRGB[i]), e.opRGB[i], false)
		aArgs[i] = op(src(e.srcA[i]), e.opA[i], true)
	}
	rgb := fn(e.combRGB, rgbArgs[0], rgbArgs[1], rgbArgs[2], 3)
	al := fn(e.combA, aArgs[0], aArgs[1], aArgs[2], 1)
	sr, sa := e.scaleRGB, e.scaleA
	if sr == 0 {
		sr = 1
	}
	if sa == 0 {
		sa = 1
	}
	return [4]float32{rgb[0] * sr, rgb[1] * sr, rgb[2] * sr, al[0] * sa}
}

// combine gives what the closure-based version it replaced gave.
func TestCombineSame(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	srcs := []uint32{0x8576, 0x8577, 0x8578, 0x1702}
	ops := []uint32{0x0300, 0x0301, 0x0302, 0x0303}
	fns := []uint32{0x1E01, 0x0104, 0x8574, 0x8575, 0x84E7, 0x86AE, 0x2100, 0x1E01, 0x2100}
	col := func() [4]float32 { return [4]float32{r.Float32(), r.Float32(), r.Float32(), r.Float32()} }
	fast := 0
	defer func() {
		if fast == 0 {
			t.Error("the short way was never taken")
		}
	}()
	for i := 0; i < 200000; i++ {
		u := &drawUnit{}
		e := &u.env
		e.color = col()
		e.combRGB, e.combA = fns[r.Intn(len(fns))], fns[r.Intn(len(fns))]
		for k := 0; k < 3; k++ {
			e.srcRGB[k], e.srcA[k] = srcs[r.Intn(4)], srcs[r.Intn(4)]
			e.opRGB[k], e.opA[k] = ops[r.Intn(4)], ops[r.Intn(4)]
		}
		e.scaleRGB, e.scaleA = float32(r.Intn(3)), float32(r.Intn(3))
		if r.Intn(2) == 0 { // often the plain operands the short way takes
			for k := 0; k < 3; k++ {
				e.opRGB[k], e.opA[k] = [2]uint32{0x300, 0x302}[r.Intn(2)], [2]uint32{0x300, 0x302}[r.Intn(2)]
			}
		}
		prev, prim, tc := col(), col(), col()
		e.mode = 0x8570
		if a, b := u.combine(prev, prim, tc), u.combineRef(prev, prim, tc); a != b {
			t.Fatalf("%+v: %v, was %v", *e, a, b)
		}
		if u.fast = combinePlan(e); u.fast.on {
			fast++
			if a, b := u.combineFast(&prev, &prim, &tc), u.combineRef(prev, prim, tc); a != b {
				t.Fatalf("fast %+v: %v, want %v", *e, a, b)
			}
		}
	}
}
