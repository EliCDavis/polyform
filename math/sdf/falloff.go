package sdf

import (
	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/math/scalar"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/vector/vector3"
)

type FalloffNode struct {
	Field nodes.Output[sample.Vec3ToFloat]
	Width nodes.Output[float64]
}

func (FalloffNode) Description() string {
	return "1 inside a field, fading smoothly to 0 over Width outside it."
}

func (n FalloffNode) Out(out *nodes.StructOutput[sample.Vec3ToFloat]) {
	field := nodes.TryGetOutputValue(out, n.Field, nil)
	if field == nil || n.Width == nil {
		return
	}
	out.Set(Falloff(field, nodes.GetOutputValue(out, n.Width)))
}

func Falloff(field sample.Vec3ToFloat, width float64) sample.Vec3ToFloat {
	width = max(0, width)
	return func(p vector3.Float64) float64 {
		// Negated so that zero width gives 1 on the surface itself.
		return scalar.SmoothStep(-field(p), -width, 0)
	}
}
