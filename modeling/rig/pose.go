package rig

import (
	"fmt"
	"math"

	"github.com/EliCDavis/polyform/math/mat"
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/math/trs"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/vector/vector3"
	"github.com/EliCDavis/vector/vector4"
)

func SampleRotation(rotations []quaternion.Quaternion, phase float64) quaternion.Quaternion {
	if len(rotations) == 0 {
		return quaternion.Identity()
	}
	at := math.Max(0, math.Min(1, phase)) * float64(len(rotations)-1)
	low := int(math.Floor(at))
	high := min(low+1, len(rotations)-1)
	t := at - float64(low)

	return quaternion.Slerp(rotations[low], rotations[high], t)
}

func PoseMatrices(skeleton Joint, clip Clip, phase float64) []mat.Matrix4x4 {
	joints, parents := skeleton.Flatten()
	locals := LocalMatrices(joints, parents)
	world := make([]mat.Matrix4x4, len(joints))
	skin := make([]mat.Matrix4x4, len(joints))
	for i, joint := range joints {
		world[i] = locals[i]
		if rotations, ok := joint.Track(clip); ok {
			turn := trs.New(vector3.Zero[float64](), SampleRotation(rotations, phase), vector3.One[float64]())
			world[i] = world[i].Multiply(turn.Matrix())
		}
		if parents[i] >= 0 {
			world[i] = world[parents[i]].Multiply(world[i])
		}
		skin[i] = world[i].Multiply(joint.Rest.Inverse())
	}
	return skin
}

func Pose(m modeling.Mesh, skeleton Joint, clip Clip, phase float64) (modeling.Mesh, error) {
	matrices := PoseMatrices(skeleton, clip, phase)
	if err := ValidateSkin(m, len(matrices)); err != nil {
		return m, fmt.Errorf("can't pose mesh: %w", err)
	}

	joints := m.Float4Attribute(modeling.JointAttribute)
	weights := m.Float4Attribute(modeling.WeightAttribute)
	blend := func(v int, point vector3.Float64, direction bool) vector3.Float64 {
		joint, weight := joints.At(v), weights.At(v)
		out := vector3.Zero[float64]()
		for i := range 4 {
			w := component(weight, i)
			if w == 0 {
				continue
			}
			matrix := matrices[int(component(joint, i))]
			moved := matrix.MulPosition(point)
			if direction {
				moved = moved.Sub(matrix.MulPosition(vector3.Zero[float64]()))
			}
			out = out.Add(moved.Scale(w))
		}
		return out
	}

	posed := m.ModifyFloat3Attribute(modeling.PositionAttribute, func(v int, p vector3.Float64) vector3.Float64 {
		return blend(v, p, false)
	})
	if !m.HasFloat3Attribute(modeling.NormalAttribute) {
		return posed, nil
	}
	return posed.ModifyFloat3Attribute(modeling.NormalAttribute, func(v int, n vector3.Float64) vector3.Float64 {
		return blend(v, n, true).Normalized()
	}), nil
}

func component(v vector4.Float64, i int) float64 {
	switch i {
	case 0:
		return v.X()
	case 1:
		return v.Y()
	case 2:
		return v.Z()
	}
	return v.W()
}
