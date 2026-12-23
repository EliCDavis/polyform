// Package benchmark compares deformations of a fixed indexed triangle mesh.
// The evaluator can use any rig or solver. Regions are sampled once at rest.
package benchmark

import (
	"fmt"
	"math"
	"slices"

	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/vector/vector3"
)

type Pose struct {
	Name      string
	Rotations map[string]quaternion.Quaternion
}

type Region struct {
	Name     string
	Contains func(vector3.Float64) bool
}

type Suite struct {
	Poses   []Pose
	Regions []Region
	// Edges at or below this length in model units are ignored.
	MinEdge float64
}

// Stats uses absolute fractional change in length (1 means 100%).
// RatioMin and RatioMax are posed length divided by rest length.
type Stats struct {
	Edges                        int
	P95, Max, RatioMin, RatioMax float64
	WorstEdge                    [2]int
}
type Result struct {
	Pose    string
	Regions map[string]Stats
}

type Evaluator func(Pose) (modeling.Mesh, error)

// Linear uses Polyform's ordinary skinning path. Existing clips are ignored.
// Copy the tree so evaluation never edits the input skeleton or its tracks.
func Linear(mesh modeling.Mesh, root rig.Joint) Evaluator {
	return func(p Pose) (modeling.Mesh, error) {
		clip := rig.Clip{Name: "benchmark", Duration: 1}
		remaining := len(p.Rotations)
		var bind func(rig.Joint) rig.Joint
		bind = func(j rig.Joint) rig.Joint {
			j.Motion = nil
			if q, ok := p.Rotations[j.Name]; ok {
				remaining--
				j.Motion = []rig.Track{{Clip: clip, Rotations: []quaternion.Quaternion{q}}}
			}
			j.Children = slices.Clone(j.Children)
			for i, c := range j.Children {
				j.Children[i] = bind(c)
			}
			return j
		}
		posed := bind(root)
		if remaining != 0 {
			return modeling.Mesh{}, fmt.Errorf("joint names do not match pose")
		}
		return rig.Pose(mesh, posed, clip, 0)
	}
}

type edge struct {
	ends   [2]int
	length float64
}

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// Run measures each undirected edge once. Both endpoints must belong to
// the region. The global region "all" is always included.
func (s Suite) Run(rest modeling.Mesh, evaluate Evaluator) ([]Result, error) {
	if evaluate == nil || len(s.Poses) == 0 || s.MinEdge < 0 || !finite(s.MinEdge) {
		return nil, fmt.Errorf("invalid suite or evaluator")
	}
	if rest.Topology() != modeling.TriangleTopology || !rest.HasFloat3Attribute(modeling.PositionAttribute) {
		return nil, fmt.Errorf("expected triangles with positions")
	}
	idx := rest.Indices()
	pos := rest.Float3Attribute(modeling.PositionAttribute)
	if idx.Len()%3 != 0 {
		return nil, fmt.Errorf("incomplete triangle")
	}
	seen := make(map[[2]int]bool)
	var edges []edge
	groups := map[string][]int{"all": nil}
	for t := 0; t < idx.Len(); t += 3 {
		for k := 0; k < 3; k++ {
			a, b := idx.At(t+k), idx.At(t+(k+1)%3)
			if a > b {
				a, b = b, a
			}
			if a < 0 || b >= pos.Len() {
				return nil, fmt.Errorf("invalid triangle index at %d", t)
			}
			pair := [2]int{a, b}
			if seen[pair] {
				continue
			}
			seen[pair] = true
			length := pos.At(a).Distance(pos.At(b))
			if !finite(length) {
				return nil, fmt.Errorf("nonfinite rest edge %v", pair)
			}
			if length <= s.MinEdge {
				continue
			}
			groups["all"] = append(groups["all"], len(edges))
			edges = append(edges, edge{pair, length})
		}
	}
	if len(edges) == 0 {
		return nil, fmt.Errorf("no usable edges")
	}
	for _, r := range s.Regions {
		if _, dup := groups[r.Name]; dup || r.Name == "" || r.Contains == nil {
			return nil, fmt.Errorf("invalid or duplicate region %q", r.Name)
		}
		inside := make([]bool, pos.Len())
		for i := range inside {
			inside[i] = r.Contains(pos.At(i))
		}
		var ids []int
		for i, e := range edges {
			if inside[e.ends[0]] && inside[e.ends[1]] {
				ids = append(ids, i)
			}
		}
		if len(ids) == 0 {
			return nil, fmt.Errorf("region %q has no usable edges", r.Name)
		}
		groups[r.Name] = ids
	}
	ratios := make([]float64, len(edges))
	changes := make([]float64, len(edges))
	names := map[string]bool{}
	var results []Result
	for _, p := range s.Poses {
		if p.Name == "" || names[p.Name] {
			return nil, fmt.Errorf("invalid or duplicate pose %q", p.Name)
		}
		names[p.Name] = true
		m, err := evaluate(p)
		if err != nil {
			return nil, fmt.Errorf("pose %q: %w", p.Name, err)
		}
		if m.Topology() != rest.Topology() || !m.HasFloat3Attribute(modeling.PositionAttribute) || m.Indices().Len() != idx.Len() {
			return nil, fmt.Errorf("pose %q changed mesh layout", p.Name)
		}
		mi := m.Indices()
		for i := 0; i < mi.Len(); i++ {
			if idx.At(i) != mi.At(i) {
				return nil, fmt.Errorf("pose %q changed topology", p.Name)
			}
		}
		pts := m.Float3Attribute(modeling.PositionAttribute)
		if pts.Len() != pos.Len() {
			return nil, fmt.Errorf("pose %q changed vertex count", p.Name)
		}
		for i, e := range edges {
			ratios[i] = pts.At(e.ends[0]).Distance(pts.At(e.ends[1])) / e.length
			if !finite(ratios[i]) {
				return nil, fmt.Errorf("pose %q nonfinite edge %v", p.Name, e.ends)
			}
		}
		result := Result{p.Name, make(map[string]Stats)}
		for name, ids := range groups {
			st := Stats{Edges: len(ids), RatioMin: math.Inf(1)}
			for k, i := range ids {
				ratio := ratios[i]
				st.RatioMin = min(st.RatioMin, ratio)
				st.RatioMax = max(st.RatioMax, ratio)
				changes[k] = math.Abs(ratio - 1)
				if k == 0 || changes[k] > st.Max {
					st.Max = changes[k]
					st.WorstEdge = edges[i].ends
				}
			}
			// Linear interpolation matches numpy.percentile's default.
			v := changes[:len(ids)]
			slices.Sort(v)
			x := .95 * float64(len(v)-1)
			lo := int(x)
			st.P95 = v[lo] + (v[min(lo+1, len(v)-1)]-v[lo])*(x-float64(lo))
			result.Regions[name] = st
		}
		results = append(results, result)
	}
	return results, nil
}
