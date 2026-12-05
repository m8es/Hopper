package ui

import "strings"

// toastLines breaks s into lines no wider than w (a single word may be).
func toastLines(f *Font, s string, w int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		t := word
		if line != "" {
			t = line + " " + word
		}
		if line != "" && f.Width(t) > w {
			lines = append(lines, line)
			line = word
		} else {
			line = t
		}
	}
	if line != "" || len(lines) == 0 {
		lines = append(lines, line)
	}
	return lines
}

// Toast shows a short message at the bottom of the window.
func (a *App) Toast(s string) { a.toast(s) }
