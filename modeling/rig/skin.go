package rig

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/EliCDavis/polyform/math/mat"
	"github.com/EliCDavis/polyform/math/scalar"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/surface"
	"github.com/EliCDavis/vector/vector3"
	"github.com/EliCDavis/vector/vector4"
)

func firstVertexAtPosition(m modeling.Mesh) []int {
	positions := m.Float3Attribute(modeling.PositionAttribute)
	first := make([]int, positions.Len())
	seen := make(map[vector3.Float64]int)
	for v := range first {
		p := positions.At(v)
		if _, ok := seen[p]; !ok {
			seen[p] = v
		}
		first[v] = seen[p]
	}
	return first
}

const MaxInfluences = 4

type Influence struct {
	Joint  int
	Weight float64
}

type Influences []Influence

func (in Influences) add(joint int, weight float64) Influences {
	for i := range in {
		if in[i].Joint == joint {
			in[i].Weight += weight
			return in
		}
	}
	return append(in, Influence{Joint: joint, Weight: weight})
}

func (in Influences) limit(max int) Influences {
	max = min(MaxInfluences, max)
	if max < 1 {
		max = 1
	}
	kept := slices.Clone(in)
	sort.SliceStable(kept, func(a, b int) bool { return kept[a].Weight > kept[b].Weight })
	if len(kept) > max {
		kept = kept[:max]
	}

	total := 0.
	for _, influence := range kept {
		total += influence.Weight
	}
	if total <= 0 {
		return nil
	}
	for i := range kept {
		kept[i].Weight /= total
	}
	return kept
}

func (in Influences) move(p vector3.Float64, matrices []mat.Matrix4x4) vector3.Float64 {
	out := vector3.Zero[float64]()
	for _, influence := range in {
		out = out.Add(matrices[influence.Joint].MulPosition(p).Scale(influence.Weight))
	}
	return out
}

type Skin []Influences

func ReadSkin(m modeling.Mesh) (Skin, error) {
	if !m.HasFloat4Attribute(modeling.JointAttribute) || !m.HasFloat4Attribute(modeling.WeightAttribute) {
		return nil, errors.New("mesh has no skin weights")
	}
	joints := m.Float4Attribute(modeling.JointAttribute)
	weights := m.Float4Attribute(modeling.WeightAttribute)
	if joints.Len() != weights.Len() || m.HasFloat3Attribute(modeling.PositionAttribute) && joints.Len() != m.Float3Attribute(modeling.PositionAttribute).Len() {
		return nil, fmt.Errorf("skin attribute lengths do not match vertex count")
	}
	skin := make(Skin, joints.Len())
	for v := range skin {
		joint := joints.At(v)
		weight := weights.At(v)
		for i := range MaxInfluences {
			if weight.Component(i) > 0 {
				skin[v] = append(skin[v], Influence{Joint: int(joint.Component(i)), Weight: weight.Component(i)})
			}
		}
	}
	return skin, nil
}

func (s Skin) Write(m modeling.Mesh, max int) modeling.Mesh {
	joints := make([]vector4.Float64, len(s))
	weights := make([]vector4.Float64, len(s))
	for v, vertex := range s {
		var joint, weight [MaxInfluences]float64
		kept := vertex.limit(max)
		if len(kept) == 0 {
			weight[0] = 1
		}
		for i, influence := range kept {
			joint[i] = float64(influence.Joint)
			weight[i] = influence.Weight
		}
		joints[v] = vector4.FromArray(joint[:])
		weights[v] = vector4.FromArray(weight[:])
	}
	return m.
		SetFloat4Attribute(modeling.JointAttribute, joints).
		SetFloat4Attribute(modeling.WeightAttribute, weights)
}

