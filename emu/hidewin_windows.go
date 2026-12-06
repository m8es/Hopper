package emu

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps a helper program's console window from showing.
func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
