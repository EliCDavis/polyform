package motion

import (
	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/refutil"
	"github.com/EliCDavis/vector/vector3"
)

func init() {
	factory := &refutil.TypeFactory{}

	refutil.RegisterType[nodes.Struct[BendNode]](factory)

	registry.Register(factory)
}

type BendNode struct {
	Chain   nodes.Output[rig.Joint]
	Clip    nodes.Output[rig.Clip]
	Angle   nodes.Output[animation.Curve] `description:"Radians the whole chain bends over time."`
	Axis    nodes.Output[vector3.Float64] `description:"Each joint turns about this axis of its own frame." default:"0,1,0"`
	Falloff nodes.Output[float64]         `description:"-1 to 1, where along the chain the bend gathers."`
}

func (BendNode) Description() string {
	return "Bends a chain over a clip, following each joint's first child."
}

func (BendNode) Keywords() []string {
	return []string{"animate", "keyframe"}
}

func (n BendNode) Out(out *nodes.StructOutput[rig.Joint]) {
	if n.Chain == nil {
		out.CaptureError(nodes.NilInputError{Input: n.Chain})
		return
	}
	chain := nodes.GetOutputValue(out, n.Chain)
	if n.Clip == nil || n.Angle == nil {
		out.Set(chain)
		return
	}
	bent, err := Bend{
		Angle:   nodes.GetOutputValue(out, n.Angle),
		Axis:    nodes.GetOutputValue(out, n.Axis),
		Falloff: nodes.GetOutputValue(out, n.Falloff),
	}.Apply(chain, nodes.GetOutputValue(out, n.Clip))
	out.CaptureError(err)
	out.Set(bent)
}
