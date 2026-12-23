package animation

import (
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/nodes"
)

type LayerNode struct {
	Start     nodes.Output[float64] `description:"Overlay start in output seconds."`
	Influence nodes.Output[Curve]   `description:"Envelope in output seconds. Unset uses full weight."`
	Repeat    nodes.Output[bool]
	Additive  nodes.Output[bool]
}

func (LayerNode) Description() string {
	return "Map output time into a clip with optional repeating playback, scalar influence envelope and additive local rotation."
}

func (n LayerNode) Out(out *nodes.StructOutput[Layer]) {

	l := Layer{Start: nodes.TryGetOutputValue(out, n.Start, 0.), Influence: nodes.TryGetOutputValue(out, n.Influence, nil), Repeat: nodes.TryGetOutputValue(out, n.Repeat, false), Additive: nodes.TryGetOutputValue(out, n.Additive, false)}
	out.CaptureError(l.Validate())
	out.Set(l)
}

type LayerRotationNode struct {
	Base     nodes.Output[[]Frame[quaternion.Quaternion]]
	Overlay  nodes.Output[[]Frame[quaternion.Quaternion]]
	Layer    nodes.Output[Layer]
	Duration nodes.Output[float64]
	Samples  nodes.Output[int] `default:"33"`
}

func (LayerRotationNode) Description() string {
	return "Bake an overlay onto a rotation track. Additive layers use the first overlay key as reference."
}

func (n LayerRotationNode) Out(out *nodes.StructOutput[[]Frame[quaternion.Quaternion]]) {
	if n.Base == nil {
		return
	}
	if n.Overlay == nil {
		return
	}
	if n.Duration == nil {
		return
	}
	a, err := LayerRotation(nodes.GetOutputValue(out, n.Base), nodes.GetOutputValue(out, n.Overlay), nodes.TryGetOutputValue(out, n.Layer, Layer{}), nodes.GetOutputValue(out, n.Duration), nodes.TryGetOutputValue(out, n.Samples, 33))
	out.CaptureError(err)
	out.Set(a)
}
