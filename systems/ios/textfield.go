package ios

// UITextField: a line of text the user types into. Tapping the field
// starts editing (the delegate is asked first); the host's keyboard then
// types into it through TypeText, with the delegate asked about each
// change and told about Return, as UIKit does.

import "unicode/utf16"

func registerTextField(m *Machine, ctlOf func(uint32) *control) {
	o := m.objc
	tf := o.hosts["UITextField"]
	redraw := func(self uint32) { o.viewOf(self).l.needsDraw = true }
	setObj := func(field func(c *control) *uint32, copy bool) Method {
		return func(m *Machine, self, sel uint32) {
			p := field(ctlOf(self))
			v := m.Arg(2)
			if copy && v != 0 {
				v, _ = o.msgSend(v, "copy")
			} else {
				o.retain(v)
			}
			o.release(*p)
			*p = v
			redraw(self)
		}
	}
	getObj := func(field func(c *control) *uint32) Method {
		return func(m *Machine, self, sel uint32) { m.Ret(*field(ctlOf(self))) }
	}
	text := func(c *control) *uint32 { return &c.text }
	ph := func(c *control) *uint32 { return &c.placeholder }
	font := func(c *control) *uint32 { return &c.font }
	color := func(c *control) *uint32 { return &c.color }
	tf.inst["setText:"], tf.inst["setPlaceholder:"] = setObj(text, true), setObj(ph, true)
	tf.inst["setFont:"], tf.inst["setTextColor:"] = setObj(font, false), setObj(color, false)
	tf.inst["placeholder"], tf.inst["textColor"] = getObj(ph), getObj(color)
	tf.inst["text"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		if c.text == 0 {
			c.text = o.newString("") // UIKit gives an empty string, not nil
		}
		m.Ret(c.text)
	}
	tf.inst["font"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		if c.font == 0 {
			c.font = o.retain(m.mkFont(o.autorelease(o.newString("Helvetica")), 17))
		}
		m.Ret(c.font)
	}
	tf.inst["textAlignment"] = func(m *Machine, self, sel uint32) { m.Ret(ctlOf(self).align) }
	tf.inst["setTextAlignment:"] = func(m *Machine, self, sel uint32) { ctlOf(self).align = m.Arg(2); redraw(self) }
	tf.inst["delegate"] = func(m *Machine, self, sel uint32) { m.Ret(ctlOf(self).delegate) }
	tf.inst["setDelegate:"] = func(m *Machine, self, sel uint32) { ctlOf(self).delegate = m.Arg(2) } // weak
	tf.inst["isEditing"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(ctlOf(self).editing)) }
	tf.inst["isFirstResponder"] = tf.inst["isEditing"]
	tf.inst["canBecomeFirstResponder"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	for _, s := range []string{"setBorderStyle:", "setClearButtonMode:", "setKeyboardType:", "setReturnKeyType:",
		"setAutocorrectionType:", "setAutocapitalizationType:", "setSecureTextEntry:", "setEnablesReturnKeyAutomatically:",
		"setKeyboardAppearance:", "setClearsOnBeginEditing:", "setAdjustsFontSizeToFitWidth:", "setMinimumFontSize:",
		"setBackground:", "setDisabledBackground:", "setLeftView:", "setRightView:", "setLeftViewMode:", "setRightViewMode:",
		"setInputAccessoryView:", "setInputView:", "setSpellCheckingType:", "setContentVerticalAlignment:", "setReturnKeyType:"} {
		tf.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	tf.inst["borderStyle"] = func(m *Machine, self, sel uint32) { m.Ret(0) }

	// the delegate answers YES unless it says otherwise
	ask := func(c *control, sel string, args ...uint32) bool {
		if c.delegate == 0 || !o.respondsTo(o.isa(c.delegate), sel) {
			return true
		}
		r, _ := o.msgSend(c.delegate, sel, args...)
		return r&0xff != 0
	}
	tell := func(c *control, sel string, self uint32) {
		if c.delegate != 0 && o.respondsTo(o.isa(c.delegate), sel) {
			o.msgSend(c.delegate, sel, self)
		}
	}
	endEditing := func(self uint32, force bool) bool {
		c := ctlOf(self)
		if !c.editing {
			return true
		}
		if !ask(c, "textFieldShouldEndEditing:", self) && !force {
			return false
		}
		c.editing = false
		if m.ui.editing == self {
			m.ui.editing = 0
		}
		redraw(self)
		tell(c, "textFieldDidEndEditing:", self)
		m.sendActions(self, 1<<18, 0) // UIControlEventEditingDidEnd
		return true
	}
	beginEditing := func(self uint32) bool {
		c := ctlOf(self)
		if c.editing {
			return true
		}
		if !c.enabled || !ask(c, "textFieldShouldBeginEditing:", self) {
			return false
		}
		if cur := m.ui.editing; cur != 0 && cur != self {
			if !endEditing(cur, false) {
				return false
			}
		}
		c.editing = true
		m.ui.editing = self
		redraw(self)
		tell(c, "textFieldDidBeginEditing:", self)
		m.sendActions(self, 1<<16, 0) // UIControlEventEditingDidBegin
		return true
	}
	tf.inst["becomeFirstResponder"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(beginEditing(self))) }
	tf.inst["resignFirstResponder"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(endEditing(self, false))) }
	tf.inst["endEditing:"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(endEditing(self, m.Arg(2)&0xff != 0))) }
	// a tap: the control's own handling, then editing begins
	ctlEnded := o.hosts["UIControl"].inst["touchesEnded:withEvent:"]
	tf.inst["touchesEnded:withEvent:"] = func(m *Machine, self, sel uint32) {
		ctlEnded(m, self, sel)
		beginEditing(self)
	}
	m.typeHook = func(r rune) {
		self := m.ui.editing
		if self == 0 {
			return
		}
		c := ctlOf(self)
		cur := o.strU(c.text)
		switch r {
		case '\r', '\n':
			if ask(c, "textFieldShouldReturn:", self) {
				m.sendActions(self, 1<<19, 0) // UIControlEventEditingDidEndOnExit
			}
			return
		case 27:
			return
		}
		loc, n := len(cur), 0
		var repl []uint16
		if r == 8 {
			if len(cur) == 0 {
				return
			}
			loc, n = len(cur)-1, 1
			if len(cur) >= 2 && utf16.IsSurrogate(rune(cur[len(cur)-1])) {
				loc, n = len(cur)-2, 2
			}
		} else if r < 32 {
			return
		} else {
			repl = utf16.Encode([]rune{r})
		}
		rs := o.newStringU(repl, false)
		ok := ask(c, "textField:shouldChangeCharactersInRange:replacementString:", self, uint32(loc), uint32(n), rs)
		o.release(rs)
		if !ok || m.ui.editing != self {
			return
		}
		cur = o.strU(c.text) // the delegate may have set the text itself
		if loc+n > len(cur) {
			return
		}
		next := append(append(append([]uint16{}, cur[:loc]...), repl...), cur[loc+n:]...)
		o.release(c.text)
		c.text = o.newStringU(next, false)
		redraw(self)
		m.sendActions(self, 1<<17, 0) // UIControlEventEditingChanged
	}

	// drawing: the text (or the placeholder, greyed) left to right, centred
	// vertically, with a caret while editing
	tf.inst["drawRect:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		cx := m.currentContext()
		if cx == nil {
			return
		}
		fc, size := m.fontOf(c.font)
		col := [4]float32{0, 0, 0, 1}
		if c.color != 0 {
			col, _ = colorOf(o, c.color)
		}
		s := string(utf16Runes(o.strU(c.text)))
		if s == "" && !c.editing && c.placeholder != 0 {
			s = string(utf16Runes(o.strU(c.placeholder)))
			col = [4]float32{0.7, 0.7, 0.7, 1}
		}
		if c.editing {
			s += "|"
		}
		if s == "" {
			return
		}
		b := o.viewOf(self).l.bounds
		_, h := measureText(fc, size, s, b.W, breakClip, 1)
		h = min(h, b.H)
		drawTextIn(cx, fc, size, s, Rect{b.X, b.Y + (b.H-h)/2, b.W, b.H}, breakClip, int(c.align), 1, col)
	}
}

// TypeText types a character into the text field being edited: 8 is
// Backspace, '\r' is Return. It does nothing when no field is.
func (m *Machine) TypeText(r rune) {
	if m.Halt != "" || !m.ui.running || m.typeHook == nil || m.ui.editing == 0 {
		return
	}
	m.objc.pushPool()
	tok := uint32(len(m.objc.pools))
	m.typeHook(r)
	m.objc.popPool(tok)
}

// Editing reports whether a text field is taking typed characters.
func (m *Machine) Editing() bool { return m.ui.editing != 0 }
