package emu

// flashSeat: in this build only the person plays a Flash game.
type flashSeat struct{}

func (c *flashCore) openSeat(storeDir string)                {}
func (c *flashCore) seated(events []FlashEvent) []FlashEvent { return events }
func (c *flashCore) reseat()                                 {}
func (c *flashCore) keepSeat()                               {}
