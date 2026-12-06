package emu

import (
	"path/filepath"
	"regexp"
	"strings"
)

// English names for the Beena's Japanese cartridges, keyed by the
// romanised title the dumps are usually named with (before "(Japan)").
var beenaTitles = map[string]string{
	"Anpanman no Waku Waku Game Oekaki":                                                              "Anpanman's Exciting Games and Drawing",
	"Anpanman o Sagase!":                                                                             "Find Anpanman!",
	"Beena Town e Youkoso":                                                                           "Welcome to Beena Town",
	"Cars 2 Racing Beena - Mezase! World Champion!":                                                  "Cars 2 Racing Beena: Go for World Champion!",
	"Chiiku Drill Oshare Majo Love and Berry - Moji Kazu Chie Asobi":                                 "Love and Berry Learning Drills: Letters, Numbers and Puzzles",
	"Chiiku Drill Pocket Monsters Diamond & Pearl - Moji Kazu Chie Asobi":                            "Pokemon Diamond & Pearl Learning Drills: Letters, Numbers and Puzzles",
	"Cinnamoroll - Cafe Cinnamon de o-Tetsudai":                                                      "Cinnamoroll: Helping Out at Cafe Cinnamon",
	"Cooking Beena-o-Ryouri Dekichatta!":                                                             "Cooking Beena: I Made It Myself!",
	"Disney Tanoshii Oekaki-o-Mise-ya-san o Tsukutchaou!":                                            "Disney Fun Drawing: Let's Make a Shop!",
	"Disney Tanoshii o-Benkyou Series-Mic de Kantan ABC":                                             "Disney Fun Learning: Easy ABC with the Microphone",
	"Doraemon Chinou Daikaihatsu! Waku Waku Game Land":                                               "Doraemon Brain Builder! Exciting Game Land",
	"Doraemon Tanoshii En Seikatsu Youchien Hoikuen":                                                 "Doraemon: Fun Days at Kindergarten",
	"Doraemon Tanoshiku o-Keiko Hiragana Katakana":                                                   "Doraemon: Fun Hiragana and Katakana Practice",
	"Engine Sentai Go-onger Mach de Oboeru! Aiueo!!":                                                 "Engine Sentai Go-onger: Learn A-I-U-E-O at Mach Speed!",
	"Futari wa Pretty Cure Max Heart":                                                                "Pretty Cure Max Heart",
	"Game ga Ippai Kikansha Thomas":                                                                  "Thomas the Tank Engine: Lots of Games",
	"Geneki Toudai-sei ga Tsukutta! 'Dekiru Ko ni Naru Seikatsu Shuukan Dragon Sakura Youji-hen":     "Dragon Zakura for Little Ones: Good Daily Habits (made by Tokyo University students)",
	"Go! Go! Advance Drive - Muttsu no Machine ni Chousen da!":                                       "Go! Go! Advance Drive: Take On Six Machines!",
	"GoGo Sentai Boukenger Kazu to Katachi o Oboeyou!":                                               "GoGo Sentai Boukenger: Learn Numbers and Shapes!",
	"Hello Kitty no Hiragana Katakana o-Namae Kaitemiyou!":                                           "Hello Kitty: Let's Write Our Names in Hiragana and Katakana!",
	"Issho ni Henshin Fresh Pretty Cure":                                                             "Fresh Pretty Cure: Transform Together",
	"Kazoku Minna no Nouryoku Trainer":                                                               "Brain Trainer for the Whole Family",
	"Kodai Ouja Kyouryuu King D-Kids Adventure Dino Slash! Kyouryuu Battle!!":                        "Dinosaur King D-Kids Adventure: Dino Slash! Dinosaur Battle!!",
	"Kouchuu Ouja Mushiking - Nebu-Hakase to Kazu Katachi ni Challenge!":                             "Mushiking: Numbers and Shapes Challenge with Dr. Nebu!",
	"Kouchuu Ouja Mushiking-Mori no Tami no Densetsu-Minna de Tanken! Kouchuu no Mori":               "Mushiking, Legend of the Forest People: Explore the Beetle Forest Together!",
	"Meet Bub - Bub to Eigo Tanken":                                                                  "Meet Bub: English Adventures with Bub",
	"Meitantei Conan - Kanzen Suiri! Kazu to Zukei no Nazo":                                          "Detective Conan: Solve the Mysteries of Numbers and Shapes!",
	"Narumiya Mezzo Piano Oshare & Lesson":                                                           "Mezzo Piano: Dress-Up and Lessons",
	"Nihongo de Asobo":                                                                               "Let's Play in Japanese",
	"Oden-kun - Oden Mura no Tanoshii Nakama-tachi":                                                  "Oden-kun: Fun Friends of Oden Village",
	"Omoiyari o Hagukumu Katarikake Ehon Miffy to Asobou Utaou":                                      "Miffy Read-Along Picture Book: Let's Play and Sing",
	"Oshare Majo Love and Berry - Cute ni Oshare":                                                    "Love and Berry: Cute Dress-Up",
	"Oshare ni Henshin HeartCatch PreCure!":                                                          "HeartCatch PreCure! Dress-Up Transformation",
	"Partner In TV! o-Uchi ni Wan-chan ga Yattekita":                                                 "Partner in TV! A Puppy Comes Home",
	"Pashah to Henshin Beauty Academy":                                                               "Snap and Transform: Beauty Academy",
	"Pocket Monsters Advanced Generation Pokemon Suuji Battle!!":                                     "Pokemon Advanced Generation: Pokemon Number Battle!!",
	"Pocket Monsters Best Wishes! Chinou Ikusei Pokemon Daiundoukai":                                 "Pokemon Black & White: Brain-Building Pokemon Sports Day",
	"Pocket Monsters Diamond & Pearl - Pokemon o Sagase! Meiro de Daibouken!":                        "Pokemon Diamond & Pearl: Find the Pokemon! Maze Adventure!",
	"Pocket Monsters Diamond & Pearl Pokemon o Sagase! Meiro de Daibouken!":                          "Pokemon Diamond & Pearl: Find the Pokemon! Maze Adventure!",
	"Point Gakushuu 10-masu Keisan":                                                                  "Point Learning: Ten-Square Arithmetic",
	"Point Gakushuu Tokei":                                                                           "Point Learning: Telling the Time",
	"Pururun! Shizuku-chan Asonde Tanoshiku Nouryoku Up":                                             "Pururun! Shizuku-chan: Play and Grow Smarter",
	"Samurai Sentai Shinkenger Battle ga Ippai! Iza Mairu!":                                          "Samurai Sentai Shinkenger: Lots of Battles! Here We Go!",
	"Shimajirou no Eigo Activity Ehon - ABC Park de Asobou!":                                         "Shimajiro's English Activity Book: Play in ABC Park!",
	"Shoku Iku Series 1 Soreike! Anpanman - Sukikirai Nai Ko Genki na Ko!":                           "Healthy Eating 1, Anpanman: No Fussy Eaters, Healthy Kids!",
	"Shooting Beena Toy Story 3 - Woody to Buzz no Daibouken!":                                       "Shooting Beena Toy Story 3: Woody and Buzz's Big Adventure!",
	"Soreike! Anpanman Card de Tanoshiku ABC":                                                        "Anpanman: Fun ABC with Cards",
	"Soreike! Anpanman Hajimete Kaketa yo! Oboeta yo! Hiragana Katakana - Gojuuon Board Kinou-tsuki": "Anpanman: I Can Write! I Learned! Hiragana and Katakana (with Syllable Board)",
	"Soreike! Anpanman o-Mise ga Ippai! TV de o-Ryouri Tsukutchao":                                   "Anpanman's Many Shops: Let's Cook on TV!",
	"Suite PreCure - Happy Oshare Harmony":                                                           "Suite PreCure: Happy Dress-Up Harmony",
	"Taiko no Tatsujin Ongaku Lesson":                                                                "Taiko no Tatsujin: Music Lessons",
	"Tensou Sentai Goseiger Super Battle Daishuugou!":                                                "Tensou Sentai Goseiger: Super Battle All-Stars!",
	"Tomica de Asobou!":                                                                              "Let's Play with Tomica!",
	"Yes! PreCure 5 - Asonde Oboeyou Hiragana":                                                       "Yes! PreCure 5: Play and Learn Hiragana",
	"Yes! PreCure 5 GoGo! - LoveLove Hiragana Lesson":                                                "Yes! PreCure 5 GoGo!: Lovely Hiragana Lessons",
}

var beenaTag = regexp.MustCompile(`\s*\((Japan|Rev [0-9]+|[^)]*)\)`)

// BeenaCartTitle is the English name of a Beena cartridge from its file
// name, keeping a revision tag ("(Rev 1002)"), or "" when unknown.
func BeenaCartTitle(path string) string {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	key := strings.TrimSpace(beenaTag.ReplaceAllString(base, ""))
	t, ok := beenaTitles[key]
	if !ok {
		return ""
	}
	if m := regexp.MustCompile(`\(Rev [0-9]+\)`).FindString(base); m != "" {
		t += " " + m
	}
	return t
}

// BeenaJapaneseTitle is the original (romanised Japanese) name of a Beena
// cartridge from its file name, keeping a revision tag, or "" when it is
// not a known cartridge.
func BeenaJapaneseTitle(path string) string {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	key := strings.TrimSpace(beenaTag.ReplaceAllString(base, ""))
	if _, ok := beenaTitles[key]; !ok {
		return ""
	}
	if m := regexp.MustCompile(`\(Rev [0-9]+\)`).FindString(base); m != "" {
		key += " " + m
	}
	return key
}
