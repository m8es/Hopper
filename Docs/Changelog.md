# Changelog

## 0.39.0 (19 December 2026)
- **Five new consoles:** the Nintendo 64, the Super Nintendo, the NES, LeapFrog's Leapster and
  Sega's Pico. None needs a BIOS except the Leapster (its BaseROM, like the other LeapFrog
  consoles). Cartridges go in Cartridges\N64, \SNES, \NES, \Leapster and \Pico.
- **More controllers:** extra Xbox-style controllers plugged into the PC become players 2 to 4
  on the Nintendo 64, and player 2 on the Super Nintendo and NES. The first one still runs the
  menus.
- **Nintendo 64 (early work):** the processor, the RSP and the RDP (drawn in software), sound,
  up to four controllers, the Controller Pak, the Rumble Pak, cartridge saves and save states.
  - All 197 cartridges from the owner's collection were tried and nearly all reach their menus
    or play. About 40 were also played past the menus, among them Mario Kart 64, Ocarina of
    Time, Majora's Mask, GoldenEye, Perfect Dark, Banjo-Kazooie, Banjo-Tooie, Donkey Kong 64,
    Diddy Kong Racing, Paper Mario, Kirby 64, Jet Force Gemini and Pokemon Stadium 2.
  - Rumble Pak: the "Pak" button on the play bar swaps the first controller's Controller Pak
    for a Rumble Pak, and a PC controller shakes when the game rumbles. Choose it before
    loading a game.
  - Games with the CIC-NUS-6105 security chip (Banjo-Tooie, Jet Force Gemini, Perfect Dark,
    Donkey Kong 64) start and play; Banjo-Tooie's files that are decrypted with the chip's
    answer now load.
  - Drawing: GoldenEye's levels, Paper Mario's characters, Mario Kart 64's karts, Mario
    Tennis's panels, Duke Nukem 64's menus, Beetle Adventure Racing's menu, Harvest Moon 64's
    town, Banjo-Tooie's shadows, high-colour and palette textures and mipmaps all draw as on
    the console.
  - Donkey Kong 64 no longer freezes after a minute of play; Banjo-Kazooie, Hydro Thunder,
    Conker, Ogre Battle 64, NBA Showtime, F-Zero X, Hercules and A Bug's Life no longer stall.
  - Flash-memory saves (Pokemon Stadium 2, Command & Conquer) and the save chips of about a
    dozen more games work.
- **Super Nintendo (early work):** all eight background modes, sound, battery saves and save
  states, with the Super FX (Star Fox, Yoshi's Island), SA-1 (Super Mario RPG, Kirby Super
  Star), DSP-1 (Super Mario Kart, Pilotwings), Cx4 (Mega Man X2 and X3) and OBC1 chips.
  All 113 cartridges tried start.
  Keyboard: arrows, X A, Z B, S X, A Y, Q L, W R, Enter Start, Shift Select.
- **NES:** pictures, sound, battery saves and save states, with the common boards (NROM, MMC1-4,
  UxROM, CNROM, AxROM, Color Dreams, BNROM, GxROM, Camerica). Keyboard: arrows, X A, Z B, Enter
  Start, Shift Select.
- **Leapster:** all 73 USA cartridges start and play; each ran eight minutes of random play
  without a crash.
  - Speech, music and sound effects play; the mouse is the stylus.
  - Buttons: the d-pad, A, B, Hint, Home, Pause, volume, and keys 1, 2 and 3 for brightness and
    contrast down and up.
  - The console's own memory (touch calibration) and the cartridge's save are kept apart, as
    on the real Leapster; older save files are split automatically.
  - The busiest games run at about twice real speed or more on a fast PC.
  - Red and blue were the wrong way round in every game (SpongeBob was blue); fixed.
  - Games no longer stand still for up to a few seconds when a sound starts, and music and
    speech are no longer cut short: the sound chip reported the wrong voice as playing.
- **Sega Pico (early work):** the Storyware book's pages, the pen, the buttons and the ADPCM
  speech chip. All 14 cartridges tried reach their titles or menus.
- **Flash (early work):** Flash games from the web (.swf) play in Hopper, run by Ruffle, the open
  source Flash player, with a renderer of Hopper's own that needs no graphics card.
  - The mouse (also the right button and the wheel) and the whole keyboard are the game's; it
    can hide or change the mouse pointer. Saved games and save states work.
  - Drop a .swf on Hopper, or put it in Cartridges\Flash. The other files of a game go in a folder
    with its name beside it, or everything in one .zip.
  - "HD vectors" in Settings draws Flash games at 2, 3 or 4 times their size.
  - Not yet: 3D (Stage3D), H.264 video and Pixel Bender effects. Games never reach the internet.
- **Credits:** the README credits X-Scale's CIC-NUS-6105 algorithm (BSD-2-Clause).

## 0.38.0 (17 December 2026)
- **Fast mode is on by default** for the LeapPad2, Didj and Leapster Explorer: the translator
  that made 0.37.0's try-out about twice as fast now runs unless you switch it off in Settings
  ("Fast mode"). HOPPER_MMUJIT=0 or 1 still overrides it.
- **3D drawing fixes for the LeapPad2, Didj and Leapster Explorer:**
  - SpongeBob SquarePants – The Clam Prix's race had black wedges across the track and no
    racers. The whole track now draws, with SpongeBob's kart and the other racers.
  - Faces the game asks to hide are now hidden (back-face culling), and every other triangle of
    a strip no longer goes missing.
  - Games that read the camera's matrices back get them (characters animated this way were
    placed off screen).
  - Tinted textures and the texture "combiner" are drawn; smoothing settings a game reads and
    puts back stay as they were.
  - Points and lines are drawn (they were missing), and on-screen buttons drawn as pictures are
    never hidden by culling.
  - Big 3D triangles draw faster.
- **"Draw 3D on a second core"** (Settings, off for now): the LeapPad2, Didj and Explorer fill
  their 3D triangles on another core of the PC while the console keeps running. The pictures are
  the same; heavy 3D games take up to about half less time on the main core.
- **The LeapPad2's and Explorer's clocks follow the PC's**, as the Didj's already did.
- **Report a problem from inside a game:** a "Report" button on the game bar saves the picture
  and the game's details in a Reports folder and opens a pre-filled GitHub issue. The Problems
  page also has "Report the game running".
- **MobiGo:** Cars 2 could stop with "its program reached an instruction it does not have" when
  the screen was tapped at the wrong moment while it loaded. Fixed.
- LeapPad2: the timers take less time.
- Checked for this release: all 80 LeapPad2 cartridges start and were played blind for 30
  seconds each; all 80 Explorer-folder cartridges pass on the Explorer; all 13 Didj games reach
  their name screen.

## 0.37.0 (17 December 2026)
- **Monitor refresh rate is now Off by default.** With it on, some voices and sounds broke up in
  full screen. Anyone who never chose a rate now has it Off; a rate you picked yourself is kept.
  If you turn it on (Settings → Monitor refresh rate), Auto now asks Windows for the rate of the
  monitor the play window is on, follows the window to another monitor, and shows what it found,
  for example "Auto (144 Hz)". When the refreshes Windows reports can't be that monitor's (as in
  full screen), games keep their own clock instead, so their sound is no longer stretched.
- **Advanced Pico Beena sound:**
  - Speech no longer waits behind sound effects. The Beena plays its two sound channels
    together, and Hopper had played one after the other: in Cooking Beena the speech was held up
    for about 9 seconds in every 30.
  - Small clicks in speech are gone (samples of exactly zero were being thrown away).
- LeapPad2:
  - **Wolverine and the X-Men and other Leapster Explorer games** now take their on-screen
    buttons from the keyboard and the controller, and the d-pad points the right way (right had
    arrived as down).
  - **Frozen – Special Delivery's sled ride** shows its scenery.
  - 3D drawn over video (Frozen's sled ride) is put together about twice as fast, and 2D games
    draw faster too.
  - Every one of 80 LeapPad2 cartridges tried starts and reaches its title or menu.
- Didj:
  - Games start however long you wait before signing in. The Didj's clock now follows the PC's;
    before, anyone who signed in more than about 90 seconds after switching on found that A on
    "Select a Game" did nothing.
- **Translator try-out for the LeapPad2, Didj and Leapster Explorer** (start Hopper with the
  environment variable HOPPER_MMUJIT=1). It now covers the Didj and the Explorer as well, and
  more of the system's own code: the Explorer runs about twice as fast as without it, the Didj
  about 1.8 times. PJ Masks, which asks the time hundreds of thousands of times a second, runs
  about 10% faster than with 0.36.0's try-out. It is still off by default.
- Leapster Explorer: a held finger on the screen is seen as held. 58 of the 80 LeapPad2
  cartridges tried run on the Explorer; the other 22 show their own "not supported on this
  platform" message, as on a real Explorer.
- Zippity: the console menu's pictures draw instead of noise (their colours are a best guess).
- V.Flash:
  - First 3D drawing: Bratz's garden and Scooby-Doo's temple room draw in 3D, with textures and
    depth. Animated characters are not drawn yet.
  - Shrek the Third and Bratz now start: Shrek reaches its title screen and 3D menu.
  - Disney Princess's menu icons and title draw properly, and Wacky Race reaches its title
    screen.
  - Games run about twice as fast where they draw a lot.

## 0.36.0 (16 December 2026)
- **Go back to an earlier version.** Set up → Updates has a new "Earlier versions" button. It
  lists the earlier releases (six at a time, newest first). Pick one and press "Go back to
  version …": Hopper downloads it, checks it, and restarts with it. Your games, saves and
  settings are kept. A save state made with a newer version may not open in an older one. To
  stay on the older version, turn automatic checks off, or Hopper offers the newest again the
  next day.
- **Hopper starts at once.** The game library is now searched in the background: the window
  appears straight away and says "Looking for your games…" until the list is ready. What it
  found is kept in Storage\library-cache.json, so later starts only look again at files that
  changed. Windows no longer says "Not responding" while Hopper starts.
- **Smooth sound in full screen.** In full screen, Windows can stop counting the monitor's
  refreshes steadily; consoles timed to them then ran in bursts and their sound stuttered and
  crackled. Frames now go by the clock whenever the count is late. hopper-gpu.log also says how
  often the sound ran dry.
- MobiGo sound:
  - No more loud pop when a scene starts (SpongeBob, Scooby-Doo, Cars 2, Chuggington, Dinosaur
    Train and others turn on sound channels before giving them anything to play).
  - A sound cut off mid-note fades out over about a millisecond instead of clicking (Hello
    Kitty, Jake).
  - Loud passages on the MobiGo 1 no longer crack (Chuggington, Disney Princess): the mix is
    held at full volume instead of wrapping round.
  - The sound is converted for the PC with a proper low-pass filter, so high frequencies no
    longer fold back as harsh noise. The V.Reader, iXL, InnoTab and the Pixters use it too.
- iOS:
  - Princess and the Frog, Toy Story Read Along 1.4 and Cars 2 no longer stop when an app asks
    a view for its frame or size by name.
  - Disney Classics, Brave and Frozen: things they ask for that were missing (reading files
    through NSFileHandle, sound recording, the camera picker, view-controller transitions,
    pop-overs, table views, switches, video players) now answer as on an iPad.
  - Finding Nemo's floating-point environment calls work.
  - Level and page loads are quicker: Planes Fire & Rescue's longest load pause went from 1.8 s
    to 0.5 s, Wreck-It's from 1.0 s to 0.4 s, Planes Storybook's first page and Nemo's start
    about a second sooner. App files are kept in memory as they are used, and a Unity app's
    data is read ahead on other cores.
- Smart Cycle: games that ask for the tablet's motion sensors get an answer instead of
  stopping.
- **LeapPad2 translator (try-out).** The LeapPad2's code can run through the same translator
  as the iOS and Smart Cycle apps instead of one instruction at a time, about 1.7 times as fast
  on the same PC. It is off by default; start Hopper with the environment variable
  HOPPER_MMUJIT=1 to try it.

## 0.35.0 (15 December 2026)
- **Smoother pictures on every console.** The LeapPad2, the other consoles, and iOS and tablet
  apps now start each picture on one of the monitor's refreshes, as the Smart Cycle has since
  0.34.0. On 60, 120 and 240 Hz monitors every picture stays up for the same time, so scrolling
  no longer judders. On 144 and 165 Hz monitors the consoles keep their own time; iOS and tablet
  apps lock there too. Sound is kept steady by stretching it up to half a percent, which can't
  be heard. hopper-gpu.log now says, for any console, how evenly the pictures reach the screen.
- Smart Cycle:
  - A game whose script hits a null reference now goes on as it would on a tablet. It used to
    carry on with nonsense, and could freeze for good on a loading screen (Blaze, from its .apk
    without its .obb file).
  - A game that needs its .obb file and doesn't have it says so ("Needs its .obb file") instead
    of starting. The .xapk download has both.
  - A game whose code goes round in a loop for two minutes without drawing is stopped with a
    message, instead of a picture frozen for good. hopper-hang.log, next to Hopper, says where.
  - Hot Wheels' first scene runs faster: clearing large blocks of memory, which it does a great
    deal of, is about ten times quicker (also for iOS and tablet apps).
- iOS:
  - **Finding Nemo Storybook Deluxe** now runs (it was too large to load, then stayed black).
    Its menu, its parents' number gate and its read-along story show, with their text.
  - **Brave Storybook Deluxe** now starts (it froze at start-up, then crashed).
  - **Planes Storybook Deluxe** now starts (it stopped at once).
  - **Toy Story Read Along 1.0** now shows its pages, the right way round (it showed a white
    screen).
  - Number formatting with decimals, and timers made with a start date, now work in every app.
  - Apps that use several threads now behave as on an iPad (Unity 5 loads its scenes on one).
  - Pop-up messages are answered however the app set them up (some left the app paused for
    good), and their text is written to Hopper's log.
  - Unity apps that look for a system font file (Arial and the like) find one, so their text
    appears.
  - When Hopper draws a picture itself (apps for OpenGL ES 1, or without the graphics card),
    sprites no longer go missing under a background drawn before them (Monsters Inc's Skip
    button), and drawing is a little quicker.
  - Big apps built for iOS 7 no longer fail with "the app is too large".
  - iOS apps have 256 MB of memory, as an iPad of the time did (176 MB before).
- iQuest: a damaged cartridge dump is flagged in the library.
- V.Reader dumper card: the instructions now say to write the card in a card reader on the PC,
  never while it is in the V.Reader, and never to pick the "vtech" drive, which is the
  V.Reader's own memory.
- For developers: a new console is now one small interface (`emu.FrameCore`); see
  Docs/Adding a console.md. The iQuest, the three Pixters, the Zippity and the Beena already run
  on it; their save states from earlier versions still load.

## 0.34.2 (13 December 2026)
- Reset progress works again for a Smart Cycle game (or another Android or iOS app) that has
  run since Hopper started: it stopped with "Access is denied" because Hopper kept a file in the
  game's folder open. Moving a folder is also tried again for a moment when a sync program such
  as OneDrive holds one of its files.

## 0.34.1 (13 December 2026)
- Smart Cycle and the other Android apps: no more "out of memory" stops while plenty of memory
  is free (a tester's Blaze stopped asking for 4 MB with 104 MB in use). Freed memory in small
  pieces is now joined back into larger runs when a game needs a big block.

## 0.34.0 (12 December 2026)
- New system: **LeapFrog tablet apps** (Cartridges\LeapFrogApps). LeapFrog's Android games and
  e-books for the LeapPad tablets run as apps: those made with LeapFrog's own engine, Frima's
  IceWave and First Playable's engine, with their videos and sound. Apps made with Adobe AIR
  (Jim and the Lost Gems, Cool Blox) don't run: they check a LeapFrog licence first.
- New system: **InnoTab MAX apps** (Cartridges\InnoTabApps). VTech's Android InnoTab games and
  e-books reach their title screens and play; portrait titles turn upright; e-books turn their
  pages as the narration ends. The MobiGo-branded titles have their names.
- Smart Cycle: **smooth motion on any monitor.** Each game frame now starts on one of the
  monitor's refreshes and stays up for a whole number of them (4 at 240 Hz, 2 at 120 or 144, 3
  at 165), and the play window is shown through the graphics card (Direct3D). A test build's
  pause every 20 seconds is gone too. Settings has "Monitor refresh rate" (Auto finds it) and
  "Show games with the graphics card"; hopper-gpu.log has a "display:" line every 5 seconds.
- Full screen: the graphics card enlarges the game's picture (Pixel perfect, Smooth and Sharp),
  so each frame costs about a third of what it did.
- The graphics card's finished shader programs are kept in each app's ShaderCache folder: from
  the second run on, games start and load levels with fewer pauses (SpongeBob's first frame
  went from 0.67 to 0.31 seconds).
- Smart Cycle Blaze starts from scratch again: with no saved data it stopped at its first
  screen (since about 0.33.30).
- Android apps: faster on slower PCs: small memory requests and nested locks are handled
  without leaving the app's code; files, folders, seeking, compressed data and system calls
  behave as Android's do in more cases; Thumb code is translated (InnoTab titles about 8 times
  faster); OpenGL ES 2 tablet apps are drawn by the graphics card.
