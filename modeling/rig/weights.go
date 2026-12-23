package rig

import (
	"fmt"
	"math"
	"slices"

	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/vector/vector3"
)

// SkinWeights holds an unpruned edit between the bind and glTF packing steps.
// Operations share immutable rows outside the edited region.
type SkinWeights struct {
	mesh modeling.Mesh
	root Joint
	rows [][]Influence
}

func EditSkin(m modeling.Mesh, root Joint) (SkinWeights, error) {
	if m.Topology() != modeling.TriangleTopology || !m.HasFloat3Attribute(modeling.PositionAttribute) {
		return SkinWeights{}, fmt.Errorf("skin editing needs indexed triangle positions")
	}
	n := m.Float3Attribute(modeling.PositionAttribute).Len()
	if !m.HasFloat4Attribute(modeling.JointAttribute) || !m.HasFloat4Attribute(modeling.WeightAttribute) ||
		m.Float4Attribute(modeling.JointAttribute).Len() != n || m.Float4Attribute(modeling.WeightAttribute).Len() != n {
		return SkinWeights{}, fmt.Errorf("expected a joint and weight tuple per position")
	}
	idx := m.Indices()
	if idx.Len()%3 != 0 {
		return SkinWeights{}, fmt.Errorf("incomplete skin triangle")
	}
	for i := 0; i < idx.Len(); i++ {
		if idx.At(i) < 0 || idx.At(i) >= n {
			return SkinWeights{}, fmt.Errorf("invalid skin index at %d", i)
		}
	}
	if err := ValidateSkin(m, root.Count()); err != nil {
		return SkinWeights{}, err
	}
	rows, err := ReadSkin(m)
	if err != nil {
		return SkinWeights{}, err
	}
	return SkinWeights{m, root, rows}, nil
}

// WeightRegion uses negative-inside fields. Fade extends outside Mask.
// Pins are fixed boundary samples. Disconnected components never exchange weights.
type WeightRegion struct {
	Mask, Pins   sample.Vec3ToFloat
	Fade, Amount float64
	Iterations   int
}

func coverage(d, fade float64) float64 {
	if d <= 0 {
		return 1
	}
	if d >= fade {
		return 0
	}
	t := d / fade
	return 1 - t*t*(3-2*t)
}

type link struct {
	index  int
	weight float64
}
type stencil struct {
	vertex    int
	rate      float64
	neighbors []link
}

func (s SkinWeights) region(r WeightRegion) ([]stencil, error) {
	if !(r.Amount >= 0 && r.Amount <= 1) || !(r.Fade >= 0) || r.Iterations < 0 {
		return nil, fmt.Errorf("expected amount in [0,1], nonnegative fade and iterations")
	}
	pos := s.mesh.Float3Attribute(modeling.PositionAttribute)
	active := make([]int, len(s.rows))
	var work []stencil
	for i := range active {
		p := pos.At(i)
		if r.Pins != nil && r.Pins(p) <= 0 {
			continue
		}
		k := 1.
		if r.Mask != nil {
			k = coverage(r.Mask(p), r.Fade)
		}
		if k > 0 {
			work = append(work, stencil{vertex: i, rate: k * r.Amount})
			active[i] = len(work)
		}
	}
	adj := make([][]int, len(work))
	indices := s.mesh.Indices()
	for t := 0; t+2 < indices.Len(); t += 3 {
		for j := range 3 {
			a := active[indices.At(t+j)] - 1
			if a >= 0 {
				adj[a] = append(adj[a], indices.At(t+(j+1)%3), indices.At(t+(j+2)%3))
			}
		}
	}
	for i, list := range adj {
		slices.Sort(list)
		v := work[i].vertex
		total := 0.
		for _, j := range slices.Compact(list) {
			if j == v {
				continue
			}
			w := 1 / max(1e-10, pos.At(v).Distance(pos.At(j)))
			work[i].neighbors = append(work[i].neighbors, link{j, w})
			total += w
		}
		for j := range work[i].neighbors {
			work[i].neighbors[j].weight /= total
		}
	}
	return work, nil
}

