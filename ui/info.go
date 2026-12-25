package ui

// Notes: the small "i" marks. Clicking one opens a short explanation in
// plain words; clicking anywhere (or the mark again) closes it. A mark is
// drawn wherever a note exists for the thing's name, so adding an entry to
// notes is all it takes to give something a note.

type note struct{ title, text string }

var notes = map[string]note{
	"page:Games":        {"Your games", "Every console Hopper knows has a tile here, followed by your games for it. \"Turn on\" starts the console by itself; clicking a game starts the console with that game in it.\n\nA console marked \"needs firmware\" has to be set up once first (Set up page). Games are cartridge files in the Cartridges folder: \"Open games folder\" shows it, and the Dump page can copy your own cartridges into it.\n\nThe tabs along the top show one console at a time. A file in a console's folder that Hopper does not recognise as one of its games is named at the top of that console's tab. To find a game, just start typing part of its name; Esc clears the search.\n\nUnder each game is how long you have played it and when. The star in the corner of its picture makes it a favourite: favourites are listed first. The games you played last have a row of their own at the top.\n\nContinue: when you close a game, Hopper keeps the moment. \"Continue\" takes you back to it; \"Restart\" starts the game from the beginning. Each console keeps one such moment, for the game closed last, because going back also puts the console's own memory back to how it was then.\n\nReset progress: point at a game and click \"Reset progress\" above its buttons, then click it again (it turns red) to confirm. The game starts over from the beginning: its \"Continue\" moment and its own save file are reset. On a console's tile, \"Reset progress\" resets every game of that console, its save slots and the console's own memory (its profiles and the saves games keep inside it), so it starts as if new; that is also how to reset games that save inside the console's memory (LeapPad2, MobiGo 2, the Explorer family, V.Reader, iXL, InnoTab 2, ClickStart and Beena). While a game is running, \"Reset progress\" at the end of the buttons under it does the same for that game and starts it again. Nothing is lost for good: the files move to Storage\\<console>\\Erased, from where you can move them back.\n\nYour own picture for a game: put a PNG or JPG with the same name next to the game's file in the Cartridges folder."},
	"lib:firmware":      {"Needs firmware", "A console's firmware is its own built-in software. Hopper does not come with any: it uses the software from your own console.\n\nOpen the Set up page and look for this console's card. It says what is needed and has a button to add it. You only do this once."},
	"page:Save states":  {"Save states", "A save state freezes the console exactly as it is: the game, the screen, everything. Loading one takes you straight back to that moment, even after closing Hopper.\n\nThere are eleven numbered places for each console, plus a quick one on the keyboard (Quick save and Quick load on the Controls page). A state belongs to the game that was running when it was saved, so start that game before loading it. Loading also puts the console's own storage back to how it was then.\n\nThe files are in Storage, in each console's States folder. LeapPad2 states are 10 to 40 MB each and lean on one shared \"base\" file of about 180 MB kept next to them, so keep that file with them. The other consoles' states are small."},
	"set:Colours":       {"Colours", "The colours of Hopper's own windows: Pond (blue-green), Midnight (near black, the most contrast) or Plum. The games' pictures are not changed."},
	"set:Size":          {"Size", "Makes Hopper's text and buttons larger. Pages that no longer fit the window scroll: use the mouse wheel or the bar at the right."},
	"set:Keep my place": {"Keep my place", "When you close a game, Hopper saves the moment, and the game's tile then offers \"Continue\". Each console keeps one such moment, for the game closed last. Switch this off if you would rather every game always started from the beginning."},
	"set:Rewind":        {"Rewind", "While a ClickStart or MobiGo game runs, Hopper quietly remembers the last two minutes. Hold the Rewind key and the game runs backwards, five times as fast; let go and you carry on from there. Good for a missed jump or a wrong tap.\n\nOn the MobiGo it cannot go back past a moment when the game saved its progress. The LeapPad2 and V.Reader are too large to remember this way: use save states there. If a MobiGo game runs slowly on your PC, switch this off."},
	"page:Controls":     {"Controls", "The left column is the console's buttons, the right column is Hopper's own keys. To change one, click its box and press the key or controller button you want. Esc keeps the old one; Delete leaves it without a key.\n\nThe mouse is your finger: click or drag on the picture to touch the screen. The notes on the right list the extra keys each console has."},
	"page:Settings":     {"Settings", "How the picture looks and how the console runs. Changes take effect at once and are remembered. Each setting with an \"i\" has its own note."},
	"page:Set up":       {"Set up", "Each console needs its own built-in software (its firmware) before it can be turned on. Hopper comes with none: you add yours here, once.\n\nA green dot means the console is ready. A red dot means something is still needed; the card says what, and its button lets you choose the file or folder. Not sure what a card is asking for? Click its \"i\"."},
	"page:Dump":         {"Dump", "\"Dumping\" means copying a cartridge, or a console's built-in software, into a file on your PC so Hopper can use it.\n\nHopper does this over the console's own USB cable: you plug the console in, press a button here, and the copy appears in your games (or in Set up). Nothing is opened or taken apart, and nothing on the console or cartridge is changed.\n\nEach console's card says what to plug in and when. \"Not possible yet\" means no way over USB has been found for that console so far."},
	"page:Console":      {"Console", "For the curious: this is the LeapPad2's service port, a text window into the Linux system it runs. Nothing here is needed for playing. Click in it and type to use its command line once the tablet has started."},
	"page:Status":       {"Status", "A plain list of what the emulated LeapPad2 can and cannot do yet, part by part. The Docs folder next to Hopper has the same for the other consoles."},

	"setup:LeapPad2":   {"LeapPad2 firmware", "The easiest way: install LeapFrog Connect (LeapFrog's free program), plug in your LeapPad2 and let it update. Connect keeps the downloaded system software on your PC; \"Find Connect's downloads\" looks for it and builds what Hopper needs.\n\nIf you already have a Hopper firmware folder or zip, choose it with the other buttons. You can also copy the software straight from your tablet on the Dump page.\n\n\"System only\" means Hopper has the tablet's kernel and system but not Connect's other downloads (the language pack and the built-in apps). A tablet set up from that stops at its \"Download and install LeapFrog Connect\" screen, as a real one does; \"Find Connect's downloads\" adds them."},
	"setup:ClickStart": {"ClickStart BIOS", "The ClickStart's built-in software is called its BIOS: one file of 8 MB read out of the console's memory chip. LeapFrog offers no download of it, and the console has no USB port, so it has to be read with a chip reader. If you have that file (a .bin, or a .zip holding it), choose it here."},
	"setup:MobiGo 2":   {"MobiGo 2 firmware", "The MobiGo 2 keeps its software on three memory chips, so Hopper needs three files: a small one of 128 KB, one of 2 MB and a large one of 132 MB. Put them in one folder (or one zip) and choose it; Hopper tells them apart by size, so their names do not matter."},
	"setup:MobiGo":     {"MobiGo system ROM", "The first MobiGo keeps its software on one chip: a single file of 8 MB. Choose that file (a .bin, or a .zip holding it). Its cartridges are the same as the MobiGo 2's and are shared between the two."},
	"setup:V.Reader":   {"V.Reader update card", "VTech published an update card for the V.Reader: an SD card that holds the console's whole system. Hopper starts the V.Reader from an image of that card (one large file, about 256 MB).\n\nChoose that file here. Hopper copies it and keeps a second copy as the console's own memory, so the name and settings you enter on the V.Reader are still there next time."},
	"setup:Updates":    {"Updates", "Hopper can look for a newer version of itself and install it. Only the program is replaced; your firmware, games, saves and settings stay as they are."},

	"dump:leappad2":   {"Copying from a LeapPad2", "1. Install LeapFrog Connect once, so Windows knows the tablet. Then close it.\n2. For a cartridge: push it into the tablet.\n3. Turn the tablet on and plug in its USB cable. Wait for the tablet's \"connected\" screen.\n4. Press \"Copy the cartridge\" (a minute or two) or \"Copy the system software\" (up to fifteen minutes).\n\nThe game appears on the Games page under its own name. Hopper only reads from the tablet; nothing on it changes.\n\nIf Hopper says no tablet was found, unplug the cable, plug it in again and wait for the \"connected\" screen before pressing the button."},
	"dump:mobigo2":    {"MobiGo 2: copying a cartridge", "The MobiGo 2 does not offer its cartridge over USB, so Hopper puts a small copier program of its own on the console for a moment: it takes the place of the console's first built-in game (Hamster Highway on most consoles), copies the cartridge into the console's memory when started, and Hopper then brings the copy in and puts the game back.\n\nYou need the MobiGo 2's USB cable and about 20 MB free on the console (delete a downloaded game if it says it is full). Windows will ask whether Hopper may make changes: Hopper needs that to use the MobiGo's drive.\n\n1. Switch the MobiGo on and connect it to the PC with the USB cable. Wait for its USB screen.\n2. Press \"Put the copier on the MobiGo\". Hopper first saves the console's own game in its Dump folder, then puts the copier in its place.\n3. Unplug the cable. Put the cartridge in (firmly). On the menu, start Hamster Highway and choose Easy (its title screen is still the usual one; the game itself is the copier). The screen stays still for about a minute while the copier works; then the menu comes back.\n4. Connect the cable again and press \"Bring in the cartridge\". The cartridge goes into your games and the MobiGo gets its own game back.\n\nCopy more cartridges by starting again at step 2. If anything goes wrong, \"Put the MobiGo back as it was\" restores the game. Never unplug the cable while Hopper is writing to the MobiGo.\n\nThe copier was tested in Hopper's emulated MobiGo 2 (a cartridge copied byte for byte); it has not been run on a real MobiGo yet. How the console's USB link and programs work comes from MaxNiftyNine's MobiGo 2 Homebrew Manager and homebrew SDK."},
	"dump:vreader":    {"V.Reader: copying a book cartridge", "Over USB the V.Reader only shows its own memory, so Hopper makes an SD card that the V.Reader starts from: it copies each book you put in onto the card. Nothing is installed on the console: without the card it starts exactly as before.\n\nOnce:\n1. Set up the V.Reader on the Set up page first (Hopper makes the dumper from VTech's update card image).\n2. Press \"Make the dumper card image\". Hopper makes \"V.Reader dumper card.img\" (256 MB) in its Dump folder.\n3. Take the SD card out of the V.Reader and put it in a card reader on the PC: a card inside the V.Reader cannot be written this way, because the V.Reader shows the PC only part of the card, and writing the image there spoils the card until it is rewritten in a reader. Then write the image with balenaEtcher (Flash from file, Select target, Flash!) or Rufus (choose DD mode if it asks): pick the card reader's drive, never one named \"vtech\", which is the V.Reader's own memory. Any card of 256 MB or more will do; an older card of 2 GB or less is the safest choice. Everything on it is erased (it then shows as a 256 MB drive, room for about three books at a time).\n\nFor each session:\n4. With the V.Reader switched off and unplugged from the PC, put the card in, then switch it on. The card must be in at power-on.\n5. The menu comes up as usual, with \"HOPPER DUMPER READY - PUT A BOOK IN\" across the top.\n6. Put a book cartridge in. The banner says COPYING; after a minute or two it says DONE. Swap books to copy more.\n7. Switch off, put the card in the PC and press \"Bring in books from the SD card\". Each book goes into your games under its title. Delete the copies from the card's HOPPER folder to make room for more.\n\nIf the banner never shows, put the card back in the card reader and look in its HOPPER folder: a BOOT.TXT there means the dumper started (send it to Hopper's maker); none means the V.Reader didn't start from the card. If it says COPY FAILED, clean the cartridge's contacts and put it in again.\n\nHow it works: VTech's update card starts the V.Reader from its loaders at the start of the card, which run SDBoot\\SDBoot.bin (on VTech's card, the program that rewrites the console). Hopper's card keeps those loaders and puts its own SDBoot.bin there instead: it starts the console's own system from its own memory, adding only a small copier, and writes nothing to the console. \"Put the dumper files on an SD card\" and vrdump (github.com/1Cadio/vrdump) put only the files on a card; only consoles updated by VTech's update card look for them.\n\nTried in Hopper's emulated V.Reader (start-up, banner, and a book copied byte for byte); the card's start is VTech's own."},
	"dump:clickstart": {"ClickStart", "The ClickStart connects only to a television and has no USB port, so there is no cable Hopper could read it through. Its cartridges and BIOS can only be copied with a cartridge or chip reader."},
	"dump:mobigo":     {"MobiGo", "The same as the MobiGo 2: its USB link is a storage drive, and a way to the cartridge through it has not been found yet."},

	"page:Test":                       {"Test", "A place to check your setup. Each button and key Hopper uses lights up while you hold it; the controller box shows whether a controller is connected and where its sticks and triggers are; the tilt box shows the lean the tilt keys, stick and on-screen pad add up to; clicking or dragging in the touch box leaves dots; and the sound buttons beep each speaker.\n\nWith a game running, the last box lists what Hopper passed to the console: buttons, touches (in the console's own screen pixels) and tilt. If something lights up here but the game does not react, the problem is in the console's emulation, not your keyboard or controller: please report it on the Problems page."},
	"page:Problems":                   {"Problems", "When something goes wrong (a console will not start, a copy fails, a save cannot be written), Hopper writes one line about it into a file called problems.log in its folder. This page lists those lines, newest first.\n\n\"Report on GitHub\" opens Hopper's problem page in your web browser with a report already filled in: Hopper's version and the latest problems. Read it, add what you were doing, and press the green button there to send it (a free GitHub account is needed). Nothing is ever sent without you pressing that button, and the report holds no personal details: only a game's file name if one was running.\n\nPrefer not to use GitHub? \"Open the notes file\" shows the folder with problems.log, which you can send any way you like."},
	"set:Screen effect":               {"Screen effect", "Lays a look over the picture. \"LCD grid\" draws the fine dark lines between the dots of a handheld's screen. \"Scanlines\" draws a television's dark lines, which suits the ClickStart. Effects only show when the picture is at least twice the console's own size."},
	"set:Smart Cycle smoothness":      {"Smart Cycle smoothness", "Hopper keeps a Smart Cycle game one or two pictures ahead of the screen and shows them on an even beat, so a picture that takes a little too long is made up before you see it instead of showing as a stutter. Each frame held adds about 17 ms between the bike or controller and the screen. Changes take effect when the next game starts."},
	"set:HD vectors":                  {"HD vectors", "Some LeapPad2 games draw with the tablet's 3D chip. Hopper can draw those at 2, 3 or 4 times the tablet's own sharpness, which makes edges cleaner on a big screen. Games made of flat pictures look the same either way. Flash games are drawn sharper too, from the next one you start. Leave it Off if a game runs slowly."},
	"set:Upscaling":                   {"Upscaling", "The consoles' pictures are small, so Hopper enlarges them. \"Enhanced\" smooths the edges. \"Smooth\" simply blurs a little. \"Sharp\" shows plain blocks. \"Pixel perfect\" keeps every dot an exact square at a whole-number size, with a border if the window is not an exact fit."},
	"set:Turn menus":                  {"Picture rotation: menus", "The LeapPad2 is held upright for its menus and sideways for most games. This is how far Hopper turns the picture for the tablet's menus. Change it if the menus appear on their side."},
	"set:Turn games":                  {"Picture rotation: games", "How far Hopper turns the picture while a game runs. Hopper switches between the menu and game settings by itself. Change it if games appear on their side or upside down."},
	"set:Fast-forward":                {"Fast-forward", "Runs the console as fast as your PC can, instead of at its real speed. Handy for skipping loading and long introductions. Sound is off while it is on. There is also a hold-to-fast-forward key (Controls page)."},
	"set:Start games from their card": {"Start games from their card", "On: clicking a LeapPad2 game signs in on the tablet and opens the game for you. Off: the tablet starts at its own sign-in screen with the cartridge in, as a real one would."},
	"set:Reverse tilt left / right":   {"Tilt", "Some games are steered by tilting the console. The round Tilt pad in the game window does it with the mouse: press inside it and pull the dot any way you like, top left, straight up, bottom right and so on. Keys on the Controls page tilt too; hold two for a corner. If a game leans the opposite way to the key you press, turn this on."},
	"set:Reverse tilt up / down":      {"Tilt", "Some games are steered by tilting the tablet (keys on the Controls page do the tilting). If a game leans the opposite way to the key you press, turn this on."},
	"set:Start in Fullscreen":         {"Start in Fullscreen", "On: every game opens filling the whole screen. Off: games open in a window, and the Full screen button or key (Controls page) switches. Esc goes back to a window for the game you are playing; the next game starts in full screen again."},
	"set:Show the tablet's shell":     {"The tablet's shell", "Draws a picture of the LeapPad2's body around its screen, with its buttons where they are on the real tablet. Turn it off for just the screen."},
}

