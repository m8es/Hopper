package arcade

// The System 16 sets, by the names the arcade ROM set lists give them. A
// chip that older lists name otherwise has both names. Chips that several
// sets share are listed once, by region.

func init() {
	s16(&Set{Name: "shinobi", Title: "Shinobi (set 6, System 16A)", Year: "1987", Maker: "Sega"},
		s16Kind{board: s16A, dips: 0x7C, pair: 0x20000, up: 0x40000}, "", "", s16ROMs0, s16ROMs1, s16ROMs2, s16ROMs3, s16ROMs4, s16ROMs5)
	s16(&Set{Name: "shinobi1", Title: "Shinobi (set 1, System 16A)", Year: "1987", Maker: "Sega", Parent: "shinobi"},
		s16Kind{board: s16A, dips: 0x7C, pair: 0x20000, up: 0x40000}, "317-0050.key", "", s16ROMs6, s16ROMs1, s16ROMs2, s16ROMs3, s16ROMs4, s16ROMs5)
	s16(&Set{Name: "shinobi2", Title: "Shinobi (set 2, System 16B)", Year: "1987", Maker: "Sega", Parent: "shinobi"},
		s16Kind{board: s16B5358, dips: 0x7C}, "317-0049.key", "", s16ROMs7, s16ROMs8, s16ROMs9, s16ROMs10)
	s16(&Set{Name: "shinobi3", Title: "Shinobi (set 3, System 16B)", Year: "1987", Maker: "Sega", Parent: "shinobi"},
		s16Kind{board: s16B5358, dips: 0x7C}, "", "317-0054.key", s16ROMs11, s16ROMs12, s16ROMs13, s16ROMs14)
	s16(&Set{Name: "shinobi4", Title: "Shinobi (set 4, System 16B)", Year: "1987", Maker: "Sega", Parent: "shinobi"},
		s16Kind{board: s16B5521, dips: 0x7C}, "", "317-0054.key", s16ROMs15, s16ROMs16, s16ROMs17, s16ROMs18)
	s16(&Set{Name: "shinobi5", Title: "Shinobi (set 6, System 16B)", Year: "1987", Maker: "Sega", Parent: "shinobi"},
		s16Kind{board: s16B5521, dips: 0x7C}, "", "", s16ROMs15, s16ROMs16, s16ROMs17, s16ROMs19)
	s16(&Set{Name: "shinobls", Title: "Shinobi (Star bootleg, System 16A)", Year: "1987", Maker: "bootleg (Star)", Parent: "shinobi"},
		s16Kind{board: s16A, dips: 0x7C, pair: 0x20000, up: 0x40000}, "", "", s16ROMs20, s16ROMs21, s16ROMs22, s16ROMs23, s16ROMs4, s16ROMs24)
	s16(&Set{Name: "shinoblb", Title: "Shinobi (Beta bootleg)", Year: "1987", Maker: "bootleg (Beta)", Parent: "shinobi"},
		s16Kind{board: s16A, dips: 0x7C, pair: 0x20000, up: 0x40000}, "", "", s16ROMs25, s16ROMs26, s16ROMs27, s16ROMs28, s16ROMs4, s16ROMs24)
	s16(&Set{Name: "altbeast", Title: "Altered Beast (set 8)", Year: "1988", Maker: "Sega"},
		s16Kind{board: s16B5521, dips: 0xFD, mcu: &s16AltBeast}, "", "", s16ROMs29, s16ROMs30, s16ROMs31, s16ROMs32)
	s16(&Set{Name: "altbeast2", Title: "Altered Beast (set 2)", Year: "1988", Maker: "Sega", Parent: "altbeast"},
		s16Kind{board: s16B5521, dips: 0xFD}, "", "317-0066.key", s16ROMs33, s16ROMs30, s16ROMs31, s16ROMs34)
	s16(&Set{Name: "altbeast4", Title: "Altered Beast (set 4)", Year: "1988", Maker: "Sega", Parent: "altbeast"},
		s16Kind{board: s16B5521, dips: 0xFD}, "", "317-0066.key", s16ROMs35, s16ROMs36, s16ROMs37, s16ROMs34)
	s16(&Set{Name: "altbeast5", Title: "Altered Beast (set 6)", Year: "1988", Maker: "Sega", Parent: "altbeast"},
		s16Kind{board: s16B5521, dips: 0xFD, mcu: &s16AltBeast5}, "", "", s16ROMs38, s16ROMs36, s16ROMs37, s16ROMs32)
	s16(&Set{Name: "altbeastj", Title: "Juuouki (set 7, Japan)", Year: "1988", Maker: "Sega", Parent: "altbeast"},
		s16Kind{board: s16B5521, dips: 0xFD, mcu: &s16AltBeastJ}, "", "", s16ROMs39, s16ROMs36, s16ROMs37, s16ROMs32)
	s16(&Set{Name: "altbeastj3", Title: "Juuouki (set 3, Japan)", Year: "1988", Maker: "Sega", Parent: "altbeast"},
		s16Kind{board: s16B5521, dips: 0xFD}, "317-0068.key", "", s16ROMs40, s16ROMs36, s16ROMs37, s16ROMs32)
	s16(&Set{Name: "goldnaxe", Title: "Golden Axe (set 6, US)", Year: "1989", Maker: "Sega"},
		s16Kind{board: s16B5797, dips: 0xFD, mcu: &s16GoldenAxe97, pair: 0x80000, up: 0x100000}, "", "", s16ROMs41, s16ROMs42, s16ROMs43, s16ROMs44)
	s16(&Set{Name: "goldnaxe1", Title: "Golden Axe (set 1, World)", Year: "1989", Maker: "Sega", Parent: "goldnaxe"},
		s16Kind{board: s16B5797, dips: 0xFD, pair: 0x80000, up: 0x100000}, "317-0110.key", "", s16ROMs45, s16ROMs42, s16ROMs43, s16ROMs44)
	s16(&Set{Name: "goldnaxe2", Title: "Golden Axe (set 2, US)", Year: "1989", Maker: "Sega", Parent: "goldnaxe"},
		s16Kind{board: s16B5521, dips: 0xFD, mcu: &s16GoldenAxe04, pair: 0x80000, up: 0x100000}, "", "", s16ROMs46, s16ROMs47, s16ROMs48, s16ROMs49)
	s16(&Set{Name: "goldnaxe3", Title: "Golden Axe (set 3, World)", Year: "1989", Maker: "Sega", Parent: "goldnaxe"},
		s16Kind{board: s16B5521, dips: 0xFD, pair: 0x80000, up: 0x100000}, "317-0120.key", "", s16ROMs50, s16ROMs47, s16ROMs48, s16ROMs49)
	s16(&Set{Name: "goldnaxej", Title: "Golden Axe (set 4, Japan)", Year: "1989", Maker: "Sega", Parent: "goldnaxe"},
		s16Kind{board: s16B5521, dips: 0xFD, pair: 0x80000, up: 0x100000}, "317-0121.key", "", s16ROMs51, s16ROMs47, s16ROMs48, s16ROMs49)
	s16(&Set{Name: "goldnaxeu", Title: "Golden Axe (set 5, US)", Year: "1989", Maker: "Sega", Parent: "goldnaxe"},
		s16Kind{board: s16B5797, dips: 0xFD, pair: 0x80000, up: 0x100000}, "317-0122.key", "", s16ROMs52, s16ROMs42, s16ROMs43, s16ROMs44)
	s16(&Set{Name: "alexkidd", Title: "Alex Kidd: The Lost Stars (set 2)", Year: "1986", Maker: "Sega"},
		s16Kind{board: s16A, dips: 0xFC}, "", "", s16ROMs53, s16ROMs54, s16ROMs55, s16ROMs56, s16ROMs4, s16ROMs57)
	s16(&Set{Name: "aliensyn", Title: "Alien Syndrome (set 4, System 16B)", Year: "1987", Maker: "Sega"},
		s16Kind{board: s16B5358S, dips: 0xFD}, "", "", s16ROMs58, s16ROMs59, s16ROMs60, s16ROMs61)
	s16(&Set{Name: "aurail", Title: "Aurail (set 3, US)", Year: "1990", Maker: "Sega / Westone"},
		s16Kind{board: s16B5521, dips: 0xFD}, "", "", s16ROMs62, s16ROMs63, s16ROMs64, s16ROMs65)
	s16(&Set{Name: "bayroute", Title: "Bay Route (set 3, World)", Year: "1989", Maker: "Sunsoft / Sega"},
		s16Kind{board: s16B5521, dips: 0xBD}, "317-0116.key", "", s16ROMs66, s16ROMs67, s16ROMs68, s16ROMs69)
	s16(&Set{Name: "bayroutej", Title: "Bay Route (set 2, Japan)", Year: "1989", Maker: "Sunsoft / Sega", Parent: "bayroute"},
		s16Kind{board: s16B5521, dips: 0xBD}, "317-0115.key", "", s16ROMs70, s16ROMs67, s16ROMs68, s16ROMs69)
	s16(&Set{Name: "cotton", Title: "Cotton (set 4, World)", Year: "1991", Maker: "Sega / Success"},
		s16Kind{board: s16B5521, dips: 0xFE}, "317-0181a.key", "", s16ROMs71, s16ROMs72, s16ROMs73, s16ROMs74)
	s16(&Set{Name: "cottonj", Title: "Cotton (set 1, Japan, Rev A)", Year: "1991", Maker: "Sega / Success", Parent: "cotton"},
		s16Kind{board: s16B5521, dips: 0xFE}, "317-0179a.key", "", s16ROMs75, s16ROMs72, s16ROMs76, s16ROMs77)
	s16(&Set{Name: "cottonu", Title: "Cotton (set 3, US)", Year: "1991", Maker: "Sega / Success", Parent: "cotton"},
		s16Kind{board: s16B5521, dips: 0xFE}, "317-0180.key", "", s16ROMs78, s16ROMs72, s16ROMs73, s16ROMs74)
	s16(&Set{Name: "ddux", Title: "Dynamite Dux (set 3, World)", Year: "1988", Maker: "Sega"},
		s16Kind{board: s16B5521, dips: 0xFE}, "317-0096.key", "", s16ROMs79, s16ROMs80, s16ROMs81, s16ROMs82)
	s16(&Set{Name: "ddux1", Title: "Dynamite Dux (set 1, World)", Year: "1988", Maker: "Sega", Parent: "ddux"},
		s16Kind{board: s16B5521, dips: 0xFE, mcu: &s16DDux}, "", "", s16ROMs83, s16ROMs80, s16ROMs81, s16ROMs82)
	s16(&Set{Name: "eswat", Title: "E-Swat - Cyber Police (set 4, World)", Year: "1989", Maker: "Sega"},
		s16Kind{board: s16B5797, dips: 0xFD, pair: 0x80000, up: 0x100000}, "317-0130.key", "", s16ROMs84, s16ROMs85, s16ROMs86, s16ROMs87)
	s16(&Set{Name: "eswatj", Title: "E-Swat - Cyber Police (set 2, Japan)", Year: "1989", Maker: "Sega", Parent: "eswat"},
		s16Kind{board: s16B5797, dips: 0xFD, pair: 0x80000, up: 0x100000}, "317-0128.key", "", s16ROMs88, s16ROMs85, s16ROMs86, s16ROMs87)
	s16(&Set{Name: "eswatu", Title: "E-Swat - Cyber Police (set 3, US)", Year: "1989", Maker: "Sega", Parent: "eswat"},
		s16Kind{board: s16B5797, dips: 0xFD, pair: 0x80000, up: 0x100000}, "317-0129.key", "", s16ROMs89, s16ROMs85, s16ROMs86, s16ROMs87)
	s16(&Set{Name: "fantzone", Title: "Fantasy Zone (Rev A)", Year: "1986", Maker: "Sega"},
		s16Kind{board: s16A, dips: 0xFC}, "", "", s16ROMs90, s16ROMs91, s16ROMs92, s16ROMs93)
	s16(&Set{Name: "fantzone1", Title: "Fantasy Zone", Year: "1986", Maker: "Sega", Parent: "fantzone"},
		s16Kind{board: s16A, dips: 0xFC}, "", "", s16ROMs94, s16ROMs91, s16ROMs92, s16ROMs95)
	s16(&Set{Name: "fpoint", Title: "Flash Point (set 2, Japan)", Year: "1989", Maker: "Sega"},
		s16Kind{board: s16B5358, dips: 0xFD}, "317-0127a.key", "", s16ROMs96, s16ROMs97, s16ROMs98, s16ROMs99)
	s16(&Set{Name: "fpoint1", Title: "Flash Point (set 1, Japan)", Year: "1989", Maker: "Sega", Parent: "fpoint"},
		s16Kind{board: s16B5521, dips: 0xFD}, "317-0127a.key", "", s16ROMs100, s16ROMs97, s16ROMs98, s16ROMs99)
	s16(&Set{Name: "riotcity", Title: "Riot City (Japan)", Year: "1991", Maker: "Sega / Westone"},
		s16Kind{board: s16B5521, dips: 0xF9, pair: 0x80000, up: 0x100000}, "", "", s16ROMs101, s16ROMs102, s16ROMs103, s16ROMs104)
	s16(&Set{Name: "tetris", Title: "Tetris (set 4, Japan, System 16A)", Year: "1988", Maker: "Sega"},
		s16Kind{board: s16A, dips: 0xFD}, "317-0093.key", "", s16ROMs105, s16ROMs106, s16ROMs107, s16ROMs108)
	s16(&Set{Name: "tetris1", Title: "Tetris (set 1, Japan, System 16B)", Year: "1988", Maker: "Sega", Parent: "tetris"},
		s16Kind{board: s16B5358S, dips: 0xFD}, "317-0091.key", "", s16ROMs109, s16ROMs110, s16ROMs107, s16ROMs111)
	s16(&Set{Name: "tetris2", Title: "Tetris (set 2, Japan, System 16B)", Year: "1988", Maker: "Sega", Parent: "tetris"},
		s16Kind{board: s16B5521, dips: 0xFD}, "317-0092.key", "", s16ROMs112, s16ROMs110, s16ROMs113, s16ROMs111)
	s16(&Set{Name: "tetris3", Title: "Tetris (set 3, Japan, System 16A)", Year: "1988", Maker: "Sega", Parent: "tetris"},
		s16Kind{board: s16A, dips: 0xFD}, "317-0093a.key", "", s16ROMs114, s16ROMs106, s16ROMs107, s16ROMs108)
	s16(&Set{Name: "tturf", Title: "Tough Turf (set 2, Japan)", Year: "1989", Maker: "Sega / Sunsoft"},
		s16Kind{board: s16B5521, dips: 0x2C, mcu: &s16TTurf}, "", "", s16ROMs115, s16ROMs116, s16ROMs117, s16ROMs118)
	s16(&Set{Name: "wb3", Title: "Wonder Boy III - Monster Lair (set 6, World, System 16B)", Year: "1988", Maker: "Sega / Westone"},
		s16Kind{board: s16B5521, dips: 0xFD, mcu: &s16WB3}, "", "", s16ROMs119, s16ROMs120, s16ROMs121, s16ROMs122)
	s16(&Set{Name: "wb31", Title: "Wonder Boy III - Monster Lair (set 1, Japan, System 16A)", Year: "1988", Maker: "Sega / Westone", Parent: "wb3"},
		s16Kind{board: s16A, dips: 0xFD, pair: 0x20000, up: 0x40000}, "317-0084.key", "", s16ROMs123, s16ROMs124, s16ROMs125, s16ROMs126)
	s16(&Set{Name: "wb32", Title: "Wonder Boy III - Monster Lair (set 2, Japan, System 16B)", Year: "1988", Maker: "Sega / Westone", Parent: "wb3"},
		s16Kind{board: s16B5358, dips: 0xFD}, "317-0085.key", "", s16ROMs127, s16ROMs128, s16ROMs125, s16ROMs129)
	s16(&Set{Name: "wb33", Title: "Wonder Boy III - Monster Lair (set 3, World, System 16B)", Year: "1988", Maker: "Sega / Westone", Parent: "wb3"},
		s16Kind{board: s16B5521, dips: 0xFD}, "317-0089.key", "", s16ROMs130, s16ROMs120, s16ROMs121, s16ROMs122)
	s16(&Set{Name: "wb34", Title: "Wonder Boy III - Monster Lair (set 4, Japan, System 16B)", Year: "1988", Maker: "Sega / Westone", Parent: "wb3"},
		s16Kind{board: s16B5521, dips: 0xFD}, "317-0087.key", "", s16ROMs131, s16ROMs120, s16ROMs121, s16ROMs122)
}

