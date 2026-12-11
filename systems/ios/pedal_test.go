package ios

import "testing"

func TestPedalFraction(t *testing.T) {
	for p, want := range map[int]string{0: "0.00", 6: "0.40", 15: "1.00", 20: "1.83", 30: "3.50", 40: "3.50", -15: "-1.00", -30: "-3.50"} {
		if got := pedalFraction(p); got != want {
			t.Errorf("pedalFraction(%d) = %s, want %s", p, got, want)
		}
	}
}
