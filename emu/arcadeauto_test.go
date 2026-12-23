package emu

import (
	"testing"

	"leapemu/systems/arcade"
)

// stubBoard is an arcade game the AI Player has no hands for.
type stubBoard struct{ arcade.Game }

// TestAIPlayerUnknownGame: the switch does nothing in other games.
func TestAIPlayerUnknownGame(t *testing.T) {
	s := &Session{}
	s.SetAIPlayer(true)
	if s.CanAIPlayer() || s.AIPlayer() {
		t.Error("a console without an arcade board has an AI Player")
	}
	s = &Session{arcade: &arcadeCore{g: stubBoard{}}, cartName: "Pac-Man"}
	s.SetAIPlayer(true)
	if s.CanAIPlayer() || s.AIPlayer() {
		t.Error("the AI Player took a game it doesn't know")
	}
}
