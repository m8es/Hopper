# Adding a console to Hopper

This is the shortest path from "a machine that runs" to a console in Hopper's library. It uses `emu.FrameCore` (emu/console.go). The session does the running for you, so session.go needs no changes.

## 1. The machine: `systems/<name>`

A package with the hardware: CPU (from `core/...` where one exists: `core/arm`, `core/unsp`, `core/m6502`, `core/mcs51`), memory map, video and sound. Give it:

- `RunFrame()`, emulating 1/60 s;
- a way to draw its screen as RGBA;
- its sound since the last call, as 32 kHz 16-bit stereo (`emu.AudioRate`);
- input functions in the console's own terms (keys, a pen, a stick).

Write `machine_test.go` with what can be checked without the owner's ROMs (instruction tests, a tiny hand-made ROM, the memory map).

## 2. The adapter: `emu/<name>.go`

Implement `emu.FrameCore`:

| Method | What it does |
|---|---|
| `RunFrame()` | one frame |
| `TakeAudio() []byte` | the frame's sound (nil for none) |
| `Screen(dst) (pix, w, h)` | the picture, reusing dst |
| `Button(b, down)` | the play bar's buttons (`lf2000.Btn*`) mapped to the console's |
| `Touch(x, y, down)` | the mouse on the picture, in its own pixels |
| `Keep()` | write what it keeps between runs (a flash, saves) if it changed |

Then add a `Start<Name>(fwDir, storeDir, cart string) (*Session, error)` that loads the ROM, builds the machine and returns `StartFrameCore(core)`. Add a `<Name>Firmware(dir)` that finds the ROM and explains in plain words what is missing, and `<Name>CartOK(path)` for the library.

`StartFrameCore` gives the console all of this:

- its own goroutine;
- frames that keep step with the monitor (60/120/240 Hz) or the clock (`framePacer`, emu/pacing.go);
- sound with drift correction;
- pause, single step, turbo and slow motion;
- crash recovery (a panic stops the console with a message, not Hopper);
- the speed readout, uptime, and `Keep` every 2 s and at stop;
- `Close`, if the core is also an `io.Closer` (for files it holds open), after the last `Keep`.

Methods are called with the session's lock held, one at a time, so the core needs no locking of its own.

Console-specific input beyond buttons and touch (a keyboard, tilt, a second controller) gets a Session method of its own that takes `s.mu` and calls into the core.

## 3. The library entry: `emu/systems.go`

Add a `System` with its ID, name, `Folder` (used under Cartridges, Firmware and Storage), screen, chip, a `Note` for the player and a `Dump` note on how to get the ROM and cartridges.

## 4. The window: `ui`

- **ui/app.go:** in the start switch on `sys.ID`, call `emu.Start<Name>` with the Firmware, Storage and cartridge paths. On an error, show it with `a.fail` and go to the firmware page. Add a toast that names the keys.
- **ui/app.go:** the firmware check for the system (as the iQuest's `IQuestFirmware` case).
- **ui/library.go:** the cartridge check (`<Name>CartOK`) where carts are listed.
- **ui/input.go:** the key map, if the play bar's buttons aren't enough.

The iQuest (emu/iquest.go) is the worked example: about 150 lines for the whole adapter, including its keyboard, flash and save states. The three Pixters (emu/pixter.go) are a second one: one core for three models, with a cartridge file kept open (`Close`) and the save-state files of before they moved to FrameCore. The Zippity (emu/zippity.go) writes its 264 MB NAND only in `Close`, and keeps its own state-file format (with a thumbnail) through `StateCore`. The Beena (emu/beena.go) keeps its own extra calls (pads, book pages, subtitles) on the Session beside the core.

## 5. Save states (optional)

A FrameCore without them says "save states are not available for this console yet". To have them, implement `emu.StateCore` as well:

| Method | What it does |
|---|---|
| `CaptureState(meta) io.WriterTo` | snapshot the machine now (with the session's description, `meta`), to be written out later |
| `ReadState(r) (meta, restore, err)` | read one back; `restore` puts it into the machine |

The session writes and reads the files, describes them (version, cartridge, time, uptime) and refuses a state saved with another cartridge. Give the machine a `core/snap` layout, and add a `statelayout_test.go` that pins its signature (see "How save states work" in the project notes: anything that isn't console state goes in a Transient field). For thumbnails on the Save states page, add a reader to `ReadStateInfo`, as `readIQuestStateInfo` does.

## Checklist

- `go vet ./...`, plus `go test ./systems/<name> ./emu ./ui` in a clean worktree;
- a session test that skips without the owner's ROM (see TestIQuestSession: an environment variable names the ROM);
- `GOOS=windows go build ./cmd/leappad2`;
- a changelog line under the next version.
