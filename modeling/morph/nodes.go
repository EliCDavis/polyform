package morph

import (
	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/surface"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/refutil"
	"github.com/EliCDavis/vector/vector3"
)

func init() {
	f := &refutil.TypeFactory{}
	refutil.RegisterType[nodes.Struct[TargetNode]](f)
	refutil.RegisterType[nodes.Struct[ApplyNode]](f)
	refutil.RegisterType[nodes.Struct[TransferNode]](f)
	refutil.RegisterType[nodes.Struct[MaskNode]](f)
	refutil.RegisterType[nodes.Struct[MirrorNode]](f)
	registry.Register(f)
}

type TargetNode struct {
	Name  nodes.Output[string]
	Base  nodes.Output[modeling.Mesh]
	Shape nodes.Output[modeling.Mesh]
}

func (TargetNode) Description() string {
	return "The change from one mesh to another with the same vertices and faces."
}

func (n TargetNode) Out(out *nodes.StructOutput[Target]) {
	if n.Name == nil {
		return
	}
	if n.Base == nil {
		return
	}
	if n.Shape == nil {
		return
	}
	a, err := Between(nodes.GetOutputValue(out, n.Name), nodes.GetOutputValue(out, n.Base), nodes.GetOutputValue(out, n.Shape))
	out.CaptureError(err)
	out.Set(a)
}

type ApplyNode struct {
	Base    nodes.Output[modeling.Mesh]
	Targets []nodes.Output[Target]
	Weights nodes.Output[[]float64]
}

func (ApplyNode) Description() string {
	return "Moves a mesh by each target times its weight."
}

func (n ApplyNode) Out(out *nodes.StructOutput[modeling.Mesh]) {
	if n.Base == nil {
		return
	}
	if n.Weights == nil {
		return
	}
	a, err := Targets(nodes.GetOutputValues(out, n.Targets)).Apply(nodes.GetOutputValue(out, n.Base), nodes.GetOutputValue(out, n.Weights))
	out.CaptureError(err)
	out.Set(a)
}

type TransferNode struct {
	Target     nodes.Output[Target]
	Binding    nodes.Output[surface.Binding]
	Attachment nodes.Output[modeling.Mesh]
}

func (TransferNode) Description() string {
	return "Carry a morph target from a surface to a mesh bound to it."
}

func (n TransferNode) Out(out *nodes.StructOutput[Target]) {
	if n.Target == nil {
		return
	}
	if n.Binding == nil {
		return
	}
	if n.Attachment == nil {
		return
	}
	a, err := nodes.GetOutputValue(out, n.Target).Transfer(nodes.GetOutputValue(out, n.Binding), nodes.GetOutputValue(out, n.Attachment))
	out.CaptureError(err)
	out.Set(a)
}

type MaskNode struct {
	Target nodes.Output[Target]
	Weight nodes.Output[sample.Vec3ToFloat]
}

func (MaskNode) Description() string {
	return "Scales a target by a field sampled at the undeformed vertices."
}

func (n MaskNode) Out(out *nodes.StructOutput[Target]) {
	if n.Target == nil {
		return
	}
	if n.Weight == nil {
		return
	}
	out.Set(nodes.GetOutputValue(out, n.Target).Mask(nodes.GetOutputValue(out, n.Weight)))
}

type MirrorNode struct {
	Target         nodes.Output[Target]
	Name           nodes.Output[string]
	Origin, Normal nodes.Output[vector3.Float64]
	MaxDistance    nodes.Output[float64] `description:"Fail past this distance from the mesh, 0 is unlimited."`
}

func (MirrorNode) Description() string {
	return "Reflects a target across a plane."
}

func (n MirrorNode) Out(out *nodes.StructOutput[Target]) {
	if n.Target == nil || n.Normal == nil || n.Name == nil {
		return
	}
	target, err := nodes.GetOutputValue(out, n.Target).Mirror(nodes.GetOutputValue(out, n.Name), nodes.TryGetOutputValue(out, n.Origin, vector3.Zero[float64]()), nodes.GetOutputValue(out, n.Normal), nodes.TryGetOutputValue(out, n.MaxDistance, 0.))
	out.CaptureError(err)
	out.Set(target)
}
