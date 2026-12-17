package lf1000

import "testing"

// The Didj's and the Explorer's real-time clock follows the host's clock, and a time the
// system writes moves it by the same amount from then on.
func TestRTC(t *testing.T) {
	now := int64(1797500000)
	defer func(f func() int64) { hostSeconds = f }(hostSeconds)
	hostSeconds = func() int64 { return now }
	m := New()
	read := func() uint32 { return m.Read(IOBase+offRTC+4, 4) }
	if got := read(); got != uint32(now) {
		t.Fatalf("clock reads %d, want the host's %d", got, now)
	}
	m.Write(IOBase+offRTC, 4, 1199149260) // 1 Jan 2008, 01:01
	if got := read(); got != 1199149260 {
		t.Fatalf("after setting, clock reads %d", got)
	}
	now += 90
	if got := read(); got != 1199149350 {
		t.Fatalf("90 s later the clock reads %d, want %d", got, 1199149350)
	}
	// the Explorer's too (it read 0, 1970, until 17 Dec 2026)
	e := NewExplorer()
	if got := e.Read(IOBase+offRTC+4, 4); got != uint32(now) {
		t.Fatalf("Explorer clock reads %d, want the host's %d", got, now)
	}
}
