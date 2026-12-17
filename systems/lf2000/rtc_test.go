package lf2000

import "testing"

// The tablet's real-time clock follows the host's clock, and a time the
// system writes moves it by the same amount from then on.
func TestRTC(t *testing.T) {
	now := int64(1797500000)
	defer func(f func() int64) { hostSeconds = f }(hostSeconds)
	hostSeconds = func() int64 { return now }
	m := New()
	read := func() uint32 { return m.Read(IOBase+0x32404, 4) }
	if got := read(); got != uint32(now) {
		t.Fatalf("clock reads %d, want the host's %d", got, now)
	}
	m.Write(IOBase+0x32400, 4, 1199149260)
	if got := read(); got != 1199149260 {
		t.Fatalf("after setting, clock reads %d", got)
	}
	now += 90
	if got := read(); got != 1199149350 {
		t.Fatalf("90 s later the clock reads %d, want %d", got, 1199149350)
	}
}
