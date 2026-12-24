package rig

import (
	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/surface"
	"github.com/EliCDavis/polyform/nodes"
)

type TransferWeightsNode struct {
	Source, Destination nodes.Output[modeling.Mesh]
	Binding             nodes.Output[surface.Binding]
}

func (TransferWeightsNode) Description() string {
	return "Copies skin weights from a surface to a mesh bound to it."
}

func (n TransferWeightsNode) Out(out *nodes.StructOutput[modeling.Mesh]) {
	if n.Source == nil || n.Destination == nil || n.Binding == nil {
		return
	}
	source := nodes.GetOutputValue(out, n.Source)
	skin, err := ReadSkin(source)
	if err != nil {
		out.CaptureError(err)
		return
	}
	m, err := skin.Transfer(source, nodes.GetOutputValue(out, n.Destination), nodes.GetOutputValue(out, n.Binding))
	out.CaptureError(err)
	out.Set(m)
}

type EditSkinNode struct {
	Mesh     nodes.Output[modeling.Mesh]
	Skeleton nodes.Output[Joint]
}

func (EditSkinNode) Description() string {
	return "Reads a mesh's skin into weights that can hold any number of joints per vertex."
}
func (n EditSkinNode) Out(out *nodes.StructOutput[SkinWeights]) {
	if n.Mesh == nil || n.Skeleton == nil {
		return
	}
	skin, err := EditSkin(nodes.GetOutputValue(out, n.Mesh), nodes.GetOutputValue(out, n.Skeleton))
	out.CaptureError(err)
	out.Set(skin)
}

type PaintWeightsNode struct {
	Skin  nodes.Output[SkinWeights]
	Parts []nodes.Output[Part]  `description:"Each field paints the first joint of its chain."`
	Fade  nodes.Output[float64] `default:"0.0" description:"Distance outside the fields over which the paint fades."`
}

func (PaintWeightsNode) Description() string {
	return "Gives the vertices inside each field to a joint, sharing overlaps evenly."
}

func (n PaintWeightsNode) Out(out *nodes.StructOutput[SkinWeights]) {
	if n.Skin == nil {
		return
	}
	s, err := nodes.GetOutputValue(out, n.Skin).Paint(nodes.GetOutputValues(out, n.Parts), nodes.GetOutputValue(out, n.Fade))
	out.CaptureError(err)
	out.Set(s)
}

type DiffuseSkinNode struct {
	Skin       nodes.Output[SkinWeights]
	Mask       nodes.Output[sample.Vec3ToFloat] `description:"Negative where weights may change, everywhere when unset."`
	Pins       nodes.Output[sample.Vec3ToFloat] `description:"Negative where weights are held fixed."`
	Fade       nodes.Output[float64]            `default:"0.0" description:"Distance outside Mask over which the effect fades."`
	Amount     nodes.Output[float64]            `default:"0.8" description:"0 to 1, how far each pass moves toward the neighbours."`
	Iterations nodes.Output[int]                `default:"8"`
}

func (DiffuseSkinNode) Description() string {
	return "Spreads every joint's weight along the mesh's edges."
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
	Mask       nodes.Output[sample.Vec3ToFloat] `description:"Negative where weights may change, everywhere when unset."`
	Pins       nodes.Output[sample.Vec3ToFloat] `description:"Negative where weights are held fixed."`
	Fade       nodes.Output[float64]            `default:"0.0" description:"Distance outside Mask over which the effect fades."`
	Amount     nodes.Output[float64]            `default:"0.8" description:"0 to 1, how far each pass moves toward the neighbours."`
	Iterations nodes.Output[int]                `default:"8"`
	Chain      nodes.Output[Joint]              `description:"Joints to spread as one, matched by name."`
	Support    nodes.Output[string]             `description:"Joint used where a vertex has none outside the chain."`
	Exclude    nodes.Output[sample.Vec3ToFloat] `description:"Negative where the chain may hold no weight."`
}

func (DiffuseChainNode) Description() string {
	return "Spreads a chain's total weight along the mesh's edges, keeping the proportions between its joints."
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
	Groups        []nodes.Output[Joint] `description:"Chains that each keep their total weight."`
	MaxInfluences nodes.Output[int]     `default:"4"`
}

func (PruneSkinNode) Description() string {
	return "Writes weights to a mesh, keeping the strongest joints of each vertex and at least one from each group."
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
	Packed    nodes.Output[modeling.Mesh] `description:"The same skin after pruning."`
	Clip      nodes.Output[Clip]
	Phase     nodes.Output[float64] `default:"0.0"`
	HeatScale nodes.Output[float64] `default:"0.0" description:"Displacement drawn fully red, no colors at 0."`
}

func (PreviewSkinNode) Description() string {
	return "Poses a pruned skin, colored by how far pruning moved each vertex."
}
func (n PreviewSkinNode) Out(out *nodes.StructOutput[modeling.Mesh]) {
	if n.Skin == nil || n.Packed == nil || n.Clip == nil {
		return
	}
	mesh, err := nodes.GetOutputValue(out, n.Skin).Preview(nodes.GetOutputValue(out, n.Packed), nodes.GetOutputValue(out, n.Clip), nodes.GetOutputValue(out, n.Phase), nodes.GetOutputValue(out, n.HeatScale))
	out.CaptureError(err)
	out.Set(mesh)
}