// tip is the note that is open.
type tip struct {
	id   string
	x, y int // the mark's centre
	n    note
}

// info draws an "i" mark for the note id at (x, y) (its top left) if such a
// note exists, and returns the width it took.
func (a *App) info(c *Canvas, x, y int, id string) int {
	n, ok := notes[id]
	if !ok {
		return 0
	}
	d := a.px(18)
	open := a.tip.id == id
	line, bg, fg := Color(cMuted), Color(cCard), Color(cMuted)
	if open || a.hover(x-a.px(3), y-a.px(3), d+a.px(6), d+a.px(6)) {
		line, bg, fg = cLeaf, cLeaf, 0xFFFFFF
	}
	c.Outline(x, y, d, d, d/2, 1, line, bg)
	// the letter: a dot and a stem
	cx := x + d/2
	t := max(a.px(2), 2)
	c.Fill(cx-t/2, y+a.px(4), t, t, fg)
	c.Fill(cx-t/2, y+a.px(8), t, a.px(6), fg)
	if open {
		a.tip.x, a.tip.y, a.tip.n = cx, y+d, n
		a.tipSeen = true
	}
	a.hits = append(a.hits, hit{x - a.px(4), y - a.px(4), d + a.px(8), d + a.px(8), func() {
		if a.tip.id == id {
			a.tip.id = ""
		} else {
			a.tip.id = id
		}
		a.tipSet = true
	}})
	return d + a.px(8)
}

