package gles

// Texture units. Drawing here uses one texture, unit 0, but games switch to
// unit 1 to change its settings (Pet Pals 2 turns texturing off there), and
// those changes must not land on unit 0. The GL struct's binding, enable
// switch and texture coordinate array always hold the *selected* unit; the
// other unit's values wait here. Kept outside the GL struct so save states
// from earlier versions still load.

type unitState struct {
	bound uint32
	on    bool
	ta    array
}

type texExt struct {
	active, client int
	resume         func()       // set between BeforeSave and AfterSave
	units          [2]unitState // the unselected unit's values are valid
}

var texExts = map[*GL]*texExt{}

func (g *GL) texExt() *texExt {
	e := texExts[g]
	if e == nil {
		e = &texExt{}
		for i := range e.units {
			e.units[i].ta = array{size: 4, typ: 0x1406}
		}
		texExts[g] = e
	}
	return e
}

func (g *GL) selectUnit(u int) {
	if u < 0 || u > 1 {
		return
	}
	e := g.texExt()
	if u == e.active {
		return
	}
	e.units[e.active].bound, e.units[e.active].on = g.bound, g.caps[0x0DE1]
	g.bound, g.caps[0x0DE1] = e.units[u].bound, e.units[u].on
	e.active = u
}

func (g *GL) selectClientUnit(u int) {
	if u < 0 || u > 1 {
		return
	}
	e := g.texExt()
	if u == e.client {
		return
	}
	e.units[e.client].ta = g.ta
	g.ta = e.units[u].ta
	e.client = u
}

// unit0 gives unit 0's texture binding, enable switch and texture
// coordinate array, whichever unit is selected.
func (g *GL) unit0() (bound uint32, on bool, ta *array) {
	bound, on, ta = g.bound, g.caps[0x0DE1], &g.ta
	if e := texExts[g]; e != nil {
		if e.active != 0 {
			bound, on = e.units[0].bound, e.units[0].on
		}
		if e.client != 0 {
			ta = &e.units[0].ta
		}
	}
	return
}

// selectUnit0 puts unit 0's values back into the GL struct (for saving)
// and returns a function that restores the selection.
func (g *GL) selectUnit0() func() {
	e := texExts[g]
	if e == nil {
		return func() {}
	}
	a, c := e.active, e.client
	g.selectUnit(0)
	g.selectClientUnit(0)
	return func() {
		g.selectUnit(a)
		g.selectClientUnit(c)
	}
}
