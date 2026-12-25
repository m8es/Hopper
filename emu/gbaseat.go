package emu

// gbaSeat: in this build only the person works the Game Boy
// Advance's buttons.
type gbaSeat struct{}

func (c *gbaCore) openSeat(storeDir string) {}
func (c *gbaCore) seated(me uint16) uint16  { return me }
func (c *gbaCore) reseat()                  {}
func (c *gbaCore) keepSeat()                {}
