package arcade

// The sets of Namco's Galaga board, by the names the arcade ROM set lists
// give them. A chip that older lists name otherwise has both names. The
// timing PROMs, which nothing here reads, are left out.

func init() {
	galSet(&Set{Name: "bosco", Title: "Bosconian - Star Destroyer (version 5)", Year: "1981", Maker: "Namco", Dips: 0x8FF7}, galBosco,
		galROMs0, galROMs1, galROMs2)
	galSet(&Set{Name: "bosco3", Title: "Bosconian - Star Destroyer (version 3)", Year: "1981", Maker: "Namco", Parent: "bosco", Dips: 0x8FF7}, galBosco,
		galROMs3, galROMs1, galROMs2)
	galSet(&Set{Name: "bosco1", Title: "Bosconian - Star Destroyer (version 1, newer)", Year: "1981", Maker: "Namco", Parent: "bosco", Dips: 0x8FF7}, galBosco,
		galROMs4, galROMs1, galROMs2)
	galSet(&Set{Name: "bosco1o", Title: "Bosconian - Star Destroyer (version 1, older)", Year: "1981", Maker: "Namco", Parent: "bosco", Dips: 0x8FF7}, galBosco,
		galROMs5, galROMs1, galROMs2)
	galSet(&Set{Name: "boscomd", Title: "Bosconian - Star Destroyer (Midway, new version)", Year: "1981", Maker: "Namco (Midway license)", Parent: "bosco", Dips: 0x8FEF}, galBosco,
		galROMs6, galROMs7, galROMs8)
	galSet(&Set{Name: "boscomdo", Title: "Bosconian - Star Destroyer (Midway, old version)", Year: "1981", Maker: "Namco (Midway license)", Parent: "bosco", Dips: 0x8FEF}, galBosco,
		galROMs9, galROMs7, galROMs8)
	galSet(&Set{Name: "galaga", Title: "Galaga (Namco rev. B)", Year: "1981", Maker: "Namco", Dips: 0x97F7}, galGalaga,
		galROMs10, galROMs11, galROMs12)
	galSet(&Set{Name: "galagao", Title: "Galaga (Namco)", Year: "1981", Maker: "Namco", Parent: "galaga", Dips: 0x97F7}, galGalaga,
		galROMs13, galROMs14, galROMs12)
	galSet(&Set{Name: "galagamw", Title: "Galaga (Midway set 1)", Year: "1981", Maker: "Namco (Midway license)", Parent: "galaga", Dips: 0x97F7}, galGalaga,
		galROMs15, galROMs16, galROMs12)
	galSet(&Set{Name: "galagamk", Title: "Galaga (Midway set 2)", Year: "1981", Maker: "Namco (Midway license)", Parent: "galaga", Dips: 0x97F7}, galGalaga,
		galROMs17, galROMs14, galROMs12)
	galSet(&Set{Name: "galagamf", Title: "Galaga (Midway set 1 with fast shoot hack)", Year: "1981", Maker: "Namco (Midway license)", Parent: "galaga", Dips: 0x97F7}, galGalaga,
		galROMs18, galROMs16, galROMs12)
	galSet(&Set{Name: "xevious", Title: "Xevious (Namco)", Year: "1982", Maker: "Namco", Dips: 0xFFFF}, galXevious,
		galROMs19, galROMs20, galROMs21)
	galSet(&Set{Name: "xeviousa", Title: "Xevious (Atari, harder)", Year: "1982", Maker: "Namco (Atari license)", Parent: "xevious", Dips: 0xFFFF}, galXevious,
		galROMs22, galROMs20, galROMs21)
	galSet(&Set{Name: "xeviousb", Title: "Xevious (Atari)", Year: "1982", Maker: "Namco (Atari license)", Parent: "xevious", Dips: 0xFFFF}, galXevious,
		galROMs23, galROMs20, galROMs21)
	galSet(&Set{Name: "xeviousc", Title: "Xevious (Atari, Namco PCB)", Year: "1982", Maker: "Namco (Atari license)", Parent: "xevious", Dips: 0xFFFF}, galXevious,
		galROMs24, galROMs20, galROMs21)
	galSet(&Set{Name: "sxevious", Title: "Super Xevious", Year: "1984", Maker: "Namco", Parent: "xevious", Dips: 0x7FFF}, galXevious,
		galROMs25, galROMs20, galROMs26)
	galSet(&Set{Name: "sxeviousj", Title: "Super Xevious (Japan)", Year: "1984", Maker: "Namco", Parent: "xevious", Dips: 0x7FFF}, galXevious,
		galROMs27, galROMs20, galROMs26)
	galSet(&Set{Name: "digdug", Title: "Dig Dug (rev 2)", Year: "1982", Maker: "Namco", Dips: 0x2499}, galDigDug,
		galROMs28, galROMs29, galROMs30)
	galSet(&Set{Name: "digdug1", Title: "Dig Dug (rev 1)", Year: "1982", Maker: "Namco", Parent: "digdug", Dips: 0x2499}, galDigDug,
		galROMs31, galROMs29, galROMs30)
	galSet(&Set{Name: "digdugat", Title: "Dig Dug (Atari, rev 2)", Year: "1982", Maker: "Namco (Atari license)", Parent: "digdug", Dips: 0x2499}, galDigDug,
		galROMs32, galROMs33, galROMs30)
	galSet(&Set{Name: "digdugat1", Title: "Dig Dug (Atari, rev 1)", Year: "1982", Maker: "Namco (Atari license)", Parent: "digdug", Dips: 0x2499}, galDigDug,
		galROMs34, galROMs33, galROMs30)
	galSet(&Set{Name: "digsid", Title: "Dig Dug (manufactured by Sidam)", Year: "1982", Maker: "Namco (Sidam license)", Parent: "digdug", Dips: 0x2499}, galDigDug,
		galROMs35, galROMs36, galROMs30)
}

