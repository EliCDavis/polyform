package surface

import (
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/vector/vector2"
	"github.com/EliCDavis/vector/vector3"
	"github.com/EliCDavis/vector/vector4"
)

type attributeInputs struct {
	Binding   nodes.LiftedPort[Binding]
	Source    nodes.LiftedPort[modeling.Mesh]
	Attribute nodes.LiftedPort[string]
}

func sampleValues[T any](out *nodes.Lifted[[]T], in attributeInputs, read func(Binding, modeling.Mesh, string) ([]T, error)) {
	if in.Binding == nil || in.Source == nil || in.Attribute == nil {
		return
	}
	nodes.Zip3(out, in.Binding, in.Source, in.Attribute, func(b Binding, m modeling.Mesh, key string) []T {
		result, err := read(b, m, key)
		out.CaptureError(err)
		return result
	})
}

type SampleAttribute1DNode attributeInputs

func (SampleAttribute1DNode) Description() string {
	return "Reads a 1D attribute of the surface at each bound point."
}

func (n SampleAttribute1DNode) Out(out *nodes.Lifted[[]float64]) {
	sampleValues(out, attributeInputs(n), Binding.SampleAttribute1D)
}

type SampleAttribute2DNode attributeInputs

func (SampleAttribute2DNode) Description() string {
	return "Reads a 2D attribute of the surface at each bound point."
}

func (n SampleAttribute2DNode) Out(out *nodes.Lifted[[]vector2.Float64]) {
	sampleValues(out, attributeInputs(n), Binding.SampleAttribute2D)
}

type SampleAttribute3DNode attributeInputs

func (SampleAttribute3DNode) Description() string {
	return "Reads a 3D attribute of the surface at each bound point."
}

func (n SampleAttribute3DNode) Out(out *nodes.Lifted[[]vector3.Float64]) {
	sampleValues(out, attributeInputs(n), Binding.SampleAttribute3D)
}

type SampleAttribute4DNode attributeInputs

func (SampleAttribute4DNode) Description() string {
	return "Reads a 4D attribute of the surface at each bound point."
}

func (n SampleAttribute4DNode) Out(out *nodes.Lifted[[]vector4.Float64]) {
	sampleValues(out, attributeInputs(n), Binding.SampleAttribute4D)
}
