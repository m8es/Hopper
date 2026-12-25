package emu

// nesSeat: in this build only the person works an NES's controller.
type nesSeat struct{}

func (c *nesCore) openSeat(storeDir string) {}
func (c *nesCore) seated(me byte) byte      { return me }
func (c *nesCore) reseat()                  {}
func (c *nesCore) keepSeat()                {}
