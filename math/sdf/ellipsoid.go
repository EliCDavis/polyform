package sdf

import (
	"fmt"
	"math"

	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/vector/vector3"
)

func Ellipsoid(position, radii vector3.Float64) (sample.Vec3ToFloat, error) {
	radii = radii.Abs()
	deepest := -radii.MinComponent()
	if deepest == 0 {
		return nil, fmt.Errorf("radii %v collapse an axis, leaving no volume behind", radii)
	}

	return func(v vector3.Float64) float64 {
		scaled := v.Sub(position).DivByVector(radii)
		k1 := scaled.Length()
		k2 := scaled.DivByVector(radii).Length()
		if k2 == 0 {
			return deepest
		}
		// The estimate overshoots the true depth off the shortest axis.
		return math.Max(k1*(k1-1)/k2, deepest)
	}, nil
}

type EllipsoidNode struct {
	Position nodes.Output[vector3.Float64]
	Radii    nodes.Output[vector3.Float64] `description:"Half-extent along each axis." default:"0.5,0.5,0.5"`
}

func (cn EllipsoidNode) Description() string {
	return "Ellipsoid field centered on Position; distances are approximate away from the surface."
}

func (cn EllipsoidNode) Field(out *nodes.StructOutput[sample.Vec3ToFloat]) {
	field, err := Ellipsoid(
		nodes.GetOutputValue(out, cn.Position),
		nodes.GetOutputValue(out, cn.Radii),
	)
	if err != nil {
		out.CaptureError(err)
		return
	}
	out.Set(field)
}
