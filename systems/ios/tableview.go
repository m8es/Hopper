package ios

import "math"

// UITableView (plain lists of cells, as settings and page pickers use),
// UITableViewCell, NSIndexPath and UISwitch. The table asks its data source
// for its sections, rows and cells at reloadData (or when it is first laid
// out) and stacks the cells down its scroll view; a tap on a cell goes to
// the delegate's tableView:didSelectRowAtIndexPath:. No cell reuse, section
// headers or editing.

type tableState struct {
	dataSource uint32
	style      uint32
	rowH       float32
	loaded     bool
	cells      []uint32 // retained, in order
	rows       []int    // rows in each section, as last loaded
}

type cellState struct {
	table        uint32
	section, row uint32
	style        uint32
	reuse        uint32
	content      uint32
	text, detail uint32
	image        uint32
	accessory    uint32
	accType      uint32
	selStyle     uint32
	selected     bool
}

type indexPath struct{ section, row uint32 }

type switchState struct{ on bool }

func registerTableView(m *Machine) {
	o := m.objc
	auto := o.autorelease
	f := math.Float32bits

	// ---- NSIndexPath ----
	ipCls := o.defineHost("NSIndexPath", "NSObject", 4)
	newIP := func(sec, row uint32) uint32 {
		p := o.alloc(ipCls.cls)
		o.state[p] = &indexPath{sec, row}
		return p
	}
	ipOf := func(p uint32) indexPath {
		if ip, ok := o.state[p].(*indexPath); ok {
			return *ip
		}
		return indexPath{}
	}
	ipCls.class["indexPathForRow:inSection:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(newIP(m.Arg(3), m.Arg(2)))) }
	ipCls.class["indexPathForItem:inSection:"] = ipCls.class["indexPathForRow:inSection:"]
	ipCls.inst["row"] = func(m *Machine, self, sel uint32) { m.Ret(ipOf(self).row) }
	ipCls.inst["item"] = ipCls.inst["row"]
	ipCls.inst["section"] = func(m *Machine, self, sel uint32) { m.Ret(ipOf(self).section) }
	ipCls.inst["length"] = func(m *Machine, self, sel uint32) { m.Ret(2) }
	ipCls.inst["indexAtPosition:"] = func(m *Machine, self, sel uint32) {
		ip := ipOf(self)
		m.Ret([2]uint32{ip.section, ip.row}[m.Arg(2)&1])
	}
	ipCls.inst["isEqual:"] = func(m *Machine, self, sel uint32) {
		_, ok := o.state[m.Arg(2)].(*indexPath)
		m.Ret(b2w(ok && ipOf(self) == ipOf(m.Arg(2))))
	}
	ipCls.inst["hash"] = func(m *Machine, self, sel uint32) { ip := ipOf(self); m.Ret(ip.section<<16 ^ ip.row) }
	ipCls.inst["compare:"] = func(m *Machine, self, sel uint32) {
		a, b := ipOf(self), ipOf(m.Arg(2))
		switch {
		case a.section < b.section || a.section == b.section && a.row < b.row:
			m.Ret(0xffffffff) // NSOrderedAscending
		case a == b:
			m.Ret(0)
		default:
			m.Ret(1)
		}
	}
	ipCls.inst["copyWithZone:"] = func(m *Machine, self, sel uint32) { m.Ret(o.retain(self)) }
	ipCls.inst["copy"] = ipCls.inst["copyWithZone:"]

	// ---- UITableViewCell ----
	cellCls := o.hosts["UITableViewCell"]
	cells := map[uint32]*cellState{} // by cell (o.state belongs to the view)
	cellOf := func(self uint32) *cellState {
		c := cells[self]
		if c == nil {
			c = &cellState{selStyle: 3}
			cells[self] = c
		}
		return c
	}
	newView := func(cls string, r Rect) uint32 {
		p := o.alloc(o.hosts[cls].cls)
		p, _ = o.msgSend(p, "initWithFrame:", f(r.X), f(r.Y), f(r.W), f(r.H))
		return p
	}
	boundsOf := func(v uint32) Rect { return o.layerOf(v).bounds }
	layoutCell := func(self uint32) {
		c := cellOf(self)
		b := boundsOf(self)
		if c.content != 0 {
			o.msgSend(c.content, "setFrame:", 0, 0, f(b.W), f(b.H))
		}
		x, right := float32(10), b.W-10
		if c.accessory != 0 {
			ab := boundsOf(c.accessory)
			right -= ab.W + 10
			o.msgSend(c.accessory, "setFrame:", f(right+10), f((b.H-ab.H)/2), f(ab.W), f(ab.H))
		} else if c.accType != 0 {
			right -= 20
		}
		if c.image != 0 {
			o.msgSend(c.image, "setFrame:", f(x), f(2), f(b.H-4), f(b.H-4))
			x += b.H + 6
		}
		switch {
		case c.detail != 0 && c.style == 3: // subtitle: under the text
			if c.text != 0 {
				o.msgSend(c.text, "setFrame:", f(x), f(2), f(right-x), f(b.H*0.55))
			}
			o.msgSend(c.detail, "setFrame:", f(x), f(b.H*0.55), f(right-x), f(b.H*0.4))
		case c.detail != 0: // value 1 and 2: beside it
			half := (right - x) / 2
			if c.text != 0 {
				o.msgSend(c.text, "setFrame:", f(x), 0, f(half), f(b.H))
			}
			o.msgSend(c.detail, "setFrame:", f(x+half), 0, f(half), f(b.H))
		case c.text != 0:
			o.msgSend(c.text, "setFrame:", f(x), 0, f(right-x), f(b.H))
		}
	}
	contentOf := func(self uint32) uint32 {
		c := cellOf(self)
		if c.content == 0 {
			b := boundsOf(self)
			c.content = newView("UIView", Rect{0, 0, b.W, b.H})
			o.msgSend(self, "addSubview:", c.content)
		}
		return c.content
	}
	label := func(self uint32, p *uint32, size float32, right bool) uint32 {
		if *p == 0 {
			*p = newView("UILabel", Rect{})
			font, _ := o.msgSend(o.hosts["UIFont"].cls, "boldSystemFontOfSize:", f(size))
			if !right {
				o.msgSend(*p, "setFont:", font)
			} else {
				font, _ = o.msgSend(o.hosts["UIFont"].cls, "systemFontOfSize:", f(size))
				o.msgSend(*p, "setFont:", font)
				o.msgSend(*p, "setTextColor:", auto(o.newColor(0.22, 0.33, 0.53, 1)))
			}
			o.msgSend(*p, "setBackgroundColor:", auto(o.newColor(0, 0, 0, 0)))
			o.msgSend(contentOf(self), "addSubview:", *p)
			layoutCell(self)
		}
		return *p
	}
	initCell := func(m *Machine, self, style, reuse uint32) uint32 {
		self, _ = o.msgSend(self, "initWithFrame:", 0, 0, f(320), f(44))
		c := cellOf(self)
		c.style, c.reuse = style, o.retain(reuse)
		o.msgSend(self, "setBackgroundColor:", auto(o.newColor(1, 1, 1, 1)))
		contentOf(self)
		return self
	}
	cellCls.inst["initWithStyle:reuseIdentifier:"] = func(m *Machine, self, sel uint32) {
		m.Ret(initCell(m, self, m.Arg(2), m.Arg(3)))
	}
	cellCls.inst["initWithFrame:reuseIdentifier:"] = func(m *Machine, self, sel uint32) {
		m.Ret(initCell(m, self, 0, m.Arg(6)))
	}
	cellCls.inst["reuseIdentifier"] = func(m *Machine, self, sel uint32) { m.Ret(cellOf(self).reuse) }
	cellCls.inst["contentView"] = func(m *Machine, self, sel uint32) { m.Ret(contentOf(self)) }
	cellCls.inst["textLabel"] = func(m *Machine, self, sel uint32) { m.Ret(label(self, &cellOf(self).text, 18, false)) }
	cellCls.inst["detailTextLabel"] = func(m *Machine, self, sel uint32) {
		c := cellOf(self)
		if c.style == 0 {
			m.Ret(0) // the default style has none
			return
		}
		m.Ret(label(self, &c.detail, 15, true))
	}
	cellCls.inst["imageView"] = func(m *Machine, self, sel uint32) {
		c := cellOf(self)
		if c.image == 0 {
			c.image = newView("UIImageView", Rect{})
			o.msgSend(contentOf(self), "addSubview:", c.image)
			layoutCell(self)
		}
		m.Ret(c.image)
	}
	cellCls.inst["accessoryType"] = func(m *Machine, self, sel uint32) { m.Ret(cellOf(self).accType) }
	cellCls.inst["setAccessoryType:"] = func(m *Machine, self, sel uint32) { cellOf(self).accType = m.Arg(2) }
	cellCls.inst["accessoryView"] = func(m *Machine, self, sel uint32) { m.Ret(cellOf(self).accessory) }
	cellCls.inst["setAccessoryView:"] = func(m *Machine, self, sel uint32) {
		c := cellOf(self)
		if c.accessory != 0 {
			o.msgSend(c.accessory, "removeFromSuperview")
		}
		c.accessory = m.Arg(2)
		if c.accessory != 0 {
			o.msgSend(self, "addSubview:", c.accessory)
		}
		layoutCell(self)
	}
	cellCls.inst["selectionStyle"] = func(m *Machine, self, sel uint32) { m.Ret(cellOf(self).selStyle) }
	cellCls.inst["setSelectionStyle:"] = func(m *Machine, self, sel uint32) { cellOf(self).selStyle = m.Arg(2) }
	cellCls.inst["isSelected"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(cellOf(self).selected)) }
	cellCls.inst["setSelected:"] = func(m *Machine, self, sel uint32) { cellOf(self).selected = m.Arg(2)&0xff != 0 }
	cellCls.inst["setSelected:animated:"] = cellCls.inst["setSelected:"]
	cellCls.inst["setHighlighted:animated:"] = func(m *Machine, self, sel uint32) {}
	cellCls.inst["prepareForReuse"] = func(m *Machine, self, sel uint32) {}
	cellCls.inst["layoutSubviews"] = func(m *Machine, self, sel uint32) { layoutCell(self) }
	// a tap on a cell selects its row
	cellCls.inst["touchesBegan:withEvent:"] = func(m *Machine, self, sel uint32) {}
	cellCls.inst["touchesMoved:withEvent:"] = func(m *Machine, self, sel uint32) {}
	cellCls.inst["touchesEnded:withEvent:"] = func(m *Machine, self, sel uint32) {
		c := cellOf(self)
		if c.table == 0 {
			return
		}
		if t := m.ui.touch; t != nil {
			if p := m.screenToLayer(o.layerOf(self), t.loc); !o.layerOf(self).bounds.contains(p) {
				return
			}
		}
		del, _ := o.msgSend(c.table, "delegate")
		if del == 0 {
			return
		}
		ip := auto(newIP(c.section, c.row))
		if o.respondsTo(o.isa(del), "tableView:willSelectRowAtIndexPath:") {
			if ip, _ = o.msgSend(del, "tableView:willSelectRowAtIndexPath:", c.table, ip); ip == 0 {
				return
			}
		}
		if o.respondsTo(o.isa(del), "tableView:didSelectRowAtIndexPath:") {
			o.msgSend(del, "tableView:didSelectRowAtIndexPath:", c.table, ip)
		}
	}

	// ---- UITableView ----
	tv := o.hosts["UITableView"]
	tables := map[uint32]*tableState{}
	tst := func(self uint32) *tableState {
		t := tables[self]
		if t == nil {
			t = &tableState{rowH: 44}
			tables[self] = t
		}
		return t
	}
	tv.inst["initWithFrame:style:"] = func(m *Machine, self, sel uint32) {
		self, _ = o.msgSend(self, "initWithFrame:", m.Arg(2), m.Arg(3), m.Arg(4), m.Arg(5))
		tst(self).style = m.Arg(6)
		if m.Arg(6) == 1 { // grouped: grey behind the cells
			o.msgSend(self, "setBackgroundColor:", auto(o.newColor(0.85, 0.87, 0.9, 1)))
		} else {
			o.msgSend(self, "setBackgroundColor:", auto(o.newColor(1, 1, 1, 1)))
		}
		m.Ret(self)
	}
	tv.inst["style"] = func(m *Machine, self, sel uint32) { m.Ret(tst(self).style) }
	tv.inst["dataSource"] = func(m *Machine, self, sel uint32) { m.Ret(tst(self).dataSource) }
	tv.inst["setDataSource:"] = func(m *Machine, self, sel uint32) { tst(self).dataSource = m.Arg(2) }
	tv.inst["rowHeight"] = func(m *Machine, self, sel uint32) { m.RetF(tst(self).rowH) }
	tv.inst["setRowHeight:"] = func(m *Machine, self, sel uint32) {
		if h := m.ArgF(2); h > 0 {
			tst(self).rowH = h
		}
	}
	for _, s := range []string{"setSeparatorStyle:", "setSeparatorColor:", "setBackgroundView:", "setAllowsSelection:",
		"setAllowsMultipleSelection:", "setSectionHeaderHeight:", "setSectionFooterHeight:", "setTableHeaderView:",
		"setTableFooterView:", "setEditing:animated:", "setEditing:", "beginUpdates", "endUpdates",
		"selectRowAtIndexPath:animated:scrollPosition:", "deselectRowAtIndexPath:animated:",
		"scrollToRowAtIndexPath:atScrollPosition:animated:", "registerClass:forCellReuseIdentifier:",
		"registerNib:forCellReuseIdentifier:", "setSeparatorInset:", "flashScrollIndicators"} {
		tv.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	tv.inst["indexPathForSelectedRow"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	tv.inst["dequeueReusableCellWithIdentifier:"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	tv.inst["numberOfSections"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(len(tst(self).rows))) }
	tv.inst["numberOfRowsInSection:"] = func(m *Machine, self, sel uint32) {
		t := tst(self)
		if s := int(m.Arg(2)); s < len(t.rows) {
			m.Ret(uint32(t.rows[s]))
			return
		}
		m.Ret(0)
	}
	find := func(self uint32, ip indexPath) uint32 {
		for _, c := range tst(self).cells {
			if cs := cellOf(c); cs.section == ip.section && cs.row == ip.row {
				return c
			}
		}
		return 0
	}
	tv.inst["cellForRowAtIndexPath:"] = func(m *Machine, self, sel uint32) { m.Ret(find(self, ipOf(m.Arg(2)))) }
	tv.inst["indexPathForCell:"] = func(m *Machine, self, sel uint32) {
		for _, c := range tst(self).cells {
			if c == m.Arg(2) {
				cs := cellOf(c)
				m.Ret(auto(newIP(cs.section, cs.row)))
				return
			}
		}
		m.Ret(0)
	}
	tv.inst["visibleCells"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newArray(append([]uint32(nil), tst(self).cells...), false)))
	}
	var reload func(m *Machine, self uint32)
	reload = func(m *Machine, self uint32) {
		t := tst(self)
		t.loaded = true
		for _, c := range t.cells {
			cellOf(c).table = 0
			o.msgSend(c, "removeFromSuperview")
			o.release(c)
		}
		t.cells, t.rows = nil, nil
		ds := t.dataSource
		if ds == 0 {
			return
		}
		del, _ := o.msgSend(self, "delegate")
		nsec := uint32(1)
		if o.respondsTo(o.isa(ds), "numberOfSectionsInTableView:") {
			nsec, _ = o.msgSend(ds, "numberOfSectionsInTableView:", self)
		}
		w := boundsOf(self).W
		y := float32(0)
		grouped := t.style == 1
		for s := uint32(0); s < nsec && s < 1000; s++ {
			n, _ := o.msgSend(ds, "tableView:numberOfRowsInSection:", self, s)
			t.rows = append(t.rows, int(n))
			if grouped {
				y += 10
			}
			for r := uint32(0); r < n && r < 10000; r++ {
				ip := auto(newIP(s, r))
				h := t.rowH
				if del != 0 && o.respondsTo(o.isa(del), "tableView:heightForRowAtIndexPath:") {
					v, _ := o.msgSend(del, "tableView:heightForRowAtIndexPath:", self, ip)
					if hh := math.Float32frombits(v); hh > 0 && hh < 10000 {
						h = hh
					}
				}
				c, _ := o.msgSend(ds, "tableView:cellForRowAtIndexPath:", self, ip)
				if c == 0 {
					continue
				}
				o.retain(c)
				cs := cellOf(c)
				cs.table, cs.section, cs.row = self, s, r
				o.msgSend(c, "setFrame:", 0, f(y), f(w), f(h))
				layoutCell(c)
				if del != 0 && o.respondsTo(o.isa(del), "tableView:willDisplayCell:forRowAtIndexPath:") {
					o.msgSend(del, "tableView:willDisplayCell:forRowAtIndexPath:", self, c, ip)
				}
				o.msgSend(self, "addSubview:", c)
				t.cells = append(t.cells, c)
				y += h
			}
		}
		o.msgSend(self, "setContentSize:", f(w), f(y))
	}
	tv.inst["reloadData"] = func(m *Machine, self, sel uint32) { reload(m, self) }
	for _, s := range []string{"reloadSections:withRowAnimation:", "reloadRowsAtIndexPaths:withRowAnimation:",
		"insertRowsAtIndexPaths:withRowAnimation:", "deleteRowsAtIndexPaths:withRowAnimation:",
		"insertSections:withRowAnimation:", "deleteSections:withRowAnimation:"} {
		tv.inst[s] = func(m *Machine, self, sel uint32) { reload(m, self) }
	}
	// UIKit loads a table the first time it is laid out
	scrollLayout := o.hosts["UIScrollView"].inst["layoutSubviews"]
	tv.inst["layoutSubviews"] = func(m *Machine, self, sel uint32) {
		if scrollLayout != nil {
			scrollLayout(m, self, sel)
		}
		if t := tst(self); !t.loaded && t.dataSource != 0 {
			reload(m, self)
		}
	}

	// ---- UISwitch: on or off, flipped by a tap ----
	sw := o.hosts["UISwitch"]
	switches := map[uint32]*switchState{}
	swst := func(self uint32) *switchState {
		s := switches[self]
		if s == nil {
			s = &switchState{}
			switches[self] = s
		}
		return s
	}
	paint := func(self uint32) {
		if swst(self).on {
			o.msgSend(self, "setBackgroundColor:", auto(o.newColor(0.3, 0.6, 0.95, 1)))
		} else {
			o.msgSend(self, "setBackgroundColor:", auto(o.newColor(0.85, 0.85, 0.85, 1)))
		}
	}
	var swInit func(m *Machine, self, sel uint32)
	for _, c := range []string{"UISwitch", "UIControl", "UIView"} {
		if fn := o.hosts[c].inst["initWithFrame:"]; fn != nil && swInit == nil {
			swInit = fn
		}
	}
	sw.inst["initWithFrame:"] = func(m *Machine, self, sel uint32) {
		x, y := m.ArgF(2), m.ArgF(3)
		var r uint32
		if swInit != nil {
			swInit(m, self, sel)
			r = m.CPU.R[0]
		} else {
			r, _ = o.msgSend(self, "init")
		}
		if r != 0 {
			o.msgSend(r, "setFrame:", f(x), f(y), f(79), f(27)) // a switch's own size
			paint(r)
		}
		m.Ret(r)
	}
	sw.inst["isOn"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(swst(self).on)) }
	sw.inst["on"] = sw.inst["isOn"]
	sw.inst["setOn:"] = func(m *Machine, self, sel uint32) { swst(self).on = m.Arg(2)&0xff != 0; paint(self) }
	sw.inst["setOn:animated:"] = sw.inst["setOn:"]
	for _, s := range []string{"setOnTintColor:", "setTintColor:", "setThumbTintColor:", "setOnImage:", "setOffImage:"} {
		sw.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	ctlEnded := o.hosts["UIControl"].inst["touchesEnded:withEvent:"]
	sw.inst["touchesEnded:withEvent:"] = func(m *Machine, self, sel uint32) {
		inside := true
		if t := m.ui.touch; t != nil {
			inside = o.layerOf(self).bounds.contains(m.screenToLayer(o.layerOf(self), t.loc))
		}
		if inside {
			s := swst(self)
			s.on = !s.on
			paint(self)
		}
		if ctlEnded != nil {
			ctlEnded(m, self, sel)
		}
		if inside {
			m.sendActions(self, 1<<12, m.Arg(3)) // UIControlEventValueChanged
		}
	}

	// ---- UIActivityIndicatorView: its size, hidden when stopped (no
	// spinning picture) ----
	ai := o.hosts["UIActivityIndicatorView"]
	spinning := map[uint32]bool{}
	hides := map[uint32]bool{}
	ai.inst["initWithActivityIndicatorStyle:"] = func(m *Machine, self, sel uint32) {
		size := float32(20)
		if m.Arg(2) == 0 { // large white
			size = 37
		}
		self, _ = o.msgSend(self, "initWithFrame:", 0, 0, f(size), f(size))
		hides[self] = true
		o.msgSend(self, "setHidden:", 1)
		m.Ret(self)
	}
	ai.inst["startAnimating"] = func(m *Machine, self, sel uint32) {
		spinning[self] = true
		o.msgSend(self, "setHidden:", 0)
	}
	ai.inst["stopAnimating"] = func(m *Machine, self, sel uint32) {
		delete(spinning, self)
		if hides[self] {
			o.msgSend(self, "setHidden:", 1)
		}
	}
	ai.inst["isAnimating"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(spinning[self])) }
	ai.inst["hidesWhenStopped"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(hides[self])) }
	ai.inst["setHidesWhenStopped:"] = func(m *Machine, self, sel uint32) { hides[self] = m.Arg(2)&0xff != 0 }
	for _, s := range []string{"setActivityIndicatorViewStyle:", "setColor:"} {
		ai.inst[s] = func(m *Machine, self, sel uint32) {}
	}
}

