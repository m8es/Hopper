# Building

Requires Go 1.24 or newer. No cgo. The one module used, wazero, is fetched by Go itself.

Windows program (from Windows, Linux or macOS):

    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H=windowsgui -s -w" -o Hopper.exe ./cmd/leappad2

Developer tools (any OS):

    go build -o headless  ./cmd/headless    # boot firmware without a window; serial console on stdout
    go build -o armtest   ./cmd/armtest     # run a bare-metal ARM test binary
    go build -o uipreview ./cmd/uipreview   # render every interface page to PNG
    go build -o playtest  ./cmd/playtest    # real-time run reporting speed, 3D frame rate and sound gaps
    go build -o statetest ./cmd/statetest   # save a state in a live session, run on, load it back, check
    go build -o clickhead ./cmd/clickhead   # ClickStart without a window: -bios -cart -frames -shot -in -io -voice
    go build -o flashhead ./cmd/flashhead   # Flash without a window: -secs -in -shot -wav -states -look -vars
    go build -o clicktest ./cmd/clicktest   # ClickStart through the session layer (pointer, keys), saving pictures

The Flash player (systems/flash/flash.wasm.gz) is in the repository, built. To build it after a change in
systems/flash/player, run `systems/flash/player/build.sh`; it needs Rust with the wasm32-wasip1 target. A new
build does not load the save states of the one before it.

Examples:

    headless -kernel kernel.uImage -rootfs rootfs.tar.gz \
        -append "console=ttyS0,115200n8 mem=70M@0x80200000 mem=240M@0x88000000" \
        -secs 30 -stamp -shot screen.png
    headless ... -append "... init=/bin/sh" -type "8:mount -a@@9:ls /dev"   # scripted shell
    headless ... -savestate 20:a.state      # then: headless -loadstate a.state -secs 6 ... must end identically
    headless ... -io          # log first access to every unimplemented register
    headless ... -nand storage.nand -cart game.bin -wav sound.wav -gltrace gl.txt   # cartridge, sound capture, OpenGL call log

CPU tests (need clang with the ARM target and ld.lld): `cd tests/cpu && ./run.sh t1.c`
compiles the test for ARM and Thumb-2 at four optimisation levels and compares
the output with a native build.

Fonts: `python3 tools_genfont.py` regenerates ui/fontdata.go and ui/fonts/*.png
(Poppins and DejaVu Sans Mono, both under open licences).

Layout:

    core/arm          ARMv7-A interpreter (ARM, Thumb-2, VFPv3, MMU, CP15)
    systems/lf2000    LeapPad2 board: Nexell NXP3200 SoC peripherals
    core/unsp         SunPlus u'nSP 16-bit interpreter (ClickStart)
    systems/spg2xx    ClickStart: SPG240 picture unit, sound unit, I/O, keyboard/mouse, speech chip model
    tools/re          unspdis.py, a u'nSP disassembler
    firmware          firmware import, rootfs -> initramfs conversion
    emu               session runner (thread, pacing, console capture)
    ui                software-drawn interface
    cmd/leappad2      Windows window layer
    tools/re          kernel symbol extractor and annotating disassembler

Guest libraries: `python3 guest/gen.py` (needs clang with the ARM target and ld.lld) rebuilds
guest/libEGL.so and guest/libGLESv1_CM.so and core/gles/names.go. The built files are checked in,
so this is only needed after changing the list of entry points.

    core/gles         software OpenGL ES 1.1 renderer for calls trapped from the guest
    guest             stand-in guest libraries and the touch calibration installed into storage

ARM fast path: `python3 core/arm/gen_fast.py` regenerates core/arm/fast_gen.go (the specialised
ARM-state handlers and their dispatch table). The generated file is checked in.

    core/snap         reflection-based state serialiser used for save states

    emu/systems.go    the list of consoles the interface is built from
    emu/cartinfo.go   FAT reader that pulls a cartridge's title and icon
    ui/library.go     games library; ui/input.go controls; ui/mascot.go the frog
