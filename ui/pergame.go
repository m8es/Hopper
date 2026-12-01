package ui

// Settings of a game's own: how its picture is shown and which keys and
// buttons play it. While such a game runs its values are in force; the
// values for every other game are put aside and come back when it ends.

type ownSet struct {
	Filter     int               `json:"filter"`
	Effect     int               `json:"effect"`
	Rotate     int               `json:"rotate"`
	GameRotate int               `json:"rotateGames"`
	HD         int               `json:"hdScale"`
	Keys       map[string]uint32 `json:"keys,omitempty"`
	Pad        map[string]int    `json:"controller,omitempty"`
}

func copyMap[K comparable, V any](m map[K]V) map[K]V {
	if m == nil {
		return nil
	}
	c := make(map[K]V, len(m))
	for k, v := range m {
		c[k] = v
	}
	return c
}

// takeOwn is a copy of the settings a game can have for itself, as they are now.
func (a *App) takeOwn() *ownSet {
	return &ownSet{a.Set.Filter, a.Set.Effect, a.Set.Rotate, a.Set.GameRotate, a.Set.HD, copyMap(a.Set.Keys), copyMap(a.Set.Pad)}
}

func (a *App) putOwn(o *ownSet) {
	a.Set.Filter, a.Set.Effect, a.Set.Rotate, a.Set.GameRotate = o.Filter, o.Effect, o.Rotate&3, o.GameRotate&3
	a.Set.Keys, a.Set.Pad = copyMap(o.Keys), copyMap(o.Pad)
	if o.HD >= 1 && o.HD <= 4 {
		a.Set.HD = o.HD
	}
	if a.Set.Filter < 0 || a.Set.Filter > 3 {
		a.Set.Filter = 0
	}
	if a.Set.Effect < 0 || a.Set.Effect > EffectScanlines {
		a.Set.Effect = 0
	}
	if a.Sess != nil {
		a.Sess.SetHD(a.Set.HD)
	}
}

// ownBegin is called when a game has started: its own settings, if it has
// any, take over.
func (a *App) ownBegin() {
	a.shared = nil
	if r := a.rec(a.runSys, a.runCart); r != nil && r.Own != nil {
		a.shared = a.takeOwn()
		a.putOwn(r.Own)
	}
}

// ownEnd is called when the game ends: what its settings have become is
// kept for it, and everyone else's come back.
func (a *App) ownEnd() {
	if a.shared == nil {
		return
	}
	a.recFor(a.runSys, a.runCart).Own = a.takeOwn()
	sh := a.shared
	a.shared = nil
	a.putOwn(sh)
	a.save()
	a.saveRecs()
}

// setOwn turns the running game's own settings on or off.
func (a *App) setOwn(on bool) {
	if a.Sess == nil {
		return
	}
	r := a.recFor(a.runSys, a.runCart)
	if on && a.shared == nil {
		r.Own, a.shared = a.takeOwn(), a.takeOwn()
	} else if !on && a.shared != nil {
		sh := a.shared
		r.Own, a.shared = nil, nil
		a.putOwn(sh)
	}
	a.save()
	a.saveRecs()
}

// ownBanner draws, while a game runs, the switch that makes the settings on
// this page that game's own. It returns the height it took.
func (a *App) ownBanner(c *Canvas, x, y, w int, what string) int {
	if a.Sess == nil {
		return 0
	}
	title := a.playTitle
	for a.F.Strong.Width("Only for "+title) > w-a.px(140) && len(title) > 6 {
		title = title[:len(title)-2]
	}
	if title != a.playTitle {
		title += "…"
	}
	return a.toggle(c, x, y, w, "Only for "+title, "On: "+what+" chosen now are kept for this game alone. Off: they are for every game.", a.shared != nil, func() { a.setOwn(a.shared == nil) })
}
