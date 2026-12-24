package surface

import (
	"fmt"
	"math"

	"github.com/EliCDavis/iter"
	"github.com/EliCDavis/polyform/math/geometry"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/vector/vector2"
	"github.com/EliCDavis/vector/vector3"
	"github.com/EliCDavis/vector/vector4"
)

type Sample struct {
	Vertices vector3.Int
	Weights  vector3.Float64
	Offset   vector3.Float64 // in the ordered triangle's orthonormal frame
}

type Binding struct {
	samples []Sample
	indices []int
	count   int
}

func (b Binding) Len() int            { return len(b.samples) }
func (b Binding) Sample(i int) Sample { return b.samples[i] }

func (b Binding) Validate(m modeling.Mesh) error {
	ix := m.Indices()
	if b.count == 0 || m.Topology() != modeling.TriangleTopology || !m.HasFloat3Attribute(modeling.PositionAttribute) || m.Float3Attribute(modeling.PositionAttribute).Len() != b.count || ix.Len() != len(b.indices) {
		return fmt.Errorf("surface topology changed")
	}
	for i, j := range b.indices {
		if ix.At(i) != j {
			return fmt.Errorf("surface index %d changed", i)
		}
	}
	return nil
}

type frame struct{ x, y, z vector3.Float64 }

func basis(u, v vector3.Float64) (frame, error) {
	n := u.Cross(v)
	if !(n.LengthSquared() > 0) || math.IsInf(n.LengthSquared(), 0) {
		return frame{}, fmt.Errorf("degenerate surface triangle")
	}
	x, z := u.Normalized(), n.Normalized()
	return frame{x, z.Cross(x), z}, nil
}

func BindMesh(surface, attachment modeling.Mesh, maxDistance float64) (Binding, error) {
	if !attachment.HasFloat3Attribute(modeling.PositionAttribute) {
		return Binding{}, fmt.Errorf("missing attachment positions")
	}
	points := make([]vector3.Float64, attachment.Float3Attribute(modeling.PositionAttribute).Len())
	attachment.ScanFloat3Attribute(modeling.PositionAttribute, func(i int, p vector3.Float64) { points[i] = p })
	return Bind(surface, points, maxDistance)
}

func Bind(source modeling.Mesh, points []vector3.Float64, maxDistance float64) (Binding, error) {
	if source.Topology() != modeling.TriangleTopology || !source.HasFloat3Attribute(modeling.PositionAttribute) || source.PrimitiveCount() == 0 || maxDistance < 0 || math.IsNaN(maxDistance) {
		return Binding{}, fmt.Errorf("expected a positioned triangle surface and nonnegative distance")
	}
	p := source.Float3Attribute(modeling.PositionAttribute)
	ix := source.Indices()
	b := Binding{count: p.Len(), indices: make([]int, ix.Len()), samples: make([]Sample, len(points))}
	if ix.Len()%3 != 0 {
		return Binding{}, fmt.Errorf("incomplete triangles")
	}
	for i := range b.indices {
		j := ix.At(i)
		if j < 0 || j >= p.Len() {
			return Binding{}, fmt.Errorf("invalid index %d", i)
		}
		b.indices[i] = j
	}
	for i := 0; i < p.Len(); i++ {
		v := p.At(i).LengthSquared()
		if math.IsInf(v, 0) || math.IsNaN(v) {
			return Binding{}, fmt.Errorf("invalid surface position %d", i)
		}
	}
	tree := source.OctTree()
	for i, q := range points {
		if math.IsNaN(q.LengthSquared()) || math.IsInf(q.LengthSquared(), 0) {
			return Binding{}, fmt.Errorf("invalid point %d", i)
		}
		tri, hit := tree.ClosestPoint(q)
		d := q.Sub(hit)
		if tri < 0 || math.IsNaN(d.LengthSquared()) || maxDistance > 0 && d.Length() > maxDistance {
			return Binding{}, fmt.Errorf("point %d has no valid surface within distance", i)
		}
		ids := vector3.FromArray(b.indices[3*tri:])
		corners := geometry.Triangle{p.At(ids.X()), p.At(ids.Y()), p.At(ids.Z())}
		f, err := basis(corners[1].Sub(corners[0]), corners[2].Sub(corners[0]))
		if err != nil {
			return Binding{}, fmt.Errorf("point %d: %w", i, err)
		}
		b.samples[i] = Sample{
			Vertices: ids,
			Weights:  corners.Barycentric(hit),
			Offset:   vector3.New(d.Dot(f.x), d.Dot(f.y), d.Dot(f.z)),
		}
	}
	return b, nil
}

