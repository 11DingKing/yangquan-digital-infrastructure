package forecast

import (
	"testing"
	"time"
)

func TestForecast(t *testing.T) {
	n := time.Now()
	in := []Point{{At: n, Units: 2}, {At: n.Add(-time.Hour), Units: 4}}
	out := Normalize(in)
	if !out[0].At.Before(out[1].At) || Average(in) != 3 || Peak(in).Units != 4 || Percentile(in, 1) != 4 {
		t.Fatal(out)
	}
}
func TestEmptyForecast(t *testing.T) {
	if Average(nil) != 0 || Peak(nil).Units != 0 || Percentile(nil, .5) != 0 {
		t.Fatal("empty")
	}
}
