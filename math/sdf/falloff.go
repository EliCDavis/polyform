package sdf

import (
	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/vector/vector3"
)

type FalloffNode struct {
	Field nodes.Output[sample.Vec3ToFloat]
	Width nodes.Output[float64]
}

func (FalloffNode) Description() string {
	return "Convert distance to a weight. One inside, smooth decay to zero over Width outside."
}

func (n FalloffNode) Out(out *nodes.StructOutput[sample.Vec3ToFloat]) {
	field := nodes.TryGetOutputValue(out, n.Field, nil)
	if field == nil || n.Width == nil {
		return
	}
	out.Set(Falloff(field, nodes.GetOutputValue(out, n.Width)))
}

func Falloff(field sample.Vec3ToFloat, width float64) sample.Vec3ToFloat {
	return func(p vector3.Float64) float64 {
		d := field(p)
		if d <= 0 {
			return 1
		}
		if d >= width {
			return 0
		}
		t := d / width
		return 1 - t*t*(3-2*t)
	}
}
