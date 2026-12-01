package emu

import (
	"fmt"
	"leapemu/firmware"
	"os"
	"runtime"
	"testing"
	"time"
)

func TestZZSoak(t *testing.T) {
	kind := os.Getenv("SOAK")
	if kind == "" {
		t.Skip()
	}
	var s *Session
	var err error
	switch kind {
	case "mobigo":
		s, err = StartMobiGo(false, "/home/claude/hopapp/Firmware/MobiGo", os.Getenv("SOAK_CART"), t.TempDir())
	case "mobigo2":
		s, err = StartMobiGo(true, "/home/claude/hopapp/Firmware/MobiGo2", os.Getenv("SOAK_CART"), t.TempDir())
	case "click":
		s, err = StartClick("/tmp/ck/clickstartbios.bin", "/tmp/ck/500-12731-a - learning carnival (uk).bin", "")
	case "didj":
		s, err = StartDidj("/mnt/user-data/uploads/Leapster Didj Files/Firmware", t.TempDir(), os.Getenv("SOAK_CART"))
	case "leappad2":
		fw, ferr := firmware.LoadDir("/tmp/appdir/Firmware/LeapPad2")
		if ferr != nil {
			t.Fatal(ferr)
		}
		s, err = Start(fw, Options{StoragePath: t.TempDir() + "/n.nand", LaunchCart: true})
	case "ixl":
		s, err = StartIXL("/tmp/devfiles/DeviceFiles", t.TempDir(), "", "")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	s.SetTurbo(true)
	buf := make([]byte, 1<<16)
	var m0, m1 runtime.MemStats
	wait := func(d time.Duration) {
		for s.Uptime() < d {
			time.Sleep(10 * time.Millisecond)
			s.PullAudio(buf)
			s.Frame()
		}
	}
	wait(time.Duration(soakFrom()) * time.Second)
	runtime.GC()
	runtime.ReadMemStats(&m0)
	w0 := time.Now()
	wait(time.Duration(soakFrom()+60) * time.Second)
	runtime.GC()
	runtime.ReadMemStats(&m1)
	t.Logf("%s: 60 emulated s in %.1f s; allocated %.1f MB (%d objects); heap %.1f -> %.1f MB",
		kind, time.Since(w0).Seconds(), float64(m1.TotalAlloc-m0.TotalAlloc)/1e6, m1.Mallocs-m0.Mallocs, float64(m0.HeapAlloc)/1e6, float64(m1.HeapAlloc)/1e6)
}

func soakFrom() int {
	n := 20
	if v := os.Getenv("SOAK_FROM"); v != "" {
		fmt.Sscan(v, &n)
	}
	return n
}
