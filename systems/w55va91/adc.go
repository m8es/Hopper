package w55va91

import (
	"fmt"
	"strconv"
	"strings"
)

// The ADC at 0xFFF85000 serves the touch panel and the battery (driver
// "w55va91-ts", interrupt 9, shared). Found from the kernel's driver:
//
//	+0x00 control: bit 23 pen-down interrupt enable, bit 21 start conversion,
//	      bit 20 pen-down flag, bit 18 conversion done, bit 17 conversion
//	      interrupt enable, bits 15-14 mode (2 touch X/Y, 0 one channel,
//	      3 wait for the pen), bits 11-9 channel (7 battery). The two flags
//	      are cleared by writing 0 and kept by writing 1.
//	+0x04 bit 0: pen down now.
//	+0x0C, +0x10: results, 10 bits (X and Y, or the channel in +0x0C).
//
// The driver turns X round (screen x = 480 - X*480/1024) and scales Y by
// 272/1024. A conversion finishes at once.
const (
	adcReg = 0xfff85000
	IRQADC = 9

	adcWTEn   = 1 << 23
	adcStart  = 1 << 21
	adcWTFlag = 1 << 20
	adcDone   = 1 << 18
	adcIntEn  = 1 << 17
	adcFlags  = adcWTFlag | adcDone

	// BatteryLevel is what the battery channel reads: fresh batteries.
	BatteryLevel = 0x3a0
	// IXLLevel is what the iXL's battery and light channels read: fresh
	// batteries in a bright room.
	IXLLevel = 0x1a0
)

type adc struct {
	m      *Machine
	ctl    uint32
	x, y   uint32 // results
	r8     uint32
	pen    bool
	px, py uint32 // pen position, in the panel's own 10-bit units
}

func (a *adc) mode() uint32 { return a.ctl >> 14 & 3 }

func (a *adc) irq() bool {
	return a.ctl&adcWTFlag != 0 && a.ctl&adcWTEn != 0 || a.ctl&adcDone != 0 && a.ctl&adcIntEn != 0
}

func (a *adc) read(r uint32) uint32 {
	switch r {
	case 0x00:
		return a.ctl
	case 0x04:
		if a.pen {
			return 1
		}
		return 0
	case 0x08:
		return a.r8
	case 0x0c:
		return a.x
	case 0x10:
		return a.y
	}
	a.m.note("R", adcReg+r, 0)
	return 0
}

func (a *adc) write(r, v uint32) {
	switch r {
	case 0x00:
		a.ctl = v&^adcFlags | a.ctl&v&adcFlags
		a.convert()
		if a.m.Debug != nil {
			fmt.Fprintf(a.m.Debug, "[adc] %.3f W ctl=%08x now %08x pen=%v\n", float64(a.m.NowNS)/1e9, v, a.ctl, a.pen)
		}
	case 0x08:
		a.r8 = v
	default:
		a.m.note("W", adcReg+r, v)
	}
	a.m.aic.update()
}

// convert runs a conversion if one has been asked for, and notices the pen.
func (a *adc) convert() {
	switch {
	case a.mode() == 2 || a.ctl&adcStart != 0 && a.mode() != 3:
		if a.mode() == 2 {
			a.x, a.y = a.px, a.py
			if IXL && a.pen {
				a.x, a.y = a.shaky(a.x, 0), a.shaky(a.y, 1)
			}
		} else if a.ctl>>9&7 == 7 {
			a.x = BatteryLevel
		} else if IXL {
			// channels 2 and 3: the iXL's battery and its light sensor
			// (the System Manager shuts down below 372, and turns the
			// backlight fully up above 415)
			a.x = IXLLevel
		} else {
			a.x = 0
		}
		a.ctl = a.ctl&^adcStart | adcDone
	case a.mode() == 3 && a.pen && a.ctl&adcWTEn != 0:
		a.ctl |= adcWTFlag
	}
}

// shaky is a reading with a real panel's noise, half a pixel either way.
// The iXL needs it. Linux passes only changes on and the touch library waits
// for a second reading, so a finger held perfectly still would not be noticed
// until it is lifted, nor one put down twice in the same row or column.
func (a *adc) shaky(v uint32, k uint64) uint32 {
	n := (a.m.NowNS/1000 + k) * 0x9e3779b97f4a7c15 >> 62
	return uint32(min(max(int(v)+int(n)-2, 0), 1023))
}

// Touch puts the pen on the screen at (x, y), in screen pixels, or lifts it.
func (m *Machine) Touch(x, y int, down bool) {
	a := &m.adc
	w, h := Panel.W, Panel.H
	if x < 0 {
		x = 0
	} else if x >= w {
		x = w - 1
	}
	if y < 0 {
		y = 0
	} else if y >= h {
		y = h - 1
	}
	a.px = uint32((w - x) * 1024 / w)
	if a.px > 1023 {
		a.px = 1023
	}
	a.py = uint32((2*y + 1) * 1024 / (2 * h))
	if Panel.TouchFlipY {
		ex, ey := float64(x)+0.5, float64(y)+0.5
		if c := TouchCalib; c[6] != 0 {
			// undo the calibration the menu program applies:
			// screen = (c2 + c0*ex + c1*ey)/c6, (c5 + c3*ex + c4*ey)/c6
			bx := (float64(x)+0.5)*float64(c[6]) - float64(c[2])
			by := (float64(y)+0.5)*float64(c[6]) - float64(c[5])
			det := float64(c[0])*float64(c[4]) - float64(c[1])*float64(c[3])
			if det != 0 {
				ex = (bx*float64(c[4]) - by*float64(c[1])) / det
				ey = (by*float64(c[0]) - bx*float64(c[3])) / det
			}
		}
		a.px = rawTouch(float64(w)-ex, w)
		a.py = rawTouch(float64(h)-ey, h)
	}
	a.pen = down
	if down {
		a.convert()
	}
	a.m.aic.update()
}

// TouchCalib is the touch calibration the console's software applies (tslib's
// pointercal: seven numbers), which Hopper undoes so a touch lands where it
// was made; all zero for none. Only the iXL's menu program uses its own.
var TouchCalib [7]int64

// rawTouch is the 10-bit reading whose driver value (v*n/1024) is v.
func rawTouch(v float64, n int) uint32 {
	r := int(v*1024/float64(n) + 0.5)
	if r < 0 {
		r = 0
	} else if r > 1023 {
		r = 1023
	}
	return uint32(r)
}

// ParseCalib reads a tslib pointercal file; all zero if it is not one.
func ParseCalib(s string) [7]int64 {
	var c [7]int64
	f := strings.FieldsFunc(s, func(r rune) bool { return !(r == '-' || r >= '0' && r <= '9') })
	if len(f) < 7 {
		return c
	}
	for i := range c {
		v, err := strconv.ParseInt(f[i], 10, 64)
		if err != nil {
			return [7]int64{}
		}
		c[i] = v
	}
	return c
}
