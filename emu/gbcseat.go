package emu

// gbcSeat: in this build only the person works the Game Boy
// Color's buttons.
type gbcSeat struct{}

func (c *gbcCore) openSeat(storeDir string) {}
func (c *gbcCore) seated(me byte) byte      { return me }
func (c *gbcCore) reseat()                  {}
func (c *gbcCore) keepSeat()                {}
