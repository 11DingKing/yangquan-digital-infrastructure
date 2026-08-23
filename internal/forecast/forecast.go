package forecast

import (
	"math"
	"sort"
	"time"
)

type Point struct {
	At    time.Time
	Units float64
}
type Window struct {
	From, To time.Time
	Points   []Point
}

func Normalize(points []Point) []Point {
	out := append([]Point(nil), points...)
	sort.Slice(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}
func Average(points []Point) float64 {
	if len(points) == 0 {
		return 0
	}
	var sum float64
	for _, p := range points {
		sum += p.Units
	}
	return sum / float64(len(points))
}
func Peak(points []Point) Point {
	var best Point
	for _, p := range points {
		if p.Units > best.Units {
			best = p
		}
	}
	return best
}
func Percentile(points []Point, p float64) float64 {
	if len(points) == 0 {
		return 0
	}
	v := Normalize(points)
	sort.Slice(v, func(i, j int) bool { return v[i].Units < v[j].Units })
	if p < 0 {
		p = 0
	}
	if p > 1 {
		p = 1
	}
	idx := int(math.Round(float64(len(v)-1) * p))
	return v[idx].Units
}
