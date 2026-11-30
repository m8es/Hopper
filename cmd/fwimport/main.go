// fwimport builds Hopper's LeapPad2 firmware folder from a folder of
// LeapFrog Connect packages (or one Firmware-Base package).
//
//	fwimport <packages folder or .lfp> <firmware folder>
package main

import (
	"fmt"
	"os"

	"leapemu/firmware"
)

func main() {
	src, dst := os.Args[1], os.Args[2]
	st, err := os.Stat(src)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	say := func(s string) { fmt.Println(s) }
	if !st.IsDir() {
		err = firmware.ImportFirmwareBase(src, dst, say)
	} else {
		var rep firmware.BulkReport
		rep, err = firmware.ImportConnectFolder(src, dst, say)
		fmt.Println(rep)
	}
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
