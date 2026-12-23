package arcade

// The Model 3's JTAG test access port: bit-banged by the PowerPC through
// the system registers, and daisy-chained through the video board's
// Real3D chips and 3D-RAMs (IEEE 1149.1). The games read the chips' ID
// codes through it to know the board, and set the chips' mode words.

type jtagDev struct {
	asic bool
	id   uint32
	ir   uint8
	sr   []bool // the shift register, bit 0 first out
	mode uint32 // mode word (ASICs)
}

func (d *jtagDev) load(v uint64, n int) {
	d.sr = d.sr[:0]
	for i := 0; i < n; i++ {
		d.sr = append(d.sr, v>>i&1 != 0)
	}
}

func (d *jtagDev) value() uint64 {
	var v uint64
	for i := len(d.sr) - 1; i >= 0; i-- {
		v <<= 1
		if d.sr[i] {
			v |= 1
		}
	}
	return v
}

func (d *jtagDev) reset() {
	if d.asic {
		d.ir = 3 // IDCODE
		d.load(uint64(d.id), 32)
	} else {
		d.ir = 15 // BYPASS
		d.load(0, 1)
	}
}

func (d *jtagDev) captureDR() {
	if !d.asic {
		d.load(0, 1)
		return
	}
	switch d.ir {
	case 3:
		d.load(uint64(d.id), 32)
	case 8:
		d.load(uint64(d.mode), 32)
	default:
		d.load(0, 1)
	}
}

func (d *jtagDev) captureIR() {
	if d.asic {
		d.load(1, 5)
	} else {
		d.load(9, 4)
	}
}

func (d *jtagDev) updateDR() {
	if d.asic && d.ir == 8 {
		d.mode = uint32(d.value())
	}
}

func (d *jtagDev) updateIR() { d.ir = uint8(d.value()) }

// shift moves tdi in at the far end and returns the bit shifted out.
func (d *jtagDev) shift(tdi bool) bool {
	if len(d.sr) == 0 {
		return tdi
	}
	out := d.sr[0]
	copy(d.sr, d.sr[1:])
	d.sr[len(d.sr)-1] = tdi
	return out
}

// TAP controller states.
const (
	tapReset = iota
	tapIdle
	tapSelDR
	tapCapDR
	tapShiftDR
	tapExit1DR
	tapPauseDR
	tapExit2DR
	tapUpdDR
	tapSelIR
	tapCapIR
	tapShiftIR
	tapExit1IR
	tapPauseIR
	tapExit2IR
	tapUpdIR
)

// tapNext[state][tms] is the next state.
var tapNext = [16][2]int{
	tapReset:   {tapIdle, tapReset},
	tapIdle:    {tapIdle, tapSelDR},
	tapSelDR:   {tapCapDR, tapSelIR},
	tapCapDR:   {tapShiftDR, tapExit1DR},
	tapShiftDR: {tapShiftDR, tapExit1DR},
	tapExit1DR: {tapPauseDR, tapUpdDR},
	tapPauseDR: {tapPauseDR, tapExit2DR},
	tapExit2DR: {tapShiftDR, tapUpdDR},
	tapUpdDR:   {tapIdle, tapSelDR},
	tapSelIR:   {tapCapIR, tapReset},
	tapCapIR:   {tapShiftIR, tapExit1IR},
	tapShiftIR: {tapShiftIR, tapExit1IR},
	tapExit1IR: {tapPauseIR, tapUpdIR},
	tapPauseIR: {tapPauseIR, tapExit2IR},
	tapExit2IR: {tapShiftIR, tapUpdIR},
	tapUpdIR:   {tapIdle, tapSelDR},
}

type jtag struct {
	devs  []*jtagDev // from TDI to TDO
	state int
	tdo   bool
	tck   bool
}

// newJTAGStep21 builds the Step 2.1 video board's chain: Jupiter,
// Mercury, Venus, Earth, 3D-RAM, Mars, Mars, three 3D-RAMs, Earth,
// 3D-RAM, Mars, Mars and three 3D-RAMs (published chip ID codes).
func newJTAGStep21() *jtag {
	a := func(id uint32) *jtagDev { return &jtagDev{asic: true, id: id} }
	r := func() *jtagDev { return &jtagDev{} }
	j := &jtag{devs: []*jtagDev{
		a(0x516C7057), a(0x416C3057), a(0x316C4057), a(0x516C5057), r(),
		a(0x316C6057), a(0x316C6057), r(), r(), r(), a(0x516C5057), r(),
		a(0x316C6057), a(0x316C6057), r(), r(), r(),
	}}
	for _, d := range j.devs {
		d.reset()
	}
	return j
}

// newJTAGStep1 builds a Step 1.x video board's chain: Jupiter, Mercury,
// Venus, Earth, a 3D-RAM, two Mars and three 3D-RAMs, with the chip
// revisions of Step 1.0 or 1.5.
func newJTAGStep1(step byte) *jtag {
	ids := [5]uint32{0x116C7057, 0x216C3057, 0x116C4057, 0x216C5057, 0x116C6057}
	if step == 0x15 {
		ids = [5]uint32{0x316C7057, 0x316C3057, 0x216C4057, 0x316C5057, 0x216C6057}
	}
	a := func(id uint32) *jtagDev { return &jtagDev{asic: true, id: id} }
	r := func() *jtagDev { return &jtagDev{} }
	j := &jtag{devs: []*jtagDev{
		a(ids[0]), a(ids[1]), a(ids[2]), a(ids[3]), r(), a(ids[4]), a(ids[4]), r(), r(), r(),
	}}
	for _, d := range j.devs {
		d.reset()
	}
	return j
}

// write is the system register's TAP lines: TCK bit 6, TDI bit 5, TMS bit 2.
func (j *jtag) write(v uint8) {
	tck := v&0x40 != 0
	tms := v&0x04 != 0
	tdi := v&0x20 != 0
	if tck && !j.tck {
		j.rising(tms, tdi)
		j.falling()
	}
	j.tck = tck
}

func (j *jtag) rising(tms, tdi bool) {
	switch j.state {
	case tapReset:
		for _, d := range j.devs {
			d.reset()
		}
	case tapCapDR:
		for _, d := range j.devs {
			d.captureDR()
		}
	case tapCapIR:
		for _, d := range j.devs {
			d.captureIR()
		}
	case tapShiftDR, tapShiftIR:
		for _, d := range j.devs {
			tdi = d.shift(tdi)
		}
	}
	t := 0
	if tms {
		t = 1
	}
	j.state = tapNext[j.state][t]
}

func (j *jtag) falling() {
	switch j.state {
	case tapShiftDR, tapShiftIR:
		last := j.devs[len(j.devs)-1]
		j.tdo = len(last.sr) > 0 && last.sr[0]
	case tapUpdDR:
		for _, d := range j.devs {
			d.updateDR()
		}
	case tapUpdIR:
		for _, d := range j.devs {
			d.updateIR()
		}
	}
}
