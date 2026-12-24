package arcade

// The sets of Nintendo's Donkey Kong boards, by the names the arcade ROM set
// lists give them. A chip that older lists name otherwise has both names.
// The address decoding PROMs, which nothing here reads, are left out.

// dkSet registers a set of the board.
func dkSet(s *Set, board int, roms ...[]ROM) {
	for _, l := range roms {
		s.ROMs = append(s.ROMs, l...)
	}
	s.Board = "Donkey Kong"
	if board != dkMario {
		s.Rotate = 90
	}
	// These two read the coin slots the other way round.
	swap := s.Name == "mario" || s.Name == "mariof"
	s.New = func(rs Regions, dips uint32) (Game, error) {
		g := newDkong(rs, dips, board)
		g.swapCoins = swap
		return g, nil
	}
	register(s)
}

func init() {
	dkSet(&Set{Name: "radarscp", Title: "Radar Scope (TRS02, rev. D)", Year: "1980", Maker: "Nintendo", Dips: 0x80}, dkRadar,
		dkROMs0, dkROMs1, dkROMs2)
	dkSet(&Set{Name: "radarscpc", Title: "Radar Scope (TRS02, rev. C)", Year: "1980", Maker: "Nintendo", Parent: "radarscp", Dips: 0x80}, dkRadar,
		dkROMs3, dkROMs1, dkROMs2)
	dkSet(&Set{Name: "dkong", Title: "Donkey Kong (US set 1)", Year: "1981", Maker: "Nintendo of America", Dips: 0x80}, dkKong,
		dkROMs4, dkROMs5, dkROMs6)
	dkSet(&Set{Name: "dkonghrd", Title: "Donkey Kong (hard kit)", Year: "1981", Maker: "Nintendo of America", Parent: "dkong", Dips: 0x80}, dkKong,
		dkROMs7, dkROMs5, dkROMs6)
	dkSet(&Set{Name: "dkongo", Title: "Donkey Kong (US set 2)", Year: "1981", Maker: "Nintendo", Parent: "dkong", Dips: 0x80}, dkKong,
		dkROMs8, dkROMs5, dkROMs6)
	dkSet(&Set{Name: "dkongj", Title: "Donkey Kong (Japan set 1)", Year: "1981", Maker: "Nintendo", Parent: "dkong", Dips: 0x80}, dkKong,
		dkROMs9, dkROMs5, dkROMs10)
	dkSet(&Set{Name: "dkongjo", Title: "Donkey Kong (Japan set 2)", Year: "1981", Maker: "Nintendo", Parent: "dkong", Dips: 0x80}, dkKong,
		dkROMs11, dkROMs5, dkROMs10)
	dkSet(&Set{Name: "dkongjo1", Title: "Donkey Kong (Japan set 3)", Year: "1981", Maker: "Nintendo", Parent: "dkong", Dips: 0x80}, dkKong,
		dkROMs12, dkROMs5, dkROMs10)
	dkSet(&Set{Name: "dkongjr", Title: "Donkey Kong Junior (US set F-2)", Year: "1982", Maker: "Nintendo of America", Dips: 0x80}, dkJr,
		dkROMs13, dkROMs14, dkROMs15)
	dkSet(&Set{Name: "dkongjrj", Title: "Donkey Kong Jr. (Japan)", Year: "1982", Maker: "Nintendo", Parent: "dkongjr", Dips: 0x80}, dkJr,
		dkROMs16, dkROMs17, dkROMs18)
	dkSet(&Set{Name: "dkongjnrj", Title: "Donkey Kong Junior (Japan set F-1)", Year: "1982", Maker: "Nintendo", Parent: "dkongjr", Dips: 0x80}, dkJr,
		dkROMs19, dkROMs17, dkROMs20)
	dkSet(&Set{Name: "dkongjre", Title: "Donkey Kong Junior (E kit)", Year: "1982", Maker: "Nintendo of America", Parent: "dkongjr", Dips: 0x80}, dkJr,
		dkROMs21, dkROMs17, dkROMs20)
	dkSet(&Set{Name: "dkong3", Title: "Donkey Kong 3 (US)", Year: "1983", Maker: "Nintendo of America"}, dkThree,
		dkROMs22, dkROMs23, dkROMs24)
	dkSet(&Set{Name: "dkong3j", Title: "Donkey Kong 3 (Japan)", Year: "1983", Maker: "Nintendo", Parent: "dkong3"}, dkThree,
		dkROMs25, dkROMs23, dkROMs24)
	dkSet(&Set{Name: "mario", Title: "Mario Bros. (US, Revision G)", Year: "1983", Maker: "Nintendo of America"}, dkMario,
		dkROMs26, dkROMs27, dkROMs28)
	dkSet(&Set{Name: "mariof", Title: "Mario Bros. (US, Revision F)", Year: "1983", Maker: "Nintendo of America", Parent: "mario"}, dkMario,
		dkROMs29, dkROMs27, dkROMs30)
	dkSet(&Set{Name: "marioe", Title: "Mario Bros. (US, Revision E)", Year: "1983", Maker: "Nintendo of America", Parent: "mario"}, dkMario,
		dkROMs31, dkROMs27, dkROMs32)
	dkSet(&Set{Name: "marioj", Title: "Mario Bros. (Japan, Revision C)", Year: "1983", Maker: "Nintendo", Parent: "mario", Dips: 0x20}, dkMario,
		dkROMs33, dkROMs34, dkROMs35)
}

