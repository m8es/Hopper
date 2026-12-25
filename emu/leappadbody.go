package emu

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"
)

// The LeapPad Original itself, drawn around the book: the sky-blue body,
// the recessed tray the book lies in, the clip that holds the book's spine,
// the lime-green speaker, cartridge slot, power button and the pen resting
// in its groove with its cord. It is drawn once, in code (shapes measured
// from the console, no photograph), and kept.

const (
	padW, padH = 1760, 1250 // the picture Hopper draws: the console with the open book

	trayL, trayT, trayR, trayB = 58, 86, padW - 250, padH - 56 // the tray the book lies in
)

// Places on the console's right-hand side.
var (
	padSpeaker = struct{ x, y, r float64 }{padW - 125, 205, 84}
	padPower   = struct{ x, y, r float64 }{padW - 125, 1135, 38}
)

var (
	bodyOnce   sync.Once
	bodyImg    *image.RGBA // the console without a book
	bodyLit    *image.RGBA // the speaker area, lit (while the book speaks)
	bodyLitR   image.Rectangle
	bodyGroove *image.RGBA // the groove without its pen (while the pen is in use)
)

func padBody() (*image.RGBA, *image.RGBA, image.Rectangle) {
	bodyOnce.Do(func() {
		bodyImg = drawPadBody()
		bodyLitR = image.Rect(int(padSpeaker.x-padSpeaker.r-14), int(padSpeaker.y-padSpeaker.r-14),
			int(padSpeaker.x+padSpeaker.r+14), int(padSpeaker.y+padSpeaker.r+14))
		bodyLit = image.NewRGBA(bodyLitR)
		draw.Draw(bodyLit, bodyLitR, bodyImg, bodyLitR.Min, draw.Src)
		drawSpeaker(bodyLit, true)
	})
	return bodyImg, bodyLit, bodyLitR
}

// paint blends col (straight alpha a, 0..1) over dst at (x, y).
func paint(dst *image.RGBA, x, y int, col [3]float64, a float64) {
	if a <= 0 || !(image.Point{x, y}).In(dst.Rect) {
		return
	}
	if a > 1 {
		a = 1
	}
	o := dst.PixOffset(x, y)
	for k := 0; k < 3; k++ {
		v := float64(dst.Pix[o+k])*(1-a) + col[k]*a
		dst.Pix[o+k] = uint8(math.Max(0, math.Min(255, v+0.5)))
	}
	dst.Pix[o+3] = 255
}

// shape paints every pixel of box where sd (a signed distance: negative
// inside) says the shape is, with edges softened over soft pixels, coloured
// by col (which may shade by position and depth).
func shape(dst *image.RGBA, box image.Rectangle, soft float64, sd func(x, y float64) float64, col func(x, y, d float64) ([3]float64, float64)) {
	box = box.Intersect(dst.Rect)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			d := sd(fx, fy)
			cov := 0.5 - d/soft
			if cov <= 0 {
				continue
			}
			c, a := col(fx, fy, d)
			paint(dst, x, y, c, a*math.Min(cov, 1))
		}
	}
}

// rrect is the signed distance to a rounded rectangle.
func rrect(x0, y0, x1, y1, r float64) func(x, y float64) float64 {
	cx, cy, hw, hh := (x0+x1)/2, (y0+y1)/2, (x1-x0)/2, (y1-y0)/2
	return func(x, y float64) float64 {
		qx, qy := math.Abs(x-cx)-(hw-r), math.Abs(y-cy)-(hh-r)
		out := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
		return out + math.Min(math.Max(qx, qy), 0) - r
	}
}

func circle(cx, cy, r float64) func(x, y float64) float64 {
	return func(x, y float64) float64 { return math.Hypot(x-cx, y-cy) - r }
}

func boxOf(x0, y0, x1, y1, pad float64) image.Rectangle {
	return image.Rect(int(x0-pad), int(y0-pad), int(x1+pad)+1, int(y1+pad)+1)
}

func flat(c [3]float64) func(x, y, d float64) ([3]float64, float64) {
	return func(x, y, d float64) ([3]float64, float64) { return c, 1 }
}

