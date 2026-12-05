# Hopper

A multi-console LeapFrog and VTech emulator for Windows. It runs the **LeapPad2**, the **ClickStart**, the
**MobiGo** and **MobiGo 2**, the **V.Reader**, the **Didj** and the Fisher-Price **iXL**, with more systems
planned.

Hopper comes with **none of LeapFrog's software**: no firmware, BIOS or games. You supply your own, once, on
Hopper's Set up page:

- **LeapPad2:** LeapFrog Connect (LeapFrog's own program) downloads the tablet's system software when a LeapPad2
  is plugged in. Hopper builds its firmware from those downloads, or from a firmware folder you already have.
- **ClickStart:** a dump of your console's BIOS.
- **MobiGo / MobiGo 2:** dumps of your console's ROM (and, for the MobiGo 2, its SPI and NAND flash).
- **V.Reader:** an image of your V.Reader update card.
- **Didj:** a dump of your Didj's 256 MB flash chip.
- **iXL:** the iXL's "DeviceFiles" system package. Titles install from your own iXL PC discs (.iso or .bin).
- **LeapPad (original, early):** nothing but your book cartridge dumps (.bin), which carry their own system
  software, in Cartridges\LeapPad. The printed pages aren't in the cartridge: put your own scans of each open
  spread (png or jpg, margins included, named with the first page number, like "Pages 10-11.png") in a
  folder named after the cartridge next to it.
- **Games:** your own cartridge dumps.

## Install

Download `HopperSetup.exe` from the latest release and run it. Hopper installs for your Windows user only (no
administrator rights) and keeps your firmware, games and saves in `Documents\Hopper`. Updates are offered inside
Hopper and replace only the program.

## Build

Go 1.24 or later, standard library only. `tools/release.sh` builds `Hopper.exe`, its checksum and
`HopperSetup.exe` into `dist/`. See `BUILDING.md`.

## Making a release

1. Set `Version` in `ui/app.go` and add a `## <version> (<date>)` section at the top of `Docs/Changelog.md`.
2. Merge that change into `main`.

GitHub then tests, builds, tags and publishes the release (`.github/workflows/release.yml`); installed
copies of Hopper offer it within a day. A version that already has a release is skipped, so ordinary merges
publish nothing.

## Licence

Hopper is free software under the GNU General Public License, version 2 or (at your option) any later
version; see LICENSE. It includes no firmware, BIOS or game software from LeapFrog or VTech: you supply your
own, and those files are not covered by this licence.

## Credits

The MobiGo and MobiGo 2 support is a Go port of the MobiGo2Emulator project's machine code (C++, GPL-2.0 or
later), whose processor core in turn draws on MAME's unSP core by Segher Boessenkool, Ryan Holtz and David
Haywood. Its hardware notes (DISCOVERY.md) are the source for how the MobiGo works.

The ClickStart's sound formats, keyboard layout and several hardware details were learned from the notes and
source of the Ribbit emulator (github.com/MotifMixes/ribbit). No Ribbit code is used.
