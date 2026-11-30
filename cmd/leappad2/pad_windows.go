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

// startPad polls the first connected controller and feeds the interface.
// Without XInput on the system it does nothing.
func startPad() {
	var get *syscall.LazyProc
	for _, name := range []string{"xinput1_4.dll", "xinput1_3.dll", "xinput9_1_0.dll"} {
		dll := syscall.NewLazyDLL(name)
		if dll.Load() == nil {
			p := dll.NewProc("XInputGetState")
			if p.Find() == nil {
				get = p
				break
			}
		}
	}
	if get == nil {
		return
	}
	go func() {
		user := -1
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
			}
			var st xinputState
			if r, _, _ := get.Call(uintptr(user), uintptr(unsafe.Pointer(&st))); r != 0 {
				user = -1
				continue
			}
			app.PadState(ui.PadInput{Connected: true, Buttons: st.buttons, LT: st.lt, RT: st.rt, LX: st.lx, LY: st.ly, RX: st.rx, RY: st.ry})
			time.Sleep(4 * time.Millisecond)
		}
	}()
}
