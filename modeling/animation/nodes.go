package animation

import (
	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/refutil"
	"github.com/EliCDavis/vector/vector3"
)

func init() {
	factory := &refutil.TypeFactory{}

	refutil.RegisterType[nodes.Struct[UniformFramesNode[vector3.Float64]]](factory)
	refutil.RegisterType[nodes.Struct[UniformFramesNode[quaternion.Quaternion]]](factory)

	refutil.RegisterType[nodes.Struct[FloatCurveNode]](factory)
	refutil.RegisterType[nodes.Struct[UniformCurveNode]](factory)
	refutil.RegisterType[nodes.Struct[SampleCurveNode]](factory)
	refutil.RegisterType[nodes.Struct[AngleAxisNode]](factory)
	refutil.RegisterType[nodes.Struct[VectorFramesNode]](factory)
	refutil.RegisterType[nodes.Struct[RotationKeysNode]](factory)
	refutil.RegisterType[nodes.Struct[VectorKeysNode]](factory)
	refutil.RegisterType[nodes.Struct[LayerNode]](factory)
	refutil.RegisterType[nodes.Struct[LayerRotationNode]](factory)
	refutil.RegisterType[nodes.Struct[ComposeNode]](factory)
	registry.Register(factory)
}

type UniformFramesNode[T any] struct {
	Data     nodes.Output[[]T]
	Duration nodes.Output[float64] `default:"1"`
}

func (node UniformFramesNode[T]) Description() string {
	return "Spreads values evenly across a duration as animation keyframes."
}

func (node UniformFramesNode[T]) Out(out *nodes.StructOutput[Frames[T]]) {
	out.Set(UniformFrames(
		nodes.TryGetOutputValue(out, node.Data, nil),
		nodes.GetOutputValue(out, node.Duration),
	))
}