var dkROMs0 = []ROM{
	{"trs2c5fd", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"trs2c5gd", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"trs2c5hd", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"trs2c5kd", 0x1000, "maincpu", 0x3000, 0, 0, false},
}

var dkROMs1 = []ROM{
	{"trs2s3i", 0x800, "soundcpu", 0x0, 0, 0, false},
}

var dkROMs2 = []ROM{
	{"trs2v3gc", 0x800, "chars", 0x0, 0, 0, false},
	{"trs2v3hc", 0x800, "chars", 0x800, 0, 0, false},
	{"trs2v3dc", 0x800, "sprites", 0x0, 0, 0, false},
	{"trs2v3cc", 0x800, "sprites", 0x800, 0, 0, false},
	{"trs2v3bc", 0x800, "sprites", 0x1000, 0, 0, false},
	{"trs2v3ac", 0x800, "sprites", 0x1800, 0, 0, false},
	{"trs2v3ec", 0x800, "sky", 0x0, 0, 0, false},
	{"rs2-x.xxx", 0x100, "proms", 0x0, 0, 0, false},
	{"rs2-c.xxx", 0x100, "proms", 0x100, 0, 0, false},
	{"rs2-v.1hc", 0x100, "proms", 0x200, 0, 0, false},
}

var dkROMs3 = []ROM{
	{"trs2c5fc", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"trs2c5gc", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"trs2c5hc", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"trs2c5kc", 0x1000, "maincpu", 0x3000, 0, 0, false},
}

var dkROMs4 = []ROM{
	{"c_5et_g.bin", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"c_5ct_g.bin", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"c_5bt_g.bin", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"c_5at_g.bin", 0x1000, "maincpu", 0x3000, 0, 0, false},
}

var dkROMs5 = []ROM{
	{"s_3i_b.bin", 0x800, "soundcpu", 0x0, 0, 0, false},
	{"s_3j_b.bin", 0x800, "voice", 0x0, 0, 0, false},
}

var dkROMs6 = []ROM{
	{"v_5h_b.bin", 0x800, "chars", 0x0, 0, 0, false},
	{"v_3pt.bin", 0x800, "chars", 0x800, 0, 0, false},
	{"l_4m_b.bin", 0x800, "sprites", 0x0, 0, 0, false},
	{"l_4n_b.bin", 0x800, "sprites", 0x800, 0, 0, false},
	{"l_4r_b.bin", 0x800, "sprites", 0x1000, 0, 0, false},
	{"l_4s_b.bin", 0x800, "sprites", 0x1800, 0, 0, false},
	{"c-2k.bpr", 0x100, "proms", 0x0, 0, 0, false},
	{"c-2j.bpr", 0x100, "proms", 0x100, 0, 0, false},
	{"v-5e.bpr", 0x100, "proms", 0x200, 0, 0, false},
}

var dkROMs7 = []ROM{
	{"dk5ehard.bin", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"c_5ct_g.bin", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"c_5bt_g.bin", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"dk5ahard.bin", 0x1000, "maincpu", 0x3000, 0, 0, false},
}

var dkROMs8 = []ROM{
	{"c_5f_b.bin", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"c_5ct_g.bin", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"c_5h_b.bin", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"tkg3c.5k", 0x1000, "maincpu", 0x3000, 0, 0, false},
}

var dkROMs9 = []ROM{
	{"c_5f_b.bin", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"5g.cpu", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"5h.cpu", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"c_5k_b.bin", 0x1000, "maincpu", 0x3000, 0, 0, false},
}