- iOS books: about a third faster (Thumb code translated).
- Zippity: sprites from the sprite cache, the 8-bit and 16-bit picture formats and layer depth
  (Disney Princess's and Princess and the Frog's title screens have their real colours); the
  translator is on (about 2.5 times faster). **Zippity save states from 0.33.32 don't load.**
- **Save states:** Beena and InnoTab 2 states no longer change with Hopper's processor
  translator. States saved with 0.33.24 or earlier load again; those saved with 0.33.27 to
  0.33.32 don't.

## 0.33.32 (11 December 2026)
- New console: the **iQuest**, LeapFrog's 2003 keyboard handheld. Its system ROM's main menu
  (Chapter Challenge, Pop Quiz, Address Book, Schedule, Notepad, Dictionary, Calculator, Anagram
  Game, Options) runs on the mono screen with the 2002 cartridges' textbook content. The PC
  keyboard is its keyboard; music, sound effects and speech play; save states work. The iQuest
  4.0 cartridges are not read yet.
- New console, early work: the **Zippity**, LeapFrog's TV learning system. It starts from its
  NAND dump, reads a cartridge, copies the cartridge's files into its storage and starts the game
  (about 45 seconds of emulated time). Backgrounds and most pictures draw (some sprites are still
  wrong), sound plays and save states work. Which remote button is which is not known yet: the
  arrow keys and Home send the first remote's buttons.
- LeapPad2: Explorer games fill the whole screen, without the tablet's on-screen buttons, and
  Backspace presses the tablet's Back arrow.
- iOS: OpenGL ES 2 apps are drawn by the PC's graphics card (Spider-Man takes about 1 ms a frame
  and Wreck-It's menu 2 ms, against about 45 before). Wreck-It's races run, and tilting the
  tablet steers.
- Smart Cycle: Blaze's stadium screen shows the race; textures go to the graphics card
  compressed in more cases; the helper processors start after one second; less time is spent
  translating code the game patches. The game's own error lines go to hopper-gpu.log.
- MobiGo: Jake and the Never Land Pirates keeps its upper platforms when the foreground scrolls
  up (they were left blank at the top of the screen).

## 0.33.31 (11 December 2026)
- Smart Cycle: the pedal speed reaches the games on the bike's own scale. Blaze's "pedal fast"
  challenges could not be passed: even a fully pressed trigger left the speedometer's needle
  short of the green. Hot Wheels' and Blaze's cars only ever got about a third of their power,
  so a light and a full press felt the same. Now a full press (or Shift) is full speed in every
  game; Barbie, SpongeBob and Tech City reach their top speed from about half the trigger.
- Smart Cycle: Settings has "Smart Cycle smoothness" (Off, 1 frame, 2 frames). It holds the
  picture back that many frames, so a frame that runs a little long is made up before it shows
  instead of showing as a stutter; each frame held adds about 17 ms between the controls and the
  screen. It takes effect when the next game starts.
- Smart Cycle: the games' compressed textures go to the graphics card as they are, instead of
  being unpacked by Hopper first (10 to 20 ms for each large one), so new scenes and pop-ups load
  with shorter pauses.
- Hopper's frog now holds a potato.

## 0.33.30 (11 December 2026)
- Smart Cycle: four processors by default (HOPPER_CORES still sets 1 to 8; Hopper uses at most
  one fewer than the PC has). On a test PC the busiest stretch of Barbie Dreamtopia took 12.1 ms
  a frame with four, against 15.3 ms with two.
- MobiGo: Jake and the Never Land Pirates no longer loses parts of the picture: the forest
  platforms Cubby walks on and the deck of the ship vanished whenever the game moved that layer
  down the screen.

## 0.33.29 (11 December 2026)
- Smart Cycle: a game no longer sometimes stops just as it starts ("the app aborted", Mono's
  generic-sharing assertion) or freezes in its first seconds. In tests about one start in fifteen
  did, when the second processor for Unity's helper threads ran from the very first frame. The
  second processor now starts ten seconds into the game, and none of the test starts since has
  stopped or frozen.
- Smart Cycle: after waiting on a condition, the game's main thread took its lock back even while
  a helper thread still had it, which with two processors let both into the same work at once.
  It now waits for the lock.
- Smart Cycle, for trying out (both off unless set before starting Hopper):
  - HOPPER_CORES=3 or 4 tells the game of more processors and runs Unity's helper threads on two
    or three helper processors (2, the default, is as before; 1 turns the helper off).
  - HOPPER_SMOOTH=1 or 2 holds the picture back one or two frames, so that a frame that runs a
    little long is made up before it reaches the screen instead of showing as a stutter; it adds
    17 ms of delay to the controls per frame held.
- Smart Cycle: "Reset progress" works for the Smart Cycle games (it found nothing to reset: the
  games keep their saves in a folder named after the game's package, which it did not look in).
- Translator: one more instruction (UXTB16) translated.

## 0.33.28 (11 December 2026)
- Smart Cycle: the games' clock keeps real time. Hopper counted the game's own work on top of
  the time between pictures, so a game saw about two seconds pass for every real one (Barbie
  Dreamtopia: about 10 seconds every 5). Races started oddly (in SpongeBob you could set off
  before the others) and everything ran rushed. The same goes for the iOS apps.
- Smart Cycle on a controller works like a racing game: the right trigger pedals and the further
  it is pressed the faster (lightly is slow, halfway is medium, fully is fast), the left trigger
  pedals backwards the same way, and the left stick steers as far as it leans. The games read
  the bike's speed as a fraction of full speed, and every press counted as full speed before.
- Smart Cycle, Hot Wheels: the stick (and the D key) no longer restarts the race. Leaning the
  bike's joystick right is the game's own "start again"; on a controller the stick now only
  steers, and the direction pad is the bike's joystick for the menus.
- Smart Cycle: a quick tap of a bike button is no longer lost between two pictures.
- Smart Cycle: Unity's helper threads (sound, loading, physics jobs) run on a second emulated
  processor on PCs with more than two cores, so the game's main work no longer waits for them.
  On the PC it was measured on, Barbie's ride now takes about 12 to 14 ms a picture (it was 15 to
  16.5 in 0.33.27) and the SpongeBob race 7 to 9 ms (13.4 to 14.4).
- Smart Cycle: locks, memory fills, string lengths and compares and C's memory copies run inside
  the game's own code (a lock taken and given back went from about 270 to 23 nanoseconds), and
  the game's short functions that use the vector unit (Unity's matrix copies) are done in place.
- Smart Cycle: the game's memory heap keeps track of its blocks more cheaply, which makes loading
  quicker, and aligned blocks (memalign) no longer take more room than asked for; one aligned
  more widely than usual is now freed when the game is done with it.
- Smart Cycle: the controller and the window never wait for a picture to be finished, so input
  reaches the game at once.
- Smart Cycle: with the second processor, memory barriers now really keep the two processors'
  memory in order (Mono's lock-free code needs it); a game could stop at its start with a Mono
  assertion.
- Smart Cycle: a rare stop with "Hopper hit an internal error" just as a game starts is fixed
  (the translator wrote to a table it had not made yet).
- Smart Cycle: a game that closes itself says so ("The game closed itself") instead of looking
  like a crash; an internal error on the second processor stops the game with a message; and a
  game that stops responding for 20 seconds leaves a report, hopper-hang.log, next to Hopper.

## 0.33.27 (10 December 2026)
- Smart Cycle: the player's kart and its driver are drawn again in the races of Tech City,
  SpongeBob and Barbie Dreamtopia, and so is much of the scenery beside the track (trees,
  houses, fences, other figures). In 0.33.25 and 0.33.26 only the kart's shadow was there. A
  speed-up made the PC's processor take extremely small numbers for zero; the games' own
  visibility test compares such numbers, and threw the kart and the scenery away. Comparisons
  are now worked exactly as the tablet's processor does them.
- Smart Cycle: with their whole scenes drawn the races take more of the processor than 0.33.26's
  notes said, and most of this release's other work was to win that back. On the PC they were
  measured on, with the processor's side alone timed: the SpongeBob race went from 15.5 to
  13.2 ms a picture and Barbie Dreamtopia from 20.8 to 16.6. Barbie's rainbow ride, the heaviest
  scene found so far, now holds 60 pictures a second there (it was 45 to 56).
- Smart Cycle, what made them faster: calls to the games' short functions of a few instructions
  are done in place; jumps and calls through a pointer remember where they went; the vector
  registers a stretch of code is working with are kept at hand (this one helps older processors
  most, about a fifth in Barbie); small copies, fills and compares, thousands of them a picture,
  are done inside the game's own code and no longer leave it; and the translator knows a few
  more vector instructions that Barbie and Blaze use.
- Smart Cycle: levels load sooner (about 5 seconds sooner to the first race). While a level
  loads, the game writes new program code dozens of times a picture, and each time Hopper's
  translator forgot everything it had translated; it now forgets only the part that changed.
- Smart Cycle: starting a game shows the bike's keys for a moment (Z, the handlebar button,
  is what moves most menus on).
- Smart Cycle: the bar under the game has the bike's buttons instead of the tablet's: Back,
  Bike button (the handlebar button), Pause, Full screen and Controls. Back (also Backspace) is
  now the tablet's Back key, which the games' information, EULA and settings screens answer to;
  during a ride the joystick's press (Enter or Space) brings up the game's own menu.
- Games page: what is typed in the search shows at once (it appeared only when the mouse
  moved), and keys pressed in a game's window no longer end up in the search.

## 0.33.26 (10 December 2026)
- Smart Cycle: voices no longer pop and crackle in Blaze and the Monster Machines. The game's
  sound engine stores its left and right sound with one processor instruction that Hopper's ARM
  processor got wrong (it paired the wrong registers), so every pair of sound samples was
  written twice. The same instruction is put right for every console and app on that processor.
  The engine's sound is also brought to Hopper's rate through a proper filter.
- Smart Cycle: the Controls page lists the bike's keys and controller buttons: Up pedals (Shift
  with it pedals hard), Down pedals backwards, Left and Right steer, W A S D are the joystick,
  Enter or Space its button, Backspace is Back, Z and X are the handlebar buttons, and the mouse
  touches the screen. Where a menu waits on a picture of the bike, press Z.
- Smart Cycle: faster. Calls to the games' many one-line functions are done in place, and whole
  128-bit values move in one piece: on the PC it was measured on, SpongeBob's race takes about
  12 ms a picture (14 to 16 in 0.33.25) and Barbie Dreamtopia's about 17 (23), which brings
  Barbie from 40 to 50 pictures a second to 55 to 57.
- Known: in the races of Barbie Dreamtopia and SpongeBob the player's own character is not
  drawn yet (only its shadow on the track). Blaze's truck is drawn.

