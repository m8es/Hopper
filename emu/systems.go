package emu

// The systems Hopper knows about. The interface is built from this list, so
// adding a system means adding an entry here and a way to start it; nothing
// in the interface names a particular console.

// System describes one console.
type System struct {
	ID        string // short name used in settings and paths
	Name      string
	Folder    string // sub-folder of Firmware, Cartridges and Storage
	Screen    string // screen size, for display
	Chip      string
	Supported bool   // can be turned on today
	Note      string // one line on where support stands
	Rotate    int    // quarter turns that make its home screen upright
}

// Systems lists every console, supported ones first.
var Systems = []System{
	{ID: "leappad2", Name: "LeapPad2", Folder: "LeapPad2", Screen: "480 x 272", Chip: "Nexell NXP3200", Supported: true,
		Note: "Runs the tablet's own software: home screen, sound, cartridges.", Rotate: 3},
	{ID: "clickstart", Name: "ClickStart", Folder: "ClickStart", Screen: "320 x 240", Chip: "SunPlus SPG240", Supported: true,
		Note: "Runs the console's built-in software and cartridges with mouse, keyboard, profiles and save states. Speech and music are silent for now."},
	{ID: "leapstergs", Name: "LeapsterGS", Folder: "LeapsterGS", Screen: "320 x 240", Chip: "Nexell NXP3200",
		Note: "Same chip and firmware family as the LeapPad2. Planned next."},
	{ID: "leappadultra", Name: "LeapPad Ultra", Folder: "LeapPadUltra", Screen: "1024 x 600", Chip: "Nexell NXP4330",
		Note: "Newer chip family. Planned."},
}

// SystemByID finds a system; ok is false for an unknown ID.
func SystemByID(id string) (System, bool) {
	for _, s := range Systems {
		if s.ID == id {
			return s, true
		}
	}
	return System{}, false
}
