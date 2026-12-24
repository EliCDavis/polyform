package gltf

import (
	"fmt"

	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/morph"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/vector/vector3"
)

type MorphAnimationChannelNode struct {
	Model nodes.Output[*PolyformModel]
	Morph nodes.Output[morph.Target] `description:"Required when the model has more than one morph target."`
	Curve nodes.Output[animation.Curve]
}

func (MorphAnimationChannelNode) Description() string {
	return "Moves one of a model's morph targets along a curve of weights."
}

func (n MorphAnimationChannelNode) Out(out *nodes.StructOutput[PolyformAnimationChannel]) {
	out.Set(PolyformAnimationChannel{TargetPath: AnimationChannelTargetPath_WEIGHTS})
	if n.Model == nil || n.Curve == nil {
		return
	}
	model := nodes.GetOutputValue(out, n.Model)
	if model == nil {
		return
	}
	out.Set(PolyformAnimationChannel{Target: model, TargetPath: AnimationChannelTargetPath_WEIGHTS, Morph: -1})
	var target morph.Target
	switch {
	case n.Morph != nil:
		target = nodes.GetOutputValue(out, n.Morph)
	case len(model.MorphTargets) == 1:
		target = model.MorphTargets[0]
	default:
		out.CaptureError(fmt.Errorf("model %q has %d morph targets, wire the one to move", model.Name, len(model.MorphTargets)))
		return
	}
	channel, err := model.MorphChannel(target, nodes.GetOutputValue(out, n.Curve))
	if err != nil {
		out.CaptureError(err)
		return
	}
	out.Set(channel)
}

type PivotNode struct {
	Model    nodes.Output[*PolyformModel]
	Origin   nodes.Output[vector3.Float64]
	Rotation nodes.Output[quaternion.Quaternion]
	Scale    nodes.Output[vector3.Float64] `default:"1,1,1"`
	Name     nodes.Output[string]          `default:"Pivot"`
}

func (PivotNode) Description() string {
	return "Wraps a model in a parent that rotates and scales about Origin."
}

func (n PivotNode) Out(out *nodes.StructOutput[*PolyformModel]) {
	if n.Model == nil {
		return
	}
	out.Set(nodes.GetOutputValue(out, n.Model).Pivot(
		nodes.TryGetOutputValue(out, n.Name, "Pivot"),
		nodes.TryGetOutputValue(out, n.Origin, vector3.Zero[float64]()),
		nodes.TryGetOutputValue(out, n.Rotation, quaternion.Identity()),
		nodes.TryGetOutputValue(out, n.Scale, vector3.One[float64]()),
	))
}

type JoinAnimationsNode struct {
	Name         nodes.Output[string]
	Clips        []nodes.Output[PolyformAnimation]
	MergeWithRig nodes.Output[bool] `description:"Add the channels to the skeleton clip of the same name."`
}

func (JoinAnimationsNode) Description() string {
	return "Joins the channels of several animations into one."
}

func (n JoinAnimationsNode) Out(out *nodes.StructOutput[PolyformAnimation]) {
	if n.Name == nil {
		return
	}
	joined := PolyformAnimation{Name: nodes.GetOutputValue(out, n.Name), MergeWithRig: nodes.TryGetOutputValue(out, n.MergeWithRig, false)}
	a, err := joined.Join(nodes.GetOutputValues(out, n.Clips)...)
	out.CaptureError(err)
	out.Set(a)
}
