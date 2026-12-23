package animation

import (
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/vector/vector3"
)

type FloatCurveNode struct {
	Times  nodes.Output[[]float64]
	Values nodes.Output[[]float64]
}

func (FloatCurveNode) Description() string {
	return "Piecewise linear values at strictly increasing times. Outside this interval the nearest endpoint is held."
}

func (n FloatCurveNode) Out(out *nodes.StructOutput[Curve]) {
	if n.Times == nil {
		return
	}
	if n.Values == nil {
		return
	}
	a, err := Keyframes(nodes.GetOutputValue(out, n.Times), nodes.GetOutputValue(out, n.Values))
	if err != nil {
		out.CaptureError(err)
		return
	}
	if err := Curve(a).Validate(); err != nil {
		out.CaptureError(err)
		return
	}
	out.Set(a)
}

type SampleCurveNode struct {
	Curve nodes.Output[Curve]
	Time  nodes.Output[float64]
}

func (SampleCurveNode) Description() string {
	return "Sample a curve by time or by a scalar pose parameter."
}

func (n SampleCurveNode) Out(out *nodes.StructOutput[float64]) {
	if n.Curve == nil {
		return
	}
	if n.Time == nil {
		return
	}
	c := nodes.GetOutputValue(out, n.Curve)
	if err := c.Validate(); err != nil {
		out.CaptureError(err)
		return
	}
	out.Set(c.At(nodes.GetOutputValue(out, n.Time)))
}

type AngleAxisNode struct {
	Curve nodes.Output[Curve]
	Axis  nodes.Output[vector3.Float64]
	From  nodes.Output[float64]
	To    nodes.Output[float64]
}

func (AngleAxisNode) Description() string {
	return "Map scalar keys to local rotations between two angles in radians. Keep each step shorter than half a turn."
}

func (n AngleAxisNode) Out(out *nodes.StructOutput[[]Frame[quaternion.Quaternion]]) {
	if n.Curve == nil {
		return
	}
	if n.Axis == nil {
		return
	}
	if n.From == nil {
		return
	}
	if n.To == nil {
		return
	}
	a, err := nodes.GetOutputValue(out, n.Curve).AngleAxis(nodes.GetOutputValue(out, n.Axis), nodes.GetOutputValue(out, n.From), nodes.GetOutputValue(out, n.To))
	out.CaptureError(err)
	out.Set(a)
}

type VectorFramesNode struct {
	Curve nodes.Output[Curve]
	From  nodes.Output[vector3.Float64]
	To    nodes.Output[vector3.Float64]
}

func (VectorFramesNode) Description() string {
	return "Map scalar keys to vectors, for translation or scale."
}

func (n VectorFramesNode) Out(out *nodes.StructOutput[[]Frame[vector3.Float64]]) {
	if n.Curve == nil {
		return
	}
	if n.From == nil {
		return
	}
	if n.To == nil {
		return
	}
	a, b := nodes.GetOutputValue(out, n.From), nodes.GetOutputValue(out, n.To)
	out.Set(Map(nodes.GetOutputValue(out, n.Curve), func(t float64) vector3.Float64 { return a.Add(b.Sub(a).Scale(t)) }))
}

type RotationKeysNode struct {
	Times  nodes.Output[[]float64]
	Values nodes.Output[[]quaternion.Quaternion]
}

func (RotationKeysNode) Description() string {
	return "Author quaternion frames with individual key times in seconds."
}

func (n RotationKeysNode) Out(out *nodes.StructOutput[[]Frame[quaternion.Quaternion]]) {
	if n.Times == nil {
		return
	}
	if n.Values == nil {
		return
	}
	a, err := Keyframes(nodes.GetOutputValue(out, n.Times), nodes.GetOutputValue(out, n.Values))
	out.CaptureError(err)
	out.Set(a)
}

type VectorKeysNode struct {
	Times  nodes.Output[[]float64]
	Values nodes.Output[[]vector3.Float64]
}

func (VectorKeysNode) Description() string {
	return "Author vector frames with individual key times in seconds."
}

func (n VectorKeysNode) Out(out *nodes.StructOutput[[]Frame[vector3.Float64]]) {
	if n.Times == nil {
		return
	}
	if n.Values == nil {
		return
	}
	a, err := Keyframes(nodes.GetOutputValue(out, n.Times), nodes.GetOutputValue(out, n.Values))
	out.CaptureError(err)
	out.Set(a)
}

type DriveNode struct {
	Input    nodes.Output[Curve]
	Response nodes.Output[Curve]
	Duration nodes.Output[float64] `description:"Zero preserves exact keys. Positive values bake uniformly from zero to this time."`
	Samples  nodes.Output[int]     `default:"33" description:"Sample count for a positive Duration."`
}

func (DriveNode) Description() string {
	return "Evaluate Response at the value of Input. Preserves the input keys and each crossing of a response key."
}

func (n DriveNode) Out(out *nodes.StructOutput[Curve]) {
	if n.Input == nil || n.Response == nil {
		return
	}
	curve, err := Drive(nodes.GetOutputValue(out, n.Input), nodes.GetOutputValue(out, n.Response))
	if err != nil {
		out.CaptureError(err)
		return
	}
	duration := nodes.TryGetOutputValue(out, n.Duration, 0.)
	if duration == 0 {
		out.Set(curve)
		return
	}
	frames, err := Bake(duration, nodes.TryGetOutputValue(out, n.Samples, 33), curve.At)
	if err != nil {
		out.CaptureError(err)
		return
	}
	out.Set(frames)
}