## 0.33.25 (10 December 2026)
- New console: the Smart Cycle (Fisher-Price's 2015 Think & Learn bike). Its games are Android
  tablet apps, and Hopper runs them itself: no firmware and no Android are needed. Put each
  game's .xapk file (or its .apk with the .obb file beside it) in Cartridges\SmartCycle and
  choose it on the Smart Cycle tab. The keyboard or a controller is the bike: Up pedals (Shift
  harder), Left and Right steer, W A S D the joystick, Enter its button, Z and X the handlebar
  buttons, and the mouse touches the screen. Tech City, SpongeBob SquarePants, Hot Wheels, Blaze
  and the Monster Machines and Barbie Dreamtopia start, show their licence agreement the first
  time, and race. This is a first release for testing: please report what goes wrong.
- Smart Cycle: the games are drawn by the PC's graphics card, and their code is translated to
  the PC's own instead of being worked through one instruction at a time. On the PC it was
  tested on, the races of Tech City, SpongeBob, Hot Wheels and Blaze run at their full 60
  pictures a second and Barbie's at 40 to 50; slower PCs will get less. Save states are not
  available for these games yet (they save their own progress). If Hopper closes by itself
  during a game, the files hopper-gpu.log and hopper-crash.log beside the program say what it
  was doing: please send them along.
- Game cards have pictures. While you play, Hopper keeps the most colourful screen of the game
  itself (not the console's menus or logos, and not the garbled screens some games show while
  loading) from its first three minutes, and shows it on the game's card. Games not played yet
  show a cover in a colour of their own with their initials and console. A picture you put next
  to a game's file, with the same name, is used instead and never replaced. Hopper's pictures
  are kept in Storage\Pictures.
- Volume for every console: the play window's bar has - and + with the running console's own
  volume (10% to 400%, remembered for each console), and Settings has a Volume for all consoles
  together. Louder than 100% raises quiet consoles such as the V.Reader; very loud sound clips.

## 0.33.24 (8 December 2026)
- Uninstall from inside Hopper: Settings ends with "Uninstall, keep my files" and "Uninstall and
  delete everything" (each asks for a second click). The first removes the program, its
  shortcuts and its entry in Windows' list of apps; the second also deletes Hopper's folder with
  the firmware, games, saves and settings. A folder that holds more than Hopper (Documents, the
  Desktop, your home folder) is never deleted whole. Uninstalling from Windows' list of apps now
  also asks whether to delete Documents\Hopper (No unless you choose Yes).
- A small greeting under the version number.
- MobiGo: a cartridge file that Hopper finds badly dumped (a data line that read as always 0 or
  always 1, or misread blocks) now says "damaged dump" on its card in the Games page, not only
  in a short message when it starts. Such a dump can hang on a dark screen (Bubble Guppies with
  data bit 7 missing does): dump the cartridge again after cleaning its contacts.
- New console: the V.Flash (VTech, 2006; the V.Smile Pro in Europe), first steps. Put its boot ROM
  (a 2 MB file such as 70004.bin) in Firmware\VFlash and the discs (BIN/CUE images, or the .7z
  they come in: Hopper unpacks one the first time it is started) in Cartridges\VFlash. The disc
  loads as on the console (about half a minute), then the games show their titles and menus: the
  arrows are the joystick, Enter is Enter, Z X C V the coloured buttons (green selects, red goes
  back). Save states work. Spider-Man's Knowledge World opens, but its Game Zone does not start
  yet. Sound effects and the sounds the games keep in memory play; the music and speech the
  console decodes from the disc, and the 3D pictures, are not emulated yet.
- V.Flash: waits in which a game only re-reads a word of memory until an interrupt changes it are
  skipped to the next event. The Incredibles now runs faster than real time where it ran at about
  two thirds speed, and Spider-Man loads more than twice as fast.
- V.Flash: a screen drawn without sprites (only fills and 3D) is shown after half a second, where
  the last menu used to stay up: Spider-Man's Game Zone now shows its own (green) screen, as the
  game is still running; its 3D is not drawn yet and it goes no further. Sound voices fed by the
  console's DSP now run to their end (silently) instead of playing for ever.
- iOS: Spider-Man: An Origin Story gets past its title screen into the story. Five things stopped it:
  its loading thread never got the lock the main thread kept taking back; Hopper reused a freed
  block of memory at once (Unity still walks a list holding it); the garbage collector was never
  shown the other threads, so it threw away textures still in use; a system call overwrote the
  collector's memory; and a common kind of shader drew nothing.
- iOS (all OpenGL ES 2 apps): shaders that copy a vertex colour into a variable, change part of it
  or use only some of its channels now draw with that colour, where they used to draw transparent
  black; texture coordinates kept in a variable are followed too.
- iOS (all apps): sleep, usleep and nanosleep slept for no time at all, because each wrote its
  result over its argument before reading it. Threads that wait by sleeping now wait, instead of
  spinning and taking the processor from the others.
- iOS: Wreck-It Ralph gets past its title to its menu. Its menu is a movie in three planes (YUV),
  which needs three texture units: apps now get eight, and shaders that read several textures at
  the same place are drawn exactly.
- iOS: opendir, readdir, readdir_r, rewinddir and closedir, and two more std::string functions
  (rfind of a string, replace between iterators). Spider-Man lists a folder that way.
- iOS: the device's volume reads as full (the audio session, AVAudioSession and the music
  player), so apps such as Wreck-It Ralph no longer warn that the volume is off. Pages drawn with
  shaders use all the PC's processor cores.
- Leapster Explorer: games that need LeapFrog's Lightning libraries (about 25 of the cartridges
  tried, Brave among them) now run, with the Didj's own Lightning package (DIDJ-0x000E000B, from
  the Didj's LeapFrog Connect downloads): put it in Firmware\LeapsterExplorer or Firmware\Didj,
  or drop it on Hopper. The Explorer installs the libraries the next time it starts (also one set
  up before), and those games are listed under it. Brave was played from the home screen into its
  Adventure mode. The Set up page says whether Lightning is there.
- Leapster Explorer: cartridges in its own folder show their picture and name from the cartridge,
  and those that need Lightning say so while the libraries are missing.
- Dropping a folder of Didj or Leapster Explorer packages adds each file to the right console
  (it used to be taken for LeapPad2 firmware), and the Explorer's packages can be dropped one by
  one.
- Leapster Explorer: save states. They are kept as the difference from the flash Hopper builds
  from the packages in Firmware\LeapsterExplorer (a state made with other packages says so), and
  they keep the power and sound chip's settings.
- Didj and Leapster Explorer: the Save states page shows each state's picture and time (they
  were not read back).
- Console descriptions brought up to date: the ClickStart has music and speech, the InnoTab 2
  cartridges, the camera and save states, and the Beena's music uses its wave ROM (the stand-in
  synthesizer only plays without it).
- Games page, All games: each game card names the console it starts. Consoles that share a
  cartridge folder (MobiGo and MobiGo 2, V.Smile and V.Smile Motion) list the same file once each,
  which looked like duplicates.
- Games page: a console that needs firmware says so under its name ("Needs firmware: see Set up");
  the words used to run off the right edge of narrow cards.
- Status page: the LeapPad2's cartridges, cameras and microphone show as working, as they have for
  a while.
- Set up page: a LeapPad2 with the system but not LeapFrog Connect's other downloads (language pack,
  built-in apps) no longer shows as "ready". A tablet set up from that stops at its "Download and
  install LeapFrog Connect" screen; the card now says "system only" and points to Find.
- MobiGo: about 10% faster.
- MobiGo and MobiGo 2: a game's Reset progress clears it on both consoles (they share their
  cartridges, and each game has a card under both), and it also clears the MobiGo 2's "Continue"
  moments, which hold the console's memory with the old saves and brought them back.
- MobiGo: a game whose program runs off into blank memory (as a damaged dump does) now stops with
  a message saying the cartridge file may be damaged, where it used to sit on the MobiGo logo.
- Games page: each console's card shows its kind of console (a tablet, a TV with its joystick, a
  handheld, or an open book with its pen) instead of the same tablet for all. On a first start,
  with no games yet, a welcome card says where to begin and leads to the Set up page.
- Save states page: with nothing running it asks you to turn a console on instead of showing the
  LeapPad2's slots; while a console runs, it says whose slots these are.
- Controls page: long headings wrap instead of being cut short, and Ctrl+R (restart) moves to the
  notes. Settings: the picture rotation choices are called "Turn menus" and "Turn games".
- iXL: disc titles keep their spaces ("Handy Manny", not "HandyManny").
- iOS: Spider-Man and Wreck-It Ralph (Unity) now show in landscape, upright and filling the screen;
  they started in portrait, with the sides of their pages cut off. Both leave their start-up
  orientation blank, and Unity turns its picture only when told the device has turned.
- iOS: Spider-Man draws about a third faster: its flat pages, seen through a perspective camera,
  now take the fast drawing path.
- Console page: with nothing running it says to turn a console on. A console that switches itself
  off now says it does so when left alone, and how to turn it on again.
- V.Flash: a disc .7z whose download was cut short shows "incomplete download" on its card,
  instead of failing only when started.
- A zipped cartridge (ClickStart, V.Smile, Telestory, Plug & Play, SmarTV) or an .ipa that will not
  open now says the file is damaged or only partly downloaded, in place of the zip reader's error.
- iOS: toolbar buttons and items, a text view's font and thread scheduling settings, which
  Spider-Man and Wreck-It Ralph ask for.
- iOS: Wreck-It Ralph's Read opens the story; it used to stop the app. A thread waiting for a lock
  held by a sleeping thread now lets time pass, so the sleeper wakes and lets go (before, the lock
  was taken from it, and Unity's loader lost the file it was reading).
- Games page: a console's tab lists the files in its folder that it does not recognise as its games,
  where they used to be left out without a word.
- iOS: apps get a network that only knows the device itself (sockets, the loopback interface), and
  memory mapped at a fixed address, which Unity and its garbage collector ask for. Spider-Man and
  Wreck-It can be started from the Games page; Wreck-It's races still stop.
## 0.33.23 (8 December 2026)
- New console: the Pixter Color (Fisher-Price, 2005). Put its console ROM (.pci) in
  Firmware\Pixter and cartridge dumps (.pci) in Cartridges\Pixter. The mouse is the stylus;
  the dark strip under the screen is the row of printed buttons. Sound effects, the melody
  chips' music (from the recordings in the dumps), the save chip and save states work. All 28
  cartridges tried start and reach their menus.
- New console: the original Pixter (Fisher-Price, 2000), on a new 6502 processor core. Put its
  console ROM (PixterClassic_ConsoleROM_Classic.pci) in Firmware\PixterClassic and cartridges in
  Cartridges\PixterClassic. Touch (calibrate it the first time with the two crosshairs), sound
  effects, both melody chips, the EEPROM and save states work. All 25 cartridges tried reach
  their menus.
- The Pixter Plus and Pixter 2.0 console ROMs run too (with only that ROM in
  Firmware\PixterClassic; the Classic's is used when it is there). The Plus keeps drawings in its
  flash. The 2.0's infrared link is not emulated.
- New console: the Pixter Multimedia (Fisher-Price, 2005; Sharp LH79524). Put its console ROM
  (PixterMulti_ConsoleROM.pci) in Firmware\PixterMulti and cartridges in Cartridges\PixterMulti.
  The stylus, the pad (arrow keys) and A/B (Space, Backspace) work, with sound and the
  cartridges' videos, the save memory and save states; all 7 cartridges reach their menus.
- MobiGo 2: "Reset progress" on a game now clears that game's save. The MobiGo 2 keeps its
  games' saves in slots of its settings record, inside its own memory, and only the game's
  "Continue" moment used to be moved aside, so the game came back with its progress. Hopper now
  clears the game's slot the next time the console is turned on (the console writes the cleared
  record itself), and leaves the other games' saves alone. Resetting the whole console also
  clears the saves its firmware's memory starts with (a real console's dump carries them).

