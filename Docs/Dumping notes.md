# Dumping notes: copying cartridges and system software over USB

Started 30 November 2026 (Hopper 0.16.0). Rule: nothing is taken apart. The console reads its own cartridge
and Hopper fetches the data over the console's USB link. Code: the dump package; the Dump page (ui/dump.go);
each console's instructions are its Dump text in emu/systems.go.

**None of this has been run against a real console yet.** What it was tested against is said per console.

## LeapFrog Linux tablets (LeapPad2; LeapPad, Leapster Explorer, LeapsterGS by design)
- USB: the tablet is a network adapter (g_ether; MAC addresses start 80:38:FD; link-local 169.254.x.x addresses on
  both ends; Windows driver from LeapFrog Connect). Plugging in starts /usr/bin/dftpdevice (version 1.11).
- Finding the tablet: an mDNS query on the link (its avahi answers from its address); its own announcement to
  224.0.0.251 port 5002 ("ADDR: ...", "MAC: ...", "HANDSHAKE: ..."); or Windows' ARP table.
- DFTP, learned by running the LeapPad2's own dftpdevice inside Hopper's emulated tablet and talking to it
  over its loopback: commands go to TCP 5000, each ending in a zero byte; every reply and all data come back on
  a second connection the PC makes to port 5001 after its first command, "ETHR <pc address> 1383".
  Replies: "200 OK", "5xx text". LIST <path>: lines "D size mode name/" or "  size mode name", CR LF, then
  "200 OK". RETR <path>: "200 OK"; then the tablet sends a block of up to 131072 bytes each time the PC has
  acknowledged the block before with "100 ACK: <bytes>" (several may add up; the first, "100 ACK: 0", starts
  the flow); after a short block is acknowledged, or when nothing is left, "101 EOF". SIZE gives kilobytes.
  Other commands seen in the program: STOR, DELE, RMD, MKD, RM, GETS/SETS (settings such as BATTERYLEVEL), RUN
  (runs /tmp/dftpscript), UPD8, IPKG, DCON. Hopper only uses ETHR, LIST, RETR and DCON: it never writes to the
  tablet.
- The service runs as root and RETR opens device files: /proc/mtd lists the flash partitions (Kernel, RFS,
  Bulk and, with a cartridge in, Cartridge), and RETR /dev/mtdN returns a partition's contents. A cartridge's
  partition is exactly the cartridge file Hopper uses. Kernel: the u-boot image, cut to the length in its
  header. RFS and Bulk are UBI images holding UBIFS; firmware.UBIFSToTar turns them into rootfs.tar.gz and
  bulk-content.tar.gz.
- Tested: the client against a stand-in tablet that behaves as the real dftpdevice was seen to; the partition
  conversion on the system and content partitions of Hopper's emulated tablet after use (2,103 and 9,912
  files). Not tested: finding the tablet on Windows, and a real cartridge's partition (UBI-formatted
  cartridges, if any exist, would need unpacking).

