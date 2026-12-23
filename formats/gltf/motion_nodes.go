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
	return "Move one of a model's morph targets along a curve of weights."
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
	channel, err := MorphChannel(model, target, nodes.GetOutputValue(out, n.Curve))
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
	return "Wrap a model in an animatable local frame. Target the returned model directly with rotation and scale channels."
}

func (n PivotNode) Out(out *nodes.StructOutput[*PolyformModel]) {
	if n.Model == nil {
		return
	}
	out.Set(Pivot(
		nodes.TryGetOutputValue(out, n.Name, "Pivot"),
		nodes.GetOutputValue(out, n.Model),
		nodes.TryGetOutputValue(out, n.Origin, vector3.Zero[float64]()),
		nodes.TryGetOutputValue(out, n.Rotation, quaternion.Identity()),
		nodes.TryGetOutputValue(out, n.Scale, vector3.One[float64]()),
	))
}

type JoinAnimationsNode struct {
	Name         nodes.Output[string]
	Clips        []nodes.Output[PolyformAnimation]
	MergeWithRig nodes.Output[bool]
}

func (JoinAnimationsNode) Description() string {
	return "Join disjoint model channels without resampling. Resolve overlaps before joining."
}

func (n JoinAnimationsNode) Out(out *nodes.StructOutput[PolyformAnimation]) {
	if n.Name == nil {
		return
	}
	a, err := JoinAnimations(nodes.GetOutputValue(out, n.Name), nodes.GetOutputValues(out, n.Clips), nodes.TryGetOutputValue(out, n.MergeWithRig, false))
	out.CaptureError(err)
	out.Set(a)
}
