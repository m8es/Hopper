package ios

import "strings"

// VTech's InnoTab apps for Android: the Learning Lodge titles built for the
// InnoTab MAX (an Android tablet), packages com.vtech.innotab.title.*.
// They are native activities (nativeactivity.go) running VTech's InnoTab
// layer (libUnitab) with the game's own library.

// IsInnoTabApp reports whether the app is one of VTech's InnoTab apps.
func (a *AndroidApp) IsInnoTabApp() bool {
	return strings.HasPrefix(a.Package, "com.vtech.innotab.")
}

// innoTabTitles are the titles' names by their number in the package name
// (their own labels are resource references). Titles the app never names
// are described in brackets.
var innoTabTitles = map[string]string{
	"m57_126800_000_002": "Sentence Puzzle",
	"m57_126800_000_003": "Cab Tab",
	"m57_126800_000_006": "Word Hunter",
	"m57_126800_000_009": "Roll Bird Roll",
	"m57_126800_000_010": "Letter Pooch",
	"m57_126800_000_011": "InnoTab 011 (space monster music)",
	"m57_126800_000_012": "Scoot the Robot",
	"m57_126800_000_014": "Animal 360",
	"m57_126800_000_022": "Costume Photo",
	"m57_126800_000_024": "Sew & Design Studio",
	"m57_126800_000_034": "Waiter Dash",
	"m57_126800_000_035": "Meow Run",
	"m57_126800_000_037": "Galaxy Spell",
	"m57_126800_000_038": "Pinball Letters",
	"m57_126800_000_040": "Ice Escape",
	"m57_126800_000_055": "Toy Story 3",
	"m57_126800_000_126": "The Best Pet Vet",
	"m57_126800_000_133": "Let's Jam",
	"m57_126800_000_138": "InnoTab 138 (photo album)",
	"m57_126800_000_142": "Photo Studio Deluxe",
	"m57_126800_000_237": "Project STEAM: Alien Rescue",
	"m57_126800_000_303": "Flipsies: Surf and Spell with Sandy",
	"m57_126800_200_045": "Movie Maker",
	"MMB_A":              "My Magic Beanstalk",
	// VTech's MobiGo-branded Android titles (their label is "MobiGoApp")
	"m57_126800_300_039": "MobiGo 039 (science: Let's Start)",
	"m57_126800_300_040": "MobiGo 040 (memory: monster blocks)",
	"m57_126800_300_050": "MobiGo 050 (vegetable garden)",
	"m57_126800_300_054": "Teddy Tower",
	"m57_126800_300_063": "MobiGo 063 (puppy and kitten)",
	"m57_126800_300_069": "MobiGo 069 (space rocks)",
	"m57_126800_300_076": "MobiGo 076 (ducks, Spanish)",
	"m57_126800_300_077": "MobiGo 077 (spelling, Spanish)",
	"m57_126800_300_079": "MobiGo 079 (picture puzzle, Spanish)",
	"m57_126800_300_081": "MobiGo 081 (balloon numbers, Spanish)",
	"m57_126800_300_083": "MobiGo 083 (dress-up jobs, Spanish)",
	"m58_126800_500_009": "Eco-Explorers In Africa",
	"m58_126800_500_021": "The Ugly Duckling",
	"m58_126800_500_032": "Jack and the Beanstalk",
	"m58_126800_500_038": "The Emperor's New Clothes",
}

// innoTabPortrait are titles drawn for holding the tablet upright that turn
// their pictures themselves (their own display transform) rather than
// through PPU_setScreenRotation: the quarter turns that make them upright.
var innoTabPortrait = map[string]int{
	"m57_126800_000_022": 3, // Costume Photo
}

// innoTabTurns is the quarter turns an InnoTab title always needs.
func (a *AndroidApp) innoTabTurns() int {
	return innoTabPortrait[a.Package[strings.LastIndexByte(a.Package, '.')+1:]]
}

// innoTabInfo fills in an InnoTab app's title and kind (m58 titles are
// e-books).
func innoTabInfo(info *LeapFrogAppInfo) {
	id := info.Package[strings.LastIndexByte(info.Package, '.')+1:]
	if t := innoTabTitles[id]; t != "" {
		info.Title = t
	} else {
		info.Title = id
	}
	info.Kind = "game"
	if strings.HasPrefix(id, "m58_") {
		info.Kind = "ebook"
	}
}

func init() {
	// the activity was started without a command (its launcher passes
	// none): getCommandArguments answers null
	javaMethods["*.getCommandArguments()[Ljava/lang/String;"] = func(c *jcall) uint64 { return 0 }
}