var dkROMs10 = []ROM{
	{"v_5h_b.bin", 0x800, "chars", 0x0, 0, 0, false},
	{"v_5k_b.bin", 0x800, "chars", 0x800, 0, 0, false},
	{"l_4m_b.bin", 0x800, "sprites", 0x0, 0, 0, false},
	{"l_4n_b.bin", 0x800, "sprites", 0x800, 0, 0, false},
	{"l_4r_b.bin", 0x800, "sprites", 0x1000, 0, 0, false},
	{"l_4s_b.bin", 0x800, "sprites", 0x1800, 0, 0, false},
	{"c-2k.bpr", 0x100, "proms", 0x0, 0, 0, false},
	{"c-2j.bpr", 0x100, "proms", 0x100, 0, 0, false},
	{"v-5e.bpr", 0x100, "proms", 0x200, 0, 0, false},
}

var dkROMs11 = []ROM{
	{"c_5f_b.bin", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"c_5g_b.bin", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"c_5h_b.bin", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"c_5k_b.bin", 0x1000, "maincpu", 0x3000, 0, 0, false},
}

var dkROMs12 = []ROM{
	{"c_5f_b.bin", 0x1000, "maincpu", 0x0, 0, 0, false},
	{"5g.cpu", 0x1000, "maincpu", 0x1000, 0, 0, false},
	{"c_5h_b.bin", 0x1000, "maincpu", 0x2000, 0, 0, false},
	{"5k.bin", 0x1000, "maincpu", 0x3000, 0, 0, false},
}

var dkROMs13 = []ROM{
	{"djr1-c_5b_f-2.5b|dkj.5b", 0x2000, "tangled", 0x0, 0, 0, false},
	{"djr1-c_5c_f-2.5c|dkj.5c", 0x2000, "tangled", 0x2000, 0, 0, false},
	{"djr1-c_5e_f-2.5e|dkj.5e", 0x2000, "tangled", 0x4000, 0, 0, false},
}

var dkROMs14 = []ROM{
	{"djr1-c_3h.3h|c_3h.bin", 0x1000, "soundcpu", 0x0, 0, 0, false},
}

var dkROMs15 = []ROM{
	{"djr1-v.3n|dkj.3n", 0x1000, "chars", 0x0, 0, 0, false},
	{"djr1-v.3p|dkj.3p", 0x1000, "chars", 0x1000, 0, 0, false},
	{"djr1-v_7c.7c|v_7c.bin", 0x800, "sprites", 0x0, 0, 0, false},
	{"djr1-v_7d.7d|v_7d.bin", 0x800, "sprites", 0x800, 0, 0, false},
	{"djr1-v_7e.7e|v_7e.bin", 0x800, "sprites", 0x1000, 0, 0, false},
	{"djr1-v_7f.7f|v_7f.bin", 0x800, "sprites", 0x1800, 0, 0, false},
	{"djr1-c-2e.2e|c-2e.bpr", 0x100, "proms", 0x0, 0, 0, false},
	{"djr1-c-2f.2f|c-2f.bpr", 0x100, "proms", 0x100, 0, 0, false},
	{"djr1-v-2n.2n|v-2n.bpr", 0x100, "proms", 0x200, 0, 0, false},
}

var dkROMs16 = []ROM{
	{"c_5ba.bin", 0x2000, "tangled", 0x0, 0, 0, false},
	{"c_5ca.bin", 0x2000, "tangled", 0x2000, 0, 0, false},
	{"c_5ea.bin", 0x2000, "tangled", 0x4000, 0, 0, false},
}

var dkROMs17 = []ROM{
	{"c_3h.bin", 0x1000, "soundcpu", 0x0, 0, 0, false},
}

var dkROMs18 = []ROM{
	{"v_3na.bin", 0x1000, "chars", 0x0, 0, 0, false},
	{"v_3pa.bin", 0x1000, "chars", 0x1000, 0, 0, false},
	{"v_7c.bin", 0x800, "sprites", 0x0, 0, 0, false},
	{"v_7d.bin", 0x800, "sprites", 0x800, 0, 0, false},
	{"v_7e.bin", 0x800, "sprites", 0x1000, 0, 0, false},
	{"v_7f.bin", 0x800, "sprites", 0x1800, 0, 0, false},
	{"c-2e.bpr", 0x100, "proms", 0x0, 0, 0, false},
	{"c-2f.bpr", 0x100, "proms", 0x100, 0, 0, false},
	{"v-2n.bpr", 0x100, "proms", 0x200, 0, 0, false},
}

var dkROMs19 = []ROM{
	{"dkjp.5b", 0x2000, "tangled", 0x0, 0, 0, false},
	{"dkjp.5c", 0x2000, "tangled", 0x2000, 0, 0, false},
	{"dkjp.5e", 0x2000, "tangled", 0x4000, 0, 0, false},
}

