package motion

import (
	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/refutil"
	"github.com/EliCDavis/vector/vector3"
)

func init() {
	factory := &refutil.TypeFactory{}

	refutil.RegisterType[nodes.Struct[BendNode]](factory)
	refutil.RegisterType[nodes.Struct[ReachNode]](factory)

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

type ReachNode struct {
	Skeleton  nodes.Output[rig.Joint]
	Clip      nodes.Output[rig.Clip]
	End       nodes.Output[rig.Joint]                               `description:"Chain whose first joint is placed, matched by name."`
	Positions nodes.Output[animation.Frames[vector3.Float64]]       `description:"Where End goes, in model space."`
	Rotations nodes.Output[animation.Frames[quaternion.Quaternion]] `description:"Turns of End from rest, about the model's axes."`
	Bend      nodes.Output[vector3.Float64]                         `description:"Way the middle joint points at rest, its own when unset."`
}

func (ReachNode) Description() string {
	return "Turns the two bones above a joint so it follows a path over a clip."
}

func (ReachNode) Keywords() []string {
	return []string{"inverse kinematics", "ik"}
}

func (n ReachNode) Out(out *nodes.StructOutput[rig.Joint]) {
	if n.Skeleton == nil {
		out.CaptureError(nodes.NilInputError{Input: n.Skeleton})
		return
	}
	skeleton := nodes.GetOutputValue(out, n.Skeleton)
	if n.Clip == nil || n.Positions == nil {
		out.Set(skeleton)
		return
	}
	if n.End == nil {
		out.CaptureError(nodes.NilInputError{Input: n.End})
		out.Set(skeleton)
		return
	}
	reached, err := Reach{
		End:       nodes.GetOutputValue(out, n.End),
		Positions: nodes.GetOutputValue(out, n.Positions),
		Rotations: nodes.TryGetOutputValue(out, n.Rotations, nil),
		Bend:      nodes.GetOutputValue(out, n.Bend),
	}.Apply(skeleton, nodes.GetOutputValue(out, n.Clip))
	out.CaptureError(err)
	out.Set(reached)
}
