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
	{BundleID: "DisneyDigitalBooks.PrincessandtheFrog", Name: "The Princess and the Frog (Disney Digital Books)", Versions: []string{"1.3"},
		Status: InProgress, Notes: "iPad. Menus and pages work, with story text in the book's own fonts and narration. Movies show as black; not yet played to the end."},
	{BundleID: "disneydigitalbooks.Cars2Storybookdeluxe", Name: "Cars 2 Storybook Deluxe (Disney Digital Books)", Versions: []string{"1.4"},
		Status: InProgress, Notes: "iPad. Intro, menus and pages work, with narration; needs a fast PC. Not yet played to the end."},
	{BundleID: "com.disneydigitalbooks.frozenstorytheater", Name: "Frozen Story Theater", Versions: []string{"1.5"},
		Status: InProgress, Notes: "iPad. Reaches its animated title screen with sound (on Windows); the screens after it are untested."},
	{BundleID: "com.disney.CinderellaStorybook", Name: "Cinderella Storybook", Versions: []string{"1.0"},
		Status: InProgress, Notes: "iPad. Licence screen, menus and the four Play On Your Own games (OpenGL ES 2) work with sound. The Second Screen storybook needs the film's audio through the microphone."},
	{BundleID: "DisneyDigitalBooks.DisneyClassicsCollection", Name: "Disney Classics Collection", Versions: []string{"1.3"},
		Status: InProgress, Notes: "iPad. The train menu and its cars (puzzles and more) open and answer touches; the books themselves are untested."},
	{BundleID: "DisneyDigitalBooks.WreckItRalphStorybookDeluxe", Name: "Wreck-It Ralph Storybook Deluxe", Versions: []string{"1.0"},
		Status: InProgress, Notes: "iPad, Unity. The title, the Read/Play menu, the story's opening page and the races work; steer by tilting (the tilt keys, or the tilt button with the stick). The rest of the story and the bake game are untested."},
	{BundleID: "DisneyDigitalBooks.PlanesFireRescue", Name: "Planes: Fire & Rescue", Versions: []string{"1.6"},
		Status: InProgress, Notes: "Menu, story pages and sound work. Tap outside the in-app purchase notice to close it; the activities are untested."},
	{BundleID: "DisneyDigitalBooks.TSShowtime", Name: "Toy Story: Showtime", Versions: nil,
		Status: NotWorking, Notes: "The app checks its own program and refuses to run from a decrypted copy."},
	{BundleID: "DisneyDigitalBooks.Lightningwashere", Name: "Cars: Lightning Was Here (Puzzle Book)", Versions: []string{"1.4"},
		Status: InProgress, Notes: "Starts and shows its pages; the puzzles are untested."},
	{BundleID: "DisneyDigitalBooks.theamazingspidermananoriginstory", Name: "The Amazing Spider-Man: An Origin Story", Versions: []string{"2.1"},
		Status: InProgress, Notes: "iPad, Unity. The intro and the story pages play in landscape with narration, and pages turn; the hidden-symbol hunt is untested."},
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