var dkROMs20 = []ROM{
	{"dkj.3n", 0x1000, "chars", 0x0, 0, 0, false},
	{"dkj.3p", 0x1000, "chars", 0x1000, 0, 0, false},
	{"v_7c.bin", 0x800, "sprites", 0x0, 0, 0, false},
	{"v_7d.bin", 0x800, "sprites", 0x800, 0, 0, false},
	{"v_7e.bin", 0x800, "sprites", 0x1000, 0, 0, false},
	{"v_7f.bin", 0x800, "sprites", 0x1800, 0, 0, false},
	{"c-2e.bpr", 0x100, "proms", 0x0, 0, 0, false},
	{"c-2f.bpr", 0x100, "proms", 0x100, 0, 0, false},
	{"v-2n.bpr", 0x100, "proms", 0x200, 0, 0, false},
}

var dkROMs21 = []ROM{
	{"djr1-c.5b", 0x2000, "tangled", 0x0, 0, 0, false},
	{"djr1-c.5c", 0x2000, "tangled", 0x2000, 0, 0, false},
	{"djr1-c.5e", 0x2000, "tangled", 0x4000, 0, 0, false},
	{"djr1-c.5a", 0x1000, "maincpu", 0x8000, 0, 0, false},
}

var dkROMs22 = []ROM{
	{"dk3c.7b", 0x2000, "maincpu", 0x0, 0, 0, false},
	{"dk3c.7c", 0x2000, "maincpu", 0x2000, 0, 0, false},
	{"dk3c.7d", 0x2000, "maincpu", 0x4000, 0, 0, false},
	{"dk3c.7e", 0x2000, "maincpu", 0x8000, 0, 0, false},
}

var dkROMs23 = []ROM{
	{"dk3c.5l", 0x2000, "nes1", 0x0, 0, 0, false},
	{"dk3c.6h", 0x2000, "nes2", 0x0, 0, 0, false},
}

var dkROMs24 = []ROM{
	{"dk3v.3n", 0x1000, "chars", 0x0, 0, 0, false},
	{"dk3v.3p", 0x1000, "chars", 0x1000, 0, 0, false},
	{"dk3v.7c", 0x1000, "sprites", 0x0, 0, 0, false},
	{"dk3v.7d", 0x1000, "sprites", 0x1000, 0, 0, false},
	{"dk3v.7e", 0x1000, "sprites", 0x2000, 0, 0, false},
	{"dk3v.7f", 0x1000, "sprites", 0x3000, 0, 0, false},
	{"dkc1-c.1d", 0x200, "proms", 0x0, 0, 0, false},
	{"dkc1-c.1c", 0x200, "proms", 0x200, 0, 0, false},
	{"dkc1-v.2n", 0x100, "proms", 0x400, 0, 0, false},
}

var dkROMs25 = []ROM{
	{"dk3c.7b", 0x2000, "maincpu", 0x0, 0, 0, false},
	{"dk3c.7c", 0x2000, "maincpu", 0x2000, 0, 0, false},
	{"dk3c.7d", 0x2000, "maincpu", 0x4000, 0, 0, false},
	{"dk3cj.7e", 0x2000, "maincpu", 0x8000, 0, 0, false},
}

var dkROMs26 = []ROM{
	{"tma1-c-7f_g.7f|tma1-c-7f_.7f", 0x2000, "maincpu", 0x0, 0, 0, false},
	{"tma1-c-7e_g.7e|tma1-c-7f_.7e", 0x2000, "maincpu", 0x2000, 0, 0, false},
	{"tma1-c-7d_g.7d|tma1-c-7f_.7d", 0x2000, "maincpu", 0x4000, 0, 0, false},
	{"tma1-c-7c_g.7c|tma1-c-7f_.7c", 0x1000, "maincpu", 0xF000, 0, 0, false},
}

var dkROMs27 = []ROM{
	{"tma1-c-6k_e.6k", 0x1000, "soundcpu", 0x0, 0, 0, false},
}

var dkROMs28 = []ROM{
	{"tma1-v-3f.3f", 0x1000, "chars", 0x0, 0, 0, false},
	{"tma1-v-3j.3j", 0x1000, "chars", 0x1000, 0, 0, false},
	{"tma1-v-7m.7m", 0x1000, "sprites", 0x0, 0, 0, false},
	{"tma1-v-7n.7n", 0x1000, "sprites", 0x1000, 0, 0, false},
	{"tma1-v-7p.7p", 0x1000, "sprites", 0x2000, 0, 0, false},
	{"tma1-v-7s.7s", 0x1000, "sprites", 0x3000, 0, 0, false},
	{"tma1-v-7t.7t", 0x1000, "sprites", 0x4000, 0, 0, false},
	{"tma1-v-7u.7u", 0x1000, "sprites", 0x5000, 0, 0, false},
	{"tma1-c-4p.4p", 0x200, "proms", 0x0, 0, 0, false},
}

