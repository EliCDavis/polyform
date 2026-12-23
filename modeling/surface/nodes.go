package surface

import (
	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/refutil"
	"github.com/EliCDavis/vector/vector3"
)

func init() {
	f := &refutil.TypeFactory{}
	refutil.RegisterType[nodes.Struct[BindNode]](f)
	refutil.RegisterType[nodes.Struct[EvaluateNode]](f)
	refutil.RegisterType[nodes.Struct[BindMeshNode]](f)
	refutil.RegisterType[nodes.Struct[SampleAttribute1DNode]](f)
	refutil.RegisterType[nodes.Struct[SampleAttribute2DNode]](f)
	refutil.RegisterType[nodes.Struct[SampleAttribute3DNode]](f)
	refutil.RegisterType[nodes.Struct[SampleAttribute4DNode]](f)
	registry.Register(f)
}

type BindNode struct {
	Surface     nodes.Output[modeling.Mesh]
	Points      nodes.Output[[]vector3.Float64]
	MaxDistance nodes.Output[float64] `description:"Fail if a point is farther than this. Zero is unlimited."`
}

func (BindNode) Description() string {
	return "Record where each point sits on a surface, so it can follow the surface as it deforms."
}

func (n BindNode) Out(out *nodes.StructOutput[Binding]) {
	if n.Surface == nil {
		return
	}
	if n.Points == nil {
		return
	}
	a, err := Bind(nodes.GetOutputValue(out, n.Surface), nodes.GetOutputValue(out, n.Points), nodes.TryGetOutputValue(out, n.MaxDistance, 0.))
	out.CaptureError(err)
	out.Set(a)
}

type EvaluateNode struct {
	Binding nodes.Output[Binding]
	Surface nodes.Output[modeling.Mesh]
}

func (EvaluateNode) Description() string {
	return "Reconstruct attached points on the deformed surface."
}

func (n EvaluateNode) Out(out *nodes.StructOutput[[]vector3.Float64]) {
	if n.Binding == nil {
		return
	}
	if n.Surface == nil {
		return
	}
	a, err := nodes.GetOutputValue(out, n.Binding).Evaluate(nodes.GetOutputValue(out, n.Surface))
	out.CaptureError(err)
	out.Set(a)
}

type BindMeshNode struct {
	Surface     nodes.Output[modeling.Mesh]
	Attachment  nodes.Output[modeling.Mesh]
	MaxDistance nodes.Output[float64] `description:"Fail if a vertex is farther than this. Zero is unlimited."`
}

func (BindMeshNode) Description() string {
	return "Record where each attachment vertex sits on a surface, so it can follow the surface as it deforms."
}

func (n BindMeshNode) Out(out *nodes.StructOutput[Binding]) {
	if n.Surface == nil {
		return
	}
	if n.Attachment == nil {
		return
	}
	binding, err := BindMesh(nodes.GetOutputValue(out, n.Surface), nodes.GetOutputValue(out, n.Attachment), nodes.TryGetOutputValue(out, n.MaxDistance, 0.))
	if err != nil {
		out.CaptureError(err)
		return
	}
	out.Set(binding)
}
