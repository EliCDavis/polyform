package animation

import (
	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/EliCDavis/polyform/modeling"
	motion "github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/refutil"
	"github.com/EliCDavis/vector/vector3"
)

func init() {
	factory := &refutil.TypeFactory{}

	refutil.RegisterType[nodes.Struct[ClipNode]](factory)
	refutil.RegisterType[nodes.Struct[AnimateChainNode]](factory)
	refutil.RegisterType[nodes.Struct[PoseMeshNode]](factory)

	refutil.RegisterType[nodes.Struct[LayerClipNode]](factory)
	registry.Register(factory)
}

type ClipNode struct {
	Name     nodes.Output[string]  `default:"clip"`
	Duration nodes.Output[float64] `description:"Seconds." default:"1"`
	Samples  nodes.Output[int]     `description:"How many values Phase holds." default:"24"`
}

func (ClipNode) Description() string {
	return "A named animation, and Phase, evenly spaced values from 0 to 1 across it."
}

func (n ClipNode) Clip(out *nodes.StructOutput[rig.Clip]) {
	out.Set(rig.Clip{
		Name:     nodes.GetOutputValue(out, n.Name),
		Duration: nodes.GetOutputValue(out, n.Duration),
	})
}

func (n ClipNode) Phase(out *nodes.StructOutput[[]float64]) {
	samples := nodes.GetOutputValue(out, n.Samples)
	if samples < 1 {
		out.CaptureError(nodes.InvalidInputError{Input: n.Samples, Message: "a clip needs at least 1 sample"})
		return
	}
	phase := make([]float64, samples)
	for i := 1; i < samples; i++ {
		phase[i] = float64(i) / float64(samples-1)
	}
	out.Set(phase)
}

type AnimateChainNode struct {
	Chain   nodes.Output[rig.Joint]
	Clip    nodes.Output[rig.Clip]
	Angles  nodes.Output[[]float64]       `description:"Radians the whole chain bends at each sample."`
	Axis    nodes.Output[vector3.Float64] `description:"Each joint turns about this axis of its own frame." default:"0,1,0"`
	Falloff nodes.Output[float64]         `description:"-1 to 1, where along the chain the bend gathers."`
}

func (AnimateChainNode) Description() string {
	return "Bends a chain over a clip, following each joint's first child."
}

func (AnimateChainNode) Keywords() []string {
	return []string{"keyframe", "motion"}
}

func (n AnimateChainNode) Out(out *nodes.StructOutput[rig.Joint]) {
	if n.Chain == nil {
		out.CaptureError(nodes.NilInputError{Input: n.Chain})
		return
	}
	chain := nodes.GetOutputValue(out, n.Chain)
	if n.Clip == nil {
		out.Set(chain)
		return
	}
	animated, err := chain.AnimateChain(
		nodes.GetOutputValue(out, n.Clip),
		nodes.TryGetOutputValue(out, n.Angles, nil),
		nodes.GetOutputValue(out, n.Axis),
		nodes.GetOutputValue(out, n.Falloff),
	)
	out.CaptureError(err)
	out.Set(animated)
}

type LayerClipNode struct {
	Skeleton              nodes.Output[rig.Joint]
	Base, Overlay, Result nodes.Output[rig.Clip]
	Layer                 nodes.Output[motion.Layer]
	Joints                nodes.Output[[]string] `description:"Names of the joints the overlay moves, all when empty."`
	Samples               nodes.Output[int]      `default:"33"`
}

func (LayerClipNode) Description() string {
	return "Adds a clip to a skeleton that plays one of its clips over another."
}

func (n LayerClipNode) Out(out *nodes.StructOutput[rig.Joint]) {
	if n.Skeleton == nil || n.Base == nil || n.Overlay == nil || n.Result == nil {
		return
	}
	r, err := nodes.GetOutputValue(out, n.Skeleton).LayerClip(nodes.GetOutputValue(out, n.Base), nodes.GetOutputValue(out, n.Overlay), nodes.GetOutputValue(out, n.Result), nodes.TryGetOutputValue(out, n.Layer, motion.Layer{}), nodes.TryGetOutputValue(out, n.Joints, nil), nodes.TryGetOutputValue(out, n.Samples, 33))
	out.CaptureError(err)
	out.Set(r)
}

type PoseMeshNode struct {
	Mesh     nodes.Output[modeling.Mesh]
	Skeleton nodes.Output[rig.Joint]
	Clip     nodes.Output[rig.Clip] `description:"The mesh stays at rest when unset."`
	Phase    nodes.Output[float64]  `description:"0 to 1 through the clip."`
}

func (PoseMeshNode) Description() string {
	return "Moves a skinned mesh to where a clip puts its skeleton at one moment."
}

func (PoseMeshNode) Keywords() []string {
	return []string{"deform", "skinning"}
}

func (n PoseMeshNode) Out(out *nodes.StructOutput[modeling.Mesh]) {
	mesh := nodes.TryGetOutputValue(out, n.Mesh, modeling.EmptyMesh(modeling.TriangleTopology))
	if n.Mesh == nil || n.Skeleton == nil || n.Clip == nil {
		out.Set(mesh)
		return
	}
	posed, err := nodes.GetOutputValue(out, n.Skeleton).Pose(
		mesh,
		nodes.GetOutputValue(out, n.Clip),
		nodes.GetOutputValue(out, n.Phase),
	)
	out.CaptureError(err)
	out.Set(posed)
}