var dkROMs29 = []ROM{
	{"tma1-c-7f_f.7f", 0x2000, "maincpu", 0x0, 0, 0, false},
	{"tma1-c-7e_f.7e", 0x2000, "maincpu", 0x2000, 0, 0, false},
	{"tma1-c-7d_f.7d", 0x2000, "maincpu", 0x4000, 0, 0, false},
	{"tma1-c-7c_f.7c", 0x1000, "maincpu", 0xF000, 0, 0, false},
}

var dkROMs30 = []ROM{
	{"tma1-v-3f.3f", 0x1000, "chars", 0x0, 0, 0, false},
	{"tma1-v-3j.3j", 0x1000, "chars", 0x1000, 0, 0, false},
	{"tma1-v-7m.7m", 0x1000, "sprites", 0x0, 0, 0, false},
	{"tma1-v-7n.7n", 0x1000, "sprites", 0x1000, 0, 0, false},
	{"tma1-v-7p.7p", 0x1000, "sprites", 0x2000, 0, 0, false},
	{"tma1-v-7s.7s", 0x1000, "sprites", 0x3000, 0, 0, false},
	{"tma1-v-7t.7t", 0x1000, "sprites", 0x4000, 0, 0, false},
	{"tma1-v-7u.7u", 0x1000, "sprites", 0x5000, 0, 0, false},
	{"tma1-c-4p_1.4p", 0x200, "proms", 0x0, 0, 0, false},
}

var dkROMs31 = []ROM{
	{"tma1-c-7f_e-1.7f", 0x2000, "maincpu", 0x0, 0, 0, false},
	{"tma1-c-7e_e-3.7e", 0x2000, "maincpu", 0x2000, 0, 0, false},
	{"tma1-c-7d_e-1.7d", 0x2000, "maincpu", 0x4000, 0, 0, false},
	{"tma1-c-7c_e-3.7c", 0x1000, "maincpu", 0xF000, 0, 0, false},
}

var dkROMs32 = []ROM{
	{"tma1-v-3f.3f", 0x1000, "chars", 0x0, 0, 0, false},
	{"tma1-v-3j.3j", 0x1000, "chars", 0x1000, 0, 0, false},
	{"tma1-v.7m", 0x1000, "sprites", 0x0, 0, 0, false},
	{"tma1-v-7n.7n", 0x1000, "sprites", 0x1000, 0, 0, false},
	{"tma1-v-7p.7p", 0x1000, "sprites", 0x2000, 0, 0, false},
	{"tma1-v.7s", 0x1000, "sprites", 0x3000, 0, 0, false},
	{"tma1-v-7t.7t", 0x1000, "sprites", 0x4000, 0, 0, false},
	{"tma1-v.7u", 0x1000, "sprites", 0x5000, 0, 0, false},
	{"tma1-c-4p_1.4p", 0x200, "proms", 0x0, 0, 0, false},
}

var dkROMs33 = []ROM{
	{"tma1c-a1.7f", 0x2000, "maincpu", 0x0, 0, 0, false},
	{"tma1c-a2.7e", 0x2000, "maincpu", 0x2000, 0, 0, false},
	{"tma1c-a1.7d", 0x2000, "maincpu", 0x4000, 0, 0, false},
	{"tma1c-a2.7c", 0x1000, "maincpu", 0xF000, 0, 0, false},
}

var dkROMs34 = []ROM{
	{"tma1c-a.6k", 0x1000, "soundcpu", 0x0, 0, 0, false},
}

var dkROMs35 = []ROM{
	{"tma1v-a.3f", 0x1000, "chars", 0x0, 0, 0, false},
	{"tma1v-a.3j", 0x1000, "chars", 0x1000, 0, 0, false},
	{"tma1v-a.7m", 0x1000, "sprites", 0x0, 0, 0, false},
	{"tma1v-a.7n", 0x1000, "sprites", 0x1000, 0, 0, false},
	{"tma1v-a.7p", 0x1000, "sprites", 0x2000, 0, 0, false},
	{"tma1v-a.7s", 0x1000, "sprites", 0x3000, 0, 0, false},
	{"tma1v-a.7t", 0x1000, "sprites", 0x4000, 0, 0, false},
	{"tma1v-a.7u", 0x1000, "sprites", 0x5000, 0, 0, false},
	{"tma1-c-4p.4p", 0x200, "proms", 0x0, 0, 0, false},
}