func mix(a, b [3]float64, t float64) [3]float64 {
	t = math.Max(0, math.Min(1, t))
	return [3]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

func scale3(c [3]float64, f float64) [3]float64 { return [3]float64{c[0] * f, c[1] * f, c[2] * f} }

var (
	padTable   = [3]float64{36, 40, 48}
	padBlueTop = [3]float64{98, 182, 228}
	padBlueBot = [3]float64{50, 138, 196}
	padBlueRim = [3]float64{26, 92, 142}
	padTrayCol = [3]float64{44, 128, 184}
	padLime    = [3]float64{178, 206, 46}
	padLimeDk  = [3]float64{118, 146, 24}
)

func drawPadBody() *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, padW, padH))
	draw.Draw(dst, dst.Rect, image.NewUniform(color.RGBA{uint8(padTable[0]), uint8(padTable[1]), uint8(padTable[2]), 255}), image.Point{}, draw.Src)
	const bx0, by0, bx1, by1, br = 10.0, 30.0, padW - 10.0, padH - 12.0, 74.0
	all := boxOf(0, 0, padW, padH, 0)
	// shadow on the table
	shape(dst, all, 46, rrect(bx0+4, by0+16, bx1-4, by1+8, br), func(x, y, d float64) ([3]float64, float64) {
		return [3]float64{0, 0, 0}, 0.55
	})
	// the body: a dark rim, then the moulding, lighter at the top, with a
	// bevel that catches the light along its upper edge
	shape(dst, all, 1.5, rrect(bx0, by0, bx1, by1, br), flat(padBlueRim))
	shape(dst, all, 1.5, rrect(bx0+5, by0+4, bx1-5, by1-7, br-5), func(x, y, d float64) ([3]float64, float64) {
		c := mix(padBlueTop, padBlueBot, (y-by0)/(by1-by0))
		if d > -14 { // the rounded edge
			t := (d + 14) / 14
			c = mix(c, scale3(c, 1.12+0.1*(1-y/padH)), t*math.Max(0, 1-(y-by0)/(by1-by0)*1.6))
		}
		return c, 1
	})
	// a faint gloss across the upper body
	shape(dst, all, 60, rrect(bx0+40, by0+10, bx1-40, by0+90, 40), func(x, y, d float64) ([3]float64, float64) {
		return [3]float64{255, 255, 255}, 0.10
	})
	// the raised lip around the tray, then the tray itself, sunk in: darker
	// towards its upper and left walls, where the lip throws its shadow
	const tl, tt, tr, tb = trayL, trayT, trayR, trayB
	shape(dst, all, 2, rrect(tl-16, tt-16, tr+16, tb+16, 40), func(x, y, d float64) ([3]float64, float64) {
		return mix(scale3(padBlueTop, 1.06), padBlueBot, (y-tt)/(tb-tt)), 1
	})
	shape(dst, all, 1.5, rrect(tl, tt, tr, tb, 28), func(x, y, d float64) ([3]float64, float64) {
		c := mix(scale3(padTrayCol, 1.06), scale3(padTrayCol, 0.92), (y-tt)/(tb-tt))
		wall := math.Max(0, 1+d/26) // 1 at the wall, 0 26 px in
		top := math.Max(0, 1-(y-tt)/40) + math.Max(0, 1-(x-tl)/40)
		c = scale3(c, 1-0.30*wall*wall-0.12*math.Min(top, 1))
		return c, 1
	})
	// screw holes and small moulded dots along the lip, as on the console
	for _, p := range [][2]float64{{tl - 2, tt + 120}, {tl - 2, tb - 120}, {(tl + tr) / 2, tb + 4}, {tr + 2, tt + 120}, {tr + 2, tb - 120}} {
		shape(dst, boxOf(p[0], p[1], p[0], p[1], 10), 1.5, circle(p[0], p[1], 5), flat(scale3(padBlueRim, 1.2)))
	}
	// the right-hand side: speaker, cartridge slot, pen groove, power
	drawSpeaker(dst, false)
	// cartridge slot: a lime crescent on the right edge with the slot's mouth
	inBody := rrect(bx0+14, by0+14, bx1-14, by1-14, br-14)
	shape(dst, all, 1.5, func(x, y float64) float64 {
		return math.Max(math.Hypot(x-(padW+70), y-640)-150, inBody(x, y))
	}, func(x, y, d float64) ([3]float64, float64) {
		return mix(scale3(padLime, 1.08), padLimeDk, (y-490)/300), 1
	})
	shape(dst, boxOf(padW-60, 540, padW-20, 740, 4), 1.5, rrect(padW-50, 560, padW-38, 720, 6), flat([3]float64{40, 46, 30}))
	// pen groove and the pen resting in it, its cord looping to the body
	gx := float64(trayR) + 70
	shape(dst, boxOf(gx-30, 360, gx+30, 1060, 4), 2, rrect(gx-27, 366, gx+27, 1054, 27), func(x, y, d float64) ([3]float64, float64) {
		return scale3(padBlueBot, 0.80-0.15*math.Max(0, 1+d/10)), 1
	})
	bodyGroove = image.NewRGBA(image.Rect(int(gx)-30, 340, padW-50, 1060))
	draw.Draw(bodyGroove, bodyGroove.Rect, dst, bodyGroove.Rect.Min, draw.Src)
	drawRestingPen(dst, gx)
	// power button
	shape(dst, all, 1.5, circle(padPower.x, padPower.y+3, padPower.r+6), flat(scale3(padBlueRim, 1.1)))
	shape(dst, all, 1.5, circle(padPower.x, padPower.y, padPower.r), func(x, y, d float64) ([3]float64, float64) {
		return mix(scale3(padLime, 1.1), padLimeDk, (y-padPower.y+padPower.r)/(2*padPower.r)), 1
	})
	// the power symbol on it
	shape(dst, boxOf(padPower.x-20, padPower.y-24, padPower.x+20, padPower.y+20, 2), 1.5, func(x, y float64) float64 {
		ring := math.Abs(math.Hypot(x-padPower.x, y-padPower.y)-15) - 3
		gap := -(math.Abs(x-padPower.x) - 7) // cut the top of the ring
		if y < padPower.y-4 {
			ring = math.Max(ring, -gap)
		}
		bar := math.Max(math.Abs(x-padPower.x)-3, math.Abs(y-(padPower.y-12))-10)
		return math.Min(ring, bar)
	}, flat(scale3(padLimeDk, 0.7)))
	return dst
}

