package emu

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps a helper program's console window from showing, and
// runs it at below-normal priority so the game it works for stays smooth.
func hideWindow(c *exec.Cmd) {
	const createNoWindow, belowNormal = 0x08000000, 0x00004000
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | belowNormal}
}
