//go:build !amd64 || !(linux || windows)

package arm

import "time"

// No translator on this processor or system: the interpreter runs everything.

type jit struct{ guard uint32 }

func (j *jit) run(c *CPU, budget int) int { return 0 }

// EnableJIT does nothing here.
func (c *CPU) EnableJIT() bool { return false }

// JITInvalidate does nothing here.
func (c *CPU) JITInvalidate(lo, hi uint32) {}

// JITInvalidateLater does nothing here.
func (c *CPU) JITInvalidateLater(lo, hi uint32) {}

// JITStats is empty here.
func (c *CPU) JITStats() string { return "" }

// JITVerify does nothing here.
func (c *CPU) JITVerify(report func(string)) {}

// JITBailed is empty here.
func (c *CPU) JITBailed() map[uint32]int { return nil }

func (c *CPU) JITFault() string { return "" }

// JITKeepDenormals does nothing here.
func JITKeepDenormals(keep bool) {}

// JITWork: no translator here.
func (c *CPU) JITWork() (int, time.Duration) { return 0, 0 }

func (c *CPU) jitForget() {}

// JITBackground does nothing here.
func (c *CPU) JITBackground(on bool) {}

// JITBackgroundOn is false here.
func (c *CPU) JITBackgroundOn() bool { return false }

// JITBackgroundWork is nothing here.
func (c *CPU) JITBackgroundWork() (int, time.Duration) { return 0, 0 }

// JITThumb does nothing here.
func (c *CPU) JITThumb(on bool) {}

// JITThumbOn is false here.
func (c *CPU) JITThumbOn() bool { return false }

// JITThumbDefault has no effect here.
var JITThumbDefault = true

// EnableJITMMU is not available here.
func (c *CPU) EnableJITMMU() bool { return false }

// JITForget does nothing here.
func (c *CPU) JITForget() {}

func (c *CPU) jitCodeWrite(off, n uint32) {}
