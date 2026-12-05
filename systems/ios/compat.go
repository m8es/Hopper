package ios

// Status is how well an app runs.
type Status int

const (
	Unknown    Status = iota // not on the list: not tried, not expected to work
	NotWorking               // tried: stops before it can be used
	InProgress               // being worked on: starts, but isn't usable yet
	Playable                 // can be played from start to end
)

func (s Status) String() string {
	switch s {
	case Playable:
		return "Playable"
	case InProgress:
		return "In progress"
	case NotWorking:
		return "Not working"
	}
	return "Not on the list"
}

// Entry is one app on the compatibility list.
type Entry struct {
	BundleID string
	Name     string
	Versions []string // the versions checked; empty means any
	Status   Status
	Notes    string
}

// Compat is the compatibility list: the apps Hopper's iOS support has been
// tried with. iOS apps call on thousands of system functions, and each app
// uses a different set, so an app is only expected to work once it has
// been worked through here.
var Compat = []Entry{
	{
		BundleID: "DisneyDigitalBooks.PrincessandtheFrog",
		Name:     "The Princess and the Frog (Disney Digital Books)",
		Versions: []string{"1.3"},
		Status:   InProgress,
		Notes:    "iPad. Loads and starts running; its pages don't show yet.",
	},
	{
		BundleID: "disneydigitalbooks.Cars2Storybookdeluxe",
		Name:     "Cars 2 Storybook Deluxe (Disney Digital Books)",
		Versions: []string{"1.4"},
		Status:   InProgress,
		Notes:    "iPad. Built on the same book engine as The Princess and the Frog.",
	},
	{BundleID: "DisneyDigitalBooks.DisneyClassicsCollection", Name: "Disney Classics Collection", Versions: []string{"1.3"},
		Status: NotWorking, Notes: "Queued: not worked on yet (a newer book engine)."},
	{BundleID: "com.disney.CinderellaStorybook", Name: "Cinderella Storybook", Versions: []string{"1.0"},
		Status: NotWorking, Notes: "Queued: not worked on yet."},
	{BundleID: "com.disneydigitalbooks.frozenstorytheater", Name: "Frozen Story Theater", Versions: []string{"1.5"},
		Status: NotWorking, Notes: "Queued: not worked on yet."},
	{BundleID: "DisneyDigitalBooks.WreckItRalphStorybookDeluxe", Name: "Wreck-It Ralph Storybook Deluxe", Versions: []string{"1.0"},
		Status: NotWorking, Notes: "Queued: not worked on yet."},
	{BundleID: "DisneyDigitalBooks.PlanesFireRescue", Name: "Planes: Fire & Rescue", Versions: []string{"1.6"},
		Status: NotWorking, Notes: "Queued: not worked on yet."},
	{BundleID: "DisneyDigitalBooks.TSShowtime", Name: "Toy Story: Showtime",
		Status: NotWorking, Notes: "Queued: not worked on yet."},
	{BundleID: "DisneyDigitalBooks.Lightningwashere", Name: "Cars: Lightning Was Here (Puzzle Book)", Versions: []string{"1.4"},
		Status: NotWorking, Notes: "Queued: not worked on yet."},
	{BundleID: "DisneyDigitalBooks.theamazingspidermananoriginstory", Name: "The Amazing Spider-Man: An Origin Story", Versions: []string{"2.1"},
		Status: NotWorking, Notes: "Queued: not worked on yet."},
}

// Lookup finds an app on the list by bundle ID.
func Lookup(bundleID string) (Entry, bool) {
	for _, e := range Compat {
		if e.BundleID == bundleID {
			return e, true
		}
	}
	return Entry{BundleID: bundleID, Status: Unknown}, false
}
