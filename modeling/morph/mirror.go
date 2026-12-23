package morph

import (
	"fmt"
	"math"

	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/surface"
	"github.com/EliCDavis/vector/vector3"
)

// Mirror reflects displacement vectors across a plane. Correspondence comes
// from sampling the reflected rest positions, so the mesh need not have
// symmetric indices. Use maxDistance to reject unmatched regions.
func Mirror(name string, t Target, origin, normal vector3.Float64, maxDistance float64) (Target, error) {
	if !(normal.LengthSquared() > 0) || math.IsInf(normal.LengthSquared(), 0) {
		return Target{}, fmt.Errorf("invalid mirror normal")
	}
	if err := t.Validate(t.base); err != nil {
		return Target{}, err
	}
	axis := normal.Normalized()
	reflect := func(v vector3.Float64) vector3.Float64 { return v.Sub(axis.Scale(2 * v.Dot(axis))) }
	points := make([]vector3.Float64, len(t.Positions))
	t.base.ScanFloat3Attribute(modeling.PositionAttribute, func(i int, p vector3.Float64) { points[i] = origin.Add(reflect(p.Sub(origin))) })
	b, err := surface.Bind(t.base, points, maxDistance)
	if err != nil {
		return Target{}, err
	}
	sample := func(d []vector3.Float64) []vector3.Float64 {
		if d == nil {
			return nil
		}
		result := make([]vector3.Float64, len(points))
		for i := range result {
			s := b.Sample(i)
			var delta vector3.Float64
			for k, j := range s.Vertices {
				delta = delta.Add(d[j].Scale(s.Weights[k]))
			}
			result[i] = reflect(delta)
		}
		return result
	}
	return Target{Name: name, base: t.base, Positions: sample(t.Positions), Normals: sample(t.Normals)}, nil
}