func relax(work []stencil, values []float64, steps int) {
	next := make([]float64, len(work))
	for range steps {
		for i, w := range work {
			avg := 0.
			for _, e := range w.neighbors {
				avg += values[e.index] * e.weight
			}
			next[i] = values[w.vertex]
			if len(w.neighbors) > 0 {
				next[i] += w.rate * (avg - next[i])
			}
		}
		for i, w := range work {
			values[w.vertex] = next[i]
		}
	}
}

// Diffuse relaxes each joint channel without discarding small influences.
func (s SkinWeights) Diffuse(r WeightRegion) (SkinWeights, error) {
	work, err := s.region(r)
	if err != nil {
		return s, err
	}
	if len(work) == 0 || r.Iterations == 0 || r.Amount == 0 {
		return s, nil
	}
	rows := slices.Clone(s.rows)
	channels := make([]bool, s.root.Count())
	mark := func(i int) {
		for _, a := range s.rows[i] {
			channels[a.Joint] = true
		}
	}
	for _, w := range work {
		rows[w.vertex] = nil
		mark(w.vertex)
		for _, e := range w.neighbors {
			mark(e.index)
		}
	}
	values := make([]float64, len(rows))
	for j, use := range channels {
		if !use {
			continue
		}
		clear(values)
		for i, row := range s.rows {
			for _, a := range row {
				if a.Joint == j {
					values[i] = a.Weight
				}
			}
		}
		relax(work, values, r.Iterations)
		for _, w := range work {
			i := w.vertex
			if values[i] > 0 {
				rows[i] = append(rows[i], Influence{j, values[i]})
			}
		}
	}
	s.rows = rows
	return s, nil
}

// Resolve selectors by name, since an attached chain's local indices differ
// from its indices in the complete skeleton. Group zero is the complement.
func (s SkinWeights) groups(chains []Joint) ([]int, map[string]int, error) {
	joints, _ := s.root.Flatten()
	names := make(map[string]int, len(joints))
	for i, j := range joints {
		if _, ok := names[j.Name]; ok {
			return nil, nil, fmt.Errorf("duplicate joint %q", j.Name)
		}
		names[j.Name] = i
	}
	groups := make([]int, len(joints))
	for g, chain := range chains {
		members, _ := chain.Flatten()
		for _, m := range members {
			j, ok := names[m.Name]
			if !ok {
				return nil, nil, fmt.Errorf("unknown joint %q", m.Name)
			}
			if groups[j] != 0 {
				return nil, nil, fmt.Errorf("overlapping groups at %q", m.Name)
			}
			groups[j] = g + 1
		}
	}
	return groups, names, nil
}

// DiffuseChain solves a single aggregate channel. Exclude is a hard zero
// boundary inside the edit mask. Support receives newly created complement
// weight on vertices formerly owned entirely by the selected chain.
func (s SkinWeights) DiffuseChain(chain Joint, support string, r WeightRegion, exclude sample.Vec3ToFloat) (SkinWeights, error) {
	group, names, err := s.groups([]Joint{chain})
	if err != nil {
		return s, err
	}
	fallback, ok := names[support]
	if !ok || group[fallback] != 0 {
		return s, fmt.Errorf("support %q must be a joint outside the chain", support)
	}
	work, err := s.region(r)
	if err != nil {
		return s, err
	}
	values := make([]float64, len(s.rows))
	pos := s.mesh.Float3Attribute(modeling.PositionAttribute)
	for i, row := range s.rows {
		for _, a := range row {
			if group[a.Joint] != 0 {
				values[i] += a.Weight
			}
		}
	}
	for i, w := range work {
		if exclude != nil && exclude(pos.At(w.vertex)) <= 0 {
			values[w.vertex] = 0
			work[i].rate = 0
		}
	}
	relax(work, values, r.Iterations)
	rows := slices.Clone(s.rows)
	for _, w := range work {
		i := w.vertex
		var totals [2]float64
		for _, a := range s.rows[i] {
			totals[group[a.Joint]] += a.Weight
		}
		v := min(1, max(0, values[i]))
		desired := [2]float64{1 - v, v}
		row := make([]Influence, 0, len(s.rows[i])+1)
		for _, a := range s.rows[i] {
			g := group[a.Joint]
			if desired[g] > 0 {
				row = append(row, Influence{a.Joint, desired[g] * a.Weight / totals[g]})
			}
		}
		for g, j := range [2]int{fallback, names[chain.Name]} {
			if totals[g] == 0 && desired[g] > 0 {
				row = append(row, Influence{j, desired[g]})
			}
		}
		rows[i] = row
	}
	s.rows = rows
	return s, nil
}

