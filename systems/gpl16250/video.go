package gpl16250

import "math"

// Screen size.
const (
	W = 320
	H = 240
)

// Video is the GPL16250 picture processor and the LCD scan-out.
type Video struct {
	Pixels     []uint32 // ARGB, W*H
	effectLUT  [0x8000]uint32
	effectFade uint16
	effectSat  uint16
}

func newVideo() *Video {
	return &Video{Pixels: make([]uint32, W*H), effectFade: 0xffff, effectSat: 0xffff}
}

func rgb555ToARGB(v uint16) uint32 {
	r5, g5, b5 := uint32(v>>10&0x1f), uint32(v>>5&0x1f), uint32(v&0x1f)
	return 0xff000000 | (r5<<3|r5>>2)<<16 | (g5<<3|g5>>2)<<8 | (b5<<3 | b5>>2)
}

func rgb565ToARGB(v uint16) uint32 {
	r5, g6, b5 := uint32(v>>11&0x1f), uint32(v>>5&0x3f), uint32(v&0x1f)
	return 0xff000000 | (r5<<3|r5>>2)<<16 | (g6<<2|g6>>4)<<8 | (b5<<3 | b5>>2)
}

func argbToRGB555(v uint32) uint16 {
	return uint16((v>>19&0x1f)<<10 | (v>>11&0x1f)<<5 | v>>3&0x1f)
}

func argbToRGB565(v uint32) uint16 {
	return uint16((v>>19&0x1f)<<11 | (v>>10&0x3f)<<5 | v>>3&0x1f)
}

func globalBlendAlpha(b *Bus) uint8 { return [4]uint8{8, 16, 24, 32}[b.mm(0x702a)&3] }

func blendRGB555(bottom, top uint16, alpha uint8) uint16 {
	if bottom&0x8000 != 0 {
		return top
	}
	a := uint32(alpha)
	mix := func(x, y uint16) uint16 { return uint16(((32-a)*uint32(x) + a*uint32(y)) >> 5) }
	return mix(bottom>>10&31, top>>10&31)<<10 | mix(bottom>>5&31, top>>5&31)<<5 | mix(bottom&31, top&31)
}

func (v *Video) updateEffectLUT(b *Bus) {
	fade := b.mm(0x7030)
	sat := b.mm(0x703c) & 0x00ff
	if fade == v.effectFade && sat == v.effectSat {
		return
	}
	v.effectFade, v.effectSat = fade, sat
	scale := float64(0xff-int(sat)) / float64(0xff-0x20)
	for value := range v.effectLUT {
		raw := rgb555ToARGB(uint16(value))
		r, g, bl := float64(raw>>16&0xff), float64(raw>>8&0xff), float64(raw&0xff)
		luma := float64(float64(r*0.299)+float64(g*0.587)) + float64(bl*0.114)
		adjust := func(ch float64) uint32 {
			s := ch
			if sat != 0x20 {
				s = luma + float64((ch-luma)*scale)
			}
			f := int(math.Floor(s)) - int(fade)
			if f < 0 {
				f = 0
			}
			if f > 255 {
				f = 255
			}
			return uint32(f)
		}
		v.effectLUT[value] = 0xff000000 | adjust(r)<<16 | adjust(g)<<8 | adjust(bl)
	}
}

func tilePaletteBase(attr uint16, bpp uint32) uint32 {
	off := uint32(attr&0x0f00) >> 4
	off >>= bpp
	off <<= bpp
	return off
}

func signedSpriteCoord(raw uint16) int {
	v := int(raw & 0x03ff)
	if v&0x0200 != 0 {
		return v - 0x400
	}
	return v
}

