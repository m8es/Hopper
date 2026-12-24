package emu

// snesSeat: in this build only the person works a Super Nintendo's
// controller.
type snesSeat struct{}

func (c *snesCore) openSeat(storeDir string) {}
func (c *snesCore) seated(me uint16) uint16  { return me }
func (c *snesCore) reseat()                  {}
func (c *snesCore) keepSeat()                {}