// Prune reserves one slot per present group, including the complement.
// Remaining slots go to the strongest remaining weights. Preserve each
// group's original mass when normalizing its survivors.
func (s SkinWeights) Prune(chains []Joint, slots int) (modeling.Mesh, error) {
	if slots < 1 || slots > MaxInfluences {
		return s.mesh, fmt.Errorf("expected 1 to %d influence slots", MaxInfluences)
	}
	groups, _, err := s.groups(chains)
	if err != nil {
		return s.mesh, err
	}
	rows := slices.Clone(s.rows)
	totals := make([]float64, len(chains)+1)
	kept := make([]float64, len(totals))
	for i, row := range s.rows {
		if len(row) <= slots {
			continue
		}
		clear(totals)
		clear(kept)
		sorted := slices.Clone(row)
		slices.SortStableFunc(sorted, func(a, b Influence) int {
			if a.Weight == b.Weight {
				return a.Joint - b.Joint
			}
			if a.Weight > b.Weight {
				return -1
			}
			return 1
		})
		var selected []Influence
		spare := sorted[:0]
		for _, a := range sorted {
			g := groups[a.Joint]
			totals[g] += a.Weight
			if kept[g] == 0 {
				selected = append(selected, a)
				kept[g] = a.Weight
			} else {
				spare = append(spare, a)
			}
		}
		if len(selected) > slots {
			return s.mesh, fmt.Errorf("vertex %d needs %d groups but has %d slots", i, len(selected), slots)
		}
		for _, a := range spare[:slots-len(selected)] {
			selected = append(selected, a)
			kept[groups[a.Joint]] += a.Weight
		}
		for j, a := range selected {
			g := groups[a.Joint]
			selected[j].Weight *= totals[g] / kept[g]
		}
		rows[i] = selected
	}
	return WriteSkin(s.mesh, rows, slots), nil
}

// Preview compares the packed deformation to the full working weights.
func (s SkinWeights) Preview(packed modeling.Mesh, clip Clip, phase, heatScale float64) (modeling.Mesh, error) {
	if !packed.HasFloat3Attribute(modeling.PositionAttribute) || packed.Float3Attribute(modeling.PositionAttribute).Len() != len(s.rows) || packed.AttributeLength() != len(s.rows) {
		return packed, fmt.Errorf("preview requires matching vertices")
	}
	rest := s.mesh.Float3Attribute(modeling.PositionAttribute)
	input := packed.Float3Attribute(modeling.PositionAttribute)
	for i := range s.rows {
		if rest.At(i) != input.At(i) {
			return packed, fmt.Errorf("preview bind position differs at vertex %d", i)
		}
	}
	posed, err := Pose(packed, s.root, clip, phase)
	if err != nil || heatScale <= 0 {
		return posed, err
	}
	matrices := PoseMatrices(s.root, clip, phase)
	moved := posed.Float3Attribute(modeling.PositionAttribute)
	colors := make([]vector3.Float64, len(s.rows))
	for i, row := range s.rows {
		p := vector3.Zero[float64]()
		for _, a := range row {
			p = p.Add(matrices[a.Joint].MulPosition(rest.At(i)).Scale(a.Weight))
		}
		t := math.Min(1, p.Distance(moved.At(i))/heatScale)
		colors[i] = vector3.New(t, .15*(1-t), 1-t)
	}
	return posed.SetFloat3Attribute(modeling.ColorAttribute, colors), nil
}
