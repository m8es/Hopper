// launchtest powers on a LeapPad2 session with a cartridge, as the program
// does when a game's card is double-clicked, and reports whether the game
// started by itself.
//
//	launchtest <appdir> <cartridge> <sign-in column 0-3 or -1> <max secs>
package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"time"

	"leapemu/emu"
	"leapemu/firmware"
)

func main() {
	dir, cart := os.Args[1], os.Args[2]
	var col int
	var limit float64
	fmt.Sscanf(os.Args[3], "%d", &col)
	fmt.Sscanf(os.Args[4], "%g", &limit)
	fw, err := firmware.LoadDir(dir + "/Firmware/LeapPad2")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	s, err := emu.Start(fw, emu.Options{
		StoragePath:     dir + "/Storage/LeapPad2/internal-storage.nand",
		LaunchCart:      true,
		SignInColumn:    col,
		CloseConnectNag: true,
	})
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	if cart != "-" {
		if err := s.InsertCart(cart); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	}
	s.SetTurbo(true)
	start := time.Now()
	seen := 0
	signed := false
	for time.Since(start) < time.Duration(limit*float64(time.Second)) {
		time.Sleep(500 * time.Millisecond)
		n := s.ConsoleCount()
		_ = n
		for _, l := range s.Console(400) {
			if cart == "-" && !signed && strings.Contains(l, "onLoadInit( _level0.mcContent.SignIn_mc )") {
				signed = true
				time.Sleep(2 * time.Second)
				s.Touch(367, 150, true)
				time.Sleep(200 * time.Millisecond)
				s.Touch(367, 150, false)
			}
			if shot := os.Getenv("HOME_SHOT"); shot != "" && (strings.Contains(l, "HomePickerState::Resume") || s.Uptime() > 60*time.Second) {
				time.Sleep(6 * time.Second)
				pix, w, h, _, _ := s.Frame()
				f, _ := os.Create(shot)
				png.Encode(f, &image.RGBA{Pix: pix, Stride: w * 4, Rect: image.Rect(0, 0, w, h)})
				f.Close()
				fmt.Println("home screen saved")
				s.Stop()
				os.Exit(0)
			}
			if strings.Contains(l, "LoadNewApp path = /LF/Cart") {
				fmt.Printf("game started after %.0f s of tablet time: %s\n", s.Uptime().Seconds(), strings.TrimSpace(l))
				s.Stop()
				os.Exit(0)
			}
		}
		if seen++; seen%20 == 0 {
			fmt.Printf("%.0f s...\n", s.Uptime().Seconds())
		}
	}
	fmt.Println("the game did not start")
	if os.Getenv("DUMP") != "" {
		for _, l := range s.Console(80) {
			fmt.Println("| " + l)
		}
	}
	s.Stop()
	os.Exit(2)
}