// drawSpeaker paints the speaker grille: concentric lime grooves; lit, it
// glows a little brighter (the book is speaking).
func drawSpeaker(dst *image.RGBA, lit bool) {
	s := padSpeaker
	all := dst.Rect
	shape(dst, all, 1.5, circle(s.x, s.y+4, s.r+8), flat(scale3(padBlueRim, 1.1)))
	shape(dst, all, 1.5, circle(s.x, s.y, s.r), func(x, y, d float64) ([3]float64, float64) {
		rr := math.Hypot(x-s.x, y-s.y)
		c := mix(scale3(padLime, 1.08), padLimeDk, (y-s.y+s.r)/(2*s.r)*0.8)
		if lit {
			c = mix(c, [3]float64{236, 250, 150}, 0.45*(1-rr/s.r))
		}
		// grooves every 11 px, a light edge on each
		ph := math.Mod(rr, 11) / 11
		if rr > 12 {
			c = scale3(c, 0.80+0.25*math.Abs(ph-0.5)*2)
		}
		return c, 1
	})
}

// drawRestingPen paints the pen lying in its groove: a lime body, a darker
// grip, a purple tip at the bottom, and the cord rising from its top end in
// a loop to the console.
func drawRestingPen(dst *image.RGBA, gx float64) {
	all := dst.Rect
	// cord: a smooth curve from the pen's end up to the body beside the speaker
	p0, p1, p2 := [2]float64{gx, 400}, [2]float64{gx + 10, 320}, [2]float64{padW - 70, 470}
	for i := 0; i <= 160; i++ {
		t := float64(i) / 160
		x := (1-t)*(1-t)*p0[0] + 2*(1-t)*t*p1[0] + t*t*p2[0]
		y := (1-t)*(1-t)*p0[1] + 2*(1-t)*t*p1[1] + t*t*p2[1]
		shape(dst, boxOf(x, y, x, y, 8), 1.5, circle(x, y, 4.5), flat([3]float64{120, 142, 36}))
	}
	// body
	shape(dst, all, 1.5, rrect(gx-17, 398, gx+17, 960, 17), func(x, y, d float64) ([3]float64, float64) {
		f := 1.12 - 0.35*math.Abs(x-gx+5)/17 // round, lit from the left
		return scale3(padLime, f), 1
	})
	// grip
	shape(dst, all, 1.5, rrect(gx-18, 820, gx+18, 960, 17), func(x, y, d float64) ([3]float64, float64) {
		return scale3(padLimeDk, 1.1-0.35*math.Abs(x-gx+5)/18), 1
	})
	// tip
	shape(dst, all, 1.5, func(x, y float64) float64 {
		w := 15 * (1 - (y-955)/60)
		return math.Max(math.Abs(x-gx)-w, math.Max(955-y, y-1012))
	}, flat([3]float64{120, 60, 150}))
}

// drawPadClip paints the clip that holds the book's spine in the tray, over
// the top of the book.
func drawPadClip(dst *image.RGBA) {
	cx := float64(trayL+trayR) / 2
	all := dst.Rect
	shape(dst, all, 30, rrect(cx-58, trayT-36, cx+58, trayT+54, 26), func(x, y, d float64) ([3]float64, float64) {
		return [3]float64{0, 0, 0}, 0.45
	})
	shape(dst, all, 1.5, rrect(cx-52, trayT-40, cx+52, trayT+40, 24), func(x, y, d float64) ([3]float64, float64) {
		c := mix(padBlueTop, padBlueBot, (y-trayT+40)/80)
		if d > -8 {
			c = scale3(c, 1.1)
		}
		return c, 1
	})
	shape(dst, all, 1.5, rrect(cx-30, trayT-14, cx+30, trayT+14, 12), flat(scale3(padBlueBot, 0.85)))
}

// trayRect is the tray the book lies in.
func trayRect() image.Rectangle { return image.Rect(trayL, trayT, trayR, trayB) }

// onPowerButton reports whether (x, y) of the picture is on the power button.
func onPowerButton(x, y int) bool {
	return math.Hypot(float64(x)-padPower.x, float64(y)-padPower.y) <= padPower.r+4
}
