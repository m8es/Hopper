package ios

import (
	"encoding/binary"
	"errors"
	"math"
	"path"
	"strings"
)

// Interface Builder files: compiled .nib files in the NIBArchive format,
// decoded through -initWithCoder: the way UIKit does it, then outlets,
// actions and key-value pairs connected and -awakeFromNib sent.

type nibValue struct {
	key  string
	kind byte // 0-3 ints, 4/5 false/true, 6 float, 7 double, 8 data, 9 nil, 10 object
	i    int64
	f    float64
	data []byte
	ref  int
}

type nibObject struct {
	class string
	vals  []nibValue
}

type nibArchive struct{ objs []nibObject }

func parseNIB(b []byte) (*nibArchive, error) {
	if len(b) < 50 || string(b[:10]) != "NIBArchive" {
		return nil, errors.New("not a NIBArchive")
	}
	var h [10]uint32
	for i := range h {
		h[i] = binary.LittleEndian.Uint32(b[10+4*i:])
	}
	nObj, oObj, nKey, oKey, nVal, oVal, nCls, oCls := int(h[2]), int(h[3]), int(h[4]), int(h[5]), int(h[6]), int(h[7]), int(h[8]), int(h[9])
	bad := errors.New("damaged nib")
	vi := func(p *int) (int, error) {
		r, s := 0, 0
		for *p < len(b) && s < 35 {
			c := b[*p]
			*p++
			r |= int(c&0x7f) << s
			s += 7
			if c&0x80 != 0 {
				return r, nil
			}
		}
		return 0, bad
	}
	need := func(p, n int) bool { return p >= 0 && n >= 0 && p+n <= len(b) }
	type rawObj struct{ cls, val, n int }
	raw := make([]rawObj, 0, nObj)
	p := oObj
	for i := 0; i < nObj; i++ {
		c, e1 := vi(&p)
		v, e2 := vi(&p)
		n, e3 := vi(&p)
		if e1 != nil || e2 != nil || e3 != nil {
			return nil, bad
		}
		raw = append(raw, rawObj{c, v, n})
	}
	keys := make([]string, 0, nKey)
	p = oKey
	for i := 0; i < nKey; i++ {
		l, err := vi(&p)
		if err != nil || !need(p, l) {
			return nil, bad
		}
		keys = append(keys, string(b[p:p+l]))
		p += l
	}
	vals := make([]nibValue, 0, nVal)
	p = oVal
	for i := 0; i < nVal; i++ {
		k, err := vi(&p)
		if err != nil || k >= len(keys) || !need(p, 1) {
			return nil, bad
		}
		v := nibValue{key: keys[k], kind: b[p]}
		p++
		size := map[byte]int{0: 1, 1: 2, 2: 4, 3: 8, 6: 4, 7: 8, 10: 4}[v.kind]
		if !need(p, size) {
			return nil, bad
		}
		switch v.kind {
		case 0:
			v.i = int64(b[p]) // masks and small enums: unsigned
		case 1:
			v.i = int64(int16(binary.LittleEndian.Uint16(b[p:])))
		case 2:
			v.i = int64(int32(binary.LittleEndian.Uint32(b[p:])))
		case 3:
			v.i = int64(binary.LittleEndian.Uint64(b[p:]))
		case 5: // 4 is NO, 5 is YES
			v.i = 1
		case 6:
			v.f = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[p:])))
		case 7:
			v.f = math.Float64frombits(binary.LittleEndian.Uint64(b[p:]))
		case 8:
			l, err := vi(&p)
			if err != nil || !need(p, l) {
				return nil, bad
			}
			v.data = b[p : p+l]
			p += l
		case 10:
			v.ref = int(binary.LittleEndian.Uint32(b[p:]))
		}
		p += size
		vals = append(vals, v)
	}
	classes := make([]string, 0, nCls)
	p = oCls
	for i := 0; i < nCls; i++ {
		l, err := vi(&p)
		if err != nil {
			return nil, bad
		}
		x, err := vi(&p)
		if err != nil || !need(p, 4*x) {
			return nil, bad
		}
		p += 4 * x
		if !need(p, l) {
			return nil, bad
		}
		classes = append(classes, strings.TrimRight(string(b[p:p+l]), "\x00"))
		p += l
	}
	a := &nibArchive{objs: make([]nibObject, len(raw))}
	for i, r := range raw {
		if r.cls >= len(classes) || r.val+r.n > len(vals) {
			return nil, bad
		}
		a.objs[i] = nibObject{class: classes[r.cls], vals: vals[r.val : r.val+r.n]}
	}
	return a, nil
}

