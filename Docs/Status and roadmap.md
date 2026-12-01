# Hopper (LeapPad2 and ClickStart emulator): status and roadmap

Version 0.16.0, 30 November 2026. Hopper runs five systems: the LeapPad2, the ClickStart, the MobiGo 2, the
MobiGo and the V.Reader. Hopper is free software under the GPL (version 2 or later). Versions up to
0.5.0 are confirmed working on the owner's PC, including sound. The two-window interface (0.8.0) and everything
about the ClickStart (0.9.0 to 0.12.0) have been run and tested on the build machine only, through the same
interface code, not yet on Windows.

## Where it stands: LeapPad2

The emulator boots the unmodified LeapPad2 firmware 4.6.0.784 from emulated flash storage, the same way the
tablet does (kernel command line `root=ubi0_0`, 70 MB usable RAM), reaches the home screen, plays sound, and
runs a game from a cartridge file at the game's full frame rate:

1. Kernel mounts the UBIFS system partition about 1.5 emulated seconds after power-on.
2. LeapFrog's startup script runs to the end: logo and chime, daemons, storage partition mounted.
3. AppManager runs the first-run flow (language, date and time, Create Profile, "connect" movie) to the home
   screen. The profile is saved; later starts go Sign In -> home.
4. With a cartridge file inserted, the firmware detects it, mounts it on /LF/Cart and shows the game's icon on
   the home screen. Tapping it restarts AppManager into the game. Tested with one title (the owner's 64 MB
   cartridge file): title screen, into the first story scene, music throughout; the Home button returns to the
   home screen.