## 0.33.22 (7 December 2026)
- Telestory: Cinderella, Winnie the Pooh and The Lion King (the 2006 books) now narrate cleanly.
  Hopper used to answer their speech chip with random noise, so they sent sound data at the
  wrong times: narration popped, broke up, dropped and skipped words. The chip now answers as
  these books expect (both forms of each command, data only when it asks, and a "ready for the
  next sound" signal), and every sentence plays to the end.
- ClickStart and Telestory: no click when a sound is cut short (turning a page mid-sentence).
- Telestory runs about 8% faster.

## 0.33.21 (7 December 2026)
- iOS apps keep real time on a PC that can't draw 60 frames a second: each frame stands for the
  time it really took, so animations and sound run at the right speed with fewer frames, as on a
  slow iPad. Planes' sound no longer stops and starts every second.
- iOS drawing is faster for scaled pictures (Cars 2 about 25%, Planes about 15% a frame), with
  the same pixels.

## 0.33.20 (7 December 2026)
- iOS text fields work: tap one and type with the PC keyboard (Backspace and Enter too).
  Cinderella's name entry takes a name.
- Frozen: Story Play moves on after you choose a character (key-value observing, which the app
  uses to notice the choice, now works).
- Princess and the Frog: the highlight follows each spoken word across the line.
- Lightning Was Here: no more stray white lines from the puzzle pieces.
- Wreck-It Ralph no longer crashes after the intro (two threads could change the same data at
  once).
- Disney Classics' train scene draws about twice as fast, and sound no longer crackles when an
  app runs a little slower than full speed (it pauses briefly instead).
- Fixes for apps that read large files in pieces (64-bit file offsets).

## 0.33.19 (7 December 2026)
- iOS movies play, with picture and sound: book intros, animated menus and the Disney Classics
  clips. Windows decodes them (Media Foundation, part of Windows); before, they were a black
  screen of the right length.
- Faster ARM processor core for Thumb code, which almost all iOS apps are built from (about
  12% less time in the emulated CPU).
- Starting a cartridge whose file holds data from 4 MB earlier at the start of many 8 KB blocks
  now warns that it was badly dumped (Sofia the First for MobiGo showed patches of noise this
  way).

## 0.33.18 (7 December 2026)
- Memory: stopping an iOS app, an Advanced Pico Beena, a Didj or a Leapster Explorer now frees
  its memory. Before, each one stayed in memory until Hopper closed (256 MB or more for an iOS
  app), so switching between apps a few times could use gigabytes.
- iOS apps run faster:
  - Planes: Fire & Rescue about 4 times faster (it draws with the depth test on, which missed
    the fast drawing path).
  - Landscape apps (Frozen, Cinderella and others) composite their screens about 25% faster,
    with the same picture.
- iOS: first steps for Unity apps (Spider-Man: An Origin Story, Wreck-It Ralph). Spider-Man now
  starts and shows its animated intro, then stops; it is not playable yet. Along the way:
  - Audio Queue sound.
  - OpenGL ES vertex array objects and uniform queries.
  - Correct thread state for the app's memory manager.
  - A fix for text built with C++ string streams.
- The ARM processor core now clears its exclusive monitor when it switches threads, as a real
  kernel does.

## 0.33.17 (7 December 2026)
- New console: **SmarTV Adventures** (Kid Connection's TV learning system, SunPlus SPG288). Put
  cartridge ROMs (.bin) in Cartridges\SmarTV; no firmware is needed. Amusement Park plays: its
  menu, the adventure and the pause menu. Arrows move, Space or Z is OK, Enter or Esc pauses,
  X, C and D are the other buttons; on a controller A is OK and Start pauses. Dropped SmarTV
  ROMs are recognised by their build stamp.

## 0.33.16 (7 December 2026)
- Telestory: the black screen after the headphones page is the toy's own "No TV" (listen-only)
  mode, chosen with the green button; red (TV) shows the pictures. Hopper now says so when a book
  starts and on the Controls page, and that Ctrl+R (or Restart rather than Continue) brings the
  choice back. On a controller, X and Y are now the yellow and green buttons (A red, B blue).
- Dropping a .7z archive unpacks it (LZMA and LZMA2, as 7-Zip makes them) and adds what is in it.
  An archive cut short by an unfinished download is reported as such.
- V.Flash / V.Smile Pro disc images (.bin with .cue) dropped on Hopper go to Cartridges\VFlash,
  with their .cue; they were filed as iXL discs.

## 0.33.15 (7 December 2026)
- Dump: "Copy the disc" copies a V.Flash or V.Smile Pro disc from the PC's own CD/DVD drive into
  Cartridges\VFlash as a BIN/CUE image. Windows gives only each sector's data, so Hopper rebuilds
  the rest of every raw sector (sync, header, EDC and ECC). Checked on a full disc image: all
  152,511 rebuilt sectors match the raw-read original byte for byte. V.Flash games don't play in
  Hopper yet; the copies are ready for when they do.

## 0.33.14 (7 December 2026)
- Games: every game card and every console tile has a "Reset progress" button, just above
  Continue and Restart (shown when you point at the card). Click it, then "Click again to reset".
  - On a game: its "Continue" moment and its own save file (cartridge EEPROM, an iOS app's
    folder) are reset, so it starts over from the beginning.
  - On a console: every game of that console, its save slots and the console's own memory (its
    profiles and the saves games keep inside it) are reset, so it starts as if new. That is how
    to reset games that save inside the console (LeapPad2, MobiGo 2, the Explorer family, V.Reader,
    iXL, InnoTab 2, ClickStart, Beena). The console's name is kept.
  - Nothing is lost for good: the files move to Storage\<console>\Erased.
- The play window's "Erase saves" button is now "Reset progress" too.

## 0.33.13 (7 December 2026)
- MobiGo, MobiGo 2 and V.Reader: Shift+8 (the * key) works every time. When Shift was let go
  before the 8, the console's Exit key was never released, so it worked once at most and then
  seemed dead. A key is now always released as what it was pressed as.

## 0.33.12 (7 December 2026)
- Games: the erase-saves bin is now with a game's Play / Continue / Restart buttons (at the end of
  the row, or just above it when Continue and Restart fill it), instead of hidden in the
  picture's corner. Two clicks, as before.

## 0.33.11 (7 December 2026)
- The play window has an "Erase saves" button (at the end of the buttons under the game). Click
  it, then "Erase saves: sure?": the game's own save file and its "Continue" moment are moved to
  Storage\<console>\Erased and the game starts again from scratch.

## 0.33.10 (7 December 2026)
- MobiGo and MobiGo 2: the * key (Numpad * or Shift+8) is the Exit key, back to the game's menu,
  as on the V.Reader. Esc and F3 still work too.

## 0.33.9 (7 December 2026)
- MobiGo and MobiGo 2 on a game controller: the pad and left stick are its arrows, B is Exit
  (back), Start is OK and Y is Help (the controller did nothing on a MobiGo before). A still
  touches at the pointer.
- MobiGo: the bar's Exit button holds the key a little longer, so a busy game cannot miss it.

## 0.33.8 (7 December 2026)
- Restart the running game from the beginning with Ctrl+R. "Restart the game" is also on the
  Controls page, where it can be given a key of its own. A restart does not keep the moment
  for "Continue".

## 0.33.7 (7 December 2026)
- Games: erase saves per game or per console. Point at a game and click the bin in the corner
  of its picture, then click it again to confirm: its own save file and its "Continue" moment
  go. The bin on a console's tile does the same for all of that console's games and its save
  slots. The files are moved to Storage\<console>\Erased, not deleted, so they can be put back.

## 0.33.6 (7 December 2026)
- Controls page: the keys of the V.Smile, V.Smile Baby, Telestory, Plug & Play and Beena are
  listed with the other consoles' (they were only shown as a message when the console started).
- Telestory: The Lion King book is recognised and starts like Winnie the Pooh and Cinderella.

## 0.33.5 (7 December 2026)
- V.Smile on a game controller: X, Y and the bumpers are the red, yellow, green and blue
  buttons, the left trigger is Help and Start is ABC (A and B stay OK and Quit).
- Games: the V.Smile tabs show one card per title (the newest full-size revision); "Show all
  versions" lists every dump again. Favourites always show.

## 0.33.4 (7 December 2026)
- V.Smile: Toy Story 2 - Operation Rescue Woody starts (it switched the console straight back
  off, as the ON button did not read as held at power-on).
- V.Smile: the 6 MB cartridge dumps start (Lion King - Simba's Big Adventure, Alphabet Park
  Adventure Alt 2 and Alt 3 among them); they hung on a black screen.

## 0.33.3 (7 December 2026)
- Telestory: save states and rewind keep the book's memory (a restored state lost it).

## 0.33.2 (7 December 2026)
- Telestory: all five books tried start (Winnie the Pooh, Cinderella, SpongeBob, Power Rangers
  Mystic Force, Thomas & Friends), and the later books play their narration: the Telestory has
  the ClickStart's speech chip.

## 0.33.1 (7 December 2026)
- Telestory: JAKKS Pacific's TV storybook, a new system. Put each book's ROM (a .bin, or a .zip
  holding it) in Cartridges\Telestory; no firmware is needed. Left/Right turn the page, Z X C V
  are the red, blue, yellow and green buttons, R is Read To Me, Enter is Menu. Winnie the Pooh
  and Cinderella reach their book menus; SpongeBob, Power Rangers and Thomas do not start yet,
  and narration is silent for now.
- Set up page: the ClickStart, MobiGo 2 and MobiGo cards showed the wrong systems' status
  since 0.33.0.

## 0.33.0 (7 December 2026)
- V.Smile, V.Smile Motion and V.Smile Baby: three new systems. Each needs its own system ROM
  (Set up page: 2 MB for the V.Smile and Motion, 8 MB for the Baby); V.Smile and Motion share
  Cartridges\VSmile, the Baby uses Cartridges\VSmileBaby. The joystick is the arrows, Enter (OK),
  Z X C V (red, yellow, green, blue), H (Help), Esc (Quit) and A (ABC); the Baby's keypad is
  Z X C V B, N (cloud), Space (ball), Esc (exit) and 1 2 3 for its mode switch. Nearly all V.Smile
  cartridges tried reach their menus.
- MobiGo 2: copy cartridges with Hopper's own copier program (Dump page): it stands in for the
  console's first built-in game for a moment. Start Hamster Highway and choose Easy to run it.
  Tried in Hopper's own MobiGo 2; not yet on a real one.
- Plug & Play / ClickStart: the chip's timers A and B are emulated.

## 0.32.0 (7 December 2026)
- V.Reader: copying book cartridges in one click. "Make the dumper card" (Dump page) builds a card
  from your V.Reader update image and puts it on the SD card in the PC. Switch the V.Reader on with
  the card in: "HOPPER DUMPER READY" shows across the top, and each book you put in is copied onto
  the card. Nothing is installed on the console. "Bring in books from the SD card" adds them to your
  games under their titles. Dumps made with vrdump (by 1Cadio) are brought in too, checked against
  their CRC32. Tried in Hopper's own V.Reader; not yet on a real one.
- Plug & Play: JAKKS Pacific TV games. The SPG2xx games (joystick, both button layouts, I2C save
  memory), the SPG110 games (Thomas & Friends, Bob the Builder, Disney) and the GeneralPlus GPL16250
  games, including those that boot from NAND (Cars 2, Hannah Montana Pop Tour, Camp Rock, Toy Story
  Mania, Star Wars). Many games now run their sound, and wait loops are skipped (5-25x faster).
- Plug & Play: Toy Story Mania and the Star Wars blaster aim with the mouse (or the pad); the
  left button fires.
- Leapster Explorer: cartridge games start and show, with sound; its tab also lists the Explorer
  games kept with the LeapPad2's cartridges.
- LeapPad: GO works about 4 s after a book first starts (was 7-9 s), and is remembered for next
  time; Monsters, Inc. no longer stalls on its first sound; about 25% faster.
- LittleTouch LeapPad: a Working books list (Pooh Loves You!, What If ...?).

## 0.31.0 (6 December 2026)
- V.Reader: the * key (Shift+8, or * on the number pad) is Exit: it leaves an activity for the
  game's main menu, like Esc.
- LittleTouch LeapPad: a new system. Its books play in a drawn LittleTouch console, touched with a
  finger on the switch grid; it needs the LittleTouch's own ROM in Firmware\LittleTouch.
- Beena: a setting, "Make Beena subtitles for all games", makes the subtitles of every game in your
  folder in the background while Hopper is open (the game you are playing is done last).

## 0.30.0 (6 December 2026)
- LeapPad: the book now lies in a drawn LeapPad Original, with its blue tray, spine clip, speaker
  (which lights while the book speaks), pen, cartridge slot and a power button that can be clicked.
