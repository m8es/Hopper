# VTech V.Reader: hardware notes

Started 30 November 2026 (Hopper 0.15.0). Source: a V.Reader firmware-update SD card image (vreader_sd.bin,
256 MB; MBR, one FAT16 partition from sector 16384) and VTech's instructions PDF.

## The update card
- Loader\: NANDLoader.bin (8 KB), FATLoader.bin (600 KB), UniqueKey.bin; SDBoot\SDBoot.bin (115 KB).
- NAND1-1\: linux_kernel.bin (2.5 MB), SAPLAYER (ELF, the "SA Player": a Qt Embedded program that plays
  the menu as Flash), SystemMenu.bin (3.5 MB) and Books\Title_1.bin (32 MB) in a VTech container that starts
  "VTFlip" (mounted with "lmaid <file> /dev/loop0 <dir>"), Logo.avi, FONTS\ (Arial), exec_script.
- NAND1-2\VERSION.TXT: versions of each file (kernel v2010.0924.01, SystemMenu v2010.0916.01).
- The card's whole content is what the tablet's NAND partition 1-1 holds after an update.

## The chip
Nuvoton (formerly Winbond) W55VA91: ARM926EJ-S (ARMv5TEJ), 32 MB RAM at 0. Linux 2.6.17.14 with an
initramfs built in (BusyBox 1.15.2). Machine number 1860. Default command line
"root=/dev/ram0 console=ttyS0,115200n8 rdinit=/sbin/init mem=32M". Chip ID 0x29550091 at 0xFFF00000.

linux_kernel.bin is an uncompressed kernel: a branch at 0 over 32 KB, the kernel at 0x8000; load at 0, start
at 0x8000 with r1 = 1860 and boot tags at 0x100.

Peripheral windows (the kernel's static map, physical -> virtual):

| Physical | Virtual | Use |
|---|---|---|
| 0xFFF00000 | 0xF0083000 | global control (chip ID, clocks) |
| 0xFFF01000-0xFFF0E000 | 0xF0001000-0xF000E000 | one page each; 0xFFF03xxx, 0xFFF06xxx clocks/memory set-up, 0xFFF09xxx used by the NAND or SD driver modules |
| 0xFFF60000 | 0xF0060000 | |
| 0xFFF80000 | 0xF0080000 | UART (w55va91-uart, 16550-like) |
| 0xFFF81000 | 0xF0081000 | timers (W90P710 layout) |
| 0xFFF83000 | 0xF0000000 | interrupt controller (W90P710 layout: MECR 0x120, MDCR 0x124 ...) |
| 0xFFF84000, 0xFFF85000 | | read during boot; not identified |

Timers: TCR bit 30 count enable, bit 29 interrupt enable, bits 28-27 mode, bits 7-0 prescale. The kernel
programs TICR 540, prescale 99 (54,000 counts per tick); the system tick is interrupt 11. The timers count the
27 MHz crystal, so the tick is every 2 ms (HZ 500). (Until 0.19.0 Hopper assumed 5.4 MHz and 100 Hz, which ran
the console's clock at a fifth of its speed: a book's own clock read 15.7 s at 78 s after power-on, animations
stepped about twice a second and the sound came in bursts.)

Drivers named in the kernel: w55va91-clk, -wdt, -ohci (USB host), -i2c, -usbdevice, -ts (touch screen),
-lcd, -uart, -adc, -dac; modules /usr/gnand.ko and /usr/nanddrv.ko (NAND with Nuvoton's GNAND flash
translation layer, appearing as SCSI disk /dev/sda), /usr/w55va91_sdio.ko (SD card).

## Boot flow (from the initramfs start-up script)
1. hotplugManager; insmod gnand.ko and nanddrv.ko; wait 0.5 s.
2. mount -t vfat /dev/sda1 /mnt/nand1-1 (read-only) and /dev/sda5 /mnt/nand1-2.
3. ts_calibrate, then /mnt/nand1-1/exec_script: mounts SystemMenu.bin (lmaid), loads the SD driver, starts
   "saplayer -qws SystemMenu.swf DynamicMenu.swf", systemManager and usbManager.

Qt Embedded uses tslib on /dev/input/event0 for touch and /dev/keypad for keys.

## Where Hopper is (0.15.0)
systems/w55va91 and cmd/vreaderhead: memory, ARMv5 processor mode (added to core/arm: ARMv5 page tables,
rotated misaligned loads, ARM926 cache test-and-clean), chip ID, UART, timers, interrupt controller. The
kernel boots, runs BusyBox init and its start-up script, and loads the NAND driver modules, which then wait for
the NAND controller (0xFFF098xx), not yet emulated. The kernel prints nothing on the serial port; its log
buffer is not in RAM either, so messages are probably compiled out.

## Storage controller (found in 0.16.0)
The NAND driver (nanddrv.ko, with the GNAND flash-translation layer in gnand.ko) and the SD driver
(w55va91_sdio.ko) keep their function names. Both drive one block at virtual 0xF0009000 = physical 0xFFF09000:
Nuvoton's FMI (Flash Memory Interface), the same block as the SIC of the W55FA93/N329 chips. Registers the
drivers use match that block's published layout: DMA controller at +0x400 (CSR, source address, byte count,
interrupt enable/status), FMI control and interrupts at +0x800, the SD card port at +0x820 (control, argument,
interrupt enable/status, responses, block length, time-out) and the NAND port at +0x8A0 (control, timing,
interrupt enable/status, command, address, data, ECC). The NAND functions name 2 KiB and 4 KiB pages with
4-bit ECC and a boot header check (fmiSMCheckBootHeader). GNAND keeps logical-to-physical tables in the flash
(GNAND_ParseNandDisk, P2LN), so a NAND image cannot simply be a FAT image.

