package gb

// The Game Boy Camera's cartridge: 128 KB of RAM, where the pictures are,
// and the sensor's registers in place of a RAM bank from 0x10 on. Register
// 0's lowest bit starts an exposure and stays set while it lasts; the
// picture is then in the RAM's first bank from 0x100 on, as 14 rows of 16
// tiles.

const camW, camH = 128, 112

func (m *Machine) camBusy() bool { return m.Clock < m.CamEnd }

func (m *Machine) camRead(a uint16) byte {
	if m.RAMBank&0x10 != 0 {
		if a&0x7F != 0 { // only the first can be read
			return 0
		}
		v := m.Cam[0] & 6
		if m.camBusy() {
			v |= 1
		}
		return v
	}
	if m.camBusy() { // the sensor has the RAM
		return 0
	}
	return m.RAM[m.ramAt(a)] // readable even when closed
}

func (m *Machine) camWrite(a uint16, v byte) {
	r := int(a & 0x7F)
	if r >= len(m.Cam) {
		return
	}
	m.Cam[r] = v
	if r == 0 && v&1 != 0 && !m.camBusy() {
		m.camShoot()
		exposure := uint64(m.Cam[2])<<8 | uint64(m.Cam[3])
		m.CamEnd = m.Clock + (32446+exposure*16)*4
		if m.Cam[1]&0x80 == 0 {
			m.CamEnd += 512 * 4
		}
	}
}

// camShoot takes the picture: what is seen, brightened by the exposure
// time and the gain, its edges sharpened as asked, and then made into four
// shades by the game's own table of thresholds.
func (m *Machine) camShoot() {
	var pix [camW * camH]uint32
	seen := m.Camera != nil && m.Camera(camW, camH, pix[:])
	var light [camW * camH]float64
	exposure := float64(uint16(m.Cam[2])<<8|uint16(m.Cam[3])) / 0x0300
	for i, p := range pix {
		l := float64(p>>16&255)*0.299 + float64(p>>8&255)*0.587 + float64(p&255)*0.114
		if !seen { // nothing to look at: soft rings
			x, y := i%camW-camW/2, i/camW-camH/2
			l = float64(255 - min(255, (x*x+y*y)/8&0x1FF))
		}
		light[i] = (l*exposure - 128) / 8 // the sensor gives a small part of the thresholds' range
	}
	edge := [8]float64{0.5, 0.75, 1, 1.25, 2, 3, 4, 5}[m.Cam[4]>>4&7]
	sharp := m.Cam[1]&0xE0 == 0xE0 // both ways
	at := func(x, y int) float64 { return light[min(max(y, 0), camH-1)*camW+min(max(x, 0), camW-1)] }
	out := m.RAM[0x100 : 0x100+camW*camH/4]
	clear(out)
	for y := 0; y < camH; y++ {
		for x := 0; x < camW; x++ {
			l := at(x, y)
			if sharp {
				l += (4*l - at(x-1, y) - at(x+1, y) - at(x, y-1) - at(x, y+1)) * edge
			}
			if m.Cam[4]&8 != 0 {
				l = -l
			}
			v := byte(min(max(l+128, 0), 255))
			t := m.Cam[6+(y&3*4+x&3)*3:]
			var c byte
			switch {
			case v < t[0]:
				c = 3
			case v < t[1]:
				c = 2
			case v < t[2]:
				c = 1
			}
			i := (y>>3*16+x>>3)*16 + y&7*2
			out[i] |= c & 1 << (7 - x&7)
			out[i+1] |= c >> 1 << (7 - x&7)
		}
	}
	m.RAMDirty = true
}
