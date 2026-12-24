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
	return "Values at increasing times, linear between them and held past the ends."
}

func (n FloatCurveNode) Out(out *nodes.StructOutput[Curve]) {
	if n.Times == nil || n.Values == nil {
		return
	}
	a, err := Keyframes(nodes.GetOutputValue(out, n.Times), nodes.GetOutputValue(out, n.Values))
	if err != nil {
		out.CaptureError(err)
		return
	}
	c := Curve(a)
	if err := c.Validate(); err != nil {
		out.CaptureError(err)
		return
	}
	out.Set(c)
}

type UniformCurveNode struct {
	Values   nodes.Output[[]float64]
	Duration nodes.Output[float64] `description:"Seconds." default:"1"`
}

func (UniformCurveNode) Description() string {
	return "Spreads values evenly across a duration as a curve."
}

func (n UniformCurveNode) Out(out *nodes.StructOutput[Curve]) {
	if n.Values == nil {
		return
	}
	c := Curve(UniformFrames(nodes.GetOutputValue(out, n.Values), nodes.GetOutputValue(out, n.Duration)))
	if err := c.Validate(); err != nil {
		out.CaptureError(err)
		return
	}
	out.Set(c)
}

type SampleCurveNode struct {
	Curve nodes.Output[Curve]
	Time  nodes.Output[float64]
}

func (SampleCurveNode) Description() string {
	return "The value of a curve at a time."
}

func (n SampleCurveNode) Out(out *nodes.StructOutput[float64]) {
	if n.Curve == nil || n.Time == nil {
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
	return "Turns a curve into rotations about an axis, From at 0 and To at 1, in radians."
}

func (n AngleAxisNode) Out(out *nodes.StructOutput[Frames[quaternion.Quaternion]]) {
	if n.Curve == nil || n.Axis == nil || n.From == nil || n.To == nil {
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
	return "Turns a curve into vectors, From at 0 and To at 1."
}

func (n VectorFramesNode) Out(out *nodes.StructOutput[Frames[vector3.Float64]]) {
	if n.Curve == nil || n.From == nil || n.To == nil {
		return
	}
	out.Set(nodes.GetOutputValue(out, n.Curve).Vectors(nodes.GetOutputValue(out, n.From), nodes.GetOutputValue(out, n.To)))
}

type RotationKeysNode struct {
	Times  nodes.Output[[]float64]
	Values nodes.Output[[]quaternion.Quaternion]
}

func (RotationKeysNode) Description() string {
	return "Rotation frames at individual times in seconds."
}

func (n RotationKeysNode) Out(out *nodes.StructOutput[Frames[quaternion.Quaternion]]) {
	if n.Times == nil || n.Values == nil {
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
	return "Vector frames at individual times in seconds."
}

func (n VectorKeysNode) Out(out *nodes.StructOutput[Frames[vector3.Float64]]) {
	if n.Times == nil || n.Values == nil {
		return
	}
	a, err := Keyframes(nodes.GetOutputValue(out, n.Times), nodes.GetOutputValue(out, n.Values))
	out.CaptureError(err)
	out.Set(a)
}

type ComposeNode struct {
	Outer    nodes.Output[Curve]
	Inner    nodes.Output[Curve]
	Duration nodes.Output[float64] `description:"Seconds to bake evenly spaced keys over, exact keys at 0."`
	Samples  nodes.Output[int]     `default:"33"`
}

func (ComposeNode) Description() string {
	return "Outer evaluated at the value of Inner."
}

func (n ComposeNode) Out(out *nodes.StructOutput[Curve]) {
	if n.Outer == nil || n.Inner == nil {
		return
	}
	curve, err := nodes.GetOutputValue(out, n.Outer).Compose(nodes.GetOutputValue(out, n.Inner))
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
	out.Set(Curve(frames))
}