func vcompLogicalScanline(b *Bus, scanline uint32) (uint32, bool) {
	currentline := 0
	step := int(b.mm(0x701e) & 0xff)
	if step&0x80 != 0 {
		step -= 0x100
	}
	inc := int(b.mm(0x701c)) << 4
	counter := 0
	offset := uint32(b.mm(0x701d))
	if inc == 0 && step == 0 {
		if scanline < offset {
			return 0, false
		}
		l := scanline - offset
		return l, l < H
	}
	var logical uint32
	for i := uint32(0); i <= scanline; i++ {
		visible := false
		if i >= offset && currentline >= 0 && currentline < H {
			logical = uint32(currentline)
			visible = true
		}
		counter += inc
		for counter >= 0x20<<4 {
			currentline++
			inc += step
			counter -= 0x20 << 4
		}
		if i == scanline {
			return logical, visible
		}
	}
	return logical, false
}

// wrapMask is the x wrap of a line: 512 pixels, or 1024 in hi-res.
func wrapMask(line []uint16) int {
	if len(line) > W {
		return 0x3ff
	}
	return 0x1ff
}

func drawTileStrip(b *Bus, line []uint16, gfxbase, tile, tileScanline uint32, drawx int,
	tileW, tileH, bpp, bitsPerRow, wordsPerTile uint32, flipX, flipY bool,
	palOff uint32, blend bool, alpha uint8, wrapX bool) {
	var yflip uint32
	if flipY {
		yflip = tileH - 1
	}
	src := gfxbase + wordsPerTile*tile + bitsPerRow*(tileScanline^yflip)
	var bitsv, nbits uint32
	px, end, dir := 0, int(tileW), 1
	if flipX {
		px, end, dir = int(tileW)-1, -1, -1
	}
	for ; px != end; px += dir {
		bitsv <<= bpp
		if nbits < bpp {
			w := b.dmaRead(src)
			src++
			w = w<<8 | w>>8
			bitsv |= uint32(w) << (bpp - nbits)
			nbits += 16
		}
		nbits -= bpp
		ci := bitsv >> 16
		bitsv &= 0xffff
		ux := drawx + px
		x := uint32(ux)
		if wrapX {
			x &= uint32(wrapMask(line))
		}
		if (!wrapX && ux < 0) || x >= uint32(len(line)) {
			continue
		}
		rgb := b.Palette[(palOff+ci)&0x0fff]
		if rgb&0x8000 != 0 {
			continue
		}
		if blend {
			line[x] = blendRGB555(line[x], rgb, alpha)
		} else {
			line[x] = rgb
		}
	}
}

func drawDirectBitmapStrip(b *Bus, line []uint16, source, tileScanline uint32, drawx int, tileW, tileH uint32, flipX, flipY bool) {
	var yflip uint32
	if flipY {
		yflip = tileH - 1
	}
	source += (tileScanline ^ yflip) * tileW
	px, end, dir := 0, int(tileW), 1
	if flipX {
		px, end, dir = int(tileW)-1, -1, -1
	}
	for ; px != end; px += dir {
		x := uint32(drawx+px) & uint32(wrapMask(line))
		c := b.dmaRead(source)
		source++
		if x < uint32(len(line)) && c&0x8000 == 0 {
			line[x] = c
		}
	}
}

func drawLinemap(b *Bus, line []uint16, y int, gfxbase uint32, scrollReg, attrReg, ctrlReg, tilemapReg, attrmapReg uint32) {
	attr, ctrl := b.mm(attrReg), b.mm(ctrlReg)
	tilemap, palmap := uint32(b.mm(tilemapReg)), uint32(b.mm(attrmapReg))
	yscroll := uint32(b.mm(scrollReg + 1))
	lineMask := uint32(0xff)
	if len(line) > W { // 640x480: 480 lines
		lineMask = 0x1ff
	}
	realline := (uint32(y) + yscroll) & lineMask
	tile := uint32(b.Read(tilemap + realline))
	pal := b.Read(palmap + realline/2)
	if y&1 != 0 {
		pal >>= 8
	} else {
		pal &= 0xff
	}
	src := gfxbase + tile + uint32(pal)<<16
	if tile == 0 && pal == 0 {
		// no line table (Star Wars leaves it empty for a whole-screen
		// bitmap): the lines follow one another from gfxbase
		bppA := (uint32(attr&3) + 1) << 1
		if ctrl&0x0080 != 0 {
			bppA = 16
		}
		src = gfxbase + realline*uint32(len(line))*bppA/16
	}
	if ctrl&0x0080 != 0 {
		for x := uint32(0); x < uint32(len(line)); x++ {
			if d := b.dmaRead(src + x); d&0x8000 == 0 {
				line[x] = d & 0x7fff
			}
		}
		return
	}
	bpp := (uint32(attr&3) + 1) << 1
	palOff := tilePaletteBase(attr, bpp)
	var bitsv, nbits uint32
	for x := 0; x < len(line); x++ {
		bitsv <<= bpp
		if nbits < bpp {
			w := b.dmaRead(src)
			src++
			w = w<<8 | w>>8
			bitsv |= uint32(w) << (bpp - nbits)
			nbits += 16
		}
		nbits -= bpp
		ci := bitsv >> 16
		bitsv &= 0xffff
		if rgb := b.Palette[(palOff+ci)&0x0fff]; rgb&0x8000 == 0 {
			line[x] = rgb
		}
	}
}

