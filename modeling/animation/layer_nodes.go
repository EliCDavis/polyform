package animation

import (
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/nodes"
)

type LayerNode struct {
	Start     nodes.Output[float64] `description:"Seconds."`
	Influence nodes.Output[Curve]   `description:"Weight of the overlay over time, full when unset."`
	Repeat    nodes.Output[bool]
	Additive  nodes.Output[bool]
}

func (LayerNode) Description() string {
	return "When and how strongly one animation plays over another."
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
	return "Plays one rotation track over another, additive layers measuring from the overlay's first key."
}

func (n LayerRotationNode) Out(out *nodes.StructOutput[[]Frame[quaternion.Quaternion]]) {
	if n.Base == nil || n.Overlay == nil || n.Duration == nil {
		return
	}
	a, err := nodes.TryGetOutputValue(out, n.Layer, Layer{}).RotationFrames(nodes.GetOutputValue(out, n.Base), nodes.GetOutputValue(out, n.Overlay), nodes.GetOutputValue(out, n.Duration), nodes.TryGetOutputValue(out, n.Samples, 33))
	out.CaptureError(err)
	out.Set(a)
}
