package rig

import (
	"errors"
	"fmt"
	"math"

	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/modeling"
)

const chainPower = 4

type Part struct {
	Field sample.Vec3ToFloat
	Chain Joint
}

type PartsParams struct {
	Parts         []Part
	Blend         float64
	MaxInfluences int
}

func BindParts(m modeling.Mesh, skeleton Joint, p PartsParams) (modeling.Mesh, error) {
	if !m.HasFloat3Attribute(modeling.PositionAttribute) {
		return m, errors.New("mesh has no positions to bind")
	}
	if len(p.Parts) == 0 {
		return m, errors.New("binding by part needs at least one part")
	}

	joints, parents := skeleton.Flatten()
	deforms := deforming(joints, parents)
	byName := make(map[string]int, len(joints))
	for i, joint := range joints {
		byName[joint.Name] = i
	}

	partJoints := make([][]int, len(p.Parts))
	for i, part := range p.Parts {
		if part.Field == nil {
			return m, fmt.Errorf("part %d has no field", i)
		}
		chain, _ := part.Chain.Flatten()
		for _, joint := range chain {
			index, ok := byName[joint.Name]
			if !ok {
				return m, fmt.Errorf("part %d uses joint %q, which the skeleton does not have", i, joint.Name)
			}
			if deforms[index] {
				partJoints[i] = append(partJoints[i], index)
			}
		}
		if len(partJoints[i]) == 0 {
			return m, fmt.Errorf("part %d has no joints to weight", i)
		}
	}

	positions := m.Float3Attribute(modeling.PositionAttribute)
	influences := make([][]Influence, positions.Len())
	shares := make([]float64, len(p.Parts))
	for v := range influences {
		position := positions.At(v)

		nearest := 0
		nearestDistance := math.Inf(1)
		total := 0.
		for i, part := range p.Parts {
			distance := part.Field(position)
			if distance < nearestDistance {
				nearest = i
				nearestDistance = distance
			}
			shares[i] = 1
			if p.Blend > 0 {
				t := math.Max(0, math.Min(1, 1-distance/p.Blend))
				shares[i] = t * t * (3 - 2*t)
			} else if distance > 0 {
				shares[i] = 0
			}
			total += shares[i]
		}
		if total == 0 {
			shares[nearest] = 1
			total = 1
		}

		for i, share := range shares {
			if share == 0 {
				continue
			}
			distances := make([]float64, len(partJoints[i]))
			for j, joint := range partJoints[i] {
				distances[j] = boneDistance(joints[joint], position)
			}
			for _, influence := range limit(falloff(partJoints[i], distances, 1e-9, chainPower), len(distances)) {
				influence.Weight *= share / total
				influences[v] = append(influences[v], influence)
			}
		}
	}

	return WriteSkin(m, influences, p.MaxInfluences), nil
}