func drawPage(b *Bus, line []uint16, priority, y int, baseLSB, baseMSB, scrollReg, attrReg, ctrlReg, tilemapReg, attrmapReg uint32) {
	attr, ctrl := b.mm(attrReg), b.mm(ctrlReg)
	if ctrl&0x0008 == 0 || int((attr>>12)&3) != priority {
		return
	}
	ppu := b.mm(0x707f)
	var gfxbase uint32
	if ppu&0x0040 != 0 {
		gfxbase = uint32(b.mm(baseMSB)&0x07ff)<<16 | uint32(b.mm(baseLSB))
	} else {
		gfxbase = uint32(b.mm(baseLSB)) * 0x40
	}
	if ctrl&0x0001 != 0 {
		drawLinemap(b, line, y, gfxbase, scrollReg, attrReg, ctrlReg, tilemapReg, attrmapReg)
		return
	}
	logical := uint32(y)
	if ctrl&0x0040 != 0 {
		var ok bool
		if logical, ok = vcompLogicalScanline(b, uint32(y)); !ok {
			return
		}
	}
	xscroll := uint32(b.mm(scrollReg))
	yscroll := uint32(b.mm(scrollReg + 1))
	tilemap := uint32(b.mm(tilemapReg))
	attrmap := uint32(b.mm(attrmapReg))
	tileW := uint32(8) << ((attr >> 4) & 3)
	tileH := uint32(8) << ((attr >> 6) & 3)
	bpp := (uint32(attr&3) + 1) << 1
	totalW, screenW := uint32(512), uint32(len(line))
	if attr&0x8000 != 0 {
		totalW = 1024
	}
	tileCountX := totalW / tileW
	ymaskBase := uint32(0x100)
	if attr&0x8000 != 0 {
		ymaskBase = 0x200
	}
	if attr&0x4000 != 0 {
		ymaskBase <<= 1
	}
	ymask := ymaskBase - 1
	// layers 2 and 3 don't wrap down past the map's bottom; a negative y
	// scroll wraps up to its bottom rows, where a game that scrolls up
	// keeps the rows coming into view (Jake and the Never Land Pirates
	// scrolls its foreground to -32 and keeps the upper platforms there)
	extendedText := scrollReg == 0x7000 || scrollReg == 0x7008
	if v := int(logical) + int(int16(yscroll)); extendedText && v > int(ymask) {
		return
	}
	bitmapY := (logical + yscroll) & ymask
	y0 := bitmapY / tileH
	tileScanline := bitmapY % tileH
	bitsPerRow := bpp * tileW / 16
	wordsPerTile := bitsPerRow * tileH
	if ppu&0x0004 != 0 {
		wordsPerTile = 8
	}
	endpos := (screenW + tileW) / tileW
	realx := int(xscroll)
	if ctrl&0x0010 != 0 {
		realx += int(int16(b.RowScroll[logical&0xff]))
	}
	upperTiles := realx >> (uint((attr>>4)&3) + 3)
	alpha := globalBlendAlpha(b)

	for x0 := uint32(0); x0 < endpos; x0++ {
		realx0 := uint32(int(x0)+upperTiles) & (tileCountX - 1)
		tileAddr := realx0 + tileCountX*y0
		var tile uint32
		if ctrl&0x0004 != 0 {
			tile = uint32(b.Read(tilemap))
		} else {
			tile = uint32(b.Read(tilemap + tileAddr))
		}
		readEx := func() uint16 {
			var ex uint16
			if ctrl&0x0004 != 0 {
				ex = b.Read(attrmap)
			} else {
				ex = b.Read(attrmap + tileAddr/2)
			}
			if realx0&1 != 0 {
				return ex >> 8
			}
			return ex & 0xff
		}
		drawx := int(x0*tileW) - (realx & int(tileW-1))
		if ctrl&0x0080 != 0 {
			src := tile | uint32(readEx())<<16
			if src != 0 || ppu&0x0002 == 0 {
				drawDirectBitmapStrip(b, line, src, tileScanline, drawx, tileW, tileH, attr&4 != 0, attr&8 != 0)
			}
			continue
		}
		if tile == 0 && ppu&0x0002 != 0 {
			continue
		}
		tattr, tctrl := attr, ctrl
		if ppu&0x0004 != 0 {
			tile |= uint32(readEx()&0xff) << 16
		} else if tctrl&0x0002 == 0 {
			ex := readEx()
			tattr = tattr&^0x000c | (ex>>2)&0x000c
			tattr = tattr&^0x0f00 | (ex<<8)&0x0f00
			tctrl = tctrl&^0x0100 | (ex<<2)&0x0100
		}
		if tile == 0 && ppu&0x0002 != 0 {
			continue
		}
		palOff := tilePaletteBase(tattr, bpp)
		if b.mm(baseMSB)&0x8000 != 0 {
			palOff |= 0x200
		}
		drawTileStrip(b, line, gfxbase, tile, tileScanline, drawx, tileW, tileH, bpp, bitsPerRow, wordsPerTile,
			tattr&4 != 0, tattr&8 != 0, palOff, tctrl&0x0100 != 0, alpha, true)
	}
}

