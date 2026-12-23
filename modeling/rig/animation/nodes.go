package animation

import (
	"errors"
	"fmt"
	"math"

	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/modeling"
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
	return "A named animation that chains are animated under, and Phase, evenly spaced values from 0 to 1 across it."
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

func AnimateChain(chain rig.Joint, clip rig.Clip, angles []float64, axis vector3.Float64, falloff float64) (rig.Joint, error) {
	if axis.Length() == 0 {
		return chain, errors.New("axis has no length")
	}

	bones := 0
	for joint := chain; ; joint = joint.Children[0] {
		if _, taken := joint.Track(clip); taken {
			return chain, fmt.Errorf("joint %q is already animated in clip %q", joint.Name, clip.Name)
		}
		if bones > 0 && joint.Length == 0 && len(joint.Children) == 0 {
			break
		}
		bones++
		if len(joint.Children) == 0 {
			break
		}
	}

	falloff = math.Max(-1, math.Min(1, falloff))
	return animate(chain, clip, angles, axis, falloff, 0, bones), nil
}

func animate(joint rig.Joint, clip rig.Clip, angles []float64, axis vector3.Float64, falloff float64, bone, bones int) rig.Joint {
	if bone >= bones {
		return joint
	}

	share := 1.
	if bones > 1 {
		share = 1 + falloff*(2*float64(bone)/float64(bones-1)-1)
	}
	rotations := make([]quaternion.Quaternion, len(angles))
	for i, angle := range angles {
		rotations[i] = quaternion.FromTheta(angle*share/float64(bones), axis)
	}

	out := joint
	if share != 0 {
		out.Motion = append(append([]rig.Track{}, joint.Motion...), rig.Track{Clip: clip, Rotations: rotations})
	}
	if len(joint.Children) > 0 {
		out.Children = append([]rig.Joint{}, joint.Children...)
		out.Children[0] = animate(joint.Children[0], clip, angles, axis, falloff, bone+1, bones)
	}
	return out
}

type AnimateChainNode struct {
	Chain   nodes.Output[rig.Joint]
	Clip    nodes.Output[rig.Clip]
	Angles  nodes.Output[[]float64]       `description:"Radians the whole chain bends at each sample of the clip."`
	Axis    nodes.Output[vector3.Float64] `description:"Each joint turns about this axis of its own frame." default:"0,1,0"`
	Falloff nodes.Output[float64]         `description:"-1 to 1; where along the chain the bend gathers."`
}

func (AnimateChainNode) Description() string {
	return "Stores a bend over time on a chain's joints under a clip, following each joint's first child."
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
	animated, err := AnimateChain(
		chain,
		nodes.GetOutputValue(out, n.Clip),
		nodes.TryGetOutputValue(out, n.Angles, nil),
		nodes.GetOutputValue(out, n.Axis),
		nodes.GetOutputValue(out, n.Falloff),
	)
	out.CaptureError(err)
	out.Set(animated)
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
	posed, err := rig.Pose(
		mesh,
		nodes.GetOutputValue(out, n.Skeleton),
		nodes.GetOutputValue(out, n.Clip),
		nodes.GetOutputValue(out, n.Phase),
	)
	out.CaptureError(err)
	out.Set(posed)
}
