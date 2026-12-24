package arcade

// The CPS-1 and CPS-2 sets, by the names the arcade ROM set lists give them.
// A chip that older lists name otherwise has both names. Chips that several
// sets share are listed once, by region.

func init() {
	cps1(&Set{Name: "forgottn", Title: "Forgotten Worlds (World, newer)", Year: "1988", Maker: "Capcom", Dips: 0xFFFCFF}, cpsKind{b: cpsB01, mapper: cpsPalLW621, hz: 10000000, pad: cpsPadDial, stars: 0x208000, test: 0x004000},
		cpsROMs0, cpsROMs1, cpsROMs2, cpsROMs3)
	cps1(&Set{Name: "forgottna", Title: "Forgotten Worlds (World)", Year: "1988", Maker: "Capcom", Parent: "forgottn", Dips: 0xFFFCFF}, cpsKind{b: cpsB01, mapper: cpsPalLW621, hz: 10000000, pad: cpsPadDial, stars: 0x208000, test: 0x004000},
		cpsROMs4, cpsROMs5, cpsROMs6, cpsROMs3)
	cps1(&Set{Name: "forgottnu", Title: "Forgotten Worlds (USA, B-Board 88621B-2, Rev. C)", Year: "1988", Maker: "Capcom", Parent: "forgottn", Dips: 0xFFFCFF}, cpsKind{b: cpsB01, mapper: cpsPalLW621, hz: 10000000, pad: cpsPadDial, stars: 0x208000, test: 0x004000},
		cpsROMs7, cpsROMs8, cpsROMs6, cpsROMs3)
	cps1(&Set{Name: "forgottnue", Title: "Forgotten Worlds (USA, B-Board 88618B-2, Rev. E)", Year: "1988", Maker: "Capcom", Parent: "forgottn", Dips: 0xFFFCFF}, cpsKind{b: cpsB01, mapper: cpsPalLWCHR, hz: 10000000, pad: cpsPadDial, stars: 0x208000, test: 0x004000},
		cpsROMs9, cpsROMs10, cpsROMs11, cpsROMs12)
	cps1(&Set{Name: "forgottnuc", Title: "Forgotten Worlds (USA, B-Board 88618B-2, Rev. C)", Year: "1988", Maker: "Capcom", Parent: "forgottn", Dips: 0xFFFCFF}, cpsKind{b: cpsB01, mapper: cpsPalLWCHR, hz: 10000000, pad: cpsPadDial, stars: 0x208000, test: 0x004000},
		cpsROMs13, cpsROMs10, cpsROMs11, cpsROMs12)
	cps1(&Set{Name: "forgottnua", Title: "Forgotten Worlds (USA, B-Board 88618B-2, Rev. A)", Year: "1988", Maker: "Capcom", Parent: "forgottn", Dips: 0xFFFCFF}, cpsKind{b: cpsB01, mapper: cpsPalLWCHR, hz: 10000000, pad: cpsPadDial, stars: 0x208000, test: 0x004000},
		cpsROMs14, cpsROMs10, cpsROMs15, cpsROMs12)
	cps1(&Set{Name: "forgottnuaa", Title: "Forgotten Worlds (USA, B-Board 88618B-2, Rev. AA)", Year: "1988", Maker: "Capcom", Parent: "forgottn", Dips: 0xFFFCFF}, cpsKind{b: cpsB01, mapper: cpsPalLWCHR, hz: 10000000, pad: cpsPadDial, stars: 0x208000, test: 0x004000},
		cpsROMs16, cpsROMs10, cpsROMs15, cpsROMs12)
	cps1(&Set{Name: "forgottnj", Title: "Forgotten Worlds (Japan) (English prototype)", Year: "1988", Maker: "Capcom", Parent: "forgottn", Dips: 0xFFFFFC}, cpsKind{b: cpsB01, mapper: cpsPalLWCHR, hz: 10000000, pad: cpsPadDial, stars: 0x208000, test: 0x000080},
		cpsROMs17, cpsROMs10, cpsROMs18, cpsROMs12)
	cps1(&Set{Name: "lostwrld", Title: "Lost Worlds (Japan)", Year: "1988", Maker: "Capcom", Parent: "forgottn", Dips: 0xFFFCFF}, cpsKind{b: cpsB01, mapper: cpsPalLWCHR, hz: 10000000, pad: cpsPadDial, stars: 0x208000, test: 0x004000},
		cpsROMs19, cpsROMs10, cpsROMs20, cpsROMs21)
	cps1(&Set{Name: "lostwrldo", Title: "Lost Worlds (Japan Old Ver.)", Year: "1988", Maker: "Capcom", Parent: "forgottn", Dips: 0xFFFCFF}, cpsKind{b: cpsB01, mapper: cpsPalLWCHR, hz: 10000000, pad: cpsPadDial, stars: 0x208000, test: 0x004000},
		cpsROMs22, cpsROMs10, cpsROMs20, cpsROMs21)
	cps1(&Set{Name: "ghouls", Title: "Ghouls'n Ghosts (World)", Year: "1988", Maker: "Capcom", Dips: 0xFFFDFF}, cpsKind{b: cpsB01, mapper: cpsPalDM620, hz: 10000000, test: 0x800000},
		cpsROMs23, cpsROMs24, cpsROMs25)
	cps1(&Set{Name: "ghoulsu", Title: "Ghouls'n Ghosts (USA)", Year: "1988", Maker: "Capcom", Parent: "ghouls", Dips: 0xFFCFFF}, cpsKind{b: cpsB01, mapper: cpsPalDM620, hz: 10000000, test: 0x800000},
		cpsROMs26, cpsROMs24, cpsROMs25)
	cps1(&Set{Name: "daimakai", Title: "Daimakaimura (Japan)", Year: "1988", Maker: "Capcom", Parent: "ghouls", Dips: 0xFFFDFF}, cpsKind{b: cpsB01, mapper: cpsPalDM22A, hz: 10000000, test: 0x800000},
		cpsROMs27, cpsROMs28, cpsROMs29)
	cps1(&Set{Name: "daimakair", Title: "Daimakaimura (Japan Resale Ver.)", Year: "1988", Maker: "Capcom", Parent: "ghouls", Dips: 0xFFFDFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalDAM63B, hz: 12000000, test: 0x800000},
		cpsROMs30, cpsROMs31, cpsROMs32)
	cps1(&Set{Name: "strider", Title: "Strider (USA, B-Board 89624B-2)", Year: "1989", Maker: "Capcom", Dips: 0xFF8DFF}, cpsKind{b: cpsB01, mapper: cpsPalST24M1, hz: 10000000, stars: 0x8000, test: 0x800000},
		cpsROMs33, cpsROMs34, cpsROMs35, cpsROMs36)
	cps1(&Set{Name: "striderua", Title: "Strider (USA, B-Board 89624B-3)", Year: "1989", Maker: "Capcom", Parent: "strider", Dips: 0xFF8DFF}, cpsKind{b: cpsB01, mapper: cpsPalST24M1, hz: 10000000, stars: 0x8000, test: 0x800000},
		cpsROMs37, cpsROMs34, cpsROMs38, cpsROMs36)
	cps1(&Set{Name: "strideruc", Title: "Strider (USA, B-Board 90629B-3, buggy Street Fighter II conversion)", Year: "1989", Maker: "bootleg (Capcom)", Parent: "strider", Dips: 0xFF8DFF}, cpsKind{b: cpsB17, mapper: cpsPalST24M1, hz: 10000000, test: 0x800000},
		cpsROMs39, cpsROMs40, cpsROMs41, cpsROMs36)
	cps1(&Set{Name: "striderj", Title: "Strider Hiryu (Japan)", Year: "1989", Maker: "Capcom", Parent: "strider", Dips: 0xFF8DFF}, cpsKind{b: cpsB01, mapper: cpsPalST22B, hz: 10000000, stars: 0x8000, test: 0x800000},
		cpsROMs42, cpsROMs43, cpsROMs44, cpsROMs45)
	cps1(&Set{Name: "striderjr", Title: "Strider Hiryu (Japan Resale Ver.)", Year: "1989", Maker: "Capcom", Parent: "strider", Dips: 0xFF8DFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalST24M1, hz: 12000000, stars: 0x8000, test: 0x800000},
		cpsROMs46, cpsROMs47, cpsROMs48, cpsROMs49)
	cps1(&Set{Name: "dynwar", Title: "Dynasty Wars (USA, B-Board 89624B-?)", Year: "1989", Maker: "Capcom", Dips: 0xFFFFFF}, cpsKind{b: cpsB02, mapper: cpsPalTK24B1, hz: 10000000, test: 0x800000},
		cpsROMs50, cpsROMs51, cpsROMs52, cpsROMs53)
	cps1(&Set{Name: "dynwara", Title: "Dynasty Wars (USA, B-Board 88622B-3)", Year: "1989", Maker: "Capcom", Parent: "dynwar", Dips: 0xFFFFFF}, cpsKind{b: cpsB02, mapper: cpsPalTK22B, hz: 10000000, test: 0x800000},
		cpsROMs54, cpsROMs55, cpsROMs56, cpsROMs57)
	cps1(&Set{Name: "dynwarj", Title: "Tenchi wo Kurau (Japan)", Year: "1989", Maker: "Capcom", Parent: "dynwar", Dips: 0xFFFFFF}, cpsKind{b: cpsB02, mapper: cpsPalTK22B, hz: 10000000, test: 0x800000},
		cpsROMs58, cpsROMs59, cpsROMs56, cpsROMs60)
	cps1(&Set{Name: "dynwarjr", Title: "Tenchi wo Kurau (Japan Resale Ver.)", Year: "1989", Maker: "Capcom", Parent: "dynwar", Dips: 0xFFFFFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalTK22B, hz: 12000000, test: 0x800000},
		cpsROMs61, cpsROMs62, cpsROMs63, cpsROMs64)
	cps1(&Set{Name: "willow", Title: "Willow (World)", Year: "1989", Maker: "Capcom", Dips: 0xFAFFFF}, cpsKind{b: cpsB03, mapper: cpsPalWL24B, hz: 10000000, test: 0x800000},
		cpsROMs65, cpsROMs66, cpsROMs67, cpsROMs68)
	cps1(&Set{Name: "willowu", Title: "Willow (USA)", Year: "1989", Maker: "Capcom", Parent: "willow", Dips: 0xFAFFFF}, cpsKind{b: cpsB03, mapper: cpsPalWL24B, hz: 10000000, test: 0x800000},
		cpsROMs69, cpsROMs66, cpsROMs67, cpsROMs68)
	cps1(&Set{Name: "willowuo", Title: "Willow (USA Old Ver.)", Year: "1989", Maker: "Capcom", Parent: "willow", Dips: 0xFAFFFF}, cpsKind{b: cpsB03, mapper: cpsPalWL24B, hz: 10000000, test: 0x800000},
		cpsROMs70, cpsROMs66, cpsROMs67, cpsROMs68)
	cps1(&Set{Name: "willowj", Title: "Willow (Japan)", Year: "1989", Maker: "Capcom", Parent: "willow", Dips: 0xFAFFFF}, cpsKind{b: cpsB03, mapper: cpsPalWL22B, hz: 10000000, test: 0x800000},
		cpsROMs71, cpsROMs72, cpsROMs73, cpsROMs74)
	cps1(&Set{Name: "unsquad", Title: "U.N. Squadron (USA)", Year: "1989", Maker: "Capcom", Dips: 0x9FFCFF}, cpsKind{b: cpsB11, mapper: cpsPalAR24B, hz: 10000000, test: 0x800000},
		cpsROMs75, cpsROMs76, cpsROMs77, cpsROMs78)
	cps1(&Set{Name: "area88", Title: "Area 88 (Japan)", Year: "1989", Maker: "Capcom", Parent: "unsquad", Dips: 0x9FFCFF}, cpsKind{b: cpsB11, mapper: cpsPalAR22B, hz: 10000000, test: 0x800000},
		cpsROMs79, cpsROMs80, cpsROMs81, cpsROMs82)
	cps1(&Set{Name: "area88r", Title: "Area 88 (Japan Resale Ver.)", Year: "1989", Maker: "Capcom", Parent: "unsquad", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalAR22B, hz: 12000000, test: 0x800000},
		cpsROMs83, cpsROMs84, cpsROMs85, cpsROMs86)
	cps1(&Set{Name: "ffight", Title: "Final Fight (World, set 1)", Year: "1989", Maker: "Capcom", Dips: 0x9FF4FF}, cpsKind{b: cpsB04, mapper: cpsPalS224B, hz: 10000000, test: 0x800000},
		cpsROMs87, cpsROMs88, cpsROMs89, cpsROMs90)
	cps1(&Set{Name: "ffighta", Title: "Final Fight (World, set 2)", Year: "1989", Maker: "Capcom", Parent: "ffight", Dips: 0x9FF4FF}, cpsKind{b: cpsB04, mapper: cpsPalS224B, hz: 10000000, test: 0x800000},
		cpsROMs91, cpsROMs88, cpsROMs92, cpsROMs90)
	cps1(&Set{Name: "ffightu", Title: "Final Fight (USA, set 1)", Year: "1989", Maker: "Capcom", Parent: "ffight", Dips: 0x9FF4FF}, cpsKind{b: cpsB04, mapper: cpsPalS224B, hz: 10000000, test: 0x800000},
		cpsROMs93, cpsROMs88, cpsROMs89, cpsROMs90)
	cps1(&Set{Name: "ffightu1", Title: "Final Fight (USA, set 2)", Year: "1989", Maker: "Capcom", Parent: "ffight", Dips: 0x9FF4FF}, cpsKind{b: cpsB04, mapper: cpsPalS224B, hz: 10000000, test: 0x800000},
		cpsROMs94, cpsROMs88, cpsROMs89, cpsROMs90)
	cps1(&Set{Name: "ffightua", Title: "Final Fight (USA 900112)", Year: "1989", Maker: "Capcom", Parent: "ffight", Dips: 0x9FF4FF}, cpsKind{b: cpsB01, mapper: cpsPalS224B, hz: 10000000, test: 0x800000},
		cpsROMs95, cpsROMs88, cpsROMs89, cpsROMs90)
	cps1(&Set{Name: "ffightub", Title: "Final Fight (USA 900424)", Year: "1989", Maker: "Capcom", Parent: "ffight", Dips: 0x9FF4FF}, cpsKind{b: cpsB03, mapper: cpsPalS224B, hz: 10000000, test: 0x800000},
		cpsROMs96, cpsROMs88, cpsROMs97, cpsROMs90)
	cps1(&Set{Name: "ffightuc", Title: "Final Fight (USA 900613)", Year: "1989", Maker: "Capcom", Parent: "ffight", Dips: 0x9FF4FF}, cpsKind{b: cpsB05, mapper: cpsPalS224B, hz: 10000000, test: 0x800000},
		cpsROMs98, cpsROMs88, cpsROMs99, cpsROMs90)
	cps1(&Set{Name: "ffightj", Title: "Final Fight (Japan)", Year: "1989", Maker: "Capcom", Parent: "ffight", Dips: 0x9FF4FF}, cpsKind{b: cpsB04, mapper: cpsPalS222B, hz: 10000000, test: 0x800000},
		cpsROMs100, cpsROMs101, cpsROMs102, cpsROMs103)
	cps1(&Set{Name: "ffightj1", Title: "Final Fight (Japan 900112)", Year: "1989", Maker: "Capcom", Parent: "ffight", Dips: 0x9FF4FF}, cpsKind{b: cpsB01, mapper: cpsPalS222B, hz: 10000000, test: 0x800000},
		cpsROMs104, cpsROMs101, cpsROMs105, cpsROMs106)
	cps1(&Set{Name: "ffightj2", Title: "Final Fight (Japan 900305)", Year: "1989", Maker: "Capcom", Parent: "ffight", Dips: 0x9FF4FF}, cpsKind{b: cpsB02, mapper: cpsPalS222B, hz: 10000000, test: 0x800000},
		cpsROMs107, cpsROMs108, cpsROMs109, cpsROMs110)
	cps1(&Set{Name: "ffightj3", Title: "Final Fight (Japan 900405)", Year: "1989", Maker: "Capcom", Parent: "ffight", Dips: 0x9FF4FF}, cpsKind{b: cpsB03, mapper: cpsPalS222B, hz: 10000000, test: 0x800000},
		cpsROMs111, cpsROMs108, cpsROMs112, cpsROMs113)
	cps1(&Set{Name: "ffightj4", Title: "Final Fight (Japan 900613)", Year: "1989", Maker: "Capcom", Parent: "ffight", Dips: 0x9FF4FF}, cpsKind{b: cpsB05, mapper: cpsPalS222B, hz: 10000000, test: 0x800000},
		cpsROMs114, cpsROMs115, cpsROMs112, cpsROMs116)
	cps1(&Set{Name: "ffightjh", Title: "Street Smart / Final Fight (Japan, hack)", Year: "1989", Maker: "bootleg", Parent: "ffight", Dips: 0x9FF4FF}, cpsKind{b: cpsB01, mapper: cpsPalS224B, hz: 10000000, test: 0x800000},
		cpsROMs117, cpsROMs118, cpsROMs119, cpsROMs90)
	cps1(&Set{Name: "ffightae", Title: "Final Fight 30th Anniversary Edition (World, hack)", Year: "2019", Maker: "hack", Parent: "ffight", Dips: 0x9FF4FF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS224B, hz: 12000000, test: 0x800000},
		cpsROMs120, cpsROMs88, cpsROMs89, cpsROMs90)
	cps1(&Set{Name: "1941", Title: "1941: Counter Attack (World 900227)", Year: "1990", Maker: "Capcom", Rotate: 90, Dips: 0x9FFCFF}, cpsKind{b: cpsB05, mapper: cpsPalYI24B, hz: 10000000, rotate: true, test: 0x800000},
		cpsROMs121, cpsROMs122, cpsROMs123, cpsROMs124)
	cps1(&Set{Name: "1941r1", Title: "1941: Counter Attack (World)", Year: "1990", Maker: "Capcom", Parent: "1941", Rotate: 90, Dips: 0x9FFCFF}, cpsKind{b: cpsB05, mapper: cpsPalYI24B, hz: 10000000, rotate: true, test: 0x800000},
		cpsROMs125, cpsROMs122, cpsROMs123, cpsROMs124)
	cps1(&Set{Name: "1941u", Title: "1941: Counter Attack (USA 900227)", Year: "1990", Maker: "Capcom", Parent: "1941", Rotate: 90, Dips: 0x9FFCFF}, cpsKind{b: cpsB05, mapper: cpsPalYI24B, hz: 10000000, rotate: true, test: 0x800000},
		cpsROMs126, cpsROMs122, cpsROMs123, cpsROMs127)
	cps1(&Set{Name: "1941j", Title: "1941: Counter Attack (Japan)", Year: "1990", Maker: "Capcom", Parent: "1941", Rotate: 90, Dips: 0x9FFCFF}, cpsKind{b: cpsB05, mapper: cpsPalYI22B, hz: 10000000, rotate: true, test: 0x800000},
		cpsROMs128, cpsROMs129, cpsROMs130, cpsROMs131)
	cps1(&Set{Name: "mercs", Title: "Mercs (World 900302)", Year: "1990", Maker: "Capcom", Rotate: 90, Dips: 0x9FFCFF}, cpsKind{b: cpsB12, mapper: cpsPalO224B, hz: 10000000, rotate: true, test: 0x800000},
		cpsROMs132, cpsROMs133, cpsROMs134, cpsROMs135)
	cps1(&Set{Name: "mercsu", Title: "Mercs (USA 900608)", Year: "1990", Maker: "Capcom", Parent: "mercs", Rotate: 90, Dips: 0x9FFCFF}, cpsKind{b: cpsB12, mapper: cpsPalO224B, hz: 10000000, rotate: true, test: 0x800000},
		cpsROMs136, cpsROMs133, cpsROMs134, cpsROMs135)
	cps1(&Set{Name: "mercsur1", Title: "Mercs (USA 900302)", Year: "1990", Maker: "Capcom", Parent: "mercs", Rotate: 90, Dips: 0x9FFCFF}, cpsKind{b: cpsB12, mapper: cpsPalO224B, hz: 10000000, rotate: true, test: 0x800000},
		cpsROMs137, cpsROMs133, cpsROMs134, cpsROMs135)
	cps1(&Set{Name: "mercsj", Title: "Senjou no Ookami II (Japan 900302)", Year: "1990", Maker: "Capcom", Parent: "mercs", Rotate: 90, Dips: 0x9FFCFF}, cpsKind{b: cpsB12, mapper: cpsPalO224B, hz: 10000000, rotate: true, test: 0x800000},
		cpsROMs138, cpsROMs139, cpsROMs140, cpsROMs141)
	cps1(&Set{Name: "mtwins", Title: "Mega Twins (World 900619)", Year: "1990", Maker: "Capcom", Dips: 0x9FDCFF}, cpsKind{b: cpsB14, mapper: cpsPalCK24B, hz: 10000000, test: 0x800000},
		cpsROMs142, cpsROMs143, cpsROMs144, cpsROMs145)
	cps1(&Set{Name: "chikij", Title: "Chiki Chiki Boys (Japan 900619)", Year: "1990", Maker: "Capcom", Parent: "mtwins", Dips: 0x9FDCFF}, cpsKind{b: cpsB14, mapper: cpsPalCK22B, hz: 10000000, test: 0x800000},
		cpsROMs146, cpsROMs147, cpsROMs148, cpsROMs149)
	cps1(&Set{Name: "msword", Title: "Magic Sword: Heroic Fantasy (World 900725)", Year: "1990", Maker: "Capcom", Dips: 0x9FBCFF}, cpsKind{b: cpsB13, mapper: cpsPalMS24B, hz: 10000000, test: 0x800000},
		cpsROMs150, cpsROMs151, cpsROMs152, cpsROMs153)
	cps1(&Set{Name: "mswordr1", Title: "Magic Sword: Heroic Fantasy (World 900623)", Year: "1990", Maker: "Capcom", Parent: "msword", Dips: 0x9FBCFF}, cpsKind{b: cpsB13, mapper: cpsPalMS24B, hz: 10000000, test: 0x800000},
		cpsROMs154, cpsROMs151, cpsROMs152, cpsROMs153)
	cps1(&Set{Name: "mswordu", Title: "Magic Sword: Heroic Fantasy (USA 900725)", Year: "1990", Maker: "Capcom", Parent: "msword", Dips: 0x9FBCFF}, cpsKind{b: cpsB13, mapper: cpsPalMS24B, hz: 10000000, test: 0x800000},
		cpsROMs155, cpsROMs151, cpsROMs152, cpsROMs153)
	cps1(&Set{Name: "mswordj", Title: "Magic Sword: Heroic Fantasy (Japan 900623)", Year: "1990", Maker: "Capcom", Parent: "msword", Dips: 0x9FBCFF}, cpsKind{b: cpsB13, mapper: cpsPalMS22B, hz: 10000000, test: 0x800000},
		cpsROMs156, cpsROMs157, cpsROMs158, cpsROMs159)
	cps1(&Set{Name: "cawing", Title: "Carrier Air Wing (World 901012)", Year: "1990", Maker: "Capcom", Dips: 0x9FFCFF}, cpsKind{b: cpsB16, mapper: cpsPalCA24B, hz: 10000000, test: 0x800000},
		cpsROMs160, cpsROMs161, cpsROMs162, cpsROMs163)
	cps1(&Set{Name: "cawingr1", Title: "Carrier Air Wing (World 901009)", Year: "1990", Maker: "Capcom", Parent: "cawing", Dips: 0x9FFCFF}, cpsKind{b: cpsB16, mapper: cpsPalCA24B, hz: 10000000, test: 0x800000},
		cpsROMs164, cpsROMs161, cpsROMs165, cpsROMs166)
	cps1(&Set{Name: "cawingu", Title: "Carrier Air Wing (USA 901130)", Year: "1990", Maker: "Capcom", Parent: "cawing", Dips: 0x9FFCFF}, cpsKind{b: cpsB05, mapper: cpsPalCA22B, hz: 10000000, test: 0x800000},
		cpsROMs167, cpsROMs168, cpsROMs169, cpsROMs170)
	cps1(&Set{Name: "cawingur1", Title: "Carrier Air Wing (USA 901012)", Year: "1990", Maker: "Capcom", Parent: "cawing", Dips: 0x9FFCFF}, cpsKind{b: cpsB16, mapper: cpsPalCA24B, hz: 10000000, test: 0x800000},
		cpsROMs171, cpsROMs161, cpsROMs172, cpsROMs173)
	cps1(&Set{Name: "cawingj", Title: "U.S. Navy (Japan 901012)", Year: "1990", Maker: "Capcom", Parent: "cawing", Dips: 0x9FFCFF}, cpsKind{b: cpsB16, mapper: cpsPalCA22B, hz: 10000000, test: 0x800000},
		cpsROMs174, cpsROMs175, cpsROMs176, cpsROMs177)
	cps1(&Set{Name: "nemo", Title: "Nemo (World 901130)", Year: "1990", Maker: "Capcom", Dips: 0x9FFCFF}, cpsKind{b: cpsB15, mapper: cpsPalNM24B, hz: 10000000, test: 0x800000},
		cpsROMs178, cpsROMs179, cpsROMs180, cpsROMs181)
	cps1(&Set{Name: "nemor1", Title: "Nemo (World 901109)", Year: "1990", Maker: "Capcom", Parent: "nemo", Dips: 0x9FFCFF}, cpsKind{b: cpsB15, mapper: cpsPalNM24B, hz: 10000000, test: 0x800000},
		cpsROMs182, cpsROMs179, cpsROMs180, cpsROMs181)
	cps1(&Set{Name: "nemoj", Title: "Nemo (Japan 901120, 89622B-3 ROM board)", Year: "1990", Maker: "Capcom", Parent: "nemo", Dips: 0x9FFCFF}, cpsKind{b: cpsB15, mapper: cpsPalNM24B, hz: 10000000, test: 0x800000},
		cpsROMs183, cpsROMs184, cpsROMs185, cpsROMs186)
	cps1(&Set{Name: "nemoja", Title: "Nemo (Japan 901120, 89625B-1 ROM board)", Year: "1990", Maker: "Capcom", Parent: "nemo", Dips: 0x9FFCFF}, cpsKind{b: cpsB15, mapper: cpsPalNM24B, hz: 10000000, test: 0x800000},
		cpsROMs187, cpsROMs188, cpsROMs189, cpsROMs190)
	cps1(&Set{Name: "sf2", Title: "Street Fighter II: The World Warrior (World 910522)", Year: "1991", Maker: "Capcom", Dips: 0x9FFCFF}, cpsKind{b: cpsB11, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs191, cpsROMs192, cpsROMs193, cpsROMs194)
	cps1(&Set{Name: "sf2ea", Title: "Street Fighter II: The World Warrior (World 910204)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB17, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs195, cpsROMs192, cpsROMs193, cpsROMs194)
	cps1(&Set{Name: "sf2eb", Title: "Street Fighter II: The World Warrior (World 910214)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB17, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs196, cpsROMs192, cpsROMs193, cpsROMs194)
	cps1(&Set{Name: "sf2ed", Title: "Street Fighter II: The World Warrior (World 910318)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB05, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs197, cpsROMs192, cpsROMs193, cpsROMs194)
	cps1(&Set{Name: "sf2ee", Title: "Street Fighter II: The World Warrior (World 910228)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB18, mapper: cpsPalSTF29, hz: 10000000, in2: 0x3C, pad: cpsPadSix, flags: cpsHighB, test: 0x800000},
		cpsROMs198, cpsROMs192, cpsROMs193, cpsROMs194)
	cps1(&Set{Name: "sf2ef", Title: "Street Fighter II: The World Warrior (World 910411)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB15, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs199, cpsROMs192, cpsROMs193, cpsROMs194)
	cps1(&Set{Name: "sf2em", Title: "Street Fighter II: The World Warrior (World 910129)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB17, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs200, cpsROMs192, cpsROMs193, cpsROMs194)
	cps1(&Set{Name: "sf2en", Title: "Street Fighter II: The World Warrior (World 910204, conversion)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB17, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs201, cpsROMs202, cpsROMs203, cpsROMs204)
	cps1(&Set{Name: "sf2ua", Title: "Street Fighter II: The World Warrior (USA 910206)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB17, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs205, cpsROMs192, cpsROMs206, cpsROMs194)
	cps1(&Set{Name: "sf2ub", Title: "Street Fighter II: The World Warrior (USA 910214)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB17, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs207, cpsROMs192, cpsROMs193, cpsROMs194)
	cps1(&Set{Name: "sf2uc", Title: "Street Fighter II: The World Warrior (USA 910306)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB12, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs208, cpsROMs192, cpsROMs193, cpsROMs194)
	cps1(&Set{Name: "sf2ud", Title: "Street Fighter II: The World Warrior (USA 910318)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB05, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs209, cpsROMs192, cpsROMs206, cpsROMs194)
	cps1(&Set{Name: "sf2ue", Title: "Street Fighter II: The World Warrior (USA 910228)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB18, mapper: cpsPalSTF29, hz: 10000000, in2: 0x3C, pad: cpsPadSix, flags: cpsHighB, test: 0x800000},
		cpsROMs210, cpsROMs192, cpsROMs193, cpsROMs194)
	cps1(&Set{Name: "sf2uf", Title: "Street Fighter II: The World Warrior (USA 910411)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB15, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs211, cpsROMs192, cpsROMs206, cpsROMs194)
	cps1(&Set{Name: "sf2ug", Title: "Street Fighter II: The World Warrior (USA 910522, Rev. G)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB11, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs212, cpsROMs192, cpsROMs193, cpsROMs194)
	cps1(&Set{Name: "sf2uh", Title: "Street Fighter II: The World Warrior (USA 910522, Rev. H)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB13, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs213, cpsROMs192, cpsROMs193, cpsROMs194)
	cps1(&Set{Name: "sf2ui", Title: "Street Fighter II: The World Warrior (USA 910522, Rev. I)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB14, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs214, cpsROMs192, cpsROMs193, cpsROMs194)
	cps1(&Set{Name: "sf2uk", Title: "Street Fighter II: The World Warrior (USA 911101)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB17, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs215, cpsROMs192, cpsROMs216, cpsROMs194)
	cps1(&Set{Name: "sf2um", Title: "Street Fighter II: The World Warrior (USA 920312)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB17, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs217, cpsROMs192, cpsROMs216, cpsROMs194)
	cps1(&Set{Name: "sf2j", Title: "Street Fighter II: The World Warrior (Japan 911210, CPS-B-13)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FF4FF}, cpsKind{b: cpsB13, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs218, cpsROMs219, cpsROMs220, cpsROMs221)
	cps1(&Set{Name: "sf2j17", Title: "Street Fighter II: The World Warrior (Japan 911210, CPS-B-17)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FF4FF}, cpsKind{b: cpsB17, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs222, cpsROMs219, cpsROMs216, cpsROMs194)
	cps1(&Set{Name: "sf2ja", Title: "Street Fighter II: The World Warrior (Japan 910214)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FF4FF}, cpsKind{b: cpsB17, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs223, cpsROMs219, cpsROMs224, cpsROMs225)
	cps1(&Set{Name: "sf2jc", Title: "Street Fighter II: The World Warrior (Japan 910306)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FF4FF}, cpsKind{b: cpsB12, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs226, cpsROMs219, cpsROMs216, cpsROMs227)
	cps1(&Set{Name: "sf2jf", Title: "Street Fighter II: The World Warrior (Japan 910411)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FF4FF}, cpsKind{b: cpsB15, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs228, cpsROMs219, cpsROMs216, cpsROMs194)
	cps1(&Set{Name: "sf2jh", Title: "Street Fighter II: The World Warrior (Japan 910522)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FF4FF}, cpsKind{b: cpsB13, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs229, cpsROMs219, cpsROMs216, cpsROMs194)
	cps1(&Set{Name: "sf2jl", Title: "Street Fighter II: The World Warrior (Japan 920312)", Year: "1991", Maker: "Capcom", Parent: "sf2", Dips: 0x9FF4FF}, cpsKind{b: cpsB17, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs230, cpsROMs219, cpsROMs224, cpsROMs225)
	cps1(&Set{Name: "sf2thndr", Title: "Street Fighter II: The World Warrior (Thunder Edition, bootleg, set 1)", Year: "1991", Maker: "bootleg", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB17, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, flags: cpsHighB, test: 0x800000},
		cpsROMs231, cpsROMs232, cpsROMs220, cpsROMs221)
	cps1(&Set{Name: "sf2thndr2", Title: "Street Fighter II: The World Warrior (Thunder Edition, bootleg, set 2)", Year: "1991", Maker: "bootleg", Parent: "sf2", Dips: 0x9FFCFF}, cpsKind{b: cpsB17, mapper: cpsPalSTF29, hz: 10000000, in2: 0x36, pad: cpsPadSix, flags: cpsHighB, test: 0x800000},
		cpsROMs233, cpsROMs232, cpsROMs220, cpsROMs221)
	cps1(&Set{Name: "3wonders", Title: "Three Wonders (World 910520)", Year: "1991", Maker: "Capcom", Dips: 0x999AFF}, cpsKind{b: cpsB21BT1, mapper: cpsPalRT24B, hz: 10000000, test: 0x800000},
		cpsROMs234, cpsROMs235, cpsROMs236, cpsROMs237)
	cps1(&Set{Name: "3wondersr1", Title: "Three Wonders (World 910513)", Year: "1991", Maker: "Capcom", Parent: "3wonders", Dips: 0x999AFF}, cpsKind{b: cpsB21BT1, mapper: cpsPalRT24B, hz: 10000000, test: 0x800000},
		cpsROMs238, cpsROMs235, cpsROMs239, cpsROMs240)
	cps1(&Set{Name: "3wondersu", Title: "Three Wonders (USA 910520)", Year: "1991", Maker: "Capcom", Parent: "3wonders", Dips: 0x999AFF}, cpsKind{b: cpsB21BT1, mapper: cpsPalRT24B, hz: 10000000, test: 0x800000},
		cpsROMs241, cpsROMs235, cpsROMs236, cpsROMs237)
	cps1(&Set{Name: "wonder3", Title: "Wonder 3 (Japan 910520)", Year: "1991", Maker: "Capcom", Parent: "3wonders", Dips: 0x999AFF}, cpsKind{b: cpsB21BT1, mapper: cpsPalRT22B, hz: 10000000, test: 0x800000},
		cpsROMs242, cpsROMs243, cpsROMs244, cpsROMs245)
	cps1(&Set{Name: "3wondersh", Title: "Three Wonders (hack)", Year: "1991", Maker: "bootleg", Parent: "3wonders", Dips: 0x999AFF}, cpsKind{b: cpsBHack2, mapper: cpsPalRT24B, hz: 10000000, test: 0x800000},
		cpsROMs246, cpsROMs247, cpsROMs236, cpsROMs237)
	cps1(&Set{Name: "kod", Title: "The King of Dragons (World 910805)", Year: "1991", Maker: "Capcom", Dips: 0x9FFCFF}, cpsKind{b: cpsB21BT2, mapper: cpsPalKD29B, hz: 10000000, test: 0x800000},
		cpsROMs248, cpsROMs249, cpsROMs250, cpsROMs251)
	cps1(&Set{Name: "kodr1", Title: "The King of Dragons (World 910711)", Year: "1991", Maker: "Capcom", Parent: "kod", Dips: 0x9FFCFF}, cpsKind{b: cpsB21BT2, mapper: cpsPalKD29B, hz: 10000000, test: 0x800000},
		cpsROMs252, cpsROMs249, cpsROMs253, cpsROMs254)
	cps1(&Set{Name: "kodr2", Title: "The King of Dragons (World 910731)", Year: "1991", Maker: "Capcom", Parent: "kod", Dips: 0x9FFCFF}, cpsKind{b: cpsB21BT2, mapper: cpsPalKD29B, hz: 10000000, test: 0x800000},
		cpsROMs255, cpsROMs249, cpsROMs250, cpsROMs251)
	cps1(&Set{Name: "kodu", Title: "The King of Dragons (USA 910910)", Year: "1991", Maker: "Capcom", Parent: "kod", Dips: 0x9FFCFF}, cpsKind{b: cpsB21BT2, mapper: cpsPalKD29B, hz: 10000000, test: 0x800000},
		cpsROMs256, cpsROMs249, cpsROMs257, cpsROMs251)
	cps1(&Set{Name: "kodj", Title: "The King of Dragons (Japan 910805, B-Board 90629B-3)", Year: "1991", Maker: "Capcom", Parent: "kod", Dips: 0x9FFCFF}, cpsKind{b: cpsB21BT2, mapper: cpsPalKD29B, hz: 10000000, test: 0x800000},
		cpsROMs258, cpsROMs259, cpsROMs257, cpsROMs260)
	cps1(&Set{Name: "kodja", Title: "The King of Dragons (Japan 910805, B-Board 89625B-1)", Year: "1991", Maker: "Capcom", Parent: "kod", Dips: 0x9FFCFF}, cpsKind{b: cpsB21BT2, mapper: cpsPalKD22B, hz: 10000000, test: 0x800000},
		cpsROMs261, cpsROMs262, cpsROMs263, cpsROMs264)
	cps1(&Set{Name: "captcomm", Title: "Captain Commando (World 911202)", Year: "1991", Maker: "Capcom", Dips: 0x9FF4FF}, cpsKind{b: cpsB21BT3, mapper: cpsPalCC63B, hz: 10000000, test: 0x800000},
		cpsROMs265, cpsROMs266, cpsROMs267, cpsROMs268)
	cps1(&Set{Name: "captcommr1", Title: "Captain Commando (World 911014)", Year: "1991", Maker: "Capcom", Parent: "captcomm", Dips: 0x9FF4FF}, cpsKind{b: cpsB21BT3, mapper: cpsPalCC63B, hz: 10000000, test: 0x800000},
		cpsROMs269, cpsROMs266, cpsROMs267, cpsROMs268)
	cps1(&Set{Name: "captcommu", Title: "Captain Commando (USA 910928)", Year: "1991", Maker: "Capcom", Parent: "captcomm", Dips: 0x9FF4FF}, cpsKind{b: cpsB21BT3, mapper: cpsPalCC63B, hz: 10000000, test: 0x800000},
		cpsROMs270, cpsROMs266, cpsROMs271, cpsROMs272)
	cps1(&Set{Name: "captcommj", Title: "Captain Commando (Japan 911202)", Year: "1991", Maker: "Capcom", Parent: "captcomm", Dips: 0x9FF4FF}, cpsKind{b: cpsB21BT3, mapper: cpsPalCC63B, hz: 10000000, test: 0x800000},
		cpsROMs273, cpsROMs274, cpsROMs275, cpsROMs276)
	cps1(&Set{Name: "captcommjr1", Title: "Captain Commando (Japan 910928)", Year: "1991", Maker: "Capcom", Parent: "captcomm", Dips: 0x9FF4FF}, cpsKind{b: cpsB21BT3, mapper: cpsPalCC63B, hz: 10000000, test: 0x800000},
		cpsROMs277, cpsROMs274, cpsROMs275, cpsROMs276)
	cps1(&Set{Name: "knights", Title: "Knights of the Round (World 911127)", Year: "1991", Maker: "Capcom", Dips: 0x9FFCFF}, cpsKind{b: cpsB21BT4, mapper: cpsPalKR63B, hz: 10000000, test: 0x800000},
		cpsROMs278, cpsROMs279, cpsROMs280, cpsROMs281)
	cps1(&Set{Name: "knightsu", Title: "Knights of the Round (USA 911127)", Year: "1991", Maker: "Capcom", Parent: "knights", Dips: 0x9FFCFF}, cpsKind{b: cpsB21BT4, mapper: cpsPalKR63B, hz: 10000000, test: 0x800000},
		cpsROMs282, cpsROMs279, cpsROMs280, cpsROMs281)
	cps1(&Set{Name: "knightsj", Title: "Knights of the Round (Japan 911127, B-Board 91634B-2)", Year: "1991", Maker: "Capcom", Parent: "knights", Dips: 0x9FFCFF}, cpsKind{b: cpsB21BT4, mapper: cpsPalKR63B, hz: 10000000, test: 0x800000},
		cpsROMs283, cpsROMs284, cpsROMs285, cpsROMs281)
	cps1(&Set{Name: "knightsja", Title: "Knights of the Round (Japan 911127, B-Board 89625B-1)", Year: "1991", Maker: "Capcom", Parent: "knights", Dips: 0x9FFCFF}, cpsKind{b: cpsB21BT4, mapper: cpsPalKR22B, hz: 10000000, test: 0x800000},
		cpsROMs286, cpsROMs287, cpsROMs288, cpsROMs289)
	cps1(&Set{Name: "sf2ce", Title: "Street Fighter II': Champion Edition (World 920513)", Year: "1992", Maker: "Capcom", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs290, cpsROMs291, cpsROMs292, cpsROMs293)
	cps1(&Set{Name: "sf2ceea", Title: "Street Fighter II': Champion Edition (World 920313)", Year: "1992", Maker: "Capcom", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs294, cpsROMs291, cpsROMs292, cpsROMs293)
	cps1(&Set{Name: "sf2ceec", Title: "Street Fighter II': Champion Edition (World 920803)", Year: "1992", Maker: "Capcom", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs295, cpsROMs291, cpsROMs292, cpsROMs293)
	cps1(&Set{Name: "sf2ceua", Title: "Street Fighter II': Champion Edition (USA 920313)", Year: "1992", Maker: "Capcom", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs296, cpsROMs291, cpsROMs292, cpsROMs293)
	cps1(&Set{Name: "sf2ceub", Title: "Street Fighter II': Champion Edition (USA 920513)", Year: "1992", Maker: "Capcom", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs297, cpsROMs291, cpsROMs292, cpsROMs293)
	cps1(&Set{Name: "sf2ceuc", Title: "Street Fighter II': Champion Edition (USA 920803)", Year: "1992", Maker: "Capcom", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs298, cpsROMs291, cpsROMs292, cpsROMs293)
	cps1(&Set{Name: "sf2cet", Title: "Street Fighter II': Champion Edition (Taiwan 920313)", Year: "1992", Maker: "Capcom", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs299, cpsROMs291, cpsROMs292, cpsROMs293)
	cps1(&Set{Name: "sf2ceja", Title: "Street Fighter II': Champion Edition (Japan 920322)", Year: "1992", Maker: "Capcom", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs300, cpsROMs301, cpsROMs302, cpsROMs293)
	cps1(&Set{Name: "sf2cejb", Title: "Street Fighter II': Champion Edition (Japan 920513)", Year: "1992", Maker: "Capcom", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs303, cpsROMs301, cpsROMs302, cpsROMs293)
	cps1(&Set{Name: "sf2cejc", Title: "Street Fighter II': Champion Edition (Japan 920803)", Year: "1992", Maker: "Capcom", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs304, cpsROMs301, cpsROMs302, cpsROMs293)
	cps1(&Set{Name: "sf2cebltw", Title: "Street Fighter II': Champion Edition ('Taiwan' bootleg with PAL)", Year: "1992", Maker: "bootleg", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs305, cpsROMs306, cpsROMs307, cpsROMs308)
	cps1(&Set{Name: "sf2rb3", Title: "Street Fighter II': Champion Edition (Rainbow, bootleg, set 3)", Year: "1992", Maker: "bootleg", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs309, cpsROMs306, cpsROMs307, cpsROMs308)
	cps1(&Set{Name: "sf2red", Title: "Street Fighter II': Champion Edition (Red Wave, bootleg, set 1)", Year: "1992", Maker: "bootleg", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs310, cpsROMs306, cpsROMs307, cpsROMs308)
	cps1(&Set{Name: "sf2redp2", Title: "Street Fighter II': Champion Edition (Red Wave PtII, bootleg)", Year: "1992?", Maker: "bootleg", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs310, cpsROMs306, cpsROMs307, cpsROMs308)
	cps1(&Set{Name: "sf2v004", Title: "Street Fighter II': Champion Edition (V004, bootleg)", Year: "1992", Maker: "bootleg", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs311, cpsROMs306, cpsROMs307, cpsROMs308)
	cps1(&Set{Name: "sf2acc", Title: "Street Fighter II': Champion Edition (Accelerator!, bootleg, set 1)", Year: "1992", Maker: "bootleg", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs312, cpsROMs306, cpsROMs307, cpsROMs308)
	cps1(&Set{Name: "sf2acca", Title: "Street Fighter II': Champion Edition (Accelerator!, bootleg, set 2)", Year: "1992", Maker: "bootleg", Parent: "sf2ce", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs313, cpsROMs306, cpsROMs307, cpsROMs308)
	cps1(&Set{Name: "sf2accp2", Title: "Street Fighter II': Champion Edition (Accelerator Pt.II, bootleg)", Year: "1992", Maker: "bootleg (Testron)", Parent: "sf2ce", Dips: 0x9DE47F}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs314, cpsROMs306, cpsROMs307, cpsROMs308)
	cps1(&Set{Name: "cworld2j", Title: "Adventure Quiz Capcom World 2 (Japan 920611)", Year: "1992", Maker: "Capcom", Dips: 0xDFFEFF}, cpsKind{b: cpsB21BT6, mapper: cpsPalQ522B, hz: 12000000, pad: cpsPadQuiz, test: 0x800080},
		cpsROMs315, cpsROMs316, cpsROMs317, cpsROMs318)
	cps1(&Set{Name: "cworld2ja", Title: "Adventure Quiz Capcom World 2 (Japan 920611, B-Board 90629B-3, no battery)", Year: "1992", Maker: "Capcom", Parent: "cworld2j", Dips: 0xDFFEFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalQ522B, hz: 12000000, pad: cpsPadQuiz, test: 0x800080},
		cpsROMs319, cpsROMs320, cpsROMs321, cpsROMs322)
	cps1(&Set{Name: "cworld2jb", Title: "Adventure Quiz Capcom World 2 (Japan 920611, B-Board 91634B-2)", Year: "1992", Maker: "Capcom", Parent: "cworld2j", Dips: 0xDFFEFF}, cpsKind{b: cpsB21BT6, mapper: cpsPalQ522B, hz: 12000000, pad: cpsPadQuiz, test: 0x800080},
		cpsROMs323, cpsROMs324, cpsROMs325, cpsROMs326)
	cps1(&Set{Name: "varth", Title: "Varth: Operation Thunderstorm (World 920714)", Year: "1992", Maker: "Capcom", Rotate: 90, Dips: 0x9FF4FF}, cpsKind{b: cpsB04, mapper: cpsPalVA24B, hz: 12000000, rotate: true, test: 0x800000},
		cpsROMs327, cpsROMs328, cpsROMs329, cpsROMs330)
	cps1(&Set{Name: "varthr1", Title: "Varth: Operation Thunderstorm (World 920612)", Year: "1992", Maker: "Capcom", Parent: "varth", Rotate: 90, Dips: 0x9FF4FF}, cpsKind{b: cpsB04, mapper: cpsPalVA24B, hz: 12000000, rotate: true, test: 0x800000},
		cpsROMs331, cpsROMs328, cpsROMs329, cpsROMs330)
	cps1(&Set{Name: "varthu", Title: "Varth: Operation Thunderstorm (USA 920612)", Year: "1992", Maker: "Capcom (Romstar license)", Parent: "varth", Rotate: 90, Dips: 0x9FF4FF}, cpsKind{b: cpsB04, mapper: cpsPalVA63B, hz: 12000000, rotate: true, test: 0x800000},
		cpsROMs332, cpsROMs333, cpsROMs334, cpsROMs330)
	cps1(&Set{Name: "varthj", Title: "Varth: Operation Thunderstorm (Japan 920714)", Year: "1992", Maker: "Capcom", Parent: "varth", Rotate: 90, Dips: 0x9FF4FF}, cpsKind{b: cpsB21BT5, mapper: cpsPalVA22B, hz: 12000000, rotate: true, test: 0x800000},
		cpsROMs335, cpsROMs336, cpsROMs337, cpsROMs338)
	cps1(&Set{Name: "varthjr", Title: "Varth: Operation Thunderstorm (Japan Resale Ver. 920714)", Year: "1992", Maker: "Capcom", Parent: "varth", Rotate: 90, Dips: 0x9FF4FF}, cpsKind{b: cpsB21BT5, mapper: cpsPalVA63B, hz: 12000000, rotate: true, test: 0x800000},
		cpsROMs339, cpsROMs340, cpsROMs341, cpsROMs330)
	cps1(&Set{Name: "qad", Title: "Quiz & Dragons: Capcom Quiz Game (USA 920701)", Year: "1992", Maker: "Capcom", Dips: 0xFFF4FF}, cpsKind{b: cpsB21BT7, mapper: cpsPalQD22B, hz: 12000000, pad: cpsPadQuiz, test: 0x800000},
		cpsROMs342, cpsROMs343, cpsROMs344, cpsROMs345)
	cps1(&Set{Name: "qadjr", Title: "Quiz & Dragons: Capcom Quiz Game (Japan Resale Ver. 940921)", Year: "1994", Maker: "Capcom", Parent: "qad", Dips: 0xDFFDFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalQAD63B, hz: 12000000, pad: cpsPadQuiz, test: 0x800000},
		cpsROMs346, cpsROMs347, cpsROMs348, cpsROMs349)
	cps1(&Set{Name: "wof", Title: "Warriors of Fate (World 921031)", Year: "1992", Maker: "Capcom", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS1, mapper: cpsPalTK263B, hz: 12000000, kabuki: &kabukiWof},
		cpsROMs350, cpsROMs351, cpsROMs352, cpsROMs353)
	cps1(&Set{Name: "wofr1", Title: "Warriors of Fate (World 921002)", Year: "1992", Maker: "Capcom", Parent: "wof", Dips: 0xFFFFFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalTK263B, hz: 12000000, kabuki: &kabukiWof},
		cpsROMs354, cpsROMs351, cpsROMs352, cpsROMs353)
	cps1(&Set{Name: "wofu", Title: "Warriors of Fate (USA 921031)", Year: "1992", Maker: "Capcom", Parent: "wof", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS1, mapper: cpsPalTK263B, hz: 12000000, kabuki: &kabukiWof},
		cpsROMs355, cpsROMs351, cpsROMs352, cpsROMs353)
	cps1(&Set{Name: "wofa", Title: "Sangokushi II (Asia 921005)", Year: "1992", Maker: "Capcom", Parent: "wof", Dips: 0xFFFFFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalTK263B, hz: 12000000, kabuki: &kabukiWof},
		cpsROMs356, cpsROMs351, cpsROMs352, cpsROMs353)
	cps1(&Set{Name: "wofj", Title: "Tenchi wo Kurau II: Sekiheki no Tatakai (Japan 921031)", Year: "1992", Maker: "Capcom", Parent: "wof", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS1, mapper: cpsPalTK263B, hz: 12000000, kabuki: &kabukiWof},
		cpsROMs357, cpsROMs358, cpsROMs352, cpsROMs353)
	cps1(&Set{Name: "sf2hf", Title: "Street Fighter II': Hyper Fighting (World 921209)", Year: "1992", Maker: "Capcom", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs359, cpsROMs360, cpsROMs361, cpsROMs362)
	cps1(&Set{Name: "sf2hfu", Title: "Street Fighter II': Hyper Fighting (USA 921209)", Year: "1992", Maker: "Capcom", Parent: "sf2hf", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs363, cpsROMs360, cpsROMs361, cpsROMs362)
	cps1(&Set{Name: "sf2hfj", Title: "Street Fighter II' Turbo: Hyper Fighting (Japan 921209)", Year: "1992", Maker: "Capcom", Parent: "sf2hf", Dips: 0x9FFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalS9263B, hz: 12000000, in2: 0x36, pad: cpsPadSix, test: 0x800000},
		cpsROMs364, cpsROMs365, cpsROMs366, cpsROMs362)
	cps1(&Set{Name: "dino", Title: "Cadillacs and Dinosaurs (World 930201)", Year: "1993", Maker: "Capcom", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS2, mapper: cpsPalCD63B, hz: 12000000, kabuki: &kabukiDino},
		cpsROMs367, cpsROMs368, cpsROMs369, cpsROMs370)
	cps1(&Set{Name: "dinou", Title: "Cadillacs and Dinosaurs (USA 930201)", Year: "1993", Maker: "Capcom", Parent: "dino", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS2, mapper: cpsPalCD63B, hz: 12000000, kabuki: &kabukiDino},
		cpsROMs371, cpsROMs368, cpsROMs369, cpsROMs370)
	cps1(&Set{Name: "dinoa", Title: "Cadillacs and Dinosaurs (Asia TW 930223)", Year: "1993", Maker: "Capcom", Parent: "dino", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS2, mapper: cpsPalCD63B, hz: 12000000, kabuki: &kabukiDino},
		cpsROMs372, cpsROMs368, cpsROMs369, cpsROMs370)
	cps1(&Set{Name: "dinoj", Title: "Cadillacs: Kyouryuu Shin Seiki (Japan 930201)", Year: "1993", Maker: "Capcom", Parent: "dino", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS2, mapper: cpsPalCD63B, hz: 12000000, kabuki: &kabukiDino},
		cpsROMs373, cpsROMs374, cpsROMs369, cpsROMs370)
	cps1(&Set{Name: "punisher", Title: "The Punisher (World 930422)", Year: "1993", Maker: "Capcom", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS3, mapper: cpsPalPS63B, hz: 12000000, kabuki: &kabukiPunisher},
		cpsROMs375, cpsROMs376, cpsROMs377, cpsROMs378)
	cps1(&Set{Name: "punisheru", Title: "The Punisher (USA 930422)", Year: "1993", Maker: "Capcom", Parent: "punisher", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS3, mapper: cpsPalPS63B, hz: 12000000, kabuki: &kabukiPunisher},
		cpsROMs379, cpsROMs376, cpsROMs377, cpsROMs378)
	cps1(&Set{Name: "punisherh", Title: "The Punisher (Hispanic 930422)", Year: "1993", Maker: "Capcom", Parent: "punisher", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS3, mapper: cpsPalPS63B, hz: 12000000, kabuki: &kabukiPunisher},
		cpsROMs380, cpsROMs376, cpsROMs377, cpsROMs378)
	cps1(&Set{Name: "punisherj", Title: "The Punisher (Japan 930422)", Year: "1993", Maker: "Capcom", Parent: "punisher", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS3, mapper: cpsPalPS63B, hz: 12000000, kabuki: &kabukiPunisher},
		cpsROMs381, cpsROMs382, cpsROMs377, cpsROMs378)
	cps1(&Set{Name: "slammast", Title: "Saturday Night Slam Masters (World 930713)", Year: "1993", Maker: "Capcom", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS4, mapper: cpsPalMB63B, hz: 12000000, kabuki: &kabukiSlammast, flags: cpsGuard},
		cpsROMs383, cpsROMs384, cpsROMs385, cpsROMs386)
	cps1(&Set{Name: "slammastu", Title: "Saturday Night Slam Masters (USA 930713)", Year: "1993", Maker: "Capcom", Parent: "slammast", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS4, mapper: cpsPalMB63B, hz: 12000000, kabuki: &kabukiSlammast, flags: cpsGuard},
		cpsROMs387, cpsROMs384, cpsROMs385, cpsROMs386)
	cps1(&Set{Name: "mbomberj", Title: "Muscle Bomber: The Body Explosion (Japan 930713)", Year: "1993", Maker: "Capcom", Parent: "slammast", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS4, mapper: cpsPalMB63B, hz: 12000000, kabuki: &kabukiSlammast, flags: cpsGuard},
		cpsROMs388, cpsROMs389, cpsROMs385, cpsROMs386)
	cps1(&Set{Name: "mbombrd", Title: "Muscle Bomber Duo: Ultimate Team Battle (World 931206)", Year: "1993", Maker: "Capcom", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS5, mapper: cpsPalMB63B, hz: 12000000, kabuki: &kabukiSlammast, flags: cpsGuard},
		cpsROMs390, cpsROMs384, cpsROMs391, cpsROMs386)
	cps1(&Set{Name: "mbombrdj", Title: "Muscle Bomber Duo: Heat Up Warriors (Japan 931206)", Year: "1993", Maker: "Capcom", Parent: "mbombrd", Dips: 0xFFFFFF}, cpsKind{b: cpsB21QS5, mapper: cpsPalMB63B, hz: 12000000, kabuki: &kabukiSlammast, flags: cpsGuard},
		cpsROMs392, cpsROMs389, cpsROMs385, cpsROMs386)
	cps1(&Set{Name: "gulunpa", Title: "Gulun.Pa! (Japan 931220 L) (prototype)", Year: "1993", Maker: "Capcom", Dips: 0xDFFFFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalGulunpa, hz: 10000000, test: 0x800000},
		cpsROMs393, cpsROMs394, cpsROMs395, cpsROMs396)
	cps1(&Set{Name: "pnickj", Title: "Pnickies (Japan 940608)", Year: "1994", Maker: "Capcom", Dips: 0xDFFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalPKB10B, hz: 12000000, test: 0x800000},
		cpsROMs397, cpsROMs398, cpsROMs399, cpsROMs400)
	cps1(&Set{Name: "qtono2j", Title: "Quiz Tonosama no Yabou 2: Zenkoku-ban (Japan 950123)", Year: "1995", Maker: "Capcom", Dips: 0xDFFCFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalTN2292, hz: 12000000, pad: cpsPadQuiz, test: 0x800000},
		cpsROMs401, cpsROMs402, cpsROMs403, cpsROMs404)
	cps1(&Set{Name: "megaman", Title: "Mega Man: The Power Battle (CPS1, USA 951006)", Year: "1995", Maker: "Capcom", Dips: 0xFFFEFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalRCM63B, hz: 12000000, test: 0x800000},
		cpsROMs405, cpsROMs406, cpsROMs407, cpsROMs408)
	cps1(&Set{Name: "megamana", Title: "Mega Man: The Power Battle (CPS1, Asia 951006)", Year: "1995", Maker: "Capcom", Parent: "megaman", Dips: 0xFFFEFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalRCM63B, hz: 12000000, test: 0x800000},
		cpsROMs409, cpsROMs406, cpsROMs410, cpsROMs408)
	cps1(&Set{Name: "rockmanj", Title: "Rockman: The Power Battle (CPS1, Japan 950922)", Year: "1995", Maker: "Capcom", Parent: "megaman", Dips: 0xFFFEFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalRCM63B, hz: 12000000, test: 0x800000},
		cpsROMs411, cpsROMs406, cpsROMs410, cpsROMs408)
	cps1(&Set{Name: "pokonyan", Title: "Pokonyan! Balloon (Japan 940322)", Year: "1994", Maker: "Capcom", Dips: 0xFFFBBE}, cpsKind{b: cpsB21DEF, mapper: cpsPalPokonyan, hz: 10000000, test: 0x800000},
		cpsROMs412, cpsROMs413, cpsROMs414, cpsROMs415)
	cps1(&Set{Name: "mpumpkin", Title: "Magical Pumpkin: Puroland de Daibouken (Japan 960712)", Year: "1996", Maker: "Capcom", Dips: 0xFFFBBE}, cpsKind{b: cpsB21DEF, mapper: cpsPalSFZ63B, hz: 10000000, test: 0x800000},
		cpsROMs416, cpsROMs417, cpsROMs418, cpsROMs419)
	cps1(&Set{Name: "pang3", Title: "Pang! 3 (Euro 950601)", Year: "1995", Maker: "Mitchell", Dips: 0xFFFFFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalCP1B1F, hz: 12000000, flags: cpsPang3},
		cpsROMs420, cpsROMs421, cpsROMs422, cpsROMs423)
	cps1(&Set{Name: "pang3r1", Title: "Pang! 3 (Euro 950511)", Year: "1995", Maker: "Mitchell", Parent: "pang3", Dips: 0xFFFFFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalCP1B1F, hz: 12000000, flags: cpsPang3},
		cpsROMs424, cpsROMs421, cpsROMs422, cpsROMs423)
	cps1(&Set{Name: "pang3j", Title: "Pang! 3: Kaitou Tachi no Karei na Gogo (Japan 950511)", Year: "1995", Maker: "Mitchell", Parent: "pang3", Dips: 0xFFFFFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalCP1B1F, hz: 12000000, flags: cpsPang3},
		cpsROMs425, cpsROMs421, cpsROMs422, cpsROMs423)
	cps1(&Set{Name: "pang3b2", Title: "Pang! 3 (bootleg, set 2)", Year: "1995", Maker: "bootleg", Parent: "pang3", Dips: 0xFFFFFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalCP1B1F, hz: 12000000, flags: cpsPang3},
		cpsROMs426, cpsROMs427, cpsROMs428, cpsROMs429)
	cps1(&Set{Name: "pang3b3", Title: "Pang! 3 (bootleg, set 3)", Year: "1995", Maker: "bootleg", Parent: "pang3", Dips: 0xFFFFFF}, cpsKind{b: cpsB17, mapper: cpsPalCP1B1F, hz: 12000000, flags: cpsPang3},
		cpsROMs430, cpsROMs421, cpsROMs431, cpsROMs423)
	cps1(&Set{Name: "pang3b5", Title: "Pang! 3 (bootleg, set 5)", Year: "1995", Maker: "bootleg", Parent: "pang3", Dips: 0xFFFFFF}, cpsKind{b: cpsB21DEF, mapper: cpsPalCP1B1F_boot, hz: 12000000, flags: cpsPang3},
		cpsROMs424, cpsROMs432, cpsROMs422, cpsROMs423)
	cps2(&Set{Name: "ssf2", Title: "Super Street Fighter II: The New Challengers (World 931005)", Year: "1993", Maker: "Capcom", Extra: []ROM{{"ssf2.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs433, cpsROMs434, cpsROMs435, cpsROMs436)
	cps2(&Set{Name: "ssf2r1", Title: "Super Street Fighter II: The New Challengers (World 930911)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs437, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ssf2u", Title: "Super Street Fighter II: The New Challengers (USA 930911)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2u.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs439, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ssf2a", Title: "Super Street Fighter II: The New Challengers (Asia 931005)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2a.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs440, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ssf2ar1", Title: "Super Street Fighter II: The New Challengers (Asia 930914)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2a.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs441, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ssf2j", Title: "Super Street Fighter II: The New Challengers (Japan 931005)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2j.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs442, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ssf2jr1", Title: "Super Street Fighter II: The New Challengers (Japan 930911)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2j.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs443, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ssf2jr2", Title: "Super Street Fighter II: The New Challengers (Japan 930910)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2j.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs444, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ssf2h", Title: "Super Street Fighter II: The New Challengers (Hispanic 930911)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2h.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs445, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ssf2tb", Title: "Super Street Fighter II: The Tournament Battle (World 931119)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2tb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs446, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ssf2tbr1", Title: "Super Street Fighter II: The Tournament Battle (World 930911)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2tb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs447, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ssf2tbu", Title: "Super Street Fighter II: The Tournament Battle (USA 930911)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2tbu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs448, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ssf2tbj", Title: "Super Street Fighter II: The Tournament Battle (Japan 931005)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2tbj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs449, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ssf2tbj1", Title: "Super Street Fighter II: The Tournament Battle (Japan 930911)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2tbj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs450, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ssf2tba", Title: "Super Street Fighter II: The Tournament Battle (Asia 931005)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2tba.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs451, cpsROMs434, cpsROMs435, cpsROMs436)
	cps2(&Set{Name: "ssf2tbh", Title: "Super Street Fighter II: The Tournament Battle (Hispanic 931005)", Year: "1993", Maker: "Capcom", Parent: "ssf2", Extra: []ROM{{"ssf2tbh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs452, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ecofghtr", Title: "Eco Fighters (World 931203)", Year: "1993", Maker: "Capcom", Extra: []ROM{{"ecofghtr.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs453, cpsROMs454, cpsROMs455, cpsROMs456)
	cps2(&Set{Name: "ecofghtru", Title: "Eco Fighters (USA 940215)", Year: "1993", Maker: "Capcom", Parent: "ecofghtr", Extra: []ROM{{"ecofghtru.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs457, cpsROMs454, cpsROMs455, cpsROMs456)
	cps2(&Set{Name: "ecofghtru1", Title: "Eco Fighters (USA 931203)", Year: "1993", Maker: "Capcom", Parent: "ecofghtr", Extra: []ROM{{"ecofghtru.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs458, cpsROMs454, cpsROMs455, cpsROMs456)
	cps2(&Set{Name: "uecology", Title: "Ultimate Ecology (Japan 931203)", Year: "1993", Maker: "Capcom", Parent: "ecofghtr", Extra: []ROM{{"uecology.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs459, cpsROMs454, cpsROMs455, cpsROMs456)
	cps2(&Set{Name: "ecofghtra", Title: "Eco Fighters (Asia 931203)", Year: "1993", Maker: "Capcom", Parent: "ecofghtr", Extra: []ROM{{"ecofghtra.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs460, cpsROMs454, cpsROMs455, cpsROMs456)
	cps2(&Set{Name: "ecofghtrh", Title: "Eco Fighters (Hispanic 931203)", Year: "1993", Maker: "Capcom", Parent: "ecofghtr", Extra: []ROM{{"ecofghtrh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs461, cpsROMs454, cpsROMs455, cpsROMs456)
	cps2(&Set{Name: "ddtod", Title: "Dungeons & Dragons: Tower of Doom (Euro 940412)", Year: "1993", Maker: "Capcom", Extra: []ROM{{"ddtod.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs462, cpsROMs463, cpsROMs464, cpsROMs465)
	cps2(&Set{Name: "ddtodr1", Title: "Dungeons & Dragons: Tower of Doom (Euro 940113)", Year: "1993", Maker: "Capcom", Parent: "ddtod", Extra: []ROM{{"ddtod.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs466, cpsROMs463, cpsROMs464, cpsROMs465)
	cps2(&Set{Name: "ddtodu", Title: "Dungeons & Dragons: Tower of Doom (USA 940125)", Year: "1993", Maker: "Capcom", Parent: "ddtod", Extra: []ROM{{"ddtodu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs467, cpsROMs463, cpsROMs464, cpsROMs465)
	cps2(&Set{Name: "ddtodur1", Title: "Dungeons & Dragons: Tower of Doom (USA 940113)", Year: "1993", Maker: "Capcom", Parent: "ddtod", Extra: []ROM{{"ddtodu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs468, cpsROMs463, cpsROMs464, cpsROMs465)
	cps2(&Set{Name: "ddtodj", Title: "Dungeons & Dragons: Tower of Doom (Japan 940412)", Year: "1993", Maker: "Capcom", Parent: "ddtod", Extra: []ROM{{"ddtodj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs469, cpsROMs463, cpsROMs464, cpsROMs465)
	cps2(&Set{Name: "ddtodjr1", Title: "Dungeons & Dragons: Tower of Doom (Japan 940125)", Year: "1993", Maker: "Capcom", Parent: "ddtod", Extra: []ROM{{"ddtodj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs470, cpsROMs463, cpsROMs464, cpsROMs465)
	cps2(&Set{Name: "ddtodjr2", Title: "Dungeons & Dragons: Tower of Doom (Japan 940113)", Year: "1993", Maker: "Capcom", Parent: "ddtod", Extra: []ROM{{"ddtodj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs471, cpsROMs463, cpsROMs464, cpsROMs465)
	cps2(&Set{Name: "ddtoda", Title: "Dungeons & Dragons: Tower of Doom (Asia 940412)", Year: "1993", Maker: "Capcom", Parent: "ddtod", Extra: []ROM{{"ddtoda.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs472, cpsROMs463, cpsROMs464, cpsROMs465)
	cps2(&Set{Name: "ddtodar1", Title: "Dungeons & Dragons: Tower of Doom (Asia 940113)", Year: "1993", Maker: "Capcom", Parent: "ddtod", Extra: []ROM{{"ddtoda.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs473, cpsROMs463, cpsROMs464, cpsROMs465)
	cps2(&Set{Name: "ddtodh", Title: "Dungeons & Dragons: Tower of Doom (Hispanic 940412)", Year: "1993", Maker: "Capcom", Parent: "ddtod", Extra: []ROM{{"ddtodh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs474, cpsROMs463, cpsROMs464, cpsROMs465)
	cps2(&Set{Name: "ddtodhr1", Title: "Dungeons & Dragons: Tower of Doom (Hispanic 940125)", Year: "1993", Maker: "Capcom", Parent: "ddtod", Extra: []ROM{{"ddtodh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs475, cpsROMs463, cpsROMs464, cpsROMs465)
	cps2(&Set{Name: "ddtodhr2", Title: "Dungeons & Dragons: Tower of Doom (Hispanic 940113)", Year: "1993", Maker: "Capcom", Parent: "ddtod", Extra: []ROM{{"ddtodh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs476, cpsROMs463, cpsROMs464, cpsROMs465)
	cps2(&Set{Name: "ssf2t", Title: "Super Street Fighter II Turbo (World 940223)", Year: "1994", Maker: "Capcom", Extra: []ROM{{"ssf2t.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs477, cpsROMs478, cpsROMs479, cpsROMs480)
	cps2(&Set{Name: "ssf2ta", Title: "Super Street Fighter II Turbo (Asia 940223)", Year: "1994", Maker: "Capcom", Parent: "ssf2t", Extra: []ROM{{"ssf2ta.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs481, cpsROMs478, cpsROMs479, cpsROMs480)
	cps2(&Set{Name: "ssf2th", Title: "Super Street Fighter II Turbo (Hispanic 940223)", Year: "1994", Maker: "Capcom", Parent: "ssf2t", Extra: []ROM{{"ssf2th.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs482, cpsROMs478, cpsROMs479, cpsROMs480)
	cps2(&Set{Name: "ssf2tu", Title: "Super Street Fighter II Turbo (USA 940323)", Year: "1994", Maker: "Capcom", Parent: "ssf2t", Extra: []ROM{{"ssf2tu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs483, cpsROMs478, cpsROMs479, cpsROMs480)
	cps2(&Set{Name: "ssf2tur1", Title: "Super Street Fighter II Turbo (USA 940223)", Year: "1994", Maker: "Capcom", Parent: "ssf2t", Extra: []ROM{{"ssf2tu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs484, cpsROMs478, cpsROMs479, cpsROMs480)
	cps2(&Set{Name: "ssf2xj", Title: "Super Street Fighter II X: Grand Master Challenge (Japan 940311)", Year: "1994", Maker: "Capcom", Parent: "ssf2t", Extra: []ROM{{"ssf2xj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs485, cpsROMs478, cpsROMs479, cpsROMs480)
	cps2(&Set{Name: "ssf2xjr1", Title: "Super Street Fighter II X: Grand Master Challenge (Japan 940223)", Year: "1994", Maker: "Capcom", Parent: "ssf2t", Extra: []ROM{{"ssf2xj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs486, cpsROMs478, cpsROMs479, cpsROMs480)
	cps2(&Set{Name: "ssf2xjr1r", Title: "Super Street Fighter II X: Grand Master Challenge (Japan 940223 rent version)", Year: "1994", Maker: "Capcom", Parent: "ssf2t", Extra: []ROM{{"ssf2xjr1r.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs487, cpsROMs488, cpsROMs479, cpsROMs489)
	cps2(&Set{Name: "avsp", Title: "Alien vs. Predator (Euro 940520)", Year: "1994", Maker: "Capcom", Extra: []ROM{{"avsp.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs490, cpsROMs491, cpsROMs492, cpsROMs493)
	cps2(&Set{Name: "avspu", Title: "Alien vs. Predator (USA 940520)", Year: "1994", Maker: "Capcom", Parent: "avsp", Extra: []ROM{{"avspu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs494, cpsROMs491, cpsROMs492, cpsROMs493)
	cps2(&Set{Name: "avspj", Title: "Alien vs. Predator (Japan 940520)", Year: "1994", Maker: "Capcom", Parent: "avsp", Extra: []ROM{{"avspj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs495, cpsROMs491, cpsROMs492, cpsROMs493)
	cps2(&Set{Name: "avspa", Title: "Alien vs. Predator (Asia 940520)", Year: "1994", Maker: "Capcom", Parent: "avsp", Extra: []ROM{{"avspa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs496, cpsROMs491, cpsROMs492, cpsROMs493)
	cps2(&Set{Name: "avsph", Title: "Alien vs. Predator (Hispanic 940520)", Year: "1994", Maker: "Capcom", Parent: "avsp", Extra: []ROM{{"avsph.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs497, cpsROMs491, cpsROMs492, cpsROMs493)
	cps2(&Set{Name: "dstlk", Title: "Darkstalkers: The Night Warriors (Euro 940705)", Year: "1994", Maker: "Capcom", Extra: []ROM{{"dstlk.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs498, cpsROMs499, cpsROMs500, cpsROMs501)
	cps2(&Set{Name: "dstlku", Title: "Darkstalkers: The Night Warriors (USA 940818)", Year: "1994", Maker: "Capcom", Parent: "dstlk", Extra: []ROM{{"dstlku.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs502, cpsROMs499, cpsROMs500, cpsROMs501)
	cps2(&Set{Name: "dstlkur1", Title: "Darkstalkers: The Night Warriors (USA 940705)", Year: "1994", Maker: "Capcom", Parent: "dstlk", Extra: []ROM{{"dstlku.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs503, cpsROMs499, cpsROMs500, cpsROMs501)
	cps2(&Set{Name: "dstlka", Title: "Darkstalkers: The Night Warriors (Asia 940705)", Year: "1994", Maker: "Capcom", Parent: "dstlk", Extra: []ROM{{"dstlka.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs504, cpsROMs499, cpsROMs500, cpsROMs501)
	cps2(&Set{Name: "dstlkh", Title: "Darkstalkers: The Night Warriors (Hispanic 940818)", Year: "1994", Maker: "Capcom", Parent: "dstlk", Extra: []ROM{{"dstlkh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs505, cpsROMs499, cpsROMs500, cpsROMs501)
	cps2(&Set{Name: "vampj", Title: "Vampire: The Night Warriors (Japan 940705)", Year: "1994", Maker: "Capcom", Parent: "dstlk", Extra: []ROM{{"vampj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs506, cpsROMs499, cpsROMs500, cpsROMs501)
	cps2(&Set{Name: "vampja", Title: "Vampire: The Night Warriors (Japan 940705 alt)", Year: "1994", Maker: "Capcom", Parent: "dstlk", Extra: []ROM{{"vampj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs507, cpsROMs499, cpsROMs500, cpsROMs501)
	cps2(&Set{Name: "vampjr1", Title: "Vampire: The Night Warriors (Japan 940630)", Year: "1994", Maker: "Capcom", Parent: "dstlk", Extra: []ROM{{"vampj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs508, cpsROMs499, cpsROMs500, cpsROMs501)
	cps2(&Set{Name: "ringdest", Title: "Ring of Destruction: Slammasters II (Euro 940902)", Year: "1994", Maker: "Capcom", Extra: []ROM{{"ringdest.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs509, cpsROMs510, cpsROMs511, cpsROMs512)
	cps2(&Set{Name: "ringdesta", Title: "Ring of Destruction: Slammasters II (Asia 940831)", Year: "1994", Maker: "Capcom", Parent: "ringdest", Extra: []ROM{{"ringdesta.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs513, cpsROMs510, cpsROMs511, cpsROMs512)
	cps2(&Set{Name: "ringdesth", Title: "Ring of Destruction: Slammasters II (Hispanic 940902)", Year: "1994", Maker: "Capcom", Parent: "ringdest", Extra: []ROM{{"ringdesth.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs514, cpsROMs510, cpsROMs511, cpsROMs512)
	cps2(&Set{Name: "ringdestb", Title: "Ring of Destruction: Slammasters II (Brazil 940902)", Year: "1994", Maker: "Capcom", Parent: "ringdest", Extra: []ROM{{"ringdesth.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs515, cpsROMs510, cpsROMs511, cpsROMs512)
	cps2(&Set{Name: "smbomb", Title: "Super Muscle Bomber: The International Blowout (Japan 940831)", Year: "1994", Maker: "Capcom", Parent: "ringdest", Extra: []ROM{{"smbomb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs516, cpsROMs510, cpsROMs511, cpsROMs512)
	cps2(&Set{Name: "smbombr1", Title: "Super Muscle Bomber: The International Blowout (Japan 940808)", Year: "1994", Maker: "Capcom", Parent: "ringdest", Extra: []ROM{{"smbomb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs517, cpsROMs510, cpsROMs511, cpsROMs512)
	cps2(&Set{Name: "armwar", Title: "Armored Warriors (Euro 941024)", Year: "1994", Maker: "Capcom", Extra: []ROM{{"armwar.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs518, cpsROMs519, cpsROMs520, cpsROMs521)
	cps2(&Set{Name: "armwarr1", Title: "Armored Warriors (Euro 941011)", Year: "1994", Maker: "Capcom", Parent: "armwar", Extra: []ROM{{"armwar.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs522, cpsROMs519, cpsROMs520, cpsROMs521)
	cps2(&Set{Name: "armwaru", Title: "Armored Warriors (USA 941024)", Year: "1994", Maker: "Capcom", Parent: "armwar", Extra: []ROM{{"armwaru.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs523, cpsROMs519, cpsROMs520, cpsROMs521)
	cps2(&Set{Name: "armwaru1", Title: "Armored Warriors (USA 940920)", Year: "1994", Maker: "Capcom", Parent: "armwar", Extra: []ROM{{"armwaru.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs524, cpsROMs519, cpsROMs520, cpsROMs521)
	cps2(&Set{Name: "armwarb", Title: "Armored Warriors (Brazil 941024)", Year: "1994", Maker: "Capcom", Parent: "armwar", Extra: []ROM{{"armwarb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs525, cpsROMs519, cpsROMs520, cpsROMs521)
	cps2(&Set{Name: "pgear", Title: "Powered Gear: Strategic Variant Armor Equipment (Japan 941024)", Year: "1994", Maker: "Capcom", Parent: "armwar", Extra: []ROM{{"pgear.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs526, cpsROMs519, cpsROMs520, cpsROMs521)
	cps2(&Set{Name: "pgearr1", Title: "Powered Gear: Strategic Variant Armor Equipment (Japan 940916)", Year: "1994", Maker: "Capcom", Parent: "armwar", Extra: []ROM{{"pgear.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs527, cpsROMs519, cpsROMs520, cpsROMs521)
	cps2(&Set{Name: "armwara", Title: "Armored Warriors (Asia 941024)", Year: "1994", Maker: "Capcom", Parent: "armwar", Extra: []ROM{{"armwara.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs528, cpsROMs519, cpsROMs520, cpsROMs521)
	cps2(&Set{Name: "armwarar1", Title: "Armored Warriors (Asia 940920)", Year: "1994", Maker: "Capcom", Parent: "armwar", Extra: []ROM{{"armwara.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs529, cpsROMs519, cpsROMs520, cpsROMs521)
	cps2(&Set{Name: "xmcota", Title: "X-Men: Children of the Atom (Euro 950331)", Year: "1994", Maker: "Capcom", Extra: []ROM{{"xmcota.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs530, cpsROMs531, cpsROMs532, cpsROMs533)
	cps2(&Set{Name: "xmcotar1", Title: "X-Men: Children of the Atom (Euro 950105)", Year: "1994", Maker: "Capcom", Parent: "xmcota", Extra: []ROM{{"xmcota.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs534, cpsROMs531, cpsROMs532, cpsROMs533)
	cps2(&Set{Name: "xmcotau", Title: "X-Men: Children of the Atom (USA 950105)", Year: "1994", Maker: "Capcom", Parent: "xmcota", Extra: []ROM{{"xmcotau.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs535, cpsROMs531, cpsROMs532, cpsROMs533)
	cps2(&Set{Name: "xmcotab", Title: "X-Men: Children of the Atom (Brazil 950331)", Year: "1994", Maker: "Capcom", Parent: "xmcota", Extra: []ROM{{"xmcotab.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs536, cpsROMs531, cpsROMs532, cpsROMs533)
	cps2(&Set{Name: "xmcotah", Title: "X-Men: Children of the Atom (Hispanic 950331)", Year: "1994", Maker: "Capcom", Parent: "xmcota", Extra: []ROM{{"xmcotah.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs537, cpsROMs531, cpsROMs532, cpsROMs533)
	cps2(&Set{Name: "xmcotahr1", Title: "X-Men: Children of the Atom (Hispanic 950105)", Year: "1994", Maker: "Capcom", Parent: "xmcota", Extra: []ROM{{"xmcotah.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs538, cpsROMs531, cpsROMs532, cpsROMs533)
	cps2(&Set{Name: "xmcotaj", Title: "X-Men: Children of the Atom (Japan 950105)", Year: "1994", Maker: "Capcom", Parent: "xmcota", Extra: []ROM{{"xmcotaj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs539, cpsROMs531, cpsROMs532, cpsROMs533)
	cps2(&Set{Name: "xmcotaj1", Title: "X-Men: Children of the Atom (Japan 941222)", Year: "1994", Maker: "Capcom", Parent: "xmcota", Extra: []ROM{{"xmcotaj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs540, cpsROMs531, cpsROMs532, cpsROMs533)
	cps2(&Set{Name: "xmcotaj2", Title: "X-Men: Children of the Atom (Japan 941219)", Year: "1994", Maker: "Capcom", Parent: "xmcota", Extra: []ROM{{"xmcotaj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs541, cpsROMs531, cpsROMs532, cpsROMs533)
	cps2(&Set{Name: "xmcotaj3", Title: "X-Men: Children of the Atom (Japan 941217)", Year: "1994", Maker: "Capcom", Parent: "xmcota", Extra: []ROM{{"xmcotaj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs542, cpsROMs531, cpsROMs532, cpsROMs533)
	cps2(&Set{Name: "xmcotajr", Title: "X-Men: Children of the Atom (Japan 941208 rent version)", Year: "1994", Maker: "Capcom", Parent: "xmcota", Extra: []ROM{{"xmcotaj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs543, cpsROMs531, cpsROMs544, cpsROMs533)
	cps2(&Set{Name: "xmcotaa", Title: "X-Men: Children of the Atom (Asia 950105)", Year: "1994", Maker: "Capcom", Parent: "xmcota", Extra: []ROM{{"xmcotaa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs545, cpsROMs531, cpsROMs532, cpsROMs533)
	cps2(&Set{Name: "xmcotaar1", Title: "X-Men: Children of the Atom (Asia 941219)", Year: "1994", Maker: "Capcom", Parent: "xmcota", Extra: []ROM{{"xmcotaa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs546, cpsROMs531, cpsROMs532, cpsROMs533)
	cps2(&Set{Name: "xmcotaar2", Title: "X-Men: Children of the Atom (Asia 941217)", Year: "1994", Maker: "Capcom", Parent: "xmcota", Extra: []ROM{{"xmcotaa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs547, cpsROMs531, cpsROMs532, cpsROMs533)
	cps2(&Set{Name: "nwarr", Title: "Night Warriors: Darkstalkers' Revenge (Euro 950316)", Year: "1995", Maker: "Capcom", Extra: []ROM{{"nwarr.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs548, cpsROMs549, cpsROMs550, cpsROMs551)
	cps2(&Set{Name: "nwarru", Title: "Night Warriors: Darkstalkers' Revenge (USA 950406)", Year: "1995", Maker: "Capcom", Parent: "nwarr", Extra: []ROM{{"nwarru.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs552, cpsROMs549, cpsROMs550, cpsROMs551)
	cps2(&Set{Name: "nwarrh", Title: "Night Warriors: Darkstalkers' Revenge (Hispanic 950403)", Year: "1995", Maker: "Capcom", Parent: "nwarr", Extra: []ROM{{"nwarrh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs553, cpsROMs549, cpsROMs550, cpsROMs551)
	cps2(&Set{Name: "nwarrb", Title: "Night Warriors: Darkstalkers' Revenge (Brazil 950403)", Year: "1995", Maker: "Capcom", Parent: "nwarr", Extra: []ROM{{"nwarrb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs554, cpsROMs549, cpsROMs550, cpsROMs551)
	cps2(&Set{Name: "nwarra", Title: "Night Warriors: Darkstalkers' Revenge (Asia 950302)", Year: "1995", Maker: "Capcom", Parent: "nwarr", Extra: []ROM{{"nwarra.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs555, cpsROMs549, cpsROMs550, cpsROMs551)
	cps2(&Set{Name: "vhuntj", Title: "Vampire Hunter: Darkstalkers' Revenge (Japan 950316)", Year: "1995", Maker: "Capcom", Parent: "nwarr", Extra: []ROM{{"vhuntj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs556, cpsROMs549, cpsROMs550, cpsROMs551)
	cps2(&Set{Name: "vhuntjr1s", Title: "Vampire Hunter: Darkstalkers' Revenge (Japan 950307 stop version)", Year: "1995", Maker: "Capcom", Parent: "nwarr", Extra: []ROM{{"vhuntj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs557, cpsROMs549, cpsROMs550, cpsROMs551)
	cps2(&Set{Name: "vhuntjr1", Title: "Vampire Hunter: Darkstalkers' Revenge (Japan 950307)", Year: "1995", Maker: "Capcom", Parent: "nwarr", Extra: []ROM{{"vhuntj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs558, cpsROMs549, cpsROMs550, cpsROMs551)
	cps2(&Set{Name: "vhuntjr2", Title: "Vampire Hunter: Darkstalkers' Revenge (Japan 950302)", Year: "1995", Maker: "Capcom", Parent: "nwarr", Extra: []ROM{{"vhuntj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs559, cpsROMs549, cpsROMs550, cpsROMs551)
	cps2(&Set{Name: "cybots", Title: "Cyberbots: Fullmetal Madness (Euro 950424)", Year: "1995", Maker: "Capcom", Extra: []ROM{{"cybots.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs560, cpsROMs561, cpsROMs562, cpsROMs563)
	cps2(&Set{Name: "cybotsu", Title: "Cyberbots: Fullmetal Madness (USA 950424)", Year: "1995", Maker: "Capcom", Parent: "cybots", Extra: []ROM{{"cybotsu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs564, cpsROMs561, cpsROMs562, cpsROMs563)
	cps2(&Set{Name: "cybotsj", Title: "Cyberbots: Fullmetal Madness (Japan 950420)", Year: "1995", Maker: "Capcom", Parent: "cybots", Extra: []ROM{{"cybotsj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs565, cpsROMs561, cpsROMs562, cpsROMs563)
	cps2(&Set{Name: "sfa", Title: "Street Fighter Alpha: Warriors' Dreams (Euro 950727)", Year: "1995", Maker: "Capcom", Extra: []ROM{{"sfa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs566, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "sfar1", Title: "Street Fighter Alpha: Warriors' Dreams (Euro 950718)", Year: "1995", Maker: "Capcom", Parent: "sfa", Extra: []ROM{{"sfa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs570, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "sfar2", Title: "Street Fighter Alpha: Warriors' Dreams (Euro 950627)", Year: "1995", Maker: "Capcom", Parent: "sfa", Extra: []ROM{{"sfa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs571, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "sfar3", Title: "Street Fighter Alpha: Warriors' Dreams (Euro 950605)", Year: "1995", Maker: "Capcom", Parent: "sfa", Extra: []ROM{{"sfa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs572, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "sfau", Title: "Street Fighter Alpha: Warriors' Dreams (USA 950627)", Year: "1995", Maker: "Capcom", Parent: "sfa", Extra: []ROM{{"sfau.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs573, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "sfza", Title: "Street Fighter Zero (Asia 950627)", Year: "1995", Maker: "Capcom", Parent: "sfa", Extra: []ROM{{"sfza.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs574, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "sfzar1", Title: "Street Fighter Zero (Asia 950605)", Year: "1995", Maker: "Capcom", Parent: "sfa", Extra: []ROM{{"sfza.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs575, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "sfzj", Title: "Street Fighter Zero (Japan 950727)", Year: "1995", Maker: "Capcom", Parent: "sfa", Extra: []ROM{{"sfzj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs576, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "sfzjr1", Title: "Street Fighter Zero (Japan 950627)", Year: "1995", Maker: "Capcom", Parent: "sfa", Extra: []ROM{{"sfzj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs577, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "sfzjr2", Title: "Street Fighter Zero (Japan 950605)", Year: "1995", Maker: "Capcom", Parent: "sfa", Extra: []ROM{{"sfzj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs578, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "sfzh", Title: "Street Fighter Zero (Hispanic 950718)", Year: "1995", Maker: "Capcom", Parent: "sfa", Extra: []ROM{{"sfzh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs579, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "sfzhr1", Title: "Street Fighter Zero (Hispanic 950627)", Year: "1995", Maker: "Capcom", Parent: "sfa", Extra: []ROM{{"sfzh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs580, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "sfzb", Title: "Street Fighter Zero (Brazil 951109)", Year: "1995", Maker: "Capcom", Parent: "sfa", Extra: []ROM{{"sfzb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs581, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "sfzbr1", Title: "Street Fighter Zero (Brazil 950727)", Year: "1995", Maker: "Capcom", Parent: "sfa", Extra: []ROM{{"sfzb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs582, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "mmancp2u", Title: "Mega Man: The Power Battle (CPS2, USA 951006, SAMPLE Version)", Year: "1995", Maker: "Capcom", Parent: "megaman", Extra: []ROM{{"mmancp2u.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs583, cpsROMs584, cpsROMs585, cpsROMs586)
	cps2(&Set{Name: "mmancp2ur1", Title: "Mega Man: The Power Battle (CPS2, USA 950926, SAMPLE Version)", Year: "1995", Maker: "Capcom", Parent: "megaman", Extra: []ROM{{"mmancp2u.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs587, cpsROMs584, cpsROMs585, cpsROMs586)
	cps2(&Set{Name: "mmancp2ur2", Title: "Mega Man: The Power Battle (CPS2, USA 950925, SAMPLE Version)", Year: "1995", Maker: "Capcom", Parent: "megaman", Extra: []ROM{{"mmancp2u.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs588, cpsROMs584, cpsROMs585, cpsROMs586)
	cps2(&Set{Name: "rmancp2j", Title: "Rockman: The Power Battle (CPS2, Japan 950922)", Year: "1995", Maker: "Capcom", Parent: "megaman", Extra: []ROM{{"rmancp2j.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs589, cpsROMs584, cpsROMs585, cpsROMs586)
	cps2(&Set{Name: "msh", Title: "Marvel Super Heroes (Euro 951024)", Year: "1995", Maker: "Capcom", Extra: []ROM{{"msh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs590, cpsROMs591, cpsROMs592, cpsROMs593)
	cps2(&Set{Name: "mshu", Title: "Marvel Super Heroes (USA 951024)", Year: "1995", Maker: "Capcom", Parent: "msh", Extra: []ROM{{"mshu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs594, cpsROMs591, cpsROMs592, cpsROMs593)
	cps2(&Set{Name: "mshj", Title: "Marvel Super Heroes (Japan 951117)", Year: "1995", Maker: "Capcom", Parent: "msh", Extra: []ROM{{"mshj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs595, cpsROMs591, cpsROMs592, cpsROMs593)
	cps2(&Set{Name: "mshjr1", Title: "Marvel Super Heroes (Japan 951024)", Year: "1995", Maker: "Capcom", Parent: "msh", Extra: []ROM{{"mshj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs596, cpsROMs591, cpsROMs592, cpsROMs593)
	cps2(&Set{Name: "msha", Title: "Marvel Super Heroes (Asia 951024)", Year: "1995", Maker: "Capcom", Parent: "msh", Extra: []ROM{{"msha.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs597, cpsROMs591, cpsROMs592, cpsROMs593)
	cps2(&Set{Name: "mshh", Title: "Marvel Super Heroes (Hispanic 951117)", Year: "1995", Maker: "Capcom", Parent: "msh", Extra: []ROM{{"mshh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs598, cpsROMs591, cpsROMs592, cpsROMs593)
	cps2(&Set{Name: "mshb", Title: "Marvel Super Heroes (Brazil 951117)", Year: "1995", Maker: "Capcom", Parent: "msh", Extra: []ROM{{"mshb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs599, cpsROMs591, cpsROMs592, cpsROMs593)
	cps2(&Set{Name: "mshbr1", Title: "Marvel Super Heroes (Brazil 951024)", Year: "1995", Maker: "Capcom", Parent: "msh", Extra: []ROM{{"mshb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs600, cpsROMs591, cpsROMs592, cpsROMs593)
	cps2(&Set{Name: "19xx", Title: "19XX: The War Against Destiny (Euro 960104)", Year: "1996", Maker: "Capcom", Rotate: 90, Extra: []ROM{{"19xx.key", 20, "key", 0, 0, 0, false}}}, cpsKind{rotate: true},
		cpsROMs601, cpsROMs602, cpsROMs603, cpsROMs604)
	cps2(&Set{Name: "19xxu", Title: "19XX: The War Against Destiny (USA 951207)", Year: "1996", Maker: "Capcom", Parent: "19xx", Rotate: 90, Extra: []ROM{{"19xxu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{rotate: true},
		cpsROMs605, cpsROMs602, cpsROMs603, cpsROMs604)
	cps2(&Set{Name: "19xxa", Title: "19XX: The War Against Destiny (Asia 960104)", Year: "1996", Maker: "Capcom", Parent: "19xx", Rotate: 90, Extra: []ROM{{"19xxa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{rotate: true},
		cpsROMs606, cpsROMs602, cpsROMs603, cpsROMs604)
	cps2(&Set{Name: "19xxar1", Title: "19XX: The War Against Destiny (Asia 951207)", Year: "1996", Maker: "Capcom", Parent: "19xx", Rotate: 90, Extra: []ROM{{"19xxa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{rotate: true},
		cpsROMs607, cpsROMs602, cpsROMs603, cpsROMs604)
	cps2(&Set{Name: "19xxj", Title: "19XX: The War Against Destiny (Japan 960104, yellow case)", Year: "1996", Maker: "Capcom", Parent: "19xx", Rotate: 90, Extra: []ROM{{"19xxj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{rotate: true},
		cpsROMs608, cpsROMs609, cpsROMs610, cpsROMs611)
	cps2(&Set{Name: "19xxjr1", Title: "19XX: The War Against Destiny (Japan 951225)", Year: "1996", Maker: "Capcom", Parent: "19xx", Rotate: 90, Extra: []ROM{{"19xxj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{rotate: true},
		cpsROMs612, cpsROMs602, cpsROMs603, cpsROMs604)
	cps2(&Set{Name: "19xxjr2", Title: "19XX: The War Against Destiny (Japan 951207)", Year: "1996", Maker: "Capcom", Parent: "19xx", Rotate: 90, Extra: []ROM{{"19xxj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{rotate: true},
		cpsROMs613, cpsROMs602, cpsROMs603, cpsROMs604)
	cps2(&Set{Name: "19xxh", Title: "19XX: The War Against Destiny (Hispanic 951218)", Year: "1996", Maker: "Capcom", Parent: "19xx", Rotate: 90, Extra: []ROM{{"19xxh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{rotate: true},
		cpsROMs614, cpsROMs602, cpsROMs603, cpsROMs604)
	cps2(&Set{Name: "19xxb", Title: "19XX: The War Against Destiny (Brazil 951218)", Year: "1996", Maker: "Capcom", Parent: "19xx", Rotate: 90, Extra: []ROM{{"19xxb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{rotate: true},
		cpsROMs615, cpsROMs602, cpsROMs603, cpsROMs604)
	cps2(&Set{Name: "ddsom", Title: "Dungeons & Dragons: Shadow over Mystara (Euro 960619)", Year: "1996", Maker: "Capcom", Extra: []ROM{{"ddsom.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs616, cpsROMs617, cpsROMs618, cpsROMs619)
	cps2(&Set{Name: "ddsomr1", Title: "Dungeons & Dragons: Shadow over Mystara (Euro 960223)", Year: "1996", Maker: "Capcom", Parent: "ddsom", Extra: []ROM{{"ddsom.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs620, cpsROMs617, cpsROMs618, cpsROMs619)
	cps2(&Set{Name: "ddsomr2", Title: "Dungeons & Dragons: Shadow over Mystara (Euro 960209)", Year: "1996", Maker: "Capcom", Parent: "ddsom", Extra: []ROM{{"ddsom.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs621, cpsROMs617, cpsROMs618, cpsROMs619)
	cps2(&Set{Name: "ddsomr3", Title: "Dungeons & Dragons: Shadow over Mystara (Euro 960208)", Year: "1996", Maker: "Capcom", Parent: "ddsom", Extra: []ROM{{"ddsom.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs622, cpsROMs617, cpsROMs618, cpsROMs619)
	cps2(&Set{Name: "ddsomu", Title: "Dungeons & Dragons: Shadow over Mystara (USA 960619)", Year: "1996", Maker: "Capcom", Parent: "ddsom", Extra: []ROM{{"ddsomu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs623, cpsROMs617, cpsROMs618, cpsROMs619)
	cps2(&Set{Name: "ddsomur1", Title: "Dungeons & Dragons: Shadow over Mystara (USA 960209)", Year: "1996", Maker: "Capcom", Parent: "ddsom", Extra: []ROM{{"ddsomu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs624, cpsROMs617, cpsROMs618, cpsROMs619)
	cps2(&Set{Name: "ddsomj", Title: "Dungeons & Dragons: Shadow over Mystara (Japan 960619)", Year: "1996", Maker: "Capcom", Parent: "ddsom", Extra: []ROM{{"ddsomj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs625, cpsROMs617, cpsROMs618, cpsROMs619)
	cps2(&Set{Name: "ddsomjr1", Title: "Dungeons & Dragons: Shadow over Mystara (Japan 960206)", Year: "1996", Maker: "Capcom", Parent: "ddsom", Extra: []ROM{{"ddsomj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs626, cpsROMs617, cpsROMs618, cpsROMs619)
	cps2(&Set{Name: "ddsomjr2", Title: "Dungeons & Dragons: Shadow over Mystara (Japan 960223)", Year: "1996", Maker: "Capcom", Parent: "ddsom", Extra: []ROM{{"ddsomj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs626, cpsROMs617, cpsROMs618, cpsROMs619)
	cps2(&Set{Name: "ddsoma", Title: "Dungeons & Dragons: Shadow over Mystara (Asia 960619)", Year: "1996", Maker: "Capcom", Parent: "ddsom", Extra: []ROM{{"ddsoma.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs627, cpsROMs617, cpsROMs618, cpsROMs619)
	cps2(&Set{Name: "ddsomar1", Title: "Dungeons & Dragons: Shadow over Mystara (Asia 960208)", Year: "1996", Maker: "Capcom", Parent: "ddsom", Extra: []ROM{{"ddsoma.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs628, cpsROMs617, cpsROMs618, cpsROMs619)
	cps2(&Set{Name: "ddsomh", Title: "Dungeons & Dragons: Shadow over Mystara (Hispanic 960223)", Year: "1996", Maker: "Capcom", Parent: "ddsom", Extra: []ROM{{"ddsomh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs629, cpsROMs617, cpsROMs618, cpsROMs619)
	cps2(&Set{Name: "ddsomb", Title: "Dungeons & Dragons: Shadow over Mystara (Brazil 960223)", Year: "1996", Maker: "Capcom", Parent: "ddsom", Extra: []ROM{{"ddsomb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs630, cpsROMs617, cpsROMs618, cpsROMs619)
	cps2(&Set{Name: "sfa2", Title: "Street Fighter Alpha 2 (Euro 960229)", Year: "1996", Maker: "Capcom", Extra: []ROM{{"sfa2.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs631, cpsROMs632, cpsROMs633, cpsROMs634)
	cps2(&Set{Name: "sfa2u", Title: "Street Fighter Alpha 2 (USA 960430)", Year: "1996", Maker: "Capcom", Parent: "sfa2", Extra: []ROM{{"sfa2u.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs635, cpsROMs632, cpsROMs633, cpsROMs634)
	cps2(&Set{Name: "sfa2ur1", Title: "Street Fighter Alpha 2 (USA 960306)", Year: "1996", Maker: "Capcom", Parent: "sfa2", Extra: []ROM{{"sfa2u.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs636, cpsROMs632, cpsROMs633, cpsROMs634)
	cps2(&Set{Name: "sfz2j", Title: "Street Fighter Zero 2 (Japan 960430)", Year: "1996", Maker: "Capcom", Parent: "sfa2", Extra: []ROM{{"sfz2j.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs637, cpsROMs632, cpsROMs633, cpsROMs634)
	cps2(&Set{Name: "sfz2jr1", Title: "Street Fighter Zero 2 (Japan 960227)", Year: "1996", Maker: "Capcom", Parent: "sfa2", Extra: []ROM{{"sfz2j.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs638, cpsROMs632, cpsROMs633, cpsROMs634)
	cps2(&Set{Name: "sfz2a", Title: "Street Fighter Zero 2 (Asia 960227)", Year: "1996", Maker: "Capcom", Parent: "sfa2", Extra: []ROM{{"sfz2a.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs639, cpsROMs632, cpsROMs633, cpsROMs634)
	cps2(&Set{Name: "sfz2b", Title: "Street Fighter Zero 2 (Brazil 960531)", Year: "1996", Maker: "Capcom", Parent: "sfa2", Extra: []ROM{{"sfz2b.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs640, cpsROMs632, cpsROMs633, cpsROMs634)
	cps2(&Set{Name: "sfz2br1", Title: "Street Fighter Zero 2 (Brazil 960304)", Year: "1996", Maker: "Capcom", Parent: "sfa2", Extra: []ROM{{"sfz2b.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs641, cpsROMs632, cpsROMs633, cpsROMs634)
	cps2(&Set{Name: "sfz2h", Title: "Street Fighter Zero 2 (Hispanic 960304)", Year: "1996", Maker: "Capcom", Parent: "sfa2", Extra: []ROM{{"sfz2h.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs642, cpsROMs632, cpsROMs633, cpsROMs634)
	cps2(&Set{Name: "sfz2n", Title: "Street Fighter Zero 2 (Oceania 960229)", Year: "1996", Maker: "Capcom", Parent: "sfa2", Extra: []ROM{{"sfz2n.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs643, cpsROMs632, cpsROMs633, cpsROMs634)
	cps2(&Set{Name: "sfz2al", Title: "Street Fighter Zero 2 Alpha (Asia 960826)", Year: "1996", Maker: "Capcom", Extra: []ROM{{"sfz2al.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs644, cpsROMs645, cpsROMs646, cpsROMs647)
	cps2(&Set{Name: "sfz2alr1", Title: "Street Fighter Zero 2 Alpha (Asia 960805)", Year: "1996", Maker: "Capcom", Parent: "sfz2al", Extra: []ROM{{"sfz2al.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs648, cpsROMs649, cpsROMs646, cpsROMs647)
	cps2(&Set{Name: "sfz2alj", Title: "Street Fighter Zero 2 Alpha (Japan 960805)", Year: "1996", Maker: "Capcom", Parent: "sfz2al", Extra: []ROM{{"sfz2alj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs650, cpsROMs645, cpsROMs646, cpsROMs647)
	cps2(&Set{Name: "sfz2alh", Title: "Street Fighter Zero 2 Alpha (Hispanic 960813)", Year: "1996", Maker: "Capcom", Parent: "sfz2al", Extra: []ROM{{"sfz2alh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs651, cpsROMs645, cpsROMs646, cpsROMs647)
	cps2(&Set{Name: "sfz2alb", Title: "Street Fighter Zero 2 Alpha (Brazil 960813)", Year: "1996", Maker: "Capcom", Parent: "sfz2al", Extra: []ROM{{"sfz2alb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs652, cpsROMs645, cpsROMs646, cpsROMs647)
	cps2(&Set{Name: "spf2t", Title: "Super Puzzle Fighter II Turbo (Euro 960529)", Year: "1996", Maker: "Capcom", Extra: []ROM{{"spf2t.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs653, cpsROMs654, cpsROMs655, cpsROMs656)
	cps2(&Set{Name: "spf2tu", Title: "Super Puzzle Fighter II Turbo (USA 960620)", Year: "1996", Maker: "Capcom", Parent: "spf2t", Extra: []ROM{{"spf2tu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs657, cpsROMs654, cpsROMs655, cpsROMs656)
	cps2(&Set{Name: "spf2xj", Title: "Super Puzzle Fighter II X (Japan 960531)", Year: "1996", Maker: "Capcom", Parent: "spf2t", Extra: []ROM{{"spf2xj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs658, cpsROMs654, cpsROMs655, cpsROMs656)
	cps2(&Set{Name: "spf2ta", Title: "Super Puzzle Fighter II Turbo (Asia 960529)", Year: "1996", Maker: "Capcom", Parent: "spf2t", Extra: []ROM{{"spf2ta.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs659, cpsROMs654, cpsROMs655, cpsROMs656)
	cps2(&Set{Name: "spf2th", Title: "Super Puzzle Fighter II Turbo (Hispanic 960531)", Year: "1996", Maker: "Capcom", Parent: "spf2t", Extra: []ROM{{"spf2th.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs660, cpsROMs654, cpsROMs655, cpsROMs656)
	cps2(&Set{Name: "megaman2", Title: "Mega Man 2: The Power Fighters (USA 960708)", Year: "1996", Maker: "Capcom", Extra: []ROM{{"megaman2.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs661, cpsROMs662, cpsROMs663, cpsROMs664)
	cps2(&Set{Name: "megaman2a", Title: "Mega Man 2: The Power Fighters (Asia 960708)", Year: "1996", Maker: "Capcom", Parent: "megaman2", Extra: []ROM{{"megaman2a.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs665, cpsROMs662, cpsROMs663, cpsROMs664)
	cps2(&Set{Name: "rockman2j", Title: "Rockman 2: The Power Fighters (Japan 960708)", Year: "1996", Maker: "Capcom", Parent: "megaman2", Extra: []ROM{{"rockman2j.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs666, cpsROMs662, cpsROMs663, cpsROMs664)
	cps2(&Set{Name: "megaman2h", Title: "Mega Man 2: The Power Fighters (Hispanic 960712)", Year: "1996", Maker: "Capcom", Parent: "megaman2", Extra: []ROM{{"megaman2h.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs667, cpsROMs662, cpsROMs663, cpsROMs664)
	cps2(&Set{Name: "qndream", Title: "Quiz Nanairo Dreams: Nijiirochou no Kiseki (Japan 96086)", Year: "1996", Maker: "Capcom", Extra: []ROM{{"qndream.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadQuiz},
		cpsROMs668, cpsROMs669, cpsROMs670, cpsROMs671)
	cps2(&Set{Name: "xmvsf", Title: "X-Men Vs. Street Fighter (Euro 961004)", Year: "1996", Maker: "Capcom", Extra: []ROM{{"xmvsf.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs672, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "xmvsfr1", Title: "X-Men Vs. Street Fighter (Euro 960910)", Year: "1996", Maker: "Capcom", Parent: "xmvsf", Extra: []ROM{{"xmvsf.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs676, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "xmvsfu", Title: "X-Men Vs. Street Fighter (USA 961023)", Year: "1996", Maker: "Capcom", Parent: "xmvsf", Extra: []ROM{{"xmvsfu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs677, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "xmvsfur1", Title: "X-Men Vs. Street Fighter (USA 961004)", Year: "1996", Maker: "Capcom", Parent: "xmvsf", Extra: []ROM{{"xmvsfu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs678, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "xmvsfur2", Title: "X-Men Vs. Street Fighter (USA 960910)", Year: "1996", Maker: "Capcom", Parent: "xmvsf", Extra: []ROM{{"xmvsfu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs679, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "xmvsfj", Title: "X-Men Vs. Street Fighter (Japan 961023)", Year: "1996", Maker: "Capcom", Parent: "xmvsf", Extra: []ROM{{"xmvsfj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs680, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "xmvsfjr1", Title: "X-Men Vs. Street Fighter (Japan 961004)", Year: "1996", Maker: "Capcom", Parent: "xmvsf", Extra: []ROM{{"xmvsfj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs681, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "xmvsfjr2", Title: "X-Men Vs. Street Fighter (Japan 960910)", Year: "1996", Maker: "Capcom", Parent: "xmvsf", Extra: []ROM{{"xmvsfj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs682, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "xmvsfjr3", Title: "X-Men Vs. Street Fighter (Japan 960909)", Year: "1996", Maker: "Capcom", Parent: "xmvsf", Extra: []ROM{{"xmvsfj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs683, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "xmvsfa", Title: "X-Men Vs. Street Fighter (Asia 961023)", Year: "1996", Maker: "Capcom", Parent: "xmvsf", Extra: []ROM{{"xmvsfa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs684, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "xmvsfar1", Title: "X-Men Vs. Street Fighter (Asia 961004)", Year: "1996", Maker: "Capcom", Parent: "xmvsf", Extra: []ROM{{"xmvsfa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs685, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "xmvsfar2", Title: "X-Men Vs. Street Fighter (Asia 960919)", Year: "1996", Maker: "Capcom", Parent: "xmvsf", Extra: []ROM{{"xmvsfa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs686, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "xmvsfar3", Title: "X-Men Vs. Street Fighter (Asia 960910)", Year: "1996", Maker: "Capcom", Parent: "xmvsf", Extra: []ROM{{"xmvsfa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs687, cpsROMs673, cpsROMs688, cpsROMs675)
	cps2(&Set{Name: "xmvsfh", Title: "X-Men Vs. Street Fighter (Hispanic 961004)", Year: "1996", Maker: "Capcom", Parent: "xmvsf", Extra: []ROM{{"xmvsfh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs689, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "xmvsfb", Title: "X-Men Vs. Street Fighter (Brazil 961023)", Year: "1996", Maker: "Capcom", Parent: "xmvsf", Extra: []ROM{{"xmvsfb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs690, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "batcir", Title: "Battle Circuit (Euro 970319)", Year: "1997", Maker: "Capcom", Extra: []ROM{{"batcir.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs691, cpsROMs692, cpsROMs693, cpsROMs694)
	cps2(&Set{Name: "batcira", Title: "Battle Circuit (Asia 970319)", Year: "1997", Maker: "Capcom", Parent: "batcir", Extra: []ROM{{"batcira.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs695, cpsROMs692, cpsROMs693, cpsROMs694)
	cps2(&Set{Name: "batcirj", Title: "Battle Circuit (Japan 970319)", Year: "1997", Maker: "Capcom", Parent: "batcir", Extra: []ROM{{"batcirj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs696, cpsROMs692, cpsROMs693, cpsROMs694)
	cps2(&Set{Name: "vsav", Title: "Vampire Savior: The Lord of Vampire (Euro 970519)", Year: "1997", Maker: "Capcom", Extra: []ROM{{"vsav.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs697, cpsROMs698, cpsROMs699, cpsROMs700)
	cps2(&Set{Name: "vsavu", Title: "Vampire Savior: The Lord of Vampire (USA 970519)", Year: "1997", Maker: "Capcom", Parent: "vsav", Extra: []ROM{{"vsavu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs701, cpsROMs698, cpsROMs699, cpsROMs700)
	cps2(&Set{Name: "vsavj", Title: "Vampire Savior: The Lord of Vampire (Japan 970519)", Year: "1997", Maker: "Capcom", Parent: "vsav", Extra: []ROM{{"vsavj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs702, cpsROMs698, cpsROMs699, cpsROMs700)
	cps2(&Set{Name: "vsava", Title: "Vampire Savior: The Lord of Vampire (Asia 970519)", Year: "1997", Maker: "Capcom", Parent: "vsav", Extra: []ROM{{"vsava.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs703, cpsROMs698, cpsROMs699, cpsROMs700)
	cps2(&Set{Name: "vsavh", Title: "Vampire Savior: The Lord of Vampire (Hispanic 970519)", Year: "1997", Maker: "Capcom", Parent: "vsav", Extra: []ROM{{"vsavh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs704, cpsROMs698, cpsROMs699, cpsROMs700)
	cps2(&Set{Name: "vsavb", Title: "Vampire Savior: The Lord of Vampire (Brazil 970519)", Year: "1997", Maker: "Capcom", Parent: "vsav", Extra: []ROM{{"vsavb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs705, cpsROMs698, cpsROMs699, cpsROMs700)
	cps2(&Set{Name: "mshvsf", Title: "Marvel Super Heroes Vs. Street Fighter (Euro 970625)", Year: "1997", Maker: "Capcom", Extra: []ROM{{"mshvsf.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs706, cpsROMs707, cpsROMs708, cpsROMs709)
	cps2(&Set{Name: "mshvsfu", Title: "Marvel Super Heroes Vs. Street Fighter (USA 970827)", Year: "1997", Maker: "Capcom", Parent: "mshvsf", Extra: []ROM{{"mshvsfu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs710, cpsROMs707, cpsROMs708, cpsROMs709)
	cps2(&Set{Name: "mshvsfu1", Title: "Marvel Super Heroes Vs. Street Fighter (USA 970625)", Year: "1997", Maker: "Capcom", Parent: "mshvsf", Extra: []ROM{{"mshvsfu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs711, cpsROMs707, cpsROMs708, cpsROMs709)
	cps2(&Set{Name: "mshvsfj", Title: "Marvel Super Heroes Vs. Street Fighter (Japan 970707)", Year: "1997", Maker: "Capcom", Parent: "mshvsf", Extra: []ROM{{"mshvsfj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs712, cpsROMs707, cpsROMs708, cpsROMs709)
	cps2(&Set{Name: "mshvsfj1", Title: "Marvel Super Heroes Vs. Street Fighter (Japan 970702)", Year: "1997", Maker: "Capcom", Parent: "mshvsf", Extra: []ROM{{"mshvsfj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs713, cpsROMs707, cpsROMs708, cpsROMs709)
	cps2(&Set{Name: "mshvsfj2", Title: "Marvel Super Heroes Vs. Street Fighter (Japan 970625)", Year: "1997", Maker: "Capcom", Parent: "mshvsf", Extra: []ROM{{"mshvsfj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs714, cpsROMs707, cpsROMs708, cpsROMs709)
	cps2(&Set{Name: "mshvsfh", Title: "Marvel Super Heroes Vs. Street Fighter (Hispanic 970625)", Year: "1997", Maker: "Capcom", Parent: "mshvsf", Extra: []ROM{{"mshvsfh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs715, cpsROMs707, cpsROMs708, cpsROMs709)
	cps2(&Set{Name: "mshvsfa", Title: "Marvel Super Heroes Vs. Street Fighter (Asia 970625)", Year: "1997", Maker: "Capcom", Parent: "mshvsf", Extra: []ROM{{"mshvsfa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs716, cpsROMs707, cpsROMs708, cpsROMs709)
	cps2(&Set{Name: "mshvsfa1", Title: "Marvel Super Heroes Vs. Street Fighter (Asia 970620)", Year: "1997", Maker: "Capcom", Parent: "mshvsf", Extra: []ROM{{"mshvsfa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs717, cpsROMs707, cpsROMs708, cpsROMs709)
	cps2(&Set{Name: "mshvsfb", Title: "Marvel Super Heroes Vs. Street Fighter (Brazil 970827)", Year: "1997", Maker: "Capcom", Parent: "mshvsf", Extra: []ROM{{"mshvsfb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs718, cpsROMs707, cpsROMs708, cpsROMs709)
	cps2(&Set{Name: "mshvsfb1", Title: "Marvel Super Heroes Vs. Street Fighter (Brazil 970625)", Year: "1997", Maker: "Capcom", Parent: "mshvsf", Extra: []ROM{{"mshvsfb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs719, cpsROMs707, cpsROMs708, cpsROMs709)
	cps2(&Set{Name: "csclub", Title: "Capcom Sports Club (Euro 971017)", Year: "1997", Maker: "Capcom", Extra: []ROM{{"csclub.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs720, cpsROMs721, cpsROMs722, cpsROMs723)
	cps2(&Set{Name: "csclub1", Title: "Capcom Sports Club (Euro 970722)", Year: "1997", Maker: "Capcom", Parent: "csclub", Extra: []ROM{{"csclub.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs724, cpsROMs725, cpsROMs722, cpsROMs726)
	cps2(&Set{Name: "cscluba", Title: "Capcom Sports Club (Asia 970722)", Year: "1997", Maker: "Capcom", Parent: "csclub", Extra: []ROM{{"cscluba.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs727, cpsROMs725, cpsROMs722, cpsROMs726)
	cps2(&Set{Name: "csclubj", Title: "Capcom Sports Club (Japan 970722)", Year: "1997", Maker: "Capcom", Parent: "csclub", Extra: []ROM{{"csclubj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs728, cpsROMs725, cpsROMs722, cpsROMs726)
	cps2(&Set{Name: "csclubjy", Title: "Capcom Sports Club (Japan 970722, yellow case)", Year: "1997", Maker: "Capcom", Parent: "csclub", Extra: []ROM{{"csclubj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs728, cpsROMs721, cpsROMs722, cpsROMs723)
	cps2(&Set{Name: "csclubh", Title: "Capcom Sports Club (Hispanic 970722)", Year: "1997", Maker: "Capcom", Parent: "csclub", Extra: []ROM{{"csclubh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs729, cpsROMs725, cpsROMs722, cpsROMs726)
	cps2(&Set{Name: "sgemf", Title: "Super Gem Fighter Mini Mix (USA 970904)", Year: "1997", Maker: "Capcom", Extra: []ROM{{"sgemf.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs730, cpsROMs731, cpsROMs732, cpsROMs733)
	cps2(&Set{Name: "pfghtj", Title: "Pocket Fighter (Japan 970904)", Year: "1997", Maker: "Capcom", Parent: "sgemf", Extra: []ROM{{"pfghtj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs734, cpsROMs731, cpsROMs732, cpsROMs733)
	cps2(&Set{Name: "sgemfa", Title: "Super Gem Fighter: Mini Mix (Asia 970904)", Year: "1997", Maker: "Capcom", Parent: "sgemf", Extra: []ROM{{"sgemfa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs735, cpsROMs731, cpsROMs732, cpsROMs733)
	cps2(&Set{Name: "sgemfh", Title: "Super Gem Fighter: Mini Mix (Hispanic 970904)", Year: "1997", Maker: "Capcom", Parent: "sgemf", Extra: []ROM{{"sgemfh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs736, cpsROMs731, cpsROMs732, cpsROMs733)
	cps2(&Set{Name: "vhunt2", Title: "Vampire Hunter 2: Darkstalkers Revenge (Japan 970929)", Year: "1997", Maker: "Capcom", Extra: []ROM{{"vhunt2.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs737, cpsROMs738, cpsROMs739, cpsROMs740)
	cps2(&Set{Name: "vhunt2r1", Title: "Vampire Hunter 2: Darkstalkers Revenge (Japan 970913)", Year: "1997", Maker: "Capcom", Parent: "vhunt2", Extra: []ROM{{"vhunt2.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs741, cpsROMs738, cpsROMs739, cpsROMs740)
	cps2(&Set{Name: "vsav2", Title: "Vampire Savior 2: The Lord of Vampire (Japan 970913)", Year: "1997", Maker: "Capcom", Extra: []ROM{{"vsav2.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs742, cpsROMs743, cpsROMs744, cpsROMs745)
	cps2(&Set{Name: "mvsc", Title: "Marvel Vs. Capcom: Clash of Super Heroes (Euro 980123)", Year: "1998", Maker: "Capcom", Extra: []ROM{{"mvsc.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs746, cpsROMs747, cpsROMs748, cpsROMs749)
	cps2(&Set{Name: "mvscr1", Title: "Marvel Vs. Capcom: Clash of Super Heroes (Euro 980112)", Year: "1998", Maker: "Capcom", Parent: "mvsc", Extra: []ROM{{"mvsc.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs750, cpsROMs747, cpsROMs748, cpsROMs749)
	cps2(&Set{Name: "mvscu", Title: "Marvel Vs. Capcom: Clash of Super Heroes (USA 980123)", Year: "1998", Maker: "Capcom", Parent: "mvsc", Extra: []ROM{{"mvscu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs751, cpsROMs747, cpsROMs748, cpsROMs749)
	cps2(&Set{Name: "mvscur1", Title: "Marvel Vs. Capcom: Clash of Super Heroes (USA 971222)", Year: "1998", Maker: "Capcom", Parent: "mvsc", Extra: []ROM{{"mvscu.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs752, cpsROMs747, cpsROMs748, cpsROMs749)
	cps2(&Set{Name: "mvscj", Title: "Marvel Vs. Capcom: Clash of Super Heroes (Japan 980123)", Year: "1998", Maker: "Capcom", Parent: "mvsc", Extra: []ROM{{"mvscj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs753, cpsROMs747, cpsROMs748, cpsROMs749)
	cps2(&Set{Name: "mvscjr1", Title: "Marvel Vs. Capcom: Clash of Super Heroes (Japan 980112)", Year: "1998", Maker: "Capcom", Parent: "mvsc", Extra: []ROM{{"mvscj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs754, cpsROMs747, cpsROMs748, cpsROMs749)
	cps2(&Set{Name: "mvscjsing", Title: "Marvel Vs. Capcom: Clash of Super Heroes (Japan 980123) (Single PCB)", Year: "1998", Maker: "Capcom", Parent: "mvsc", Extra: []ROM{{"mvscj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix, flags: cpsSingle},
		cpsROMs755, cpsROMs756, cpsROMs748, cpsROMs757)
	cps2(&Set{Name: "mvsca", Title: "Marvel Vs. Capcom: Clash of Super Heroes (Asia 980123)", Year: "1998", Maker: "Capcom", Parent: "mvsc", Extra: []ROM{{"mvsca.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs758, cpsROMs747, cpsROMs748, cpsROMs749)
	cps2(&Set{Name: "mvscar1", Title: "Marvel Vs. Capcom: Clash of Super Heroes (Asia 980112)", Year: "1998", Maker: "Capcom", Parent: "mvsc", Extra: []ROM{{"mvsca.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs759, cpsROMs747, cpsROMs748, cpsROMs749)
	cps2(&Set{Name: "mvsch", Title: "Marvel Vs. Capcom: Clash of Super Heroes (Hispanic 980123)", Year: "1998", Maker: "Capcom", Parent: "mvsc", Extra: []ROM{{"mvsch.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs760, cpsROMs747, cpsROMs748, cpsROMs749)
	cps2(&Set{Name: "mvscb", Title: "Marvel Vs. Capcom: Clash of Super Heroes (Brazil 980123)", Year: "1998", Maker: "Capcom", Parent: "mvsc", Extra: []ROM{{"mvscb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs761, cpsROMs747, cpsROMs748, cpsROMs749)
	cps2(&Set{Name: "sfa3", Title: "Street Fighter Alpha 3 (Euro 980904)", Year: "1998", Maker: "Capcom", Extra: []ROM{{"sfa3.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs762, cpsROMs763, cpsROMs764, cpsROMs765)
	cps2(&Set{Name: "sfa3u", Title: "Street Fighter Alpha 3 (USA 980904)", Year: "1998", Maker: "Capcom", Parent: "sfa3", Extra: []ROM{{"sfa3u.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs766, cpsROMs763, cpsROMs764, cpsROMs765)
	cps2(&Set{Name: "sfa3ur1", Title: "Street Fighter Alpha 3 (USA 980629)", Year: "1998", Maker: "Capcom", Parent: "sfa3", Extra: []ROM{{"sfa3u.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs767, cpsROMs763, cpsROMs764, cpsROMs765)
	cps2(&Set{Name: "sfa3us", Title: "Street Fighter Alpha 3 (USA 980616, SAMPLE Version)", Year: "1998", Maker: "Capcom", Parent: "sfa3", Extra: []ROM{{"sfa3u.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs768, cpsROMs763, cpsROMs769, cpsROMs765)
	cps2(&Set{Name: "sfa3h", Title: "Street Fighter Alpha 3 (Hispanic 980904)", Year: "1998", Maker: "Capcom", Parent: "sfa3", Extra: []ROM{{"sfa3h.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSixT},
		cpsROMs770, cpsROMs763, cpsROMs764, cpsROMs765)
	cps2(&Set{Name: "sfa3hr1", Title: "Street Fighter Alpha 3 (Hispanic 980629)", Year: "1998", Maker: "Capcom", Parent: "sfa3", Extra: []ROM{{"sfa3h.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSixT},
		cpsROMs771, cpsROMs763, cpsROMs764, cpsROMs765)
	cps2(&Set{Name: "sfa3b", Title: "Street Fighter Alpha 3 (Brazil 980629)", Year: "1998", Maker: "Capcom", Parent: "sfa3", Extra: []ROM{{"sfa3b.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSixT},
		cpsROMs772, cpsROMs763, cpsROMs764, cpsROMs765)
	cps2(&Set{Name: "sfz3j", Title: "Street Fighter Zero 3 (Japan 980904)", Year: "1998", Maker: "Capcom", Parent: "sfa3", Extra: []ROM{{"sfz3j.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs773, cpsROMs763, cpsROMs764, cpsROMs765)
	cps2(&Set{Name: "sfz3jr1", Title: "Street Fighter Zero 3 (Japan 980727)", Year: "1998", Maker: "Capcom", Parent: "sfa3", Extra: []ROM{{"sfz3j.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs774, cpsROMs763, cpsROMs764, cpsROMs765)
	cps2(&Set{Name: "sfz3jr2", Title: "Street Fighter Zero 3 (Japan 980629)", Year: "1998", Maker: "Capcom", Parent: "sfa3", Extra: []ROM{{"sfz3j.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs775, cpsROMs763, cpsROMs764, cpsROMs765)
	cps2(&Set{Name: "sfz3a", Title: "Street Fighter Zero 3 (Asia 980904)", Year: "1998", Maker: "Capcom", Parent: "sfa3", Extra: []ROM{{"sfz3a.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs776, cpsROMs763, cpsROMs764, cpsROMs765)
	cps2(&Set{Name: "sfz3ar1", Title: "Street Fighter Zero 3 (Asia 980701)", Year: "1998", Maker: "Capcom", Parent: "sfa3", Extra: []ROM{{"sfz3a.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs777, cpsROMs763, cpsROMs764, cpsROMs765)
	cps2(&Set{Name: "jyangoku", Title: "Jyangokushi: Haoh no Saihai (Japan 990527)", Year: "1999", Maker: "Capcom", Extra: []ROM{{"jyangoku.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs778, cpsROMs779, cpsROMs780, cpsROMs781)
	cps2(&Set{Name: "hsf2", Title: "Hyper Street Fighter II: The Anniversary Edition (USA 040202)", Year: "2004", Maker: "Capcom", Extra: []ROM{{"hsf2.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs782, cpsROMs783, cpsROMs784, cpsROMs785)
	cps2(&Set{Name: "hsf2a", Title: "Hyper Street Fighter II: The Anniversary Edition (Asia 040202)", Year: "2004", Maker: "Capcom", Parent: "hsf2", Extra: []ROM{{"hsf2a.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs786, cpsROMs783, cpsROMs784, cpsROMs785)
	cps2(&Set{Name: "hsf2j", Title: "Hyper Street Fighter II: The Anniversary Edition (Japan 040202)", Year: "2004", Maker: "Capcom", Parent: "hsf2", Extra: []ROM{{"hsf2j.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs787, cpsROMs783, cpsROMs784, cpsROMs785)
	cps2(&Set{Name: "hsf2j1", Title: "Hyper Street Fighter II: The Anniversary Edition (Japan 031222)", Year: "2004", Maker: "Capcom", Parent: "hsf2", Extra: []ROM{{"hsf2j.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadSix},
		cpsROMs788, cpsROMs783, cpsROMs784, cpsROMs785)
	cps2(&Set{Name: "gigawing", Title: "Giga Wing (USA 990222)", Year: "1999", Maker: "Takumi (Capcom license)", Extra: []ROM{{"gigawing.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs789, cpsROMs790, cpsROMs791, cpsROMs792)
	cps2(&Set{Name: "gigawingj", Title: "Giga Wing (Japan 990223)", Year: "1999", Maker: "Takumi (Capcom license)", Parent: "gigawing", Extra: []ROM{{"gigawingj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs793, cpsROMs790, cpsROMs791, cpsROMs792)
	cps2(&Set{Name: "gigawinga", Title: "Giga Wing (Asia 990222)", Year: "1999", Maker: "Takumi (Capcom license)", Parent: "gigawing", Extra: []ROM{{"gigawinga.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs794, cpsROMs790, cpsROMs791, cpsROMs792)
	cps2(&Set{Name: "gigawingh", Title: "Giga Wing (Hispanic 990222)", Year: "1999", Maker: "Takumi (Capcom license)", Parent: "gigawing", Extra: []ROM{{"gigawingh.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs795, cpsROMs790, cpsROMs791, cpsROMs792)
	cps2(&Set{Name: "gigawingb", Title: "Giga Wing (Brazil 990222)", Year: "1999", Maker: "Takumi (Capcom license)", Parent: "gigawing", Extra: []ROM{{"gigawingb.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs796, cpsROMs790, cpsROMs791, cpsROMs792)
	cps2(&Set{Name: "mmatrix", Title: "Mars Matrix: Hyper Solid Shooting (USA 000412)", Year: "2000", Maker: "Takumi (Capcom license)", Extra: []ROM{{"mmatrix.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs797, cpsROMs798, cpsROMs799, cpsROMs800)
	cps2(&Set{Name: "mmatrixa", Title: "Mars Matrix: Hyper Solid Shooting (Asia 000412)", Year: "2000", Maker: "Takumi (Capcom license)", Parent: "mmatrix", Extra: []ROM{{"mmatrixa.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs801, cpsROMs798, cpsROMs799, cpsROMs800)
	cps2(&Set{Name: "mmatrixj", Title: "Mars Matrix: Hyper Solid Shooting (Japan 000412)", Year: "2000", Maker: "Takumi (Capcom license)", Parent: "mmatrix", Extra: []ROM{{"mmatrixj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs802, cpsROMs798, cpsROMs799, cpsROMs800)
	cps2(&Set{Name: "mpang", Title: "Mighty! Pang (Euro 001010)", Year: "2000", Maker: "Mitchell (Capcom license)", Extra: []ROM{{"mpang.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs803, cpsROMs804, cpsROMs805, cpsROMs806)
	cps2(&Set{Name: "mpangr1", Title: "Mighty! Pang (Euro 000925)", Year: "2000", Maker: "Mitchell (Capcom license)", Parent: "mpang", Extra: []ROM{{"mpang.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs807, cpsROMs804, cpsROMs805, cpsROMs806)
	cps2(&Set{Name: "mpangu", Title: "Mighty! Pang (USA 001010)", Year: "2000", Maker: "Mitchell (Capcom license)", Parent: "mpang", Extra: []ROM{{"mpang.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs808, cpsROMs809, cpsROMs805, cpsROMs810)
	cps2(&Set{Name: "mpangj", Title: "Mighty! Pang (Japan 001011)", Year: "2000", Maker: "Mitchell (Capcom license)", Parent: "mpang", Extra: []ROM{{"mpang.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs811, cpsROMs804, cpsROMs805, cpsROMs806)
	cps2(&Set{Name: "mpanga", Title: "Mighty! Pang (Asia 001010)", Year: "2000", Maker: "Mitchell (Capcom license)", Parent: "mpang", Extra: []ROM{{"mpang.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs812, cpsROMs804, cpsROMs805, cpsROMs806)
	cps2(&Set{Name: "pzloop2", Title: "Puzz Loop 2 (Euro 010302)", Year: "2001", Maker: "Mitchell (Capcom license)", Extra: []ROM{{"pzloop2.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadPaddle},
		cpsROMs813, cpsROMs814, cpsROMs815, cpsROMs816)
	cps2(&Set{Name: "pzloop2j", Title: "Puzz Loop 2 (Japan 010226)", Year: "2001", Maker: "Mitchell (Capcom license)", Parent: "pzloop2", Extra: []ROM{{"pzloop2.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadPaddle},
		cpsROMs817, cpsROMs814, cpsROMs815, cpsROMs816)
	cps2(&Set{Name: "pzloop2jr1", Title: "Puzz Loop 2 (Japan 010205)", Year: "2001", Maker: "Mitchell (Capcom license)", Parent: "pzloop2", Extra: []ROM{{"pzloop2.key", 20, "key", 0, 0, 0, false}}}, cpsKind{pad: cpsPadPaddle},
		cpsROMs818, cpsROMs814, cpsROMs815, cpsROMs816)
	cps2(&Set{Name: "choko", Title: "Janpai Puzzle Choukou (Japan 010820)", Year: "2001", Maker: "Mitchell (Capcom license)", Extra: []ROM{{"choko.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs819, cpsROMs820, cpsROMs821, cpsROMs822)
	cps2(&Set{Name: "dimahoo", Title: "Dimahoo (Euro 000121)", Year: "2000", Maker: "Eighting / Raizing (Capcom license)", Rotate: 90, Extra: []ROM{{"dimahoo.key", 20, "key", 0, 0, 0, false}}}, cpsKind{rotate: true},
		cpsROMs823, cpsROMs824, cpsROMs825, cpsROMs826)
	cps2(&Set{Name: "dimahoou", Title: "Dimahoo (USA 000121)", Year: "2000", Maker: "Eighting / Raizing (Capcom license)", Parent: "dimahoo", Rotate: 90, Extra: []ROM{{"dimahoou.key", 20, "key", 0, 0, 0, false}}}, cpsKind{rotate: true},
		cpsROMs827, cpsROMs824, cpsROMs825, cpsROMs826)
	cps2(&Set{Name: "gmahou", Title: "Great Mahou Daisakusen (Japan 000121)", Year: "2000", Maker: "Eighting / Raizing (Capcom license)", Parent: "dimahoo", Rotate: 90, Extra: []ROM{{"gmahou.key", 20, "key", 0, 0, 0, false}}}, cpsKind{rotate: true},
		cpsROMs828, cpsROMs824, cpsROMs825, cpsROMs826)
	cps2(&Set{Name: "1944", Title: "1944: The Loop Master (Euro 000620)", Year: "2000", Maker: "Eighting / Raizing (Capcom license)", Extra: []ROM{{"1944.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs829, cpsROMs830, cpsROMs831, cpsROMs832)
	cps2(&Set{Name: "1944j", Title: "1944: The Loop Master (Japan 000620)", Year: "2000", Maker: "Eighting / Raizing (Capcom license)", Parent: "1944", Extra: []ROM{{"1944j.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs833, cpsROMs830, cpsROMs831, cpsROMs832)
	cps2(&Set{Name: "1944u", Title: "1944: The Loop Master (USA 000620)", Year: "2000", Maker: "Eighting / Raizing (Capcom license)", Parent: "1944", Extra: []ROM{{"1944u.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs834, cpsROMs830, cpsROMs831, cpsROMs832)
	cps2(&Set{Name: "progear", Title: "Progear (USA 010117)", Year: "2001", Maker: "Cave (Capcom license)", Extra: []ROM{{"progear.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs835, cpsROMs836, cpsROMs837, cpsROMs838)
	cps2(&Set{Name: "progearj", Title: "Progear no Arashi (Japan 010117)", Year: "2001", Maker: "Cave (Capcom license)", Parent: "progear", Extra: []ROM{{"progearj.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs839, cpsROMs836, cpsROMs837, cpsROMs838)
	cps2(&Set{Name: "progeara", Title: "Progear (Asia 010117)", Year: "2001", Maker: "Cave (Capcom license)", Parent: "progear", Extra: []ROM{{"progeara.key", 20, "key", 0, 0, 0, false}}}, cpsKind{},
		cpsROMs840, cpsROMs836, cpsROMs837, cpsROMs838)
	cps2(&Set{Name: "ddtodd", Title: "Dungeons & Dragons: Tower of Doom (Euro 940412 Phoenix Edition) (bootleg)", Year: "1993", Maker: "bootleg", Parent: "ddtod"}, cpsKind{flags: cpsDead},
		cpsROMs841, cpsROMs463, cpsROMs464, cpsROMs465)
	cps2(&Set{Name: "ecofghtrd", Title: "Eco Fighters (World 931203 Phoenix Edition) (bootleg)", Year: "1993", Maker: "bootleg", Parent: "ecofghtr"}, cpsKind{flags: cpsDead},
		cpsROMs842, cpsROMs454, cpsROMs455, cpsROMs456)
	cps2(&Set{Name: "ssf2ud", Title: "Super Street Fighter II: The New Challengers (USA 930911 Phoenix Edition) (bootleg)", Year: "1993", Maker: "bootleg", Parent: "ssf2"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs843, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "ssf2tbd", Title: "Super Street Fighter II: The Tournament Battle (World 931119 Phoenix Edition) (bootleg)", Year: "1993", Maker: "bootleg", Parent: "ssf2"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs844, cpsROMs434, cpsROMs438, cpsROMs436)
	cps2(&Set{Name: "armwar1d", Title: "Armored Warriors (Euro 941011 Phoenix Edition) (bootleg)", Year: "1994", Maker: "bootleg", Parent: "armwar"}, cpsKind{flags: cpsDead},
		cpsROMs845, cpsROMs519, cpsROMs520, cpsROMs521)
	cps2(&Set{Name: "avspd", Title: "Alien vs. Predator (Euro 940520 Phoenix Edition) (bootleg)", Year: "1994", Maker: "bootleg", Parent: "avsp"}, cpsKind{flags: cpsDead},
		cpsROMs846, cpsROMs491, cpsROMs492, cpsROMs493)
	cps2(&Set{Name: "dstlku1d", Title: "Darkstalkers: The Night Warriors (USA 940705 Phoenix Edition) (bootleg)", Year: "1994", Maker: "bootleg", Parent: "dstlk"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs847, cpsROMs499, cpsROMs500, cpsROMs501)
	cps2(&Set{Name: "ringdstd", Title: "Ring of Destruction: Slammasters II (Euro 940902 Phoenix Edition) (bootleg)", Year: "1994", Maker: "bootleg", Parent: "ringdest"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs848, cpsROMs510, cpsROMs511, cpsROMs512)
	cps2(&Set{Name: "ssf2tad", Title: "Super Street Fighter II Turbo (Asia 940223 Phoenix Edition) (bootleg)", Year: "1994", Maker: "bootleg", Parent: "ssf2t"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs849, cpsROMs478, cpsROMs479, cpsROMs480)
	cps2(&Set{Name: "ssf2xjr1d", Title: "Super Street Fighter II X: Grand Master Challenge (Japan 940223 Phoenix Edition) (bootleg)", Year: "1994", Maker: "bootleg", Parent: "ssf2t"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs850, cpsROMs478, cpsROMs479, cpsROMs480)
	cps2(&Set{Name: "xmcotar1d", Title: "X-Men: Children of the Atom (Euro 950105 Phoenix Edition) (bootleg)", Year: "1994", Maker: "bootleg", Parent: "xmcota"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs851, cpsROMs531, cpsROMs532, cpsROMs533)
	cps2(&Set{Name: "mshud", Title: "Marvel Super Heroes (US 951024 Phoenix Edition) (bootleg)", Year: "1995", Maker: "bootleg", Parent: "msh"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs852, cpsROMs591, cpsROMs592, cpsROMs593)
	cps2(&Set{Name: "cybotsud", Title: "Cyberbots: Fullmetal Madness (USA 950424 Phoenix Edition) (bootleg)", Year: "1995", Maker: "bootleg", Parent: "cybots"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs853, cpsROMs561, cpsROMs562, cpsROMs563)
	cps2(&Set{Name: "cybotsjd", Title: "Cyberbots: Fullmetal Madness (Japan 950424) (decrypted bootleg)", Year: "1995", Maker: "bootleg", Parent: "cybots"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs854, cpsROMs561, cpsROMs562, cpsROMs563)
	cps2(&Set{Name: "nwarrud", Title: "Night Warriors: Darkstalkers' Revenge (USA 950406 Phoenix Edition) (bootleg)", Year: "1995", Maker: "bootleg", Parent: "nwarr"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs855, cpsROMs549, cpsROMs550, cpsROMs551)
	cps2(&Set{Name: "sfad", Title: "Street Fighter Alpha: Warriors' Dreams (Euro 950727 Phoenix Edition) (bootleg)", Year: "1995", Maker: "bootleg", Parent: "sfa"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs856, cpsROMs567, cpsROMs568, cpsROMs569)
	cps2(&Set{Name: "19xxd", Title: "19XX: The War Against Destiny (USA 951207 Phoenix Edition) (bootleg)", Year: "1996", Maker: "bootleg", Parent: "19xx", Rotate: 90}, cpsKind{flags: cpsDead, rotate: true},
		cpsROMs857, cpsROMs602, cpsROMs603, cpsROMs604)
	cps2(&Set{Name: "ddsomud", Title: "Dungeons & Dragons: Shadow over Mystara (USA 960619 Phoenix Edition) (bootleg)", Year: "1996", Maker: "bootleg", Parent: "ddsom"}, cpsKind{flags: cpsDead},
		cpsROMs858, cpsROMs617, cpsROMs618, cpsROMs619)
	cps2(&Set{Name: "megamn2d", Title: "Mega Man 2: The Power Fighters (USA 960708 Phoenix Edition) (bootleg)", Year: "1996", Maker: "bootleg", Parent: "megaman2"}, cpsKind{flags: cpsDead},
		cpsROMs859, cpsROMs662, cpsROMs663, cpsROMs664)
	cps2(&Set{Name: "sfz2ad", Title: "Street Fighter Zero 2 (Asia 960227 Phoenix Edition) (bootleg)", Year: "1996", Maker: "bootleg", Parent: "sfa2"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs860, cpsROMs632, cpsROMs633, cpsROMs634)
	cps2(&Set{Name: "sfz2jd", Title: "Street Fighter Zero 2 (Japan 960227 Phoenix Edition) (bootleg)", Year: "1996", Maker: "bootleg", Parent: "sfa2"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs861, cpsROMs632, cpsROMs633, cpsROMs634)
	cps2(&Set{Name: "spf2td", Title: "Super Puzzle Fighter II Turbo (USA 960620 Phoenix Edition) (bootleg)", Year: "1996", Maker: "bootleg", Parent: "spf2t"}, cpsKind{flags: cpsDead},
		cpsROMs862, cpsROMs654, cpsROMs655, cpsROMs656)
	cps2(&Set{Name: "spf2xjd", Title: "Super Puzzle Fighter II X (Japan 960531 Phoenix Edition) (bootleg)", Year: "1996", Maker: "bootleg", Parent: "spf2t"}, cpsKind{flags: cpsDead},
		cpsROMs863, cpsROMs654, cpsROMs655, cpsROMs656)
	cps2(&Set{Name: "sfz2ald", Title: "Street Fighter Zero 2 Alpha (Asia 960826 Phoenix Edition) (bootleg)", Year: "1996", Maker: "bootleg", Parent: "sfz2al"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs864, cpsROMs649, cpsROMs865, cpsROMs866)
	cps2(&Set{Name: "xmvsfu1d", Title: "X-Men Vs. Street Fighter (USA 961004 Phoenix Edition) (bootleg)", Year: "1996", Maker: "bootleg", Parent: "xmvsf"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs867, cpsROMs673, cpsROMs674, cpsROMs675)
	cps2(&Set{Name: "batcird", Title: "Battle Circuit (Euro 970319 Phoenix Edition) (bootleg)", Year: "1997", Maker: "bootleg", Parent: "batcir"}, cpsKind{flags: cpsDead},
		cpsROMs868, cpsROMs692, cpsROMs693, cpsROMs694)
	cps2(&Set{Name: "csclub1d", Title: "Capcom Sports Club (Euro 970722 Phoenix Edition) (bootleg)", Year: "1997", Maker: "bootleg", Parent: "csclub"}, cpsKind{flags: cpsDead},
		cpsROMs869, cpsROMs721, cpsROMs722, cpsROMs723)
	cps2(&Set{Name: "mshvsfu1d", Title: "Marvel Super Heroes Vs. Street Fighter (USA 970625 Phoenix Edition) (bootleg)", Year: "1997", Maker: "bootleg", Parent: "mshvsf"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs870, cpsROMs707, cpsROMs708, cpsROMs709)
	cps2(&Set{Name: "sgemfd", Title: "Super Gem Fighter Mini Mix (USA 970904 Phoenix Edition) (bootleg)", Year: "1997", Maker: "bootleg", Parent: "sgemf"}, cpsKind{flags: cpsDead},
		cpsROMs871, cpsROMs731, cpsROMs732, cpsROMs733)
	cps2(&Set{Name: "vsavd", Title: "Vampire Savior: The Lord of Vampire (Euro 970519 Phoenix Edition) (bootleg)", Year: "1997", Maker: "bootleg", Parent: "vsav"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs872, cpsROMs698, cpsROMs699, cpsROMs700)
	cps2(&Set{Name: "vhunt2d", Title: "Vampire Hunter 2: Darkstalkers Revenge (Japan 970913 Phoenix Edition) (bootleg)", Year: "1997", Maker: "bootleg", Parent: "vhunt2"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs873, cpsROMs738, cpsROMs739, cpsROMs740)
	cps2(&Set{Name: "vsav2d", Title: "Vampire Savior 2: The Lord of Vampire (Japan 970913 Phoenix Edition) (bootleg)", Year: "1997", Maker: "bootleg", Parent: "vsav2"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs874, cpsROMs743, cpsROMs744, cpsROMs745)
	cps2(&Set{Name: "mvscud", Title: "Marvel Vs. Capcom: Clash of Super Heroes (USA 980123 Phoenix Edition) (bootleg)", Year: "1998", Maker: "bootleg", Parent: "mvsc"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs875, cpsROMs747, cpsROMs748, cpsROMs749)
	cps2(&Set{Name: "sfa3ud", Title: "Street Fighter Alpha 3 (USA 980904 Phoenix Edition) (bootleg)", Year: "1998", Maker: "bootleg", Parent: "sfa3"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs876, cpsROMs763, cpsROMs764, cpsROMs765)
	cps2(&Set{Name: "sfz3jr2d", Title: "Street Fighter Zero 3 (Japan 980629 Phoenix Edition) (bootleg)", Year: "1998", Maker: "bootleg", Parent: "sfa3"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs877, cpsROMs763, cpsROMs764, cpsROMs765)
	cps2(&Set{Name: "gigawingd", Title: "Giga Wing (USA 990222 Phoenix Edition) (bootleg)", Year: "1999", Maker: "bootleg", Parent: "gigawing"}, cpsKind{flags: cpsDead},
		cpsROMs878, cpsROMs790, cpsROMs791, cpsROMs792)
	cps2(&Set{Name: "gigawingjd", Title: "Giga Wing (Japan 990223 Phoenix Edition) (bootleg)", Year: "1999", Maker: "bootleg", Parent: "gigawing"}, cpsKind{flags: cpsDead},
		cpsROMs879, cpsROMs790, cpsROMs791, cpsROMs792)
	cps2(&Set{Name: "1944d", Title: "1944: The Loop Master (USA 000620 Phoenix Edition) (bootleg)", Year: "2000", Maker: "bootleg", Parent: "1944"}, cpsKind{flags: cpsDead},
		cpsROMs880, cpsROMs830, cpsROMs831, cpsROMs832)
	cps2(&Set{Name: "dimahoud", Title: "Dimahoo (USA 000121 Phoenix Edition) (bootleg)", Year: "2000", Maker: "bootleg", Parent: "dimahoo", Rotate: 90}, cpsKind{flags: cpsDead, rotate: true},
		cpsROMs881, cpsROMs824, cpsROMs825, cpsROMs826)
	cps2(&Set{Name: "mmatrixd", Title: "Mars Matrix: Hyper Solid Shooting (USA 000412 Phoenix Edition) (bootleg)", Year: "2000", Maker: "bootleg", Parent: "mmatrix"}, cpsKind{flags: cpsDead},
		cpsROMs882, cpsROMs798, cpsROMs799, cpsROMs800)
	cps2(&Set{Name: "progearud", Title: "Progear (USA 010117 Phoenix Edition) (bootleg)", Year: "2001", Maker: "bootleg", Parent: "progear"}, cpsKind{flags: cpsDead},
		cpsROMs883, cpsROMs836, cpsROMs837, cpsROMs838)
	cps2(&Set{Name: "progearjd", Title: "Progear no Arashi (Japan 010117 Phoenix Edition) (bootleg)", Year: "2001", Maker: "bootleg", Parent: "progear"}, cpsKind{flags: cpsDead},
		cpsROMs884, cpsROMs836, cpsROMs837, cpsROMs838)
	cps2(&Set{Name: "progearjbl", Title: "Progear no Arashi (Japan 010117) (decrypted bootleg)", Year: "2001", Maker: "bootleg", Parent: "progear"}, cpsKind{flags: cpsDead},
		cpsROMs885, cpsROMs886, cpsROMs837, cpsROMs887)
	cps2(&Set{Name: "pzloop2jd", Title: "Puzz Loop 2 (Japan 010226 Phoenix Edition) (bootleg)", Year: "2001", Maker: "bootleg", Parent: "pzloop2"}, cpsKind{pad: cpsPadPaddle, flags: cpsDead},
		cpsROMs888, cpsROMs814, cpsROMs815, cpsROMs816)
	cps2(&Set{Name: "hsf2d", Title: "Hyper Street Fighter II: The Anniversary Edition (Asia 040202 Phoenix Edition) (bootleg)", Year: "2004", Maker: "bootleg", Parent: "hsf2"}, cpsKind{pad: cpsPadSix, flags: cpsDead},
		cpsROMs889, cpsROMs783, cpsROMs784, cpsROMs785)
}

var cpsROMs0 = []ROM{
	{"lw40.12f|lw_11.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"lw41.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"lw42.13f|lw_10.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"lw43.13h|lw_14.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"lw-07.10g|lw-07.13e", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs1 = []ROM{
	{"lw_2.2b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"lw_1.2a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"lw-08.9b|lw-08.9f", 0x80000, "gfx", 0x2, 8, 2, false},
	{"lw_18.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"lw_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"lw_30.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"lw_29.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"lw_4.3b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"lw_3.3a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"lw_20.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"lw_19.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"lw_32.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"lw_31.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
	{"lw-02.6b|lw-02.12d", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"lw_14.10b", 0x20000, "gfx", 0x200002, 8, 1, false},
	{"lw_13.10a", 0x20000, "gfx", 0x200003, 8, 1, false},
	{"lw-06.9d|lw-06.12e", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"lw_26.10e", 0x20000, "gfx", 0x200006, 8, 1, false},
	{"lw_25.10c", 0x20000, "gfx", 0x200007, 8, 1, false},
	{"lw_16.11b", 0x20000, "gfx", 0x300002, 8, 1, false},
	{"lw_15.11a", 0x20000, "gfx", 0x300003, 8, 1, false},
	{"lw_28.11e", 0x20000, "gfx", 0x300006, 8, 1, false},
	{"lw_27.11c", 0x20000, "gfx", 0x300007, 8, 1, false},
}

var cpsROMs2 = []ROM{
	{"lw_37.13c|lw_00.13c|lwu_00.14a|lw_00b.14a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs3 = []ROM{
	{"lw-03u.12e|lw-03u.14c", 0x20000, "oki", 0x0, 0, 0, false},
	{"lw-04u.13e|lw-04u.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs4 = []ROM{
	{"lw11.12f|lw_11.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"lw15.12h|lw_15.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"lw10.13f|lw_10.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"lw14.13h|lw_14.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"lw-07.10g|lw-07.13e", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs5 = []ROM{
	{"lw_2.2b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"lw_1.2a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"lw-08.9b|lw-08.9f", 0x80000, "gfx", 0x2, 8, 2, false},
	{"lw-05.6d|lw-05.9e", 0x80000, "gfx", 0x4, 8, 2, false},
	{"lw_30.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"lw_29.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"lw_4.3b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"lw_3.3a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"lw_32.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"lw_31.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
	{"lw-02.6b|lw-02.12d", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"lw_14.10b", 0x20000, "gfx", 0x200002, 8, 1, false},
	{"lw_13.10a", 0x20000, "gfx", 0x200003, 8, 1, false},
	{"lw-06.9d|lw-06.12e", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"lw_26.10e", 0x20000, "gfx", 0x200006, 8, 1, false},
	{"lw_25.10c", 0x20000, "gfx", 0x200007, 8, 1, false},
	{"lw_16.11b", 0x20000, "gfx", 0x300002, 8, 1, false},
	{"lw_15.11a", 0x20000, "gfx", 0x300003, 8, 1, false},
	{"lw_28.11e", 0x20000, "gfx", 0x300006, 8, 1, false},
	{"lw_27.11c", 0x20000, "gfx", 0x300007, 8, 1, false},
}

var cpsROMs6 = []ROM{
	{"lw_00.13c|lwu_00.14a|lw_00b.14a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs7 = []ROM{
	{"lw11c.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"lw15c.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"lw10c.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"lw14c.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"lw-07.10g|lw-07.13e", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs8 = []ROM{
	{"lw_2.2b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"lw_1.2a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"lw-08.9b|lw-08.9f", 0x80000, "gfx", 0x2, 8, 2, false},
	{"lw-05.6d|lw-05.9e", 0x80000, "gfx", 0x4, 8, 2, false},
	{"lw_30.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"lw_29.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"lw_4.3b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"lw_3.3a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"lw_32.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"lw_31.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
	{"lw-02.6b|lw-02.12d", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"lw_14.10b", 0x20000, "gfx", 0x200002, 8, 1, false},
	{"lw_13.10a", 0x20000, "gfx", 0x200003, 8, 1, false},
	{"lw-06.9d|lw-06.12e", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"lw-13.10d|lw-13.12g", 0x80000, "gfx", 0x200006, 8, 2, false},
	{"lw_16.11b", 0x20000, "gfx", 0x300002, 8, 1, false},
	{"lw_15.11a", 0x20000, "gfx", 0x300003, 8, 1, false},
}

var cpsROMs9 = []ROM{
	{"lw11e.14f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"lw15e.14g", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"lw10e.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"lw14e.13g", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"lw-07.13e|lw-07.10g", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs10 = []ROM{
	{"lw-01.9d", 0x80000, "gfx", 0x0, 8, 2, false},
	{"lw-08.9f|lw-08.9b", 0x80000, "gfx", 0x2, 8, 2, false},
	{"lw-05.9e|lw-05.6d", 0x80000, "gfx", 0x4, 8, 2, false},
	{"lw-12.9g", 0x80000, "gfx", 0x6, 8, 2, false},
	{"lw-02.12d|lw-02.6b", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"lw-09.12f", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"lw-06.12e|lw-06.9d", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"lw-13.12g|lw-13.10d", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs11 = []ROM{
	{"lw_00.14a|lw_00.13c|lwu_00.14a|lw_00b.14a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs12 = []ROM{
	{"lw-03u.14c|lw-03u.12e", 0x20000, "oki", 0x0, 0, 0, false},
	{"lw-04u.13c|lw-04u.13e", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs13 = []ROM{
	{"lw11c.14f|lw11c.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"lw15c.14g|lw15c.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"lw10c.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"lw14c.13g|lw14c.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"lw-07.13e|lw-07.10g", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs14 = []ROM{
	{"lwu_11a.14f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"lwu_15a.14g", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"lwu_10a.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"lwu_14a.13g", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"lw-07.13e|lw-07.10g", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs15 = []ROM{
	{"lwu_00.14a|lw_00.13c|lw_00b.14a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs16 = []ROM{
	{"lwu_11aa.14f|lw_11.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"lwu_15aa.14g", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"lwu_10aa.13f|lw_10.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"lwu_14aa.13g|lw_14.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"lw-07.13e|lw-07.10g", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs17 = []ROM{
	{"11.14f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"15.14g", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"10.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"14.13g", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"lw-07.13e|lw-07.10g", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs18 = []ROM{
	{"00.14a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs19 = []ROM{
	{"lw_11c.14f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"lw_15c.14g", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"lw_10c.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"lw_14c.13g", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"lw-07.13e|lw-07.10g", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs20 = []ROM{
	{"lw_00b.14a|lw_00.13c|lwu_00.14a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs21 = []ROM{
	{"lw-03.14c", 0x20000, "oki", 0x0, 0, 0, false},
	{"lw-04.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs22 = []ROM{
	{"lw_11.14f|lw-11.14f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"lw_15.14g|lw-15.14g", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"lw_10.13f|lw-10.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"lw_14.13g|lw-14.13g", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"lw-07.13e|lw-07.10g", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs23 = []ROM{
	{"dme_29.10h", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"dme_30.10j", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"dme_27.9h", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"dme_28.9j", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"dm-17.7j", 0x80000, "maincpu", 0x80000, 0, 0, false},
}

var cpsROMs24 = []ROM{
	{"dm-05.3a|dam_01.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"dm-07.3f|dam_02.4a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"dm-06.3c|dam_03.5a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"dm-08.3g|dam_04.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"09.4a|dm_09.4a|dm_06.7b", 0x10000, "gfx", 0x200000, 8, 1, false},
	{"18.7a|dm_18.7a|dm_05.7a", 0x10000, "gfx", 0x200001, 8, 1, false},
	{"13.4e|dm_13.4e|dm_14.11b", 0x10000, "gfx", 0x200002, 8, 1, false},
	{"22.7e|dm_22.7e|dm_13.11a", 0x10000, "gfx", 0x200003, 8, 1, false},
	{"11.4c|dm_11.4c|dm_22.8e", 0x10000, "gfx", 0x200004, 8, 1, false},
	{"20.7c|dm_20.7c|dm_21.8c", 0x10000, "gfx", 0x200005, 8, 1, false},
	{"15.4g|dm_15.4g|dm_26.10e", 0x10000, "gfx", 0x200006, 8, 1, false},
	{"24.7g|dm_24.7g|dm_25.10c", 0x10000, "gfx", 0x200007, 8, 1, false},
	{"10.4b|dm_10.4b|dm_08.8b", 0x10000, "gfx", 0x280000, 8, 1, false},
	{"19.7b|dm_19.7b|dm_07.8a", 0x10000, "gfx", 0x280001, 8, 1, false},
	{"14.4f|dm_14.4f|dm_16.12b", 0x10000, "gfx", 0x280002, 8, 1, false},
	{"23.7f|dm_23.7f|dm_15.12a", 0x10000, "gfx", 0x280003, 8, 1, false},
	{"12.4d|dm_12.4d|dm_24.9e", 0x10000, "gfx", 0x280004, 8, 1, false},
	{"21.7d|dm_21.7d|dm_23.9c", 0x10000, "gfx", 0x280005, 8, 1, false},
	{"16.4h|dm_16.4h|dm_28.11e", 0x10000, "gfx", 0x280006, 8, 1, false},
	{"25.7h|dm_25.7h|dm_27.11c", 0x10000, "gfx", 0x280007, 8, 1, false},
}

var cpsROMs25 = []ROM{
	{"26.10a|dm_26.10a|dm_37.13c", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs26 = []ROM{
	{"dmu_29.10h", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"dmu_30.10j", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"dmu_27.9h", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"dmu_28.9j", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"dm-17.7j", 0x80000, "maincpu", 0x80000, 0, 0, false},
}

var cpsROMs27 = []ROM{
	{"dmj_38.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"dmj_39.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"dmj_40.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"dmj_41.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"dm_33.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"dm_34.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"dm_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"dm_36.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs28 = []ROM{
	{"dm_02.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"dm_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"dm_10.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"dm_09.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"dm_18.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"dm_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"dm_30.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"dm_29.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"dm_04.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"dm_03.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"dm_12.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"dm_11.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"dm_20.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"dm_19.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"dm_32.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"dm_31.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
	{"dm_06.7b|dm_09.4a", 0x10000, "gfx", 0x200000, 8, 1, false},
	{"dm_05.7a|dm_18.7a", 0x10000, "gfx", 0x200001, 8, 1, false},
	{"dm_14.11b|dm_13.4e", 0x10000, "gfx", 0x200002, 8, 1, false},
	{"dm_13.11a|dm_22.7e", 0x10000, "gfx", 0x200003, 8, 1, false},
	{"dm_22.8e|dm_11.4c", 0x10000, "gfx", 0x200004, 8, 1, false},
	{"dm_21.8c|dm_20.7c", 0x10000, "gfx", 0x200005, 8, 1, false},
	{"dm_26.10e|dm_15.4g", 0x10000, "gfx", 0x200006, 8, 1, false},
	{"dm_25.10c|dm_24.7g", 0x10000, "gfx", 0x200007, 8, 1, false},
	{"dm_08.8b|dm_10.4b", 0x10000, "gfx", 0x280000, 8, 1, false},
	{"dm_07.8a|dm_19.7b", 0x10000, "gfx", 0x280001, 8, 1, false},
	{"dm_16.12b|dm_14.4f", 0x10000, "gfx", 0x280002, 8, 1, false},
	{"dm_15.12a|dm_23.7f", 0x10000, "gfx", 0x280003, 8, 1, false},
	{"dm_24.9e|dm_12.4d", 0x10000, "gfx", 0x280004, 8, 1, false},
	{"dm_23.9c|dm_21.7d", 0x10000, "gfx", 0x280005, 8, 1, false},
	{"dm_28.11e|dm_16.4h", 0x10000, "gfx", 0x280006, 8, 1, false},
	{"dm_27.11c|dm_25.7h", 0x10000, "gfx", 0x280007, 8, 1, false},
}

var cpsROMs29 = []ROM{
	{"37.13c|dm_37.13c|dm_26.10a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs30 = []ROM{
	{"damj_23.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"damj_22.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs31 = []ROM{
	{"dam_01.3a|dm-05.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"dam_02.4a|dm-07.3f", 0x80000, "gfx", 0x2, 8, 2, false},
	{"dam_03.5a|dm-06.3c", 0x80000, "gfx", 0x4, 8, 2, false},
	{"dam_04.6a|dm-08.3g", 0x80000, "gfx", 0x6, 8, 2, false},
	{"dam_05.7a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"dam_06.8a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"dam_07.9a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"dam_08.10a", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs32 = []ROM{
	{"dam_09.12a", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs33 = []ROM{
	{"30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"st-14.8h|sthj_22.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs34 = []ROM{
	{"st-2.8a|sth_01.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"st-11.10a|sth_02.4a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"st-5.4a|sth_03.5a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"st-9.6a|sth_04.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"st-1.7a|sth_05.7a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"st-10.9a|sth_06.8a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"st-4.3a|sth_07.9a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"st-8.5a|sth_08.10a", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs35 = []ROM{
	{"09.12b|sth23.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs36 = []ROM{
	{"18.11c|sth30.bin|sth_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"19.12c|sth31.bin|sth_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs37 = []ROM{
	{"30.11f|30.30", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"35.11h|35.35", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"31.12f|31.31", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"36.12h|36.36", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"st-14.8h|sthj_22.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs38 = []ROM{
	{"09.12b|09.9|sth_09.12a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs39 = []ROM{
	{"34.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"33.6f|st-14.8h|sthj_22.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs40 = []ROM{
	{"6.8a|st-2.8a|sth_01.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"8.10a|st-11.10a|sth_02.4a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"5.7a|st-5.4a|sth_03.5a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"7.9a|st-9.6a|sth_04.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"15.8c|st-1.7a|sth_05.7a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"17.10c|st-10.9a|sth_06.8a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"14.7c|st-4.3a|sth_07.9a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"16.9c|st-8.5a|sth_08.10a", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs41 = []ROM{
	{"9.12a|09.9|sth_09.12a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs42 = []ROM{
	{"sth_36.12f|sth36.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sth_42.12h|sth42.bin", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sth_37.13f|sth37.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sth_43.13h|sth43.bin", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sth_34.10f|sth34.bin", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sth_40.10h|sth40.bin", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sth_35.11f|sth35.bin", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sth_41.11h|sth41.bin", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs43 = []ROM{
	{"sth_09.4b|sth09.bin", 0x20000, "gfx", 0x0, 8, 1, false},
	{"sth_01.4a|sth01.bin", 0x20000, "gfx", 0x1, 8, 1, false},
	{"sth_13.9b|sth13.bin", 0x20000, "gfx", 0x2, 8, 1, false},
	{"sth_05.9a|sth05.bin", 0x20000, "gfx", 0x3, 8, 1, false},
	{"sth_24.5e|sth24.bin", 0x20000, "gfx", 0x4, 8, 1, false},
	{"sth_17.5c|sth17.bin", 0x20000, "gfx", 0x5, 8, 1, false},
	{"sth_38.8h|sth38.bin", 0x20000, "gfx", 0x6, 8, 1, false},
	{"sth_32.8f|sth32.bin", 0x20000, "gfx", 0x7, 8, 1, false},
	{"sth_10.5b|sth10.bin", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"sth_02.5a|sth02.bin", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"sth_14.10b|sth14.bin", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"sth_06.10a|sth06.bin", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"sth_25.7e|sth25.bin", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"sth_18.7c|sth18.bin", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"sth_39.9h|sth39.bin", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"sth_33.9f|sth33.bin", 0x20000, "gfx", 0x100007, 8, 1, false},
	{"sth_11.7b|sth11.bin", 0x20000, "gfx", 0x200000, 8, 1, false},
	{"sth_03.7a|sth03.bin", 0x20000, "gfx", 0x200001, 8, 1, false},
	{"sth_15.11b|sth15.bin", 0x20000, "gfx", 0x200002, 8, 1, false},
	{"sth_07.11a|sth07.bin", 0x20000, "gfx", 0x200003, 8, 1, false},
	{"sth_26.8e|sth26.bin", 0x20000, "gfx", 0x200004, 8, 1, false},
	{"sth_19.8c|sth19.bin", 0x20000, "gfx", 0x200005, 8, 1, false},
	{"sth_28.10e|sth28.bin", 0x20000, "gfx", 0x200006, 8, 1, false},
	{"sth_21.10c|sth21.bin", 0x20000, "gfx", 0x200007, 8, 1, false},
	{"sth_12.8b|sth12.bin", 0x20000, "gfx", 0x300000, 8, 1, false},
	{"sth_04.8a|sth04.bin", 0x20000, "gfx", 0x300001, 8, 1, false},
	{"sth_16.12b|sth16.bin", 0x20000, "gfx", 0x300002, 8, 1, false},
	{"sth_08.12a|sth08.bin", 0x20000, "gfx", 0x300003, 8, 1, false},
	{"sth_27.9e|sth27.bin", 0x20000, "gfx", 0x300004, 8, 1, false},
	{"sth_20.9c|sth20.bin", 0x20000, "gfx", 0x300005, 8, 1, false},
	{"sth_29.11e|sth29.bin", 0x20000, "gfx", 0x300006, 8, 1, false},
	{"sth_22.11c|sth22.bin", 0x20000, "gfx", 0x300007, 8, 1, false},
}

var cpsROMs44 = []ROM{
	{"sth_23.13c|sth23.bin|09.12b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs45 = []ROM{
	{"sth_30.12e|sth30.bin|18.11c|sth_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"sth_31.13e|sth31.bin|19.12c|sth_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs46 = []ROM{
	{"sthj_23.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sthj_22.7f|st-14.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs47 = []ROM{
	{"sth_01.3a|st-2.8a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"sth_02.4a|st-11.10a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"sth_03.5a|st-5.4a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"sth_04.6a|st-9.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"sth_05.7a|st-1.7a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"sth_06.8a|st-10.9a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"sth_07.9a|st-4.3a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"sth_08.10a|st-8.5a", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs48 = []ROM{
	{"sth_09.12a|09.9", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs49 = []ROM{
	{"sth_18.11c|18.11c|sth30.bin", 0x20000, "oki", 0x0, 0, 0, false},
	{"sth_19.12c|19.12c|sth31.bin", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs50 = []ROM{
	{"30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"tkm-9.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs51 = []ROM{
	{"tkm-5.7a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"tkm-8.9a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"tkm-6.3a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"tkm-7.5a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"tkm-1.8a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"tkm-4.10a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"tkm-2.4a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"tkm-3.6a", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs52 = []ROM{
	{"tke_17.12b|23.13c", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs53 = []ROM{
	{"tke_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"tke_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs54 = []ROM{
	{"tke_36.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"tke_42.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"tke_37.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"tke_43.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs55 = []ROM{
	{"09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
	{"11.7b", 0x20000, "gfx", 0x200000, 8, 1, false},
	{"03.7a", 0x20000, "gfx", 0x200001, 8, 1, false},
	{"15.11b", 0x20000, "gfx", 0x200002, 8, 1, false},
	{"07.11a", 0x20000, "gfx", 0x200003, 8, 1, false},
	{"26.8e", 0x20000, "gfx", 0x200004, 8, 1, false},
	{"19.8c", 0x20000, "gfx", 0x200005, 8, 1, false},
	{"28.10e", 0x20000, "gfx", 0x200006, 8, 1, false},
	{"21.10c", 0x20000, "gfx", 0x200007, 8, 1, false},
	{"12.8b", 0x20000, "gfx", 0x300000, 8, 1, false},
	{"04.8a", 0x20000, "gfx", 0x300001, 8, 1, false},
	{"16.12b", 0x20000, "gfx", 0x300002, 8, 1, false},
	{"08.12a", 0x20000, "gfx", 0x300003, 8, 1, false},
	{"27.9e", 0x20000, "gfx", 0x300004, 8, 1, false},
	{"20.9c", 0x20000, "gfx", 0x300005, 8, 1, false},
	{"29.11e", 0x20000, "gfx", 0x300006, 8, 1, false},
	{"22.11c", 0x20000, "gfx", 0x300007, 8, 1, false},
}

var cpsROMs56 = []ROM{
	{"23.13c|tke_17.12b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs57 = []ROM{
	{"tke_30.12e|tke_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"tke_31.13e|tke_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs58 = []ROM{
	{"36.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"42.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"37.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"43.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs59 = []ROM{
	{"09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"14.10b|14.bin", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
	{"11.7b", 0x20000, "gfx", 0x200000, 8, 1, false},
	{"03.7a", 0x20000, "gfx", 0x200001, 8, 1, false},
	{"15.11b", 0x20000, "gfx", 0x200002, 8, 1, false},
	{"07.11a", 0x20000, "gfx", 0x200003, 8, 1, false},
	{"26.8e", 0x20000, "gfx", 0x200004, 8, 1, false},
	{"19.8c", 0x20000, "gfx", 0x200005, 8, 1, false},
	{"28.10e", 0x20000, "gfx", 0x200006, 8, 1, false},
	{"21.10c", 0x20000, "gfx", 0x200007, 8, 1, false},
	{"12.8b", 0x20000, "gfx", 0x300000, 8, 1, false},
	{"04.8a", 0x20000, "gfx", 0x300001, 8, 1, false},
	{"16.12b", 0x20000, "gfx", 0x300002, 8, 1, false},
	{"08.12a", 0x20000, "gfx", 0x300003, 8, 1, false},
	{"27.9e", 0x20000, "gfx", 0x300004, 8, 1, false},
	{"20.9c", 0x20000, "gfx", 0x300005, 8, 1, false},
	{"29.11e", 0x20000, "gfx", 0x300006, 8, 1, false},
	{"22.11c", 0x20000, "gfx", 0x300007, 8, 1, false},
}

var cpsROMs60 = []ROM{
	{"30.12e", 0x20000, "oki", 0x0, 0, 0, false},
	{"31.13e", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs61 = []ROM{
	{"tk1j_23.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"tk1j_22.7f|tkm-9.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs62 = []ROM{
	{"tk1_01.3a|tkm-5.7a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"tk1_02.4a|tkm-8.9a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"tk1_03.5a|tkm-6.3a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"tk1_04.6a|tkm-7.5a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"tk1_05.7a|tkm-1.8a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"tk1_06.8a|tkm-4.10a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"tk1_07.9a|tkm-2.4a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"tk1_08.10a|tkm-3.6a", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs63 = []ROM{
	{"tk1_09.12a", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs64 = []ROM{
	{"tk1_18.11c|30.12e", 0x20000, "oki", 0x0, 0, 0, false},
	{"tk1_19.12c|31.13e", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs65 = []ROM{
	{"wle_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"wle_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"wlu_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"wlu_36.12h|wl_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"wlm-32.8h|wl_32.rom", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs66 = []ROM{
	{"wlm-7.7a|wl_gfx5.rom", 0x80000, "gfx", 0x0, 8, 2, false},
	{"wlm-5.9a|wl_gfx7.rom", 0x80000, "gfx", 0x2, 8, 2, false},
	{"wlm-3.3a|wl_gfx1.rom", 0x80000, "gfx", 0x4, 8, 2, false},
	{"wlm-1.5a|wl_gfx3.rom", 0x80000, "gfx", 0x6, 8, 2, false},
	{"wl_24.7d|wl_24.rom", 0x20000, "gfx", 0x200000, 8, 1, false},
	{"wl_14.7c|wl_14.rom", 0x20000, "gfx", 0x200001, 8, 1, false},
	{"wl_26.9d|wl_26.rom", 0x20000, "gfx", 0x200002, 8, 1, false},
	{"wl_16.9c|wl_16.rom", 0x20000, "gfx", 0x200003, 8, 1, false},
	{"wl_20.3d|wl_20.rom", 0x20000, "gfx", 0x200004, 8, 1, false},
	{"wl_10.3c|wl_10.rom", 0x20000, "gfx", 0x200005, 8, 1, false},
	{"wl_22.5d|wl_22.rom", 0x20000, "gfx", 0x200006, 8, 1, false},
	{"wl_12.5c|wl_12.rom", 0x20000, "gfx", 0x200007, 8, 1, false},
}

var cpsROMs67 = []ROM{
	{"wl_09.12b|wl_23.13c", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs68 = []ROM{
	{"wl_18.11c|wl_30.12e", 0x20000, "oki", 0x0, 0, 0, false},
	{"wl_19.12c|wl_31.13e", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs69 = []ROM{
	{"wlu_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"wlu_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"wlu_36.12h|wl_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"wlm-32.8h|wl_32.rom", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs70 = []ROM{
	{"wlu_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"wlu_35.11h|wlu_35.rom", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"wlu_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"wlu_36.12h|wl_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"wlm-32.8h|wl_32.rom", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs71 = []ROM{
	{"wl_36.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"wl_42.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"wl_37.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"wl_43.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"wl_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"wl_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"wl_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"wl_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs72 = []ROM{
	{"wl_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"wl_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"wl_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"wl_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"wl_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"wl_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"wl_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"wl_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"wl_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"wl_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"wl_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"wl_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"wl_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"wl_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"wl_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"wl_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
	{"wl_11.7b|wl_24.rom|wl_24.7d", 0x20000, "gfx", 0x200000, 8, 1, false},
	{"wl_03.7a|wl_14.rom|wl_14.7c", 0x20000, "gfx", 0x200001, 8, 1, false},
	{"wl_15.11b|wl_26.rom|wl_26.9d", 0x20000, "gfx", 0x200002, 8, 1, false},
	{"wl_07.11a|wl_16.rom|wl_16.9c", 0x20000, "gfx", 0x200003, 8, 1, false},
	{"wl_26.8e|wl_20.rom|wl_20.3d", 0x20000, "gfx", 0x200004, 8, 1, false},
	{"wl_19.8c|wl_10.rom|wl_10.3c", 0x20000, "gfx", 0x200005, 8, 1, false},
	{"wl_28.10e|wl_22.rom|wl_22.5d", 0x20000, "gfx", 0x200006, 8, 1, false},
	{"wl_21.10c|wl_12.rom|wl_12.5c", 0x20000, "gfx", 0x200007, 8, 1, false},
}

var cpsROMs73 = []ROM{
	{"wl_23.13c|wl_09.12b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs74 = []ROM{
	{"wl_30.12e|wl_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"wl_31.13e|wl_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs75 = []ROM{
	{"aru_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"aru_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"aru_31.12f|ar_37.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"aru_36.12h|ar_43.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ar-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs76 = []ROM{
	{"ar-5m.7a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"ar-7m.9a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"ar-1m.3a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"ar-3m.5a", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs77 = []ROM{
	{"ar_09.12b|ar_23.13c", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs78 = []ROM{
	{"aru_18.11c|ar_18.11c|ar_30.12e", 0x20000, "oki", 0x0, 0, 0, false},
}

var cpsROMs79 = []ROM{
	{"ar_36.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"ar_42.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"ar_37.13f|aru_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"ar_43.13h|aru_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ar_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"ar_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"ar_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"ar_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs80 = []ROM{
	{"ar_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"ar_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"ar_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"ar_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"ar_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"ar_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"ar_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"ar_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"ar_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"ar_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"ar_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"ar_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"ar_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"ar_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"ar_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"ar_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs81 = []ROM{
	{"ar_23.13c|ar_09.12b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs82 = []ROM{
	{"ar_30.12e|ar_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
}

var cpsROMs83 = []ROM{
	{"araj_23.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"araj_22.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs84 = []ROM{
	{"ara_01.3a|ar-5m.7a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"ara_02.4a|ar-7m.9a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"ara_03.5a|ar-1m.3a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"ara_04.6a|ar-3m.5a", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs85 = []ROM{
	{"ara_09.12a", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs86 = []ROM{
	{"ara_18.11c|ar_18.11c|ar_30.12e", 0x20000, "oki", 0x0, 0, 0, false},
}

var cpsROMs87 = []ROM{
	{"ff_36.11f|ff36.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"ff_42.11h|ff42.bin", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"ff_37.12f|ff37.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"ffe_43.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ff-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs88 = []ROM{
	{"ff-5m.7a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"ff-7m.9a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"ff-1m.3a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"ff-3m.5a", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs89 = []ROM{
	{"ff_09.12b|ffu_09.12b|ff_23.12b|ff_23.13c|ff_9.12a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs90 = []ROM{
	{"ff_18.11c|ffj_30.12e", 0x20000, "oki", 0x0, 0, 0, false},
	{"ff_19.12c|ffj_31.13e", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs91 = []ROM{
	{"ffe_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"ffe_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"ffe_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"ffe_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ff-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs92 = []ROM{
	{"ffe_23.12b|ff_09.12b|ffu_09.12b|ff_23.12b|ff_23.13c|ff_9.12a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs93 = []ROM{
	{"ff_36.11f|ff36.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"ff_42.11h|ff42.bin", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"ff_37.12f|ff37.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"ffu_43.12h|ff_43.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ff-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs94 = []ROM{
	{"ff_36.11f|ff36.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"ff_42.11h|ff42.bin", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"ff_37.12f|ff37.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"ffu_43.12h|ff_43.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ff_34.9f|ffj_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"ff_40.9h|ffj_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"ff_35.10f|ffj_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"ff_41.10h|ffj_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs95 = []ROM{
	{"ffu_36.11f|ffj_36.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"ffu_42.11h|ffj_42.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"ffu_37.12f|ffj_37.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"ffu_43.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ff-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs96 = []ROM{
	{"ffu_30_3.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"ffu_35_3.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"ffu_31_3.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"ffu_36_3.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ff-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs97 = []ROM{
	{"ff_09.12b|ff_23.12b|ffu_09.12b|ff_23.13c|ff_9.12a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs98 = []ROM{
	{"ffu_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"ffu_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"ffu_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"ffu_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ff-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs99 = []ROM{
	{"ff_23.12b|ff_09.12b|ffu_09.12b|ff_23.13c|ff_9.12a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs100 = []ROM{
	{"ff36.bin|ff_36.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"ff42.bin|ff_42.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"ff37.bin|ff_37.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"ff43.bin", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ffj_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"ffj_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"ffj_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"ffj_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs101 = []ROM{
	{"ffj_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"ffj_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"ffj_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"ffj_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"ffj_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"ffj_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"ffj_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"ffj_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"ffj_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"ffj_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"ffj_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"ffj_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"ffj_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"ffj_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"ffj_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"ffj_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs102 = []ROM{
	{"ff_23.bin|ff_23.13c|ff_09.12b|ffu_09.12b|ff_23.12b|ff_9.12a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs103 = []ROM{
	{"ffj_30.bin|ffj_30.12e|ff_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"ffj_31.bin|ffj_31.13e|ff_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs104 = []ROM{
	{"ffj_36.12f|ffu_36.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"ffj_42.12h|ffu_42.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"ffj_37.13f|ffu_37.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"ffj_43.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ffj_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"ffj_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"ffj_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"ffj_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs105 = []ROM{
	{"ff_23.13b|ff_23.13c|ff_09.12b|ffu_09.12b|ff_23.12b|ff_9.12a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs106 = []ROM{
	{"ffj_30.12c|ffj_30.12e|ff_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"ffj_31.13c|ffj_31.13e|ff_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs107 = []ROM{
	{"ffj_36a.12f|ff30-36.rom", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"ffj_42a.12h|ff35-42.rom", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"ffj_37a.13f|ff31-37.rom", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"ffj_43a.13h|ff36-43.rom", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ff_34.10f|ffj_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"ff_40.10h|ffj_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"ff_35.11f|ffj_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"ff_41.11h|ffj_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs108 = []ROM{
	{"ff_09.4b|ffj_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"ff_01.4a|ffj_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"ff_13.9b|ffj_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"ff_05.9a|ffj_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"ff_24.5e|ffj_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"ff_17.5c|ffj_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"ff_38.8h|ffj_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"ff_32.8f|ffj_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"ff_10.5b|ffj_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"ff_02.5a|ffj_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"ff_14.10b|ffj_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"ff_06.10a|ffj_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"ff_25.7e|ffj_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"ff_18.7c|ffj_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"ff_39.9h|ffj_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"ff_33.9f|ffj_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs109 = []ROM{
	{"ff_23.13c|ff_09.12b|ffu_09.12b|ff_23.12b|ff_9.12a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs110 = []ROM{
	{"ff_30.12e|ffj_30.12e|ff_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"ff_31.13e|ffj_31.13e|ff_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs111 = []ROM{
	{"ffj_36.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"ffj_42.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"ffj_37.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"ffj_43.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ffj_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"ffj_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"ffj_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"ffj_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs112 = []ROM{
	{"ff_23.13b|ff_09.12b|ffu_09.12b|ff_23.12b|ff_23.13c|ff_9.12a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs113 = []ROM{
	{"ffj_30.12e|ff_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"ffj_31.13e|ff_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs114 = []ROM{
	{"ff_36.12f|ffu_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"ffj_42.12h|ffu_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"ff_37.13f|ffu_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"ffj_43.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ff_34.10f|ffj_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"ffj_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"ff_35.11f|ffj_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"ffj_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs115 = []ROM{
	{"ff_09.4b|ffj_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"ff_01.4a|ffj_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"ff_13.9b|ffj_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"ff_05.9a|ffj_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"ff_24.5e|ffj_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"ff_17.5c|ffj_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"ffj_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"ff_32.8f|ffj_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"ff_10.5b|ffj_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"ff_02.5a|ffj_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"ff_14.10b|ffj_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"ff_06.10a|ffj_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"ff_25.7e|ffj_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"ff_18.7c|ffj_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"ffj_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"ff_33.9f|ffj_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs116 = []ROM{
	{"ff_30.12c|ff_18.11c|ffj_30.12e", 0x20000, "oki", 0x0, 0, 0, false},
	{"ff_31.13c|ff_19.12c|ffj_31.13e", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs117 = []ROM{
	{"ff_23.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ff_22.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs118 = []ROM{
	{"ff_1.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"ff_2.4a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"ff_3.5a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"ff_4.6a", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs119 = []ROM{
	{"ff_9.12a|ff_09.12b|ffu_09.12b|ff_23.12b|ff_23.13c", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs120 = []ROM{
	{"ff-23m.8h", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ff-22m.7h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs121 = []ROM{
	{"41em_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"41em_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"41em_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"41em_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"41-32m.8h|41_32.rom", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs122 = []ROM{
	{"41-5m.7a|41_gfx5.rom", 0x80000, "gfx", 0x0, 8, 2, false},
	{"41-7m.9a|41_gfx7.rom", 0x80000, "gfx", 0x2, 8, 2, false},
	{"41-1m.3a|41_gfx1.rom", 0x80000, "gfx", 0x4, 8, 2, false},
	{"41-3m.5a|41_gfx3.rom", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs123 = []ROM{
	{"41_9.12b|41_09.rom|41_23.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs124 = []ROM{
	{"41_18.11c|41_18.rom|41_30.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"41_19.12c|41_19.rom|41_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs125 = []ROM{
	{"41e_30.11f|41e_30.rom", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"41e_35.11h|41e_35.rom", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"41e_31.12f|41e_31.rom", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"41e_36.12h|41e_36.rom", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"41-32m.8h|41_32.rom", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs126 = []ROM{
	{"41u_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"41u_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"41u_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"41u_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"41-32m.8h|41_32.rom", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs127 = []ROM{
	{"41e_18.11c|41_18.rom|41_30.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"41_19.12c|41_19.rom|41_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs128 = []ROM{
	{"41_36.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"41_42.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"41_37.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"41_43.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"41_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"41_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"41_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"41_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs129 = []ROM{
	{"41_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"41_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"41_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"41_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"41_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"41_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"41_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"41_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"41_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"41_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"41_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"41_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"41_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"41_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"41_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"41_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs130 = []ROM{
	{"41_23.13b|41_09.rom", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs131 = []ROM{
	{"41_30.12c|41_18.rom", 0x20000, "oki", 0x0, 0, 0, false},
	{"41_31.13c|41_19.rom", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs132 = []ROM{
	{"so2_30e.11f|so2_30.11f|so2_36.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"so2_35e.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"so2_31e.12f|so2_31.12f|so2_37.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"so2_36e.12h|so2_36.12h|so2_43.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"so2-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs133 = []ROM{
	{"so2-6m.8a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"so2-8m.10a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"so2-2m.4a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"so2-4m.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"so2_24.7d|so2_11.7b", 0x20000, "gfx", 0x200000, 8, 1, false},
	{"so2_14.7c|so2_03.7a", 0x20000, "gfx", 0x200001, 8, 1, false},
	{"so2_26.9d|so2_15.11b", 0x20000, "gfx", 0x200002, 8, 1, false},
	{"so2_16.9c|so2_07.11a", 0x20000, "gfx", 0x200003, 8, 1, false},
	{"so2_20.3d|so2_26.8e", 0x20000, "gfx", 0x200004, 8, 1, false},
	{"so2_10.3c|so2_19.8c", 0x20000, "gfx", 0x200005, 8, 1, false},
	{"so2_22.5d|so2_28.10e", 0x20000, "gfx", 0x200006, 8, 1, false},
	{"so2_12.5c|so2_21.10c", 0x20000, "gfx", 0x200007, 8, 1, false},
}

var cpsROMs134 = []ROM{
	{"so2_09.12b|so2_23.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs135 = []ROM{
	{"so2_18.11c|so2_30.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"so2_19.12c|so2_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs136 = []ROM{
	{"so2_30a.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"so2_35a.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"so2_31a.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"so2_36a.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"so2-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs137 = []ROM{
	{"so2_30.11f|so2_30e.11f|so2_36.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"so2_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"so2_31.12f|so2_31e.12f|so2_37.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"so2_36.12h|so2_36e.12h|so2_43.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"so2-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs138 = []ROM{
	{"so2_36.12f|so2_30e.11f|so2_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"so2_42.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"so2_37.13f|so2_31e.12f|so2_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"so2_43.13h|so2_36e.12h|so2_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"so2_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"so2_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"so2_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"so2_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs139 = []ROM{
	{"so2_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"so2_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"so2_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"so2_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"so2_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"so2_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"so2_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"so2_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"so2_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"so2_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"so2_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"so2_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"so2_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"so2_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"so2_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"so2_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
	{"so2_11.7b|so2_24.7d", 0x20000, "gfx", 0x200000, 8, 1, false},
	{"so2_03.7a|so2_14.7c", 0x20000, "gfx", 0x200001, 8, 1, false},
	{"so2_15.11b|so2_26.9d", 0x20000, "gfx", 0x200002, 8, 1, false},
	{"so2_07.11a|so2_16.9c", 0x20000, "gfx", 0x200003, 8, 1, false},
	{"so2_26.8e|so2_20.3d", 0x20000, "gfx", 0x200004, 8, 1, false},
	{"so2_19.8c|so2_10.3c", 0x20000, "gfx", 0x200005, 8, 1, false},
	{"so2_28.10e|so2_22.5d", 0x20000, "gfx", 0x200006, 8, 1, false},
	{"so2_21.10c|so2_12.5c", 0x20000, "gfx", 0x200007, 8, 1, false},
}

var cpsROMs140 = []ROM{
	{"so2_23.13b|so2_09.12b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs141 = []ROM{
	{"so2_30.12c|so2_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"so2_31.13c|so2_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs142 = []ROM{
	{"che_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"che_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"che_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"che_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ck-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs143 = []ROM{
	{"ck-5m.7a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"ck-7m.9a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"ck-1m.3a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"ck-3m.5a", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs144 = []ROM{
	{"ch_09.12b|ch_23.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs145 = []ROM{
	{"ch_18.11c|ch_30.bin", 0x20000, "oki", 0x0, 0, 0, false},
	{"ch_19.12c|ch_31.bin", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs146 = []ROM{
	{"chj_36a.12f|chj_36a.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"chj_42a.12h|chj_42a.bin", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"chj_37a.13f|chj_37a.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"chj_43a.13h|chj_43a.bin", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ch_34.10f|ch_34.bin", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"ch_40.10h|ch_40.bin", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"ch_35.11f|ch_35.bin", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"ch_41.11h|ch_41.bin", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs147 = []ROM{
	{"ch_09.4b|ch_09.bin", 0x20000, "gfx", 0x0, 8, 1, false},
	{"ch_01.4a|ch_01.bin", 0x20000, "gfx", 0x1, 8, 1, false},
	{"ch_13.9b|ch_13.bin", 0x20000, "gfx", 0x2, 8, 1, false},
	{"ch_05.9a|ch_05.bin", 0x20000, "gfx", 0x3, 8, 1, false},
	{"ch_24.5e|ch_24.bin", 0x20000, "gfx", 0x4, 8, 1, false},
	{"ch_17.5c|ch_17.bin", 0x20000, "gfx", 0x5, 8, 1, false},
	{"ch_38.8h|ch_38.bin", 0x20000, "gfx", 0x6, 8, 1, false},
	{"ch_32.8f|ch_32.bin", 0x20000, "gfx", 0x7, 8, 1, false},
	{"ch_10.5b|ch_10.bin", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"ch_02.5a|ch_02.bin", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"ch_14.10b|ch_14.bin", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"ch_06.10a|ch_06.bin", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"ch_25.7e|ch_25.bin", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"ch_18.7c|ch_18.bin", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"ch_39.9h|ch_39.bin", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"ch_33.9f|ch_33.bin", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs148 = []ROM{
	{"ch_23.13b|ch_23.bin|ch_09.12b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs149 = []ROM{
	{"ch_30.12c|ch_30.bin|ch_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"ch_31.13c|ch_31.bin|ch_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs150 = []ROM{
	{"mse_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"mse_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"mse_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"mse_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ms-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs151 = []ROM{
	{"ms-5m.7a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"ms-7m.9a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"ms-1m.3a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"ms-3m.5a", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs152 = []ROM{
	{"ms_09.12b|ms_23.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs153 = []ROM{
	{"ms_18.11c|ms_30.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"ms_19.12c|ms_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs154 = []ROM{
	{"ms_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"ms_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"ms_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"ms_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ms-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs155 = []ROM{
	{"msu_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"msu_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"msu_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"msu_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ms-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs156 = []ROM{
	{"msj_36.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"msj_42.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"msj_37.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"msj_43.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ms_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"ms_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"ms_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"ms_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs157 = []ROM{
	{"ms_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"ms_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"ms_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"ms_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"ms_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"ms_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"ms_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"ms_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"ms_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"ms_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"ms_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"ms_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"ms_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"ms_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"ms_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"ms_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs158 = []ROM{
	{"ms_23.13b|ms_09.12b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs159 = []ROM{
	{"ms_30.12c|ms_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"ms_31.13c|ms_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs160 = []ROM{
	{"cae_30a.11f|cau_30a.11f|caj_36a.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"cae_35a.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"cae_31a.12f|cau_31a.12f|caj_37a.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"cae_36a.12h|cau_36a.12h|caj_43a.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ca-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs161 = []ROM{
	{"ca-5m.7a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"ca-7m.9a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"ca-1m.3a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"ca-3m.5a", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs162 = []ROM{
	{"ca_9.12b|cae_09.12b|caj_23.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs163 = []ROM{
	{"ca_18.11c|cae_18.11c|caj_30.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"ca_19.12c|cae_19.12c|caj_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs164 = []ROM{
	{"cae_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"cae_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"cae_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"cae_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ca-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs165 = []ROM{
	{"cae_09.12b|ca_9.12b|caj_23.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs166 = []ROM{
	{"cae_18.11c|ca_18.11c|caj_30.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"cae_19.12c|ca_19.12c|caj_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs167 = []ROM{
	{"cau_36.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"cau_42.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"cau_37.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"cau_43.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"cau_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"cau_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"cau_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"cau_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs168 = []ROM{
	{"cau_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"cau_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"cau_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"cau_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"cau_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"cau_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"cau_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"cau_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"cau_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"cau_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"cau_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"cau_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"cau_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"cau_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"cau_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"cau_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs169 = []ROM{
	{"cau_23.13b|ca_9.12b|cae_09.12b|caj_23.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs170 = []ROM{
	{"cau_30.12c|ca_18.11c|cae_18.11c|caj_30.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"cau_31.13c|ca_19.12c|cae_19.12c|caj_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs171 = []ROM{
	{"cau_30a.11f|cae_30a.11f|caj_36a.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"cau_35a.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"cau_31a.12f|cae_31a.12f|caj_37a.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"cau_36a.12h|cae_36a.12h|caj_43a.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"ca-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs172 = []ROM{
	{"cau_09.12b|ca_9.12b|cae_09.12b|caj_23.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs173 = []ROM{
	{"cau_18.11c|ca_18.11c|cae_18.11c|caj_30.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"cau_19.12c|ca_19.12c|cae_19.12c|caj_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs174 = []ROM{
	{"caj_36a.12f|cae_30a.11f|cau_30a.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"caj_42a.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"caj_37a.13f|cae_31a.12f|cau_31a.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"caj_43a.13h|cae_36a.12h|cau_36a.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"caj_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"caj_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"caj_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"caj_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs175 = []ROM{
	{"caj_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"caj_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"caj_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"caj_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"caj_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"caj_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"caj_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"caj_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"caj_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"caj_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"caj_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"caj_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"caj_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"caj_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"caj_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"caj_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs176 = []ROM{
	{"caj_23.13b|ca_9.12b|cae_09.12b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs177 = []ROM{
	{"caj_30.12c|ca_18.11c|cae_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"caj_31.13c|ca_19.12c|cae_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs178 = []ROM{
	{"nme_30a.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"nme_35a.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"nme_31a.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"nme_36a.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"nm-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs179 = []ROM{
	{"nm-5m.7a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"nm-7m.9a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"nm-1m.3a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"nm-3m.5a", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs180 = []ROM{
	{"nme_09.12b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs181 = []ROM{
	{"nme_18.11c|nm_30.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"nme_19.12c|nm_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs182 = []ROM{
	{"nme_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"nme_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"nme_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"nme_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"nm-32m.8h", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs183 = []ROM{
	{"nmj_36a.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"nmj_42a.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"nmj_37a.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"nmj_43a.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"nmj_34.10f|nm_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"nmj_40.10h|nm_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"nmj_35.11f|nm_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"nmj_41.11h|nm_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs184 = []ROM{
	{"nmj_09.4b|nm_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"nmj_01.4a|nm_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"nmj_13.9b|nm_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"nmj_05.9a|nm_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"nmj_24.5e|nm_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"nmj_17.5c|nm_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"nmj_38.8h|nm_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"nmj_32.8f|nm_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"nmj_10.5b|nm_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"nmj_02.5a|nm_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"nmj_14.10b|nm_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"nmj_06.10a|nm_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"nmj_25.7e|nm_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"nmj_18.7c|nm_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"nmj_39.9h|nm_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"nmj_33.9f|nm_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs185 = []ROM{
	{"nmj_23.13b|nm_23.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs186 = []ROM{
	{"nmj_30.12c|nm_30.12c|nme_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"nmj_31.13c|nm_31.13c|nme_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs187 = []ROM{
	{"nmj_36a.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"nmj_42a.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"nmj_37a.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"nmj_43a.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"nm_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"nm_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"nm_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"nm_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs188 = []ROM{
	{"nm_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"nm_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"nm_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"nm_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"nm_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"nm_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"nm_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"nm_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"nm_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"nm_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"nm_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"nm_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"nm_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"nm_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"nm_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"nm_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs189 = []ROM{
	{"nm_23.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs190 = []ROM{
	{"nm_30.12c|nme_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"nm_31.13c|nme_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs191 = []ROM{
	{"sf2e_30g.11e|sf2u.30f|sf2u_30i.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2e_37g.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2e_31g.12e|sf2u.31f|sf2u_31i.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2e_38g.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2e_28g.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2e_35g.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs192 = []ROM{
	{"sf2-5m.4a|sf2_06.8a|1b_yf082.bin|sf2_06.bin", 0x80000, "gfx", 0x0, 8, 2, false},
	{"sf2-7m.6a|sf2_08.10a|1d_yf028.bin|sf2_08.bin", 0x80000, "gfx", 0x2, 8, 2, false},
	{"sf2-1m.3a|sf2_05.7a|1a_yf087.bin|sf2_05.bin", 0x80000, "gfx", 0x4, 8, 2, false},
	{"sf2-3m.5a|sf2_07.9a|1c_yf088.bin|sf2_07.bin", 0x80000, "gfx", 0x6, 8, 2, false},
	{"sf2-6m.4c|sf2_15.8c|1f_yf085.bin|sf2_15.bin", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"sf2-8m.6c|sf2_17.10c|1h_yf115.bin|sf2_17.bin", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"sf2-2m.3c|sf2_14.7c|1e_yf111.bin|sf2_14.bin", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"sf2-4m.5c|sf2_16.9c|1g_yf002.bin|sf2_16.bin", 0x80000, "gfx", 0x200006, 8, 2, false},
	{"sf2-13m.4d|sf2_25.8d|1j_yf117.bin|sf2_25.bin", 0x80000, "gfx", 0x400000, 8, 2, false},
	{"sf2-15m.6d|sf2_27.10d|1l_ye040.bin|sf2_27.bin", 0x80000, "gfx", 0x400002, 8, 2, false},
	{"sf2-9m.3d|sf2_24.7d|1i_yf038.bin|sf2_24.bin", 0x80000, "gfx", 0x400004, 8, 2, false},
	{"sf2-11m.5d|sf2_26.9d|1k_ye039.bin|sf2_26.bin", 0x80000, "gfx", 0x400006, 8, 2, false},
}

var cpsROMs193 = []ROM{
	{"sf2_9.12a|sf2_09.12a|sf2_09.bin|sf2j_09.12a|03.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs194 = []ROM{
	{"sf2_18.11c|sf2_18.bin|sf2j_18.11c|02.bin", 0x20000, "oki", 0x0, 0, 0, false},
	{"sf2_19.12c|sf2_19.bin|sf2j_19.12c|01.bin", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs195 = []ROM{
	{"sf2e_30a.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2e_37a.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2e_31a.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2e_38a.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2_28a.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2_35a.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs196 = []ROM{
	{"sf2e_30b.11e|sf2u_30b.11e|sf2j_30a.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2e_37b.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2e_31b.12e|sf2u_31b.12e|sf2j_31a.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2e_38b.12f|sf2u_38b.12f|sf2j_38a.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2_28b.9e|sf2u_28b.9e|sf2j_28a.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2_35b.9f|sf2u_35b.9f|sf2j_35a.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs197 = []ROM{
	{"sf2e_30d.11e|sf2u.30d", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2e_37d.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2e_31d.12e|sf2u.31d", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2e_38d.12f|sf2u.38d", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2e_28d.9e|sf2u.28d", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2e_35d.9f|sf2u.35d", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs198 = []ROM{
	{"sf2e_30e.11e|sf2u_30e.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2e_37e.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2e_31e.12e|sf2u_31e.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2e_38e.12f|sf2u_38e.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2e_28e.9e|sf2u_28e.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2e_35e.9f|sf2u_35e.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs199 = []ROM{
	{"sf2e_30f.11e|sf2e_30g.11e|sf2u.30f|sf2u_30i.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2e_37f.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2e_31f.12e|sf2e_31g.12e|sf2u.31f|sf2u_31i.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2e_38f.12f|sf2u.38f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2e_28f.9e|sf2u.28f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2e_35f.9f|sf2u.35f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs200 = []ROM{
	{"sf2e_30.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2e_37.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2e_31.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2e_38.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2_28.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2_35.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs201 = []ROM{
	{"epr-b-05.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"epr-b-09.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"epr-b-06.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"epr-b-10.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"epr-b-03.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"epr-b-07.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"epr-b-04.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"epr-b-08.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs202 = []ROM{
	{"epr-b-18.5e", 0x40000, "gfx", 0x0, 8, 1, false},
	{"epr-b-13.5c", 0x40000, "gfx", 0x1, 8, 1, false},
	{"epr-b-24.8h", 0x40000, "gfx", 0x2, 8, 1, false},
	{"epr-b-23.8f", 0x40000, "gfx", 0x3, 8, 1, false},
	{"epr-b-07.4b", 0x40000, "gfx", 0x4, 8, 1, false},
	{"epr-b-01.4a", 0x40000, "gfx", 0x5, 8, 1, false},
	{"epr-b-10.9b", 0x40000, "gfx", 0x6, 8, 1, false},
	{"epr-b-04.9a", 0x40000, "gfx", 0x7, 8, 1, false},
	{"epr-b-19.8e", 0x40000, "gfx", 0x200000, 8, 1, false},
	{"epr-b-14.8c", 0x40000, "gfx", 0x200001, 8, 1, false},
	{"epr-b-21.10e", 0x40000, "gfx", 0x200002, 8, 1, false},
	{"epr-b-16.10c", 0x40000, "gfx", 0x200003, 8, 1, false},
	{"epr-b-08.7b", 0x40000, "gfx", 0x200004, 8, 1, false},
	{"epr-b-02.7a", 0x40000, "gfx", 0x200005, 8, 1, false},
	{"epr-b-11.11b", 0x40000, "gfx", 0x200006, 8, 1, false},
	{"epr-b-05.11a", 0x40000, "gfx", 0x200007, 8, 1, false},
	{"epr-b-20.9e", 0x40000, "gfx", 0x400000, 8, 1, false},
	{"epr-b-15.9c", 0x40000, "gfx", 0x400001, 8, 1, false},
	{"epr-b-22.11e", 0x40000, "gfx", 0x400002, 8, 1, false},
	{"epr-b-17.11c", 0x40000, "gfx", 0x400003, 8, 1, false},
	{"epr-b-09.8b", 0x40000, "gfx", 0x400004, 8, 1, false},
	{"epr-b-03.8a", 0x40000, "gfx", 0x400005, 8, 1, false},
	{"epr-b-12.12b", 0x40000, "gfx", 0x400006, 8, 1, false},
	{"epr-b-06.12a", 0x40000, "gfx", 0x400007, 8, 1, false},
}

var cpsROMs203 = []ROM{
	{"27c512.13b|sf2_09.12a|sf2_09.bin|sf2_9.12a|sf2j_09.12a|03.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs204 = []ROM{
	{"epr-b-01.12c|sf2_18.11c|sf2_18.bin|sf2j_18.11c|02.bin", 0x20000, "oki", 0x0, 0, 0, false},
	{"epr-b-02.13c|sf2_19.12c|sf2_19.bin|sf2j_19.12c|01.bin", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs205 = []ROM{
	{"sf2u_30a.11e|sf2u.30a", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2u_37a.11f|sf2u.37a", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2u_31a.12e|sf2u.31a", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2u_38a.12f|sf2u.38a", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2u_28a.9e|sf2u.28a", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2u_35a.9f|sf2u.35a", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs206 = []ROM{
	{"sf2_9.12a|sf2_09.bin|sf2_09.12a|sf2j_09.12a|03.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs207 = []ROM{
	{"sf2u_30b.11e|sf2e_30b.11e|sf2j_30a.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2u_37b.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2u_31b.12e|sf2e_31b.12e|sf2j_31a.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2u_38b.12f|sf2e_38b.12f|sf2j_38a.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2u_28b.9e|sf2_28b.9e|sf2j_28a.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2u_35b.9f|sf2_35b.9f|sf2j_35a.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs208 = []ROM{
	{"sf2u_30c.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2u_37c.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2u_31c.12e|sf2_31c.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2u_38c.12f|sf2_38c.bin", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2u_28c.9e|sf2_28c.bin", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2u_35c.9f|sf2_35c.bin", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs209 = []ROM{
	{"sf2u_30d.11e|sf2u.30d", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2u_37d.11f|sf2u.37d", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2u_31d.12e|sf2u.31d", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2u_38d.12f|sf2u.38d", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2u_28d.9e|sf2u.28d", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2u_35d.9f|sf2u.35d", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs210 = []ROM{
	{"sf2u_30e.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2u_37e.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2u_31e.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2u_38e.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2u_28e.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2u_35e.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs211 = []ROM{
	{"sf2u_30f.11e|sf2u.30f|sf2e_30g.11e|sf2u_30i.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2u_37f.11f|sf2u.37f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2u_31f.12e|sf2u.31f|sf2e_31g.12e|sf2u_31i.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2u_38f.12f|sf2u.38f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2u_28f.9e|sf2u.28f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2u_35f.9f|sf2u.35f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs212 = []ROM{
	{"sf2u_30g.11e|sf2e_30g.11e|sf2u.30f|sf2u_30i.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2u_37g.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2u_31g.12e|sf2e_31g.12e|sf2u.31f|sf2u_31i.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2u_38g.12f|sf2e_38g.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2u_28g.9e|sf2e_28g.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2u_35g.9f|sf2e_35g.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs213 = []ROM{
	{"sf2u_30h.11e|sf2e_30g.11e|sf2u.30f|sf2u_30i.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2u_37h.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2u_31h.12e|sf2e_31g.12e|sf2u.31f|sf2u_31i.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2u_38h.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2u_28h.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2u_35h.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs214 = []ROM{
	{"sf2u_30i.11e|sf2e_30g.11e|sf2u.30f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2u_37i.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2u_31i.12e|sf2e_31g.12e|sf2u.31f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2u_38i.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2u_28i.9e|sf2_28i.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2u_35i.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs215 = []ROM{
	{"sf2u_30k.11e|sf2u.30k", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2u_37k.11f|sf2u.37k", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2u_31k.12e|sf2u.31k", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2u_38k.12f|sf2u.38k", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2u_28k.9e|sf2u.28k", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2u_35k.9f|sf2u.35k", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2u_29a.10e|sf2_29a.bin|sf2_29b.10e|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2u_36a.10f|sf2_36a.bin|sf2_36b.10f|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs216 = []ROM{
	{"sf2_09.12a|sf2_09.bin|sf2_9.12a|sf2j_09.12a|03.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs217 = []ROM{
	{"sf-2u_30m.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf-2u_37m.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf-2u_31m.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf-2u_38m.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf-2u_28m.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf-2u_35m.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf-2u_29m.10e|sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf-2u_36m.10f|sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs218 = []ROM{
	{"sf2j30.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2j37.bin", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2j31.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2j38.bin", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2j28.bin", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2j35.bin", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29a.bin|sf2_29b.10e|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36a.bin|sf2_36b.10f|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs219 = []ROM{
	{"sf2_06.8a|sf2-5m.4a|1b_yf082.bin|sf2_06.bin", 0x80000, "gfx", 0x0, 8, 2, false},
	{"sf2_08.10a|sf2-7m.6a|1d_yf028.bin|sf2_08.bin", 0x80000, "gfx", 0x2, 8, 2, false},
	{"sf2_05.7a|sf2-1m.3a|1a_yf087.bin|sf2_05.bin", 0x80000, "gfx", 0x4, 8, 2, false},
	{"sf2_07.9a|sf2-3m.5a|1c_yf088.bin|sf2_07.bin", 0x80000, "gfx", 0x6, 8, 2, false},
	{"sf2_15.8c|sf2-6m.4c|1f_yf085.bin|sf2_15.bin", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"sf2_17.10c|sf2-8m.6c|1h_yf115.bin|sf2_17.bin", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"sf2_14.7c|sf2-2m.3c|1e_yf111.bin|sf2_14.bin", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"sf2_16.9c|sf2-4m.5c|1g_yf002.bin|sf2_16.bin", 0x80000, "gfx", 0x200006, 8, 2, false},
	{"sf2_25.8d|sf2-13m.4d|1j_yf117.bin|sf2_25.bin", 0x80000, "gfx", 0x400000, 8, 2, false},
	{"sf2_27.10d|sf2-15m.6d|1l_ye040.bin|sf2_27.bin", 0x80000, "gfx", 0x400002, 8, 2, false},
	{"sf2_24.7d|sf2-9m.3d|1i_yf038.bin|sf2_24.bin", 0x80000, "gfx", 0x400004, 8, 2, false},
	{"sf2_26.9d|sf2-11m.5d|1k_ye039.bin|sf2_26.bin", 0x80000, "gfx", 0x400006, 8, 2, false},
}

var cpsROMs220 = []ROM{
	{"sf2_09.bin|sf2_09.12a|sf2_9.12a|sf2j_09.12a|03.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs221 = []ROM{
	{"sf2_18.bin|sf2_18.11c|sf2j_18.11c|02.bin", 0x20000, "oki", 0x0, 0, 0, false},
	{"sf2_19.bin|sf2_19.12c|sf2j_19.12c|01.bin", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs222 = []ROM{
	{"sf2_30l.11e|sf2j30.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2j_37l.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2_31l.12e|sf2j31.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2_38l.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2_28l.9e|sf2j28.bin", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2_35l.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2_29l.10e|sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2_36l.10f|sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs223 = []ROM{
	{"sf2j_30a.11e|sf2e_30b.11e|sf2u_30b.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2j_37a.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2j_31a.12e|sf2e_31b.12e|sf2u_31b.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2j_38a.12f|sf2e_38b.12f|sf2u_38b.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2j_28a.9e|sf2_28b.9e|sf2u_28b.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2j_35a.9f|sf2_35b.9f|sf2u_35b.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2j_29a.10e|sf2_29b.10e|sf2_29a.bin", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2j_36a.10f|sf2_36b.10f|sf2_36a.bin", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs224 = []ROM{
	{"sf2j_09.12a|sf2_09.12a|sf2_09.bin|sf2_9.12a|03.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs225 = []ROM{
	{"sf2j_18.11c|sf2_18.11c|sf2_18.bin|02.bin", 0x20000, "oki", 0x0, 0, 0, false},
	{"sf2j_19.12c|sf2_19.12c|sf2_19.bin|01.bin", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs226 = []ROM{
	{"sf2j_30c.11e|sf2_30c.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2j_37c.11f|sf2j_37c.bin", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2j_31c.12e|sf2_31c.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2j_38c.12f|sf2_38c.bin", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2j_28c.9e|sf2_28c.bin", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2j_35c.9f|sf2_35c.bin", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2j_29a.10e|sf2_29a.bin|sf2_29b.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2j_36a.10f|sf2_36a.bin|sf2_36b.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs227 = []ROM{
	{"sf2j_18.11c|sf2_18.bin|sf2_18.11c|02.bin", 0x20000, "oki", 0x0, 0, 0, false},
	{"sf2j_19.12c|sf2_19.bin|sf2_19.12c|01.bin", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs228 = []ROM{
	{"sf2j_30f.11e|sf2e_30g.11e|sf2u.30f|sf2u_30i.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2j_37f.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2j_31f.12e|sf2e_31g.12e|sf2u.31f|sf2u_31i.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2j_38f.12f|sf2u.38f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2j_28f.9e|sf2u.28f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2j_35f.9f|sf2u.35f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2j_29a.10e|sf2_29b.10e|sf2_29a.bin", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2j_36a.10f|sf2_36b.10f|sf2_36a.bin", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs229 = []ROM{
	{"sf2j_30h.11e|sf2e_30g.11e|sf2u.30f|sf2u_30i.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf2j_37h.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2j_31h.12e|sf2e_31g.12e|sf2u.31f|sf2u_31i.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2j_38h.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2j_28h.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2j_35h.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2j_29a.10e|sf2_29b.10e|sf2_29a.bin", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2j_36a.10f|sf2_36b.10f|sf2_36a.bin", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs230 = []ROM{
	{"sf-2_30l.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"sf-2_37l.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf-2_31l.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf-2_38l.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf-2_28l.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf-2_35l.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"sf2j_29a.10e|sf2_29b.10e|sf2_29a.bin", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"sf2j_36a.10f|sf2_36b.10f|sf2_36a.bin", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs231 = []ROM{
	{"17_30.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"17_37.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"sf2u_31b.12e|sf2e_31b.12e|sf2j_31a.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"sf2u_38b.12f|sf2e_38b.12f|sf2j_38a.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"sf2u_28b.9e|sf2_28b.9e|sf2j_28a.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"sf2u_35b.9f|sf2_35b.9f|sf2j_35a.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"17_29.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"17_36.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs232 = []ROM{
	{"sf2_06.bin|sf2-5m.4a|sf2_06.8a|1b_yf082.bin", 0x80000, "gfx", 0x0, 8, 2, false},
	{"sf2_08.bin|sf2-7m.6a|sf2_08.10a|1d_yf028.bin", 0x80000, "gfx", 0x2, 8, 2, false},
	{"sf2_05.bin|sf2-1m.3a|sf2_05.7a|1a_yf087.bin", 0x80000, "gfx", 0x4, 8, 2, false},
	{"sf2_07.bin|sf2-3m.5a|sf2_07.9a|1c_yf088.bin", 0x80000, "gfx", 0x6, 8, 2, false},
	{"sf2_15.bin|sf2-6m.4c|sf2_15.8c|1f_yf085.bin", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"sf2_17.bin|sf2-8m.6c|sf2_17.10c|1h_yf115.bin", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"sf2_14.bin|sf2-2m.3c|sf2_14.7c|1e_yf111.bin", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"sf2_16.bin|sf2-4m.5c|sf2_16.9c|1g_yf002.bin", 0x80000, "gfx", 0x200006, 8, 2, false},
	{"sf2_25.bin|sf2-13m.4d|sf2_25.8d|1j_yf117.bin", 0x80000, "gfx", 0x400000, 8, 2, false},
	{"sf2_27.bin|sf2-15m.6d|sf2_27.10d|1l_ye040.bin", 0x80000, "gfx", 0x400002, 8, 2, false},
	{"sf2_24.bin|sf2-9m.3d|sf2_24.7d|1i_yf038.bin", 0x80000, "gfx", 0x400004, 8, 2, false},
	{"sf2_26.bin|sf2-11m.5d|sf2_26.9d|1k_ye039.bin", 0x80000, "gfx", 0x400006, 8, 2, false},
}

var cpsROMs233 = []ROM{
	{"31.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"38.bin", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"30.bin|sf2e_31b.12e|sf2u_31b.12e|sf2j_31a.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"37.bin|sf2e_38b.12f|sf2u_38b.12f|sf2j_38a.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"28.bin|sf2_28b.9e|sf2u_28b.9e|sf2j_28a.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"35.bin|sf2_35b.9f|sf2u_35b.9f|sf2j_35a.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"29.bin|sf2_29b.10e|sf2_29a.bin|sf2j_29a.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"36.bin|sf2_36b.10f|sf2_36a.bin|sf2j_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs234 = []ROM{
	{"rte_30a.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"rte_35a.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"rte_31a.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"rte_36a.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"rt_28a.9f|rt_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"rt_33a.9h|rt_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"rte_29a.10f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"rte_34a.10h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs235 = []ROM{
	{"rt-5m.7a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"rt-7m.9a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"rt-1m.3a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"rt-3m.5a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"rt-6m.8a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"rt-8m.10a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"rt-2m.4a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"rt-4m.6a", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs236 = []ROM{
	{"rt_9.12b|rt_23.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs237 = []ROM{
	{"rt_18.11c|rt_30.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"rt_19.12c|rt_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs238 = []ROM{
	{"rte_30.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"rte_35.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"rte_31.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"rte_36.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"rte_28.9f|rt_28a.9f|rt_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"rte_33.9h|rt_33a.9h|rt_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"rte_29.10f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"rte_34.10h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs239 = []ROM{
	{"rt_9.12b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs240 = []ROM{
	{"rt_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"rt_19.12c|rt_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs241 = []ROM{
	{"rtu_30a.11f|3wonders.30", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"rtu_35a.11h|3wonders.35", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"rtu_31a.12f|3wonders.31", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"rtu_36a.12h|3wonders.36", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"rt_28a.9f|rt_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"rt_33a.9h|rt_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"rtu_29a.10f|3wonders.29", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"rtu_34a.10h|3wonders.34", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs242 = []ROM{
	{"rtj_36.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"rtj_42.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"rtj_37.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"rtj_43.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"rt_34.10f|rt_28a.9f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"rt_40.10h|rt_33a.9h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"rtj_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"rtj_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs243 = []ROM{
	{"rt_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"rt_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"rt_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"rt_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"rt_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"rt_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"rt_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"rt_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"rt_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"rt_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"rt_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"rt_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"rt_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"rt_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"rt_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"rt_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
	{"rt_11.7b", 0x20000, "gfx", 0x200000, 8, 1, false},
	{"rt_03.7a", 0x20000, "gfx", 0x200001, 8, 1, false},
	{"rt_15.11b", 0x20000, "gfx", 0x200002, 8, 1, false},
	{"rt_07.11a", 0x20000, "gfx", 0x200003, 8, 1, false},
	{"rt_26.8e", 0x20000, "gfx", 0x200004, 8, 1, false},
	{"rt_19.8c", 0x20000, "gfx", 0x200005, 8, 1, false},
	{"rt_28.10e", 0x20000, "gfx", 0x200006, 8, 1, false},
	{"rt_21.10c", 0x20000, "gfx", 0x200007, 8, 1, false},
	{"rt_12.8b", 0x20000, "gfx", 0x300000, 8, 1, false},
	{"rt_04.8a", 0x20000, "gfx", 0x300001, 8, 1, false},
	{"rt_16.12b", 0x20000, "gfx", 0x300002, 8, 1, false},
	{"rt_08.12a", 0x20000, "gfx", 0x300003, 8, 1, false},
	{"rt_27.9e", 0x20000, "gfx", 0x300004, 8, 1, false},
	{"rt_20.9c", 0x20000, "gfx", 0x300005, 8, 1, false},
	{"rt_29.11e", 0x20000, "gfx", 0x300006, 8, 1, false},
	{"rt_22.11c", 0x20000, "gfx", 0x300007, 8, 1, false},
}

var cpsROMs244 = []ROM{
	{"rt_23.13b|rt_9.12b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs245 = []ROM{
	{"rt_30.12c|rt_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"rt_31.13c|rt_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs246 = []ROM{
	{"22.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"26.bin", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"23.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"27.bin", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"rt_28a.9f|rt_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"rt_33a.9h|rt_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"rte_29a.10f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"rte_34a.10h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs247 = []ROM{
	{"16.bin", 0x40000, "gfx", 0x0, 8, 1, false},
	{"6.bin", 0x40000, "gfx", 0x1, 8, 1, false},
	{"18.bin", 0x40000, "gfx", 0x2, 8, 1, false},
	{"8.bin", 0x40000, "gfx", 0x3, 8, 1, false},
	{"12.bin", 0x40000, "gfx", 0x4, 8, 1, false},
	{"2.bin", 0x40000, "gfx", 0x5, 8, 1, false},
	{"14.bin", 0x40000, "gfx", 0x6, 8, 1, false},
	{"4.bin", 0x40000, "gfx", 0x7, 8, 1, false},
	{"17.bin", 0x40000, "gfx", 0x200000, 8, 1, false},
	{"7.bin", 0x40000, "gfx", 0x200001, 8, 1, false},
	{"19.bin", 0x40000, "gfx", 0x200002, 8, 1, false},
	{"9.bin", 0x40000, "gfx", 0x200003, 8, 1, false},
	{"13.bin", 0x40000, "gfx", 0x200004, 8, 1, false},
	{"3.bin", 0x40000, "gfx", 0x200005, 8, 1, false},
	{"15.bin", 0x40000, "gfx", 0x200006, 8, 1, false},
	{"5.bin", 0x40000, "gfx", 0x200007, 8, 1, false},
}

var cpsROMs248 = []ROM{
	{"kde_30a.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"kde_37a.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"kde_31a.12e|kd31.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"kde_38a.12f|kd38.bin", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"kd_28.9e|kde_28.9e|kdu_28.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"kd_35.9f|kde_35.9f|kdu_35.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"kd_29.10e|kdu_29.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"kd_36a.10f|kdu_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs249 = []ROM{
	{"kd-5m.4a|kd_06.8a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"kd-7m.6a|kd_08.10a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"kd-1m.3a|kd_05.7a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"kd-3m.5a|kd_07.9a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"kd-6m.4c|kd_15.8c", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"kd-8m.6c|kd_17.10c", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"kd-2m.3c|kd_14.7c", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"kd-4m.5c|kd_16.9c", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs250 = []ROM{
	{"kd_9.12a|kd_09.12a|kd09.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs251 = []ROM{
	{"kd_18.11c|kd_18.18|kd18.bin", 0x20000, "oki", 0x0, 0, 0, false},
	{"kd_19.12c|kd_19.19|kd19.bin", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs252 = []ROM{
	{"kde_30.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"kde_37.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"kde_31.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"kde_38.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"kde_28.9e|kdu_28.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"kde_35.9f|kdu_35.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"kde_29.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"kde_36.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs253 = []ROM{
	{"kd_9.12a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs254 = []ROM{
	{"kd_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"kd_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs255 = []ROM{
	{"kde_30.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"kde_37.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"kde_31.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"kde_38.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"kd_28.9e|kde_28.9e|kdu_28.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"kd_35.9f|kde_35.9f|kdu_35.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"kd_29.10e|kdu_29.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"kd_36.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs256 = []ROM{
	{"kdu_30b.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"kdu_37b.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"kdu_31b.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"kdu_38b.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"kdu_28.9e|kde_28.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"kdu_35.9f|kde_35.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"kdu_29.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"kdu_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs257 = []ROM{
	{"kd_09.12a|kd09.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs258 = []ROM{
	{"kdj_30a.11e|kd30.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"kdj_37a.11f|kd37.bin", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"kdj_31a.12e|kd31.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"kdj_38a.12f|kd38.bin", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"kd_33.6f|kd33.bin", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs259 = []ROM{
	{"kd_06.8a|kd-5m.4a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"kd_08.10a|kd-7m.6a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"kd_05.7a|kd-1m.3a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"kd_07.9a|kd-3m.5a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"kd_15.8c|kd-6m.4c", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"kd_17.10c|kd-8m.6c", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"kd_14.7c|kd-2m.3c", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"kd_16.9c|kd-4m.5c", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs260 = []ROM{
	{"kd_18.11c|kd18.bin|kd_18.18", 0x20000, "oki", 0x0, 0, 0, false},
	{"kd_19.12c|kd19.bin|kd_19.19", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs261 = []ROM{
	{"kdj_36a.12f|kd30.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"kdj_42a.12h|kd37.bin", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"kdj_37a.13f|kd31.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"kdj_43a.13h|kd38.bin", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"kd_34.10f|kde_28.9e|kdu_28.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"kd_40.10h|kde_35.9f|kdu_35.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"kd_35.11f|kdu_29.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"kd_41a.11h|kdu_36a.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs262 = []ROM{
	{"kd_9.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"kd_1.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"kd_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"kd_5.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"kd_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"kd_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"kd_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"kd_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"kd_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"kd_2.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"kd_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"kd_6.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"kd_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"kd_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"kd_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"kd_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
	{"kd_11.7b", 0x20000, "gfx", 0x200000, 8, 1, false},
	{"kd_3.7a", 0x20000, "gfx", 0x200001, 8, 1, false},
	{"kd_15.11b", 0x20000, "gfx", 0x200002, 8, 1, false},
	{"kd_7.11a", 0x20000, "gfx", 0x200003, 8, 1, false},
	{"kd_26.8e", 0x20000, "gfx", 0x200004, 8, 1, false},
	{"kd_19.8c", 0x20000, "gfx", 0x200005, 8, 1, false},
	{"kd_28.10e", 0x20000, "gfx", 0x200006, 8, 1, false},
	{"kd_21.10c", 0x20000, "gfx", 0x200007, 8, 1, false},
	{"kd_12.8b", 0x20000, "gfx", 0x300000, 8, 1, false},
	{"kd_4.8a", 0x20000, "gfx", 0x300001, 8, 1, false},
	{"kd_16.12b", 0x20000, "gfx", 0x300002, 8, 1, false},
	{"kd_8.12a", 0x20000, "gfx", 0x300003, 8, 1, false},
	{"kd_27.9e", 0x20000, "gfx", 0x300004, 8, 1, false},
	{"kd_20.9c", 0x20000, "gfx", 0x300005, 8, 1, false},
	{"kd_29.11e", 0x20000, "gfx", 0x300006, 8, 1, false},
	{"kd_22.11c", 0x20000, "gfx", 0x300007, 8, 1, false},
}

var cpsROMs263 = []ROM{
	{"kd_23.13b|kd_09.12a|kd09.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs264 = []ROM{
	{"kd_30.12c|kd_18.18|kd18.bin", 0x20000, "oki", 0x0, 0, 0, false},
	{"kd_31.13c|kd_19.19|kd19.bin", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs265 = []ROM{
	{"cce_23f.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"cc_22f.7f|ccj_22f.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"cc_24f.9e|ccj_24f.9e", 0x20000, "maincpu", 0x100000, 2, 1, false},
	{"cc_28f.9f|ccj_28f.9f", 0x20000, "maincpu", 0x100001, 2, 1, false},
}

var cpsROMs266 = []ROM{
	{"cc-5m.3a|cc_01.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"cc-7m.5a|cc_02.4a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"cc-1m.4a|cc_03.5a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"cc-3m.6a|cc_04.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"cc-6m.7a|cc_05.7a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"cc-8m.9a|cc_06.8a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"cc-2m.8a|cc_07.9a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"cc-4m.10a|cc_08.10a", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs267 = []ROM{
	{"cc_09.11a|ccu_09.11a|ccj_09.12a|l.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs268 = []ROM{
	{"cc_18.11c|ccu_18.11c|ccj_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"cc_19.12c|ccu_19.12c|ccj_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs269 = []ROM{
	{"cce_23d.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"cc_22d.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"cc_24d.9e", 0x20000, "maincpu", 0x100000, 2, 1, false},
	{"cc_28d.9f", 0x20000, "maincpu", 0x100001, 2, 1, false},
}

var cpsROMs270 = []ROM{
	{"ccu_23b.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ccu_22c.7f|ccj_22c.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ccu_24b.9e|ccj_24b.9e", 0x20000, "maincpu", 0x100000, 2, 1, false},
	{"ccu_28b.9f|ccj_28b.9f", 0x20000, "maincpu", 0x100001, 2, 1, false},
}

var cpsROMs271 = []ROM{
	{"ccu_09.11a|cc_09.11a|ccj_09.12a|l.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs272 = []ROM{
	{"ccu_18.11c|cc_18.11c|ccj_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"ccu_19.12c|cc_19.12c|ccj_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs273 = []ROM{
	{"ccj_23f.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ccj_22f.7f|cc_22f.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ccj_24f.9e|cc_24f.9e", 0x20000, "maincpu", 0x100000, 2, 1, false},
	{"ccj_28f.9f|cc_28f.9f", 0x20000, "maincpu", 0x100001, 2, 1, false},
}

var cpsROMs274 = []ROM{
	{"cc_01.3a|cc-5m.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"cc_02.4a|cc-7m.5a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"cc_03.5a|cc-1m.4a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"cc_04.6a|cc-3m.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"cc_05.7a|cc-6m.7a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"cc_06.8a|cc-8m.9a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"cc_07.9a|cc-2m.8a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"cc_08.10a|cc-4m.10a", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs275 = []ROM{
	{"ccj_09.12a|cc_09.11a|ccu_09.11a|l.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs276 = []ROM{
	{"ccj_18.11c|cc_18.11c|ccu_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"ccj_19.12c|cc_19.12c|ccu_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs277 = []ROM{
	{"ccj_23b.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ccj_22c.7f|ccu_22c.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ccj_24b.9e|ccu_24b.9e", 0x20000, "maincpu", 0x100000, 2, 1, false},
	{"ccj_28b.9f|ccu_28b.9f", 0x20000, "maincpu", 0x100001, 2, 1, false},
}

var cpsROMs278 = []ROM{
	{"kr_23e.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"kr_22.7f|kr_22.rom", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs279 = []ROM{
	{"kr-5m.3a|kr_gfx1.rom", 0x80000, "gfx", 0x0, 8, 2, false},
	{"kr-7m.5a|kr_gfx3.rom", 0x80000, "gfx", 0x2, 8, 2, false},
	{"kr-1m.4a|kr_gfx2.rom", 0x80000, "gfx", 0x4, 8, 2, false},
	{"kr-3m.6a|kr_gfx4.rom", 0x80000, "gfx", 0x6, 8, 2, false},
	{"kr-6m.7a|kr_gfx5.rom", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"kr-8m.9a|kr_gfx7.rom", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"kr-2m.8a|kr_gfx6.rom", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"kr-4m.10a|kr_gfx8.rom", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs280 = []ROM{
	{"kr_09.11a|kr_09.rom", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs281 = []ROM{
	{"kr_18.11c|kr_18.rom", 0x20000, "oki", 0x0, 0, 0, false},
	{"kr_19.12c|kr_19.rom", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs282 = []ROM{
	{"kr_23u.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"kr_22.7f|kr_22.rom", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs283 = []ROM{
	{"kr_23j.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"kr_22.7f|kr_22.rom", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs284 = []ROM{
	{"kr_01.3a|kr_gfx1.rom|kr-5m.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"kr_02.4a|kr_gfx3.rom|kr-7m.5a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"kr_03.5a|kr_gfx2.rom|kr-1m.4a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"kr_04.6a|kr_gfx4.rom|kr-3m.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"kr_05.7a|kr_gfx5.rom|kr-6m.7a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"kr_06.8a|kr_gfx7.rom|kr-8m.9a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"kr_07.9a|kr_gfx6.rom|kr-2m.8a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"kr_08.10a|kr_gfx8.rom|kr-4m.10a", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs285 = []ROM{
	{"kr_09.12a|kr_09.rom|kr_09.11a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs286 = []ROM{
	{"krj_36.12f|krj30.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"krj_42.12h|krj37.bin", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"krj_37.13f|krj31.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"krj_43.13h|krj38.bin", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"kr_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"kr_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"kr_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"kr_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs287 = []ROM{
	{"kr_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"kr_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"kr_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"kr_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"kr_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"kr_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"kr_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"kr_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"kr_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"kr_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"kr_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"kr_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"kr_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"kr_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"kr_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"kr_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
	{"kr_11.7b", 0x20000, "gfx", 0x200000, 8, 1, false},
	{"kr_03.7a", 0x20000, "gfx", 0x200001, 8, 1, false},
	{"kr_15.11b", 0x20000, "gfx", 0x200002, 8, 1, false},
	{"kr_07.11a", 0x20000, "gfx", 0x200003, 8, 1, false},
	{"kr_26.8e", 0x20000, "gfx", 0x200004, 8, 1, false},
	{"kr_19.8c", 0x20000, "gfx", 0x200005, 8, 1, false},
	{"kr_28.10e", 0x20000, "gfx", 0x200006, 8, 1, false},
	{"kr_21.10c", 0x20000, "gfx", 0x200007, 8, 1, false},
	{"kr_12.8b", 0x20000, "gfx", 0x300000, 8, 1, false},
	{"kr_04.8a", 0x20000, "gfx", 0x300001, 8, 1, false},
	{"kr_16.12b", 0x20000, "gfx", 0x300002, 8, 1, false},
	{"kr_08.12a", 0x20000, "gfx", 0x300003, 8, 1, false},
	{"kr_27.9e", 0x20000, "gfx", 0x300004, 8, 1, false},
	{"kr_20.9c", 0x20000, "gfx", 0x300005, 8, 1, false},
	{"kr_29.11e", 0x20000, "gfx", 0x300006, 8, 1, false},
	{"kr_22.11c", 0x20000, "gfx", 0x300007, 8, 1, false},
}

var cpsROMs288 = []ROM{
	{"kr_23.13b|kr_09.11a|kr_09.rom", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs289 = []ROM{
	{"kr_30.12c|kr_18.11c|kr_18.rom", 0x20000, "oki", 0x0, 0, 0, false},
	{"kr_31.13c|kr_19.12c|kr_19.rom", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs290 = []ROM{
	{"s92e_23b.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"s92_22b.7f|s92-22b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"s92_21a.6f|s92_21a.bin", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs291 = []ROM{
	{"s92-1m.3a|s92_01.bin", 0x80000, "gfx", 0x0, 8, 2, false},
	{"s92-3m.5a|s92_02.bin", 0x80000, "gfx", 0x2, 8, 2, false},
	{"s92-2m.4a|s92_03.bin", 0x80000, "gfx", 0x4, 8, 2, false},
	{"s92-4m.6a|s92_04.bin", 0x80000, "gfx", 0x6, 8, 2, false},
	{"s92-5m.7a|s92_05.bin", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"s92-7m.9a|s92_06.bin", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"s92-6m.8a|s92_07.bin", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"s92-8m.10a|s92_08.bin", 0x80000, "gfx", 0x200006, 8, 2, false},
	{"s92-10m.3c|s92_10.bin", 0x80000, "gfx", 0x400000, 8, 2, false},
	{"s92-12m.5c|s92_11.bin", 0x80000, "gfx", 0x400002, 8, 2, false},
	{"s92-11m.4c|s92_12.bin", 0x80000, "gfx", 0x400004, 8, 2, false},
	{"s92-13m.6c|s92_13.bin", 0x80000, "gfx", 0x400006, 8, 2, false},
}

var cpsROMs292 = []ROM{
	{"s92_09.11a|s92_09.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs293 = []ROM{
	{"s92_18.11c|s92_18.bin", 0x20000, "oki", 0x0, 0, 0, false},
	{"s92_19.12c|s92_19.bin", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs294 = []ROM{
	{"s92e_23a.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"s92_22a.7f|sf2ce.22|sf2ca_22-c.bin", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"s92_21a.6f|s92_21a.bin", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs295 = []ROM{
	{"s92e_23c.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"s92_22c.7f|s92-22c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"s92_21a.6f|s92_21a.bin", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs296 = []ROM{
	{"s92u_23a.8f|s92u-23a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"s92_22a.7f|sf2ce.22|sf2ca_22-c.bin", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"s92_21a.6f|s92_21a.bin", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs297 = []ROM{
	{"s92u_23b.8f|s92-23b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"s92_22b.7f|s92-22b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"s92_21a.6f|s92_21a.bin", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs298 = []ROM{
	{"s92u_23c.8f|s92-23c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"s92_22c.7f|s92-22c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"s92_21a.6f|s92_21a.bin", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs299 = []ROM{
	{"s92t_23a.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"s92_22a.7f|sf2ce.22|sf2ca_22-c.bin", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"s92_21a.6f|s92_21a.bin", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs300 = []ROM{
	{"s92j_23a.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"s92j_22a.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"s92_21a.6f|s92_21a.bin", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs301 = []ROM{
	{"s92_01.3a|s92-1m.3a|s92_01.bin", 0x80000, "gfx", 0x0, 8, 2, false},
	{"s92_02.4a|s92-3m.5a|s92_02.bin", 0x80000, "gfx", 0x2, 8, 2, false},
	{"s92_03.5a|s92-2m.4a|s92_03.bin", 0x80000, "gfx", 0x4, 8, 2, false},
	{"s92_04.6a|s92-4m.6a|s92_04.bin", 0x80000, "gfx", 0x6, 8, 2, false},
	{"s92_05.7a|s92-5m.7a|s92_05.bin", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"s92_06.8a|s92-7m.9a|s92_06.bin", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"s92_07.9a|s92-6m.8a|s92_07.bin", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"s92_08.10a|s92-8m.10a|s92_08.bin", 0x80000, "gfx", 0x200006, 8, 2, false},
	{"s92_10.3c|s92-10m.3c|s92_10.bin", 0x80000, "gfx", 0x400000, 8, 2, false},
	{"s92_11.4c|s92-12m.5c|s92_11.bin", 0x80000, "gfx", 0x400002, 8, 2, false},
	{"s92_12.5c|s92-11m.4c|s92_12.bin", 0x80000, "gfx", 0x400004, 8, 2, false},
	{"s92_13.6c|s92-13m.6c|s92_13.bin", 0x80000, "gfx", 0x400006, 8, 2, false},
}

var cpsROMs302 = []ROM{
	{"s92_09.12a|s92_09.11a|s92_09.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs303 = []ROM{
	{"s92j_23b.8f|s92j_23b.bin", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"s92j_22b.7f|s92j_22b.bin", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"s92_21a.6f|s92_21a.bin", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs304 = []ROM{
	{"s92j_23c.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"s92j_22c.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"s92j_21a.6f|s92_21a.6f|s92_21a.bin", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs305 = []ROM{
	{"27.12e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"31.12f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"24.9e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"28.9f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"25.10e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"29.10f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"26.11e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"30.11f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
	{"s92_21a.5f|s92_21a.6f|s92_21a.bin", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs306 = []ROM{
	{"s92_01.bin|s92-1m.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"s92_02.bin|s92-3m.5a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"s92_03.bin|s92-2m.4a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"s92_04.bin|s92-4m.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"s92_05.bin|s92-5m.7a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"s92_06.bin|s92-7m.9a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"s92_07.bin|s92-6m.8a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"s92_08.bin|s92-8m.10a", 0x80000, "gfx", 0x200006, 8, 2, false},
	{"s92_10.bin|s92-10m.3c", 0x80000, "gfx", 0x400000, 8, 2, false},
	{"s92_11.bin|s92-12m.5c", 0x80000, "gfx", 0x400002, 8, 2, false},
	{"s92_12.bin|s92-11m.4c", 0x80000, "gfx", 0x400004, 8, 2, false},
	{"s92_13.bin|s92-13m.6c", 0x80000, "gfx", 0x400006, 8, 2, false},
}

var cpsROMs307 = []ROM{
	{"s92_09.bin|s92_09.11a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs308 = []ROM{
	{"s92_18.bin|s92_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"s92_19.bin|s92_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs309 = []ROM{
	{"sf2_ce_rb.23", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sf2_ce_rb.22", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"s92_21a.bin|s92_21a.6f", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs310 = []ROM{
	{"sf2red.23", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sf2red.22", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sf2red.21", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs311 = []ROM{
	{"sf2v004.23", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sf2v004.22", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sf2red.21", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs312 = []ROM{
	{"sf2ca_23-c.bin", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sf2ca_22-c.bin|s92_22a.7f|sf2ce.22", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sf2ca_21-c.bin", 0x40000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs313 = []ROM{
	{"23-c.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"22-c.7f|s92_22a.7f|sf2ce.22|sf2ca_22-c.bin", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"21-c.6f", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs314 = []ROM{
	{"sf2ca-23.bin", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sf2ca-22.bin", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sf2ca-21.bin", 0x40000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs315 = []ROM{
	{"q5_36.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"q5_42.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"q5_37.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"q5_43.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"q5_34.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"q5_40.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"q5_35.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"q5_41.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs316 = []ROM{
	{"q5_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"q5_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"q5_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"q5_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"q5_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"q5_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"q5_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"q5_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"q5_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"q5_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"q5_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"q5_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"q5_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"q5_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"q5_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"q5_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs317 = []ROM{
	{"q5_23.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs318 = []ROM{
	{"q5_30.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"q5_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs319 = []ROM{
	{"q5 - 34_90629b.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"q5 - 33_90629b.6f", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs320 = []ROM{
	{"q5 - 06_90629b.8a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"q5 - 08_90629b.10a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"q5 - 05_90629b.7a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"q5 - 07_90629b.9a", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs321 = []ROM{
	{"q5 - 09_90629b.12a|q5_23.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs322 = []ROM{
	{"q5 - 18_90629b.11c|q5_30.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"q5 - 19_90629b.12c|q5_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs323 = []ROM{
	{"q5 - 23_91634b.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"q5 - 22_91634b.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs324 = []ROM{
	{"q5 - 01_91634b.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"q5 - 02_91634b.4a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"q5 - 03_91634b.5a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"q5 - 04_91634b.6a", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs325 = []ROM{
	{"q5 - 09_91634b.12a|q5_23.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs326 = []ROM{
	{"q5 - 18_91634b.11c|q5_30.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"q5 - 19_91634b.12c|q5_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs327 = []ROM{
	{"vae_30b.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"vae_35b.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"vae_31b.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"vae_36b.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"vae_28b.9f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"vae_33b.9h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"vae_29b.10f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"vae_34b.10h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs328 = []ROM{
	{"va-5m.7a|va-5m.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"va-7m.9a|va-7m.5a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"va-1m.3a|va-1m.4a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"va-3m.5a|va-3m.6a", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs329 = []ROM{
	{"va_09.12b|va_09.11a|va_23.13c", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs330 = []ROM{
	{"va_18.11c|va_30.12e", 0x20000, "oki", 0x0, 0, 0, false},
	{"va_19.12c|va_31.13e", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs331 = []ROM{
	{"vae_30a.11f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"vae_35a.11h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"vae_31a.12f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"vae_36a.12h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"vae_28a.9f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"vae_33a.9h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"vae_29a.10f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"vae_34a.10h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs332 = []ROM{
	{"vau_23a.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vau_22a.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs333 = []ROM{
	{"va-5m.3a|va-5m.7a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"va-7m.5a|va-7m.9a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"va-1m.4a|va-1m.3a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"va-3m.6a|va-3m.5a", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs334 = []ROM{
	{"va_09.11a|va_09.12b|va_23.13c", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs335 = []ROM{
	{"vaj_36b.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"vaj_42b.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"vaj_37b.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"vaj_43b.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"vaj_34b.10f", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"vaj_40b.10h", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"vaj_35b.11f", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"vaj_41b.11h", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs336 = []ROM{
	{"va_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"va_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"va_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"va_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"va_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"va_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"va_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"va_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"va_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"va_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"va_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"va_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"va_25.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"va_18.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"va_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"va_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs337 = []ROM{
	{"va_23.13c|va_09.12b|va_09.11a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs338 = []ROM{
	{"va_30.12e|va_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"va_31.13e|va_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs339 = []ROM{
	{"vaj_23b.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vaj_22b.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs340 = []ROM{
	{"va_01.3a|va-5m.7a|va-5m.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"va_02.4a|va-7m.9a|va-7m.5a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"va_03.5a|va-1m.3a|va-1m.4a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"va_04.6a|va-3m.5a|va-3m.6a", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs341 = []ROM{
	{"va_09.12a|va_09.12b|va_09.11a|va_23.13c", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs342 = []ROM{
	{"qdu_36a.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"qdu_42a.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"qdu_37a.13f", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"qdu_43a.13h", 0x20000, "maincpu", 0x40001, 2, 1, false},
}

var cpsROMs343 = []ROM{
	{"qd_09.4b|qdu_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"qd_01.4a|qdu_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"qd_13.9b|qdu_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"qd_05.9a|qdu_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"qd_24.5e|qdu_24.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"qd_17.5c|qdu_17.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"qd_38.8h|qdu_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"qd_32.8f|qdu_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
}

var cpsROMs344 = []ROM{
	{"qd_23.13b|qdu_23.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs345 = []ROM{
	{"qdu_30.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"qdu_31.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs346 = []ROM{
	{"qad_23a.8f|qad23a.bin", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"qad_22a.7f|qad22a.bin", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs347 = []ROM{
	{"qad_01.3a|qad01.bin", 0x80000, "gfx", 0x0, 8, 2, false},
	{"qad_02.4a|qad02.bin", 0x80000, "gfx", 0x2, 8, 2, false},
	{"qad_03.5a|qad03.bin", 0x80000, "gfx", 0x4, 8, 2, false},
	{"qad_04.6a|qad04.bin", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs348 = []ROM{
	{"qad_09.12a|qad09.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs349 = []ROM{
	{"qad_18.11c|qad18.bin", 0x20000, "oki", 0x0, 0, 0, false},
	{"qad_19.12c|qad19.bin", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs350 = []ROM{
	{"tk2e_23c.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"tk2e_22c.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs351 = []ROM{
	{"tk2-1m.3a|tk2_gfx1.rom", 0x80000, "gfx", 0x0, 8, 2, false},
	{"tk2-3m.5a|tk2_gfx3.rom", 0x80000, "gfx", 0x2, 8, 2, false},
	{"tk2-2m.4a|tk2_gfx2.rom", 0x80000, "gfx", 0x4, 8, 2, false},
	{"tk2-4m.6a|tk2_gfx4.rom", 0x80000, "gfx", 0x6, 8, 2, false},
	{"tk2-5m.7a|tk2_gfx5.rom", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"tk2-7m.9a|tk2_gfx7.rom", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"tk2-6m.8a|tk2_gfx6.rom", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"tk2-8m.10a|tk2_gfx8.rom", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs352 = []ROM{
	{"tk2_qa.5k|tk2_qa.rom", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs353 = []ROM{
	{"tk2-q1.1k|tk2_q1.rom", 0x80000, "qsound", 0x0, 0, 0, false},
	{"tk2-q2.2k|tk2_q2.rom", 0x80000, "qsound", 0x80000, 0, 0, false},
	{"tk2-q3.3k|tk2_q3.rom", 0x80000, "qsound", 0x100000, 0, 0, false},
	{"tk2-q4.4k|tk2_q4.rom", 0x80000, "qsound", 0x180000, 0, 0, false},
}

var cpsROMs354 = []ROM{
	{"tk2e_23b.8f|tk2e_23b.rom", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"tk2e_22b.7f|tk2e_22b.rom", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs355 = []ROM{
	{"tk2u_23c.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"tk2u_22c.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs356 = []ROM{
	{"tk2a_23c.8f|tk2a_23b.rom", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"tk2a_22c.7f|tk2a_22b.rom", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs357 = []ROM{
	{"tk2j_23c.8f|tk2j23c.bin", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"tk2j_22c.7f|tk2j22c.bin", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs358 = []ROM{
	{"tk2_01.3a|tk2_gfx1.rom|tk2-1m.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"tk2_02.4a|tk2_gfx3.rom|tk2-3m.5a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"tk2_03.5a|tk2_gfx2.rom|tk2-2m.4a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"tk2_04.6a|tk2_gfx4.rom|tk2-4m.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"tk2_05.7a|tk205.bin", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"tk2_06.8a|tk206.bin", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"tk2_07.9a|tk207.bin", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"tk2_08.10a|tk208.bin", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs359 = []ROM{
	{"s2te_23.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"s2te_22.7f|s2tu_22.7f|s2tj_22.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"s2te_21.6f|s2tu_21.6f|s2tj_21.6f", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs360 = []ROM{
	{"s92-1m.3a|s92_01.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"s92-3m.5a|s92_02.4a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"s92-2m.4a|s92_03.5a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"s92-4m.6a|s92_04.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"s92-5m.7a|s92_05.7a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"s92-7m.9a|s92_06.8a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"s92-6m.8a|s92_07.9a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"s92-8m.10a|s92_08.10a", 0x80000, "gfx", 0x200006, 8, 2, false},
	{"s92-10m.3c", 0x80000, "gfx", 0x400000, 8, 2, false},
	{"s92-12m.5c", 0x80000, "gfx", 0x400002, 8, 2, false},
	{"s92-11m.4c", 0x80000, "gfx", 0x400004, 8, 2, false},
	{"s92-13m.6c", 0x80000, "gfx", 0x400006, 8, 2, false},
}

var cpsROMs361 = []ROM{
	{"s92_09.11a|s92_09.12a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs362 = []ROM{
	{"s92_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"s92_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs363 = []ROM{
	{"s2tu_23.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"s2tu_22.7f|s2te_22.7f|s2tj_22.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"s2tu_21.6f|s2te_21.6f|s2tj_21.6f", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs364 = []ROM{
	{"s2tj_23.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"s2tj_22.7f|s2te_22.7f|s2tu_22.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"s2tj_21.6f|s2te_21.6f|s2tu_21.6f", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs365 = []ROM{
	{"s92_01.3a|s92-1m.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"s92_02.4a|s92-3m.5a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"s92_03.5a|s92-2m.4a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"s92_04.6a|s92-4m.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"s92_05.7a|s92-5m.7a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"s92_06.8a|s92-7m.9a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"s92_07.9a|s92-6m.8a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"s92_08.10a|s92-8m.10a", 0x80000, "gfx", 0x200006, 8, 2, false},
	{"s2t_10.3c", 0x80000, "gfx", 0x400000, 8, 2, false},
	{"s2t_11.4c", 0x80000, "gfx", 0x400002, 8, 2, false},
	{"s2t_12.5c", 0x80000, "gfx", 0x400004, 8, 2, false},
	{"s2t_13.6c", 0x80000, "gfx", 0x400006, 8, 2, false},
}

var cpsROMs366 = []ROM{
	{"s92_09.12a|s92_09.11a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs367 = []ROM{
	{"cde_23a.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"cde_22a.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"cde_21a.6f|cdu_21a.6f|cde_21a.rom", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs368 = []ROM{
	{"cd-1m.3a|cd_gfx01.rom", 0x80000, "gfx", 0x0, 8, 2, false},
	{"cd-3m.5a|cd_gfx03.rom", 0x80000, "gfx", 0x2, 8, 2, false},
	{"cd-2m.4a|cd_gfx02.rom", 0x80000, "gfx", 0x4, 8, 2, false},
	{"cd-4m.6a|cd_gfx04.rom", 0x80000, "gfx", 0x6, 8, 2, false},
	{"cd-5m.7a|cd_gfx05.rom", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"cd-7m.9a|cd_gfx07.rom", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"cd-6m.8a|cd_gfx06.rom", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"cd-8m.10a|cd_gfx08.rom", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs369 = []ROM{
	{"cd_q.5k|cd_q.rom", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs370 = []ROM{
	{"cd-q1.1k|cd_q1.rom", 0x80000, "qsound", 0x0, 0, 0, false},
	{"cd-q2.2k|cd_q2.rom", 0x80000, "qsound", 0x80000, 0, 0, false},
	{"cd-q3.3k|cd_q3.rom", 0x80000, "qsound", 0x100000, 0, 0, false},
	{"cd-q4.4k|cd_q4.rom", 0x80000, "qsound", 0x180000, 0, 0, false},
}

var cpsROMs371 = []ROM{
	{"cdu_23a.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"cdu_22a.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"cdu_21a.6f|cde_21a.6f|cde_21a.rom", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs372 = []ROM{
	{"cdt_23.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"cdt_22.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"cdt_21.6f", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs373 = []ROM{
	{"cdj_23a.8f|cdj-23a.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"cdj_22a.7f|cdj-22a.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"cdj_21a.6f|cde_21a.rom|cde_21a.6f|cdu_21a.6f", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs374 = []ROM{
	{"cd_01.3a|cd_gfx01.rom|cd-1m.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"cd_02.4a|cd_gfx03.rom|cd-3m.5a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"cd_03.5a|cd_gfx02.rom|cd-2m.4a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"cd_04.6a|cd_gfx04.rom|cd-4m.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"cd_05.7a|cd_gfx05.rom|cd-5m.7a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"cd_06.8a|cd_gfx07.rom|cd-7m.9a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"cd_07.9a|cd_gfx06.rom|cd-6m.8a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"cd_08.10a|cd_gfx08.rom|cd-8m.10a", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs375 = []ROM{
	{"pse_26.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"pse_30.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"pse_27.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"pse_31.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"pse_24.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"pse_28.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"pse_25.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"pse_29.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
	{"ps_21.6f|ps_21.rom", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs376 = []ROM{
	{"ps-1m.3a|ps_gfx1.rom", 0x80000, "gfx", 0x0, 8, 2, false},
	{"ps-3m.5a|ps_gfx3.rom", 0x80000, "gfx", 0x2, 8, 2, false},
	{"ps-2m.4a|ps_gfx2.rom", 0x80000, "gfx", 0x4, 8, 2, false},
	{"ps-4m.6a|ps_gfx4.rom", 0x80000, "gfx", 0x6, 8, 2, false},
	{"ps-5m.7a|ps_gfx5.rom", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"ps-7m.9a|ps_gfx7.rom", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"ps-6m.8a|ps_gfx6.rom", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"ps-8m.10a|ps_gfx8.rom", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs377 = []ROM{
	{"ps_q.5k|ps_q.rom", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs378 = []ROM{
	{"ps-q1.1k|ps_q1.rom", 0x80000, "qsound", 0x0, 0, 0, false},
	{"ps-q2.2k|ps_q2.rom", 0x80000, "qsound", 0x80000, 0, 0, false},
	{"ps-q3.3k|ps_q3.rom", 0x80000, "qsound", 0x100000, 0, 0, false},
	{"ps-q4.4k|ps_q4.rom", 0x80000, "qsound", 0x180000, 0, 0, false},
}

var cpsROMs379 = []ROM{
	{"psu_26.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"psu_30.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"psu_27.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"psu_31.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"psu_24.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"psu_28.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"psu_25.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"psu_29.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
	{"ps_21.6f|ps_21.rom", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs380 = []ROM{
	{"psh_26.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"psh_30.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"psh_27.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"psh_31.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"psh_24.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"psh_28.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"psh_25.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"psh_29.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
	{"ps_21.6f|ps_21.rom", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs381 = []ROM{
	{"psj_23.8f|psj23.bin", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"psj_22.7f|psj22.bin", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"psj_21.6f|ps_21.rom|ps_21.6f", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs382 = []ROM{
	{"ps_01.3a|ps_gfx1.rom|ps-1m.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"ps_02.4a|ps_gfx3.rom|ps-3m.5a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"ps_03.5a|ps_gfx2.rom|ps-2m.4a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"ps_04.6a|ps_gfx4.rom|ps-4m.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"ps_05.7a|ps_gfx5.rom|ps-5m.7a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"ps_06.8a|ps_gfx7.rom|ps-7m.9a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"ps_07.9a|ps_gfx6.rom|ps-6m.8a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"ps_08.10a|ps_gfx8.rom|ps-8m.10a", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs383 = []ROM{
	{"mbe_23e.8f|mbe_23e.rom", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mbe_24b.9e|mbe_24b.rom", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"mbe_28b.9f|mbe_28b.rom", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"mbe_25b.10e|mbe_25b.rom", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"mbe_29b.10f|mbe_29b.rom", 0x20000, "maincpu", 0xC0001, 2, 1, false},
	{"mbe_21a.6f|mbe_21a.rom", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mbe_20a.5f|mbe_20a.rom", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs384 = []ROM{
	{"mb-1m.3a|mb_gfx01.rom", 0x80000, "gfx", 0x0, 8, 2, false},
	{"mb-3m.5a|mb_gfx03.rom", 0x80000, "gfx", 0x2, 8, 2, false},
	{"mb-2m.4a|mb_gfx02.rom", 0x80000, "gfx", 0x4, 8, 2, false},
	{"mb-4m.6a|mb_gfx04.rom", 0x80000, "gfx", 0x6, 8, 2, false},
	{"mb-5m.7a|mb_05.bin", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"mb-7m.9a|mb_07.bin", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"mb-6m.8a|mb_06.bin", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"mb-8m.10a|mb_08.bin", 0x80000, "gfx", 0x200006, 8, 2, false},
	{"mb-10m.3c|mb_10.bin", 0x80000, "gfx", 0x400000, 8, 2, false},
	{"mb-12m.5c|mb_12.bin", 0x80000, "gfx", 0x400002, 8, 2, false},
	{"mb-11m.4c|mb_11.bin", 0x80000, "gfx", 0x400004, 8, 2, false},
	{"mb-13m.6c|mb_13.bin", 0x80000, "gfx", 0x400006, 8, 2, false},
}

var cpsROMs385 = []ROM{
	{"mb_qa.5k|mb_qa.rom", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs386 = []ROM{
	{"mb-q1.1k|mb_q1.bin", 0x80000, "qsound", 0x0, 0, 0, false},
	{"mb-q2.2k|mb_q2.bin", 0x80000, "qsound", 0x80000, 0, 0, false},
	{"mb-q3.3k|mb_q3.bin", 0x80000, "qsound", 0x100000, 0, 0, false},
	{"mb-q4.4k|mb_q4.bin", 0x80000, "qsound", 0x180000, 0, 0, false},
	{"mb-q5.1m|mb_q5.bin", 0x80000, "qsound", 0x200000, 0, 0, false},
	{"mb-q6.2m|mb_q6.bin", 0x80000, "qsound", 0x280000, 0, 0, false},
	{"mb-q7.3m|mb_q7.bin", 0x80000, "qsound", 0x300000, 0, 0, false},
	{"mb-q8.4m|mb_q8.bin", 0x80000, "qsound", 0x380000, 0, 0, false},
}

var cpsROMs387 = []ROM{
	{"mbu_23e.8f|mbu-23e.rom", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mbu_24b.9e|mbe_24b.rom", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"mbu_28b.9f|mbe_28b.rom", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"mbu_25b.10e|mbe_25b.rom", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"mbu_29b.10f|mbe_29b.rom", 0x20000, "maincpu", 0xC0001, 2, 1, false},
	{"mbu_21a.6f|mbe_21a.rom", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mbu_20a.5f|mbu-20a.rom", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs388 = []ROM{
	{"mbj_23e.8f|mbj23e", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mbj_22b.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mbj_21a.6f|mbe_21a.rom", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mbj_20a.5f|mbe_20a.rom", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs389 = []ROM{
	{"mb_01.3a|mbj_01.bin", 0x80000, "gfx", 0x0, 8, 2, false},
	{"mb_02.4a|mbj_03.bin", 0x80000, "gfx", 0x2, 8, 2, false},
	{"mb_03.5a|mbj_02.bin", 0x80000, "gfx", 0x4, 8, 2, false},
	{"mb_04.6a|mbj_04.bin", 0x80000, "gfx", 0x6, 8, 2, false},
	{"mb_05.7a|mb_05.bin", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"mb_06.8a|mb_07.bin", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"mb_07.9a|mb_06.bin", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"mb_08.10a|mb_08.bin", 0x80000, "gfx", 0x200006, 8, 2, false},
	{"mb_10.3c|mb_10.bin", 0x80000, "gfx", 0x400000, 8, 2, false},
	{"mb_11.4c|mb_12.bin", 0x80000, "gfx", 0x400002, 8, 2, false},
	{"mb_12.5c|mb_11.bin", 0x80000, "gfx", 0x400004, 8, 2, false},
	{"mb_13.6c|mb_13.bin", 0x80000, "gfx", 0x400006, 8, 2, false},
}

var cpsROMs390 = []ROM{
	{"mbde_26.11e|mbd_26.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"mbde_30.11f|mbde_30.rom", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"mbde_27.12e|mbd_27.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"mbde_31.12f|mbd_31.bin", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"mbde_24.9e|mbd_24.bin", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"mbde_28.9f|mbd_28.bin", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"mbde_25.10e|mbd_25.bin", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"mbde_29.10f|mbd_29.bin", 0x20000, "maincpu", 0xC0001, 2, 1, false},
	{"mbde_21.6f|mbd_21.bin", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mbde_20.5f|mbd_20.bin", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs391 = []ROM{
	{"mb_q.5k|mb_q.bin", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs392 = []ROM{
	{"mbdj_26.11e|mbd_26.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"mbdj_30.11f|mbdj_30.bin", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"mbdj_27.12e|mbd_27.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"mbdj_31.12f|mbd_31.bin", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"mbdj_24.9e|mbd_24.bin", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"mbdj_28.9f|mbd_28.bin", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"mbdj_25.10e|mbd_25.bin", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"mbdj_29.10f|mbd_29.bin", 0x20000, "maincpu", 0xC0001, 2, 1, false},
	{"mbdj_21.6f|mbd_21.bin", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mbdj_20.5f|mbd_20.bin", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs393 = []ROM{
	{"26", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"30", 0x20000, "maincpu", 0x1, 2, 1, false},
}

var cpsROMs394 = []ROM{
	{"9", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs395 = []ROM{
	{"1", 0x80000, "gfx", 0x0, 8, 2, false},
	{"2", 0x80000, "gfx", 0x2, 8, 2, false},
	{"3", 0x80000, "gfx", 0x4, 8, 2, false},
	{"4", 0x80000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs396 = []ROM{
	{"18", 0x20000, "oki", 0x0, 0, 0, false},
	{"19", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs397 = []ROM{
	{"pnij_36.12f", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"pnij_42.12h", 0x20000, "maincpu", 0x1, 2, 1, false},
}

var cpsROMs398 = []ROM{
	{"pnij_09.4b", 0x20000, "gfx", 0x0, 8, 1, false},
	{"pnij_01.4a", 0x20000, "gfx", 0x1, 8, 1, false},
	{"pnij_13.9b", 0x20000, "gfx", 0x2, 8, 1, false},
	{"pnij_05.9a", 0x20000, "gfx", 0x3, 8, 1, false},
	{"pnij_26.5e", 0x20000, "gfx", 0x4, 8, 1, false},
	{"pnij_18.5c", 0x20000, "gfx", 0x5, 8, 1, false},
	{"pnij_38.8h", 0x20000, "gfx", 0x6, 8, 1, false},
	{"pnij_32.8f", 0x20000, "gfx", 0x7, 8, 1, false},
	{"pnij_10.5b", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"pnij_02.5a", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"pnij_14.10b", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"pnij_06.10a", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"pnij_27.7e", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"pnij_19.7c", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"pnij_39.9h", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"pnij_33.9f", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs399 = []ROM{
	{"pnij_17.13b", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs400 = []ROM{
	{"pnij_24.12c", 0x20000, "oki", 0x0, 0, 0, false},
	{"pnij_25.13c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs401 = []ROM{
	{"tn2j_30.11e", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"tn2j_37.11f", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"tn2j_31.12e", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"tn2j_38.12f", 0x20000, "maincpu", 0x40001, 2, 1, false},
	{"tn2j_28.9e", 0x20000, "maincpu", 0x80000, 2, 1, false},
	{"tn2j_35.9f", 0x20000, "maincpu", 0x80001, 2, 1, false},
	{"tn2j_29.10e", 0x20000, "maincpu", 0xC0000, 2, 1, false},
	{"tn2j_36.10f", 0x20000, "maincpu", 0xC0001, 2, 1, false},
}

var cpsROMs402 = []ROM{
	{"tn2-02m.4a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"tn2-04m.6a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"tn2-01m.3a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"tn2-03m.5a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"tn2-11m.4c", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"tn2-13m.6c", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"tn2-10m.3c", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"tn2-12m.5c", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs403 = []ROM{
	{"tn2j_09.12a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs404 = []ROM{
	{"tn2j_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"tn2j_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs405 = []ROM{
	{"rcmu_23b.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"rcmu_22b.7f|rcma_22b.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"rcmu_21a.6f|rcma_21a.6f", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs406 = []ROM{
	{"rcm_01.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"rcm_02.4a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"rcm_03.5a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"rcm_04.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"rcm_05.7a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"rcm_06.8a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"rcm_07.9a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"rcm_08.10a", 0x80000, "gfx", 0x200006, 8, 2, false},
	{"rcm_10.3c", 0x80000, "gfx", 0x400000, 8, 2, false},
	{"rcm_11.4c", 0x80000, "gfx", 0x400002, 8, 2, false},
	{"rcm_12.5c", 0x80000, "gfx", 0x400004, 8, 2, false},
	{"rcm_13.6c", 0x80000, "gfx", 0x400006, 8, 2, false},
	{"rcm_14.7c", 0x80000, "gfx", 0x600000, 8, 2, false},
	{"rcm_15.8c", 0x80000, "gfx", 0x600002, 8, 2, false},
	{"rcm_16.9c", 0x80000, "gfx", 0x600004, 8, 2, false},
	{"rcm_17.10c", 0x80000, "gfx", 0x600006, 8, 2, false},
}

var cpsROMs407 = []ROM{
	{"rcm_09.11a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs408 = []ROM{
	{"rcm_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"rcm_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs409 = []ROM{
	{"rcma_23b.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"rcma_22b.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"rcma_21a.6f", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs410 = []ROM{
	{"rcm_09.12a", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs411 = []ROM{
	{"rcm_23a.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"rcm_22a.7f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"rcm_21a.6f", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs412 = []ROM{
	{"xmqq-12f.bin", 0x20000, "maincpu", 0x0, 2, 1, false},
	{"xmqq-12h.bin", 0x20000, "maincpu", 0x1, 2, 1, false},
	{"xmqq-13f.bin", 0x20000, "maincpu", 0x40000, 2, 1, false},
	{"xmqq-13h.bin", 0x20000, "maincpu", 0x40001, 2, 1, false},
}

var cpsROMs413 = []ROM{
	{"xmqq-4b.bin", 0x20000, "gfx", 0x0, 8, 1, false},
	{"xmqq-4a.bin", 0x20000, "gfx", 0x1, 8, 1, false},
	{"xmqq-9b.bin", 0x20000, "gfx", 0x2, 8, 1, false},
	{"xmqq-9a.bin", 0x20000, "gfx", 0x3, 8, 1, false},
	{"xmqq-5e.bin", 0x20000, "gfx", 0x4, 8, 1, false},
	{"xmqq-5c.bin", 0x20000, "gfx", 0x5, 8, 1, false},
	{"xmqq-8h.bin", 0x20000, "gfx", 0x6, 8, 1, false},
	{"xmqq-8f.bin", 0x20000, "gfx", 0x7, 8, 1, false},
	{"xmqq-5b.bin", 0x20000, "gfx", 0x100000, 8, 1, false},
	{"xmqq-5a.bin", 0x20000, "gfx", 0x100001, 8, 1, false},
	{"xmqq-10b.bin", 0x20000, "gfx", 0x100002, 8, 1, false},
	{"xmqq-10a.bin", 0x20000, "gfx", 0x100003, 8, 1, false},
	{"xmqq-7e.bin", 0x20000, "gfx", 0x100004, 8, 1, false},
	{"xmqq-7c.bin", 0x20000, "gfx", 0x100005, 8, 1, false},
	{"xmqq-9h.bin", 0x20000, "gfx", 0x100006, 8, 1, false},
	{"xmqq-9f.bin", 0x20000, "gfx", 0x100007, 8, 1, false},
}

var cpsROMs414 = []ROM{
	{"xmqq-13b.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs415 = []ROM{
	{"xmqq-12c.bin", 0x20000, "oki", 0x0, 0, 0, false},
	{"xmqq-13c.bin", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs416 = []ROM{
	{"mpa_23.8f", 0x80000, "maincpu", 0x0, 2, 2, true},
}

var cpsROMs417 = []ROM{
	{"mpa_01.3a", 0x80000, "gfx", 0x0, 8, 2, false},
	{"mpa_02.4a", 0x80000, "gfx", 0x2, 8, 2, false},
	{"mpa_03.5a", 0x80000, "gfx", 0x4, 8, 2, false},
	{"mpa_04.6a", 0x80000, "gfx", 0x6, 8, 2, false},
	{"mpa_05.7a", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"mpa_06.8a", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"mpa_07.9a", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"mpa_08.10a", 0x80000, "gfx", 0x200006, 8, 2, false},
	{"mpa_10.3c", 0x80000, "gfx", 0x400000, 8, 2, false},
	{"mpa_11.4c", 0x80000, "gfx", 0x400002, 8, 2, false},
	{"mpa_12.5c", 0x80000, "gfx", 0x400004, 8, 2, false},
	{"mpa_13.6c", 0x80000, "gfx", 0x400006, 8, 2, false},
}

var cpsROMs418 = []ROM{
	{"mpa_09.12a", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs419 = []ROM{
	{"mpa_18.11c", 0x20000, "oki", 0x0, 0, 0, false},
	{"mpa_19.12c", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs420 = []ROM{
	{"pa3e_17a.11l", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pa3e_16a.10l", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs421 = []ROM{
	{"pa3-01m.2c", 0x200000, "gfx0", 0x0, 0, 0, false},
	{"pa3-07m.2f", 0x200000, "gfx2", 0x0, 0, 0, false},
}

var cpsROMs422 = []ROM{
	{"pa3_11.11f", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs423 = []ROM{
	{"pa3_05.10d", 0x20000, "oki", 0x0, 0, 0, false},
	{"pa3_06.11d", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs424 = []ROM{
	{"pa3e_17.11l", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pa3e_16.10l", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs425 = []ROM{
	{"pa3j_17.11l", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pa3j_16.10l", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs426 = []ROM{
	{"16.u70", 0x40000, "maincpu", 0x0, 2, 1, false},
	{"14.u72", 0x40000, "maincpu", 0x1, 2, 1, false},
	{"15.u71", 0x40000, "maincpu", 0x80000, 2, 1, false},
	{"13.u73", 0x40000, "maincpu", 0x80001, 2, 1, false},
}

var cpsROMs427 = []ROM{
	{"4.u68", 0x80000, "gfx", 0x0, 8, 1, false},
	{"2.u66", 0x80000, "gfx", 0x1, 8, 1, false},
	{"10.u69", 0x80000, "gfx", 0x2, 8, 1, false},
	{"8.u63", 0x80000, "gfx", 0x3, 8, 1, false},
	{"3.u67", 0x80000, "gfx", 0x4, 8, 1, false},
	{"1.u65", 0x80000, "gfx", 0x5, 8, 1, false},
	{"9.u62", 0x80000, "gfx", 0x6, 8, 1, false},
	{"7.u64", 0x80000, "gfx", 0x7, 8, 1, false},
}

var cpsROMs428 = []ROM{
	{"11.u32", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs429 = []ROM{
	{"5.u34|pa3_05.10d", 0x20000, "oki", 0x0, 0, 0, false},
	{"6.u33|pa3_06.11d", 0x20000, "oki", 0x20000, 0, 0, false},
}

var cpsROMs430 = []ROM{
	{"u11l1_17.bin", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"u10l1_16.bin", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs431 = []ROM{
	{"u11f1.bin", 0x10000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs432 = []ROM{
	{"1.2c", 0x80000, "gfx", 0x0, 8, 2, false},
	{"7.2f", 0x80000, "gfx", 0x2, 8, 2, false},
	{"3.4c", 0x80000, "gfx", 0x4, 8, 2, false},
	{"9.4f", 0x80000, "gfx", 0x6, 8, 2, false},
	{"2.3c", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"8.3f", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"4.5c", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"10.5f", 0x80000, "gfx", 0x200006, 8, 2, false},
}

var cpsROMs433 = []ROM{
	{"ssfe-03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfe.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfe.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfe-06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfe.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs434 = []ROM{
	{"ssf.13m", 0x200000, "gfx", 0x0, 8, 2, false},
	{"ssf.15m", 0x200000, "gfx", 0x2, 8, 2, false},
	{"ssf.17m", 0x200000, "gfx", 0x4, 8, 2, false},
	{"ssf.19m", 0x200000, "gfx", 0x6, 8, 2, false},
	{"ssf.14m", 0x100000, "gfx", 0x800000, 8, 2, false},
	{"ssf.16m", 0x100000, "gfx", 0x800002, 8, 2, false},
	{"ssf.18m", 0x100000, "gfx", 0x800004, 8, 2, false},
	{"ssf.20m", 0x100000, "gfx", 0x800006, 8, 2, false},
}

var cpsROMs435 = []ROM{
	{"ssf-01a", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs436 = []ROM{
	{"ssf.q01", 0x80000, "qsound", 0x0, 0, 0, false},
	{"ssf.q02", 0x80000, "qsound", 0x80000, 0, 0, false},
	{"ssf.q03", 0x80000, "qsound", 0x100000, 0, 0, false},
	{"ssf.q04", 0x80000, "qsound", 0x180000, 0, 0, false},
	{"ssf.q05", 0x80000, "qsound", 0x200000, 0, 0, false},
	{"ssf.q06", 0x80000, "qsound", 0x280000, 0, 0, false},
	{"ssf.q07", 0x80000, "qsound", 0x300000, 0, 0, false},
	{"ssf.q08", 0x80000, "qsound", 0x380000, 0, 0, false},
}

var cpsROMs437 = []ROM{
	{"ssfe.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfe.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfe.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfe.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfe.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs438 = []ROM{
	{"ssf.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs439 = []ROM{
	{"ssfu.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfu.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfu.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfu.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfu.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs440 = []ROM{
	{"ssfa.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfa.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfa.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfa.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfa.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs441 = []ROM{
	{"ssfa.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfa.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfa.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfa.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfa.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs442 = []ROM{
	{"ssfj.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfj.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfj.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs443 = []ROM{
	{"ssfj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfj.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfj.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs444 = []ROM{
	{"ssfj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfj.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfj.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfj.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs445 = []ROM{
	{"ssfh.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfh.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfh.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfh.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfh.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs446 = []ROM{
	{"ssfe.03tc|ssfe.3tc", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfe.04tc|ssfe.4tc", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfe.05t|ssfe.5t", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfe.06tb|ssfe.6tb", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfe.07t|ssfe.7t", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs447 = []ROM{
	{"ssfe.03t|ssfe.3t", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfe.04t|ssfe.4t", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfe.05t|ssfe.5t", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfe.06t|ssfe.6t", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfe.07t|ssfe.7t", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs448 = []ROM{
	{"ssfu.03t", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfu.04t", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfu.05t", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfu.06t", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfu.07t", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs449 = []ROM{
	{"ssftj.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssftj.04t|ssfj.4t", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssftj.05|ssfj.5t", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfj.06tb", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfj.07t|ssfj.7t", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs450 = []ROM{
	{"ssfj.03t|ssfj.3t", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfj.04t|ssfj.4t", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfj.05t|ssfj.5t", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfj.06t|ssfj.6t", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfj.07t|ssfj.7t", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs451 = []ROM{
	{"ssfa.03tb", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfa.04ta", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfa.05t", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfa.06tb", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfa.07t", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs452 = []ROM{
	{"ssfh.03tb", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfh.04t", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfh.05t", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfh.06tb", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfh.07t", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs453 = []ROM{
	{"uece.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"uece.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"uece.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"uece.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs454 = []ROM{
	{"uec.13m", 0x200000, "gfx", 0x0, 8, 2, false},
	{"uec.15m", 0x200000, "gfx", 0x2, 8, 2, false},
	{"uec.17m", 0x200000, "gfx", 0x4, 8, 2, false},
	{"uec.19m", 0x200000, "gfx", 0x6, 8, 2, false},
	{"uec.14m", 0x100000, "gfx", 0x800000, 8, 2, false},
	{"uec.16m", 0x100000, "gfx", 0x800002, 8, 2, false},
	{"uec.18m", 0x100000, "gfx", 0x800004, 8, 2, false},
	{"uec.20m", 0x100000, "gfx", 0x800006, 8, 2, false},
}

var cpsROMs455 = []ROM{
	{"uec.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs456 = []ROM{
	{"uec.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"uec.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs457 = []ROM{
	{"uecu.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"uecu.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"uecu.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"uecu.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs458 = []ROM{
	{"uecu.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"uecu.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"uecu.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"uecu.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs459 = []ROM{
	{"uecj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"uecj.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"uecj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"uecj.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs460 = []ROM{
	{"ueca.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ueca.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ueca.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ueca.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs461 = []ROM{
	{"uech.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"uech.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"uech.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"uech.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs462 = []ROM{
	{"dade.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dade.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dade.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dad.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dad.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs463 = []ROM{
	{"dad.13m", 0x200000, "gfx", 0x0, 8, 2, false},
	{"dad.15m", 0x200000, "gfx", 0x2, 8, 2, false},
	{"dad.17m", 0x200000, "gfx", 0x4, 8, 2, false},
	{"dad.19m", 0x200000, "gfx", 0x6, 8, 2, false},
	{"dad.14m", 0x100000, "gfx", 0x800000, 8, 2, false},
	{"dad.16m", 0x100000, "gfx", 0x800002, 8, 2, false},
	{"dad.18m", 0x100000, "gfx", 0x800004, 8, 2, false},
	{"dad.20m", 0x100000, "gfx", 0x800006, 8, 2, false},
}

var cpsROMs464 = []ROM{
	{"dad.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs465 = []ROM{
	{"dad.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"dad.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs466 = []ROM{
	{"dade.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dade.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dade.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dad.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dad.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs467 = []ROM{
	{"dadu.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dadu.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dadu.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dad.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dad.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs468 = []ROM{
	{"dadu.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dadu.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dadu.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dad.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dad.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs469 = []ROM{
	{"dadj.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dadj.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dadj.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dad.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dad.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs470 = []ROM{
	{"dadj.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dadj.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dadj.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dad.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dad.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs471 = []ROM{
	{"dadj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dadj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dadj.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dad.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dad.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs472 = []ROM{
	{"dada.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dada.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dada.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dad.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dad.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs473 = []ROM{
	{"dada.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dada.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dada.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dad.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dad.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs474 = []ROM{
	{"dadh.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dadh.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dadh.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dad.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dad.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs475 = []ROM{
	{"dadh.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dadh.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dadh.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dad.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dad.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs476 = []ROM{
	{"dadh.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dadh.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dadh.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dad.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dad.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs477 = []ROM{
	{"sfxe.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfxe.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfxe.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfxe.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sfxe.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sfxe.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sfx.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs478 = []ROM{
	{"sfx.13m", 0x200000, "gfx", 0x0, 8, 2, false},
	{"sfx.15m", 0x200000, "gfx", 0x2, 8, 2, false},
	{"sfx.17m", 0x200000, "gfx", 0x4, 8, 2, false},
	{"sfx.19m", 0x200000, "gfx", 0x6, 8, 2, false},
	{"sfx.14m", 0x100000, "gfx", 0x800000, 8, 2, false},
	{"sfx.16m", 0x100000, "gfx", 0x800002, 8, 2, false},
	{"sfx.18m", 0x100000, "gfx", 0x800004, 8, 2, false},
	{"sfx.20m", 0x100000, "gfx", 0x800006, 8, 2, false},
	{"sfx.21m", 0x100000, "gfx", 0xC00000, 8, 2, false},
	{"sfx.23m", 0x100000, "gfx", 0xC00002, 8, 2, false},
	{"sfx.25m", 0x100000, "gfx", 0xC00004, 8, 2, false},
	{"sfx.27m", 0x100000, "gfx", 0xC00006, 8, 2, false},
}

var cpsROMs479 = []ROM{
	{"sfx.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"sfx.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs480 = []ROM{
	{"sfx.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"sfx.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs481 = []ROM{
	{"sfxa.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfxa.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfxa.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfxa.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sfxa.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sfxa.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sfx.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs482 = []ROM{
	{"sfxh.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfxh.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfxh.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfxh.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sfxh.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sfxh.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sfxh.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs483 = []ROM{
	{"sfxu.03e", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfxu.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfxu.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfxu.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sfxu.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sfxu.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sfx.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs484 = []ROM{
	{"sfxu.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfxu.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfxu.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfxu.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sfxu.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sfxu.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sfx.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs485 = []ROM{
	{"sfxj.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfxj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfxj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfxj.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sfxj.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sfxj.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sfx.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs486 = []ROM{
	{"sfxj.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfxj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfxj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfxj.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sfxj.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sfxj.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sfx.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs487 = []ROM{
	{"sfxo.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfxo.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfxo.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfxo.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sfxo.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sfxo.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sfxo.09|sfx.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs488 = []ROM{
	{"ssf.69", 0x80000, "gfx", 0x0, 8, 2, false},
	{"ssf.70", 0x80000, "gfx", 0x200000, 8, 2, false},
	{"ssf.71", 0x80000, "gfx", 0x400000, 8, 2, false},
	{"ssf.72", 0x80000, "gfx", 0x600000, 8, 2, false},
	{"ssf.73", 0x80000, "gfx", 0x800000, 8, 2, false},
	{"ssf.74", 0x80000, "gfx", 0xA00000, 8, 2, false},
	{"sfx.75", 0x80000, "gfx", 0xC00000, 8, 2, false},
	{"sfx.76", 0x80000, "gfx", 0xE00000, 8, 2, false},
	{"ssf.59", 0x80000, "gfx", 0x2, 8, 2, false},
	{"ssf.60", 0x80000, "gfx", 0x200002, 8, 2, false},
	{"ssf.61", 0x80000, "gfx", 0x400002, 8, 2, false},
	{"ssf.62", 0x80000, "gfx", 0x600002, 8, 2, false},
	{"ssf.63", 0x80000, "gfx", 0x800002, 8, 2, false},
	{"ssf.64", 0x80000, "gfx", 0xA00002, 8, 2, false},
	{"sfx.65", 0x80000, "gfx", 0xC00002, 8, 2, false},
	{"sfx.66", 0x80000, "gfx", 0xE00002, 8, 2, false},
	{"ssf.79", 0x80000, "gfx", 0x4, 8, 2, false},
	{"ssf.80", 0x80000, "gfx", 0x200004, 8, 2, false},
	{"ssf.81", 0x80000, "gfx", 0x400004, 8, 2, false},
	{"ssf.82", 0x80000, "gfx", 0x600004, 8, 2, false},
	{"ssf.83", 0x80000, "gfx", 0x800004, 8, 2, false},
	{"ssf.84", 0x80000, "gfx", 0xA00004, 8, 2, false},
	{"sfx.85", 0x80000, "gfx", 0xC00004, 8, 2, false},
	{"sfx.86", 0x80000, "gfx", 0xE00004, 8, 2, false},
	{"ssf.89", 0x80000, "gfx", 0x6, 8, 2, false},
	{"ssf.90", 0x80000, "gfx", 0x200006, 8, 2, false},
	{"ssf.91", 0x80000, "gfx", 0x400006, 8, 2, false},
	{"ssf.92", 0x80000, "gfx", 0x600006, 8, 2, false},
	{"ssf.93", 0x80000, "gfx", 0x800006, 8, 2, false},
	{"ssf.94", 0x80000, "gfx", 0xA00006, 8, 2, false},
	{"sfx.95", 0x80000, "gfx", 0xC00006, 8, 2, false},
	{"sfx.96", 0x80000, "gfx", 0xE00006, 8, 2, false},
}

var cpsROMs489 = []ROM{
	{"ssf.51a", 0x80000, "qsound", 0x0, 2, 2, true},
	{"ssf.52a", 0x80000, "qsound", 0x80000, 2, 2, true},
	{"ssf.53a", 0x80000, "qsound", 0x100000, 2, 2, true},
	{"ssf.54a", 0x80000, "qsound", 0x180000, 2, 2, true},
	{"ssf.55a", 0x80000, "qsound", 0x200000, 2, 2, true},
	{"ssf.56a", 0x80000, "qsound", 0x280000, 2, 2, true},
	{"ssf.57a", 0x80000, "qsound", 0x300000, 2, 2, true},
	{"ssf.58a", 0x80000, "qsound", 0x380000, 2, 2, true},
}

var cpsROMs490 = []ROM{
	{"avpe.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"avpe.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"avp.05d", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"avp.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs491 = []ROM{
	{"avp.13m", 0x200000, "gfx", 0x0, 8, 2, false},
	{"avp.15m", 0x200000, "gfx", 0x2, 8, 2, false},
	{"avp.17m", 0x200000, "gfx", 0x4, 8, 2, false},
	{"avp.19m", 0x200000, "gfx", 0x6, 8, 2, false},
	{"avp.14m", 0x100000, "gfx", 0x800000, 8, 2, false},
	{"avp.16m", 0x100000, "gfx", 0x800002, 8, 2, false},
	{"avp.18m", 0x100000, "gfx", 0x800004, 8, 2, false},
	{"avp.20m", 0x100000, "gfx", 0x800006, 8, 2, false},
}

var cpsROMs492 = []ROM{
	{"avp.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs493 = []ROM{
	{"avp.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"avp.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs494 = []ROM{
	{"avpu.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"avpu.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"avp.05d", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"avp.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs495 = []ROM{
	{"avpj.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"avpj.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"avp.05d", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"avp.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs496 = []ROM{
	{"avpa.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"avpa.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"avp.05d", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"avp.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs497 = []ROM{
	{"avph.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"avph.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"avp.05d", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"avp.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs498 = []ROM{
	{"vame.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vame.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vame.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vame.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vame.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vame.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vame.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vame.10a", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs499 = []ROM{
	{"vam.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"vam.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"vam.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"vam.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"vam.14m", 0x100000, "gfx", 0x1000000, 8, 2, false},
	{"vam.16m", 0x100000, "gfx", 0x1000002, 8, 2, false},
	{"vam.18m", 0x100000, "gfx", 0x1000004, 8, 2, false},
	{"vam.20m", 0x100000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs500 = []ROM{
	{"vam.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"vam.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs501 = []ROM{
	{"vam.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"vam.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs502 = []ROM{
	{"vamu.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vamu.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vamu.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vamu.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vamu.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vamu.08b", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vamu.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vamu.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs503 = []ROM{
	{"vamu.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vamu.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vamu.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vamu.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vamu.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vamu.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vamu.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vamu.10a", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs504 = []ROM{
	{"vama.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vama.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vama.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vama.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vama.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vama.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vama.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vama.10a", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs505 = []ROM{
	{"vamh.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vamh.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vamh.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vamh.06c", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vamh.07c", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vamh.08c", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vamh.09c", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vamh.10c", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs506 = []ROM{
	{"vamj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vamj.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vamj.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vamj.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vamj.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vamj.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vamj.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vamj.10a", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs507 = []ROM{
	{"vamj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vamj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vamj.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vamj.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vamj.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vamj.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vamj.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vamj.10a", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs508 = []ROM{
	{"vamj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vamj.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vamj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vamj.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vamj.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vamj.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vamj.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vamj.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs509 = []ROM{
	{"smbe.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"smbe.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"smbe.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"smbe.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"smb.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"smb.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs510 = []ROM{
	{"smb.13m", 0x200000, "gfx", 0x0, 8, 2, false},
	{"smb.15m", 0x200000, "gfx", 0x2, 8, 2, false},
	{"smb.17m", 0x200000, "gfx", 0x4, 8, 2, false},
	{"smb.19m", 0x200000, "gfx", 0x6, 8, 2, false},
	{"smb.14m", 0x200000, "gfx", 0x800000, 8, 2, false},
	{"smb.16m", 0x200000, "gfx", 0x800002, 8, 2, false},
	{"smb.18m", 0x200000, "gfx", 0x800004, 8, 2, false},
	{"smb.20m", 0x200000, "gfx", 0x800006, 8, 2, false},
	{"smb.21m", 0x80000, "gfx", 0x1000000, 8, 2, false},
	{"smb.23m", 0x80000, "gfx", 0x1000002, 8, 2, false},
	{"smb.25m", 0x80000, "gfx", 0x1000004, 8, 2, false},
	{"smb.27m", 0x80000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs511 = []ROM{
	{"smb.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"smb.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs512 = []ROM{
	{"smb.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"smb.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs513 = []ROM{
	{"smba.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"smba.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"smba.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"smba.06a|smbj.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"smb.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"smb.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs514 = []ROM{
	{"smbh.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"smbh.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"smbh.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"smbh.06b|smbe.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"smbh.07b|smb.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"smbh.08b|smb.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs515 = []ROM{
	{"smbb.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"smbb.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"smbb.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"smbb.06b|smbe.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"smbb.07b|smb.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"smbb.08b|smb.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs516 = []ROM{
	{"smbj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"smbj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"smbj.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"smbj.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"smb.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"smb.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs517 = []ROM{
	{"smbj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"smbj.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"smbj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"smbj.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"smb.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"smb.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs518 = []ROM{
	{"pwge.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pwge.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pwge.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pwg.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pwg.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"pwg.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"pwg.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"pwg.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs519 = []ROM{
	{"pwg.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"pwg.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"pwg.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"pwg.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"pwg.14m", 0x100000, "gfx", 0x1000000, 8, 2, false},
	{"pwg.16m", 0x100000, "gfx", 0x1000002, 8, 2, false},
	{"pwg.18m", 0x100000, "gfx", 0x1000004, 8, 2, false},
	{"pwg.20m", 0x100000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs520 = []ROM{
	{"pwg.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"pwg.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs521 = []ROM{
	{"pwg.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"pwg.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs522 = []ROM{
	{"pwge.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pwge.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pwge.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pwg.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pwg.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"pwg.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"pwg.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"pwg.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs523 = []ROM{
	{"pwgu.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pwgu.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pwgu.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pwg.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pwg.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"pwg.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"pwg.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"pwg.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs524 = []ROM{
	{"pwgu.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pwgu.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pwgu.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pwg.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pwg.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"pwg.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"pwg.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"pwg.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs525 = []ROM{
	{"pwgb.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pwgb.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pwgb.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pwg.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pwg.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"pwg.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"pwg.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"pwg.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs526 = []ROM{
	{"pwgj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pwgj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pwgj.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pwg.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pwg.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"pwg.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"pwg.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"pwg.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs527 = []ROM{
	{"pwgj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pwgj.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pwgj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pwg.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pwg.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"pwg.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"pwg.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"pwg.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs528 = []ROM{
	{"pwga.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pwga.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pwga.05b|pwgu.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pwg.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pwg.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"pwg.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"pwg.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"pwg.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs529 = []ROM{
	{"pwga.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pwga.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pwga.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pwg.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pwg.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"pwg.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"pwg.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"pwg.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs530 = []ROM{
	{"xmne.03f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmne.04f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmne.05b|xmnh.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmn.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmn.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmn.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmn.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmne.10b|xmnh.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs531 = []ROM{
	{"xmn.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"xmn.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"xmn.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"xmn.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"xmn.14m", 0x400000, "gfx", 0x1000000, 8, 2, false},
	{"xmn.16m", 0x400000, "gfx", 0x1000002, 8, 2, false},
	{"xmn.18m", 0x400000, "gfx", 0x1000004, 8, 2, false},
	{"xmn.20m", 0x400000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs532 = []ROM{
	{"xmn.01a", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"xmn.02a", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs533 = []ROM{
	{"xmn.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"xmn.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs534 = []ROM{
	{"xmne.03e", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmne.04e", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmn.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmn.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmn.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmn.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmn.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmn.10a", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs535 = []ROM{
	{"xmnu.03e", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmnu.04e", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmn.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmn.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmn.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmn.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmn.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmn.10a", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs536 = []ROM{
	{"xmnb.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmnb.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmne.05b|xmnh.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmn.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmn.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmn.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmn.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmne.10b|xmnh.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs537 = []ROM{
	{"xmnh.03f|xmnh.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmnh.04f|xmnh.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmnh.05b|xmnh.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmn.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmn.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmn.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmn.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmnh.10b|xmnh.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs538 = []ROM{
	{"xmnh.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmnh.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmn.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmn.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmn.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmn.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmn.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmn.10a", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs539 = []ROM{
	{"xmnj.03e", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmnj.04e", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmn.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmn.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmn.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmn.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmn.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmn.10a", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs540 = []ROM{
	{"xmnj.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmnj.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmn.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmn.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmn.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmn.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmn.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmn.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs541 = []ROM{
	{"xmnj.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmnj.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmn.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmn.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmn.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmn.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmn.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmn.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs542 = []ROM{
	{"xmnj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmnj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmn.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmn.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmn.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmn.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmn.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmn.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs543 = []ROM{
	{"xmno.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmno.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmno.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmno.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmno.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmno.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmno.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmno.10a", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs544 = []ROM{
	{"xmn.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"xmn.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs545 = []ROM{
	{"xmna.03e", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmna.04e", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmn.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmn.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmn.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmn.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmn.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmn.10a", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs546 = []ROM{
	{"xmna.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmna.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmn.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmn.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmn.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmn.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmn.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmn.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs547 = []ROM{
	{"xmna.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmna.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmn.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmn.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmn.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmn.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmn.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmn.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs548 = []ROM{
	{"vphe.03f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vphe.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vphe.05d", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vphe.06c", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vphe.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vphe.08b", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vphe.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vphe.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs549 = []ROM{
	{"vph.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"vph.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"vph.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"vph.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"vph.14m", 0x400000, "gfx", 0x1000000, 8, 2, false},
	{"vph.16m", 0x400000, "gfx", 0x1000002, 8, 2, false},
	{"vph.18m", 0x400000, "gfx", 0x1000004, 8, 2, false},
	{"vph.20m", 0x400000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs550 = []ROM{
	{"vph.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"vph.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs551 = []ROM{
	{"vph.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"vph.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs552 = []ROM{
	{"vphu.03f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vphu.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vphu.05e", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vphu.06c", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vphu.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vphu.08b", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vphu.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vphu.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs553 = []ROM{
	{"vphh.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vphh.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vphh.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vphh.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vphh.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vphh.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vphh.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vphh.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs554 = []ROM{
	{"vphb.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vphb.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vphb.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vphb.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vphb.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vphb.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vphb.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vphb.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs555 = []ROM{
	{"vpha.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vpha.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vpha.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vpha.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vpha.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vpha.08b", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vpha.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vpha.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs556 = []ROM{
	{"vphj.03f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vphj.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vphj.05d", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vphj.06c", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vphj.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vphj.08b", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vphj.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vphj.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs557 = []ROM{
	{"vphjstop.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vphj.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vphj.05d", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vphj.06c", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vphj.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vphj.08b", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vphj.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vphj.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs558 = []ROM{
	{"vphj.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vphj.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vphj.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vphj.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vphj.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vphj.08b", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vphj.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vphj.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs559 = []ROM{
	{"vphj.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vphj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vphj.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vphj.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vphj.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vphj.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vphj.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vphj.10a", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs560 = []ROM{
	{"cybe.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"cybe.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"cyb.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"cyb.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"cyb.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"cyb.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"cyb.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"cyb.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs561 = []ROM{
	{"cyb.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"cyb.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"cyb.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"cyb.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"cyb.14m", 0x400000, "gfx", 0x1000000, 8, 2, false},
	{"cyb.16m", 0x400000, "gfx", 0x1000002, 8, 2, false},
	{"cyb.18m", 0x400000, "gfx", 0x1000004, 8, 2, false},
	{"cyb.20m", 0x400000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs562 = []ROM{
	{"cyb.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"cyb.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs563 = []ROM{
	{"cyb.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"cyb.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs564 = []ROM{
	{"cybu.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"cybu.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"cyb.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"cyb.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"cyb.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"cyb.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"cyb.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"cyb.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs565 = []ROM{
	{"cybj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"cybj.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"cyb.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"cyb.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"cyb.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"cyb.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"cyb.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"cyb.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs566 = []ROM{
	{"sfze.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfz.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05a|sfz.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs567 = []ROM{
	{"sfz.14m", 0x200000, "gfx", 0x800000, 8, 2, false},
	{"sfz.16m", 0x200000, "gfx", 0x800002, 8, 2, false},
	{"sfz.18m", 0x200000, "gfx", 0x800004, 8, 2, false},
	{"sfz.20m", 0x200000, "gfx", 0x800006, 8, 2, false},
}

var cpsROMs568 = []ROM{
	{"sfz.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"sfz.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs569 = []ROM{
	{"sfz.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"sfz.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs570 = []ROM{
	{"sfze.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfze.04b|sfz.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05a|sfz.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs571 = []ROM{
	{"sfze.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfz.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05a|sfz.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs572 = []ROM{
	{"sfze.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfz.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs573 = []ROM{
	{"sfzu.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfz.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05a|sfz.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs574 = []ROM{
	{"sfza.03b|sfza.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfz.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05a|sfz.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs575 = []ROM{
	{"sfza.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfz.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs576 = []ROM{
	{"sfzj.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfz.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05a|sfz.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs577 = []ROM{
	{"sfzj.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfz.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05a|sfz.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs578 = []ROM{
	{"sfzj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfz.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs579 = []ROM{
	{"sfzh.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfz.04c|sfze.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05c|sfz.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs580 = []ROM{
	{"sfzh.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfz.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05a|sfz.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs581 = []ROM{
	{"sfzb.03g", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfzb.04e", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05a|sfz.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs582 = []ROM{
	{"sfzb.03e", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfz.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05a|sfz.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs583 = []ROM{
	{"rcmu.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"rcmu.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"rcm.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs584 = []ROM{
	{"rcm.73", 0x80000, "gfx", 0x800000, 8, 2, false},
	{"rcm.63", 0x80000, "gfx", 0x800002, 8, 2, false},
	{"rcm.83", 0x80000, "gfx", 0x800004, 8, 2, false},
	{"rcm.93", 0x80000, "gfx", 0x800006, 8, 2, false},
	{"rcm.74", 0x80000, "gfx", 0xA00000, 8, 2, false},
	{"rcm.64", 0x80000, "gfx", 0xA00002, 8, 2, false},
	{"rcm.84", 0x80000, "gfx", 0xA00004, 8, 2, false},
	{"rcm.94", 0x80000, "gfx", 0xA00006, 8, 2, false},
	{"rcm.75", 0x80000, "gfx", 0xC00000, 8, 2, false},
	{"rcm.65", 0x80000, "gfx", 0xC00002, 8, 2, false},
	{"rcm.85", 0x80000, "gfx", 0xC00004, 8, 2, false},
	{"rcm.95", 0x80000, "gfx", 0xC00006, 8, 2, false},
	{"rcm.76", 0x80000, "gfx", 0xE00000, 8, 2, false},
	{"rcm.66", 0x80000, "gfx", 0xE00002, 8, 2, false},
	{"rcm.86", 0x80000, "gfx", 0xE00004, 8, 2, false},
	{"rcm.96", 0x80000, "gfx", 0xE00006, 8, 2, false},
}

var cpsROMs585 = []ROM{
	{"rcm.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs586 = []ROM{
	{"rcm.51", 0x80000, "qsound", 0x0, 2, 2, true},
	{"rcm.52", 0x80000, "qsound", 0x80000, 2, 2, true},
	{"rcm.53", 0x80000, "qsound", 0x100000, 2, 2, true},
	{"rcm.54", 0x80000, "qsound", 0x180000, 2, 2, true},
	{"rcm.55", 0x80000, "qsound", 0x200000, 2, 2, true},
	{"rcm.56", 0x80000, "qsound", 0x280000, 2, 2, true},
	{"rcm.57", 0x80000, "qsound", 0x300000, 2, 2, true},
	{"rcm.58", 0x80000, "qsound", 0x380000, 2, 2, true},
}

var cpsROMs587 = []ROM{
	{"rcmu.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"rcmu.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"rcmu.05a|rcm.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs588 = []ROM{
	{"rcmu.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"rcmu.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"rcmu.05|rcm.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs589 = []ROM{
	{"rcmj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"rcmj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"rcm.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs590 = []ROM{
	{"mshe.03e", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mshe.04e", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"msh.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"msh.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"msh.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"msh.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"msh.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"msh.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs591 = []ROM{
	{"msh.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"msh.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"msh.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"msh.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"msh.14m", 0x400000, "gfx", 0x1000000, 8, 2, false},
	{"msh.16m", 0x400000, "gfx", 0x1000002, 8, 2, false},
	{"msh.18m", 0x400000, "gfx", 0x1000004, 8, 2, false},
	{"msh.20m", 0x400000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs592 = []ROM{
	{"msh.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"msh.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs593 = []ROM{
	{"msh.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"msh.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs594 = []ROM{
	{"mshu.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mshu.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"msh.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"msh.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"msh.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"msh.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"msh.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"msh.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs595 = []ROM{
	{"mshj.03g", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mshj.04g", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"msh.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"msh.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"msh.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"msh.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"msh.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"msh.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs596 = []ROM{
	{"mshj.03f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mshj.04f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"msh.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"msh.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"msh.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"msh.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"msh.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"msh.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs597 = []ROM{
	{"msha.03e", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"msha.04e", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"msh.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"msh.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"msh.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"msh.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"msh.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"msh.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs598 = []ROM{
	{"mshh.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mshh.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"msh.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"msh.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"msh.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"msh.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"msh.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"msh.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs599 = []ROM{
	{"mshb.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mshb.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"msh.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"msh.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"msh.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"msh.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"msh.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"msh.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs600 = []ROM{
	{"mshb.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mshb.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"msh.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"msh.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"msh.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"msh.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"msh.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"msh.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs601 = []ROM{
	{"19xe.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"19xe.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"19xe.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"19xe.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"19x.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs602 = []ROM{
	{"19x.13m", 0x80000, "gfx", 0x0, 8, 2, false},
	{"19x.15m", 0x80000, "gfx", 0x2, 8, 2, false},
	{"19x.17m", 0x80000, "gfx", 0x4, 8, 2, false},
	{"19x.19m", 0x80000, "gfx", 0x6, 8, 2, false},
	{"19x.14m", 0x200000, "gfx", 0x800000, 8, 2, false},
	{"19x.16m", 0x200000, "gfx", 0x800002, 8, 2, false},
	{"19x.18m", 0x200000, "gfx", 0x800004, 8, 2, false},
	{"19x.20m", 0x200000, "gfx", 0x800006, 8, 2, false},
}

var cpsROMs603 = []ROM{
	{"19x.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs604 = []ROM{
	{"19x.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"19x.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs605 = []ROM{
	{"19xu.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"19xu.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"19xu.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"19xu.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"19x.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs606 = []ROM{
	{"09xa.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"09xa.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"09xa.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"09xa.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"19xa.07|19x.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs607 = []ROM{
	{"19xa.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"19xa.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"19xa.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"19xa.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"19x.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs608 = []ROM{
	{"19xj-03b.6a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"19xj-04b.7a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"19xj-05b.8a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"19xj-06b.9a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"19xj-07.6d|19x.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs609 = []ROM{
	{"19x-69.4j|19x.13m", 0x80000, "gfx", 0x0, 8, 2, false},
	{"19x-59.4d|19x.15m", 0x80000, "gfx", 0x2, 8, 2, false},
	{"19x-79.4m|19x.17m", 0x80000, "gfx", 0x4, 8, 2, false},
	{"19x-89.4p|19x.19m", 0x80000, "gfx", 0x6, 8, 2, false},
	{"19x-73.8j", 0x80000, "gfx", 0x800000, 8, 2, false},
	{"19x-74.9j", 0x80000, "gfx", 0xA00000, 8, 2, false},
	{"19x-75.10j", 0x80000, "gfx", 0xC00000, 8, 2, false},
	{"19x-76.11j", 0x80000, "gfx", 0xE00000, 8, 2, false},
	{"19x-63.8d", 0x80000, "gfx", 0x800002, 8, 2, false},
	{"19x-64.9d", 0x80000, "gfx", 0xA00002, 8, 2, false},
	{"19x-65.10d", 0x80000, "gfx", 0xC00002, 8, 2, false},
	{"19x-66.11d", 0x80000, "gfx", 0xE00002, 8, 2, false},
	{"19x-83.8m", 0x80000, "gfx", 0x800004, 8, 2, false},
	{"19x-84.9m", 0x80000, "gfx", 0xA00004, 8, 2, false},
	{"19x-85.10m", 0x80000, "gfx", 0xC00004, 8, 2, false},
	{"19x-86.11m", 0x80000, "gfx", 0xE00004, 8, 2, false},
	{"19x-93.8p", 0x80000, "gfx", 0x800006, 8, 2, false},
	{"19x-94.9p", 0x80000, "gfx", 0xA00006, 8, 2, false},
	{"19x-95.10p", 0x80000, "gfx", 0xC00006, 8, 2, false},
	{"19x-96.11p", 0x80000, "gfx", 0xE00006, 8, 2, false},
}

var cpsROMs610 = []ROM{
	{"19x-01.1a|19x.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs611 = []ROM{
	{"19x-51.6a", 0x80000, "qsound", 0x0, 2, 2, true},
	{"19x-52.7a", 0x80000, "qsound", 0x80000, 2, 2, true},
	{"19x-53.8a", 0x80000, "qsound", 0x100000, 2, 2, true},
	{"19x-54.9a", 0x80000, "qsound", 0x180000, 2, 2, true},
	{"19x-55.10a", 0x80000, "qsound", 0x200000, 2, 2, true},
	{"19x-56.11a", 0x80000, "qsound", 0x280000, 2, 2, true},
	{"19x-57.12a", 0x80000, "qsound", 0x300000, 2, 2, true},
	{"19x-58.13a", 0x80000, "qsound", 0x380000, 2, 2, true},
}

var cpsROMs612 = []ROM{
	{"19xj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"19xj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"19xj.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"19xj.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"19x.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs613 = []ROM{
	{"19xj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"19xj.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"19xj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"19xj.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"19x.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs614 = []ROM{
	{"19xh.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"19xh.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"19xh.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"19xh.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"19x.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs615 = []ROM{
	{"19xb.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"19xb.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"19xb.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"19xb.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"19x.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs616 = []ROM{
	{"dd2e.03e", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dd2e.04e", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dd2e.05e", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dd2e.06e", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dd2e.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"dd2e.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"dd2e.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"dd2e.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs617 = []ROM{
	{"dd2.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"dd2.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"dd2.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"dd2.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"dd2.14m", 0x200000, "gfx", 0x1000000, 8, 2, false},
	{"dd2.16m", 0x200000, "gfx", 0x1000002, 8, 2, false},
	{"dd2.18m", 0x200000, "gfx", 0x1000004, 8, 2, false},
	{"dd2.20m", 0x200000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs618 = []ROM{
	{"dd2.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"dd2.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs619 = []ROM{
	{"dd2.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"dd2.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs620 = []ROM{
	{"dd2e.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dd2e.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dd2e.05d", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dd2e.06d", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dd2e.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"dd2e.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"dd2e.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"dd2e.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs621 = []ROM{
	{"dd2e.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dd2e.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dd2e.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dd2e.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dd2e.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"dd2e.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"dd2e.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"dd2e.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs622 = []ROM{
	{"dd2e.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dd2e.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dd2e.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dd2e.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dd2e.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"dd2e.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"dd2e.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"dd2e.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs623 = []ROM{
	{"dd2u.03g", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dd2u.04g", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dd2.05g", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dd2.06g", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dd2.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"dd2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"dd2.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"dd2.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs624 = []ROM{
	{"dd2u.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dd2u.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dd2.05d", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dd2.06d", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dd2.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"dd2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"dd2.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"dd2.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs625 = []ROM{
	{"dd2j.03g", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dd2j.04g", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dd2.05g", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dd2.06g", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dd2.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"dd2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"dd2.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"dd2.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs626 = []ROM{
	{"dd2j.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dd2j.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dd2.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dd2.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dd2.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"dd2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"dd2.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"dd2.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs627 = []ROM{
	{"dd2a.03g", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dd2a.04g", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dd2.05g", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dd2.06g", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dd2.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"dd2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"dd2.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"dd2.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs628 = []ROM{
	{"dd2a.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dd2a.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dd2a.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dd2a.06c", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dd2.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"dd2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"dd2.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"dd2.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs629 = []ROM{
	{"dd2h.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dd2h.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dd2h.05a|dd2b.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dd2h.06a|dd2b.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dd2h.07a|dd2b.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"dd2e.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"dd2e.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"dd2e.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs630 = []ROM{
	{"dd2b.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dd2b.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dd2b.05a|dd2h.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dd2b.06a|dd2h.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dd2b.07|dd2h.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"dd2e.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"dd2e.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"dd2e.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs631 = []ROM{
	{"sz2e.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz2e.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz2.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz2.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz2.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs632 = []ROM{
	{"sz2.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"sz2.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"sz2.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"sz2.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"sz2.14m", 0x100000, "gfx", 0x1000000, 8, 2, false},
	{"sz2.16m", 0x100000, "gfx", 0x1000002, 8, 2, false},
	{"sz2.18m", 0x100000, "gfx", 0x1000004, 8, 2, false},
	{"sz2.20m", 0x100000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs633 = []ROM{
	{"sz2.01a", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"sz2.02a", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs634 = []ROM{
	{"sz2.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"sz2.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs635 = []ROM{
	{"sz2u.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz2u.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz2u.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz2u.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz2u.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz2u.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs636 = []ROM{
	{"sz2u.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz2u.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz2u.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz2u.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz2u.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz2u.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs637 = []ROM{
	{"sz2j.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz2j.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz2j.05b|sz2b.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz2j.06b|sz2b.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz2j.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz2j.08b|sz2b.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs638 = []ROM{
	{"sz2j.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz2j.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz2.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz2.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz2j.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs639 = []ROM{
	{"sz2a.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz2a.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz2.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz2.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz2a.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs640 = []ROM{
	{"sz2b.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz2b.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz2b.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz2b.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz2b.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz2b.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs641 = []ROM{
	{"sz2b.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz2b.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz2.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz2.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz2b.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz2b.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs642 = []ROM{
	{"sz2h.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz2h.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz2.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz2.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz2h.07|sz2b.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz2h.08|sz2b.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs643 = []ROM{
	{"sz2n.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz2n.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz2.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz2.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz2.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs644 = []ROM{
	{"szaa.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"szaa.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"szaa.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"szaa.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"szaa.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"szaa.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs645 = []ROM{
	{"sza.13m|sz2.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"sza.15m|sz2.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"sza.17m|sz2.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"sza.19m|sz2.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"sza.14m|sz2.14m", 0x100000, "gfx", 0x1000000, 8, 2, false},
	{"sza.16m|sz2.16m", 0x100000, "gfx", 0x1000002, 8, 2, false},
	{"sza.18m|sz2.18m", 0x100000, "gfx", 0x1000004, 8, 2, false},
	{"sza.20m|sz2.20m", 0x100000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs646 = []ROM{
	{"sza.01|sz2.01a", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"sza.02|sz2.02a", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs647 = []ROM{
	{"sza.11m|sz2.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"sza.12m|sz2.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs648 = []ROM{
	{"szaa.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"szaa.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"szaa.05a|szaa.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"szaa.06a|szaa.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"szaa.07a|szaa.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"szaa.08a|szaa.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs649 = []ROM{
	{"sz2.13m|sza.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"sz2.15m|sza.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"sz2.17m|sza.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"sz2.19m|sza.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"sz2.14m|sza.14m", 0x100000, "gfx", 0x1000000, 8, 2, false},
	{"sz2.16m|sza.16m", 0x100000, "gfx", 0x1000002, 8, 2, false},
	{"sz2.18m|sza.18m", 0x100000, "gfx", 0x1000004, 8, 2, false},
	{"sz2.20m|sza.20m", 0x100000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs650 = []ROM{
	{"szaj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"szaj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"szaj.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"szaj.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"szaj.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"szaj.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs651 = []ROM{
	{"szah.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"szah.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"szah.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sza.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sza.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sza.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs652 = []ROM{
	{"szab.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"szab.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"szab.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sza.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sza.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sza.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs653 = []ROM{
	{"pzfe.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pzf.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs654 = []ROM{
	{"pzf.14m", 0x100000, "gfx", 0x800000, 8, 2, false},
	{"pzf.16m", 0x100000, "gfx", 0x800002, 8, 2, false},
	{"pzf.18m", 0x100000, "gfx", 0x800004, 8, 2, false},
	{"pzf.20m", 0x100000, "gfx", 0x800006, 8, 2, false},
}

var cpsROMs655 = []ROM{
	{"pzf.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"pzf.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs656 = []ROM{
	{"pzf.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"pzf.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs657 = []ROM{
	{"pzfu.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pzf.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs658 = []ROM{
	{"pzfj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pzf.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs659 = []ROM{
	{"pzfa.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pzf.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs660 = []ROM{
	{"pzfh.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pzf.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs661 = []ROM{
	{"rm2u.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"rm2u.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"rm2.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs662 = []ROM{
	{"rm2.14m", 0x200000, "gfx", 0x800000, 8, 2, false},
	{"rm2.16m", 0x200000, "gfx", 0x800002, 8, 2, false},
	{"rm2.18m", 0x200000, "gfx", 0x800004, 8, 2, false},
	{"rm2.20m", 0x200000, "gfx", 0x800006, 8, 2, false},
}

var cpsROMs663 = []ROM{
	{"rm2.01a", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"rm2.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs664 = []ROM{
	{"rm2.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"rm2.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs665 = []ROM{
	{"rm2a.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"rm2a.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"rm2.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs666 = []ROM{
	{"rm2j.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"rm2j.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"rm2.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs667 = []ROM{
	{"rm2h.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"rm2h.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"rm2.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs668 = []ROM{
	{"tqzj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"tqzj.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"tqzj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"tqzj.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs669 = []ROM{
	{"tqz.14m", 0x200000, "gfx", 0x800000, 8, 2, false},
	{"tqz.16m", 0x200000, "gfx", 0x800002, 8, 2, false},
	{"tqz.18m", 0x200000, "gfx", 0x800004, 8, 2, false},
	{"tqz.20m", 0x200000, "gfx", 0x800006, 8, 2, false},
}

var cpsROMs670 = []ROM{
	{"tqz.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs671 = []ROM{
	{"tqz.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"tqz.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs672 = []ROM{
	{"xvse.03f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvse.04f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs673 = []ROM{
	{"xvs.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"xvs.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"xvs.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"xvs.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"xvs.14m", 0x400000, "gfx", 0x1000000, 8, 2, false},
	{"xvs.16m", 0x400000, "gfx", 0x1000002, 8, 2, false},
	{"xvs.18m", 0x400000, "gfx", 0x1000004, 8, 2, false},
	{"xvs.20m", 0x400000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs674 = []ROM{
	{"xvs.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"xvs.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs675 = []ROM{
	{"xvs.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"xvs.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs676 = []ROM{
	{"xvse.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvse.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs677 = []ROM{
	{"xvsu.03k", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvsu.04k", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs678 = []ROM{
	{"xvsu.03i|xvsu.03h", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvsu.04i|xvsu.04h", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs679 = []ROM{
	{"xvsu.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvsu.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs680 = []ROM{
	{"xvsj.03k", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvsj.04k", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs681 = []ROM{
	{"xvsj.03i", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvsj.04i", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs682 = []ROM{
	{"xvsj.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvsj.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs683 = []ROM{
	{"xvsj.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvsj.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs684 = []ROM{
	{"xvsa.03k", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvsa.04k", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs685 = []ROM{
	{"xvsa.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvsa.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs686 = []ROM{
	{"xvsa.03e", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvsa.04e", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs687 = []ROM{
	{"xvsa.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvsa.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs688 = []ROM{
	{"xvs.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"xvsa.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs689 = []ROM{
	{"xvsh.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvsh.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs690 = []ROM{
	{"xvsb.03h", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvsb.04h", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs691 = []ROM{
	{"btce.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"btce.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"btce.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"btce.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"btc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"btc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"btc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs692 = []ROM{
	{"btc.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"btc.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"btc.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"btc.19m", 0x400000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs693 = []ROM{
	{"btc.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"btc.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs694 = []ROM{
	{"btc.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"btc.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs695 = []ROM{
	{"btca.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"btca.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"btca.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"btca.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"btc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"btc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"btc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs696 = []ROM{
	{"btcj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"btcj.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"btcj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"btcj.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"btc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"btc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"btc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs697 = []ROM{
	{"vm3e.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vm3e.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vm3.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vm3.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vm3.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vm3.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vm3.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vm3.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs698 = []ROM{
	{"vm3.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"vm3.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"vm3.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"vm3.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"vm3.14m", 0x400000, "gfx", 0x1000000, 8, 2, false},
	{"vm3.16m", 0x400000, "gfx", 0x1000002, 8, 2, false},
	{"vm3.18m", 0x400000, "gfx", 0x1000004, 8, 2, false},
	{"vm3.20m", 0x400000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs699 = []ROM{
	{"vm3.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"vm3.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs700 = []ROM{
	{"vm3.11m", 0x400000, "qsound", 0x0, 2, 2, true},
	{"vm3.12m", 0x400000, "qsound", 0x400000, 2, 2, true},
}

var cpsROMs701 = []ROM{
	{"vm3u.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vm3u.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vm3.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vm3.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vm3.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vm3.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vm3.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vm3.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs702 = []ROM{
	{"vm3j.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vm3j.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vm3j.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vm3j.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vm3j.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vm3j.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vm3j.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vm3j.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs703 = []ROM{
	{"vm3a.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vm3a.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vm3.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vm3.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vm3.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vm3.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vm3.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vm3.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs704 = []ROM{
	{"vm3h.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vm3h.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vm3.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vm3.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vm3.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vm3.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vm3.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vm3.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs705 = []ROM{
	{"vm3b.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vm3b.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vm3.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vm3.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vm3.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vm3.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vm3.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vm3.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs706 = []ROM{
	{"mvse.03f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvse.04f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvs.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvs.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvs.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvs.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs707 = []ROM{
	{"mvs.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"mvs.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"mvs.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"mvs.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"mvs.14m", 0x400000, "gfx", 0x1000000, 8, 2, false},
	{"mvs.16m", 0x400000, "gfx", 0x1000002, 8, 2, false},
	{"mvs.18m", 0x400000, "gfx", 0x1000004, 8, 2, false},
	{"mvs.20m", 0x400000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs708 = []ROM{
	{"mvs.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"mvs.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs709 = []ROM{
	{"mvs.11m", 0x400000, "qsound", 0x0, 2, 2, true},
	{"mvs.12m", 0x400000, "qsound", 0x400000, 2, 2, true},
}

var cpsROMs710 = []ROM{
	{"mvsu.03g", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvsu.04g", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvs.05d", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvs.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvs.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvs.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvs.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs711 = []ROM{
	{"mvsu.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvsu.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvs.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvs.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvs.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvs.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs712 = []ROM{
	{"mvsj.03i", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvsj.04i", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvs.05h", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvs.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvs.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvs.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvs.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs713 = []ROM{
	{"mvsj.03h", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvsj.04h", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvs.05g", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvs.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvs.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvs.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvs.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs714 = []ROM{
	{"mvsj.03g", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvsj.04g", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvs.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvs.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvs.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvs.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs715 = []ROM{
	{"mvsh.03f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvsh.04f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvs.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvs.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvs.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvs.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs716 = []ROM{
	{"mvsa.03f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvsa.04f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvs.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvs.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvs.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvs.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs717 = []ROM{
	{"mvsa.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvsa.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvs.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvs.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvs.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvs.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvs.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs718 = []ROM{
	{"mvsb.03g", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvsb.04g", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvs.05d", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvs.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvs.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvs.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvs.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs719 = []ROM{
	{"mvsb.03f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvsb.04f", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvs.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvs.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvs.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvs.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs720 = []ROM{
	{"csce.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"csce.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"csce.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"csce.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"csce.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs721 = []ROM{
	{"csc.73", 0x80000, "gfx", 0x800000, 8, 2, false},
	{"csc.74", 0x80000, "gfx", 0xA00000, 8, 2, false},
	{"csc.75", 0x80000, "gfx", 0xC00000, 8, 2, false},
	{"csc.76", 0x80000, "gfx", 0xE00000, 8, 2, false},
	{"csc.63", 0x80000, "gfx", 0x800002, 8, 2, false},
	{"csc.64", 0x80000, "gfx", 0xA00002, 8, 2, false},
	{"csc.65", 0x80000, "gfx", 0xC00002, 8, 2, false},
	{"csc.66", 0x80000, "gfx", 0xE00002, 8, 2, false},
	{"csc.83", 0x80000, "gfx", 0x800004, 8, 2, false},
	{"csc.84", 0x80000, "gfx", 0xA00004, 8, 2, false},
	{"csc.85", 0x80000, "gfx", 0xC00004, 8, 2, false},
	{"csc.86", 0x80000, "gfx", 0xE00004, 8, 2, false},
	{"csc.93", 0x80000, "gfx", 0x800006, 8, 2, false},
	{"csc.94", 0x80000, "gfx", 0xA00006, 8, 2, false},
	{"csc.95", 0x80000, "gfx", 0xC00006, 8, 2, false},
	{"csc.96", 0x80000, "gfx", 0xE00006, 8, 2, false},
}

var cpsROMs722 = []ROM{
	{"csc.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs723 = []ROM{
	{"csc.51", 0x80000, "qsound", 0x0, 2, 2, true},
	{"csc.52", 0x80000, "qsound", 0x80000, 2, 2, true},
	{"csc.53", 0x80000, "qsound", 0x100000, 2, 2, true},
	{"csc.54", 0x80000, "qsound", 0x180000, 2, 2, true},
	{"csc.55", 0x80000, "qsound", 0x200000, 2, 2, true},
	{"csc.56", 0x80000, "qsound", 0x280000, 2, 2, true},
	{"csc.57", 0x80000, "qsound", 0x300000, 2, 2, true},
	{"csc.58", 0x80000, "qsound", 0x380000, 2, 2, true},
}

var cpsROMs724 = []ROM{
	{"csce.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"csce.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"csce.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"csce.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"csc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs725 = []ROM{
	{"csc.14m", 0x200000, "gfx", 0x800000, 8, 2, false},
	{"csc.16m", 0x200000, "gfx", 0x800002, 8, 2, false},
	{"csc.18m", 0x200000, "gfx", 0x800004, 8, 2, false},
	{"csc.20m", 0x200000, "gfx", 0x800006, 8, 2, false},
}

var cpsROMs726 = []ROM{
	{"csc.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"csc.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs727 = []ROM{
	{"csca.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"csca.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"csca.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"csca.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"csc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs728 = []ROM{
	{"cscj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"cscj.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"cscj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"cscj.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"csc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs729 = []ROM{
	{"csch.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"csch.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"csch.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"csch.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"csc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs730 = []ROM{
	{"pcfu.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pcf.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pcf.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pcf.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pcf.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs731 = []ROM{
	{"pcf.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"pcf.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"pcf.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"pcf.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"pcf.14m", 0x100000, "gfx", 0x1000000, 8, 2, false},
	{"pcf.16m", 0x100000, "gfx", 0x1000002, 8, 2, false},
	{"pcf.18m", 0x100000, "gfx", 0x1000004, 8, 2, false},
	{"pcf.20m", 0x100000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs732 = []ROM{
	{"pcf.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"pcf.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs733 = []ROM{
	{"pcf.11m", 0x400000, "qsound", 0x0, 2, 2, true},
	{"pcf.12m", 0x400000, "qsound", 0x400000, 2, 2, true},
}

var cpsROMs734 = []ROM{
	{"pcfj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pcf.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pcf.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pcf.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pcf.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs735 = []ROM{
	{"pcfa.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pcf.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pcf.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pcf.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pcf.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs736 = []ROM{
	{"pcfh.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pcf.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pcf.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pcf.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pcf.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs737 = []ROM{
	{"vh2j.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vh2j.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vh2j.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vh2j.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vh2j.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vh2j.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vh2j.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vh2j.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs738 = []ROM{
	{"vh2.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"vh2.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"vh2.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"vh2.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"vh2.14m", 0x400000, "gfx", 0x1000000, 8, 2, false},
	{"vh2.16m", 0x400000, "gfx", 0x1000002, 8, 2, false},
	{"vh2.18m", 0x400000, "gfx", 0x1000004, 8, 2, false},
	{"vh2.20m", 0x400000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs739 = []ROM{
	{"vh2.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"vh2.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs740 = []ROM{
	{"vh2.11m", 0x400000, "qsound", 0x0, 2, 2, true},
	{"vh2.12m", 0x400000, "qsound", 0x400000, 2, 2, true},
}

var cpsROMs741 = []ROM{
	{"vh2j.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vh2j.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vh2j.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vh2j.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vh2j.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vh2j.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vh2j.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vh2j.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs742 = []ROM{
	{"vs2j.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vs2j.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vs2j.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vs2j.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vs2j.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vs2j.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vs2j.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vs2j.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs743 = []ROM{
	{"vs2.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"vs2.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"vs2.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"vs2.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"vs2.14m", 0x400000, "gfx", 0x1000000, 8, 2, false},
	{"vs2.16m", 0x400000, "gfx", 0x1000002, 8, 2, false},
	{"vs2.18m", 0x400000, "gfx", 0x1000004, 8, 2, false},
	{"vs2.20m", 0x400000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs744 = []ROM{
	{"vs2.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"vs2.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs745 = []ROM{
	{"vs2.11m", 0x400000, "qsound", 0x0, 2, 2, true},
	{"vs2.12m", 0x400000, "qsound", 0x400000, 2, 2, true},
}

var cpsROMs746 = []ROM{
	{"mvce.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvce.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvc.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvc.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvc.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs747 = []ROM{
	{"mvc.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"mvc.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"mvc.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"mvc.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"mvc.14m", 0x400000, "gfx", 0x1000000, 8, 2, false},
	{"mvc.16m", 0x400000, "gfx", 0x1000002, 8, 2, false},
	{"mvc.18m", 0x400000, "gfx", 0x1000004, 8, 2, false},
	{"mvc.20m", 0x400000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs748 = []ROM{
	{"mvc.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"mvc.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs749 = []ROM{
	{"mvc.11m", 0x400000, "qsound", 0x0, 2, 2, true},
	{"mvc.12m", 0x400000, "qsound", 0x400000, 2, 2, true},
}

var cpsROMs750 = []ROM{
	{"mvce.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvce.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvc.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvc.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvc.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs751 = []ROM{
	{"mvcu.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvcu.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvc.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvc.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvc.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs752 = []ROM{
	{"mvcu.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvcu.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvcu.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvcu.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvcu.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvcu.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs753 = []ROM{
	{"mvcj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvcj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvc.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvc.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvc.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs754 = []ROM{
	{"mvcj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvcj.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvc.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvc.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvc.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs755 = []ROM{
	{"mvc_ja.simm1", 0x200000, "maincpu", 0x0, 2, 1, false},
	{"mvc_ja.simm3", 0x200000, "maincpu", 0x1, 2, 1, false},
}

var cpsROMs756 = []ROM{
	{"mvc64-13m.13", 0x800000, "gfx", 0x0, 8, 2, false},
	{"mvc64-15m.15", 0x800000, "gfx", 0x2, 8, 2, false},
	{"mvc64-17m.17", 0x800000, "gfx", 0x4, 8, 2, false},
	{"mvc64-19m.19", 0x800000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs757 = []ROM{
	{"mvc64-11m.11", 0x800000, "qsound", 0x0, 2, 2, true},
}

var cpsROMs758 = []ROM{
	{"mvca.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvca.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvc.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvc.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvc.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs759 = []ROM{
	{"mvca.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvca.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvc.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvc.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvc.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs760 = []ROM{
	{"mvch.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvch.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvc.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvc.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvc.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs761 = []ROM{
	{"mvcb.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvcb.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvc.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvc.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvc.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs762 = []ROM{
	{"sz3e.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz3e.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz3.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz3.06c", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz3.07c", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz3.08c", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sz3.09c", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"sz3.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs763 = []ROM{
	{"sz3.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"sz3.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"sz3.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"sz3.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"sz3.14m", 0x400000, "gfx", 0x1000000, 8, 2, false},
	{"sz3.16m", 0x400000, "gfx", 0x1000002, 8, 2, false},
	{"sz3.18m", 0x400000, "gfx", 0x1000004, 8, 2, false},
	{"sz3.20m", 0x400000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs764 = []ROM{
	{"sz3.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"sz3.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs765 = []ROM{
	{"sz3.11m", 0x400000, "qsound", 0x0, 2, 2, true},
	{"sz3.12m", 0x400000, "qsound", 0x400000, 2, 2, true},
}

var cpsROMs766 = []ROM{
	{"sz3u.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz3u.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz3.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz3.06c", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz3.07c", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz3.08c", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sz3.09c", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"sz3.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs767 = []ROM{
	{"sz3u.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz3u.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz3.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz3.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz3.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz3.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sz3.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"sz3.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs768 = []ROM{
	{"sz3-usam_03.6a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz3-usam_04.7a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz3-usam_05.8a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz3-usam_06.9a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz3-usam_07.6d", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz3-usam_08.7d", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sz3-usam_09.8d", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"sz3-usam_10.9d", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs769 = []ROM{
	{"sz3-usam_01.1a", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"sz3-usam_02.2a", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs770 = []ROM{
	{"sz3h.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz3h.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz3.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz3.06c", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz3.07c", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz3.08c", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sz3.09c", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"sz3.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs771 = []ROM{
	{"sz3h.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz3h.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz3.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz3.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz3.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz3.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sz3.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"sz3.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs772 = []ROM{
	{"sz3b.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz3b.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz3.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz3.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz3.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz3.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sz3.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"sz3.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs773 = []ROM{
	{"sz3j.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz3j.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz3.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz3.06c", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz3.07c", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz3.08c", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sz3.09c", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"sz3.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs774 = []ROM{
	{"sz3j.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz3j.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz3.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz3.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz3.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz3.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sz3.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"sz3.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs775 = []ROM{
	{"sz3j.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz3j.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz3.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz3.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz3.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz3.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sz3.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"sz3.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs776 = []ROM{
	{"sz3a.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz3a.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz3.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz3.06c", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz3.07c", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz3.08c", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sz3.09c", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"sz3.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs777 = []ROM{
	{"sz3a.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz3a.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz3.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz3.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz3.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz3.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sz3.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"sz3.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs778 = []ROM{
	{"majj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
}

var cpsROMs779 = []ROM{
	{"maj1_d.simm1", 0x200000, "gfx", 0x0, 8, 1, false},
	{"maj1_c.simm1", 0x200000, "gfx", 0x1, 8, 1, false},
	{"maj1_b.simm1", 0x200000, "gfx", 0x2, 8, 1, false},
	{"maj1_a.simm1", 0x200000, "gfx", 0x3, 8, 1, false},
	{"maj3_d.simm3", 0x200000, "gfx", 0x4, 8, 1, false},
	{"maj3_c.simm3", 0x200000, "gfx", 0x5, 8, 1, false},
	{"maj3_b.simm3", 0x200000, "gfx", 0x6, 8, 1, false},
	{"maj3_a.simm3", 0x200000, "gfx", 0x7, 8, 1, false},
}

var cpsROMs780 = []ROM{
	{"maj.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs781 = []ROM{
	{"maj5_a.simm5", 0x200000, "qsound", 0x0, 2, 1, false},
	{"maj5_b.simm5", 0x200000, "qsound", 0x1, 2, 1, false},
}

var cpsROMs782 = []ROM{
	{"hs2u.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"hs2u.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"hs2.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"hs2.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"hs2.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"hs2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"hs2.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"hs2.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs783 = []ROM{
	{"hs2.13m", 0x800000, "gfx", 0x0, 8, 2, false},
	{"hs2.15m", 0x800000, "gfx", 0x2, 8, 2, false},
	{"hs2.17m", 0x800000, "gfx", 0x4, 8, 2, false},
	{"hs2.19m", 0x800000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs784 = []ROM{
	{"hs2.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"hs2.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs785 = []ROM{
	{"hs2.11m", 0x800000, "qsound", 0x0, 2, 2, true},
}

var cpsROMs786 = []ROM{
	{"hs2a.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"hs2a.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"hs2.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"hs2.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"hs2.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"hs2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"hs2.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"hs2.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs787 = []ROM{
	{"hs2j.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"hs2j.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"hs2j.05|hs2.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"hs2j.06|hs2.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"hs2j.07|hs2.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"hs2j.08|hs2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"hs2j.09|hs2.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"hs2j.10|hs2.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs788 = []ROM{
	{"hs2j.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"hs2j.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"hs2.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"hs2.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"hs2.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"hs2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"hs2.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"hs2.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs789 = []ROM{
	{"ggwu.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ggwu.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ggw.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs790 = []ROM{
	{"ggw.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"ggw.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"ggw.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"ggw.19m", 0x400000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs791 = []ROM{
	{"ggw.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs792 = []ROM{
	{"ggw.11m", 0x400000, "qsound", 0x0, 2, 2, true},
	{"ggw.12m", 0x400000, "qsound", 0x400000, 2, 2, true},
}

var cpsROMs793 = []ROM{
	{"ggwj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ggwj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ggwj.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs794 = []ROM{
	{"ggwa.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ggwa.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ggwa.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs795 = []ROM{
	{"ggwh.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ggwh.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ggw.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs796 = []ROM{
	{"ggwb.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ggwb.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ggw.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs797 = []ROM{
	{"mmxu.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mmxu.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mmxu.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs798 = []ROM{
	{"mmx.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"mmx.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"mmx.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"mmx.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"mmx.14m", 0x400000, "gfx", 0x1000000, 8, 2, false},
	{"mmx.16m", 0x400000, "gfx", 0x1000002, 8, 2, false},
	{"mmx.18m", 0x400000, "gfx", 0x1000004, 8, 2, false},
	{"mmx.20m", 0x400000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs799 = []ROM{
	{"mmx.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs800 = []ROM{
	{"mmx.11m", 0x400000, "qsound", 0x0, 2, 2, true},
	{"mmx.12m", 0x400000, "qsound", 0x400000, 2, 2, true},
}

var cpsROMs801 = []ROM{
	{"mmxa.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mmxa.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mmxa.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs802 = []ROM{
	{"mmxj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mmxj.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mmxj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs803 = []ROM{
	{"mpne.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mpne.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs804 = []ROM{
	{"mpn-simm.01c", 0x200000, "gfx", 0x0, 8, 1, false},
	{"mpn-simm.01d", 0x200000, "gfx", 0x1, 8, 1, false},
	{"mpn-simm.01a", 0x200000, "gfx", 0x2, 8, 1, false},
	{"mpn-simm.01b", 0x200000, "gfx", 0x3, 8, 1, false},
	{"mpn-simm.03c", 0x200000, "gfx", 0x4, 8, 1, false},
	{"mpn-simm.03d", 0x200000, "gfx", 0x5, 8, 1, false},
	{"mpn-simm.03a", 0x200000, "gfx", 0x6, 8, 1, false},
	{"mpn-simm.03b", 0x200000, "gfx", 0x7, 8, 1, false},
}

var cpsROMs805 = []ROM{
	{"mpn.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs806 = []ROM{
	{"mpn-simm.05a", 0x200000, "qsound", 0x0, 2, 2, true},
	{"mpn-simm.05b", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs807 = []ROM{
	{"mpne.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mpne.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs808 = []ROM{
	{"mpnu.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mpnu.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs809 = []ROM{
	{"mpn.13m", 0x200000, "gfx", 0x800000, 8, 2, false},
	{"mpn.15m", 0x200000, "gfx", 0x800002, 8, 2, false},
	{"mpn.17m", 0x200000, "gfx", 0x800004, 8, 2, false},
	{"mpn.19m", 0x200000, "gfx", 0x800006, 8, 2, false},
}

var cpsROMs810 = []ROM{
	{"mpn.q1", 0x100000, "qsound", 0x0, 0, 0, false},
	{"mpn.q2", 0x100000, "qsound", 0x100000, 0, 0, false},
	{"mpn.q3", 0x100000, "qsound", 0x200000, 0, 0, false},
	{"mpn.q4", 0x100000, "qsound", 0x300000, 0, 0, false},
}

var cpsROMs811 = []ROM{
	{"mpnj.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mpnj.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs812 = []ROM{
	{"mpn_03a.6a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mpn_04a.7a", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs813 = []ROM{
	{"pl2e.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pl2e.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pl2e.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pl2e.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs814 = []ROM{
	{"pl2-simm.01c", 0x200000, "gfx", 0x0, 8, 1, false},
	{"pl2-simm.01d", 0x200000, "gfx", 0x1, 8, 1, false},
	{"pl2-simm.01a", 0x200000, "gfx", 0x2, 8, 1, false},
	{"pl2-simm.01b", 0x200000, "gfx", 0x3, 8, 1, false},
	{"pl2-simm.03c", 0x200000, "gfx", 0x4, 8, 1, false},
	{"pl2-simm.03d", 0x200000, "gfx", 0x5, 8, 1, false},
	{"pl2-simm.03a", 0x200000, "gfx", 0x6, 8, 1, false},
	{"pl2-simm.03b", 0x200000, "gfx", 0x7, 8, 1, false},
}

var cpsROMs815 = []ROM{
	{"pl2.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs816 = []ROM{
	{"pl2-simm.05a", 0x200000, "qsound", 0x0, 2, 2, true},
	{"pl2-simm.05b", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs817 = []ROM{
	{"pl2j.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pl2j.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pl2j.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pl2j.06c", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs818 = []ROM{
	{"pl2j.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pl2j.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pl2j.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pl2j.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs819 = []ROM{
	{"tkoj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"tkoj.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs820 = []ROM{
	{"tkoj1_d.simm1", 0x200000, "gfx", 0x0, 8, 1, false},
	{"tkoj1_c.simm1", 0x200000, "gfx", 0x1, 8, 1, false},
	{"tkoj1_b.simm1", 0x200000, "gfx", 0x2, 8, 1, false},
	{"tkoj1_a.simm1", 0x200000, "gfx", 0x3, 8, 1, false},
	{"tkoj3_d.simm3", 0x200000, "gfx", 0x4, 8, 1, false},
	{"tkoj3_c.simm3", 0x200000, "gfx", 0x5, 8, 1, false},
	{"tkoj3_b.simm3", 0x200000, "gfx", 0x6, 8, 1, false},
	{"tkoj3_a.simm3", 0x200000, "gfx", 0x7, 8, 1, false},
}

var cpsROMs821 = []ROM{
	{"tko.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs822 = []ROM{
	{"tkoj5_a.simm5", 0x200000, "qsound", 0x0, 2, 1, false},
	{"tkoj5_b.simm5", 0x200000, "qsound", 0x1, 2, 1, false},
}

var cpsROMs823 = []ROM{
	{"gmde.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"gmd.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"gmd.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"gmd.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs824 = []ROM{
	{"gmd.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"gmd.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"gmd.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"gmd.19m", 0x400000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs825 = []ROM{
	{"gmd.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"gmd.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs826 = []ROM{
	{"gmd.11m", 0x400000, "qsound", 0x0, 2, 2, true},
	{"gmd.12m", 0x400000, "qsound", 0x400000, 2, 2, true},
}

var cpsROMs827 = []ROM{
	{"gmdu.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"gmd.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"gmd.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"gmd.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs828 = []ROM{
	{"gmdj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"gmd.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"gmd.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"gmd.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs829 = []ROM{
	{"nffe.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"nffe.04|nff.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"nffe.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs830 = []ROM{
	{"nff.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"nff.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"nff.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"nff.19m", 0x400000, "gfx", 0x6, 8, 2, false},
	{"nff.14m", 0x100000, "gfx", 0x1000000, 8, 2, false},
	{"nff.16m", 0x100000, "gfx", 0x1000002, 8, 2, false},
	{"nff.18m", 0x100000, "gfx", 0x1000004, 8, 2, false},
	{"nff.20m", 0x100000, "gfx", 0x1000006, 8, 2, false},
}

var cpsROMs831 = []ROM{
	{"nff.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs832 = []ROM{
	{"nff.11m", 0x400000, "qsound", 0x0, 2, 2, true},
	{"nff.12m", 0x400000, "qsound", 0x400000, 2, 2, true},
}

var cpsROMs833 = []ROM{
	{"nffj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"nffj.04|nff.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"nffj.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs834 = []ROM{
	{"nffu.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"nff.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"nffu.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs835 = []ROM{
	{"pgau.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pgau.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs836 = []ROM{
	{"pga-simm.01c", 0x200000, "gfx", 0x0, 8, 1, false},
	{"pga-simm.01d", 0x200000, "gfx", 0x1, 8, 1, false},
	{"pga-simm.01a", 0x200000, "gfx", 0x2, 8, 1, false},
	{"pga-simm.01b", 0x200000, "gfx", 0x3, 8, 1, false},
	{"pga-simm.03c", 0x200000, "gfx", 0x4, 8, 1, false},
	{"pga-simm.03d", 0x200000, "gfx", 0x5, 8, 1, false},
	{"pga-simm.03a", 0x200000, "gfx", 0x6, 8, 1, false},
	{"pga-simm.03b", 0x200000, "gfx", 0x7, 8, 1, false},
}

var cpsROMs837 = []ROM{
	{"pga.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
}

var cpsROMs838 = []ROM{
	{"pga-simm.05a", 0x200000, "qsound", 0x0, 2, 2, true},
	{"pga-simm.05b", 0x200000, "qsound", 0x200000, 2, 2, true},
	{"pga-simm.06a", 0x200000, "qsound", 0x400000, 2, 2, true},
	{"pga-simm.06b", 0x200000, "qsound", 0x600000, 2, 2, true},
}

var cpsROMs839 = []ROM{
	{"pgaj.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pgaj.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs840 = []ROM{
	{"pgaa.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pgaa.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs841 = []ROM{
	{"daded.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"daded.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"daded.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dad.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dadd.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs842 = []ROM{
	{"ueced.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ueced.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ueced.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ueced.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs843 = []ROM{
	{"ssfud.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfud.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfud.05|ssfed.5t", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfud.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfud.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs844 = []ROM{
	{"ssfed.3tc", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ssfed.4tc", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ssfed.5t|ssfud.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"ssfed.6tb", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"ssfed.7t", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs845 = []ROM{
	{"pwged.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pwged.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pwged.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pwg.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pwg.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"pwg.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"pwg.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"pwg.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs846 = []ROM{
	{"avped.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"avped.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"avp.05d", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"avpd.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs847 = []ROM{
	{"vamud.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vamud.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vamu.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vamu.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vamu.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vamu.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vamud.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vamu.10a", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs848 = []ROM{
	{"smbed.03b", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"smbed.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"smbed.05b", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"smbed.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"smb.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"smb.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs849 = []ROM{
	{"sfxad.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfxad.04a|sfxjd.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfxad.05|sfxjd.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfxad.06a|sfxjd.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sfxad.07|sfxjd.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sfxad.08|sfxjd.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sfxad.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs850 = []ROM{
	{"sfxjd.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfxjd.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfxjd.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfxjd.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sfxjd.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sfxjd.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sfxd.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs851 = []ROM{
	{"xmned.03e", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xmned.04e", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xmn.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xmn.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xmn.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xmn.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xmn.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"xmn.10a", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs852 = []ROM{
	{"mshud.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mshud.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mshud.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"msh.06b", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"msh.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"msh.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"msh.09a", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"msh.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs853 = []ROM{
	{"cybu_d.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"cybu_d.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"cyb.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"cyb.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"cyb.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"cyb.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"cyb.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"cyb.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs854 = []ROM{
	{"cybj_d.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"cybj_d.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"cyb.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"cyb.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"cyb.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"cyb.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"cyb.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"cyb.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs855 = []ROM{
	{"vphud.03f", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vphud.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vphud.05e", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vphu.06c", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vphu.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vphu.08b", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vphu.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vphud.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs856 = []ROM{
	{"sfzed.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sfz.04b", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sfz.05a|sfz.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sfz.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs857 = []ROM{
	{"19xud.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"19xud.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"19xud.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"19xud.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"19x.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs858 = []ROM{
	{"dd2ud.03g", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"dd2ud.04g", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"dd2.05g", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"dd2.06g", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"dd2.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"dd2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"dd2.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"dd2d.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs859 = []ROM{
	{"rm2ud.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"rm2ud.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"rm2.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs860 = []ROM{
	{"sz2ad.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz2ad.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz2.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz2.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz2a.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs861 = []ROM{
	{"sz2j_d.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz2j_d.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz2.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz2.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz2j.07a", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs862 = []ROM{
	{"pzfu_d.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pzf.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs863 = []ROM{
	{"pzfjd.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pzf.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs864 = []ROM{
	{"szaad.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"szaad.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"szaa.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"szaa.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"szaa.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"szaa.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
}

var cpsROMs865 = []ROM{
	{"sz2.01a|sza.01", 0x20000, "audiocpu", 0x0, 0, 0, false},
	{"sz2.02a|sza.02", 0x20000, "audiocpu", 0x20000, 0, 0, false},
}

var cpsROMs866 = []ROM{
	{"sz2.11m|sza.11m", 0x200000, "qsound", 0x0, 2, 2, true},
	{"sz2.12m|sza.12m", 0x200000, "qsound", 0x200000, 2, 2, true},
}

var cpsROMs867 = []ROM{
	{"xvsud.03h", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"xvsud.04h", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"xvs.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"xvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"xvs.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"xvs.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"xvs.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs868 = []ROM{
	{"btced.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"btced.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"btced.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"btced.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"btc.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"btc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"btc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
}

var cpsROMs869 = []ROM{
	{"csce_d.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"csce_d.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"csce_d.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"csce_d.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"csc_d.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs870 = []ROM{
	{"mvsu_d.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvsu_d.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvs_d.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvs.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvs.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvs.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvs.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvs.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs871 = []ROM{
	{"pcfud.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pcfd.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pcf.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pcf.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"pcf.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
}

var cpsROMs872 = []ROM{
	{"vm3ed.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vm3ed.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vm3.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vm3.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vm3.07b", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vm3.08a", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vm3.09b", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vm3.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs873 = []ROM{
	{"vh2j_d.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vh2j_d.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vh2j.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vh2j.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vh2j.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vh2j.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vh2j.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vh2j.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs874 = []ROM{
	{"vs2j_d.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"vs2j_d.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"vs2j.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"vs2j.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"vs2j.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"vs2j.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"vs2j.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"vs2j.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs875 = []ROM{
	{"mvcud.03d", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mvcud.04d", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mvc.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"mvc.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"mvcd.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"mvc.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"mvc.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"mvc.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs876 = []ROM{
	{"sz3ud.03c", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz3ud.04c", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz3.05c", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz3.06c", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz3.07c", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz3.08c", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sz3.09c", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"sz3.10b", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs877 = []ROM{
	{"sz3j_d.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"sz3j_d.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"sz3.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"sz3.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"sz3.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"sz3.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"sz3.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"sz3.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}

var cpsROMs878 = []ROM{
	{"ggwu_d.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ggwu_d.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ggw_d.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs879 = []ROM{
	{"ggwjd.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"ggwjd.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"ggwjd.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs880 = []ROM{
	{"nffud.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"nff.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"nffu.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs881 = []ROM{
	{"gmdud.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"gmd.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"gmd.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"gmdud.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs882 = []ROM{
	{"mmxud.03|mmxjd.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"mmxud.04|mmxjd.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"mmxud.05|mmxjd.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
}

var cpsROMs883 = []ROM{
	{"pgau_d.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pgau_d.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs884 = []ROM{
	{"pgaj_d.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pgaj_d.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs885 = []ROM{
	{"pgaj_bl.03|pgajd.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pgaj_bl.04|pgajd.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
}

var cpsROMs886 = []ROM{
	{"pga.13m", 0x400000, "gfx", 0x0, 8, 2, false},
	{"pga.15m", 0x400000, "gfx", 0x2, 8, 2, false},
	{"pga.17m", 0x400000, "gfx", 0x4, 8, 2, false},
	{"pga.19m", 0x400000, "gfx", 0x6, 8, 2, false},
}

var cpsROMs887 = []ROM{
	{"pga.11m", 0x400000, "qsound", 0x0, 2, 2, true},
	{"pga.12m", 0x400000, "qsound", 0x400000, 2, 2, true},
}

var cpsROMs888 = []ROM{
	{"pl2j_d.03a", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"pl2j_d.04a", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"pl2j_d.05a", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"pl2j_d.06a", 0x80000, "maincpu", 0x180000, 2, 2, true},
}

var cpsROMs889 = []ROM{
	{"hs2ad.03", 0x80000, "maincpu", 0x0, 2, 2, true},
	{"hs2ad.04", 0x80000, "maincpu", 0x80000, 2, 2, true},
	{"hs2.05", 0x80000, "maincpu", 0x100000, 2, 2, true},
	{"hs2.06", 0x80000, "maincpu", 0x180000, 2, 2, true},
	{"hs2.07", 0x80000, "maincpu", 0x200000, 2, 2, true},
	{"hs2.08", 0x80000, "maincpu", 0x280000, 2, 2, true},
	{"hs2.09", 0x80000, "maincpu", 0x300000, 2, 2, true},
	{"hs2.10", 0x80000, "maincpu", 0x380000, 2, 2, true},
}