// drawTip draws the open note over everything else.
func (a *App) drawTip(c *Canvas, left int) {
	if a.tip.id == "" {
		return
	}
	if !a.tipSeen { // its mark is no longer on screen
		a.tip.id = ""
		return
	}
	n := a.tip.n
	w := min(a.px(420), c.W-left-a.px(40))
	pad := a.px(18)
	// the text's height: laid out once on a scrap canvas
	th := a.wrap(NewCanvas(1, 1), a.F.Small, 0, 0, w-2*pad, n.text, 0)
	h := pad + a.F.Strong.Height() + a.px(8) + th + pad
	x := a.tip.x - a.px(24)
	if x+w > c.W-a.px(16) {
		x = c.W - a.px(16) - w
	}
	x = max(x, left+a.px(16))
	y := a.tip.y + a.px(10)
	if y+h > c.H-a.px(12) { // no room below: above the mark
		y = max(a.px(12), a.tip.y-a.px(28)-h)
	}
	c.RoundRect(x+a.px(3), y+a.px(5), w, h, a.px(12), 0x040C12) // shadow
	c.Outline(x, y, w, h, a.px(12), 1, cLeaf, cToast)
	c.Text(a.F.Strong, x+pad, y+pad, n.title, 0xFFFFFF)
	a.wrap(c, a.F.Small, x+pad, y+pad+a.F.Strong.Height()+a.px(8), w-2*pad, n.text, 0xD6E2E8)
}

// ClickNote opens a note by a short name, for previews and tests: "setup"
// the V.Reader's Set up note, "dump" the LeapPad2's dumping note, "settings"
// the Upscaling note. It reports whether the note exists.
func (a *App) ClickNote(which string) bool {
	id := map[string]string{"setup": "setup:V.Reader", "dump": "dump:leappad2", "settings": "set:Upscaling"}[which]
	if _, ok := notes[id]; !ok {
		return false
	}
	a.tip.id = id
	return true
}