func Interpolate[T any](b Binding, m modeling.Mesh, get func(int) T, mix func([3]T, vector3.Float64) T) ([]T, error) {
	if err := b.Validate(m); err != nil {
		return nil, err
	}
	out := make([]T, b.Len())
	for i, s := range b.samples {
		v := s.Vertices
		out[i] = mix([3]T{get(v.X()), get(v.Y()), get(v.Z())}, s.Weights)
	}
	return out, nil
}

func sampleAttribute[T any](b Binding, m modeling.Mesh, key string, has func(modeling.Mesh, string) bool, read func(modeling.Mesh, string) *iter.ArrayIterator[T], mix func([3]T, vector3.Float64) T) ([]T, error) {
	if !has(m, key) {
		return nil, fmt.Errorf("mesh has no %q attribute of this size", key)
	}
	values := read(m, key)
	if values.Len() != b.count {
		return nil, fmt.Errorf("attribute %q has %d values, expected %d", key, values.Len(), b.count)
	}
	return Interpolate(b, m, values.At, mix)
}

func weightedSum[T interface {
	Scale(float64) T
	Add(T) T
}](v [3]T, w vector3.Float64) T {
	return v[0].Scale(w.X()).Add(v[1].Scale(w.Y())).Add(v[2].Scale(w.Z()))
}

func (b Binding) SampleAttribute1D(source modeling.Mesh, key string) ([]float64, error) {
	return sampleAttribute(b, source, key, modeling.Mesh.HasFloat1Attribute, modeling.Mesh.Float1Attribute, func(v [3]float64, w vector3.Float64) float64 { return vector3.FromArray(v[:]).Dot(w) })
}

func (b Binding) SampleAttribute2D(source modeling.Mesh, key string) ([]vector2.Float64, error) {
	return sampleAttribute(b, source, key, modeling.Mesh.HasFloat2Attribute, modeling.Mesh.Float2Attribute, weightedSum[vector2.Float64])
}

func (b Binding) SampleAttribute3D(source modeling.Mesh, key string) ([]vector3.Float64, error) {
	return sampleAttribute(b, source, key, modeling.Mesh.HasFloat3Attribute, modeling.Mesh.Float3Attribute, weightedSum[vector3.Float64])
}

func (b Binding) SampleAttribute4D(source modeling.Mesh, key string) ([]vector4.Float64, error) {
	return sampleAttribute(b, source, key, modeling.Mesh.HasFloat4Attribute, modeling.Mesh.Float4Attribute, weightedSum[vector4.Float64])
}

func (b Binding) Evaluate(m modeling.Mesh) ([]vector3.Float64, error) {
	if err := b.Validate(m); err != nil {
		return nil, err
	}
	p := m.Float3Attribute(modeling.PositionAttribute)
	out := make([]vector3.Float64, b.Len())
	for i, s := range b.samples {
		v, w, d := s.Vertices, s.Weights, s.Offset
		a := p.At(v.X())
		u, r := p.At(v.Y()).Sub(a), p.At(v.Z()).Sub(a)
		f, err := basis(u, r)
		if err != nil {
			return nil, fmt.Errorf("point %d: %w", i, err)
		}
		out[i] = a.Add(u.Scale(w.Y())).Add(r.Scale(w.Z())).Add(f.x.Scale(d.X())).Add(f.y.Scale(d.Y())).Add(f.z.Scale(d.Z()))
	}
	return out, nil
}
