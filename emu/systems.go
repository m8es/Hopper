package emu

// The systems Hopper knows about. The interface is built from this list, so
// adding a system means adding an entry here and a way to start it; nothing
// in the interface names a particular console.

// System describes one console.
type System struct {
	ID        string // short name used in settings and paths
	Name      string
	Folder    string // sub-folder of Firmware, Cartridges and Storage
	Screen    string // screen size, for display
	Chip      string
	Supported bool   // can be turned on today
	Note      string // one line on where support stands
	Rotate    int    // quarter turns that make its home screen upright
	Carts     string // cartridge folder, when shared with another console (default Folder)
	Dump      string // how its games and system software are copied from a real console (the Dump page)
}

// Systems lists every console, supported ones first.
var Systems = []System{
	{ID: "leappad2", Name: "LeapPad2", Folder: "LeapPad2", Screen: "480 x 272", Chip: "Nexell NXP3200", Supported: true,
		Note: "Runs the tablet's own software: home screen, sound, cartridges.", Rotate: 3,
		Dump: "Over the tablet's USB cable, through the same link LeapFrog Connect uses (its driver must be installed; close LeapFrog Connect first). Turn the tablet on, plug it in and wait for its \"connected\" screen. A cartridge takes a minute or two; the system software, with the tablet's apps, up to fifteen minutes."},
	{ID: "clickstart", Name: "ClickStart", Folder: "ClickStart", Screen: "320 x 240", Chip: "SunPlus SPG240", Supported: true,
		Note: "Runs the console's built-in software and cartridges with mouse, keyboard, profiles, music, speech and save states.",
		Dump: "The ClickStart only plugs into a television: it has no USB link, so its cartridges and BIOS cannot be copied through the console."},
	{ID: "vsmile", Name: "V.Smile", Folder: "VSmile", Screen: "320 x 240", Chip: "SunPlus SPG2xx", Supported: true,
		Note: "VTech's TV learning console: its system ROM and cartridges, with the joystick.",
		Dump: "The V.Smile only plugs into a television: its cartridges and system ROM can only be copied with a cartridge or chip reader."},
	{ID: "vsmilemotion", Name: "V.Smile Motion", Folder: "VSmileMotion", Screen: "320 x 240", Chip: "SunPlus SPG2xx", Supported: true, Carts: "VSmile",
		Note: "The V.Smile Motion's system ROM with the V.Smile's cartridges (the motion joystick plays as the ordinary one).",
		Dump: "Like the V.Smile, it has no link to a PC: cartridges and the system ROM need a cartridge or chip reader."},
	{ID: "vsmilebaby", Name: "V.Smile Baby", Folder: "VSmileBaby", Screen: "320 x 240", Chip: "SunPlus SPG2xx", Supported: true,
		Note: "VTech's baby console: its 8 MB system ROM and V.Smile Baby cartridges, with the keypad and its mode switch.",
		Dump: "The V.Smile Baby only plugs into a television: cartridges and the system ROM need a cartridge or chip reader."},
	{ID: "telestory", Name: "Telestory", Folder: "Telestory", Screen: "320 x 240", Chip: "SunPlus SPG2xx", Supported: true,
		Note: "JAKKS Pacific's TV storybook: put each book's ROM in Cartridges\\Telestory. No firmware needed.",
		Dump: "The Telestory only plugs into a television: its book cartridges can only be copied with a cartridge reader."},
	{ID: "plugnplay", Name: "Plug & Play", Folder: "PlugNPlay", Screen: "320 x 240", Chip: "SunPlus SPG2xx", Supported: true,
		Note: "JAKKS Pacific's Plug It In & Play TV Games: put each game's ROM file in Cartridges\\PlugNPlay. No firmware needed.",
		Dump: "Plug & Play TV games have no USB link: their ROM chips are read with a chip programmer."},
	{ID: "smartv", Name: "SmarTV Adventures", Folder: "SmarTV", Screen: "320 x 240", Chip: "SunPlus SPG288", Supported: true,
		Note: "Kid Connection's SmarTV Adventures TV learning system (SPG288): put each cartridge's ROM (.bin) in Cartridges\\SmarTV. No firmware needed.",
		Dump: "SmarTV Adventures only plugs into a television: its cartridges can only be copied with a cartridge reader."},
	{ID: "mobigo2", Name: "MobiGo 2", Folder: "MobiGo2", Screen: "320 x 240", Chip: "Generalplus GPL16250", Supported: true, Carts: "MobiGo",
		Note: "VTech's handheld with touch screen and keyboard: home menu, built-in games, cartridges, sound, motion and save states.",
		Dump: "Hopper puts a small copier program on the MobiGo 2 over USB in place of its first built-in game; started with a cartridge in, it copies the cartridge into the console's memory, and Hopper brings it in and puts the game back. Read the note (i) for the steps."},
	{ID: "mobigo", Name: "MobiGo", Folder: "MobiGo", Screen: "320 x 240", Chip: "Generalplus GPL16250", Supported: true,
		Note: "The first MobiGo: system software and cartridges, with the same controls and save states as the MobiGo 2.",
		Dump: "As the MobiGo 2: not worked out yet."},
	{ID: "vreader", Name: "V.Reader", Folder: "VReader", Screen: "480 x 272", Chip: "Nuvoton W55VA91", Supported: true,
		Note: "VTech's e-reader: its own menu from your update card, touch, buttons, sound, book cartridges and save states.",
		Dump: "Hopper makes an SD card from your V.Reader update image; the V.Reader starts from it and copies each book you put in onto the card, installing nothing. Then bring the books in. Read the note (i) for the steps."},
	{ID: "didj", Name: "Didj", Folder: "Didj", Screen: "320 x 240", Chip: "LeapFrog LF1000 (MagicEyes Pollux)", Supported: true,
		Note: "LeapFrog's 2008 handheld: its own menu and profiles from your flash dump, buttons, sound, 3D and cartridges.",
		Dump: "Not ready. Over USB a Didj shows only its storage area; its system and cartridges need a helper on the console, as with the V.Reader."},
	{ID: "explorer", Name: "Leapster Explorer", Folder: "LeapsterExplorer", Screen: "320 x 240", Chip: "LeapFrog LF1000", Supported: true,
		Note: "LeapFrog's 2010 handheld, the Didj's successor: its own menu from the packages LeapFrog Connect downloads, with touch, buttons and sound, and its cartridges (also those kept with the LeapPad2's). Save states work. Games that need LeapFrog's Lightning package do not start yet.",
		Dump: "Not ready through Hopper yet. Its system software is the set of packages LeapFrog Connect downloads (Firmware Base.lfp, Firmware Bulk Empty.lfp and the language packs)."},
	{ID: "ixl", Name: "iXL", Folder: "iXL", Screen: "320 x 240", Chip: "Nuvoton W55VA91", Supported: true,
		Note: "Fisher-Price's 2010 handheld, on the V.Reader's chip: its own menu, music, photos, stories and games from Fisher-Price's DeviceFiles package, with titles from the iXL PC discs.",
		Dump: "Not needed: the iXL's titles install from its PC discs (.iso or .bin images), which Hopper reads directly. Discs that came with an SD card hold only the PC software."},
	{ID: "innotab2", Name: "InnoTab 2", Folder: "InnoTab2", Screen: "480 x 272", Chip: "Generalplus GPL32900", Supported: true, Carts: "InnoTab",
		Note: "VTech's 2012 tablet: its own sign-in and home screens from your memory dump, touch, buttons, sound, cartridges, the camera (your PC's pictures) and save states.",
		Dump: "Not ready through Hopper. The memory dump (userdata.bin) is read from the tablet's eMMC chip with a hardware reader."},
	{ID: "ios", Name: "iOS apps", Folder: "iOS", Screen: "1024 x 768", Chip: "Apple A5 (32-bit ARM), apps only", Supported: true,
		Note: "32-bit iPad apps (.ipa), run without Apple's firmware: Hopper supplies the parts of iOS they use. Each app shows how far it has been tried.",
		Dump: "No firmware is needed. Put decrypted .ipa files in Cartridges\\iOS; copies straight from the App Store are encrypted and cannot run. iOS apps each use different parts of the system, so Hopper keeps a list of the apps it has been tried with:"},
	{ID: "smartcycle", Name: "Smart Cycle", Folder: "SmartCycle", Screen: "960 x 600", Chip: "Android tablet games (32-bit ARM, Unity)", Supported: true,
		Note: "Fisher-Price's 2015 Think & Learn Smart Cycle: its Android games (.apk with .obb, or .xapk) run on Hopper's Android side, with the keyboard or a controller as the bike: Up pedals (Shift harder), Left and Right steer, W A S D the joystick, Enter its button, Z and X the handlebar buttons, and the mouse touches the screen. Tech City, SpongeBob SquarePants, Hot Wheels, Blaze and the Monster Machines and Barbie Dreamtopia start and race, drawn by the PC's graphics card. Each game shows its own licence agreement the first time.",
		Dump: "No firmware is needed: the bike only sends pedalling, steering and buttons to the tablet. Put each game's .xapk (or its .apk with the .obb file beside it) in Cartridges\\SmartCycle. A tablet that has a game installed holds the .apk under /data/app and the .obb in Android/obb."},
	{ID: "leapfrogapps", Name: "LeapFrog tablet apps", Folder: "LeapFrogApps", Screen: "1024 x 600", Chip: "Android apps (32-bit ARM) on LeapFrog's engine", Supported: true,
		Note: "The games and e-books of LeapFrog's Android tablets (LeapPad Epic, Platinum, Ultra and Academy): each .apk runs on Hopper's Android side with LeapFrog's own engine, its pictures, sound and narration. The mouse touches the screen; arrows are the joystick, Z and X the A and B buttons, H Hint, Backspace Back. Apps made with Adobe AIR or other makers' engines do not run yet.",
		Dump: "No firmware is needed. Put each app's .apk in Cartridges\\LeapFrogApps (folders inside it, such as Games and E-books, are read too). A tablet holds its installed apps under /data/app."},
	{ID: "innotabapps", Name: "InnoTab MAX apps", Folder: "InnoTabApps", Screen: "1024 x 600", Chip: "Android apps (32-bit ARM) on VTech's InnoTab layer", Supported: true,
		Note: "VTech's Learning Lodge games and e-books built for the InnoTab MAX, an Android tablet (packages com.vtech.innotab.title.*): each .apk runs on Hopper's Android side as the native activity it is, with VTech's InnoTab layer drawing and playing the sound. The mouse touches the screen; arrows are the direction pad, Z the OK button, Backspace Back. Early: Waiter Dash reaches its title screen with music.",
		Dump: "No firmware is needed. Put each app's .apk in Cartridges\\InnoTabApps (folders inside it are read too). These are not InnoTab 1, 2 or 3 downloads, which are a different format."},
	{ID: "leappad1", Name: "LeapPad (original)", Folder: "LeapPad", Screen: "no screen: page pictures", Chip: "LeapFrog ASIC (8051 core)", Supported: true,
		Note: "The 1999 LeapPad with its book cartridges: the cartridge's own system software runs; touch GO, then the page pictures. Music, speech and the volume buttons work; the books' voices and the unit's own sounds need its base ROM.",
		Dump: "Each book cartridge carries its own system software. For the books' voices and the unit's own sounds, put a dump of your LeapPad base unit's ROM in Firmware\\LeapPad (it holds the speech codebook). Put the cartridge dump (.bin) in Cartridges\\LeapPad and the book's page pictures (scans of each open spread with their margins, named with the first page number, like \"Pages 10-11.png\") in a folder with the same name next to it. If your scans are framed differently, Show touch areas on the play bar shows where the book expects things, and an align.txt in that folder can move them. The LeapPad has no USB link, so cartridges cannot be copied through the console."},
	{ID: "ltleappad", Name: "LittleTouch LeapPad", Folder: "LittleTouch", Screen: "no screen: page pictures", Chip: "LeapFrog ASIC (8051 core)", Supported: true,
		Note: "LeapFrog's 2004 LeapPad for babies and toddlers: no pen, the book lies on a grid of touch switches. Click the page where a finger would touch; GO is at the page's outer edge.",
		Dump: "Put the LittleTouch LeapPad's ROM (littletouchleappadbios.bin) in Firmware\\LittleTouch: its kernel starts the books. Put the book cartridge dumps (.bin) in Cartridges\\LittleTouch and each book's page pictures (scans of each open spread, named like \"Pages 04-05.png\", and the front cover as Cover.png) in a folder with the same name next to it. The LittleTouch has no USB link, so cartridges cannot be copied through the console."},
	{ID: "beena", Name: "Advanced Pico Beena", Folder: "Beena", Screen: "704 x 480 (TV)", Chip: "Sega Toys 9H0-0008 (big-endian ARM7)", Supported: true,
		Note: "Sega Toys' 2005 learning console: the real BIOS and Storyware cartridges with the picture, the pen (the mouse), the book's pages (keys 1-6) and both pads. Speech, music (with the wave ROM 9h0-0008.midipcm.ic1 in the firmware folder; a stand-in synthesizer without it), the SD card reader and save states work.",
		Dump: "Put the Beena's BIOS (9h0-0008.bios.ic1, 128 KB, read from the console's chip) and its sound ROM (9h0-0008.midipcm.ic1) in Firmware\\Beena, and cartridge dumps (.bin) in Cartridges\\Beena. The Beena has no USB link, so cartridges are read with a ROM reader."},
	{ID: "pixter", Name: "Pixter Color", Folder: "Pixter", Screen: "160 x 160", Chip: "Sharp LH75411 (ARM7TDMI)", Supported: true,
		Note: "Fisher-Price's 2005 colour Pixter: its console ROM and cartridges (.pci dumps), with the stylus, the printed buttons under the screen, sound effects, the melody chips' tunes and save states.",
		Dump: "Put the Pixter Color's console ROM (a .pci dump, such as PixterColor_ConsoleROM_stn.pci) in Firmware\\Pixter and cartridge dumps (.pci) in Cartridges\\Pixter. The .pci format comes from Dmitry Grinberg's Pixter preservation work, which reads the ROMs with a chip reader and records each melody chip's tunes. The Pixter has no link to a PC."},
	{ID: "pixterclassic", Name: "Pixter", Folder: "PixterClassic", Screen: "80 x 80", Chip: "Sunplus GPLB3x (6502)", Supported: true,
		Note: "Fisher-Price's original 2000 Pixter: its console ROM and cartridges (.pci dumps), with the stylus, sound effects, the melody chips' tunes, the EEPROM (calibration) and save states. With only the Plus's or the 2.0's console ROM in the folder, it is that model (the Plus keeps drawings in its flash; the 2.0's infrared link is not emulated).",
		Dump: "Put the Pixter's console ROM (PixterClassic_ConsoleROM_Classic.pci, or the Plus's or 2.0's) in Firmware\\PixterClassic and cartridge dumps (PixterClassic_*.pci) in Cartridges\\PixterClassic. The .pci format comes from Dmitry Grinberg's Pixter preservation work. The Pixter has no link to a PC."},
	{ID: "pixtermulti", Name: "Pixter Multimedia", Folder: "PixterMulti", Screen: "160 x 160", Chip: "Sharp LH79524 (ARM720T)", Supported: true,
		Note: "Fisher-Price's 2005 Pixter with video: its console ROM and NAND cartridges (.pci dumps), with the stylus, the pad and A/B buttons, sound, the save memory and save states.",
		Dump: "Put the Pixter Multimedia's console ROM (PixterMulti_ConsoleROM.pci) in Firmware\\PixterMulti and its cartridge dumps (PixterMulti_*.pci) in Cartridges\\PixterMulti. The .pci format comes from Dmitry Grinberg's Pixter preservation work."},
	{ID: "vflash", Name: "V.Flash", Folder: "VFlash", Screen: "512 x 240 (TV)", Chip: "VTech ARM926 with a CD drive", Supported: true,
		Note: "VTech's 2006 CD console (the V.Smile Pro in Europe): its boot ROM and disc images, with the joystick and its buttons, and save states. Games start and reach their titles and menus, with their sound effects; playing them, the 3D pictures, music and speech are still to come.",
		Dump: "Put the V.Flash boot ROM (a 2 MB file, such as 70004.bin) in Firmware\\VFlash and the discs (BIN/CUE images, or the .7z they come in) in Cartridges\\VFlash. Any PC CD drive copies a disc: see Copy the disc on the Dump page."},
	{ID: "iquest", Name: "iQuest", Folder: "iQuest", Screen: "90 x 64", Chip: "LeapFrog ASIC (8051 core)", Supported: true,
		Note: "LeapFrog's 2003 handheld with a keyboard: its system ROM's main menu (Chapter Challenge, Pop Quiz, Address Book, Schedule, Notepad, Dictionary, Calculator, Anagram Game, Options) on the mono screen, with the 2002 cartridges' textbook content. The PC keyboard is its keyboard (letters, digits, arrows, Enter, Backspace for Del, Esc for Menu). Music, sound effects and speech play through the LeapPad's sound unit, which the iQuest shares. Save states work. The iQuest 4.0 cartridges are not read yet.",
		Dump: "Put the iQuest's system ROM (a 4 MB .bin file read from its flash chip) in Firmware\\iQuest. Put cartridge dumps (.bin) in Cartridges\\iQuest. The iQuest has no USB link Hopper can use, so the ROM and its cartridges need a chip or cartridge reader."},
	{ID: "zippity", Name: "Zippity", Folder: "Zippity", Screen: "640 x 480 (TV)", Chip: "GeneralPlus GPL32300A (ARM926)", Supported: true,
		Note: "LeapFrog's 2009 TV learning system. Early work: the console starts from its NAND dump, reads a cartridge, copies the cartridge's files into its own storage and starts the cartridge's program. Backgrounds and most pictures draw (some sprites are still wrong), sound plays through the console's sound unit, and which remote button is which is not known yet (the arrow keys and Home send the first remote's buttons). Save states work. A cartridge takes about 45 seconds of emulated time to start.",
		Dump: "Put the Zippity's NAND dump (the whole MT29F2G08 chip with its spare bytes: a 276,824,064-byte .bin) in Firmware\\Zippity, and cartridge dumps (each 64 MB chip with its spare bytes: 69,206,016-byte .bin files) in Cartridges\\Zippity. The console changes its NAND when it copies a cartridge's files; Hopper keeps that copy in Storage\\Zippity and never changes your dump."},
	{ID: "n64", Name: "Nintendo 64", Folder: "N64", Screen: "320 x 240 (TV)", Chip: "NEC VR4300 with the Reality Coprocessor", Supported: true,
		Note: "Early work: the processor, the RSP and the RDP (drawn in software), sound, the first controller, cartridge saves (EEPROM, SRAM, FlashRAM) and save states. No BIOS is needed. Keyboard: arrows the stick, X A, C B, Z Z, Enter Start, Q L, E R, I J K L the C buttons, T F G H the d-pad.",
		Dump: "Put cartridge images (.z64, .n64 or .v64: any byte order, or a .zip holding one) in Cartridges\\N64. They come from your own cartridges with a cartridge reader."},
	{ID: "nes", Name: "NES", Folder: "NES", Screen: "256 x 240 (TV)", Chip: "Ricoh 2A03 (6502) with the 2C02 picture processor", Supported: true,
		Note: "Early work: the Nintendo Entertainment System (NTSC). Pictures, sound, battery saves (kept in Storage\\NES) and save states work, with the common cartridge boards (Nintendo's NROM, MMC1-5, UxROM, CNROM, AxROM and TxSROM, and the Tengen, Color Dreams, AVE, Camerica, HES, Jaleco, Taito, Sunsoft, Bandai and Konami VRC1 boards); a cartridge on another board says which it needs. No BIOS is needed. Keyboard: arrows the d-pad, X A, Z B, Enter Start, Shift Select; a controller plays as an NES pad.",
		Dump: "Put cartridge images (.nes iNES files, or a .zip holding one) in Cartridges\\NES. They come from your own cartridges with a cartridge reader."},
	{ID: "snes", Name: "Super Nintendo", Folder: "SNES", Screen: "256 x 224 (TV)", Chip: "Ricoh 5A22 (65C816) with the S-PPU and the Sony SPC700 sound module", Supported: true,
		Note: "Early work: the Super Nintendo (NTSC). Pictures (all eight background modes, including Mode 7), sound, battery saves (kept in Storage\\SNES) and save states work, for cartridges without an extra chip and, early, with the Super FX (Star Fox, Yoshi's Island), the SA-1 (Super Mario RPG, Kirby Super Star) and the OBC1 (Itchy & Scratchy). DSP-1 games (Super Mario Kart, Pilotwings) play with their 3D views. Games that need another chip say which. No BIOS is needed: Hopper has its own stand-in for the sound module's start-up program. Keyboard: arrows the d-pad, X A, Z B, S X, A Y, Q L, W R, Enter Start, Shift Select; a controller plays as a Super Nintendo pad.",
		Dump: "Put cartridge images (.sfc or .smc, with or without a copier header, or a .zip holding one) in Cartridges\\SNES. They come from your own cartridges with a cartridge reader."},
	{ID: "gbc", Name: "Game Boy Color", Folder: "GBC", Screen: "160 x 144", Chip: "Sharp SM83 at 4 or 8 MHz", Supported: true,
		Note: "Early work: Nintendo's 1998 handheld, which also plays the original Game Boy's cartridges (in shades of grey). Pictures, the four sound channels, battery saves (kept in Storage\\GBC), the cartridge clock and save states work, with the common cartridge boards (MBC1, MBC2, MBC3 and MBC5); a cartridge on another board says so. The link cable, the infrared port and rumble are not emulated. No BIOS is needed. Keyboard: arrows the d-pad, X A, Z B, Enter Start, Shift Select; a controller plays as well.",
		Dump: "Put cartridge images (.gbc or .gb, or a .zip holding one) in Cartridges\\GBC. They come from your own cartridges with a cartridge reader."},
	{ID: "arcade", Name: "Arcade", Folder: "Arcade", Screen: "depends on the game", Chip: "each board its own (Z80, 68000 and others)", Supported: true,
		Note: "Early work: arcade boards, one family at a time. So far Namco's Pac-Man board (Pac-Man, Puck Man), Galaga board (Galaga, Bosconian, Dig Dug, Xevious: the arrows, Z fires or pumps, X drops Xevious's bombs, F2 the test menu) and Pole Position board (Pole Position, Pole Position II: left and right or the left stick turn the wheel, Z the gas, X the brake, up and down or C shift between high and low gear, F2 the test menu; a coin starts the game, and Pole Position II's course is chosen with the wheel and the gas) and Williams' board (Defender, Stargate, Robotron: 2084, Joust, Bubbles, Sinistar: the arrows move; Defender and Stargate: Z fires, X or right is the thrust, D or left turns round, C the smart bomb, A hyperspace, S Stargate's Inviso; Robotron fires with I J K L, or on a controller with the right stick or A B X Y; Joust: Z flaps; Sinistar: Z fires, X the Sinibombs; F2 the settings, or the tests with down held; each checks itself for some seconds when it starts, and twice the first time) and Sega's System 16 (Shinobi, Altered Beast, Golden Axe: the arrows, Z attacks, X jumps, C is the magic; Altered Beast: Z punches, X kicks, C jumps; F2 the test menu; a set whose processor is encrypted needs its .key file in the zip; more games of the board load and are untested) and Nintendo's Donkey Kong board (Donkey Kong, Donkey Kong Jr., Donkey Kong 3, Radar Scope, Mario Bros.: the arrows, Z jumps or fires; Mario Bros. opens its test menu when F2 is held down while the game starts) and Sega's Model 3 (Star Wars Trilogy, swtrilgy and swtrilgya; Sega Rally 2, srally2: left and right steer, Z the gas, X the brake, up and down shift gears, C the hand brake, A the view; Daytona USA 2, daytona2, and Scud Race, scudau (an older set list's scud.zip): the same driving keys, A, C, S and D the four view buttons, starting as a single cabinet; Virtua Fighter 3, vf3c (vf3.zip): the arrows move, Z X C its buttons; and the other Model 3 sets in the usual lists, found by the files in each zip (Virtua Striker 2, Fighting Vipers 2, Spikeout, Harley-Davidson, Emergency Call Ambulance, Magical Truck Adventure, Dirt Devils, Daytona USA 2 Power Edition, Le Mans 24 (a single cabinet on its network board), Virtual On 2 and more; driving games use the driving keys, with up and down shifting gears, the rest the joystick and buttons; The Lost World, The Ocean Hunter and L.A. Machineguns aim with the arrows or the left stick and fire with Z; Ski Champ leans and swings the skis with the arrows, Z and X are the poles, A and D choose and Start decides; Magical Truck Adventure pumps its lever with up and down, Z the foot pedal; Virtual On 2's two levers move together with the arrows, Z and X fire the left and right weapons and both together the centre one, C dashes, A and S turn and D jumps); with a controller, the left stick steers and works the pedals; all with sound and music and save states); Sega's Model 2C (The House of the Dead, hotd and hotdo: the arrows or the left stick aim, Z shoots, X reloads; Behind Enemy Lines, bel: the arrows or the left stick aim, Z shoots, X fires a missile; Sega Touring Car Championship, stcc, and Over Rev, overrev: the driving keys, A and C the views; Wave Runner, waverunr: left and right steer and lean, Z the throttle, A the view; Sega Water Ski, segawski: left and right slide, Z and X pitch, up, down and Start choose; Top Skater, topskatr: left and right lean, up and down slide, Z and X jump off the front and the tail, A and S choose); Sega's Model 2A (Virtua Fighter 2, vf2: the arrows move, Z X C punch, kick and guard; Sega Rally Championship, srallyc: the driving keys, C the hand brake, A the view; Virtua Cop 2, vcop2: as The House of the Dead; Manx TT Superbike, manxtt, and Motor Raid, motoraid: left and right lean, Z the throttle, X the brake, up and down shift gears on Manx TT, C punches and A kicks on Motor Raid; Sky Target, skytargt: the arrows fly, Z the gun, X missiles, C the view; Dynamite Cop, dynamcop: the arrows and Z X C); Sega's Model 2B (Fighting Vipers, fvipers, Last Bronx, lastbrnx, and Dead or Alive, doa: the arrows and Z X C; Virtual On, von: as Virtual On 2; Indy 500, indy500: the driving keys; Gunblade NY, gunblade, and Rail Chase 2, rchase2: the arrows or the left stick aim, Z shoots; Zero Gunner, zerogun: the arrows and Z X C); the original Model 2 (Daytona USA, daytona: the driving keys, up and down shift gears, A and C the views; Virtua Cop, vcop: as Virtua Cop 2; Desert Tank, desert: left and right steer, up and down the pedals, Z the machine gun, X the cannon, C reverse, A the view; their zips, or one beside them, need the control board's epr-14869c.25 or epr-17181.006) and Sega's Whitestar pinball (The Lost World: Jurassic Park, jplstw22: its dot-matrix display and sound, no table; Z and X are the flippers, A the red volume button). SNK's Neo Geo cartridges (Metal Slug, Samurai Shodown, King of Fighters and the rest, by their files; new: ten have been seen in play for a few minutes): the arrows, and Z X C A for the buttons A B C D; F2 opens the board's settings menu. Capcom's CPS-1 and CPS-2 (Final Fight, Street Fighter II, Marvel vs. Capcom and the rest, by their files): the arrows, and Z X C A S D for buttons 1-6, which in a fighting game are the three punches and then the three kicks; F2 opens the test menu, on most CPS-1 games when it's held down while the game starts. Keyboard: arrows the joystick, Z X C A S D buttons 1-6, 1 or Enter Start, 2 player 2 Start, I J K L player 2's joystick and the number pad's 1-6 (Num Lock on) player 2's buttons, 5 or Backspace a coin, 6 a coin in the second slot, 9 the service switch, F2 the test (operator menu) button; a controller plays too (A B X Y and the bumpers buttons 1-6, Start Start, either trigger a coin; its left stick is Star Wars' flight stick).",
		Dump: "Put each game's ROM set, a .zip named as in the usual arcade ROM set lists (pacman.zip, puckman.zip), in Cartridges\\Arcade. A set that shares files with its parent (Pac-Man with Puck Man) also finds them in the parent's zip. Neo Geo games also need the board's own ROMs, neogeo.zip, in the same folder. Galaga, Bosconian, Dig Dug, Xevious and Pole Position also need the programs of Namco's custom chips, 50xx.bin to 54xx.bin, in the game's zip or any zip beside it (namco51.zip and so on). CPS-2 games also need their decryption: a 20-byte key file such as ssf2t.key, or the tables that old sets have (sfxex.03c and so on), in the zip or beside it in a zip named like ssf2t-tables.zip. The ROM chips are read from your own boards with an EPROM reader."},
	{ID: "pico", Name: "Sega Pico", Folder: "Pico", Screen: "320 x 224 (TV)", Chip: "Motorola 68000 with the Mega Drive's video chip", Supported: true,
		Note: "Early work: Sega's 1994 learning console. The mouse is the pen on the drawing pad; hold Shift to put the pen on the Storyware book's page instead. Page Up and Page Down (or 0-6) turn the book's pages, the arrows are the direction buttons and X, Space or Enter the red button. Pictures, the tone generator, the ADPCM speech chip and save states work. No BIOS is needed.",
		Dump: "Put cartridge images (.md or .bin, or a .zip holding one) in Cartridges\\Pico. They come from your own cartridges with a Mega Drive cartridge reader (Pico cartridges have the same connector inside)."},
	{ID: "leapster", Name: "Leapster", Folder: "Leapster", Screen: "160 x 160", Chip: "ARCtangent-A5 (LeapFrog ASIC)", Supported: true,
		Note: "Early work: LeapFrog's 2003 handheld. The BaseROM's start-up plays and all 73 USA cartridges tried run, most at several times real speed (the busiest, such as Sonic X, at about twice). The screen, stylus, timers, save EEPROM (kept in Storage\\Leapster), music, sound effects, speech and save states work. Keyboard: arrows the d-pad, X or Enter A, Z B, H Hint, Esc Home, P Pause, + and - volume; 1-3 press the inputs still being identified. The mouse is the stylus.",
		Dump: "Put the Leapster's BaseROM (a 2 MB .bin file, such as 155-10072-a.bin) in Firmware\\Leapster and cartridge dumps (.bin, or a .zip holding one) in Cartridges\\Leapster."},
	{ID: "leapstergs", Name: "LeapsterGS", Folder: "LeapsterGS", Screen: "320 x 240", Chip: "Nexell NXP3200",
		Note: "Same chip and firmware family as the LeapPad2. Planned next."},
	{ID: "leappadultra", Name: "LeapPad Ultra", Folder: "LeapPadUltra", Screen: "1024 x 600", Chip: "Nexell NXP4330",
		Note: "Newer chip family. Planned."},
}

// CartFolder is the sub-folder of Cartridges that holds this console's games.
func (s System) CartFolder() string {
	if s.Carts != "" {
		return s.Carts
	}
	return s.Folder
}

// SystemByID finds a system; ok is false for an unknown ID.
func SystemByID(id string) (System, bool) {
	for _, s := range Systems {
		if s.ID == id {
			return s, true
		}
	}
	return System{}, false
}
