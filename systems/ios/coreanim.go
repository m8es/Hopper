package ios

import (
	"encoding/binary"
	"math"
	"strings"
)

// Core Animation timing: animations added to layers run on the emulated
// clock and are drawn through presentation copies of the layers, so
// keyframe animations, fades, moves, spins and flipbooks play as they
// would on a device. Delegates hear animationDidStart: and
// animationDidStop:finished:.

type caAnimState struct {
	props        map[string]uint32 // object-valued properties
	duration     float64
	repeatCount  float64
	repeatDur    float64
	autoreverses bool
	removed      bool // removedOnCompletion
	beginTime    float64
	speed        float64
	timeOffset   float64
	cumulative   bool
	additive     bool
}

type runningAnim struct {
	obj     uint32
	key     string
	start   float64
	started bool
	done    bool
}

func init() { extraRegistrations = append(extraRegistrations, registerCoreAnim) }

func registerCoreAnim(m *Machine) {
	o := m.objc
	auto := o.autorelease
	anim := o.defineHost("CAAnimation", "NSObject", 4)
	o.defineHost("CAPropertyAnimation", "CAAnimation", 4)
	basic := o.defineHost("CABasicAnimation", "CAPropertyAnimation", 4)
	key := o.defineHost("CAKeyframeAnimation", "CAPropertyAnimation", 4)
	o.defineHost("CASpringAnimation", "CABasicAnimation", 4)
	o.defineHost("CATransition", "CAAnimation", 4)
	o.defineHost("CAAnimationGroup", "CAAnimation", 4)
	tf := o.defineHost("CAMediaTimingFunction", "NSObject", 4)
	tf.class["functionWithName:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(tf.cls)
		o.state[p] = timingCurve(o.str(m.Arg(2)))
		m.Ret(auto(p))
	}
	tf.class["functionWithControlPoints::::"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(tf.cls)
		o.state[p] = [4]float64{float64(m.ArgF(2)), float64(m.ArgF(3)), float64(m.ArgF(4)), float64(m.ArgF(5))}
		m.Ret(auto(p))
	}
	tf.inst["initWithControlPoints::::"] = func(m *Machine, self, sel uint32) {
		o.state[self] = [4]float64{float64(m.ArgF(2)), float64(m.ArgF(3)), float64(m.ArgF(4)), float64(m.ArgF(5))}
		m.Ret(self)
	}
	ct := o.defineHost("CATransaction", "NSObject", 4)
	for _, s := range []string{"begin", "commit", "setDisableActions:", "setAnimationDuration:", "setValue:forKey:",
		"flush", "setAnimationTimingFunction:", "lock", "unlock"} {
		ct.class[s] = func(m *Machine, self, sel uint32) {}
	}
	ct.class["setCompletionBlock:"] = func(m *Machine, self, sel uint32) {
		if b := m.Arg(2); b != 0 {
			m.laterBlocks = append(m.laterBlocks, o.copyBlock(b))
		}
	}
	ct.class["disableActions"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	ct.class["animationDuration"] = func(m *Machine, self, sel uint32) { m.RetD(0.25) }
	st := func(self uint32) *caAnimState {
		if a, ok := o.state[self].(*caAnimState); ok {
			return a
		}
		a := &caAnimState{props: map[string]uint32{}, duration: 0, removed: true, speed: 1}
		o.state[self] = a
		return a
	}
	anim.class["animation"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(self)
		st(p)
		m.Ret(auto(p))
	}
	anim.inst["init"] = func(m *Machine, self, sel uint32) { st(self); m.Ret(self) }
	withKey := func(m *Machine, self, sel uint32) {
		p := o.alloc(self)
		a := st(p)
		v, _ := o.msgSend(m.Arg(2), "copy")
		a.props["keyPath"] = v
		m.Ret(auto(p))
	}
	basic.class["animationWithKeyPath:"] = withKey
	key.class["animationWithKeyPath:"] = withKey
	o.hosts["CAPropertyAnimation"].class["animationWithKeyPath:"] = withKey
	for _, k := range []string{"Delegate", "FromValue", "ToValue", "ByValue", "Values", "KeyPath", "Type", "Subtype", "TimingFunction",
		"FillMode", "Animations", "KeyTimes", "Path", "CalculationMode", "TimingFunctions", "ValueFunction"} {
		k := k
		name := string(k[0]|0x20) + k[1:]
		anim.inst["set"+k+":"] = func(m *Machine, self, sel uint32) {
			a := st(self)
			v := m.Arg(2)
			if name == "keyPath" || name == "fillMode" || name == "type" || name == "subtype" || name == "calculationMode" {
				v, _ = o.msgSend(v, "copy")
			} else {
				o.retain(v)
			}
			o.release(a.props[name])
			a.props[name] = v
		}
		anim.inst[name] = func(m *Machine, self, sel uint32) { m.Ret(st(self).props[name]) }
	}
	dbl := func(f func(a *caAnimState) *float64) (Method, Method) {
		return func(m *Machine, self, sel uint32) { *f(st(self)) = m.ArgD(2) },
			func(m *Machine, self, sel uint32) { m.RetD(*f(st(self))) }
	}
	flt := func(f func(a *caAnimState) *float64) (Method, Method) {
		return func(m *Machine, self, sel uint32) { *f(st(self)) = float64(m.ArgF(2)) },
			func(m *Machine, self, sel uint32) { m.RetF(float32(*f(st(self)))) }
	}
	boolean := func(f func(a *caAnimState) *bool) (Method, Method) {
		return func(m *Machine, self, sel uint32) { *f(st(self)) = m.Arg(2)&255 != 0 },
			func(m *Machine, self, sel uint32) { m.Ret(b2w(*f(st(self)))) }
	}
	anim.inst["setDuration:"], anim.inst["duration"] = dbl(func(a *caAnimState) *float64 { return &a.duration })
	anim.inst["setBeginTime:"], anim.inst["beginTime"] = dbl(func(a *caAnimState) *float64 { return &a.beginTime })
	anim.inst["setTimeOffset:"], anim.inst["timeOffset"] = dbl(func(a *caAnimState) *float64 { return &a.timeOffset })
	anim.inst["setRepeatDuration:"], anim.inst["repeatDuration"] = dbl(func(a *caAnimState) *float64 { return &a.repeatDur })
	anim.inst["setRepeatCount:"], anim.inst["repeatCount"] = flt(func(a *caAnimState) *float64 { return &a.repeatCount })
	anim.inst["setSpeed:"], anim.inst["speed"] = flt(func(a *caAnimState) *float64 { return &a.speed })
	anim.inst["setAutoreverses:"], anim.inst["autoreverses"] = boolean(func(a *caAnimState) *bool { return &a.autoreverses })
	anim.inst["setRemovedOnCompletion:"], anim.inst["isRemovedOnCompletion"] = boolean(func(a *caAnimState) *bool { return &a.removed })
	anim.inst["setCumulative:"], anim.inst["isCumulative"] = boolean(func(a *caAnimState) *bool { return &a.cumulative })
	anim.inst["setAdditive:"], anim.inst["isAdditive"] = boolean(func(a *caAnimState) *bool { return &a.additive })
	for _, s := range []string{"setRotationMode:", "setMass:", "setStiffness:", "setDamping:", "setInitialVelocity:",
		"setTensionValues:", "setContinuityValues:", "setBiasValues:", "setStartProgress:", "setEndProgress:", "setFilter:"} {
		anim.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	anim.inst["copyWithZone:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(o.isa(self))
		src := st(self)
		a := *src
		a.props = map[string]uint32{}
		for k, v := range src.props {
			a.props[k] = o.retain(v)
		}
		o.state[p] = &a
		m.Ret(p)
	}
	anim.inst["copy"] = anim.inst["copyWithZone:"]
	anim.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if a, ok := o.state[self].(*caAnimState); ok {
			for _, v := range a.props {
				o.release(v)
			}
		}
		delete(o.state, self)
		m.free(self)
	}

	// layers hold their running animations
	cal := o.hosts["CALayer"]
	cal.inst["addAnimation:forKey:"] = func(m *Machine, self, sel uint32) {
		if m.Arg(2) == 0 {
			return
		}
		c, _ := o.msgSend(m.Arg(2), "copy")
		k := ""
		if m.Arg(3) != 0 {
			k = o.str(m.Arg(3))
		}
		a := st(c)
		start := m.clock()
		if a.beginTime > 0 {
			start = a.beginTime
		}
		if m.caAnims == nil {
			m.caAnims = map[uint32][]*runningAnim{}
		}
		list := m.caAnims[self]
		if k != "" {
			for i, r := range list {
				if r.key == k {
					m.stopAnim(self, r, false)
					list = append(list[:i], list[i+1:]...)
					break
				}
			}
		}
		o.retain(self)
		m.caAnims[self] = append(list, &runningAnim{obj: c, key: k, start: start})
	}
	cal.inst["removeAnimationForKey:"] = func(m *Machine, self, sel uint32) {
		k := o.str(m.Arg(2))
		list := m.caAnims[self]
		for i, r := range list {
			if r.key == k {
				m.stopAnim(self, r, false)
				m.caAnims[self] = append(list[:i], list[i+1:]...)
				break
			}
		}
	}
	cal.inst["removeAllAnimations"] = func(m *Machine, self, sel uint32) {
		for _, r := range m.caAnims[self] {
			m.stopAnim(self, r, false)
		}
		delete(m.caAnims, self)
	}
	cal.inst["animationForKey:"] = func(m *Machine, self, sel uint32) {
		k := o.str(m.Arg(2))
		for _, r := range m.caAnims[self] {
			if r.key == k {
				m.Ret(r.obj)
				return
			}
		}
		m.Ret(0)
	}
	cal.inst["animationKeys"] = func(m *Machine, self, sel uint32) {
		var ks []uint32
		for _, r := range m.caAnims[self] {
			if r.key != "" {
				ks = append(ks, auto(o.newString(r.key)))
			}
		}
		if len(ks) == 0 {
			m.Ret(0)
			return
		}
		m.Ret(auto(o.newArray(ks, false)))
	}
}

// stopAnim tells the delegate an animation ended and drops it.
func (m *Machine) stopAnim(layerObj uint32, r *runningAnim, finished bool) {
	o := m.objc
	if r.done {
		return
	}
	r.done = true
	a, _ := o.state[r.obj].(*caAnimState)
	if a != nil {
		if d := a.props["delegate"]; d != 0 {
			if !r.started && o.respondsTo(o.isa(d), "animationDidStart:") {
				o.msgSend(d, "animationDidStart:", r.obj)
			}
			if o.respondsTo(o.isa(d), "animationDidStop:finished:") {
				o.msgSend(d, "animationDidStop:finished:", r.obj, b2w(finished))
			}
		}
	}
	o.release(r.obj)
	o.release(layerObj)
}

// activeDuration is how long an animation runs in total (Inf if forever).
func (a *caAnimState) activeDuration() float64 {
	d := a.duration
	if d <= 0 {
		d = 0.25
	}
	if a.autoreverses {
		d *= 2
	}
	switch {
	case a.repeatDur > 0:
		return a.repeatDur
	case math.IsInf(a.repeatCount, 1) || a.repeatCount > 1e9:
		return math.Inf(1)
	case a.repeatCount > 0:
		return d * a.repeatCount
	}
	return d
}

// tickAnimations starts and finishes animations; run once a frame.
func (m *Machine) tickAnimations() {
	o := m.objc
	now := m.clock()
	for layerObj, list := range m.caAnims {
		keep := list[:0]
		var ended []*runningAnim
		for _, r := range list {
			a, ok := o.state[r.obj].(*caAnimState)
			if !ok {
				continue
			}
			if !r.started && now >= r.start {
				r.started = true
				if d := a.props["delegate"]; d != 0 && o.respondsTo(o.isa(d), "animationDidStart:") {
					o.msgSend(d, "animationDidStart:", r.obj)
				}
			}
			speed := a.speed
			if speed <= 0 {
				speed = 1
			}
			if r.started && (now-r.start)*speed >= a.activeDuration() {
				if a.removed {
					ended = append(ended, r)
					continue
				}
				// held: tell the delegate once, keep drawing it
				if !r.done {
					if d := a.props["delegate"]; d != 0 && o.respondsTo(o.isa(d), "animationDidStop:finished:") {
						r.done = true
						o.msgSend(d, "animationDidStop:finished:", r.obj, 1)
					}
					r.done = true
				}
			}
			keep = append(keep, r)
		}
		if len(keep) == 0 {
			delete(m.caAnims, layerObj)
		} else {
			m.caAnims[layerObj] = keep
		}
		for _, r := range ended {
			r2 := *r
			r2.started = true
			m.stopAnim(layerObj, &r2, true)
		}
	}
}

// timingCurve gives the cubic Bézier control points of a named timing
// function.
func timingCurve(name string) [4]float64 {
	switch name {
	case "linear":
		return [4]float64{0, 0, 1, 1}
	case "easeIn":
		return [4]float64{0.42, 0, 1, 1}
	case "easeOut":
		return [4]float64{0, 0, 0.58, 1}
	case "easeInEaseOut":
		return [4]float64{0.42, 0, 0.58, 1}
	}
	return [4]float64{0.25, 0.1, 0.25, 1}
}

// bezierY solves a timing curve: x in [0,1] -> eased progress.
func bezierY(c [4]float64, x float64) float64 {
	if c == [4]float64{0, 0, 1, 1} {
		return x
	}
	bez := func(t, p1, p2 float64) float64 {
		u := 1 - t
		return 3*u*u*t*p1 + 3*u*t*t*p2 + t*t*t
	}
	lo, hi := 0.0, 1.0
	t := x
	for i := 0; i < 30; i++ {
		v := bez(t, c[0], c[2])
		if math.Abs(v-x) < 1e-5 {
			break
		}
		if v < x {
			lo = t
		} else {
			hi = t
		}
		t = (lo + hi) / 2
	}
	return bez(t, c[1], c[3])
}

// animValue is an animated value: up to 16 floats, or an object for
// discrete properties (contents).
type animValue struct {
	f   []float64
	obj uint32
}

func (m *Machine) valueOf(obj uint32) animValue {
	o := m.objc
	if obj == 0 {
		return animValue{}
	}
	switch s := o.state[obj].(type) {
	case *nsNumber:
		return animValue{f: []float64{s.float()}}
	case *nsValue:
		var fs []float64
		for i := 0; i+4 <= len(s.b); i += 4 {
			fs = append(fs, float64(math.Float32frombits(binary.LittleEndian.Uint32(s.b[i:]))))
		}
		return animValue{f: fs}
	case *uiColor:
		return animValue{f: []float64{float64(s.rgba[0]), float64(s.rgba[1]), float64(s.rgba[2]), float64(s.rgba[3])}}
	}
	if c, ok := colorOf(o, obj); ok {
		return animValue{f: []float64{float64(c[0]), float64(c[1]), float64(c[2]), float64(c[3])}, obj: obj}
	}
	return animValue{obj: obj}
}

func lerpValue(a, b animValue, t float64) animValue {
	if len(a.f) == 0 || len(b.f) == 0 || len(a.f) != len(b.f) {
		if t < 0.5 && (a.obj != 0 || len(a.f) > 0) {
			return a
		}
		return b
	}
	r := animValue{f: make([]float64, len(a.f))}
	for i := range a.f {
		r.f[i] = a.f[i] + (b.f[i]-a.f[i])*t
	}
	return r
}

// presentLayer gives the layer as its running animations show it now, or
// nil when nothing animates it.
func (m *Machine) presentLayer(l *layer) *layer {
	list := m.caAnims[l.self]
	if len(list) == 0 {
		return nil
	}
	o := m.objc
	now := m.clock()
	cp := *l
	changed := false
	for _, r := range list {
		a, ok := o.state[r.obj].(*caAnimState)
		if !ok {
			continue
		}
		if m.applyAnim(&cp, a, now-r.start, 0) {
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return &cp
}

// applyAnim applies one animation at local time t; it reports whether it
// had an effect.
func (m *Machine) applyAnim(l *layer, a *caAnimState, t float64, depth int) bool {
	o := m.objc
	speed := a.speed
	if speed <= 0 {
		speed = 1
	}
	t = t*speed + a.timeOffset
	fill := o.str(a.props["fillMode"])
	total := a.activeDuration()
	if t < 0 {
		if fill != "backwards" && fill != "both" {
			return false
		}
		t = 0
	}
	if t >= total {
		if a.removed && fill != "forwards" && fill != "both" {
			return false
		}
		if !a.removed && fill != "forwards" && fill != "both" {
			return false
		}
		t = total
	}
	d := a.duration
	if d <= 0 {
		d = 0.25
	}
	cycle := d
	if a.autoreverses {
		cycle *= 2
	}
	local := t
	if !math.IsInf(total, 1) && t >= total {
		local = math.Mod(total, cycle)
		if local == 0 && total > 0 {
			local = cycle
		}
	} else {
		local = math.Mod(t, cycle)
	}
	frac := local / d
	if a.autoreverses && local > d {
		frac = (cycle - local) / d
	}
	frac = math.Max(0, math.Min(1, frac))
	// groups: run the children on the group's clock
	if kids := a.props["animations"]; kids != 0 && depth < 4 {
		any := false
		for _, k := range o.array(kids).items {
			if ks, ok := o.state[k].(*caAnimState); ok {
				if m.applyAnim(l, ks, local-ks.beginTime, depth+1) {
					any = true
				}
			}
		}
		return any
	}
	path := o.str(a.props["keyPath"])
	if path == "" {
		return false
	}
	var v animValue
	if vals := a.props["values"]; vals != 0 {
		items := o.array(vals).items
		if len(items) == 0 {
			return false
		}
		times := make([]float64, len(items))
		if kt := a.props["keyTimes"]; kt != 0 && len(o.array(kt).items) == len(items) {
			for i, x := range o.array(kt).items {
				times[i] = o.number(x).float()
			}
		} else if len(items) > 1 {
			for i := range times {
				times[i] = float64(i) / float64(len(items)-1)
			}
		}
		discrete := o.str(a.props["calculationMode"]) == "discrete"
		seg := 0
		for seg+1 < len(times) && frac >= times[seg+1] {
			seg++
		}
		if seg >= len(items)-1 || discrete {
			v = m.valueOf(items[min(seg, len(items)-1)])
		} else {
			span := times[seg+1] - times[seg]
			f := 0.0
			if span > 0 {
				f = (frac - times[seg]) / span
			}
			if tfs := a.props["timingFunctions"]; tfs != 0 {
				if fs := o.array(tfs).items; seg < len(fs) {
					if c, ok := o.state[fs[seg]].([4]float64); ok {
						f = bezierY(c, f)
					}
				}
			}
			v = lerpValue(m.valueOf(items[seg]), m.valueOf(items[seg+1]), f)
		}
	} else {
		if tfn := a.props["timingFunction"]; tfn != 0 {
			if c, ok := o.state[tfn].([4]float64); ok {
				frac = bezierY(c, frac)
			}
		}
		cur := currentValue(l, path)
		from, to := cur, cur
		if f := a.props["fromValue"]; f != 0 {
			from = m.valueOf(f)
		}
		if tv := a.props["toValue"]; tv != 0 {
			to = m.valueOf(tv)
		} else if b := a.props["byValue"]; b != 0 {
			bv := m.valueOf(b)
			to = from
			if len(bv.f) == len(from.f) {
				to = animValue{f: make([]float64, len(from.f))}
				for i := range from.f {
					to.f[i] = from.f[i] + bv.f[i]
				}
			}
		}
		v = lerpValue(from, to, frac)
	}
	if a.additive && len(v.f) > 0 {
		cur := currentValue(l, path)
		if len(cur.f) == len(v.f) {
			for i := range v.f {
				v.f[i] += cur.f[i]
			}
		}
	}
	return setValue(o, l, path, v)
}

// currentValue reads a layer property as an animValue.
func currentValue(l *layer, path string) animValue {
	f := func(xs ...float32) animValue {
		r := animValue{f: make([]float64, len(xs))}
		for i, x := range xs {
			r.f[i] = float64(x)
		}
		return r
	}
	at := l.affine()
	switch path {
	case "position":
		return f(l.position.X, l.position.Y)
	case "position.x":
		return f(l.position.X)
	case "position.y":
		return f(l.position.Y)
	case "opacity":
		return f(l.opacity)
	case "bounds":
		return f(l.bounds.X, l.bounds.Y, l.bounds.W, l.bounds.H)
	case "bounds.size":
		return f(l.bounds.W, l.bounds.H)
	case "bounds.size.width":
		return f(l.bounds.W)
	case "bounds.size.height":
		return f(l.bounds.H)
	case "bounds.origin":
		return f(l.bounds.X, l.bounds.Y)
	case "anchorPoint":
		return f(l.anchor.X, l.anchor.Y)
	case "zPosition":
		return f(l.zPos)
	case "cornerRadius":
		return f(l.cornerRad)
	case "transform":
		return f(l.transform[:]...)
	case "transform.scale", "transform.scale.x":
		return f(float32(math.Hypot(float64(at.A), float64(at.B))))
	case "transform.scale.y":
		return f(float32(math.Hypot(float64(at.C), float64(at.D))))
	case "transform.rotation", "transform.rotation.z":
		return f(float32(math.Atan2(float64(at.B), float64(at.A))))
	case "transform.translation.x":
		return f(at.TX)
	case "transform.translation.y":
		return f(at.TY)
	case "backgroundColor":
		return f(l.bg[0], l.bg[1], l.bg[2], l.bg[3])
	case "contents":
		return animValue{obj: l.contents}
	}
	return animValue{}
}

// setValue writes an animated value into a (presentation) layer.
func setValue(o *objcRuntime, l *layer, path string, v animValue) bool {
	g := func(i int) float32 {
		if i < len(v.f) {
			return float32(v.f[i])
		}
		return 0
	}
	n := len(v.f)
	scaleRot := func(sx, sy, rot float32, keepScale, keepRot bool) {
		at := l.affine()
		cs := float32(math.Hypot(float64(at.A), float64(at.B)))
		cy := float32(math.Hypot(float64(at.C), float64(at.D)))
		cr := float32(math.Atan2(float64(at.B), float64(at.A)))
		if keepScale {
			sx, sy = cs, cy
		}
		if keepRot {
			rot = cr
		}
		c, s := float32(math.Cos(float64(rot))), float32(math.Sin(float64(rot)))
		l.setAffine(Affine{A: c * sx, B: s * sx, C: -s * sy, D: c * sy, TX: at.TX, TY: at.TY})
	}
	switch path {
	case "position":
		if n < 2 {
			return false
		}
		l.position = Point{g(0), g(1)}
	case "position.x":
		l.position.X = g(0)
	case "position.y":
		l.position.Y = g(0)
	case "opacity":
		if n < 1 {
			return false
		}
		l.opacity = g(0)
	case "hidden":
		l.hidden = g(0) != 0
	case "bounds":
		if n < 4 {
			return false
		}
		l.bounds = Rect{g(0), g(1), g(2), g(3)}
	case "bounds.size":
		l.bounds.W, l.bounds.H = g(0), g(1)
	case "bounds.size.width":
		l.bounds.W = g(0)
	case "bounds.size.height":
		l.bounds.H = g(0)
	case "bounds.origin":
		l.bounds.X, l.bounds.Y = g(0), g(1)
	case "anchorPoint":
		l.anchor = Point{g(0), g(1)}
	case "zPosition":
		l.zPos = g(0)
	case "cornerRadius":
		l.cornerRad = g(0)
	case "transform":
		if n < 16 {
			return false
		}
		for i := 0; i < 16; i++ {
			l.transform[i] = g(i)
		}
	case "transform.scale":
		scaleRot(g(0), g(0), 0, false, true)
	case "transform.scale.x":
		at := l.affine()
		scaleRot(g(0), float32(math.Hypot(float64(at.C), float64(at.D))), 0, false, true)
	case "transform.scale.y":
		at := l.affine()
		scaleRot(float32(math.Hypot(float64(at.A), float64(at.B))), g(0), 0, false, true)
	case "transform.rotation", "transform.rotation.z":
		scaleRot(0, 0, g(0), true, false)
	case "transform.translation.x":
		at := l.affine()
		at.TX = g(0)
		l.setAffine(at)
	case "transform.translation.y":
		at := l.affine()
		at.TY = g(0)
		l.setAffine(at)
	case "transform.translation":
		at := l.affine()
		at.TX, at.TY = g(0), g(1)
		l.setAffine(at)
	case "backgroundColor":
		if n < 4 {
			return false
		}
		l.bg, l.hasBG = [4]float32{g(0), g(1), g(2), g(3)}, true
	case "contents":
		if v.obj == 0 {
			return false
		}
		l.contents = o.cgImageOf(v.obj)
	default:
		if strings.HasPrefix(path, "sublayerTransform") || strings.HasPrefix(path, "shadow") {
			return false
		}
		return false
	}
	return true
}
