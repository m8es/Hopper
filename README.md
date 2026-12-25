# Hopper

A multi-console LeapFrog, VTech, Fisher-Price and Sega Toys emulator for Windows. It runs the **LeapPad2**,
the **ClickStart**, the **MobiGo** and **MobiGo 2**, the **V.Reader**, the **Didj**, the **Leapster Explorer**,
the Fisher-Price **iXL**, the **InnoTab 2**, the original **LeapPad** and **LittleTouch LeapPad**, the Sega
**Advanced Pico Beena**, the **V.Smile**, **V.Smile Motion** and **V.Smile Baby**, JAKKS Pacific's **Plug & Play
TV games** and **Telestory**, LeapFrog's **iOS** story apps and **Flash** games, with more systems planned.

Hopper comes with **none of LeapFrog's software**: no firmware, BIOS or games. You supply your own, once, on
Hopper's Set up page:

- **LeapPad2:** LeapFrog Connect (LeapFrog's own program) downloads the tablet's system software when a LeapPad2
  is plugged in. Hopper builds its firmware from those downloads, or from a firmware folder you already have.
- **ClickStart:** a dump of your console's BIOS.
- **MobiGo / MobiGo 2:** dumps of your console's ROM (and, for the MobiGo 2, its SPI and NAND flash).
- **V.Reader:** an image of your V.Reader update card.
- **Didj:** a dump of your Didj's 256 MB flash chip.
- **iXL:** the iXL's "DeviceFiles" system package. Titles install from your own iXL PC discs (.iso or .bin).
- **LeapPad (original, early):** your book cartridge dumps (.bin), which carry their own system software, in
  Cartridges\LeapPad, and for the books' voices a dump of your LeapPad base unit's ROM in Firmware\LeapPad
  (its speech codebook). The printed pages aren't in the cartridge: put your own scans of each open
  spread (png or jpg, margins included, named with the first page number, like "Pages 10-11.png") in a
  folder named after the cartridge next to it.
- **V.Smile / V.Smile Motion / V.Smile Baby:** a dump of the console's system ROM (2 MB; 8 MB for the Baby).
- **Flash:** nothing: games are .swf files, in Cartridges\Flash.
- **Plug & Play and Telestory:** nothing: each game's or book's ROM holds all its software.
- **Games:** your own cartridge dumps.

## Install

Download `HopperSetup.exe` from the latest release and run it. Hopper installs for your Windows user only (no
administrator rights) and keeps your firmware, games and saves in `Documents\Hopper`. Updates are offered inside
Hopper and replace only the program.

## Build

Go 1.24 or later. The one module used is wazero, which runs the Flash player; the rest is the standard library. `tools/release.sh` builds `Hopper.exe`, its checksum and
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

The iOS support draws Apple's system fonts with the Liberation fonts (Sans and Serif; SIL Open Font License
1.1, copyright Google and Red Hat), embedded from systems/ios/fonts with their licence in
systems/ios/fonts/LICENSE-Liberation.txt.

Flash games are run by Ruffle (https://ruffle.rs, MIT or Apache-2.0), built to WebAssembly with a renderer of
Hopper's own on tiny-skia (BSD-3-Clause), and run by wazero (https://wazero.io, Apache-2.0). Their licences are
in systems/flash/LICENSES.txt.

The original LeapPad's sound follows MAME's Leapster sound device (src/mame/leapfrog/leapster_a.cpp, BSD-3-Clause,
copyright Alice Shelton and Peter Wilhelmsen): Hopper's LFC speech decoder is a Go translation of its decoder,
and the voice engine's layout follows it. The finding that the LeapPad's sound unit is the Leapster's voice
engine, its codebook's place in the base ROM, and the LeapPad's voice registers come from Ribbit's notes; again
no Ribbit code is used. The BSD-3-Clause licence of MAME's file:

> Redistribution and use in source and binary forms, with or without modification, are permitted provided that
> the following conditions are met: (1) Redistributions of source code must retain the above copyright notice,
> this list of conditions and the following disclaimer. (2) Redistributions in binary form must reproduce the
> above copyright notice, this list of conditions and the following disclaimer in the documentation and/or
> other materials provided with the distribution. (3) Neither the name of the copyright holder nor the names of
> its contributors may be used to endorse or promote products derived from this software without specific
> prior written permission. THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND ANY
> EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND
> FITNESS FOR A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE
> LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
> LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS
> INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
> (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE
> POSSIBILITY OF SUCH DAMAGE.

The Nintendo 64's answer to the CIC-NUS-6105 challenge (systems/n64/machine.go, cic6105) follows X-Scale's
algorithm (n64_cic_nus_6105.c, as found in mupen64plus-core; BSD-2-Clause, copyright 2011 X-Scale), worked out
from the challenge/response pairs of Jet Force Gemini and Banjo-Tooie. Its licence:

> Redistribution and use in source and binary forms, with or without modification, are permitted provided that
> the following conditions are met: (1) Redistributions of source code must retain the above copyright notice,
> this list of conditions and the following disclaimer. (2) Redistributions in binary form must reproduce the
> above copyright notice, this list of conditions and the following disclaimer in the documentation and/or
> other materials provided with the distribution. THIS SOFTWARE IS PROVIDED BY X-Scale "AS IS" AND ANY EXPRESS
> OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS
> FOR A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL X-Scale OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT,
> INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO,
> PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION)
> HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING
> NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE
> POSSIBILITY OF SUCH DAMAGE.

The Sega 315-5881 security chip's decryption used by Model 3 games (systems/arcade/crypt5881.go and
crypt5881_tables.go) is translated from MAME's 315-5881_crypt.cpp by Andreas Naive, Olivier Galibert and David
Haywood (BSD-3-Clause). Its licence:

> Copyright (c) Andreas Naive, Olivier Galibert, David Haywood. Redistribution and use in source and binary
> forms, with or without modification, are permitted provided that the following conditions are met:
> (1) Redistributions of source code must retain the above copyright notice, this list of conditions and the
> following disclaimer. (2) Redistributions in binary form must reproduce the above copyright notice, this list
> of conditions and the following disclaimer in the documentation and/or other materials provided with the
> distribution. (3) Neither the name of the copyright holder nor the names of its contributors may be used to
> endorse or promote products derived from this software without specific prior written permission. THIS
> SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES,
> INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE
> ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT,
> INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF
> SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON
> ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE)
> ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

The MPEG-1 audio Layer I/II decoder for Model 3 music (systems/arcade/mp2.go) follows the method and tables of
minimp3 by lieff (https://github.com/lieff/minimp3), which its authors dedicated to the public domain (CC0).
