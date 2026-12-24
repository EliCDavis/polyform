package sdf

import (
	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/refutil"
)

func init() {
	factory := &refutil.TypeFactory{}

	refutil.RegisterType[nodes.Struct[TranslateNode]](factory)
	refutil.RegisterType[nodes.Struct[TransformNode]](factory)
	refutil.RegisterType[nodes.Struct[RotateNode]](factory)
	refutil.RegisterType[nodes.Struct[ScaleNode]](factory)
	refutil.RegisterType[nodes.Struct[RepeatNode]](factory)
	refutil.RegisterType[nodes.Struct[RaycastNode]](factory)

	refutil.RegisterType[nodes.Struct[UnionNode]](factory)
	refutil.RegisterType[nodes.Struct[SmoothUnionNode]](factory)
	refutil.RegisterType[nodes.Struct[WithColorNode]](factory)
	refutil.RegisterType[nodes.Struct[UnionColoredNode]](factory)
	refutil.RegisterType[nodes.Struct[SmoothUnionColoredNode]](factory)
	refutil.RegisterType[nodes.Struct[IntersectionNode]](factory)
	refutil.RegisterType[nodes.Struct[SmoothIntersectionNode]](factory)
	refutil.RegisterType[nodes.Struct[SubtractionNode]](factory)
	refutil.RegisterType[nodes.Struct[SmoothSubtractionNode]](factory)
	refutil.RegisterType[nodes.Struct[MirrorNode]](factory)
	refutil.RegisterType[nodes.Struct[DisplaceNode]](factory)
	refutil.RegisterType[nodes.Struct[GrowNode]](factory)
	refutil.RegisterType[nodes.Struct[ShellNode]](factory)

	refutil.RegisterType[nodes.Struct[CubeNode]](factory)
	refutil.RegisterType[nodes.Struct[RoundCubeNode]](factory)
	refutil.RegisterType[nodes.Struct[LineNode]](factory)
	refutil.RegisterType[nodes.Struct[LinesNode]](factory)
	refutil.RegisterType[nodes.Struct[VaryingRadiusLinesNode]](factory)
	refutil.RegisterType[nodes.Struct[PlaneNode]](factory)
	refutil.RegisterType[nodes.Struct[RoundedConeNode]](factory)
	refutil.RegisterType[nodes.Struct[RoundedCylinderNode]](factory)
	refutil.RegisterType[nodes.Struct[SphereNode]](factory)
	refutil.RegisterType[nodes.Struct[CutSphereNode]](factory)
	refutil.RegisterType[nodes.Struct[EllipsoidNode]](factory)
	refutil.RegisterType[nodes.Struct[TorusNode]](factory)
	refutil.RegisterType[nodes.Struct[MeshNode]](factory)

	refutil.RegisterType[nodes.Struct[FalloffNode]](factory)
	registry.Register(factory)
}