func drawSprites(b *Bus, line []uint16, priority, y int) {
	extra := b.mm(0x7042)
	if extra&1 == 0 {
		return
	}
	ppu := b.mm(0x707f)
	var gfxbase uint32
	if ppu&0x0040 != 0 {
		gfxbase = uint32(b.mm(0x702d)&0x07ff)<<16 | uint32(b.mm(0x7022))
	} else {
		gfxbase = uint32(b.mm(0x7022)) * 0x40
	}
	limit := uint32(extra>>8) & 0xff
	if limit == 0 {
		limit = 0x100
	}
	for n := uint32(0); n < limit; n++ {
		base := n * 4
		tile := uint32(b.Sprites[base])
		if tile == 0 {
			continue
		}
		sx := signedSpriteCoord(b.Sprites[base+1])
		sy := signedSpriteCoord(b.Sprites[base+2])
		attr := b.Sprites[base+3]
		if int((attr>>12)&3) != priority {
			continue
		}
		tileH := uint32(8) << ((attr >> 6) & 3)
		tileW := uint32(8) << ((attr >> 4) & 3)
		if extra&0x0002 == 0 {
			halfH := 256 / 2
			if len(line) > W {
				halfH = 480 / 2
			}
			sx = (len(line)/2 + sx) - int(tileW/2)
			sy = (halfH - sy) - int(tileH/2)
		}
		if y < sy || y > sy+int(tileH)-1 {
			continue
		}
		scan := y - sy
		var ext uint16
		if ppu&0x0200 != 0 {
			ext = b.Sprites[base+0x400]
		} else {
			ext = b.Sprites[base/4+0x400]
		}
		tile |= uint32(ext&0xff) << 16
		if extra&0x0010 == 0 {
			tile &= 0xffff
		}
		bpp := (uint32(attr&3) + 1) << 1
		bitsPerRow := bpp * tileW / 16
		wordsPerTile := bitsPerRow * tileH
		palOff := tilePaletteBase(attr, bpp)
		if b.mm(0x703a)&1 != 0 {
			palOff |= 0x100
		}
		if attr&0x8000 != 0 {
			palOff |= 0x200
		}
		if extra&0x0010 != 0 {
			wordsPerTile = 8
		}
		alpha := globalBlendAlpha(b)
		if extra&0x0004 != 0 {
			alpha = uint8(((ext >> 8) & 0x3f) >> 1)
		}
		flipX, flipY := attr&4 != 0, attr&8 != 0
		if ppu&0x0200 != 0 {
			// virtual 3D sprites (SPR25D): these bits are not flips (the TV
			// games set both on every sprite)
			flipX, flipY = false, false
		}
		drawTileStrip(b, line, gfxbase, tile, uint32(scan), sx, tileW, tileH, bpp, bitsPerRow, wordsPerTile,
			flipX, flipY, palOff, attr&0x4000 != 0, alpha, false)
	}
}