var galROMs0 = []ROM{
	{"bos5_1.3p", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"bos5_2.3m", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"bos5_3.2m", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"bos5_4.2l", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"bos5_5.3f", 0x1000, "sub", 0x0, 0, 0, false},
	{"bos5_6.3j", 0x1000, "sub", 0x1000, 0, 0, false},
	{"bos1_7.2c|bos1_7.3e|2900.3e", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs1 = []ROM{
	{"bos1_14.5d|5300.5d", 0x1000, "gfx1", 0x0, 0, 0, false},
	{"bos1_13.5e|5200.5e", 0x1000, "gfx2", 0x0, 0, 0, false},
	{"bos1-4.2r|prom.2d", 0x100, "gfx3", 0x0, 0, 0, false},
}

var galROMs2 = []ROM{
	{"bos1-6.6b|bosco.6b", 0x20, "proms", 0x0, 0, 0, false},
	{"bos1-5.4m|bosco.4m", 0x100, "proms", 0x20, 0, 0, false},
	{"bos1-1.1d|prom.1d", 0x100, "namco", 0x0, 0, 0, false},
	{"bos1_9.5n|4900.5n", 0x1000, "52xx", 0x0, 0, 0, false},
	{"bos1_10.5m|5000.5m", 0x1000, "52xx", 0x1000, 0, 0, false},
	{"bos1_11.5k|5100.5l", 0x1000, "52xx", 0x2000, 0, 0, false},
}

var galROMs3 = []ROM{
	{"bos3_1.3n", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"bos1_2.3m", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"bos1_3.3l", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"bos1_4b.3k", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"bos1_5c.3j", 0x1000, "sub", 0x0, 0, 0, false},
	{"bos3_6.3h", 0x1000, "sub", 0x1000, 0, 0, false},
	{"bos1_7.3e|2900.3e", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs4 = []ROM{
	{"bos1_1.3n", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"bos1_2.3m", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"bos1_3.3l", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"bos1_4b.3k", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"bos1_5c.3j", 0x1000, "sub", 0x0, 0, 0, false},
	{"bos1_6.3h|2800.3h", 0x1000, "sub", 0x1000, 0, 0, false},
	{"bos1_7.3e|2900.3e", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs5 = []ROM{
	{"bos1_1.3n", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"bos1_2.3m", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"bos1_3.3l", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"bos1_4.3k", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"bos1_5b.3j", 0x1000, "sub", 0x0, 0, 0, false},
	{"bos1_6.3h|2800.3h", 0x1000, "sub", 0x1000, 0, 0, false},
	{"bos1_7.3e|2900.3e", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs6 = []ROM{
	{"3n", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"3m", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"3l", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"3k", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"3j", 0x1000, "sub", 0x0, 0, 0, false},
	{"3h", 0x1000, "sub", 0x1000, 0, 0, false},
	{"2900.3e|bos1_7.3e", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs7 = []ROM{
	{"5300.5d|bos1_14.5d", 0x1000, "gfx1", 0x0, 0, 0, false},
	{"5200.5e|bos1_13.5e", 0x1000, "gfx2", 0x0, 0, 0, false},
	{"prom.2d|bos1-4.2r", 0x100, "gfx3", 0x0, 0, 0, false},
}

var galROMs8 = []ROM{
	{"bosco.6b|bos1-6.6b", 0x20, "proms", 0x0, 0, 0, false},
	{"bosco.4m|bos1-5.4m", 0x100, "proms", 0x20, 0, 0, false},
	{"prom.1d|bos1-1.1d", 0x100, "namco", 0x0, 0, 0, false},
	{"4900.5n|bos1_9.5n", 0x1000, "52xx", 0x0, 0, 0, false},
	{"5000.5m|bos1_10.5m", 0x1000, "52xx", 0x1000, 0, 0, false},
	{"5100.5l|bos1_11.5k", 0x1000, "52xx", 0x2000, 0, 0, false},
}

var galROMs9 = []ROM{
	{"2300.3n", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"2400.3m", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"2500.3l", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"2600.3k", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"2700.3j", 0x1000, "sub", 0x0, 0, 0, false},
	{"2800.3h|bos1_6.3h", 0x1000, "sub", 0x1000, 0, 0, false},
	{"2900.3e|bos1_7.3e", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs10 = []ROM{
	{"gg1_1b.3p", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"gg1_2b.3m", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"gg1_3.2m|gg1-3.2m|gallag.3", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"gg1_4b.2l", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"gg1_5b.3f", 0x1000, "sub", 0x0, 0, 0, false},
	{"gg1_7b.2c|gg1-7b.2c", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs11 = []ROM{
	{"gg1_9.4l|gg1-9.4l|2600j.bin", 0x1000, "gfx1", 0x0, 0, 0, false},
	{"gg1_11.4d|gg1-11.4d|2800l.bin|gallag.a", 0x1000, "gfx2", 0x0, 0, 0, false},
	{"gg1_10.4f|gg1-10.4f|2700k.bin|gallag.9", 0x1000, "gfx2", 0x1000, 0, 0, false},
}

var galROMs12 = []ROM{
	{"prom-5.5n", 0x20, "proms", 0x0, 0, 0, false},
	{"prom-4.2n", 0x100, "proms", 0x20, 0, 0, false},
	{"prom-3.1c", 0x100, "proms", 0x120, 0, 0, false},
	{"prom-1.1d", 0x100, "namco", 0x0, 0, 0, false},
}

var galROMs13 = []ROM{
	{"gg1-1.3p|gallag.1", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"gg1-2.3m", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"gg1-3.2m|gg1_3.2m|gallag.3", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"gg1-4.2l|gallag.4", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"gg1-5.3f|gallag.5", 0x1000, "sub", 0x0, 0, 0, false},
	{"gg1-7.2c|gallag.7", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs14 = []ROM{
	{"gg1-9.4l|gg1_9.4l|2600j.bin", 0x1000, "gfx1", 0x0, 0, 0, false},
	{"gg1-11.4d|gg1_11.4d|2800l.bin|gallag.a", 0x1000, "gfx2", 0x0, 0, 0, false},
	{"gg1-10.4f|gg1_10.4f|2700k.bin|gallag.9", 0x1000, "gfx2", 0x1000, 0, 0, false},
}

var galROMs15 = []ROM{
	{"3200a.bin", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"3300b.bin", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"3400c.bin", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"3500d.bin", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"3600e.bin", 0x1000, "sub", 0x0, 0, 0, false},
	{"3700g.bin", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs16 = []ROM{
	{"2600j.bin|gg1_9.4l|gg1-9.4l", 0x1000, "gfx1", 0x0, 0, 0, false},
	{"2800l.bin|gg1_11.4d|gg1-11.4d|gallag.a", 0x1000, "gfx2", 0x0, 0, 0, false},
	{"2700k.bin|gg1_10.4f|gg1-10.4f|gallag.9", 0x1000, "gfx2", 0x1000, 0, 0, false},
}

var galROMs17 = []ROM{
	{"mk2-1", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"mk2-2", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"3400c.bin", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"mk2-4", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"gg1-5.3f|gallag.5", 0x1000, "sub", 0x0, 0, 0, false},
	{"gg1-7b.2c|gg1_7b.2c", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs18 = []ROM{
	{"3200a.bin", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"3300b.bin", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"3400c.bin", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"3500d.bin", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"3600fast.bin", 0x1000, "sub", 0x0, 0, 0, false},
	{"3700g.bin", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs19 = []ROM{
	{"xvi_1.3p", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"xvi_2.3m", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"xvi_3.2m", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"xvi_4.2l", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"xvi_5.3f", 0x1000, "sub", 0x0, 0, 0, false},
	{"xvi_6.3j", 0x1000, "sub", 0x1000, 0, 0, false},
	{"xvi_7.2c", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs20 = []ROM{
	{"xvi_12.3b", 0x1000, "gfx1", 0x0, 0, 0, false},
	{"xvi_13.3c", 0x1000, "gfx2", 0x0, 0, 0, false},
	{"xvi_14.3d", 0x1000, "gfx2", 0x1000, 0, 0, false},
	{"xvi_15.4m", 0x2000, "gfx3", 0x0, 0, 0, false},
	{"xvi_17.4p", 0x2000, "gfx3", 0x2000, 0, 0, false},
	{"xvi_16.4n", 0x1000, "gfx3", 0x4000, 0, 0, false},
	{"xvi_18.4r", 0x2000, "gfx3", 0x5000, 0, 0, false},
	{"xvi_9.2a", 0x1000, "gfx4", 0x0, 0, 0, false},
	{"xvi_10.2b", 0x2000, "gfx4", 0x1000, 0, 0, false},
	{"xvi_11.2c", 0x1000, "gfx4", 0x3000, 0, 0, false},
}

var galROMs21 = []ROM{
	{"xvi-8.6a", 0x100, "proms", 0x0, 0, 0, false},
	{"xvi-9.6d", 0x100, "proms", 0x100, 0, 0, false},
	{"xvi-10.6e", 0x100, "proms", 0x200, 0, 0, false},
	{"xvi-7.4h", 0x200, "proms", 0x300, 0, 0, false},
	{"xvi-6.4f", 0x200, "proms", 0x500, 0, 0, false},
	{"xvi-4.3l", 0x200, "proms", 0x700, 0, 0, false},
	{"xvi-5.3m", 0x200, "proms", 0x900, 0, 0, false},
	{"xvi-3.1f", 0x117, "pals_vidbd", 0x0, 0, 0, false},
	{"xvi-2.7n", 0x100, "namco", 0x0, 0, 0, false},
}

var galROMs22 = []ROM{
	{"xea-1m-a.bin", 0x2000, "maincpu", 0x0, 0, 0, false},
	{"xea-1l-a.bin", 0x2000, "maincpu", 0x2000, 0, 0, false},
	{"xea-4c-a.bin", 0x2000, "sub", 0x0, 0, 0, false},
	{"xvi_7.2c", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs23 = []ROM{
	{"1m.bin", 0x2000, "maincpu", 0x0, 0, 0, false},
	{"1l.bin", 0x2000, "maincpu", 0x2000, 0, 0, false},
	{"4c.bin", 0x2000, "sub", 0x0, 0, 0, false},
	{"xvi_7.2c", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs24 = []ROM{
	{"xvi_u_.3p", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"xv_2-2.3m", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"xv_2-3.2m", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"xvi_u_.2l", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"xv2_5.3f", 0x1000, "sub", 0x0, 0, 0, false},
	{"xvi_6.3j", 0x1000, "sub", 0x1000, 0, 0, false},
	{"xvi_7.2c", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs25 = []ROM{
	{"cpu_3p.rom", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"cpu_3m.rom", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"xv3_3.2m", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"xv3_4.2l", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"xv3_5.3f", 0x1000, "sub", 0x0, 0, 0, false},
	{"xv3_6.3j", 0x1000, "sub", 0x1000, 0, 0, false},
	{"xvi_7.2c", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs26 = []ROM{
	{"xvi-8.6a", 0x100, "proms", 0x0, 0, 0, false},
	{"xvi-9.6d", 0x100, "proms", 0x100, 0, 0, false},
	{"xvi-10.6e", 0x100, "proms", 0x200, 0, 0, false},
	{"xvi-7.4h", 0x200, "proms", 0x300, 0, 0, false},
	{"xvi-6.4f", 0x200, "proms", 0x500, 0, 0, false},
	{"xvi-4.3l", 0x200, "proms", 0x700, 0, 0, false},
	{"xvi-5.3m", 0x200, "proms", 0x900, 0, 0, false},
	{"xvi-2.7n", 0x100, "namco", 0x0, 0, 0, false},
}

var galROMs27 = []ROM{
	{"xv3_1.3p", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"xv3_2.3m", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"xv3_3.2m", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"xv3_4.2l", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"xv3_5.3f", 0x1000, "sub", 0x0, 0, 0, false},
	{"xv3_6.3j", 0x1000, "sub", 0x1000, 0, 0, false},
	{"xvi_7.2c", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs28 = []ROM{
	{"dd1a.1", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"dd1a.2", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"dd1a.3", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"dd1a.4", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"dd1a.5", 0x1000, "sub", 0x0, 0, 0, false},
	{"dd1a.6", 0x1000, "sub", 0x1000, 0, 0, false},
	{"dd1.7|136007.107|digdug6.6", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs29 = []ROM{
	{"dd1.9|digdug8.8", 0x800, "gfx1", 0x0, 0, 0, false},
	{"dd1.15|136007.116|digdug14.14", 0x1000, "gfx2", 0x0, 0, 0, false},
	{"dd1.14|digdug13.13", 0x1000, "gfx2", 0x1000, 0, 0, false},
	{"dd1.13|136007.118|digdug12.12", 0x1000, "gfx2", 0x2000, 0, 0, false},
	{"dd1.12|136007.119|digdug11.11", 0x1000, "gfx2", 0x3000, 0, 0, false},
	{"dd1.11|digdug10.10", 0x1000, "gfx3", 0x0, 0, 0, false},
	{"dd1.10b|digdug9.9", 0x1000, "gfx4", 0x0, 0, 0, false},
}

var galROMs30 = []ROM{
	{"136007.113", 0x20, "proms", 0x0, 0, 0, false},
	{"136007.111", 0x100, "proms", 0x20, 0, 0, false},
	{"136007.112", 0x100, "proms", 0x120, 0, 0, false},
	{"136007.110", 0x100, "namco", 0x0, 0, 0, false},
}

var galROMs31 = []ROM{
	{"dd1.1|136007.101", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"dd1.2|136007.102", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"dd1.3|136007.103", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"dd1.4b", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"dd1.5b|digdug4.4", 0x1000, "sub", 0x0, 0, 0, false},
	{"dd1.6b", 0x1000, "sub", 0x1000, 0, 0, false},
	{"dd1.7|136007.107|digdug6.6", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs32 = []ROM{
	{"136007.201", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"136007.202", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"136007.203", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"136007.204", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"136007.205", 0x1000, "sub", 0x0, 0, 0, false},
	{"136007.206", 0x1000, "sub", 0x1000, 0, 0, false},
	{"136007.107|dd1.7|digdug6.6", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs33 = []ROM{
	{"136007.108", 0x800, "gfx1", 0x0, 0, 0, false},
	{"136007.116|dd1.15|digdug14.14", 0x1000, "gfx2", 0x0, 0, 0, false},
	{"136007.117", 0x1000, "gfx2", 0x1000, 0, 0, false},
	{"136007.118|dd1.13|digdug12.12", 0x1000, "gfx2", 0x2000, 0, 0, false},
	{"136007.119|dd1.12|digdug11.11", 0x1000, "gfx2", 0x3000, 0, 0, false},
	{"136007.115", 0x1000, "gfx3", 0x0, 0, 0, false},
	{"136007.114", 0x1000, "gfx4", 0x0, 0, 0, false},
}

var galROMs34 = []ROM{
	{"136007.101|dd1.1", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"136007.102|dd1.2", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"136007.103|dd1.3", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"136007.104", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"136007.105", 0x1000, "sub", 0x0, 0, 0, false},
	{"136007.106", 0x1000, "sub", 0x1000, 0, 0, false},
	{"136007.107|dd1.7|digdug6.6", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs35 = []ROM{
	{"digdug0.0", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"digdug1.1", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"digdug2.2", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"digdug3.3", 0x1000, "maincpu", 0x3000, 0, 0, false},
	{"digdug4.4|dd1.5b", 0x1000, "sub", 0x0, 0, 0, false},
	{"digdug5.5", 0x1000, "sub", 0x1000, 0, 0, false},
	{"digdug6.6|dd1.7|136007.107", 0x1000, "sub2", 0x0, 0, 0, false},
}

var galROMs36 = []ROM{
	{"digdug8.8|dd1.9", 0x800, "gfx1", 0x0, 0, 0, false},
	{"digdug14.14|dd1.15|136007.116", 0x1000, "gfx2", 0x0, 0, 0, false},
	{"digdug13.13|dd1.14", 0x1000, "gfx2", 0x1000, 0, 0, false},
	{"digdug12.12|dd1.13|136007.118", 0x1000, "gfx2", 0x2000, 0, 0, false},
	{"digdug11.11|dd1.12|136007.119", 0x1000, "gfx2", 0x3000, 0, 0, false},
	{"digdug10.10|dd1.11", 0x1000, "gfx3", 0x0, 0, 0, false},
	{"digdug9.9|dd1.10b", 0x1000, "gfx4", 0x0, 0, 0, false},
}
