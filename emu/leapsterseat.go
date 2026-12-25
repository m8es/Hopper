package emu

import "leapemu/systems/leapster"

// leapsterSeat: in this build only the person works the Leapster's buttons
// and stylus.
type leapsterSeat struct{}

func (c *leapsterCore) openSeat() {}
func (c *leapsterCore) seated(buttons uint32, pen leapster.Pen) (uint32, leapster.Pen) {
	return buttons, pen
}
func (c *leapsterCore) reseat() {}
