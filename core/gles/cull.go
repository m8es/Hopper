package gles

// Face culling (glEnable(GL_CULL_FACE), glCullFace, glFrontFace). The
// settings are kept beside the GL, like fog's, so its layout (and save
// states) stays the same; a draw handed to the second core takes a copy.
// Until 17 Dec 2026 Hopper always culled back faces with counter-clockwise
// fronts, whatever the game asked for.

type cullState struct {
	mode  uint32 // GL_BACK 0x0405, GL_FRONT 0x0404, GL_FRONT_AND_BACK 0x0408
	front uint32 // GL_CCW 0x0901, GL_CW 0x0900
}

var culls = map[*GL]*cullState{}

func cullOf(g *GL) *cullState {
	c := culls[g]
	if c == nil {
		c = &cullState{mode: 0x0405, front: 0x0901}
		culls[g] = c
	}
	return c
}

// cullSettings are g's settings (the defaults if never set), without
// adding an entry.
func (g *GL) cullSettings() cullState {
	if q := g.aq; q != nil && q.snap {
		return q.cull
	}
	if c := culls[g]; c != nil {
		return *c
	}
	return cullState{mode: 0x0405, front: 0x0901}
}

// culled says whether a triangle of signed screen area area (screen y
// down) is dropped while culling is on.
func (g *GL) culled(area float32) bool {
	c := g.cullSettings()
	// screen y runs down, so a counter-clockwise triangle in GL space has
	// a negative area here
	front := area < 0
	if c.front == 0x0900 {
		front = area > 0
	}
	switch c.mode {
	case 0x0404:
		return front
	case 0x0408:
		return true
	}
	return !front
}
