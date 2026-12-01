package ui

import "time"

// Themes: sets of the interface's colours. All are dark, because white text
// and the consoles' bright pictures are drawn on them.

var themeNames = []string{"Pond", "Midnight", "Plum"}

type theme struct {
	pine, pine2, leaf, leafDk, paper, card, ink, muted, line, sun, hover, rule, pick, toast, deep Color
}

var themes = []theme{
	{0x0A1C25, 0x163645, 0x4FB85C, 0x3C9A49, 0x0F2732, 0x173543, 0xEEF4F1, 0x95B0B4, 0x2A4C5C, 0xF6C945, 0x21475A, 0x23424F, 0x1E4A33, 0x05131A, 0x0B1E28},
	// near-black and neutral, for dim rooms and the most contrast
	{0x08090B, 0x1E2228, 0x4FB85C, 0x3C9A49, 0x101216, 0x1A1D23, 0xF2F3F5, 0xA3A9B3, 0x30353E, 0xF6C945, 0x2A2F38, 0x262A32, 0x1E4A33, 0x000000, 0x0A0B0E},
	// deep purple with a warm pink to press
	{0x170F24, 0x2E2146, 0xE0679A, 0xC04F82, 0x1E1530, 0x2A1F42, 0xF4EEF8, 0xB5A6C9, 0x43345F, 0xF6C945, 0x3A2C57, 0x35284F, 0x4A2440, 0x0D0816, 0x150E22},
}

// applyLook puts the chosen theme and text size into effect.
func (a *App) applyLook() {
	if a.Set.Theme < 0 || a.Set.Theme >= len(themes) {
		a.Set.Theme = 0
	}
	if a.Set.TextSize < 0 || a.Set.TextSize > 2 {
		a.Set.TextSize = 0
	}
	t := themes[a.Set.Theme]
	cPine, cPine2, cLeaf, cLeafDk, cPaper, cCard, cInk, cMuted = t.pine, t.pine2, t.leaf, t.leafDk, t.paper, t.card, t.ink, t.muted
	cLine, cSun, cHover, cRule, cPick, cToast, cDeep = t.line, t.sun, t.hover, t.rule, t.pick, t.toast, t.deep
	wellColour.R, wellColour.G, wellColour.B = uint8(cDeep>>16), uint8(cDeep>>8), uint8(cDeep)
	if a.baseScale > 0 {
		if s := a.baseScale * []float64{1, 1.15, 1.3}[a.Set.TextSize]; s != a.Scale {
			a.Scale = s
			a.F = Fonts(s)
		}
	}
	a.games, a.gamesAt = nil, time.Time{} // game pictures were prepared on the old well colour
}