- LeapPad: a book starts shut, showing its front cover (Cover.png in the book's pictures folder);
  touching it, or Page >, opens it. The games list shows each book's cover.
- LeapPad: a Working books list (Games page, LeapPad tab): every book checked page by page in
  Hopper, with its cover, and which of its parts are in your folder; Play starts it.
- LeapPad: the earliest books' kernels (1999-2001) now run: Monsters, Inc., Mother Goose Songbook and
  Bounce, Tigger, Bounce (pen, page turning with GO, touch areas). They play their sounds from the
  LeapPad's own ROM, so they need it in Firmware\LeapPad.
- LeapPad: redrawing while the pen moves takes under a millisecond (it re-scaled the whole page).
- V.Reader: Exit and Main menu buttons on the play bar, as on the MobiGo.

## 0.29.1 (6 December 2026)
- MobiGo: an Exit button on the play bar, and F3 as a second Exit key that also works in full screen
  (where Esc leaves full screen), to leave an activity for the game's menu. Main menu still restarts
  the console at its menu with the cartridge in.
- V.Reader: cartridges dumped as .img disk images now appear in the games list, and VTech's own file
  names (such as Title280000Shrek4_V18) are shown with their proper titles (Shrek Forever After).

## 0.29.0 (6 December 2026)
- Advanced Pico Beena: the SD card reader. Games that save drawings and progress to an SD card (15
  cartridges, such as Pokemon Best Wishes, the PreCure and Sentai games and Anpanman) said the card
  could not be used; now they have one. It is the file Storage\Beena\SD card.img, made the first
  time, and the pictures the games save on it are also copied to Storage\Beena\Drawings as JPEG files.
- Beena speech: no more lost samples (10-13% of them went missing in bursts, so voices could sound
  choppy), and no thump when the Beena is switched on.
- Beena: about 45% faster, and the sound is made at the rate Hopper plays it, with nothing converted.
- Beena: the dates the games see are no longer a day ahead.
- Beena subtitles: made several times faster (on one PC, 6 lines in 15 seconds instead of 65), the line
  being spoken first, at low priority so the game stays smooth. Subtitles stay switched on from one
  game to the next, and carry on being made where they left off; if Whisper fails, Hopper says why.
  The English is larger and easier to read, wrapping onto up to three lines.
- Beena: the English button is green only on cartridges that have English to show.
- MobiGo: a Main menu button on the play bar starts the console again at its menu, the cartridge
  still in (Esc, the MobiGo's Exit key, leaves a game's activities for the game's own menu).
- Subtitle tools: an install that was cut short is noticed and fetched again.

## 0.28.1 (6 December 2026)
- Advanced Pico Beena: the sound no longer comes out garbled and shrill. Hopper skips the time a game
  spends waiting, and was skipping that time's sound too; speech and music now also play smoothly,
  without the harsh hiss above them.
- Beena subtitles are now made by Hopper itself: with the subtitle tools in place, switching Subtitles
  on has Whisper write English for the cartridge's spoken lines in the background, the line being
  spoken first. Each line is kept as it is done, and the Subtitles button shows the progress. No
  script to run and no windows popping up.
- The Beena's English and Subtitles buttons are green when on and grey when off.
- Beena music: the instruments' vibrato from the console's wave ROM (strings, choir, trumpet, reeds).

## 0.28.0 (6 December 2026)
- Advanced Pico Beena: new console. Cartridges (.bin) go in Cartridges\Beena and the BIOS
  (9h0-0008.bios.ic1) in Firmware\Beena. The pen is the mouse: B switches it between the TV picture
  and the book's page; the page keys (0-6, PgUp/PgDn) turn the book, and the arrows and Space (or IJKL
  and Enter) are the pads. Every known cartridge boots, the library lists them by English title (a
  Japanese titles button on the Beena tab switches back to the original titles), and save states work.
- Beena music: with the synthesizer's wave ROM (9h0-0008.midipcm) also in Firmware\Beena, the music
  plays with the console's own instruments and drums; without it, a stand-in synthesizer plays it.
- Beena in English: translation packs built into Hopper draw English over the screens and book pages
  they recognise (T turns them off and on; a pack next to a cartridge replaces the built-in one).
  Optional English subtitles for the spoken lines (S): Get subtitle tools on the play bar downloads
  Whisper and a model of the size you choose (small, medium or large), and F7 copies the game's voices
  out to be transcribed.
- LeapPad (original): the book pages now look like an open printed book, with the touch spots
  realigned to match. Touching the printed GO circle counts as GO, even where the scan cuts the page
  edge; later kernels (Leap and the Lost Dinosaur) and cartridges without a header name are recognised.
- MobiGo 2: the child's name chosen in Hopper now sticks even after the console has saved its settings.
- InnoTab 2: the firmware dump is found under other spellings of its folder name, and Hopper says what
  goes in it when it is missing.
- V.Reader: cartridges dumped as plain FAT images (512-byte sectors) play.
- iOS apps: Planes: Fire & Rescue boots and reaches its story pages; OpenGL ES 2 shaders, GLKit,
  NSKeyedArchiver, NSXMLParser and more of Foundation and the C libraries; sound through RemoteIO.

## 0.27.0 (5 December 2026)
- iOS apps: sound. AVAudioPlayer and OpenAL sounds play (CAF and WAV: linear PCM and IMA ADPCM); on
  Windows, AAC (.m4a) and MP3 sounds are decoded by Windows' own Media Foundation, so Frozen Story
  Theater has sound too.
- iOS apps: The Princess and the Frog and Cars 2 read their pages aloud. Movies (still shown as black)
  now last as long as the real file, which these books wait on before narrating.
- iOS apps: fonts in OpenType's PostScript (CFF, .otf) format are read, with their kerning, so books
  draw text in their own typefaces (Adobe Garamond and Myriad in the PlanetApp books).
- iOS apps: views and child view controllers are no longer thrown away while still on screen, and
  Interface Builder yes/no settings (hidden, clips, touch disabled...) are read the right way round.
  Cinderella now gets past its logo to its licence screen.

## 0.26.0 (5 December 2026)
- LeapPad (original): new console (early). Book cartridges (.bin) go in Cartridges\LeapPad, with
  pictures of the book's pages (png or jpg, one per open spread, in file name order) in a folder with
  the cartridge's name next to it. The book's own program runs: touch GO in the margin to start a page,
  then touch the pictures; music and sound effects play at the right pitch, and notes fade out when
  released (the sound unit is the Leapster's voice engine; its layout follows MAME's Leapster sound
  device). The books' speech (LeapFrog's LFC format, the Leapster's) plays through a decoder translated
  from MAME's when a dump of your LeapPad base unit's ROM is in Firmware\LeapPad (it holds the codebook,
  and the base unit's own sounds and instruments, which then play too); without it, Voice on the play
  bar plays it with a stand-in codebook (right timing, blurred sound), and a speaker badge shows while
  the book talks. The pen lines up with flat scans of whole spreads, margins included; for scans framed
  differently, an align.txt in the pictures folder can move the touch areas. Save states work (Save and
  Load on the play bar), and remember the page picture shown. Show touch areas (play bar) outlines the
  words and pictures the book answers to on the open spread, to check the scans line up. Touches are
  answered in about half a second (they took over a second). The book's volume buttons work. GO on the
  play bar (or the G key) touches the margin's GO for the page picture shown. When the book turns to a
  spread (touching GO), the matching page picture is shown, found by the first number in the file names
  ("Pages 10-11.png").
- iOS apps (new, early): 32-bit iPad apps run without Apple's firmware; Hopper supplies the parts of iOS
  they use (Objective-C runtime, Foundation, UIKit, Core Animation, OpenGL ES 1.1 drawn in software,
  Interface Builder files). Put decrypted .ipa files in Cartridges\iOS; each app's card shows how far it
  has been tried, and the full list is on the Dump page under iOS apps. The Princess and the Frog, Cars 2
  and Frozen Story Theater start and show their menus. Text is drawn: story text (Core Text), labels and strings, in the app's own
  fonts or, for Apple's, the Liberation fonts with the same letter widths. Sound and save states are still to come.
- Controls page: laid out cleanly. The Didj and Explorer buttons have their own group under the tablet's,
  the emulator's keys and the notes share the right column, long names shrink or end in "…" inside their
  boxes, and a narrow window shows one column.
- Games page: the console tabs scroll sideways with the mouse wheel (or the arrows at their ends) when
  they don't all fit. Long game names and console details stay inside their cards.
- MobiGo: the bad-dump warning also catches dumps with words misread at the same spot of every 128-byte
  block. Madagascar 3's dump has thousands of these, which made the MobiGo 2 restart when the game was
  started; a fresh dump is needed.
- iXL: titles can also be zips of a title's folder (title.xml with its games, stories and pictures),
  as well as PC discs. Put them in Cartridges\iXL.
- iXL: Mickey's Clubhouse's games start (they stopped at their loading picture): Hopper's folder for a
  title no longer keeps the apostrophe in its name, which the iXL's Flash player cannot open.
- Leapster Explorer: new console (early). Hopper builds the console's memory from the packages LeapFrog
  Connect downloads for it (Firmware Base, Firmware Bulk Empty and the two language packs; Set up,
  Leapster Explorer, Choose folder) and starts LeapFrog's own system: it reaches the first-run language
  screen and the buttons work. Sound and save states are still to come.
- Leapster Explorer: the touch screen works (click or drag on the picture). The console's kernel now
  finds the panel, so the first start asks for the screen to be calibrated: touch each target dot. After
  that, signing in, the Connect notice and the settings respond to touch. Cartridges are recognised and
  shown on the home screen, but starting one doesn't work yet.

## 0.25.0 (4 December 2026)
- MobiGo 2: the child's name can be chosen in Hopper (Set up, MobiGo 2, Name…). The console and its
  games use it in place of the name in the MobiGo's own memory; leave it empty to keep that one.
- iXL: a game started from Hopper now opens on its own title. The iXL's menu always opened on its
  built-in Fisher-Price title (the monkey games), so the game you picked seemed not to load. Hopper now
  lists the title next to the built-in one and taps the menu's arrow once when the menu first appears;
  the built-in title is still one arrow away.
- MobiGo: Hopper warns when a cartridge file looks badly dumped, where one data line lost contact
  while the cartridge was read, so a bit is almost always 0 (or 1). Such a dump freezes or glitches;
  dumping the cartridge again fixes it. Long messages at the bottom of the window now wrap and stay
  up long enough to read.
- LeapPad2: the cameras. Both the front and the rear camera work: the About Me photo, the camera widget
  and the programs that take pictures show the viewfinder, take photos and save them on the tablet. Like
  the InnoTab's, the camera sees the newest picture in Hopper's Camera folder, or a test card.
- LeapPad2: the microphone. When a program records your voice, Hopper opens the PC's microphone (and
  closes it as soon as the recording stops). Settings has a switch to keep it off; then the tablet hears
  silence. Recording used to finish instantly, which could make a recording program hang.
- Faster LeapPad2, InnoTab 2, iXL and Didj: about a quarter less work in InnoTab cartridge games and up to
  a tenth less on the LeapPad2. The InnoTab's system turns the processor's alignment checking on and off
  over a hundred thousand times a second, and each time Hopper threw away all its memory translations;
  now only changes that matter do that. Block loads and stores and single word loads also take shorter
  paths.
- InnoTab 2: the camera screen's buttons (the picture frame choice, the effects wand) draw in their own
  colours instead of bright green squares: they are 16-bit pictures with 4-bit transparency.

## 0.24.0 (3 December 2026)
- InnoTab 2: TMNT's levels play. Their scrolling backgrounds (tile layers) and all the game's sprites
  draw, and the music and sound effects play: the tablet's sound unit (the same design as the MobiGo's)
  is now emulated.
- InnoTab 2: levels run about twice as fast on the PC. TMNT waits with a busy loop that was three quarters
  of its work; Hopper now skips it while keeping the game's timing.
- InnoTab 2: Mickey Mouse Clubhouse's intro, menu and games work: colour gradients, clip rectangles and
  masks in the graphics chip, and the PPU's 320 x 240 mode its games use. Penguins of Madagascar's menu
  draws fully.
- MobiGo 1 and 2: no more stutter once a second with rewinding on. Each second's rewind copy was compared
  with the one before on the emulation's own thread, which took longer than a frame; that now happens
  alongside, and frames come out evenly.
- InnoTab 2: backgrounds built from mirrored tiles draw right (Mickey's sky, the arch in Penguins'
  dance game were jumbled): tiles may carry their own palette and flips.
- InnoTab 2: the tilt sensor. Games steered by leaning the tablet (Mickey's Fly the Toon Plane) take the
  tilt keys or the controller's stick, as on the LeapPad.
- InnoTab 2: the camera. The shutter button (F5 by default) or Photo Fun opens the viewfinder, and photos
  are taken and saved on the tablet. The camera sees the newest picture in Hopper's Camera folder (made
  the first time the InnoTab starts; JPEG, PNG or GIF); with none there, it sees a test card.
- InnoTab 2: save states, Continue and the save slots work. A state keeps the tablet's storage as it
  was then too, so loading one also brings back the profiles and saved games of that moment.
- iXL: touches land where you tap. The play window converted them as if the screen were 480 x 272, so a
  tap on a title's buttons hit somewhere else (often the arrows), and games seemed not to start.
- InnoTab 2: a game with unexpected graphics settings can no longer stop the tablet with an internal
  error.

## 0.23.0 (1 December 2026)
- New console: the VTech InnoTab 2 (first version). From a dump of the tablet's built-in memory
  (userdata.bin, about 2 GB; drop it on Hopper or use its Set up card) Hopper starts the tablet's own
  system: sign-in, the family's profiles and the home screen, with touch (the tablet's own calibration),
  its buttons on the keyboard (Esc Home, F1 Help, = and - volume, F3/F4 brightness, End power) and sound.
  The menus are drawn for holding the tablet upright, so the picture is turned (F9 turns it further).
  Hopper never changes the dump: what the tablet writes is kept in Storage\InnoTab2. It starts on the
  PC's date and time. Cartridges, the camera and save states are still to come.
- InnoTab 2 cartridges: dumps in Cartridges\InnoTab are listed on the Games page and go in the slot
  (also while the tablet runs). The tablet recognises them, shows the cartridge's own picture on its home
  screen and starts its game.
- InnoTab 2 cartridge games play: Hopper now draws the tablet's OpenVG graphics chip, which the Flash
  games draw with (shapes, pictures, fades, blending). TMNT Turtle Power runs from its title through the
  menus, the story and the level map, with touch and music. Gradients, outlines and the separate
  sound-effects chip are still to come.
- InnoTab 2: its sound was garbled (the stream could slip by a byte); it is clean now.
- iXL: a card built from an incomplete copy of the DeviceFiles made the iXL say "Oops! It looks like
  there's an error" after choosing the child. Hopper now notes which firmware each card was built from and,
  when that changes (or on the first start after this update), puts back any firmware files the card is
  missing. Titles, children, pictures and songs are kept. The Set up copy skips Windows' Thumbs.db
  files and checks every file arrived whole.
- MobiGo 1 and 2 run with about a third more headroom: the firmware's wait for an interrupt (nearly half
  of everything it runs at the menu) is now skipped straight to the next event.
- The InnoTab 2 starts 2 s faster (its search for an internal NAND chip that eMMC models lack now ends
  at once).
- Drop detection tells InnoTab cartridges (Cartridges\InnoTab) from MobiGo 2 NAND dumps and V.Reader
  books, which share their size or layout.
- Set up: a new drop area takes firmware and games. Drop a file or folder anywhere in Hopper (or use its
  Choose file and Choose folder buttons) and Hopper works out which console it is for from its size and
  contents, not its name: LeapFrog Connect's packages or a firmware zip (LeapPad2), a ClickStart BIOS,
  a MobiGo ROM, MobiGo 2 dumps, a V.Reader card image, a Didj flash dump or the iXL's DeviceFiles.
  Cartridge files and iXL discs go to that console's games. Several files can be dropped at once, and a
  folder holding a mix is sorted file by file.

## 0.22.0 (1 December 2026)
- Set up: a DeviceFiles folder dropped onto the Set up page sets up the iXL. Choosing a file from the iXL's
  DeviceFiles with the V.Reader card's button now says to use the iXL card instead, and an old error no
  longer stays on the page when you choose something new.
- iXL: Batman, Handy Manny, Toy Story, Disney Princess and SpongeBob discs (the v2.0.0 ones with the games)
  now install and play. Two bugs: titles named in the iXL's own commented-out title list (Batman, Handy
  Manny, Toy Story...) were taken as already installed, and a title folder with a space in its name
  ("Toy Story", "Disney Princess") left its games stuck at their loading picture. Titles installed by
  earlier versions move to the new folder by themselves.
- Didj: 3D games no longer make garbage on every drawing call (Sonic: from 157,000 allocations a minute to
  under 400), which keeps memory clean-up pauses out of play.
- MobiGo 1 and 2: about 5% faster (finished frames are copied as one block).
- The LCD grid screen effect is five times cheaper: 7 ms a frame at 4K instead of 36, so it keeps up at
  60 frames a second.
- If a console's progress cannot be saved to the Storage folder (a full or read-only disk), Hopper now
  says so, once, and lists it on the Problems page, instead of failing silently.
- An internal error in Hopper while a console runs now stops just that console, with a plain message and
  the details on the Problems page, instead of closing the app.