func (a *nibArchive) value(obj int, key string) (nibValue, bool) {
	if obj < 0 || obj >= len(a.objs) {
		return nibValue{}, false
	}
	for _, v := range a.objs[obj].vals {
		if v.key == key {
			return v, true
		}
	}
	return nibValue{}, false
}

// nibCoder is the state behind a UINibDecoder object.
type nibCoder struct {
	a     *nibArchive
	cur   int
	inst  map[int]uint32
	owner uint32
	ext   uint32 // external objects dictionary
}

func init() { extraRegistrations = append(extraRegistrations, registerNIB) }

func registerNIB(m *Machine) {
	o := m.objc
	auto := o.autorelease
	coderCls := o.defineHost("UINibDecoder", "NSCoder", 4)
	cs := func(self uint32) *nibCoder { c, _ := o.state[self].(*nibCoder); return c }
	var instantiate func(coder uint32, c *nibCoder, idx int) uint32
	// object reference -> instance
	objFor := func(coder uint32, c *nibCoder, key string) uint32 {
		v, ok := c.a.value(c.cur, key)
		if !ok || v.kind != 10 {
			return 0
		}
		return instantiate(coder, c, v.ref)
	}
	strAt := func(c *nibCoder, idx int) string {
		if v, ok := c.a.value(idx, "NS.bytes"); ok {
			return string(v.data)
		}
		return ""
	}
	refsOf := func(c *nibCoder, idx int) []int {
		var r []int
		if idx < 0 || idx >= len(c.a.objs) {
			return nil
		}
		for _, v := range c.a.objs[idx].vals {
			if v.key == "UINibEncoderEmptyKey" && v.kind == 10 {
				r = append(r, v.ref)
			}
		}
		return r
	}
	instantiate = func(coder uint32, c *nibCoder, idx int) uint32 {
		if idx < 0 || idx >= len(c.a.objs) {
			return 0
		}
		if p, ok := c.inst[idx]; ok {
			return p
		}
		ob := &c.a.objs[idx]
		num := func() uint32 {
			for _, v := range ob.vals {
				switch v.key {
				case "NS.intval":
					return o.newNumber(nsNumber{kind: 'i', i: v.i})
				case "NS.dblval":
					return o.newNumber(nsNumber{kind: 'f', f: v.f})
				case "NS.boolval":
					return o.newNumber(nsNumber{kind: 'b', i: v.i})
				}
			}
			return o.newNumber(nsNumber{kind: 'i'})
		}
		var p uint32
		switch ob.class {
		case "NSString", "NSMutableString", "NSLocalizableString":
			p = o.newString(strAt(c, idx))
		case "NSNumber":
			p = num()
		case "NSNull":
			p, _ = o.msgSend(o.hosts["NSNull"].cls, "null")
		case "NSArray", "NSMutableArray", "NSSet", "NSMutableSet", "NSOrderedSet":
			c.inst[idx] = 0 // guard against cycles while filling
			var items []uint32
			for _, r := range refsOf(c, idx) {
				items = append(items, instantiate(coder, c, r))
			}
			if strings.HasSuffix(ob.class, "Set") {
				p = o.newSet(items, strings.HasPrefix(ob.class, "NSMutable"))
			} else {
				p = o.newArray(items, strings.HasPrefix(ob.class, "NSMutable"))
			}
		case "NSDictionary", "NSMutableDictionary":
			c.inst[idx] = 0
			rs := refsOf(c, idx)
			var d *nsDict
			p, d = o.newDict(ob.class == "NSMutableDictionary")
			for i := 0; i+1 < len(rs); i += 2 {
				k, v := instantiate(coder, c, rs[i]), instantiate(coder, c, rs[i+1])
				if k != 0 && v != 0 {
					o.dictSet(d, k, v)
				}
			}
		case "UIProxyObject":
			id := ""
			if v, ok := c.a.value(idx, "UIProxiedObjectIdentifier"); ok && v.kind == 10 {
				id = strAt(c, v.ref)
			}
			switch id {
			case "IBFilesOwner":
				p = c.owner
			case "IBFirstResponder":
				p = 0
			default:
				if c.ext != 0 {
					k := o.newString(id)
					p = o.dictGet(c.ext, k)
					o.release(k)
				}
			}
			c.inst[idx] = p
			return p
		case "UIImageNibPlaceholder":
			if v, ok := c.a.value(idx, "UIResourceName"); ok && v.kind == 10 {
				name := o.newString(strAt(c, v.ref))
				p, _ = o.msgSend(o.hosts["UIImage"].cls, "imageNamed:", name)
				o.retain(p)
				o.release(name)
			}
		case "UIColor":
			col := func(k string) float32 {
				if v, ok := c.a.value(idx, k); ok {
					return float32(v.f)
				}
				return 0
			}
			a := float32(1)
			if _, ok := c.a.value(idx, "UIAlpha"); ok {
				a = col("UIAlpha")
			}
			if v, ok := c.a.value(idx, "UISystemColorName"); ok && v.kind == 10 {
				r, _ := o.msgSend(o.hosts["UIColor"].cls, strAt(c, v.ref))
				p = o.retain(r)
			} else if v, ok := c.a.value(idx, "UIPatternSelector"); ok && v.kind == 10 {
				p = o.newColor(0, 0, 0, 0)
			} else if _, ok := c.a.value(idx, "UIWhite"); ok {
				w := col("UIWhite")
				p = o.newColor(w, w, w, a)
			} else {
				p = o.newColor(col("UIRed"), col("UIGreen"), col("UIBlue"), a)
			}
		case "UIFont":
			size := 17.0
			if v, ok := c.a.value(idx, "UIFontPointSize"); ok {
				size = v.f
			}
			name := uint32(0)
			if v, ok := c.a.value(idx, "UIFontName"); ok && v.kind == 10 {
				name = o.newString(strAt(c, v.ref))
			} else {
				name = o.newString("Helvetica")
			}
			r, _ := o.msgSend(o.hosts["UIFont"].cls, "fontWithName:size:", name, f32w(float32(size)))
			p = o.retain(r)
		case "UIFontDescriptor", "UIButtonContent", "UIRuntimeOutletConnection", "UIRuntimeEventConnection",
			"UIRuntimeOutletCollectionConnection", "UINibKeyValuePair", "NSObject":
			// read directly by their users
			c.inst[idx] = 0
			return 0
		default:
			name := ob.class
			if ob.class == "UIClassSwapper" {
				if v, ok := c.a.value(idx, "UIClassName"); ok && v.kind == 10 {
					name = strAt(c, v.ref)
				}
				if o.classByName(name) == 0 {
					if v, ok := c.a.value(idx, "UIOriginalClassName"); ok && v.kind == 10 {
						m.logOnce("nib: class " + name + " not found; using " + strAt(c, v.ref))
						name = strAt(c, v.ref)
					}
				}
				if name == "UICustomObject" {
					name = "NSObject"
				}
			}
			cls := o.classByName(name)
			if cls == 0 {
				m.logOnce("nib: unknown class " + name)
				c.inst[idx] = 0
				return 0
			}
			obj := o.alloc(cls)
			c.inst[idx] = obj
			saved := c.cur
			c.cur = idx
			r, _ := o.msgSend(obj, "initWithCoder:", coder)
			c.cur = saved
			if r == 0 {
				r = obj
			}
			if a, _ := o.msgSend(r, "awakeAfterUsingCoder:", coder); a != 0 {
				r = a
			}
			p = r
		}
		c.inst[idx] = p
		return p
	}

	// the NSCoder interface over the current object's values
	coderCls.inst["allowsKeyedCoding"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	coderCls.inst["containsValueForKey:"] = func(m *Machine, self, sel uint32) {
		c := cs(self)
		_, ok := c.a.value(c.cur, o.str(m.Arg(2)))
		m.Ret(b2w(ok))
	}
	coderCls.inst["decodeObjectForKey:"] = func(m *Machine, self, sel uint32) {
		m.Ret(objFor(self, cs(self), o.str(m.Arg(2))))
	}
	coderCls.inst["decodeObjectOfClass:forKey:"] = func(m *Machine, self, sel uint32) {
		m.Ret(objFor(self, cs(self), o.str(m.Arg(3))))
	}
	coderCls.inst["decodeObjectOfClasses:forKey:"] = coderCls.inst["decodeObjectOfClass:forKey:"]
	num := func(self uint32, key string) (nibValue, bool) {
		c := cs(self)
		return c.a.value(c.cur, key)
	}
	ival := func(v nibValue) int64 {
		if v.kind == 6 || v.kind == 7 {
			return int64(v.f)
		}
		return v.i
	}
	fval := func(v nibValue) float64 {
		if v.kind == 6 || v.kind == 7 {
			return v.f
		}
		return float64(v.i)
	}
	coderCls.inst["decodeBoolForKey:"] = func(m *Machine, self, sel uint32) {
		v, _ := num(self, o.str(m.Arg(2)))
		m.Ret(b2w(ival(v) != 0))
	}
	coderCls.inst["decodeIntForKey:"] = func(m *Machine, self, sel uint32) {
		v, _ := num(self, o.str(m.Arg(2)))
		m.Ret(uint32(ival(v)))
	}
	coderCls.inst["decodeIntegerForKey:"] = coderCls.inst["decodeIntForKey:"]
	coderCls.inst["decodeInt32ForKey:"] = coderCls.inst["decodeIntForKey:"]
	coderCls.inst["decodeInt64ForKey:"] = func(m *Machine, self, sel uint32) {
		v, _ := num(self, o.str(m.Arg(2)))
		m.Ret64(uint64(ival(v)))
	}
	coderCls.inst["decodeFloatForKey:"] = func(m *Machine, self, sel uint32) {
		v, _ := num(self, o.str(m.Arg(2)))
		m.RetF(float32(fval(v)))
	}
	coderCls.inst["decodeDoubleForKey:"] = func(m *Machine, self, sel uint32) {
		v, _ := num(self, o.str(m.Arg(2)))
		m.RetD(fval(v))
	}
	floats := func(self uint32, key string) []float32 {
		v, ok := num(self, key)
		if !ok || v.kind != 8 || len(v.data) < 1 {
			return nil
		}
		d := v.data[1:]
		var out []float32
		if v.data[0] == 7 {
			for i := 0; i+8 <= len(d); i += 8 {
				out = append(out, float32(math.Float64frombits(binary.LittleEndian.Uint64(d[i:]))))
			}
		} else {
			for i := 0; i+4 <= len(d); i += 4 {
				out = append(out, math.Float32frombits(binary.LittleEndian.Uint32(d[i:])))
			}
		}
		return out
	}
	retN := func(m *Machine, fs []float32, n int) {
		for len(fs) < n {
			fs = append(fs, 0)
		}
		m.retFloats(fs[:n]...)
	}
	coderCls.inst["decodeCGRectForKey:"] = func(m *Machine, self, sel uint32) { retN(m, floats(self, o.str(m.Arg(2))), 4) }
	coderCls.inst["decodeCGPointForKey:"] = func(m *Machine, self, sel uint32) { retN(m, floats(self, o.str(m.Arg(2))), 2) }
	coderCls.inst["decodeCGSizeForKey:"] = coderCls.inst["decodeCGPointForKey:"]
	coderCls.inst["decodeUIEdgeInsetsForKey:"] = coderCls.inst["decodeCGRectForKey:"]
	coderCls.inst["decodeCGAffineTransformForKey:"] = func(m *Machine, self, sel uint32) {
		fs := floats(self, o.str(m.Arg(2)))
		if len(fs) < 6 {
			fs = []float32{1, 0, 0, 1, 0, 0}
		}
		retN(m, fs, 6)
	}
	coderCls.inst["decodeBytesForKey:returnedLength:"] = func(m *Machine, self, sel uint32) {
		v, ok := num(self, o.str(m.Arg(2)))
		if !ok || v.kind != 8 {
			if m.Arg(3) != 0 {
				m.w32(m.Arg(3), 0)
			}
			m.Ret(0)
			return
		}
		p := m.malloc(uint32(len(v.data)) + 1)
		copy(m.bytes(p, uint32(len(v.data))), v.data)
		if m.Arg(3) != 0 {
			m.w32(m.Arg(3), uint32(len(v.data)))
		}
		m.Ret(p)
	}

	// -initWithCoder: for UIKit's classes
	rect := func(self, coder uint32, key string) (Rect, bool) {
		fs := floats(coder, key)
		if len(fs) < 4 {
			return Rect{}, false
		}
		return Rect{fs[0], fs[1], fs[2], fs[3]}, true
	}
	has := func(coder uint32, key string) (nibValue, bool) { return num(coder, key) }
	objOf := func(coder uint32, key string) uint32 { return objFor(coder, cs(coder), key) }
	obj := o.hosts["NSObject"]
	obj.inst["initWithCoder:"] = func(m *Machine, self, sel uint32) {
		r, _ := o.msgSend(self, "init")
		m.Ret(r)
	}
	o.hosts["UIResponder"].inst["initWithCoder:"] = obj.inst["initWithCoder:"]
	view := o.hosts["UIView"]
	view.inst["initWithCoder:"] = func(m *Machine, self, sel uint32) {
		coder := m.Arg(2)
		if cs(coder) == nil {
			o.initView(self)
			m.Ret(self)
			return
		}
		v := o.initView(self)
		l := v.l
		if b, ok := rect(self, coder, "UIBounds"); ok {
			l.bounds = b
		}
		if fs := floats(coder, "UICenter"); len(fs) >= 2 {
			l.position = Point{fs[0], fs[1]}
		}
		if c := objOf(coder, "UIBackgroundColor"); c != 0 {
			o.msgSend(self, "setBackgroundColor:", c)
		}
		if x, ok := has(coder, "UIHidden"); ok {
			l.hidden = x.i != 0
		}
		if x, ok := has(coder, "UIAlpha"); ok {
			l.opacity = float32(fval(x))
		}
		if x, ok := has(coder, "UIOpaque"); ok {
			l.notOpaque = x.i == 0
		}
		if x, ok := has(coder, "UIClipsToBounds"); ok {
			l.clips = x.i != 0
		}
		if x, ok := has(coder, "UITag"); ok {
			l.tag = int32(ival(x))
		}
		if x, ok := has(coder, "UIContentMode"); ok {
			l.contentMode = uint32(ival(x))
		}
		if x, ok := has(coder, "UIUserInteractionDisabled"); ok {
			l.userInteraction = x.i == 0
		}
		if x, ok := has(coder, "UIMultipleTouchEnabled"); ok {
			l.multipleTouch = x.i != 0
		}
		if x, ok := has(coder, "UIAutoresizingMask"); ok {
			v.autoresize = uint32(ival(x))
		}
		if fs := floats(coder, "UITransform"); len(fs) >= 6 {
			l.setAffine(Affine{fs[0], fs[1], fs[2], fs[3], fs[4], fs[5]})
		}
		if subs := objOf(coder, "UISubviews"); subs != 0 {
			for _, s := range o.array(subs).items {
				if s != 0 {
					o.msgSend(self, "addSubview:", s)
				}
			}
		}
		m.Ret(self)
	}
	iv := o.defineHost("UIImageView", "UIView", 4)
	iv.inst["initWithCoder:"] = func(m *Machine, self, sel uint32) {
		view.inst["initWithCoder:"](m, self, sel)
		coder := m.Arg(2)
		if cs(coder) != nil {
			if img := objOf(coder, "UIImage"); img != 0 {
				o.msgSend(self, "setImage:", img)
			}
			o.viewOf(self).l.userInteraction = false
			if x, ok := has(coder, "UIUserInteractionDisabled"); ok {
				o.viewOf(self).l.userInteraction = x.i == 0
			}
		}
		m.Ret(self)
	}
	lbl := o.defineHost("UILabel", "UIView", 4)
	lbl.inst["initWithCoder:"] = func(m *Machine, self, sel uint32) {
		view.inst["initWithCoder:"](m, self, sel)
		coder := m.Arg(2)
		if cs(coder) != nil {
			if t := objOf(coder, "UIText"); t != 0 {
				o.msgSend(self, "setText:", t)
			}
			if f := objOf(coder, "UIFont"); f != 0 {
				o.msgSend(self, "setFont:", f)
			}
			if c := objOf(coder, "UITextColor"); c != 0 {
				o.msgSend(self, "setTextColor:", c)
			}
			if x, ok := has(coder, "UITextAlignment"); ok {
				o.msgSend(self, "setTextAlignment:", uint32(ival(x)))
			}
		}
		m.Ret(self)
	}
	ctl := o.defineHost("UIControl", "UIView", 4)
	ctl.inst["initWithCoder:"] = func(m *Machine, self, sel uint32) {
		view.inst["initWithCoder:"](m, self, sel)
		coder := m.Arg(2)
		if cs(coder) != nil {
			if x, ok := has(coder, "UIDisabled"); ok && x.i != 0 {
				o.msgSend(self, "setEnabled:", 0)
			}
			if x, ok := has(coder, "UISelected"); ok && x.i != 0 {
				o.msgSend(self, "setSelected:", 1)
			}
		}
		m.Ret(self)
	}
	tfc := o.defineHost("UITextField", "UIControl", 4)
	tfc.inst["initWithCoder:"] = func(m *Machine, self, sel uint32) {
		ctl.inst["initWithCoder:"](m, self, sel)
		coder := m.Arg(2)
		if cs(coder) != nil {
			for _, k := range [][2]string{{"UIText", "setText:"}, {"UIPlaceholder", "setPlaceholder:"},
				{"UIFont", "setFont:"}, {"UITextColor", "setTextColor:"}} {
				if v := objOf(coder, k[0]); v != 0 {
					o.msgSend(self, k[1], v)
				}
			}
			if x, ok := has(coder, "UITextAlignment"); ok {
				o.msgSend(self, "setTextAlignment:", uint32(ival(x)))
			}
		}
		m.Ret(self)
	}
	btn := o.defineHost("UIButton", "UIControl", 4)
	btn.inst["initWithCoder:"] = func(m *Machine, self, sel uint32) {
		ctl.inst["initWithCoder:"](m, self, sel)
		coder := m.Arg(2)
		c := cs(coder)
		if c == nil {
			m.Ret(self)
			return
		}
		v, ok := c.a.value(c.cur, "UIButtonStatefulContent")
		if ok && v.kind == 10 {
			rs := refsOf(c, v.ref)
			for i := 0; i+1 < len(rs); i += 2 {
				state := uint32(0)
				if sv, ok := c.a.value(rs[i], "NS.intval"); ok {
					state = uint32(sv.i)
				}
				content := rs[i+1]
				saved := c.cur
				c.cur = content
				title := objFor(coder, c, "UITitle")
				img := objFor(coder, c, "UIImage")
				bg := objFor(coder, c, "UIBackgroundImage")
				c.cur = saved
				if title != 0 {
					o.msgSend(self, "setTitle:forState:", title, state)
				}
				if img != 0 {
					o.msgSend(self, "setImage:forState:", img, state)
				}
				if bg != 0 {
					o.msgSend(self, "setBackgroundImage:forState:", bg, state)
				}
			}
		}
		m.Ret(self)
	}
	vc := o.hosts["UIViewController"]
	nibNames := map[uint32]uint32{}
	vc.inst["initWithCoder:"] = func(m *Machine, self, sel uint32) {
		coder := m.Arg(2)
		c := cs(coder)
		o.msgSend(self, "initWithNibName:bundle:", 0, 0)
		if c != nil {
			if n := objOf(coder, "UINibName"); n != 0 {
				nibNames[self] = o.retain(n)
			}
			if v := objOf(coder, "UIView"); v != 0 {
				o.msgSend(self, "setView:", v)
			}
			if t := objOf(coder, "UITitle"); t != 0 {
				o.msgSend(self, "setTitle:", t)
			}
			if vcs := objOf(coder, "UIViewControllers"); vcs != 0 && o.isKindName(self, "UINavigationController") {
				for _, x := range o.array(vcs).items {
					o.msgSend(self, "pushViewController:animated:", x, 0)
				}
			}
		}
		m.Ret(self)
	}
	// view controllers load their nib when the view is first wanted
	oldInitNib := vc.inst["initWithNibName:bundle:"]
	vc.inst["initWithNibName:bundle:"] = func(m *Machine, self, sel uint32) {
		if n := m.Arg(2); n != 0 {
			nibNames[self] = o.retain(n)
		}
		oldInitNib(m, self, sel)
	}
	vc.inst["nibName"] = func(m *Machine, self, sel uint32) { m.Ret(nibNames[self]) }
	vc.inst["nibBundle"] = func(m *Machine, self, sel uint32) {
		r, _ := o.msgSend(o.hosts["NSBundle"].cls, "mainBundle")
		m.Ret(r)
	}
	vc.inst["loadView"] = func(m *Machine, self, sel uint32) {
		name := ""
		if n := nibNames[self]; n != 0 {
			name = o.str(n)
		} else {
			// UIKit looks for a nib named after the class
			cn := o.className(o.isa(self))
			if m.findNib(cn) != "" {
				name = cn
			} else if strings.HasSuffix(cn, "Controller") && m.findNib(strings.TrimSuffix(cn, "Controller")) != "" {
				name = strings.TrimSuffix(cn, "Controller")
			}
		}
		if name != "" {
			m.loadNib(name, self, 0)
		}
		if vs, ok := o.state[self].(*vcState); ok && vs.view == 0 {
			// no nib (or none that set the view): a plain view the size of
			// the screen, which subclasses calling super expect
			w, h := m.screenSize()
			v := o.alloc(o.hosts["UIView"].cls)
			v, _ = o.msgSend(v, "initWithFrame:", f32w(0), f32w(0), f32w(w), f32w(h))
			o.msgSend(self, "setView:", v)
			o.release(v)
		}
	}

	// loading
	m.loadNib = func(name string, owner, ext uint32) uint32 {
		p := m.findNib(name)
		if p == "" {
			m.logOnce("nib: " + name + " not found")
			return 0
		}
		b, err := m.readGuestFile(p)
		if err != nil {
			return 0
		}
		a, err := parseNIB(b)
		if err != nil {
			m.logOnce("nib: " + name + ": " + err.Error())
			return 0
		}
		coder := o.alloc(coderCls.cls)
		c := &nibCoder{a: a, inst: map[int]uint32{}, owner: owner, ext: ext, cur: 0}
		o.state[coder] = c
		// every object, then the connections
		all, _ := c.a.value(0, "UINibObjectsKey")
		var objs []uint32
		if all.kind == 10 {
			for _, r := range refsOf(c, all.ref) {
				objs = append(objs, instantiate(coder, c, r))
			}
		}
		if conns, ok := c.a.value(0, "UINibConnectionsKey"); ok && conns.kind == 10 {
			for _, r := range refsOf(c, conns.ref) {
				cl := c.a.objs[r].class
				ref := func(k string) uint32 {
					if v, ok := c.a.value(r, k); ok && v.kind == 10 {
						return instantiate(coder, c, v.ref)
					}
					return 0
				}
				label := ""
				if v, ok := c.a.value(r, "UILabel"); ok && v.kind == 10 {
					label = strAt(c, v.ref)
				}
				src, dst := ref("UISource"), ref("UIDestination")
				switch cl {
				case "UIRuntimeOutletConnection", "UIRuntimeOutletCollectionConnection":
					if src != 0 && label != "" {
						m.setValueForKey(src, label, dst)
					}
				case "UIRuntimeEventConnection":
					mask := uint32(1 << 6)
					if v, ok := c.a.value(r, "UIEventMask"); ok {
						mask = uint32(v.i)
					}
					if src != 0 && o.respondsTo(o.isa(src), "addTarget:action:forControlEvents:") {
						o.msgSend(src, "addTarget:action:forControlEvents:", dst, o.sel(label), mask)
					}
				}
			}
		}
		if kv, ok := c.a.value(0, "UINibKeyValuePairsKey"); ok && kv.kind == 10 {
			for _, r := range refsOf(c, kv.ref) {
				var target, val uint32
				key := ""
				if v, ok := c.a.value(r, "UIObject"); ok && v.kind == 10 {
					target = instantiate(coder, c, v.ref)
				}
				if v, ok := c.a.value(r, "UIValue"); ok && v.kind == 10 {
					val = instantiate(coder, c, v.ref)
				}
				if v, ok := c.a.value(r, "UIKeyPath"); ok && v.kind == 10 {
					key = strAt(c, v.ref)
				}
				if target != 0 && key != "" && !strings.Contains(key, ".") {
					m.setValueForKey(target, key, val)
				}
			}
		}
		for _, x := range objs {
			if x != 0 && x != owner && o.respondsTo(o.isa(x), "awakeFromNib") {
				o.msgSend(x, "awakeFromNib")
			}
		}
		var top []uint32
		if t, ok := c.a.value(0, "UINibTopLevelObjectsKey"); ok && t.kind == 10 {
			for _, r := range refsOf(c, t.ref) {
				if x := instantiate(coder, c, r); x != 0 && x != owner {
					top = append(top, x)
				}
			}
		}
		return o.newArray(top, false)
	}
	bundle := o.hosts["NSBundle"]
	bundle.inst["loadNibNamed:owner:options:"] = func(m *Machine, self, sel uint32) {
		ext := uint32(0)
		if opts := m.Arg(4); opts != 0 {
			k := o.newString("UINibExternalObjects")
			ext = o.dictGet(opts, k)
			o.release(k)
		}
		r := m.loadNib(o.str(m.Arg(2)), m.Arg(3), ext)
		if r == 0 {
			m.Ret(0)
			return
		}
		m.Ret(auto(r))
	}
	nib := o.defineHost("UINib", "NSObject", 4)
	nib.class["nibWithNibName:bundle:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(nib.cls)
		o.state[p] = o.str(m.Arg(2))
		m.Ret(auto(p))
	}
	nib.inst["instantiateWithOwner:options:"] = func(m *Machine, self, sel uint32) {
		name, _ := o.state[self].(string)
		r := m.loadNib(name, m.Arg(2), 0)
		if r == 0 {
			m.Ret(auto(o.newArray(nil, false)))
			return
		}
		m.Ret(auto(r))
	}
}

// findNib finds a compiled nib in the bundle: device-specific names first,
// then nib folders, then localised folders.
func (m *Machine) findNib(name string) string {
	if name == "" {
		return ""
	}
	name = strings.TrimSuffix(name, ".nib")
	base := m.bundlePath()
	var cands []string
	for _, dir := range []string{"", "Base.lproj", "en.lproj", "English.lproj"} {
		for _, n := range []string{name + "~ipad", name} {
			p := path.Join(base, dir, n+".nib")
			cands = append(cands, p, path.Join(p, "runtime.nib"), path.Join(p, "objects-8.0+.nib"), path.Join(p, "objects.nib"))
		}
	}
	for _, p := range cands {
		if ok, dir, _, _ := m.stat(p); ok && !dir {
			return p
		}
	}
	return ""
}

// setValueForKey sets an outlet: through the setter when there is one,
// otherwise straight into the instance variable (_key or key), retaining.
func (m *Machine) setValueForKey(obj uint32, key string, val uint32) {
	o := m.objc
	if key == "" || obj == 0 {
		return
	}
	setter := "set" + strings.ToUpper(key[:1]) + key[1:] + ":"
	if o.respondsTo(o.isa(obj), setter) {
		o.msgSend(obj, setter, val)
		return
	}
	if off, ok := o.ivarOffset(o.isa(obj), "_"+key); ok {
		old := m.r32(obj + off)
		m.w32(obj+off, o.retain(val))
		o.release(old)
		return
	}
	if off, ok := o.ivarOffset(o.isa(obj), key); ok {
		old := m.r32(obj + off)
		m.w32(obj+off, o.retain(val))
		o.release(old)
		return
	}
	m.logOnce("nib: no outlet " + key + " on " + o.className(o.isa(obj)))
}

// ivarOffset finds an instance variable of an app class by name.
func (o *objcRuntime) ivarOffset(cls uint32, name string) (uint32, bool) {
	m := o.m
	for c, n := cls, 0; c != 0 && n < 64; c, n = m.r32(c+clsSuper), n+1 {
		if o.hostByCl[c] != nil {
			continue
		}
		ro := m.r32(c+clsData) &^ 3
		l := m.r32(ro + roIvars)
		if l == 0 {
			continue
		}
		es, cnt := m.r32(l), m.r32(l+4)
		if es < 20 || cnt > 4096 {
			continue
		}
		for i := uint32(0); i < cnt; i++ {
			e := l + 8 + i*es
			if m.cstring(m.r32(e+4)) == name {
				return m.r32(m.r32(e)), true
			}
		}
	}
	return 0, false
}
