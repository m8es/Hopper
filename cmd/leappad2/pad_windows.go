package main

import (
	"syscall"
	"time"
	"unsafe"

	"leapemu/ui"
)

// Game controllers through XInput (Xbox-style pads and anything that
// presents itself as one).

type xinputState struct {
	packet  uint32
	buttons uint16
	lt, rt  uint8
	lx, ly  int16
	rx, ry  int16
}

// startPad polls the first connected controller and feeds the interface;
// the other connected controllers are players 2 to 4.
// Without XInput on the system it does nothing.
func startPad() {
	var get, set *syscall.LazyProc
	for _, name := range []string{"xinput1_4.dll", "xinput1_3.dll", "xinput9_1_0.dll"} {
		dll := syscall.NewLazyDLL(name)
		if dll.Load() == nil {
			p := dll.NewProc("XInputGetState")
			if p.Find() == nil {
				get = p
				if q := dll.NewProc("XInputSetState"); q.Find() == nil {
					set = q
				}
				break
			}
		}
	}
	if get == nil {
		return
	}
	go func() {
		user := -1
		var vibL, vibR uint16 // what the first controller's motors were last told
		var others []int      // the other connected controllers: players 2, 3, 4
		var scanned time.Time
		for {
			if user < 0 {
				// Looking for a controller is slow on empty ports, so do it
				// only once a second.
				for i := 0; i < 4; i++ {
					var st xinputState
					if r, _, _ := get.Call(uintptr(i), uintptr(unsafe.Pointer(&st))); r == 0 {
						user = i
						break
					}
				}
				if user < 0 {
					app.PadState(ui.PadInput{})
					time.Sleep(time.Second)
					continue
				}
				others, scanned = nil, time.Time{}
			}
			var st xinputState
			if r, _, _ := get.Call(uintptr(user), uintptr(unsafe.Pointer(&st))); r != 0 {
				user = -1
				for k := range others {
					app.PlayerPadState(k+1, ui.PadInput{})
				}
				continue
			}
			app.PadState(ui.PadInput{Connected: true, Buttons: st.buttons, LT: st.lt, RT: st.rt, LX: st.lx, LY: st.ly, RX: st.rx, RY: st.ry})
			if set != nil {
				if l, r := app.Vibration(); l != vibL || r != vibR {
					vib := [2]uint16{l, r}
					set.Call(uintptr(user), uintptr(unsafe.Pointer(&vib)))
					vibL, vibR = l, r
				}
			}
			// the other ports, in port order, are players 2 to 4; which
			// are plugged in is looked at again every two seconds
			if time.Since(scanned) > 2*time.Second {
				scanned = time.Now()
				var now []int
				for i := 0; i < 4; i++ {
					if i == user {
						continue
					}
					var o xinputState
					if r, _, _ := get.Call(uintptr(i), uintptr(unsafe.Pointer(&o))); r == 0 {
						now = append(now, i)
					}
				}
				for k := len(now); k < len(others); k++ {
					app.PlayerPadState(k+1, ui.PadInput{})
				}
				others = now
			}
			for k, i := range others {
				var o xinputState
				if r, _, _ := get.Call(uintptr(i), uintptr(unsafe.Pointer(&o))); r != 0 {
					app.PlayerPadState(k+1, ui.PadInput{})
					scanned = time.Time{} // look again at once
					continue
				}
				app.PlayerPadState(k+1, ui.PadInput{Connected: true, Buttons: o.buttons, LT: o.lt, RT: o.rt, LX: o.lx, LY: o.ly, RX: o.rx, RY: o.ry})
			}
			time.Sleep(4 * time.Millisecond)
		}
	}()
}
