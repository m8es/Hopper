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
- Tested: all four of the owner's dumps turned into the drive's sectors and read back give the identical
  dump. Not tested: that a real V.Reader offers the cartridge drive (read from its program, not seen), and that
  Windows lets Hopper read the drive without administrator rights.

## MobiGo, MobiGo 2
USB mass storage too (the firmware identifies as "VTECH USB-MSDC DISK A", Generalplus's device code
GLB_GP-F_4A_USBD). Whether the cartridge can be reached, by a drive or by Generalplus's vendor commands, is the
next thing to find out from the firmware.

## ClickStart
Television console with a wireless keyboard: no USB link known. Its cartridges and BIOS need a cartridge reader.