var pageRegs = [4][7]uint32{
	{0x7020, 0x702b, 0x7010, 0x7012, 0x7013, 0x7014, 0x7015},
	{0x7021, 0x702c, 0x7016, 0x7018, 0x7019, 0x701a, 0x701b},
	{0x7023, 0x702e, 0x7000, 0x7004, 0x7005, 0x7006, 0x7007},
	{0x7024, 0x702f, 0x7008, 0x700c, 0x700d, 0x700e, 0x700f},
}

func (v *Video) renderPPU(b *Bus, preserve bool) bool {
	anyLayer := (b.mm(0x7005)|b.mm(0x700d)|b.mm(0x7013)|b.mm(0x7019))&0x0008 != 0
	anySprite := b.mm(0x7042)&1 != 0
	if !anyLayer && !anySprite {
		return false
	}
	v.updateEffectLUT(b)
	if b.TV != 0 && hiRes(b) {
		v.renderHiRes(b)
		return true
	}
	var line [W]uint16
	for y := 0; y < H; y++ {
		if preserve {
			for x := 0; x < W; x++ {
				line[x] = argbToRGB555(v.Pixels[y*W+x])
			}
		} else {
			line = [W]uint16{}
		}
		drawLine(b, line[:], y)
		for x := 0; x < W; x++ {
			v.Pixels[y*W+x] = v.effectLUT[line[x]&0x7fff]
		}
	}
	return true
}

// drawLine draws picture line y (of a line of 320 pixels, or 640 in
// hi-res): the four layers and the sprites, by priority.
func drawLine(b *Bus, line []uint16, y int) {
	bottomUp := b.mm(0x707f)&0x0008 != 0
	for pri := 0; pri < 4; pri++ {
		draw := func(l int) {
			r := pageRegs[l]
			drawPage(b, line, pri, y, r[0], r[1], r[2], r[3], r[4], r[5], r[6])
		}
		if bottomUp {
			for l := 0; l < 4; l++ {
				draw(l)
			}
		} else {
			for l := 3; l >= 0; l-- {
				draw(l)
			}
		}
		drawSprites(b, line, pri, y)
	}
}

// hiRes reports a 640x480 picture: VGA_EN, bit 4 of 0x707f (the TV games
// draw at that size; a layer's bit 15 only makes its map 1024 wide).
func hiRes(b *Bus) bool {
	return b.mm(0x707f)&0x0010 != 0
}

// renderHiRes draws a 640x480 picture and shrinks it to the 320x240 one,
// each pixel the average of the four it covers.
func (v *Video) renderHiRes(b *Bus) {
	var l0, l1 [2 * W]uint16
	for y := 0; y < H; y++ {
		l0, l1 = [2 * W]uint16{}, [2 * W]uint16{}
		drawLine(b, l0[:], 2*y)
		drawLine(b, l1[:], 2*y+1)
		for x := 0; x < W; x++ {
			var r, g, bl uint32
			for _, c := range [4]uint32{v.effectLUT[l0[2*x]&0x7fff], v.effectLUT[l0[2*x+1]&0x7fff], v.effectLUT[l1[2*x]&0x7fff], v.effectLUT[l1[2*x+1]&0x7fff]} {
				r += c >> 16 & 0xff
				g += c >> 8 & 0xff
				bl += c & 0xff
			}
			v.Pixels[y*W+x] = 0xff000000 | (r/4)<<16 | (g/4)<<8 | bl/4
		}
	}
}

