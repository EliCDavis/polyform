package rig

import (
	"fmt"
	"math"
	"slices"

	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/math/scalar"
	"github.com/EliCDavis/polyform/math/sdf"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/vector/vector3"
)

// Copies share rows, so replace a row rather than writing into it.
type SkinWeights struct {
	mesh modeling.Mesh
	root Joint
	rows Skin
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
	rows, err := ReadSkin(m)
	if err != nil {
		return SkinWeights{}, err
	}
	if err := rows.Validate(root.Count()); err != nil {
		return SkinWeights{}, err
	}
	return SkinWeights{m, root, rows}, nil
}

// Mask and Pins are negative inside.
type WeightRegion struct {
	Mask, Pins   sample.Vec3ToFloat
	Fade, Amount float64
	Iterations   int
}

type link struct {
	index  int
	weight float64
}
type stencil struct {
	vertex    int
	twins     []int
	rate      float64
	neighbors []link
}

type stencils []stencil

func (work stencils) shareWithTwins(rows Skin) {
	for _, w := range work {
		for _, twin := range w.twins {
			rows[twin] = rows[w.vertex]
		}
	}
}

func (work stencils) relax(values []float64, steps int) {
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

func (s SkinWeights) region(r WeightRegion) (stencils, error) {
	if !(r.Amount >= 0 && r.Amount <= 1) || !(r.Fade >= 0) || r.Iterations < 0 {
		return nil, fmt.Errorf("expected amount in [0,1], nonnegative fade and iterations")
	}
	pos := s.mesh.Float3Attribute(modeling.PositionAttribute)
	first := firstVertexAtPosition(s.mesh)
	mask := sdf.Falloff(r.Mask, r.Fade)
	active := make([]int, len(s.rows))
	var work stencils
	for i, f := range first {
		if f != i {
			if active[f] > 0 {
				w := &work[active[f]-1]
				w.twins = append(w.twins, i)
			}
			continue
		}
		p := pos.At(i)
		if r.Pins != nil && r.Pins(p) <= 0 {
			continue
		}
		k := 1.
		if r.Mask != nil {
			k = mask(p)
		}
		if k > 0 {
			work = append(work, stencil{vertex: i, rate: k * r.Amount})
			active[i] = len(work)
		}
	}
	adj := make([][]int, len(work))
	indices := s.mesh.Indices()
	for t := 0; t+2 < indices.Len(); t += 3 {
		corners := vector3.New(first[indices.At(t)], first[indices.At(t+1)], first[indices.At(t+2)])
		for range 3 {
			if a := active[corners.X()] - 1; a >= 0 {
				adj[a] = append(adj[a], corners.Y(), corners.Z())
			}
			corners = corners.YZX()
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

func (s SkinWeights) Paint(parts []Part, fade float64) (SkinWeights, error) {
	if fade < 0 || math.IsNaN(fade) || math.IsInf(fade, 0) {
		return s, fmt.Errorf("paint fade must be finite and nonnegative")
	}
	_, names, err := s.groups(nil)
	if err != nil {
		return s, err
	}
	targets := make([]int, len(parts))
	for i, p := range parts {
		j, ok := names[p.Chain.Name]
		if !ok || p.Field == nil {
			return s, fmt.Errorf("paint part %d needs a field and a known root joint, got %q", i, p.Chain.Name)
		}
		targets[i] = j
	}
	pos := s.mesh.Float3Attribute(modeling.PositionAttribute)
	out := s
	out.rows = slices.Clone(s.rows)
	shares := make([]float64, len(parts))
	for i, row := range s.rows {
		total := 0.
		for k, p := range parts {
			shares[k] = sdf.Falloff(p.Field, fade)(pos.At(i))
			total += shares[k]
		}
		if total == 0 {
			continue
		}
		if math.IsNaN(total) {
			return s, fmt.Errorf("invalid paint coverage at vertex %d", i)
		}
		next := make(Influences, 0, len(row)+len(parts))
		if total < 1 {
			for _, a := range row {
				next = append(next, Influence{a.Joint, a.Weight * (1 - total)})
			}
		}
		for k, share := range shares {
			if share == 0 {
				continue
			}
			next = next.add(targets[k], share/math.Max(1, total))
		}
		out.rows[i] = next
	}
	return out, nil
}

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
		work.relax(values, r.Iterations)
		for _, w := range work {
			i := w.vertex
			if values[i] > 0 {
				rows[i] = append(rows[i], Influence{j, values[i]})
			}
		}
	}
	work.shareWithTwins(rows)
	s.rows = rows
	return s, nil
}

// Matched by name: a chain's own joint indices differ from the skeleton's.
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
	work.relax(values, r.Iterations)
	rows := slices.Clone(s.rows)
	for _, w := range work {
		i := w.vertex
		var totals [2]float64
		for _, a := range s.rows[i] {
			totals[group[a.Joint]] += a.Weight
		}
		v := scalar.Clamp(values[i], 0, 1)
		desired := [2]float64{1 - v, v}
		row := make(Influences, 0, len(s.rows[i])+1)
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
	work.shareWithTwins(rows)
	s.rows = rows
	return s, nil
}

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
		var selected Influences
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
	return rows.Write(s.mesh, slots), nil
}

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
	posed, err := s.root.Pose(packed, clip, phase)
	if err != nil || heatScale <= 0 {
		return posed, err
	}
	matrices := s.root.PoseMatrices(clip, phase)
	moved := posed.Float3Attribute(modeling.PositionAttribute)
	colors := make([]vector3.Float64, len(s.rows))
	for i, row := range s.rows {
		t := math.Min(1, row.move(rest.At(i), matrices).Distance(moved.At(i))/heatScale)
		colors[i] = vector3.New(t, .15*(1-t), 1-t)
	}
	return posed.SetFloat3Attribute(modeling.ColorAttribute, colors), nil
}