## 0.21.0 (1 December 2026)
- New Test page (under Help): every button and key lights while held, the controller box shows whether a
  controller is connected and where its sticks and triggers are, the tilt box shows the lean the tilt
  keys, stick and on-screen pad add up to, a touch box shows clicks and drags, and beeps check each
  speaker. With a game running it lists what Hopper passed to the console: buttons, touches (in the
  console's own pixels) and tilt.
- iXL: choose the first child's name (Set up, iXL, "Child's name…"); the name list shows it from the
  console's next start, instead of "Player".
- MobiGo 1 and 2 run about 1.6 to 1.8 times faster: the processor no longer re-reads every interrupt source
  before each instruction or looks up where its code is for each fetch. Pictures and sound are unchanged,
  and save states from 0.20.0 still load.
- LeapPad2 and Didj: composing each frame's layers takes half the time.
- Fewer allocations per frame on the Didj, LeapPad2, V.Reader and iXL (no garbage per OpenGL call, triangle
  or sound buffer).
- MobiGo 1: tested taps in ten cartridges (Sesame Street, SpongeBob, Chuggington, Brave, Mickey, Tangled,
  Scooby-Doo and others).
- MobiGo 1: the keyboard types. It reads three of its nine key columns on different pins from the
  MobiGo 2, and those read as always pressed, so no key registered. Shrek and Toy Story 3, which start by
  asking for a name, now get past it.
- A very small or narrow window no longer crashes Hopper, and a long page in a narrow window scrolls all
  the way to its end.
- Loading a damaged save state leaves the running console as it was, instead of half restored.

## 0.20.0 (1 December 2026)
**New console: LeapFrog Didj**
- Runs LeapFrog's own Didj system from a dump of its 256 MB flash chip (Set up, Didj): profile menu, intro
  video, buttons, sound, cartridges (FAT images or raw UBI dumps, with their titles from meta.inf) and save
  states. The console's flash is kept in Storage\Didj, so profiles and progress stay.
- 3D: the Didj's OpenGL ES library is replaced by a stand-in that hands the calls to Hopper's renderer
  (the same one the LeapPad2 uses), with the Didj's extra calls (hardware buffers, gluPerspective and
  friends, draw-texture).
- Tested without a window: all 13 cartridges at hand reach their menus or play, among them Star Wars Jedi
  Trials and The Clone Wars, Sonic, Tinker Bell, Indiana Jones, Nancy Drew, SpongeBob Fists of Foam, Neopets,
  Wolverine and Super Chicks (a raw cartridge dump).
- 3D fog (linear, exponential and squared exponential), as used by Jedi Trials.

**New console: Fisher-Price iXL**
- Runs Fisher-Price's own iXL system from its DeviceFiles package (Set up, iXL; Hopper copies it to
  Firmware\iXL). The iXL is the V.Reader's chip with a 320 x 240 screen and a four-layer display engine.
  Name list, menu, writing pad, photos, music player, stories, art studio and Flash games, with sound, touch,
  Home and volume buttons, and save states. The console's memory is kept in Storage\iXL.
- Titles install from the iXL PC discs (.iso or .bin) in Cartridges\iXL: choosing a disc copies its title
  onto the iXL the first time. Imaginext (Dinosaurs), Scooby-Doo and R9710 (Kai-lan) carry their titles;
  Cars 2, Green Lantern, Toy Story, Mickey and the other R/V/W discs hold only the PC software (their titles
  came on SD cards), and Hopper says so.
- Your own pictures and songs: pictures (JPEG, PNG, GIF) in Cartridges\iXL\Photos and MP3s in
  Cartridges\iXL\Music are copied onto the iXL the next time it starts, and show in its photo album and
  music player. Pictures are fitted to the iXL's 320 x 240 screen.
- The iXL needs a child on its name list: Hopper adds one, "Player". The name list takes touches about
  15 seconds after switching on, while its song plays.
- The play window has Home and Rotate buttons for the iXL. Its name list and stories are drawn for the iXL
  held on its side; Rotate turns the picture (remembered separately from the LeapPad2's).
- Played without a window: every game of the built-in title, Imaginext, Kai-lan and Scooby-Doo, leaving each
  with Home; a 13-minute session of random touches ran without a hang.
- Found and fixed on the way (V.Reader core): the serial port's interrupt is 10, not 9; the idle loop is now
  found in either kernel, so the iXL rests between interrupts instead of spinning (start-up to a game: 200 s
  of the build machine's time before, 25 s after).

**MobiGo**
- MobiGo 1: taps register. Its touch panel is wired differently from the MobiGo 2's; Hopper used the
  MobiGo 2's wiring, so the panel read as held down in one spot and no tap ever counted (seen in
  Scooby-Doo: Mystery Town). Taps now land where they are made.
- Tilt: the tilt keys on the Controls page (W, A, S, D by default) and a controller's stick now tilt the
  MobiGo too. On the MobiGo those keys tilt rather than type; set other tilt keys to type W, A, S or D.

**Other**
- Screenshots are named after the console that took them.

**Speed**
- 3D: flat 2D triangles with the depth test on (as the Didj draws its menus and sprites) take the fast
  rasteriser; Indiana Jones on the Didj: 134 s to 89 s for 101 emulated seconds. Multi-register loads and
  stores within one page of RAM skip per-word lookups.

## 0.19.0 (1 December 2026)
**V.Reader: runs at its real speed (smooth pictures and sound)**
- The V.Reader's clock ran at a fifth of its real speed. Its timers count the 27 MHz crystal, and Hopper
  counted them at 5.4 MHz, so the console's 2 ms tick came every 10 ms. Every wait in the console's programs
  took five times as long: books animated at about 2 pictures a second, the sound program refilled its buffer
  late so speech and music came in bursts, and start-up took about 30 seconds. Found by reading the time the
  book itself sees: 78 seconds after power-on, it believed 15.7 seconds had passed.
- Now the menu comes up about 8 seconds after power-on, animations run at 12 to 15 pictures a second, and the
  sound plays without gaps. Save states made with earlier versions still load; they pick up the right timer speed as they load.

**V.Reader: copying book cartridges with a helper on the console**
- The V.Reader does not offer its cartridge over USB, so Hopper now puts a small helper on the console that
  copies the cartridge onto an SD card. Dump page, V.Reader: "Make the helper card" makes a copy of VTech's
  own update card (the one Hopper already uses) in which only the console's start-up script is changed: a few
  lines added at its end, and that script's checksum in VERSION.TXT updated. Installed with VTech's normal
  update method (SD card in, switch on); like any VTech update it erases the console's profile.
- With the helper in place: book cartridge in, an SD card with a HOPPER folder in, wait a minute; the console
  copies the cartridge to HOPPER\BOOK1.BIN (BOOK2... for the next ones). "Bring in copies from the SD card"
  turns them into cartridge files in your games.
- How it was checked: in Hopper's emulated V.Reader, booted from the helper card with the Dora cartridge, the
  copy matched the cartridge byte for byte over the 128,128 sectors the console's driver offers (the last
  2,944 of the chip's 131,072 are never used by the book's file system and come in blank), and the converted
  copy opens and plays in Hopper. The card change was checked against VTech's card: only the start-up script
  and one line of VERSION.TXT differ; the checksum formula reproduces VTech's own value. Not yet tried on a
  real V.Reader.
- The console's shell (busybox 1.15 hush, built without if, loops or case) shapes the helper: tiny scripts
  that loop by restarting themselves, written into the console's RAM at start-up. See "Dumping notes".
- Fixed: Hopper's check for a V.Reader cartridge looked for a folder named exactly BOOKS; cartridges keep it
  as BOOKS~1 (with the long name "Books").

## 0.18.3 (30 November 2026)
**V.Reader: stuttering picture and voice**
- Measured on the build machine while a book plays: the console keeps up on average, but the window's
  drawing thread kept stopping to ask the console small things ("is it paused?") and had to wait until the
  console finished the frame it was working on, often 25 to 70 ms. The window now reads those answers
  without waiting (longest wait measured afterwards: under 0.02 ms).
- Every 30 seconds Hopper wrote the V.Reader's memory card to disk on the console's own thread, freezing
  picture and sound for about a quarter of a second. The writing now happens alongside.
- The V.Reader's frame is run in four parts, so a touch or key never waits a whole frame either.
- Sound keeps about 120 ms in reserve at the sound card (was 60 ms), so a frame that takes longer than its
  time (a page being drawn, a book opening) does not run the voice dry.
- In the corner of the Games window: "Slowest frame N ms", the console's longest frame in the last second.
  Under 17 ms is smooth; above that the console itself is falling behind for a moment.
- Not yet seen on the owner's PC.

**Dump page: no V.Reader cartridge copy**
- Tried on the owner's V.Reader: over USB it offers Windows only its own memory (one 48 MB disk: 32 MB FAT
  and 16 MB unallocated), never the cartridge, whether the cartridge goes in before or after switching on.
  The button is gone and the page says so; copying a V.Reader cartridge needs a cartridge reader.

## 0.18.2 (30 November 2026)
**Smoother pictures on large windows**
- V.Reader, MobiGo and ClickStart: the play window treated every one of the console's 60 frames a second as
  a new picture, even when the screen stood still, and enlarged each one to the whole window again. It now
  redraws only when the picture really changed. Measured on the build machine at 3840 x 2160 with Enhanced
  upscaling and a still V.Reader screen: 56 ms of drawing per refresh before, 12 ms after.
- Painting the window's background is several times quicker (it was done one pixel at a time).
- New in the corner of the Games window while a game runs: "Pictures N/s, M ms", how many new pictures the
  play window showed in the last second and how long one took to draw. If a game still looks choppy, that
  figure says whether the drawing is the cause.
- LeapPad2: when a game cannot keep full speed for a few seconds with HD vectors on, Hopper suggests a lower
  setting once. HD 4x draws the 3D sixteen times over, on the same thread that runs the tablet.

## 0.18.1 (30 November 2026)
- V.Reader "Copy the cartridge": when no cartridge drive is found, the message now says what each removable
  drive Windows shows actually holds (its size and folders, or why it could not be opened), so the cause can
  be told. First tried on a real V.Reader today: it found no drive; why is not known yet.

## 0.18.0 (30 November 2026)
**Choppy pictures and black flashes (LeapPad2, V.Reader)**
- The Games window was being redrawn whenever the Speed or Processor figure in its corner changed by a
  percent, which is many times a second while a game runs, and it is drawn by the same thread that shows the
  game's pictures. With a large library (82 games with pictures: about 10 ms a redraw on the build machine,
  more on a large or high-DPI screen) the game's pictures arrived late and unevenly. The figures are now read
  every two seconds and only move when they change by a couple of percent.
- LeapPad2: the picture is now put together by the tablet's own loop at the moment its display starts a frame,
  with the tablet stopped. Before, the window's thread read the tablet's frame buffer while the tablet ran on,
  and could catch a game between clearing the buffer and drawing into it: a black or half-drawn picture.
- Neither fault could be reproduced on the build machine (it is too slow to run a game at full processor
  speed), so these are fixes for causes found by reading and measuring, not yet confirmed on the owner's PC.

**Continue, play time, favourites**
- Continue where you left off: closing a game (or Hopper) keeps the moment, and the game's tile then offers
  "Continue" next to "Restart". Double-clicking a tile continues if it can. Each console keeps one such moment,
  for the game closed last: going back also restores the console's own memory, so an older moment would undo
  what a later game saved. Games closed within half a minute of starting are not kept. "Keep my place" in
  Settings turns it off.
- Under each game: how long it has been played and when last. Counted while the game runs (not while paused).
- Favourites: the star in the corner of a game's picture; favourites are listed first.
- "Recently played": a row at the top of the Games page.

**More optional extras**
- Settings of a game's own: while a game runs, the Settings and Controls pages have a switch "Only for
  <game>". On, the HD, screen effect, upscaling, rotation, keys and controller buttons chosen are kept for
  that game alone and come back whenever it is played; everything else keeps the shared ones.
- Slow motion: "[" steps through half speed, quarter speed and normal (sound is off while slowed). Frame by
  frame: "]" pauses, and each further press moves one frame. Both keys can be changed on the Controls page.
- A controller alone can choose a game: with nothing running, the direction pad or left stick moves a
  highlight over the Games page, A starts (or continues) it, Y makes it a favourite, the bumpers change
  console.
- Your own picture for a game: drop a PNG or JPG onto its tile. (A picture with the game's name next to its
  file still works.)
- Colours (Pond, Midnight, Plum) and Size (Normal, Large, Largest) in Settings.
- Scroll bars: Save states, Controls, Settings, Set up, Dump and Status now scroll when they are taller than
  the window (mouse wheel, or drag the bar); the Games page has a bar too.
- Checked on the build machine: a MobiGo 2 closed at 29.9 s and continued carries on from there; frame step
  moves exactly one frame and half speed runs 1.00 s of console time in 2 s; scrolling, the controller walk,
  a game's own settings and the play records have tests. Not seen on Windows: dropping a picture, and all of
  the above in the real windows.
- Not done yet: recording video and sound.

## 0.17.0 (30 November 2026)
**Save states: far smaller, more of them, and rewind**
- LeapPad2 states were about 180 MB each because each held the tablet's whole storage chip. Now the chip is
  written once, as a "base" file next to the states, and each state holds only what differs: 10 to 13 MB in the
  tests (more in the middle of a big game). A base nobody leans on any more is removed by itself; a new one is
  started if the storage drifts far from it. States saved by earlier builds still load.
- Twelve places per console instead of six (quick save and slots 1 to 11), six to a page.
- Rewind (ClickStart, MobiGo, MobiGo 2): hold F10 and the game runs backwards at five times speed, up to two
  minutes. Switch on the Save states page; the key can be changed on the Controls page. On the MobiGo it stops
  at the last moment the game saved its progress, and it costs about 4 % of speed on the build machine. The
  LeapPad2 and V.Reader are too large for it.
- Saving and loading states of every console is quicker inside (number arrays no longer go through one
  reflection call per number; the files are byte for byte what they were).
- Checked: a LeapPad2 state saved, run on and loaded returns to the saved moment with the saved picture; a
  MobiGo 2 rewound six seconds shows the very picture it showed six seconds before, then runs on.

