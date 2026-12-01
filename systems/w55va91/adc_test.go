package w55va91

import "testing"

func TestParseCalib(t *testing.T) {
	c := ParseCalib("85349 442 -4727020 265 71373 -990392 65536\x00")
	if c != [7]int64{85349, 442, -4727020, 265, 71373, -990392, 65536} {
		t.Fatal(c)
	}
}
