package emu

import (
	"bytes"
	"os"
	"path/filepath"

	"leapemu/systems/arcade"
)

// What an arcade game's AI player has learned is kept beside the board's
// NVRAM (game.ai), so that it plays better the next time.

// learner is an AI player that learns.
type learner interface {
	Lessons() []byte
	Learn([]byte) error
}

// newAI makes the game's AI player, with what it learned before, or nil.
// What the one now playing learned is kept first.
func (c *arcadeCore) newAI() arcade.AI {
	g, ok := c.g.(arcade.AIGame)
	if !ok {
		return nil
	}
	c.takeLessons()
	ai := g.NewAI()
	if l, ok := ai.(learner); ok {
		if len(c.lessons) == 0 && c.learn != "" {
			c.lessons, _ = os.ReadFile(c.learn)
			c.kept = c.lessons
		}
		if len(c.lessons) > 0 {
			l.Learn(c.lessons) // a file that can't be read teaches nothing
		}
	}
	return ai
}

// takeLessons notes what the AI player now playing has learned; the caller
// holds the lock.
func (c *arcadeCore) takeLessons() {
	if l, ok := c.ai.(learner); ok {
		c.lessons = l.Lessons()
	}
}

// keepLessons writes them down when there is anything new.
func (c *arcadeCore) keepLessons() {
	c.mu.Lock()
	c.takeLessons()
	b := c.lessons
	c.mu.Unlock()
	if len(b) == 0 || c.learn == "" || bytes.Equal(b, c.kept) {
		return
	}
	os.MkdirAll(filepath.Dir(c.learn), 0o755)
	if writeStateFile(c.learn, func(f *os.File) error { _, err := f.Write(b); return err }) == nil {
		c.kept = b
	}
}
