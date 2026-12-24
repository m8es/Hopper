package emu

import "leapemu/systems/arcade"

// arcadeSeat: in this build only the person works an arcade game's
// controls.
type arcadeSeat struct{}

func (c *arcadeCore) openSeat(storeDir string)            {}
func (c *arcadeCore) seated(me arcade.Input) arcade.Input { return me }
func (c *arcadeCore) reseat()                             {}
func (c *arcadeCore) keepSeat()                           {}
