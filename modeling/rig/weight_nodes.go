package rig

import (
	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/nodes"
)

type EditSkinNode struct {
	Mesh     nodes.Output[modeling.Mesh]
	Skeleton nodes.Output[Joint]
}

func (EditSkinNode) Description() string {
	return "Open a bound triangle mesh for editing weights without pruning between steps."
}
func (n EditSkinNode) Out(out *nodes.StructOutput[SkinWeights]) {
	if n.Mesh == nil || n.Skeleton == nil {
		return
	}
	skin, err := EditSkin(nodes.GetOutputValue(out, n.Mesh), nodes.GetOutputValue(out, n.Skeleton))
	out.CaptureError(err)
	out.Set(skin)
}

type DiffuseSkinNode struct {
	Skin       nodes.Output[SkinWeights]
	Mask       nodes.Output[sample.Vec3ToFloat] `description:"Negative inside the editable region. Unset edits the entire surface."`
	Pins       nodes.Output[sample.Vec3ToFloat] `description:"Negative inside fixed boundary regions."`
	Fade       nodes.Output[float64]            `default:"0.0" description:"Width of the smooth transition outside Mask."`
	Amount     nodes.Output[float64]            `default:"0.8" description:"Fraction of inverse-distance neighbor average per pass, from 0 to 1."`
	Iterations nodes.Output[int]                `default:"8"`
}

func (DiffuseSkinNode) Description() string {
	return "Diffuse all skin weight channels along indexed edges with a spatial mask and fixed pins."
}
func (n DiffuseSkinNode) Out(out *nodes.StructOutput[SkinWeights]) {
	if n.Skin == nil {
		return
	}
	r := WeightRegion{Mask: nodes.TryGetOutputValue(out, n.Mask, nil), Pins: nodes.TryGetOutputValue(out, n.Pins, nil), Fade: nodes.GetOutputValue(out, n.Fade), Amount: nodes.GetOutputValue(out, n.Amount), Iterations: nodes.GetOutputValue(out, n.Iterations)}
	skin, err := nodes.GetOutputValue(out, n.Skin).Diffuse(r)
	out.CaptureError(err)
	out.Set(skin)
}

type DiffuseChainNode struct {
	Skin       nodes.Output[SkinWeights]
	Mask       nodes.Output[sample.Vec3ToFloat] `description:"Negative inside the editable region. Unset edits the entire surface."`
	Pins       nodes.Output[sample.Vec3ToFloat] `description:"Negative inside fixed boundary regions."`
	Fade       nodes.Output[float64]            `default:"0.0" description:"Width of the smooth transition outside Mask."`
	Amount     nodes.Output[float64]            `default:"0.8" description:"Fraction of inverse-distance neighbor average per pass, from 0 to 1."`
	Iterations nodes.Output[int]                `default:"8"`
	Chain      nodes.Output[Joint]              `description:"The root and descendants to aggregate by joint name."`
	Support    nodes.Output[string]             `description:"Fallback joint outside the chain, for vertices with no other influences."`
	Exclude    nodes.Output[sample.Vec3ToFloat] `description:"Remove chain weight inside this field and hold it at zero within the edit mask."`
}

func (DiffuseChainNode) Description() string {
	return "Aggregate a chain, diffuse its total contribution, and redistribute it in the original joint proportions."
}
func (n DiffuseChainNode) Out(out *nodes.StructOutput[SkinWeights]) {
	if n.Skin == nil || n.Chain == nil || n.Support == nil {
		return
	}
	r := WeightRegion{Mask: nodes.TryGetOutputValue(out, n.Mask, nil), Pins: nodes.TryGetOutputValue(out, n.Pins, nil), Fade: nodes.GetOutputValue(out, n.Fade), Amount: nodes.GetOutputValue(out, n.Amount), Iterations: nodes.GetOutputValue(out, n.Iterations)}
	skin, err := nodes.GetOutputValue(out, n.Skin).DiffuseChain(nodes.GetOutputValue(out, n.Chain), nodes.GetOutputValue(out, n.Support), r, nodes.TryGetOutputValue(out, n.Exclude, nil))
	out.CaptureError(err)
	out.Set(skin)
}

type PruneSkinNode struct {
	Skin          nodes.Output[SkinWeights]
	Groups        []nodes.Output[Joint] `description:"Disjoint chains. Preserve each active group's total and the remaining joints' combined weight."`
	MaxInfluences nodes.Output[int]     `default:"4"`
}

func (PruneSkinNode) Description() string {
	return "Pack a glTF skin, reserving a slot for every represented group before filling by strength."
}
func (n PruneSkinNode) Out(out *nodes.StructOutput[modeling.Mesh]) {
	if n.Skin == nil {
		return
	}
	mesh, err := nodes.GetOutputValue(out, n.Skin).Prune(nodes.GetOutputValues(out, n.Groups), nodes.GetOutputValue(out, n.MaxInfluences))
	out.CaptureError(err)
	out.Set(mesh)
}

type PreviewSkinNode struct {
	Skin      nodes.Output[SkinWeights]
	Packed    nodes.Output[modeling.Mesh] `description:"The PruneSkin result for this working skin."`
	Clip      nodes.Output[Clip]
	Phase     nodes.Output[float64] `default:"0.0"`
	HeatScale nodes.Output[float64] `default:"0.0" description:"Positive enables blue-to-red pruning error colors, red at this displacement in mesh units."`
}

func (PreviewSkinNode) Description() string {
	return "Pose the packed weights and optionally map positional error against the unpruned pose."
}
func (n PreviewSkinNode) Out(out *nodes.StructOutput[modeling.Mesh]) {
	if n.Skin == nil || n.Packed == nil || n.Clip == nil {
		return
	}
	mesh, err := nodes.GetOutputValue(out, n.Skin).Preview(nodes.GetOutputValue(out, n.Packed), nodes.GetOutputValue(out, n.Clip), nodes.GetOutputValue(out, n.Phase), nodes.GetOutputValue(out, n.HeatScale))
	out.CaptureError(err)
	out.Set(mesh)
}
