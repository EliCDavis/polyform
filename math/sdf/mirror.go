package sdf

import (
	"math"

	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/vector/vector3"
)

func MirrorX(f sample.Vec3ToFloat) sample.Vec3ToFloat {
	return func(v vector3.Float64) float64 {
		return f(v.FlipX())
	}
}

func MirrorY(f sample.Vec3ToFloat) sample.Vec3ToFloat {
	return func(v vector3.Float64) float64 {
		return f(v.FlipY())
	}
}

func MirrorZ(f sample.Vec3ToFloat) sample.Vec3ToFloat {
	return func(v vector3.Float64) float64 {
		return f(v.FlipZ())
	}
}

func MirrorXY(f sample.Vec3ToFloat) sample.Vec3ToFloat {
	return func(v vector3.Float64) float64 {
		return f(vector3.New(v.X()*-1, v.Y()*-1, v.Z()))
	}
}

func MirrorYZ(f sample.Vec3ToFloat) sample.Vec3ToFloat {
	return func(v vector3.Float64) float64 {
		return f(vector3.New(v.X(), v.Y()*-1, v.Z()*-1))
	}
}
func MirrorXZ(f sample.Vec3ToFloat) sample.Vec3ToFloat {
	return func(v vector3.Float64) float64 {
		return f(vector3.New(v.X()*-1, v.Y(), v.Z()*-1))
	}
}

func MirrorXYZ(f sample.Vec3ToFloat) sample.Vec3ToFloat {
	return func(v vector3.Float64) float64 {
		return f(v.Scale(-1))
	}
}

// mirrorUnion reflects f across the flagged axes and unions every
// resulting copy together.
func mirrorUnion(f sample.Vec3ToFloat, mirrorX, mirrorY, mirrorZ bool) sample.Vec3ToFloat {
	xSigns := []float64{1}
	if mirrorX {
		xSigns = append(xSigns, -1)
	}
	ySigns := []float64{1}
	if mirrorY {
		ySigns = append(ySigns, -1)
	}
	zSigns := []float64{1}
	if mirrorZ {
		zSigns = append(zSigns, -1)
	}

	return func(v vector3.Float64) float64 {
		result := math.Inf(1)
		for _, sx := range xSigns {
			for _, sy := range ySigns {
				for _, sz := range zSigns {
					result = math.Min(result, f(vector3.New(v.X()*sx, v.Y()*sy, v.Z()*sz)))
				}
			}
		}
		return result
	}
}

type MirrorNode struct {
	Field nodes.Output[sample.Vec3ToFloat] `description:"The field to mirror. Each output port reflects it across a different axis through the origin."`
	Union nodes.Output[bool]               `description:"When true, unions the original with every mirrored copy, so both sides are present. When false, this is a pure reflection only and the original is not included." default:"true"`
}

func (n MirrorNode) Description() string {
	return "Reflects an SDF field across one or more axes through the origin, one output port per axis combination."
}

func (n MirrorNode) mirror(out *nodes.StructOutput[sample.Vec3ToFloat], reflect func(sample.Vec3ToFloat) sample.Vec3ToFloat, x, y, z bool) {
	field := nodes.TryGetOutputValue(out, n.Field, nil)
	if field == nil {
		return
	}
	if nodes.GetOutputValue(out, n.Union) {
		out.Set(mirrorUnion(field, x, y, z))
	} else {
		out.Set(reflect(field))
	}
}

func (n MirrorNode) X(out *nodes.StructOutput[sample.Vec3ToFloat]) {
	n.mirror(out, MirrorX, true, false, false)
}

func (n MirrorNode) XDescription() string {
	return "Mirrors across the YZ plane (reflects the X axis, i.e. flips left/right)."
}

func (n MirrorNode) Y(out *nodes.StructOutput[sample.Vec3ToFloat]) {
	n.mirror(out, MirrorY, false, true, false)
}

func (n MirrorNode) YDescription() string {
	return "Mirrors across the XZ plane (reflects the Y axis, i.e. flips up/down)."
}

func (n MirrorNode) Z(out *nodes.StructOutput[sample.Vec3ToFloat]) {
	n.mirror(out, MirrorZ, false, false, true)
}

func (n MirrorNode) ZDescription() string {
	return "Mirrors across the XY plane (reflects the Z axis, i.e. flips front/back)."
}

func (n MirrorNode) XY(out *nodes.StructOutput[sample.Vec3ToFloat]) {
	n.mirror(out, MirrorXY, true, true, false)
}

func (n MirrorNode) XYDescription() string {
	return "Mirrors across both the X and Y axes at once (four-way symmetry in the XY plane)."
}

func (n MirrorNode) XZ(out *nodes.StructOutput[sample.Vec3ToFloat]) {
	n.mirror(out, MirrorXZ, true, false, true)
}

func (n MirrorNode) XZDescription() string {
	return "Mirrors across both the X and Z axes at once (four-way symmetry in the XZ plane)."
}

func (n MirrorNode) YZ(out *nodes.StructOutput[sample.Vec3ToFloat]) {
	n.mirror(out, MirrorYZ, false, true, true)
}

func (n MirrorNode) YZDescription() string {
	return "Mirrors across both the Y and Z axes at once (four-way symmetry in the YZ plane)."
}

func (n MirrorNode) XYZ(out *nodes.StructOutput[sample.Vec3ToFloat]) {
	n.mirror(out, MirrorXYZ, true, true, true)
}

func (n MirrorNode) XYZDescription() string {
	return "Mirrors across all three axes at once (eight-way symmetry, one copy in every octant)."
}
