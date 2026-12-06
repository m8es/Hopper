package emu

import "testing"

func TestBeenaTitles(t *testing.T) {
	p := "/x/Beena Town e Youkoso (Japan) (Rev 1002).bin"
	if got := BeenaCartTitle(p); got != "Welcome to Beena Town (Rev 1002)" {
		t.Errorf("English: %q", got)
	}
	if got := BeenaJapaneseTitle(p); got != "Beena Town e Youkoso (Rev 1002)" {
		t.Errorf("Japanese: %q", got)
	}
	if BeenaJapaneseTitle("/x/Unknown (Japan).bin") != "" {
		t.Error("unknown cartridge has a title")
	}
}