func (s Skin) Validate(jointCount int) error {
	for v, vertex := range s {
		total := 0.
		for i, influence := range vertex {
			if influence.Joint < 0 || influence.Joint >= jointCount {
				return fmt.Errorf("vertex %d is weighted to joint %d, but the skeleton has %d joints", v, influence.Joint, jointCount)
			}
			for _, other := range vertex[:i] {
				if other.Joint == influence.Joint {
					return fmt.Errorf("vertex %d is weighted to joint %d twice", v, influence.Joint)
				}
			}
			total += influence.Weight
		}
		if math.Abs(total-1) > 1e-3 {
			return fmt.Errorf("vertex %d has weights that sum to %g", v, total)
		}
	}
	return nil
}

func (s Skin) Smooth(m modeling.Mesh, iterations int, amount float64) (Skin, error) {
	if m.Topology() != modeling.TriangleTopology {
		return s, errors.New("smoothing skin weights needs a triangle mesh")
	}
	amount = scalar.Clamp(amount, 0, 1)

	// Flat-shaded meshes and UV seams repeat a position, and those vertices must keep equal weights.
	groupOf := firstVertexAtPosition(m)
	if len(groupOf) != len(s) {
		return s, fmt.Errorf("skin has %d vertices, but the mesh has %d", len(s), len(groupOf))
	}
	weights := make([]map[int]float64, len(groupOf))
	for v, vertex := range s {
		if weights[groupOf[v]] != nil {
			continue
		}
		weights[groupOf[v]] = make(map[int]float64, len(vertex))
		for _, influence := range vertex {
			weights[groupOf[v]][influence.Joint] = influence.Weight
		}
	}

	neighbours := make([][]int, len(groupOf))
	indices := m.Indices()
	for t := 0; t+2 < indices.Len(); t += 3 {
		corners := vector3.New(groupOf[indices.At(t)], groupOf[indices.At(t+1)], groupOf[indices.At(t+2)])
		for range 3 {
			neighbours[corners.X()] = append(neighbours[corners.X()], corners.Y(), corners.Z())
			corners = corners.YZX()
		}
	}
	for g := range neighbours {
		slices.Sort(neighbours[g])
		neighbours[g] = slices.Compact(neighbours[g])
	}

	for range iterations {
		next := make([]map[int]float64, len(weights))
		for g, own := range weights {
			if len(neighbours[g]) == 0 {
				next[g] = own
				continue
			}
			blended := make(map[int]float64, len(own))
			for joint, weight := range own {
				blended[joint] = weight * (1 - amount)
			}
			share := amount / float64(len(neighbours[g]))
			for _, neighbour := range neighbours[g] {
				for joint, weight := range weights[neighbour] {
					blended[joint] += weight * share
				}
			}
			next[g] = blended
		}
		weights = next
	}

	smoothed := make(Skin, len(s))
	for v := range smoothed {
		group := weights[groupOf[v]]
		row := make(Influences, 0, len(group))
		for joint, weight := range group {
			row = append(row, Influence{Joint: joint, Weight: weight})
		}
		sort.Slice(row, func(a, b int) bool { return row[a].Joint < row[b].Joint })
		smoothed[v] = row
	}
	return smoothed, nil
}

func (s Skin) Transfer(source, destination modeling.Mesh, b surface.Binding) (modeling.Mesh, error) {
	if !destination.HasFloat3Attribute(modeling.PositionAttribute) || destination.Float3Attribute(modeling.PositionAttribute).Len() != b.Len() {
		return modeling.Mesh{}, fmt.Errorf("expected %d destination vertices", b.Len())
	}
	rows, err := surface.Interpolate(b, source, func(i int) Influences { return s[i] }, func(rows [3]Influences, w vector3.Float64) Influences {
		var result Influences
		for i, row := range rows {
			for _, inf := range row {
				if weight := inf.Weight * w.Component(i); weight > 0 {
					result = result.add(inf.Joint, weight)
				}
			}
		}
		return result
	})
	if err != nil {
		return modeling.Mesh{}, err
	}
	for i, row := range rows {
		if len(row) == 0 {
			return modeling.Mesh{}, fmt.Errorf("no skin influences for destination vertex %d", i)
		}
	}
	return Skin(rows).Write(destination, MaxInfluences), nil
}
