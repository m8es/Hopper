package emu

import (
	"time"

	"leapemu/systems/ios"
)

// bikeSeat: in this build only the person rides a Smart Cycle game's bike.
type bikeSeat struct{}

// openSeat is called when the game starts.
func (c *iosCore) openSeat() {}

// seated is the bike for the next frame, which lasts dt.
func (c *iosCore) seated(me ios.Bike, dt time.Duration) ios.Bike { return me }
