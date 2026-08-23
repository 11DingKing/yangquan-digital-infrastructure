package geofence

import (
	"errors"
	"math"
	"sort"
	"sync"
)

type Point struct{ Lat, Lon float64 }
type Polygon struct {
	ID       string
	Vertices []Point
	Version  int
}
type Fence struct {
	mu       sync.RWMutex
	polygons map[string]Polygon
}

func New() *Fence { return &Fence{polygons: make(map[string]Polygon)} }
func (f *Fence) Put(p Polygon) error {
	if p.ID == "" || len(p.Vertices) < 3 {
		return errors.New("polygon requires id and three vertices")
	}
	for _, v := range p.Vertices {
		if math.Abs(v.Lat) > 90 || math.Abs(v.Lon) > 180 {
			return errors.New("coordinate outside range")
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if old, ok := f.polygons[p.ID]; ok && p.Version <= old.Version {
		return errors.New("polygon version conflict")
	}
	p.Vertices = append([]Point(nil), p.Vertices...)
	f.polygons[p.ID] = p
	return nil
}
func (f *Fence) Get(id string) (Polygon, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	p, ok := f.polygons[id]
	p.Vertices = append([]Point(nil), p.Vertices...)
	return p, ok
}
func (f *Fence) Contains(id string, p Point) bool {
	poly, ok := f.Get(id)
	if !ok {
		return false
	}
	inside := false
	for i, j := 0, len(poly.Vertices)-1; i < len(poly.Vertices); j, i = i, i+1 {
		a, b := poly.Vertices[i], poly.Vertices[j]
		cross := (a.Lon > p.Lon) != (b.Lon > p.Lon)
		if cross && p.Lat < (b.Lat-a.Lat)*(p.Lon-a.Lon)/(b.Lon-a.Lon)+a.Lat {
			inside = !inside
		}
	}
	return inside
}
func (f *Fence) IDs() []string {
	f.mu.RLock()
	defer f.mu.RUnlock()
	ids := make([]string, 0, len(f.polygons))
	for id := range f.polygons {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
