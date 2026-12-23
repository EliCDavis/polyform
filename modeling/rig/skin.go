package rig

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/vector/vector3"
	"github.com/EliCDavis/vector/vector4"
)

const MaxInfluences = 4

type Influence struct {
	Joint  int
	Weight float64
}

func addInfluence(row []Influence, joint int, weight float64) []Influence {
	for i := range row {
		if row[i].Joint == joint {
			row[i].Weight += weight
			return row
		}
	}
	return append(row, Influence{Joint: joint, Weight: weight})
}

// Flat-shaded meshes and UV seams repeat a position, and those vertices must keep equal weights.
func firstAtPosition(m modeling.Mesh) []int {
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

func limit(influences []Influence, max int) []Influence {
	max = min(MaxInfluences, max)
	if max < 1 {
		max = 1
	}
	kept := slices.Clone(influences)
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

func WriteSkin(m modeling.Mesh, influences [][]Influence, max int) modeling.Mesh {
	joints := make([]vector4.Float64, len(influences))
	weights := make([]vector4.Float64, len(influences))
	for v, vertex := range influences {
		var joint, weight [4]float64
		kept := limit(vertex, max)
		if len(kept) == 0 {
			weight[0] = 1
		}
		for i, influence := range kept {
			joint[i] = float64(influence.Joint)
			weight[i] = influence.Weight
		}
		joints[v] = vector4.New(joint[0], joint[1], joint[2], joint[3])
		weights[v] = vector4.New(weight[0], weight[1], weight[2], weight[3])
	}
	return m.
		SetFloat4Attribute(modeling.JointAttribute, joints).
		SetFloat4Attribute(modeling.WeightAttribute, weights)
}

func ReadSkin(m modeling.Mesh) ([][]Influence, error) {
	if !m.HasFloat4Attribute(modeling.JointAttribute) || !m.HasFloat4Attribute(modeling.WeightAttribute) {
		return nil, errors.New("mesh has no skin weights")
	}
	joints := m.Float4Attribute(modeling.JointAttribute)
	weights := m.Float4Attribute(modeling.WeightAttribute)
	if joints.Len() != weights.Len() || m.HasFloat3Attribute(modeling.PositionAttribute) && joints.Len() != m.Float3Attribute(modeling.PositionAttribute).Len() {
		return nil, fmt.Errorf("skin attribute lengths do not match vertex count")
	}
	influences := make([][]Influence, joints.Len())
	for v := range influences {
		joint := joints.At(v)
		weight := weights.At(v)
		j := [4]float64{joint.X(), joint.Y(), joint.Z(), joint.W()}
		w := [4]float64{weight.X(), weight.Y(), weight.Z(), weight.W()}
		for i := range j {
			if w[i] > 0 {
				influences[v] = append(influences[v], Influence{Joint: int(j[i]), Weight: w[i]})
			}
		}
	}
	return influences, nil
}

func ValidateSkin(m modeling.Mesh, jointCount int) error {
	influences, err := ReadSkin(m)
	if err != nil {
		return err
	}
	for v, vertex := range influences {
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

func SmoothSkin(m modeling.Mesh, iterations int, amount float64) (modeling.Mesh, error) {
	influences, err := ReadSkin(m)
	if err != nil {
		return m, err
	}
	if m.Topology() != modeling.TriangleTopology {
		return m, errors.New("smoothing skin weights needs a triangle mesh")
	}
	amount = math.Max(0, math.Min(1, amount))

	groupOf := firstAtPosition(m)
	weights := make([]map[int]float64, len(groupOf))
	for v, vertex := range influences {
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
		tri := [3]int{groupOf[indices.At(t)], groupOf[indices.At(t+1)], groupOf[indices.At(t+2)]}
		for i := range tri {
			neighbours[tri[i]] = append(neighbours[tri[i]], tri[(i+1)%3], tri[(i+2)%3])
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

	for v := range influences {
		group := weights[groupOf[v]]
		influences[v] = influences[v][:0]
		for joint, weight := range group {
			influences[v] = append(influences[v], Influence{Joint: joint, Weight: weight})
		}
		sort.Slice(influences[v], func(a, b int) bool { return influences[v][a].Joint < influences[v][b].Joint })
	}
	return WriteSkin(m, influences, MaxInfluences), nil
}
