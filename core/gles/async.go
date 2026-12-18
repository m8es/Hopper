package gles

import "sync"

// Drawing on a second core. With SetAsync(true), the triangles of a
// glDrawArrays / glDrawElements / glDrawTex call are worked out (fetched,
// transformed, lit and clipped) on the caller's thread as before, but
// filled into the buffers by a worker goroutine, in order, while the
// console's processor runs on.
//
// Each draw call's triangles go with a copy of the state the filling reads
// (the GL struct with its own small map of the switches that matter, and
// the fog colour), so calls that only change state (glEnable, glBlendFunc,
// glScissor, glBindTexture, the matrices and arrays...) need not wait for
// the worker. Calls that change what the worker reads or writes in place
// (texture pixels and settings, the buffers: clears, frame-buffer
// switches, read-backs, swaps) and every call not known to be safe wait
// for it to finish first. The pixels come out exactly as when drawn at
// once.

type rastJob struct {
	a, b, c vert
	tex     *texture
	nocull  bool // points, lines and glDrawTex are never culled
}

type rastBatch struct {
	g    *GL // the state to fill with
	jobs []rastJob
}

type rastQueue struct {
	g     *GL
	snap  bool         // this is a draw call's copy of the state, on the worker
	fog   *[4]float32  // the copy's fog colour (nil: no fog)
	cull  cullState    // the copy's face culling
	comb  combineState // the copy's texture combiner and constant colour
	on    bool         // a draw call is collecting its triangles
	cur   []rastJob    // the triangles of the draw call being made
	jobs  chan rastBatch
	spare chan []rastJob
	wg    sync.WaitGroup
}

// SetAsync turns drawing on a second core on or off.
func (g *GL) SetAsync(on bool) {
	if on == (g.aq != nil) {
		return
	}
	if !on {
		g.Flush()
		close(g.aq.jobs)
		g.aq = nil
		return
	}
	q := &rastQueue{g: g, jobs: make(chan rastBatch, 64), spare: make(chan []rastJob, 64)}
	go q.work()
	g.aq = q
}

// Async reports whether drawing goes to a second core.
func (g *GL) Async() bool { return g.aq != nil }

// Flush waits until every triangle handed to the worker is drawn. Anything
// that reads the buffers from outside the package calls it first.
func (g *GL) Flush() {
	if g.aq != nil {
		g.aq.wg.Wait()
	}
}

func (q *rastQueue) work() {
	for batch := range q.jobs {
		for i := range batch.jobs {
			j := &batch.jobs[i]
			batch.g.rastNowOpt(j.a, j.b, j.c, j.tex, j.nocull)
		}
		select {
		case q.spare <- batch.jobs[:0]:
		default:
		}
		q.wg.Done()
	}
}

// begin starts collecting a draw call's triangles; end hands them over.
func (q *rastQueue) begin() {
	q.on = true
	select {
	case q.cur = <-q.spare:
	default:
		q.cur = make([]rastJob, 0, 64)
	}
}

func (q *rastQueue) end() {
	q.on = false
	if len(q.cur) == 0 {
		return
	}
	q.wg.Add(1)
	q.jobs <- rastBatch{q.g.rastState(), q.cur}
	q.cur = nil
}

// rastCaps are the switches the filling reads.
var rastCaps = [...]uint32{0x0B44, 0x0C11, 0x0B71, 0x0BE2, 0x0BC0, 0x0B60}

// rastState copies what the filling reads, for the worker: the GL struct
// (the buffers' and textures' memory is shared; nothing changes it until
// the worker is done) with its own map of switches and the fog colour.
func (g *GL) rastState() *GL {
	s := new(GL)
	*s = *g
	s.caps = make(map[uint32]bool, len(rastCaps))
	for _, c := range rastCaps {
		if g.caps[c] {
			s.caps[c] = true
		}
	}
	q := &rastQueue{snap: true, cull: g.cullSettings(), comb: *g.combineSettings()}
	if f := g.fogColor(); f != nil {
		c := *f
		q.fog = &c
	}
	s.aq = q
	return s
}

// rastFog is the fog colour to fill with.
func (g *GL) rastFog() *[4]float32 {
	if q := g.aq; q != nil && q.snap {
		return q.fog
	}
	return g.fogColor()
}

// noWait are the calls that change only state the worker has its own copy
// of, or that it never reads: they need not wait for it.
var noWait = map[string]bool{}

func init() {
	for _, n := range []string{
		"glEnable", "glDisable", "glScissor", "glViewport", "glBlendFunc", "glAlphaFunc", "glAlphaFuncx",
		"glDepthFunc", "glDepthMask", "glTexEnvf", "glTexEnvi", "glTexEnvx", "glTexEnvfv", "glTexEnviv", "glTexEnvxv",
		"glBindTexture", "glGenTextures", "glActiveTexture", "glClientActiveTexture",
		"glEnableClientState", "glDisableClientState", "glVertexPointer", "glTexCoordPointer", "glColorPointer", "glNormalPointer",
		"glBindBuffer", "glBufferData", "glBufferSubData", "glGenBuffers",
		"glMatrixMode", "glLoadIdentity", "glLoadMatrixf", "glLoadMatrixx", "glMultMatrixf", "glMultMatrixx",
		"glPushMatrix", "glPopMatrix", "glTranslatef", "glTranslatex", "glRotatef", "glRotatex", "glScalef", "glScalex",
		"glOrthof", "glOrthox", "glFrustumf", "glFrustumx",
		"glColor4f", "glColor4x", "glColor4ub", "glNormal3f", "glNormal3x", "glMultiTexCoord4f", "glMultiTexCoord4x",
		"glClearColor", "glClearColorx", "glClearDepthf", "glClearDepthx", "glShadeModel", "glHint",
		"glGetError", "glGetIntegerv", "glGetFloatv", "glGetBooleanv", "glGetString", "glIsEnabled", "glFlush",
	} {
		noWait[n] = true
	}
}

// asyncDraws are the calls whose triangles may go to the worker.
var asyncDraws = map[string]bool{"glDrawArrays": true, "glDrawElements": true,
	"glDrawTexiOES": true, "glDrawTexsOES": true, "glDrawTexxOES": true, "glDrawTexfOES": true}
