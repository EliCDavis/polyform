package rig

import (
	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/math/trs"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/refutil"
	"github.com/EliCDavis/vector/vector3"
)

func init() {
	factory := &refutil.TypeFactory{}

	refutil.RegisterType[nodes.Struct[JointChainNode]](factory)
	refutil.RegisterType[nodes.Struct[AttachNode]](factory)
	refutil.RegisterType[nodes.Struct[MirrorSkeletonNode]](factory)
	refutil.RegisterType[nodes.Struct[SkeletonFramesNode]](factory)
	refutil.RegisterType[nodes.Struct[BindSkinNode]](factory)
	refutil.RegisterType[nodes.Struct[SmoothSkinWeightsNode]](factory)
	refutil.RegisterType[nodes.Struct[EditSkinNode]](factory)
	refutil.RegisterType[nodes.Struct[PaintWeightsNode]](factory)
	refutil.RegisterType[nodes.Struct[DiffuseSkinNode]](factory)
	refutil.RegisterType[nodes.Struct[DiffuseChainNode]](factory)
	refutil.RegisterType[nodes.Struct[PruneSkinNode]](factory)
	refutil.RegisterType[nodes.Struct[PreviewSkinNode]](factory)
	refutil.RegisterType[nodes.Struct[SkinPartNode]](factory)
	refutil.RegisterType[nodes.Struct[BindSkinPartsNode]](factory)

	refutil.RegisterType[nodes.Struct[TransferWeightsNode]](factory)
	registry.Register(factory)
}

type JointChainNode struct {
	Name   nodes.Output[string] `description:"Joints are named after it with their index." default:"chain"`
	Frames nodes.Output[[]trs.TRS]
}

func (JointChainNode) Description() string {
	return "A skeleton with one joint per frame, each bone running along its frame's +Z to the next."
}

func (JointChainNode) Keywords() []string {
	return []string{"bone", "armature"}
}

func (n JointChainNode) Out(out *nodes.StructOutput[Joint]) {
	chain, err := Chain(
		nodes.GetOutputValue(out, n.Name),
		nodes.TryGetOutputValue(out, n.Frames, nil),
	)
	out.CaptureError(err)
	out.Set(chain)
}

type AttachNode struct {
	Parent   nodes.Output[Joint]
	Children []nodes.Output[Joint]
}

func (AttachNode) Description() string {
	return "Joins skeletons into one, parenting each child's root to the nearest joint of the parent."
}

func (AttachNode) Keywords() []string {
	return []string{"parent", "merge"}
}

func (n AttachNode) Out(out *nodes.StructOutput[Joint]) {
	if n.Parent == nil {
		out.CaptureError(nodes.NilInputError{Input: n.Parent})
		return
	}
	attached, err := Attach(nodes.GetOutputValue(out, n.Parent), nodes.GetOutputValues(out, n.Children)...)
	out.CaptureError(err)
	out.Set(attached)
}

type MirrorSkeletonNode struct {
	Skeleton nodes.Output[Joint]
	Normal   nodes.Output[vector3.Float64] `description:"Direction the mirror plane faces, through the origin." default:"1,0,0"`
	Find     nodes.Output[string]          `description:"Text in each joint name to swap out." default:".L"`
	Replace  nodes.Output[string]          `default:".R"`
}

func (MirrorSkeletonNode) Description() string {
	return "Reflects a skeleton and its motion across a plane, renaming its joints."
}

func (MirrorSkeletonNode) Keywords() []string {
	return []string{"symmetry"}
}

func (n MirrorSkeletonNode) Out(out *nodes.StructOutput[Joint]) {
	if n.Skeleton == nil {
		out.CaptureError(nodes.NilInputError{Input: n.Skeleton})
		return
	}
	mirrored, err := Mirror(
		nodes.GetOutputValue(out, n.Skeleton),
		nodes.GetOutputValue(out, n.Normal),
		nodes.GetOutputValue(out, n.Find),
		nodes.GetOutputValue(out, n.Replace),
	)
	out.CaptureError(err)
	out.Set(mirrored)
}

type SkeletonFramesNode struct {
	Skeleton nodes.Output[Joint]
}

func (SkeletonFramesNode) Description() string {
	return "The name, rest transform and bone length of every joint, parents before children."
}

func (n SkeletonFramesNode) Frames(out *nodes.StructOutput[[]trs.TRS]) {
	if n.Skeleton == nil {
		return
	}
	out.Set(nodes.GetOutputValue(out, n.Skeleton).Frames())
}

func (n SkeletonFramesNode) Names(out *nodes.StructOutput[[]string]) {
	if n.Skeleton == nil {
		return
	}
	joints, _ := nodes.GetOutputValue(out, n.Skeleton).Flatten()
	names := make([]string, len(joints))
	for i, joint := range joints {
		names[i] = joint.Name
	}
	out.Set(names)
}