func ppuFrameAddr(low, high uint16) uint32 {
	return uint32(low&0xfff0) | (uint32(high)&0x07ff)<<16
}

func plausibleFrame(a uint32) bool { return a != 0 && !(a >= mmioBase && a <= mmioEnd) }

func (v *Video) renderPPUToFramebuffer(b *Bus) bool {
	fbi := ppuFrameAddr(b.mm(0x7078), b.mm(0x7079))
	fbo := ppuFrameAddr(b.mm(0x707a), b.mm(0x707b))
	pfbo, pfbi := plausibleFrame(fbo), plausibleFrame(fbi)
	src, dst := fbo, fbi
	if pfbi {
		src = fbi
	}
	if pfbo {
		dst = fbo
	}
	b.PPUGoPending = false
	b.PPUGoDueCycles = 0
	b.setMM(0x707c, 0x8000)
	if !pfbo && !pfbi {
		return false
	}
	if in := b.dmaSpan(src, W*H); in != nil {
		for i, w := range in {
			v.Pixels[i] = rgb565ToARGB(w)
		}
	} else {
		for i := uint32(0); i < W*H; i++ {
			v.Pixels[i] = rgb565ToARGB(b.dmaRead(src + i))
		}
	}
	rendered := v.renderPPU(b, true)
	rgb565 := b.mm(0x707f)&0x0100 == 0
	if out := b.dmaSpan(dst, W*H); out != nil {
		px := v.Pixels[:len(out)]
		if rgb565 {
			for i, p := range px {
				out[i] = argbToRGB565(p)
			}
		} else {
			for i, p := range px {
				out[i] = argbToRGB555(p)
			}
		}
	} else {
		for i := uint32(0); i < W*H; i++ {
			if rgb565 {
				b.dmaWrite(dst+i, argbToRGB565(v.Pixels[i]))
			} else {
				b.dmaWrite(dst+i, argbToRGB555(v.Pixels[i]))
			}
		}
	}
	b.lastPPUFramebufferBase = dst
	b.PPUFramebufferValid = true
	return rendered
}

// Compose builds the picture the LCD shows now into v.Pixels. It reports
// false when the frame should be left as it was.
func (v *Video) Compose(b *Bus, c *CPU, allowLatched bool) bool {
	ppu := b.mm(0x707f)
	frameBase := ppu&0x0080 != 0
	fbi := ppuFrameAddr(b.mm(0x7078), b.mm(0x7079))
	fbo := ppuFrameAddr(b.mm(0x707a), b.mm(0x707b))
	pfbi, pfbo := plausibleFrame(fbi), plausibleFrame(fbo)
	var latched uint32
	if allowLatched && b.lastFramebufferValid {
		latched = b.lastFramebufferBase
	}
	if b.mbaAppActive && c.EnableIRQ == 0 && c.EnableFIQ == 0 {
		return false
	}
	rendered := !frameBase && v.renderPPU(b, false)
	switch {
	case !frameBase && rendered:
	case frameBase && pfbi:
		for i := uint32(0); i < W*H; i++ {
			v.Pixels[i] = rgb565ToARGB(b.dmaRead(fbi + i))
		}
		b.lastFramebufferBase = fbi
		b.lastFramebufferValid = true
	case latched != 0:
		for i := uint32(0); i < W*H; i++ {
			v.Pixels[i] = rgb565ToARGB(b.dmaRead(latched + i))
		}
	case !rendered:
		for i := uint32(0); i < W*H; i++ {
			if pfbo {
				v.Pixels[i] = rgb565ToARGB(b.dmaRead(fbo + i))
			} else {
				v.Pixels[i] = 0xff000000
			}
		}
	}
	return true
}
