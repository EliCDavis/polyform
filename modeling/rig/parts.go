package rig

import (
	"errors"
	"fmt"
	"math"

	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/math/sdf"
	"github.com/EliCDavis/polyform/modeling"
)

const chainPower = 4

type Part struct {
	Field sample.Vec3ToFloat
	Chain Joint
}

type PartsBinder struct {
	Parts         []Part
	Blend         float64
	MaxInfluences int
}

func (p PartsBinder) Bind(m modeling.Mesh, skeleton Joint) (modeling.Mesh, error) {
	if !m.HasFloat3Attribute(modeling.PositionAttribute) {
		return m, errors.New("mesh has no positions to bind")
	}
	if len(p.Parts) == 0 {
		return m, errors.New("binding by part needs at least one part")
	}

	joints, _ := skeleton.Flatten()
	deforms := skeleton.deforming()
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
	skin := make(Skin, positions.Len())
	shares := make([]float64, len(p.Parts))
	for v := range skin {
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
			shares[i] = sdf.Falloff(part.Field, p.Blend)(position)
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
			distances := make(jointDistances, len(partJoints[i]))
			for j, joint := range partJoints[i] {
				distances[j] = jointDistance{joint, joints[joint].boneDistance(position)}
			}
			for _, influence := range distances.influences(1e-9, chainPower).limit(len(distances)) {
				skin[v] = skin[v].add(influence.Joint, influence.Weight*share/total)
			}
		}
	}

	return skin.Write(m, p.MaxInfluences), nil
}
