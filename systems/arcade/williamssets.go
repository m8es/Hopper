package arcade

// The sets of Williams' first video board, by the names the arcade ROM set
// lists give them. The address decoding PROMs, which nothing here reads,
// are left out. A name in a list is the chip's; program chips are 4 KB.

func wmSet(name, title, year string, kind int, roms []ROM) {
	register(&Set{Name: name, Title: title, Year: year, Maker: "Williams", ROMs: roms, Board: "Williams 6809",
		New: func(rs Regions, _ uint32) (Game, error) { return newWilliams(rs, kind), nil }})
}

// wmROMs lays out chips of 4 KB: nine over the picture, from 0000, then
// those from D000 (E000 on Sinistar) to the end, then the sound's.
func wmROMs(banked, fixed []string, sound string, size int) []ROM {
	var l []ROM
	for i, n := range banked {
		l = append(l, ROM{Name: n, Size: 0x1000, Region: "banks", Offset: i << 12})
	}
	for i, n := range fixed {
		l = append(l, ROM{Name: n, Size: 0x1000, Region: "maincpu", Offset: (3 - len(fixed) + i) << 12})
	}
	return append(l, ROM{Name: sound, Size: size, Region: "soundcpu", Offset: 0x5000 - size})
}

func init() {
	wmSet("defender", "Defender (Red label)", "1980", wmDefender, []ROM{
		{Name: "defend.1", Size: 0x800, Region: "maincpu"},
		{Name: "defend.4", Size: 0x800, Region: "maincpu", Offset: 0x800},
		{Name: "defend.2", Size: 0x1000, Region: "maincpu", Offset: 0x1000},
		{Name: "defend.3", Size: 0x1000, Region: "maincpu", Offset: 0x2000},
		{Name: "defend.9", Size: 0x800, Region: "banks"},
		{Name: "defend.12", Size: 0x800, Region: "banks", Offset: 0x800},
		{Name: "defend.8", Size: 0x800, Region: "banks", Offset: 0x1000},
		{Name: "defend.11", Size: 0x800, Region: "banks", Offset: 0x1800},
		{Name: "defend.7", Size: 0x800, Region: "banks", Offset: 0x2000},
		{Name: "defend.10", Size: 0x800, Region: "banks", Offset: 0x2800},
		{Name: "defend.6", Size: 0x800, Region: "banks", Offset: 0x6000},
		{Name: "defend.snd", Size: 0x800, Region: "soundcpu", Offset: 0x4800},
	})
	wmSet("stargate", "Stargate", "1981", wmStargate, wmROMs(
		[]string{"01", "02", "03", "04", "05", "06", "07", "08", "09"},
		[]string{"10", "11", "12"}, "sg.snd", 0x800))
	wmSet("joust", "Joust (White/Green label)", "1982", wmJoust, wmROMs(
		[]string{"3006-13.1b", "3006-14.2b", "3006-15.3b", "3006-16.4b", "3006-17.5b", "3006-18.6b", "3006-19.7b", "3006-20.8b", "3006-21.9b"},
		[]string{"3006-22.10b", "3006-23.11b", "3006-24.12b"}, "joust.snd", 0x1000))
	wmSet("robotron", "Robotron: 2084 (Solid Blue label)", "1982", wmRobotron, wmROMs(
		[]string{"robotron.sb1", "robotron.sb2", "robotron.sb3", "robotron.sb4", "robotron.sb5", "robotron.sb6", "robotron.sb7", "robotron.sb8", "robotron.sb9"},
		[]string{"robotron.sba", "robotron.sbb", "robotron.sbc"}, "robotron.snd", 0x1000))
	wmSet("bubbles", "Bubbles", "1982", wmBubbles, wmROMs(
		[]string{"bubbles.1b", "bubbles.2b", "bubbles.3b", "bubbles.4b", "bubbles.5b", "bubbles.6b", "bubbles.7b", "bubbles.8b", "bubbles.9b"},
		[]string{"bubbles.10b", "bubbles.11b", "bubbles.12b"}, "bubbles.snd", 0x1000))
	wmSet("sinistar", "Sinistar (revision 3)", "1982", wmSinistar, append(wmROMs(
		[]string{"sinistar.01", "sinistar.02", "sinistar.03", "sinistar.04", "sinistar.05", "sinistar.06", "sinistar.07", "sinistar.08", "sinistar.09"},
		[]string{"sinistar.10", "sinistar.11"}, "sinistar.snd", 0x1000),
		ROM{Name: "speech.ic7", Size: 0x1000, Region: "soundcpu"},
		ROM{Name: "speech.ic5", Size: 0x1000, Region: "soundcpu", Offset: 0x1000},
		ROM{Name: "speech.ic6", Size: 0x1000, Region: "soundcpu", Offset: 0x2000},
		ROM{Name: "speech.ic4", Size: 0x1000, Region: "soundcpu", Offset: 0x3000}))
	sets["sinistar"].Rotate = 90
}
