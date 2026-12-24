package emu

import (
	"os"
	"path/filepath"
	"testing"

	"leapemu/systems/arcade"
)

// pupil is an AI player that learns a letter each time it is asked to play.
type pupil struct{ known []byte }

func (p *pupil) Input() arcade.Input  { p.known = append(p.known, 'x'); return arcade.Input{} }
func (p *pupil) Lessons() []byte      { return append([]byte(nil), p.known...) }
func (p *pupil) Learn(b []byte) error { p.known = append([]byte(nil), b...); return nil }

type pupilGame struct{ arcade.Game }

func (pupilGame) NewAI() arcade.AI { return &pupil{} }

// TestArcadeAILessons: what the AI player learned outlives a pause from
// playing and the session.
func TestArcadeAILessons(t *testing.T) {
	file := filepath.Join(t.TempDir(), "store", "game.ai")
	s := &Session{arcade: &arcadeCore{g: pupilGame{}, learn: file, hasAI: true}}
	if !s.ArcadeAI(true, true) {
		t.Fatal("the AI doesn't play")
	}
	s.arcade.ai.Input()
	s.ArcadeAI(true, false)
	s.ArcadeAI(true, true)
	s.arcade.ai.Input()
	s.arcade.keepLessons()
	if b, err := os.ReadFile(file); string(b) != "xx" {
		t.Fatalf("kept %q, not two lessons (%v)", b, err)
	}
	s = &Session{arcade: &arcadeCore{g: pupilGame{}, learn: file, hasAI: true}}
	s.ArcadeAI(true, true)
	if b := s.arcade.ai.(learner).Lessons(); string(b) != "xx" {
		t.Errorf("remembers %q the next time, not two lessons", b)
	}
	if (&Session{}).ArcadeAI(true, true) {
		t.Error("a console without an arcade board has an AI player")
	}
}
