package ui

import (
	"fmt"
	"testing"
)

// Every page draws, and answers the pointer, at any window size and scale:
// from a sliver to 4K, without a panic.
func TestEveryPageEverySize(t *testing.T) {
	sizes := [][2]int{{1, 1}, {40, 30}, {160, 120}, {320, 700}, {640, 360}, {820, 600}, {1180, 740}, {1920, 1080}, {3840, 2160}}
	for _, sc := range []float64{1, 2.25} {
		a := NewApp(t.TempDir(), sc)
		for pg := pgLibrary; pg <= pgProblems; pg++ {
			for _, sz := range sizes {
				t.Run(fmt.Sprintf("x%.2f/page%d/%dx%d", sc, pg, sz[0], sz[1]), func(t *testing.T) {
					a.SetPage(pg)
					c := NewCanvas(sz[0], sz[1])
					a.Draw(c)
					for _, f := range [][2]float64{{0.1, 0.1}, {0.5, 0.5}, {0.9, 0.9}, {0.5, 0.95}} {
						a.MouseMove(int(f[0]*float64(sz[0])), int(f[1]*float64(sz[1])))
						a.Draw(c)
					}
					a.pgScroll[pg] = 1 << 20 // scrolled far past the end
					a.Draw(c)
					a.pgScroll[pg] = 0
				})
			}
		}
	}
}

// A page wrapped taller than the scrap canvas (a narrow window) still
// scrolls to its end once it has been drawn again.
func TestTallPageGrows(t *testing.T) {
	a := NewApp(t.TempDir(), 1)
	a.SetPage(pgControls)
	c := NewCanvas(320, 700)
	a.Draw(c)
	first := a.tallNeed
	for i := 0; i < 6; i++ {
		a.Draw(c)
	}
	if a.tall.H < first {
		t.Fatalf("scrap canvas %d, wanted at least %d", a.tall.H, first)
	}
	t.Logf("controls page at 320 wide: scrap %d px", a.tall.H)
}
