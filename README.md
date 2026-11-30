# Hopper

A multi-console LeapFrog emulator for Windows. It runs the **LeapPad2** and the **ClickStart**, with more
LeapFrog and VTech systems planned.

Hopper comes with **none of LeapFrog's software**: no firmware, BIOS or games. You supply your own, once, on
Hopper's Set up page:

- **LeapPad2:** LeapFrog Connect (LeapFrog's own program) downloads the tablet's system software when a LeapPad2
  is plugged in. Hopper builds its firmware from those downloads, or from a firmware folder you already have.
- **ClickStart:** a dump of your console's BIOS.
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

## Credits

The ClickStart's sound formats, keyboard layout and several hardware details were learned from the notes and
source of the Ribbit emulator (github.com/MotifMixes/ribbit). No Ribbit code is used; Hopper's code is its own.
