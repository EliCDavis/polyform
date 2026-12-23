package rig

import (
	"fmt"

	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/surface"
	"github.com/EliCDavis/polyform/nodes"
)

func TransferWeights(source, destination modeling.Mesh, b surface.Binding) (modeling.Mesh, error) {
	if !destination.HasFloat3Attribute(modeling.PositionAttribute) || destination.Float3Attribute(modeling.PositionAttribute).Len() != b.Len() {
		return modeling.Mesh{}, fmt.Errorf("expected %d destination vertices", b.Len())
	}
	skin, err := ReadSkin(source)
	if err != nil {
		return modeling.Mesh{}, err
	}
	values, err := surface.Interpolate(b, source, func(i int) []Influence { return skin[i] }, func(rows [3][]Influence, w [3]float64) []Influence {
		var result []Influence
		for i, row := range rows {
			for _, inf := range row {
				if weight := inf.Weight * w[i]; weight > 0 {
					result = addInfluence(result, inf.Joint, weight)
				}
			}
		}
		return result
	})
	if err != nil {
		return modeling.Mesh{}, err
	}
	for i, row := range values {
		if len(row) == 0 {
			return modeling.Mesh{}, fmt.Errorf("no skin influences for destination vertex %d", i)
		}
	}
	return WriteSkin(destination, values, MaxInfluences), nil
}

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
	m, err := TransferWeights(nodes.GetOutputValue(out, n.Source), nodes.GetOutputValue(out, n.Destination), nodes.GetOutputValue(out, n.Binding))
	out.CaptureError(err)
	out.Set(m)
}