Plan: emulate the FMI block (DMA, SD and NAND ports), start with a blank flash, insert the update card image as
the SD card and boot the card's own updater (SDBoot.bin / FATLoader), which writes the flash in GNAND format as on
a real console. Then boot the kernel from that flash.

## Cartridges (seen in 0.16.0)
The owner's four cartridge dumps are 69,206,016 bytes: a 64 MB NAND (512-byte pages + 16 spare bytes) with every
spare byte 0xFF and a plain FAT16 file system from the first sector (no GNAND), holding the book in a VTFlip
container. The NAND driver has two sets of routines (nandInit0/nandInit1 and so on) and a card-detect
interrupt, so the cartridge is the FMI's second NAND chip select.

## Booting from the SD card (0.16.0)
Hopper now boots the V.Reader from the update card image used as an SD card:

- Boot tags: Linux 2.6.17 takes its tags from the machine description's boot_params field, not from r2. VTech's
  description (number 1860, phys_io 0xFFF80000) has boot_params 0, so the kernel ignored every tag. Hopper sets
  the field to 0x100 in memory before starting the kernel; ATAG_MEM and ATAG_INITRD2 then work.
- Start-up script: an extra initramfs (ATAG_INITRD2, a plain cpio) replaces /etc/profile. Instead of the NAND
  drivers it loads w55va91_sdio.ko, mounts /dev/sda1 (the card's FAT16 partition) on /mnt/card and links
  /mnt/card/NAND1-1 and NAND1-2 to /mnt/nand1-1 and /mnt/nand1-2, then runs exec_script as the real one does.
  ts_calibrate is skipped. (Recompressing the built-in initramfs instead does not fit: Go's deflate output is
  41 KB larger.)
- SD port (FMI +0x820..): writes to SDCR start steps at once and clear their bits: 0 command, 1 48-bit
  response, 2 data in, 3 data out, 4 136-bit response, 5 and 6 the 74 and 8 start-up clocks (the driver waits for
  them), 14 reset. SDISR bit 7 (DAT0 high, card not busy) must read 1 (sdCheckRB waits for it); bit 2 response CRC
  good, bit 3 data CRC good, bit 0 block done (raises interrupt 22 when SDIER bit 0 is set). R2 responses are read
  byte by byte from the buffer at +0x001. FMICR bit 0 and DMACCSR bit 1 are resets that clear themselves.
  Card: standard capacity, byte addressing, CSD version 1. The driver runs CMD0, 8, 55/41, 2, 3, 9, 7, ACMD6, 16,
  then CMD18/CMD12 reads.
- GPIO block at 0xFFF84000 (the one unidentified before). Card detect: port +0x4C bit 3 (low = card in);
  interrupt 4; the interrupt status is +0xB8 (write 1 to clear) and the card-detect pin is bit 19 there. On a
  card-detect interrupt the driver waits 50, then 125 timer ticks and reads the pin; at start-up it reads the
  pin directly.
- Result (cmd/vreaderhead -sd): the card is identified, the FAT partition mounted, exec_script runs and
  starts saplayer with SystemMenu.swf (VTech's Qt/Flash menu). Nothing is drawn yet: the LCD controller is the
  next piece. During this the kernel also reads from physical 0xFFE7xxxx (not identified; possibly on-chip
  memory or the display's memory).

## Screen, touch and the menu (0.16.0)
The V.Reader's own menu (saplayer with SystemMenu.swf) now starts and answers touches. What it took:

- Kernel static map: virtual 0xF0000000 is the interrupt controller (0xFFF83000) and virtual 0xF0083000 the
  global control block (0xFFF00000); the other 0xF00xx000 pages map 0xFFF0x000 one to one.
- Global control 0xFFF00018: one reset bit per block (bit 16 the USB device block); the driver sets a bit and
  waits for it to clear. 0xFFF0002C bit 1: written by the power-off routine (then `b .` with interrupts off).
- Watchdog (timers +0x1C): bit 0 restarts the count and clears itself; the driver waits for it.
- Interrupts in use (from the kernel's irq_desc): 2 keypad, 4 GPIO/card detect, 8 LCD, 9 ADC (shared),
  11 system tick, 18 USB device, 22 FMI.
- LCD controller 0xFFF06000: +0x50 is the address of the picture on show (0x00580000), RGB565, 480 x 272 with
  rows of 640 pixels (1280 bytes). +0x08: bit 17 frame-interrupt enable, bits 7-0 flags (bit 1 frame done),
  cleared by writing 0. Hopper raises the frame interrupt 60 times a second.
- Copy engine 0xFFF03000: +0x04 source, +0x08 destination, +0x0C length in 32-byte units; writing bit 0 of +0x00
  starts it and it reads 1 until done. The frame buffer driver draws at 0x01A00000 and copies each frame to
  0x00580000 with it (0x2A80 units = 640 x 272 x 2 bytes).
- ADC 0xFFF85000 (driver w55va91-ts, which also reads the battery): +0x00 control: bit 23 pen-down interrupt
  enable, bit 21 start, bit 20 pen-down flag, bit 18 conversion done, bit 17 its interrupt enable (the two
  flags are cleared by writing 0), bits 15-14 mode (2 touch X and Y, 0 one channel, 3 wait for the pen),
  bits 11-9 channel (7 battery). +0x04 bit 0 pen down now. +0x0C and +0x10 10-bit results. The driver turns X
  round (screen x = 480 - X x 480 / 1024; y = Y x 272 / 1024), so tslib's calibration can be the identity.
  Battery: /sys/devices/platform/w55va91-adc/adc gives the reading as two bytes; the system manager treats
  below about 304 as low and below 276 as empty. Hopper reads 0x3A0.
- GPIO port B input (+0x2C) bit 0 is the power button, low when pressed: held for a dozen checks the system
  manager warns the menu and then switches off. Port C bit 13 is another active-low switch; both read high.
- The unique-key block: the boot loader leaves 16 KB at physical 0xFFE76000 (the reads seen before);
  /dev/sysmgr2's ioctl 0x80045301 copies its first 0x3FE0 bytes out. It starts with a 28-character ID; +0x1C
  is the device key and +0x2C the key of the built-in flash's packages. lmaid decrypts SystemMenu.bin with
  AES-128 using the +0x2C key (types nand1-1/nand1-2) or the device key (nand2-1, sd), and checks the image's
  real path starts with /mnt/nand1-1, /mnt/nand1-2, /mnt/nand2-1 or /mnt/sd. The update card carries the block
  as LOADER\unique_key.bin (16,360 bytes); Hopper serves it at 0xFFE76000.
- Start-up script: bind mounts (not links) put the card's NAND1-1 and NAND1-2 at /mnt/nand1-1 and
  /mnt/nand1-2, and an identity calibration is written to /mnt/nand1-2/touch_cali_data if there is none.
- Idle: default_idle is empty on this kernel, so the processor spins between tasks. Hopper puts the ARM926
  wait-for-interrupt in it; 90 s of the console's time then takes about 4 s. The menu shows about 8 s after
  power-on; Hopper runs the first 7 s at full speed.

## Buttons, sound, cartridges, states (0.16.0)
VTech's GPL source release for the V.Reader (vreader_src.tar.gz: Linux 2.6.17.14 with the W55VA91 drivers;
GNAND is binary-only) confirmed and named what follows.

- GPIO ports (0xFFF84000): A +0x00, B +0x10, C +0x20, D +0x30, E +0x40, each OMD, PUEN, DOUT, PIN. Port C PIN bit 0
  power button (low pressed), bit 6 cartridge switch (low with a cartridge); port E PIN bit 3 SD card detect, bits
  4-13 keypad columns; GPE15 the NAND chip select (high built-in flash, low cartridge). The interrupt status at
  +0xB8 holds port C pins as bits 0-15 and port E pins as bits 16+ (as observed; the header's names differ).
  Interrupt lines: keypad columns 2, cartridge switch 3, SD card detect 4. Port C's interrupt enable is +0x98.
- Keypad (driver w55va91_keypad_6x10.c, CONFIG1 with PORT_CDE): rows 0-3 on GPIO D DOUT bits 0-3, rows 4-5 on GPIO
  C DOUT bits 4-5, a row selected by a low level; columns on GPIO E PIN bits 4-13, low when pressed. The key map is
  a full keyboard; the V.Reader menu reacts to typing and to these codes: 0x0D OK, 0x25/0x27 left/right (also the
  driver's "legacy" byte), 0x83 Exit, 0x81 Help, 0x90/0x91 volume up/down, 0x80 brightness, 0x82 music on/off,
  0x8E Backpack, 0x87 Game, 0x88/0x89 previous/next. Which of these are buttons on a real V.Reader is not known.
- Audio unit (sound/oss/w55va91_apu.c) at 0xFFF0A000, interrupt 7: APUCON bit 0 run, PARCON bit 0 mono, VOLCON
  left bits 12-8 and right 4-0, APUINT threshold flags bits 0-1 (written 0 to clear) and enables bits 16-17,
  RAMBSAD/THAD1/THAD2 the ring buffer and its two halves, CURAD the position. The rate is the PLL / 256 / (ADOCKDIV
  + 1), ADOCKDIV in 0xFFF00014 bits 9-0; the PLL (0xFFF0000C) is set by the boot loader, so Hopper starts it at
  27 MHz x 282 / 28, which puts every standard rate within 0.6 %. The menu and books play 16-bit stereo at
  22,050 Hz with the right volume at 0 (the single speaker): Hopper plays the left side on both.
- Cartridges (drivers/scsi/nuvoton_nand, gnand.ko and nanddrv.ko): the FMI's NAND port, SMCSR +0x8A0 (bit 1
  DMA-read a page to DMACSAR2), SMIER +0x8A8, SMISR +0x8AC (bit 0 DMA done, bit 10 ready edge, bit 18 ready pin),
  SMCMD +0x8B0, SMADDR +0x8B4 (bit 31 last byte), SMDATA +0x8B8. The cartridges answer ID 0xC2 0x5A (Macronix
  XtraROM, 64 MB, 512-byte pages, 32 a block); vendor 0xC2 turns ECC checking off, and GNAND reads them as plain
  disks. The owner's dumps (528-byte pages, spare bytes 0xFF, FAT16 from the first sector) work as they are. The
  driver finds a cartridge present at load by reading the pin; an edge is latched only once its interrupt is
  enabled (latching one earlier sent the handler into an uninitialised timer). nanddrv.ko also probes the
  built-in flash, which does not answer; that half fails on its own without harm.
- Save states: the machine by reflection (core/snap), memory as non-empty 4 KiB pages, the SD card as the 64 KiB
  pieces that differ from the update card image. A saved and reloaded state continues exactly as the original
  (tested with and without a cartridge).

## Next
- Confirm which keys a real V.Reader has (photo or manual) and adjust the PC mapping.
- The microphone and USB link are not emulated.