func (n SkeletonFramesNode) Lengths(out *nodes.StructOutput[[]float64]) {
	if n.Skeleton == nil {
		return
	}
	out.Set(nodes.GetOutputValue(out, n.Skeleton).Lengths())
}

type BindSkinNode struct {
	Mesh          nodes.Output[modeling.Mesh]
	Skeleton      nodes.Output[Joint]
	Inside        nodes.Output[sample.Vec3ToFloat] `description:"Negative inside the body; the mesh decides when unset."`
	VoxelSize     nodes.Output[float64]            `description:"Edge length of the voxels distance is measured through." default:"0.02"`
	Stiffness     nodes.Output[float64]            `description:"0 to 1; higher keeps each vertex to its nearest bone." default:"0.2"`
	MaxInfluences nodes.Output[int]                `description:"Joints kept per vertex, 1 to 4." default:"4"`
}

func (BindSkinNode) Description() string {
	return "Writes Joint and Weight attributes by measuring the distance from each bone to each vertex through the inside of the body."
}

func (BindSkinNode) Keywords() []string {
	return []string{"weights", "rig"}
}

func (n BindSkinNode) Out(out *nodes.StructOutput[modeling.Mesh]) {
	mesh := nodes.TryGetOutputValue(out, n.Mesh, modeling.EmptyMesh(modeling.TriangleTopology))
	if n.Mesh == nil || n.Skeleton == nil {
		out.Set(mesh)
		return
	}
	bound, err := BindGeodesic(mesh, nodes.GetOutputValue(out, n.Skeleton), GeodesicParams{
		VoxelSize:     nodes.GetOutputValue(out, n.VoxelSize),
		Stiffness:     nodes.GetOutputValue(out, n.Stiffness),
		Inside:        nodes.TryGetOutputValue(out, n.Inside, nil),
		MaxInfluences: nodes.GetOutputValue(out, n.MaxInfluences),
	})
	out.CaptureError(err)
	out.Set(bound)
}

type SmoothSkinWeightsNode struct {
	Mesh       nodes.Output[modeling.Mesh]
	Iterations nodes.Output[int]     `default:"4"`
	Amount     nodes.Output[float64] `description:"0 to 1; how far each pass moves weights toward neighbours." default:"0.5"`
}

func (SmoothSkinWeightsNode) Description() string {
	return "Blends each vertex's skin weights with those of the vertices it shares a triangle with."
}

func (n SmoothSkinWeightsNode) Out(out *nodes.StructOutput[modeling.Mesh]) {
	mesh := nodes.TryGetOutputValue(out, n.Mesh, modeling.EmptyMesh(modeling.TriangleTopology))
	if n.Mesh == nil {
		out.Set(mesh)
		return
	}
	smoothed, err := SmoothSkin(mesh, nodes.GetOutputValue(out, n.Iterations), nodes.GetOutputValue(out, n.Amount))
	out.CaptureError(err)
	out.Set(smoothed)
}

type SkinPartNode struct {
	Field nodes.Output[sample.Vec3ToFloat]
	Chain nodes.Output[Joint] `description:"Joints that move the surface this field makes."`
}

func (SkinPartNode) Description() string {
	return "Pairs a field with the joints that move it."
}

func (n SkinPartNode) Out(out *nodes.StructOutput[Part]) {
	if n.Field == nil || n.Chain == nil {
		return
	}
	out.Set(Part{
		Field: nodes.GetOutputValue(out, n.Field),
		Chain: nodes.GetOutputValue(out, n.Chain),
	})
}

type BindSkinPartsNode struct {
	Mesh          nodes.Output[modeling.Mesh]
	Skeleton      nodes.Output[Joint]
	Parts         []nodes.Output[Part]
	Blend         nodes.Output[float64] `description:"Distance past a part's surface where its weight fades out." default:"0.05"`
	MaxInfluences nodes.Output[int]     `description:"Joints kept per vertex, 1 to 4." default:"4"`
}

func (BindSkinPartsNode) Description() string {
	return "Writes Joint and Weight attributes by weighting each vertex to the parts whose surface it lies on, split along each part's joints by distance."
}

func (BindSkinPartsNode) Keywords() []string {
	return []string{"weights", "rig"}
}

func (n BindSkinPartsNode) Out(out *nodes.StructOutput[modeling.Mesh]) {
	mesh := nodes.TryGetOutputValue(out, n.Mesh, modeling.EmptyMesh(modeling.TriangleTopology))
	if n.Mesh == nil || n.Skeleton == nil {
		out.Set(mesh)
		return
	}
	bound, err := BindParts(mesh, nodes.GetOutputValue(out, n.Skeleton), PartsParams{
		Parts:         nodes.GetOutputValues(out, n.Parts),
		Blend:         nodes.GetOutputValue(out, n.Blend),
		MaxInfluences: nodes.GetOutputValue(out, n.MaxInfluences),
	})
	out.CaptureError(err)
	out.Set(bound)
}
