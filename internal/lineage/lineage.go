package lineage

import (
	"errors"
	"fmt"
	"sort"
	"sync"
)

type Edge struct {
	From, To, Relation string
	Version            int
}
type Graph struct {
	mu    sync.RWMutex
	edges map[string]map[string]Edge
}

func New() *Graph { return &Graph{edges: make(map[string]map[string]Edge)} }
func (g *Graph) Link(e Edge) error {
	if e.From == "" || e.To == "" || e.From == e.To || e.Relation == "" {
		return errors.New("invalid lineage edge")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.edges[e.From] == nil {
		g.edges[e.From] = make(map[string]Edge)
	}
	old, existed := g.edges[e.From][e.To]
	g.edges[e.From][e.To] = e
	if g.reachesLocked(e.To, e.From, map[string]bool{}) {
		return fmt.Errorf("lineage cycle")
	}
	if existed && e.Version <= old.Version {
		return errors.New("stale lineage edge")
	}
	return nil
}
func (g *Graph) Unlink(from, to string, version int) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	targets := g.edges[from]
	if targets == nil {
		return errors.New("edge missing")
	}
	old, ok := targets[to]
	if !ok {
		return errors.New("edge missing")
	}
	if old.Version != version {
		return errors.New("version conflict")
	}
	delete(targets, to)
	return nil
}
func (g *Graph) Downstream(id string) []Edge {
	g.mu.RLock()
	defer g.mu.RUnlock()
	out := []Edge{}
	seen := map[string]bool{}
	var visit func(string)
	visit = func(node string) {
		for to, e := range g.edges[node] {
			if seen[to] {
				continue
			}
			seen[to] = true
			out = append(out, e)
			visit(to)
		}
	}
	visit(id)
	sort.Slice(out, func(i, j int) bool { return out[i].To < out[j].To })
	return out
}
func (g *Graph) reachesLocked(from, to string, seen map[string]bool) bool {
	if from == to {
		return true
	}
	if seen[from] {
		return false
	}
	seen[from] = true
	for next := range g.edges[from] {
		if g.reachesLocked(next, to, seen) {
			return true
		}
	}
	return false
}