| Part | State |
|---|---|
| CPU: ARMv7-A, ARM + Thumb-2, VFPv3, MMU | Working; differential tests pass. ARM state has a table-driven fast path |
| Interrupts, timers, UART, DMA, I2C, SPI, ADC, GPIO (with pin-change interrupts) | Working at the level the firmware uses so far |
| Display: two RGB layers, video (YUV) layer, 60 Hz frame interrupt | Working, with the chip's layer stacking |
| NAND flash + UBI/UBIFS, SPI NOR factory data | Working, saved between sessions and in the background during play |
| Touch screen | Working and exact: fixed calibration installed |
| Sound | Working (confirmed by the owner): 32 kHz 16-bit stereo through Windows waveOut |
| Cartridge slot | Working for FAT game cartridges; insert and remove while running; write-protected |
| 3D (OpenGL ES 1.1) | Software renderer behind stand-in guest libraries. Covers what all 80 tested cartridges use, including render-to-texture, the matrix palette (animated characters), per-vertex lighting and state read-back. The surface takes the size of its window (480 x 272, or 320 x 240 for Leapster Explorer games). Only texture unit 0 is drawn; fog, stencil and point/line drawing are not implemented |
| Buttons | Working: direction pad, Home, volume up/down. Power button not connected (use Power off) |
| Controls | Every action rebindable on the Controls page, keyboard and controller. Controller support is XInput only and has not been tried with a real controller yet (none on the build machine) |
| Save states | Working: six slots. Verified by continuing from a state and matching an uninterrupted run exactly (instruction count, memory, picture), both during boot and in the middle of the cartridge game, and by a live save / run on / load test in a real-time session |
| Motion sensor (BMA222) | Shake and tilt (keys, or analog from a controller stick). Verified at the sensor driver; no game that uses them has been tried, and which way each sensor axis points is an assumption (Settings can reverse either) |
| HD vectors | 3D renderer draws at 1x to 4x; at 2x the tested game still held 30 frames per second and 100% speed in the real-time test. Bitmap art gains smoothness, not detail |
| Interface | Games library by console with cartridge titles and pictures, separate game window, Controls and Save states pages. Consoles are defined in one list (emu/systems.go); LeapPad2 and ClickStart can be started |
| Speed control | Emulated processor speed follows what the PC can execute, up to an estimated real-tablet rate of 400 million instructions per second, without letting tablet time fall behind |
| Video playback (firmware's own decoder) | Works |
| LFP100 power/audio chip | Detected; volume registers ignored |
| SD host | Empty slot; its interrupt is not wired (harmless kernel warning) |
| USB link to LeapFrog Connect, camera, microphone | Not started |
| NEON | Not implemented (reported absent) |

Measured on the build machine (2 slow virtual cores), running the session in real time for three minutes with the
tested game: speed 100%, 29 to 30 frames per second in the game, no sound gaps, with the emulated processor at
its floor of 60 million instructions per second (15% of the estimated real rate). Interpreter throughput on the
boot benchmark: 104 million instructions per second (was 61 in 0.5.0).

Known faults:
- A white band along one edge of the tablet's menu screens (about 45 pixels, with the profile name and stars).
  It is drawn by the tablet's own interface, not by the display unit (that layer is fully opaque there), so it
  may be the real design; a photo of a real home screen would settle it.
- The Camera app opens, but taking pictures needs camera emulation (not started). The Music player has no music
  until files are put on the tablet.
- Games and menus are drawn the opposite way round; Hopper now switches between a menu rotation and a game
  rotation by itself.
- Whether the firmware itself turns the direction pad for upright screens is unknown, so the arrow-key mapping
  in rotated views is a best guess.
- The picture is now shown in step with the monitor's refresh (0.15.0); not yet seen on the owner's PC.

## Cartridge test, 30 November 2026 (repeated with 0.13.0)

Every cartridge file in the Desktop folder was started headlessly: each LeapPad2 game launched from the home
screen and run for about 50 seconds of the game, each ClickStart game driven by mouse into its activities.

**ClickStart: all 13 work.** Each boots, plays sound (music and the speech chip), runs with no unknown
instruction and gets into at least one activity by mouse: Animal Art Studio, Bob the Builder, Disney Princess,
Finding Nemo, World of Cars, Toy Story, Learning Carnival, Dora, Backyardigans, Go Diego Go, Kai-Lan, Scout's
Puppy Pals, Thomas and Friends. Eight needed the 0.12.1 fixes (see the changelog).

**LeapPad2: all 80 work** (the two French-Canadian cartridges, which ask for a language pack as a US tablet
would, were removed by the owner). None crashed. Every game reaches its title screen, menu or first scene with
a correct picture and sound. 75 were still playing sound at the end of the run; the other five (Globe, My
Little Pony, SpongeBob Fists of Foam, Tinker Bell, Wolverine) had played their opening sound and were waiting
quietly on a "press A" or choice screen. The test shows each game starts and reaches its first screens; it
does not prove a whole game plays through.

In 0.12.1, 29 Leapster Explorer games showed an empty white panel, Finding Dory a black screen, and two game
collections stopped on their title card. The causes and fixes are in the changelog for 0.13.0.

## Where it stands: ClickStart

The ClickStart is a different machine from the LeapPad2: a SunPlus SPG240 with a 16-bit u'nSP processor, a
tile-and-sprite picture unit and a television output. Hopper has a separate processor core and machine for it
(core/unsp, systems/spg2xx); details are in "ClickStart hardware notes". The sound formats, the keyboard's
full layout and several hardware behaviours were learned from the Ribbit emulator's source and notes
(github.com/MotifMixes/ribbit, version 1.10.1, supplied by the owner). Ribbit's code is not licensed for reuse
("all rights reserved" until its author chooses a licence), so none of it was copied: Hopper's code is its own.

All 13 cartridges start and play (see the cartridge test above). With no cartridge the owner's BIOS (version string 2.2.1) boots to the animated logo, Player Profile, Log-In,
character choice and its built-in activity menu; the ABC Tree activity was entered and left running. With a
cartridge in the slot the console starts from the cartridge: Learning Carnival was followed from its title
screen through its menu and level choice into the Splat That! activity. (0.9.0 claimed two cartridges ran; that was the built-in software both times, because the
cartridge was mapped wrongly.)

| Part | State |
|---|---|
| Processor (u'nSP 1.0/1.1) | Working for all 13 cartridges; no unknown instruction met. Several faults found and fixed in 0.10.0 and 0.12.1 by comparing with the Ribbit emulator's notes, so others may remain |
| Memory map, cartridge mapping, memory copy unit | Working |
| Picture: two tile pages, bitmap mode, 256 sprites, palette, per-line effects | Working, drawn line by line, with blending, fades by register and vertical compression. The chip has no rotation. Of the 13 cartridges only Scout's Puppy Pals uses blending (shadows); none use the fade register or compression |
| Interrupts, timebase, serial port, random numbers | Working at the level used |
| Mouse | Working in the built-in software and all 13 cartridges. Hopper finds the pointer by nudging the mouse and seeing which sprite picture follows, then steers it under the PC's mouse |
| Keyboard | Complete: letters, digits, ".", "?", space, Enter, Aa, backspace, arrow pad, Hint, Pause and the four picture keys (which picture is on which is not known) |
| Player profiles | Working: 24C08 memory emulated, kept in Storage\ClickStart\profiles.bin |
| Save states | Working: six slots per console, about 30 KB each; a restored state continues exactly like the original |
| Sound unit (16 channels): music | Working. The Log-In music matches a recording of the real console in time and pitch (spectrogram correlation 0.82) |
| Second sound chip: jingles, effects, speech | Working. SACM-A1600 and SACM-S720 decoders written from the Ribbit emulator's description of the formats. The start-up jingle's notes match the recording frame by frame. S720 speech decodes to a voice (2.9 s line, pitch about 150 Hz at 8 kHz) but has not been compared with a real console; it is played at 12288 Hz, Ribbit's estimate |

Known faults:
- Speech speed and pitch are an estimate (no recording of real ClickStart speech to check against).
- (0.14.0) A key pressed during a fade no longer leaves an empty panel in 18 tries; ABC Tree's green band is the
  program's own palette.

## Installing, updating and setting up (0.14.0)

- HopperSetup.exe installs for the current user into %LOCALAPPDATA%\Programs\Hopper (shortcuts, an entry in
  Windows' app list, an uninstaller). Data lives in Documents\Hopper. A folder that already holds Hopper's data
  (settings.json, Firmware, Storage or portable.txt next to the program) is used as it is.
- The updater reads the latest release of github.com/m8es/Hopper: assets Hopper.exe and Hopper.exe.sha256
  (and HopperSetup.exe for new installs). It works only once the repository is public; GitHub hides a private
  repository's releases from programs that are not signed in. tools/release.sh builds all three.
- The Set up page builds the LeapPad2 firmware from LeapFrog Connect's package cache. From the owner's cache
  (70 readable packages) it makes the kernel and system software exactly, and 2,903 of the 9,679 factory files
  of the built-in content: the built-in apps, but only part of the language pack (its recorded speech came from
  elsewhere, probably the owner's firmware.rar, which Hopper cannot open). The .lf3 package format is not
  readable; LeapFrog Connect unpacks those into folders, which Hopper reads.
- Untested on Windows: the installer, the updater's download and swap, the folder dialog and the single-copy
  guard were built and unit-tested on the build machine only.

## Where it stands: MobiGo 2 and MobiGo (0.16.0)

systems/gpl16250 is a Go port of the MobiGo2Emulator project's machine code (GPL-2.0 or later): unSP 2.0
processor, GPL16250 picture unit and frame-base renderer, sound unit and DACs, timers, RTC, DMA, key matrix,
touch panel, BMA222E motion sensor, NAND and SPI flash, and the MobiGo 1's external NOR. Checked by running it
in lockstep with that emulator (built here from its source with a stand-in for SDL): identical registers, cycle
count and memory after 300 million instructions on the MobiGo 2 (start-up to the home menu) and 200 million on
the MobiGo. Save states restore exactly (test with MOBIGO_FW set). The US MobiGo 2 firmware reaches its home
menu; a tap through Hopper's window opened the paint studio. Cartridges: 13 of the owner's 14 reach their title
and main menu with sound on the MobiGo 2; mobigo_251100.bin stops just after starting (the reference emulator
stops at the same instruction). The first MobiGo runs the same 13 (its cartridge slot is chip select 2,
found in 0.16.0). mobigo_251100.bin fails on both consoles (likely a bad dump). Speed in the menus: about 80 % of real time on the 2.1 GHz test server, so full speed expected on a
desktop PC; not yet seen on the owner's PC. cmd/mobigohead runs it headless (traces and frames).

## V.Reader (started in 0.15.0; in the library from 0.16.0)

See "V.Reader hardware notes". In systems/w55va91 (headless: cmd/vreaderhead -sd <update card image> -shots 10
-tap "x,y@seconds") the kernel boots from the update card used as an SD card, mounts it, decrypts and mounts the
menu package and runs VTech's menu. In Hopper: library tile and cartridges, Set up card, touch, buttons, sound,
cartridges (all four of the owner's books open and play with narration; books can be swapped while running),
save states, its own copy of the card in Storage\VReader. Not emulated: microphone, USB.

## How save states work
- core/snap walks the machine's Go structures by reflection (unexported fields included) and writes every
  value; functions and interfaces (wiring) are left alone. A layout signature ties a state to the machine's
  layout: a state loads in any version with the same layout and is refused, with a message, otherwise.
  Tests (statelayout_test.go in each system) fail if a change alters the layout.
- Memory is stored as its non-empty 4K pages, the flash chip as all its pages (this is most of the roughly
  180 MB), the 3D renderer's textures and buffers with the rest of the machine. Translation caches are rebuilt.
- LeapPad2 state files hold the flash as its difference from a base image kept beside them (emu/session.go,
  writeLeapPadState). ClickStart and MobiGo sessions also keep copies for rewinding (emu/rewind.go).
- Capture takes about a quarter of a second with the tablet held; compression and writing happen on another
  thread from a copy-on-write snapshot. Loading reads the file first, then swaps the state in.
- A state records the cartridge file name; loading re-inserts that file. Buttons and touch are released on load.

## Roadmap

1. V.Reader: confirm the key mapping against a real console; try it on the owner's PC.
2. Dumping (see "Dumping notes"): LeapPad2 cartridges and system software and V.Reader cartridges are built
   and need trying on the owner's consoles. MobiGo 2: the PC can read and write the console's files over USB
   (protocol known, seen working against the real firmware in emulation) but the cartridge is not offered; it
   needs a small program run on the console that copies the cartridge to a file. The ClickStart has no USB link.
3. Problem reports arrive as GitHub issues and need the person to press send (and a GitHub account). A way
   without an account would need a small web service of the owner's; not built.
4. MobiGo: re-dump mobigo_251100.bin to tell a bad dump from a missing feature; confirm full speed on the owner's PC; speed up the processor loop if needed.
5. Play further into the cartridges; fill OpenGL gaps as they show up.
6. Confirm tilt directions with a tilt game; camera for the Camera app.
7. More processor speed (Thumb fast path, cheaper dispatch) so heavy loading runs nearer the real tablet.
8. ClickStart: confirm the speech rate against a recording of real speech.
9. Other systems: LeapsterGS (same chip and firmware family as the LeapPad2), LeapPad Ultra, and the VTech
   InnoTab once its firmware is available.

## What would help

- Word on how a real controller behaves (buttons, sticks, the pointer), and on tilt in a game that uses it.
- The Speed and Processor figures (bottom-left corner) seen on the owner's PC while a game runs.
- For the ClickStart: which games work when tried, how the voices sound (too fast, too slow, right), and a
  recording of a real console speaking, to settle the speech rate.
- A dump of the real tablet's SPI NOR (factory data: serial number, calibration), if it can be read.
