// Package surface captures triangle correspondence once, independently of the
// attributes to sample or the deformation to follow. Inputs share a coordinate space.
package surface

import (
	"fmt"
	"math"

	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/vector/vector3"
)

type Sample struct {
	Vertices [3]int
	Weights  [3]float64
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

// BindMesh binds attachment positions in vertex order. It uses the same
// binding as a path, so the result can drive attributes, skin or morphs.
func BindMesh(surface, attachment modeling.Mesh, maxDistance float64) (Binding, error) {
	if !attachment.HasFloat3Attribute(modeling.PositionAttribute) {
		return Binding{}, fmt.Errorf("missing attachment positions")
	}
	p := attachment.Float3Attribute(modeling.PositionAttribute)
	return bind(surface, p.Len(), p.At, maxDistance)
}

// Bind maps points to the nearest triangles. A zero maximum distance is unbounded.
func Bind(surface modeling.Mesh, points []vector3.Float64, maxDistance float64) (Binding, error) {
	return bind(surface, len(points), func(i int) vector3.Float64 { return points[i] }, maxDistance)
}

func bind(source modeling.Mesh, count int, point func(int) vector3.Float64, maxDistance float64) (Binding, error) {
	if source.Topology() != modeling.TriangleTopology || !source.HasFloat3Attribute(modeling.PositionAttribute) || source.PrimitiveCount() == 0 || maxDistance < 0 || math.IsNaN(maxDistance) {
		return Binding{}, fmt.Errorf("expected a positioned triangle surface and nonnegative distance")
	}
	p := source.Float3Attribute(modeling.PositionAttribute)
	ix := source.Indices()
	b := Binding{count: p.Len(), indices: make([]int, ix.Len()), samples: make([]Sample, count)}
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
	for i := range count {
		q := point(i)
		if math.IsNaN(q.LengthSquared()) || math.IsInf(q.LengthSquared(), 0) {
			return Binding{}, fmt.Errorf("invalid point %d", i)
		}
		tri, hit := tree.ClosestPoint(q)
		d := q.Sub(hit)
		if tri < 0 || math.IsNaN(d.LengthSquared()) || maxDistance > 0 && d.Length() > maxDistance {
			return Binding{}, fmt.Errorf("point %d has no valid surface within distance", i)
		}
		ids := [3]int(b.indices[3*tri : 3*tri+3])
		a := p.At(ids[0])
		u, v := p.At(ids[1]).Sub(a), p.At(ids[2]).Sub(a)
		f, err := basis(u, v)
		if err != nil {
			return Binding{}, fmt.Errorf("point %d: %w", i, err)
		}
		w := hit.Sub(a)
		c := max(0., min(1., w.Dot(f.y)/v.Dot(f.y)))
		h := max(0., min(1.-c, w.Sub(v.Scale(c)).Dot(f.x)/u.Length()))
		b.samples[i] = Sample{
			Vertices: ids,
			Weights:  [3]float64{1 - c - h, h, c},
			Offset:   vector3.New(d.Dot(f.x), d.Dot(f.y), d.Dot(f.z)),
		}
	}
	return b, nil
}

// Interpolate samples a vertex attribute. It does not apply the geometric offset.
func Interpolate[T any](b Binding, m modeling.Mesh, get func(int) T, mix func([3]T, [3]float64) T) ([]T, error) {
	if err := b.Validate(m); err != nil {
		return nil, err
	}
	out := make([]T, b.Len())
	for i, s := range b.samples {
		v := s.Vertices
		out[i] = mix([3]T{get(v[0]), get(v[1]), get(v[2])}, s.Weights)
	}
	return out, nil
}

// Evaluate reconstructs the attached points on a matching deformed surface.
func (b Binding) Evaluate(m modeling.Mesh) ([]vector3.Float64, error) {
	if err := b.Validate(m); err != nil {
		return nil, err
	}
	p := m.Float3Attribute(modeling.PositionAttribute)
	out := make([]vector3.Float64, b.Len())
	for i, s := range b.samples {
		v, w, d := s.Vertices, s.Weights, s.Offset
		a := p.At(v[0])
		u, r := p.At(v[1]).Sub(a), p.At(v[2]).Sub(a)
		f, err := basis(u, r)
		if err != nil {
			return nil, fmt.Errorf("point %d: %w", i, err)
		}
		out[i] = a.Add(u.Scale(w[1])).Add(r.Scale(w[2])).Add(f.x.Scale(d.X())).Add(f.y.Scale(d.Y())).Add(f.z.Scale(d.Z()))
	}
	return out, nil
}
