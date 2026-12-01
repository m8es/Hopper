// rewindtest runs a MobiGo or ClickStart session, rewinds it and checks the
// console really went back.
//
//	rewindtest mobigo2 <firmware dir> [cartridge]
//	rewindtest click <bios> [cartridge]
package main

import (
	"bytes"
	"fmt"
	"os"
	"time"

	"leapemu/emu"
)

func main() {
	var s *emu.Session
	var err error
	cart := ""
	if len(os.Args) > 3 {
		cart = os.Args[3]
	}
	if os.Args[1] == "click" {
		s, err = emu.StartClick(os.Args[2], cart, "")
	} else {
		s, err = emu.StartMobiGo(true, os.Args[2], cart, "")
	}
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	s.SetRewindEnabled(true)
	s.SetTurbo(true)
	shots := map[int][]byte{}
	for sec := 1; sec <= 30; sec++ {
		for s.Uptime() < time.Duration(sec)*time.Second {
			time.Sleep(5 * time.Millisecond)
		}
		pix, _, _, _, _ := s.Frame()
		shots[sec] = append([]byte(nil), pix...)
	}
	s.SetTurbo(false)
	left, _ := s.RewindLeft()
	fmt.Printf("after %.1f s: %.1f s can be gone back; speed %.0f%%\n", s.Uptime().Seconds(), left, s.Speed()*100)
	s.SetRewind(true)
	time.Sleep(1200 * time.Millisecond) // about 6 s backwards
	s.SetRewind(false)
	s.SetPaused(true)
	time.Sleep(100 * time.Millisecond)
	left2, _ := s.RewindLeft()
	pix, _, _, _, _ := s.Frame()
	match := -1
	for sec, p := range shots {
		if bytes.Equal(p, pix) && sec > match {
			match = sec
		}
	}
	fmt.Printf("after rewinding: %.1f s left; picture equals the one seen at second %d\n", left2, match)
	s.SetPaused(false)
	time.Sleep(2 * time.Second)
	left3, _ := s.RewindLeft()
	fmt.Printf("running on: %.1f s can be gone back, speed %.0f%%\n", left3, s.Speed()*100)
	s.Stop()
	if left < 5 || left2 >= left-3 || left3 <= left2 {
		fmt.Println("FAIL")
		os.Exit(1)
	}
	fmt.Println("PASS")
}
