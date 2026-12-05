package mcs51

// State is everything a save state needs from the core: the registers,
// internal RAM and the interrupt nesting. Hooks and the bus are not part of it.
type State struct {
	PC        uint16
	IRAM      [256]byte
	SFR       [128]byte
	Cycles    uint64
	Insns     uint64
	InInt     uint8
	IntStack  [4]uint8
	IntDepth  int
	AfterRETI bool
	Idle      bool
}

// Capture returns the core's state.
func (c *CPU) Capture() State {
	return State{PC: c.PC, IRAM: c.IRAM, SFR: c.SFR, Cycles: c.Cycles, Insns: c.Insns,
		InInt: c.inInt, IntStack: c.intStack, IntDepth: c.intDepth, AfterRETI: c.afterRETI, Idle: c.Idle}
}

// Restore puts a captured state back, keeping the bus and hooks.
func (c *CPU) Restore(s State) {
	c.PC, c.IRAM, c.SFR, c.Cycles, c.Insns = s.PC, s.IRAM, s.SFR, s.Cycles, s.Insns
	c.inInt, c.intStack, c.intDepth, c.afterRETI, c.Idle = s.InInt, s.IntStack, s.IntDepth, s.AfterRETI, s.Idle
}
