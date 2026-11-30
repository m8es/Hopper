package w55va91

import "fmt"

// BootProfile replaces the V.Reader's /etc/profile (its start-up script).
// The real one loads the NAND drivers and mounts the console's flash; Hopper
// has no flash image, so it loads the SD driver instead, mounts the update
// card (whose NAND1-1 and NAND1-2 folders hold exactly what the flash holds)
// and binds those folders where the system expects its flash partitions
// (bind mounts, not links: lmaid checks the real path of the menu image).
// The emulated touch panel reports screen positions directly, so the
// calibration it writes (if the card has none) is the identity.
const BootProfile = `export QWS_MOUSE_PROTO="Tslib:/dev/input/event0"
export TSLIB_CONFFILE="/usr/gui/tslib/ts.conf"
export TSLIB_PLUGINDIR="/usr/gui/tslib"
export TSLIB_TSDEVICE="/dev/input/event0"
export QWS_KEYBOARD="kpd:/dev/keypad"
usleep 500000
/usr/hotplugManager &
insmod /usr/w55va91_sdio.ko
usleep 1500000
mkdir /mnt/card
mount -t vfat -o shortname=mixed,noatime /dev/sda1 /mnt/card
mkdir /mnt/nand1-1
mkdir /mnt/nand1-2
mount -o bind /mnt/card/NAND1-1 /mnt/nand1-1
mount -o bind /mnt/card/NAND1-2 /mnt/nand1-2
[ -f /mnt/nand1-2/touch_cali_data ] || echo "65536 0 0 0 65536 0 65536" > /mnt/nand1-2/touch_cali_data
export TSLIB_CALIBFILE=/mnt/nand1-2/touch_cali_data
insmod /usr/gnand.ko
insmod /usr/nanddrv.ko
/mnt/nand1-1/exec_script
`

// Overlay builds the extra initramfs Hopper boots with: a cpio archive
// ("newc" format) holding the files below, laid over the built-in ones.
func Overlay(files map[string]string) []byte {
	var out []byte
	ino := 0x1000
	add := func(name string, mode uint32, data []byte) {
		ino++
		hdr := fmt.Sprintf("070701%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X",
			ino, mode, 0, 0, 1, 0, len(data), 0, 0, 0, 0, len(name)+1, 0)
		out = append(out, hdr...)
		out = append(out, name...)
		out = append(out, 0)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		out = append(out, data...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	for name, data := range files {
		add(name, 0o100755, []byte(data))
	}
	add("TRAILER!!!", 0, nil)
	for len(out)%512 != 0 {
		out = append(out, 0)
	}
	return out
}