var (
	s16ROMs0 = []ROM{
		{Name: "epr-12010.43", Size: 0x10000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12008.26", Size: 0x10000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-12011.42", Size: 0x10000, Region: "maincpu", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "epr-12009.25", Size: 0x10000, Region: "maincpu", Offset: 0x20001, Stride: 2, Chunk: 1},
	}
	s16ROMs1 = []ROM{
		{Name: "epr-11264.95", Size: 0x10000, Region: "gfx1"},
		{Name: "epr-11265.94", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "epr-11266.93", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs2 = []ROM{
		{Name: "epr-11290.10", Size: 0x10000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-11294.11", Size: 0x10000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "epr-11291.17", Size: 0x10000, Region: "sprites", Offset: 0x20001, Stride: 2, Chunk: 1},
		{Name: "epr-11295.18", Size: 0x10000, Region: "sprites", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "epr-11292.23", Size: 0x10000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "epr-11296.24", Size: 0x10000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-11293.29", Size: 0x10000, Region: "sprites", Offset: 0x60001, Stride: 2, Chunk: 1},
		{Name: "epr-11297.30", Size: 0x10000, Region: "sprites", Offset: 0x60000, Stride: 2, Chunk: 1},
	}
	s16ROMs3 = []ROM{
		{Name: "epr-11267.12", Size: 0x8000, Region: "soundcpu"},
	}
	s16ROMs4 = []ROM{
		{Name: "7751.bin", Size: 0x400, Region: "n7751"},
	}
	s16ROMs5 = []ROM{
		{Name: "epr-11268.1", Size: 0x8000, Region: "n7751data"},
	}
	s16ROMs6 = []ROM{
		{Name: "epr-11262.42", Size: 0x10000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-11260.27", Size: 0x10000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-11263.43", Size: 0x10000, Region: "maincpu", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "epr-11261.25", Size: 0x10000, Region: "maincpu", Offset: 0x20001, Stride: 2, Chunk: 1},
	}
	s16ROMs7 = []ROM{
		{Name: "epr-11282.a4", Size: 0x10000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-11280.a1", Size: 0x10000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-11283.a5", Size: 0x10000, Region: "maincpu", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "epr-11281.a2", Size: 0x10000, Region: "maincpu", Offset: 0x20001, Stride: 2, Chunk: 1},
	}
	s16ROMs8 = []ROM{
		{Name: "epr-11284.b9", Size: 0x10000, Region: "gfx1"},
		{Name: "epr-11285.b10", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "epr-11286.b11", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs9 = []ROM{
		{Name: "epr-11290.b1", Size: 0x10000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-11294.b5", Size: 0x10000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "epr-11291.b2", Size: 0x10000, Region: "sprites", Offset: 0x20001, Stride: 2, Chunk: 1},
		{Name: "epr-11295.b6", Size: 0x10000, Region: "sprites", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "epr-11292.b3", Size: 0x10000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "epr-11296.b7", Size: 0x10000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-11293.b4", Size: 0x10000, Region: "sprites", Offset: 0x60001, Stride: 2, Chunk: 1},
		{Name: "epr-11297.b8", Size: 0x10000, Region: "sprites", Offset: 0x60000, Stride: 2, Chunk: 1},
	}
	s16ROMs10 = []ROM{
		{Name: "epr-11287.a7", Size: 0x8000, Region: "soundcpu"},
		{Name: "epr-11288.a8", Size: 0x8000, Region: "soundcpu", Offset: 0x10000},
		{Name: "epr-11289.a9", Size: 0x8000, Region: "soundcpu", Offset: 0x20000},
	}
	s16ROMs11 = []ROM{
		{Name: "epr-11299.a4", Size: 0x10000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-11298.a1", Size: 0x10000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-11283.a5", Size: 0x10000, Region: "maincpu", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "epr-11281.a2", Size: 0x10000, Region: "maincpu", Offset: 0x20001, Stride: 2, Chunk: 1},
	}
	s16ROMs12 = []ROM{
		{Name: "opr-11284.b9|epr-11284.b9", Size: 0x10000, Region: "gfx1"},
		{Name: "opr-11285.b10|epr-11285.b10", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "opr-11286.b11|epr-11286.b11", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs13 = []ROM{
		{Name: "opr-11290.b1|epr-11290.b1", Size: 0x10000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "opr-11294.b5|epr-11294.b5", Size: 0x10000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "opr-11291.b2|epr-11291.b2", Size: 0x10000, Region: "sprites", Offset: 0x20001, Stride: 2, Chunk: 1},
		{Name: "opr-11295.b6|epr-11295.b6", Size: 0x10000, Region: "sprites", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "opr-11292.b3|epr-11292.b3", Size: 0x10000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "opr-11296.b7|epr-11296.b7", Size: 0x10000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "opr-11293.b4|epr-11293.b4", Size: 0x10000, Region: "sprites", Offset: 0x60001, Stride: 2, Chunk: 1},
		{Name: "opr-11297.b8|epr-11297.b8", Size: 0x10000, Region: "sprites", Offset: 0x60000, Stride: 2, Chunk: 1},
	}
	s16ROMs14 = []ROM{
		{Name: "epr-11372.a7", Size: 0x8000, Region: "soundcpu"},
		{Name: "epr-11288.a8", Size: 0x8000, Region: "soundcpu", Offset: 0x10000},
		{Name: "epr-11289.a9", Size: 0x8000, Region: "soundcpu", Offset: 0x20000},
	}
	s16ROMs15 = []ROM{
		{Name: "epr-11360.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-11359.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs16 = []ROM{
		{Name: "mpr-11363.a14|epr-11363.a14", Size: 0x20000, Region: "gfx1"},
		{Name: "mpr-11364.a15|epr-11364.a15", Size: 0x20000, Region: "gfx1", Offset: 0x20000},
		{Name: "mpr-11365.a16|epr-11365.a16", Size: 0x20000, Region: "gfx1", Offset: 0x40000},
	}
	s16ROMs17 = []ROM{
		{Name: "mpr-11366.b1|epr-11366.b1", Size: 0x20000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "mpr-11368.b5|epr-11368.b5", Size: 0x20000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "mpr-11367.b2|epr-11367.b2", Size: 0x20000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "mpr-11369.b6|epr-11369.b6", Size: 0x20000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
	}
	s16ROMs18 = []ROM{
		{Name: "epr-11377.a10", Size: 0x8000, Region: "soundcpu"},
		{Name: "mpr-11362.a11|epr-11362.a11", Size: 0x20000, Region: "soundcpu", Offset: 0x10000},
	}
	s16ROMs19 = []ROM{
		{Name: "epr-11361.a10", Size: 0x8000, Region: "soundcpu"},
		{Name: "mpr-11362.a11|epr-11362.a11", Size: 0x20000, Region: "soundcpu", Offset: 0x10000},
	}
	s16ROMs20 = []ROM{
		{Name: "b3", Size: 0x10000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "b1", Size: 0x10000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "b4", Size: 0x10000, Region: "maincpu", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "b2", Size: 0x10000, Region: "maincpu", Offset: 0x20001, Stride: 2, Chunk: 1},
	}
	s16ROMs21 = []ROM{
		{Name: "b5", Size: 0x10000, Region: "gfx1"},
		{Name: "b6", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "b7", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs22 = []ROM{
		{Name: "b10", Size: 0x10000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "b14", Size: 0x10000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "b11", Size: 0x10000, Region: "sprites", Offset: 0x20001, Stride: 2, Chunk: 1},
		{Name: "b15", Size: 0x10000, Region: "sprites", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "b12", Size: 0x10000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "b16", Size: 0x10000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "b13", Size: 0x10000, Region: "sprites", Offset: 0x60001, Stride: 2, Chunk: 1},
		{Name: "b17", Size: 0x10000, Region: "sprites", Offset: 0x60000, Stride: 2, Chunk: 1},
	}
	s16ROMs23 = []ROM{
		{Name: "b8", Size: 0x8000, Region: "soundcpu"},
	}
	s16ROMs24 = []ROM{
		{Name: "b9", Size: 0x8000, Region: "n7751data"},
	}
	s16ROMs25 = []ROM{
		{Name: "4.3k", Size: 0x10000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "2.3n", Size: 0x10000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "5.2k", Size: 0x10000, Region: "maincpu", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "3.2n", Size: 0x10000, Region: "maincpu", Offset: 0x20001, Stride: 2, Chunk: 1},
	}
	s16ROMs26 = []ROM{
		{Name: "8.3b", Size: 0x10000, Region: "gfx1"},
		{Name: "7.4b", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "6.5b", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs27 = []ROM{
		{Name: "9.6r", Size: 0x10000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "13.8r", Size: 0x10000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "10.6q", Size: 0x10000, Region: "sprites", Offset: 0x20001, Stride: 2, Chunk: 1},
		{Name: "14.8q", Size: 0x10000, Region: "sprites", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "11.6p", Size: 0x10000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "15.8p", Size: 0x10000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "12.6n", Size: 0x10000, Region: "sprites", Offset: 0x60001, Stride: 2, Chunk: 1},
		{Name: "16.8n", Size: 0x10000, Region: "sprites", Offset: 0x60000, Stride: 2, Chunk: 1},
	}
	s16ROMs28 = []ROM{
		{Name: "1.5s", Size: 0x8000, Region: "soundcpu"},
	}
	s16ROMs29 = []ROM{
		{Name: "epr-11907.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-11906.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs30 = []ROM{
		{Name: "opr-11674.a14", Size: 0x20000, Region: "gfx1"},
		{Name: "opr-11675.a15", Size: 0x20000, Region: "gfx1", Offset: 0x20000},
		{Name: "opr-11676.a16", Size: 0x20000, Region: "gfx1", Offset: 0x40000},
	}
	s16ROMs31 = []ROM{
		{Name: "epr-11677.b1", Size: 0x20000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-11681.b5", Size: 0x20000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "epr-11678.b2", Size: 0x20000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "epr-11682.b6", Size: 0x20000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-11679.b3", Size: 0x20000, Region: "sprites", Offset: 0x80001, Stride: 2, Chunk: 1},
		{Name: "epr-11683.b7", Size: 0x20000, Region: "sprites", Offset: 0x80000, Stride: 2, Chunk: 1},
		{Name: "epr-11680.b4", Size: 0x20000, Region: "sprites", Offset: 0xC0001, Stride: 2, Chunk: 1},
		{Name: "epr-11684.b8", Size: 0x20000, Region: "sprites", Offset: 0xC0000, Stride: 2, Chunk: 1},
	}
	s16ROMs32 = []ROM{
		{Name: "epr-11671.a10", Size: 0x8000, Region: "soundcpu"},
		{Name: "opr-11672.a11", Size: 0x20000, Region: "soundcpu", Offset: 0x10000},
		{Name: "opr-11673.a12", Size: 0x20000, Region: "soundcpu", Offset: 0x30000},
	}
	s16ROMs33 = []ROM{
		{Name: "epr-11705.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-11704.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs34 = []ROM{
		{Name: "epr-11686.a10", Size: 0x8000, Region: "soundcpu"},
		{Name: "opr-11672.a11", Size: 0x20000, Region: "soundcpu", Offset: 0x10000},
		{Name: "opr-11673.a12", Size: 0x20000, Region: "soundcpu", Offset: 0x30000},
	}
	s16ROMs35 = []ROM{
		{Name: "epr-11740.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-11739.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs36 = []ROM{
		{Name: "epr-11722.a14", Size: 0x10000, Region: "gfx1"},
		{Name: "epr-11736.b14", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
		{Name: "epr-11723.a15", Size: 0x10000, Region: "gfx1", Offset: 0x40000},
		{Name: "epr-11737.b15", Size: 0x10000, Region: "gfx1", Offset: 0x60000},
		{Name: "epr-11724.a16", Size: 0x10000, Region: "gfx1", Offset: 0x80000},
		{Name: "epr-11738.b16", Size: 0x10000, Region: "gfx1", Offset: 0xA0000},
	}
	s16ROMs37 = []ROM{
		{Name: "epr-11725.b1", Size: 0x10000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-11729.b5", Size: 0x10000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "epr-11726.b2", Size: 0x10000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "epr-11730.b6", Size: 0x10000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-11727.b3", Size: 0x10000, Region: "sprites", Offset: 0x80001, Stride: 2, Chunk: 1},
		{Name: "epr-11731.b7", Size: 0x10000, Region: "sprites", Offset: 0x80000, Stride: 2, Chunk: 1},
		{Name: "epr-11728.b4", Size: 0x10000, Region: "sprites", Offset: 0xC0001, Stride: 2, Chunk: 1},
		{Name: "epr-11732.b8", Size: 0x10000, Region: "sprites", Offset: 0xC0000, Stride: 2, Chunk: 1},
		{Name: "epr-11717.a1", Size: 0x10000, Region: "sprites", Offset: 0x100001, Stride: 2, Chunk: 1},
		{Name: "epr-11733.b10", Size: 0x10000, Region: "sprites", Offset: 0x100000, Stride: 2, Chunk: 1},
		{Name: "epr-11718.a2", Size: 0x10000, Region: "sprites", Offset: 0x140001, Stride: 2, Chunk: 1},
		{Name: "epr-11734.b11", Size: 0x10000, Region: "sprites", Offset: 0x140000, Stride: 2, Chunk: 1},
		{Name: "epr-11719.a3", Size: 0x10000, Region: "sprites", Offset: 0x180001, Stride: 2, Chunk: 1},
		{Name: "epr-11735.b12", Size: 0x10000, Region: "sprites", Offset: 0x180000, Stride: 2, Chunk: 1},
	}
	s16ROMs38 = []ROM{
		{Name: "epr-11883.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-11882.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs39 = []ROM{
		{Name: "epr-11885.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-11884.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs40 = []ROM{
		{Name: "epr-11721.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-11720.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs41 = []ROM{
		{Name: "epr-12545.ic2", Size: 0x40000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12544.ic1", Size: 0x40000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs42 = []ROM{
		{Name: "epr-12385.ic19", Size: 0x20000, Region: "gfx1"},
		{Name: "epr-12386.ic20", Size: 0x20000, Region: "gfx1", Offset: 0x20000},
		{Name: "epr-12387.ic21", Size: 0x20000, Region: "gfx1", Offset: 0x40000},
	}
	s16ROMs43 = []ROM{
		{Name: "mpr-12378.ic9", Size: 0x40000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "mpr-12379.ic12", Size: 0x40000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "mpr-12380.ic10", Size: 0x40000, Region: "sprites", Offset: 0x80001, Stride: 2, Chunk: 1},
		{Name: "mpr-12381.ic13", Size: 0x40000, Region: "sprites", Offset: 0x80000, Stride: 2, Chunk: 1},
		{Name: "mpr-12382.ic11", Size: 0x40000, Region: "sprites", Offset: 0x100001, Stride: 2, Chunk: 1},
		{Name: "mpr-12383.ic14", Size: 0x40000, Region: "sprites", Offset: 0x100000, Stride: 2, Chunk: 1},
	}
	s16ROMs44 = []ROM{
		{Name: "epr-12390.ic8", Size: 0x8000, Region: "soundcpu"},
		{Name: "mpr-12384.ic6", Size: 0x20000, Region: "soundcpu", Offset: 0x10000},
	}
	s16ROMs45 = []ROM{
		{Name: "epr-12389.ic2", Size: 0x40000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12388.ic1", Size: 0x40000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs46 = []ROM{
		{Name: "epr-12523.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12522.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-12521.a8", Size: 0x20000, Region: "maincpu", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-12519.a6", Size: 0x20000, Region: "maincpu", Offset: 0x40001, Stride: 2, Chunk: 1},
	}
	s16ROMs47 = []ROM{
		{Name: "epr-12385.a14", Size: 0x20000, Region: "gfx1"},
		{Name: "epr-12386.a15", Size: 0x20000, Region: "gfx1", Offset: 0x20000},
		{Name: "epr-12387.a16", Size: 0x20000, Region: "gfx1", Offset: 0x40000},
	}
	s16ROMs48 = []ROM{
		{Name: "mpr-12378.b1", Size: 0x40000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "mpr-12379.b5", Size: 0x40000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "mpr-12380.b2", Size: 0x40000, Region: "sprites", Offset: 0x80001, Stride: 2, Chunk: 1},
		{Name: "mpr-12381.b6", Size: 0x40000, Region: "sprites", Offset: 0x80000, Stride: 2, Chunk: 1},
		{Name: "mpr-12382.b3", Size: 0x40000, Region: "sprites", Offset: 0x100001, Stride: 2, Chunk: 1},
		{Name: "mpr-12383.b7", Size: 0x40000, Region: "sprites", Offset: 0x100000, Stride: 2, Chunk: 1},
	}
	s16ROMs49 = []ROM{
		{Name: "epr-12390.a10", Size: 0x8000, Region: "soundcpu"},
		{Name: "mpr-12384.a11", Size: 0x20000, Region: "soundcpu", Offset: 0x10000},
	}
	s16ROMs50 = []ROM{
		{Name: "epr-12525.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12524.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-12521.a8", Size: 0x20000, Region: "maincpu", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-12519.a6", Size: 0x20000, Region: "maincpu", Offset: 0x40001, Stride: 2, Chunk: 1},
	}
	s16ROMs51 = []ROM{
		{Name: "epr-12540.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12539.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-12521.a8", Size: 0x20000, Region: "maincpu", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-12519.a6", Size: 0x20000, Region: "maincpu", Offset: 0x40001, Stride: 2, Chunk: 1},
	}
	s16ROMs52 = []ROM{
		{Name: "epr-12543.ic2", Size: 0x40000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12542.ic1", Size: 0x40000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs53 = []ROM{
		{Name: "epr-10447.43", Size: 0x10000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-10445.26", Size: 0x10000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-10448.42", Size: 0x10000, Region: "maincpu", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "epr-10446.25", Size: 0x10000, Region: "maincpu", Offset: 0x20001, Stride: 2, Chunk: 1},
	}
	s16ROMs54 = []ROM{
		{Name: "epr-10431.95", Size: 0x8000, Region: "gfx1"},
		{Name: "epr-10432.94", Size: 0x8000, Region: "gfx1", Offset: 0x8000},
		{Name: "epr-10433.93", Size: 0x8000, Region: "gfx1", Offset: 0x10000},
	}
	s16ROMs55 = []ROM{
		{Name: "epr-10437.10", Size: 0x8000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-10441.11", Size: 0x8000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "epr-10438.17", Size: 0x8000, Region: "sprites", Offset: 0x10001, Stride: 2, Chunk: 1},
		{Name: "epr-10442.18", Size: 0x8000, Region: "sprites", Offset: 0x10000, Stride: 2, Chunk: 1},
		{Name: "epr-10439.23", Size: 0x8000, Region: "sprites", Offset: 0x20001, Stride: 2, Chunk: 1},
		{Name: "epr-10443.24", Size: 0x8000, Region: "sprites", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "epr-10440.29", Size: 0x8000, Region: "sprites", Offset: 0x30001, Stride: 2, Chunk: 1},
		{Name: "epr-10444.30", Size: 0x8000, Region: "sprites", Offset: 0x30000, Stride: 2, Chunk: 1},
	}
	s16ROMs56 = []ROM{
		{Name: "epr-10434.12", Size: 0x8000, Region: "soundcpu"},
	}
	s16ROMs57 = []ROM{
		{Name: "epr-10435.1", Size: 0x8000, Region: "n7751data"},
		{Name: "epr-10436.2", Size: 0x8000, Region: "n7751data", Offset: 0x8000},
	}
	s16ROMs58 = []ROM{
		{Name: "epr-11083.a4", Size: 0x8000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-11080.a1", Size: 0x8000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-11084.a5", Size: 0x8000, Region: "maincpu", Offset: 0x10000, Stride: 2, Chunk: 1},
		{Name: "epr-11081.a2", Size: 0x8000, Region: "maincpu", Offset: 0x10001, Stride: 2, Chunk: 1},
		{Name: "epr-11085.a6", Size: 0x8000, Region: "maincpu", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "epr-11082.a3", Size: 0x8000, Region: "maincpu", Offset: 0x20001, Stride: 2, Chunk: 1},
	}
	s16ROMs59 = []ROM{
		{Name: "epr-10702.b9", Size: 0x10000, Region: "gfx1"},
		{Name: "epr-10703.b10", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "epr-10704.b11", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs60 = []ROM{
		{Name: "epr-10709.b1", Size: 0x10000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-10713.b5", Size: 0x10000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "epr-10710.b2", Size: 0x10000, Region: "sprites", Offset: 0x20001, Stride: 2, Chunk: 1},
		{Name: "epr-10714.b6", Size: 0x10000, Region: "sprites", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "epr-10711.b3", Size: 0x10000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "epr-10715.b7", Size: 0x10000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-10712.b4", Size: 0x10000, Region: "sprites", Offset: 0x60001, Stride: 2, Chunk: 1},
		{Name: "epr-10716.b8", Size: 0x10000, Region: "sprites", Offset: 0x60000, Stride: 2, Chunk: 1},
	}
	s16ROMs61 = []ROM{
		{Name: "epr-10723.a7", Size: 0x8000, Region: "soundcpu"},
		{Name: "epr-10724.a8", Size: 0x8000, Region: "soundcpu", Offset: 0x10000},
		{Name: "epr-10725.a9", Size: 0x8000, Region: "soundcpu", Offset: 0x20000},
		{Name: "epr-10726.a10", Size: 0x8000, Region: "soundcpu", Offset: 0x30000},
	}
	s16ROMs62 = []ROM{
		{Name: "epr-13577.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-13576.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-13447.a8", Size: 0x20000, Region: "maincpu", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-13445.a6", Size: 0x20000, Region: "maincpu", Offset: 0x40001, Stride: 2, Chunk: 1},
	}
	s16ROMs63 = []ROM{
		{Name: "mpr-13450.a14", Size: 0x20000, Region: "gfx1"},
		{Name: "mpr-13465.b14", Size: 0x20000, Region: "gfx1", Offset: 0x20000},
		{Name: "mpr-13451.a15", Size: 0x20000, Region: "gfx1", Offset: 0x40000},
		{Name: "mpr-13466.b15", Size: 0x20000, Region: "gfx1", Offset: 0x60000},
		{Name: "mpr-13452.a16", Size: 0x20000, Region: "gfx1", Offset: 0x80000},
		{Name: "mpr-13467.b16", Size: 0x20000, Region: "gfx1", Offset: 0xA0000},
	}
	s16ROMs64 = []ROM{
		{Name: "mpr-13453.b1", Size: 0x20000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "mpr-13457.b5", Size: 0x20000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "mpr-13454.b2", Size: 0x20000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "mpr-13458.b6", Size: 0x20000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "mpr-13455.b3", Size: 0x20000, Region: "sprites", Offset: 0x80001, Stride: 2, Chunk: 1},
		{Name: "mpr-13459.b7", Size: 0x20000, Region: "sprites", Offset: 0x80000, Stride: 2, Chunk: 1},
		{Name: "mpr-13456.b4", Size: 0x20000, Region: "sprites", Offset: 0xC0001, Stride: 2, Chunk: 1},
		{Name: "mpr-13460.b8", Size: 0x20000, Region: "sprites", Offset: 0xC0000, Stride: 2, Chunk: 1},
		{Name: "mpr-13440.a1", Size: 0x20000, Region: "sprites", Offset: 0x100001, Stride: 2, Chunk: 1},
		{Name: "mpr-13461.b10", Size: 0x20000, Region: "sprites", Offset: 0x100000, Stride: 2, Chunk: 1},
		{Name: "mpr-13441.a2", Size: 0x20000, Region: "sprites", Offset: 0x140001, Stride: 2, Chunk: 1},
		{Name: "mpr-13462.b11", Size: 0x20000, Region: "sprites", Offset: 0x140000, Stride: 2, Chunk: 1},
		{Name: "mpr-13442.a3", Size: 0x20000, Region: "sprites", Offset: 0x180001, Stride: 2, Chunk: 1},
		{Name: "mpr-13463.b12", Size: 0x20000, Region: "sprites", Offset: 0x180000, Stride: 2, Chunk: 1},
		{Name: "mpr-13443.a4", Size: 0x20000, Region: "sprites", Offset: 0x1C0001, Stride: 2, Chunk: 1},
		{Name: "mpr-13464.b13", Size: 0x20000, Region: "sprites", Offset: 0x1C0000, Stride: 2, Chunk: 1},
	}
	s16ROMs65 = []ROM{
		{Name: "epr-13448.a10", Size: 0x8000, Region: "soundcpu"},
		{Name: "mpr-13449.a11", Size: 0x20000, Region: "soundcpu", Offset: 0x10000},
	}
	s16ROMs66 = []ROM{
		{Name: "epr-12517.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12516.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-12458.a8", Size: 0x20000, Region: "maincpu", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-12456.a6", Size: 0x20000, Region: "maincpu", Offset: 0x40001, Stride: 2, Chunk: 1},
	}
	s16ROMs67 = []ROM{
		{Name: "opr-12462.a14", Size: 0x10000, Region: "gfx1"},
		{Name: "opr-12463.a15", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "opr-12464.a16", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs68 = []ROM{
		{Name: "mpr-12465.b1", Size: 0x20000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "mpr-12467.b5", Size: 0x20000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "mpr-12466.b2", Size: 0x20000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "mpr-12468.b6", Size: 0x20000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
	}
	s16ROMs69 = []ROM{
		{Name: "epr-12459.a10", Size: 0x8000, Region: "soundcpu"},
		{Name: "mpr-12460.a11", Size: 0x20000, Region: "soundcpu", Offset: 0x10000},
		{Name: "mpr-12461.a12", Size: 0x20000, Region: "soundcpu", Offset: 0x30000},
	}
	s16ROMs70 = []ROM{
		{Name: "epr-12457.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12455.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-12458.a8", Size: 0x20000, Region: "maincpu", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-12456.a6", Size: 0x20000, Region: "maincpu", Offset: 0x40001, Stride: 2, Chunk: 1},
	}
	s16ROMs71 = []ROM{
		{Name: "epr-13921a.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-13919a.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-13922a.a8", Size: 0x20000, Region: "maincpu", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-13920a.a6", Size: 0x20000, Region: "maincpu", Offset: 0x40001, Stride: 2, Chunk: 1},
	}
	s16ROMs72 = []ROM{
		{Name: "opr-13862.a14", Size: 0x20000, Region: "gfx1"},
		{Name: "opr-13877.b14", Size: 0x20000, Region: "gfx1", Offset: 0x20000},
		{Name: "opr-13863.a15", Size: 0x20000, Region: "gfx1", Offset: 0x40000},
		{Name: "opr-13878.b15", Size: 0x20000, Region: "gfx1", Offset: 0x60000},
		{Name: "opr-13864.a16", Size: 0x20000, Region: "gfx1", Offset: 0x80000},
		{Name: "opr-13879.b16", Size: 0x20000, Region: "gfx1", Offset: 0xA0000},
	}
	s16ROMs73 = []ROM{
		{Name: "opr-13869.b5", Size: 0x20000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "opr-13865.b1", Size: 0x20000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "opr-13870.b6", Size: 0x20000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "opr-13866.b2", Size: 0x20000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "opr-13871.b7", Size: 0x20000, Region: "sprites", Offset: 0x80000, Stride: 2, Chunk: 1},
		{Name: "opr-13867.b3", Size: 0x20000, Region: "sprites", Offset: 0x80001, Stride: 2, Chunk: 1},
		{Name: "opr-13872.b8", Size: 0x20000, Region: "sprites", Offset: 0xC0000, Stride: 2, Chunk: 1},
		{Name: "opr-13868.b4", Size: 0x20000, Region: "sprites", Offset: 0xC0001, Stride: 2, Chunk: 1},
		{Name: "opr-13873.b10", Size: 0x20000, Region: "sprites", Offset: 0x100000, Stride: 2, Chunk: 1},
		{Name: "opr-13852.a1", Size: 0x20000, Region: "sprites", Offset: 0x100001, Stride: 2, Chunk: 1},
		{Name: "opr-13874.b11", Size: 0x20000, Region: "sprites", Offset: 0x140000, Stride: 2, Chunk: 1},
		{Name: "opr-13853.a2", Size: 0x20000, Region: "sprites", Offset: 0x140001, Stride: 2, Chunk: 1},
		{Name: "opr-13894.b12", Size: 0x20000, Region: "sprites", Offset: 0x180000, Stride: 2, Chunk: 1},
		{Name: "opr-13891.a3", Size: 0x20000, Region: "sprites", Offset: 0x180001, Stride: 2, Chunk: 1},
		{Name: "opr-13876.b13", Size: 0x20000, Region: "sprites", Offset: 0x1C0000, Stride: 2, Chunk: 1},
		{Name: "opr-13855.a4", Size: 0x20000, Region: "sprites", Offset: 0x1C0001, Stride: 2, Chunk: 1},
	}
	s16ROMs74 = []ROM{
		{Name: "epr-13892.a10", Size: 0x8000, Region: "soundcpu"},
		{Name: "opr-13893.a11", Size: 0x20000, Region: "soundcpu", Offset: 0x10000},
	}
	s16ROMs75 = []ROM{
		{Name: "epr-13858a.a7|epr-13858.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-13856a.a5|epr-13856.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-13859a.a8|epr-13859.a8", Size: 0x20000, Region: "maincpu", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-13857a.a6|epr-13857.a6", Size: 0x20000, Region: "maincpu", Offset: 0x40001, Stride: 2, Chunk: 1},
	}
	s16ROMs76 = []ROM{
		{Name: "opr-13869.b5", Size: 0x20000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "opr-13865.b1", Size: 0x20000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "opr-13870.b6", Size: 0x20000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "opr-13866.b2", Size: 0x20000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "opr-13871.b7", Size: 0x20000, Region: "sprites", Offset: 0x80000, Stride: 2, Chunk: 1},
		{Name: "opr-13867.b3", Size: 0x20000, Region: "sprites", Offset: 0x80001, Stride: 2, Chunk: 1},
		{Name: "opr-13872.b8", Size: 0x20000, Region: "sprites", Offset: 0xC0000, Stride: 2, Chunk: 1},
		{Name: "opr-13868.b4", Size: 0x20000, Region: "sprites", Offset: 0xC0001, Stride: 2, Chunk: 1},
		{Name: "opr-13873.b10", Size: 0x20000, Region: "sprites", Offset: 0x100000, Stride: 2, Chunk: 1},
		{Name: "opr-13852.a1", Size: 0x20000, Region: "sprites", Offset: 0x100001, Stride: 2, Chunk: 1},
		{Name: "opr-13874.b11", Size: 0x20000, Region: "sprites", Offset: 0x140000, Stride: 2, Chunk: 1},
		{Name: "opr-13853.a2", Size: 0x20000, Region: "sprites", Offset: 0x140001, Stride: 2, Chunk: 1},
		{Name: "opr-13875.b12", Size: 0x20000, Region: "sprites", Offset: 0x180000, Stride: 2, Chunk: 1},
		{Name: "opr-13854.a3", Size: 0x20000, Region: "sprites", Offset: 0x180001, Stride: 2, Chunk: 1},
		{Name: "opr-13876.b13", Size: 0x20000, Region: "sprites", Offset: 0x1C0000, Stride: 2, Chunk: 1},
		{Name: "opr-13855.a4", Size: 0x20000, Region: "sprites", Offset: 0x1C0001, Stride: 2, Chunk: 1},
	}
	s16ROMs77 = []ROM{
		{Name: "epr-13860.a10", Size: 0x8000, Region: "soundcpu"},
		{Name: "opr-13061.a11", Size: 0x20000, Region: "soundcpu", Offset: 0x10000},
	}
	s16ROMs78 = []ROM{
		{Name: "cotton.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "cotton.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "cotton.a8", Size: 0x20000, Region: "maincpu", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "cotton.a6", Size: 0x20000, Region: "maincpu", Offset: 0x40001, Stride: 2, Chunk: 1},
	}
	s16ROMs79 = []ROM{
		{Name: "epr-11191.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-11190.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-11915.a8", Size: 0x20000, Region: "maincpu", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-11913.a6", Size: 0x20000, Region: "maincpu", Offset: 0x40001, Stride: 2, Chunk: 1},
	}
	s16ROMs80 = []ROM{
		{Name: "mpr-11917.a14", Size: 0x10000, Region: "gfx1"},
		{Name: "mpr-11918.a15", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "mpr-11919.a16", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs81 = []ROM{
		{Name: "mpr-11920.b1", Size: 0x20000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "mpr-11922.b5", Size: 0x20000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "mpr-11921.b2", Size: 0x20000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "mpr-11923.b6", Size: 0x20000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
	}
	s16ROMs82 = []ROM{
		{Name: "epr-11916.a10", Size: 0x8000, Region: "soundcpu"},
	}
	s16ROMs83 = []ROM{
		{Name: "epr-12189.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12188.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-11915.a8", Size: 0x20000, Region: "maincpu", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-11913.a6", Size: 0x20000, Region: "maincpu", Offset: 0x40001, Stride: 2, Chunk: 1},
	}
	s16ROMs84 = []ROM{
		{Name: "epr-12659.a2|epr-12659.bin", Size: 0x40000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12658.a1|epr-12658.bin", Size: 0x40000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs85 = []ROM{
		{Name: "mpr-12624.b11", Size: 0x40000, Region: "gfx1"},
		{Name: "mpr-12625.b12", Size: 0x40000, Region: "gfx1", Offset: 0x40000},
		{Name: "mpr-12626.b13", Size: 0x40000, Region: "gfx1", Offset: 0x80000},
	}
	s16ROMs86 = []ROM{
		{Name: "mpr-12618.b1", Size: 0x40000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "mpr-12621.b4", Size: 0x40000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "mpr-12619.b2", Size: 0x40000, Region: "sprites", Offset: 0x80001, Stride: 2, Chunk: 1},
		{Name: "mpr-12622.b5", Size: 0x40000, Region: "sprites", Offset: 0x80000, Stride: 2, Chunk: 1},
		{Name: "mpr-12620.b3", Size: 0x40000, Region: "sprites", Offset: 0x100001, Stride: 2, Chunk: 1},
		{Name: "mpr-12623.b6", Size: 0x40000, Region: "sprites", Offset: 0x100000, Stride: 2, Chunk: 1},
	}
	s16ROMs87 = []ROM{
		{Name: "epr-12617.a13", Size: 0x8000, Region: "soundcpu"},
		{Name: "mpr-12616.a11", Size: 0x40000, Region: "soundcpu", Offset: 0x10000},
	}
	s16ROMs88 = []ROM{
		{Name: "epr-12615.a2", Size: 0x40000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12614.a1", Size: 0x40000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs89 = []ROM{
		{Name: "epr-12657.a2", Size: 0x40000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12656.a1", Size: 0x40000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs90 = []ROM{
		{Name: "epr-7385a.43", Size: 0x8000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-7382a.26", Size: 0x8000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-7386a.42", Size: 0x8000, Region: "maincpu", Offset: 0x10000, Stride: 2, Chunk: 1},
		{Name: "epr-7383a.25", Size: 0x8000, Region: "maincpu", Offset: 0x10001, Stride: 2, Chunk: 1},
		{Name: "epr-7387.41", Size: 0x8000, Region: "maincpu", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "epr-7384.24", Size: 0x8000, Region: "maincpu", Offset: 0x20001, Stride: 2, Chunk: 1},
	}
	s16ROMs91 = []ROM{
		{Name: "epr-7388.95", Size: 0x8000, Region: "gfx1"},
		{Name: "epr-7389.94", Size: 0x8000, Region: "gfx1", Offset: 0x8000},
		{Name: "epr-7390.93", Size: 0x8000, Region: "gfx1", Offset: 0x10000},
	}
	s16ROMs92 = []ROM{
		{Name: "epr-7392.10", Size: 0x8000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-7396.11", Size: 0x8000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "epr-7393.17", Size: 0x8000, Region: "sprites", Offset: 0x10001, Stride: 2, Chunk: 1},
		{Name: "epr-7397.18", Size: 0x8000, Region: "sprites", Offset: 0x10000, Stride: 2, Chunk: 1},
		{Name: "epr-7394.23", Size: 0x8000, Region: "sprites", Offset: 0x20001, Stride: 2, Chunk: 1},
		{Name: "epr-7398.24", Size: 0x8000, Region: "sprites", Offset: 0x20000, Stride: 2, Chunk: 1},
	}
	s16ROMs93 = []ROM{
		{Name: "epr-7535a.12", Size: 0x8000, Region: "soundcpu"},
	}
	s16ROMs94 = []ROM{
		{Name: "epr-7385.43", Size: 0x8000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-7382.26", Size: 0x8000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-7386.42", Size: 0x8000, Region: "maincpu", Offset: 0x10000, Stride: 2, Chunk: 1},
		{Name: "epr-7383.25", Size: 0x8000, Region: "maincpu", Offset: 0x10001, Stride: 2, Chunk: 1},
		{Name: "epr-7387.41", Size: 0x8000, Region: "maincpu", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "epr-7384.24", Size: 0x8000, Region: "maincpu", Offset: 0x20001, Stride: 2, Chunk: 1},
	}
	s16ROMs95 = []ROM{
		{Name: "epr-7535.12", Size: 0x8000, Region: "soundcpu"},
	}
	s16ROMs96 = []ROM{
		{Name: "epr-12599b.a4", Size: 0x10000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12598b.a1", Size: 0x10000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs97 = []ROM{
		{Name: "opr-12593.a14", Size: 0x10000, Region: "gfx1"},
		{Name: "opr-12594.a15", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "opr-12595.a16", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs98 = []ROM{
		{Name: "opr-12596.b1", Size: 0x10000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "opr-12597.b5", Size: 0x10000, Region: "sprites", Stride: 2, Chunk: 1},
	}
	s16ROMs99 = []ROM{
		{Name: "epr-12592.a10", Size: 0x8000, Region: "soundcpu"},
	}
	s16ROMs100 = []ROM{
		{Name: "epr-12591b.a7", Size: 0x10000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12590b.a5", Size: 0x10000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs101 = []ROM{
		{Name: "epr-14612.a7|epr-14612.bin", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-14610.a5|epr-14610.bin", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-14613.a8|epr-14613.bin", Size: 0x20000, Region: "maincpu", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-14611.a6|epr-14611.bin", Size: 0x20000, Region: "maincpu", Offset: 0x40001, Stride: 2, Chunk: 1},
	}
	s16ROMs102 = []ROM{
		{Name: "epr-14616.a14|epr-14616.bin", Size: 0x20000, Region: "gfx1"},
		{Name: "epr-14625.b14|epr-14625.bin", Size: 0x20000, Region: "gfx1", Offset: 0x20000},
		{Name: "epr-14617.a15|epr-14617.bin", Size: 0x20000, Region: "gfx1", Offset: 0x40000},
		{Name: "epr-14626.b15|epr-14626.bin", Size: 0x20000, Region: "gfx1", Offset: 0x60000},
		{Name: "epr-14618.a16|epr-14618.bin", Size: 0x20000, Region: "gfx1", Offset: 0x80000},
		{Name: "epr-14627.b16|epr-14627.bin", Size: 0x20000, Region: "gfx1", Offset: 0xA0000},
	}
	s16ROMs103 = []ROM{
		{Name: "epr-14619.b1|epr-14619.bin", Size: 0x40000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-14622.b5|epr-14622.bin", Size: 0x40000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "epr-14620.b2|epr-14620.bin", Size: 0x40000, Region: "sprites", Offset: 0x80001, Stride: 2, Chunk: 1},
		{Name: "epr-14623.b6|epr-14623.bin", Size: 0x40000, Region: "sprites", Offset: 0x80000, Stride: 2, Chunk: 1},
		{Name: "epr-14621.b3|epr-14621.bin", Size: 0x40000, Region: "sprites", Offset: 0x100001, Stride: 2, Chunk: 1},
		{Name: "epr-14624.b7|epr-14624.bin", Size: 0x40000, Region: "sprites", Offset: 0x100000, Stride: 2, Chunk: 1},
	}
	s16ROMs104 = []ROM{
		{Name: "epr-14614.a10|epr-14614.bin", Size: 0x10000, Region: "soundcpu"},
		{Name: "epr-14615.a11|epr-14615.bin", Size: 0x20000, Region: "soundcpu", Offset: 0x10000},
	}
	s16ROMs105 = []ROM{
		{Name: "epr-12201.rom", Size: 0x8000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12200.rom", Size: 0x8000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs106 = []ROM{
		{Name: "epr-12202.rom", Size: 0x10000, Region: "gfx1"},
		{Name: "epr-12203.rom", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "epr-12204.rom", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs107 = []ROM{
		{Name: "epr-12169.b1", Size: 0x8000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-12170.b5", Size: 0x8000, Region: "sprites", Stride: 2, Chunk: 1},
	}
	s16ROMs108 = []ROM{
		{Name: "epr-12205.rom", Size: 0x8000, Region: "soundcpu"},
	}
	s16ROMs109 = []ROM{
		{Name: "epr-12163.a1", Size: 0x8000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-12164.a4", Size: 0x8000, Region: "maincpu", Stride: 2, Chunk: 1},
	}
	s16ROMs110 = []ROM{
		{Name: "epr-12165.b9", Size: 0x10000, Region: "gfx1"},
		{Name: "epr-12166.b10", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "epr-12167.b11", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs111 = []ROM{
		{Name: "epr-12168.a7", Size: 0x8000, Region: "soundcpu"},
	}
	s16ROMs112 = []ROM{
		{Name: "epr-12193.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12192.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs113 = []ROM{
		{Name: "mpr-12194.b1|obj0-o.rom", Size: 0x10000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "mpr-12195.b5|obj0-e.rom", Size: 0x10000, Region: "sprites", Stride: 2, Chunk: 1},
	}
	s16ROMs114 = []ROM{
		{Name: "epr-12201a.43", Size: 0x8000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12200a.26", Size: 0x8000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs115 = []ROM{
		{Name: "epr-12327.a7|12327.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12326.a5|12326.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs116 = []ROM{
		{Name: "opr-12268.a14|12268.a14", Size: 0x10000, Region: "gfx1"},
		{Name: "opr-12269.a15|12269.a15", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "opr-12270.a16|12270.a16", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs117 = []ROM{
		{Name: "opr-12279.b1|12279.b1", Size: 0x10000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "opr-12283.b5|12283.b5", Size: 0x10000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "opr-12278.b2|12278.b2", Size: 0x10000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "opr-12282.b6|12282.b6", Size: 0x10000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "opr-12277.b3|12277.b3", Size: 0x10000, Region: "sprites", Offset: 0x80001, Stride: 2, Chunk: 1},
		{Name: "opr-12281.b7|12281.b7", Size: 0x10000, Region: "sprites", Offset: 0x80000, Stride: 2, Chunk: 1},
		{Name: "opr-12276.b4|12276.b4", Size: 0x10000, Region: "sprites", Offset: 0xC0001, Stride: 2, Chunk: 1},
		{Name: "opr-12280.b8|12280.b8", Size: 0x10000, Region: "sprites", Offset: 0xC0000, Stride: 2, Chunk: 1},
	}
	s16ROMs118 = []ROM{
		{Name: "epr-12328.a10", Size: 0x8000, Region: "soundcpu"},
		{Name: "opr-12329.a11|12329.a11", Size: 0x10000, Region: "soundcpu", Offset: 0x10000},
		{Name: "opr-12330.a12|12330.a12", Size: 0x10000, Region: "soundcpu", Offset: 0x30000},
	}
	s16ROMs119 = []ROM{
		{Name: "epr-12259.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12258.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs120 = []ROM{
		{Name: "epr-12124.a14", Size: 0x10000, Region: "gfx1"},
		{Name: "epr-12125.a15", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "epr-12126.a16", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs121 = []ROM{
		{Name: "epr-12090.b1", Size: 0x10000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-12094.b5", Size: 0x10000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "epr-12091.b2", Size: 0x10000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "epr-12095.b6", Size: 0x10000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-12092.b3", Size: 0x10000, Region: "sprites", Offset: 0x80001, Stride: 2, Chunk: 1},
		{Name: "epr-12096.b7", Size: 0x10000, Region: "sprites", Offset: 0x80000, Stride: 2, Chunk: 1},
		{Name: "epr-12093.b4", Size: 0x10000, Region: "sprites", Offset: 0xC0001, Stride: 2, Chunk: 1},
		{Name: "epr-12097.b8", Size: 0x10000, Region: "sprites", Offset: 0xC0000, Stride: 2, Chunk: 1},
	}
	s16ROMs122 = []ROM{
		{Name: "epr-12127.a10", Size: 0x8000, Region: "soundcpu"},
	}
	s16ROMs123 = []ROM{
		{Name: "epr-12084.bin", Size: 0x10000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12082.bin", Size: 0x10000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-12085.bin", Size: 0x10000, Region: "maincpu", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "epr-12083.bin", Size: 0x10000, Region: "maincpu", Offset: 0x20001, Stride: 2, Chunk: 1},
	}
	s16ROMs124 = []ROM{
		{Name: "epr-12086.bin", Size: 0x10000, Region: "gfx1"},
		{Name: "epr-12087.bin", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "epr-12088.bin", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs125 = []ROM{
		{Name: "epr-12090.b1", Size: 0x10000, Region: "sprites", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-12094.b5", Size: 0x10000, Region: "sprites", Stride: 2, Chunk: 1},
		{Name: "epr-12091.b2", Size: 0x10000, Region: "sprites", Offset: 0x20001, Stride: 2, Chunk: 1},
		{Name: "epr-12095.b6", Size: 0x10000, Region: "sprites", Offset: 0x20000, Stride: 2, Chunk: 1},
		{Name: "epr-12092.b3", Size: 0x10000, Region: "sprites", Offset: 0x40001, Stride: 2, Chunk: 1},
		{Name: "epr-12096.b7", Size: 0x10000, Region: "sprites", Offset: 0x40000, Stride: 2, Chunk: 1},
		{Name: "epr-12093.b4", Size: 0x10000, Region: "sprites", Offset: 0x60001, Stride: 2, Chunk: 1},
		{Name: "epr-12097.b8", Size: 0x10000, Region: "sprites", Offset: 0x60000, Stride: 2, Chunk: 1},
	}
	s16ROMs126 = []ROM{
		{Name: "epr-12089.bin", Size: 0x8000, Region: "soundcpu"},
	}
	s16ROMs127 = []ROM{
		{Name: "epr-12098.a1", Size: 0x10000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
		{Name: "epr-12100.a4|epr-12100.a6", Size: 0x10000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12099.a2", Size: 0x10000, Region: "maincpu", Offset: 0x20001, Stride: 2, Chunk: 1},
		{Name: "epr-12101.a5", Size: 0x10000, Region: "maincpu", Offset: 0x20000, Stride: 2, Chunk: 1},
	}
	s16ROMs128 = []ROM{
		{Name: "epr-12124.b9", Size: 0x10000, Region: "gfx1"},
		{Name: "epr-12125.b10", Size: 0x10000, Region: "gfx1", Offset: 0x10000},
		{Name: "epr-12126.b11", Size: 0x10000, Region: "gfx1", Offset: 0x20000},
	}
	s16ROMs129 = []ROM{
		{Name: "epr-12127.a7", Size: 0x8000, Region: "soundcpu"},
	}
	s16ROMs130 = []ROM{
		{Name: "epr-12137.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12136.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
	s16ROMs131 = []ROM{
		{Name: "epr-12131.a7", Size: 0x20000, Region: "maincpu", Stride: 2, Chunk: 1},
		{Name: "epr-12128.a5", Size: 0x20000, Region: "maincpu", Offset: 0x1, Stride: 2, Chunk: 1},
	}
)