// registerLabelExtras adds UILabel's attributed text (shown as its plain
// text) and highlighted colour (Frozen's follow-along label sets both).
func registerLabelExtras(m *Machine) {
	o := m.objc
	auto := o.autorelease
	lbl := o.hosts["UILabel"]
	attr := map[uint32]uint32{}
	hiColor := map[uint32]uint32{}
	lbl.inst["setAttributedText:"] = func(m *Machine, self, sel uint32) {
		a := m.Arg(2)
		o.retain(a)
		o.release(attr[self])
		attr[self] = a
		s := uint32(0)
		if a != 0 {
			s, _ = o.msgSend(a, "string")
		}
		o.msgSend(self, "setText:", s)
	}
	lbl.inst["attributedText"] = func(m *Machine, self, sel uint32) {
		if a := attr[self]; a != 0 {
			m.Ret(a)
			return
		}
		t, _ := o.msgSend(self, "text")
		if t == 0 {
			m.Ret(0)
			return
		}
		p := o.alloc(o.hosts["NSAttributedString"].cls)
		p, _ = o.msgSend(p, "initWithString:", t)
		m.Ret(auto(p))
	}
	lbl.inst["highlightedTextColor"] = func(m *Machine, self, sel uint32) { m.Ret(hiColor[self]) }
	lbl.inst["setHighlightedTextColor:"] = func(m *Machine, self, sel uint32) {
		o.retain(m.Arg(2))
		o.release(hiColor[self])
		hiColor[self] = m.Arg(2)
	}
}
