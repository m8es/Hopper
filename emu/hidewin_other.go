//go:build !windows

package emu

import "os/exec"

func hideWindow(c *exec.Cmd) {}
