// statetest saves a state in a running real-time session, lets the tablet
// run on, loads the state back and checks the tablet returned to that moment.
//
//	statetest <appdir> [cartridge file]
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"leapemu/emu"
	"leapemu/firmware"
)

func main() {
	dir := os.Args[1]
	fw, err := firmware.LoadDir(dir + "/Firmware/LeapPad2")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	s, err := emu.Start(fw, emu.Options{StoragePath: dir + "/Storage/LeapPad2/internal-storage.nand"})
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	cartDir := ""
	if len(os.Args) > 2 {
		cartDir = filepath.Dir(os.Args[2])
		if err := s.InsertCart(os.Args[2]); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	}
	for s.Stats().Virtual < 24*time.Second {
		time.Sleep(100 * time.Millisecond)
	}
	path := dir + "/Storage/LeapPad2/States/test.state"
	done := make(chan error, 1)
	t0 := time.Now()
	if !s.SaveState(path, "test", func(e error) { done <- e }) {
		fmt.Println("FAIL: could not save")
		os.Exit(1)
	}
	pause := time.Since(t0)
	at := s.Stats().Virtual
	if err := <-done; err != nil {
		fmt.Println("FAIL:", err)
		os.Exit(1)
	}
	fi, _ := os.Stat(path)
	fmt.Printf("saved at %.2fs: tablet held for %v, file written in %v, %d MB\n", at.Seconds(), pause.Round(time.Millisecond), time.Since(t0).Round(time.Millisecond), fi.Size()>>20)
	info, err := emu.ReadStateInfo(path)
	if err != nil || info.Version != "test" || len(info.Thumb) != info.ThumbW*info.ThumbH*4 {
		fmt.Println("FAIL: header", err)
		os.Exit(1)
	}
	time.Sleep(6 * time.Second)
	before := s.Stats().Virtual
	// a second state: only what changed since the first goes into the file
	path2 := dir + "/Storage/LeapPad2/States/test2.state"
	t1 := time.Now()
	s.SaveState(path2, "test", func(e error) { done <- e })
	if err := <-done; err != nil {
		fmt.Println("FAIL:", err)
		os.Exit(1)
	}
	fi2, _ := os.Stat(path2)
	bases, _ := filepath.Glob(dir + "/Storage/LeapPad2/States/base-*.nand")
	fmt.Printf("second state: %d MB in %v; %d base file(s)\n", fi2.Size()>>20, time.Since(t1).Round(time.Millisecond), len(bases))
	os.Remove(path2)
	t0 = time.Now()
	cart, err := s.LoadState(path, "test", cartDir)
	if err != nil {
		fmt.Println("FAIL:", err)
		os.Exit(1)
	}
	after := s.Stats().Virtual
	s.SetPaused(true)
	pix, _, _, _, _ := s.Frame()
	same := bytes.Equal(pix, info.Thumb)
	s.SetPaused(false)
	fmt.Printf("loaded in %v: tablet time %.2fs -> %.2fs, cartridge %q, picture matches the saved one: %v\n", time.Since(t0).Round(time.Millisecond), before.Seconds(), after.Seconds(), cart, same)
	time.Sleep(4 * time.Second)
	st := s.Stats()
	fmt.Printf("4 s later: tablet time %.2fs (running on: %v)\n", st.Virtual.Seconds(), st.Virtual > after+3*time.Second)
	s.Stop()
	os.Remove(path)
	if after > at || after < at-200*time.Millisecond || st.Virtual < after+3*time.Second {
		fmt.Println("FAIL")
		os.Exit(1)
	}
	fmt.Println("PASS")
}
