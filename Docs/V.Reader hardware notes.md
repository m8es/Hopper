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
programs TICR 540, prescale 99 (54,000 counts per tick); the system tick is interrupt 11. 5.4 MHz gives 100 Hz;
the real clock is not confirmed.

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

## Next
- Storage. Either emulate the NAND controller and produce a NAND image in GNAND's format (unknown), or
  emulate the SD controller (w55va91_sdio.ko) with a card built from the update files, and let the start-up
  script mount that in place of /dev/sda1 (by editing the script in memory after the initramfs is unpacked).
  The SD route looks shorter: SD cards follow a public standard.
- Then the LCD controller (picture), touch screen and keypad, and sound (DAC).
- Not yet in Hopper's interface.