## V.Reader
- USB: a USB drive served by /usr/usbManager (a mass-storage program of VTech's own). Its list of drives names
  the console's memory (nand1-2, /dev/sda5) and the cartridge (nand2-1, /dev/sdb...). The system partition
  (nand1-1) is not offered, so the system software cannot be copied this way; VTech's update card covers it.
- The cartridge drive is a FAT16 volume of 131,072 sectors with a Books folder. Its sectors are the chip's
  512-byte pages; Hopper's cartridge dumps are those pages each followed by 16 spare bytes of 0xFF.
- First try on the owner's real V.Reader (30 November 2026), cartridge in and shown in the menu: Windows
  showed one removable drive, an empty FAT volume of 32 MB (the console's own memory, not the cartridge).
- Read since from usbManager's code: it serves up to three drives (inquiry names "nand1-2" for the first,
  "sd" or "nand2-1" for the second, "nand2-1" for the third) but offers only those listed in a table that
  starts empty except for the console's memory (/dev/sda5); the others (/dev/sdb1 to sde1) are added when
  the system manager passes on a mount reported by hotplugManager, which watches for
  add@/devices/sd_bus/card0 (the SD slot) and add@/devices/nand_bus/card1 (the cartridge). So whether the
  cartridge is offered depends on that report reaching usbManager; on the owner's console it did not.
- Settled the same evening on the owner's console: with the cartridge in from power-on, still one drive;
  Windows' Disk Management shows a single 48 MB removable disk, 32 MB FAT (the D: drive) and 16 MB
  unallocated, and no second disk. The V.Reader does not offer its cartridge over USB (0.18.3 removed the
  button; 0.19.0 copies through a helper on the console instead, below).
- Tested: all four of the owner's dumps turned into the drive's sectors and read back give the identical
  dump. Not tested: that a real V.Reader offers the cartridge drive (read from its program, not seen), and that
  Windows lets Hopper read the drive without administrator rights.

### V.Reader helper (Hopper 0.19.0)
- The way in: VTech's update card (the GPL release's vreader_sd.bin, identical to the owner's) holds
  SDBOOT\SDBOOT.BIN, VTech's "Internal NAND Writer": with the card in at power-on it erases the console's
  flash, writes the loaders and copies NAND1-1 and NAND1-2 from the card. NAND1-1\exec_script is the
  console's start-up script (it starts the menu player, systemManager and usbManager). Hopper adds lines at
  its end; nothing else on the card changes except VERSION.TXT's exec_script checksum (and a HOPPER folder at
  the card's top, so the same card can take copies afterwards).
- VERSION.TXT checksums: the sum of the file's 32-bit little-endian words, the last padded with zeros
  (checked on six files; exec_script's CD72CCC reproduced).
- The console's shell: busybox 1.15.2 hush with HUSH_IF, HUSH_LOOPS, HUSH_CASE and HUSH_TICK all off (VTech's
  .config), so only commands, && and ||, redirection and &. Tools: cat, cp, mv, rm, ls, mkdir, sleep, usleep,
  stat, test, sync, mount (no dd). The helper: loop.sh (checks every 3 s, restarts itself with exec),
  found.sh (stat lists /mnt/*/HOPPER through the shell's * into commands for dest.sh), dest.sh (skips the
  console's own memory and the cartridge; stat writes the cartridge's device number into a command, dev810.sh
  = /dev/sdb and so on), copy.sh (cat the whole device to BOOKn.PRT, rename to BOOKn.BIN, COPYING.TXT
  meanwhile, once per insertion). All written into /tmp/hopper by echo at start-up, started detached from
  the terminal.
- Emulator findings on the way: the cartridge is SCSI host 2 on the nand_bus (card1), block device sdb in the
  emulator (no internal flash there), mounted at /mnt/nand2-1; the driver offers 128,128 sectors of the
  chip's 131,072 (the rest hold data the file system never uses). Reading results out of the emulated
  console's RAM was unreliable; painting the frame buffer from a script and taking screenshots was the
  reliable way to see whether a script runs.
- Not known until tried on a real V.Reader: whether the updater copies a changed exec_script without
  complaint (its checksum is kept right), where the console mounts an SD card (the helper looks in every
  folder under /mnt), how long a 64 MB copy takes, and whether the console's sda/sdb/sdc numbering matches
  the dev8xx scripts (sda to sde, whole disk or partition 1 or 5 are covered).

## MobiGo, MobiGo 2
USB mass storage (the firmware identifies as "VTECH USB-MSDC DISK A", USB ID 0F88:2D40). Studied on
30 November 2026 from two open projects and by experiment: MaxNiftyNine's MobiGo2HomebrewManager (MIT; its
device.py describes the PC side) and the MobiGo2Emulator project's emulated USB host (GPL; Hopper's MobiGo
core is a port of that emulator). The experiments ran the owner's real MobiGo 2 firmware inside that emulator
with an emulated PC plugged in (probe programs in /home/claude/mg/probe on the build machine); nothing below
has been tried on a real console.

What the console offers over USB:
- A FAT16 drive, plus a private area behind it that VTech's PC software uses as a "mailbox". The area starts
  at the drive's first data sector (reserved sectors + FATs + root directory; LBA 176 on the owner's firmware).
  The PC writes a 512-byte "setup" sector (bytes 00 28 00 00 06 00, then the sector count, big-endian) to
  base+0x3D2A and then its request to base+0x3C00; for the answer it writes the same setup to base+0x3D28 and
  reads base+0x3B00.
- Requests are a 32-bit command number and arguments; a path is ASCII from byte 4. Commands: 0x02 open (mode
  at byte 46: 1 read, 2 write), 0x03 read, 0x04 write, 0x05 close, 0x06 list a folder (18 entries of 28 bytes
  a sector), 0x07 list on, 0x08 delete, 0x09 size, 0x0A make folder, 0x0B remove folder, 0x0C seek, 0x0D
  truncate, 0x0E set time, 0x10 "what is this path" (1 = file), 0x16 current drive. The answer starts with a
  16-bit status, negative for failure.
- Seen working in the experiment: current drive answers "A"; listing A:\ gives DEFAULT, DEGER, BUNDLE, PHO,
  ETC; creating, sizing and opening a file answer sensibly. So the console's own file system (system menu,
  downloaded games, photos) can be read and written from a PC.

What it does not offer:
- The cartridge is not a drive: with a cartridge in, listing B:\ to Z:\ fails. Cartridges are not file
  systems either (a 16 MB ROM starting "bM_goNCr" that the processor runs directly).
- The same setup sector with other addresses (the emulator project calls this "read flash") returned only
  the transfer buffer's old contents in the experiment, never memory or cartridge data; and using it once
  made the mailbox answer "failed" to everything afterwards. Not a way in, as far as the experiment shows.
- The Homebrew Manager itself has no cartridge function: it installs a launcher (it replaces the system menu
  /USENG/MM.MBA, which can leave a console unable to start) and uploads, downloads, renames and deletes files.

So the one route without opening anything: a small program run on the MobiGo itself (an "MBA", the format of
downloaded games) that reads the cartridge, which is in the processor's memory, and writes it to a file on
A:\, which the PC then fetches through the mailbox. To do: learn how a downloaded game calls the firmware's
file functions (the built-in games and Photos do it), write the program, and prove it end to end in the
emulator (cartridge in, run the program, fetch the file over the emulated USB, compare with the cartridge
file). Open questions: whether it can be started from the stock Downloads menu, so that the system menu need
not be replaced; and the first MobiGo, which has not been looked at.

### MobiGo 2 helper program: what is known so far (30 November 2026, evening)
Learned by running the owner's firmware in the reference emulator with an emulated PC and logging what the
firmware does (probe programs mbprobe, wfprobe, tapprobe in /home/claude/mg/probe). Not on a real console.

- The console's files, as the mailbox lists them: A:\DEFAULT and A:\DEGER (MM.MBA the main menu, UB.MBA the USB
  screen, EBOOK.MBA, the downloaded games 04000005.MBA "Hangman" and 04000048.MBA "Food Fun", MBASORT.LST,
  BOKSORT.LST, MM_RPLAY.DAT), A:\BUNDLE\SY, LD, TM, G1 to G4 (the built-in system and games, named
  135804xx.MBA), A:\PHO (photos), A:\ETC\PROFILE.DAT. Reading whole files through the mailbox works (seven
  files up to 1.5 MB fetched, sizes right, MBA headers intact).
- Downloads are listed by <language folder>\MBASORT.LST: text, "0002" (count) then one line per game,
  "04000005.MBA 1", lines ending CR LF. The stock Downloads screen shows each with the icon and name from its
  file.
- MBA header: "bM_gbMQa"; +0x08 length in 16-bit words; +0x0C unknown (differs per file; maybe a checksum);
  +0x10 a number (the product number for downloads: 4000005); +0x14 entry address; +0x18 load address
  (0x224800 for menu, USB screen and downloads; 0xC8800 for the system, loader and e-book reader); +0x3C
  unknown 16-bit value; +0x80 name; +0xA0 icon data.
- Programs reach the system through a table of jumps at 0x223C00 to 0x223DFF, the same addresses in every
  program looked at. File functions, with arguments on the stack in order (32-bit values low word first) and
  the result in R1 (R2 the high word):
  0x223DA2 open(path, mode: 1 read, 2 write) gives a handle; 0x223DA4 close(handle); 0x223DA6 read(buffer,
  length in bytes (32-bit), handle); 0x223DA8 write(buffer, length (32-bit), handle) gives bytes written;
  0x223DAC seek(handle, offset (32-bit), 0); 0x223DAA truncate(handle); 0x223DB4 kind of path (1 file);
  0x223DC0 size(path); 0x223DDA set time. Paths and buffers are 32-bit word addresses; text is two characters
  a word.
- The cartridge is at physical word 0xC00000 (chip select 3). The processor sees memory above 0x200000
  through a window chosen by register 0x7810 in 2M-word steps, so the cartridge's 8M words are windows 6 to 9.
  Programs themselves run inside that window (window 1), so the helper must switch windows from code placed
  in low memory.
- Blocker: choosing "Hangman" on the Downloads screen in the emulator restarts the console into "System error
  found, connect to the computer" (in German; the owner's downloads are in the German folder of a console
  whose menus are English). Whether that is the emulator or this console's own state is not known, and until
  a downloaded game starts in the emulator the helper cannot be proven there. Next: find out why (the
  firmware's last calls before the restart are logged), or test the helper through the emulator's own way of
  starting an MBA.

## ClickStart
Television console with a wireless keyboard: no USB link known. Its cartridges and BIOS need a cartridge reader.
