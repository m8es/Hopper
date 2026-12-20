package arc

// State is everything about the processor that a save state keeps.
type State struct {
	R                      [64]uint32
	PC, Status32           uint32
	LPStart, LPEnd         uint32
	Aux                    map[uint32]uint32
	IntBase, IRQLev        uint32
	Pending, Enabled       uint32
	Cycles, Bad            uint64
	Sleeping               bool
	Status32L1, Status32L2 uint32
	LV12                   uint32
	TCount, TCtrl, TLimit  [2]uint32
	Delay                  bool
	Target                 uint32
}

// SaveState takes the processor's state (between instructions).
func (c *CPU) SaveState() State {
	aux := make(map[uint32]uint32, len(c.Aux))
	for k, v := range c.Aux {
		aux[k] = v
	}
	return State{R: c.R, PC: c.PC, Status32: c.Status32, LPStart: c.LPStart, LPEnd: c.LPEnd,
		Aux: aux, IntBase: c.IntBase, IRQLev: c.IRQLev, Pending: c.Pending, Enabled: c.Enabled,
		Cycles: c.Cycles, Bad: c.Bad, Sleeping: c.Sleeping,
		Status32L1: c.status32L1, Status32L2: c.status32L2, LV12: c.lv12,
		TCount: c.tCount, TCtrl: c.tCtrl, TLimit: c.tLimit, Delay: c.delay, Target: c.target}
}

// LoadState puts back what SaveState took.
func (c *CPU) LoadState(s State) {
	c.R, c.PC, c.Status32, c.LPStart, c.LPEnd = s.R, s.PC, s.Status32, s.LPStart, s.LPEnd
	c.Aux = map[uint32]uint32{}
	for k, v := range s.Aux {
		c.Aux[k] = v
	}
	c.IntBase, c.IRQLev, c.Pending, c.Enabled = s.IntBase, s.IRQLev, s.Pending, s.Enabled
	c.Cycles, c.Bad, c.Sleeping = s.Cycles, s.Bad, s.Sleeping
	c.status32L1, c.status32L2, c.lv12 = s.Status32L1, s.Status32L2, s.LV12
	c.tCount, c.tCtrl, c.tLimit = s.TCount, s.TCtrl, s.TLimit
	c.delay, c.target = s.Delay, s.Target
	c.codeMem, c.codeBase = nil, 0
}