**Screen effects, game search, tilt pad, problem reports**
- Settings has a new "Screen effect": Off, LCD grid (the fine dot pattern of a handheld's screen) or Scanlines.
  It only shows when the picture is at least twice the console's own size, so small windows stay clean.
- Games: just start typing to find a game by name; Backspace corrects, Esc clears. (Off while a game is
  running, because the keys are then the game's buttons.)
- Tilt pad: a small round pad at the right end of the bar under a LeapPad2 or MobiGo game. Drag inside it to
  lean the console any way round, corners included; let go and it is level again. The LeapPad2 feels how far
  you pull; the MobiGo, whose tilt switch only knows eight directions, gets the nearest one. The tilt keys
  still work and add to the pad.
- Problems (new page, under Help): Hopper now keeps a note of every error it meets (a game that would not
  start, a save state that failed, a copy that stopped, a crash) in "problems.log" in its folder. "Report on
  GitHub" opens a ready-filled report at github.com/m8es/Hopper/issues with the Hopper version and the latest
  notes; nothing is sent until the person presses GitHub's own button, and nothing is ever sent on its own.
  The notes name the console and game that were running; the places of folders on the PC are taken out.
- Tidying: the V.Reader's picture size is reported correctly to the window, the tilt state is cleared when a
  game is closed, and an unknown screen-effect value in an old settings file falls back to Off.

**Easier to find your way**
- Notes: small "i" marks next to page titles, every Set up and Dump card, the settings and "needs firmware".
  Click one for a short explanation in plain words (what the thing is, what to do, what to try if it does not
  work); click anywhere to close it.
- The page list is in three groups: Play (Games, Save states, Controls, Settings), Your consoles (Set up, Dump)
  and For the curious (Console, Status).
- Fixed text running under the Upscaling choices and over the Set up page's introduction.

**Dump (new page): copying your own cartridges and consoles over USB**
- Nothing is opened or taken apart: the console reads its own cartridge and Hopper fetches it over the
  console's USB link. Not yet tried on real consoles; everything below was tested against the consoles' own
  software or stand-ins for it (see "Dumping notes").
- LeapPad2 (and, by design, LeapFrog's other Linux tablets): "Copy the cartridge" and "Copy the system
  software". Hopper talks to the tablet's own file service (the one LeapFrog Connect uses) over the USB network
  link, reads the cartridge's flash partition into Cartridges\LeapPad2 (named after the game), or the kernel,
  system and content partitions into Firmware\LeapPad2 as kernel.uImage, rootfs.tar.gz and
  bulk-content.tar.gz. Needs LeapFrog's USB driver (installed by LeapFrog Connect).
- V.Reader: "Copy the cartridge". The V.Reader shows an inserted cartridge to Windows as a removable drive;
  Hopper finds it, reads it whole and writes the dump Hopper's V.Reader uses.
- MobiGo, MobiGo 2: not yet. Their USB link is a drive for VTech's download program; reading a cartridge through
  it has not been worked out. ClickStart: no USB link on the console.
- Every console now carries its own dumping notes (emu.Systems), so new consoles add theirs in one place.
- The firmware reader copes with a used tablet's flash (blank first blocks, several copies of a block).

## 0.16.0 (30 November 2026)
**New consoles: VTech MobiGo 2 and MobiGo**
- Hopper runs the MobiGo 2 and the first MobiGo: the GPL16250 chip's unSP 2.0 processor, picture unit (tile pages,
  sprites, blending, fades, the frame-base renderer), 32-voice sound unit and the two DAC channels, timers, the
  real-time clock, DMA, the key matrix, the touch panel, the motion sensor, and the MobiGo 2's NAND and SPI flash.
  The US MobiGo 2 firmware boots to its home menu; tapping an icon opens it (tested with the paint studio).
- Cartridges, tested on the MobiGo 2 with the owner's 14 dumps (start from the home menu's Cartridge icon, choose
  the player, run to the game's menu): 13 reach their title and main menu with picture and sound: Shrek Forever
  After, Elmo and Abby, SpongeBob, Scooby-Doo, Chuggington, Brave, Penguins of Madagascar, La Casa de Mickey
  Mouse, Thomas and Friends, Jake and the Never Land Pirates, Mickey Mouse Clubhouse, Tangled and Toy Story 3.
  mobigo_251100.bin stops just after it starts (a return to a wrong address inside the cartridge's code); the
  emulator this is ported from stops at the same instruction, so the cause is something neither models yet.
  On the first MobiGo the same 13 reach their game menus (three first ask "What's your name?", the console's
  normal first-run question). Its cartridge slot turned out to be on chip select 2, where its system looks for
  the cartridge, not chip select 3 as on the MobiGo 2 (the emulator this is ported from had it on 3, so its
  MobiGo 1 never saw a cartridge). mobigo_251100.bin fails on both consoles, on the first MobiGo by running into
  blank memory, which points to a damaged or incomplete dump.
- When a MobiGo switches itself off (its power key, or its own idle time-out) the screen goes dark as on the real
  console, and the next touch or key turns it back on, instead of closing the game window. If a MobiGo program
  stops, Hopper says why instead of "The tablet switched itself off".
- This is a port to Go of the MobiGo2Emulator project's machine code (C++, GPL-2.0 or later). Before it was used,
  the port was run side by side with that emulator: after 300 million instructions (start-up to the MobiGo 2
  home menu) and 200 million on the MobiGo, every register, the cycle count and all of memory were identical.
- Controls: click or drag on the picture to touch; letters, Space, Enter and Backspace type on its keyboard;
  arrows are the direction pad, Ctrl is OK, Esc is Exit, F2 is Help (Tab stays Hopper's fast-forward), [ and ] are its keyboard arrows, / is ?;
  Home, End, Page Up and Page Down tilt it. Save states work (about 1 MB each). The console's flash, with its
  profiles and saved games, is kept in Storage\MobiGo2\nand.bin (with a .bak of the previous copy).
- V.Reader cartridges (the owner's four dumps) are 64 MB NAND chips with spare bytes, holding a plain FAT16 file
  system with the book in a VTFlip container; they sit on the same flash controller as the built-in memory.
- Set up has MobiGo 2 and MobiGo cards. The MobiGo 2 needs its 128 KB internal ROM, 2 MB SPI flash and 132 MB
  NAND flash: choose a folder or zip holding them and Hopper finds each by size (a NAND split into .part files is
  joined). The MobiGo needs its 8 MB system ROM. MobiGo cartridges go in Cartridges\MobiGo and appear under both
  consoles. "Add games from a folder" sorts MobiGo cartridges there.
- Speed: on the 2 GHz test machine the MobiGo 2 runs at about 80 % of real time in its menus; a typical desktop
  processor is about twice as fast, so it should run at full speed on most PCs; not yet measured on the owner's PC.

**Licence**
- Hopper is now free software under the GNU General Public License, version 2 or later (needed to use the
  MobiGo2Emulator code). It still includes no LeapFrog or VTech software.

**Pixel perfect (all consoles)**
- Settings, Upscaling: a fourth choice, Pixel perfect. The picture is always enlarged by a whole number (also in
  full screen and with "Fill the window"), each console pixel an exact square block, with plain borders for the
  space left over.

**Set up page**
- ClickStart, MobiGo 2 and MobiGo share one row; "Add games from a folder" and "Open games folder" moved next to
  the title, so the page fits the window.

**Releases**
- GitHub now publishes a release by itself whenever a new version reaches the main branch.

**V.Reader (new)**
- The V.Reader is in the library and works as a whole console: its own menu, touch, buttons, sound, cartridges
  and save states. It starts from the owner's update card image (Set up > V.Reader > Choose card image…, kept in
  Firmware\VReader); Hopper keeps its own copy of the card in Storage\VReader, so the name and settings entered on
  the console stay. Start-up (about 30 s on the console) runs at full PC speed, so the menu shows after about 6 s.
- Cartridges: put dumps in Cartridges\VReader (or use "Add games from a folder"); they appear under V.Reader with
  readable titles. All four of the owner's books (Dora and the 3 Little Pigs, Hello Kitty's Surprise, Princess
  Gift from the Heart, Tinker Bell and the Great Fairy Rescue) show on the menu, open, and play with narration.
  Choosing another book while the V.Reader runs swaps the cartridge without restarting it.
- Controls: click or drag on the picture to touch; letters, digits, Space and Backspace type; Enter is OK, the
  arrow keys are its arrows, Esc is Exit, F2 Help, = and - volume, F3 brightness, F4 music, Insert Backpack, Home
  Game; hold End for the power button. Save states work (about 10 MB each; a state belongs to the book that was
  in).
- How: Hopper emulates the SD half of the storage controller (Nuvoton's FMI) and starts the system with its own
  small start-up script, which puts the card's NAND1-1 and NAND1-2 folders where the system expects its
  built-in flash. Also emulated: the screen (LCD controller, frame interrupt and copy engine), the touch panel and
  battery reader, the keypad, the audio unit (22 kHz, the single speaker played on both sides), the cartridge
  port (the FMI's NAND port, with the cartridges' XtraROM ID), the power button, the watchdog and reset bits, and
  the unique-key block the boot loader leaves in on-chip memory (taken from the card's LOADER folder), which the
  menu package's decryption needs. Much of this was confirmed against VTech's GPL source release for the
  V.Reader (the owner's copy), which names the keypad's keys, the audio unit and the NAND driver. The kernel's
  idle loop now waits for an interrupt instead of spinning, so the console uses little of the PC.
- A detail that cost a while: VTech's kernel ignores the boot loader's parameters (its machine description says
  they are nowhere); Hopper points it at them.

## 0.15.0 (30 November 2026)
**LeapPad2**
- The built-in apps are on the home screen: Pet Pad, Camera, My Stuff (the gallery), Music and Sneak Peeks next
  to Cartridge and My Books. Each app's meta.inf says which player profiles may see it; My Books grants every
  profile (DeviceAccess=1), the others said nothing, so no profile saw them. Hopper's storage update step now
  grants the built-in apps to every profile, once, on the next start of an existing tablet, and when the
  built-in content is installed on a new one. Pet Pad, the Camera menu and the Music player were opened and run.
- 3D lighting: games that light their models (Pet Pals 2's animals) are drawn shaded instead of flat. Per-vertex
  lighting as OpenGL ES 1.1 defines it: up to eight lights, materials, attenuation, spot lights, colour material;
  animated (skinned) models light correctly too.
- Smoother picture: each new frame from the tablet is shown at the start of one of the monitor's own refreshes
  (timed by Windows' desktop compositor), so frames arrive on an even beat with no tearing, and a 30-frame game
  shows each of its frames for exactly two refreshes. Games still run at their own speed: nothing about their
  timing changes.

**Save states**
- Tests now fail if a change would alter the save-state layout of either console, so states keep loading across
  versions. (During this version a change to the processor briefly did; it was caught and undone.)

**V.Reader (started; not in the interface yet)**
- The V.Reader is a Nuvoton W55VA91 (ARM926, ARMv5) running Linux 2.6.17. Hopper now has the start of its
  machine: memory, processor, chip ID, serial port, timers and interrupt controller, and an ARMv5 mode in the
  processor core (ARMv5 page tables, rotated misaligned loads, the ARM926's cache "test and clean"). The
  V.Reader's own kernel, from the owner's update card, boots through to its BusyBox start-up script and loads its
  storage drivers, which wait for the flash controller, the next part to emulate. Notes: Docs\V.Reader hardware
  notes.md.

## 0.14.0 (30 November 2026)
**Installing and updating**
- Hopper can be installed: `HopperSetup.exe` installs it for your Windows user (no administrator rights), with
  Start menu and Desktop shortcuts and an entry in Windows' installed-apps list that uninstalls it. An installed
  Hopper keeps firmware, games, saves and settings in Documents\Hopper. A Hopper folder that already holds them
  (a copy unzipped by hand) keeps using itself, exactly as before.
- Updates: Hopper checks the m8es/Hopper releases on GitHub once a day (or on Check now, on the Set up page) and
  offers a newer version. The new program is downloaded, checked against its published SHA-256 checksum (a
  file that does not match is never used), swapped in, and Hopper restarts. Only the program changes. The
  repository must be public for this to work.
- New Set up page (it replaces Firmware, and opens by itself while nothing is set up):
  - LeapPad2: "Find Connect's downloads" looks for LeapFrog Connect's package cache on the PC and builds the
    whole firmware folder from LeapFrog's own packages: the kernel, the system software (read straight out of
    LeapFrog's UBI/UBIFS system image; every one of its 1,609 files matches LeapFrog's own checksums) and the
    built-in apps. A folder, a Firmware-Base package, or a firmware folder or zip from an earlier Hopper can be
    chosen instead. Packages are checked against the SHA-1 in their names and damaged ones are skipped.
    "Get LeapFrog Connect" opens LeapFrog's LeapPad2 page.
  - ClickStart: choose the BIOS file; it is checked before it is used.
  - Games: choose a folder; cartridge files are sorted by console and copied in, with their box art.

**LeapPad2**
- Games start from their card: Hopper signs in with the profile you chose last time on the sign-in screen,
  closes the "Connect now" reminder and taps the cartridge icon. Ben 10 started by itself 32 seconds after
  power-on. Both are switches in Settings.
- The picture turns by itself: one rotation for the tablet's menus and one for games, each remembered; Rotate
  (F9) changes whichever is showing.

**ClickStart**
- Picture effects: blending (on a page, a tile or a sprite, at the chip's four strengths), fading by register
  and vertical compression (the chip's only scaling; it has no rotation). Scout's Puppy Pals now draws see-through
  shadows under the pets instead of black ones.
- The "empty panel after a key during a fade" fault could not be made to happen again in 18 tries on three
  screens; the processor fixes in 0.12.1 most likely cured it.
- ABC Tree's green band is the program's own: it writes those greens into the palette line by line for its top
  48 lines (a header with the quit button). Not an emulation fault.

**Stability**
- The tablet's storage is flushed to the disk before it replaces the old copy, and the previous copy is kept
  as internal-storage.nand.bak. If the newest is ever found damaged, Hopper uses the previous one and says so.
- Settings are written through a temporary file.
- Only one Hopper runs per data folder; starting it again brings the open one forward instead of letting two
  write the same storage.

## 0.13.0 (30 November 2026)
- All 80 LeapPad2 cartridges now show their game. Before, 29 Leapster Explorer games (Ben 10, Cars 2, Toy
  Story 3, Tangled, Star Wars Clone Wars and others) showed only an empty white panel. These games draw in a
  320 x 240 window inside the on-screen controls, and Hopper's 3D renderer always made a 480 x 272 picture,
  which could not be copied into that window. The 3D surface now takes the size of the window it is made
  for, as on the real tablet.
- Text and other overlays in those games: games read the blending and texture settings back before drawing
  text and put them back afterwards. Hopper answered those questions with zeros, so "putting them back"
  broke blending. The settings are now reported correctly.
- Finding Dory starts. It asks the 3D driver whether its drawing context is valid (eglQueryContext), which
  Hopper did not answer, so it tore the context down and made a new one forever, with a black screen.
- Mini Game Greatest Hits and Paw Patrol Collection reach their game pickers, with music. The display unit
  now clears its "settings applied" flags at the start of each frame, as the chip does; the pickers wait for
  that before showing the next page.
- Render-to-texture (framebuffer objects) and copying the screen into a texture are implemented (used by PJ
  Masks, Rusty Rivets, Trolls, Cars 2 and Olivia).
- Pet Pals 2's animals are drawn: the matrix palette used for animated characters is implemented, and
  settings made for the second texture unit no longer land on the first.
- Thin diagonal lines across the picture in SpongeBob Fists of Foam are gone: a pixel lying exactly on the
  edge shared by two triangles could be drawn by neither. Both of the renderer's drawing paths now use one
  exact test, so every such pixel is drawn exactly once.
- Videos shown smaller than the screen are stretched to fill it again (the opening video of Get Ready for
  Kindergarten showed at 368 pixels wide with a green strip beside it): the video layer's scale registers
  also carry filter switches, which were mistaken for part of the scale.
- Save states now load in any later version whose machine layout is unchanged, instead of only in the exact
  version that made them; LeapPad2 and ClickStart states from 0.12.1 load in 0.13.0. A state that really
  does not fit is still refused with a message, and the running game carries on.

## 0.12.1 (30 November 2026)
- All 13 ClickStart cartridges now start, play sound and get into their activities. Eight did not before:
  - Processor: an instruction that jumps by writing PC no longer changes the flags; the memory-destination
    form takes its operands in the right order; post-increment happens before the result is stored; MULS
    (multiply-accumulate) is implemented; later-version opcodes are no-ops; no interrupt is taken straight
    after RETI; each interrupt level keeps its own shift buffer.
  - The memory copy unit could start itself again when a copy ran into its own registers, which crashed
    Go Diego Go and hung Bob the Builder and Scout's Puppy Pals.
  - The mouse pointer is now found by the picture of the sprite that follows the mouse, not by its slot, so
    pointers made of several sprites (Bob the Builder, Kai-Lan) follow the mouse.
- All 82 LeapPad2 cartridge files were launched from the home screen (results in Docs\Status and roadmap.md).

## 0.12.0 (30 November 2026)
- ClickStart sound works. The owner supplied the source of the Ribbit emulator, whose notes identify the second
  sound chip's two formats as Sunplus's SACM-A1600 (a transform coder: jingles, effects, some speech) and
  SACM-S720 (a CELP speech coder built on US Federal Standard 1016: most spoken lines), with their frame
  layouts and tables. Hopper has its own decoders for both, written from that description. Against the owner's
  recording of a real console the start-up jingle now has the same notes frame by frame.
- The console's music plays. The sound unit's beat interrupt has to fire on every beat while its count is
  zero; it never did, so the music player never ran. The sound unit was rewritten to run at the chip's own
  step rate with its documented envelope behaviour. The Log-In music lines up with the recording in time and
  pitch.
- The picture unit's interrupt goes to the fast interrupt when the program routes it there, as on the chip.
- Keyboard completed from the same notes: arrow pad, Enter, Aa, "?" and ".", Hint, and four picture keys. In
  0.10.0 and 0.11.0 the key Hopper sent for Pause was really Hint; fixed.
- A sound's length is in bytes, not words; the chip model now asks for data and reports "playing", "wants
  more" and "finished" the way the chip does.
- The "approximate voice" switch from 0.11.0 is gone; Mute sound covers everything.

## 0.11.0 (30 November 2026)
- First ClickStart sound, as an approximation. A recording of a real console (supplied by the owner) was
  lined up against the clips in the BIOS: frames last 10.4 ms, the sixteen bands are about 385 Hz wide (so the
  chip works near 12.3 kHz, eight samples per band per frame) and the scale factors are band loudness in 6 dB
  steps. Hopper plays each band as noise at that loudness. Against the recording its start-up sounds match in
  timing and in loudness per band (correlation 0.90), but they have no pitch: a jingle is shaped hiss.
- A second sound format was found: clips started with chip command 0x7003 are 144-bit frames with fixed bit
  positions, the shape of a 7.2 kbit/s speech coder. Nearly all spoken lines use it. It is not decoded and
  stays silent; it is now consumed at the right pace.
- The speech chip model now buffers and plays in real time and reports the end of a clip when the sound has
  actually played out. Its volume command is honoured.
- Settings: "ClickStart voice (approximate)" switch.

## 0.10.0 (30 November 2026)
- ClickStart cartridges now really run. In 0.9.0 a cartridge was only visible to the console when the BIOS
  peeked at it, so every "cartridge game" was in fact the console's built-in software. A cartridge in the slot
  now takes over the lower half of memory from reset, and the console starts from the cartridge's own vectors.
  Learning Carnival was followed from its title screen through its menu into an activity.
- The mouse pointer works in every program: each cartridge keeps its pointer in different memory, so Hopper
  finds it by nudging the mouse and watching which pair of words follows, and searches again when a new
  program takes over.
- Player profiles are kept: the console's 24C08 memory chip (bit-banged I2C on port C pins 0 and 1) is
  emulated and stored in Storage\ClickStart\profiles.bin. Start-up is also about eight seconds quicker,
  because the BIOS no longer waits for a chip that never answered.
- Save states for the ClickStart: quick save / load, the six slots, pictures on the Save states page. Verified
  by running on from a restored state and from the original and comparing memory, picture and instruction
  count. Each console has its own slots.
- Three more keyboard keys (F2, F3, F4), found on the keyboard: each makes the console speak a prompt.
- Processor fix: rotate-right returned the wrong bits (visible as wrong sound-clip lengths and a freeze after
  some keys). Random number registers no longer start at zero, which froze the built-in ABC Tree activity.
- Speech chip: still silent, but the format is now partly understood (20 ms frames of sixteen scale factors
  plus 128 data bits, a 9.6 kbit/s sub-band format) and clips end when the chip would end them.
- The Level 1 / Level 2 buttons were working all along: the name bar shows the level by its colour.

## 0.9.0 (30 November 2026)
- ClickStart support: a second machine alongside the LeapPad2. The ClickStart is a SunPlus SPG240 system, so
  this is a new processor core (core/unsp, the 16-bit u'nSP) and a new machine (systems/spg2xx): memory map,
  tile-and-sprite picture unit drawn line by line, interrupts and timebase, memory copy unit, serial port,
  16-channel sound unit, BIOS/cartridge switching.
- The console's own BIOS boots to the logo, Player Profile and Log-In screens and starts cartridges. Two of
  the thirteen cartridge files were tried (Learning Carnival, Scout's Puppy Pals): both reach their own
  screens; Scout's Puppy Pals was followed to its main menu.
- Mouse and keyboard: the wireless keyboard/mouse packet format was worked out from the BIOS. The PC mouse
  steers the console's pointer (Hopper reads where the pointer is and sends the movement that brings it under
  the PC's); letters, digits, space, backspace and Pause are mapped.
- No ClickStart sound: speech and music go to a separate decoder chip with an undocumented format. Its
  command/data/status conversation is modelled so programs keep time; the audio is silent.
- ClickStart ROMs load straight from .zip files. Firmware\ClickStart holds the BIOS, Cartridges\ClickStart
  the games.
- Not yet for the ClickStart: save states, a profile that survives closing the window, the keyboard's
  remaining keys.
- Developer tools: cmd/clickhead (headless ClickStart with input scripts, register and speech-chip logs),
  cmd/clicktest (drives it through the session layer), tools/re/unspdis.py (u'nSP disassembler).

## 0.8.0 (29 November 2026)
- The emulator is now called Hopper, with its own frog mascot (window icon, Hopper.ico for shortcuts). The
  program file is Hopper.exe.
- New interface: a Games page organised by console, each cartridge shown as a card with the title and picture
  read from the cartridge file (or box art placed next to it). Dusk-pond colour scheme throughout.
- A game opens in its own window; closing it switches the tablet off. The main window stays on the library.
- Consoles come from one list (emu/systems.go): the interface, folders and launch path are built from it, so
  another console is an entry plus its machine. LeapsterGS and LeapPad Ultra are listed as planned.
- Tilt: keys (W A S D) and controller (hold left trigger, left stick) lean the tablet up to 35 degrees with
  easing; options to reverse either direction.
- HD vectors: the 3D renderer can draw at 2x to 4x the tablet's resolution, large triangles on several cores;
  the full-size frame goes straight to the screen and an averaged copy to the tablet's own frame buffer.
- F1 (or Back on a controller) brings up the Controls page from anywhere. Controls page is two columns.
- Cartridge titles and icons are read with a small built-in FAT reader.
- "Power on at launch" is gone (nothing starts until you pick a game).

## 0.7.0 (29 November 2026)
- Save states: the whole machine (processor, memory, every device, flash contents, 3D renderer) captured and
  restored. Quick save / quick load keys and a Save states page with six slots, pictures and times. Saving holds
  the tablet for about a quarter of a second and writes the file in the background. A run continued from a
  state matches the uninterrupted run exactly (instruction count, registers, memory, picture).
- Controls page: every keyboard key and controller button, each one rebindable; bindings are kept in
  settings.json.
- Controller support (XInput): buttons mapped to tablet and emulator actions, left stick as direction pad, right
  stick moves an on-screen pointer that the A button touches with.
- New actions: pause key, fast-forward while held.

## 0.6.0 (29 November 2026)
- Speed. ARM-state instructions now run through a tight loop with a 4096-entry dispatch table and generated
  handlers for the common forms: about 1.7 times faster on the boot benchmark (61 to 104 million instructions
  per second on the build machine).
- Even pacing. The emulated processor's speed is now set automatically, as close to the real tablet's as the PC
  can execute while tablet time keeps up with real time (replaces the "Processor boost" switch). In a
  three-minute real-time test on the build machine the tested game held 100% speed, 29 to 30 frames per second
  (its own limit) and had no gaps in the sound.
- 3D drawing: an integer fast path for the textured, blended 2D drawing games do most; checked against the
  general rasteriser by a test.
- Picture: composed outside the emulation lock and repainted on the tablet's own 60 Hz frame clock.
- Storage is saved in the background during play (the periodic save used to stop the tablet for a second or so
  every two minutes).
- Buttons: direction pad, Home, volume up and down on the keyboard, through real pin-change interrupts. Home
  leaves a game for the home screen.
- Shake: F8 or the Shake button makes the motion sensor report a hard shake for 0.8 s.
- Headphone switch now reads "nothing plugged in".

## 0.5.0 (29 November 2026)
- Sound. Audio DMA transfers now take as long as their samples last (they used to finish instantly, which lost
  the interrupt and stalled playback after the first buffer). Samples go to a queue and out through Windows
  (waveOut, 32 kHz 16-bit stereo). New "Mute sound" option.
- Cartridge slot. A cartridge file is presented as a write-protected NAND chip on bank 1, with the spare-area
  ECC the kernel expects generated on load, and the detect line driven. Insert and Remove buttons on the
  Cartridges page; works while the tablet is running; the inserted cartridge is remembered.
- 3D graphics switched on: the stand-in OpenGL libraries are installed into storage (automatic update at next
  start) and finished frames are copied to the display layer the firmware assigns to OpenGL. ETC1 textures added.
- First cartridge game starts from the home screen and runs into its first scene with music.
- Status page brought up to date.
- Developer tool: -cart and -wav options in the headless runner.

## 0.4.0 (29 November 2026)
- The first-run flow now runs to the home screen: language, date and time, Create Profile with the on-screen
  keyboard, the "connect" movie, home. The profile is saved and later starts go through Sign In.
- Display: RGB layer 0 is drawn in front of layer 1, as on the chip. The on-screen keyboard and other native
  widgets draw on layer 0 and were hidden behind the Flash interface before.
- Display: video (YUV 4:2:0) layer with scaling and the chip's layer priority; movies play.
- Memory: RAM is also visible at +0x20000000, the second view the firmware uses for video buffers.
- Touch: fixed panel calibration written to /flags/pointercal and a matching panel model. Taps land on the
  exact pixel over the whole screen; the calibration screen is no longer needed. Before, taps could land one
  keyboard row off and the top of the upright screen could not be reached.
- Storage made by 0.3.0 is updated automatically on the next start (under a minute).
- New, not yet in use: software OpenGL ES 1.1 renderer (core/gles) and guest stand-in libraries (guest/) for
  titles that draw through the tablet's 3D chip.
- Developer tool: OpenGL call trace, display register trace, per-layer hiding in the headless runner.

## 0.3.0 (29 November 2026)
- Factory content: /LF/Bulk rebuilt from the owner's LeapFrog Connect cache and checked against the firmware's
  checksum list: 9,679 of 9,721 files identical, 43 present as a different version, 3 absent. Installed into the
  storage partition on first start, in pieces, through a small installer boot.
- Touch screen: electrical model of the 4-wire resistive panel (GPIO C15-C18, ADC channels 4-7, 12-bit ADC).
  The firmware's calibration screen completes and writes /flags/pointercal.
- The main interface (LPAD/main.swf, Flash) now runs and reaches language selection.
- USB controller no longer reports a phantom cable (status registers are write-1-to-clear).
- Mouse clicks and drags on the picture become touches, with rotation and scaling undone. Default rotation 270.

## 0.2.0 (29 November 2026)
- Internal storage: NAND flash chip model with the kernel's own partitions (Reserved, Kernel, RFS, Bulk).
  First start formats it and installs the system with the firmware's UBI tools; later starts boot from flash
  with the stock kernel command line and the tablet's real 70 MB of usable memory. Storage is saved to disk.
- SPI NOR chip (PM25LD040) holding factory data; locale set to en-us with LeapFrog's `mfgdata` tool.
- The home screen program (AppManager) now runs and draws its "connect to a computer" screen.
- 60 Hz display frame interrupt, guest-requested restart and power-off, SPI through DMA, I2C read fix.
- Picture: rotation (0/90/180/270), fill the window, full screen (F11), upscaling choice
  (Sharp, Smooth, Enhanced up to 4K), multi-core scaling, repaint only when something changed.
- Cartridges page and Cartridges\LeapPad2 folder for collecting cartridge files.

## 0.1.0 (29 November 2026)
First build: CPU core, basic board, boot to the LeapFrog logo, Windows program.
