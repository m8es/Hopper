package emu

import "leapemu/systems/arcade"

// The AI Player: it takes the controls of an arcade game it knows.

// CanAIPlayer reports whether the AI Player knows the running game.
func (s *Session) CanAIPlayer() bool {
	return s.arcade != nil && arcade.CanAutoPlay(s.cartName)
}

// AIPlayer reports whether the AI Player is playing.
func (s *Session) AIPlayer() bool {
	if s.arcade == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, on := s.arcade.g.(*arcade.AutoPlayer)
	return on
}

// SetAIPlayer hands the controls to the AI Player, or back.
func (s *Session) SetAIPlayer(on bool) {
	if s.arcade == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.arcade
	p, playing := c.g.(*arcade.AutoPlayer)
	switch {
	case on && !playing:
		if p = arcade.AutoPlay(s.cartName, c.g); p != nil {
			c.g = p
		}
	case !on && playing:
		c.g = p.Board()
	}
}
